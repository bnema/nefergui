package ui

import (
	"math"
	"time"

	"bnema.dev/nefergui/internal/layout"
)

// AxisSource identifies the device behind a pointer axis event.
type AxisSource uint8

const (
	AxisSourceUnknown    AxisSource = iota // moves 1:1, no fling
	AxisSourceWheel                        // notched wheel: animated steps
	AxisSourceFinger                       // touchpad: 1:1, fling on lift
	AxisSourceContinuous                   // trackpoint and similar: 1:1, no fling
	AxisSourceWheelTilt                    // tilted wheel: animated steps
)

// wheelNotch is the continuous axis value of one wheel notch on Wayland.
const wheelNotch = 15.0

// scrollAxes holds the motion of both axes of one scroller.
type scrollAxes struct{ x, y scrollMotion }

func (a *scrollAxes) active() bool { return a.x.Active() || a.y.Active() }

// scrollMax returns the largest scroll offset of n.
func scrollMax(n *layout.Result) layout.Size {
	return layout.Size{W: math.Max(0, n.ContentSize.W-n.Content.W), H: math.Max(0, n.ContentSize.H-n.Content.H)}
}

// snapScroll rounds a scroll offset to device pixels.
func (r *runtime) snapScroll(v float64) float64 {
	if r.scale <= 0 {
		return math.Round(v)
	}
	return math.Round(v*r.scale) / r.scale
}

// scrollAxesFor returns the motion of scroller id, synced to its committed
// offset when idle. Call it with r.mu held.
func (r *runtime) scrollAxesFor(id string) *scrollAxes {
	a := r.state.motion[id]
	if a == nil {
		if r.state.motion == nil {
			r.state.motion = make(map[string]*scrollAxes)
		}
		a = &scrollAxes{}
		r.state.motion[id] = a
	}
	// Keep the sub-pixel position unless something else moved the offset.
	cur := r.state.scroll[id]
	if !a.x.Active() && a.x.mode != scrollDirect && r.snapScroll(a.x.Pos()) != cur.W {
		a.x.SetPos(cur.W)
	}
	if !a.y.Active() && a.y.mode != scrollDirect && a.y.Pos() != cur.H && r.snapScroll(a.y.Pos()) != cur.H {
		a.y.SetPos(cur.H)
	}
	return a
}

// setScroll writes an offset chosen outside the motion (caret, reveal, key
// navigation) and stops any motion of that scroller. Call it with r.mu held.
func (r *runtime) setScroll(id string, v layout.Size) {
	if r.state.scroll == nil {
		r.state.scroll = make(map[string]layout.Size)
	}
	r.state.scroll[id] = v
	if a := r.state.motion[id]; a != nil {
		a.x.SetPos(v.W)
		a.y.SetPos(v.H)
	}
}

// remapVirtualScroll changes coordinates without restarting the motion clock.
// The view remaps its snapshot separately; here we use the latest live state.
// The offset and the position keep anchor; destinations have their own.
func (r *runtime) remapVirtualScroll(id string, remap virtualRemap, anchor blockAnchor) {
	cur, ok := r.state.scroll[id]
	if !ok {
		return
	}
	a := r.state.motion[id]
	if remap.old.blocks != nil || remap.next.blocks != nil {
		// Measured heights are fractional. The offset stays on a device pixel,
		// and the motion keeps the position it is rounded from, so that
		// repeated changes do not add up their rounding.
		a = r.scrollAxesFor(id)
		cur.H = r.snapScroll(remap.pinned(r.subPixel(id, cur.H), anchor))
	} else {
		cur.H = remap.offset(cur.H)
	}
	r.state.scroll[id] = cur
	if a != nil {
		m := &a.y
		pos := remap.pinned(m.pos, anchor)
		target := pos
		if m.Target() != m.pos {
			target = remap.offset(m.Target())
		}
		factor := remap.old.slope(m.pos, m.vel) / remap.next.slope(pos, m.vel)
		m.pos, m.target = pos, target
		m.vel *= factor
		if m.mode == scrollFling {
			// A fling encodes its destination in its velocity. Preserve that
			// destination even when the path crosses the exact-zone boundary.
			m.vel = (target - pos) / scrollFlingTau
			m.flingMapped = true
			m.flingMapping = remap.next
		}
		for i := 1; i <= m.count; i++ {
			m.ring[(m.head-i+scrollVelSamples)%scrollVelSamples].d *= factor
		}
	}
}

// subPixel is the position the snapped Y offset cur of scroller id was rounded
// from, or cur. Call it with r.mu held.
func (r *runtime) subPixel(id string, cur float64) float64 {
	if a := r.state.motion[id]; a != nil && r.snapScroll(a.y.pos) == cur {
		return a.y.pos
	}
	return cur
}

// cancelScrolls stops the motion of every scroller containing e.
func (r *runtime) cancelScrolls(e *element) {
	for ; e != nil; e = e.parent {
		if a := r.state.motion[idKey(e.identity)]; a != nil && (a.active() || a.y.aiming) {
			a.x.Cancel()
			a.y.Cancel()
		}
	}
}

// axisScroll applies one axis event to scroller n and reports whether its
// offset changed or a motion started. Call it with r.mu held.
func (r *runtime) axisScroll(e *element, n *layout.Result, in platformInput) bool {
	at := in.Time
	if at.IsZero() {
		at = time.Now()
	}
	if in.DX != 0 || in.Value120X != 0 {
		delete(r.textReveals, n.ID) // the user chose where to look
	}
	if in.DY != 0 || in.Value120Y != 0 {
		r.dropBlockReveal(n.ID)
	}
	a := r.scrollAxesFor(n.ID)
	max := scrollMax(n)
	old := r.state.scroll[n.ID]
	vm := e.vm
	capped := vm.capped()
	switch in.Source {
	case AxisSourceWheel, AxisSourceWheelTilt:
		dx, dy := float64(in.Value120X)/120, float64(in.Value120Y)/120
		if in.Value120X == 0 && in.Value120Y == 0 {
			dx, dy = in.DX/wheelNotch, in.DY/wheelNotch
		}
		started := false
		if dx != 0 {
			a.x.ScrollBy(dx*wheelStep(n.Content.W), at)
			started = true
		}
		if dy != 0 {
			delta := dy * wheelStep(n.Content.H)
			if capped {
				base := a.y.Pos()
				if a.y.mode != scrollIdle {
					a.y.advance(at, 0, max.H)
					base = a.y.Target()
					if (base-a.y.Pos())*delta < 0 {
						base = a.y.Pos() // restart from the position on reversal
					}
				}
				a.y.later(at)
				a.y.ScrollTo(vm.addOffset(base, delta), at)
			} else {
				a.y.ScrollBy(delta, at)
			}
			started = true
		}
		if !started {
			return false
		}
		// Settle a scroll into an edge right away so it stays a no-op.
		r.stepAxes(n.ID, a, at, max)
		return r.state.scroll[n.ID] != old || a.active()
	default:
		if in.DX != 0 {
			a.x.MoveBy(in.DX, at)
		}
		if in.DY != 0 {
			delta := in.DY
			if capped {
				pos := a.y.Pos()
				delta = vm.addOffset(pos, delta) - pos
			}
			a.y.MoveBy(delta, at)
		}
		if in.Source == AxisSourceFinger {
			if in.StopX {
				a.x.Release(at)
			}
			if in.StopY {
				a.y.release(at, vm)
			}
		} else {
			// Without a lift event a direct axis never flings.
			if a.x.mode == scrollDirect {
				a.x.Cancel()
			}
			if a.y.mode == scrollDirect {
				a.y.Cancel()
			}
		}
		r.stepAxes(n.ID, a, at, max)
		return r.state.scroll[n.ID] != old || a.active()
	}
}

// stepAxes advances a to now within max and writes the snapped offset.
func (r *runtime) stepAxes(id string, a *scrollAxes, now time.Time, max layout.Size) {
	x, _ := a.x.Step(now, max.W)
	y, _ := a.y.Step(now, max.H)
	next := layout.Size{W: r.snapScroll(x), H: r.snapScroll(y)}
	next.W = math.Min(next.W, max.W)
	next.H = math.Min(next.H, max.H)
	if r.state.scroll == nil {
		r.state.scroll = make(map[string]layout.Size)
	}
	if cur, ok := r.state.scroll[id]; !ok || cur != next {
		r.state.scroll[id] = next
	}
}

// stepScrolls advances every active motion to now against the committed
// layout and reports whether any is still moving. Call it with r.mu held.
func (r *runtime) stepScrolls(now time.Time) bool {
	moving := false
	for id, a := range r.state.motion {
		if !a.active() {
			continue
		}
		n := resultByID(r.output.Tree, id)
		if n == nil {
			a.x.Cancel()
			a.y.Cancel()
			continue
		}
		r.stepAxes(id, a, now, scrollMax(n))
		if a.active() {
			moving = true
		}
	}
	return moving
}

// ScrollLineStep is the distance (logical px) of one arrow key scroll. Apps
// that scroll with their own keys (j/k) can use it to match the arrows.
const ScrollLineStep = 40.0

// KeyPress is a key press no control, layer, editor or scroller consumed.
// Name is a navigation or editing key name ("down", "page_up", "return",
// "escape", ...), "f1" to "f12", a lowercase letter or a digit, or empty for
// other keys; Text is the typed text, if any. Pure modifier keys are never
// reported.
type KeyPress struct {
	Name, Text                      string
	Shift, Ctrl, Alt, Super, Repeat bool
}

// Keys returns the key presses since the last frame that nothing consumed,
// in arrival order: the hook for app shortcuts. A key that scrolled, moved
// focus, edited text or drove a menu or list is not reported, and nothing is
// while a menu or a dialog is on top: they own the keyboard. The slice is
// reused and valid until the next frame.
func (f *Frame) Keys() []KeyPress { return f.keys }

// unconsumedKey records a key press for Frame.Keys and reports whether it
// did. Call it with r.mu held.
func (r *runtime) unconsumedKey(k keyEvent) bool {
	if top := r.topLayer(); top != nil && (top.layerKind == layerMenu || top.layerKind == layerDialog) {
		return false
	}
	r.keys = append(r.keys, KeyPress{Name: k.Name, Text: k.Text, Shift: k.Shift, Ctrl: k.Ctrl, Alt: k.Alt, Super: k.Super, Repeat: k.Repeat})
	return true
}

// scrollKey animates a scroller for an unconsumed navigation key and reports
// whether one moved. It tries the scrollable ancestors-or-self of the focus,
// nearest first, without leaving a layer, and uses the first that can move
// that way. Only when the focus has no overflowing scroller around it does it try the
// scrollers under the pointer instead. Repeats chain from the destination.
// A scroller with NoKeyScroll ends the search, focus or pointer, without
// moving: the key stays unconsumed and no outer scroller takes it. Keys
// consumed before scrollKey (selection keys of a list with a selection,
// Space on an activatable focus) are not affected.
// Call it with r.mu held.
func (r *runtime) scrollKey(name string, in platformInput) bool {
	if in.Ctrl || in.Key.Alt || in.Key.Super {
		return false
	}
	switch name {
	case "up", "down", "left", "right", "page_up", "page_down", "home", "end", "space":
	default:
		return false
	}
	if top := r.topLayer(); top != nil && top.layerKind == layerMenu {
		return false
	}
	if name == "space" {
		if e := r.lookup(idKey(r.state.focus)); focusable(e) && keyActivatable(e) {
			return false
		}
	}
	at := in.Time
	if at.IsZero() {
		at = time.Now()
	}
	// try reports whether a scroller moved, and whether the chain had one.
	try := func(e *element) (moved, found bool) {
		for ; e != nil; e = e.parent {
			if n := r.outputIndex.find(r.output.Tree, idKey(e.identity)); scrollable(e, n) {
				if e.noKeyScroll {
					return false, true // the app owns these keys
				}
				// Only a scroller with a range counts: an overflow:auto
				// wrapper that fits keeps the pointer fallback.
				if m := scrollMax(n); m.W > 0.5 || m.H > 0.5 {
					found = true
				}
				if r.keyScrollOn(e, n, name, in.Shift, at) {
					return true, true
				}
			}
			if e.layer {
				break
			}
		}
		return false, found
	}
	if moved, found := try(r.lookup(idKey(r.state.focus))); moved || found {
		return moved // scrollers around the focus at their edge: the key is unconsumed
	}
	if !r.state.inside {
		return false
	}
	moved, _ := try(r.hit(r.state.x, r.state.y))
	return moved
}

// keyScrollOn applies a navigation key to scroller e and reports whether its
// destination moved. Virtual bodies step in row space, so a page is a page
// of rows also on capped lists.
func (r *runtime) keyScrollOn(e *element, n *layout.Result, name string, shift bool, at time.Time) bool {
	vertical := name != "left" && name != "right"
	if !axisScrolls(e.computed.Style, layoutKind(e) == layout.Scroll, vertical) {
		return false
	}
	max := scrollMax(n)
	limit, view := max.H, n.Content.H
	if !vertical {
		limit, view = max.W, n.Content.W
	}
	if limit <= 0 {
		return false
	}
	a := r.scrollAxesFor(n.ID)
	m := &a.y
	if !vertical {
		m = &a.x
	}
	page := math.Max(ScrollLineStep, 0.9*view)
	d := 0.0
	switch name {
	case "up", "left":
		d = -ScrollLineStep
	case "down", "right":
		d = ScrollLineStep
	case "page_up":
		d = -page
	case "page_down", "space":
		d = page
		if name == "space" && shift {
			d = -page
		}
	}
	cur := math.Max(0, math.Min(limit, m.Target()))
	var dest float64
	switch {
	case name == "home":
		dest = 0
	case name == "end":
		dest = limit
	case vertical && e.vm.capped():
		dest = e.vm.addOffset(cur, d)
	default:
		dest = math.Max(0, math.Min(limit, cur+d))
	}
	if math.Abs(dest-cur) < 0.5 {
		return false // at the end that way: an outer scroller may move
	}
	if !vertical {
		delete(r.textReveals, n.ID)
	} else {
		r.dropBlockReveal(n.ID)
	}
	m.ScrollTo(dest, at)
	r.stepAxes(n.ID, a, at, max)
	return true
}

// scrollRequest is an animated scroll asked by the view, applied at commit.
type scrollRequest struct {
	id     string
	target float64 // layout scroll on Y
	jump   bool    // set the offset now, without animation (DragScroll)
	row    int     // with aim, the row of a list with blocks to bring to the top
	aim    bool
}

// scrollDest returns the Y layout scroll scroller id will rest at: a request
// of this frame, else the motion destination, else the committed offset.
func (f *Frame) scrollDest(id string, remap virtualRemap) float64 {
	for i := len(f.scrollReqs) - 1; i >= 0; i-- {
		if f.scrollReqs[i].id == id {
			return f.scrollReqs[i].target
		}
	}
	if r := f.owner; r != nil {
		r.mu.Lock()
		defer r.mu.Unlock()
		// The motion keeps the sub-pixel destination behind a snapped offset.
		if a := r.state.motion[id]; a != nil && (a.y.Active() || a.y.mode == scrollDirect || a.y.Pos() == r.state.scroll[id].H || r.snapScroll(a.y.Pos()) == r.state.scroll[id].H) {
			return remap.offset(a.y.Target())
		}
	}
	return remap.offset(f.state.scroll[id].H)
}

// applyScrollRequests starts the motions the view asked for and reports
// whether any started. Call it with r.mu held.
func (r *runtime) applyScrollRequests(reqs []scrollRequest, now time.Time) bool {
	moving := false
	for _, q := range reqs {
		if q.jump {
			continue // applyScrollJumps, after the offsets sync with layout
		}
		a := r.scrollAxesFor(q.id)
		if !a.y.Active() && r.snapScroll(a.y.Pos()) == r.snapScroll(q.target) {
			a.y.aimRow, a.y.aiming, a.y.retries = q.row, q.aim, 0
			continue // already there: no motion, no wake
		}
		if r.state.scroll == nil {
			r.state.scroll = make(map[string]layout.Size)
		}
		if _, ok := r.state.scroll[q.id]; !ok {
			r.state.scroll[q.id] = layout.Size{}
		}
		a.y.ScrollTo(q.target, now)
		a.y.aimRow, a.y.aiming, a.y.retries = q.row, q.aim, 0
		if n := r.outputIndex.find(r.output.Tree, q.id); n != nil {
			r.stepAxes(q.id, a, now, scrollMax(n)) // settles a target past the end
		}
		if a.y.Active() {
			moving = true
		}
	}
	return moving
}

// aimRetries bounds how often one ScrollTo starts again after settling.
const aimRetries = 8

// followScrollAims keeps the motion of each Rows.ScrollTo aimed at its row as
// block heights are measured, and ends the request once it rests there with
// everything it shows measured. Any other scroll ends it too (see
// scrollMotion.Cancel). It reports whether a motion started again. Call it with
// r.mu held, after applyScrollRequests.
func (r *runtime) followScrollAims(refs []virtualRef, now time.Time) (moving bool) {
	for _, v := range refs {
		id := idKey(v.scroll.identity)
		a := r.state.motion[id]
		if a == nil || !a.y.aiming {
			continue
		}
		n := resultByID(r.output.Tree, id)
		m := v.scroll.vm
		if n == nil || m.blocks == nil {
			a.y.aiming = false
			continue
		}
		want := math.Min(m.scroll(m.top(min(a.y.aimRow, m.count))), scrollMax(n).H)
		if a.y.Active() {
			a.y.mode, a.y.target = scrollAnimate, want
			continue
		}
		cur := r.state.scroll[id].H
		if math.Abs(r.snapScroll(want)-r.snapScroll(cur)) < 0.01 {
			_, items, _ := m.window(cur)
			if items.first >= v.first && items.last <= v.last && items.lo >= v.lo && items.hi <= v.hi {
				a.y.aiming = false
			}
			continue // else the follow-up frame measures more
		}
		if a.y.retries >= aimRetries {
			a.y.aiming = false
			continue
		}
		a.y.retries++
		a.y.mode, a.y.target, a.y.vel = scrollAnimate, want, 0
		a.y.later(now)
		moving = true
	}
	return moving
}

// applyScrollJumps sets the offsets DragScroll asked for, without motion.
// Call it with r.mu held, after the committed offsets sync with the layout,
// which would otherwise put them back.
func (r *runtime) applyScrollJumps(reqs []scrollRequest) {
	for _, q := range reqs {
		if !q.jump {
			continue
		}
		t := math.Max(0, q.target)
		if n := r.outputIndex.find(r.output.Tree, q.id); n != nil {
			t = math.Min(t, scrollMax(n).H)
		}
		r.setScroll(q.id, layout.Size{W: r.state.scroll[q.id].W, H: r.snapScroll(t)})
	}
}
