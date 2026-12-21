package render

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/layout"
	"bnema.dev/nefergui/internal/text"
)

// cells appends the quads of a grid: backgrounds first, merged along each row,
// then glyphs, line decorations and the cursor. The grid starts on a physical
// pixel and every cell has whole-pixel dimensions.
func (p *Preparer) cells(quads []Quad, c *layout.CellPaint, box layout.Rect, alpha float64, clip layout.Rect, scale float64) ([]Quad, error) {
	if c == nil || c.Grid == nil || c.Font == nil || c.Size <= 0 {
		return nil, fmt.Errorf("render: cells without a grid or font")
	}
	g := c.Grid
	if g.Cols < 0 || g.Rows < 0 || len(g.Cells) < g.Cols*g.Rows {
		return nil, fmt.Errorf("render: grid of %dx%d with %d cells", g.Cols, g.Rows, len(g.Cells))
	}
	size := c.Size * scale
	m := c.Font.Metrics(size)
	origin := physical(box, scale)
	clip = intersect(clip, origin)
	if clip.W == 0 || clip.H == 0 || g.Cols == 0 {
		return quads, nil
	}
	w, h := float64(m.Width), float64(m.Height)
	first := max(0, int((clip.Y-origin.Y)/h))
	last := min(g.Rows, int(math.Ceil((clip.Y+clip.H-origin.Y)/h)))
	rect := func(x, y, rw, rh float64, col color.NRGBA) {
		r := layout.Rect{X: x, Y: y, W: rw, H: rh}
		if v := intersect(clip, r); v.W > 0 && v.H > 0 {
			quads = append(quads, Quad{Op: "rect", Rect: r, Clip: clip, Shape: r, Color: opacity(cellColor(col), alpha)})
		}
	}
	for y := first; y < last; y++ {
		row := g.Cells[y*g.Cols : (y+1)*g.Cols]
		for x := 0; x < len(row); {
			bg, start := row[x].Bg, x
			for x < len(row) && row[x].Bg == bg {
				x++
			}
			if bg.A > 0 {
				rect(origin.X+float64(start)*w, origin.Y+float64(y)*h, float64(x-start)*w, h, bg)
			}
		}
	}
	line := math.Max(1, math.Round(size/14))
	for y := first; y < last; y++ {
		row := g.Cells[y*g.Cols : (y+1)*g.Cols]
		top := origin.Y + float64(y)*h
		for x := range row {
			cell := &row[x]
			left := origin.X + float64(x)*w
			if cell.Attrs&layout.CellUnderline != 0 {
				rect(left, top+math.Min(h-line, float64(m.Baseline)+line), w, line, cell.Fg)
			}
			if cell.Attrs&layout.CellStrikethrough != 0 {
				rect(left, top+math.Round(float64(m.Baseline)*0.68), w, line, cell.Fg)
			}
			if cell.Rune <= ' ' {
				continue
			}
			place, err := p.cellGlyph(c.Font, cell, size)
			if err != nil {
				return nil, err
			}
			if place.Page < 0 || place.Rect.Empty() {
				continue
			}
			r := layout.Rect{X: left + float64(place.Origin.X), Y: top + float64(m.Baseline+place.Origin.Y), W: float64(place.Rect.Dx()), H: float64(place.Rect.Dy())}
			if v := intersect(clip, r); v.W > 0 && v.H > 0 {
				quads = append(quads, Quad{Op: "glyph", Rect: r, Clip: clip, Color: opacity(cellColor(cell.Fg), alpha), Glyph: place})
			}
		}
	}
	if cur := g.Cursor; cur.Col >= 0 && cur.Col < g.Cols && cur.Row >= 0 && cur.Row < g.Rows {
		x, y := origin.X+float64(cur.Col)*w, origin.Y+float64(cur.Row)*h
		switch cur.Shape {
		case layout.CellCursorBar:
			rect(x, y, math.Max(1, math.Round(scale*1.5)), h, cur.Color)
		case layout.CellCursorUnderline:
			rect(x, y+h-2*line, w, 2*line, cur.Color)
		case layout.CellCursorOutline:
			rect(x, y, w, line, cur.Color)
			rect(x, y+h-line, w, line, cur.Color)
			rect(x, y+line, line, h-2*line, cur.Color)
			rect(x+w-line, y+line, line, h-2*line, cur.Color)
		}
	}
	return quads, nil
}

// cellGlyph returns the atlas placement of a cell's character. A character no
// font can draw is cached as an empty glyph: program output must not make a
// whole frame fail.
func (p *Preparer) cellGlyph(f *text.CellFont, cell *layout.Cell, size float64) (text.Placement, error) {
	g := f.Glyph(cell.Rune, cell.Attrs&layout.CellBold != 0, cell.Attrs&layout.CellItalic != 0)
	if g.Face == nil {
		return text.Placement{Page: -1}, nil
	}
	key, err := text.GlyphKey(g.Face, g.ID, size, 0, g.Face.Variations)
	if err != nil {
		return text.Placement{}, err
	}
	if place, ok := p.Atlas.Lookup(key); ok {
		return place, nil
	}
	mask, err := text.Rasterize(g.Face, key)
	if err != nil {
		mask = text.Mask{Alpha: image.NewAlpha(image.Rectangle{})}
	}
	return p.Atlas.Insert(key, mask)
}

func cellColor(c color.NRGBA) css.Color {
	return css.Color{R: float64(c.R) / 255, G: float64(c.G) / 255, B: float64(c.B) / 255, A: float64(c.A) / 255}
}
