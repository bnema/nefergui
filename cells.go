package nefergui

import (
	"bnema.dev/nefergui/internal/layout"
	"bnema.dev/nefergui/internal/ui"
)

// CellGrid is a grid of characters drawn by Node.Cells, such as a terminal
// screen: Cols by Rows cells in row-major order and an optional cursor. Grids
// share a bounded glyph cache, so a screen with thousands of distinct characters
// can leave some of them undrawn, in other grids too.
type CellGrid = ui.CellGrid

// Cell is one character of a CellGrid with its attributes and colors. A wide
// character sits in its left cell, followed by a cell whose Rune is 0.
type Cell = ui.Cell

// CellArea is the cell size and the number of cells that fit, returned by
// Node.Cells. At maps a pointer position to a cell.
type CellArea = ui.CellArea

// CellAttrs are the text attributes of a Cell.
type CellAttrs = ui.CellAttrs

// Cell attributes.
const (
	CellBold          = layout.CellBold
	CellItalic        = layout.CellItalic
	CellUnderline     = layout.CellUnderline
	CellStrikethrough = layout.CellStrikethrough
)

// CellCursor is a cursor painted over the cells of a CellGrid.
type CellCursor = ui.CellCursor

// CellCursorShape is the shape of a CellCursor. For a block cursor, swap the
// colors of its cell instead.
type CellCursorShape = ui.CellCursorShape

// Cell cursor shapes.
const (
	CellCursorNone      = layout.CellCursorNone
	CellCursorBar       = layout.CellCursorBar
	CellCursorUnderline = layout.CellCursorUnderline
	CellCursorOutline   = layout.CellCursorOutline
)
