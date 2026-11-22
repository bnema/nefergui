package ui

import (
	"math"
	"testing"
	"testing/synctest"
	"time"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/layout"
)

// barCommands returns the overlay commands of scroller id: the rects after
// its clip-pop that carry its ID.
func barCommands(out layout.Output, id string) []layout.Command {
	var bars []layout.Command
	popped := false
	for _, c := range out.Display {
		if c.ID != id {
			continue
		}
		if c.Op == "clip-pop" {
			popped = true
			continue
		}
		if popped && c.Op == "rect" {
			bars = append(bars, c)
		}
	}
	return bars
}

func TestScrollbarThumbGeometry(t *testing.T) {
	h := newScrollHarness()
	bars := barCommands(h.r.output, h.id())
	if len(bars) != 1 {
		t.Fatalf("bars %+v", bars)
	}
	track := 400 - 2*scrollbarInset
	want := layout.Rect{X: 200 - scrollbarInset - scrollbarWidth, Y: scrollbarInset, W: scrollbarWidth, H: track * 400 / 4000}
	if b := bars[0].Rect; b != want {
		t.Fatalf("thumb %+v, want %+v", b, want)
	}
	if c := bars[0].Color; c.A != scrollbarThumbA {
		t.Fatalf("thumb color %+v", c)
	}
	// At the end the thumb touches the track end, not shifted by the scroll.
	h.r.route(platformInput{Kind: "axis", X: 10, Y: 10, DY: 1e9})
	h.r.Build(h.view)
	b := barCommands(h.r.output, h.id())[0].Rect
	if math.Abs(b.Y+b.H-(scrollbarInset+track)) > 0.5 {
		t.Fatalf("thumb at end %+v", b)
	}
}

func TestScrollbarCappedVirtualList(t *testing.T) {
	n := &layout.Result{Content: layout.Rect{W: 200, H: 200}, Border: layout.Rect{W: 200, H: 200}, ContentSize: layout.Size{W: 200, H: virtualCap}}
	s := &css.Style{ScrollbarColorAuto: true, ScrollbarWidth: css.KeywordAuto}
	total, _ := virtualExtent(1_000_000, 20)
	n.ScrollY = (virtualCap - 200) / 2
	g, ok := scrollbarAxis(n, s, true, true, total, false)
	if !ok || g.thumb.H != scrollbarMinThumb {
		t.Fatalf("capped thumb %+v ok %v", g.thumb, ok)
	}
	if mid := g.thumb.Y + g.thumb.H/2; math.Abs(mid-100) > 0.01 {
		t.Fatalf("thumb mid %v, want 100", mid)
	}
	// The virtual total, not the capped layout height, sizes the thumb.
	n.ContentSize.H = 2000
	g, _ = scrollbarAxis(n, s, true, true, 4000, false)
	if want := (200 - 2*scrollbarInset) * 200 / 4000; g.thumb.H != math.Max(scrollbarMinThumb, want) {
		t.Fatalf("thumb %v", g.thumb.H)
	}
	h := newVirtual(1_000_000, 20)
	if bars := barCommands(h.r.output, idKey(h.list().identity)); len(bars) != 1 || bars[0].Rect.H != scrollbarMinThumb {
		t.Fatalf("virtual list bar %+v", bars)
	}
}

func TestScrollbarCSS(t *testing.T) {
	h := newScrollHarness()
	h.r.styles = css.Compile(css.UA(), css.Parse(`scroll {width:200px;height:400px;scrollbar-width:none}`))
	h.r.Redraw()
	h.r.Build(h.view)
	if bars := barCommands(h.r.output, h.id()); len(bars) != 0 {
		t.Fatalf("none painted %+v", bars)
	}
	h.r.styles = css.Compile(css.UA(), css.Parse(`app {scrollbar-color: red blue} scroll {width:200px;height:400px;scrollbar-width:thin}`))
	h.r.Redraw()
	h.r.Build(h.view)
	bars := barCommands(h.r.output, h.id())
	if len(bars) != 2 || bars[0].Color.B != 1 || bars[1].Color.R != 1 || bars[1].Rect.W != scrollbarThin {
		t.Fatalf("thin colored bars %+v", bars)
	}
}

func TestScrollbarInsideClippedParent(t *testing.T) {
	r := newRuntime()
	r.styles = css.Compile(css.UA(), css.Parse(`box.outer {height:100px;overflow:hidden} scroll {height:300px} box.inner {height:900px}`))
	var id string
	view := func(f *Frame) {
		outer := f.Root().Box(Class("outer"))
		s := outer.Scroll()
		id = idKey(s.element.identity)
		s.Box(Class("inner"))
		outer.Text("after")
	}
	r.Build(view)
	outer := idKey(r.committed.children[0].identity)
	bar, pop := -1, -1
	for i, c := range r.output.Display {
		if c.ID == id && c.Op == "rect" && bar < 0 && i > 0 && r.output.Display[i-1].Op == "clip-pop" {
			bar = i
		}
		if c.ID == outer && c.Op == "clip-pop" {
			pop = i
		}
	}
	if bar < 0 || pop < bar {
		t.Fatalf("bar at %d, outer clip-pop at %d", bar, pop)
	}
}

func TestScrollbarMenuPopup(t *testing.T) {
	r := menuRuntime()
	r.height = 200
	open := true
	view := func(f *Frame) {
		m, _ := f.Root().MenuButton("File", Open(&open))
		for range 40 {
			m.Item("Item")
		}
	}
	r.Build(view)
	r.Redraw()
	r.Build(view)
	top := r.topLayer()
	if top == nil {
		t.Fatal("menu not open")
	}
	var panel *element
	var find func(*element)
	find = func(e *element) {
		if e.typ == "menu" && panel == nil {
			panel = e
		}
		for _, c := range e.children {
			find(c)
		}
	}
	find(top)
	if panel == nil || len(barCommands(r.output, idKey(panel.identity))) != 1 {
		t.Fatal("overflowing menu has no bar")
	}
}

func TestScrollbarSteadyFrameAllocs(t *testing.T) {
	h := newScrollHarness()
	with := steadyRuntimeAllocs(h)
	h.r.styles = css.Compile(css.UA(), css.Parse(`scroll {width:200px;height:400px;scrollbar-width:none}`))
	without := steadyRuntimeAllocs(h)
	if with > without {
		t.Fatalf("scrollbar frame allocs %v > %v", with, without)
	}
}

func steadyRuntimeAllocs(h *scrollHarness) float64 {
	for range 3 {
		h.r.Redraw()
		h.r.Build(h.view)
	}
	return testing.AllocsPerRun(10, func() { h.r.Redraw(); h.r.Build(h.view) })
}

func TestScrollbarHoverWidens(t *testing.T) {
	h := newScrollHarness()
	h.r.route(platformInput{Kind: "motion", X: 195, Y: 10})
	if !h.r.Build(h.view) {
		t.Fatal("entering the bar zone did not redraw")
	}
	b := barCommands(h.r.output, h.id())[0]
	if b.Rect.W != scrollbarWide || b.Color.A != scrollbarThumbHotA {
		t.Fatalf("hovered thumb %+v", b)
	}
	if h.r.cursor() != css.KeywordDefault {
		t.Fatal("cursor over the bar")
	}
	h.r.route(platformInput{Kind: "motion", X: 100, Y: 10})
	h.r.Build(h.view)
	if w := barCommands(h.r.output, h.id())[0].Rect.W; w != scrollbarWidth {
		t.Fatalf("bar width after leaving %v", w)
	}
}

func TestScrollbarDragMovesOffset(t *testing.T) {
	h := newScrollHarness()
	// Thumb: y 2..41.6 on a 396px track; 356.4px travel maps to 3600px.
	h.r.route(platformInput{Kind: "press", X: 195, Y: 10, Button: pointerPrimary})
	h.r.route(platformInput{Kind: "motion", X: 300, Y: 10 + 35.64})
	h.r.Build(h.view)
	if got := h.y(); got != 360 {
		t.Fatalf("drag offset %v, want 360", got)
	}
	h.r.route(platformInput{Kind: "motion", X: 300, Y: 1000})
	h.r.route(platformInput{Kind: "release", X: 300, Y: 1000, Button: pointerPrimary})
	h.r.Build(h.view)
	if h.y() != 3600 || h.r.state.barDrag.bar.id != "" {
		t.Fatalf("drag end offset %v drag %+v", h.y(), h.r.state.barDrag)
	}
}

func TestScrollbarTrackPages(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newScrollHarness()
		h.r.route(platformInput{Kind: "press", X: 195, Y: 300, Button: pointerPrimary})
		h.r.route(platformInput{Kind: "release", X: 195, Y: 300, Button: pointerPrimary})
		h.settle(t)
		if h.y() != 360 {
			t.Fatalf("track page offset %v, want 360", h.y())
		}
	})
}

func TestScrollbarPressSkipsRowAndNoneDisables(t *testing.T) {
	h := newVirtual(1000, 20)
	h.listHeight = "height:200px;width:200px"
	h.build()
	h.build()
	h.r.route(platformInput{Kind: "press", X: 195, Y: 100, Button: pointerPrimary})
	h.r.route(platformInput{Kind: "release", X: 195, Y: 100, Button: pointerPrimary})
	h.r.route(platformInput{Kind: "press", X: 195, Y: 100, Button: pointerPrimary})
	h.r.route(platformInput{Kind: "release", X: 195, Y: 100, Button: pointerPrimary})
	h.build()
	h.build() // the second click is applied one frame later
	if len(h.r.held) != 0 || len(h.activated) != 0 || h.r.state.focus != nil {
		t.Fatalf("bar press reached the row: activated %v focus %v", h.activated, h.r.state.focus)
	}
	h.listHeight = "height:200px;width:200px;scrollbar-width:none"
	h.build()
	h.build()
	h.r.route(platformInput{Kind: "press", X: 195, Y: 100, Button: pointerPrimary})
	h.r.route(platformInput{Kind: "release", X: 195, Y: 100, Button: pointerPrimary})
	h.r.route(platformInput{Kind: "press", X: 195, Y: 100, Button: pointerPrimary})
	h.r.route(platformInput{Kind: "release", X: 195, Y: 100, Button: pointerPrimary})
	h.build()
	h.build() // the second click is applied one frame later
	if len(h.activated) != 1 {
		t.Fatalf("hidden bar still took the press: activated %v", h.activated)
	}
}

// boxRuntime lays out one 200x100 box with style over a 1000x300 child.
func boxRuntime(style string) (*runtime, func(*Frame), func() string) {
	r := newRuntime()
	r.styles = css.Compile(css.UA(), css.Parse(`box.s {width:200px;height:100px;`+style+`} box.c {width:1000px;height:300px;flex-shrink:0}`))
	var id string
	view := func(f *Frame) {
		s := f.Root().Box(Class("s"))
		id = idKey(s.element.identity)
		s.Box(Class("c"))
	}
	r.Build(view)
	return r, view, func() string { return id }
}

func TestScrollbarHiddenAxisHasNoBar(t *testing.T) {
	r, _, id := boxRuntime("overflow-y:auto;overflow-x:hidden")
	bars := barCommands(r.output, id())
	if len(bars) != 1 || bars[0].Rect.W != scrollbarWidth {
		t.Fatalf("bars %+v", bars)
	}
	if want := 100 - 2*scrollbarInset; bars[0].Rect.Y != scrollbarInset || r.output.Tree.Children[0].Content.H != 100 {
		t.Fatalf("vertical bar %+v", bars[0].Rect)
	} else if _, g, ok := r.barAt(195, 50); !ok || g.zone.H != want {
		t.Fatalf("zone %+v ok %v, want full height %v (no corner)", g.zone, ok, want)
	}
	if _, _, ok := r.barAt(100, 97); ok {
		t.Fatal("hidden horizontal axis took a press")
	}
}

func TestScrollbarBothAxesCorner(t *testing.T) {
	r, _, id := boxRuntime("overflow:auto")
	bars := barCommands(r.output, id())
	if len(bars) != 2 {
		t.Fatalf("bars %+v", bars)
	}
	corner := scrollbarWide + scrollbarInset
	v, hz := bars[0].Rect, bars[1].Rect
	if v.Y+v.H > 100-scrollbarInset-corner+0.5 || hz.H != scrollbarWidth || hz.Y != 100-scrollbarInset-scrollbarWidth || hz.X+hz.W > 200-scrollbarInset-corner+0.5 {
		t.Fatalf("vertical %+v horizontal %+v", v, hz)
	}
}

func TestScrollbarDragEndsOnFocusOutAndNewPress(t *testing.T) {
	h := newScrollHarness()
	h.r.route(platformInput{Kind: "press", X: 195, Y: 10, Button: pointerPrimary})
	h.r.route(platformInput{Kind: "focus-out"})
	if h.r.state.barDrag.bar.id != "" || h.r.state.barHover.id != "" {
		t.Fatal("drag survived focus-out")
	}
	h.r.route(platformInput{Kind: "press", X: 195, Y: 10, Button: pointerPrimary})
	// A second press, its release lost, on the track restarts cleanly.
	h.r.route(platformInput{Kind: "press", X: 195, Y: 300, Button: pointerPrimary})
	if h.r.state.barDrag.bar.id != "" {
		t.Fatal("old drag kept across a new press on the track")
	}
	(&Renderer{rt: h.r}).Input(&Input{Kind: InputPointerPress, X: 195, Y: 10, Button: pointerPrimary})
	(&Renderer{rt: h.r}).Input(&Input{Kind: InputReset})
	if h.r.state.barDrag.bar.id != "" {
		t.Fatal("drag survived reset")
	}
}

func TestScrollbarPressDismissesMenu(t *testing.T) {
	r := menuRuntime()
	r.styles = css.Compile(css.UA(), css.Parse(`text{display:block;height:20px} menubutton{width:80px;height:24px} menuitem{height:20px} scroll{width:400px;height:200px} box.c{height:2000px}`))
	open := true
	view := func(f *Frame) {
		root := f.Root()
		root.Scroll().Box(Class("c"))
		m, _ := root.MenuButton("File", Open(&open))
		m.Item("New")
	}
	r.Build(view)
	r.Redraw()
	r.Build(view)
	if r.topLayer() == nil {
		t.Fatal("menu not open")
	}
	r.route(platformInput{Kind: "press", X: 396, Y: 150, Button: pointerPrimary})
	r.route(platformInput{Kind: "release", X: 396, Y: 150, Button: pointerPrimary})
	r.Build(view)
	if open {
		t.Fatal("bar press left the menu open")
	}
}

func TestScrollbarIgnoredWhileCaptured(t *testing.T) {
	r := newRuntime()
	r.styles = css.Compile(css.UA(), css.Parse(`scroll{width:200px;height:200px} box.c{height:2000px} button{width:100px;height:20px}`))
	view := func(f *Frame) {
		root := f.Root()
		root.Button("Hold")
		root.Scroll().Box(Class("c"))
	}
	r.Build(view)
	r.route(platformInput{Kind: "press", X: 10, Y: 10, Button: pointerPrimary})
	r.route(platformInput{Kind: "motion", X: 196, Y: 100})
	if r.state.barHover.id != "" {
		t.Fatal("bar hovered during another control's capture")
	}
	if c := r.cursor(); c != css.KeywordPointer {
		t.Fatalf("captured button lost its cursor: %v", c)
	}
}

func TestScrollbarOuterBarWins(t *testing.T) {
	r := newRuntime()
	r.styles = css.Compile(css.UA(), css.Parse(`scroll.o{width:200px;height:200px} scroll.i{width:200px;height:400px;flex-shrink:0} box.c{height:2000px}`))
	var outer string
	view := func(f *Frame) {
		o := f.Root().Scroll(Class("o"))
		outer = idKey(o.element.identity)
		o.Scroll(Class("i")).Box(Class("c"))
	}
	r.Build(view)
	if bar, _, ok := r.barAt(197, 100); !ok || bar.id != outer {
		t.Fatalf("bar %+v, want outer %s", bar, outer)
	}
}

func TestScrollbarHoverHidesRowHover(t *testing.T) {
	h := newVirtual(1000, 20)
	h.listHeight = "height:200px;width:200px"
	h.build()
	h.r.route(platformInput{Kind: "motion", X: 100, Y: 50})
	h.build()
	if h.r.state.hover == nil {
		t.Fatal("row not hovered")
	}
	h.r.route(platformInput{Kind: "motion", X: 196, Y: 50})
	h.build()
	if h.r.state.hover != nil || h.r.state.barHover.id == "" {
		t.Fatalf("hover %v bar %+v", h.r.state.hover, h.r.state.barHover)
	}
	// A drag released off the bar re-hits: the bar is no longer hovered.
	h.r.route(platformInput{Kind: "press", X: 196, Y: 5, Button: pointerPrimary})
	h.r.route(platformInput{Kind: "motion", X: 100, Y: 5})
	h.r.route(platformInput{Kind: "release", X: 100, Y: 5, Button: pointerPrimary})
	if h.r.state.barHover.id != "" {
		t.Fatalf("bar hover after release off the bar: %+v", h.r.state.barHover)
	}
}

func TestScrollbarLeaveEndsDrag(t *testing.T) {
	h := newScrollHarness()
	h.r.route(platformInput{Kind: "press", X: 195, Y: 10, Button: pointerPrimary})
	h.r.route(platformInput{Kind: "leave"})
	h.r.route(platformInput{Kind: "motion", X: 195, Y: 300})
	h.r.Build(h.view)
	if h.y() != 0 || h.r.state.barDrag.bar.id != "" {
		t.Fatalf("drag continued after leave: offset %v", h.y())
	}
}

func TestScrollbarTrackClickKeepsRowUnhovered(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newVirtual(1000, 20)
		h.listHeight = "height:200px;width:200px"
		h.build()
		h.r.route(platformInput{Kind: "motion", X: 196, Y: 150})
		h.r.route(platformInput{Kind: "press", X: 196, Y: 150, Button: pointerPrimary})
		h.r.route(platformInput{Kind: "release", X: 196, Y: 150, Button: pointerPrimary})
		h.r.route(platformInput{Kind: "press", X: 196, Y: 150, Button: pointerSecondary})
		h.r.route(platformInput{Kind: "release", X: 196, Y: 150, Button: pointerSecondary})
		for h.r.Build(h.view) {
			time.Sleep(16 * time.Millisecond)
		}
		if h.r.state.hover != nil || h.r.state.barHover.id == "" {
			t.Fatalf("hover %v bar %+v after track click", h.r.state.hover, h.r.state.barHover)
		}
	})
}
