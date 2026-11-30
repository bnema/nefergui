package ui

import (
	"testing"

	"bnema.dev/nefergui/internal/css"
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
	gap      time.Duration // between presses; 1 s unless set
	plain    bool          // rows hold text only, no Pressable
	hidden   bool          // the list is display:none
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
	style := "height:200px"
	if h.hidden {
		style = "display:none"
	}
	rows := f.Root().VirtualList(1000, 20, nil, Inline(style))
	h.press = rows.Press()
	clear(h.rowPress)
	h.button = false
	for i := rows.First(); i < rows.Last(); i++ {
		if h.plain {
			rows.Row(i).Text("row")
			continue
		}
		p, ev := rows.Row(i).Pressable(Inline("height:20px;width:300px;cursor:pointer"))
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
		gap := h.gap
		if gap == 0 {
			gap = time.Second
		}
		if in.Kind == "press" {
			h.at = h.at.Add(gap)
		}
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
	h.route(platformInput{Kind: "press", X: 100, Y: 50, Mods: ModShift})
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
	// Scroll far: the pressed row is no longer built. The wheel motion
	// runs on the wall clock; 200 frames are enough for it to pass row 1.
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
	if !h.press.DragEnded() || !h.press.Released() || h.press.Held() {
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

func TestRowsPressClickReleases(t *testing.T) {
	for _, plain := range []bool{false, true} {
		h := newRowsPress()
		h.plain = plain
		h.frame()
		h.route(platformInput{Kind: "motion", X: 100, Y: 50})
		h.route(platformInput{Kind: "press", X: 100, Y: 50, Mods: ModCtrl})
		h.frame()
		if !h.press.Pressed() || !h.press.Held() || h.press.Modifiers() != ModCtrl {
			t.Fatalf("plain %v press: %+v", plain, h.press)
		}
		h.route(platformInput{Kind: "release", X: 100, Y: 50})
		h.frame()
		if !h.press.Released() || h.press.DragEnded() || h.press.Held() || h.press.Modifiers() != ModCtrl {
			t.Fatalf("plain %v release: %+v", plain, h.press)
		}
		if x, y := h.press.Origin(); x != 100 || y != 50 {
			t.Fatalf("plain %v origin %v,%v", plain, x, y)
		}
		h.frame()
		if h.press.Released() || h.press.Modifiers() != 0 {
			t.Fatalf("plain %v release repeated: %+v", plain, h.press)
		}
	}
}

func TestRowsPressClickCounts(t *testing.T) {
	h := newRowsPress()
	h.plain, h.gap = true, 100*time.Millisecond
	h.frame()
	h.route(platformInput{Kind: "motion", X: 100, Y: 50})
	var clicks []int
	for range 4 {
		h.route(platformInput{Kind: "press", X: 100, Y: 50})
		h.frame()
		clicks = append(clicks, h.press.Clicks())
		h.route(platformInput{Kind: "release", X: 100, Y: 50})
		h.frame()
	}
	if clicks[0] != 1 || clicks[1] != 2 || clicks[2] != 3 || clicks[3] != 1 {
		t.Fatalf("clicks %v", clicks)
	}
}

func TestRowsPressInputReset(t *testing.T) {
	h := newRowsPress()
	h.route(platformInput{Kind: "motion", X: 100, Y: 30})
	h.route(platformInput{Kind: "press", X: 100, Y: 30})
	h.frame()
	// What Renderer.Input does for InputReset.
	h.route(platformInput{Kind: "leave"})
	h.route(platformInput{Kind: "focus-out"})
	h.frame()
	if !h.press.Released() || h.press.DragEnded() || h.press.Held() {
		t.Fatalf("reset: %+v", h.press)
	}
}

func TestRowsPressSecondaryPoint(t *testing.T) {
	h := newRowsPress()
	h.route(platformInput{Kind: "motion", X: 100, Y: 50})
	h.route(platformInput{Kind: "press", X: 100, Y: 50, Button: pointerSecondary, Mods: ModShift})
	h.route(platformInput{Kind: "motion", X: 150, Y: 70})
	h.frame()
	if x, y := h.press.Pointer(); !h.press.SecondaryPressed() || x != 100 || y != 50 || h.press.Modifiers() != ModShift {
		t.Fatalf("secondary at %v,%v: %+v", x, y, h.press)
	}
}

func TestTableRowsHaveNoPress(t *testing.T) {
	r := newRuntime()
	r.width, r.height = 400, 600
	var press PressEvent
	columns := []TableColumn{{Title: "a"}}
	view := func(f *Frame) {
		tb := f.Root().Table(columns, nil, 100, 20, nil, Inline("height:200px"))
		press = tb.rows.Press() // not public; guards that table bodies stay out
		for i := tb.First(); i < tb.Last(); i++ {
			tb.Row(i).Cell().Text("x")
		}
	}
	r.Build(view)
	r.Redraw()
	r.Build(view)
	r.route(platformInput{Kind: "motion", X: 20, Y: 60})
	r.route(platformInput{Kind: "press", X: 20, Y: 60, Button: pointerPrimary})
	r.Redraw()
	r.Build(view)
	if press.Pressed() || press.Held() {
		t.Fatalf("table row press reported: %+v", press)
	}
}

// TestRowsPressKeepsPointerOverScrollbar guards a list drag whose row
// scrolled out: the scrollbar must not take the pointer from it.
func TestRowsPressKeepsPointerOverScrollbar(t *testing.T) {
	h := newRowsPress()
	h.route(platformInput{Kind: "motion", X: 100, Y: 30})
	h.route(platformInput{Kind: "press", X: 100, Y: 30})
	h.route(platformInput{Kind: "motion", X: 100, Y: 90})
	h.frame()
	// The wheel motion runs on the wall clock; 200 frames pass row 1.
	h.route(platformInput{Kind: "axis", X: 100, Y: 90, DY: 5000})
	for range 200 {
		h.frame()
	}
	if _, built := h.rowPress[1]; built || h.r.state.capture != nil {
		t.Fatal("pressed row still captured")
	}
	list := h.r.output.Tree.Children[0]
	barX := list.Border.X + list.Border.W - 3
	h.route(platformInput{Kind: "motion", X: barX, Y: 90})
	h.frame()
	if x, _ := h.press.Pointer(); !h.press.Dragging() || x != barX || h.r.state.barHover.id != "" {
		t.Fatalf("bar took the drag: %+v bar %q", h.press, h.r.state.barHover.id)
	}
}

func TestRowsPressEndsWhenTheListIsHidden(t *testing.T) {
	for _, drag := range []bool{false, true} {
		h := newRowsPress()
		h.route(platformInput{Kind: "motion", X: 100, Y: 30})
		h.route(platformInput{Kind: "press", X: 100, Y: 30})
		if drag {
			h.route(platformInput{Kind: "motion", X: 100, Y: 90})
		}
		h.frame()
		h.hidden = true
		h.frame() // laid out without the list
		h.frame() // sees the ended press
		if !h.press.Released() || h.press.DragEnded() != drag || h.press.Held() {
			t.Fatalf("drag %v: %+v", drag, h.press)
		}
		h.frame()
		if h.press.Released() {
			t.Fatalf("drag %v: Released repeated", drag)
		}
	}
}

func TestRowsPressKeepsTheRowCursor(t *testing.T) {
	h := newRowsPress()
	h.route(platformInput{Kind: "motion", X: 100, Y: 30})
	h.frame()
	h.route(platformInput{Kind: "press", X: 100, Y: 30})
	h.route(platformInput{Kind: "motion", X: 100, Y: 90})
	h.frame()
	// The wheel motion runs on the wall clock; 200 frames pass row 1.
	h.route(platformInput{Kind: "axis", X: 100, Y: 90, DY: 5000})
	for range 200 {
		h.frame()
	}
	if h.r.state.capture != nil || !h.press.Held() {
		t.Fatal("expected a held list press without capture")
	}
	if c := h.r.cursor(); c != css.KeywordPointer {
		t.Fatalf("cursor %v, want the pressed row's pointer", c)
	}
}
