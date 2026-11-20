package ui

import "bnema.dev/nefergui/internal/layout"

// Side selects where an anchored node goes relative to its anchor.
type Side = layout.Side

const (
	SideBelow = layout.SideBelow
	SideAbove = layout.SideAbove
	SideRight = layout.SideRight
	SideLeft  = layout.SideLeft
)

// LayerEvent is an immutable snapshot of one layer's input for the frame.
type LayerEvent struct{ dismissed bool }

// Dismissed reports a press outside the layer (and outside the layers above
// it and its opener) or Escape while it is the topmost layer.
func (e LayerEvent) Dismissed() bool { return e.dismissed }

// Layer adds an overlay plane covering the viewport above the root content.
// Layers paint after the root, in call order, and hit-test first; empty layer
// areas pass input through. Children are positioned like a Stack: use Rect,
// Anchor or AnchorPoint.
func (f *Frame) Layer(options ...ContainerOption) (Node, LayerEvent) {
	if !f.active {
		panic("nefergui: Layer outside frame")
	}
	if f.root == nil {
		panic("nefergui: Layer before Root")
	}
	e := f.arena.newElement()
	e.typ, e.layer, e.parent = "layer", true, f.root
	applyContainer(e, options)
	index := len(f.layers)
	if prev := f.root.prev; prev != nil {
		for _, old := range prev.children {
			id := old.identity
			if !old.layer || id == nil || id.parent != f.root.identity {
				continue
			}
			if (e.hasKey && id.explicit && id.key == e.key) || (!e.hasKey && !id.explicit && id.position == index) {
				e.identity, e.prev = id, old
				break
			}
		}
	}
	if e.identity == nil {
		i := &identity{parent: f.root.identity, typ: "layer", position: index, layer: true}
		if e.hasKey {
			i.explicit, i.key, i.position, i.typ = true, e.key, 0, ""
		}
		i.path = identityPath(i)
		e.identity = i
	}
	f.layers = append(f.layers, e)
	f.compute(e)
	f.deliver(e)
	var ev LayerEvent
	for _, in := range e.events {
		if in.Kind == "dismiss" {
			ev.dismissed = true
		}
	}
	return Node{f, e, f.generation}, ev
}

// Anchor places the node, a direct child of a Layer, on side of the border
// box of to, gap logical pixels away. It flips to the opposite side when that
// side has more room and the node would overflow, then clamps to the
// viewport. A to node from another frame is ignored; when to is not laid out
// the node goes to the viewport origin. Anchor replaces a previous Rect.
func (n Node) Anchor(to Node, side Side, gap float64) Node {
	if !n.anchorable() || !to.valid() || to.frame != n.frame {
		return n
	}
	n.element.anchor = layout.Anchor{ID: idKey(to.element.identity), Side: side, Gap: gap}
	n.element.hasAnchor, n.element.hasRect = true, false
	return n
}

// AnchorPoint places the node, a direct child of a Layer, on side of the
// logical point x, y, with the same flip and clamp rules as Anchor.
func (n Node) AnchorPoint(x, y float64, side Side) Node {
	if !n.anchorable() {
		return n
	}
	n.element.anchor = layout.Anchor{X: x, Y: y, Point: true, Side: side}
	n.element.hasAnchor, n.element.hasRect = true, false
	return n
}

func (n Node) anchorable() bool {
	if !n.check() {
		return false
	}
	if p := n.element.parent; p == nil || !p.layer {
		if debugDiagnostics {
			n.frame.diagnostics = append(n.frame.diagnostics, "Anchor used on a node whose parent is not a Layer")
		}
		return false
	}
	return true
}

// committedLayer returns the committed layer at index i (call order), or nil.
func (r *runtime) committedLayer(i int) *element {
	if r.committed == nil {
		return nil
	}
	children := r.committed.children
	n := 0
	for n < len(children) && children[len(children)-1-n].layer {
		n++
	}
	if i < 0 || i >= n {
		return nil
	}
	return children[len(children)-n+i]
}

// dismissOnPress queues "dismiss" for every committed layer above the one
// holding hit. A press on (or inside) the anchor target of a layer's direct
// child counts as a press in that layer, so an opener never dismisses its own
// menu. It reports whether anything was queued.
func (r *runtime) dismissOnPress(hit *element) bool {
	k := -1
	for e := hit; e != nil; e = e.parent {
		if e.layer {
			for i := 0; r.committedLayer(i) != nil; i++ {
				if r.committedLayer(i) == e {
					k = i
				}
			}
			break
		}
	}
	owner := interactive(hit)
	for j := 0; ; j++ {
		l := r.committedLayer(j)
		if l == nil {
			break
		}
		for _, c := range l.children {
			if !c.hasAnchor || c.anchor.Point {
				continue
			}
			for a := owner; a != nil; a = a.parent {
				if idKey(a.identity) == c.anchor.ID {
					k = max(k, j)
				}
			}
		}
	}
	queued := false
	for j := k + 1; r.committedLayer(j) != nil; j++ {
		r.pending = append(r.pending, inputEvent{Target: r.committedLayer(j).identity, Kind: "dismiss"})
		queued = true
	}
	return queued
}

// topLayer is the topmost committed layer, or nil.
func (r *runtime) topLayer() *element {
	if r.committed == nil || len(r.committed.children) == 0 {
		return nil
	}
	if last := r.committed.children[len(r.committed.children)-1]; last.layer {
		return last
	}
	return nil
}
