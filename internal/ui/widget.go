package ui

import "time"

// widgetState is the runtime state of one component, keyed by the idKey of
// the element that owns it. It lives while the owner is built every frame.
type widgetState struct {
	open              bool
	highlight         int // highlighted item index, -1 none
	count             int // items built this frame at this level
	sub               int // index of the item whose submenu is open, -1 none
	hoverItem         int // last item highlighted by the pointer, -1 none
	hoverAt           time.Time
	subHover          bool    // the pointer resting opened sub
	x, y              float64 // context menu point
	keyOpened         bool    // highlight the first or current item on open
	scrollHighlight   bool    // scroll the highlighted item into view after layout
	layerKey          string  // internal layer key, allocated once
	restore           *identity
	shown             bool   // dialog panel laid out and focused
	restoreSet        bool   // restore was captured on the first show
	seen              uint64 // last frame generation that used the state
	numDraft          string // Number: text bound to the editor
	numText           string // Number: formatted committed value, cached
	numShown          uint64 // Number: float bits numText was formatted from
	numStep           uint64 // Number: step bits numText was formatted with
	numFormatted      bool   // Number: numText is valid
	numEditing        bool   // Number: the input had focus last frame
	splitAtZoomAnchor bool   // ignore stationary input until the first post-zoom resize
	colAtZoomAnchor   bool
	splitStart        float64 // SplitPane: first pane size when the splitter press began
	colStart          float64 // Table: column width when the resizer press began
	splitSeq          uint64  // SplitPane: drag sequence splitStart was saved for
	colSeq            uint64  // Table: drag sequence colStart was saved for
}

// widget returns the state owned by owner, creating it on first use, and
// keeps it alive for this frame. An owner under a detached node gets a
// throwaway state.
func (f *Frame) widget(owner *element) *widgetState {
	if (Node{frame: f, element: owner}).inert() {
		// Detached nodes share one identity: never share their state.
		w := newWidgetState()
		w.seen = f.generation
		return w
	}
	key := idKey(owner.identity)
	w := f.owner.widgets[key]
	if w == nil {
		w = newWidgetState()
		if f.owner.widgets == nil {
			f.owner.widgets = make(map[string]*widgetState)
		}
		f.owner.widgets[key] = w
	}
	w.seen = f.generation
	return w
}

// wakeAt asks for a frame at t, without input. The earliest request wins.
// A time not after the frame time is ignored, so an expired request never
// forces a build on every loop.
func (f *Frame) wakeAt(t time.Time) {
	if !t.After(f.now) {
		return
	}
	if f.wake.IsZero() || t.Before(f.wake) {
		f.wake = t
	}
}

// newWidgetState returns a widget state with no highlighted, open or hovered
// item.
func newWidgetState() *widgetState {
	return &widgetState{highlight: -1, sub: -1, hoverItem: -1}
}
