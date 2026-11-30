package ui

import (
	"testing"
	"time"
)

// rowsPressHarness is a 1000-row VirtualList whose rows hold a Pressable,
// with a Button in row 0. It records the frame's Rows.Press, read before any
// Row call, and the row pressables' own events.
type rowsPressHarness struct {
	r        *runtime
	press    PressEvent
	rowPress map[int]PressEvent
	button   bool
	at       time.Time
}

func newRowsPress() *rowsPressHarness {
	h := &rowsPressHarness{r: newRuntime(), rowPress: map[int]PressEvent{}, at: time.Unix(100, 0)}
	h.r.width, h.r.height = 400, 600
	h.r.Build(h.view)
	h.r.Redraw()
	h.r.Build(h.view)
	return h
}

func (h *rowsPressHarness) view(f *Frame) {
	rows := f.Root().VirtualList(1000, 20, nil, Inline("height:200px"))
	h.press = rows.Press()
	clear(h.rowPress)
	h.button = false
	for i := rows.First(); i < rows.Last(); i++ {
		p, ev := rows.Row(i).Pressable(Inline("height:20px;width:300px"))
		h.rowPress[i] = ev
		if i == 0 {
			if p.Button("b", Inline("width:40px;height:20px")).Activated() {
				h.button = true
			}
		} else {
			p.Text("row")
		}
	}
}

func (h *rowsPressHarness) frame() { h.r.Redraw(); h.r.Build(h.view) }

func (h *rowsPressHarness) route(in platformInput) {
	if in.Kind == "press" || in.Kind == "release" {
		if in.Button == 0 {
			in.Button = pointerPrimary
		}
		h.at = h.at.Add(time.Second)
		in.Time = h.at
	}
	h.r.route(in)
}

func (h *rowsPressHarness) scroll() float64 {
	return h.r.state.scroll[idKey(h.r.committed.children[0].identity)].H
}

func TestRowsPressEdgeAndRowPressable(t *testing.T) {
	h := newRowsPress()
	h.route(platformInput{Kind: "motion", X: 100, Y: 50})
	h.route(platformInput{Kind: "press", X: 100, Y: 50, Shift: true})
	h.frame()
	if !h.press.Pressed() || h.press.Clicks() != 1 || !h.press.Held() || h.press.Modifiers() != ModShift {
		t.Fatalf("press: %+v", h.press)
	}
	if x, y := h.press.Pointer(); x != 100 || y != 50 {
		t.Fatalf("pointer %v,%v", x, y)
	}
	if !h.rowPress[2].Pressed() {
		t.Fatal("the row pressable lost its press")
	}
	h.route(platformInput{Kind: "release", X: 100, Y: 50})
	h.frame()
	if h.press.Pressed() || h.press.Held() || h.press.DragEnded() || h.press.Activated() {
		t.Fatalf("after release: %+v", h.press)
	}
	if !h.rowPress[2].Activated() {
		t.Fatal("the row pressable click did not activate")
	}
}

func TestRowsPressDragOutlivesTheRow(t *testing.T) {
	h := newRowsPress()
	h.route(platformInput{Kind: "motion", X: 100, Y: 30})
	h.route(platformInput{Kind: "press", X: 100, Y: 30})
	h.frame()
	h.route(platformInput{Kind: "motion", X: 100, Y: 90})
	h.frame()
	if !h.press.Dragging() {
		t.Fatalf("not dragging: %+v", h.press)
	}
	if x, y := h.press.Pointer(); x != 100 || y != 90 {
		t.Fatalf("pointer %v,%v", x, y)
	}
	if x, y := h.press.Origin(); x != 100 || y != 30 {
		t.Fatalf("origin %v,%v", x, y)
	}
	// Scroll far: the pressed row is no longer built.
	h.route(platformInput{Kind: "axis", X: 100, Y: 90, DY: 5000})
	for range 200 {
		h.frame()
	}
	if _, built := h.rowPress[1]; built || h.scroll() == 0 {
		t.Fatalf("row 1 still built, scroll %v", h.scroll())
	}
	h.route(platformInput{Kind: "motion", X: 100, Y: 120})
	h.frame()
	if !h.press.Dragging() {
		t.Fatalf("drag lost with its row: %+v", h.press)
	}
	h.route(platformInput{Kind: "release", X: 100, Y: 120})
	h.frame()
	if !h.press.DragEnded() || h.press.Held() {
		t.Fatalf("release: %+v", h.press)
	}
	if x, y := h.press.Pointer(); x != 100 || y != 120 {
		t.Fatalf("end pointer %v,%v", x, y)
	}
	h.frame()
	if h.press.DragEnded() || h.press.Held() || h.press.Dragging() {
		t.Fatalf("drag end repeated: %+v", h.press)
	}
}

func TestRowsPressFocusOutEndsDrag(t *testing.T) {
	h := newRowsPress()
	h.route(platformInput{Kind: "motion", X: 100, Y: 30})
	h.route(platformInput{Kind: "press", X: 100, Y: 30})
	h.route(platformInput{Kind: "motion", X: 100, Y: 80})
	h.frame()
	if !h.press.Dragging() {
		t.Fatal("not dragging")
	}
	h.route(platformInput{Kind: "focus-out"})
	h.frame()
	if !h.press.DragEnded() || h.press.Held() {
		t.Fatalf("focus-out: %+v", h.press)
	}
	h.frame()
	if h.press.DragEnded() {
		t.Fatal("drag end repeated")
	}
}

func TestRowsPressIgnoresButtonsAndReportsSecondary(t *testing.T) {
	h := newRowsPress()
	h.route(platformInput{Kind: "motion", X: 10, Y: 10}) // row 0's button
	h.route(platformInput{Kind: "press", X: 10, Y: 10})
	h.frame()
	if h.press.Pressed() || h.press.Held() {
		t.Fatalf("button press reached Rows.Press: %+v", h.press)
	}
	h.route(platformInput{Kind: "release", X: 10, Y: 10})
	h.frame()
	if !h.button {
		t.Fatal("button not clicked")
	}
	h.route(platformInput{Kind: "motion", X: 100, Y: 50})
	h.route(platformInput{Kind: "press", X: 100, Y: 50, Button: pointerSecondary})
	h.frame()
	if !h.press.SecondaryPressed() || h.press.Pressed() || h.press.Held() {
		t.Fatalf("secondary: %+v", h.press)
	}
	h.route(platformInput{Kind: "release", X: 100, Y: 50, Button: pointerSecondary})
	h.frame()
	if h.press.SecondaryPressed() {
		t.Fatal("secondary edge repeated")
	}
}
