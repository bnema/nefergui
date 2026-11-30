package ui

import (
	"unicode/utf8"

	"bnema.dev/nefergui/internal/edit"
)

// TextPos is a byte offset in a row's text.
type TextPos struct{ Row, Offset int }

// Before reports whether p comes before q.
func (p TextPos) Before(q TextPos) bool {
	return p.Row < q.Row || (p.Row == q.Row && p.Offset < q.Offset)
}

// TextUnit is what a selection drag snaps to.
type TextUnit uint8

const (
	TextChar TextUnit = iota // a single click: characters
	TextWord                 // a double click: words
	TextRow                  // a triple click: whole rows
)

// TextSource gives TextDrag the text of a row; a row without text is "".
type TextSource interface {
	RowText(row int) string
}

// TextDrag is the state of a mouse text selection over rows: press, drag
// and release, by character, word or row. It is independent of frames; pair
// it with Rows.Press, Rows.TextAt and Rows.DragScroll. The zero value has
// no selection.
type TextDrag struct {
	// Cells makes positions characters included at both ends (block cursor,
	// vim); false makes them carets between characters (editors).
	Cells bool
	// Word returns the word span holding off; nil uses Unicode (UAX #29)
	// words, where spaces and punctuation are spans of their own.
	Word func(text string, off int) (start, end int)

	anchor, head       TextPos
	unit               TextUnit
	active, has        bool    // a drag is in progress; a selection exists
	anchorLo, anchorHi TextPos // the anchor's span, hi in the mode's form
	headLo, headHi     TextPos // the head's span, hi in the mode's form
	cacheText          string  // the text of that lookup; a changed row misses
	cacheRow           int     // the last word span looked up, to skip the segmenter
	cacheOff           int     // the offset it was looked up at
	cacheStart         int
	cacheEnd           int
	cached             bool
}

// Anchor is the fixed end. With a unit above TextChar it is the edge of the
// anchor's word or row farthest from Head.
func (d *TextDrag) Anchor() TextPos { return d.anchor }

// Head is the moving end.
func (d *TextDrag) Head() TextPos { return d.head }

// Unit is what the drag snaps to.
func (d *TextDrag) Unit() TextUnit { return d.unit }

// Active reports a drag in progress, between Press or Extend and Release.
func (d *TextDrag) Active() bool { return d.active }

// Clear drops the selection and ends any drag.
func (d *TextDrag) Clear() {
	d.active, d.has, d.cached = false, false, false
	d.anchor, d.head = TextPos{}, TextPos{}
}

// Empty reports no selection: none was made, or, with carets, both ends
// meet. With Cells a single character is a selection.
func (d *TextDrag) Empty() bool { return !d.has || (!d.Cells && d.anchor == d.head) }

// Press starts a drag at p: clicks 1 selects by character, 2 by word and 3
// by row (any higher count is 3).
func (d *TextDrag) Press(src TextSource, p TextPos, clicks int) {
	switch {
	case clicks >= 3:
		d.unit = TextRow
	case clicks == 2:
		d.unit = TextWord
	default:
		d.unit = TextChar
	}
	d.cached = false
	d.anchorLo, d.anchorHi = d.span(src, p)
	d.active, d.has = true, true
	d.Move(src, p)
}

// Extend starts a drag from an anchor the app keeps (Shift+press) to p, in
// the current Unit.
func (d *TextDrag) Extend(src TextSource, anchor, p TextPos) {
	d.cached = false
	d.anchorLo, d.anchorHi = d.span(src, anchor)
	d.active, d.has = true, true
	d.Move(src, p)
}

// Move moves the head to p, snapped to Unit. Crossing the anchor flips the
// anchor to the far end of its word or row. It does not allocate for
// characters and rows, nor for words while p stays in the same word.
func (d *TextDrag) Move(src TextSource, p TextPos) {
	d.headLo, d.headHi = d.span(src, p)
	if d.headLo.Before(d.anchorLo) {
		d.anchor, d.head = d.anchorHi, d.headLo
	} else {
		d.anchor, d.head = d.anchorLo, d.headHi
	}
}

// Release ends the drag; the selection stays.
func (d *TextDrag) Release() { d.active = false }

// Range is the selection in order. With Cells, both ends are characters in
// the selection; otherwise end is the caret after it.
func (d *TextDrag) Range() (start, end TextPos) {
	if d.head.Before(d.anchor) {
		return d.head, d.anchor
	}
	return d.anchor, d.head
}

// span is the unit span at p: lo is its start, hi its end, as the caret after
// it, or with Cells the start of its last character.
func (d *TextDrag) span(src TextSource, p TextPos) (lo, hi TextPos) {
	text := src.RowText(p.Row)
	off := min(max(0, p.Offset), len(text))
	start, end := off, off
	switch d.unit {
	case TextWord:
		start, end = d.word(text, p.Row, off)
	case TextRow:
		start, end = 0, len(text)
	default:
		if d.Cells {
			return TextPos{p.Row, off}, TextPos{p.Row, off}
		}
	}
	lo, hi = TextPos{p.Row, start}, TextPos{p.Row, end}
	if d.Cells && end > start {
		_, n := utf8.DecodeLastRuneInString(text[:end])
		hi.Offset = end - n
	}
	return lo, hi
}

func (d *TextDrag) word(text string, row, off int) (int, int) {
	if d.cached && d.cacheRow == row && text == d.cacheText && (off == d.cacheOff || (off >= d.cacheStart && off < d.cacheEnd)) {
		return d.cacheStart, d.cacheEnd
	}
	var start, end int
	if d.Word != nil {
		start, end = d.Word(text, off)
	} else {
		st := edit.State{Value: text}
		start, end = st.WordAt(off)
	}
	// A custom Word may return anything: keep the span inside the text.
	start = min(max(0, start), len(text))
	end = min(max(start, end), len(text))
	d.cacheText, d.cacheRow, d.cacheOff, d.cacheStart, d.cacheEnd, d.cached = text, row, off, start, end, true
	return start, end
}
