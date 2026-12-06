package ui

import "bnema.dev/nefergui/internal/layout"

// Tabs is a tablist row; put Tab controls in it and a TabPanel next to it.
func (n Node) Tabs(options ...ContainerOption) Node { return n.child("tabs", "tablist", options) }

// Tab selects value into *selected when activated. Changed is true only when
// the selection differs.
func (n Node) Tab(label, value string, selected *string, options ...ButtonOption) ChangeEvent {
	child := n.buttonLike("tab", "tab", label, options)
	if child.valid() && selected != nil {
		child.element.checked = *selected == value
		if activated(child) && *selected != value {
			*selected = value
			child.element.checked = true
			return ChangeEvent{true}
		}
	}
	return ChangeEvent{}
}

// TabPanel is keyed by value, so panels for different values never share
// identities. Only the shown panel is built: a hidden panel's control state
// (caret, undo history, Number draft) is dropped, so keep values in the app
// model. The value key shares the sibling key space (a sibling Key("general")
// collides with TabPanel("general")); an author Key option replaces it.
func (n Node) TabPanel(value string, options ...ContainerOption) Node {
	return childPreset(n, "tabpanel", "tabpanel", value, true, "", options)
}

// enabledTabs calls visit for each enabled sibling tab of e in order until
// visit returns false.
func enabledTabs(e *element, visit func(*element) bool) {
	if e.parent == nil {
		return
	}
	for _, c := range e.parent.children {
		if c.typ == "tab" && !c.disabled && !visit(c) {
			return
		}
	}
}

// tabStop reports whether Tab traversal reaches e. Among the enabled,
// laid-out sibling tabs the stop is the focused tab, else the selected one,
// else the first (roving tab stop).
func (r *runtime) tabStop(e *element) bool {
	return r.rovingTabStop(e, resultByID) == e
}

func (r *runtime) rovingTabStop(e *element, find func(*layout.Result, string) *layout.Result) *element {
	var first, checked, focused *element
	enabledTabs(e, func(c *element) bool {
		if find(r.output.Tree, idKey(c.identity)) == nil {
			return true
		}
		if first == nil {
			first = c
		}
		if checked == nil && c.checked {
			checked = c
		}
		if c.identity.same(r.state.focus) {
			focused = c
		}
		return true
	})
	switch {
	case focused != nil:
		return focused
	case checked != nil:
		return checked
	}
	return first
}

// tabSibling resolves arrow, Home and End on a focused tab to the enabled,
// laid-out sibling tab, wrapping. It returns nil for other keys.
func (r *runtime) tabSibling(e *element, name string) *element {
	switch name {
	case "left", "right", "up", "down", "home", "end":
	default:
		return nil
	}
	var tabs [64]*element
	list := tabs[:0]
	at := -1
	enabledTabs(e, func(c *element) bool {
		if resultByID(r.output.Tree, idKey(c.identity)) == nil {
			return true
		}
		if c == e {
			at = len(list)
		}
		list = append(list, c)
		return true
	})
	if len(list) == 0 || at < 0 {
		return e
	}
	switch name {
	case "home":
		return list[0]
	case "end":
		return list[len(list)-1]
	case "left", "up":
		return list[(at-1+len(list))%len(list)]
	}
	return list[(at+1)%len(list)]
}
