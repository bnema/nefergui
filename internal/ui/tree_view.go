package ui

import "fmt"

// TreeEvent reports what happened to a Tree this frame.
type TreeEvent struct{ ListEvent }

// BranchEvent reports what happened to a TreeBranch this frame.
type BranchEvent struct{ toggled bool }

// Toggled reports that the user asked to expand or collapse the branch. The
// application flips its expanded state.
func (e BranchEvent) Toggled() bool { return e.toggled }

// treeOf returns the tree owning e, a tree, treeitem or treegroup, or nil.
func treeOf(e *element) *element {
	for p := e; p != nil; p = p.parent {
		switch p.typ {
		case "tree":
			return p
		case "treeitem", "treegroup":
		default:
			return nil
		}
	}
	return nil
}

// Tree adds a focusable tree whose TreeItem and TreeBranch descendants
// select into sel with the List gestures, in depth-first visible order. A nil
// sel selects nothing, but Activated still reports.
func (n Node) Tree(sel *Selection, options ...ContainerOption) (Node, TreeEvent) {
	box := childOf(n, "tree", "tree", options)
	if !box.valid() {
		return box, TreeEvent{}
	}
	box.element.listSel = sel
	ev := TreeEvent{box.selectEvents(sel)}
	for _, in := range box.element.events {
		if in.Kind == "select-key" && (in.Text == "left" || in.Text == "right") && sel != nil {
			box.treeArrow(sel, in.Text == "right", &ev)
		}
	}
	return box, ev
}

// treeArrow applies Right or Left to the lead row of the committed tree:
// Right expands a collapsed branch or moves to its first child, Left
// collapses an expanded branch or moves to the parent row. Shift and Ctrl do
// the same.
func (box Node) treeArrow(sel *Selection, right bool, ev *TreeEvent) {
	lead, ok := sel.Lead()
	prev := box.element.prev
	if !ok || prev == nil {
		return
	}
	row := findItem(prev, lead)
	if row == nil || row.parent == nil || row.disabled {
		return
	}
	item := row.parent
	var toggle, group *element
	for _, c := range row.children {
		if c.typ == "treetoggle" {
			toggle = c
		}
	}
	for _, c := range item.children {
		if c.typ == "treegroup" {
			group = c
		}
	}
	expanded := toggle != nil && toggle.expanded
	var target *element
	switch {
	case right && toggle != nil && !expanded, !right && expanded:
		box.element.branchToggle, box.element.hasToggle = lead, true
		return
	case right && group != nil:
		target = findFirst(group)
	case !right && item.parent != nil && item.parent.typ == "treegroup" && item.parent.parent != nil:
		for _, c := range item.parent.parent.children {
			if c.typ == "treerow" {
				target = c
			}
		}
	}
	if target == nil || target.disabled {
		return
	}
	rev := sel.rev
	sel.Set(target.value)
	ev.changed = ev.changed || sel.rev != rev
	box.frame.reveals = append(box.frame.reveals, reveal{box.element, target.value})
}

// findFirst returns the first treerow under e, depth first.
func findFirst(e *element) *element {
	for _, c := range e.children {
		if c.typ == "treerow" {
			return c
		}
		if c.typ == "treeitem" || c.typ == "treegroup" {
			if r := findFirst(c); r != nil {
				return r
			}
		}
	}
	return nil
}

// TreeItem adds a leaf of a Tree or a branch group, keyed by value and
// labelled label. Outside a Tree it is inert.
func (n Node) TreeItem(label, value string, options ...ItemOption) {
	n.treeNode(label, value, false, false, options)
}

// TreeBranch adds a branch keyed by value with a chevron that reports
// Toggled. When expanded it returns the group to add children to; when
// collapsed the children are not shown and it returns a detached group that
// keeps calls harmless (skip building them: `if expanded`).
func (n Node) TreeBranch(label, value string, expanded bool, options ...ItemOption) (Node, BranchEvent) {
	return n.treeNode(label, value, true, expanded, options)
}

func (n Node) treeNode(label, value string, branch, expanded bool, options []ItemOption) (Node, BranchEvent) {
	if !n.check() {
		return Node{}, BranchEvent{}
	}
	item := childPreset[ItemOption](n, "treeitem", "treeitem", value, true, "", nil)
	row := childOf(item, "treerow", "", options)
	row.element.value = value
	tree := treeOf(n.element)
	if tree == nil {
		if debugDiagnostics && !n.inert() {
			n.frame.diagnostics = append(n.frame.diagnostics, fmt.Sprintf("tree item %q outside a Tree is inert", value))
		}
	} else if sel := tree.listSel; sel != nil {
		row.element.checked = sel.Has(value)
	}
	var ev BranchEvent
	if branch {
		toggle := childOf(row, "treetoggle", "", []PressOption{Disabled(row.element.disabled)})
		toggle.element.expanded = expanded
		for _, in := range toggle.element.events {
			if in.Kind == "activate" {
				ev.toggled = true
			}
		}
		if tree != nil && tree.hasToggle && tree.branchToggle == value && !row.element.disabled {
			ev.toggled = true
		}
	}
	row.Text(label)
	if !branch {
		return Node{}, ev
	}
	if !expanded {
		return detached(n.frame, "treegroup"), ev
	}
	return item.child("treegroup", "group", nil), ev
}

// inert reports whether n sits in a detached subtree.
func (n Node) inert() bool {
	for p := n.element; p != nil; p = p.parent {
		if p.identity == inertIdentity {
			return true
		}
	}
	return false
}

// inertIdentity marks detached nodes. It is shared and never mutated.
var inertIdentity = &identity{typ: "inert", path: "inert"}

// detached returns a usable element of type typ that is never laid out or
// routed to: its only cost is the arena element. It returns Node{} outside an
// active frame.
func detached(f *Frame, typ string) Node {
	if f == nil || !f.active {
		return Node{}
	}
	e := f.arena.newElement()
	e.typ, e.identity = typ, inertIdentity
	return Node{f, e, f.generation}
}
