package ui

import (
	"slices"
	"testing"
	"time"

	"bnema.dev/nefergui/internal/css"
)

const pressableCSS = `pressable{width:200px;height:40px} text,button{display:block;width:50px;height:20px}`

func pressRuntime(extra string) *runtime {
	r := newRuntime()
	r.styles = css.Compile(css.UA(), css.Parse(pressableCSS+extra))
	return r
}

// testClock is the fixed event clock of test presses. tick advances it by one
// second, so consecutive helper presses never form a double press, unless
// soon made the next tick follow within the double press window.
var (
	testClock = time.Unix(1000, 0)
	tickSoon  bool
)

func tick() time.Time {
	gap := time.Second
	if tickSoon {
		gap, tickSoon = 10*time.Millisecond, false
	}
	testClock = testClock.Add(gap)
	return testClock
}

// soon makes the next tick a double press of the previous one.
func soon() { tickSoon = true }

// click presses and releases the primary button at x, y, building after each.
func click(r *runtime, view func(*Frame), x, y float64) {
	at := tick()
	r.route(platformInput{Kind: "press", Button: pointerPrimary, X: x, Y: y, Time: at})
	r.Build(view)
	r.route(platformInput{Kind: "release", Button: pointerPrimary, X: x, Y: y, Time: at})
	r.Build(view)
}

func TestPressableActivatesFromChild(t *testing.T) {
	r := pressRuntime("")
	var rowHits, buttonHits int
	view := func(f *Frame) {
		row, ev := f.Root().Pressable(Key("row"))
		row.Text("label")
		if row.Button("go", Key("go")).Activated() {
			buttonHits++
		}
		if ev.Activated() {
			rowHits++
		}
	}
	r.Build(view)
	row := r.output.Tree.Children[0]
	text, button := row.Children[0].Border, row.Children[1].Border
	click(r, view, text.X+1, text.Y+1)
	if rowHits != 1 || buttonHits != 0 {
		t.Fatalf("text click: row %d button %d", rowHits, buttonHits)
	}
	click(r, view, button.X+1, button.Y+1)
	if rowHits != 1 || buttonHits != 1 {
		t.Fatalf("button click: row %d button %d", rowHits, buttonHits)
	}
	// Releasing outside the pressable does not activate it.
	r.route(platformInput{Kind: "press", Button: pointerPrimary, X: text.X + 1, Y: text.Y + 1, Time: tick()})
	r.Build(view)
	r.route(platformInput{Kind: "release", Button: pointerPrimary, X: 500, Y: 500})
	r.Build(view)
	if rowHits != 1 {
		t.Fatalf("release outside activated: %d", rowHits)
	}
}

func TestPressableHover(t *testing.T) {
	r := pressRuntime(`pressable:hover{background:red}`)
	var hovered bool
	view := func(f *Frame) {
		row, ev := f.Root().Pressable(Key("row"))
		row.Text("label")
		hovered = ev.Hovered()
	}
	r.Build(view)
	text := r.output.Tree.Children[0].Children[0].Border
	r.route(platformInput{Kind: "motion", X: text.X + 1, Y: text.Y + 1})
	r.Build(view)
	if !hovered || r.committed.children[0].computed.Style.BackgroundColor.R != 1 {
		t.Fatalf("hover child: hovered %v", hovered)
	}
	if !r.state.hover.same(r.committed.children[0].children[0].identity) {
		t.Fatal("hover must stay the deepest element")
	}
	r.route(platformInput{Kind: "leave"})
	r.Build(view)
	if hovered || r.committed.children[0].computed.Style.BackgroundColor.R == 1 {
		t.Fatal("hover after leave")
	}
}

func TestPressableFocus(t *testing.T) {
	r := pressRuntime("")
	focusable := false
	var hits int
	view := func(f *Frame) {
		root := f.Root()
		root.Button("first", Key("first"))
		row, ev := root.Pressable(Key("row"), Focusable(focusable))
		row.Text("label")
		if ev.Activated() {
			hits++
		}
	}
	r.Build(view)
	tab := platformInput{Kind: "key", Key: keyEvent{Name: "Tab", Pressed: true}}
	r.route(tab)
	r.Build(view)
	r.route(tab)
	r.Build(view)
	if !r.state.focus.same(r.committed.children[0].identity) {
		t.Fatal("default pressable must be skipped by Tab")
	}
	focusable = true
	r.Redraw()
	r.Build(view)
	r.route(tab)
	r.Build(view)
	if !r.state.focus.same(r.committed.children[1].identity) {
		t.Fatal("Focusable(true) pressable not reached by Tab")
	}
	r.route(platformInput{Kind: "key", Key: keyEvent{Name: "Return", Pressed: true}})
	r.Build(view)
	if hits != 1 {
		t.Fatalf("Return: %d", hits)
	}
	r.route(platformInput{Kind: "key", Key: keyEvent{Name: "space", Pressed: true}})
	r.Build(view)
	r.route(platformInput{Kind: "key", Key: keyEvent{Name: "space"}})
	r.Build(view)
	if hits != 2 {
		t.Fatalf("Space: %d", hits)
	}
}

func TestPressableDisabled(t *testing.T) {
	r := pressRuntime("")
	var activatedN, hoveredN int
	view := func(f *Frame) {
		row, ev := f.Root().Pressable(Key("row"), Disabled(true), Focusable(true))
		row.Text("label")
		if ev.Activated() {
			activatedN++
		}
		if ev.Hovered() {
			hoveredN++
		}
	}
	r.Build(view)
	text := r.output.Tree.Children[0].Children[0].Border
	r.route(platformInput{Kind: "motion", X: text.X + 1, Y: text.Y + 1})
	r.Build(view)
	click(r, view, text.X+1, text.Y+1)
	r.route(platformInput{Kind: "key", Key: keyEvent{Name: "Tab", Pressed: true}})
	r.Build(view)
	if activatedN != 0 || hoveredN != 0 || r.state.focus != nil {
		t.Fatalf("disabled events: activated %d hovered %d focus %v", activatedN, hoveredN, r.state.focus)
	}
	if got := r.committed.children[0].computed.Style.Cursor; got != css.KeywordNotAllowed {
		t.Fatalf("cursor %v", got)
	}
}

func TestPressableDoublePress(t *testing.T) {
	r := pressRuntime("")
	var doubled bool
	view := func(f *Frame) {
		root := f.Root()
		row, ev := root.Pressable(Key("row"))
		row.Text("label")
		root.Text("other", Key("other"))
		doubled = ev.DoubleActivated()
	}
	r.Build(view)
	b := r.output.Tree.Children[0].Border
	other := r.output.Tree.Children[1].Border
	t0 := time.Unix(100, 0)
	press := func(x, y float64, at time.Duration) bool {
		r.route(platformInput{Kind: "press", Button: pointerPrimary, X: x, Y: y, Time: t0.Add(at)})
		r.Build(view)
		got := doubled
		r.route(platformInput{Kind: "release", Button: pointerPrimary, X: x, Y: y, Time: t0.Add(at)})
		r.Build(view)
		return got
	}
	x, y := b.X+10, b.Y+10
	if press(x, y, 0) || !press(x+2, y, 300*time.Millisecond) {
		t.Fatal("300 ms / 2 px must double-press")
	}
	t0 = t0.Add(10 * time.Second)
	if press(x, y, 0) || press(x, y, 600*time.Millisecond) {
		t.Fatal("600 ms must not double-press")
	}
	t0 = t0.Add(10 * time.Second)
	if press(x, y, 0) || press(x+5, y, 100*time.Millisecond) {
		t.Fatal("5 px must not double-press")
	}
	t0 = t0.Add(10 * time.Second)
	press(x, y, 0)
	press(other.X+1, other.Y+1, 100*time.Millisecond)
	if press(x, y, 200*time.Millisecond) {
		t.Fatal("a press elsewhere must reset the sequence")
	}
}

func TestPressableSecondaryPress(t *testing.T) {
	r := pressRuntime("")
	var ev PressEvent
	view := func(f *Frame) {
		root := f.Root()
		root.Button("first", Key("first"))
		row, e := root.Pressable(Key("row"), Focusable(true))
		row.Text("label")
		ev = e
	}
	r.Build(view)
	r.route(platformInput{Kind: "key", Key: keyEvent{Name: "Tab", Pressed: true}})
	r.Build(view)
	focus := r.state.focus
	b := r.output.Tree.Children[1].Children[0].Border
	x, y := b.X+3, b.Y+4
	r.route(platformInput{Kind: "press", Button: pointerSecondary, X: x, Y: y, Time: tick()})
	r.Build(view)
	if px, py := ev.Pointer(); !ev.SecondaryPressed() || px != x || py != y {
		t.Fatalf("secondary %v at %v,%v", ev.SecondaryPressed(), px, py)
	}
	r.route(platformInput{Kind: "release", Button: pointerSecondary, X: x, Y: y})
	r.Build(view)
	if ev.Activated() || ev.SecondaryPressed() || !r.state.focus.same(focus) {
		t.Fatal("secondary press must not activate or move focus")
	}
}

func dragView(ev *PressEvent, show *bool) func(*Frame) {
	return func(f *Frame) {
		root := f.Root()
		if show == nil || *show {
			row, e := root.Pressable(Key("row"))
			row.Text("label")
			*ev = e
		} else {
			*ev = PressEvent{}
		}
	}
}

func TestPressableDragThreshold(t *testing.T) {
	r := pressRuntime("")
	var ev PressEvent
	view := dragView(&ev, nil)
	r.Build(view)
	b := r.output.Tree.Children[0].Border
	x, y := b.X+10, b.Y+10
	r.route(platformInput{Kind: "press", Button: pointerPrimary, X: x, Y: y, Time: tick()})
	r.Build(view)
	if !ev.Held() || ev.Dragging() {
		t.Fatal("press: held, not dragging")
	}
	r.route(platformInput{Kind: "motion", X: x + 3, Y: y})
	r.Build(view)
	if ev.Dragging() {
		t.Fatal("3 px must not drag")
	}
	r.route(platformInput{Kind: "motion", X: x + 5, Y: y})
	r.Build(view)
	ox, oy := ev.Origin()
	px, py := ev.Pointer()
	if !ev.Dragging() || ox != x || oy != y || px != x+5 || py != y {
		t.Fatalf("5 px: dragging %v origin %v,%v pointer %v,%v", ev.Dragging(), ox, oy, px, py)
	}
	r.route(platformInput{Kind: "release", Button: pointerPrimary, X: x + 5, Y: y})
	r.Build(view)
	if !ev.DragEnded() || ev.Activated() || ev.Held() || ev.Dragging() {
		t.Fatalf("release: ended %v activated %v", ev.DragEnded(), ev.Activated())
	}
	if ox, oy := ev.Origin(); ox != x || oy != y {
		t.Fatalf("origin after end %v,%v", ox, oy)
	}
	r.Redraw()
	r.Build(view)
	if ev.DragEnded() || r.state.dragged {
		t.Fatal("drag end must last one frame")
	}
}

func TestPressableDragOutside(t *testing.T) {
	r := pressRuntime("")
	var ev PressEvent
	view := dragView(&ev, nil)
	r.Build(view)
	b := r.output.Tree.Children[0].Border
	x, y := b.X+10, b.Y+10
	r.route(platformInput{Kind: "press", Button: pointerPrimary, X: x, Y: y, Time: tick()})
	r.Build(view)
	r.route(platformInput{Kind: "motion", X: x + 500, Y: y + 500})
	r.Build(view)
	if px, _ := ev.Pointer(); !ev.Dragging() || px != x+500 {
		t.Fatal("drag outside the node")
	}
	r.route(platformInput{Kind: "leave"})
	r.Build(view)
	r.route(platformInput{Kind: "release", Button: pointerPrimary, X: x, Y: y})
	r.Build(view)
	if !ev.DragEnded() || ev.Activated() {
		t.Fatal("release after leave must end the drag")
	}
}

func TestPressableDragCancel(t *testing.T) {
	r := pressRuntime("")
	var ev PressEvent
	show := true
	view := dragView(&ev, &show)
	r.Build(view)
	b := r.output.Tree.Children[0].Border
	x, y := b.X+10, b.Y+10
	start := func() {
		r.route(platformInput{Kind: "press", Button: pointerPrimary, X: x, Y: y, Time: tick()})
		r.Build(view)
		r.route(platformInput{Kind: "motion", X: x + 20, Y: y})
		r.Build(view)
		if !ev.Dragging() {
			t.Fatal("not dragging")
		}
	}
	start()
	r.route(platformInput{Kind: "focus-out"})
	r.Build(view)
	if !ev.DragEnded() || r.state.dragged {
		t.Fatal("focus-out must end the drag")
	}
	// Renderer.Input(InputReset) routes leave then focus-out (renderer.go).
	start()
	r.route(platformInput{Kind: "leave"})
	r.route(platformInput{Kind: "focus-out"})
	r.Build(view)
	if !ev.DragEnded() || r.state.dragged {
		t.Fatal("reset must end the drag")
	}
	start()
	show = false
	r.Redraw()
	r.Build(view)
	if r.state.dragged || r.state.capture != nil {
		t.Fatal("removed node must clear the drag")
	}
}

func TestPressableTripleClickOneDouble(t *testing.T) {
	r := pressRuntime("")
	doubles := 0
	view := func(f *Frame) {
		row, ev := f.Root().Pressable(Key("row"))
		row.Text("label")
		if ev.DoubleActivated() {
			doubles++
		}
	}
	r.Build(view)
	b := r.output.Tree.Children[0].Border
	t0 := tick()
	for i := range 3 {
		at := t0.Add(time.Duration(i) * 100 * time.Millisecond)
		r.route(platformInput{Kind: "press", Button: pointerPrimary, X: b.X + 5, Y: b.Y + 5, Time: at})
		r.Build(view)
		r.route(platformInput{Kind: "release", Button: pointerPrimary, X: b.X + 5, Y: b.Y + 5, Time: at})
		r.Build(view)
	}
	if doubles != 1 {
		t.Fatalf("triple click doubles: %d", doubles)
	}
}

func TestPressableDragThenClickNoDouble(t *testing.T) {
	r := pressRuntime("")
	var ev PressEvent
	doubles := 0
	view := func(f *Frame) {
		dragView(&ev, nil)(f)
		if ev.DoubleActivated() {
			doubles++
		}
	}
	r.Build(view)
	b := r.output.Tree.Children[0].Border
	x, y := b.X+10, b.Y+10
	t0 := tick()
	r.route(platformInput{Kind: "press", Button: pointerPrimary, X: x, Y: y, Time: t0})
	r.Build(view)
	r.route(platformInput{Kind: "motion", X: x + 20, Y: y})
	r.route(platformInput{Kind: "motion", X: x, Y: y})
	r.route(platformInput{Kind: "release", Button: pointerPrimary, X: x, Y: y, Time: t0})
	r.Build(view)
	r.route(platformInput{Kind: "press", Button: pointerPrimary, X: x, Y: y, Time: t0.Add(100 * time.Millisecond)})
	r.Build(view)
	if doubles != 0 {
		t.Fatal("a drag must not start a double press")
	}
}

func TestPressableDragEndAfterLeaveUsesLastInsidePoint(t *testing.T) {
	r := pressRuntime("")
	var ev PressEvent
	view := dragView(&ev, nil)
	r.Build(view)
	b := r.output.Tree.Children[0].Border
	x, y := b.X+10, b.Y+10
	r.route(platformInput{Kind: "press", Button: pointerPrimary, X: x, Y: y, Time: tick()})
	r.Build(view)
	r.route(platformInput{Kind: "motion", X: x + 30, Y: y})
	r.Build(view)
	r.route(platformInput{Kind: "leave"})
	r.route(platformInput{Kind: "release", Button: pointerPrimary, X: 9000, Y: 9000})
	r.Build(view)
	if px, py := ev.Pointer(); !ev.DragEnded() || px != x+30 || py != y {
		t.Fatalf("drag end at %v,%v", px, py)
	}
}

func TestPressableHoverClearedOnFocusOut(t *testing.T) {
	r := pressRuntime("")
	var ev PressEvent
	view := dragView(&ev, nil)
	r.Build(view)
	b := r.output.Tree.Children[0].Border
	r.route(platformInput{Kind: "motion", X: b.X + 5, Y: b.Y + 5})
	r.Build(view)
	if !ev.Hovered() {
		t.Fatal("not hovered")
	}
	r.route(platformInput{Kind: "focus-out"})
	r.Build(view)
	if ev.Hovered() || r.state.pressHover != nil {
		t.Fatal("focus-out must clear pressable hover")
	}
}

// Build re-hits the stationary pointer, so a pressable that moves under it
// is hovered without new input.
func TestPressableHoverAfterLayoutMove(t *testing.T) {
	r := pressRuntime(`.spacer{height:40px}`)
	shifted := false
	var ev PressEvent
	view := func(f *Frame) {
		root := f.Root()
		if shifted {
			root.Box(Key("spacer"), Class("spacer"))
		}
		row, e := root.Pressable(Key("row"))
		row.Text("label")
		ev = e
	}
	r.Build(view)
	b := r.output.Tree.Children[0].Border
	r.route(platformInput{Kind: "motion", X: b.X + 5, Y: b.Y + 45})
	r.Build(view)
	if ev.Hovered() {
		t.Fatal("hovered before the move")
	}
	shifted = true
	r.Redraw()
	r.Build(view) // commits the moved layout and re-hits the pointer
	if r.state.pressHover == nil {
		t.Fatal("re-hit did not update pressHover")
	}
	r.Build(view) // the follow-up frame reports it
	if !ev.Hovered() {
		t.Fatal("moved pressable not hovered")
	}
}

// pressSeqHarness records each frame's PressEvent of one pressable.
type pressSeqHarness struct {
	r  *runtime
	ev PressEvent
	t0 time.Time
	x  float64
	y  float64
}

func newPressSeq() *pressSeqHarness {
	h := &pressSeqHarness{r: pressRuntime(""), t0: tick()}
	h.r.Build(h.view)
	b := h.r.output.Tree.Children[0].Border
	h.x, h.y = b.X+10, b.Y+10
	return h
}

func (h *pressSeqHarness) view(f *Frame) {
	root := f.Root()
	row, ev := root.Pressable(Key("row"))
	row.Text("label")
	h.ev = ev
}

// press presses at dx, dy from the base point and returns the press frame's
// event; the release frame must not repeat the press edge.
func (h *pressSeqHarness) press(t *testing.T, dx float64, at time.Duration, in platformInput) PressEvent {
	t.Helper()
	in.Kind, in.Button, in.X, in.Y, in.Time = "press", pointerPrimary, h.x+dx, h.y, h.t0.Add(at)
	h.r.route(in)
	h.r.Build(h.view)
	ev := h.ev
	h.r.route(platformInput{Kind: "release", Button: pointerPrimary, X: h.x + dx, Y: h.y, Time: h.t0.Add(at)})
	h.r.Build(h.view)
	if h.ev.Pressed() || h.ev.Clicks() != 0 {
		t.Fatalf("press edge repeated on the release frame: %+v", h.ev)
	}
	return ev
}

func TestPressableClicksSequence(t *testing.T) {
	t.Run("counts to three then restarts", func(t *testing.T) {
		h := newPressSeq()
		var clicks []int
		var doubles []bool
		for i := range 5 {
			ev := h.press(t, 0, time.Duration(i)*200*time.Millisecond, platformInput{})
			if !ev.Pressed() {
				t.Fatalf("press %d: Pressed false", i)
			}
			if x, y := ev.Pointer(); x != h.x || y != h.y {
				t.Fatalf("press %d: pointer %v,%v", i, x, y)
			}
			clicks = append(clicks, ev.Clicks())
			doubles = append(doubles, ev.DoubleActivated())
		}
		if !slices.Equal(clicks, []int{1, 2, 3, 1, 2}) {
			t.Fatalf("clicks %v", clicks)
		}
		// DoubleActivated keeps restarting after each double press.
		if !slices.Equal(doubles, []bool{false, true, false, true, false}) {
			t.Fatalf("doubles %v", doubles)
		}
	})
	t.Run("far press resets", func(t *testing.T) {
		h := newPressSeq()
		h.press(t, 0, 0, platformInput{})
		if c := h.press(t, 5, 100*time.Millisecond, platformInput{}).Clicks(); c != 1 {
			t.Fatalf("5 px clicks %d", c)
		}
	})
	t.Run("slow press resets", func(t *testing.T) {
		h := newPressSeq()
		h.press(t, 0, 0, platformInput{})
		if c := h.press(t, 0, 600*time.Millisecond, platformInput{}).Clicks(); c != 1 {
			t.Fatalf("600 ms clicks %d", c)
		}
	})
	t.Run("drag resets", func(t *testing.T) {
		h := newPressSeq()
		h.r.route(platformInput{Kind: "press", Button: pointerPrimary, X: h.x, Y: h.y, Time: h.t0})
		h.r.Build(h.view)
		h.r.route(platformInput{Kind: "motion", X: h.x + 20, Y: h.y})
		h.r.route(platformInput{Kind: "motion", X: h.x, Y: h.y})
		h.r.route(platformInput{Kind: "release", Button: pointerPrimary, X: h.x, Y: h.y, Time: h.t0})
		h.r.Build(h.view)
		if c := h.press(t, 0, 100*time.Millisecond, platformInput{}).Clicks(); c != 1 {
			t.Fatalf("after drag clicks %d", c)
		}
	})
	t.Run("modifiers", func(t *testing.T) {
		h := newPressSeq()
		if m := h.press(t, 0, 0, platformInput{Mods: ModShift}).Modifiers(); m != ModShift {
			t.Fatalf("shift: %v", m)
		}
		if m := h.press(t, 0, time.Second, platformInput{Mods: ModCtrl | ModAlt | ModSuper | ModCapsLock}).Modifiers(); m != ModCtrl|ModAlt|ModSuper {
			t.Fatalf("ctrl+alt+super: %v", m)
		}
		if m := h.press(t, 0, 2*time.Second, platformInput{}).Modifiers(); m != 0 {
			t.Fatalf("none: %v", m)
		}
	})
}

func TestPressableReleasedAndModifiersScope(t *testing.T) {
	h := newPressSeq()
	h.r.route(platformInput{Kind: "press", Button: pointerPrimary, X: h.x, Y: h.y, Mods: ModShift, Time: h.t0})
	h.r.Build(h.view)
	h.r.route(platformInput{Kind: "release", Button: pointerPrimary, X: h.x, Y: h.y, Time: h.t0})
	h.r.Build(h.view)
	if !h.ev.Released() || !h.ev.Activated() || h.ev.Modifiers() != ModShift {
		t.Fatalf("release: %+v", h.ev)
	}
	h.r.Redraw()
	h.r.Build(h.view)
	if h.ev.Released() || h.ev.Modifiers() != 0 {
		t.Fatalf("idle frame: %+v", h.ev)
	}
}
