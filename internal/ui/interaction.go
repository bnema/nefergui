package ui

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/edit"
	"bnema.dev/nefergui/internal/layout"
	"bnema.dev/nefergui/internal/text"
)

// platformInput is the UI-loop port. Coordinates and viewport dimensions are
// logical pixels; the platform converts physical pointer coordinates once.
type platformInput struct {
	Kind                 string // motion, press, release, axis, leave, key, focus-in, focus-out, resize
	X, Y, DX, DY         float64
	Width, Height, Scale float64
	Key                  keyEvent
	Button               uint32 // evdev button code (BTN_LEFT is primary)
	Shift, Ctrl          bool
	Mods                 Modifiers // pointer presses: held Shift, Ctrl, Alt, Super (no lock bits)
	IME                  edit.IMEBatch
	Time                 time.Time // optional event timestamp; zero uses receipt time
	Source               AxisSource
	Value120X, Value120Y int32 // wheel notches in 1/120
	StopX, StopY         bool  // finger lifted on that axis
}

// keyEvent is the key part of a platformInput.
type keyEvent struct {
	Name, Text      string
	Pressed, Repeat bool
	Shift, Ctrl     bool
	Alt, Super      bool
}

const pointerPrimary uint32 = 0x110   // Linux BTN_LEFT
const pointerSecondary uint32 = 0x111 // Linux BTN_RIGHT

type interactionState struct {
	hover, capture, focus, space                          *identity
	pressHover                                            *identity // pressable owning the hovered element
	button                                                uint32
	down, visible, inside                                 bool
	x, y                                                  float64
	textClicks                                            clickRun    // primary presses on an input or textarea
	clicks                                                clickRun    // primary presses on a pressable: Clicks and DoubleActivated
	pressX, pressY                                        float64     // primary press point on a pressable
	dragged                                               bool        // the captured pressable passed the drag threshold
	pressSeq                                              uint64      // identifies a primary press or a re-anchored resize
	sampleResizeBaseline                                  bool        // sample the active resize baseline in the zoom build
	pressRebased                                          bool        // the active press has crossed a zoom
	dragSlop                                              float64     // initial drag threshold in the press coordinate space
	pressMods                                             Modifiers   // held modifiers at the last press (no lock bits)
	pressed                                               *identity   // pressable pressed since the last frame; no event, so no allocation
	released                                              *identity   // pressable whose primary press ended since the last frame
	pressList                                             *identity   // virtual list owning the primary press on one of its rows, until release
	pressCursor                                           css.Keyword // cursor of the pressed element, kept while a list drag outlives it
	listDragged                                           bool        // the press on pressList passed the drag threshold
	listPressed, listSecondary, listDragEnd, listReleased *identity   // virtual list edges, cleared once a frame takes them
	listEndX, listEndY                                    float64     // pointer at listDragEnd and listReleased
	listSecondaryX, listSecondaryY                        float64     // secondary press point
	hoverSince                                            time.Time   // when hover last changed
	tipHidden                                             *identity   // tooltip owner hidden by a press, until hover leaves it
	tipOwner                                              *identity   // tooltip owner of the hovered element; hoverSince restarts when it changes
	menuPending                                           menuPending // last highlight queued in the top menu, until it commits
	scroll                                                map[string]layout.Size
	motion                                                map[string]*scrollAxes // scroll animation by scroller ID
	barHover                                              scrollbarBar           // scrollbar zone under the pointer
	barDrag                                               scrollbarDrag          // thumb drag in progress
}

func (s *interactionState) flags(e *element) css.StateFlags {
	var flags css.StateFlags
	if e.typ == "menuitem" {
		// Pointer and keyboard share one highlight, painted after the view.
		if e.highlighted {
			flags |= css.Hover
		}
	} else if e.identity.same(s.hover) || (s.pressHover != nil && e.identity.same(s.pressHover)) {
		flags |= css.Hover
	}
	if (e.identity.same(s.capture) && s.down && s.button == pointerPrimary) || (s.space != nil && e.identity.same(s.space)) {
		flags |= css.Active
	}
	if e.identity.same(s.focus) {
		flags |= css.Focus
		if s.visible {
			flags |= css.FocusVisible
		}
	}
	if e.disabled {
		flags |= css.Disabled
	}
	if e.checked {
		flags |= css.Checked
	}
	return flags
}

// idKey is the stable string form of an identity path, computed once when
// the identity is built so identities stay immutable and safe to share.
func idKey(i *identity) string {
	if i == nil {
		return ""
	}
	if i.path == "" {
		return identityPath(i)
	}
	return i.path
}
func identityPath(i *identity) string {
	switch {
	case i.parent == nil:
		return "root"
	case i.internal:
		return idKey(i.parent) + "/i" + strconv.Itoa(len(i.key)) + ":" + i.key
	case i.layer && i.explicit:
		return idKey(i.parent) + "/lk" + strconv.Itoa(len(i.key)) + ":" + i.key
	case i.layer:
		return idKey(i.parent) + "/l" + strconv.Itoa(i.position)
	case i.indexed:
		return idKey(i.parent) + "/n" + strconv.Itoa(i.position)
	case i.explicit:
		return idKey(i.parent) + "/k" + strconv.Itoa(len(i.key)) + ":" + i.key
	default:
		return idKey(i.parent) + "/p" + strconv.Itoa(i.position) + ":" + strconv.Itoa(len(i.typ)) + ":" + i.typ
	}
}
func layoutKind(e *element) layout.Kind {
	if e.layer {
		return layout.Layer
	}
	switch e.typ {
	case "row":
		return layout.Row
	case "column":
		return layout.Column
	case "stack":
		return layout.Stack
	case "scroll", "virtuallist", "tablebody":
		return layout.Scroll
	// Labelled controls measure and paint their label like text.
	case "text", "heading", "input", "textarea", "button", "checkbox", "radio", "slider", "menuarrow", "switch", "progress", "tab", "stepper":
		return layout.Text
	case "image":
		return layout.Image
	default:
		return layout.Box
	}
}

// layoutTree fills the layout node embedded in each element. layout.Layout
// does not retain its input, so the nodes are rebuilt in place every call.
func (r *runtime) layoutTree(e *element) *layout.Node {
	n := &e.ln
	editor := e.typ == "input" || e.typ == "textarea"
	*n = layout.Node{ID: idKey(e.identity), Kind: layoutKind(e), Content: e.text, ImageSize: e.imageSize, Image: e.image, NoWrap: e.typ == "input", Children: n.Children[:0], Spans: textSpans(n.Spans[:0], e)}
	if e.computed != nil {
		n.Style = e.computed.Style
		if !editor && n.Kind == layout.Text {
			n.NoWrap = n.Style.WhiteSpace == css.KeywordNowrap
		}
	}
	n.Rect, n.HasRect = e.rect, e.hasRect
	n.FixedW, n.FixedH, n.HasFixedW, n.HasFixedH = e.fixedW, e.fixedH, e.hasFixedW, e.hasFixedH
	n.MinW = e.minW
	n.BlockScroller = e.typ == "virtuallist" && e.bstate != nil
	n.ViewportW, n.OffFlow = e.typ == "vlblock", e.parked
	if n.ViewportW && n.Style != nil && percentHeights(n.Style) {
		n.Style = withoutPercentHeights(n.Style)
	}
	n.PinRows, n.Pinned = scrollsRowsX(e), e.pinned
	n.Anchor, n.HasAnchor = e.anchor, e.hasAnchor
	n.NoHit = e.layerKind == layerTooltip
	if offset, ok := r.state.scroll[n.ID]; ok {
		n.ScrollX, n.ScrollY = offset.W, offset.H
	}
	if editor {
		// Editor clips are intrinsic even if the authored CSS leaves overflow visible.
		n.EditorScroll = true
	}
	for _, child := range e.children {
		n.Children = append(n.Children, r.layoutTree(child))
	}
	return n
}
func (r *runtime) lookup(id string) *element {
	var walk func(*element) *element
	walk = func(e *element) *element {
		if e == nil {
			return nil
		}
		if idKey(e.identity) == id {
			return e
		}
		for _, child := range e.children {
			if found := walk(child); found != nil {
				return found
			}
		}
		return nil
	}
	return walk(r.committed)
}
func (r *runtime) hit(x, y float64) *element { return r.lookup(layout.Hit(r.output.Tree, x, y)) }

// cursor is the CSS cursor of the element under the pointer, from the last
// committed styles. While a primary button is captured, the capturing element
// keeps its cursor even if the pointer leaves it (as when dragging a slider).
// auto and unknown values map to default.
func (r *runtime) cursor() css.Keyword {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.state.barDrag.bar.id != "" {
		return css.KeywordDefault
	}
	id := r.state.hover
	if r.state.down && r.state.capture != nil {
		id = r.state.capture // a capturing control keeps its cursor over bars
	} else if r.state.down && r.state.pressList != nil {
		if !r.state.inside {
			return css.KeywordDefault
		}
		return r.state.pressCursor // a list drag whose row scrolled out keeps the row's cursor
	} else if r.state.inside && r.state.barHover.id != "" {
		return css.KeywordDefault
	}
	if !r.state.inside || id == nil {
		return css.KeywordDefault
	}
	if e := r.lookup(idKey(id)); e != nil && e.computed != nil {
		return e.computed.Style.Cursor
	}
	return css.KeywordDefault
}
func focusable(e *element) bool {
	if e == nil || e.disabled {
		return false
	}
	switch e.typ {
	case "pressable", "columnheader", "splitter":
		return e.focusable
	case "select", "menubutton", "list", "virtuallist", "tree", "tablebody":
		return true
	case "button", "checkbox", "input", "radio", "slider", "textarea", "switch", "tab":
		return true
	}
	return false
}
func (r *runtime) focusOrder() []*element {
	var result []*element
	var walk func(*layout.Result)
	walk = func(n *layout.Result) {
		if n == nil {
			return
		}
		e := r.lookup(n.ID)
		if focusable(e) && (e.typ != "tab" || r.tabStop(e)) {
			result = append(result, e)
		}
		for _, child := range n.Children {
			walk(child)
		}
	}
	layers := r.visibleLayers()
	if k := dialogTrap(layers); k >= 0 {
		// A modal dialog traps traversal in itself and the layers above it.
		for _, l := range layers[k:] {
			walk(resultByID(r.output.Tree, idKey(l.identity)))
		}
		return result
	}
	walk(r.output.Tree)
	return result
}

// typable reports text an editor inserts: non-empty with no C0 control or
// DEL. Keys such as Escape carry a control character as their text.
func typable(text string) bool {
	if text == "" {
		return false
	}
	for _, c := range text {
		if c < 0x20 || c == 0x7f {
			return false
		}
	}
	return true
}

// inMenu reports whether e lies in a menu layer.
func inMenu(e *element) bool {
	for ; e != nil; e = e.parent {
		if e.typ == "layer" && e.layerKind == layerMenu {
			return true
		}
	}
	return false
}

func (r *runtime) setFocus(e *element, visible bool) bool {
	var id *identity
	if focusable(e) {
		id = e.identity
	}
	if r.state.focus.same(id) && (id == nil || r.state.visible == visible) {
		return false
	}
	if !r.state.focus.same(id) {
		r.state.space = nil // changing focus cancels a held Space
	}
	r.state.focus, r.state.visible = id, id != nil && visible
	return true
}
func (r *runtime) tab(reverse bool) bool {
	order := r.focusOrder()
	if len(order) == 0 {
		return r.setFocus(nil, false)
	}
	idx := -1
	for i, e := range order {
		if e.identity.same(r.state.focus) {
			idx = i
			break
		}
	}
	if reverse {
		if idx < 0 {
			idx = 0
		}
		idx = (idx - 1 + len(order)) % len(order)
	} else {
		idx = (idx + 1) % len(order)
	}
	return r.setFocus(order[idx], true)
}
func scrollable(e *element, n *layout.Result) bool {
	return n != nil && n.Clipped && scrollStyled(e)
}

// scrollStyled reports whether e scrolls when its layout clips: the
// layout-free half of scrollable.
func scrollStyled(e *element) bool {
	if e == nil || e.computed == nil {
		return false
	}
	st := e.computed.Style
	return e.typ == "scroll" || e.typ == "virtuallist" || e.typ == "tablebody" || st.OverflowX == css.KeywordScroll || st.OverflowX == css.KeywordAuto || st.OverflowY == css.KeywordScroll || st.OverflowY == css.KeywordAuto
}

// physicalToLogical is used only at the platform boundary, never for layout or Hit.
func physicalToLogical(x, y, scale float64) (float64, float64, bool) {
	if !validPoint(x, y) || !validPoint(scale, 0) || scale <= 0 {
		return 0, 0, false
	}
	return x / scale, y / scale, true
}

// pointerDelta ignores rounding noise from division versus multiplication on zoom.
func pointerDelta(at, from float64) float64 {
	delta := at - from
	if math.Abs(delta) <= 1e-12*math.Max(1, math.Max(math.Abs(at), math.Abs(from))) {
		return 0
	}
	return delta
}

func (s *interactionState) pastDragSlop(x, y float64) bool {
	distance := math.Hypot(x-s.pressX, y-s.pressY)
	if s.pressRebased {
		return pointerDelta(distance, s.dragSlop) > 0
	}
	return distance > 4
}

func validPoint(x, y float64) bool {
	return !math.IsNaN(x) && !math.IsNaN(y) && !math.IsInf(x, 0) && !math.IsInf(y, 0)
}

// heldInput carries the platform event and any public data needed for interception.
type heldInput struct {
	in          platformInput
	pub         Input // Text is owned while queued
	receipt     time.Time
	intercepted bool
}

// route applies one platform event, or holds it so each build sees at most
// one down and one up transition: a pointer press or Space pressed outside
// text fields is down, a pointer release or a Space release up, and Enter
// outside text fields both. Once one of a kind has been applied since the
// last build, the next of that kind and every later event wait in r.held, in
// order, and apply after the next build. An app-visible activation also ends
// the build's input. Resize and focus-out never wait; focus-out drops held
// events.
func (r *runtime) route(in platformInput) {
	r.routeEvent(heldInput{in: in, intercepted: true})
}

// admit is called with mu held. Before interception it only checks admission;
// afterward it accounts for the final event, including any rewrite.
func (r *runtime) admit(e heldInput, behind bool) bool {
	t := r.transitional(e.in)
	switch e.in.Kind {
	case "resize", "focus-out", "reset":
	default:
		if behind || r.waits(t) {
			return false
		}
	}
	if e.intercepted {
		r.transitions |= t
		if e.in.Kind == "focus-out" || e.in.Kind == "reset" {
			r.focusKeyRequest = ""
			clear(r.held)
			r.held = r.held[:0]
		}
	}
	return true
}

func (r *runtime) routeEvent(e heldInput) {
	if !e.intercepted && (e.in.Kind == "focus-out" || e.in.Kind == "reset") {
		cleanup := e
		cleanup.intercepted = true
		r.routeEvent(cleanup)
		r.interceptInput(e) // notification only, after mandatory cleanup
		return
	}
	r.mu.Lock()
	ok := r.admit(e, len(r.held) != 0)
	if ok && !e.intercepted {
		r.mu.Unlock()
		e, ok = r.interceptInput(e)
		if !ok {
			return
		}
		r.mu.Lock()
		ok = r.admit(e, len(r.held) != 0)
	}
	if !ok {
		if !e.intercepted {
			e.pub.Text = slices.Clone(e.pub.Text)
		}
		if e.receipt.IsZero() && (e.in.Kind == "press" || e.in.Kind == "release") {
			e.receipt = time.Now()
		}
		r.held = append(r.held, e)
	}
	r.mu.Unlock()
	if ok {
		r.applyEvent(e)
	}
}

func (r *runtime) applyEvent(e heldInput) {
	if e.in.Time.IsZero() && (e.in.Kind == "press" || e.in.Kind == "release") {
		e.in.Time = e.receipt
	}
	if e.in.Kind == "axis" && r.axisTime != nil && !e.receipt.IsZero() {
		e.in.Time = r.axisTime(e.pub.Time, e.receipt)
	}
	r.apply(e.in)
}

const (
	transitionDown uint8 = 1 << iota
	transitionUp
	transitionBarrier // subsequent input waits for a commit
)

// waits reports whether an event adding t must wait for the next build.
func (r *runtime) waits(t uint8) bool {
	return r.focusKeyRequest != "" || (r.transitions|r.buildingTransitions)&(transitionBarrier|t) != 0
}

// transitional reports the transition an event would add to the build. Text
// keys are none, so typing is not slowed.
func (r *runtime) transitional(in platformInput) uint8 {
	switch in.Kind {
	case "press": // a press while a button is down changes nothing
		if !r.state.down {
			return transitionDown
		}
	case "release": // only the release of the down button ends a click
		if r.state.down && in.Button == r.state.button {
			return transitionUp
		}
	case "key":
		if in.Key.Repeat {
			return 0
		}
		name := strings.ToLower(in.Key.Name)
		if name != "space" && (!in.Key.Pressed || (name != "return" && name != "kp_enter")) {
			return 0
		}
		e := r.lookup(idKey(r.state.focus))
		if e != nil && (e.typ == "input" || e.typ == "textarea") {
			return 0
		}
		switch {
		case name != "space":
			return transitionDown | transitionUp // Enter activates on its down
		case in.Key.Pressed:
			return transitionDown
		}
		return transitionUp
	}
	return 0
}

// rescalePointer moves held input, click anchors and the pointer into the
// new logical space. It scales press origins and preserves the four-pixel
// drag threshold in press space. Only pane and column drags already in
// progress re-anchor; thumb drags re-anchor too. Point-anchored context menus
// keep their surface point; element-anchored menus follow their element.
// Flings keep their surface speed without jumping the scroll offset.
func (r *runtime) rescalePointer(factor float64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.held {
		e := &r.held[i]
		switch e.in.Kind {
		case "motion", "press", "release", "axis", "leave":
			e.in.X, e.in.Y = e.in.X*factor, e.in.Y*factor
			if !e.intercepted { // the hook sees pub on replay
				e.pub.X, e.pub.Y = e.pub.X*factor, e.pub.Y*factor
			}
			// Wheel deltas count notches; the host divides finger and
			// continuous deltas by its zoom.
			if e.in.Kind == "axis" && e.in.Source != AxisSourceWheel && e.in.Source != AxisSourceWheelTilt {
				e.in.DX, e.in.DY = e.in.DX*factor, e.in.DY*factor
				if !e.intercepted {
					e.pub.DX, e.pub.DY = e.pub.DX*factor, e.pub.DY*factor
				}
			}
		}
	}
	// Context menu points live in widget state, on the renderer's owner goroutine.
	for _, w := range r.widgets {
		w.x, w.y = w.x*factor, w.y*factor // NaN still marks an element-anchored menu
	}
	s := &r.state
	for _, a := range s.motion {
		a.x.rescaleFling(factor)
		a.y.rescaleFling(factor)
	}
	s.x, s.y = s.x*factor, s.y*factor
	if d := &s.barDrag; d.bar.id != "" {
		d.from = s.x
		if d.bar.vertical {
			d.from = s.y
		}
		d.reanchor = true
		d.rebased = true
	}
	heldPress := s.down && s.button == pointerPrimary && (s.pressList != nil || s.capture != nil && pressLike(s.capture.typ))
	// The frame clears these edges when it takes the gesture snapshot.
	if heldPress || s.pressed != nil || s.released != nil || s.listPressed != nil || s.listReleased != nil {
		s.pressX, s.pressY = s.pressX*factor, s.pressY*factor
	}
	if heldPress {
		// Preserve the 4px threshold in the space where the press began.
		s.dragSlop *= factor
		s.pressRebased = true
	}
	if s.listReleased != nil {
		s.listEndX, s.listEndY = s.listEndX*factor, s.listEndY*factor
	}
	if s.listSecondary != nil {
		s.listSecondaryX, s.listSecondaryY = s.listSecondaryX*factor, s.listSecondaryY*factor
	}
	seq := s.pressSeq
	resize := heldPress && s.dragged && s.capture != nil && (s.capture.typ == "splitter" || s.capture.typ == "colresizer")
	if resize {
		s.pressX, s.pressY = s.x, s.y
		s.pressSeq++
		s.sampleResizeBaseline = true
	}
	n := 0
	for _, e := range r.pending {
		switch e.Kind {
		case "drag":
			// The zoom build's fresh resize baseline supersedes this motion.
			if resize && e.Seq == seq {
				continue
			}
			e.X, e.Y = e.X*factor, e.Y*factor
		case "drag-end", "double-activate", "secondary":
			e.X, e.Y = e.X*factor, e.Y*factor
		}
		r.pending[n] = e
		n++
	}
	clear(r.pending[n:])
	r.pending = r.pending[:n]
	s.clicks.x, s.clicks.y = s.clicks.x*factor, s.clicks.y*factor
	s.textClicks.x, s.textClicks.y = s.textClicks.x*factor, s.textClicks.y*factor
	r.rehitBar = true // the next commit hit-tests a resting pointer's scrollbar again
	// Input in the new space must not hit-test the old layout.
	r.transitions |= transitionBarrier
	r.redraw = true
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

// applyHeld routes held events after a build commits, against its tree,
// until one must wait again; the next build sees them. When it applied or
// still holds input, the deadline asks for that build now. Owner goroutine
// only, like route.
func (r *runtime) applyHeld() bool {
	r.mu.Lock()
	if len(r.held) == 0 {
		r.mu.Unlock()
		return false
	}
	n := 0
	locked := true
	defer func() {
		if !locked {
			r.mu.Lock()
		}
		rest := copy(r.held, r.held[min(n, len(r.held)):])
		clear(r.held[rest:])
		r.held = r.held[:rest]
		if now := time.Now(); r.deadline.IsZero() || r.deadline.After(now) {
			r.deadline = now
		}
		r.mu.Unlock()
	}()
	for n < len(r.held) {
		e := r.held[n]
		if !r.admit(e, false) {
			break
		}
		// Drop this event even if the hook or application panics. Only
		// a successful rewrite that must wait is put back at the head.
		n++
		if !e.intercepted {
			locked = false
			r.mu.Unlock()
			var ok bool
			e, ok = r.interceptInput(e)
			r.mu.Lock()
			locked = true
			if n > len(r.held) {
				break // the callback cleared the queue (for example via Close)
			}
			if !ok {
				continue
			}
			if !r.admit(e, false) {
				n--
				r.held[n] = e
				break
			}
		}
		locked = false
		r.mu.Unlock()
		r.applyEvent(e)
		r.mu.Lock()
		locked = true
	}
	return true
}

func (r *runtime) apply(in platformInput) {
	r.mu.Lock()
	defer r.mu.Unlock()
	queued := len(r.pending)
	changed := false
	s := &r.state
	queue := func(e *element, kind string) {
		if e != nil {
			r.pending = append(r.pending, inputEvent{Target: e.identity, Kind: kind})
			changed = true
		}
	}
	switch in.Kind {
	case "resize":
		if validPoint(in.Width, in.Height) && in.Width >= 0 && in.Height >= 0 && (r.width != in.Width || r.height != in.Height) {
			r.width, r.height = in.Width, in.Height
			changed = true
		}
		if in.Scale > 0 && !math.IsInf(in.Scale, 0) && !math.IsNaN(in.Scale) && r.scale != in.Scale {
			r.scale = in.Scale
			changed = true
		}
	case "focus-out", "reset":
		// Focus loss already includes the pointer-leave cleanup.
		if r.endBar() {
			changed = true // a drag cannot outlive the pointer focus
		}
		if s.dragged {
			if captured := r.lookup(idKey(s.capture)); captured != nil && pressLike(captured.typ) {
				r.pending = append(r.pending, inputEvent{Target: captured.identity, Kind: "drag-end", X: s.x, Y: s.y})
				changed = true
			}
			s.dragged = false
		}
		if s.down && s.button == pointerPrimary {
			r.endPress()
			changed = true
		}
		if s.inside || s.hover != nil || s.pressHover != nil || s.down || s.capture != nil || s.space != nil {
			s.inside = false
			s.hover = nil
			s.pressHover = nil
			r.hoverChanged(time.Now())
			s.capture = nil
			s.down = false
			s.space = nil
			changed = true
		}
		if r.setFocus(nil, false) {
			changed = true
		}
	case "focus-in": // keyboard focus returns only after an explicit traversal/click
	case "ime-done":
		if e := r.lookup(idKey(s.focus)); focusable(e) && (e.typ == "input" || e.typ == "textarea") {
			r.pending = append(r.pending, inputEvent{Target: e.identity, Kind: "ime-done", IME: in.IME})
			changed = true
		}
	case "leave":
		// A pointer leave is not a button release. Keep capture for the
		// matching release, but do not hit-test its stale coordinates. A
		// thumb drag ends: leave means the implicit grab is gone.
		if r.endBar() {
			changed = true
		}
		if s.inside || s.hover != nil || s.pressHover != nil {
			s.inside = false
			s.hover = nil
			s.pressHover = nil
			r.hoverChanged(time.Now())
			changed = true
		}
	case "motion", "press", "release", "axis":
		if !validPoint(in.X, in.Y) {
			break
		}
		// A release after leave must not turn stale in-surface coordinates
		// into a new hover or an activation.
		if in.Kind != "release" || s.inside {
			s.x, s.y = in.X, in.Y
			s.inside = true
		}
		// Scrollbars take the pointer before elements under them.
		if handled, redraw := r.barPointer(in); handled || redraw {
			if redraw {
				changed = true
			}
			if handled {
				break
			}
		}
		var target *element
		if s.inside {
			target = r.hit(in.X, in.Y)
		}
		var hover *identity
		if target != nil {
			hover = target.identity
		}
		moved := !s.hover.same(hover)
		if moved {
			s.hover = hover
			at := in.Time
			if at.IsZero() {
				at = time.Now()
			}
			r.hoverChanged(at)
			changed = true
		}
		if ph := pressHover(target); !s.pressHover.same(ph) {
			s.pressHover = ph
			changed = true
		}
		if r.pointerHighlight(interactive(target)) {
			changed = true
		}
		if moved && r.submenuRest(target) {
			changed = true
		}
		// Presses, capture and activation go to the owning control.
		hit := target // wheel scrolling bubbles from the deepest element
		target = interactive(target)
		if s.down && s.button == pointerPrimary && in.Kind == "motion" {
			if s.pressList != nil {
				if !s.listDragged && s.pastDragSlop(in.X, in.Y) {
					s.listDragged = true
					s.clicks.reset() // a drag is not part of a click run
				}
				if s.listDragged {
					changed = true // Rows.Press reports the pointer
				}
			}
			captured := r.lookup(idKey(s.capture))
			if captured != nil && pressLike(captured.typ) && !captured.disabled {
				if !s.dragged && s.pastDragSlop(in.X, in.Y) {
					s.dragged = true
					s.clicks.reset() // a drag is not part of a click run
				}
				if s.dragged {
					r.pending = append(r.pending, inputEvent{Target: captured.identity, Kind: "drag", X: in.X, Y: in.Y, Seq: s.pressSeq})
					changed = true
				}
			}
			if focusable(captured) && (captured.typ == "input" || captured.typ == "textarea") {
				r.pending = append(r.pending, inputEvent{Target: captured.identity, Kind: "edit-pointer", X: in.X, Y: in.Y, Shift: true})
				changed = true
			}
			if focusable(captured) && captured.typ == "slider" {
				r.pending = append(r.pending, inputEvent{Target: captured.identity, Kind: "slider-pointer", X: in.X, Track: resultByID(r.output.Tree, idKey(captured.identity)).Content})
				changed = true
			}
		}
		switch in.Kind {
		case "press":
			r.cancelScrolls(hit)
			s.tipHidden = r.tipOwner(s.hover) // a press hides the tooltip until the pointer leaves
			if !s.down && r.dismissOnPress(hit) {
				changed = true
			}
			if !s.down {
				if in.Button != pointerPrimary || target == nil || (target.typ != "input" && target.typ != "textarea") {
					s.textClicks.reset()
				}
				if pressable := target != nil && pressLike(target.typ) && !target.disabled; pressable && in.Button == pointerPrimary {
					at := in.Time
					if at.IsZero() {
						at = time.Now()
					}
					// Every second press of a run double-activates; Clicks
					// cycles 1, 2, 3.
					if s.clicks.press(target.identity, at, in.X, in.Y)%2 == 0 {
						r.pending = append(r.pending, inputEvent{Target: target.identity, Kind: "double-activate", X: in.X, Y: in.Y})
						if c := selectContainer(target); c != nil {
							r.pending = append(r.pending, inputEvent{Target: c.identity, Kind: "select", Op: opActivate, Text: target.value, Index: target.index})
						}
					}
					s.pressed = target.identity // the press edge, cleared once a frame takes it
					if l := rowList(target); l != nil {
						s.pressList, s.listPressed, s.listDragged = l.identity, l.identity, false // its origin is pressX, pressY
					}
					s.pressX, s.pressY, s.dragged, s.sampleResizeBaseline = in.X, in.Y, false, false
					s.pressSeq++
					s.dragSlop = 4
					s.pressRebased = false
				} else {
					s.clicks.reset()
					if l := rowList(target); l != nil && in.Button == pointerSecondary {
						s.listSecondary, s.listSecondaryX, s.listSecondaryY = l.identity, in.X, in.Y
					}
					if pressable && in.Button == pointerSecondary {
						r.pending = append(r.pending, inputEvent{Target: target.identity, Kind: "secondary", X: in.X, Y: in.Y})
					}
				}
				s.down = true
				s.pressMods = in.Mods & heldMods
				s.button = in.Button
				changed = true
				if target != nil {
					s.capture = target.identity
				}
				s.pressCursor = css.KeywordDefault
				if target != nil && target.computed != nil {
					s.pressCursor = target.computed.Style.Cursor
				}
				// A press inside a menu keeps focus on its trigger, so Down reopens it.
				// A Number stepper press keeps focus in its field, and a table
				// column resizer press, or one on a splitter out of the focus,
				// keeps the focus where it was.
				focusTarget := target
				if c := selectContainer(target); c != nil {
					focusTarget = c // a press on an item focuses its container
				} else if target != nil && target.typ == "treetoggle" && target.parent != nil {
					if c := treeOf(target.parent.parent); c != nil {
						focusTarget = c // a chevron press focuses its tree
					}
				}
				// A press on a non-focusable spot inside a modal dialog keeps the
				// focus, so the keyboard stays in the dialog.
				keep := false
				if in.Button == pointerPrimary && !focusable(focusTarget) {
					_, keep = r.inTrap(hit)
				}
				if in.Button == pointerPrimary && !keep && !inMenu(hit) && (target == nil || (target.typ != "stepper" && target.typ != "colresizer" && (target.typ != "splitter" || target.disabled || target.focusable))) && r.setFocus(focusTarget, false) {
					changed = true
				}
				if in.Button == pointerPrimary && focusable(target) && (target.typ == "input" || target.typ == "textarea") {
					at := in.Time
					if at.IsZero() {
						at = time.Now()
					}
					kind := "edit-pointer"
					if s.textClicks.press(target.identity, at, in.X, in.Y) > 1 {
						kind = "edit-word"
					}
					r.pending = append(r.pending, inputEvent{Target: target.identity, Kind: kind, X: in.X, Y: in.Y, Shift: in.Mods&ModShift != 0})
					changed = true
				}
				if in.Button == pointerPrimary && focusable(target) && target.typ == "slider" {
					r.pending = append(r.pending, inputEvent{Target: target.identity, Kind: "slider-pointer", X: in.X, Track: resultByID(r.output.Tree, idKey(target.identity)).Content})
					changed = true
				}
			}
		case "release":
			if s.down && in.Button == s.button {
				if s.button == pointerPrimary && s.dragged {
					if captured := r.lookup(idKey(s.capture)); captured != nil && pressLike(captured.typ) {
						r.pending = append(r.pending, inputEvent{Target: captured.identity, Kind: "drag-end", X: s.x, Y: s.y}) // after leave, the last inside point
					}
				} else if s.button == pointerPrimary {
					if captured := r.lookup(idKey(s.capture)); focusable(captured) && captured.typ == "slider" && s.inside {
						r.pending = append(r.pending, inputEvent{Target: captured.identity, Kind: "slider-pointer", X: in.X, Track: resultByID(r.output.Tree, idKey(captured.identity)).Content})
						changed = true
					}
					if captured := r.lookup(idKey(s.capture)); captured != nil && captured == target && resultByID(r.output.Tree, idKey(s.capture)) != nil && (focusable(captured) || (pressLike(captured.typ) && !captured.disabled)) {
						if captured.typ == "button" || captured.typ == "checkbox" || captured.typ == "radio" || captured.typ == "switch" || captured.typ == "tab" || pressLike(captured.typ) {
							if c := selectContainer(captured); c != nil {
								r.pending = append(r.pending, inputEvent{Target: c.identity, Kind: "select", Op: pressOp(s.pressMods), Text: captured.value, Index: captured.index})
							} else {
								queue(captured, "activate")
							}
						}
					}
				}
				if s.button == pointerPrimary {
					r.endPress()
				}
				s.down = false
				s.capture = nil
				s.dragged = false
				changed = true
			}
		case "axis":
			if !validPoint(in.DX, in.DY) {
				break
			}
			for e := hit; e != nil; e = e.parent {
				n := resultByID(r.output.Tree, idKey(e.identity))
				if !scrollable(e, n) {
					if e.layer {
						break // wheel input over a layer never reaches the root
					}
					continue
				}
				if r.axisScroll(e, n, in) {
					changed = true
				}
				break
			}
		}
	case "key":
		name := strings.ToLower(in.Key.Name)
		if name == "space" && !in.Key.Pressed {
			if s.space != nil {
				if e := r.lookup(idKey(s.space)); e != nil && e.identity.same(s.focus) && focusable(e) && resultByID(r.output.Tree, idKey(s.space)) != nil {
					queue(e, "activate")
					keyOpen(r.pending, e)
				}
				s.space = nil
				changed = true
			}
			break
		}
		if !in.Key.Pressed {
			break
		}
		if name == "escape" && !in.Key.Repeat && !r.composing(s.focus) {
			if top := r.topLayer(); top != nil {
				queue(top, "dismiss")
				s.space = nil
				break
			}
		}
		if top := r.topLayer(); top != nil && top.layerKind == layerMenu && len(top.children) > 0 && !r.composing(s.focus) {
			handled, queued := r.menuKey(top, name, in.Key.Repeat)
			if handled || queued {
				changed = true
			}
			if handled {
				break
			}
		}
		if e := r.lookup(idKey(s.focus)); (name == "down" || name == "up") && focusable(e) && (e.typ == "menubutton" || e.typ == "select") && resultByID(r.output.Tree, idKey(s.focus)) != nil {
			// A menu open on top took the key above, so this trigger is closed.
			r.pending = append(r.pending, inputEvent{Target: e.identity, Kind: "activate", Text: "key"})
			changed = true
			break
		}
		if e := r.lookup(idKey(s.focus)); focusable(e) && (e.typ == "input" || e.typ == "textarea" || e.typ == "slider") {
			if name == "tab" || name == "iso_left_tab" {
				if !in.Key.Repeat && r.tab(in.Shift || name == "iso_left_tab") {
					changed = true
				}
				break
			}
			if e.typ == "slider" {
				switch name {
				case "left", "right", "up", "down", "home", "end", "page_up", "page_down":
					queue(e, "slider-key")
					r.pending[len(r.pending)-1].Text = name
				default:
					if r.unconsumedKey(in.Key) { // shortcuts such as Ctrl+S reach the app
						changed = true
					}
				}
			} else if e.numeric && (name == "up" || name == "down" || name == "page_up" || name == "page_down") {
				r.pending = append(r.pending, inputEvent{Target: e.identity, Kind: "number-step", Text: name})
				changed = true
			} else if in.Ctrl && (name == "z" || name == "y") {
				// Key repeat may undo repeatedly; nothing is queued while composing.
				// Without Ctrl, z and y type text through the default case.
				if !r.composing(e.identity) {
					kind := "undo"
					if name == "y" || in.Shift {
						kind = "redo"
					}
					r.pending = append(r.pending, inputEvent{Target: e.identity, Kind: kind})
					changed = true
				}
			} else {
				switch name {
				case "left", "right", "up", "down", "home", "end", "backspace", "delete":
					r.pending = append(r.pending, inputEvent{Target: e.identity, Kind: "edit-key", Text: name, Ctrl: in.Ctrl, Shift: in.Shift})
					changed = true
				case "a", "c", "x", "v":
					if in.Ctrl && !in.Key.Repeat {
						r.pending = append(r.pending, inputEvent{Target: e.identity, Kind: "edit-key", Text: name, Ctrl: true, Shift: in.Shift})
						changed = true
					} else if !in.Ctrl && typable(in.Key.Text) && !r.composing(e.identity) {
						r.pending = append(r.pending, inputEvent{Target: e.identity, Kind: "text", Text: in.Key.Text})
						changed = true
					}
				case "escape":
					if r.composing(e.identity) {
						break
					}
					// Escape drops a keyboard focus ring; the app still sees the key.
					if !in.Key.Repeat && s.visible && r.setFocus(nil, false) {
						changed = true
					}
					if r.unconsumedKey(in.Key) {
						changed = true
					}
				case "return", "kp_enter":
					if e.typ == "textarea" && !in.Ctrl {
						if !r.composing(e.identity) {
							r.pending = append(r.pending, inputEvent{Target: e.identity, Kind: "text", Text: "\n"})
							changed = true
						}
					} else if !in.Key.Repeat && !r.composing(e.identity) {
						queue(e, "submit")
					}
				default:
					if r.composing(e.identity) {
						break
					}
					if typable(in.Key.Text) && !in.Ctrl {
						r.pending = append(r.pending, inputEvent{Target: e.identity, Kind: "text", Text: in.Key.Text})
						changed = true
					} else if r.unconsumedKey(in.Key) { // shortcuts such as Ctrl+S reach the app
						changed = true
					}
				}
			}
			break
		}
		if e := r.lookup(idKey(s.focus)); focusable(e) && e.typ == "splitter" {
			handled := false
			switch name {
			case "left", "right", "up", "down", "home", "end":
				r.pending = append(r.pending, inputEvent{Target: e.identity, Kind: "split-key", Text: name, Shift: in.Shift})
				changed, handled = true, true
			}
			if handled {
				break
			}
		}
		// A list without a selection leaves its keys to scrolling.
		if e := r.lookup(idKey(s.focus)); focusable(e) && (e.typ == "list" || e.typ == "virtuallist" || e.typ == "tree" || e.typ == "tablebody") && (e.listSel != nil || e.indexSel) {
			if selectKeyName(name, in.Ctrl) || (e.typ == "tree" && (name == "left" || name == "right")) {
				if in.Key.Repeat && (name == "return" || name == "kp_enter" || name == "space" || name == "a") {
					break // activate, select and select all once per press; navigation repeats
				}
				page := 0 // index containers page by their row height
				if e.typ == "list" || e.typ == "tree" {
					page = r.pageRows(e)
				}
				r.pending = append(r.pending, inputEvent{Target: e.identity, Kind: "select-key", Text: name, Shift: in.Shift, Ctrl: in.Ctrl, Index: page})
				// Navigation select-keys can repeat within a frame; explicit
				// activation and selection end the batch. Select-all can be
				// a no-op in single-select mode, but the mode can change
				// before the view handles this key.
				switch name {
				case "return", "kp_enter", "space":
					r.transitions |= transitionBarrier
				case "a":
					if in.Ctrl {
						r.transitions |= transitionBarrier
					}
				}
				changed = true
				break
			}
		}
		if e := r.lookup(idKey(s.focus)); focusable(e) && e.typ == "tab" {
			if next := r.tabSibling(e, name); next != nil {
				if next != e {
					queue(next, "activate")
					r.setFocus(next, true)
				}
				break
			}
		}
		if r.scrollKey(name, in) {
			changed = true
			break
		}
		unconsumed := false
		switch name {
		case "tab", "iso_left_tab":
			if !in.Key.Repeat && r.tab(in.Shift || name == "iso_left_tab") {
				changed = true
			}
		case "escape":
			if s.space != nil && !in.Key.Repeat {
				s.space = nil
				changed = true
			} else {
				// Escape drops a keyboard focus ring; the app still sees the key.
				if !in.Key.Repeat && s.visible && r.setFocus(nil, false) {
					changed = true
				}
				unconsumed = true
			}
		case "return", "kp_enter":
			if e := r.lookup(idKey(s.focus)); focusable(e) && resultByID(r.output.Tree, idKey(s.focus)) != nil && keyActivatable(e) {
				if !in.Key.Repeat {
					queue(e, "activate")
					keyOpen(r.pending, e)
				}
			} else {
				unconsumed = true
			}
		case "space":
			if e := r.lookup(idKey(s.focus)); focusable(e) && resultByID(r.output.Tree, idKey(s.focus)) != nil && keyActivatable(e) {
				if s.space == nil && !in.Key.Repeat {
					s.space = e.identity
					changed = true
				}
			} else {
				unconsumed = true
			}
		default:
			unconsumed = true
		}
		if unconsumed && r.unconsumedKey(in.Key) {
			changed = true
		}
	}
	// Inspect only events queued by this input, including those from helpers
	// such as menuKey and dismissLayers. Text, editing, drag, slider, and
	// split-key events do not end the batch. Select-keys are handled above.
	for _, ev := range r.pending[queued:] {
		switch ev.Kind {
		case "activate", "double-activate", "secondary":
			// SplitPane handles drag and resize keys, not these press actions.
			if e := r.lookup(idKey(ev.Target)); e != nil && e.typ != "splitter" {
				r.transitions |= transitionBarrier
			}
		case "select", "submit", "dismiss":
			r.transitions |= transitionBarrier
		}
	}
	if changed {
		r.redraw = true
	}
	if changed {
		select {
		case r.wake <- struct{}{}:
		default:
		}
	}
}
func resultByID(n *layout.Result, id string) *layout.Result {
	if n == nil {
		return nil
	}
	if n.ID == id {
		return n
	}
	for _, child := range n.Children {
		if found := resultByID(child, id); found != nil {
			return found
		}
	}
	return nil
}

// viewport and text engine are UI-loop inputs, never physical layout units.
func (r *runtime) setTextEngine(engine *text.Engine) {
	r.mu.Lock()
	r.textEngine = engine
	r.mu.Unlock()
	r.Redraw()
}

// composing reports an input-method composition in progress on the editor.
// Keys reaching wl_keyboard were not grabbed by the input method and are typed,
// except while a preedit is shown: a non-grabbing input method owns that text
// until it commits, so plain keys would interleave with the composition.
func (r *runtime) composing(id *identity) bool {
	editor := r.edits[idKey(id)]
	return editor != nil && editor.IMEActive() && editor.Preedit != ""
}

// rowList is the virtual list whose row owns a press target: a row itself
// or a Pressable inside one, without leaving the layer. Other interactive
// controls in rows keep their own events. Table rows are not included.
func rowList(target *element) *element {
	if target == nil || (target.typ != "vlrow" && target.typ != "pressable") {
		return nil
	}
	row := false
	for p := target; p != nil && !p.layer; p = p.parent {
		switch p.typ {
		case "vlrow":
			row = true
		case "virtuallist":
			if row {
				return p
			}
			return nil
		}
	}
	return nil
}

// endPress ends the primary press, on release, focus loss or input reset:
// the captured pressable and the list owning the press get a Released edge,
// and the list a DragEnded edge when it dragged. The row may no longer be
// built. Call it with r.mu held.
func (r *runtime) endPress() {
	s := &r.state
	if captured := r.lookup(idKey(s.capture)); captured != nil && pressLike(captured.typ) {
		s.released = captured.identity
	}
	if s.pressList == nil {
		return
	}
	s.listReleased, s.listEndX, s.listEndY = s.pressList, s.x, s.y
	if s.listDragged {
		s.listDragEnd = s.pressList
	}
	s.pressList, s.listDragged = nil, false
}

// heldMods are the modifier bits a press reports: no lock bits.
const heldMods = ModShift | ModCtrl | ModAlt | ModSuper

// Click runs: presses on the same target, each within clickInterval and
// clickSlop logical pixels of the previous one.
const (
	clickInterval = 500 * time.Millisecond
	clickSlop     = 4.0
)

// clickRun counts the presses of a click run.
type clickRun struct {
	at     time.Time
	x, y   float64
	target *identity
	n      int // presses in the run, from 1
}

// press records a press and returns its position in the run, from 1.
func (c *clickRun) press(target *identity, at time.Time, x, y float64) int {
	if c.target != nil && target.same(c.target) && at.Sub(c.at) >= 0 && at.Sub(c.at) <= clickInterval && math.Hypot(x-c.x, y-c.y) <= clickSlop {
		c.n++
	} else {
		c.n = 1
	}
	c.at, c.x, c.y, c.target = at, x, y, target
	return c.n
}

// reset ends the run: the next press starts a new one.
func (c *clickRun) reset() { c.target = nil }

// clicks is the Clicks value of the run: 1, 2, 3, then 1 again.
func (c *clickRun) clicks() int { return (c.n-1)%3 + 1 }
