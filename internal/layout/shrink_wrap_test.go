package layout

import (
	"testing"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/text"
)

// TestRowItemNarrowerThanContentGrows covers flex rows whose text item ends
// up narrower than its content: the text wraps, so the row, and the column
// above it, must be as tall as the wrapped lines. Before the fix the row kept
// the one-line height and the next row was placed over the wrapped lines.
func TestRowItemNarrowerThanContentGrows(t *testing.T) {
	catalog, err := text.Load(text.DirectorySource("../../testdata/fonts"))
	if err != nil {
		t.Fatal(err)
	}
	engine := text.NewEngine(catalog)
	const long = "internal/adapters/in/tui/help_pane_test.go"
	for _, tc := range []struct{ name, css, content string }{
		{"shrunk", "text.path { flex-shrink: 1; min-width: 0; }", long},
		{"flex basis zero", "text.path { flex: 1 1 0px; min-width: 0; }", long},
		// Natural widths fit in the row, but equal flex shares make the
		// path narrower than its content.
		{"equal shares that fit", "text.path, text.stat { flex: 1 1 0px; min-width: 0; }", "aaaa bbbb cccc"},
		{"fixed width", "text.path { width: 100px; flex-shrink: 0; }", long},
		{"percent width", "text.path { width: 50%; flex-shrink: 0; }", long},
		// The row's own insets and width narrow the space its items share.
		{"row padding", "text.path { flex-shrink: 1; min-width: 0; } row { padding: 0 30px; }", long},
		{"row width", "text.path { flex-shrink: 1; min-width: 0; } row { width: 100px; }", long},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sheet := css.Compile(css.UA(), css.Parse(`
column { width: 140px; }
row { align-items: center; }
text { font-size: 16px; }
text.stat { flex-shrink: 0; }
`+tc.css))
			compute := func(typ string, parent *css.Computed, classes ...string) *css.Computed {
				return sheet.Compute(&css.Element{Type: typ, Classes: classes}, parent)
			}
			col := compute("column", nil)
			rowStyle := compute("row", col)
			pathStyle := compute("text", rowStyle, "path")
			statStyle := compute("text", rowStyle, "stat")
			row := func(id string) *Node {
				path := node(id+"-path", Text, *pathStyle.Style)
				path.Content = tc.content
				stat := node(id+"-stat", Text, *statStyle.Style)
				stat.Content = "+5"
				return node(id, Box, *rowStyle.Style, path, stat)
			}
			out, err := Layout(node("list", Box, *col.Style, row("a"), row("b")), Options{Width: 400, Height: 400, TextEngine: engine})
			if err != nil {
				t.Fatal(err)
			}
			a, b := out.Tree.Children[0], out.Tree.Children[1]
			path := a.Children[0]
			if len(path.Lines) < 2 {
				t.Fatalf("path did not wrap: %d lines in %v", len(path.Lines), path.Content)
			}
			if path.Border.H < path.ContentSize.H {
				t.Errorf("path box %v is shorter than its %d lines (%v)", path.Border.H, len(path.Lines), path.ContentSize.H)
			}
			if a.Border.H < path.Border.H {
				t.Errorf("row height %v < wrapped text height %v", a.Border.H, path.Border.H)
			}
			if b.Border.Y < a.Border.Y+a.Border.H {
				t.Errorf("second row at y=%v overlaps the first (y=%v, h=%v)", b.Border.Y, a.Border.Y, a.Border.H)
			}
			if out.Tree.Border.H < a.Border.H+b.Border.H {
				t.Errorf("column height %v < rows %v + %v", out.Tree.Border.H, a.Border.H, b.Border.H)
			}
		})
	}
}
