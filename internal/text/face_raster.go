package text

import (
	"bytes"
	"fmt"
	"io"
	"math"

	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// rasterReady loads what drawing single glyphs needs. A static font file is
// mapped and read glyph by glyph, which costs far less memory than ready: no
// shaping tables are parsed. Variable faces need ready.
func (f *Face) rasterReady() bool {
	if f == nil || f.bad {
		return false
	}
	if f.Raster != nil || f.Shape != nil {
		return true
	}
	if f.catalog == nil {
		return false
	}
	raster, err := f.openRaster()
	if err != nil {
		f.fail(err)
		return false
	}
	if raster == nil {
		return f.ready()
	}
	f.Raster = raster
	return true
}

// openRaster returns nil for a variable face.
func (f *Face) openRaster() (*sfnt.Font, error) {
	reader, err := f.catalog.source.Open(f.path)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	data, mapped := mapFont(reader)
	if !mapped {
		if data, err = io.ReadAll(io.LimitReader(reader, maxFontBytes+1)); err != nil {
			return nil, err
		}
	}
	if len(data) > maxFontBytes {
		return nil, fmt.Errorf("font exceeds %d byte limit", maxFontBytes)
	}
	loaders, err := ot.NewLoaders(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	collection, err := sfnt.ParseCollection(data)
	if err != nil {
		return nil, err
	}
	if f.index >= len(loaders) || f.index >= collection.NumFonts() {
		return nil, fmt.Errorf("face index %d out of range", f.index)
	}
	if raw, err := loaders[f.index].RawTable(ot.MustNewTag("fvar")); err == nil && len(raw) > 0 {
		return nil, nil
	}
	return collection.Font(f.index)
}

// glyphIndex returns the glyph of r in a face that is rasterReady.
func (f *Face) glyphIndex(buf *sfnt.Buffer, r rune) (font.GID, bool) {
	if f.Shape != nil {
		id, ok := f.Shape.NominalGlyph(r)
		return id, ok && id != 0
	}
	id, err := f.Raster.GlyphIndex(buf, r)
	return font.GID(id), err == nil && id != 0
}

// lineMetrics returns the advance of 'M', the ascent and the line height at a
// size in pixels; ok is false when the font lacks them.
func (f *Face) lineMetrics(buf *sfnt.Buffer, size float64) (advance, ascent, height float64, ok bool) {
	id, found := f.glyphIndex(buf, 'M')
	if !found {
		return 0, 0, 0, false
	}
	if f.Shape != nil {
		ext, ok := f.Shape.FontHExtents()
		unit := size / float64(f.Shape.Upem())
		return float64(f.Shape.HorizontalAdvance(id)) * unit, float64(ext.Ascender+ext.LineGap/2) * unit, float64(ext.Ascender-ext.Descender+ext.LineGap) * unit, ok
	}
	ppem := fixed.Int26_6(math.Round(size * 64))
	a, err := f.Raster.GlyphAdvance(buf, sfnt.GlyphIndex(id), ppem, 0)
	if err != nil {
		return 0, 0, 0, false
	}
	m, err := f.Raster.Metrics(buf, ppem, 0)
	if err != nil {
		return 0, 0, 0, false
	}
	gap := m.Height - m.Ascent - m.Descent
	return float64(a) / 64, float64(m.Ascent+gap/2) / 64, float64(m.Height) / 64, true
}
