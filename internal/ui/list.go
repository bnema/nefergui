package ui

import "fmt"

// selectOp is the selection operation of a "select" inputEvent, routed to a
// selection container (List, and later VirtualList, Tree and Table) and
// applied while the container builds.
type selectOp uint8

const (
	opSet          selectOp = iota + 1 // select only the item
	opToggle                           // flip the item (single mode: set)
	opRange                            // anchor to item in visible order (single mode or no anchor: set)
	opLead                             // move the lead only
	opAll                              // select every visible item
	opActivate                         // Enter or double click
	opToggleBranch                     // expand or collapse a tree branch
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
	var ev ListEvent
	var rev uint64
	if sel != nil {
		rev = sel.rev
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
			box.applySelect(sel, in)
		}
	}
	ev.changed = sel != nil && sel.rev != rev
	return box, ev
}

func (n Node) applySelect(sel *Selection, in inputEvent) {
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
		order := n.listOrder()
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

// listOrder returns the values of the list's committed items that are laid
// out and enabled, in order.
func (n Node) listOrder() []string {
	prev := n.element.prev
	if prev == nil {
		return nil
	}
	order := make([]string, 0, len(prev.children))
	for _, c := range prev.children {
		if c.typ == "listitem" && !c.disabled && resultByID(n.frame.layout.Tree, idKey(c.identity)) != nil {
			order = append(order, c.value)
		}
	}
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
