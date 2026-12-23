package ui

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/layout"
	"bnema.dev/nefergui/internal/text"
	"github.com/stretchr/testify/require"
)

const (
	hscrollSheet = `virtuallist{width:200px;height:100px;overflow-x:auto} vlrow{display:flex} vlrow>text{flex-shrink:0;white-space:nowrap}`
	longRow      = 3 // the only row wider than the list
)

type hscrollHarness struct {
	r    *runtime
	key  string
	long bool
	rows Rows
	at   struct{ x, y float64 }
	hit  TextHit
	ok   bool
}

func newHScroll(t *testing.T, sheet string) *hscrollHarness {
	t.Helper()
	catalog, err := text.Load(text.DirectorySource("../../testdata/fonts"))
	require.NoError(t, err)
	h := &hscrollHarness{r: newRuntime(), key: "vl", long: true}
	h.r.width, h.r.height = 400, 600
	h.r.setTextEngine(text.NewEngine(catalog))
	h.r.styles = css.Compile(css.UA(), css.Parse(sheet))
	h.build()
	h.build()
	return h
}

func (h *hscrollHarness) view(f *Frame) {
	h.rows = f.Root().VirtualList(1000, 20, nil, Key(h.key))
	h.hit, h.ok = h.rows.TextAt(h.at.x, h.at.y)
	for i := h.rows.First(); i < h.rows.Last(); i++ {
		s := "short"
		if i == longRow && h.long {
			s = strings.Repeat("word ", 30)
		}
		h.rows.Row(i).Spans(s, nil, TextOffset(i*1000))
	}
}

func (h *hscrollHarness) build() { h.r.Redraw(); h.r.Build(h.view) }

func (h *hscrollHarness) node() *layout.Result { return h.r.output.Tree.Children[0] }

// row returns the layout of the n-th built row.
func (h *hscrollHarness) row(n int) *layout.Result { return h.node().Children[0].Children[n+1] }

func (h *hscrollHarness) offset() layout.Size {
	return h.r.state.scroll[idKey(h.r.committed.children[0].identity)]
}

func (h *hscrollHarness) scroll(t *testing.T, in platformInput) {
	t.Helper()
	in.Kind, in.X, in.Y = "axis", 10, 10
	h.r.route(in)
	for range 200 {
		time.Sleep(16 * time.Millisecond)
		h.build()
	}
}

func TestVirtualHorizontalScrollInput(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   platformInput
	}{
		{"finger", platformInput{Source: AxisSourceFinger, DX: 50}},
		{"tilt wheel", platformInput{Source: AxisSourceWheelTilt, Value120X: 120}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newHScroll(t, hscrollSheet)
				h.scroll(t, tc.in)
				require.Positive(t, h.offset().W)
				require.Zero(t, h.offset().H)
				require.Equal(t, -h.offset().W, h.row(0).Border.X)
				_, ok := h.r.barGeom(h.r.committed.children[0], h.node(), false)
				require.True(t, ok, "horizontal bar")
			})
		})
	}
}

func TestVirtualHorizontalOffsetKept(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHScroll(t, hscrollSheet)
		wide := h.node().ContentSize.W
		require.Greater(t, wide, 1000.0)
		h.scroll(t, platformInput{Source: AxisSourceFinger, DX: 500})
		h.scroll(t, platformInput{Source: AxisSourceFinger, DY: 4000})
		require.Greater(t, h.rows.First(), longRow, "the widest row is not built")
		require.Equal(t, 500.0, h.offset().W)
		require.Equal(t, wide, h.node().ContentSize.W)
		// Backgrounds cover the viewport at the offset.
		last := h.row(0)
		require.Equal(t, -500.0, last.Border.X)
		require.Equal(t, wide, last.Border.W)
		// Past the kept width the offset clamps; it is never negative.
		h.scroll(t, platformInput{Source: AxisSourceFinger, DX: 1e6})
		require.Equal(t, wide-200, h.offset().W)
		require.Equal(t, 200.0, h.row(0).Border.X+h.row(0).Border.W)
		h.scroll(t, platformInput{Source: AxisSourceFinger, DX: -1e6})
		require.Zero(t, h.offset().W)
		// A new identity starts from zero.
		h.key, h.long = "other", false
		h.build()
		h.build()
		require.Equal(t, 200.0, h.node().ContentSize.W)
	})
}

func TestVirtualHorizontalTextAt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHScroll(t, hscrollSheet)
		h.at.x, h.at.y = 150, longRow*20+10
		h.build()
		require.True(t, h.ok)
		before := h.hit
		h.at.x = 50
		h.scroll(t, platformInput{Source: AxisSourceFinger, DX: 100})
		require.True(t, h.ok)
		require.Equal(t, before, h.hit)
		require.Equal(t, longRow, h.hit.Row)
		// The hover follows the offset: the pointer stays on a row.
		require.Equal(t, "vlrow", h.r.hit(150, h.at.y).parent.typ)
	})
}

func TestVirtualHorizontalWidth(t *testing.T) {
	const base = `virtuallist{width:200px;height:100px} vlrow>text{flex-shrink:0;white-space:nowrap}`
	for _, tc := range []struct {
		name, sheet string
		scrolls     bool
	}{
		{"no overflow-x", base + ` vlrow{display:flex}`, false},
		{"hidden", base + ` virtuallist{overflow-x:hidden} vlrow{display:flex}`, false},
		{"flex rows", base + ` virtuallist{overflow-x:scroll} vlrow{display:flex}`, true},
		{"block rows", base + ` virtuallist{overflow-x:auto}`, true},
		{"fixed width rows", base + ` virtuallist{overflow-x:auto} vlrow{width:1200px}`, true},
		{"rows clipped vertically", base + ` virtuallist{overflow-x:auto} vlrow{display:flex;overflow-y:hidden}`, true},
		{"rows clipped horizontally", base + ` virtuallist{overflow-x:auto} vlrow{display:flex;overflow-x:hidden}`, false},
		{"clipped rows", base + ` virtuallist{overflow-x:auto} vlrow{overflow:hidden}`, false},
		{"growing item fits", `virtuallist{width:200px;height:100px;overflow-x:auto} vlrow{display:flex} vlrow>text{flex-grow:1;min-width:0}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newHScroll(t, tc.sheet)
				if !tc.scrolls {
					require.Equal(t, 200.0, h.row(0).Border.W)
					require.Zero(t, h.r.committed.children[0].widest)
					return
				}
				w := h.row(0).Border.W
				require.Greater(t, w, 1000.0)
				h.build()
				require.Equal(t, w, h.row(0).Border.W, "the width is stable")
			})
		})
	}
}

func TestVirtualHorizontalStillFrameAllocs(t *testing.T) {
	h := newHScroll(t, hscrollSheet)
	refs, out := h.r.frame.virtuals, &h.r.output
	require.Len(t, refs, 1)
	require.Zero(t, testing.AllocsPerRun(10, func() {
		if widenVirtualLists(refs, out) {
			panic("a still frame widened")
		}
	}))
}

// A row wider than layout's largest width asks for one more layout, not one
// per build.
func TestVirtualListCappedWidthSettles(t *testing.T) {
	r := newRuntime()
	r.width, r.height = 200, 100
	r.styles = css.Compile(css.UA(), css.Parse("virtuallist{height:100px;overflow-x:auto}vlrow{display:flex}box{flex-shrink:0;width:17000000px;height:5px}"))
	var refs []virtualRef
	view := func(f *Frame) {
		rows := f.Root().VirtualList(3, 20, nil)
		for i := rows.First(); i < rows.Last(); i++ {
			rows.Row(i).Box()
		}
		refs = f.virtuals
	}
	for range 3 {
		r.Redraw()
		r.Build(view)
	}
	require.NotEmpty(t, refs)
	require.False(t, widenVirtualLists(refs, &r.output), "a settled list asks for another layout")
}
