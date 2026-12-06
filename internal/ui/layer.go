package ui

import (
	"fmt"

	"bnema.dev/nefergui/internal/layout"
)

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
	if debugDiagnostics {
		focusableIgnored(f, "layer", options)
	}
	// Only app layers count, so internal layers never shift app identities.
	index := f.appLayers
	f.appLayers++
	if e.hasKey {
		f.reuseLayer(e, func(id *identity) bool { return !id.internal && id.explicit && id.key == e.key })
	} else {
		f.reuseLayer(e, func(id *identity) bool { return !id.internal && !id.explicit && id.position == index })
	}
	if e.identity == nil {
		i := &identity{parent: f.root.identity, typ: "layer", position: index, layer: true}
		if e.hasKey {
			i.explicit, i.key, i.position, i.typ = true, e.key, 0, ""
		}
		i.path = identityPath(i)
		e.identity = i
	}
	if e.hasKey && debugDiagnostics {
		for _, l := range f.layers {
			if l.hasKey && l.layerKind == layerApp && l.key == e.key {
				f.diagnostics = append(f.diagnostics, fmt.Sprintf("duplicate layer key %q", e.key))
				break
			}
		}
	}
	return f.addLayer(e)
}

// layerKind tells app layers from the internal layers of components.
type layerKind uint8

const (
	layerApp layerKind = iota
	layerMenu
	layerDialog
	layerTooltip
)

// internalLayer adds a component-owned layer. Its identity is keyed by key in
// a namespace separate from app layer keys and from other kinds; owner is the
// component element that opened it.
func (f *Frame) internalLayer(kind layerKind, key string, owner *element) (Node, LayerEvent) {
	return f.internalLayerSub(kind, 0, key, owner)
}

// internalLayerSub is internalLayer with a sub-namespace byte inside kind.
// The identity key is kind, sub, then key; matching never allocates.
func (f *Frame) internalLayerSub(kind layerKind, sub byte, key string, owner *element) (Node, LayerEvent) {
	if !f.active {
		panic("nefergui: Layer outside frame")
	}
	if f.root == nil {
		panic("nefergui: Layer before Root")
	}
	e := f.arena.newElement()
	e.typ, e.layer, e.parent, e.layerKind, e.opener = "layer", true, f.root, kind, owner
	match := func(id *identity) bool {
		return id.internal && len(id.key) == len(key)+2 && id.key[0] == byte(kind) && id.key[1] == sub && id.key[2:] == key
	}
	if debugDiagnostics {
		for _, l := range f.layers {
			if l.layerKind == kind && l.identity != nil && match(l.identity) {
				f.diagnostics = append(f.diagnostics, fmt.Sprintf("duplicate internal layer key %q", key))
				break
			}
		}
	}
	f.reuseLayer(e, match)
	if e.identity == nil {
		i := &identity{parent: f.root.identity, key: string([]byte{byte(kind), sub}) + key, layer: true, internal: true}
		i.path = identityPath(i)
		e.identity = i
	}
	return f.addLayer(e)
}

// reuseLayer takes the identity of the matching trailing layer of the
// previous root.
func (f *Frame) reuseLayer(e *element, match func(*identity) bool) {
	prev := f.root.prev
	if prev == nil {
		return
	}
	for i := len(prev.children) - 1; i >= 0 && prev.children[i].layer; i-- {
		old := prev.children[i]
		if id := old.identity; id != nil && id.parent == f.root.identity && match(id) {
			e.identity, e.prev = id, old
			return
		}
	}
}

func (f *Frame) addLayer(e *element) (Node, LayerEvent) {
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
// viewport. to must be laid out before the node: in the root, an earlier
// layer, or an earlier sibling in the same layer. A to node from another frame
// is ignored; when to is not found the node goes to the viewport origin,
// ignoring side and gap. Anchor replaces a previous Rect.
func (n Node) Anchor(to Node, side Side, gap float64) Node {
	if !n.anchorable() || !to.valid() || to.frame != n.frame {
		return n
	}
	n.element.anchor = layout.Anchor{ID: idKey(to.element.identity), Side: side, Gap: gap}
	n.element.hasAnchor, n.element.hasRect = true, false
	return n
}

// AnchorPoint places the node, a direct child of a Layer, on side of the
// logical point x, y in viewport coordinates, with the same flip and clamp
// rules as Anchor.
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

// visibleLayers returns the committed layers that are laid out (not
// display:none) and hold at least one laid-out child, in call order. Only
// these take part in dismissal. Tooltip layers never do. The slice is runtime scratch storage, valid until the
// next call.
func (r *runtime) visibleLayers() []*element {
	r.layerScratch = r.layerScratch[:0]
	if r.committed == nil {
		return nil
	}
	children := r.committed.children
	first := len(children)
	for first > 0 && children[first-1].layer {
		first--
	}
	for _, l := range children[first:] {
		if l.layerKind == layerTooltip {
			continue
		}
		if res := resultByID(r.output.Tree, idKey(l.identity)); res != nil && len(res.Children) > 0 {
			r.layerScratch = append(r.layerScratch, l)
		}
	}
	return r.layerScratch
}

// dismissOnPress queues "dismiss" for every visible layer above the one
// holding hit. A press on (or inside) the anchor target of a layer's direct
// child counts as a press in that layer, so an opener never dismisses its own
// menu. It reports whether anything was queued.
func (r *runtime) dismissOnPress(hit *element) bool {
	layers := r.visibleLayers()
	if len(layers) == 0 {
		return false
	}
	k := -1
	for e := hit; e != nil; e = e.parent {
		if e.layer {
			for i, l := range layers {
				if l == e {
					k = i
				}
			}
			break
		}
	}
	owner := interactive(hit)
	for j, l := range layers {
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
	for _, l := range layers[k+1:] {
		r.pending = append(r.pending, inputEvent{Target: l.identity, Kind: "dismiss"})
	}
	return k+1 < len(layers)
}

// topLayer is the topmost visible layer, or nil.
func (r *runtime) topLayer() *element {
	if layers := r.visibleLayers(); len(layers) > 0 {
		return layers[len(layers)-1]
	}
	return nil
}
