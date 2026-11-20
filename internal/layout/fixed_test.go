package layout

import (
	"math"
	"testing"

	"bnema.dev/nefergui/internal/css"
)

func fixed(n *Node, w, h float64, hasW, hasH bool) *Node {
	n.FixedW, n.FixedH, n.HasFixedW, n.HasFixedH = w, h, hasW, hasH
	return n
}

func layoutRoot(t *testing.T, root *Node) *Result {
	t.Helper()
	out, err := Layout(root, Options{Width: 300, Height: 200})
	if err != nil {
		t.Fatal(err)
	}
	return out.Tree
}

func TestFixedMainAxisBeatsFlex(t *testing.T) {
	grow := css.Style{Display: css.KeywordBlock, FlexGrow: 1, FlexShrink: 1}
	authored := css.Style{Display: css.KeywordBlock, Width: px(10), Height: px(10), MinWidth: px(500), MaxWidth: px(20), MinHeight: px(500), MaxHeight: px(20), FlexGrow: 5, FlexShrink: 5}
	for _, tc := range []struct {
		name string
		dir  css.Keyword
		main func(r *Result) float64
	}{
		{"row", css.KeywordRow, func(r *Result) float64 { return r.Border.W }},
		{"column", css.KeywordColumn, func(r *Result) float64 { return r.Border.H }},
	} {
		for _, size := range []float64{50, 400} { // 400 overflows: no shrink
			fx := fixed(node("fixed", Box, authored), size, size, true, true)
			root := node("root", Row, css.Style{Display: css.KeywordFlex, FlexDirection: tc.dir, Width: px(300), Height: px(200)}, node("a", Box, grow), fx, node("b", Box, grow))
			got := layoutRoot(t, root).Children
			if m := tc.main(got[1]); m != size {
				t.Fatalf("%s size %g: fixed main=%g", tc.name, size, m)
			}
			if size == 50 {
				rest := 300.0
				if tc.dir == css.KeywordColumn {
					rest = 200
				}
				if a, b := tc.main(got[0]), tc.main(got[2]); a != (rest-50)/2 || b != a {
					t.Fatalf("%s siblings=%g,%g", tc.name, a, b)
				}
			}
		}
	}
}

func TestFixedCrossAxisNotStretched(t *testing.T) {
	ch := fixed(node("c", Box, css.Style{Display: css.KeywordBlock, MinHeight: px(150)}), 0, 30, false, true)
	root := node("root", Row, css.Style{Display: css.KeywordFlex, AlignItems: css.KeywordStretch, Width: px(300), Height: px(200)}, ch)
	if h := layoutRoot(t, root).Children[0].Border.H; h != 30 {
		t.Fatalf("row cross h=%g", h)
	}
	ch = fixed(node("c", Box, css.Style{Display: css.KeywordBlock, Width: px(90)}), 40, 0, true, false)
	root = node("root", Column, css.Style{Display: css.KeywordFlex, FlexDirection: css.KeywordColumn, AlignItems: css.KeywordStretch, Width: px(300), Height: px(200)}, ch)
	if w := layoutRoot(t, root).Children[0].Border.W; w != 40 {
		t.Fatalf("column cross w=%g", w)
	}
}

func TestFixedBlockChild(t *testing.T) {
	ch := fixed(node("c", Box, css.Style{Display: css.KeywordBlock, Width: px(10), MaxWidth: px(5), Height: px(10), MinHeight: px(100), Padding: css.LengthSides{Top: px(2), Right: px(2), Bottom: px(2), Left: px(2)}}), 120, 60, true, true)
	root := node("root", Box, css.Style{Display: css.KeywordBlock, Width: px(300)}, ch)
	tree := layoutRoot(t, root)
	b := tree.Children[0].Border
	if b.W != 120 || b.H != 60 || tree.Children[0].Content.W != 116 {
		t.Fatalf("block child=%+v", tree.Children[0])
	}
	if tree.Border.H != 60 {
		t.Fatalf("parent auto height=%g", tree.Border.H)
	}
}

func TestFixedInvalidIsZero(t *testing.T) {
	for _, v := range []float64{math.NaN(), -5} {
		ch := fixed(node("c", Box, css.Style{Display: css.KeywordBlock, Width: px(80), Height: px(80)}), v, v, true, true)
		b := layoutRoot(t, node("root", Box, css.Style{Display: css.KeywordBlock, Width: px(300)}, ch)).Children[0].Border
		if b.W != 0 || b.H != 0 {
			t.Fatalf("v=%g block=%+v", v, b)
		}
		ch = fixed(node("c", Box, css.Style{Display: css.KeywordBlock, FlexGrow: 1}), v, v, true, true)
		b = layoutRoot(t, node("root", Row, css.Style{Display: css.KeywordFlex, Width: px(300), Height: px(200)}, ch)).Children[0].Border
		if b.W != 0 || b.H != 0 {
			t.Fatalf("v=%g flex=%+v", v, b)
		}
	}
}
