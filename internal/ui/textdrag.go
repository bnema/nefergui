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
	TextLine                 // a triple click: whole rows
)

// TextSource gives TextDrag the text of a row; ok is false for a row
// without text, which word and line steps treat as an empty line.
type TextSource interface {
	RowText(row int) (text string, ok bool)
}

// TextDrag is the state of a mouse text selection over rows: press, drag
// and release, by character, word or row. It is plain data, independent of
// frames; pair it with Rows.Press, Rows.TextAt and Rows.DragScroll.
type TextDrag struct {
	// Anchor is the fixed end and Head the moving end. With Unit above
	// TextChar, Anchor is the edge of the anchor's word or row that is
	// farthest from Head.
	Anchor, Head TextPos
	Unit         TextUnit
	Active       bool // a drag is in progress
	// Cells makes positions characters included at both ends (block cursor,
	// vim); false makes them carets between characters (editors).
	Cells bool
	// Word returns the word span holding off; nil uses Unicode (UAX #29)
	// words, where spaces and punctuation are spans of their own.
	Word func(text string, off int) (start, end int)

	anchorLo, anchorHi TextPos // the anchor's span, hi in the mode's form
	headLo, headHi     TextPos // the head's span, hi in the mode's form
	cacheRow           int     // the last word span looked up, to skip the segmenter
	cacheStart         int
	cacheEnd           int
	cached             bool
}

// Press starts a drag at p: clicks 1 selects by character, 2 by word and 3
// by row (any higher count is 3).
func (d *TextDrag) Press(src TextSource, p TextPos, clicks int) {
	switch {
	case clicks >= 3:
		d.Unit = TextLine
	case clicks == 2:
		d.Unit = TextWord
	default:
		d.Unit = TextChar
	}
	d.cached = false
	d.anchorLo, d.anchorHi = d.span(src, p)
	d.Active = true
	d.Move(src, p)
}

// Extend starts a drag from an anchor the app keeps (Shift+press) to p, in
// the current Unit.
func (d *TextDrag) Extend(src TextSource, anchor, p TextPos) {
	d.cached = false
	d.anchorLo, d.anchorHi = d.span(src, anchor)
	d.Active = true
	d.Move(src, p)
}

// Move moves the head to p, snapped to Unit. Crossing the anchor flips the
// anchor to the far end of its word or row. It does not allocate for
// characters and rows, nor for words while p stays in the same word.
func (d *TextDrag) Move(src TextSource, p TextPos) {
	d.headLo, d.headHi = d.span(src, p)
	if d.headLo.Before(d.anchorLo) {
		d.Anchor, d.Head = d.anchorHi, d.headLo
	} else {
		d.Anchor, d.Head = d.anchorLo, d.headHi
	}
}

// Release ends the drag; the selection stays.
func (d *TextDrag) Release() { d.Active = false }

// Range is the selection in order. With Cells, both ends are characters in
// the selection; otherwise end is the caret after it.
func (d TextDrag) Range() (start, end TextPos) {
	if d.Head.Before(d.Anchor) {
		return d.Head, d.Anchor
	}
	return d.Anchor, d.Head
}

// span is the unit span at p: lo is its start, hi its end, as the caret after
// it, or with Cells the start of its last character.
func (d *TextDrag) span(src TextSource, p TextPos) (lo, hi TextPos) {
	text, _ := src.RowText(p.Row)
	off := min(max(0, p.Offset), len(text))
	start, end := off, off
	switch d.Unit {
	case TextWord:
		start, end = d.word(text, p.Row, off)
	case TextLine:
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
	if d.cached && d.cacheRow == row && off >= d.cacheStart && off < d.cacheEnd {
		return d.cacheStart, d.cacheEnd
	}
	var start, end int
	if d.Word != nil {
		start, end = d.Word(text, off)
	} else {
		st := edit.State{Value: text}
		start, end = st.WordAt(off)
	}
	d.cacheRow, d.cacheStart, d.cacheEnd, d.cached = row, start, end, true
	return start, end
}
