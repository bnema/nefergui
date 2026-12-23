package layout

import (
	"image/color"

	"bnema.dev/nefergui/internal/text"
)

// CellAttrs are the text attributes of a cell.
type CellAttrs uint8

const (
	CellBold CellAttrs = 1 << iota
	CellItalic
	CellUnderline
	CellStrikethrough
)

// Cell is one character of a grid. A wide character sits in its left cell and
// is followed by a cell whose Rune is 0. A Bg with zero alpha paints nothing.
type Cell struct {
	Rune   rune
	Attrs  CellAttrs
	Fg, Bg color.NRGBA
}

// CellCursorShape is the shape of a grid cursor.
type CellCursorShape uint8

const (
	CellCursorNone CellCursorShape = iota
	CellCursorBar
	CellCursorUnderline
	CellCursorOutline
)

// CellCursor is painted over the cells. A block cursor is not a shape: swap the
// colors of its cell instead, so the character stays readable.
//
// Width is how many cells an underline or outline cursor covers from Col, 2 for
// a wide character; 0 means 1, and it stops at the last column. A bar cursor
// ignores it: it stays thin at the left edge of Col.
type CellCursor struct {
	Col, Row int
	Width    int
	Shape    CellCursorShape
	Color    color.NRGBA
}

// CellGrid is a grid of Cols by Rows cells in row-major order. The frame that
// draws it borrows Cells until the next view call.
type CellGrid struct {
	Cols, Rows int
	Cells      []Cell
	Cursor     CellCursor
}

// CellPaint is the payload of a "cells" command. Size is the logical font size.
type CellPaint struct {
	Grid *CellGrid
	Font *text.CellFont
	Size float64
}
