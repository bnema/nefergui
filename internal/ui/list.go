package ui

import (
	"fmt"
	"slices"

	"bnema.dev/nefergui/internal/layout"
)

// selectOp is the selection operation of a "select" inputEvent, routed to a
// selection container (List, and later VirtualList, Tree and Table) and
// applied while the container builds.
type selectOp uint8

const (
	opSet      selectOp = iota + 1 // select only the item
	opToggle                       // flip the item (single mode: set)
	opRange                        // anchor to item in visible order (single mode or no anchor: set)
	opLead                         // move the lead only
	opAll                          // select every visible item
	opActivate                     // Enter or double click
)

// pressOp maps the modifiers held at press time to a click operation.
func pressOp(shift, ctrl bool) selectOp {
	switch {
	case shift:
		return opRange
	case ctrl:
		return opToggle
	}
	return opSet
}

// selectContainer returns the selection container owning item e, or nil when
// e is not a selection item directly inside its container.
func selectContainer(e *element) *element {
	if e == nil || e.parent == nil {
		return nil
	}
	if e.typ == "listitem" && e.parent.typ == "list" {
		return e.parent
	}
	if e.typ == "treerow" {
		return treeOf(e.parent)
	}
	if p := e.parent; p.typ == "vlcontent" && p.parent != nil && (e.typ == "vlrow" && p.parent.typ == "virtuallist" || e.typ == "tablerow" && p.parent.typ == "tablebody") {
		return p.parent
	}
	return nil
}

// ListEvent reports what happened to a List this frame.
type ListEvent struct {
	changed      bool
	activated    string
	hasActivated bool
}

// Changed reports that the selection changed.
func (e ListEvent) Changed() bool { return e.changed }

// Activated returns the item activated by Enter or a double click.
func (e ListEvent) Activated() (string, bool) { return e.activated, e.hasActivated }

// List adds a focusable list box whose ListItem children select into sel:
// click selects one item, Ctrl+click toggles it and Shift+click selects the
// range from the anchor in visible order (single mode: always one item). A
// nil sel selects nothing, but Activated still reports.
func (n Node) List(sel *Selection, options ...ContainerOption) (Node, ListEvent) {
	box := childOf(n, "list", "listbox", options)
	if !box.valid() {
		return box, ListEvent{}
	}
	box.element.listSel = sel
	return box, box.selectEvents(sel)
}

// selectEvents applies the "select" and "select-key" events of a value
// selection container (List, Tree) to sel.
func (box Node) selectEvents(sel *Selection) ListEvent {
	var ev ListEvent
	var rev uint64
	if sel != nil {
		rev = sel.rev
	}
	// The committed order does not change during this build: compute it once.
	var order []string
	for _, in := range box.element.events {
		if sel != nil && (in.Kind == "select-key" || in.Kind == "select" && in.Op == opRange) {
			order = box.listOrder()
			break
		}
	}
	for _, in := range box.element.events {
		if in.Kind != "select" {
			continue
		}
		if in.Op == opActivate {
			ev.activated, ev.hasActivated = in.Text, true
			continue
		}
		if sel != nil {
			applySelect(sel, in, order)
		}
	}
	for _, in := range box.element.events {
		if in.Kind != "select-key" || sel == nil {
			continue
		}
		lead, hasLead := sel.Lead()
		op, target, ok := selectKey(order, lead, hasLead, sel.Multiple, in.Text, in.Shift, in.Ctrl, in.Index)
		if !ok {
			continue
		}
		switch op {
		case opActivate:
			ev.activated, ev.hasActivated = target, true
		case opAll:
			lead, hasLead := sel.lead, sel.hasLead
			sel.selectRange(order, 0, len(order)-1)
			sel.lead, sel.hasLead = lead, hasLead
		default:
			applySelect(sel, inputEvent{Op: op, Text: target}, order)
			if l, _ := sel.Lead(); l != lead || !hasLead {
				box.frame.reveals = append(box.frame.reveals, reveal{box.element, l})
			}
		}
	}
	ev.changed = sel != nil && sel.rev != rev
	return ev
}

// applySelect applies a select operation; order is the container's
// listOrder, read by range selection.
func applySelect(sel *Selection, in inputEvent, order []string) {
	switch in.Op {
	case opSet:
		sel.Set(in.Text)
	case opToggle:
		sel.Toggle(in.Text)
	case opLead:
		sel.moveLead(in.Text)
	case opRange:
		if !sel.Multiple || !sel.hasAnchor {
			sel.Set(in.Text)
			return
		}
		from, to := -1, -1
		for i, v := range order {
			if v == sel.anchor {
				from = i
			}
			if v == in.Text {
				to = i
			}
		}
		if from < 0 || to < 0 {
			sel.Set(in.Text)
			return
		}
		sel.selectRange(order, from, to)
	}
}

// listOrder returns the values of the container's committed items that are
// laid out and enabled, in visible order: the listitem children of a list,
// or the depth-first treerows of a tree.
func (n Node) listOrder() []string {
	prev := n.element.prev
	if prev == nil {
		return nil
	}
	tree := n.frame.layout.Tree
	order := make([]string, 0, len(prev.children))
	var visit func(e *element)
	visit = func(e *element) {
		for _, c := range e.children {
			switch {
			case c.typ == "listitem" && prev.typ == "list", c.typ == "treerow" && prev.typ == "tree":
				if !c.disabled && n.frame.owner.frameIndex.find(tree, idKey(c.identity)) != nil {
					order = append(order, c.value)
				}
			case prev.typ == "tree" && (c.typ == "treeitem" || c.typ == "treegroup"):
				visit(c)
			}
		}
	}
	visit(prev)
	return order
}

// ListItem adds an option of a List, keyed by value; it holds arbitrary
// content. Outside a List it is inert.
func (n Node) ListItem(value string, options ...ItemOption) Node {
	if !n.check() {
		return Node{}
	}
	item := childPreset(n, "listitem", "option", value, true, "", options)
	item.element.value = value
	if n.element.typ != "list" {
		if debugDiagnostics {
			n.frame.diagnostics = append(n.frame.diagnostics, fmt.Sprintf("ListItem %q outside a List is inert", value))
		}
		return item
	}
	if sel := n.element.listSel; sel != nil {
		item.element.checked = sel.Has(value)
	}
	return item
}

// selectKeyName reports keys a focused selection container takes. Tab and
// unmodified letters are left to traversal and shortcuts.
func selectKeyName(name string, ctrl bool) bool {
	switch name {
	case "up", "down", "home", "end", "page_up", "page_down", "space", "return", "kp_enter":
		return true
	case "a":
		return ctrl
	}
	return false
}

// pageRows is the number of rows of container c that fit its viewport: the
// nearest scrollable ancestor-or-self, measured with its first laid-out row.
// It is at least 1.
func (r *runtime) pageRows(c *element) int {
	var row float64
	if c.typ == "tree" { // measure a row, not a whole subtree
		if lead := findFirst(c); lead != nil {
			if n := r.outputIndex.find(r.output.Tree, idKey(lead.identity)); n != nil {
				row = n.Border.H
			}
		}
	}
	for _, ch := range c.children {
		if row > 0 {
			break
		}
		if n := r.outputIndex.find(r.output.Tree, idKey(ch.identity)); n != nil && n.Border.H > 0 {
			row = n.Border.H
			break
		}
	}
	view := 0.0
	for e := c; e != nil && !e.layer; e = e.parent {
		n := r.outputIndex.find(r.output.Tree, idKey(e.identity))
		if e == c && n != nil {
			view = n.Content.H
		}
		if scrollable(e, n) {
			view = n.Clip.H
			break
		}
	}
	if row <= 0 || view < row {
		return 1
	}
	return int(view / row)
}

// selectKey resolves a navigation key against order, the visible enabled
// item values, and the current lead. It returns the operation and its target;
// ok is false when the key does nothing. Value containers (List, Tree) share
// it.
func selectKey(order []string, lead string, hasLead, multiple bool, name string, shift, ctrl bool, page int) (op selectOp, target string, ok bool) {
	if len(order) == 0 {
		return 0, "", false
	}
	idx := -1
	if hasLead {
		idx = slices.Index(order, lead)
	}
	last := len(order) - 1
	switch name {
	case "space":
		if !hasLead {
			return 0, "", false
		}
		if ctrl && multiple {
			return opToggle, lead, true
		}
		return opSet, lead, true
	case "return", "kp_enter":
		if !hasLead {
			return 0, "", false
		}
		return opActivate, lead, true
	case "a":
		if !ctrl || !multiple {
			return 0, "", false
		}
		return opAll, "", true
	}
	next := idx
	switch name {
	case "down", "page_down":
		step := 1
		if name == "page_down" {
			step = max(page, 1)
		}
		if idx < 0 {
			next = 0
		} else {
			next = min(idx+step, last)
		}
	case "up", "page_up":
		step := 1
		if name == "page_up" {
			step = max(page, 1)
		}
		if idx < 0 {
			next = last
		} else {
			next = max(idx-step, 0)
		}
	case "home":
		next = 0
	case "end":
		next = last
	default:
		return 0, "", false
	}
	switch {
	case multiple && shift:
		return opRange, order[next], true
	case multiple && ctrl:
		return opLead, order[next], true
	}
	return opSet, order[next], true
}

// reveal asks the post-layout pass to scroll the lead item of a selection
// container into its nearest scrollable ancestor-or-self.
type reveal struct {
	container *element
	lead      string
}

// findItem returns the selectable item of container c holding value v: a
// listitem child of a list, or a treerow anywhere under a tree.
func findItem(c *element, v string) *element {
	for _, ch := range c.children {
		switch {
		case ch.typ == "listitem" && c.typ == "list", ch.typ == "treerow":
			if ch.value == v {
				return ch
			}
		case ch.typ == "treeitem" || ch.typ == "treegroup":
			if found := findItem(ch, v); found != nil {
				return found
			}
		}
	}
	return nil
}

// scrollReveals scrolls each moved lead into view and reports whether any
// scroll offset changed, so the caller re-lays out once.
func (r *runtime) scrollReveals(reveals []reveal, out *layout.Output) bool {
	moved := false
	for _, rv := range reveals {
		var item *layout.Result
		if c := findItem(rv.container, rv.lead); c != nil {
			item = resultByID(out.Tree, idKey(c.identity))
		}
		if item == nil {
			continue
		}
		for e := rv.container; e != nil && !e.layer; e = e.parent {
			id := idKey(e.identity)
			n := resultByID(out.Tree, id)
			if !scrollable(e, n) {
				continue
			}
			old := r.state.scroll[id]
			next := old
			start := item.Border.Y - n.Clip.Y + old.H
			next.H = revealOffset(old.H, n.Clip.H, start, start+item.Border.H, n.ContentSize.H-n.Content.H)
			if next != old {
				if r.state.scroll == nil {
					r.state.scroll = make(map[string]layout.Size)
				}
				r.state.scroll[id] = next
				moved = true
			}
			break
		}
	}
	return moved
}
