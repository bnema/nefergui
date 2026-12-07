package layout

import (
	"strings"
	"testing"

	"bnema.dev/nefergui/internal/css"
)

func TestRowFlexTextWrapping(t *testing.T) {
	engine := naturalEngine(t)
	const rowWidth = 100
	for _, tc := range []struct {
		name, content string
		shrink        float64
		width         css.Length
		oneLine       bool
	}{
		{"nonshrinking long token", "var c=3;" + strings.Repeat("x", 80), 0, css.Length{Unit: "auto"}, true},
		{"nonshrinking spaced text", strings.Repeat("var c=3; ", 10) + "end", 0, css.Length{}, true},
		{"shrinkable text", strings.Repeat("var c=3; ", 10) + "end", 1, css.Length{}, false},
		{"nonshrinking definite width", strings.Repeat("var c=3; ", 10) + "end", 0, px(rowWidth), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			item := node("code", Text, css.Style{Display: css.KeywordBlock, FlexShrink: tc.shrink, Width: tc.width, FontSize: px(16)})
			item.Content = tc.content
			row := node("row", Box, css.Style{Display: css.KeywordFlex, Width: px(rowWidth), Height: px(20), OverflowX: css.KeywordHidden, OverflowY: css.KeywordHidden}, item)
			opts := Options{Width: rowWidth, Height: 20, TextEngine: engine}
			naturalItem := *item
			naturalStyle := *item.Style
			naturalStyle.Width = css.Length{}
			naturalItem.Style = &naturalStyle
			natural, err := Natural(&naturalItem, Options{TextEngine: engine})
			if err != nil {
				t.Fatal(err)
			}
			if natural.W <= rowWidth {
				t.Fatalf("fixture does not overflow: %v", natural.W)
			}
			out, err := Layout(row, opts)
			if err != nil {
				t.Fatal(err)
			}
			got := out.Tree.Children[0]
			if tc.oneLine {
				if len(got.Lines) != 1 || got.Content.W != natural.W {
					t.Errorf("got %d lines at width %v; want one line at max-content width %v", len(got.Lines), got.Content.W, natural.W)
				}
			} else if len(got.Lines) < 2 || got.Content.W > rowWidth {
				t.Errorf("got %d lines at width %v; want wrapping within %v", len(got.Lines), got.Content.W, rowWidth)
			}
		})
	}
}

func cappedWrappingRow() *Node {
	item := textNode("code", strings.Repeat("long token ", 20))
	item.Style.MaxWidth = px(100)
	sibling := node("peer", Box, css.Style{Display: css.KeywordBlock, Width: px(80), Height: px(10)})
	return node("row", Box, css.Style{Display: css.KeywordFlex, FlexWrap: css.KeywordWrap, Width: px(200)}, item, sibling)
}

func TestWrappingRowCollectsClampedItems(t *testing.T) {
	row := cappedWrappingRow()
	row.Children[1].Style.FlexGrow = 1
	out, err := Layout(row, Options{Width: 200, Height: 800, TextEngine: naturalEngine(t)})
	if err != nil {
		t.Fatal(err)
	}
	a, b := out.Tree.Children[0], out.Tree.Children[1]
	if a.Border.W != 100 || b.Border.Y != a.Border.Y || b.Border.X != a.Border.X+100 {
		t.Fatalf("capped text and sibling must share a line: %v and %v", a.Border, b.Border)
	}
	if b.Border.W != 100 {
		t.Fatalf("sibling width = %g, want 100", b.Border.W)
	}
}

func TestWrappingRowIntrinsicHeightIncludesCappedText(t *testing.T) {
	row := cappedWrappingRow()
	row.Children = row.Children[:1]
	next := node("next", Box, css.Style{Display: css.KeywordBlock, Height: px(20)})
	col := node("column", Box, css.Style{Display: css.KeywordFlex, FlexDirection: css.KeywordColumn}, row, next)
	out, err := Layout(col, Options{Width: 200, Height: 800, TextEngine: naturalEngine(t)})
	if err != nil {
		t.Fatal(err)
	}
	a, b := out.Tree.Children[0], out.Tree.Children[1]
	text := a.Children[0]
	if len(text.Lines) < 2 || b.Border.Y < text.Border.Y+text.Border.H {
		t.Fatalf("next sibling at y=%v overlaps text %v (%d lines)", b.Border.Y, text.Border, len(text.Lines))
	}
}

func TestUnwrappedFlexLineUsesConstantScratch(t *testing.T) {
	c := newContext(Options{})
	ends := c.flexLineEnds(make([]flexItem, 16), 200, 0, false)
	if len(ends) != 1 || ends[0] != 16 || c.arena.flexEnds.need > 1 {
		t.Fatalf("got line ends %v using %d scratch slots; want [16] using at most one slot", ends, c.arena.flexEnds.need)
	}
}
