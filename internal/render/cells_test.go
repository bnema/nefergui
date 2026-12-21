package render

import (
	"image/color"
	"testing"

	"bnema.dev/nefergui/internal/layout"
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
			for _, q := range frame.Quads {
				if q.Op == "glyph" {
					glyphs++
				} else {
					rects = append(rects, q.Rect)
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

// BenchmarkCells prepares and lists a full 200x60 screen in which every cell
// has a glyph and its own background.
func BenchmarkCells(b *testing.B) {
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
