package text

import (
	"bytes"
	"fmt"
	"io"
	"math"

	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/font/opentype/tables"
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
func (f *Face) openRaster() (raster *sfnt.Font, err error) {
	reader, err := f.catalog.source.Open(f.path)
	if err != nil {
		return nil, err
	}
	defer f.closeFont(reader)
	data, mapped := mapFont(reader)
	if mapped {
		defer func() {
			if raster != nil {
				return // it draws from the mapping
			}
			if unmapErr := unmapFont(data); unmapErr != nil {
				f.catalog.Diagnostics = append(f.catalog.Diagnostics, fmt.Errorf("font %s unmap: %w", f.path, unmapErr))
			}
		}()
	} else {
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
	f.extents, f.hasExtents = lineExtents(loaders[f.index])
	return collection.Font(f.index)
}

// closeFont closes a font reader, keeping the error as a diagnostic: what was
// read or mapped from it stays usable.
func (f *Face) closeFont(reader io.Closer) {
	if err := reader.Close(); err != nil {
		f.catalog.Diagnostics = append(f.catalog.Diagnostics, fmt.Errorf("font %s close: %w", f.path, err))
	}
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

// lineExtents reads the horizontal line metrics of a static font as the
// shaping path (font.Face.FontHExtents) does: the typographic ones of OS/2 when
// the font sets USE_TYPO_METRICS, those of hhea otherwise.
func lineExtents(loader *ot.Loader) (font.FontExtents, bool) {
	var ascender, descender, gap int16
	var os2 tables.Os2
	raw, err := loader.RawTable(ot.MustNewTag("OS/2"))
	if err == nil {
		os2, _, err = tables.ParseOs2(raw)
	}
	const useTypoMetrics = 1 << 7
	if err == nil && os2.FsSelection&useTypoMetrics != 0 && os2.USWeightClass|os2.USWidthClass|os2.USFirstCharIndex|os2.USLastCharIndex != 0 {
		ascender, descender, gap = os2.STypoAscender, os2.STypoDescender, os2.STypoLineGap
	} else {
		raw, err := loader.RawTable(ot.MustNewTag("hhea"))
		if err != nil {
			return font.FontExtents{}, false
		}
		hhea, _, err := tables.ParseHhea(raw)
		if err != nil {
			return font.FontExtents{}, false
		}
		ascender, descender, gap = hhea.Ascender, hhea.Descender, hhea.LineGap
	}
	return font.FontExtents{
		Ascender:  float32(math.Abs(float64(ascender))),
		Descender: float32(-math.Abs(float64(descender))),
		LineGap:   float32(gap),
	}, true
}

// lineMetrics returns the advance of 'M', the ascent and the line height at a
// size in pixels; ok is false when the font lacks them.
func (f *Face) lineMetrics(buf *sfnt.Buffer, size float64) (advance, ascent, height float64, ok bool) {
	id, found := f.glyphIndex(buf, 'M')
	if !found {
		return 0, 0, 0, false
	}
	var units, upem float64
	var ext font.FontExtents
	if f.Shape != nil {
		ext, ok = f.Shape.FontHExtents()
		units, upem = float64(f.Shape.HorizontalAdvance(id)), float64(f.Shape.Upem())
	} else {
		em := f.Raster.UnitsPerEm()
		// At a ppem of upem/64 pixels the 26.6 advance is in font units.
		a, err := f.Raster.GlyphAdvance(buf, sfnt.GlyphIndex(id), fixed.Int26_6(em), 0)
		if err != nil {
			return 0, 0, 0, false
		}
		ext, ok = f.extents, f.hasExtents
		units, upem = float64(a), float64(em)
	}
	unit := size / upem
	return units * unit, float64(ext.Ascender+ext.LineGap/2) * unit, float64(ext.Ascender-ext.Descender+ext.LineGap) * unit, ok
}
