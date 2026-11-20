package ui

import (
	"strconv"

	"bnema.dev/nefergui/internal/layout"
)

// Dialog adds a modal dialog above everything built so far while *open is
// true. A backdrop covers the viewport and blocks input to the content below;
// pressing it does nothing. Escape sets *open to false. Keyboard focus moves
// into the dialog and stays there until it closes. Without a Key option,
// dialogs are identified by call order. It returns the dialog panel and true
// while it is shown.
func (f *Frame) Dialog(open *bool, options ...ContainerOption) (Node, bool) {
	if !f.active {
		panic("nefergui: Dialog outside frame")
	}
	index := f.dialogs
	f.dialogs++
	if open == nil || !*open {
		return Node{}, false
	}
	key := ""
	keyed := false
	for _, o := range options {
		if c, ok := o.(CommonOption); ok && c.kind == optKey {
			key, keyed = c.s, true
		}
	}
	if !keyed {
		key = f.owner.dialogKey(index)
	}
	layer, ev := f.internalLayer(layerDialog, key, nil)
	if ev.Dismissed() {
		*open = false // the state goes unseen, which restores focus
		return Node{}, false
	}
	f.widget(layer.element)
	backdrop := layer.child("backdrop", "", nil)
	backdrop.Rect(0, 0, f.width, f.height)
	return backdrop.child("dialog", "dialog", options), true
}

// dialogKey is the cached internal layer key "#index" of an unkeyed dialog.
// Internal layer keys never collide with app Layer keys; menu keys are
// identity paths, which start with "root".
func (r *runtime) dialogKey(index int) string {
	for len(r.dialogKeys) <= index {
		r.dialogKeys = append(r.dialogKeys, "#"+strconv.Itoa(len(r.dialogKeys)))
	}
	return r.dialogKeys[index]
}

// dialogTrap is the index in layers of the topmost dialog layer, or -1.
func dialogTrap(layers []*element) int {
	for k := len(layers) - 1; k >= 0; k-- {
		if layers[k].layerKind == layerDialog {
			return k
		}
	}
	return -1
}

// trapFocus runs after commit. A dialog shown for the first time remembers
// the focus and focuses its first control; focus outside the topmost dialog
// and the layers above it moves to the first control of that trap. It
// reports whether focus changed.
func (r *runtime) trapFocus() bool {
	changed := false
	for _, l := range r.visibleLayers() {
		if l.layerKind != layerDialog {
			continue
		}
		st := r.widgets[idKey(l.identity)]
		if st == nil || st.shown {
			continue
		}
		st.restore, st.shown = r.state.focus, true
		if first := r.firstFocusable(l); first != nil {
			changed = r.setFocus(first, r.state.visible) || changed
		}
	}
	layers := r.visibleLayers()
	k := dialogTrap(layers)
	if k < 0 {
		return changed
	}
	for e := r.lookup(idKey(r.state.focus)); e != nil; e = e.parent {
		if e.layer {
			for _, l := range layers[k:] {
				if l == e {
					return changed
				}
			}
			break
		}
	}
	if order := r.focusOrder(); len(order) > 0 {
		changed = r.setFocus(order[0], r.state.visible) || changed
	}
	return changed
}

// firstFocusable is the first laid-out focusable element under layer l.
func (r *runtime) firstFocusable(l *element) *element {
	var found *element
	var walk func(*layout.Result)
	walk = func(n *layout.Result) {
		if n == nil || found != nil {
			return
		}
		if e := r.lookup(n.ID); focusable(e) {
			found = e
			return
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(resultByID(r.output.Tree, idKey(l.identity)))
	return found
}

// restoreFocus gives focus back to what held it before a dialog showed,
// when it is still a laid-out focusable element.
func (r *runtime) restoreFocus(st *widgetState) {
	id := st.restore
	if id == nil {
		return
	}
	if e := r.lookup(idKey(id)); focusable(e) && resultByID(r.output.Tree, idKey(id)) != nil {
		r.setFocus(e, r.state.visible)
		r.redraw = true
	}
}
