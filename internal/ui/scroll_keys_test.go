package ui

import (
	"testing"
	"testing/synctest"
	"time"
)

// settleVirtual builds frames until the list stops moving.
func settleVirtual(t *testing.T, h *virtualHarness) {
	t.Helper()
	for range 400 {
		time.Sleep(16 * time.Millisecond)
		if !h.r.Build(h.view) {
			return
		}
	}
	t.Fatal("never settled")
}

func vlScroll(h *virtualHarness) float64 { return h.r.state.scroll[idKey(h.list().identity)].H }

func TestScrollKeysNilSelectionFallThrough(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newVirtual(1000, 20)
		h.r.route(key("tab"))
		h.r.Build(h.view)
		if !h.r.state.focus.same(h.list().identity) {
			t.Fatal("list not focused")
		}
		h.r.route(key("down"))
		h.r.Build(h.view)
		down := key("down")
		down.Key.Repeat = true
		h.r.route(down) // chains from the destination, not the position
		settleVirtual(t, h)
		if got := vlScroll(h); got != 2*scrollLine {
			t.Fatalf("scroll %v, want %v", got, 2*scrollLine)
		}
		h.r.route(key("end"))
		settleVirtual(t, h)
		if got := vlScroll(h); got != 1000*20-200 {
			t.Fatalf("end scroll %v", got)
		}
	})
}

func TestScrollKeysSelectionConsumes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newVirtual(1000, 20)
		h.sel = &IndexSelection{}
		h.build()
		h.r.route(key("tab"))
		h.r.route(key("down"))
		h.r.Build(h.view)
		settleVirtual(t, h)
		if lead, ok := h.sel.Lead(); !ok || lead != 0 || vlScroll(h) != 0 {
			t.Fatalf("lead %v %v scroll %v", lead, ok, vlScroll(h))
		}
	})
}

func TestScrollKeysHoverFallbackAndCtrl(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newScrollHarness()
		var got []KeyPress
		view := func(f *Frame) {
			h.view(f)
			got = append(got, f.Keys()...)
		}
		ctrl := key("down")
		ctrl.Ctrl, ctrl.Key.Ctrl = true, true
		h.r.route(ctrl)
		h.r.Build(view)
		if h.y() != 0 || len(got) != 1 || got[0].Name != "down" || !got[0].Ctrl {
			t.Fatalf("ctrl+down: scroll %v keys %+v", h.y(), got)
		}
		// Without hover there is no scroller: the key is unconsumed.
		got = got[:0]
		h.r.route(key("page_down"))
		h.r.Build(view)
		if h.y() != 0 || len(got) != 1 {
			t.Fatalf("no scroller: scroll %v keys %+v", h.y(), got)
		}
		got = got[:0]
		h.r.route(platformInput{Kind: "motion", X: 10, Y: 10})
		h.r.route(key("page_down"))
		h.r.Build(view)
		h.settle(t)
		if h.y() != 360 || len(got) != 0 {
			t.Fatalf("hover page_down: scroll %v keys %+v", h.y(), got)
		}
		shiftSpace := key("space")
		shiftSpace.Shift = true
		h.r.route(shiftSpace)
		h.settle(t)
		if h.y() != 0 {
			t.Fatalf("shift+space scroll %v", h.y())
		}
	})
}

func TestScrollKeysMenuConsumes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newScrollHarness()
		open := true
		var got []KeyPress
		view := func(f *Frame) {
			got = append(got, f.Keys()...)
			root := f.Root()
			root.Scroll(Key("s")).Box(Inline(h.content))
			m, _ := root.MenuButton("File", Open(&open))
			m.Item("New")
		}
		h.r.Build(view)
		h.r.Redraw()
		h.r.Build(view)
		if top := h.r.topLayer(); top == nil || top.layerKind != layerMenu {
			t.Fatal("menu not open")
		}
		h.r.route(platformInput{Kind: "motion", X: 10, Y: 10})
		h.r.route(key("down"))
		h.r.route(key("end"))
		j := key("j")
		j.Key.Text = "j"
		h.r.route(j)
		h.r.Build(view)
		time.Sleep(time.Second)
		h.r.Build(view)
		if h.y() != 0 {
			t.Fatalf("scrolled under an open menu: %v", h.y())
		}
		if len(got) != 0 {
			t.Fatalf("keys reached the app under a menu: %+v", got)
		}
	})
}

func TestScrollKeysReportsUnconsumed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newScrollHarness()
		var got []KeyPress
		view := func(f *Frame) {
			h.view(f)
			got = append(got, f.Keys()...)
		}
		h.r.route(platformInput{Kind: "motion", X: 10, Y: 10})
		j := key("j")
		j.Key.Text = "j"
		h.r.route(j)
		h.r.route(key("down"))
		h.r.Build(view)
		if len(got) != 1 || got[0].Name != "j" || got[0].Text != "j" {
			t.Fatalf("keys %+v", got)
		}
		h.settle(t)
		if len(got) != 1 || h.y() != scrollLine {
			t.Fatalf("keys reported twice or no scroll: %+v %v", got, h.y())
		}
	})
}

func TestScrollKeysEmptyKeysNoAllocs(t *testing.T) {
	h := newScrollHarness()
	n := 0
	with := func(f *Frame) { h.view(f); n += len(f.Keys()) }
	for range 3 {
		h.r.Redraw()
		h.r.Build(h.view)
		h.r.Redraw()
		h.r.Build(with)
	}
	base := testing.AllocsPerRun(10, func() { h.r.Redraw(); h.r.Build(h.view) })
	keys := testing.AllocsPerRun(10, func() { h.r.Redraw(); h.r.Build(with) })
	if keys > base || n != 0 {
		t.Fatalf("Keys allocs %v > %v (n %d)", keys, base, n)
	}
}

func TestRowsScrollToTopRowCapped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newVirtual(1_000_000, 20) // 20M px: capped
		var top []int
		jump := 0
		h2 := *h
		view := func(f *Frame) {
			rows := f.Root().VirtualList(h.count, h.rh, nil, Key("vl"), Inline(h.listHeight))
			h2.first, h2.last = rows.First(), rows.Last()
			for i := rows.First(); i < rows.Last(); i++ {
				rows.Row(i).Text("row")
			}
			for range jump {
				rows.ScrollTo(rows.TopRow() + 250_000)
			}
			jump = 0
			top = append(top, rows.TopRow())
		}
		build := func() bool { return h.r.Build(view) }
		h.r.Redraw()
		build()
		jump = 2 // chains within one frame
		h.r.Redraw()
		build()
		if top[len(top)-1] != 500_000 {
			t.Fatalf("same-frame TopRow %d", top[len(top)-1])
		}
		time.Sleep(16 * time.Millisecond)
		jump = 1 // chains from the destination while moving
		if !build() {
			t.Fatal("no frame while moving")
		}
		for range 400 {
			time.Sleep(16 * time.Millisecond)
			if !build() {
				break
			}
		}
		if got := top[len(top)-1]; got != 750_000 {
			t.Fatalf("TopRow %d, want 750000", got)
		}
		if h2.first > 750_000 || h2.last <= 750_000+200/20 {
			t.Fatalf("rows [%d,%d)", h2.first, h2.last)
		}
	})
}
