package ui

import (
	"math"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/layout"
)

// scrollsRowsX reports whether e is a VirtualList styled to scroll its rows
// horizontally.
func scrollsRowsX(e *element) bool {
	if e.typ != "virtuallist" || e.computed == nil {
		return false
	}
	k := e.computed.Style.OverflowX
	return k == css.KeywordAuto || k == css.KeywordScroll
}

// widenVirtualLists records, for each list that scrolls horizontally, the
// width its content needs for the widest row built so far, and reports whether
// the content must be laid out again at a larger width. It does not allocate.
func widenVirtualLists(refs []virtualRef, out *layout.Output) (changed bool) {
	for _, v := range refs {
		list := v.scroll
		if !scrollsRowsX(list) || len(list.children) == 0 {
			continue
		}
		n := resultByID(out.Tree, idKey(list.identity))
		if n == nil || len(n.Children) == 0 {
			continue
		}
		content, rows := list.children[0], n.Children[0]
		insets := rows.Padding.Left + rows.Padding.Right + rows.BorderWidths.Left + rows.BorderWidths.Right
		next := 0
		for _, row := range rows.Children {
			// Blocks take the viewport's width, whatever they hold.
			if list.bstate != nil {
				if e := contentChild(content, row.ID, &next); e == nil || e.typ == "vlblock" {
					continue
				}
			}
			w := overflowWidth(row)
			total := w + row.Margin.Left + row.Margin.Right + insets
			// A row that fits says nothing: it is stretched to the width it has.
			// A row with its own width may be wider than the content.
			if w > row.Border.W+0.01 || total > rows.Border.W+0.01 {
				list.widest = math.Max(list.widest, total)
			}
		}
		// Layout caps widths: a width it was already asked for is all it gives.
		if list.widest > rows.Border.W+0.01 && list.widest > content.minW {
			content.minW, changed = list.widest, true
		}
	}
	return changed
}

// contentChild is the child of content with layout ID id, searching from *next;
// layout keeps the element order.
func contentChild(content *element, id string, next *int) *element {
	for i := *next; i < len(content.children); i++ {
		if idKey(content.children[i].identity) == id {
			*next = i + 1
			return content.children[i]
		}
	}
	return nil
}

// overflowWidth is the width from n's left border edge to the right end of
// what n paints: its box, or the content that overflows it (nowrap text, items
// that do not shrink) with the insets that follow it. A node that clips
// horizontally ends at its box.
func overflowWidth(n *layout.Result) float64 {
	w := n.Border.W
	// A node clipping only vertically has an unbounded horizontal clip.
	if n.Clipped && n.Clip.W <= n.Content.W || n.Kind == layout.Image {
		return w
	}
	right := n.Padding.Right + n.BorderWidths.Right
	w = math.Max(w, n.Content.X-n.Border.X+n.ContentSize.W+right)
	for _, c := range n.Children {
		// A pinned box counts where it is without the scroll offset.
		w = math.Max(w, c.Border.X-c.PinX-n.Border.X+overflowWidth(c)+c.Margin.Right+right)
	}
	return w
}
