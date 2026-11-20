package ui

import "time"

// tooltipDelay is how long the pointer rests on a control before its
// tooltip shows.
const tooltipDelay = 500 * time.Millisecond

// TooltipOption is the concrete type of Tooltip. It belongs to every option
// family. Exported only so the root facade can return it.
type TooltipOption struct{ text string }

func (o TooltipOption) container(e *element)   { e.tooltip = o.text }
func (o TooltipOption) button(e *element)      { e.tooltip = o.text }
func (o TooltipOption) edit(e *element)        { e.tooltip = o.text }
func (o TooltipOption) valueOption(e *element) { e.tooltip = o.text }
func (o TooltipOption) press(e *element)       { e.tooltip = o.text }
func (o TooltipOption) heading(e *element)     { e.tooltip = o.text }
func (o TooltipOption) menu(e *element)        { e.tooltip = o.text }
func (o TooltipOption) item(e *element)        { e.tooltip = o.text }

// Tooltip shows text below the element after the pointer rests on it, or on
// a descendant, for 500 ms. A press hides it until the pointer leaves. The
// tooltip never takes input.
func Tooltip(text string) TooltipOption { return TooltipOption{text} }

// tipOwner is the nearest committed ancestor-or-self of id with a tooltip.
func (r *runtime) tipOwner(id *identity) *identity {
	if id == nil {
		return nil
	}
	for e := r.lookup(idKey(id)); e != nil; e = e.parent {
		if e.tooltip != "" {
			return e.identity
		}
	}
	return nil
}

// hoverChanged runs when the hover target changed. The tooltip delay
// restarts only when the tooltip owner changed, so moving within an owner
// keeps its tooltip, and a hidden tooltip is forgotten once the pointer left
// its owner.
func (r *runtime) hoverChanged(at time.Time) {
	owner := r.tipOwner(r.state.hover)
	if !owner.same(r.state.tipOwner) {
		r.state.tipOwner, r.state.hoverSince = owner, at
	}
	if r.state.tipHidden != nil && !owner.same(r.state.tipHidden) {
		r.state.tipHidden = nil
	}
}

// buildTooltip adds the tooltip layer, last of the frame, for the hovered
// element's owner once the delay passed, or asks for a frame at that time.
func (f *Frame) buildTooltip() {
	owner := f.state.tipOwner
	if !f.hasTooltip || owner == nil || f.state.hover == nil || f.root == nil || owner.same(f.state.tipHidden) {
		return
	}
	e := findPath(f.root, owner.path)
	for i := len(f.layers) - 1; e == nil && i >= 0; i-- {
		e = findPath(f.layers[i], owner.path)
	}
	if e == nil || e.tooltip == "" {
		return
	}
	if due := f.state.hoverSince.Add(tooltipDelay); f.now.Before(due) {
		f.wakeAt(due)
		return
	}
	layer, _ := f.internalLayer(layerTooltip, "tooltip", e)
	tip := layer.child("tooltip", "tooltip", nil)
	tip.Anchor(Node{f, e, f.generation}, SideBelow, 6)
	tip.Text(e.tooltip)
}

// findPath is the element under e whose identity path is path, or nil.
func findPath(e *element, path string) *element {
	if e == nil {
		return nil
	}
	if e.identity != nil && e.identity.path == path {
		return e
	}
	for _, c := range e.children {
		if found := findPath(c, path); found != nil {
			return found
		}
	}
	return nil
}
