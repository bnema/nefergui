package layout

import (
	"testing"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/text"
)

// TestContentWidthBounds covers items whose content width is not simply the
// available width: insets that use up the whole width (the text must wrap as
// tightly as it can, never become one unbounded line), and max-width on an
// auto-width item (the text must be measured at the bounded width).
func TestContentWidthBounds(t *testing.T) {
	catalog, err := text.Load(text.DirectorySource("../../testdata/fonts"))
	if err != nil {
		t.Fatal(err)
	}
	engine := text.NewEngine(catalog)
	for _, tc := range []struct{ name, css string }{
		{"padding wider than the column", "column { align-items: flex-start; } text { padding: 0 75px; }"},
		{"margins wider than the column", "column { align-items: flex-start; } text { margin: 0 75px; }"},
		{"max-width on an auto width", "text { max-width: 60px; }"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sheet := css.Compile(css.UA(), css.Parse("column { width: 140px; } text { font-size: 16px; } "+tc.css))
			col := sheet.Compute(&css.Element{Type: "column"}, nil)
			txt := sheet.Compute(&css.Element{Type: "text"}, col)
			a := node("a", Text, *txt.Style)
			a.Content = "alpha beta gamma delta epsilon zeta"
			b := node("b", Text, *txt.Style)
			b.Content = "next"
			out, err := Layout(node("col", Box, *col.Style, a, b), Options{Width: 400, Height: 800, TextEngine: engine})
			if err != nil {
				t.Fatal(err)
			}
			ra, rb := out.Tree.Children[0], out.Tree.Children[1]
			if len(ra.Lines) < 2 {
				t.Fatalf("text did not wrap: %d line(s), box %v", len(ra.Lines), ra.Border)
			}
			if ra.Content.H < ra.ContentSize.H {
				t.Errorf("content box %v is shorter than its %d lines (%v)", ra.Content.H, len(ra.Lines), ra.ContentSize.H)
			}
			if rb.Border.Y < ra.Border.Y+ra.Border.H {
				t.Errorf("next item at y=%v overlaps (y=%v, h=%v)", rb.Border.Y, ra.Border.Y, ra.Border.H)
			}
		})
	}
}
