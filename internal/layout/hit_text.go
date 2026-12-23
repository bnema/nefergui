package layout

import (
	"math"
	"unicode"
	"unicode/utf8"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/text"
	"github.com/go-text/typesetting/di"
)

// LineOrigin is the x of a laid-out line's start in the Result's box space:
// the content box, the text-align offset and the horizontal scroll. Paint and
// hit testing share it, so they agree on where glyphs are.
func LineOrigin(r *Result, align css.Keyword, line *text.Line) float64 {
	return r.Content.X + AlignOffset(align, line.Direction, r.Content.W, line.Width) - r.ScrollX
}

// HitText maps a point, in the same space as r's boxes, to byte offsets of
// s, the text r was laid out from. It picks the line whose band holds y,
// clamping above the first and below the last. cell is the character under
// x (rounding down) and caret the nearest character boundary. Left or right
// of the line, both are the line's edge on that side (its logical start or
// end, by direction) and inside is false. A glyph cluster covering several
// base characters (a ligature) splits its advance evenly among them;
// combining marks, ZWJ, the character after a ZWJ and variation selectors
// stay with the preceding base. In right-to-left runs boundaries are mirrored.
// It does not allocate.
func HitText(r *Result, s string, align css.Keyword, x, y float64) (cell, caret int, inside bool) {
	if r == nil || len(r.Lines) == 0 {
		return 0, 0, false
	}
	top := r.Content.Y - r.ScrollY
	li := len(r.Lines) - 1
	for i := range r.Lines {
		top += r.Lines[i].Height
		if y < top {
			li = i
			break
		}
	}
	line := &r.Lines[li]
	start, end := lineRunes(line)
	if start > end {
		return 0, 0, false // a line with no runs
	}
	origin := LineOrigin(r, align, line)
	rtl := line.Direction == di.DirectionRTL
	cur := runeCursor{s: s}
	edge := func(right bool) (int, int, bool) {
		k := start
		if right != rtl {
			k = end
		}
		b := cur.byteAt(k)
		// A wrapped line's runs may end after its line break: the edge is
		// before it.
		if k == end && end > start && b > 0 && s[b-1] == '\n' {
			b--
			if b > 0 && s[b-1] == '\r' {
				b--
			}
		}
		return b, b, false
	}
	if x < origin {
		return edge(false)
	}
	if x >= origin+line.Width {
		return edge(true)
	}
	for ri := range line.Runs {
		run := &line.Runs[ri]
		runRTL := run.Direction == di.DirectionRTL
		gs := run.Glyphs
		for i := 0; i < len(gs); {
			c := gs[i].Cluster
			j, low, high, next := clusterAt(run, i)
			i = j
			low, high = low+origin, high+origin
			if x >= high {
				continue
			}
			bases := cur.countBases(c, next)
			part := (high - low) / float64(bases)
			pos := 0.0 // a zero-width cluster: its start
			if part > 0 {
				pos = math.Max(0, x-low) / part
			}
			under := min(bases-1, int(pos))
			near := min(bases, int(math.Floor(pos+0.5)))
			if runRTL {
				under, near = bases-1-under, bases-near
			}
			cellRune := cur.nthBase(c, next, under)
			caretRune := next
			if near < bases {
				caretRune = cur.nthBase(c, next, near)
			}
			return cur.byteAt(cellRune), cur.byteAt(caretRune), true
		}
	}
	return edge(true) // x in a gap after the last glyph
}

// clusterAt describes the glyph cluster of run starting at glyph i: the
// index past it, its x extent from the line origin, and the rune after it.
// The cluster's runes end at the next cluster in logical order: the following
// group in LTR, the preceding one in RTL.
func clusterAt(run *text.Run, i int) (j int, low, high float64, next int) {
	gs := run.Glyphs
	low, high = math.Inf(1), math.Inf(-1)
	for j = i; j < len(gs) && gs[j].Cluster == gs[i].Cluster; j++ {
		low = math.Min(low, gs[j].X)
		high = math.Max(high, gs[j].X+gs[j].Advance)
	}
	next = run.End
	if rtl := run.Direction == di.DirectionRTL; rtl && i > 0 {
		next = gs[i-1].Cluster
	} else if !rtl && j < len(gs) {
		next = gs[j].Cluster
	}
	return j, low, high, next
}

// CharSpan is the x extent, in the same space as r's boxes, of the character
// at byte offset of s, the text r was laid out from. At or past the end of
// the text both are the x of the caret after its last character. It is the
// counterpart of HitText and does not allocate.
func CharSpan(r *Result, s string, align css.Keyword, offset int) (left, right float64) {
	if r == nil {
		return 0, 0
	}
	if len(r.Lines) == 0 { // empty text: only the caret
		x := r.Content.X - r.ScrollX
		return x, x
	}
	offset = max(0, min(offset, len(s)))
	for offset > 0 && offset < len(s) && !utf8.RuneStart(s[offset]) {
		offset--
	}
	k := utf8.RuneCountInString(s[:offset])
	li := 0
	for ; li < len(r.Lines)-1; li++ {
		if _, end := lineRunes(&r.Lines[li]); k < end {
			break
		}
	}
	line := &r.Lines[li]
	origin := LineOrigin(r, align, line)
	cur := runeCursor{s: s}
	for ri := range line.Runs {
		run := &line.Runs[ri]
		for i := 0; i < len(run.Glyphs); {
			c := run.Glyphs[i].Cluster
			j, low, high, next := clusterAt(run, i)
			i = j
			if k < c || k >= next {
				continue
			}
			bases := cur.countBases(c, next)
			under := 0
			for under+1 < bases && cur.nthBase(c, next, under+1) <= k {
				under++
			}
			if run.Direction == di.DirectionRTL {
				under = bases - 1 - under
			}
			part := (high - low) / float64(bases)
			left = origin + low + float64(under)*part
			return left, left + part
		}
	}
	end := origin + line.Width
	if line.Direction == di.DirectionRTL {
		end = origin
	}
	return end, end
}

// lineRunes is the rune range [start, end] covered by line's runs.
func lineRunes(line *text.Line) (start, end int) {
	start, end = math.MaxInt, -1
	for _, run := range line.Runs {
		start, end = min(start, run.Start), max(end, run.End)
	}
	return start, end
}

// runeCursor maps rune indices of s to byte offsets, moving from its last
// position so nearby lookups are cheap.
type runeCursor struct {
	s          string
	rune, byte int
}

func (c *runeCursor) byteAt(k int) int {
	for c.rune < k && c.byte < len(c.s) {
		_, n := utf8.DecodeRuneInString(c.s[c.byte:])
		c.byte += n
		c.rune++
	}
	for c.rune > k && c.byte > 0 {
		_, n := utf8.DecodeLastRuneInString(c.s[:c.byte])
		c.byte -= n
		c.rune--
	}
	return c.byte
}

// attached reports a rune that joins the preceding base: a combining mark
// (Mn, Mc, Me), ZWJ, a variation selector, an emoji skin tone modifier, or
// the rune after a ZWJ. With walk's regional indicator pairing it
// approximates grapheme clusters without allocating; the text segmenter
// needs a rune slice, so it is not used here.
func attached(r, prev rune) bool {
	return unicode.In(r, unicode.Mn, unicode.Mc, unicode.Me) || r == 0x200D || prev == 0x200D ||
		(r >= 0xFE00 && r <= 0xFE0F) || (r >= 0xE0100 && r <= 0xE01EF) || (r >= 0x1F3FB && r <= 0x1F3FF)
}

func regionalIndicator(r rune) bool { return r >= 0x1F1E6 && r <= 0x1F1FF }

// countBases counts the base runes in [from, to), at least 1.
func (c *runeCursor) countBases(from, to int) int {
	n := 0
	c.walk(from, to, func(int) bool { n++; return false })
	return max(1, n)
}

// nthBase is the rune index of the k-th base rune in [from, to), or from.
func (c *runeCursor) nthBase(from, to, k int) int {
	at := from
	c.walk(from, to, func(i int) bool {
		if k == 0 {
			at = i
			return true
		}
		k--
		return false
	})
	return at
}

// walk calls f with the index of each base rune in [from, to) until it
// returns true.
func (c *runeCursor) walk(from, to int, f func(int) bool) {
	b := c.byteAt(from)
	prev := rune(-1)
	if b > 0 {
		prev, _ = utf8.DecodeLastRuneInString(c.s[:b])
	}
	ri := 0 // regional indicators in a row: every second joins the first (a flag)
	for i := from; i < to && b < len(c.s); i++ {
		r, n := utf8.DecodeRuneInString(c.s[b:])
		b += n
		if regionalIndicator(r) {
			ri++
		} else {
			ri = 0
		}
		if i == from || !attached(r, prev) && (ri <= 0 || ri%2 != 0) {
			if f(i) {
				return
			}
		}
		prev = r
	}
}
