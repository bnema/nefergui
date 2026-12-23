package ui

import (
	"testing"
	"testing/synctest"
	"time"

	"bnema.dev/nefergui/internal/layout"
	"github.com/stretchr/testify/require"
)

func virtualTopView(h *virtualHarness, top *int) func(*Frame) {
	return func(f *Frame) {
		rows := f.Root().VirtualList(h.count, h.rh, nil, Key("vl"), Inline(h.listHeight))
		*top = rows.TopRow()
		h.first = rows.First()
		for i := rows.First(); i < rows.Last(); i++ {
			rows.Row(i).Text("row")
		}
	}
}

func TestVirtualListRemapsSettledScroll(t *testing.T) {
	for _, tc := range []struct {
		name          string
		before, after int
		offset        float64
	}{
		{"exact zone", 1_000_000, 1_500_000, 40},
		{"compressed zone", 1_000_000, 1_500_000, 1505},
		{"near end", 1_000_000, 1_500_000, 19_999_700},
		{"uncapped growth", 1000, 1500, 1505},
		{"shrink clamps", 1_000_000, 500_000, 19_999_700},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const rh, view = 20, 200
			h := newVirtual(tc.before, rh)
			id := idKey(h.list().identity)
			h.r.setScroll(id, layout.Size{H: virtualScroll(tc.before, rh, view, tc.offset)})
			var top int
			build := virtualTopView(h, &top)
			h.r.Redraw()
			h.r.Build(build)
			first := h.first
			h.count = tc.after
			h.r.Redraw()
			h.r.Build(build)
			want := min(tc.offset, float64(tc.after)*rh-view)
			require.Equal(t, int(want/rh), top)
			got := resultByID(h.r.output.Tree, id).ScrollY
			require.InDelta(t, want, virtualOffset(tc.after, rh, view, got), 1e-6)
			if want == tc.offset {
				require.Equal(t, first, h.first)
			}
		})
	}
}

func TestVirtualListRemapsWheelTarget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		run := func(grow bool) int {
			h := newVirtual(1_349_656, 20)
			id := idKey(h.list().identity)
			h.r.setScroll(id, layout.Size{H: 510})
			var top int
			view := virtualTopView(h, &top)
			h.r.Redraw()
			h.r.Build(view)
			h.r.route(wheel(600))
			h.r.Build(view)
			for i := 0; i < 30; i++ {
				time.Sleep(40 * time.Millisecond)
				// Partial model updates invalidate the view without sending input.
				if i%3 == 1 && grow {
					h.count += 9_234
					h.r.Redraw()
				}
				h.r.Build(view)
				if i == 1 && grow {
					require.True(t, h.r.state.motion[id].y.Active())
					require.False(t, h.r.deadline.IsZero(), "count update must leave an animation frame scheduled")
				}
			}
			require.False(t, h.r.state.motion[id].y.Active())
			n := resultByID(h.r.output.Tree, id)
			offset := virtualOffset(h.count, h.rh, n.Content.H, n.ScrollY)
			require.InDelta(t, top, offset/h.rh, 1, "painted offset must reach the destination row")
			return top
		}
		require.Equal(t, run(false), run(true))
	})
}

func TestVirtualListRemapsGeometry(t *testing.T) {
	for _, tc := range []struct {
		name     string
		row      float64
		height   string
		viewport float64
	}{
		{"row height", 25, "height:200px", 200},
		{"viewport", 20, "height:400px", 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const offset = 12345678
			h := newVirtual(1_000_000, 20)
			id := idKey(h.list().identity)
			h.r.setScroll(id, layout.Size{H: virtualScroll(h.count, h.rh, 200, offset)})
			h.build()
			h.rh, h.listHeight = tc.row, tc.height
			h.build()
			// The next build sees the viewport produced by layout.
			h.r.Build(h.view)
			n := resultByID(h.r.output.Tree, id)
			require.Equal(t, tc.viewport, n.Content.H)
			require.InDelta(t, offset, virtualOffset(h.count, h.rh, n.Content.H, n.ScrollY), 1e-6)
		})
	}
}

func TestVirtualListRemapsScrollbarDrag(t *testing.T) {
	h := newVirtual(1_000_000, 20)
	id := idKey(h.list().identity)
	seed := h.r.snapScroll(virtualScroll(h.count, h.rh, 200, 10_000_005))
	want := virtualOffset(h.count, h.rh, 200, seed)
	h.r.setScroll(id, layout.Size{H: seed})
	h.build()
	n := resultByID(h.r.output.Tree, id)
	g, ok := h.r.barGeom(h.list(), n, true)
	require.True(t, ok)
	x, y := g.thumb.X+g.thumb.W/2, g.thumb.Y+g.thumb.H/2
	h.r.route(platformInput{Kind: "press", X: x, Y: y, Button: pointerPrimary})
	require.Equal(t, id, h.r.state.barDrag.bar.id)
	h.count += 500_000
	h.build()
	before := h.r.state.scroll[id].H
	require.InDelta(t, want, virtualOffset(h.count, h.rh, 200, before), 1e-6)
	h.r.route(platformInput{Kind: "motion", X: x, Y: y})
	require.Equal(t, before, h.r.state.scroll[id].H, "stationary pointer must not restore the old offset")
	n = resultByID(h.r.output.Tree, id)
	g, ok = h.r.barGeom(h.list(), n, true)
	require.True(t, ok)
	h.r.route(platformInput{Kind: "motion", X: x, Y: y + 5})
	require.Equal(t, h.r.snapScroll(before+5*g.span/g.travel), h.r.state.scroll[id].H)
}

func TestVirtualListGrowthAndHomeReanchorScrollbarDrag(t *testing.T) {
	h := newVirtual(1_000_000, 20)
	h.sel = &IndexSelection{}
	h.sel.Set(500_000)
	h.build()
	h.r.setFocus(h.list(), true)
	id := idKey(h.list().identity)
	seed := h.r.snapScroll(virtualScroll(h.count, h.rh, 200, 10_000_005))
	h.r.setScroll(id, layout.Size{H: seed})
	h.build()
	n := resultByID(h.r.output.Tree, id)
	g, ok := h.r.barGeom(h.list(), n, true)
	require.True(t, ok)
	x, y := g.thumb.X+g.thumb.W/2, g.thumb.Y+g.thumb.H/2
	h.r.route(platformInput{Kind: "press", X: x, Y: y, Button: pointerPrimary})
	require.Equal(t, id, h.r.state.barDrag.bar.id)
	h.count += 500_000
	h.key("home", false, false)
	require.Zero(t, h.r.state.scroll[id].H)
	h.r.route(platformInput{Kind: "motion", X: x, Y: y})
	require.Zero(t, h.r.state.scroll[id].H, "stationary pointer must not undo Home")
}

func TestVirtualListRemapsFlingDestination(t *testing.T) {
	h := newVirtual(1_000_000, 20)
	id := idKey(h.list().identity)
	h.r.setScroll(id, layout.Size{H: 40})
	m := &h.r.scrollAxesFor(id).y
	m.mode, m.vel, m.last = scrollFling, 1000, time.Now()
	want := virtualOffset(h.count, h.rh, 200, m.Target())
	h.count += 500_000
	h.build()
	require.Equal(t, scrollFling, m.mode)
	require.InDelta(t, want, virtualOffset(h.count, h.rh, 200, m.Target()), 1e-6)
}

func TestVirtualListWheelTravelIndependentOfCount(t *testing.T) {
	for _, tc := range []struct {
		name          string
		count, growTo int
	}{
		{"uncapped", 1000, 0},
		{"smaller capped", 941_504, 0},
		{"larger capped", 1_497_392, 0},
		{"growing capped", 941_504, 1_497_392},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				const row, viewport, start = 20, 200, 400
				h := newVirtual(tc.count, row)
				id := idKey(h.list().identity)
				h.r.setScroll(id, layout.Size{H: virtualScroll(h.count, row, viewport, start)})
				var top int
				view := virtualTopView(h, &top)
				h.r.Redraw()
				h.r.Build(view)
				h.r.route(wheel(600))
				h.r.Build(view)
				for i := range 30 {
					time.Sleep(16 * time.Millisecond)
					if i == 2 && tc.growTo > 0 {
						require.True(t, h.r.state.motion[id].y.Active())
						h.count = tc.growTo
						h.r.Redraw()
					}
					h.r.Build(view)
				}
				want := 5 * wheelStep(viewport) / row
				require.False(t, h.r.state.motion[id].y.Active())
				require.Equal(t, int(want), top-start/row)
				n := resultByID(h.r.output.Tree, id)
				require.InDelta(t, want, (virtualOffset(h.count, row, viewport, n.ScrollY)-start)/row, 0.2)
			})
		})
	}
	t.Run("10M settled notches", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			const viewport, start = 200, 400
			h := newVirtual(10_000_000, 20)
			id := idKey(h.list().identity)
			h.r.setScroll(id, layout.Size{H: virtualScroll(h.count, h.rh, viewport, start)})
			h.build()
			previous := float64(start)
			for notch := 1; notch <= 5; notch++ {
				h.r.route(wheel(120))
				for range 30 {
					time.Sleep(16 * time.Millisecond)
					if !h.r.Build(h.view) {
						break
					}
				}
				m := &h.r.state.motion[id].y
				require.False(t, m.Active())
				offset := virtualOffset(h.count, h.rh, viewport, m.Pos())
				require.InDelta(t, wheelStep(viewport), offset-previous, 0.1, "notch %d", notch)
				previous = offset
			}
		})
	})
}

func TestVirtualListDirectTravelInVirtualPixels(t *testing.T) {
	for _, source := range []AxisSource{AxisSourceFinger, AxisSourceContinuous, AxisSourceUnknown} {
		const row, viewport, start, delta = 20, 200, 400, 200
		h := newVirtual(1_497_392, row)
		id := idKey(h.list().identity)
		h.r.setScroll(id, layout.Size{H: virtualScroll(h.count, row, viewport, start)})
		h.build()
		h.r.route(platformInput{Kind: "axis", X: 10, Y: 10, Source: source, DY: delta})
		h.build()
		got := resultByID(h.r.output.Tree, id).ScrollY
		require.InDelta(t, start+delta, virtualOffset(h.count, row, viewport, got), 2, "source %v", source)
	}
	for _, tc := range []struct {
		name           string
		release, delta float64
		interval       time.Duration
	}{
		{"compressed release", 430, 15, 10 * time.Millisecond},
		{"down across join", 30, 15, 10 * time.Millisecond},
		{"up across join", 300, -15, 10 * time.Millisecond},
		{"above speed cap", 30, 15, time.Millisecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				travel := func(count int) float64 {
					const viewport = 200
					h := newVirtual(count, 20)
					id := idKey(h.list().identity)
					h.r.setScroll(id, layout.Size{H: virtualScroll(count, h.rh, viewport, tc.release-2*tc.delta)})
					h.build()
					finger := platformInput{Kind: "axis", X: 10, Y: 10, Source: AxisSourceFinger, DY: tc.delta}
					h.r.route(finger)
					time.Sleep(tc.interval)
					h.r.route(finger)
					m := &h.r.state.motion[id].y
					start := virtualOffset(count, h.rh, viewport, m.Pos())
					finger.DY, finger.StopY = 0, true
					h.r.route(finger)
					require.Equal(t, scrollFling, m.mode, "count %d", count)
					for range 150 {
						time.Sleep(16 * time.Millisecond)
						if !h.r.Build(h.view) {
							break
						}
					}
					require.False(t, m.Active())
					return virtualOffset(count, h.rh, viewport, m.Pos()) - start
				}
				// Ordinary flings discard up to stop speed × tau at settlement.
				require.InDelta(t, travel(1000), travel(10_000_000), scrollFlingStopVel*scrollFlingTau+0.1)
			})
		})
	}
}

func TestVirtualListFailedGrowthDoesNotRemapTwice(t *testing.T) {
	const row, viewport, offset = 20, 200, 1505
	h := newVirtual(1_000_000, row)
	id := idKey(h.list().identity)
	old := layout.Size{H: virtualScroll(h.count, row, viewport, offset)}
	h.r.setScroll(id, old)
	h.build()
	h.count = 1_500_000
	h.r.Redraw()
	require.False(t, h.r.Build(func(f *Frame) {
		h.view(f)
		n := Node{frame: f, element: f.root, generation: f.generation}
		for range 300 {
			n = n.Box()
		}
	}))
	require.ErrorIs(t, h.r.layoutErr, layout.ErrDepth)
	h.build()
	n := resultByID(h.r.output.Tree, id)
	require.InDelta(t, offset, virtualOffset(h.count, row, viewport, n.ScrollY), 1e-6)
}

func TestUncappedVirtualListDownAfterViewportShrink(t *testing.T) {
	h := newVirtual(1000, 20)
	id := idKey(h.list().identity)
	h.r.setScroll(id, layout.Size{H: 19800})
	h.build()
	h.listHeight = "height:100px"
	h.build()
	n := resultByID(h.r.output.Tree, id)
	require.Equal(t, float64(100), n.Content.H)
	require.True(t, h.r.keyScrollOn(h.list(), n, "down", false, time.Now()))
	require.Equal(t, float64(19840), h.r.state.motion[id].y.Target())
}

func TestVirtualListRemappedFlingSettlesAtOldEnd(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const row, viewport = 20, 200
		h := newVirtual(1_000_000, row)
		id := idKey(h.list().identity)
		h.r.setScroll(id, layout.Size{H: virtualCap - viewport - 10})
		m := &h.r.scrollAxesFor(id).y
		m.mode, m.vel, m.last = scrollFling, 1000, time.Now()
		h.count = 1_500_000
		h.build()
		require.True(t, m.Active())
		for range 60 {
			time.Sleep(16 * time.Millisecond)
			if !h.r.Build(h.view) {
				break
			}
		}
		require.False(t, m.Active())
		require.InDelta(t, 19_999_800, virtualOffset(h.count, row, viewport, m.Pos()), 1e-6)
		n := resultByID(h.r.output.Tree, id)
		require.InDelta(t, 19_999_800, virtualOffset(h.count, row, viewport, n.ScrollY), 2)
	})
}

func TestVirtualListViewportGrowthRemapsBeforeClamp(t *testing.T) {
	for _, moving := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			h := newVirtual(1_000_000, 20)
			id := idKey(h.list().identity)
			offset := float64(virtualCap - 200)
			if moving {
				offset -= 100
			}
			h.r.setScroll(id, layout.Size{H: offset})
			h.build()
			if moving {
				h.r.scrollAxesFor(id).y.ScrollTo(virtualCap-200, time.Now())
			}
			h.listHeight = "height:400px"
			h.build()
			require.True(t, h.r.Build(h.view))
			if moving {
				require.True(t, h.r.state.motion[id].y.Active())
				for range 40 {
					time.Sleep(16 * time.Millisecond)
					h.r.Build(h.view)
				}
			}
			n := resultByID(h.r.output.Tree, id)
			require.InDelta(t, 19_999_600, virtualOffset(h.count, h.rh, n.Content.H, n.ScrollY), 1e-6)
		})
	}
}

func TestVirtualListRemapsAfterKeyedSiblingReorder(t *testing.T) {
	r := newRuntime()
	count, reordered := 1_000_000, false
	var id string
	view := func(f *Frame) {
		root := f.Root()
		if reordered {
			root.Box(Key("peer"))
		}
		rows := root.VirtualList(count, 20, nil, Key("list"), Inline("height:200px"))
		if reordered {
			require.Nil(t, rows.box.element.prev)
		}
		if !reordered {
			root.Box(Key("peer"))
		}
		id = idKey(rows.box.element.identity)
		for i := rows.First(); i < rows.Last(); i++ {
			rows.Row(i).Text("row")
		}
	}
	build := func() { r.Redraw(); require.True(t, r.Build(view)) }
	build()
	build()
	oldID := id
	r.setScroll(id, layout.Size{H: virtualScroll(count, 20, 200, 1505)})
	build()
	count, reordered = 1_500_000, true
	build()
	require.Equal(t, oldID, id)
	n := resultByID(r.output.Tree, id)
	require.InDelta(t, 1505, virtualOffset(count, 20, n.Content.H, n.ScrollY), 1e-6)
}

func TestVirtualTableBodyRemapsOnGrowth(t *testing.T) {
	r := newRuntime()
	columns := []TableColumn{{Title: "Name", Width: 100}}
	count := 1_000_000
	var id string
	view := func(f *Frame) {
		table := f.Root().Table(columns, nil, count, 20, nil, Inline("height:300px"))
		id = idKey(table.rows.box.element.identity)
		for i := table.First(); i < table.Last(); i++ {
			table.Row(i).Cell().Text("row")
		}
	}
	build := func() { r.Redraw(); require.True(t, r.Build(view)) }
	build()
	build()
	n := resultByID(r.output.Tree, id)
	r.setScroll(id, layout.Size{H: virtualScroll(count, 20, n.Content.H, 1505)})
	build()
	count = 1_500_000
	build()
	n = resultByID(r.output.Tree, id)
	require.InDelta(t, 1505, virtualOffset(count, 20, n.Content.H, n.ScrollY), 1e-6)
}

func TestVirtualListRemapsTouchpadReleaseAtJoin(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newVirtual(1_000_000, 20)
		id := idKey(h.list().identity)
		h.r.setScroll(id, layout.Size{H: 20})
		h.build()
		finger := platformInput{Kind: "axis", X: 10, Y: 10, Source: AxisSourceFinger, DY: 20}
		h.r.route(finger)
		time.Sleep(8 * time.Millisecond)
		h.r.route(finger)
		h.build()
		require.Equal(t, float64(60), h.r.state.scroll[id].H)
		finger.DY, finger.StopY = 0, true
		h.r.route(finger)
		m := &h.r.state.motion[id].y
		require.Equal(t, scrollFling, m.mode)
		want := virtualOffset(h.count, h.rh, 200, m.Target())
		h.count = 1_500_000
		h.build()
		require.Equal(t, scrollFling, m.mode)
		require.InDelta(t, want, virtualOffset(h.count, h.rh, 200, m.Target()), 1e-6)
		for range 120 {
			time.Sleep(16 * time.Millisecond)
			if !h.r.Build(h.view) {
				break
			}
		}
		require.False(t, m.Active())
		require.InDelta(t, want, virtualOffset(h.count, h.rh, 200, m.Pos()), 1e-6)
	})
}

func TestCappedWheelReversalUsesEventPosition(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newVirtual(1_000_000, 20)
		id := idKey(h.list().identity)
		vm := h.list().vm
		h.r.setScroll(id, layout.Size{H: virtualScroll(h.count, h.rh, 200, 400)})
		h.build()
		h.r.route(wheel(120))
		time.Sleep(10 * time.Millisecond)
		h.r.route(wheel(120))
		time.Sleep(30 * time.Millisecond)
		h.r.route(wheel(-120))
		m := h.r.state.motion[id].y
		// The spring reaches 441.4 at reversal; one 40px notch back targets 401.4.
		require.InDelta(t, 441.4, virtualOffset(vm.count, vm.row, vm.viewport, m.Pos()), 0.1)
		require.InDelta(t, 401.4, virtualOffset(vm.count, vm.row, vm.viewport, m.Target()), 0.1)
	})
}

func TestCappedViewportChangeReanchorsScrollbarDrag(t *testing.T) {
	h := newVirtual(1_000_000, 20)
	id := idKey(h.list().identity)
	h.r.setScroll(id, layout.Size{H: virtualCap - 200})
	h.build()
	n := resultByID(h.r.output.Tree, id)
	g, ok := h.r.barGeom(h.list(), n, true)
	require.True(t, ok)
	x, y := g.thumb.X+g.thumb.W/2, g.thumb.Y+g.thumb.H/2
	h.r.route(platformInput{Kind: "press", X: x, Y: y, Button: pointerPrimary})
	require.Equal(t, id, h.r.state.barDrag.bar.id)
	// Shrinking the viewport leaves room for the old drag anchor to differ
	// from the remapped offset without both clamping to the same edge.
	h.listHeight = "height:100px"
	h.build()
	before := h.r.state.scroll[id].H
	h.r.route(platformInput{Kind: "motion", X: x, Y: y})
	require.Equal(t, before, h.r.state.scroll[id].H)
}

func TestCappedViewportChangeRemapsScrollByRequest(t *testing.T) {
	h := newVirtual(1_000_000, 20)
	id := idKey(h.list().identity)
	h.r.setScroll(id, layout.Size{H: virtualScroll(h.count, h.rh, 200, 15_000_000)})
	h.build()
	h.r.Redraw()
	require.True(t, h.r.Build(func(f *Frame) {
		rows := f.Root().VirtualList(h.count, h.rh, nil, Key("vl"), Inline("height:400px"))
		rows.ScrollBy(1000)
		for i := rows.First(); i < rows.Last(); i++ {
			rows.Row(i).Text("row")
		}
	}))
	require.InDelta(t, 15_001_000, virtualOffset(h.count, h.rh, 400, h.r.frame.scrollReqs[0].target), 1e-6)
}

func TestCappedViewportSecondLayoutFailureRestoresInReverse(t *testing.T) {
	h := newVirtual(1_000_000, 20)
	id := idKey(h.list().identity)
	original := layout.Size{H: virtualScroll(h.count, h.rh, 200, 1505)}
	h.r.setScroll(id, original)
	axes := h.r.scrollAxesFor(id)
	motion := *axes
	// Exercise the two commit stages directly so the test can inject a layout
	// error on the second pass without adding a hook to the runtime.
	list := &element{identity: h.list().identity, vm: virtualMapping{count: 1_500_000, row: 20, viewport: 200}}
	spacer := &element{}
	list.children = []*element{{children: []*element{spacer}}}
	f := &Frame{virtuals: []virtualRef{{scroll: list, remap: virtualRemap{h.list().vm, list.vm}}}}
	undo := h.r.commitVirtualScrolls(f.virtuals)
	input := &layout.Node{ID: id, Kind: layout.Scroll, HasFixedH: true, FixedH: 400}
	opts := layout.Options{Width: 400, Height: 600}
	out, err := layout.Layout(input, opts)
	require.NoError(t, err)
	undo, changed, _ := h.r.remapVirtualViewports(f, &out, undo)
	require.True(t, changed)
	require.Len(t, undo, 2)
	input.Kind = layout.Layer // a layer cannot be the layout root
	_, err = layout.Layout(input, opts)
	require.Error(t, err)
	h.r.restoreVirtualScrolls(undo, scrollbarDrag{})
	require.Equal(t, original, h.r.state.scroll[id])
	require.Equal(t, motion, *axes)
}
