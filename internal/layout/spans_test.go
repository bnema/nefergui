package layout

import (
	"strings"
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

// paintColors lays n out and maps each glyph's rune index to its color. It
// fails when one rune's glyphs get two colors, and checks that the runs arena held
// exactly the runs paint emitted.
func paintColors(t *testing.T, n *Node, width float64) map[int]css.Color {
	t.Helper()
	catalog, err := text.Load(text.DirectorySource("../../testdata/fonts"))
	if err != nil {
		t.Fatal(err)
	}
	var arena Arena
	out, err := Layout(n, Options{Width: width, Height: 400, TextEngine: text.NewEngine(catalog), Arena: &arena})
	if err != nil {
		t.Fatal(err)
	}
	got, runs := map[int]css.Color{}, 0
	for _, cmd := range out.Display {
		if cmd.Op != "text" {
			continue
		}
		runs += len(cmd.Runs)
		for _, run := range cmd.Runs {
			for _, g := range run.Glyphs {
				if c, dup := got[g.Cluster]; dup && c != cmd.Color {
					t.Errorf("rune %d painted in two colors", g.Cluster)
				}
				got[g.Cluster] = cmd.Color
			}
		}
	}
	if arena.runs.need != runs {
		t.Errorf("runs reserved %d, painted %d", arena.runs.need, runs)
	}
	return got
}

// TestTextSpansAcrossLines covers spans after a CRLF paragraph break (rune
// indexes count CR and LF) and a span split by a soft wrap.
func TestTextSpansAcrossLines(t *testing.T) {
	s := css.Compile(css.UA(), css.Parse("text { color: #000000; font-size: 16px; }")).Compute(&css.Element{Type: "text"}, nil).Style
	red := css.Color{R: 1, A: 1}
	n := node("t", Text, *s)
	n.Content = "ab\r\ncd alpha beta gamma delta"
	// "cd" after CRLF (runes 4-5), then a span over "alpha beta gamma",
	// which wraps at 80px.
	n.Spans = []TextSpan{{4, 6, red}, {7, 23, red}}
	got := paintColors(t, n, 80)
	black := css.Color{A: 1}
	for rn, want := range map[int]css.Color{0: black, 4: red, 5: red, 7: red, 13: red, 18: red, 22: red, 24: black} {
		if got[rn] != want {
			t.Errorf("rune %d painted %v, want %v", rn, got[rn], want)
		}
	}
}

// TestTextSpansManyColors covers more distinct colors than the stack
// palette holds.
func TestTextSpansManyColors(t *testing.T) {
	s := css.Compile(css.UA(), css.Parse("text { color: #000000; font-size: 16px; }")).Compute(&css.Element{Type: "text"}, nil).Style
	n := node("t", Text, *s)
	n.Content = "abcdefghijklmnopqrstuvwxyz"
	for i := range 20 {
		n.Spans = append(n.Spans, TextSpan{i, i + 1, css.Color{R: float64(i+1) / 20, A: 1}})
	}
	got := paintColors(t, n, 600)
	for i := range 20 {
		if want := n.Spans[i].Color; got[i] != want {
			t.Errorf("rune %d painted %v, want %v", i, got[i], want)
		}
	}
	if got[25] != (css.Color{A: 1}) {
		t.Errorf("rune 25 painted %v, want the style color", got[25])
	}
}

// BenchmarkTextSpans lays out 60 code lines with 10 colored tokens each,
// against the same lines without spans.
func BenchmarkTextSpans(b *testing.B) {
	catalog, err := text.Load(text.DirectorySource("../../testdata/fonts"))
	if err != nil {
		b.Fatal(err)
	}
	engine := text.NewEngine(catalog)
	s := css.Compile(css.UA(), css.Parse("text { font-size: 13px; }")).Compute(&css.Element{Type: "text"}, nil).Style
	col := css.Compile(css.UA(), css.Parse("")).Compute(&css.Element{Type: "column"}, nil).Style
	const line = `	if err := json.Unmarshal(data, &cfg); err != nil { return fmt.Errorf("parse %s: %w", path, err) }`
	var spans []TextSpan
	for i := range 10 {
		spans = append(spans, TextSpan{i * 9, i*9 + 5, css.Color{R: float64(i%5) / 5, G: 0.5, A: 1}})
	}
	for _, colored := range []bool{false, true} {
		name := "plain"
		if colored {
			name = "spans"
		}
		b.Run(name, func(b *testing.B) {
			var rows []*Node
			for range 60 {
				n := node("", Text, *s)
				n.Content = line
				if colored {
					n.Spans = spans
				}
				rows = append(rows, n)
			}
			root := node("root", Box, *col, rows...)
			var arena Arena
			opts := Options{Width: 1200, Height: 1200, TextEngine: engine, Arena: &arena}
			b.ReportAllocs()
			for b.Loop() {
				if _, err := Layout(root, opts); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// TestTextSpansPaletteAbove64 checks the exact run reservation when one
// text holds more colors than one 64-bit word tracks.
func TestTextSpansPaletteAbove64(t *testing.T) {
	s := css.Compile(css.UA(), css.Parse("text { color: #000000; font-size: 16px; }")).Compute(&css.Element{Type: "text"}, nil).Style
	n := node("t", Text, *s)
	n.Content = strings.Repeat("ab", 50)
	for i := range 100 {
		n.Spans = append(n.Spans, TextSpan{i, i + 1, css.Color{R: float64(i+1) / 100, A: 1}})
	}
	got := paintColors(t, n, 2000) // also checks runs reserved == painted
	if got[99] != n.Spans[99].Color {
		t.Errorf("rune 99 painted %v, want %v", got[99], n.Spans[99].Color)
	}
}

// TestTextSpansGrowingFrame checks that a frame with more highlighted glyphs
// than the last one allocates no span scratch beyond the display list.
func TestTextSpansGrowingFrame(t *testing.T) {
	catalog, err := text.Load(text.DirectorySource("../../testdata/fonts"))
	if err != nil {
		t.Fatal(err)
	}
	engine := text.NewEngine(catalog)
	s := css.Compile(css.UA(), css.Parse("text { font-size: 16px; }")).Compute(&css.Element{Type: "text"}, nil).Style
	red := css.Color{R: 1, A: 1}
	n := node("t", Text, *s)
	n.Spans = []TextSpan{{0, 2, red}}
	var arena Arena
	opts := Options{Width: 2000, Height: 100, TextEngine: engine, Arena: &arena}
	n.Content = "ab cd"
	if _, err := Layout(n, opts); err != nil {
		t.Fatal(err)
	}
	n.Content = "ab cd ef gh ij kl mn"
	if _, err := Layout(n, opts); err != nil {
		t.Fatal(err)
	}
	if got, want := cap(arena.glyphColor.block), arena.glyphColor.need; got < want {
		t.Errorf("glyph color scratch holds %d, frame needed %d", got, want)
	}
}

// TestLineHeightSteadyAllocs checks that text with a CSS line-height other
// than the font's lays out without allocating once its measure is cached.
func TestLineHeightSteadyAllocs(t *testing.T) {
	catalog, err := text.Load(text.DirectorySource("../../testdata/fonts"))
	if err != nil {
		t.Fatal(err)
	}
	engine := text.NewEngine(catalog)
	s := css.Compile(css.UA(), css.Parse("text { font-size: 13px; line-height: 20px; }")).Compute(&css.Element{Type: "text"}, nil).Style
	col := css.Compile(css.UA(), css.Parse("")).Compute(&css.Element{Type: "column"}, nil).Style
	var rows []*Node
	for range 40 {
		n := node("", Text, *s)
		n.Content = "func main() { return nil }"
		rows = append(rows, n)
	}
	root := node("root", Box, *col, rows...)
	var arena Arena
	opts := Options{Width: 800, Height: 1200, TextEngine: engine, Arena: &arena}
	out, err := Layout(root, opts)
	if err != nil {
		t.Fatal(err)
	}
	if h := out.Tree.Children[1].Border.H; h != 20 {
		t.Fatalf("row height %v, want the 20px line-height", h)
	}
	if allocs := testing.AllocsPerRun(10, func() { _, _ = Layout(root, opts) }); allocs != 0 {
		t.Fatalf("steady layout with line-height: %v allocs, want 0", allocs)
	}
}
