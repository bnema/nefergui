package ui

import (
	"encoding/json"
	"strings"
	"testing"
	"testing/synctest"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/layout"
	"bnema.dev/nefergui/internal/text"
	"github.com/stretchr/testify/require"
)

const pinnedSheet = `virtuallist{width:200px;height:100px;overflow-x:auto} vlrow{display:flex}
vlrow>row{flex-shrink:0;width:40px} vlrow>text{flex-shrink:0;white-space:nowrap;background:#ff000080}`

type pinnedHarness struct {
	*hscrollHarness
	pinned, numbered bool
	pieces           []string  // texts of row 0, instead of the long one
	grid             *CellGrid // drawn in each row instead of the text
}

func newPinned(t *testing.T, sheet string, pinned, numbered bool) *pinnedHarness {
	t.Helper()
	catalog, err := text.Load(text.DirectorySource("../../testdata/fonts"))
	require.NoError(t, err)
	h := &pinnedHarness{hscrollHarness: &hscrollHarness{r: newRuntime()}, pinned: pinned, numbered: numbered}
	h.r.width, h.r.height = 400, 600
	h.r.setTextEngine(text.NewEngine(catalog))
	h.r.styles = css.Compile(css.UA(), css.Parse(sheet))
	h.build()
	h.build()
	return h
}

func (h *pinnedHarness) view(f *Frame) {
	h.rows = f.Root().VirtualList(10, 20, nil, Key("vl"))
	h.hit, h.ok = h.rows.TextAt(h.at.x, h.at.y)
	for i := h.rows.First(); i < h.rows.Last(); i++ {
		row := h.rows.Row(i)
		gutter := row.Row(Pinned(h.pinned))
		if h.numbered {
			gutter.Spans("12", nil, TextOffset(100))
		}
		if h.grid != nil {
			row.Cells(h.grid)
			continue
		}
		if i == 0 && h.pieces != nil {
			base := 0
			for _, s := range h.pieces {
				row.Spans(s, nil, TextOffset(base))
				base += len(s)
			}
			continue
		}
		row.Spans(strings.Repeat("word ", 30), nil, TextOffset(0))
	}
}

func (h *pinnedHarness) build() { h.r.Redraw(); h.r.Build(h.view) }

func (h *pinnedHarness) offsetBy(dx float64) {
	id := idKey(h.r.committed.children[0].identity)
	h.r.setScroll(id, layout.Size{W: dx})
	h.build()
	h.build()
}

// parts returns the first row's pinned box and text.
func (h *pinnedHarness) parts() (gutter, body *layout.Result) {
	row := h.row(0)
	return row.Children[0], row.Children[1]
}

func TestPinnedPositionAndClip(t *testing.T) {
	h := newPinned(t, pinnedSheet, true, true)
	gutter, body := h.parts()
	left, width := gutter.Border.X, h.row(0).Border.W
	require.False(t, body.Cut)
	h.offsetBy(100)
	gutter, body = h.parts()
	require.Equal(t, left, gutter.Border.X)
	require.Equal(t, -100.0, h.row(0).Border.X)
	require.Equal(t, width, h.row(0).Border.W, "the pinned box does not widen the list")
	require.True(t, body.Cut)
	require.Equal(t, gutter.Border.X+gutter.Border.W, body.CutX)
	// The cut clip wraps the text's own paint, background included.
	clips := 0
	for i, c := range h.r.output.Display {
		if c.ID == "" && c.Op == "clip-push" {
			require.Equal(t, body.CutX, c.Rect.X)
			if clips == 0 {
				require.Equal(t, body.ID, h.r.output.Display[i+1].ID)
			}
			clips++
		}
	}
	require.Equal(t, h.rows.Last()-h.rows.First(), clips)
}

func TestPinnedHitAndTextAt(t *testing.T) {
	for _, tc := range []struct {
		name             string
		numbered         bool
		x                float64
		pinnedHit        bool
		fromGutter, over bool
	}{
		{"in the pinned box", true, 12, true, true, false},
		{"pinned box past its text", true, 46, true, true, false},
		{"right of the edge", true, 60, false, false, true},
		{"unmarked pinned box", false, 12, true, false, false},
		{"left of the pinned box", false, 2, false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newPinned(t, pinnedSheet, true, tc.numbered)
			h.at.x, h.at.y = tc.x, 10
			h.offsetBy(100)
			gutter, body := h.parts()
			hit := layout.Hit(h.r.output.Tree, tc.x, 10)
			require.Equal(t, !tc.pinnedHit && tc.x >= body.CutX, hit == body.ID)
			if tc.pinnedHit {
				require.True(t, strings.HasPrefix(hit, gutter.ID), hit)
			}
			require.True(t, h.ok)
			require.Equal(t, tc.fromGutter, h.hit.Cell >= 100)
			require.Equal(t, tc.over || tc.numbered && tc.x == 12, h.hit.Inside)
			if !tc.fromGutter && !tc.over {
				// Clamped to the first visible position.
				h.at.x = body.CutX
				want := h.hit.Caret
				h.build()
				require.Equal(t, want, h.hit.Caret)
				require.Positive(t, want)
			}
		})
	}
}

// Two cuts can open at once; a run slotted before that node goes outside both.
func TestPaintIndexNestedCuts(t *testing.T) {
	r := newRuntime()
	root := &element{identity: &identity{path: "root"}}
	out := &layout.Output{Display: []layout.Command{
		{Op: "clip-push"}, {Op: "clip-push"}, {Op: "rect", ID: "root"}, {Op: "clip-pop"}, {Op: "clip-pop"},
	}}
	r.indexPaint(root, out)
	require.Equal(t, 0, r.paintIndex["root"].first)
}

// With every piece of a row hidden, TextAt clamps to the end of the last one.
func TestPinnedTextAtAllHidden(t *testing.T) {
	for _, tc := range []struct {
		name string
		x    float64
	}{{"under the pinned box", 12}, {"right of the edge", 100}} {
		t.Run(tc.name, func(t *testing.T) {
			h := newPinned(t, pinnedSheet, true, false)
			h.pieces = []string{"ab", "cd", "ef"}
			h.at.x, h.at.y = tc.x, 10
			h.build()
			h.offsetBy(150)
			require.True(t, h.ok)
			require.Equal(t, 6, h.hit.Caret)
		})
	}
}

func TestDeferredPaintOfCutNodeIsClipped(t *testing.T) {
	r := newRuntime()
	n := &layout.Result{Cut: true, CutX: 48}
	r.deferPaint(&element{}, n, append(r.paintCmds, layout.Command{Op: "rect", ID: "chevron"}))
	require.Len(t, r.paintCmds, 3)
	require.Equal(t, "clip-push", r.paintCmds[0].Op)
	require.Equal(t, layout.CutClip(n), r.paintCmds[0].Rect)
	require.Equal(t, "clip-pop", r.paintCmds[2].Op)
}

// A grid beside a pinned box is painted inside the pinned cut clip, with or
// without paint of its own.
func TestPinnedCellsClip(t *testing.T) {
	const sheet = pinnedSheet + ` vlrow>cells{flex-shrink:0;width:300px;height:20px}`
	for _, tc := range []struct{ name, sheet string }{
		{"grid only", sheet},
		{"with background", sheet + ` vlrow>cells{background:#00ff00}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newPinned(t, tc.sheet, true, true)
			h.grid = &CellGrid{Cols: 1, Rows: 1, Cells: []Cell{{Rune: 'x'}}}
			h.build()
			h.offsetBy(100)
			_, body := h.parts()
			require.True(t, body.Cut)
			// The innermost cut clip still open at the grid's command.
			var clips []layout.Command
			grids := 0
			for _, c := range h.r.output.Display {
				switch {
				case c.Op == "clip-push":
					clips = append(clips, c)
				case c.Op == "clip-pop":
					clips = clips[:len(clips)-1]
				case c.Op == "cells" && c.ID == body.ID:
					grids++
					require.NotEmpty(t, clips)
					require.Empty(t, clips[len(clips)-1].ID, "not a cut clip")
					require.Equal(t, layout.CutClip(body), clips[len(clips)-1].Rect)
				}
			}
			require.Equal(t, 1, grids)
		})
	}
}

func TestPinnedWiderThanViewport(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newPinned(t, pinnedSheet+` vlrow>row{width:300px}`, true, true)
		width := h.row(0).Border.W
		for _, dx := range []float64{100, 1e6} {
			h.offsetBy(dx)
		}
		require.Equal(t, width, h.row(0).Border.W)
		_, body := h.parts()
		require.Equal(t, "", layout.Hit(body, 100, 10))
	})
}

func TestPinnedOrdinaryElsewhere(t *testing.T) {
	for _, tc := range []struct {
		name, sheet string
		offset      float64
	}{
		{"no offset", pinnedSheet, 0},
		{"no overflow-x", pinnedSheet + ` virtuallist{overflow-x:hidden}`, 100},
		{"block row", pinnedSheet + ` vlrow{display:block}`, 100},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var outputs [2]string
			for i, pinned := range []bool{false, true} {
				h := newPinned(t, tc.sheet, pinned, true)
				h.offsetBy(tc.offset)
				data, err := json.Marshal(h.r.output)
				require.NoError(t, err)
				outputs[i] = string(data)
			}
			require.Equal(t, outputs[0], outputs[1])
		})
	}
}
