package ui

import (
	"math"
	"testing"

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
	g, ok := scrollbarAxis(n, s, true, total, false)
	if !ok || g.thumb.H != scrollbarMinThumb {
		t.Fatalf("capped thumb %+v ok %v", g.thumb, ok)
	}
	if mid := g.thumb.Y + g.thumb.H/2; math.Abs(mid-100) > 0.01 {
		t.Fatalf("thumb mid %v, want 100", mid)
	}
	// The virtual total, not the capped layout height, sizes the thumb.
	n.ContentSize.H = 2000
	g, _ = scrollbarAxis(n, s, true, 4000, false)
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
