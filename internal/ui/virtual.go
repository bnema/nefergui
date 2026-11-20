package ui

import (
	"fmt"
	"math"
)

// virtualRange returns the half-open range of rows to build for a viewport
// at offset, with two rows of slack on each side. The offset is clamped to
// the scrollable extent.
func virtualRange(count int, rowHeight, viewport, offset float64) (first, last int) {
	if count <= 0 {
		return 0, 0
	}
	viewport = math.Max(0, viewport)
	offset = math.Max(0, math.Min(offset, math.Max(0, float64(count)*rowHeight-viewport)))
	first = max(0, int(math.Floor(offset/rowHeight))-2)
	last = min(count, int(math.Ceil((offset+viewport)/rowHeight))+2)
	return first, max(first, last)
}

// virtualCap is the largest content height a virtual body lays out. The
// layout clamps coordinates to 1<<24; half of it leaves headroom.
const virtualCap = 1 << 23

// virtualExtent returns the virtual total T = count·rowHeight and the laid
// out content height H = min(T, virtualCap).
func virtualExtent(count int, rowHeight float64) (total, height float64) {
	total = float64(max(0, count)) * rowHeight
	return total, math.Min(total, virtualCap)
}

// virtualOffset maps a layout scroll s to the virtual offset o. When the
// content is capped, the scroll range [0, H−V] maps proportionally onto
// [0, T−V].
func virtualOffset(count int, rowHeight, viewport, s float64) float64 {
	total, height := virtualExtent(count, rowHeight)
	viewport = math.Max(0, viewport)
	s = math.Max(0, math.Min(s, math.Max(0, height-viewport)))
	if total <= height {
		return s
	}
	if height <= viewport {
		return 0
	}
	return s * (total - viewport) / (height - viewport)
}

// virtualScroll is the inverse of virtualOffset: the layout scroll that
// shows virtual offset o.
func virtualScroll(count int, rowHeight, viewport, o float64) float64 {
	total, height := virtualExtent(count, rowHeight)
	viewport = math.Max(0, viewport)
	o = math.Max(0, math.Min(o, math.Max(0, total-viewport)))
	if total <= height {
		return o
	}
	if height <= viewport {
		return 0
	}
	return o * (height - viewport) / (total - viewport)
}

// virtualWindow returns, for layout scroll s, the virtual offset, the row
// range to build, and the spacer height placing row i at layout y
// s + i·rowHeight − o. Rows whose spacer would be negative are dropped
// from the front; they lie above the viewport.
func virtualWindow(count int, rowHeight, viewport, s float64) (o float64, first, last int, spacer float64) {
	o = virtualOffset(count, rowHeight, viewport, s)
	first, last = virtualRange(count, rowHeight, viewport, o)
	_, height := virtualExtent(count, rowHeight)
	s = math.Max(0, math.Min(s, math.Max(0, height-math.Max(0, viewport))))
	spacer = s + float64(first)*rowHeight - o
	if spacer < 0 {
		first = min(last, int(math.Ceil((o-s)/rowHeight)))
		spacer = math.Max(0, s+float64(first)*rowHeight-o)
	}
	return o, first, last, spacer
}

// virtualRef records a virtual body built this frame, so the post-layout
// pass can request a follow-up frame when the laid-out viewport needs rows
// outside the built range.
type virtualRef struct {
	scroll      *element // the scrolling element whose content box is the viewport
	count       int
	rowHeight   float64
	first, last int
}

// virtualsShort reports whether any virtual body built this frame lacks rows
// its laid-out viewport shows.
func (r *runtime) virtualsShort(refs []virtualRef) bool {
	for _, v := range refs {
		id := idKey(v.scroll.identity)
		n := resultByID(r.output.Tree, id)
		if n == nil {
			continue
		}
		_, first, last, _ := virtualWindow(v.count, v.rowHeight, n.Content.H, r.state.scroll[id].H)
		if first < v.first || last > v.last {
			return true
		}
	}
	return false
}

// virtualBody builds the shared structure of index-addressed containers:
// scroll (the given element) → vlcontent (fixed min(count·rowHeight,
// virtualCap)) → vlspacer (see virtualWindow), and returns the content node and the row range.
// Rows are appended to content by the caller with childIndexed. VirtualList
// uses it; Table reuses it for its body.
func (n Node) virtualBody(scroll Node, count int, rowHeight float64) (content Node, first, last int) {
	f := scroll.frame
	id := idKey(scroll.element.identity)
	viewport := f.height
	if r := resultByID(f.layout.Tree, id); r != nil {
		viewport = r.Content.H
	}
	_, first, last, gap := virtualWindow(count, rowHeight, viewport, f.state.scroll[id].H)
	_, height := virtualExtent(count, rowHeight)
	content = scroll.child("vlcontent", "", nil)
	content.element.fixedH, content.element.hasFixedH = height, true
	spacer := content.child("vlspacer", "", nil)
	spacer.element.fixedH, spacer.element.hasFixedH = gap, true
	f.virtuals = append(f.virtuals, virtualRef{scroll: scroll.element, count: count, rowHeight: rowHeight, first: first, last: last})
	return content, first, last
}

// Rows is the visible row range of a VirtualList for one frame. Do not
// retain it.
type Rows struct {
	content      Node
	sel          *IndexSelection
	rowHeight    float64
	first, last  int
	changed      bool
	activated    int
	hasActivated bool
}

// First is the first built row.
func (r Rows) First() int { return r.first }

// Last is one past the last built row.
func (r Rows) Last() int { return r.last }

// Changed reports that the selection changed this frame.
func (r Rows) Changed() bool { return r.changed }

// Activated returns the row activated by Enter or a double click.
func (r Rows) Activated() (int, bool) { return r.activated, r.hasActivated }

// Row adds row i, which must be in [First, Last) and added in ascending
// order; it holds arbitrary content. A row outside the range is inert: its
// content is built but never shown.
func (r Rows) Row(i int, options ...ContainerOption) Node {
	if !r.content.valid() {
		return r.inert(i)
	}
	if i < r.first || i >= r.last {
		if debugDiagnostics {
			r.content.frame.diagnostics = append(r.content.frame.diagnostics, fmt.Sprintf("VirtualList row %d outside [%d, %d)", i, r.first, r.last))
		}
		return r.inert(i)
	}
	row := childIndexed(r.content, "vlrow", "option", i, options)
	row.element.index = i
	row.element.fixedH, row.element.hasFixedH = r.rowHeight, true
	if r.sel != nil {
		row.element.checked = r.sel.Has(i)
	}
	return row
}

// inert returns a detached row: usable, but never laid out or routed to.
func (r Rows) inert(i int) Node {
	f := r.content.frame
	if f == nil || !f.active {
		return Node{}
	}
	e := f.arena.newElement()
	e.typ, e.index = "vlrow", i
	e.identity = &identity{typ: "inert", path: "inert"}
	return Node{f, e, f.generation}
}

// VirtualList adds a focusable list box of count rows of rowHeight logical
// pixels and builds only the rows near its viewport. The caller builds rows
// with Rows.Row(i) for i in [First, Last). Rows outside the range are not
// built, so their widget state (focus, edits) is dropped. sel is clamped to
// count every build. Lists taller than 1<<23 logical pixels scroll
// proportionally, so one wheel step covers more rows. Invalid rowHeight (≤ 0, NaN, Inf) or count < 0 give an
// inert empty list.
func (n Node) VirtualList(count int, rowHeight float64, sel *IndexSelection, options ...ContainerOption) Rows {
	box := childOf(n, "virtuallist", "listbox", options)
	if !box.valid() {
		return Rows{}
	}
	if count < 0 || !(rowHeight > 0) || math.IsInf(rowHeight, 0) {
		return Rows{content: box} // every Row is inert
	}
	if sel != nil {
		sel.clamp(count)
	}
	content, first, last := n.virtualBody(box, count, rowHeight)
	return Rows{content: content, sel: sel, rowHeight: rowHeight, first: first, last: last}
}
