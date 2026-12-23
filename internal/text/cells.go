package text

import (
	"math"
	"slices"

	"github.com/go-text/typesetting/font"
	"golang.org/x/image/font/sfnt"
)

// CellMetrics are the dimensions of a grid cell in whole physical pixels, so
// every cell of a grid starts on a pixel and glyph masks are shared.
type CellMetrics struct{ Width, Height, Baseline int }

// CellGlyph is the glyph of one character; a nil Face means no font has it.
type CellGlyph struct {
	Face *Face
	ID   font.GID
}

// CellFont maps characters to glyphs one by one, without shaping: a cell grid
// has no ligatures, kerning or bidi. Like its Engine it is single-goroutine.
type CellFont struct {
	catalog  *Catalog
	requests [4]Request // indexed by cellStyle
	ascii    [4][128]CellGlyph
	asciiSet [4][128]bool
	glyphs   map[cellRune]CellGlyph
	buf      sfnt.Buffer
	size     float64 // of metrics
	metrics  CellMetrics
}

type cellRune struct {
	r     rune
	style uint8
}

const (
	maxCellFonts  = 8
	maxCellGlyphs = 1 << 16
)

func cellStyle(bold, italic bool) uint8 {
	var s uint8
	if bold {
		s |= 1
	}
	if italic {
		s |= 2
	}
	return s
}

// CellFont returns the cell font of families, cached by the engine.
func (e *Engine) CellFont(families []string) *CellFont {
	for _, c := range e.cells {
		if slices.Equal(c.requests[0].Families, families) {
			return c
		}
	}
	c := &CellFont{catalog: e.catalog, glyphs: make(map[cellRune]CellGlyph)}
	families = slices.Clone(families)
	for style := range c.requests {
		r := Request{Families: families, Weight: 400, Italic: style&2 != 0}
		if style&1 != 0 {
			r.Weight = 700
		}
		c.requests[style] = r
	}
	if len(e.cells) >= maxCellFonts {
		e.cells = slices.Delete(e.cells, 0, 1)
	}
	e.cells = append(e.cells, c)
	return c
}

// Metrics returns the cell size at a physical font size in pixels.
func (c *CellFont) Metrics(size float64) CellMetrics {
	if c.metrics != (CellMetrics{}) && c.size == size {
		return c.metrics
	}
	width, ascent, height := size*0.6, size*0.8, size*1.2
	if f := c.primary(); f != nil {
		if w, a, h, ok := f.lineMetrics(&c.buf, size); ok && h > 0 {
			width, ascent, height = w, a, h
		}
	}
	c.size, c.metrics = size, CellMetrics{
		Width:    max(1, int(math.Round(width))),
		Height:   max(1, int(math.Ceil(height))),
		Baseline: int(math.Round(ascent)),
	}
	return c.metrics
}

// primary is the first usable regular face.
func (c *CellFont) primary() *Face {
	for _, faces := range [][]*Face{c.catalog.candidates(c.requests[0]), c.catalog.fallbackWindow([]rune{'M'}, c.requests[0])} {
		for _, f := range faces {
			if f.rasterReady() {
				return f
			}
		}
	}
	return nil
}

// Glyph returns the glyph of r: from the requested families first, then from
// any installed font that covers it.
func (c *CellFont) Glyph(r rune, bold, italic bool) CellGlyph {
	style := cellStyle(bold, italic)
	if r >= 0 && r < 128 {
		if !c.asciiSet[style][r] {
			c.ascii[style][r], c.asciiSet[style][r] = c.find(r, style), true
		}
		return c.ascii[style][r]
	}
	key := cellRune{r, style}
	if g, ok := c.glyphs[key]; ok {
		return g
	}
	g := c.find(r, style)
	if len(c.glyphs) >= maxCellGlyphs {
		clear(c.glyphs)
	}
	c.glyphs[key] = g
	return g
}

func (c *CellFont) find(r rune, style uint8) CellGlyph {
	req := c.requests[style]
	for _, f := range c.catalog.candidates(req) {
		if g, ok := c.glyph(f, r); ok {
			return g
		}
	}
	for _, f := range c.catalog.fallbackWindow([]rune{r}, req) {
		if g, ok := c.glyph(f, r); ok {
			return g
		}
	}
	return CellGlyph{}
}

func (c *CellFont) glyph(f *Face, r rune) (CellGlyph, bool) {
	if !f.rasterReady() {
		return CellGlyph{}, false
	}
	id, ok := f.glyphIndex(&c.buf, r)
	return CellGlyph{Face: f, ID: id}, ok
}
