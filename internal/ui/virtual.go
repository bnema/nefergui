package ui

import (
	"fmt"
	"math"
	"time"

	"bnema.dev/nefergui/internal/layout"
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

// virtualRowsWarn is the row count above which a debug build reports a
// virtual body whose viewport is likely unbounded.
const virtualRowsWarn = 2000

// virtualExtent returns the virtual total T = count·rowHeight and the laid
// out content height H = min(T, virtualCap).
func virtualExtent(count int, rowHeight float64) (total, height float64) {
	total = float64(max(0, count)) * rowHeight
	return total, math.Min(total, virtualCap)
}

// extent is virtualExtent with the blocks counted in the total.
func (m virtualMapping) extent() (total, height float64) {
	total, height = virtualExtent(m.count, m.row)
	if m.blocks != nil {
		total += m.blocks.sum[len(m.blocks.list)]
		height = math.Min(total, virtualCap)
	}
	return total, height
}

// zone returns the exact zone a = 3·rowHeight, plus the tallest block so that
// whatever is visible starts inside the content, and the extra slope c of the
// capped scroll mapping, or ok false when the content is not capped or has no
// scroll range, where the mapping is the identity. When the exact zone does
// not fit the scroll range, a is 0: the mapping is proportional.
func (m virtualMapping) zone(viewport float64) (a, c float64, ok bool) {
	total, height := m.extent()
	if total <= height || height <= viewport {
		return 0, 0, false
	}
	a = 3 * m.row
	if m.blocks != nil {
		a += m.blocks.max
	}
	if height-viewport-a <= 0 {
		a = 0
	}
	return a, (total - height) / (height - viewport - a), true
}

// virtualOffset maps a layout scroll s to the virtual offset o. When the
// content is capped, o = s up to a = 3·rowHeight, so the rows near the top
// sit exactly where the layout puts them, then o = s + c·(s − a), which maps
// the scroll end H − V onto T − V.
func virtualOffset(count int, rowHeight, viewport, s float64) float64 {
	return virtualMapping{count: count, row: rowHeight, viewport: viewport}.offset(s)
}

func (m virtualMapping) offset(s float64) float64 {
	_, height := m.extent()
	viewport := math.Max(0, m.viewport)
	s = math.Max(0, math.Min(s, math.Max(0, height-viewport)))
	a, c, ok := m.zone(viewport)
	if !ok || s <= a {
		return s
	}
	return s + c*(s-a)
}

// virtualScroll is the inverse of virtualOffset: the layout scroll that
// shows virtual offset o.
func virtualScroll(count int, rowHeight, viewport, o float64) float64 {
	return virtualMapping{count: count, row: rowHeight, viewport: viewport}.scroll(o)
}

func (m virtualMapping) scroll(o float64) float64 {
	total, height := m.extent()
	viewport := math.Max(0, m.viewport)
	a, c, ok := m.zone(viewport)
	if !ok {
		return math.Max(0, math.Min(o, math.Max(0, height-viewport)))
	}
	o = math.Max(0, math.Min(o, total-viewport))
	if o <= a {
		return o
	}
	return (o + c*a) / (1 + c)
}

// virtualWindow returns, for layout scroll s, the virtual offset, the row
// range to build, and the spacer height placing row i at layout y
// s + i·rowHeight − o. The exact-top mapping keeps the spacer non-negative;
// with the proportional fallback (rows too tall for the exact zone), rows
// whose spacer would be negative lie above the viewport and are dropped.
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

// virtualMapping describes the coordinate space used to build a virtual body.
type virtualMapping struct {
	count         int
	row, viewport float64
	blocks        *virtualBlocks // nil without blocks
	pixel         float64        // device pixel in layout pixels, set with blocks
}

func (m virtualMapping) capped() bool {
	_, _, ok := m.zone(m.viewport)
	return ok
}

// addOffset applies a delta in virtual pixels, clamped to the virtual extent.
func (m virtualMapping) addOffset(s, delta float64) float64 {
	return m.scroll(m.offset(s) + delta)
}

// slope selects the segment in the direction of travel at the join.
func (m virtualMapping) slope(s, direction float64) float64 {
	a, c, ok := m.zone(m.viewport)
	if ok && (s > a || s == a && direction > 0) {
		return 1 + c
	}
	return 1
}

// sliver is the virtual height half a device pixel of snapping can leave of the
// item above an offset at layout scroll s.
func (m virtualMapping) sliver(s float64) float64 {
	return 0.5*m.pixel*m.slope(s, 1) + 1e-3
}

type virtualRemap struct{ old, next virtualMapping }

func (m virtualRemap) sliver(s float64) float64 { return max(m.old.sliver(s), m.next.sliver(s)) }

// pinned is offset for a remap that keeps the anchor a.
func (m virtualRemap) pinned(s float64, a blockAnchor) float64 {
	if !a.ok || a.row >= m.next.count {
		return m.offset(s)
	}
	return m.next.scroll(m.old.offset(s) + a.lost + m.next.before(a.row) - m.old.before(a.row))
}

func (m virtualRemap) changed() bool {
	return m.old.row > 0 && m.old != m.next && (m.old.blocks != m.next.blocks || m.old.capped() || m.next.capped())
}

func (m virtualRemap) offset(s float64) float64 {
	if !m.changed() {
		return s
	}
	o := m.old.offset(s)
	if m.old.blocks != m.next.blocks {
		if i, ok := anchorRow(m.old, o, m.sliver(s)); ok {
			i = max(0, min(i, m.next.count-1))
			o += m.next.before(i) - m.old.before(i)
		}
	}
	return m.next.scroll(o)
}

// virtualRef records a virtual body built this frame, so the post-layout
// pass can request a follow-up frame when the laid-out viewport needs rows
// outside the built range.
type virtualRef struct {
	scroll      *element // the scrolling element whose content box is the viewport
	count       int
	rowHeight   float64
	first, last int
	lo, hi      int // built blocks
	lead        int // row a key brought into view this frame, or -1
	remap       virtualRemap
	anchor      blockAnchor // of the change of blocks this view made
	offset      float64     // layout scroll to commit before layout, when moved
	moved       bool
}

// virtualScrollUndo keeps the state tied to the committed mapping if layout fails.
type virtualScrollUndo struct {
	id        string
	offset    layout.Size
	hadOffset bool
	axes      *scrollAxes
	motion    scrollAxes
}

func (r *runtime) restoreVirtualScrolls(undo []virtualScrollUndo, drag scrollbarDrag) {
	for i := len(undo) - 1; i >= 0; i-- {
		u := undo[i]
		if u.hadOffset {
			r.state.scroll[u.id] = u.offset
		} else {
			delete(r.state.scroll, u.id)
		}
		if u.axes != nil {
			*u.axes = u.motion
		}
	}
	r.state.barDrag = drag
}

// commitVirtualScrolls applies mapping changes and keyboard reveals before
// layout so it shows the rows that were built. Call it with r.mu held.
func (r *runtime) commitVirtualScrolls(refs []virtualRef) (undo []virtualScrollUndo) {
	for _, v := range refs {
		if !v.moved && !v.remap.changed() {
			continue
		}
		id := idKey(v.scroll.identity)
		prev, ok := r.state.scroll[id]
		u := virtualScrollUndo{id: id, offset: prev, hadOffset: ok, axes: r.state.motion[id]}
		if u.axes != nil {
			u.motion = *u.axes
		}
		undo = append(undo, u)
		if v.moved {
			prev.H = v.offset
			if v.remap.next.blocks != nil {
				prev.H = r.snapScroll(prev.H) // see remapVirtualScroll
			}
			r.setScroll(id, prev)
		} else {
			r.remapVirtualScroll(id, v.remap, blockAnchor{})
		}
		if d := &r.state.barDrag; d.bar.id == id && d.bar.vertical {
			// Sample the final offset after layout clamps it.
			d.from, d.reanchor, d.rebased = r.state.y, true, true
		}
	}
	return undo
}

// remapVirtualViewports uses the measured viewport before layout's provisional
// clamp can replace the offset and stop its motion. The existing follow-up
// build fills in any rows outside the range built with the previous viewport.
// It also takes the measured block heights, which only need a new layout;
// resized reports that the viewport differs, which needs a new frame too.
func (r *runtime) remapVirtualViewports(f *Frame, out *layout.Output, undo []virtualScrollUndo) (_ []virtualScrollUndo, changed, resized bool) {
	for _, v := range f.virtuals {
		id := idKey(v.scroll.identity)
		n := resultByID(out.Tree, id)
		if n == nil {
			continue
		}
		next := v.scroll.vm
		next.viewport = n.Content.H
		if next.blocks != nil && len(n.Children) > 0 {
			next.blocks = measureBlocks(v.scroll, next.blocks, v.scroll.children[0].children, n.Children[0])
		}
		remap := virtualRemap{v.scroll.vm, next}
		if !remap.changed() {
			continue
		}
		changed = true
		resized = resized || next.viewport != v.scroll.vm.viewport
		prev, ok := r.state.scroll[id]
		u := virtualScrollUndo{id: id, offset: prev, hadOffset: ok, axes: r.state.motion[id]}
		if u.axes != nil {
			u.motion = *u.axes
		}
		undo = append(undo, u)
		r.remapVirtualScroll(id, remap, v.anchor)
		v.scroll.vm = next
		if v.lead >= 0 && remap.old.blocks != next.blocks {
			// Measured heights must not push the lead out of view.
			cur := r.state.scroll[id]
			if to := r.snapScroll(virtualScrollTo(next, cur.H, v.lead)); to != cur.H {
				cur.H = to
				r.setScroll(id, cur)
			}
			if b := v.scroll.bstate; b.retries < revealRetries {
				b.reveal, b.revealAt, b.revealing = v.lead, r.state.scroll[id].H, true
				b.retries++
				resized = true
			}
		}
		s := r.state.scroll[id].H
		content := v.scroll.children[0]
		total, height := next.extent()
		content.fixedH, v.scroll.virtualTotal = height, total
		spacer := s + next.start(virtualItems{v.first, v.last, v.lo, v.hi}) - next.offset(s)
		if next.blocks != nil && spacer < -0.5 {
			resized = true // a capped list must rebuild from a later item
		}
		content.children[0].fixedH = math.Max(0, spacer)
		for i := range f.scrollReqs {
			if q := &f.scrollReqs[i]; q.id == id {
				q.target = remap.offset(q.target)
			}
		}
		if d := &r.state.barDrag; d.bar.id == id && d.bar.vertical {
			d.from, d.reanchor, d.rebased = r.state.y, true, true
		}
	}
	return undo, changed, resized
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
		mapping := v.scroll.vm
		actual := mapping
		actual.viewport = n.Content.H
		_, items, _ := actual.window(r.state.scroll[id].H)
		if (virtualRemap{mapping, actual}).changed() || items.first < v.first || items.last > v.last {
			return true
		}
	}
	return false
}

// virtualViewport returns the content height of scroll in the committed
// layout, or the frame height before its first layout.
func virtualViewport(scroll Node) float64 {
	f := scroll.frame
	if r := resultByID(f.layout.Tree, idKey(scroll.element.identity)); r != nil {
		return r.Content.H
	}
	return f.height
}

// virtualScrollTo returns the layout scroll that brings row i fully into a
// viewport currently at layout scroll s, or s when the row already shows.
func virtualScrollTo(m virtualMapping, s float64, i int) float64 {
	o, viewport := m.offset(s), m.viewport
	top := m.top(i)
	bottom := top + m.row
	switch {
	case top < o:
		o = top
	case bottom > o+viewport:
		o = bottom - viewport
	default:
		return s
	}
	return m.scroll(o)
}

// virtualBody builds the shared structure of index-addressed containers:
// scroll (the given element) → vlcontent (fixed min(count·rowHeight,
// virtualCap)) → vlspacer (see virtualWindow), and returns the content node
// and the row range for layout scroll s. moved asks the runtime to commit s
// before layout. Rows are appended to content by the caller with
// childIndexed. VirtualList uses it; Table reuses it for its body.
func (scroll Node) virtualBody(s float64, moved bool, lead int, remap virtualRemap, anchor blockAnchor) (content Node, items virtualItems) {
	f := scroll.frame
	count, rowHeight := remap.next.count, remap.next.row
	_, items, gap := remap.next.window(s)
	first, last := items.first, items.last
	total, height := remap.next.extent()
	scroll.element.virtualTotal = total
	scroll.element.vm = remap.next
	content = scroll.child("vlcontent", "", nil)
	content.element.fixedH, content.element.hasFixedH = height, true
	if scrollsRowsX(scroll.element) {
		content.element.minW = scroll.element.widest
	}
	spacer := content.child("vlspacer", "", nil)
	spacer.element.fixedH, spacer.element.hasFixedH = gap, true
	// Before its first layout the viewport is the frame height: not reported.
	if debugDiagnostics && last-first > virtualRowsWarn && resultByID(f.layout.Tree, idKey(scroll.element.identity)) != nil {
		f.diagnostics = append(f.diagnostics, fmt.Sprintf("virtual list viewport unbounded: %d rows built in one frame; give it a definite height", last-first))
	}
	f.virtuals = append(f.virtuals, virtualRef{scroll: scroll.element, count: count, rowHeight: rowHeight, first: first, last: last, lo: items.lo, hi: items.hi, lead: lead, anchor: anchor, offset: s, moved: moved, remap: remap})
	return content, items
}

// applyIndexSelect applies a click operation on row i.
func applyIndexSelect(sel *IndexSelection, op selectOp, i int) {
	switch op {
	case opSet:
		sel.Set(i)
	case opToggle:
		sel.Toggle(i)
	case opLead:
		sel.moveLead(i)
	case opRange:
		if !sel.Multiple || !sel.hasAnchor {
			sel.Set(i)
			return
		}
		sel.selectRange(sel.anchor, i)
	}
}

// selectIndexKey resolves a navigation key for a container of count rows
// and the current lead index. It returns the operation and its target row;
// ok is false when the key does nothing. selectKey maps value containers onto
// it.
func selectIndexKey(count, lead int, hasLead, multiple bool, name string, shift, ctrl bool, page int) (op selectOp, target int, ok bool) {
	if count <= 0 {
		return 0, 0, false
	}
	switch name {
	case "space":
		if !hasLead {
			return 0, 0, false
		}
		if ctrl && multiple {
			return opToggle, lead, true
		}
		return opSet, lead, true
	case "return", "kp_enter":
		if !hasLead {
			return 0, 0, false
		}
		return opActivate, lead, true
	case "a":
		if !ctrl || !multiple {
			return 0, 0, false
		}
		return opAll, 0, true
	}
	last := count - 1
	var next int
	switch name {
	case "down", "page_down":
		step := 1
		if name == "page_down" {
			step = max(page, 1)
		}
		next = 0
		if hasLead {
			next = min(lead+step, last)
		}
	case "up", "page_up":
		step := 1
		if name == "page_up" {
			step = max(page, 1)
		}
		next = last
		if hasLead {
			next = max(lead-step, 0)
		}
	case "home":
		next = 0
	case "end":
		next = last
	default:
		return 0, 0, false
	}
	switch {
	case multiple && shift:
		return opRange, next, true
	case multiple && ctrl:
		return opLead, next, true
	}
	return opSet, next, true
}

// Rows is the visible row range of a VirtualList for one frame. Do not
// retain it.
type Rows struct {
	remap        virtualRemap
	content      Node
	sel          *IndexSelection
	rowHeight    float64
	rowType      string // "vlrow" or "tablerow"; empty means "vlrow"
	rowRole      string
	first, last  int
	lo, hi       int // built blocks
	kept         int // focused block built outside [lo, hi), or -1
	changed      bool
	activated    int
	hasActivated bool
	box          Node // the scrolling element
	count        int
	viewport     float64
}

// First is the first built row.
func (r Rows) First() int { return r.first }

// Last is one past the last built row.
func (r Rows) Last() int { return r.last }

// Visible is the number of whole rows the viewport holds: the viewport
// height divided by the row height, rounded down, so a partial row does not
// count. It does not depend on the scroll position and excludes the overscan
// rows between First and Last. It is at least 1 when the list has rows, even
// for a zero-height viewport, and at most the row count; 0 for an empty or
// invalid list. The viewport is measured from the last layout (the window
// height before the first one): read it every frame, do not cache it.
func (r Rows) Visible() int {
	if r.count == 0 || !(r.rowHeight > 0) || !(r.viewport >= 0) {
		return 0
	}
	return max(1, min(r.count, int(math.Floor(r.viewport/r.rowHeight+1e-6))))
}

// Press is the gesture that started on a row of the list: a press whose
// interactive target is a row or a Pressable inside one; buttons and other
// controls inside rows keep their own events. It is readable before any Row
// call and keeps working after the pressed row leaves [First, Last), so every
// press still ends with Released, and a drag with DragEnded too (release,
// focus loss or input reset). Pressed, Held, Dragging, DragEnded, Released,
// Clicks, Modifiers, SecondaryPressed, Pointer and Origin are meaningful;
// Activated, DoubleActivated and Hovered are always false. Pointer is the
// press point on Pressed and SecondaryPressed. Table rows do not report here.
func (r Rows) Press() PressEvent {
	if !r.box.valid() {
		return PressEvent{}
	}
	st := &r.box.frame.state
	id := r.box.element.identity
	ev := PressEvent{x: st.x, y: st.y}
	ev.held = id.same(st.pressList) && st.down && st.button == pointerPrimary
	ev.dragging = ev.held && st.listDragged
	if id.same(st.listSecondary) {
		ev.secondary = true
		ev.x, ev.y = st.listSecondaryX, st.listSecondaryY
	}
	if id.same(st.listPressed) {
		ev.pressed, ev.clicks = true, st.clicks.clicks()
		ev.x, ev.y = st.pressX, st.pressY
	}
	if id.same(st.listReleased) {
		ev.released = true
		ev.dragEnded = id.same(st.listDragEnd)
		ev.x, ev.y = st.listEndX, st.listEndY
	}
	if ev.held || ev.released {
		ev.originX, ev.originY = st.pressX, st.pressY
	}
	if ev.pressed || ev.held || ev.released || ev.secondary {
		ev.mods = st.pressMods
	}
	return ev
}

// Focused reports whether the list or any descendant has keyboard focus in
// the build-start snapshot, after input has been applied. It can be read
// before any Row call. It does not imply keyboard ownership: Frame.Keys
// reports nothing while a menu or dialog is on top, even if Focused is true.
func (r Rows) Focused() bool {
	if !r.box.valid() {
		return false
	}
	id := r.box.element.identity
	for focus := r.box.frame.state.focus; focus != nil; focus = focus.parent {
		if id.same(focus) {
			return true
		}
	}
	return false
}

// Changed reports that the selection changed this frame.
func (r Rows) Changed() bool { return r.changed }

// Activated returns the row activated by Enter or a double click.
func (r Rows) Activated() (int, bool) { return r.activated, r.hasActivated }

// TopRow is the row at the top of the viewport once the current scroll
// motion ends, so jumps computed from it chain.
func (r Rows) TopRow() int {
	if !r.box.valid() || r.count == 0 {
		return 0
	}
	s := r.box.frame.scrollDest(idKey(r.box.element.identity), r.remap)
	o := r.remap.next.offset(s)
	if r.remap.next.blocks != nil {
		return min(r.count-1, r.remap.next.rowAt(o+r.remap.next.sliver(s)))
	}
	return min(r.count-1, max(0, int(math.Floor(o/r.rowHeight+1e-6))))
}

// ScrollTo animates the list so row i is at the top of the viewport, as
// far as the scroll range allows.
func (r Rows) ScrollTo(i int) {
	if !r.box.valid() {
		return
	}
	i = max(0, min(i, r.count))
	r.request(r.remap.next.scroll(r.remap.next.top(i)))
	if r.remap.next.blocks != nil {
		// The heights above i are estimates: the motion follows the row.
		reqs := r.box.frame.scrollReqs
		reqs[len(reqs)-1].row, reqs[len(reqs)-1].aim = i, true
	}
}

// ScrollBy animates the list by dy pixels of rows and blocks (virtual space,
// also for capped lists) from the current scroll destination.
func (r Rows) ScrollBy(dy float64) {
	if !r.box.valid() || math.IsNaN(dy) || math.IsInf(dy, 0) {
		return
	}
	s := r.box.frame.scrollDest(idKey(r.box.element.identity), r.remap)
	r.request(r.remap.next.scroll(r.remap.next.offset(s) + dy))
}

// DragScroll speeds, tunable: the list scrolls dragScrollGain px/s per
// pixel the pointer is past the viewport edge, up to dragScrollMax px/s
// (reached 100 px past). A frame gap longer than dragScrollMaxStep counts
// as that step, so a stall does not jump.
const (
	dragScrollGain    = 30.0
	dragScrollMax     = 3000.0
	dragScrollMaxStep = 50 * time.Millisecond
	dragScrollFrame   = 16 * time.Millisecond
)

// DragScroll scrolls the list while y (logical surface coordinates) is
// above or below its last presented viewport: speed grows with the distance
// past the edge, capped, and is timed by the frame clock, not by frame count.
// It asks for frames while it scrolls and reports whether it scrolled. Call
// it every frame while Press().Dragging(). It does nothing for y inside the
// viewport, at the list's end in that direction, or for a list that fits.
func (r Rows) DragScroll(y float64) bool {
	if !r.box.valid() || r.count == 0 || math.IsNaN(y) || math.IsInf(y, 0) {
		return false
	}
	f, e := r.box.frame, r.box.element
	q := f.textQuery()
	var view *layout.Result
	if e.prev != nil {
		view = q.result(e.prev)
	}
	if view == nil {
		return false
	}
	past := 0.0
	if top := view.Content.Y; y < top {
		past = y - top
	} else if bottom := top + view.Content.H; y > bottom {
		past = y - bottom
	}
	total, _ := r.remap.next.extent()
	if past == 0 || total <= r.viewport {
		return false
	}
	rt := f.owner
	if rt == nil {
		return false
	}
	id := idKey(e.identity)
	s := f.scrollDest(id, r.remap)
	o := r.remap.next.offset(s)
	last, ok := rt.dragScrolls[id]
	ok = ok && last.gen+1 >= f.generation // called in the previous frame (or this one)
	if ok && math.Abs(last.pos-o) < 1 {
		o = last.pos // keep the sub-pixel part the snapped scroll dropped
	}
	limit := total - r.viewport
	if (past < 0 && o <= 0) || (past > 0 && o >= limit) {
		delete(rt.dragScrolls, id)
		return false // at the end that way: no frames needed
	}
	f.wakeAt(f.now.Add(dragScrollFrame))
	next := o
	if ok && f.now.After(last.at) { // the first call only starts the clock
		dt := min(f.now.Sub(last.at), dragScrollMaxStep).Seconds()
		speed := math.Copysign(math.Min(dragScrollMax, dragScrollGain*math.Abs(past)), past)
		next = math.Max(0, math.Min(limit, o+speed*dt))
		f.scrollReqs = append(f.scrollReqs, scrollRequest{id: id, target: r.remap.next.scroll(next), jump: true})
	}
	if rt.dragScrolls == nil {
		rt.dragScrolls = make(map[string]dragScrollState)
	}
	for k, d := range rt.dragScrolls {
		if d.gen+1 < f.generation {
			delete(rt.dragScrolls, k) // a list that stopped drag-scrolling
		}
	}
	if next != o {
		r.dropReveal()
	}
	rt.dragScrolls[id] = dragScrollState{at: f.now, pos: next, gen: f.generation}
	return next != o
}

// dragScrollState carries DragScroll's clock and sub-pixel offset of one
// list from frame to frame.
type dragScrollState struct {
	at  time.Time
	pos float64 // unsnapped row-space offset last requested
	gen uint64  // frame generation of the call
}

// dropReveal drops a pending RevealBlock of the list.
func (r Rows) dropReveal() {
	if rt := r.box.frame.owner; rt != nil {
		rt.mu.Lock()
		defer rt.mu.Unlock()
		if len(rt.blockReveals) > 0 {
			rt.dropBlockReveal(idKey(r.box.element.identity))
		}
	}
}

func (r Rows) request(s float64) {
	f := r.box.frame
	r.dropReveal()
	f.scrollReqs = append(f.scrollReqs, scrollRequest{id: idKey(r.box.element.identity), target: s})
}

// Row adds row i, which must be in [First, Last) and added in ascending
// order; it holds arbitrary content. A row outside the range is inert: its
// content is built but never shown.
func (r Rows) Row(i int, options ...ContainerOption) Node {
	typ, role := r.rowType, r.rowRole
	if typ == "" {
		typ, role = "vlrow", "option"
	}
	return r.row(typ, role, i, options)
}

func (r Rows) row(typ, role string, i int, options []ContainerOption) Node {
	if !r.content.valid() {
		return r.inert(i)
	}
	if i < r.first || i >= r.last {
		if debugDiagnostics {
			r.content.frame.diagnostics = append(r.content.frame.diagnostics, fmt.Sprintf("%s %d outside [%d, %d)", typ, i, r.first, r.last))
		}
		return r.inert(i)
	}
	row := childIndexed(r.content, typ, role, i, options)
	row.element.index = i
	row.element.fixedH, row.element.hasFixedH = r.rowHeight, true
	if r.sel != nil {
		row.element.checked = r.sel.Has(i)
	}
	return row
}

// inert returns a detached row: usable, but never laid out or routed to.
func (r Rows) inert(i int) Node {
	typ := r.rowType
	if typ == "" {
		typ = "vlrow"
	}
	n := detached(r.content.frame, typ)
	if n.element != nil {
		n.element.index = i
	}
	return n
}

// VirtualList adds a focusable list box of count rows of rowHeight logical
// pixels and builds only the rows near its viewport. The caller builds rows
// with Rows.Row(i) for i in [First, Last). Rows outside the range are not
// built, so their widget state (focus, edits) is dropped. Rows select into
// sel like List items: click, Ctrl+click, Shift+click, arrow, Home/End and
// Page keys (the lead scrolls into view), Space, Ctrl+A and Enter or a
// double click (Activated). A nil sel selects nothing, but a double click
// still reports Activated. sel is clamped to count every build. Lists taller
// than 1<<23 logical pixels are capped: the first rows scroll exactly, then
// the rest with a steeper slope. Wheel and direct input move in virtual
// pixels. Give the list a bounded height: debug builds report a viewport
// that builds more than 2000 rows in one frame. Invalid rowHeight (≤ 0, NaN, Inf) or count < 0 give an inert
// empty list.
func (n Node) VirtualList(count int, rowHeight float64, sel *IndexSelection, options ...ContainerOption) Rows {
	box := childOf(n, "virtuallist", "listbox", options)
	if !box.valid() {
		return Rows{}
	}
	if count < 0 || !(rowHeight > 0) || math.IsInf(rowHeight, 0) {
		return Rows{content: box} // every Row is inert
	}
	return box.indexRows(count, rowHeight, sel)
}

// indexRows applies the selection events routed to box, the scrolling
// element of an index container (VirtualList, Table body), builds its
// virtual body and returns the frame's rows.
func (box Node) indexRows(count int, rowHeight float64, sel *IndexSelection) Rows {
	rows := Rows{sel: sel, rowHeight: rowHeight, box: box, count: count, kept: -1}
	box.element.indexSel = sel != nil
	var rev uint64
	if sel != nil {
		rev = sel.rev
		sel.clamp(count)
	}
	f := box.frame
	viewport := virtualViewport(box)
	rows.viewport = viewport
	id := idKey(box.element.identity)
	remap := virtualRemap{next: virtualMapping{count: count, row: rowHeight, viewport: viewport}}
	prior := box.element.prev
	if prior == nil && f.previous != nil {
		prior = findIdentity(f.previous, box.element.identity)
	}
	if prior != nil {
		remap.old = prior.vm
		box.element.widest = prior.widest // a new identity starts at 0
		box.element.bstate = prior.bstate
	}
	// Only a VirtualList takes blocks: a Table body has none.
	if box.element.typ == "virtuallist" {
		if input := box.element.blocks; len(input) > 0 {
			if box.element.bstate == nil {
				box.element.bstate = &blockState{}
			}
			remap.next.blocks = box.element.bstate.build(f, input, count)
			if remap.next.blocks != nil && f.scale > 0 {
				remap.next.pixel = 1 / f.scale
			}
		} else if box.element.bstate != nil {
			box.element.bstate.current = nil
		}
		box.element.blocks = nil // borrowed for the frame
	}
	rows.remap = remap
	from := f.state.scroll[id].H
	if f.owner != nil && remap.changed() && (remap.old.blocks != nil || remap.next.blocks != nil) {
		f.owner.mu.Lock()
		from = f.owner.subPixel(id, from) // as the commit will
		f.owner.mu.Unlock()
	}
	s := remap.offset(from)
	anchor := remap.anchor(from)
	moved, shown := false, -1
	for _, in := range box.element.events { // in arrival order
		switch {
		case in.Kind == "select" && in.Index >= 0 && in.Index < count:
			if in.Op == opActivate {
				rows.activated, rows.hasActivated = in.Index, true
			} else if sel != nil {
				applyIndexSelect(sel, in.Op, in.Index)
			}
		case in.Kind == "select-key" && sel != nil:
			lead, hasLead := sel.Lead()
			page := max(1, rows.Visible())
			op, target, ok := selectIndexKey(count, lead, hasLead, sel.Multiple, in.Text, in.Shift, in.Ctrl, page)
			if !ok {
				continue
			}
			switch op {
			case opActivate:
				rows.activated, rows.hasActivated = target, true
			case opAll:
				sel.SelectAll(count)
			default:
				applyIndexSelect(sel, op, target)
				if l, _ := sel.Lead(); l != lead || !hasLead {
					shown = l
					if box.element.bstate != nil {
						rows.dropReveal() // the key chose where to look
						box.element.bstate.retries = 0
					}
					if next := virtualScrollTo(remap.next, s, l); next != s {
						s, moved = next, true
					}
				}
			}
		}
	}
	rows.changed = sel != nil && sel.rev != rev
	if b := box.element.bstate; b != nil && b.revealing {
		b.revealing = false
		if shown < 0 && b.reveal < count && math.Abs(f.state.scroll[id].H-b.revealAt) < 1 {
			shown = b.reveal
			if next := virtualScrollTo(remap.next, s, shown); next != s {
				s, moved = next, true
			}
		}
	}
	if moved {
		anchor = blockAnchor{} // a key chose where to look
	}
	content, items := box.virtualBody(s, moved, shown, remap, anchor)
	rows.content, rows.first, rows.last, rows.lo, rows.hi = content, items.first, items.last, items.lo, items.hi
	if b := remap.next.blocks; b != nil {
		if k := keptBlock(f, box.element, b); k >= 0 && (k < rows.lo || k >= rows.hi) {
			rows.kept = k
		}
	}
	return rows
}
