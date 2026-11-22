package layout

import (
	"testing"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/text"
)

// TestTextSpansSplitByColor checks that a Text node with spans paints one
// text command per distinct color, that every glyph lands in exactly one of
// them with the color of the span holding its rune, and that repeated colors
// share a command.
func TestTextSpansSplitByColor(t *testing.T) {
	catalog, err := text.Load(text.DirectorySource("../../testdata/fonts"))
	if err != nil {
		t.Fatal(err)
	}
	engine := text.NewEngine(catalog)
	s := css.Compile(css.UA(), css.Parse("text { color: #000000; font-size: 16px; }")).Compute(&css.Element{Type: "text"}, nil).Style
	red, blue := css.Color{R: 1, A: 1}, css.Color{B: 1, A: 1}
	n := node("code", Text, *s)
	n.Content = "func main() {}"
	n.Spans = []TextSpan{{0, 4, red}, {5, 9, blue}, {12, 13, red}} // "func", "main", "{"

	plain := node("code", Text, *s)
	plain.Content = n.Content
	ref, err := Layout(plain, Options{Width: 400, Height: 100, TextEngine: engine})
	if err != nil {
		t.Fatal(err)
	}
	refGlyphs := 0
	for _, cmd := range ref.Display {
		if cmd.Op == "text" {
			for _, run := range cmd.Runs {
				refGlyphs += len(run.Glyphs)
			}
		}
	}

	out, err := Layout(n, Options{Width: 400, Height: 100, TextEngine: engine})
	if err != nil {
		t.Fatal(err)
	}
	want := map[int]css.Color{} // rune -> color
	for i := range []rune(n.Content) {
		want[i] = s.Color
	}
	for _, sp := range n.Spans {
		for i := sp.Start; i < sp.End; i++ {
			want[i] = sp.Color
		}
	}
	commands, glyphs := 0, 0
	seen := map[css.Color]bool{}
	for _, cmd := range out.Display {
		if cmd.Op != "text" {
			continue
		}
		commands++
		if seen[cmd.Color] {
			t.Errorf("color %v painted by two commands", cmd.Color)
		}
		seen[cmd.Color] = true
		for _, run := range cmd.Runs {
			for _, g := range run.Glyphs {
				glyphs++
				if want[g.Cluster] != cmd.Color {
					t.Errorf("glyph of rune %d painted %v, want %v", g.Cluster, cmd.Color, want[g.Cluster])
				}
			}
		}
	}
	if commands != 3 {
		t.Errorf("text commands = %d, want 3 (style color, red, blue)", commands)
	}
	if glyphs != refGlyphs {
		t.Errorf("glyphs = %d, want %d as without spans", glyphs, refGlyphs)
	}
}

// TestTextSpansSteadyAllocs checks that a steady layout of colored text into
// a reused arena allocates nothing.
func TestTextSpansSteadyAllocs(t *testing.T) {
	catalog, err := text.Load(text.DirectorySource("../../testdata/fonts"))
	if err != nil {
		t.Fatal(err)
	}
	engine := text.NewEngine(catalog)
	s := css.Compile(css.UA(), css.Parse("text { font-size: 16px; }")).Compute(&css.Element{Type: "text"}, nil).Style
	red, blue := css.Color{R: 1, A: 1}, css.Color{B: 1, A: 1}
	var children []*Node
	for range 40 {
		n := node("", Text, *s)
		n.Content = "func main() { return 42 }"
		n.Spans = []TextSpan{{0, 4, red}, {5, 9, blue}, {14, 20, red}, {21, 23, blue}}
		children = append(children, n)
	}
	col := css.Compile(css.UA(), css.Parse("")).Compute(&css.Element{Type: "column"}, nil).Style
	root := node("root", Box, *col, children...)
	var arena Arena
	opts := Options{Width: 600, Height: 1200, TextEngine: engine, Arena: &arena}
	for range 3 {
		if _, err := Layout(root, opts); err != nil {
			t.Fatal(err)
		}
	}
	if n := testing.AllocsPerRun(20, func() { _, _ = Layout(root, opts) }); n != 0 {
		t.Fatalf("steady layout with spans allocs=%v, want 0", n)
	}
}
