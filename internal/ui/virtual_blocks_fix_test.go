package ui

import (
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TopRow sees past the sliver too, so that jumps computed from it advance.
func TestBlocksTopRowFractional(t *testing.T) {
	for _, height := range []float64{40.3, 40.5, 39.7} {
		h := newBlockList(t, 1000, []Block{{After: 10, Key: "a", Estimate: 1}}, map[string]float64{"a": height})
		h.scrollTo(100)
		for i := range 3 {
			require.Equal(t, 100+i, h.top, "height %g", height)
			h.scrollTo(h.top + 1)
		}
	}
}

// Percentages inside a block resolve against its content and do not feed back.
func TestBlocksPercentChild(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newBlockList(t, 100, []Block{{After: 1, Key: "a", Estimate: 10}}, map[string]float64{"a": 50})
		view := func(f *Frame) {
			rows := f.Root().VirtualList(100, 20, nil, Key("vl"), Inline("height:200px"), Blocks(h.blocks))
			for i := rows.First(); i < rows.Last(); i++ {
				rows.Row(i)
				for _, b := range rows.BlocksAfter(i) {
					node, _ := rows.Block(b.Key)
					column := node.Column(Inline("min-height:150%"))
					column.Box(Inline("height:50px"))
				}
			}
		}
		builds := 0
		for range 100 {
			time.Sleep(16 * time.Millisecond)
			h.r.Redraw()
			h.r.Build(view)
			builds++
		}
		require.Equal(t, 100, builds)
		h.r.Build(view)
		assert.False(t, h.r.Build(view), "idle")
		assert.Equal(t, 50.0, h.node("a").Border.H)
	})
}

// Repeated height changes above the viewport must not add up their rounding.
func TestBlocksNoDrift(t *testing.T) {
	for _, tc := range []struct {
		step  float64
		steps int
		scale float64
	}{{19.2, 20, 1}, {0.4, 50, 1}, {0.3, 60, 2}, {-0.4, 50, 1}} {
		for _, wheeled := range []bool{false, true} {
			t.Run(fmt.Sprintf("%g x %d scale %g wheel %v", tc.step, tc.steps, tc.scale, wheeled), func(t *testing.T) {
				// In the overscan above row 100: built, so it is measured.
				h := newBlockList(t, 1000, []Block{{After: 98, Key: "a", Estimate: 1}}, map[string]float64{"a": 100})
				h.r.scale = tc.scale
				h.settle()
				h.scrollTo(100)
				if wheeled {
					h.wheel(7)
				}
				row := 101
				before := h.y(t, row)
				for i := range tc.steps {
					h.heights["a"] += tc.step
					h.build() // the frame showing the change
					require.InDelta(t, h.heights["a"], h.node("a").Border.H, 0.01, "measured")
					require.InDelta(t, before, h.y(t, row), 0.5/tc.scale+0.01, "step %d", i)
					h.build()
					require.InDelta(t, before, h.y(t, row), 0.5/tc.scale+0.01, "step %d", i)
				}
			})
		}
	}
}

// Percentage heights would make a block grow with the content that holds it.
func TestBlocksPercentHeightGoesIdle(t *testing.T) {
	for _, style := range []string{"min-height:100%", "height:100%", "height:150%", "flex-basis:100%", "max-height:1%"} {
		for _, keyed := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s key %v", style, keyed), func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					h := newBlockList(t, 100, []Block{{After: 8, Key: "a", Estimate: 10}}, map[string]float64{"a": 50})
					h.blockStyle = style
					h.settle()
					if keyed {
						h.click(300, 5)
						h.sel.Set(8)
						h.r.route(platformInput{Kind: "key", Key: keyEvent{Name: "down", Pressed: true}})
					}
					builds := 0
					for range 100 {
						time.Sleep(16 * time.Millisecond)
						if h.r.Build(h.view) {
							builds++
						}
					}
					assert.Less(t, builds, 20)
					assert.Equal(t, 50.0, h.node("a").Border.H)
				})
			})
		}
	}
}

func TestBlocksHidden(t *testing.T) {
	h := newBlockList(t, 100, []Block{{After: 1, Key: "a", Estimate: 80}}, map[string]float64{"a": 50})
	h.blockStyle = "display:none"
	h.settle()
	assert.Equal(t, 40.0, h.y(t, 2))
	total, _ := h.list().vm.extent()
	assert.Equal(t, 2000.0, total)
}

func (h *blockList) animate(t *testing.T, frames int, during func(int)) {
	t.Helper()
	for i := range frames {
		if during != nil {
			during(i)
		}
		time.Sleep(16 * time.Millisecond)
		h.r.Build(h.view)
	}
}

// ScrollTo aims at a row, not at the offset its estimated heights gave it.
func TestBlocksScrollToFollowsRow(t *testing.T) {
	for _, tc := range []struct {
		name   string
		block  Block
		height float64
		row    int
		offset float64
	}{
		{"taller block near the end", Block{After: 994, Key: "a", Estimate: 10}, 500, 998, 20300},
		{"last row", Block{After: 997, Key: "a", Estimate: 10}, 500, 999, 20300},
		{"shorter block near the end", Block{After: 994, Key: "a", Estimate: 500}, 10, 998, 19810},
		{"taller block above the row", Block{After: 499, Key: "a", Estimate: 10}, 500, 500, 10500},
		{"already at the estimated end", Block{After: 998, Key: "a", Estimate: 0}, 500, 999, 20300},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newBlockList(t, 1000, []Block{tc.block}, map[string]float64{"a": tc.height})
				h.to = tc.row
				h.build()
				h.animate(t, 200, nil)
				assert.InDelta(t, tc.offset, h.offset(), 1)
				require.NotNil(t, h.node(tc.row))
				assert.False(t, h.r.Build(h.view), "idle")
				// Once settled, the request is over.
				y := h.y(t, tc.row)
				h.heights["a"] += 30
				h.build()
				h.animate(t, 100, nil)
				if tc.block.After < h.top { // the block is above the view
					assert.InDelta(t, y, h.y(t, tc.row), 1)
				}
			})
		})
	}
}

// The user scrolling ends the request, whatever is measured afterwards.
func TestBlocksScrollToUserScroll(t *testing.T) {
	for _, tc := range []struct {
		name string
		user func(h *blockList)
	}{
		{"wheel", func(h *blockList) {
			h.r.route(platformInput{Kind: "axis", X: 10, Y: 10, DY: -15, Value120Y: -120, Source: AxisSourceWheel})
		}},
		{"touchpad", func(h *blockList) {
			h.r.route(platformInput{Kind: "axis", X: 10, Y: 10, DY: -40, Source: AxisSourceContinuous})
		}},
		{"key", func(h *blockList) {
			h.r.route(platformInput{Kind: "motion", X: 10, Y: 10})
			h.r.route(key("Page_Up"))
		}},
		{"scrollbar", func(h *blockList) {
			h.r.route(platformInput{Kind: "motion", X: 396, Y: 20})
			h.r.route(platformInput{Kind: "press", X: 396, Y: 20, Button: pointerPrimary})
			h.r.route(platformInput{Kind: "release", X: 396, Y: 20, Button: pointerPrimary})
		}},
		{"another request", func(h *blockList) { h.to = 100 }},
		{"press", func(h *blockList) {
			h.r.route(platformInput{Kind: "motion", X: 10, Y: 10})
			h.r.route(platformInput{Kind: "press", X: 10, Y: 10, Button: pointerPrimary})
			h.r.route(platformInput{Kind: "release", X: 10, Y: 10, Button: pointerPrimary})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newBlockList(t, 1000, []Block{{After: 994, Key: "a", Estimate: 10}}, map[string]float64{"a": 500})
				h.to = 998
				h.build()
				h.animate(t, 3, nil) // the block is not built yet
				require.Nil(t, h.node("a"))
				tc.user(h)
				h.r.Redraw()
				h.animate(t, 200, nil)
				assert.Less(t, h.offset(), 20000.0)
			})
		})
	}
}

// A replaced block is estimated first and measured next: both use the row that
// was first visible before the change.
func TestBlocksReplacedKeepsAnchor(t *testing.T) {
	for _, estimate := range []float64{0, 10, 60, 150, 500} {
		t.Run(fmt.Sprintf("middle estimate %g", estimate), func(t *testing.T) {
			h := newBlockList(t, 1000, []Block{{After: 100, Key: "draft", Estimate: 150}}, map[string]float64{"draft": 150, "saved": 150})
			h.scrollTo(100)
			h.wheel(90)
			require.Equal(t, 80.0, h.y(t, 101))
			h.blocks = []Block{{After: 100, Key: "saved", Estimate: estimate}}
			h.build()
			assert.Equal(t, 80.0, h.y(t, 101))
			h.settle()
			assert.Equal(t, 80.0, h.y(t, 101))
		})
		// A small estimate shortens the content and clamps the offset.
		t.Run(fmt.Sprintf("end estimate %g", estimate), func(t *testing.T) {
			h := newBlockList(t, 1000, []Block{{After: 998, Key: "draft", Estimate: 300}}, map[string]float64{"draft": 300, "saved": 300})
			h.scrollTo(993)
			require.Equal(t, 0.0, h.y(t, 993))
			h.blocks = []Block{{After: 998, Key: "saved", Estimate: estimate}}
			h.build()
			assert.Equal(t, 0.0, h.y(t, 993))
			h.settle()
			assert.Equal(t, 0.0, h.y(t, 993))
		})
	}
}

// A block that never stops changing must not keep a keyboard reveal asking for
// frames.
func TestBlocksRevealRetriesAreBounded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newBlockList(t, 100, []Block{{After: 8, Key: "a", Estimate: 10}}, map[string]float64{"a": 50})
		view := func(f *Frame) {
			h.heights["a"] += 2
			h.view(f)
		}
		h.click(300, 5)
		h.sel.Set(8)
		h.r.route(platformInput{Kind: "key", Key: keyEvent{Name: "down", Pressed: true}})
		builds := 0
		for range 100 {
			time.Sleep(16 * time.Millisecond)
			if h.r.Build(view) {
				builds++
			}
		}
		assert.Less(t, builds, 10)
	})
}

// ScrollTo starts again for a block that changes in the build where the list
// came to rest, but not for ever.
func TestBlocksScrollToRestartsAreBounded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newBlockList(t, 1000, []Block{{After: 999, Key: "a", Estimate: 50}}, map[string]float64{"a": 50})
		view := func(f *Frame) {
			// The end block, below the anchor, grows whenever the motion rests.
			if a := h.r.state.motion["root/k2:vl"]; a != nil && a.y.aiming && !a.y.Active() {
				h.heights["a"] += 10
			}
			h.view(f)
		}
		h.to = 999
		h.r.Redraw()
		h.r.Build(view)
		for range 300 {
			time.Sleep(16 * time.Millisecond)
			h.r.Build(view)
		}
		require.Contains(t, h.r.state.motion, "root/k2:vl")
		assert.False(t, h.r.state.motion["root/k2:vl"].y.aiming)
		assert.Equal(t, 19850.0+10*aimRetries, h.offset())
	})
}
