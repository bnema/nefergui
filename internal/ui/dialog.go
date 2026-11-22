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
	key, sub := "", byte('#')
	keyed := false
	for _, o := range options {
		if c, ok := o.(CommonOption); ok && c.kind == optKey {
			key, keyed, sub = c.s, true, 'k'
		}
	}
	if !keyed {
		key = f.owner.dialogKey(index)
	}
	layer, ev := f.internalLayerSub(layerDialog, sub, key, nil)
	if ev.Dismissed() {
		*open = false // the state goes unseen, which restores focus
		return Node{}, false
	}
	f.widget(layer.element)
	backdrop := layer.child("backdrop", "", nil)
	backdrop.Rect(0, 0, f.width, f.height)
	return backdrop.child("dialog", "dialog", options), true
}

// dialogKey is the cached decimal index key of an unkeyed dialog. Unkeyed
// and keyed dialogs use different internalLayerSub namespaces.
func (r *runtime) dialogKey(index int) string {
	for len(r.dialogKeys) <= index {
		r.dialogKeys = append(r.dialogKeys, strconv.Itoa(len(r.dialogKeys)))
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

// trapFocus runs after commit. A dialog panel shown, for the first time or
// again after display:none, focuses its first control; the first show
// remembers the focus to restore on close. Focus (not nil) outside the
// topmost dialog and the layers above it moves to the first control of that
// trap. It reports whether focus changed.
func (r *runtime) trapFocus() bool {
	changed := false
	if r.committed != nil {
		for _, l := range r.committed.children {
			if !l.layer || l.layerKind != layerDialog {
				continue
			}
			st := r.widgets[idKey(l.identity)]
			if st == nil {
				continue
			}
			if !dialogShown(r, l) {
				st.shown = false // shows again later; restore is kept
				continue
			}
			if st.shown {
				continue
			}
			if !st.restoreSet {
				st.restore, st.restoreSet = r.state.focus, true
			}
			st.shown = true
			if first := r.firstFocusable(l); first != nil {
				changed = r.setFocus(first, r.state.visible) || changed
			}
		}
	}
	// No focus is not outside the trap: Tab then starts inside it.
	if r.state.focus == nil {
		return changed
	}
	trapped, inside := r.inTrap(r.lookup(idKey(r.state.focus)))
	if !trapped || inside {
		return changed
	}
	// A trap without controls clears focus, so keys never reach the
	// content behind the modal.
	var first *element
	if order := r.focusOrder(); len(order) > 0 {
		first = order[0]
	}
	return r.setFocus(first, r.state.visible) || changed
}

// inTrap reports whether a modal dialog is open (trapped) and whether e lies
// in the topmost dialog layer or a layer above it (inside).
func (r *runtime) inTrap(e *element) (trapped, inside bool) {
	layers := r.visibleLayers()
	k := dialogTrap(layers)
	if k < 0 {
		return false, false
	}
	for ; e != nil; e = e.parent {
		if e.layer {
			for _, l := range layers[k:] {
				if l == e {
					return true, true
				}
			}
			break
		}
	}
	return true, false
}

// dialogShown reports whether the panel of dialog layer l is laid out.
func dialogShown(r *runtime, l *element) bool {
	if len(l.children) == 0 || len(l.children[0].children) == 0 {
		return false
	}
	return resultByID(r.output.Tree, idKey(l.children[0].children[0].identity)) != nil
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
