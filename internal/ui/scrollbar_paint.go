package ui

import (
	"math"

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

// virtualTotal returns count·rowHeight of the virtual body scrolled by e, or
// 0 when e is not one.
func (r *runtime) virtualTotal(e *element) float64 {
	for _, v := range r.frame.virtuals {
		if v.scroll == e {
			total, _ := virtualExtent(v.count, v.rowHeight)
			return total
		}
	}
	return 0
}

// scrollbarCommands appends the overlay bars of scroller e to dst.
func (r *runtime) scrollbarCommands(dst []layout.Command, e *element, n *layout.Result) []layout.Command {
	s := e.computed.Style
	thumbColor, track := s.ScrollbarThumb, s.ScrollbarTrack
	hot := false // widened on hover or drag: see scrollbar interaction
	if s.ScrollbarColorAuto {
		thumbColor, track = s.Color, css.Color{}
		thumbColor.A *= scrollbarThumbA
		if hot {
			thumbColor.A = s.Color.A * scrollbarThumbHotA
		}
	}
	base := layout.Command{ID: n.ID, Op: "rect", Opacity: math.Min(1, math.Max(0, s.Opacity))}
	total := r.virtualTotal(e)
	for _, vertical := range [2]bool{true, false} {
		t := 0.0
		if vertical {
			t = total
		}
		g, ok := scrollbarAxis(n, s, vertical, t, hot)
		if !ok {
			continue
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
		c.Rect, c.Color, c.Radii = g.thumb, thumbColor, radii
		dst = append(dst, c)
	}
	return dst
}
