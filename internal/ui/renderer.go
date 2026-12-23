//go:build linux

package ui

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"time"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/edit"
	"bnema.dev/nefergui/internal/layout"
	"bnema.dev/nefergui/internal/presentation/session"
	"bnema.dev/nefergui/internal/presentation/vkdevice"
	"bnema.dev/nefergui/internal/text"
)

// Format is a DRM format and modifier the compositor accepts.
type Format struct {
	FourCC   uint32
	Modifier uint64
}

// Clipboard is the optional asynchronous clipboard; IME the optional input method.
type (
	Clipboard = edit.AsyncClipboard
	IME       = edit.IME
)

// Plane, Timeline and Retired are the transport-facing parts of Output.
type (
	Plane    = session.Plane
	Timeline = session.Timeline
	Retired  = session.Retired
)

// Cursor is the pointer shape the surface wants.
type Cursor uint8

const (
	CursorDefault Cursor = iota
	CursorPointer
	CursorText
	CursorNotAllowed
	CursorColResize
	CursorRowResize
)

// RendererConfig configures a Wayland-free Renderer.
type RendererConfig struct {
	MainDevice  uint64   // dev_t from linux-dmabuf feedback main_device
	Formats     []Format // compositor preference order, tranches flattened
	Transparent bool     // ARGB8888 instead of XRGB8888
	Styles      string   // optional CSS file path
	Clipboard   Clipboard
	IME         IME

	// Intercept sees eligible events once, in order, on the owner goroutine
	// without the runtime lock. Held events reach it on replay after a commit;
	// focus-out drops held events unseen. Modifier-only keys and zero-delta
	// axis events without stop flags skip the hook.
	// Return true to consume the event without counting a transition, or
	// edit it in place and return false. A rewrite is checked against the
	// transition budget again; if it waits, it does not invoke the hook twice.
	// Only axis events honor Time edits; clicks use the original receipt time.
	// The hook may call Focus, FocusWithin, HitWithin, and Invalidate. It must not call
	// Input, Render, Resize, or Close (these calls do nothing), or retain the event or
	// its Text. Platform focus-out and reset notify the hook after cleanup
	// and ignore its return value and edits.
	Intercept func(*Input) bool
}

// Input is one platform input event. Text is read only during the call.
type Input struct {
	Kind         InputKind
	X, Y, DX, DY float64 // logical pixels; DX, DY are scroll deltas
	Button       uint32  // evdev code
	Pressed      bool
	Repeat       bool
	Keysym       uint32 // xkb keysym
	Text         []byte
	Modifiers    Modifiers
	// Axis events only.
	Source               AxisSource
	Value120X, Value120Y int32 // wheel notches in 1/120; 0 when not a wheel
	StopX, StopY         bool  // finger lifted on that axis; deltas may be zero
	// Time is the platform event timestamp from an arbitrary monotonic
	// origin; 0 means unknown and uses the receipt time.
	Time time.Duration
}

// Output describes one frame to present, in physical pixels. Every file
// descriptor stays owned by the Renderer. Slices are reused and valid until the
// next Render.
type Output struct {
	Buffer            uint64
	NewBuffer         bool
	Retired           []Retired
	Width, Height     int32
	FourCC            uint32
	Modifier          uint64
	Planes            [4]Plane
	PlaneCount        int
	Acquire, Release  Timeline
	NewTimelines      bool
	AcquirePoint      uint64
	ReleasePoint      uint64
	ReleaseFD         int
	Damage            []Rect
	Cursor            Cursor
	InputRects        []Rect
	InputRectsChanged bool
}

// target is the GPU seam of Renderer. *session.Target implements it.
type target interface {
	Resize(width, height int32)
	Draw(display []layout.Command, scale float64, out *session.Output) (bool, error)
	Released(buffer uint64) error
	Waiting() bool
	Close() error
}

// Renderer renders views into DMA-BUF buffers for a transport it does not
// know. It owns no Wayland object and starts no goroutine. All methods except
// Wake run on one owner goroutine.
type Renderer struct {
	rt           *runtime
	target       target
	intercept    func(*Input) bool
	inputScratch Input
	inHook       bool
	tout         session.Output
	sized        bool
	unsent       bool // a built frame still waits for a free buffer
	w, h         float64
	scale        float64
	pw, ph       int32
	closed       bool

	// Maps platform event timestamps to wall time.
	clockTS  time.Duration
	clockAt  time.Time
	clockSet bool

	// Last input region handed out, to report only changes.
	region     []Rect
	regionNil  bool
	haveRegion bool
}

// asyncClipboard lets an AsyncClipboard satisfy the editor's Clipboard port;
// synchronous reads are not supported, paste uses ReadTextAsync.
type asyncClipboard struct{ edit.AsyncClipboard }

func (asyncClipboard) ReadText(int) ([]byte, error) {
	return nil, errors.New("nefergui: synchronous clipboard read not supported")
}

// NewRenderer opens the GPU for cfg.MainDevice and loads fonts and styles. It
// allocates no images.
func NewRenderer(cfg RendererConfig) (*Renderer, error) {
	formats := make([]vkdevice.Format, len(cfg.Formats))
	for i, f := range cfg.Formats {
		formats[i] = vkdevice.Format{FourCC: f.FourCC, Modifier: f.Modifier}
	}
	t, err := session.NewTarget(session.TargetConfig{MainDevice: cfg.MainDevice, Formats: formats, Transparent: cfg.Transparent})
	if err != nil {
		return nil, fmt.Errorf("nefergui: open renderer: %w", err)
	}
	r, err := newRenderer(cfg, t, text.SystemSource{})
	if err != nil {
		_ = t.Close()
		return nil, err
	}
	return r, nil
}

func newRenderer(cfg RendererConfig, t target, fonts text.FontSource) (*Renderer, error) {
	rt := newRuntime()
	if cfg.Styles != "" {
		data, err := os.ReadFile(cfg.Styles)
		if err != nil {
			return nil, fmt.Errorf("nefergui: styles: %w", err)
		}
		rt.styles = css.Compile(css.UA(), css.Parse(string(data)))
	}
	catalog, err := text.Load(fonts)
	if err != nil {
		return nil, fmt.Errorf("nefergui: fonts: %w", err)
	}
	if len(catalog.Faces) == 0 {
		return nil, errors.New("nefergui: no usable fonts")
	}
	rt.setTextEngine(text.NewEngine(catalog))
	ctx, cancel := context.WithCancel(context.Background())
	rt.pasteCtx, rt.pasteRootCancel = ctx, cancel
	if cfg.Clipboard != nil {
		rt.clipboard = asyncClipboard{cfg.Clipboard}
	}
	if cfg.IME != nil {
		rt.ime = cfg.IME
	}
	r := &Renderer{rt: rt, target: t, scale: 1, intercept: cfg.Intercept}
	rt.axisTime = r.eventTime
	if cfg.Intercept != nil {
		rt.interceptInput = r.interceptEvent
	}
	return r, nil
}

// Wake returns a channel signaled when work arrives from another goroutine
// (for example a finished paste); call Render after receiving. Safe from any goroutine.
func (r *Renderer) Wake() <-chan struct{} { return r.rt.wake }

// Deadline reports when the last frame wants another one without input, for
// example to show a tooltip after a hover delay. Arm a timer for it and call
// Render when it fires. Delayed visual effects can wait for the next input,
// but held input needs another frame: render when Input returns true and honor
// follow-up Wake or immediate Deadline signals. An elapsed deadline stays
// reported until Render builds a frame.
func (r *Renderer) Deadline() (time.Time, bool) {
	r.rt.mu.Lock()
	defer r.rt.mu.Unlock()
	return r.rt.deadline, !r.rt.deadline.IsZero()
}

// Pending reports that a built frame is waiting for the GPU (a buffer still
// being drawn, or a release wait not yet installed) rather than for the
// compositor. No event announces this: arm a short timer (for example 2 ms)
// and call Render again. It is false while every buffer belongs to the
// compositor; Released is the wake-up for that case.
func (r *Renderer) Pending() bool { return r.unsent && r.target.Waiting() }

// Resize sets the logical surface size and scale. Invalid values are ignored.
func (r *Renderer) Resize(width, height int, scale float64) {
	if r.closed || r.inHook {
		return
	}
	w, h := float64(width), float64(height)
	if width <= 0 || height <= 0 || !(scale > 0) || math.IsInf(scale, 0) {
		return
	}
	pw, ph := math.Ceil(w*scale-1e-9), math.Ceil(h*scale-1e-9)
	if pw > math.MaxInt32 || ph > math.MaxInt32 {
		return
	}
	if r.sized && r.w == w && r.h == h && r.scale == scale {
		return
	}
	r.sized, r.w, r.h, r.scale = true, w, h, scale
	r.pw, r.ph = int32(pw), int32(ph)
	r.target.Resize(r.pw, r.ph)
	r.rt.route(platformInput{Kind: "resize", Width: w, Height: h, Scale: scale})
}

// Invalidate requests a rebuild at the next Render.
func (r *Renderer) Invalidate() { r.rt.Redraw() }

// RescalePointer multiplies by factor the positions of waiting pointer
// events, their finger and continuous scroll deltas, and the last pointer
// position. Call it when the host changes the zoom it divides surface
// coordinates by, with factor old zoom / new zoom, before the Resize for
// that zoom, between renders on the renderer owner goroutine. Input after
// the call waits for the next layout commit (focus-out and reset still
// apply immediately). Waiting pointer events hit the same surface spot
// in the new layout. Wheel deltas count notches and stay. Press origins
// rescale; a press below the drag threshold keeps its four-pixel threshold
// in press space. Pane and column drags already in progress re-anchor at
// the current pointer and use the size supplied by the zoom commit. A
// scrollbar thumb drag re-anchors there too, using the committed scroll
// offset and track geometry. Point-anchored context menus keep their
// surface point; element-anchored menus follow their element. Flings keep
// their surface speed without changing the scroll offset. The next commit hit-tests
// a resting pointer's scrollbar again. A factor that is not positive and
// finite, a call from Intercept, or a closed Renderer does nothing.
func (r *Renderer) RescalePointer(factor float64) {
	if r.closed || r.inHook || !(factor > 0) || math.IsInf(factor, 0) || factor == 1 {
		return
	}
	r.rt.rescalePointer(factor)
}

// Focus requests keyboard focus at the next commit, including the current
// build's commit when called from a view. The last non-empty key, if it
// resolves, takes precedence over RequestFocus in the same commit. It matches keys as FocusWithin does and focuses the matched
// element or its first laid-out focusable descendant in Tab order, with
// :focus-visible. Unresolvable requests and targets outside the active dialog
// trap are dropped. Subsequent input waits for that commit. Focus-out and
// reset cancel pending requests. An empty key or
// a closed Renderer does nothing.
func (r *Renderer) Focus(key string) {
	if r.closed || key == "" {
		return
	}
	r.rt.mu.Lock()
	r.rt.focusKeyRequest = key
	r.rt.mu.Unlock()
	r.rt.Redraw()
}

// HoldInput keeps input waiting one commit longer: the input held when the
// build running the view commits, and input that arrives after it, waits for
// the build after that one, which the next Render runs. Call it from a view
// whose commit is not the state later input expects, for example when an
// activation switched documents and the new one is built only by the next
// frame. Each call holds for one commit; a build that fails or panics
// drops its view's request. Outside a view, or on a closed Renderer, it
// does nothing. Focus-out and reset do not cancel an installed hold: input
// after them waits for the next build too.
func (r *Renderer) HoldInput() {
	if r.closed || !r.rt.viewing { // the view runs on the owner goroutine, without the lock
		return
	}
	r.rt.mu.Lock()
	r.rt.holdInput = true
	r.rt.mu.Unlock()
}

// FocusWithin reports whether the keyboard focus is now on, or inside, an
// element keyed key: one built with Key(key), the root or a layer included,
// or one a control keys itself (a ListItem or TreeItem value, a TabPanel).
// Any element of the focus's ancestry matches, in any layer, so give the
// element a key no other one uses. Indexed rows ignore Key and never match;
// the empty key never matches.
//
// Unlike Rows.Focused, which reads the snapshot taken when the build starts,
// it sees live focus. In Intercept it sees the effects of earlier applied
// events, but not held input or uncommitted Focus and RequestFocus requests.
func (r *Renderer) FocusWithin(key string) bool {
	if r.closed || key == "" {
		return false
	}
	r.rt.mu.Lock()
	defer r.rt.mu.Unlock()
	return keyedWithin(r.rt.state.focus, key)
}

// HitWithin reports whether the frontmost hit at x, y (in logical surface
// pixels) is on or inside an element keyed key, matched as FocusWithin does.
// It hit-tests the last committed layout, ignoring pointer capture and input
// held for the next build. Use it in Intercept to detect a press in a keyed
// region before calling Focus on that region. It is safe to call from a view
// and returns false before the first Render or for an empty key.
func (r *Renderer) HitWithin(x, y float64, key string) bool {
	if r.closed || key == "" {
		return false
	}
	r.rt.mu.Lock()
	defer r.rt.mu.Unlock()
	e := r.rt.hit(x, y)
	return e != nil && keyedWithin(e.identity, key)
}

// VisibleHeight reports, from the last committed layout, the height of the
// element keyed key and how much of that height shows inside its clip and the
// window, rounded to device pixels as painting does: shown is 0 when no pixel
// of the element is visible and exactly height when no row of pixels is hidden.
// key is matched as FocusWithin does: the match holding the focus, else the
// first laid-out one in document order. It returns 0, 0 when no such element is
// laid out, such as one in a row or block that is not built, before the first
// Render, or for an empty key. A popup or dialog covering the element does not
// count, nor does opacity. Like HitWithin it is safe to call from a view and
// from Intercept.
func (r *Renderer) VisibleHeight(key string) (shown, height float64) {
	if r.closed || key == "" {
		return 0, 0
	}
	rt := r.rt
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.output.Tree == nil {
		return 0, 0
	}
	var id string
	for i := rt.state.focus; i != nil; i = i.parent {
		if matchesFocusKey(i, key) {
			if rt.outputIndex.find(rt.output.Tree, idKey(i)) != nil {
				id = idKey(i)
			}
			break
		}
	}
	if id == "" {
		e := rt.keyedLayoutElement(rt.committed, key)
		if e == nil {
			return 0, 0
		}
		id = idKey(e.identity)
	}
	scale := rt.outputScale
	if !(scale > 0) {
		scale = 1
	}
	window := pixelRect{x1: int(math.Ceil(rt.outputSize.W*scale - 1e-9)), y1: int(math.Ceil(rt.outputSize.H*scale - 1e-9))}
	n, clip := clipOf(rt.output.Tree, id, window, scale)
	if n == nil {
		return 0, 0
	}
	box := toPixels(n.Border, scale)
	if n.Cut {
		clip = clip.intersect(toPixels(layout.CutClip(n), scale)) // under a pinned box
	}
	seen := box.intersect(clip)
	switch {
	case seen.x1 <= seen.x0 || seen.y1 <= seen.y0:
		return 0, n.Border.H
	case seen.y1-seen.y0 == box.y1-box.y0:
		return n.Border.H, n.Border.H
	}
	return math.Min(n.Border.H, float64(seen.y1-seen.y0)/scale), n.Border.H
}

// pixelRect is a rectangle of device pixels, from (x0, y0) to (x1, y1).
type pixelRect struct{ x0, y0, x1, y1 int }

func toPixels(r layout.Rect, scale float64) pixelRect {
	x, y, w, h := layout.Physical(r, scale)
	return pixelRect{x, y, x + w, y + h}
}

func (r pixelRect) intersect(q pixelRect) pixelRect {
	return pixelRect{max(r.x0, q.x0), max(r.y0, q.y0), min(r.x1, q.x1), min(r.y1, q.y1)}
}

// clipOf finds the result id under n and the pixels of clip its ancestors leave
// it.
func clipOf(n *layout.Result, id string, clip pixelRect, scale float64) (*layout.Result, pixelRect) {
	if n.ID == id {
		return n, clip
	}
	if n.Clipped {
		clip = clip.intersect(toPixels(n.Clip, scale))
	}
	for _, c := range n.Children {
		if found, within := clipOf(c, id, clip, scale); found != nil {
			return found, within
		}
	}
	return nil, clip
}

// keyedWithin reports whether i or an ancestor is keyed key. A keyed root
// is not explicit.
func keyedWithin(i *identity, key string) bool {
	for ; i != nil; i = i.parent {
		if matchesFocusKey(i, key) {
			return true
		}
	}
	return false
}

func matchesFocusKey(i *identity, key string) bool {
	return i != nil && i.key == key && (i.explicit || i.parent == nil)
}

// Input routes one event and reports whether a redraw is needed.
func (r *Renderer) Input(ev *Input) bool {
	if ev == nil || r.closed || r.inHook {
		return false
	}
	in, ok := convertInput(ev)
	if !ok {
		return false
	}
	entry := heldInput{in: in, intercepted: r.intercept == nil}
	if r.intercept != nil {
		entry.pub = *ev
		entry.receipt = time.Now()
	} else {
		if in.Kind == "key" {
			entry.in.Key.Text = string(ev.Text)
		}
		switch in.Kind {
		case "axis", "press", "release":
			entry.pub.Time = ev.Time
			entry.receipt = time.Now()
		}
	}
	r.rt.routeEvent(entry)
	return !r.closed && r.inputNeedsFrame()
}

func (r *Renderer) interceptEvent(e heldInput) (heldInput, bool) {
	r.inputScratch = e.pub
	r.inHook = true
	defer func() { r.inputScratch = Input{}; r.inHook = false }()
	if r.intercept(&r.inputScratch) {
		return heldInput{}, false
	}
	in, ok := convertInput(&r.inputScratch)
	if !ok {
		return heldInput{}, false
	}
	if in.Kind == "key" {
		in.Key.Text = string(r.inputScratch.Text)
	}
	e.in, e.pub, e.intercepted = in, Input{Time: r.inputScratch.Time}, true
	return e, true
}

func (r *Renderer) inputNeedsFrame() bool {
	r.rt.mu.Lock()
	defer r.rt.mu.Unlock()
	return r.rt.redraw || len(r.rt.pending) > 0 || len(r.rt.held) > 0
}

func convertInput(ev *Input) (platformInput, bool) {
	switch ev.Kind {
	case InputReset:
		return platformInput{Kind: "reset"}, true
	case InputPointerMotion:
		return platformInput{Kind: "motion", X: ev.X, Y: ev.Y}, true
	case InputPointerPress:
		return platformInput{Kind: "press", X: ev.X, Y: ev.Y, Button: ev.Button, Mods: ev.Modifiers & heldMods}, true
	case InputPointerRelease:
		return platformInput{Kind: "release", X: ev.X, Y: ev.Y, Button: ev.Button}, true
	case InputPointerAxis:
		if ev.DX == 0 && ev.DY == 0 && ev.Value120X == 0 && ev.Value120Y == 0 && !ev.StopX && !ev.StopY {
			return platformInput{}, false
		}
		return platformInput{Kind: "axis", X: ev.X, Y: ev.Y, DX: ev.DX, DY: ev.DY, Source: ev.Source, Value120X: ev.Value120X, Value120Y: ev.Value120Y, StopX: ev.StopX, StopY: ev.StopY}, true
	case InputPointerLeave:
		return platformInput{Kind: "leave"}, true
	case InputFocusIn:
		return platformInput{Kind: "focus-in"}, true
	case InputFocusOut:
		return platformInput{Kind: "focus-out"}, true
	case InputKey:
		if modifierKeysym(ev.Keysym) {
			return platformInput{}, false // Modifiers carries modifier state
		}
		shift, ctrl := ev.Modifiers&ModShift != 0, ev.Modifiers&ModCtrl != 0
		key := keyEvent{Name: keysymName(ev.Keysym), Pressed: ev.Pressed, Repeat: ev.Repeat, Shift: shift, Ctrl: ctrl, Alt: ev.Modifiers&ModAlt != 0, Super: ev.Modifiers&ModSuper != 0}
		return platformInput{Kind: "key", Key: key, Shift: shift, Ctrl: ctrl}, true
	default:
		return platformInput{}, false
	}
}

// eventTime maps a platform timestamp to wall time. The anchor resets when
// the mapping lands in the future or more than eventClockSlack behind now
// (another clock origin, or a long idle).
func (r *Renderer) eventTime(ts time.Duration, now time.Time) time.Time {
	if ts == 0 {
		return now
	}
	if r.clockSet {
		at := r.clockAt.Add(ts - r.clockTS)
		if !at.After(now) && now.Sub(at) <= eventClockSlack {
			return at
		}
	}
	r.clockTS, r.clockAt, r.clockSet = ts, now, true
	return now
}

// eventClockSlack is how far behind now a mapped event time may lag.
const eventClockSlack = time.Second

// Render builds the view and, when something changed and a buffer is free,
// draws it. It returns false without touching the GPU when nothing changed, no
// buffer is available yet (call it again after Released) or before the first
// Resize. When it returns true, out describes the frame to present.
func (r *Renderer) Render[T any](out *Output, model *T, view func(*Frame, *T)) (bool, error) {
	if r.inHook {
		return false, nil
	}
	if r.closed {
		return false, errClosed
	}
	if out == nil || model == nil || view == nil {
		return false, errors.New("nefergui: nil output, model or view")
	}
	if !r.sized {
		return false, nil
	}
	if r.rt.Build(func(f *Frame) { view(f, model) }) {
		r.unsent = true
	}
	if r.closed || !r.unsent {
		return false, nil
	}
	ok, err := r.target.Draw(r.rt.output.Display, r.scale, &r.tout)
	if err != nil || !ok {
		return false, err
	}
	r.unsent = false
	r.export(out)
	return true, nil
}

// Measure returns the logical surface size, in pixels rounded up. It caps the
// natural width at maxWidth before rounding and measures height at that capped
// width. Non-editable text follows white-space; a non-editable, auto-width row
// text item with flex-shrink: 0 starts at max-content before width constraints
// apply. Use Measure to size a surface before creating it. The size includes
// the root's margins.
//
// The view is built in a temporary runtime that shares only this Renderer's
// styles and text engine. Those caches only grow during Measure: it does not
// age their entries, so a later Render finds its own entries intact. Hover,
// focus, scroll offsets, editor state, queued input, the Wake channel and the
// target are neither read nor changed, nothing is drawn, and the view sees no
// events.
//
// There is no surface yet, so the height is indefinite: inside the view
// Frame.Size reports an unbounded height (1<<20), and percentage height,
// min-height and max-height of the root are treated as auto, as for nested
// boxes, instead of resolving against that value. Lengths in pixels apply.
//
// Call it from the owner goroutine, before or after Resize, never from inside
// a view callback. It allocates and shapes text: use it when opening a
// surface, not on every frame. It returns an error when the Renderer is
// closed, model or view is nil, maxWidth is not a finite number above zero, or
// the view cannot be laid out (the layout error is wrapped). A view that
// declares no root measures 0 by 0.
func (r *Renderer) Measure[T any](model *T, view func(*Frame, *T), maxWidth float64) (width, height float64, err error) {
	if r.closed {
		return 0, 0, errClosed
	}
	if model == nil || view == nil {
		return 0, 0, errors.New("nefergui: nil model or view")
	}
	if math.IsNaN(maxWidth) || math.IsInf(maxWidth, 0) || maxWidth <= 0 {
		return 0, 0, errors.New("nefergui: Measure needs a finite maxWidth above zero")
	}
	const tall = 1 << 20
	tmp := &runtime{
		wake: make(chan struct{}, 1), styles: r.rt.styles, textEngine: r.rt.textEngine,
		width: maxWidth, height: tall, scale: 1, redraw: true,
		edits: make(map[string]*edit.State), measuring: true,
	}
	if !tmp.Build(func(f *Frame) { view(f, model) }) {
		if tmp.layoutErr != nil {
			return 0, 0, fmt.Errorf("nefergui: measure: %w", tmp.layoutErr)
		}
		return 0, 0, errors.New("nefergui: measure: could not build the view")
	}
	if tmp.committed == nil {
		return 0, 0, nil
	}
	root := tmp.layoutTree(tmp.committed)
	if root.Style != nil {
		st := layout.IndefiniteHeights(*root.Style)
		root.Style = &st
	}
	opts := layout.Options{Width: maxWidth, Height: tall, TextEngine: tmp.textEngine}
	natural, err := layout.Natural(root, opts)
	if err != nil {
		return 0, 0, fmt.Errorf("nefergui: measure: %w", err)
	}
	// Natural is a border box without margins, while the surface holds the
	// margin box: Layout subtracts the margins from the width it is given.
	var m layout.Edges
	if tmp.output.Tree != nil {
		m = tmp.output.Tree.Margin
	}
	w := math.Min(natural.W+math.Max(0, m.Left)+math.Max(0, m.Right), maxWidth)
	opts.Width = w
	out, err := layout.Layout(root, opts)
	if err != nil {
		return 0, 0, fmt.Errorf("nefergui: measure: %w", err)
	}
	if out.Tree == nil {
		return 0, 0, nil
	}
	tree := out.Tree
	h := tree.Border.Y + tree.Border.H + math.Max(0, tree.Margin.Bottom)
	return math.Ceil(w), math.Ceil(h), nil
}

// export copies the target's frame description into out and adds the parts
// derived from the UI: damage, cursor and the staged input region.
func (r *Renderer) export(out *Output) {
	t := &r.tout
	retired := append(out.Retired[:0], t.Retired...)
	damage := append(out.Damage[:0], Rect{Width: t.Width, Height: t.Height})
	rects := out.InputRects
	*out = Output{
		Buffer: t.Buffer, NewBuffer: t.NewBuffer, Retired: retired,
		Width: t.Width, Height: t.Height, FourCC: t.FourCC, Modifier: t.Modifier,
		Planes: t.Planes, PlaneCount: t.PlaneCount, Acquire: t.Acquire, Release: t.Release,
		NewTimelines: t.NewTimelines, AcquirePoint: t.AcquirePoint, ReleasePoint: t.ReleasePoint, ReleaseFD: t.ReleaseFD,
		Damage: damage, Cursor: cursorOf(r.rt.cursor()), InputRects: rects[:0],
	}
	rt := r.rt
	if !rt.inputStaged {
		return
	}
	rt.inputStaged = false
	// A region equal to the last reported one costs nothing.
	if r.haveRegion && r.regionNil == rt.inputNil && slices.Equal(r.region, rt.inputRects) {
		return
	}
	r.haveRegion, r.regionNil = true, rt.inputNil
	r.region = append(r.region[:0], rt.inputRects...)
	out.InputRectsChanged = true
	if rt.inputNil {
		out.InputRects = nil
		return
	}
	if out.InputRects == nil {
		out.InputRects = []Rect{}
	}
	out.InputRects = append(out.InputRects, rt.inputRects...)
}

func cursorOf(k css.Keyword) Cursor {
	switch k {
	case css.KeywordPointer:
		return CursorPointer
	case css.KeywordText:
		return CursorText
	case css.KeywordNotAllowed:
		return CursorNotAllowed
	case css.KeywordColResize:
		return CursorColResize
	case css.KeywordRowResize:
		return CursorRowResize
	}
	return CursorDefault
}

// Released must be called when the release eventfd of an Output buffer is
// readable. It lets the buffer be reused.
func (r *Renderer) Released(buffer uint64) error {
	if r.closed {
		return errClosed
	}
	return r.target.Released(buffer)
}

var errClosed = errors.New("nefergui: renderer closed")

// Close cancels pending pastes and frees the GPU resources. The Renderer is
// unusable afterwards.
func (r *Renderer) Close() error {
	if r.closed || r.inHook {
		return nil
	}
	r.closed = true
	r.rt.mu.Lock()
	r.rt.focusKeyRequest = ""
	clear(r.rt.held)
	r.rt.held = r.rt.held[:0]
	r.rt.mu.Unlock()
	r.rt.cancelPastes()
	return r.target.Close()
}

// xkb keysym values; internal/ui never imports an xkb library.
const (
	keysymSpace     = 0x0020
	keysymBackspace = 0xff08
	keysymTab       = 0xff09
	keysymReturn    = 0xff0d
	keysymEscape    = 0xff1b
	keysymHome      = 0xff50
	keysymLeft      = 0xff51
	keysymUp        = 0xff52
	keysymRight     = 0xff53
	keysymDown      = 0xff54
	keysymPageUp    = 0xff55
	keysymPageDown  = 0xff56
	keysymEnd       = 0xff57
	keysymKPEnter   = 0xff8d
	keysymISOLeft   = 0xfe20
	keysymDelete    = 0xffff
)

// keysymName maps a keysym to the name interaction.go dispatches on; other
// keysyms have no name because only their text matters.
func keysymName(sym uint32) string {
	switch sym {
	case keysymSpace:
		return "space"
	case keysymTab:
		return "tab"
	case keysymISOLeft:
		return "iso_left_tab"
	case keysymLeft:
		return "left"
	case keysymRight:
		return "right"
	case keysymUp:
		return "up"
	case keysymDown:
		return "down"
	case keysymHome:
		return "home"
	case keysymEnd:
		return "end"
	case keysymPageUp:
		return "page_up"
	case keysymPageDown:
		return "page_down"
	case keysymBackspace:
		return "backspace"
	case keysymDelete:
		return "delete"
	case 'a', 'A':
		return "a"
	case 'c', 'C':
		return "c"
	case 'x', 'X':
		return "x"
	case 'v', 'V':
		return "v"
	case 'z', 'Z':
		return "z"
	case 'y', 'Y':
		return "y"
	case keysymReturn:
		return "return"
	case keysymKPEnter:
		return "kp_enter"
	case keysymEscape:
		return "escape"
	}
	// Letters, digits and F1–F12 are named for shortcuts (Frame.Keys).
	switch {
	case sym >= keysymF1 && sym < keysymF1+12:
		return fNames[sym-keysymF1]
	case sym >= 'a' && sym <= 'z', sym >= '0' && sym <= '9':
		return asciiNames[sym]
	case sym >= 'A' && sym <= 'Z':
		return asciiNames[sym-'A'+'a']
	}
	return ""
}

// keysymF1 is XK_F1; F2–F12 follow it.
const keysymF1 = 0xffbe

var fNames = [12]string{"f1", "f2", "f3", "f4", "f5", "f6", "f7", "f8", "f9", "f10", "f11", "f12"}

// modifierKeysym reports Shift, Control, Caps/Shift Lock, Meta, Alt, Super,
// Hyper (XK_Shift_L..XK_Hyper_R), AltGr (ISO_Level3_Shift and friends) and
// Num Lock.
func modifierKeysym(sym uint32) bool {
	return sym >= 0xffe1 && sym <= 0xffee || sym >= 0xfe01 && sym <= 0xfe13 || sym == 0xff7e || sym == 0xff7f
}

// asciiNames holds the key name of each ASCII keysym, without allocating.
var asciiNames = func() (n [128]string) {
	for c := '0'; c <= 'z'; c++ {
		n[c] = string(c)
	}
	return
}()
