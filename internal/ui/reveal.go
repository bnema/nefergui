package ui

import "math"

// revealOffset returns the scroll offset that brings the item [start, end)
// into the viewport [offset, offset+view) along one axis, moving as little as
// possible. All positions are in content coordinates. An item above the
// viewport, or larger than it, aligns its start; an item below aligns its
// end. The result is clamped to [0, maxOffset].
func revealOffset(offset, view, start, end, maxOffset float64) float64 {
	next := offset
	if start < offset {
		next = start
	} else if end > offset+view {
		next = end - view
	}
	return math.Max(0, math.Min(next, math.Max(0, maxOffset)))
}
