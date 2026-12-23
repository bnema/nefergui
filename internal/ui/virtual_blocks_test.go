package ui

import (
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"bnema.dev/nefergui/internal/layout"
)

// blockList is a 200px list of 20px rows with blocks. A block holds a box of
// its height, or a textarea when edited.
type blockList struct {
	r       *runtime
	count   int
	sel     IndexSelection
	blocks  []Block
	heights map[string]float64
	// blockStyle styles the vlblock elements.
	blockStyle string
	edit       string // key of the block holding a textarea
	value      string
	sheet      []ContainerOption
	rows       Rows // of the last frame, for its plain fields
	built      []string
	to         int // ScrollTo request, or -1
	top        int // TopRow of the last frame
	pressed    int
	hit        TextHit
	hitAt      *[2]float64
}

func newBlockList(t *testing.T, count int, blocks []Block, heights map[string]float64) *blockList {
	h := &blockList{r: textHitRuntime(t), count: count, blocks: blocks, heights: heights, to: -1}
	h.r.width, h.r.height = 400, 600
	h.settle()
	return h
}

func (h *blockList) view(f *Frame) {
	opts := append([]ContainerOption{Key("vl"), Inline("height:200px"), Blocks(h.blocks)}, h.sheet...)
	rows := f.Root().VirtualList(h.count, 20, &h.sel, opts...)
	h.rows, h.built, h.top = rows, h.built[:0], rows.TopRow()
	if h.to >= 0 {
		rows.ScrollTo(h.to)
		h.to = -1
	}
	if rows.Press().Pressed() {
		h.pressed++
	}
	if h.hitAt != nil {
		h.hit, _ = rows.TextAt(h.hitAt[0], h.hitAt[1])
	}
	after := func(i int) {
		for _, b := range rows.BlocksAfter(i) {
			var styles []ContainerOption
			if h.blockStyle != "" {
				styles = append(styles, Inline(h.blockStyle))
			}
			node, ok := rows.Block(b.Key, styles...)
			if !ok {
				panic("BlocksAfter returned a block that is not to be built: " + b.Key)
			}
			h.built = append(h.built, b.Key)
			if b.Key == h.edit {
				node.Textarea("area", &h.value, Inline("height:60px"))
			} else {
				node.Box(Inline(fmt.Sprintf("height:%gpx", h.heights[b.Key])))
			}
		}
	}
	after(rows.First() - 1)
	for i := rows.First(); i < rows.Last(); i++ {
		row := rows.Row(i)
		row.Text("row", TextOffset(0))
		after(i)
	}
}

func (h *blockList) build() { h.r.Redraw(); h.r.Build(h.view) }

func (h *blockList) settle() {
	for range 4 {
		h.build()
	}
}

func (h *blockList) list() *element { return h.r.committed.children[0] }

// y is the top of the built row i or block key, from the top of the viewport.
func (h *blockList) y(t *testing.T, item any) float64 {
	t.Helper()
	n := h.node(item)
	require.NotNil(t, n, "%v is not built", item)
	return n.Border.Y - resultByID(h.r.output.Tree, idKey(h.list().identity)).Content.Y
}

func (h *blockList) node(item any) *layout.Result {
	for _, e := range h.list().children[0].children {
		if i, ok := item.(int); ok && e.typ == "vlrow" && e.index == i || e.typ == "vlblock" && e.key == item {
			return resultByID(h.r.output.Tree, idKey(e.identity))
		}
	}
	return nil
}

func (h *blockList) wheel(dy float64) {
	h.r.route(platformInput{Kind: "axis", X: 10, Y: 10, DY: dy})
	h.settle()
}

func (h *blockList) offset() float64 {
	m := h.list().vm
	return m.offset(h.r.state.scroll[idKey(h.list().identity)].H)
}

func (h *blockList) scrollTo(i int) {
	h.to = i
	h.build()
	for id, a := range h.r.state.motion { // finish the animation
		if a.active() {
			h.r.setScroll(id, layout.Size{H: h.r.snapScroll(a.y.Target())})
		}
	}
	h.settle()
}

func (h *blockList) click(x, y float64) {
	h.r.route(platformInput{Kind: "motion", X: x, Y: y})
	h.r.route(platformInput{Kind: "press", X: x, Y: y, Button: pointerPrimary})
	h.build()
	h.r.route(platformInput{Kind: "release", X: x, Y: y, Button: pointerPrimary})
	h.settle()
}

func (h *blockList) key(name string, ctrl bool) {
	h.r.route(platformInput{Kind: "key", Ctrl: ctrl, Key: keyEvent{Name: name, Pressed: true, Ctrl: ctrl}})
	h.settle()
}

func (h *blockList) text(s string) {
	h.r.route(platformInput{Kind: "key", Key: keyEvent{Name: s, Text: s, Pressed: true}})
	h.settle()
}

func TestBlocksPlacement(t *testing.T) {
	h := newBlockList(t, 1000, []Block{
		{After: -1, Key: "head", Estimate: 5},
		{After: 1, Key: "a", Estimate: 300},
		{After: 1, Key: "b", Estimate: 1},
		{After: 500, Key: "far", Estimate: 40},
	}, map[string]float64{"head": 30, "a": 50, "b": 25, "far": 40})
	for item, want := range map[any]float64{"head": 0, 0: 30, 1: 50, "a": 70, "b": 120, 2: 145} {
		assert.Equal(t, want, h.y(t, item), "%v", item)
	}
	assert.Equal(t, []string{"head", "a", "b"}, h.built)
	assert.Equal(t, 400.0, h.node("a").Border.W)
	total, _ := h.list().vm.extent()
	assert.Equal(t, 20000.0+30+50+25+40, total)
	assert.Equal(t, total, h.list().virtualTotal)
	assert.Equal(t, 10, h.rows.Visible())
}

func TestBlocksAnchor(t *testing.T) {
	base := []Block{{After: 98, Key: "above", Estimate: 40}, {After: 103, Key: "inside", Estimate: 40}, {After: 400, Key: "below", Estimate: 40}}
	for _, tc := range []struct {
		name   string
		change func(h *blockList)
		row105 float64 // move of row 105, below the "inside" block
	}{
		{"height above", func(h *blockList) { h.heights["above"] = 90 }, 0},
		{"height inside", func(h *blockList) { h.heights["inside"] = 70 }, 30},
		{"height below", func(h *blockList) { h.heights["below"] = 90 }, 0},
		{"insert above", func(h *blockList) {
			h.blocks = append([]Block{{After: -1, Key: "new", Estimate: 7}}, base...)
		}, 0},
		{"insert at the top edge", func(h *blockList) {
			h.blocks = []Block{base[0], {After: 99, Key: "new", Estimate: 7}, base[1], base[2]}
		}, 0},
		{"insert inside", func(h *blockList) {
			h.blocks = []Block{base[0], {After: 101, Key: "new", Estimate: 7}, base[1], base[2]}
		}, 33},
		{"insert below", func(h *blockList) {
			h.blocks = []Block{base[0], base[1], {After: 300, Key: "new", Estimate: 7}, base[2]}
		}, 0},
		{"remove below", func(h *blockList) { h.blocks = base[:2] }, 0},
		{"remove above", func(h *blockList) { h.blocks = base[1:] }, 0},
		{"remove inside", func(h *blockList) { h.blocks = []Block{base[0], base[2]} }, -40},
		{"remove all", func(h *blockList) { h.blocks = nil }, -40},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newBlockList(t, 1000, base, map[string]float64{"above": 40, "inside": 40, "below": 40, "new": 33})
			h.scrollTo(100)
			require.Equal(t, 0.0, h.y(t, 100))
			before := h.y(t, 105)
			tc.change(h)
			h.build() // the frame that shows the change must not jump
			assert.Equal(t, 0.0, h.y(t, 100))
			h.settle()
			assert.Equal(t, 0.0, h.y(t, 100))
			assert.Equal(t, before+tc.row105, h.y(t, 105))
		})
	}
	// An offset snapped to device pixels can leave a sliver of the previous item
	// above the first visible row: it is not the anchor.
	for _, tc := range []struct{ scale, height float64 }{{1, 40.3}, {1, 40.5}, {1, 39.7}, {2, 40.2}, {1.5, 40.3}} {
		t.Run(fmt.Sprintf("scale %g height %g", tc.scale, tc.height), func(t *testing.T) {
			first := Block{After: 10, Key: "a", Estimate: 1}
			h := newBlockList(t, 1000, []Block{first}, map[string]float64{"a": tc.height, "new": 100})
			h.r.scale = tc.scale
			h.settle()
			h.scrollTo(100)
			before := h.y(t, 101)
			h.blocks = []Block{first, {After: 99, Key: "new", Estimate: 100}}
			h.settle()
			assert.InDelta(t, before, h.y(t, 101), 0.5/tc.scale+0.01)
		})
	}
}

func TestBlocksMeasuredWhileScrollingUp(t *testing.T) {
	h := newBlockList(t, 1000, []Block{{After: 50, Key: "a", Estimate: 10}}, map[string]float64{"a": 130})
	h.scrollTo(70)
	for range 30 {
		top := h.top
		h.wheel(-20)
		require.LessOrEqual(t, top-h.top, 1)
		if h.node(50) != nil && h.node(51) != nil {
			require.Equal(t, h.y(t, 50)+150, h.y(t, 51))
		}
	}
}

func TestBlocksScrollToAndTopRow(t *testing.T) {
	h := newBlockList(t, 1000, []Block{{After: -1, Key: "head", Estimate: 30}, {After: 4, Key: "a", Estimate: 10}, {After: 297, Key: "b", Estimate: 10}},
		map[string]float64{"head": 30, "a": 100, "b": 300})
	for _, i := range []int{3, 5, 300, 0} {
		h.scrollTo(i)
		assert.Equal(t, 0.0, h.y(t, i), "row %d", i)
		assert.Equal(t, i, h.top)
	}
}

func TestBlocksKeyboardReveal(t *testing.T) {
	blocks := []Block{{After: 8, Key: "a", Estimate: 10}, {After: 990, Key: "b", Estimate: 10}, {After: 999, Key: "c", Estimate: 10}}
	for _, tc := range []struct {
		key  string
		lead int
	}{{"down", 9}, {"page_down", 10}, {"end", 999}} {
		h := newBlockList(t, 1000, blocks, map[string]float64{"a": 150, "b": 120, "c": 60})
		h.click(300, 5) // focus the list
		h.sel.Set(map[string]int{"down": 8, "page_down": 0, "end": 0}[tc.key])
		h.key(tc.key, false)
		lead, _ := h.sel.Lead()
		require.Equal(t, tc.lead, lead, tc.key)
		y := h.y(t, lead)
		assert.GreaterOrEqual(t, y, 0.0, tc.key)
		assert.LessOrEqual(t, y, 180.0, tc.key)
	}
}

func TestBlocksPointer(t *testing.T) {
	h := newBlockList(t, 100, []Block{{After: 1, Key: "a", Estimate: 100}}, map[string]float64{"a": 100})
	h.click(10, 90) // in the block
	assert.Zero(t, h.pressed)
	_, selected := h.sel.Lead()
	assert.False(t, selected)
	for _, tc := range []struct {
		y      float64
		inside bool
		row    int
	}{{10, true, 0}, {45, false, -1}, {90, false, -1}, {145, true, 2}} {
		h.hitAt = &[2]float64{10, tc.y}
		h.build()
		assert.Equal(t, tc.inside, h.hit.Inside, "y %g", tc.y)
		if tc.row >= 0 {
			assert.Equal(t, tc.row, h.hit.Row, "y %g", tc.y)
		}
	}
	h.click(10, 145)
	assert.Equal(t, 1, h.pressed)
	lead, _ := h.sel.Lead()
	assert.Equal(t, 2, lead)
}

func TestBlocksHorizontalScroll(t *testing.T) {
	h := newBlockList(t, 100, []Block{{After: 1, Key: "a", Estimate: 30}}, map[string]float64{"a": 30})
	h.sheet = []ContainerOption{Inline("height:200px;overflow-x:auto")}
	h.settle()
	rows := rowsWide(h)
	require.Greater(t, rows, 400.0)
	h.r.route(platformInput{Kind: "axis", X: 10, Y: 10, DX: 100})
	h.settle()
	assert.Equal(t, 100.0, h.r.state.scroll[idKey(h.list().identity)].W)
	assert.Equal(t, -100.0, h.node(0).Border.X)
	assert.Equal(t, 0.0, h.node("a").Border.X)
	assert.Equal(t, 400.0, h.node("a").Border.W)
}

// rowsWide widens the rows of h and returns their width.
func rowsWide(h *blockList) float64 {
	view := h.view
	wide := strings.Repeat("wide ", 200)
	h.r.Redraw()
	h.r.Build(func(f *Frame) {
		view(f)
		content := Node{f, f.root.children[0].children[0], f.generation}
		row := Node{f, content.element.children[1], f.generation}
		row.Text(wide, Inline("white-space:nowrap"))
	})
	h.settle()
	return h.list().widest
}

func TestBlocksTallerThanViewport(t *testing.T) {
	h := newBlockList(t, 100, []Block{{After: 2, Key: "a", Estimate: 20}}, map[string]float64{"a": 1000})
	for o := 0.0; o < 1100; o += 50 {
		assert.InDelta(t, o, h.offset(), 0.01)
		if o < 1060 && o+200 > 60 {
			require.Equal(t, 60-o, h.y(t, "a"), "offset %g", o)
		}
		h.wheel(50)
	}
	// A change while the block covers the viewport keeps the position in it.
	h.wheel(-600)
	y := h.y(t, "a")
	h.heights["a"] = 900
	h.settle()
	assert.Equal(t, y, h.y(t, "a"))
}

func TestBlocksKeepFocusedEditor(t *testing.T) {
	for _, tc := range []struct {
		name string
		away int
	}{{"below the viewport", 0}, {"above the viewport", 800}} {
		t.Run(tc.name, func(t *testing.T) {
			h := newBlockList(t, 1000, []Block{{After: 401, Key: "a", Estimate: 60}, {After: 402, Key: "b", Estimate: 20}},
				map[string]float64{"b": 20})
			h.edit = "a"
			h.scrollTo(400)
			h.click(10, h.y(t, "a")+10)
			h.text("x")
			h.text("y")
			h.key("left", false)
			require.Equal(t, "xy", h.value)

			h.scrollTo(tc.away)
			require.Contains(t, h.built, "a")
			assert.NotContains(t, h.built, "b")
			assert.Equal(t, 0.0, h.y(t, tc.away)) // rows are where they were
			assert.Equal(t, 20.0, h.y(t, tc.away+1))
			assert.Greater(t, h.node("a").Border.Y, 1000.0) // out of sight and reach
			assert.NotContains(t, layout.Hit(h.r.output.Tree, 10, 10), "1:a")
			_, ok := h.rows.Block("b")
			assert.False(t, ok)

			h.text("z")
			assert.Equal(t, "xzy", h.value)
			h.key("z", true) // undoes the typing made out of sight
			assert.Equal(t, "xy", h.value)

			h.scrollTo(400)
			assert.Equal(t, []string{"a", "b"}, h.built)
			assert.Equal(t, 40.0, h.y(t, "a"))

			// Without the focus the block is dropped as any other.
			h.click(300, 5)
			h.scrollTo(tc.away)
			assert.Empty(t, h.built)
		})
	}
}

func TestBlocksCapped(t *testing.T) {
	const count = 1_000_000
	blocks := []Block{{After: -1, Key: "head", Estimate: 50}, {After: 5, Key: "a", Estimate: 1}, {After: 500_000, Key: "b", Estimate: 300}, {After: count - 1, Key: "tail", Estimate: 90}}
	h := newBlockList(t, count, blocks, map[string]float64{"head": 50, "a": 300, "b": 300, "tail": 90})
	total, height := h.list().vm.extent()
	require.Equal(t, float64(virtualCap), height)
	require.Equal(t, count*20.0+50+300+300+90, total)
	for _, i := range []int{3, 500_000, 500_001, 999_900} {
		h.scrollTo(i)
		assert.InDelta(t, 0, h.y(t, i), 1, "row %d", i)
	}
	h.scrollTo(500_000)
	h.wheel(20)
	assert.InDelta(t, 0, h.y(t, "b"), 2.5) // one layout pixel is 2.5 virtual
	h.wheel(100)
	assert.InDelta(t, -100, h.y(t, "b"), 5)
	h.wheel(1e12)
	assert.InDelta(t, 110, h.y(t, "tail"), 1)
	assert.InDelta(t, 90, h.y(t, count-1), 1)
}

func TestBlocksInvalidEntries(t *testing.T) {
	h := newBlockList(t, 10, []Block{
		{After: -2, Key: "low"}, {After: 2, Key: "a", Estimate: -1}, {After: 1, Key: "unsorted"},
		{After: 3, Key: "a"}, {After: 4, Key: ""}, {After: 5, Key: "b"}, {After: 10, Key: "high"},
	}, map[string]float64{"a": 10, "b": 10})
	assert.Equal(t, []string{"a", "b"}, h.built)
	if debugDiagnostics {
		var f Frame
		(&blockState{}).build(&f, h.blocks, h.count)
		assert.Len(t, f.diagnostics, 6)
	}
	_, ok := h.rows.Block("missing")
	assert.False(t, ok)
}

func TestBlocksWithoutRows(t *testing.T) {
	h := newBlockList(t, 0, []Block{{After: -1, Key: "empty", Estimate: 10}}, map[string]float64{"empty": 40})
	assert.Equal(t, []string{"empty"}, h.built)
	assert.Equal(t, 40.0, h.node("empty").Border.H)
}

// TestAllocBlocks guards that a list without blocks costs what it did, and
// that steady blocks cost a constant: the style of one more element kind,
// however many there are.
func TestAllocBlocks(t *testing.T) {
	if debugDiagnostics {
		t.Skip("debug builds allocate a duplicate-key map per keyed parent")
	}
	sel := &IndexSelection{}
	blocks := []Block{{After: 1, Key: "a", Estimate: 20}, {After: 3, Key: "b", Estimate: 20}, {After: 5, Key: "c", Estimate: 20}, {After: 7, Key: "d", Estimate: 20}}
	list := func(build bool, blocks []Block) func(*Frame) {
		return func(f *Frame) {
			rows := f.Root().VirtualList(100_000, 20, sel, Key("vl"), Inline("height:200px"), Blocks(blocks))
			for i := rows.First(); i < rows.Last(); i++ {
				rows.Row(i)
				if build {
					for _, b := range rows.BlocksAfter(i) {
						rows.Block(b.Key)
					}
				}
			}
		}
	}
	plain := steadyAllocs(t, func(f *Frame) {
		rows := f.Root().VirtualList(100_000, 20, sel, Key("vl"), Inline("height:200px"))
		for i := rows.First(); i < rows.Last(); i++ {
			rows.Row(i)
		}
	})
	assert.Equal(t, plain, steadyAllocs(t, list(true, nil)))
	assert.Equal(t, plain, steadyAllocs(t, list(false, blocks)), "the geometry is reused")
	assert.Equal(t, steadyAllocs(t, list(true, blocks[:1])), steadyAllocs(t, list(true, blocks)))
}

// The first visible row stays put when a block above it changes while the row
// is inside a list whose focused block is parked above it.
func TestBlocksMeasureAfterParked(t *testing.T) {
	h := newBlockList(t, 1000, []Block{{After: 1, Key: "a", Estimate: 60}, {After: 402, Key: "b", Estimate: 20}},
		map[string]float64{"b": 20})
	h.edit = "a"
	h.scrollTo(0)
	h.click(10, h.y(t, "a")+10)
	h.scrollTo(400)
	h.heights["b"] = 90
	h.settle()
	assert.Equal(t, 0.0, h.y(t, 400))
	assert.Equal(t, 90.0, h.node("b").Border.H)
	assert.Equal(t, h.y(t, "b")+90, h.y(t, 403))
}

// Offsets snap to device pixels while measured heights do not.
func TestBlocksFractionalHeights(t *testing.T) {
	h := newBlockList(t, 1000, []Block{{After: 4, Key: "a", Estimate: 1}, {After: 99, Key: "b", Estimate: 1}},
		map[string]float64{"a": 40.3, "b": 30})
	h.scrollTo(100)
	assert.Equal(t, 100, h.top)
	h.heights["b"] = 70
	h.settle()
	assert.InDelta(t, 0, h.y(t, 100), 0.5)
}

// An animated ScrollTo lands on its row although the blocks around the target
// are measured while it moves.
func TestBlocksAnimatedScrollTo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newBlockList(t, 1000, []Block{{After: 2, Key: "a", Estimate: 10}, {After: 296, Key: "b", Estimate: 10}, {After: 298, Key: "c", Estimate: 500}},
			map[string]float64{"a": 200, "b": 300, "c": 25})
		h.to = 300
		h.build()
		for range 200 {
			time.Sleep(16 * time.Millisecond)
			h.r.Build(h.view)
		}
		assert.InDelta(t, 0, h.y(t, 300), 0.5)
	})
}

func TestBlocksWrappedText(t *testing.T) {
	text := strings.Repeat("a review comment ", 20)
	r := textHitRuntime(t)
	sel := &IndexSelection{}
	view := func(f *Frame) {
		rows := f.Root().VirtualList(10, 20, sel, Key("vl"), Inline("height:200px"), Blocks([]Block{{After: -1, Key: "a", Estimate: 1}}))
		for _, b := range rows.BlocksAfter(-1) {
			node, _ := rows.Block(b.Key)
			node.Column().Text(text)
		}
		rows.Row(0)
	}
	var heights []float64
	for _, width := range []float64{400, 200} {
		r.width = width
		for range 3 {
			r.Redraw()
			r.Build(view)
		}
		content := r.output.Tree.Children[0].Children[0]
		block, row := content.Children[1], content.Children[2]
		lines := block.Children[0].Children[0]
		require.Equal(t, width, block.Border.W)
		require.Greater(t, len(lines.Lines), 1)
		assert.GreaterOrEqual(t, block.Border.H, lines.Border.H)
		assert.Equal(t, block.Border.Y+block.Border.H, row.Border.Y)
		heights = append(heights, block.Border.H)
	}
	assert.Greater(t, heights[1], heights[0])
}
