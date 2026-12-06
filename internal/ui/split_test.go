package ui

import (
	"math"
	"testing"
	"time"

	"bnema.dev/nefergui/internal/layout"
)

type splitHarness struct {
	r        *runtime
	o        Orientation
	size     *float64
	min, max float64
	changed  int
	first    *element
}

func newSplit(o Orientation, size float64, min, max float64) *splitHarness {
	h := &splitHarness{r: newRuntime(), o: o, size: &size, min: min, max: max}
	h.r.width, h.r.height = 640, 480
	h.build()
	h.build() // the second frame clamps against the committed container
	return h
}

func (h *splitHarness) view(f *Frame) {
	first, _, ev := f.Root().SplitPane(h.o, h.size, h.min, h.max, Key("split"), Inline("width:400px;height:300px"))
	h.first = first.element
	if ev.Changed() {
		h.changed++
	}
}

func (h *splitHarness) build() { h.r.Redraw(); h.r.Build(h.view) }

func (h *splitHarness) result(e *element) *layout.Result {
	return resultByID(h.r.output.Tree, idKey(e.identity))
}

func (h *splitHarness) pane() *element     { return h.r.committed.children[0] }
func (h *splitHarness) splitter() *element { return h.pane().children[1] }

// main returns the first pane's main-axis size and the splitter's position.
func (h *splitHarness) main() (float64, float64) {
	f, s := h.result(h.pane().children[0]), h.result(h.splitter())
	if h.o == Vertical {
		return f.Border.H, s.Border.Y
	}
	return f.Border.W, s.Border.X
}

func (h *splitHarness) pointer(kind string, x, y float64) {
	h.r.route(platformInput{Kind: kind, X: x, Y: y, Button: pointerPrimary})
	h.build()
}

func (h *splitHarness) key(name string, shift bool) {
	h.r.route(platformInput{Kind: "key", Key: keyEvent{Name: name, Pressed: true, Shift: shift}, Shift: shift})
	h.build()
}

func (h *splitHarness) focus() {
	h.r.mu.Lock()
	h.r.setFocus(h.splitter(), true)
	h.r.mu.Unlock()
	h.build()
}

func TestSplitLayout(t *testing.T) {
	for _, o := range []Orientation{Horizontal, Vertical} {
		h := newSplit(o, 120, 0, math.Inf(1))
		if got, at := h.main(); got != 120 || at != 120 {
			t.Fatalf("o=%d first=%g splitter at %g", o, got, at)
		}
		second := h.result(h.pane().children[2])
		want := 400.0 - 126
		got := second.Border.W
		if o == Vertical {
			want, got = 300-126, second.Border.H
		}
		if got != want {
			t.Fatalf("o=%d second=%g want %g", o, got, want)
		}
	}
}

func TestSplitDrag(t *testing.T) {
	for _, o := range []Orientation{Horizontal, Vertical} {
		h := newSplit(o, 120, 0, math.Inf(1))
		at := func(p float64) (float64, float64) {
			if o == Vertical {
				return 50, p
			}
			return p, 50
		}
		move := func(kind string, p float64) { x, y := at(p); h.pointer(kind, x, y) }
		move("motion", 123)
		move("press", 123)
		move("motion", 150)
		move("motion", 173)
		if *h.size != 170 {
			t.Fatalf("o=%d drag size=%g", o, *h.size)
		}
		move("release", 173)
		if got, _ := h.main(); got != 170 || h.changed != 2 {
			t.Fatalf("o=%d laid out %g changed %d", o, got, h.changed)
		}
		// A second drag starts from the new size, and the container caps it.
		move("press", 173)
		move("motion", 1000)
		move("release", 1000)
		limit := 400.0 - 6
		if o == Vertical {
			limit = 300 - 6
		}
		if *h.size != limit {
			t.Fatalf("o=%d capped size=%g want %g", o, *h.size, limit)
		}
	}
}

func TestSplitClampsMinMax(t *testing.T) {
	h := newSplit(Horizontal, 120, 100, 200)
	h.pointer("press", 123, 50)
	h.pointer("motion", 10, 50)
	if *h.size != 100 {
		t.Fatalf("min clamp %g", *h.size)
	}
	h.pointer("motion", 300, 50)
	if *h.size != 200 {
		t.Fatalf("max clamp %g", *h.size)
	}
	h.pointer("release", 300, 50)
	// An out-of-range size is laid out clamped and not rewritten without input.
	*h.size = 900
	h.changed = 0
	h.build()
	if got, _ := h.main(); got != 200 || *h.size != 900 || h.changed != 0 {
		t.Fatalf("laid out %g size %g changed %d", got, *h.size, h.changed)
	}
}

func TestSplitInvalidBounds(t *testing.T) {
	for _, b := range [][2]float64{{math.NaN(), 50}, {-1, 50}, {10, math.NaN()}, {100, 50}, {math.Inf(1), math.Inf(1)}} {
		h := newSplit(Horizontal, 120, b[0], b[1])
		h.focus()
		h.key("home", false)
		if *h.size != 0 {
			t.Fatalf("bounds %v: home=%g", b, *h.size)
		}
		h.key("end", false)
		if *h.size != 394 {
			t.Fatalf("bounds %v: end=%g", b, *h.size)
		}
	}
}

func TestSplitKeys(t *testing.T) {
	for _, o := range []Orientation{Horizontal, Vertical} {
		h := newSplit(o, 120, 20, 300)
		h.focus()
		for _, step := range []struct {
			name  string
			shift bool
			want  float64
		}{{"right", false, 130}, {"down", false, 140}, {"left", false, 130}, {"up", true, 80}, {"down", true, 130}, {"home", false, 20}, {"left", false, 20}, {"end", false, 300}, {"right", true, 300}} {
			before := h.changed
			h.key(step.name, step.shift)
			if o == Vertical && step.want == 300 {
				step.want = 294 // the container is 300 high
			}
			if *h.size != step.want {
				t.Fatalf("o=%d %s shift=%v: size=%g want %g", o, step.name, step.shift, *h.size, step.want)
			}
			if moved := h.changed != before; moved == (step.name == "left" && step.want == 20 || step.name == "right" && step.shift) {
				t.Fatalf("o=%d %s: changed=%v", o, step.name, moved)
			}
		}
	}
}

func TestSplitNilSize(t *testing.T) {
	r := newRuntime()
	r.width, r.height = 640, 480
	view := func(f *Frame) {
		f.Root().SplitPane(Horizontal, nil, 0, 0, Inline("width:406px;height:100px"))
	}
	r.Build(view)
	pane := r.committed.children[0]
	a, b := resultByID(r.output.Tree, idKey(pane.children[0].identity)), resultByID(r.output.Tree, idKey(pane.children[2].identity))
	if a.Border.W != 200 || b.Border.W != 200 {
		t.Fatalf("halves %g %g", a.Border.W, b.Border.W)
	}
	if focusable(pane.children[1]) {
		t.Fatal("nil size splitter is focusable")
	}
}

func TestSplitSplitterCursor(t *testing.T) {
	for _, tc := range []struct {
		o    Orientation
		x, y float64
		want Cursor
	}{{Horizontal, 122, 50, CursorColResize}, {Vertical, 50, 122, CursorRowResize}} {
		h := newSplit(tc.o, 120, 0, math.Inf(1))
		h.pointer("motion", tc.x, tc.y)
		if got := cursorOf(h.r.cursor()); got != tc.want {
			t.Fatalf("o=%d cursor %v", tc.o, got)
		}
		if focusable(h.splitter()) != true || h.splitter().role != "separator" {
			t.Fatal("splitter not focusable separator")
		}
	}
}

// TestSplitDragBatched routes press and a past-threshold motion before a
// single build: the drag still starts from the size at press.
func TestSplitDragBatched(t *testing.T) {
	h := newSplit(Horizontal, 120, 0, math.Inf(1))
	in := func(kind string, x float64) {
		h.r.route(platformInput{Kind: kind, X: x, Y: 50, Button: pointerPrimary})
	}
	in("motion", 123)
	in("press", 123)
	in("motion", 150)
	h.build()
	if *h.size != 147 {
		t.Fatalf("batched drag size=%g want 147", *h.size)
	}
	in("release", 150)
	h.build()
	in("press", 150)
	in("motion", 180)
	h.build()
	if *h.size != 177 {
		t.Fatalf("second batched drag size=%g want 177", *h.size)
	}
	in("release", 180)
	h.build()
}

// TestSplitOverflowSettles builds a size larger than the container on the
// first frame: one follow-up frame clamps it and keeps the splitter inside.
func TestSplitOverflowSettles(t *testing.T) {
	for _, o := range []Orientation{Horizontal, Vertical} {
		size := 900.0
		h := &splitHarness{r: newRuntime(), o: o, size: &size, max: math.Inf(1)}
		h.r.width, h.r.height = 640, 480
		h.build()
		if h.r.deadline.IsZero() || h.r.deadline.After(time.Now()) {
			t.Fatalf("o=%d overflow deadline %v", o, h.r.deadline)
		}
		h.r.Build(h.view) // the deadline alone drives the follow-up
		limit := 400.0 - 6
		if o == Vertical {
			limit = 300 - 6
		}
		if got, at := h.main(); got != limit || at != limit || !h.r.deadline.IsZero() {
			t.Fatalf("o=%d first %g splitter at %g deadline %v", o, got, at, h.r.deadline)
		}
	}
}

// TestSplitDragWholeGestureBatched routes press, motion and release before
// one build: the drag still applies from the size at press.
func TestSplitDragWholeGestureBatched(t *testing.T) {
	h := newSplit(Horizontal, 120, 0, math.Inf(1))
	for _, want := range []float64{147, 174} {
		x := *h.size + 3
		h.r.route(platformInput{Kind: "motion", X: x, Y: 50})
		h.r.route(platformInput{Kind: "press", X: x, Y: 50, Button: pointerPrimary})
		h.r.route(platformInput{Kind: "motion", X: x + 27, Y: 50})
		h.r.route(platformInput{Kind: "release", X: x + 27, Y: 50, Button: pointerPrimary})
		h.build()
		if *h.size != want {
			t.Fatalf("batched gesture size=%g want %g", *h.size, want)
		}
	}
}

// TestSplitGrowSettles clamps a large size against a small container, then
// grows the container: one follow-up frame gives the pane the new room.
func TestSplitGrowSettles(t *testing.T) {
	size, width := 900.0, "width:400px;height:300px"
	r := newRuntime()
	r.width, r.height = 800, 480
	var first *element
	view := func(f *Frame) {
		a, _, _ := f.Root().SplitPane(Horizontal, &size, 0, math.Inf(1), Key("split"), Inline(width))
		first = a.element
	}
	build := func() { r.Redraw(); r.Build(view) }
	build()
	build()
	if w := resultByID(r.output.Tree, idKey(first.identity)).Border.W; w != 394 || !r.deadline.IsZero() {
		t.Fatalf("settled width %g deadline %v", w, r.deadline)
	}
	width = "width:600px;height:300px"
	build()
	if r.deadline.IsZero() || r.deadline.After(time.Now()) {
		t.Fatalf("grow deadline %v", r.deadline)
	}
	r.Build(view) // the deadline alone drives the follow-up
	if w := resultByID(r.output.Tree, idKey(first.identity)).Border.W; w != 594 || !r.deadline.IsZero() {
		t.Fatalf("grown width %g deadline %v", w, r.deadline)
	}
}

// Focusable(false) takes the splitter out of the focus but keeps the drag.
func TestSplitOutOfFocus(t *testing.T) {
	for _, tt := range []struct {
		name      string
		opts      []ContainerOption
		tabStops  []string // keys of the Tab order
		secondTab string   // the focus after two Tabs
		keySize   float64  // the size after Right on the second stop
		pressKeep bool     // a press on the splitter keeps the focus on "before"
	}{
		{"default: a Tab stop", nil, []string{"before", "splitter", "after"}, "splitter", 130, false},
		{"Focusable(false): skipped", []ContainerOption{Focusable(false)}, []string{"before", "after"}, "after", 120, true},
		{"Focusable(true): as default", []ContainerOption{Focusable(true)}, []string{"before", "splitter", "after"}, "splitter", 130, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRuntime()
			r.width, r.height = 640, 480
			size := 120.0
			var splitter *element
			var changed bool
			view := func(f *Frame) {
				root := f.Root()
				root.Button("before", Key("before"))
				opts := append([]ContainerOption{Key("split"), Inline("width:400px;height:300px")}, tt.opts...)
				first, _, ev := root.SplitPane(Horizontal, &size, 0, math.Inf(1), opts...)
				splitter = first.element.parent.children[1]
				changed = ev.Changed()
				root.Button("after", Key("after"))
			}
			build := func() { r.Redraw(); r.Build(view) }
			build()
			build()
			var stops []string
			for _, e := range r.focusOrder() {
				name := e.key
				if e == splitter {
					name = "splitter"
				}
				stops = append(stops, name)
			}
			if len(stops) != len(tt.tabStops) {
				t.Fatalf("tab stops %v, want %v", stops, tt.tabStops)
			}
			for i := range stops {
				if stops[i] != tt.tabStops[i] {
					t.Fatalf("tab stops %v, want %v", stops, tt.tabStops)
				}
			}
			name := func() string {
				if r.state.focus.same(splitter.identity) {
					return "splitter"
				}
				if r.state.focus == nil {
					return ""
				}
				return r.state.focus.key
			}
			r.route(key("Tab"))
			r.route(key("Tab"))
			build()
			if got := name(); got != tt.secondTab {
				t.Fatalf("focus after two Tabs %q, want %q", got, tt.secondTab)
			}
			r.route(key("Right"))
			build()
			if size != tt.keySize || changed != (tt.keySize != 120) {
				t.Fatalf("after Right: size=%g changed=%v, want %g and %v", size, changed, tt.keySize, tt.keySize != 120)
			}
			size = 120
			r.state.focus = nil
			r.route(key("Tab")) // focus "before"
			build()
			sb := resultByID(r.output.Tree, idKey(splitter.identity)).Border
			x, y := sb.X+sb.W/2, sb.Y+sb.H/2
			for _, in := range []platformInput{
				{Kind: "motion", X: x, Y: y}, {Kind: "press", X: x, Y: y, Button: pointerPrimary},
				{Kind: "motion", X: x + 30, Y: y}, {Kind: "release", X: x + 30, Y: y, Button: pointerPrimary},
			} {
				r.route(in)
				build()
				if changed != (in.Kind == "motion" && in.X != x) {
					t.Fatalf("%s at %g: unexpected ChangeEvent %v", in.Kind, in.X, changed)
				}
			}
			if size != 150 {
				t.Fatalf("drag size %g, want 150", size)
			}
			wantFocus := splitter.identity
			if tt.pressKeep {
				wantFocus = r.Target(0)
			}
			if r.state.focus != wantFocus {
				t.Fatalf("focus after drag = %q, want %q", idKey(r.state.focus), idKey(wantFocus))
			}
		})
	}
}

// TestSplitKeyAfterOptOut: a resize key queued while the splitter had the
// focus does nothing on the build that takes it out of the focus.
func TestSplitKeyAfterOptOut(t *testing.T) {
	for _, tt := range []struct {
		name      string
		focusable bool // the build after the key
		want      float64
	}{
		{"still focusable: the key resizes", true, 130},
		{"opted out: the key is dropped", false, 120},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRuntime()
			r.width, r.height = 640, 480
			size, focusable := 120.0, true
			var changed bool
			view := func(f *Frame) {
				_, _, ev := f.Root().SplitPane(Horizontal, &size, 0, math.Inf(1), Key("split"), Inline("width:400px;height:300px"), Focusable(focusable))
				changed = ev.Changed()
			}
			build := func() { r.Redraw(); r.Build(view) }
			build()
			build()
			r.route(key("Tab"))
			build()
			r.route(key("Right"))
			focusable = tt.focusable
			build()
			if size != tt.want || changed != tt.focusable {
				t.Fatalf("size=%g changed=%v, want %g and %v", size, changed, tt.want, tt.focusable)
			}
			var wantFocus *identity
			if tt.focusable {
				wantFocus = r.Target(0, 1)
			}
			if r.state.focus != wantFocus {
				t.Fatalf("focus after queued key = %q, want %q", idKey(r.state.focus), idKey(wantFocus))
			}
		})
	}
}
