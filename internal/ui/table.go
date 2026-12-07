package ui

import "math"

// TableColumn describes one Table column. Width is the column width in
// logical pixels, at least MinWidth; MinWidth ≤ 0 means 40. The last column
// fills the remaining width. Sortable headers report sorting (see Table).
type TableColumn struct {
	Title           string
	Width, MinWidth float64
	Sortable        bool
}

// TableSort is the sorted column of a Table; Column −1 means unsorted.
type TableSort struct {
	Column     int
	Descending bool
}

// columnWidth returns the laid-out width of c.
func columnWidth(c TableColumn) float64 {
	low := c.MinWidth
	if !(low > 0) || math.IsInf(low, 0) {
		low = 40
	}
	if !(c.Width >= low) || math.IsInf(c.Width, 0) {
		return low
	}
	return c.Width
}

// Table is the frame-scoped result of Node.Table. Do not retain it.
type Table struct {
	rows        Rows
	columns     []TableColumn
	sortChanged bool
	resized     bool
}

// First is the first built row.
func (t Table) First() int { return t.rows.first }

// Last is one past the last built row.
func (t Table) Last() int { return t.rows.last }

// Changed reports that the selection changed this frame.
func (t Table) Changed() bool { return t.rows.changed }

// Activated returns the row activated by Enter or a double click.
func (t Table) Activated() (int, bool) { return t.rows.activated, t.rows.hasActivated }

// SortChanged reports that a header changed the sort this frame; the
// application re-sorts its data. The IndexSelection keeps its indexes: it is
// not remapped to follow the rows, so clear or remap it when that matters.
func (t Table) SortChanged() bool { return t.sortChanged }

// Resized reports that a column width changed this frame.
func (t Table) Resized() bool { return t.resized }

// TableRow is one built row of a Table. Do not retain it.
type TableRow struct {
	row     Node
	columns []TableColumn
}

// Row adds row i, which must be in [First, Last) and added in ascending
// order. A row outside the range is inert.
func (t Table) Row(i int, options ...ContainerOption) TableRow {
	return TableRow{row: t.rows.Row(i, options...), columns: t.columns}
}

// Cell adds the next cell of the row, sized to its column; the last column's
// cell fills the row. Cells past the last column are inert.
func (r TableRow) Cell(options ...ContainerOption) Node {
	if !r.row.valid() {
		return Node{}
	}
	k := len(r.row.element.children)
	if k >= len(r.columns) || r.row.inert() {
		return detached(r.row.frame, "cell")
	}
	if k == len(r.columns)-1 {
		return childPreset(r.row, "cell", "gridcell", "", false, "last", options)
	}
	cell := childPreset(r.row, "cell", "gridcell", "", false, "", options)
	cell.element.fixedW, cell.element.hasFixedW = columnWidth(r.columns[k]), true
	return cell
}

// Table adds a grid of count rows of rowHeight logical pixels under a header
// of columns, building only the rows near its viewport like VirtualList, with
// the same selection gestures and keys on its body. sort is the app's sort
// state, read by the headers. columns is app-owned state like sort: resizing
// writes Width in place, so keep the same slice across frames and do not
// change it before the frame's rows are built. Invalid rowHeight or
// count < 0 give an empty body.
func (n Node) Table(columns []TableColumn, sort *TableSort, count int, rowHeight float64, sel *IndexSelection, options ...ContainerOption) Table {
	box := childOf(n, "table", "grid", options)
	if !box.valid() {
		return Table{}
	}
	head := box.child("tablehead", "row", nil)
	t := Table{columns: columns}
	for i, c := range columns {
		class := ""
		if i == len(columns)-1 {
			class = "last"
		}
		h := childPreset[ContainerOption](head, "columnheader", "columnheader", "", false, class, nil)
		sortable := c.Sortable && sort != nil
		h.element.focusable = sortable
		if sortable {
			h.element.classes = append(h.element.classes, "sortable")
		}
		if sortable {
			for _, in := range h.element.events {
				if in.Kind != "activate" {
					continue
				}
				if sort.Column == i {
					sort.Descending = !sort.Descending
				} else {
					sort.Column, sort.Descending = i, false
				}
				t.sortChanged = true
			}
		}
		h.Text(c.Title)
		h.child("sortindicator", "", nil)
		resizer := h.child("colresizer", "", nil)
		if class != "" {
			// The last column fills the table: its resizer is hidden and inert.
			resizer.element.disabled = true
		} else {
			if resizeColumn(resizer, &columns[i]) {
				t.resized = true
			}
			h.element.fixedW, h.element.hasFixedW = columnWidth(columns[i]), true
		}
	}
	if sort != nil {
		// Set after every header ran, so an activation updates them all.
		for k, h := range head.element.children {
			for _, c := range h.children {
				if c.typ == "sortindicator" && sort.Column == k {
					c.sortDir = 1 + boolDir(sort.Descending)
				}
			}
		}
	}
	body := box.child("tablebody", "rowgroup", nil)
	body.element.noKeyScroll = box.element.noKeyScroll // the body is the scroller
	if count < 0 || !(rowHeight > 0) || math.IsInf(rowHeight, 0) {
		t.rows = Rows{content: body, rowType: "tablerow"}
		return t
	}
	t.rows = body.indexRows(count, rowHeight, sel)
	t.rows.rowType, t.rows.rowRole = "tablerow", "row"
	return t
}

func boolDir(descending bool) uint8 {
	if descending {
		return 1
	}
	return 0
}

// resizeColumn applies the drags of a column resizer to c and reports whether
// its width changed. The first drag after a press uses the supplied width.
func resizeColumn(resizer Node, c *TableColumn) bool {
	if !resizer.valid() || resizer.inert() {
		return false
	}
	w := resizer.frame.widget(resizer.element)
	st := &resizer.frame.state
	if st.sampleResizeBaseline && st.capture.same(resizer.element.identity) {
		w.colStart, w.colSeq = columnWidth(*c), st.pressSeq
		w.colAtZoomAnchor = true
	}
	original := c.Width
	low := columnWidth(TableColumn{MinWidth: c.MinWidth})
	for _, in := range resizer.element.events {
		if in.Kind == "drag" {
			if in.Seq != w.colSeq {
				w.colStart, w.colSeq = columnWidth(*c), in.Seq
				w.colAtZoomAnchor = false
			}
			v := w.colStart + in.X - st.pressX
			if st.pressRebased {
				delta := pointerDelta(in.X, st.pressX)
				if delta == 0 && w.colAtZoomAnchor {
					continue
				}
				v = w.colStart + delta
			}
			w.colAtZoomAnchor = false
			if v > low {
				c.Width = v
			} else {
				c.Width = low
			}
		}
	}
	return c.Width != original && !(math.IsNaN(c.Width) && math.IsNaN(original))
}
