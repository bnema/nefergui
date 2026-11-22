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
	if !a.y.Active() && a.y.mode != scrollDirect && r.snapScroll(a.y.Pos()) != cur.H {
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

// cancelScrolls stops the motion of every scroller containing e.
func (r *runtime) cancelScrolls(e *element) {
	for ; e != nil; e = e.parent {
		if a := r.state.motion[idKey(e.identity)]; a != nil && a.active() {
			a.x.Cancel()
			a.y.Cancel()
		}
	}
}

// axisScroll applies one axis event to scroller n and reports whether its
// offset changed or a motion started. Call it with r.mu held.
func (r *runtime) axisScroll(n *layout.Result, in platformInput) bool {
	at := in.Time
	if at.IsZero() {
		at = time.Now()
	}
	a := r.scrollAxesFor(n.ID)
	max := scrollMax(n)
	old := r.state.scroll[n.ID]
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
			a.y.ScrollBy(dy*wheelStep(n.Content.H), at)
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
			a.y.MoveBy(in.DY, at)
		}
		if in.Source == AxisSourceFinger {
			if in.StopX {
				a.x.Release(at)
			}
			if in.StopY {
				a.y.Release(at)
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
