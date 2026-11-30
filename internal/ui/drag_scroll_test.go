package ui

import (
	"testing"
	"testing/synctest"
	"time"
)

// dragScrollHarness is a list of count 20 px rows in a 200 px viewport that
// calls DragScroll(y) every frame.
type dragScrollHarness struct {
	r        *runtime
	count    int
	y        float64
	scrolled bool
	top      float64 // viewport top, surface space
}

func newDragScroll(count int) *dragScrollHarness {
	h := &dragScrollHarness{r: newRuntime(), count: count, y: 50}
	h.r.width, h.r.height = 400, 600
	h.r.Build(h.view)
	h.r.Redraw()
	h.r.Build(h.view)
	h.top = h.r.output.Tree.Children[0].Content.Y
	return h
}

func (h *dragScrollHarness) view(f *Frame) {
	rows := f.Root().VirtualList(h.count, 20, nil, Key("vl"), Inline("height:200px"))
	h.scrolled = rows.DragScroll(h.y)
	for i := rows.First(); i < rows.Last(); i++ {
		rows.Row(i).Text("row")
	}
}

func (h *dragScrollHarness) scroll() float64 {
	return h.r.state.scroll[idKey(h.r.committed.children[0].identity)].H
}

// run moves the pointer (one redraw, like a motion event), then builds the
// frames that become due over d, at 16 ms.
func (h *dragScrollHarness) run(d time.Duration) {
	h.r.Redraw()
	for end := time.Now().Add(d); time.Now().Before(end); {
		time.Sleep(16 * time.Millisecond)
		h.r.Build(h.view)
	}
}

// movedIn500ms is how far the list scrolls in 500 ms with the pointer at y.
func movedIn500ms(y float64) float64 {
	h := newDragScroll(10000)
	h.y = y
	start := h.scroll()
	h.run(500 * time.Millisecond)
	return h.scroll() - start
}

func TestDragScrollSpeed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		probe := newDragScroll(10000)
		bottom := probe.top + 200
		near, far, capped, beyond := movedIn500ms(bottom+10), movedIn500ms(bottom+50), movedIn500ms(bottom+100), movedIn500ms(bottom+300)
		if !(near > 0 && far > near && capped > far) {
			t.Fatalf("speed does not grow: %v %v %v", near, far, capped)
		}
		if beyond != capped {
			t.Fatalf("speed not capped: 100 px %v, 300 px %v", capped, beyond)
		}
		// 3000 px/s for about half a second (the first frame starts the clock).
		if capped < 1300 || capped > 1500 {
			t.Fatalf("capped speed: %v px in 500 ms", capped)
		}
		if inside := movedIn500ms(probe.top + 100); inside != 0 {
			t.Fatalf("scrolled with y inside: %v", inside)
		}
	})
}

func TestDragScrollFramesAndEdges(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newDragScroll(100) // 2000 px of rows, 1800 px of range
		h.y = h.top - 40        // above, already at the top
		h.r.Redraw()
		h.r.Build(h.view)
		if h.scrolled || !h.r.deadline.IsZero() {
			t.Fatalf("at the top: scrolled %v, deadline %v", h.scrolled, h.r.deadline)
		}
		h.y = h.top + 260
		h.r.Redraw()
		h.r.Build(h.view)
		if h.r.deadline.IsZero() {
			t.Fatal("no frame requested while dragging below")
		}
		h.run(100 * time.Millisecond)
		if !h.scrolled || h.scroll() == 0 {
			t.Fatal("not scrolling")
		}
		h.run(5 * time.Second)
		if h.scroll() != 1800 || h.scrolled || !h.r.deadline.IsZero() {
			t.Fatalf("at the bottom: scroll %v scrolled %v deadline %v", h.scroll(), h.scrolled, h.r.deadline)
		}
		// Back inside: no scroll and no more frames.
		h.y = h.top + 100
		h.r.Redraw()
		h.r.Build(h.view)
		if h.scrolled || !h.r.deadline.IsZero() {
			t.Fatal("frames requested with y inside")
		}
		h.y = h.top - 40
		h.run(200 * time.Millisecond)
		if h.scroll() >= 1800 {
			t.Fatal("did not scroll up")
		}
	})
}

func TestDragScrollShortList(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newDragScroll(5)
		h.y = h.top + 500
		h.run(200 * time.Millisecond)
		if h.scrolled || h.scroll() != 0 || !h.r.deadline.IsZero() {
			t.Fatalf("short list: scrolled %v scroll %v", h.scrolled, h.scroll())
		}
	})
}

// TestAllocDragScroll guards the DragScroll call itself while it scrolls:
// whole frames differ anyway, since scrolling builds other rows.
func TestAllocDragScroll(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newDragScroll(100000)
		h.y = h.top + 260
		h.run(100 * time.Millisecond)
		var allocs float64
		scrolled := false
		time.Sleep(16 * time.Millisecond)
		h.r.Redraw()
		h.r.Build(func(f *Frame) {
			rows := f.Root().VirtualList(h.count, 20, nil, Key("vl"), Inline("height:200px"))
			n := len(f.scrollReqs)
			id := idKey(rows.box.element.identity)
			saved := h.r.dragScrolls[id] // the previous frame's call
			allocs = testing.AllocsPerRun(50, func() {
				f.scrollReqs = f.scrollReqs[:n]
				h.r.dragScrolls[id] = saved // every call is the frame's first
				scrolled = rows.DragScroll(h.y)
			})
		})
		if !scrolled || allocs != 0 {
			t.Fatalf("DragScroll: scrolled %v, %v allocations", scrolled, allocs)
		}
	})
}
