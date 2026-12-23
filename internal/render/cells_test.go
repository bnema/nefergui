package render

import (
	"bytes"
	"image/color"
	"math"
	"slices"
	"testing"

	"bnema.dev/nefergui/internal/layout"
	"bnema.dev/nefergui/internal/presentation/vkdevice"
	"bnema.dev/nefergui/internal/text"
)

var (
	cellWhite = color.NRGBA{255, 255, 255, 255}
	cellRed   = color.NRGBA{255, 0, 0, 255}
)

func cellFont(t testing.TB) *text.CellFont {
	t.Helper()
	catalog, err := text.Load(text.DirectorySource("../../testdata/fonts"))
	if err != nil {
		t.Fatal(err)
	}
	return text.NewEngine(catalog).CellFont([]string{"Noto Sans"})
}

func cellCommand(f *text.CellFont, g *layout.CellGrid) []layout.Command {
	return []layout.Command{{Op: "cells", Opacity: 1, Rect: layout.Rect{X: 10, Y: 20, W: 4000, H: 4000}, Cells: &layout.CellPaint{Grid: g, Font: f, Size: 16}}}
}

func TestPrepareCells(t *testing.T) {
	f := cellFont(t)
	m := f.Metrics(16)
	w, h := float64(m.Width), float64(m.Height)
	tests := []struct {
		name  string
		grid  layout.CellGrid
		rects []layout.Rect
		glyph int
	}{
		{"blank", layout.CellGrid{Cols: 2, Rows: 1, Cells: []layout.Cell{{Rune: ' '}, {}}}, nil, 0},
		{"text", layout.CellGrid{Cols: 2, Rows: 1, Cells: []layout.Cell{{Rune: 'a', Fg: cellWhite}, {Rune: 'b', Fg: cellWhite}}}, nil, 2},
		{"merged backgrounds", layout.CellGrid{Cols: 3, Rows: 1, Cells: []layout.Cell{{Bg: cellRed}, {Bg: cellRed}, {Bg: cellWhite}}},
			[]layout.Rect{{X: 10, Y: 20, W: 2 * w, H: h}, {X: 10 + 2*w, Y: 20, W: w, H: h}}, 0},
		{"bar cursor on the second row", layout.CellGrid{Cols: 1, Rows: 2, Cells: make([]layout.Cell, 2), Cursor: layout.CellCursor{Row: 1, Shape: layout.CellCursorBar, Color: cellRed}},
			[]layout.Rect{{X: 10, Y: 20 + h, W: 2, H: h}}, 0},
		{"cursor outside the grid", layout.CellGrid{Cols: 1, Rows: 1, Cells: make([]layout.Cell, 1), Cursor: layout.CellCursor{Col: 1, Shape: layout.CellCursorBar, Color: cellRed}}, nil, 0},
		{"no font covers it", layout.CellGrid{Cols: 1, Rows: 1, Cells: []layout.Cell{{Rune: 0x10fffd, Fg: cellWhite}}}, nil, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := NewPreparer(1024, 4)
			if err != nil {
				t.Fatal(err)
			}
			frame, err := p.Prepare(cellCommand(f, &tt.grid), 1, 8000, 8000)
			if err != nil {
				t.Fatal(err)
			}
			var rects []layout.Rect
			glyphs := 0
			instances, _ := ListInstances(frame)
			for _, q := range instances {
				if q.KindLayer[0] == 1 {
					glyphs++
				} else {
					rects = append(rects, layout.Rect{X: float64(q.Bounds[0]), Y: float64(q.Bounds[1]), W: float64(q.Bounds[2]), H: float64(q.Bounds[3])})
				}
			}
			if glyphs != tt.glyph {
				t.Errorf("glyphs = %d, want %d", glyphs, tt.glyph)
			}
			if len(rects) != len(tt.rects) {
				t.Fatalf("rects = %v, want %v", rects, tt.rects)
			}
			for i := range rects {
				if rects[i] != tt.rects[i] {
					t.Errorf("rect %d = %v, want %v", i, rects[i], tt.rects[i])
				}
			}
		})
	}
}

func TestPrepareCellsRejectsShortGrid(t *testing.T) {
	p, err := NewPreparer(1024, 4)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Prepare(cellCommand(cellFont(t), &layout.CellGrid{Cols: 2, Rows: 2, Cells: make([]layout.Cell, 3)}), 1, 100, 100); err == nil {
		t.Fatal("a grid with missing cells was accepted")
	}
}

// TestPrepareCellsCache changes a grid between frames and compares each frame
// with one prepared from scratch.
func TestPrepareCellsCache(t *testing.T) {
	f := cellFont(t)
	cached, err := NewPreparer(48, 6) // small enough to evict pages
	if err != nil {
		t.Fatal(err)
	}
	g := &layout.CellGrid{Cols: 4, Rows: 3, Cells: make([]layout.Cell, 12)}
	commands := cellCommand(f, g)
	for i := range 200 {
		if i%3 != 0 {
			g.Cells[i*7%12] = layout.Cell{Rune: rune('!' + i%90), Fg: cellWhite, Bg: color.NRGBA{uint8(i), 0, 0, 255}}
		}
		commands[0].Rect.X = float64(i / 50)
		frame, err := cached.Prepare(commands, 1, 400, 400)
		if err != nil {
			t.Fatal(err)
		}
		got, _ := ListInstances(frame)
		fresh, err := NewPreparer(1024, 4)
		if err != nil {
			t.Fatal(err)
		}
		if frame, err = fresh.Prepare(commands, 1, 400, 400); err != nil {
			t.Fatal(err)
		}
		want, _ := ListInstances(frame)
		if len(got) != len(want) {
			t.Fatalf("frame %d: %d instances, want %d", i, len(got), len(want))
		}
		for j := range got {
			if got[j].Bounds != want[j].Bounds || got[j].Color != want[j].Color {
				t.Fatalf("frame %d, instance %d: %v, want %v", i, j, got[j], want[j])
			}
			if got[j].KindLayer[0] == 1 && !sameMask(cached, fresh, got[j], want[j]) {
				t.Fatalf("frame %d, instance %d shows another glyph", i, j)
			}
		}
	}
	if cached.Atlas.Evictions() == 0 {
		t.Fatal("the test did not evict atlas pages")
	}
	if _, err := cached.Prepare(nil, 1, 400, 400); err != nil || len(cached.grids) != 0 {
		t.Fatalf("an undrawn grid stays cached: %d, %v", len(cached.grids), err)
	}
}

// TestPrepareCellsSharedGrid draws one grid in two nodes. Nodes with a
// duplicate sibling key share their ID, and must not share quads either.
func TestPrepareCellsSharedGrid(t *testing.T) {
	f := cellFont(t)
	for _, tt := range []struct {
		name string
		ids  [2]string
	}{{"two nodes", [2]string{"a", "b"}}, {"duplicate ID", [2]string{"a", "a"}}} {
		t.Run(tt.name, func(t *testing.T) {
			p, err := NewPreparer(1024, 4)
			if err != nil {
				t.Fatal(err)
			}
			g := &layout.CellGrid{Cols: 1, Rows: 2, Cells: []layout.Cell{{Bg: cellRed}, {Bg: cellRed}}}
			commands := append(cellCommand(f, g), cellCommand(f, g)...)
			commands[0].ID, commands[1].ID = tt.ids[0], tt.ids[1]
			commands[1].Rect.X = 500
			check := func(second color.NRGBA) {
				t.Helper()
				frame, err := p.Prepare(commands, 1, 8000, 8000)
				if err != nil {
					t.Fatal(err)
				}
				instances, _ := ListInstances(frame)
				var got [][3]float32 // x, y, green
				for _, v := range instances {
					got = append(got, [3]float32{v.Bounds[0], v.Bounds[1], v.Color[1]})
				}
				h := float32(f.Metrics(16).Height)
				green := float32(second.G) / 255
				want := [][3]float32{{10, 20, 0}, {10, 20 + h, green}, {500, 20, 0}, {500, 20 + h, green}}
				if !slices.Equal(got, want) {
					t.Fatalf("instances = %v, want %v", got, want)
				}
			}
			check(cellRed)
			g.Cells[1].Bg = cellWhite
			check(cellWhite)
			if len(p.grids) != 2 {
				t.Fatalf("%d cached grids, want 2", len(p.grids))
			}
			commands = commands[:1]
			if _, err := p.Prepare(commands, 1, 8000, 8000); err != nil || len(p.grids) != 1 {
				t.Fatalf("a removed node stays cached: %d, %v", len(p.grids), err)
			}
		})
	}
}

// A glyph the full atlas refused is retried by the next frame, although its row
// did not change.
func TestPrepareCellsRetriesFullAtlas(t *testing.T) {
	f := cellFont(t)
	grid := func(runes ...rune) *layout.CellGrid {
		g := &layout.CellGrid{Cols: len(runes), Rows: 1}
		for _, r := range runes {
			g.Cells = append(g.Cells, layout.Cell{Rune: r, Fg: cellWhite})
		}
		return g
	}
	for _, tt := range []struct {
		name string
		r    rune
	}{{"font glyph", 'W'}, {"drawn character", 0x2580}} {
		t.Run(tt.name, func(t *testing.T) {
			p, err := NewPreparer(32, 1) // room for one cell-sized mask
			if err != nil {
				t.Fatal(err)
			}
			filler := cellCommand(f, grid(0x2588, 0x2593))
			filler[0].ID = "filler"
			late := cellCommand(f, grid(tt.r))
			late[0].ID = "late"
			late[0].Rect.X = 500
			glyphs := func(commands []layout.Command) (n int) {
				t.Helper()
				frame, err := p.Prepare(commands, 1, 8000, 8000)
				if err != nil {
					t.Fatal(err)
				}
				instances, _ := ListInstances(frame)
				for _, v := range instances {
					if v.KindLayer[0] == 1 && v.Bounds[0] > 400 { // the late node; ink may start left of its cell
						n++
					}
				}
				return n
			}
			both := append(filler, late...)
			for range 2 {
				if n := glyphs(both); n != 0 {
					t.Fatalf("%d glyphs with a full atlas", n)
				}
			}
			if n := glyphs(late); n != 1 {
				t.Fatalf("%d glyphs once the atlas has room, want 1", n)
			}
		})
	}
}

// Retrying a row must not cost the glyphs it already shows: a change in an
// earlier row does not evict their page.
func TestPrepareCellsKeepsGlyphsOfIncompleteRow(t *testing.T) {
	p, err := NewPreparer(40, 1) // room for two cell-sized masks
	if err != nil {
		t.Fatal(err)
	}
	f := cellFont(t)
	g := &layout.CellGrid{Cols: 3, Rows: 2, Cells: make([]layout.Cell, 6)}
	for i, r := range []rune{0x2588, 0x2593, 0x2580} { // the third does not fit
		g.Cells[3+i] = layout.Cell{Rune: r, Fg: cellWhite}
	}
	second := 20 + float32(f.Metrics(16).Height)
	for i, r := range []rune{0, 0x2584} {
		g.Cells[0] = layout.Cell{Rune: r, Fg: cellWhite}
		frame, err := p.Prepare(cellCommand(f, g), 1, 8000, 8000)
		if err != nil {
			t.Fatal(err)
		}
		instances, _ := ListInstances(frame)
		kept := 0
		for _, v := range instances {
			if v.Bounds[1] >= second {
				kept++
			}
		}
		if kept != 2 {
			t.Fatalf("frame %d: %d glyphs in the second row, want 2", i, kept)
		}
	}
}

// A mask larger than an atlas page never fits: its row is not rebuilt for it.
func TestPrepareCellsKeepsRowOfOversizedGlyph(t *testing.T) {
	for _, r := range []rune{'W', 0x2588} {
		p, err := NewPreparer(8, 1)
		if err != nil {
			t.Fatal(err)
		}
		g := &layout.CellGrid{Cols: 1, Rows: 1, Cells: []layout.Cell{{Rune: r, Fg: cellWhite}}}
		if _, err := p.Prepare(cellCommand(cellFont(t), g), 1, 8000, 8000); err != nil {
			t.Fatal(err)
		}
		if p.grids[cellKey{grid: g}].rows[0].missing {
			t.Errorf("%q: the row will be rebuilt every frame", r)
		}
	}
}

// The width of a cursor covers wide characters with the underline and outline
// shapes, stopping at the last column. A bar stays thin at the left edge.
func TestPrepareCellsCursorWidth(t *testing.T) {
	f := cellFont(t)
	m := f.Metrics(16)
	w, h := float32(m.Width), float32(m.Height)
	const line, x, y = 1, 10, 20
	underline := func(col, width float32) [][4]float32 {
		return [][4]float32{{x + col*w, y + h - 2*line, width * w, 2 * line}}
	}
	outline := func(col, width float32) [][4]float32 {
		left, cw := x+col*w, width*w
		return [][4]float32{{left, y, cw, line}, {left, y + h - line, cw, line}, {left, y + line, line, h - 2*line}, {left + cw - line, y + line, line, h - 2*line}}
	}
	bar := func(col float32) [][4]float32 { return [][4]float32{{x + col*w, y, 2, h}} }
	for _, tt := range []struct {
		name       string
		shape      layout.CellCursorShape
		col, width int
		want       [][4]float32
	}{
		{"underline unset", layout.CellCursorUnderline, 0, 0, underline(0, 1)},
		{"underline wide", layout.CellCursorUnderline, 0, 2, underline(0, 2)},
		{"underline last column", layout.CellCursorUnderline, 2, 2, underline(2, 1)},
		{"outline unset", layout.CellCursorOutline, 0, 0, outline(0, 1)},
		{"outline wide", layout.CellCursorOutline, 0, 2, outline(0, 2)},
		{"outline last column", layout.CellCursorOutline, 2, 2, outline(2, 1)},
		{"bar wide", layout.CellCursorBar, 0, 2, bar(0)},
		{"bar last column", layout.CellCursorBar, 2, 2, bar(2)},
		{"negative width", layout.CellCursorUnderline, 1, -3, underline(1, 1)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p, err := NewPreparer(1024, 4)
			if err != nil {
				t.Fatal(err)
			}
			g := &layout.CellGrid{Cols: 3, Rows: 1, Cells: make([]layout.Cell, 3), Cursor: layout.CellCursor{Col: tt.col, Width: tt.width, Shape: tt.shape, Color: cellRed}}
			frame, err := p.Prepare(cellCommand(f, g), 1, 8000, 8000)
			if err != nil {
				t.Fatal(err)
			}
			if got := instanceBounds(frame); !slices.Equal(got, tt.want) {
				t.Errorf("cursor = %v, want %v", got, tt.want)
			}
		})
	}
}

func instanceBounds(frame Frame) (out [][4]float32) {
	instances, _ := ListInstances(frame)
	for _, v := range instances {
		out = append(out, v.Bounds)
	}
	return out
}

// Wide characters, line decorations and a partly visible grid.
func TestPrepareCellsGeometry(t *testing.T) {
	f := cellFont(t)
	m := f.Metrics(16)
	w, h, base := float32(m.Width), float32(m.Height), float32(m.Baseline)
	const line, x, y = 1, 10, 20
	red := func(r rune, attrs layout.CellAttrs) layout.Cell {
		return layout.Cell{Rune: r, Attrs: attrs, Fg: cellWhite, Bg: cellRed}
	}
	underline := func(col float32) [4]float32 { return [4]float32{x + col*w, y + base + line, w, line} }
	strike := func(col float32) [4]float32 {
		return [4]float32{x + col*w, y + float32(math.Round(float64(base)*0.68)), w, line}
	}
	for _, tt := range []struct {
		name  string
		cells []layout.Cell // one row
		clip  *layout.Rect
		want  [][4]float32 // backgrounds and lines, not glyphs
	}{
		{name: "wide cell", cells: []layout.Cell{red(0x4e00, 0), red(0, 0)}, want: [][4]float32{{x, y, 2 * w, h}}},
		{name: "underlined wide cell", cells: []layout.Cell{red(0x4e00, layout.CellUnderline), red(0, layout.CellUnderline)},
			want: [][4]float32{{x, y, 2 * w, h}, underline(0), underline(1)}},
		{name: "underline and strikethrough", cells: []layout.Cell{{Attrs: layout.CellUnderline | layout.CellStrikethrough, Fg: cellWhite}},
			want: [][4]float32{underline(0), strike(0)}},
		// The bounds stay those of the cell; the instance clip cuts them.
		{name: "partly visible", cells: []layout.Cell{red(' ', 0), {}, red(' ', 0)}, clip: &layout.Rect{X: x, Y: y, W: float64(w) * 1.5, H: float64(h) / 2},
			want: [][4]float32{{x, y, w, h}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p, err := NewPreparer(1024, 4)
			if err != nil {
				t.Fatal(err)
			}
			commands := cellCommand(f, &layout.CellGrid{Cols: len(tt.cells), Rows: 1, Cells: tt.cells})
			if tt.clip != nil {
				commands = []layout.Command{{Op: "clip-push", Rect: *tt.clip}, commands[0], {Op: "clip-pop"}}
			}
			frame, err := p.Prepare(commands, 1, 8000, 8000)
			if err != nil {
				t.Fatal(err)
			}
			instances, _ := ListInstances(frame)
			var got [][4]float32
			for _, v := range instances {
				if v.KindLayer[0] != 1 {
					got = append(got, v.Bounds)
				}
				if tt.clip != nil {
					r := physical(*tt.clip, 1) // whole physical pixels
					if want := [4]float32{float32(r.X), float32(r.Y), float32(r.W), float32(r.H)}; v.Clip != want {
						t.Errorf("clip = %v, want %v", v.Clip, want)
					}
				}
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("quads = %v, want %v", got, tt.want)
			}
		})
	}
}

// Rows scrolled out of the clip, above or below, are not rasterized; partly
// visible ones are drawn.
func TestPrepareCellsSkipsRowsOutsideClip(t *testing.T) {
	f := cellFont(t)
	h := float64(f.Metrics(16).Height)
	p, err := NewPreparer(1024, 4)
	if err != nil {
		t.Fatal(err)
	}
	g := &layout.CellGrid{Cols: 1, Rows: 6, Cells: make([]layout.Cell, 6)}
	for i := range g.Cells {
		g.Cells[i] = layout.Cell{Rune: rune('A' + i), Fg: cellWhite, Bg: cellRed}
	}
	// From the middle of row 2 to the middle of row 3.
	clip := layout.Rect{X: 0, Y: 20 + 2.5*h, W: 100, H: h}
	commands := []layout.Command{{Op: "clip-push", Rect: clip}, cellCommand(f, g)[0], {Op: "clip-pop"}}
	frame, err := p.Prepare(commands, 1, 8000, 8000)
	if err != nil {
		t.Fatal(err)
	}
	instances, _ := ListInstances(frame)
	var rows []float32
	glyphs := 0
	for _, v := range instances {
		if v.KindLayer[0] == 1 {
			glyphs++
		} else {
			rows = append(rows, v.Bounds[1])
		}
	}
	if want := []float32{float32(20 + 2*h), float32(20 + 3*h)}; !slices.Equal(rows, want) {
		t.Errorf("backgrounds at %v, want %v", rows, want)
	}
	if glyphs != 2 || p.cellRasters != 2 {
		t.Errorf("%d glyphs drawn and %d rasterized, want 2", glyphs, p.cellRasters)
	}
}

// sameMask compares the atlas pixels two glyph instances show.
func sameMask(a, b *Preparer, x, y vkdevice.Instance) bool {
	pixels := func(p *Preparer, v vkdevice.Instance) (out []byte) {
		p.Atlas.MarkAllDirty()
		for _, u := range p.Atlas.Uploads() {
			if u.Page != int(v.KindLayer[1]) {
				continue
			}
			x0, y0 := int(math.Round(float64(v.UV[0]*vkdevice.AtlasSize))), int(math.Round(float64(v.UV[1]*vkdevice.AtlasSize)))
			for dy := range int(v.Bounds[3]) {
				from := (y0+dy)*u.Rect.Dx() + x0
				out = append(out, u.Bytes[from:from+int(v.Bounds[2])]...)
			}
		}
		return out
	}
	return bytes.Equal(pixels(a, x), pixels(b, y))
}

// BenchmarkCells prepares and lists a full 200x60 screen in which every cell
// has a glyph and its own background.
func BenchmarkCells(b *testing.B) {
	b.Run("all", func(b *testing.B) { benchmarkCells(b, 60) })
	b.Run("one row", func(b *testing.B) { benchmarkCells(b, 1) })
}

func benchmarkCells(b *testing.B, changed int) {
	g := &layout.CellGrid{Cols: 200, Rows: 60, Cells: make([]layout.Cell, 200*60)}
	for i := range g.Cells {
		g.Cells[i] = layout.Cell{Rune: rune('!' + i%90), Fg: cellWhite, Bg: color.NRGBA{uint8(i), uint8(i >> 4), 40, 255}}
	}
	p, err := NewPreparer(1024, 4)
	if err != nil {
		b.Fatal(err)
	}
	commands := cellCommand(cellFont(b), g)
	var quads []Quad
	var list ListBuffer
	b.ReportAllocs()
	for b.Loop() {
		for y := range changed {
			g.Cells[y*g.Cols].Bg.B ^= 1
		}
		frame, err := p.PrepareInto(quads, commands, 1, 4000, 4000)
		if err != nil {
			b.Fatal(err)
		}
		quads = frame.Quads
		if instances, _, _ := list.List(frame); len(instances) != 2*len(g.Cells) {
			b.Fatalf("%d instances", len(instances))
		}
		p.Submitted(frame.Uploads)
	}
}
