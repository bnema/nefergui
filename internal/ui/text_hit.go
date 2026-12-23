package ui

import (
	"math"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/layout"
)

// TextHit locates the pointer in texts marked with TextOffset.
type TextHit struct {
	Row    int  // VirtualList row index; -1 outside virtual list rows
	Cell   int  // byte offset in the logical line of the character under the point (floor)
	Caret  int  // byte offset in the logical line of the nearest boundary (round)
	Inside bool // the point was over a marked glyph box; false when clamped
}

// TextAt maps a point, in logical surface coordinates like
// PressEvent.Pointer, to the texts marked with TextOffset under n. It reads
// the last presented layout and the previous frame's texts and offsets, so
// it does not depend on how the current frame splits its texts. The visual
// line is the one across those texts whose band holds y, clamped above the
// first and below the last. Over a text, the hit is in that text; in a gap
// between texts it snaps to the nearer edge; left of all texts it is the
// start of the leftmost marked text; right of all, the end of the
// rightmost. It reports false when n has no marked text laid out.
func (n Node) TextAt(x, y float64) (TextHit, bool) {
	if !n.valid() || n.element.prev == nil {
		return TextHit{}, false
	}
	q := n.frame.textQuery()
	return q.hit(n.element.prev, x, y)
}

// TextAt is Node.TextAt over the list's rows: y is clamped to the list's
// last presented viewport and to the rows built in the previous frame, and
// the row whose band holds y is searched. A row without marked text gives
// {Row: i}. It reports false for a list that had no rows built.
func (r Rows) TextAt(x, y float64) (TextHit, bool) {
	if !r.box.valid() || r.box.element.prev == nil {
		return TextHit{}, false
	}
	q := r.box.frame.textQuery()
	box := q.result(r.box.element.prev)
	if box == nil {
		return TextHit{}, false
	}
	y = math.Max(box.Content.Y, math.Min(y, box.Content.Y+box.Content.H-0.5))
	// Over a block the hit clamps to a row, but is never inside it.
	overBlock := r.box.element.prev.bstate != nil && q.overBlock(r.box.element.prev, y)
	var row *element
	var band *layout.Result
	best := math.Inf(1)
	q.rows(r.box.element.prev, func(e *element, n *layout.Result) {
		d := 0.0
		if y < n.Border.Y {
			d = n.Border.Y - y
		} else if bottom := n.Border.Y + n.Border.H; y >= bottom {
			d = y - bottom + 0.5
		}
		if d < best {
			best, row, band = d, e, n
		}
	})
	if row == nil {
		return TextHit{}, false
	}
	y = math.Max(band.Border.Y, math.Min(y, band.Border.Y+band.Border.H-0.5))
	if h, ok := q.hit(row, x, y); ok {
		h.Inside = h.Inside && !overBlock
		return h, true
	}
	return TextHit{Row: row.index}, true
}

// textQuery resolves elements of the previous frame against the last
// presented layout through an index kept across frames.
type textQuery struct {
	index *resultIndex
	tree  *layout.Result
}

func (f *Frame) textQuery() textQuery {
	q := textQuery{tree: f.layout.Tree}
	if f.owner != nil {
		q.index = &f.owner.viewIndex
	}
	return q
}

func (q textQuery) result(e *element) *layout.Result {
	if q.index != nil {
		return q.index.find(q.tree, idKey(e.identity))
	}
	return resultByID(q.tree, idKey(e.identity))
}

// overBlock reports whether y is in a block of the list e.
func (q textQuery) overBlock(e *element, y float64) bool {
	for _, content := range e.children {
		for _, c := range content.children {
			if c.typ != "vlblock" {
				continue
			}
			if n := q.result(c); n != nil && y >= n.Border.Y && y < n.Border.Y+n.Border.H {
				return true
			}
		}
	}
	return false
}

// rows calls f with each laid-out row of the index container e.
func (q textQuery) rows(e *element, f func(*element, *layout.Result)) {
	for _, c := range e.children {
		if c.typ == "vlblock" {
			continue // a list inside a block has its own rows
		}
		if c.typ == "vlrow" {
			if n := q.result(c); n != nil {
				f(c, n)
			}
			continue
		}
		q.rows(c, f)
	}
}

// pieces calls f with each laid-out marked text under e.
func (q textQuery) pieces(e *element, f func(*element, *layout.Result)) {
	if e.hasTextBase && e.typ == "text" {
		if n := q.result(e); n != nil && len(n.Lines) > 0 {
			f(e, n)
		}
		return
	}
	for _, c := range e.children {
		q.pieces(c, f)
	}
}

// lineBand is the vertical band of the visual line of n that y falls in,
// clamped to its first or last line.
func lineBand(n *layout.Result, y float64) (top, bottom float64) {
	top = n.Content.Y - n.ScrollY
	for i := range n.Lines {
		bottom = top + n.Lines[i].Height
		if y < bottom || i == len(n.Lines)-1 {
			return top, bottom
		}
		top = bottom
	}
	return top, top
}

// hit runs the TextAt search over the marked texts under scope.
func (q textQuery) hit(scope *element, x, y float64) (TextHit, bool) {
	// The line band: the one holding y, else the nearest.
	bandTop, bandBottom, best := 0.0, 0.0, math.Inf(1)
	q.pieces(scope, func(_ *element, n *layout.Result) {
		top, bottom := lineBand(n, y)
		d := 0.0
		if y < top {
			d = top - y
		} else if y >= bottom {
			d = y - bottom + 0.5
		}
		if d < best {
			best, bandTop, bandBottom = d, top, bottom
		}
	})
	if math.IsInf(best, 1) {
		return TextHit{}, false
	}
	mid := (bandTop + bandBottom) / 2
	// The piece on that line under x, else the nearest by x.
	var piece *element
	var pieceResult *layout.Result
	best = math.Inf(1)
	bestRight := 0.0 // of the best piece, before its cut
	q.pieces(scope, func(e *element, n *layout.Result) {
		top, bottom := lineBand(n, mid)
		if mid < top || mid >= bottom {
			return
		}
		left, right := pieceSpan(e, n, mid)
		hidden, end := 0.0, right
		if n.Cut { // only the part right of the pinned box shows
			if right <= n.CutX {
				hidden = 0.25 // visible text wins a tie
			}
			if x < n.CutX {
				hidden += cutPenalty // the pinned box's text wins at any distance
			}
			left, right = math.Max(left, n.CutX), math.Max(right, n.CutX)
		}
		d := 0.0
		if x < left {
			d = left - x
		} else if x >= right {
			d = x - right + 0.5
		}
		d += hidden
		// Cut pieces can tie at the edge: the one reaching furthest is nearest.
		if d < best || d == best && n.Cut && end > bestRight {
			best, bestRight, piece, pieceResult = d, end, e, n
		}
	})
	if piece == nil {
		return TextHit{}, false
	}
	under := pieceResult.Cut && x < pieceResult.CutX
	if under {
		x = pieceResult.CutX
	}
	cell, caret, inside := layout.HitText(pieceResult, piece.text, textAlign(piece), x, mid)
	inside = inside && !under
	h := TextHit{Row: -1, Cell: piece.textBase + cell, Caret: piece.textBase + caret, Inside: inside}
	for p := piece; p != nil; p = p.parent {
		if p.typ == "vlrow" {
			h.Row = p.index
			break
		}
	}
	return h, true
}

// cutPenalty exceeds any distance in layout coordinates.
const cutPenalty = 1 << 30

// pieceSpan is the x range of the visual line of text e at y.
func pieceSpan(e *element, n *layout.Result, y float64) (left, right float64) {
	top := n.Content.Y - n.ScrollY
	for i := range n.Lines {
		line := &n.Lines[i]
		top += line.Height
		if y < top || i == len(n.Lines)-1 {
			left = layout.LineOrigin(n, textAlign(e), line)
			return left, left + line.Width
		}
	}
	return 0, 0
}

func textAlign(e *element) css.Keyword {
	if e.computed != nil && e.computed.Style != nil {
		return e.computed.Style.TextAlign
	}
	return css.KeywordStart
}
