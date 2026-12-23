package ui

import (
	"math"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/layout"
)

// revealMarginEm is the room, in ems of the revealed text, RevealText leaves
// past the character on the side it scrolls towards, at most a quarter of the
// visible width.
const revealMarginEm = 4

// blockReveal is a pending Rows.RevealBlock.
type blockReveal struct {
	list       *identity
	block, key string
	tries      int
	side       int // where a block that was not built was: -1 above, 1 below
}

// textReveal is a pending Rows.RevealText.
type textReveal struct {
	list        *identity
	row, offset int
}

// RevealText scrolls the list horizontally, as little as needed, so that the
// character at byte offset of row is visible: between the row's pinned box, or
// the left edge of the viewport, and its right edge, with a margin on the side
// it scrolls towards. row and offset are those of TextHit: the offset counts
// in the texts marked with TextOffset, and one past them means their end. The
// request is applied in the frame that lays the row out, so a row a ScrollTo
// is still approaching is revealed when it is built; until then a newer call
// replaces it, and horizontal scrolling by the user drops it. The vertical
// scroll is not affected. It does nothing on a list without overflow-x auto or
// scroll, for a row out of range and for a row without marked text.
func (r Rows) RevealText(row, offset int) {
	if !r.box.valid() || r.box.frame.owner == nil {
		return
	}
	rt, id := r.box.frame.owner, idKey(r.box.element.identity)
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if row < 0 || row >= r.count {
		delete(rt.textReveals, id)
		return
	}
	if rt.textReveals == nil {
		rt.textReveals = make(map[string]textReveal)
	}
	rt.textReveals[id] = textReveal{list: r.box.element.identity, row: row, offset: max(0, offset)}
}

// revealTexts applies the pending reveals whose row out lays out, and drops
// those of lists this frame did not build. It reports whether an offset
// changed, so the layout must run again. Call it with r.mu held, after
// widenVirtualLists.
func (r *runtime) revealTexts(refs []virtualRef, out *layout.Output) (changed bool) {
	for id, q := range r.textReveals {
		var list *element
		count := 0
		for _, v := range refs {
			if v.scroll.identity.same(q.list) {
				list, count = v.scroll, v.count
				break
			}
		}
		if list == nil || !scrollsRowsX(list) || q.row >= count {
			delete(r.textReveals, id)
			continue
		}
		n := resultByID(out.Tree, id)
		if n == nil || len(n.Children) == 0 || len(list.children) == 0 {
			continue
		}
		content := list.children[0]
		next := 0
		for _, row := range content.children {
			if row.typ != "vlrow" || row.index != q.row {
				continue
			}
			if res := childResult(n.Children[0], row, &next); res != nil {
				// The content may be about to widen to a row just measured.
				limit := math.Max(n.ContentSize.W, content.minW) - n.Content.W
				changed = r.revealText(id, n, row, res, q.offset, limit) || changed
				delete(r.textReveals, id)
			}
			break
		}
	}
	return changed
}

// childResult returns the layout of e among the children of n, searching from
// *next and advancing it past the match. Layout keeps the element order and
// omits hidden elements, so a caller walking all children stays linear.
func childResult(n *layout.Result, e *element, next *int) *layout.Result {
	id := idKey(e.identity)
	for i := *next; i < len(n.Children); i++ {
		if n.Children[i].ID == id {
			*next = i + 1
			return n.Children[i]
		}
	}
	return nil
}

// textPiece is the marked text holding a byte offset, or the nearest one.
type textPiece struct {
	e      *element
	n      *layout.Result
	offset int // within the piece's text
}

// find searches the marked texts under e, laid out as n, for offset: the one
// holding it, else the end of the last one before it, else the start of the
// first one after it.
func (p *textPiece) find(e *element, n *layout.Result, offset int) {
	if e.typ == "text" {
		if !e.hasTextBase || len(n.Lines) == 0 && e.text != "" {
			return
		}
		at := max(0, min(offset-e.textBase, len(e.text)))
		rank := func(base, size int) (class, distance int) {
			switch {
			case offset >= base && offset < base+size:
				return 0, 0
			case offset >= base+size:
				return 1, offset - base - size
			}
			return 2, base - offset
		}
		class, distance := rank(e.textBase, len(e.text))
		if p.e != nil {
			if c, d := rank(p.e.textBase, len(p.e.text)); c < class || c == class && d <= distance {
				return
			}
		}
		p.e, p.n, p.offset = e, n, at
		return
	}
	next := 0
	for _, child := range e.children {
		if res := childResult(n, child, &next); res != nil {
			p.find(child, res, offset)
		}
	}
}

// revealText moves the horizontal offset of list n so that the character at
// offset of row, laid out as res, shows.
func (r *runtime) revealText(id string, n *layout.Result, row *element, res *layout.Result, offset int, limit float64) bool {
	// Positions are relative to the viewport's left edge at offset 0.
	pin := 0.0
	var pinned *element
	if s := row.computed.Style; len(row.children) > 0 && len(res.Children) > 0 && row.children[0].pinned &&
		s.Display == css.KeywordFlex && s.FlexDirection != css.KeywordColumn {
		if box := res.Children[0]; box.ID == idKey(row.children[0].identity) {
			pinned = row.children[0]
			pin = math.Max(0, box.Border.X-box.PinX+box.Border.W+n.ScrollX-n.Content.X)
		}
	}
	var piece textPiece
	next := 0
	for _, child := range row.children {
		if c := childResult(res, child, &next); c != nil && child != pinned {
			piece.find(child, c, offset)
		}
	}
	view := n.Content.W
	if piece.e == nil || pin >= view {
		return false
	}
	left, right := layout.CharSpan(piece.n, piece.e.text, textAlign(piece.e), piece.offset)
	left, right = left+n.ScrollX-n.Content.X, right+n.ScrollX-n.Content.X
	size := piece.e.computed.Style.FontSize.Value
	if size <= 0 {
		size = 16
	}
	margin := math.Min(revealMarginEm*size, (view-pin)/4)
	cur := r.state.scroll[id]
	to := cur.W
	switch {
	case left < cur.W+pin-0.5:
		to = left - pin - margin
		if right+margin <= view {
			to = 0
		}
	case right > cur.W+view+0.5:
		// A character wider than the room shows its start.
		to = math.Min(right-view+margin, left-pin)
	}
	to = math.Max(0, math.Min(r.snapScroll(to), limit))
	// A horizontal motion would carry the character away, also when it shows
	// already. A vertical one keeps going.
	a := r.state.motion[id]
	if to == cur.W {
		if a != nil {
			a.x.SetPos(cur.W)
		}
		return false
	}
	cur.W = to
	if r.state.scroll == nil {
		r.state.scroll = make(map[string]layout.Size)
	}
	r.state.scroll[id] = cur
	if a != nil {
		a.x.SetPos(to)
	}
	return true
}
