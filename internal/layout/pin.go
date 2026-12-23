package layout

import "bnema.dev/nefergui/internal/css"

// pinRows keeps the pinned first child of each row of a horizontally scrolled
// virtual body at its unscrolled x, and cuts the later children at its right
// edge. n is the scroller, whose first child holds the rows. It does not
// allocate.
func pinRows(n *Node, r *Result) {
	if len(n.Children) == 0 || len(r.Children) == 0 {
		return
	}
	rows, placed := n.Children[0], r.Children[0]
	j := 0
	for _, row := range rows.Children {
		// Layout keeps the node order and omits hidden nodes.
		if row == nil || j >= len(placed.Children) || placed.Children[j].ID != row.ID {
			continue
		}
		res := placed.Children[j]
		j++
		if row.ViewportW || len(row.Children) == 0 || len(res.Children) == 0 {
			continue
		}
		first, pinned := row.Children[0], res.Children[0]
		if first == nil || !first.Pinned || pinned.ID != first.ID {
			continue
		}
		// Only a flex row has siblings beside the pinned box.
		if s := style(row); s.Display != css.KeywordFlex || s.FlexDirection == css.KeywordColumn {
			continue
		}
		shift(pinned, r.ScrollX, 0)
		pinned.PinX = r.ScrollX
		edge := coord(pinned.Border.X + pinned.Border.W)
		for _, sibling := range res.Children[1:] {
			cut(sibling, edge)
		}
	}
}

// offFlowGap separates an OffFlow node from its container, so that no
// viewport over the container reaches it.
const offFlowGap = 1 << 16

// holdBlocks moves the ViewportW children of a horizontally scrolled virtual
// body back to their unscrolled x. It does not allocate.
func holdBlocks(n *Node, r *Result) {
	if len(n.Children) == 0 || len(r.Children) == 0 {
		return
	}
	body, placed := n.Children[0], r.Children[0]
	j := 0
	for _, child := range body.Children {
		if child == nil || j >= len(placed.Children) || placed.Children[j].ID != child.ID {
			continue
		}
		if child.ViewportW {
			shift(placed.Children[j], r.ScrollX, 0)
		}
		j++
	}
}

// cutsDeeper reports whether child needs a cut clip inside its parent r.
func cutsDeeper(r, child *Result) bool {
	return child.Cut && (!r.Cut || child.CutX > r.CutX)
}

// CutClip is the clip that hides what r has left of CutX.
func CutClip(r *Result) Rect { return Rect{r.CutX, -limit, 2 * limit, 2 * limit} }

// cut hides the part of r's subtree left of x, the node itself included. A
// tighter cut of a nested pinned list stays.
func cut(r *Result, x float64) {
	if !r.Cut || x > r.CutX {
		r.Cut, r.CutX = true, x
	}
	for _, child := range r.Children {
		cut(child, x)
	}
}
