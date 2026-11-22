package ui

import (
	"testing"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/text"
)

func spanRuntime(t *testing.T) *runtime {
	t.Helper()
	catalog, err := text.Load(text.DirectorySource("../../testdata/fonts"))
	if err != nil {
		t.Fatal(err)
	}
	r := newRuntime()
	r.width, r.height = 640, 480
	r.setTextEngine(text.NewEngine(catalog))
	r.styles = css.Compile(css.UA(), css.Parse(`
text { color: #000000; font-size: 16px; }
span.keyword { color: #ff0000; }
text.code span.string { color: #0000ff; }
`))
	return r
}

// textColors maps each glyph's rune index to the color it is painted with.
func textColors(r *runtime) map[int]css.Color {
	colors := map[int]css.Color{}
	for _, cmd := range r.output.Display {
		if cmd.Op != "text" {
			continue
		}
		for _, run := range cmd.Runs {
			for _, g := range run.Glyphs {
				colors[g.Cluster] = cmd.Color
			}
		}
	}
	return colors
}

// TestSpansColorsFromCSS checks that spans take the color of span.<Class>
// with the text element as parent, that byte offsets map to runes in UTF-8
// text, and that invalid spans are ignored.
func TestSpansColorsFromCSS(t *testing.T) {
	r := spanRuntime(t)
	const line = `é := "ok" // fin`
	// é is 2 bytes: ":=" starts at byte 3 (rune 2), the string at byte 6 (rune 5).
	spans := []Span{
		{3, 5, "keyword"},   // ":="
		{6, 10, "string"},   // "\"ok\""
		{8, 12, "keyword"},  // overlaps the string: ignored
		{12, 11, "keyword"}, // reversed: ignored
		{11, 99, "keyword"}, // past the end: ignored
	}
	r.Build(func(f *Frame) { f.Root().Spans(line, spans, Class("code")) })
	black, red, blue := css.Color{A: 1}, css.Color{R: 1, A: 1}, css.Color{B: 1, A: 1}
	got := textColors(r)
	want := map[int]css.Color{0: black, 2: red, 3: red, 5: blue, 6: blue, 7: blue, 8: blue, 10: black, 11: black, 12: black}
	for rn, c := range want {
		if got[rn] != c {
			t.Errorf("rune %d painted %v, want %v", rn, got[rn], c)
		}
	}

	// Without the code class, span.string does not match: the string keeps
	// the text color.
	r.Redraw()
	r.Build(func(f *Frame) { f.Root().Spans(line, spans) })
	if c := textColors(r)[5]; c != black {
		t.Errorf("string outside text.code painted %v, want the text color", c)
	}
}

// TestSpansSteadyFrameAllocations checks that a steady frame of highlighted
// lines allocates nothing, like the same frame of plain text.
func TestSpansSteadyFrameAllocations(t *testing.T) {
	measure := func(spans []Span) float64 {
		r := spanRuntime(t)
		view := func(f *Frame) {
			col := f.Root().Column()
			for range 40 {
				if spans == nil {
					col.Text("func main() { return \"ok\" }", Class("code"))
				} else {
					col.Spans("func main() { return \"ok\" }", spans, Class("code"))
				}
			}
		}
		r.Build(view)
		r.Redraw()
		r.Build(view)
		return testing.AllocsPerRun(20, func() { r.Redraw(); r.Build(view) })
	}
	plain := measure(nil)
	colored := measure([]Span{{0, 4, "keyword"}, {14, 20, "keyword"}, {21, 25, "string"}})
	if colored != 0 || plain != 0 {
		t.Fatalf("steady frame allocs: %v with spans, %v without; want 0", colored, plain)
	}
}

// TestLongChildListSteadyAllocations checks that a column with more children
// than elementMaxKeep, like a long Select menu, keeps its child lists across
// frames.
func TestLongChildListSteadyAllocations(t *testing.T) {
	r := spanRuntime(t)
	view := func(f *Frame) {
		col := f.Root().Column()
		for range 600 {
			col.Text("feat/branch (worktree)")
		}
	}
	r.Build(view)
	r.Redraw()
	r.Build(view)
	if allocs := testing.AllocsPerRun(10, func() { r.Redraw(); r.Build(view) }); allocs != 0 {
		t.Fatalf("steady frame with 600 children: %v allocs, want 0", allocs)
	}
}

// TestMovingLongListRetention checks that a long child list built at a
// different arena slot each frame leaves big capacity in few slots, not in
// every slot it passed through.
func TestMovingLongListRetention(t *testing.T) {
	r := spanRuntime(t)
	extra := 0
	view := func(f *Frame) {
		root := f.Root()
		for range extra {
			root.Text("log line")
		}
		col := root.Column()
		for range 600 {
			col.Text("feat/branch (worktree)")
		}
	}
	for extra = range 40 {
		r.Redraw()
		r.Build(view)
	}
	big := 0
	for i := range r.arenas {
		a := &r.arenas[i]
		for _, chunk := range a.chunks {
			for j := range chunk {
				if cap(chunk[j].children) > elementMaxKeep || cap(chunk[j].ln.Children) > elementMaxKeep {
					big++
				}
			}
		}
	}
	if big > 4 {
		t.Fatalf("%d slots keep a long child list's capacity, want at most 4", big)
	}
}

// TestManyElementsSteadyAllocations checks that a frame of more than 2048
// elements, like the file list of a large diff, reuses its arena.
func TestManyElementsSteadyAllocations(t *testing.T) {
	r := spanRuntime(t)
	view := func(f *Frame) {
		col := f.Root().Column()
		for range 1200 {
			row := col.Row()
			row.Text("a.go")
			row.Text("+12")
		}
	}
	r.Build(view)
	r.Redraw()
	r.Build(view)
	if allocs := testing.AllocsPerRun(5, func() { r.Redraw(); r.Build(view) }); allocs != 0 {
		t.Fatalf("steady frame with 3600 elements: %v allocs, want 0", allocs)
	}
}
