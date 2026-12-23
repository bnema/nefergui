package ui

import (
	"math"

	"bnema.dev/nefergui/internal/layout"
	"bnema.dev/nefergui/internal/text"
)

// Cell types of a Cells grid.
type (
	Cell            = layout.Cell
	CellAttrs       = layout.CellAttrs
	CellCursor      = layout.CellCursor
	CellCursorShape = layout.CellCursorShape
	CellGrid        = layout.CellGrid
)

// CellArea describes the room a Cells node has. Width and Height are the size
// of one cell in logical pixels. X and Y are the grid's top left corner in
// logical surface coordinates, and Cols and Rows count the whole cells that
// fit, both from the last committed layout; they are 0 before the first one.
// When the layout of a frame gives another area than Cells returned in it,
// another frame follows without input, so the view sees the new one.
type CellArea struct {
	Width, Height float64
	X, Y          float64
	Cols, Rows    int
}

// At returns the cell under a point in logical surface coordinates, clamped to
// the cells that fit.
func (a CellArea) At(x, y float64) (col, row int) {
	if a.Width <= 0 || a.Height <= 0 {
		return 0, 0
	}
	col = int(math.Floor((x - a.X) / a.Width))
	row = int(math.Floor((y - a.Y) / a.Height))
	return max(0, min(col, a.Cols-1)), max(0, min(row, a.Rows-1))
}

// Cells shows a grid of characters, such as a terminal screen. The font comes
// from font-family and font-size; weight, slant and colors come from each cell.
// Characters are drawn one per cell, without ligatures or shaping, and cells
// have whole physical-pixel dimensions, so their logical size depends on the
// scale.
//
// The node has no size of its own: give it one in CSS, for example with
// flex-grow. The grid is clipped to the content box. It is borrowed until the
// next view call: change it only together with Invalidate.
func (n Node) Cells(grid *CellGrid, options ...ContainerOption) CellArea {
	child := n.child("cells", "", options)
	if !child.valid() || child.element.computed == nil {
		return CellArea{}
	}
	e, r := child.element, n.frame.owner
	e.grid = grid
	if r == nil || r.textEngine == nil {
		return CellArea{}
	}
	r.mu.Lock()
	scale := r.scale
	r.mu.Unlock()
	m := r.textEngine.CellFont(e.computed.Style.FontFamily).Metrics(cellFontSize(e) * scale)
	area := cellArea(m, scale, r.viewIndex.find(n.frame.layout.Tree, idKey(e.identity)))
	n.frame.cells = append(n.frame.cells, cellRef{element: e, metrics: m, scale: scale, area: area})
	return area
}

// cellRef records the area a Cells call returned, so the post-layout pass can
// request a follow-up frame when the new layout gives another one.
type cellRef struct {
	element *element
	metrics text.CellMetrics
	scale   float64
	area    CellArea
}

// cellArea is the area of a grid laid out as box, nil when it has no layout.
func cellArea(m text.CellMetrics, scale float64, box *layout.Result) CellArea {
	area := CellArea{Width: float64(m.Width) / scale, Height: float64(m.Height) / scale}
	if box != nil {
		x, y, w, h := layout.Physical(box.Content, scale)
		area.Cols, area.Rows = w/m.Width, h/m.Height
		area.X, area.Y = float64(x)/scale, float64(y)/scale
	}
	return area
}

// cellsStale reports whether the committed layout gives any Cells call of this
// frame another area than it returned.
func (r *runtime) cellsStale(refs []cellRef) bool {
	for _, c := range refs {
		box := r.outputIndex.find(r.output.Tree, idKey(c.element.identity))
		if cellArea(c.metrics, c.scale, box) != c.area {
			return true
		}
	}
	return false
}

func cellFontSize(e *element) float64 {
	if size := e.computed.Style.FontSize.Value; size > 0 {
		return size
	}
	return 16
}

// cellCommands paints the grid of e in its content box.
func (r *runtime) cellCommands(dst []layout.Command, e *element, n *layout.Result) []layout.Command {
	if e.grid == nil || r.textEngine == nil {
		return dst
	}
	s := e.computed.Style
	return append(dst, layout.Command{
		Op: "cells", ID: n.ID, Rect: n.Content, Opacity: math.Min(1, math.Max(0, s.Opacity)),
		Cells: &layout.CellPaint{Grid: e.grid, Font: r.textEngine.CellFont(s.FontFamily), Size: cellFontSize(e)},
	})
}
