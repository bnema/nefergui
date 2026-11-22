package ui

import (
	"math"
	"time"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/layout"
)

// Overlay scrollbar tunables, in logical pixels.
const (
	scrollbarWidth     = 6.0  // scrollbar-width: auto, idle
	scrollbarWide      = 10.0 // auto, hovered or dragged
	scrollbarThin      = 4.0  // scrollbar-width: thin, idle
	scrollbarThinWide  = 6.0  // thin, hovered or dragged
	scrollbarInset     = 2.0  // gap to the padding-box edge
	scrollbarMinThumb  = 24.0 // shortest thumb
	scrollbarThumbA    = 0.35 // default thumb alpha over currentColor
	scrollbarThumbHotA = 0.55 // default thumb alpha while hovered or dragged
)

// scrollbarGeom is one axis of a scroller's overlay bar.
type scrollbarGeom struct {
	zone  layout.Rect // the full widened bar strip, which takes presses
	track layout.Rect // the painted track at the current width
	thumb layout.Rect
	// travel is the track length the thumb moves over; span is the layout
	// scroll range it maps to.
	travel, span float64
}

// scrollbarWidths returns the idle and widened bar width for s, or 0 when
// scrollbar-width is none.
func scrollbarWidths(s *css.Style) (idle, wide float64) {
	switch s.ScrollbarWidth {
	case css.KeywordNone:
		return 0, 0
	case css.KeywordThin:
		return scrollbarThin, scrollbarThinWide
	}
	return scrollbarWidth, scrollbarWide
}

// paddingBox returns the padding box of n.
func paddingBox(n *layout.Result) layout.Rect {
	b, w := n.Border, n.BorderWidths
	return layout.Rect{X: b.X + w.Left, Y: b.Y + w.Top, W: math.Max(0, b.W-w.Left-w.Right), H: math.Max(0, b.H-w.Top-w.Bottom)}
}

// scrollbarAxis computes the bar of one axis. vertical picks the axis; total
// is the scrolled extent the thumb represents (the virtual total for
// virtual bodies), hot widens the bar. ok is false without overflow.
func scrollbarAxis(n *layout.Result, s *css.Style, vertical bool, total float64, hot bool) (g scrollbarGeom, ok bool) {
	idle, wide := scrollbarWidths(s)
	if idle == 0 {
		return g, false
	}
	view, content, scroll := n.Content.W, n.ContentSize.W, n.ScrollX
	if vertical {
		view, content, scroll = n.Content.H, n.ContentSize.H, n.ScrollY
	}
	g.span = content - view
	if g.span <= 0.5 {
		return g, false
	}
	if total < content {
		total = content
	}
	width := idle
	if hot {
		width = wide
	}
	p := paddingBox(n)
	// Leave the corner to the other axis when both overflow.
	corner := 0.0
	if vertical && n.ContentSize.W-n.Content.W > 0.5 || !vertical && n.ContentSize.H-n.Content.H > 0.5 {
		corner = wide + scrollbarInset
	}
	if vertical {
		g.zone = layout.Rect{X: p.X + p.W - scrollbarInset - wide, Y: p.Y + scrollbarInset, W: wide, H: p.H - 2*scrollbarInset - corner}
		g.track = layout.Rect{X: p.X + p.W - scrollbarInset - width, Y: g.zone.Y, W: width, H: g.zone.H}
	} else {
		g.zone = layout.Rect{X: p.X + scrollbarInset, Y: p.Y + p.H - scrollbarInset - wide, W: p.W - 2*scrollbarInset - corner, H: wide}
		g.track = layout.Rect{X: g.zone.X, Y: p.Y + p.H - scrollbarInset - width, W: g.zone.W, H: width}
	}
	length := g.track.W
	if vertical {
		length = g.track.H
	}
	if length <= 0 {
		return g, false
	}
	thumb := math.Min(length, math.Max(scrollbarMinThumb, length*view/total))
	g.travel = length - thumb
	at := g.travel * math.Max(0, math.Min(1, scroll/g.span))
	g.thumb = g.track
	if vertical {
		g.thumb.Y, g.thumb.H = g.track.Y+at, thumb
	} else {
		g.thumb.X, g.thumb.W = g.track.X+at, thumb
	}
	return g, true
}

// scrollbarCommands appends the overlay bars of scroller e to dst.
func (r *runtime) scrollbarCommands(dst []layout.Command, e *element, n *layout.Result) []layout.Command {
	s := e.computed.Style
	thumbColor, track := s.ScrollbarThumb, s.ScrollbarTrack
	if s.ScrollbarColorAuto {
		thumbColor, track = s.Color, css.Color{}
	}
	base := layout.Command{ID: n.ID, Op: "rect", Opacity: math.Min(1, math.Max(0, s.Opacity))}
	for _, vertical := range [2]bool{true, false} {
		g, ok := r.barGeom(e, n, vertical)
		if !ok {
			continue
		}
		thumb := thumbColor
		if s.ScrollbarColorAuto {
			b := scrollbarBar{id: n.ID, vertical: vertical}
			thumb.A *= scrollbarThumbA
			if r.state.barHover == b || r.state.barDrag.bar == b {
				thumb.A = s.Color.A * scrollbarThumbHotA
			}
		}
		radius := math.Min(g.track.W, g.track.H) / 2
		radii := [4]float64{radius, radius, radius, radius}
		if track.A > 0 {
			c := base
			c.Rect, c.Color, c.Radii = g.track, track, radii
			dst = append(dst, c)
		}
		c := base
		// Whole device pixels keep the thumb edge from shimmering.
		g.thumb.X, g.thumb.Y = r.snapScroll(g.thumb.X), r.snapScroll(g.thumb.Y)
		c.Rect, c.Color, c.Radii = g.thumb, thumb, radii
		dst = append(dst, c)
	}
	return dst
}

// scrollbarBar names one axis bar of a scroller; the zero value is none.
type scrollbarBar struct {
	id       string
	vertical bool
}

// scrollbarDrag is a thumb drag in progress.
type scrollbarDrag struct {
	bar          scrollbarBar
	from, scroll float64 // pointer coordinate on the axis and scroll at the press
}

// barAt returns the bar whose zone contains (x, y): the nearest scroller
// containing the hit element, without leaving a layer. Call it with r.mu held.
func (r *runtime) barAt(x, y float64) (scrollbarBar, scrollbarGeom, bool) {
	for e := r.hit(x, y); e != nil; e = e.parent {
		n := resultByID(r.output.Tree, idKey(e.identity))
		if scrollable(e, n) {
			for _, vertical := range [2]bool{true, false} {
				g, ok := r.barGeom(e, n, vertical)
				if ok && g.zone.X <= x && x < g.zone.X+g.zone.W && g.zone.Y <= y && y < g.zone.Y+g.zone.H {
					return scrollbarBar{id: n.ID, vertical: vertical}, g, true
				}
			}
		}
		if e.layer {
			break
		}
	}
	return scrollbarBar{}, scrollbarGeom{}, false
}

// barGeom returns the current geometry of one bar of scroller e.
func (r *runtime) barGeom(e *element, n *layout.Result, vertical bool) (scrollbarGeom, bool) {
	if e.computed == nil {
		return scrollbarGeom{}, false
	}
	total := 0.0
	if vertical {
		total = e.virtualTotal
	}
	b := scrollbarBar{id: n.ID, vertical: vertical}
	hot := r.state.barHover == b || r.state.barDrag.bar == b
	return scrollbarAxis(n, e.computed.Style, vertical, total, hot)
}

// barPointer handles pointer input on scrollbars before element routing.
// handled reports that the event belongs to a bar; changed that a redraw is
// needed. Call it with r.mu held.
func (r *runtime) barPointer(in platformInput) (handled, changed bool) {
	s := &r.state
	if d := s.barDrag; d.bar.id != "" {
		switch in.Kind {
		case "motion":
			n := resultByID(r.output.Tree, d.bar.id)
			e := r.lookup(d.bar.id)
			if n == nil || e == nil {
				s.barDrag = scrollbarDrag{}
				return true, true
			}
			g, ok := r.barGeom(e, n, d.bar.vertical)
			if !ok || g.travel <= 0 {
				return true, false
			}
			at := in.X
			if d.bar.vertical {
				at = in.Y
			}
			v := math.Max(0, math.Min(g.span, d.scroll+(at-d.from)*g.span/g.travel))
			cur := s.scroll[d.bar.id]
			if d.bar.vertical {
				cur.H = r.snapScroll(v)
			} else {
				cur.W = r.snapScroll(v)
			}
			if cur != s.scroll[d.bar.id] {
				r.setScroll(d.bar.id, cur)
				return true, true
			}
			return true, false
		case "release":
			s.barDrag = scrollbarDrag{}
			return true, true
		}
		return true, false
	}
	if in.Kind == "axis" {
		return false, false // the wheel scrolls the scroller under the bar
	}
	bar, g, ok := scrollbarBar{}, scrollbarGeom{}, false
	if s.inside {
		bar, g, ok = r.barAt(in.X, in.Y)
	}
	if s.barHover != bar {
		s.barHover = bar
		changed = true
	}
	if !ok || in.Kind != "press" || in.Button != pointerPrimary {
		return ok && in.Kind == "press", changed
	}
	r.cancelScrolls(r.lookup(bar.id))
	at, lo, hi := in.X, g.thumb.X, g.thumb.X+g.thumb.W
	if bar.vertical {
		at, lo, hi = in.Y, g.thumb.Y, g.thumb.Y+g.thumb.H
	}
	cur := s.scroll[bar.id]
	pos := cur.W
	if bar.vertical {
		pos = cur.H
	}
	if at >= lo && at < hi {
		s.barDrag = scrollbarDrag{bar: bar, from: at, scroll: pos}
		return true, true
	}
	// Page toward the press, animated.
	n := resultByID(r.output.Tree, bar.id)
	a := r.scrollAxesFor(bar.id)
	m, view := &a.x, n.Content.W
	if bar.vertical {
		m, view = &a.y, n.Content.H
	}
	page := math.Max(scrollLine, 0.9*view)
	if at < lo {
		page = -page
	}
	at2 := in.Time
	if at2.IsZero() {
		at2 = time.Now()
	}
	m.ScrollTo(math.Max(0, math.Min(g.span, m.Target()+page)), at2)
	r.stepAxes(bar.id, a, at2, scrollMax(n))
	return true, true
}
