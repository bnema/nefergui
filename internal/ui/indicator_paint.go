package ui

import (
	"math"
	"slices"
	"time"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/layout"
)

// paintIndicators adds checkbox, radio and switch indicators and slider and
// progress tracks after layout. They sit in the room the UA sheet reserves
// (checkbox, radio and switch padding-left, slider and progress
// padding-bottom), are sized from font-size and colored from accent-color and
// color, so author CSS drives them like any other paint.
func (r *runtime) paintIndicators(root *element, out *layout.Output) {
	r.paintCmds, r.deferred = r.paintCmds[:0], r.deferred[:0]
	r.paintResults.reset()
	var visit func(*element)
	visit = func(e *element) {
		if e == nil {
			return
		}
		if e.typ == "cells" && e.computed != nil {
			if n := r.paintResults.find(out.Tree, idKey(e.identity)); n != nil {
				r.deferPaint(e, n, r.cellCommands(r.paintCmds, e, n))
			}
		}
		if e.typ == "treetoggle" && e.computed != nil {
			id := idKey(e.identity)
			if n := r.paintResults.find(out.Tree, id); n != nil {
				r.deferPaint(e, n, chevronCommands(r.paintCmds, e, n, e.computed.Style))
			}
		}
		if e.typ == "sortindicator" && e.sortDir != 0 && e.computed != nil {
			id := idKey(e.identity)
			if n := r.paintResults.find(out.Tree, id); n != nil {
				r.deferPaint(e, n, sortCommands(r.paintCmds, e, n, e.computed.Style))
			}
		}
		if (e.typ == "checkbox" || e.typ == "radio" || e.typ == "slider" || e.typ == "switch" || e.typ == "progress") && e.computed != nil {
			id := idKey(e.identity)
			if n := r.paintResults.find(out.Tree, id); n != nil {
				if e.typ == "progress" {
					commands := progressCommands(e, n, e.computed.Style, r.frame.now)
					insertOwnCommands(out, id, commands)
					if e.indeterminate && len(commands) > 0 {
						// Animate only while painted: display:none has no result,
						// and no bottom padding paints no rail.
						r.frame.wakeAt(r.frame.now.Add(progressFrame))
					}
				} else {
					insertOwnCommands(out, id, indicatorCommands(e, n, e.computed.Style))
				}
			}
		}
		if scrollStyled(e) && e.computed.Style.ScrollbarWidth != css.KeywordNone {
			if n := r.paintResults.find(out.Tree, idKey(e.identity)); scrollable(e, n) {
				r.deferPaintAfter(e, n, r.scrollbarCommands(r.paintCmds, e, n))
			}
		}
		for _, child := range e.children {
			visit(child)
		}
	}
	visit(root)
	r.insertDeferred(root, out)
}

// deferredPaint is a run of r.paintCmds waiting for its slot in the display.
type deferredPaint struct {
	e          *element
	start, end int
	at         int  // display index; -1 drops the run
	after      bool // goes right after the element's clip-pop (overlay paint)
}

// paintSpan locates an element's own commands in the display list; -1 means
// none.
type paintSpan struct{ first, end, push, pop int }

// deferPaint records commands appended to r.paintCmds for e, inserted by
// insertDeferred once the display list is final. A run of a node cut by a
// pinned sibling gets its own cut clip: its slot may lie outside the node's.
func (r *runtime) deferPaint(e *element, n *layout.Result, commands []layout.Command) {
	start := len(r.paintCmds)
	if len(commands) < start {
		return // defensive: callers append to r.paintCmds; a shorter slice would drop earlier runs
	}
	if n.Cut && len(commands) > start {
		commands = slices.Insert(commands, start, layout.Command{Op: "clip-push", Rect: layout.CutClip(n)})
		commands = append(commands, layout.Command{Op: "clip-pop"})
	}
	r.paintCmds = commands
	if len(commands) > start {
		r.deferred = append(r.deferred, deferredPaint{e: e, start: start, end: len(commands)})
	}
}

// deferPaintAfter is deferPaint for overlays painted over e's clipped
// content: after its clip-pop, before later siblings, inside ancestor clips.
// A culled e, with no clip in the display list, paints nothing.
func (r *runtime) deferPaintAfter(e *element, n *layout.Result, commands []layout.Command) {
	before := len(r.deferred)
	r.deferPaint(e, n, commands)
	if len(r.deferred) > before {
		r.deferred[before].after = true
	}
}

// insertDeferred inserts every deferred run in one pass. An element with
// commands of its own gets them like insertOwnCommands; one without goes
// before the first command of an element later in tree order (a later
// sibling subtree of it or of an ancestor) or an ancestor's clip-pop, so it
// stays inside its ancestors' clips. The cost is linear in the display list
// and the tree, and steady frames reuse every buffer.
func (r *runtime) insertDeferred(root *element, out *layout.Output) {
	if len(r.deferred) == 0 {
		return
	}
	slots := false // some run needs the tree-order index
	for _, d := range r.deferred {
		slots = slots || !d.after
	}
	if slots {
		r.indexPaint(root, out)
	}
	size := 0
	r.clipPopsAfter(out)
	for k := range r.deferred {
		d := &r.deferred[k]
		if !d.after {
			d.at = r.paintSlot(d.e, len(out.Display))
		}
		if d.at >= 0 {
			size += d.end - d.start
		}
	}
	r.insertRuns(out, size)
}

// clipPopsAfter sets the slot of every overlay run to the index after its
// element's clip-pop, or -1, in one scan of the display list.
func (r *runtime) clipPopsAfter(out *layout.Output) {
	for k := range r.deferred {
		if r.deferred[k].after {
			r.deferred[k].at = -1
		}
	}
	for i := range out.Display {
		c := &out.Display[i]
		if c.Op != "clip-pop" {
			continue
		}
		for k := range r.deferred {
			if d := &r.deferred[k]; d.after && idKey(d.e.identity) == c.ID {
				d.at = i + 1
			}
		}
	}
}

// indexPaint fills r.paintIndex and the subtree firsts for paintSlot.
func (r *runtime) indexPaint(root *element, out *layout.Output) {
	if r.paintIndex == nil {
		r.paintIndex = make(map[string]paintSpan)
	}
	clear(r.paintIndex)
	cut := -1 // the outermost cut clip-push (no ID) before the next node's commands
	for i, c := range out.Display {
		if c.ID == "" && c.Op == "clip-push" {
			if cut < 0 {
				cut = i
			}
			continue
		}
		sp, ok := r.paintIndex[c.ID]
		if !ok {
			sp = paintSpan{first: i, end: -1, push: -1, pop: -1}
			if cut >= 0 {
				sp.first = cut
			}
		}
		cut = -1
		switch c.Op {
		case "clip-push":
			if sp.push < 0 {
				sp.push = i
			}
		case "clip-pop":
			sp.pop = i
		}
		if sp.push < 0 {
			sp.end = i + 1
		}
		r.paintIndex[c.ID] = sp
	}
	r.subtreeFirst(root)
}

// insertRuns moves the deferred runs, size commands in all, to their slots.
func (r *runtime) insertRuns(out *layout.Output, size int) {
	slices.SortStableFunc(r.deferred, func(a, b deferredPaint) int { return a.at - b.at })
	// Grow once, then move the tail backwards, dropping each run at its slot.
	n := len(out.Display)
	out.Display = slices.Grow(out.Display, size)[:n+size]
	dst, src := len(out.Display), n
	for k := len(r.deferred) - 1; k >= 0; k-- {
		d := r.deferred[k]
		if d.at < 0 {
			break // dropped runs sort first
		}
		moved := src - d.at
		dst -= moved
		copy(out.Display[dst:], out.Display[d.at:src])
		src = d.at
		dst -= d.end - d.start
		copy(out.Display[dst:], r.paintCmds[d.start:d.end])
	}
}

// subtreeFirst stores in e.paintFirst the first display index of a command
// of e or a descendant, or -1, and returns it.
func (r *runtime) subtreeFirst(e *element) int {
	first := -1
	if sp, ok := r.paintIndex[idKey(e.identity)]; ok {
		first = sp.first
	}
	for _, c := range e.children {
		if f := r.subtreeFirst(c); f >= 0 && (first < 0 || f < first) {
			first = f
		}
	}
	e.paintFirst = first
	return first
}

// paintSlot returns the display index the commands of e go to.
func (r *runtime) paintSlot(e *element, end int) int {
	if sp, ok := r.paintIndex[idKey(e.identity)]; ok {
		if sp.push >= 0 {
			return sp.push
		}
		return sp.end
	}
	for a := e; a.parent != nil; a = a.parent {
		p := a.parent
		after := false
		for _, c := range p.children {
			if after && c.paintFirst >= 0 {
				return c.paintFirst
			}
			after = after || c == a
		}
		if sp, ok := r.paintIndex[idKey(p.identity)]; ok && sp.pop >= 0 {
			return sp.pop
		}
	}
	return end
}

// chevronCommands paints the disclosure triangle of a tree branch, centered
// in the content box: pointing right when collapsed, down when expanded. The
// renderer paints rectangles, so the triangle is stacked one-pixel strips,
// appended to dst.
func chevronCommands(dst []layout.Command, e *element, n *layout.Result, s *css.Style) []layout.Command {
	size := math.Floor(math.Min(n.Content.W, n.Content.H) / 2)
	if size < 2 {
		return dst
	}
	half := math.Floor(size / 2)
	cx := n.Content.X + math.Floor((n.Content.W-size)/2)
	cy := n.Content.Y + math.Floor((n.Content.H-size)/2)
	base := layout.Command{ID: n.ID, Op: "rect", Color: s.Color, Opacity: math.Min(1, math.Max(0, s.Opacity))}
	commands := dst
	for k := 0.0; k <= half; k++ {
		cmd := base
		length := size - 2*k
		if length <= 0 {
			break
		}
		if e.expanded { // rows shrinking downwards
			cmd.Rect = layout.Rect{X: cx + k, Y: cy + half/2 + k, W: length, H: 1}
		} else { // columns shrinking rightwards
			cmd.Rect = layout.Rect{X: cx + half/2 + k, Y: cy + k, W: 1, H: length}
		}
		commands = append(commands, cmd)
	}
	return commands
}

// sortCommands paints the sort direction of a table column, centered in the
// content box: a triangle pointing up when ascending, down when descending,
// nothing when unsorted. It appends 1px rows to dst.
func sortCommands(dst []layout.Command, e *element, n *layout.Result, s *css.Style) []layout.Command {
	if e.sortDir == 0 {
		return dst
	}
	size := math.Floor(math.Min(n.Content.W, n.Content.H) / 2)
	if size < 2 {
		return dst
	}
	half := math.Floor(size / 2)
	cx := n.Content.X + math.Floor((n.Content.W-size)/2)
	cy := n.Content.Y + math.Floor((n.Content.H-size)/2) + half/2
	base := layout.Command{ID: n.ID, Op: "rect", Color: s.Color, Opacity: math.Min(1, math.Max(0, s.Opacity))}
	commands := dst
	for k := 0.0; k <= half; k++ {
		length := size - 2*k
		if length <= 0 {
			break
		}
		cmd := base
		y := cy + k // descending: rows shrinking downwards
		if e.sortDir == 1 {
			y = cy + half - k // ascending: rows shrinking upwards
		}
		cmd.Rect = layout.Rect{X: cx + k, Y: y, W: length, H: 1}
		commands = append(commands, cmd)
	}
	return commands
}

// indicatorCommands returns the paint for one control. The indicator is one
// em square (16px when font-size is unset).
func indicatorCommands(e *element, n *layout.Result, s *css.Style) []layout.Command {
	size := s.FontSize.Value
	if size <= 0 {
		size = 16
	}
	base := layout.Command{ID: n.ID, Opacity: math.Min(1, math.Max(0, s.Opacity))}
	muted := s.Color
	muted.A *= 0.45
	if e.typ == "slider" {
		return sliderCommands(e, n, base, size, s.AccentColor, muted)
	}
	if e.typ == "switch" {
		return switchCommands(e, n, base, size, s.AccentColor, muted)
	}
	// Center the box in the reserved left padding, and vertically on the
	// content box so it lines up with the label.
	left := n.Border.X + n.BorderWidths.Left
	x := left + math.Max(0, (n.Padding.Left-size)/2)
	y := n.Content.Y + (n.Content.H-size)/2
	box := layout.Rect{X: x, Y: y, W: size, H: size}
	radius := size * 0.2
	if e.typ == "radio" {
		radius = size / 2
	}
	radii := [4]float64{radius, radius, radius, radius}
	if !e.checked {
		w := math.Max(1, math.Round(size/10))
		cmd := base
		// The renderer multiplies side alpha by Color alpha: keep Color opaque
		// so the sides carry the muted alpha once.
		opaque := muted
		opaque.A = 1
		cmd.Op, cmd.Rect, cmd.Radii, cmd.Color = "border", box, radii, opaque
		cmd.Widths = layout.Edges{Top: w, Right: w, Bottom: w, Left: w}
		cmd.Colors = css.ColorSides{Top: muted, Right: muted, Bottom: muted, Left: muted}
		return []layout.Command{cmd}
	}
	fill := base
	fill.Op, fill.Rect, fill.Radii, fill.Color = "rect", box, radii, s.AccentColor
	// A contrasting inner mark: a dot for radios, a smaller square for
	// checkboxes (the renderer paints rounded boxes, not glyph paths).
	inner := size * 0.4
	if e.typ == "checkbox" {
		inner = size * 0.5
	}
	mark := base
	markRadius := inner / 2
	if e.typ == "checkbox" {
		markRadius = inner * 0.2
	}
	mark.Op, mark.Color = "rect", css.Color{R: 1, G: 1, B: 1, A: 1}
	mark.Rect = layout.Rect{X: x + (size-inner)/2, Y: y + (size-inner)/2, W: inner, H: inner}
	mark.Radii = [4]float64{markRadius, markRadius, markRadius, markRadius}
	return []layout.Command{fill, mark}
}

// sliderCommands paints the track under the label, in the reserved bottom
// padding, across the content width the pointer maps to. The filled part and
// the thumb follow the value fraction.
func sliderCommands(e *element, n *layout.Result, base layout.Command, size float64, accent, muted css.Color) []layout.Command {
	// Without reserved bottom padding there is no room: paint nothing rather
	// than outside the control's box.
	band := n.Padding.Bottom
	if band <= 0 {
		return nil
	}
	centerY := n.Content.Y + n.Content.H + band/2
	trackH := math.Max(2, math.Round(size/4))
	track := layout.Rect{X: n.Content.X, Y: centerY - trackH/2, W: n.Content.W, H: trackH}
	radii := [4]float64{trackH / 2, trackH / 2, trackH / 2, trackH / 2}
	rail := base
	rail.Op, rail.Rect, rail.Radii, rail.Color = "rect", track, radii, muted
	commands := []layout.Command{rail}
	if e.fraction < 0 {
		return commands
	}
	x := track.X + e.fraction*track.W
	if filled := x - track.X; filled > 0 {
		fill := base
		fill.Op, fill.Radii, fill.Color = "rect", radii, accent
		fill.Rect = layout.Rect{X: track.X, Y: track.Y, W: filled, H: track.H}
		commands = append(commands, fill)
	}
	d := math.Min(size, band)
	thumb := base
	thumb.Op, thumb.Color = "rect", accent
	thumb.Rect = layout.Rect{X: x - d/2, Y: centerY - d/2, W: d, H: d}
	thumb.Radii = [4]float64{d / 2, d / 2, d / 2, d / 2}
	return append(commands, thumb)
}

// insertOwnCommands places padding paint after the element's box paint and
// before its content: at its clip-push when it clips (the clip is the content
// box, which would hide the padding), otherwise after its last command.
func insertOwnCommands(out *layout.Output, id string, commands []layout.Command) {
	at := -1
	for i := range out.Display {
		if out.Display[i].ID != id {
			continue
		}
		if out.Display[i].Op == "clip-push" {
			at = i
			break
		}
		at = i + 1
	}
	insertAt(out, at, commands)
}

// insertClippedCommands places content decorations inside the element's clip,
// after its text and before its clip-pop. Editors always clip.
func insertClippedCommands(out *layout.Output, id string, commands []layout.Command) {
	for i := range out.Display {
		if out.Display[i].ID == id && out.Display[i].Op == "clip-pop" {
			insertAt(out, i, commands)
			return
		}
	}
}
func insertAt(out *layout.Output, at int, commands []layout.Command) {
	if at < 0 || len(commands) == 0 {
		return
	}
	out.Display = slices.Insert(out.Display, at, commands...)
}

// switchCommands paints a 2em x 1em track at the left of the reserved padding
// with a 0.75em thumb at the left (off) or right (on).
func switchCommands(e *element, n *layout.Result, base layout.Command, size float64, accent, muted css.Color) []layout.Command {
	x := n.Border.X + n.BorderWidths.Left
	y := n.Content.Y + (n.Content.H-size)/2
	track := layout.Rect{X: x, Y: y, W: 2 * size, H: size}
	r := size / 2
	radii := [4]float64{r, r, r, r}
	rail := base
	if e.checked {
		rail.Op, rail.Rect, rail.Radii, rail.Color = "rect", track, radii, accent
	} else {
		w := math.Max(1, math.Round(size/10))
		// Keep Color opaque so the sides carry the muted alpha once.
		opaque := muted
		opaque.A = 1
		rail.Op, rail.Rect, rail.Radii, rail.Color = "border", track, radii, opaque
		rail.Widths = layout.Edges{Top: w, Right: w, Bottom: w, Left: w}
		rail.Colors = css.ColorSides{Top: muted, Right: muted, Bottom: muted, Left: muted}
	}
	d, inset := size*0.75, size*0.125
	thumb := base
	thumb.Op, thumb.Color = "rect", muted
	thumbX := x + inset
	if e.checked {
		thumbX = x + track.W - inset - d
		thumb.Color = css.Color{R: 1, G: 1, B: 1, A: 1}
	}
	thumb.Rect = layout.Rect{X: thumbX, Y: y + inset, W: d, H: d}
	thumb.Radii = [4]float64{d / 2, d / 2, d / 2, d / 2}
	return []layout.Command{rail, thumb}
}

const (
	progressFrame  = 16 * time.Millisecond
	progressPeriod = 1500 * time.Millisecond
)

// progressCommands paints the rail across the content width in the bottom
// padding and the fill: fraction x rail, or a moving 30% segment.
func progressCommands(e *element, n *layout.Result, s *css.Style, now time.Time) []layout.Command {
	band := n.Padding.Bottom
	if band <= 0 {
		return nil
	}
	size := s.FontSize.Value
	if size <= 0 {
		size = 16
	}
	base := layout.Command{ID: n.ID, Opacity: math.Min(1, math.Max(0, s.Opacity))}
	h := math.Min(band, size*0.375)
	track := layout.Rect{X: n.Content.X, Y: n.Content.Y + n.Content.H + (band-h)/2, W: n.Content.W, H: h}
	radii := [4]float64{h / 2, h / 2, h / 2, h / 2}
	railColor := s.Color
	railColor.A *= 0.2
	rail := base
	rail.Op, rail.Rect, rail.Radii, rail.Color = "rect", track, radii, railColor
	start, end := 0.0, e.fraction
	if e.indeterminate {
		phase := float64(now.UnixNano()%int64(progressPeriod)) / float64(progressPeriod)
		start = phase*1.3 - 0.3
		end = math.Min(1, start+0.3)
		start = math.Max(0, start)
	}
	if end <= start || track.W <= 0 {
		return []layout.Command{rail}
	}
	fill := base
	fill.Op, fill.Radii, fill.Color = "rect", radii, s.AccentColor
	fill.Rect = layout.Rect{X: track.X + start*track.W, Y: track.Y, W: (end - start) * track.W, H: track.H}
	return []layout.Command{rail, fill}
}
