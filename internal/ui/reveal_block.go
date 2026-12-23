package ui

import (
	"math"
	"slices"

	"bnema.dev/nefergui/internal/layout"
)

// revealBlockTries bounds the frames one RevealBlock stays pending: one to
// build the block, the rest for heights measured on the way.
const revealBlockTries = 8

// RevealBlock scrolls the list vertically, as little as needed, until the
// element keyed key inside the block keyed block shows entirely in the list's
// viewport, or its top when it is taller than the viewport. key is matched as
// by FocusWithin. The scroll is applied without animation once a frame has
// laid the element out, and shows in the next frame; a block that is not built
// is scrolled near first, and the element then ends at the edge of the viewport
// it came from. The request follows the element while block heights
// are measured and ends when it shows, after a few frames at most. A newer
// call replaces it, and ScrollTo, ScrollBy, DragScroll, the user scrolling or
// another list Key drops it. It does nothing for a block the list does not
// have. A key the block does not hold ends the request; a block that is not
// built has been scrolled near by then. Call it on an event, not on every
// frame: it stops a scroll in progress.
func (r Rows) RevealBlock(block, key string) {
	if !r.box.valid() || r.box.frame.owner == nil {
		return
	}
	f := r.box.frame
	rt, id := f.owner, idKey(r.box.element.identity)
	rt.mu.Lock()
	defer rt.mu.Unlock()
	blocks := r.remap.next.blocks
	known := false
	if blocks != nil && key != "" {
		_, known = blocks.index[block]
	}
	if !known {
		delete(rt.blockReveals, id)
		return
	}
	// The newer call wins over a scroll asked earlier in this frame.
	f.scrollReqs = slices.DeleteFunc(f.scrollReqs, func(q scrollRequest) bool { return q.id == id })
	if rt.blockReveals == nil {
		rt.blockReveals = make(map[string]blockReveal)
	}
	rt.blockReveals[id] = blockReveal{list: r.box.element.identity, block: block, key: key}
}

// dropBlockReveal forgets the RevealBlock of list id: something else chose
// where to look. Call it with r.mu held.
func (r *runtime) dropBlockReveal(id string) { delete(r.blockReveals, id) }

// revealBlocks moves the lists with a pending RevealBlock, using the committed
// layout, and reports whether another frame is needed. Call it with r.mu held,
// after the committed offsets sync with the layout.
func (r *runtime) revealBlocks(refs []virtualRef) (wake bool) {
	for id, q := range r.blockReveals {
		var list *element
		for _, v := range refs {
			if v.scroll.identity.same(q.list) {
				list = v.scroll
				break
			}
		}
		moved, done := false, true
		if list != nil {
			moved, done = r.revealBlock(id, list, &q)
		}
		q.tries++
		if done || q.tries >= revealBlockTries {
			delete(r.blockReveals, id)
		} else {
			r.blockReveals[id] = q
		}
		wake = wake || moved || !done && q.tries < revealBlockTries
	}
	return wake
}

// revealBlock scrolls list towards the element of q. done reports that the
// element shows, or never will.
func (r *runtime) revealBlock(id string, list *element, q *blockReveal) (moved, done bool) {
	n := r.outputIndex.find(r.output.Tree, id)
	m := list.vm
	if n == nil || m.blocks == nil || len(list.children) == 0 {
		return false, true
	}
	k, ok := m.blocks.index[q.block]
	if !ok {
		return false, true
	}
	cur := r.state.scroll[id]
	// Strict: a sliver left hidden would show in VisibleHeight.
	o, eps := m.offset(cur.H), 0.01
	var block *element
	for _, c := range list.children[0].children {
		if c.typ == "vlblock" && c.key == q.block {
			block = c
			break
		}
	}
	to, up := m.blockTop(k), true // bring a block that is not built near
	if block == nil {
		if q.side == 0 {
			q.side = 1
			if to < o {
				q.side = -1
			}
		}
	} else {
		var target *layout.Result
		for _, c := range block.children {
			if e := r.keyedLayoutElement(c, q.key); e != nil {
				target = r.outputIndex.find(r.output.Tree, idKey(e.identity))
				break
			}
		}
		box := r.outputIndex.find(r.output.Tree, idKey(block.identity))
		if box == nil || target == nil {
			return false, true
		}
		top := m.blockTop(k) + target.Border.Y - (box.Border.Y - box.Margin.Top)
		bottom, view := top+target.Border.H, m.viewport
		tall := target.Border.H > view+eps
		shows := !tall && top >= o-eps && bottom <= o+view+eps || tall && math.Abs(top-o) <= eps
		switch {
		case shows && q.side == 0:
			r.stopY(id, cur.H)
			return false, true
		case tall || q.side < 0 || q.side == 0 && top < o:
			to = top
		default:
			to, up = bottom-view, false
		}
	}
	// Round to the device pixel that hides nothing of the element.
	scale := r.scale
	if scale <= 0 {
		scale = 1
	}
	s := m.scroll(to) * scale
	if up {
		s = math.Floor(s + 1e-6)
	} else {
		s = math.Ceil(s - 1e-6)
	}
	s = math.Max(0, math.Min(s/scale, scrollMax(n).H))
	if moved = math.Abs(s-cur.H) > 1e-6; !moved && block != nil {
		r.stopY(id, cur.H)
		return false, true // as close as the list goes
	}
	cur.H = s
	r.setScroll(id, cur) // also stops a motion and a ScrollTo
	return moved, false
}

// stopY ends a motion, or a ScrollTo, that would carry a revealed element away.
func (r *runtime) stopY(id string, at float64) {
	if a := r.state.motion[id]; a != nil && (a.y.Active() || a.y.aiming) {
		a.y.SetPos(at)
	}
}
