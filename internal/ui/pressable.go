package ui

// PressEvent is an immutable snapshot of one pressable container's input
// for the current frame. A disabled pressable reports no events.
type PressEvent struct {
	activated, doubleActivated, secondary, hovered bool
	held, dragging, dragEnded, pressed, released   bool
	clicks                                         int
	mods                                           Modifiers
	x, y, originX, originY                         float64
}

// Held reports the primary button held after a press on the pressable.
func (e PressEvent) Held() bool { return e.held }

// Dragging reports a held pressable whose pointer moved more than 4 logical
// pixels from the press point, measured in the space the press began in.
func (e PressEvent) Dragging() bool { return e.dragging }

// DragEnded reports the end of a drag: release, focus loss or input reset.
// A drag never also activates.
func (e PressEvent) DragEnded() bool { return e.dragEnded }

// Released reports the end of a primary press: release, focus loss or input
// reset, after a click or a drag alike. DragEnded additionally tells a drag
// ended.
func (e PressEvent) Released() bool { return e.released }

// Origin is the press point while Held or when DragEnded or Released, else
// 0, 0.
func (e PressEvent) Origin() (x, y float64) { return e.originX, e.originY }

// DoubleActivated reports a second primary press on the pressable within
// 500 ms and 4 logical pixels of the previous one.
func (e PressEvent) DoubleActivated() bool { return e.doubleActivated }

// Pressed reports a primary press on the pressable this frame; Pointer is
// then the press point.
func (e PressEvent) Pressed() bool { return e.pressed }

// Clicks is the position of this frame's primary press in its sequence: 1,
// 2 or 3, each press within 500 ms and 4 logical pixels of the previous one
// on the same pressable; a fourth starts again at 1. A drag or another
// target resets the sequence. 0 when Pressed is false. DoubleActivated is
// separate: it restarts after each double press.
func (e PressEvent) Clicks() int { return e.clicks }

// Modifiers are the keys (Shift, Ctrl, Alt, Super; no lock bits) held at the
// press this event is about: reported while Pressed, Held, DragEnded,
// Released or SecondaryPressed, else 0. Keyboard activation reports none.
func (e PressEvent) Modifiers() Modifiers { return e.mods }

// SecondaryPressed reports a secondary (right) button press on the pressable.
func (e PressEvent) SecondaryPressed() bool { return e.secondary }

// Pointer is the logical position of the last pointer event delivered to the
// pressable this frame, else the last known pointer position.
func (e PressEvent) Pointer() (x, y float64) { return e.x, e.y }

// Activated reports a click released on the pressable, or Enter/Space while
// it holds keyboard focus.
func (e PressEvent) Activated() bool { return e.activated }

// Hovered reports the pointer over the pressable or any of its descendants
// that is not itself interactive.
func (e PressEvent) Hovered() bool { return e.hovered }

// Pressable adds a container that reacts to pointer and keyboard activation
// as a whole. Presses on non-interactive descendants (text, boxes) target the
// pressable; interactive descendants such as buttons keep their own events.
func (n Node) Pressable(options ...PressOption) (Node, PressEvent) {
	child := childOf(n, "pressable", "", options)
	if !child.valid() {
		return child, PressEvent{}
	}
	if child.element.disabled {
		return child, PressEvent{}
	}
	ev := PressEvent{
		activated: activated(child),
		hovered:   child.element.identity.same(child.frame.state.pressHover),
		x:         child.frame.state.x,
		y:         child.frame.state.y,
	}
	st := &child.frame.state
	ev.held = child.element.identity.same(st.capture) && st.down && st.button == pointerPrimary
	ev.dragging = ev.held && st.dragged
	if child.element.identity.same(st.pressed) {
		ev.pressed, ev.clicks = true, st.clicks.clicks()
		ev.x, ev.y = st.pressX, st.pressY
	}
	ev.released = child.element.identity.same(st.released)
	for _, in := range child.element.events {
		switch in.Kind {
		case "drag":
		case "drag-end":
			ev.dragEnded = true
		case "double-activate":
			ev.doubleActivated = true
		case "secondary":
			ev.secondary = true
		default:
			continue // keyboard activation carries no position
		}
		ev.x, ev.y = in.X, in.Y
	}
	if ev.held || ev.dragEnded || ev.released {
		ev.originX, ev.originY = st.pressX, st.pressY
	}
	if ev.pressed || ev.held || ev.dragEnded || ev.released || ev.secondary {
		ev.mods = st.pressMods
	}
	return child, ev
}

// interactive resolves a hit element to the control that owns pointer input:
// the nearest ancestor-or-self that is a focusable control type or a
// pressable, disabled or not, without leaving the layer holding e. It
// returns e when there is none.
func interactive(e *element) *element {
	for p := e; p != nil && !p.layer; p = p.parent {
		switch p.typ {
		case "button", "checkbox", "input", "radio", "slider", "textarea", "switch", "tab", "stepper", "pressable", "select", "menubutton", "menuitem", "splitter", "listitem", "list", "vlrow", "virtuallist", "tree", "treerow", "treetoggle", "tablebody", "tablerow", "columnheader", "colresizer":
			return p
		}
	}
	return e
}

// pressHover is the identity of the pressable owning a hit element, or nil.
func pressHover(hit *element) *identity {
	if t := interactive(hit); t != nil && pressLike(t.typ) {
		return t.identity
	}
	return nil
}

// pressLike reports element types that take presses like a Pressable:
// activation, double and secondary presses, drags and pressed hover.
func pressLike(typ string) bool {
	switch typ {
	case "pressable", "select", "menubutton", "menuitem", "stepper", "splitter", "listitem", "vlrow", "treerow", "treetoggle", "tablerow", "columnheader", "colresizer":
		return true
	}
	return false
}
