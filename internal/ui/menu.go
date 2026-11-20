package ui

import (
	"math"
	"time"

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
	parent     *widgetState // state of the menu holding this submenu, or nil
	open       *bool        // Open option of the root trigger, or nil
	generation uint64
}

// MenuButton adds a button that opens a menu below it. It returns the menu
// and true while the menu is open; add items to it in the same frame.
func (n Node) MenuButton(label string, options ...MenuOption) (Menu, bool) {
	child, st, open, _ := n.menuTrigger("menubutton", "button", options, false)
	if !child.valid() {
		return Menu{}, false
	}
	child.Text(label)
	return child.frame.openMenu(child.element, st, open, false)
}

// menuTrigger builds a menu trigger element and applies its Open option and
// activations to its state. It reports whether the menu opened this frame.
// A disabled trigger, or one forced closed, never opens.
func (n Node) menuTrigger(typ, role string, options []MenuOption, closed bool) (Node, *widgetState, *bool, bool) {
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
	child := n.child(typ, role, opts)
	if !child.valid() {
		return child, nil, nil, false
	}
	e := child.element
	for _, o := range options {
		if _, common := o.(ContainerOption); !common {
			o.menu(e)
		}
	}
	f := child.frame
	f.compute(e) // disabled is set by control-only options
	st := f.widget(e)
	was := st.open
	syncOpen(st, open)
	if e.disabled || closed {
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
	return child, st, open, st.open && !was
}

// openMenu builds the panel of a trigger whose state is open and writes the
// result to the Open pointer.
func (f *Frame) openMenu(trigger *element, st *widgetState, open *bool, keep bool) (Menu, bool) {
	if !st.open {
		writeOpen(open, false)
		return Menu{}, false
	}
	m, ok := f.menuPanel(trigger, st, st, open, SideBelow, 2, 0, keep)
	writeOpen(open, ok)
	return m, ok
}

// Select adds a drop-down that shows *selected and lets the user pick one of
// options. label names the control for accessibility and is not painted. A
// value not in options shows as empty. With a nil selected or Disabled it
// never opens.
func (n Node) Select(label string, options []string, selected *string, opts ...MenuOption) ChangeEvent {
	child, st, open, opened := n.menuTrigger("select", "combobox", opts, selected == nil)
	if !child.valid() {
		return ChangeEvent{}
	}
	cur := -1
	if selected != nil {
		for i, o := range options {
			if o == *selected {
				cur = i
				break
			}
		}
	}
	value := ""
	if cur >= 0 {
		value = options[cur]
	}
	child.Text(value)
	arrow := child.child("menuarrow", "", nil)
	arrow.element.text = "▾"
	if opened && cur >= 0 {
		// Open on the current option, by pointer or keyboard.
		st.highlight, st.scrollHighlight, st.keyOpened = cur, true, false
	}
	m, ok := child.frame.openMenu(child.element, st, open, false)
	if !ok {
		return ChangeEvent{}
	}
	var ev ChangeEvent
	for i, o := range options {
		item, _, iev, ok := m.item(o, nil)
		if !ok {
			break
		}
		item.element.checked = i == cur // styled by the refresh after the view
		if iev.activated {
			*selected, ev.changed = o, o != value
			closeMenu(st)
			writeOpen(open, false)
		}
	}
	return ev
}

// ContextMenu attaches a menu to n, which must be a Pressable, opened by a
// secondary press at the pointer. A new secondary press while it is open
// reopens it at the new point. It returns the menu and true while it is open.
// ID, Class and Inline style the menu panel; Key and Tooltip are ignored.
// Open(true) before any secondary press shows the menu below n.
func (n Node) ContextMenu(options ...MenuOption) (Menu, bool) {
	if !n.check() {
		return Menu{}, false
	}
	f, e := n.frame, n.element
	if e.typ != "pressable" {
		if debugDiagnostics {
			f.diagnostics = append(f.diagnostics, "ContextMenu used on a node that is not a Pressable")
		}
		return Menu{}, false
	}
	var open *bool
	disabled := e.disabled
	var stack [8]CommonOption
	styles := stack[:0]
	ignored := false
	for _, o := range options {
		switch o := o.(type) {
		case OpenOption:
			open = o.p
		case DisabledOption:
			disabled = o.disabled
		case CommonOption:
			if o.kind == optKey {
				ignored = true
			} else {
				styles = append(styles, o)
			}
		case TooltipOption:
			ignored = true
		}
	}
	if ignored && debugDiagnostics {
		f.diagnostics = append(f.diagnostics, "ContextMenu ignores Key and Tooltip")
	}
	_, existed := f.owner.widgets[idKey(e.identity)]
	st := f.widget(e)
	if !existed {
		st.x, st.y = math.NaN(), math.NaN() // no secondary press yet
	}
	syncOpen(st, open)
	reopened := false
	if disabled {
		closeMenu(st)
	} else {
		for _, in := range e.events {
			if in.Kind == "secondary" {
				closeMenu(st)
				st.open, st.x, st.y, reopened = true, in.X, in.Y, true
			}
		}
	}
	m, ok := f.openMenu(e, st, open, reopened)
	if !ok {
		return m, ok
	}
	if len(styles) > 0 {
		for _, o := range styles {
			o.apply(m.panel)
		}
		f.compute(m.panel)
	}
	if math.IsNaN(st.x) {
		m.node().Anchor(n, SideBelow, 0) // opened by Open(true) before any secondary press
	} else {
		m.node().AnchorPoint(st.x, st.y, SideBelow)
	}
	return m, ok
}

// menuPanel builds the internal layer and panel of an open menu level owned
// by trigger. A dismissal closes the level and builds nothing.
func (f *Frame) menuPanel(trigger *element, st, root *widgetState, open *bool, side Side, gap float64, level int, keep bool) (Menu, bool) {
	if st.layerKey == "" {
		st.layerKey = idKey(trigger.identity)
	}
	layer, ev := f.internalLayer(layerMenu, st.layerKey, trigger)
	if ev.Dismissed() && !keep { // keep: reopened by the press that dismissed it
		closeMenu(st)
		return Menu{}, false
	}
	layer.element.menuLevel = level
	panel := layer.child("menu", "menu", nil)
	panel.Anchor(Node{f, trigger, f.generation}, side, gap)
	st.count = 0
	f.menus = append(f.menus, menuRef{panel.element, st})
	return Menu{frame: f, panel: panel.element, st: st, root: root, open: open, generation: f.generation}, true
}

func (m Menu) node() Node { return Node{m.frame, m.panel, m.generation} }

// Item adds an item to the menu.
func (m Menu) Item(label string, options ...ItemOption) ItemEvent {
	_, _, ev, ok := m.item(label, options)
	if ok && ev.activated {
		closeMenu(m.root)
		writeOpen(m.open, false)
	}
	return ev
}

// item builds a menuitem with its label and applies its highlight events. It
// returns the item, its index and its activation; ok is false for a zero or
// stale Menu.
func (m Menu) item(label string, options []ItemOption) (Node, int, ItemEvent, bool) {
	if m.frame == nil || !m.node().check() {
		return Node{}, 0, ItemEvent{}, false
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
		return child, i, ItemEvent{}, true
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
			switch in.Text {
			case "pointer":
				m.st.hoverItem, m.st.hoverAt = i, m.frame.now
				if p := m.parent; p != nil && p.sub >= 0 {
					// The pointer reached the submenu: a parent item crossed on
					// the way must not close it.
					p.hoverItem, p.highlight = p.sub, p.sub
				}
			case "key":
				m.st.hoverItem = -1 // the keyboard took over: no hover delay applies
			}
		case "activate":
			ev.activated = true
		}
	}
	return child, i, ev, true
}

// submenuDelay is how long the pointer rests before a submenu opens or,
// after it moved to another item, closes.
const submenuDelay = 300 * time.Millisecond

// Submenu adds an item that opens a nested menu to its right (to its left
// when there is no room). The menu opens when the pointer rests on the item,
// on a click, or with Right; Left or Escape closes it. It returns the nested
// menu and true while it is open.
func (m Menu) Submenu(label string, options ...ItemOption) (Menu, bool) {
	child, i, _, ok := m.item(label, options)
	if !ok {
		return Menu{}, false
	}
	f, e, st := m.frame, child.element, m.st
	e.submenu = true
	arrow := child.child("menuarrow", "", nil)
	arrow.element.text = "›"
	cs := f.widget(e)
	if e.disabled {
		if st.sub == i {
			st.sub = -1
		}
		closeMenu(cs)
		return Menu{}, false
	}
	for _, in := range e.events {
		if in.Kind != "activate" {
			continue
		}
		switch {
		case in.Text == "key":
			st.sub, st.hoverItem, cs.keyOpened = i, -1, true
		case st.sub == i:
			st.sub, st.hoverItem = -1, -1 // stay closed while the pointer rests
		default:
			st.sub = i
		}
	}
	switch {
	case st.sub != i && st.hoverItem == i && f.hoverDue(st):
		st.sub = i
	case st.sub == i && st.hoverItem >= 0 && st.hoverItem != i && f.hoverDue(st):
		st.sub = -1
	}
	if st.sub != i {
		closeMenu(cs)
		return Menu{}, false
	}
	sub, open := f.menuPanel(e, cs, m.root, m.open, SideRight, 0, m.panel.parent.menuLevel+1, false)
	if !open {
		st.sub, st.hoverItem = -1, -1 // dismissed: no hover reopen until the pointer moves
	}
	sub.parent = st
	if open {
		for _, in := range sub.panel.events {
			if in.Kind == "rest" {
				// The pointer reached the submenu panel: cancel a pending close.
				st.hoverItem, st.highlight = i, i
			}
		}
	}
	return sub, open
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

// syncOpen applies the app's Open pointer to the menu state.
func syncOpen(st *widgetState, open *bool) {
	if open == nil || *open == st.open {
		return
	}
	if *open {
		st.open = true
	} else {
		closeMenu(st)
	}
}

// hoverDue reports whether the submenu delay since the last pointer
// highlight passed; otherwise it asks for a frame when it does.
func (f *Frame) hoverDue(st *widgetState) bool {
	due := st.hoverAt.Add(submenuDelay)
	if f.now.Before(due) {
		f.wakeAt(due)
		return false
	}
	return true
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

// menuPending is the last highlight route queued in a menu panel. It is
// newer than the committed highlighted flag until a Build started after it
// was queued commits (a failed Build leaves it pending), so keys continue
// from it. It holds identities because a Build already running when it was
// queued may commit a new tree first.
type menuPending struct {
	panel, item *identity
	generation  uint64 // r.generation when queued; consumed by Build generation+1
}

// highlighted is the panel's current item: the pending highlight until a
// Build started after it was queued commits (a failed Build leaves it
// pending), else the committed flag. It also returns the item's index among
// the panel's items and the item count.
func (r *runtime) highlighted(panel *element) (*element, int, int) {
	p := r.state.menuPending
	var want *identity
	if r.committedGen <= p.generation && p.item != nil && p.panel.same(panel.identity) {
		want = p.item
	}
	var current *element
	cur, n := -1, 0
	for _, c := range panel.children {
		if c.typ != "menuitem" {
			continue
		}
		if (want != nil && (c.identity == want || c.identity.same(want))) || (want == nil && c.highlighted) {
			current, cur = c, n
		}
		n++
	}
	return current, cur, n
}

// queueHighlight queues a highlight of item and remembers it as pending. It
// drops an earlier queued highlight in the same panel: items apply their
// events in build order, so an older one on a later item would win. A dropped
// pointer highlight leaves a "rest" on the panel, so the pointer reaching a
// submenu still cancels the parent's pending close.
func (r *runtime) queueHighlight(item *element, text string) {
	kept, rest := r.pending[:0], false
	for _, in := range r.pending {
		if in.Kind != "highlight" || in.Target == nil || !in.Target.parent.same(item.parent.identity) {
			kept = append(kept, in)
		} else if in.Text == "pointer" {
			rest = true
		}
	}
	clear(r.pending[len(kept):])
	r.pending = kept
	if rest {
		r.pending = append(r.pending, inputEvent{Target: item.parent.identity, Kind: "rest"})
	}
	r.pending = append(r.pending, inputEvent{Target: item.identity, Kind: "highlight", Text: text})
	r.state.menuPending = menuPending{panel: item.parent.identity, item: item.identity, generation: r.generation}
}

// submenuRest queues "rest" on a submenu panel when the pointer enters a
// part of it that is not an item (padding, border, separator), so the parent
// level cancels a pending hover-away close. It reports whether it queued.
func (r *runtime) submenuRest(hit *element) bool {
	if hit == nil || interactive(hit).typ == "menuitem" {
		return false
	}
	for e := hit; e != nil; e = e.parent {
		if e.layer {
			if e.layerKind != layerMenu || e.menuLevel == 0 || len(e.children) == 0 {
				return false
			}
			r.pending = append(r.pending, inputEvent{Target: e.children[0].identity, Kind: "rest"})
			return true
		}
	}
	return false
}

// pointerHighlight highlights the enabled menu item under the pointer when it
// is not already the panel's current item. It reports whether it queued.
func (r *runtime) pointerHighlight(t *element) bool {
	if t == nil || t.typ != "menuitem" || t.disabled || t.parent == nil {
		return false
	}
	if current, _, _ := r.highlighted(t.parent); current == t {
		return false
	}
	r.queueHighlight(t, "pointer")
	return true
}

// menuKey handles navigation keys for the open top menu panel. handled
// reports a consumed key; queued reports events queued for a key left to
// other handling (Tab dismisses every open menu, then moves focus).
func (r *runtime) menuKey(top *element, name string, repeat bool) (handled, queued bool) {
	panel := top.children[0]
	queue := func(e *element, kind, text string) {
		r.pending = append(r.pending, inputEvent{Target: e.identity, Kind: kind, Text: text})
	}
	current, cur, n := r.highlighted(panel)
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
			r.queueHighlight(next, "key")
		}
		return true, false
	case "return", "kp_enter", "space":
		if !repeat && current != nil && !current.disabled {
			queue(current, "activate", "key")
		}
		return true, false
	case "right":
		if current != nil && current.submenu && !current.disabled {
			queue(current, "activate", "key")
		}
		return true, false
	case "left":
		if top.menuLevel > 0 {
			queue(top, "dismiss", "")
		}
		return true, false
	case "tab", "iso_left_tab":
		for _, l := range r.visibleLayers() {
			if l.layerKind == layerMenu {
				queue(l, "dismiss", "")
				queued = true
			}
		}
	}
	return false, queued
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

// keyActivatable reports controls that Enter and Space activate while focused.
func keyActivatable(e *element) bool {
	switch e.typ {
	case "button", "checkbox", "radio", "pressable", "menubutton", "select":
		return true
	}
	return false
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
