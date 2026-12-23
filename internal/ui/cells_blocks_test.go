package ui

import (
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/layout"
)

// cellList is a 200px list with one block after row 20, and a grid either in
// that block or below the list.
type cellList struct {
	r             *runtime
	inBlock       bool
	grid          CellGrid
	area          CellArea
	reveal        bool
	to            int // ScrollTo request, or -1
	blockBuilt    bool
	above, height float64 // of the box above the grid in its block, and the grid
}

func newCellList(t *testing.T, inBlock bool) *cellList {
	h := &cellList{r: textHitRuntime(t), inBlock: inBlock, to: -1, above: 30, height: 60,
		grid: CellGrid{Cols: 1, Rows: 1, Cells: []Cell{{Rune: 'x'}}}}
	h.r.styles = css.Compile(css.UA(), css.Parse(`app{display:flex;flex-direction:column;height:100%}
virtuallist{height:200px;flex-shrink:0} box{display:block} app>cells{flex-grow:1} cells{font-size:16px}`))
	return h
}

func (h *cellList) view(f *Frame) {
	root := f.Root()
	rows := root.VirtualList(1000, 20, nil, Key("vl"), Blocks([]Block{{After: 20, Key: "b", Estimate: 10}}))
	if h.to >= 0 {
		rows.ScrollTo(h.to)
		h.to = -1
	}
	if h.reveal {
		rows.RevealBlock("b", "grid")
		h.reveal = false
	}
	h.blockBuilt = false
	add := func(i int) {
		for _, b := range rows.BlocksAfter(i) {
			node, _ := rows.Block(b.Key)
			h.blockBuilt = true
			node.Box(Inline("height:" + px(h.above)))
			if h.inBlock {
				h.area = node.Cells(&h.grid, Key("grid"), Inline("height:"+px(h.height)))
			} else {
				node.Box(Key("grid"), Inline("height:"+px(h.height)))
			}
		}
	}
	add(rows.First() - 1)
	for i := rows.First(); i < rows.Last(); i++ {
		rows.Row(i)
		add(i)
	}
	if !h.inBlock {
		h.area = root.Cells(&h.grid, Key("grid-below"))
	}
}

// idle builds as the app does, a frame apart, until no frame is asked for.
func (h *cellList) idle(t *testing.T) {
	t.Helper()
	for range 100 {
		time.Sleep(16 * time.Millisecond)
		if !h.r.Build(h.view) {
			require.Empty(t, h.r.blockReveals)
			return
		}
	}
	t.Fatal("never idle")
}

// matches asserts that the view was last given the area of the committed
// layout of the grid keyed key.
func (h *cellList) matches(t *testing.T, key string) *layout.Result {
	t.Helper()
	e := h.r.keyedLayoutElement(h.r.committed, key)
	require.NotNil(t, e)
	n := resultByID(h.r.output.Tree, idKey(e.identity))
	require.Positive(t, h.area.Cols)
	x, y, w, ht := layout.Physical(n.Content, h.r.scale)
	assert.InDelta(t, float64(x)/h.r.scale, h.area.X, 0.001)
	assert.InDelta(t, float64(y)/h.r.scale, h.area.Y, 0.001)
	assert.Equal(t, int(float64(w)/(h.area.Width*h.r.scale)), h.area.Cols)
	assert.Equal(t, int(float64(ht)/(h.area.Height*h.r.scale)), h.area.Rows)
	return n
}

func TestCellsInListBlock(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newCellList(t, true)
		h.r.width, h.r.height = 400, 300
		h.to = 1000 // past the block, then back: the grid is not built
		h.idle(t)
		require.False(t, h.blockBuilt)

		// The reveal moves the list after the stale check of its frame: the
		// next one still gives the view the final area.
		h.reveal = true
		h.r.Redraw()
		h.idle(t)
		n := h.matches(t, "grid")
		r := &Renderer{rt: h.r}
		shown, height := r.VisibleHeight("grid")
		assert.Equal(t, 60.0, height)
		assert.Equal(t, height, shown)
		assert.True(t, r.HitWithin(n.Content.X+1, n.Content.Y+1, "grid"))
		assert.False(t, r.HitWithin(n.Content.X+1, n.Content.Y-1, "grid"))
		cols := h.area.Cols

		h.r.route(platformInput{Kind: "resize", Width: 300, Height: 300, Scale: 1.5})
		h.idle(t)
		h.matches(t, "grid")
		assert.Less(t, h.area.Cols, cols)
	})
}

func TestCellsBesideListWithBlocks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newCellList(t, false)
		h.r.width, h.r.height = 400, 300
		h.reveal = true // measures the block while the grid waits for its area
		h.idle(t)
		h.matches(t, "grid-below")
		shown, height := (&Renderer{rt: h.r}).VisibleHeight("grid")
		assert.Equal(t, height, shown)
		rows := h.area.Rows

		h.r.route(platformInput{Kind: "resize", Width: 300, Height: 500, Scale: 2})
		h.idle(t)
		h.matches(t, "grid-below")
		assert.Greater(t, h.area.Rows, rows)
	})
}

func px(v float64) string { return fmt.Sprintf("%gpx", v) }
