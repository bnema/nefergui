package ui

import (
	"math"

	"bnema.dev/nefergui/internal/layout"
)

// ItemEvent is an immutable snapshot of one menu item's input for the frame.
type ItemEvent struct{ activated bool }

// Activated reports a click on the item, or Enter/Space while it is
// highlighted. Activation closes the whole menu.
func (e ItemEvent) Activated() bool { return e.activated }

// Menu is a frame-scoped handle to an open menu panel. Do not retain it
// between frames. The zero Menu ignores every call.
type Menu struct {
	frame      *Frame
	panel      *element
	st         *widgetState // state of this menu level
	root       *widgetState // state of the outermost menu of the chain
	open       *bool        // Open option of the root trigger, or nil
	generation uint64
}

// MenuButton adds a button that opens a menu below it. It returns the menu
// and true while the menu is open; add items to it in the same frame.
func (n Node) MenuButton(label string, options ...MenuOption) (Menu, bool) {
	var stack [8]ContainerOption
	opts := stack[:0]
	var open *bool
	for _, o := range options {
		switch o := o.(type) {
		case ContainerOption:
			opts = append(opts, o)
		case OpenOption:
			open = o.p
		}
	}
	child := n.child("menubutton", "button", opts)
	if !child.valid() {
		return Menu{}, false
	}
	e := child.element
	for _, o := range options {
		if _, common := o.(ContainerOption); !common {
			o.menu(e)
		}
	}
	f := child.frame
	f.compute(e) // disabled is set by control-only options
	child.Text(label)
	st := f.widget(e)
	if open != nil && *open != st.open {
		if *open {
			st.open = true
		} else {
			closeMenu(st)
		}
	}
	if e.disabled {
		closeMenu(st)
	} else {
		for _, in := range e.events {
			if in.Kind != "activate" {
				continue
			}
			if st.open {
				closeMenu(st)
			} else {
				st.open, st.keyOpened = true, in.Text == "key"
			}
		}
	}
	if !st.open {
		writeOpen(open, false)
		return Menu{}, false
	}
	m, ok := f.menuPanel(e, st, st, open)
	writeOpen(open, ok)
	return m, ok
}

// menuPanel builds the internal layer and panel of an open menu level owned
// by trigger. A dismissal closes the level and builds nothing.
func (f *Frame) menuPanel(trigger *element, st, root *widgetState, open *bool) (Menu, bool) {
	if st.layerKey == "" {
		st.layerKey = idKey(trigger.identity)
	}
	layer, ev := f.internalLayer(layerMenu, st.layerKey, trigger)
	if ev.Dismissed() {
		closeMenu(st)
		return Menu{}, false
	}
	panel := layer.child("menu", "menu", nil)
	panel.Anchor(Node{f, trigger, f.generation}, SideBelow, 2)
	st.count = 0
	f.menus = append(f.menus, menuRef{panel.element, st})
	return Menu{frame: f, panel: panel.element, st: st, root: root, open: open, generation: f.generation}, true
}

func (m Menu) node() Node { return Node{m.frame, m.panel, m.generation} }

// Item adds an item to the menu.
func (m Menu) Item(label string, options ...ItemOption) ItemEvent {
	if m.frame == nil || !m.node().check() {
		return ItemEvent{}
	}
	var stack [8]ContainerOption
	opts := stack[:0]
	for _, o := range options {
		if c, ok := o.(ContainerOption); ok {
			opts = append(opts, c)
		}
	}
	child := m.node().child("menuitem", "menuitem", opts)
	e := child.element
	for _, o := range options {
		if _, common := o.(ContainerOption); !common {
			o.item(e)
		}
	}
	child.frame.compute(e)
	child.Text(label)
	i := m.st.count
	m.st.count++
	if e.disabled {
		return ItemEvent{}
	}
	if m.st.keyOpened {
		// Opened by keyboard: highlight the first enabled item.
		m.st.highlight, m.st.scrollHighlight, m.st.keyOpened = i, true, false
	}
	var ev ItemEvent
	for _, in := range e.events {
		switch in.Kind {
		case "highlight":
			m.st.highlight = i
			m.st.scrollHighlight = in.Text == "key"
			if in.Text == "pointer" {
				m.st.hoverItem, m.st.hoverAt = i, m.frame.now
			}
		case "activate":
			ev.activated = true
		}
	}
	if ev.activated {
		closeMenu(m.root)
		writeOpen(m.open, false)
	}
	return ev
}

// Separator adds a divider line; it is not an item.
func (m Menu) Separator() {
	if m.frame == nil || !m.node().check() {
		return
	}
	m.node().child("menuseparator", "separator", nil)
}

// closeMenu closes a menu level and forgets its highlight and submenu.
func closeMenu(st *widgetState) {
	st.open, st.keyOpened = false, false
	st.highlight, st.sub, st.hoverItem = -1, -1, -1
}

func writeOpen(p *bool, v bool) {
	if p != nil {
		*p = v
	}
}

// menuRef links a menu panel built this frame to its state.
type menuRef struct {
	panel *element
	st    *widgetState
}

// paintHighlights marks the item at each panel's highlight index after the
// view ran, so an item built before a later highlight event is not painted
// as highlighted too.
func (f *Frame) paintHighlights() {
	for _, m := range f.menus {
		i := 0
		for _, c := range m.panel.children {
			if c.typ == "menuitem" {
				c.highlighted = i == m.st.highlight
				i++
			}
		}
	}
}

// menuKey handles navigation keys for the open top menu panel against the
// committed tree. It reports whether the key was consumed; Tab dismisses
// every open menu and is left to focus traversal.
func (r *runtime) menuKey(top *element, name string, repeat bool) bool {
	panel := top.children[0]
	queue := func(e *element, kind, text string) {
		r.pending = append(r.pending, inputEvent{Target: e.identity, Kind: kind, Text: text})
	}
	var current *element
	cur, n := -1, 0
	for _, c := range panel.children {
		if c.typ == "menuitem" {
			if c.highlighted {
				current, cur = c, n
			}
			n++
		}
	}
	switch name {
	case "up", "down", "home", "end":
		var next *element
		switch {
		case name == "home" || (name == "down" && cur < 0):
			next = menuItemFrom(panel, 0, 1, n)
		case name == "end" || (name == "up" && cur < 0):
			next = menuItemFrom(panel, n-1, -1, n)
		case name == "down":
			next = menuItemFrom(panel, cur+1, 1, n)
		default:
			next = menuItemFrom(panel, cur-1, -1, n)
		}
		if next != nil {
			queue(next, "highlight", "key")
		}
		return true
	case "return", "kp_enter", "space":
		if !repeat && current != nil && !current.disabled {
			queue(current, "activate", "key")
		}
		return true
	case "right":
		if current != nil && current.submenu && !current.disabled {
			queue(current, "activate", "key")
		}
		return true
	case "left":
		if top.menuLevel > 0 {
			queue(top, "dismiss", "")
		}
		return true
	case "tab", "iso_left_tab":
		for _, l := range r.visibleLayers() {
			if l.layerKind == layerMenu {
				queue(l, "dismiss", "")
			}
		}
	}
	return false
}

// menuItemFrom returns the first enabled menuitem of panel from index i,
// stepping by step and wrapping over n items, or nil when all are disabled.
func menuItemFrom(panel *element, i, step, n int) *element {
	for range n {
		i = (i%n + n) % n
		k := 0
		for _, c := range panel.children {
			if c.typ != "menuitem" {
				continue
			}
			if k == i {
				if !c.disabled {
					return c
				}
				break
			}
			k++
		}
		i += step
	}
	return nil
}

// keyOpen marks the activation just queued for a menu trigger as keyboard
// input, so the menu opens with an item highlighted.
func keyOpen(pending []inputEvent, e *element) {
	if e.typ == "menubutton" || e.typ == "select" {
		pending[len(pending)-1].Text = "key"
	}
}

// scrollHighlights scrolls each panel whose highlight moved by keyboard so
// the highlighted item's border box is inside the panel clip. It reports
// whether an offset changed and the tree must be laid out again.
func (r *runtime) scrollHighlights(menus []menuRef, out *layout.Output) bool {
	moved := false
	for _, m := range menus {
		if !m.st.scrollHighlight {
			continue
		}
		m.st.scrollHighlight = false
		id := idKey(m.panel.identity)
		n := resultByID(out.Tree, id)
		if n == nil || !n.Clipped {
			continue
		}
		var item *layout.Result
		for _, c := range m.panel.children {
			if c.highlighted {
				item = resultByID(n, idKey(c.identity))
				break
			}
		}
		if item == nil {
			continue
		}
		old := r.state.scroll[id]
		next := old
		if item.Border.Y < n.Clip.Y {
			next.H += item.Border.Y - n.Clip.Y
		} else if bottom := item.Border.Y + item.Border.H; bottom > n.Clip.Y+n.Clip.H {
			next.H += bottom - (n.Clip.Y + n.Clip.H)
		}
		next.H = math.Max(0, math.Min(next.H, math.Max(0, n.ContentSize.H-n.Content.H)))
		if next == old {
			continue
		}
		if r.state.scroll == nil {
			r.state.scroll = make(map[string]layout.Size)
		}
		r.state.scroll[id] = next
		moved = true
	}
	return moved
}
