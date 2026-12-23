package ui

import (
	"context"
	"fmt"
	"sync"
	"time"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/edit"
	"bnema.dev/nefergui/internal/layout"
	"bnema.dev/nefergui/internal/text"
)

// inputEvent is routed against the last committed layout. Target is opaque.
type inputEvent struct {
	Target      *identity
	Kind        string
	Text        string
	Err         error
	Shift, Ctrl bool
	IME         edit.IMEBatch
	X, Y        float64     // pointer position in logical pixels
	Track       layout.Rect // committed slider content box
	Index       int         // "select": row of an index container; "select-key": page rows of a list or tree
	Op          selectOp    // "select": the selection operation
	Seq         uint64      // "drag": press or resize re-anchor sequence
}

// runtime serializes frame construction; Queue and Redraw may be called concurrently.
// Re-entrant or concurrent Build requests a follow-up redraw instead of waiting.
type runtime struct {
	lockedStep           func() // tests: runs while Build holds r.mu
	buildMu              sync.Mutex
	mu                   sync.Mutex
	pending              []inputEvent
	interceptInput       func(heldInput) (heldInput, bool)
	axisTime             func(time.Duration, time.Time) time.Time
	held                 []heldInput                // input waiting for the next build (see route)
	transitions          uint8                      // down/up transitions and activation barrier since the last build
	buildingTransitions  uint8                      // snapshot being consumed; guarded by mu
	focusKeyRequest      string                     // last Renderer.Focus request, guarded by mu
	holdInput            bool                       // Renderer.HoldInput: this build's commit keeps input waiting; guarded by mu
	rehitBar             bool                       // RescalePointer: the next commit recomputes a passive scrollbar hover; guarded by mu
	viewing              bool                       // the view callback runs; owner goroutine only
	layerScratch         []*element                 // visibleLayers storage, guarded by mu
	paintCmds            []layout.Command           // paintIndicators: deferred commands
	deferred             []deferredPaint            // paintIndicators: runs of paintCmds
	paintIndex           map[string]paintSpan       // paintIndicators: own commands by ID
	outputIndex          resultIndex                // results of r.output.Tree; guarded by mu
	viewIndex            resultIndex                // results of the frame's committed layout; view goroutine only
	dragScrolls          map[string]dragScrollState // Rows.DragScroll state by list ID; view goroutine only
	textReveals          map[string]textReveal      // pending Rows.RevealText by list ID; guarded by mu
	blockReveals         map[string]blockReveal     // pending Rows.RevealBlock by list ID; guarded by mu
	outputSize           layout.Size                // window size of r.output; guarded by mu
	outputScale          float64                    // device pixels per layout pixel of r.output; guarded by mu
	frameIndex           resultIndex                // results of the building frame's layout; build goroutine only
	paintResults         resultIndex                // paintIndicators: results of the new output
	wake                 chan struct{}
	generation           uint64
	committed            *element
	committedGen         uint64          // generation of the Build that produced committed
	frame                Frame           // reused every build; Node handles are fenced by generation
	arenas               [2]elementArena // one holds the committed tree, the other builds the next
	committedArena       int
	styles               *css.Engine
	output               layout.Output
	layouts              [2]layout.Arena // one holds output, the other builds the next
	outputArena          int
	state                interactionState
	width, height, scale float64
	textEngine           *text.Engine
	probeClasses         []string // TextWidth: scratch for its options; view goroutine only
	edits                map[string]*edit.State
	widgets              map[string]*widgetState // component state by owner idKey
	menus                []menuRef               // Frame.menus storage, reused every build
	dialogKeys           []string                // cached "#index" keys of unkeyed dialogs
	// deadline is the earliest wakeAt of the last committed frame; zero when
	// none. Build runs without input once it has passed.
	deadline              time.Time
	keys, keyBuf          []KeyPress             // unconsumed keys pending, and the storage the frame reports
	frameScroll           map[string]layout.Size // the frame's copy of state.scroll
	clipboard             edit.Clipboard
	pasteCtx              context.Context    // root of every paste; cancelled on Close
	pasteRootCancel       context.CancelFunc // cancels pasteCtx
	pasteCancel           context.CancelFunc // cancels the in-flight paste only
	pasteID               uint64
	ime                   edit.IME
	redraw                bool
	inputRects            []Rect
	inputNil, inputStaged bool
	// layoutErr is the error of the last layout that made Build fail, nil
	// after a layout that succeeded. Measure reports it.
	layoutErr error
	// measuring marks the temporary runtime of Renderer.Measure: it shares the
	// style and text caches of a Renderer, which only that Renderer's frames
	// may age.
	measuring bool
}

func newRuntime() *runtime {
	return &runtime{wake: make(chan struct{}, 1), styles: css.Compile(css.UA(), css.Sheet{}), width: 800, height: 600, scale: 1, edits: make(map[string]*edit.State), widgets: make(map[string]*widgetState)}
}
func (r *runtime) Queue(ev inputEvent) {
	if ev.Target == nil {
		return
	}
	r.mu.Lock()
	r.pending = append(r.pending, ev)
	r.mu.Unlock()
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

// Redraw requests a frame even without input; duplicate requests coalesce.
func (r *runtime) Redraw() {
	r.mu.Lock()
	r.redraw = true
	r.mu.Unlock()
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

// Target is a test-only committed-child-path helper; platform input uses route and Hit.
func (r *runtime) Target(path ...int) *identity {
	r.mu.Lock()
	defer r.mu.Unlock()
	e := r.committed
	for _, i := range path {
		if e == nil || i < 0 || i >= len(e.children) {
			return nil
		}
		e = e.children[i]
	}
	if e == nil {
		return nil
	}
	return e.identity
}

// Build drains all already queued input in one synchronous frame. A concurrent
// or re-entrant call never waits: it requests another frame and returns false.
// The owner completes its commit before the loop can build that next frame.
func (r *runtime) Build(view func(*Frame)) bool {
	if !r.buildMu.TryLock() {
		r.Redraw()
		return false
	}
	defer r.buildMu.Unlock()
	r.mu.Lock()
	// Discard the wake token for the batch we are about to process. New input
	// arriving during construction leaves its own wake token for the next build.
	select {
	case <-r.wake:
	default:
	}
	if len(r.pending) == 0 && len(r.held) == 0 && !r.redraw && r.generation != 0 && (r.deadline.IsZero() || time.Now().Before(r.deadline)) {
		r.mu.Unlock()
		return false
	}
	now := time.Now()
	scrolling := r.stepScrolls(now)
	events := r.pending
	r.pending = nil
	r.buildingTransitions, r.transitions = r.transitions, 0
	r.holdInput = false // only the view of the build that commits holds
	restoreTransitions := r.buildingTransitions != 0
	defer func() {
		if !restoreTransitions {
			return
		}
		// A failed build never releases input waiting for its commit.
		r.mu.Lock()
		r.transitions |= r.buildingTransitions
		r.buildingTransitions = 0
		r.mu.Unlock()
	}()
	keys := r.keys
	clear(r.keyBuf) // drop the strings the previous frame reported
	r.keys, r.keyBuf = r.keyBuf[:0], keys
	r.redraw = false
	r.generation++
	gen := r.generation
	previous := r.committed
	state := r.state
	r.state.pressed = nil // the press edge belongs to this frame
	r.state.released = nil
	r.state.listPressed, r.state.listSecondary, r.state.listDragEnd, r.state.listReleased = nil, nil, nil, nil
	// The view reads scroll offsets while input writes r.state.scroll: give
	// it a copy, reusing one map across frames.
	if r.frameScroll == nil {
		r.frameScroll = make(map[string]layout.Size, len(r.state.scroll))
	}
	clear(r.frameScroll)
	for k, v := range r.state.scroll {
		r.frameScroll[k] = v
	}
	state.scroll = r.frameScroll
	width, height, scale := r.width, r.height, r.scale
	r.mu.Unlock()
	// Build in the arena that does not hold the committed tree, which this
	// frame reads as previous. A frame that fails to commit leaves it as is.
	next := 1 - r.committedArena
	arena := &r.arenas[next]
	arena.reset()
	virtuals := r.frame.virtuals[:0] // reused across frames
	clear(r.frame.virtuals)
	splits := r.frame.splits[:0]
	clear(r.frame.splits)
	scrollReqs := r.frame.scrollReqs[:0]
	clear(r.frame.scrollReqs)
	cells := r.frame.cells[:0]
	clear(r.frame.cells)
	r.frame = Frame{virtuals: virtuals, splits: splits, scrollReqs: scrollReqs, cells: cells, keys: keys, arena: arena, layers: arena.layers[:0], width: width, height: height, scale: scale, menus: r.menus[:0], generation: gen, now: now, active: true, events: events, previous: previous, styles: r.styles, state: state, edits: r.edits, clipboard: r.clipboard, ime: r.ime, layout: r.output, owner: r}
	f := &r.frame
	r.frameIndex.reset()
	r.viewIndex.reset() // the layout arenas alternate: a root address may repeat with other contents
	locked := false     // r.mu is held by a commit step below
	defer func() {
		f.active = false
		if !r.measuring {
			r.styles.EndFrame()
			if r.textEngine != nil {
				r.textEngine.EndFrame()
			}
		}
		// A panicking view is not committed; the next build may retry.
		if recovered := recover(); recovered != nil {
			if locked {
				r.mu.Unlock() // Redraw locks r.mu
			}
			r.Redraw()
			panic(recovered)
		}
	}()
	func() {
		r.viewing = true
		defer func() { r.viewing = false }()
		view(f)
	}()
	f.buildTooltip()
	arena.layers = f.layers // keep the grown storage for reuse
	r.menus = f.menus
	f.paintHighlights()
	if f.root != nil {
		// Layers are always the trailing root children, in call order.
		f.root.children = append(f.root.children, f.layers...)
	}
	r.mu.Lock()
	locked = true
	if r.lockedStep != nil {
		r.lockedStep()
	}
	// State can change while the view runs. Schedule another frame instead of
	// overwriting that newer input with this frame's snapshot.
	r.layoutErr = nil
	if f.root != nil {
		f.refresh(f.root)
		drag := r.state.barDrag
		undo := r.commitVirtualScrolls(f.virtuals)
		input := r.layoutTree(f.root)
		// Lay out in the arena that does not hold r.output, which the view and
		// scrollCaret still read as the committed layout.
		nextLayout := 1 - r.outputArena
		opts := layout.Options{Width: r.width, Height: r.height, TextEngine: r.textEngine, Arena: &r.layouts[nextLayout]}
		out, err := layout.Layout(input, opts)
		if err != nil {
			r.restoreVirtualScrolls(undo, drag)
			r.layoutErr = err
			locked = false
			r.mu.Unlock()
			r.Redraw()
			return false
		}
		// Re-layout at most once after moving a focused caret into its editor
		// viewport; the offset is per frame identity and bounded by measured extent.
		// Reusing the arena is safe: out is not read after scrollCaret returns.
		var virtualChanged, viewportChanged bool
		undo, virtualChanged, viewportChanged = r.remapVirtualViewports(f, &out, undo)
		if viewportChanged {
			f.wake = f.now
		}
		widened := widenVirtualLists(f.virtuals, &out)
		shown := r.revealTexts(f.virtuals, &out)
		caret := r.scrollCaret(f.root, &out)
		highlight := r.scrollHighlights(f.menus, &out)
		if revealed := r.scrollReveals(f.reveals, &out); caret || highlight || revealed || virtualChanged || widened || shown {
			input = r.layoutTree(f.root)
			out, err = layout.Layout(input, opts)
			if err != nil {
				r.restoreVirtualScrolls(undo, drag)
				r.layoutErr = err
				locked = false
				r.mu.Unlock()
				r.Redraw()
				return false
			}
		}
		r.paintEditors(f.root, &out)
		r.paintIndicators(f.root, &out)
		opts.Arena.Keep(out.Display) // recycle the list grown by the decorations
		r.output, r.outputArena = out, nextLayout
		r.outputSize, r.outputScale = layout.Size{W: opts.Width, H: opts.Height}, scale
		r.outputIndex.reset()
	}
	r.committed, r.committedArena, r.committedGen = f.root, next, gen
	if r.output.Tree != nil && f.root != nil && r.virtualsShort(f.virtuals) {
		f.wake = f.now // the laid-out viewport needs rows that were not built
	}
	if r.output.Tree != nil && f.root != nil && r.commitSplits(f.splits) {
		f.wake = f.now // a split pane overflows the container it was laid out in
	}
	if r.output.Tree != nil && f.root != nil && r.cellsStale(f.cells) {
		f.wake = f.now // the view was given the area of an older layout
	}
	if r.applyScrollRequests(f.scrollReqs, f.now) {
		scrolling = true
	}
	if r.output.Tree != nil && f.root != nil && r.followScrollAims(f.virtuals, f.now) {
		scrolling = true
	}
	if scrolling {
		f.wake = f.now // frame-paced: the loop waits for the frame callback
	}
	r.deadline = f.wake
	for key, w := range r.widgets {
		if w.seen != gen {
			if w.restoreSet {
				r.restoreFocus(w)
			}
			delete(r.widgets, key)
		}
	}
	// Events mutate the model while the view runs, so elements declared before
	// the handling control painted the previous value. One follow-up frame,
	// without events, shows the settled state; it cannot schedule another.
	if len(events) > 0 {
		r.redraw = true
	}
	if id := r.state.focus; id != nil {
		e := r.lookup(idKey(id))
		if !focusable(e) || resultByID(r.output.Tree, idKey(id)) == nil {
			r.setFocus(nil, false)
			r.redraw = true
		} else {
			// The path can survive a root key change; its ancestry cannot.
			// Styles for this commit still use the old focus identity.
			if !id.same(e.identity) {
				r.redraw = true
			}
			r.state.focus = e.identity
		}
	}
	if r.trapFocus() {
		r.redraw = true
	}
	// Resolve both requests against the post-trap state without moving focus
	// until we know the winner. A losing request must not cancel armed Space
	// or affect the roving Tab stop used by the imperative request.
	var requested *element
	if key := r.focusKeyRequest; key != "" {
		r.focusKeyRequest = ""
		requested = r.resolveFocusKey(key)
		if requested == nil && debugDiagnostics {
			f.diagnostics = append(f.diagnostics, fmt.Sprintf("Focus(%q) has no laid-out focus target inside the active focus scope", key))
		}
	}
	if requested == nil && f.hasFocusReq {
		requested = r.focusRequest(r.output.Tree)
	}
	if requested != nil && r.setFocus(requested, true) {
		r.redraw = true
	}
	// Release every losing editor before enabling the winner: the IME port
	// represents one seat, not one port per editor. Never depend on map order.
	for id, editor := range r.edits {
		e := r.lookup(id)
		if e == nil || (e.typ != "input" && e.typ != "textarea") || !e.identity.same(r.state.focus) || e.disabled {
			editor.Blur(r.ime)
			if e == nil || (e.typ != "input" && e.typ != "textarea") {
				delete(r.edits, id)
			}
		}
	}
	if focused := r.lookup(idKey(r.state.focus)); focused != nil && (focused.typ == "input" || focused.typ == "textarea") && !focused.disabled {
		if editor := r.edits[idKey(focused.identity)]; editor != nil && !editor.IMEActive() && r.ime != nil {
			editor.Focus(r.ime, focused.password, focused.typ == "textarea")
		}
	}
	listAlive := r.state.pressList != nil && r.outputIndex.find(r.output.Tree, idKey(r.state.pressList)) != nil
	if r.state.capture != nil && resultByID(r.output.Tree, idKey(r.state.capture)) == nil {
		if r.state.down && r.state.button == pointerPrimary {
			r.state.released = r.state.capture // its press ends with it
		}
		r.state.capture = nil
		r.state.dragged = false // the dragged node is gone; nothing to deliver to
		// A row scrolled out of a list keeps the button held for Rows.Press.
		if !listAlive {
			r.state.down = false
		}
		r.redraw = true
	}
	if r.state.pressList != nil && !listAlive {
		r.endPress() // the list is gone or not laid out: Released, and DragEnded if it dragged
		r.state.down = r.state.down && r.state.capture != nil
		r.redraw = true
	}
	if r.state.space != nil && (resultByID(r.output.Tree, idKey(r.state.space)) == nil || !focusable(r.lookup(idKey(r.state.space)))) {
		r.state.space = nil
		r.redraw = true
	}
	if r.rehitBar {
		r.rehitBar = false
		s := &r.state
		if s.barDrag.bar.id == "" {
			var bar scrollbarBar
			if s.inside && (!s.down || s.capture == nil && s.pressList == nil) {
				bar, _, _ = r.barAt(s.x, s.y)
			}
			if s.barHover != bar {
				s.barHover = bar
				r.redraw = true
			}
			if bar.id != "" && (s.hover != nil || s.pressHover != nil) {
				// The widget under the bar is not hovered, as after a motion.
				s.hover, s.pressHover = nil, nil
				r.hoverChanged(time.Now())
				r.redraw = true
			}
		}
	}
	// A moving scroller would restyle its hover every frame; the frame it
	// settles re-hits once.
	if r.state.inside && !scrolling && r.state.barHover.id == "" {
		hit := r.hit(r.state.x, r.state.y)
		var id *identity
		if hit != nil {
			id = hit.identity
		}
		if !r.state.hover.same(id) {
			r.state.hover = id
			r.hoverChanged(time.Now())
			r.redraw = true
		} else if f.hasTooltip && !r.tipOwner(id).same(r.state.tipOwner) {
			r.hoverChanged(time.Now()) // a tooltip added under a resting pointer
			r.redraw = true
		}
		if ph := pressHover(hit); !r.state.pressHover.same(ph) {
			r.state.pressHover = ph
			r.redraw = true
		}
	}
	for key := range r.state.scroll {
		n := resultByID(r.output.Tree, key)
		e := r.lookup(key)
		if n == nil || (!scrollable(e, n) && (e == nil || (e.typ != "input" && e.typ != "textarea"))) {
			delete(r.state.scroll, key)
			delete(r.state.motion, key)
		} else {
			next := layout.Size{W: n.ScrollX, H: n.ScrollY}
			if a := r.state.motion[key]; a != nil {
				// Layout clamped the offset: move the motion there.
				old := r.state.scroll[key]
				if next.W != old.W {
					a.x.SetPos(next.W)
				}
				if next.H != old.H {
					aiming := a.y.aiming
					a.y.SetPos(next.H)
					a.y.aiming = aiming // the clamp is not the user's
				}
			}
			r.state.scroll[key] = next
		}
	}
	for key := range r.state.motion {
		if _, ok := r.state.scroll[key]; !ok {
			delete(r.state.motion, key)
		}
	}
	r.applyScrollJumps(f.scrollReqs)
	if len(r.blockReveals) > 0 && r.output.Tree != nil && f.root != nil && r.revealBlocks(f.virtuals) {
		r.deadline = f.now // the next frame shows, or measures, what moved
	}
	r.state.sampleResizeBaseline = false
	if d := &r.state.barDrag; d.reanchor {
		// The committed layout may have clamped the offset. Replay uses it.
		pos := r.state.scroll[d.bar.id]
		d.scroll = pos.W
		if d.bar.vertical {
			d.scroll = pos.H
		}
		d.reanchor = false
	}
	r.buildingTransitions = 0
	restoreTransitions = false
	if r.holdInput {
		// The barrier waits for the next build, which consumes it.
		r.holdInput = false
		r.transitions |= transitionBarrier
		r.redraw = true
	}
	follow := r.redraw
	locked = false
	r.mu.Unlock()
	if r.applyHeld() {
		follow = true
	}
	if follow {
		select {
		case r.wake <- struct{}{}:
		default:
		}
	}
	return true
}

// Wait blocks until input/redraw is available or the context is cancelled.
func (r *runtime) Wait(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-r.wake:
		return nil
	}
}

// focusRequest is the first laid-out, focusable element of the layout tree,
// in document order, built with RequestFocus(true), skipping elements outside
// an open modal dialog trap.
func (r *runtime) focusRequest(n *layout.Result) *element {
	if n == nil {
		return nil
	}
	if e := r.lookup(n.ID); e != nil && e.requestFocus && focusable(e) {
		if trapped, inside := r.inTrap(e); !trapped || inside {
			return e
		}
	}
	for _, ch := range n.Children {
		if e := r.focusRequest(ch); e != nil {
			return e
		}
	}
	return nil
}

// resolveFocusKey uses the newly committed tree and layout, with mu held.
func (r *runtime) resolveFocusKey(key string) *element {
	e := r.keyedLayoutElement(r.committed, key)
	if e == nil {
		return nil
	}
	if trapped, inside := r.inTrap(e); trapped && !inside {
		return nil
	}
	if focusable(e) {
		return e
	}
	return r.firstFocusDescendant(e)
}

func (r *runtime) keyedLayoutElement(e *element, key string) *element {
	if e == nil {
		return nil
	}
	if matchesFocusKey(e.identity, key) && r.outputIndex.find(r.output.Tree, idKey(e.identity)) != nil {
		return e
	}
	for _, child := range e.children {
		if match := r.keyedLayoutElement(child, key); match != nil {
			return match
		}
	}
	return nil
}

// firstFocusDescendant walks in document order, like Tab traversal, but
// stops at the first eligible descendant instead of collecting every stop.
func (r *runtime) firstFocusDescendant(e *element) *element {
	var tabStop *element
	for _, child := range e.children {
		if r.outputIndex.find(r.output.Tree, idKey(child.identity)) == nil {
			continue
		}
		if focusable(child) {
			if child.typ != "tab" {
				return child
			}
			if tabStop == nil {
				tabStop = r.rovingTabStop(child, r.outputIndex.find)
			}
			if tabStop == child {
				return child
			}
		}
		if next := r.firstFocusDescendant(child); next != nil {
			return next
		}
	}
	return nil
}
