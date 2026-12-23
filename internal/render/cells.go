package render

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"math/bits"
	"slices"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/layout"
	"bnema.dev/nefergui/internal/presentation/vkdevice"
	"bnema.dev/nefergui/internal/text"
)

// cellKey identifies one drawing of a grid: a grid shown by two nodes has two
// sets of quads. n tells apart drawings with the same node ID in one frame,
// which duplicate sibling keys produce.
type cellKey struct {
	id   string
	grid *layout.CellGrid
	n    int
}

// cellCache keeps the GPU instances of a drawn grid, so that a frame only
// rebuilds the rows whose cells changed.
type cellCache struct {
	place     cellPlace
	evictions uint64 // of the atlas when the rows were last checked
	frame     uint64 // last frame that drew the grid
	tried     cellRoom
	cells     []layout.Cell
	rows      []cellRow
}

// cellPlace is everything but the cells that the instances depend on.
type cellPlace struct {
	cols, rows int
	font       *text.CellFont
	size       float64
	metrics    text.CellMetrics
	alpha      float64
	origin     layout.Rect
	clip       layout.Rect
}

type cellRow struct {
	back, front []vkdevice.Instance // backgrounds; glyphs and line decorations
	pages       uint64              // atlas pages of the glyphs
	valid       bool                // the quads match the cells and may be drawn
	missing     bool                // the full atlas refused some glyphs
}

// cellRoom is what decides whether the atlas has room for new characters: an
// unchanged row that misses some is only rebuilt when it differs.
type cellRoom struct {
	evictions    uint64
	used, claims uint64 // pages used by the frame, and by its grids
}

// cells appends the quads of a grid: all backgrounds first, then the glyphs and
// line decorations, then the cursor. The grid starts on a physical pixel and
// every cell has whole-pixel dimensions. The quads alias the cache, which the
// next Prepare changes.
func (p *Preparer) cells(quads []Quad, id string, c *layout.CellPaint, box layout.Rect, alpha float64, clip layout.Rect, scale float64) ([]Quad, error) {
	if c == nil || c.Grid == nil || c.Font == nil || c.Size <= 0 {
		return nil, fmt.Errorf("render: cells without a grid or font")
	}
	g := c.Grid
	if g.Cols < 0 || g.Rows < 0 || len(g.Cells) < g.Cols*g.Rows {
		return nil, fmt.Errorf("render: grid of %dx%d with %d cells", g.Cols, g.Rows, len(g.Cells))
	}
	size := c.Size * scale
	origin := physical(box, scale)
	clip = intersect(clip, origin)
	if clip.W == 0 || clip.H == 0 || g.Cols == 0 || g.Rows == 0 {
		return quads, nil
	}
	m := c.Font.Metrics(size)
	place := cellPlace{g.Cols, g.Rows, c.Font, size, m, alpha, origin, clip}
	key := cellKey{id: id, grid: g}
	cache := p.grids[key]
	for cache != nil && cache.frame == p.frame {
		key.n++
		cache = p.grids[key]
	}
	if cache == nil {
		if p.grids == nil {
			p.grids = make(map[cellKey]*cellCache)
		}
		cache = &cellCache{}
		p.grids[key] = cache
	}
	cells := g.Cells[:g.Cols*g.Rows]
	if cache.place != place || cache.evictions != p.Atlas.Evictions() {
		cache.place = place
		cache.rows = slices.Grow(cache.rows[:0], g.Rows)[:g.Rows]
		cache.cells = slices.Grow(cache.cells[:0], len(cells))[:len(cells)]
		for y := range cache.rows {
			cache.rows[y].valid, cache.rows[y].pages = false, 0
		}
	}
	// Mark the kept glyphs as used first: drawing the other rows may evict
	// atlas pages.
	for y := range cache.rows {
		row := &cache.rows[y]
		from, to := y*g.Cols, (y+1)*g.Cols
		same := slices.Equal(cache.cells[from:to], cells[from:to])
		if same && p.claimPages(row.pages) {
			continue // an incomplete row keeps what it shows
		}
		// Changed, or its pages exceed what is left to grids in this frame.
		row.valid, row.pages = false, 0
		if !same {
			copy(cache.cells[from:to], cells[from:to])
		}
	}
	line := math.Max(1, math.Round(size/14))
	room := cellRoom{p.Atlas.Evictions(), p.Atlas.Used(), p.cellPages}
	retry := room != cache.tried
	cache.tried = room
	for y := range cache.rows {
		if row := &cache.rows[y]; !row.valid || row.missing && retry {
			complete, err := p.cellRow(row, cache.cells[y*g.Cols:(y+1)*g.Cols], origin.Y+float64(y*m.Height), &place, m, line)
			if err != nil {
				return nil, err
			}
			row.valid, row.missing = true, !complete
		}
	}
	cache.evictions, cache.frame = p.Atlas.Evictions(), p.frame
	for y := range cache.rows {
		if back := &cache.rows[y].back; len(*back) > 0 {
			quads = append(quads, Quad{Op: "cells", Cells: back})
		}
	}
	for y := range cache.rows {
		if front := &cache.rows[y].front; len(*front) > 0 {
			quads = append(quads, Quad{Op: "cells", Cells: front})
		}
	}
	return cellCursor(quads, g, &place, m, line, scale), nil
}

// dropGrids forgets the drawings the last frame did not make.
func (p *Preparer) dropGrids() {
	for key, c := range p.grids {
		if c.frame != p.frame {
			delete(p.grids, key)
		}
	}
}

// cellRow builds the quads of one row. complete is false when the atlas had no
// room for a glyph, which a later frame may find.
func (p *Preparer) cellRow(out *cellRow, row []layout.Cell, top float64, at *cellPlace, m text.CellMetrics, line float64) (complete bool, err error) {
	complete = true
	out.back, out.front, out.pages = out.back[:0], out.front[:0], 0
	w, h := float64(m.Width), float64(m.Height)
	if top >= at.clip.Y+at.clip.H || top+h <= at.clip.Y {
		return complete, nil
	}
	for x := 0; x < len(row); {
		bg, start := row[x].Bg, x
		for x < len(row) && row[x].Bg == bg {
			x++
		}
		if bg.A > 0 {
			out.back = at.rect(out.back, at.origin.X+float64(start)*w, top, float64(x-start)*w, h, bg)
		}
	}
	for x := range row {
		cell := &row[x]
		left := at.origin.X + float64(x)*w
		if cell.Attrs&layout.CellUnderline != 0 {
			out.front = at.rect(out.front, left, top+math.Min(h-line, float64(m.Baseline)+line), w, line, cell.Fg)
		}
		if cell.Attrs&layout.CellStrikethrough != 0 {
			out.front = at.rect(out.front, left, top+math.Round(float64(m.Baseline)*0.68), w, line, cell.Fg)
		}
		if cell.Rune <= ' ' {
			continue
		}
		var place text.Placement
		var full bool
		if isBox(cell.Rune) {
			place, full = p.boxGlyph(cell.Rune, m, int(line))
		} else if place, full, err = p.cellGlyph(at.font, cell, at.size); err != nil {
			return false, err
		}
		complete = complete && !full
		if place.Page < 0 || place.Rect.Empty() {
			continue
		}
		out.pages |= 1 << place.Page
		r := layout.Rect{X: left + float64(place.Origin.X), Y: top + float64(m.Baseline+place.Origin.Y), W: float64(place.Rect.Dx()), H: float64(place.Rect.Dy())}
		if v := intersect(at.clip, r); v.W > 0 && v.H > 0 {
			out.front = append(out.front, instanceOf(&Quad{Op: "glyph", Rect: r, Clip: at.clip, Color: opacity(cellColor(cell.Fg), at.alpha), Glyph: place}))
		}
	}
	return complete, nil
}

func (at *cellPlace) rect(dst []vkdevice.Instance, x, y, w, h float64, c color.NRGBA) []vkdevice.Instance {
	r := layout.Rect{X: x, Y: y, W: w, H: h}
	if v := intersect(at.clip, r); v.W == 0 || v.H == 0 {
		return dst
	}
	return append(dst, instanceOf(&Quad{Op: "rect", Rect: r, Clip: at.clip, Shape: r, Color: opacity(cellColor(c), at.alpha)}))
}

func cellCursor(quads []Quad, g *layout.CellGrid, at *cellPlace, m text.CellMetrics, line, scale float64) []Quad {
	cur := g.Cursor
	if cur.Col < 0 || cur.Col >= g.Cols || cur.Row < 0 || cur.Row >= g.Rows {
		return quads
	}
	w, h := float64(m.Width), float64(m.Height)
	x, y := at.origin.X+float64(cur.Col)*w, at.origin.Y+float64(cur.Row)*h
	span := w * float64(max(1, min(cur.Width, g.Cols-cur.Col))) // of underline and outline
	rect := func(x, y, w, h float64) {
		r := layout.Rect{X: x, Y: y, W: w, H: h}
		if v := intersect(at.clip, r); v.W > 0 && v.H > 0 {
			quads = append(quads, Quad{Op: "rect", Rect: r, Clip: at.clip, Shape: r, Color: opacity(cellColor(cur.Color), at.alpha)})
		}
	}
	switch cur.Shape {
	case layout.CellCursorBar:
		rect(x, y, math.Max(1, math.Round(scale*1.5)), h)
	case layout.CellCursorUnderline:
		rect(x, y+h-2*line, span, 2*line)
	case layout.CellCursorOutline:
		rect(x, y, span, line)
		rect(x, y+h-line, span, line)
		rect(x, y+line, line, h-2*line)
		rect(x+span-line, y+line, line, h-2*line)
	}
	return quads
}

func (p *Preparer) cellPageLimit() int { return max(1, p.Atlas.MaxPages-1) }

// claimPages adds pages to those the grids of this frame use and marks them as
// used, unless that exceeds their limit.
func (p *Preparer) claimPages(pages uint64) bool {
	all := p.cellPages | pages
	if all != p.cellPages && bits.OnesCount64(all) > p.cellPageLimit() {
		return false
	}
	p.cellPages = all
	p.Atlas.Touch(pages)
	return true
}

// cellLookup finds a cached character on a page grids may use in this frame.
func (p *Preparer) cellLookup(key text.Key) (text.Placement, bool) {
	place, ok := p.Atlas.Peek(key)
	if !ok || place.Page >= 0 && !p.claimPages(1<<place.Page) {
		return text.Placement{}, false
	}
	return place, true
}

// cellInsert adds the mask of a cell character to the atlas. One that does not
// fit is left out; full reports that it could fit later.
func (p *Preparer) cellInsert(key text.Key, mask text.Mask) (place text.Placement, full bool) {
	allowed := p.cellPages
	if bits.OnesCount64(allowed) < p.cellPageLimit() {
		allowed = ^uint64(0)
	}
	place, err := p.Atlas.InsertIn(key, mask, allowed)
	if err != nil {
		size := mask.Alpha.Rect.Size()
		full = max(size.X, size.Y)+2 <= p.Atlas.Size // with padding
		p.cellFull = p.cellFull || full
		return text.Placement{Page: -1}, full
	}
	if place.Page >= 0 {
		p.claimPages(1 << place.Page)
	}
	return place, false
}

// cellGlyph returns the atlas placement of a cell's character. A character no
// font can draw, or that does not fit in the atlas, is left out: program output
// must not make a whole frame fail. full is as for cellInsert.
func (p *Preparer) cellGlyph(f *text.CellFont, cell *layout.Cell, size float64) (place text.Placement, full bool, err error) {
	g := f.Glyph(cell.Rune, cell.Attrs&layout.CellBold != 0, cell.Attrs&layout.CellItalic != 0)
	if g.Face == nil {
		return text.Placement{Page: -1}, false, nil
	}
	key, err := text.GlyphKey(g.Face, g.ID, size, 0, g.Face.Variations)
	if err != nil {
		return text.Placement{}, false, err
	}
	if place, ok := p.cellLookup(key); ok {
		return place, false, nil
	}
	if p.cellFull {
		return text.Placement{Page: -1}, true, nil
	}
	p.cellRasters++
	mask, err := text.Rasterize(g.Face, key)
	if err != nil {
		mask = text.Mask{Alpha: image.NewAlpha(image.Rectangle{})}
	}
	place, full = p.cellInsert(key, mask)
	return place, full, nil
}

func cellColor(c color.NRGBA) css.Color {
	return css.Color{R: float64(c.R) / 255, G: float64(c.G) / 255, B: float64(c.B) / 255, A: float64(c.A) / 255}
}
