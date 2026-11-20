package ui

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

// TabPanel is keyed by value, so each tab's subtree keeps its own state.
// An author Key option overrides the value key.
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

// tabStop reports whether Tab traversal reaches e: the selected tab, or the
// first enabled tab when no enabled sibling is selected (roving tab stop).
func tabStop(e *element) bool {
	if e.checked {
		return true
	}
	var first *element
	selected := false
	enabledTabs(e, func(c *element) bool {
		if first == nil {
			first = c
		}
		if c.checked {
			selected = true
			return false
		}
		return true
	})
	return !selected && first == e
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
