package ui

import (
	"slices"
	"testing"
)

func (h *listHarness) key(name string, shift, ctrl, repeat bool) {
	h.r.route(platformInput{Kind: "key", Key: keyEvent{Name: name, Pressed: true, Repeat: repeat, Shift: shift, Ctrl: ctrl}, Shift: shift, Ctrl: ctrl})
	h.build()
}

func (h *listHarness) focusList() {
	h.r.mu.Lock()
	h.r.setFocus(h.list(), true)
	h.r.mu.Unlock()
	h.build()
}

func TestListKeyGestures(t *testing.T) {
	type key struct {
		name        string
		shift, ctrl bool
	}
	k := func(name string) key { return key{name: name} }
	for _, tc := range []struct {
		name     string
		multiple bool
		keys     []key
		want     []string
		lead     string
	}{
		{"down without lead picks first", false, []key{k("down")}, []string{"a"}, "a"},
		{"home without lead picks first", false, []key{k("home")}, []string{"a"}, "a"},
		{"up without lead picks last", false, []key{k("up")}, []string{"e"}, "e"},
		{"end without lead picks last", false, []key{k("end")}, []string{"e"}, "e"},
		{"down moves", false, []key{k("down"), k("down"), k("down")}, []string{"c"}, "c"},
		{"down clamps", false, []key{k("end"), k("down")}, []string{"e"}, "e"},
		{"up clamps", false, []key{k("home"), k("up")}, []string{"a"}, "a"},
		{"page down is the visible rows", false, []key{k("home"), k("page_down")}, []string{"e"}, "e"},
		{"page up is the visible rows", false, []key{k("end"), k("page_up")}, []string{"a"}, "a"},
		{"single shift is set", false, []key{k("home"), {"down", true, false}}, []string{"b"}, "b"},
		{"single ctrl is set", false, []key{k("home"), {"down", false, true}}, []string{"b"}, "b"},
		{"single ctrl+a ignored", false, []key{k("home"), {"a", false, true}}, []string{"a"}, "a"},
		{"shift range", true, []key{k("down"), {"down", true, false}, {"down", true, false}}, []string{"a", "b", "c"}, "c"},
		{"shift range back", true, []key{k("end"), k("up"), {"home", true, false}}, []string{"a", "b", "c", "d"}, "a"},
		{"ctrl moves lead only", true, []key{k("down"), {"down", false, true}, {"down", false, true}}, []string{"a"}, "c"},
		{"space sets lead", true, []key{k("down"), {"down", false, true}, k("space")}, []string{"b"}, "b"},
		{"ctrl+space toggles lead", true, []key{k("down"), {"down", false, true}, {"down", false, true}, {"space", false, true}}, []string{"a", "c"}, "c"},
		{"ctrl+space untoggles", true, []key{k("down"), {"space", false, true}}, nil, "a"},
		{"ctrl+a selects all", true, []key{k("down"), k("down"), {"a", false, true}}, []string{"a", "b", "c", "d", "e"}, "b"},
		{"plain a ignored", true, []key{k("down"), k("a")}, []string{"a"}, "a"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newList(&Selection{Multiple: tc.multiple})
			h.itemHeight = "height:12px" // 20px rows with padding
			h.build()
			h.focusList()
			for _, key := range tc.keys {
				h.key(key.name, key.shift, key.ctrl, false)
			}
			lead, _ := h.sel.Lead()
			if got := h.selected(); !slices.Equal(got, tc.want) || lead != tc.lead {
				t.Fatalf("selected %v lead %q, want %v %q", got, lead, tc.want, tc.lead)
			}
		})
	}
}

func TestListEnterActivatesAndRepeat(t *testing.T) {
	h := newList(&Selection{})
	h.focusList()
	h.key("return", false, false, false)
	if len(h.activated) != 0 {
		t.Fatal("enter without lead activated")
	}
	h.key("down", false, false, false)
	h.key("down", false, false, true) // repeat moves too
	h.key("down", false, false, true)
	h.key("kp_enter", false, false, false)
	if !slices.Equal(h.activated, []string{"c"}) || !h.sel.Has("c") {
		t.Fatalf("activated %v selected %v", h.activated, h.selected())
	}
}

func TestListActionKeysIgnoreRepeat(t *testing.T) {
	h := newList(&Selection{Multiple: true})
	h.focusList()
	h.key("down", false, false, false)
	h.key("return", false, false, false)
	h.key("return", false, false, true)
	h.key("kp_enter", false, false, true)
	if !slices.Equal(h.activated, []string{"a"}) {
		t.Fatalf("held enter activated %v", h.activated)
	}
	h.key("space", false, true, false) // Ctrl+Space toggles a off
	h.key("space", false, true, true)
	if h.sel.Has("a") {
		t.Fatal("held ctrl+space toggled on repeat")
	}
	h.key("a", false, true, true) // a repeat alone selects nothing
	if h.sel.Len() != 0 {
		t.Fatalf("ctrl+a repeat selected %v", h.selected())
	}
	h.key("down", false, false, true) // navigation still repeats
	if lead, _ := h.sel.Lead(); lead != "b" {
		t.Fatalf("down repeat lead %q", lead)
	}
}

func TestListOneTabStop(t *testing.T) {
	r := newRuntime()
	r.width, r.height = 400, 400
	sel := &Selection{}
	view := func(f *Frame) {
		root := f.Root()
		root.Button("before", Key("before"))
		list, _ := root.List(sel, Key("list"))
		for _, v := range []string{"a", "b", "c"} {
			list.ListItem(v)
		}
		root.Button("after", Key("after"))
	}
	r.Build(view)
	var seen []string
	for range 3 {
		r.route(platformInput{Kind: "key", Key: keyEvent{Name: "tab", Pressed: true}})
		r.Redraw()
		r.Build(view)
		seen = append(seen, r.lookup(idKey(r.state.focus)).typ)
	}
	if !slices.Equal(seen, []string{"button", "list", "button"}) {
		t.Fatalf("tab order %v", seen)
	}
}

func TestListRevealsLead(t *testing.T) {
	for _, tc := range []struct {
		name  string
		outer bool
	}{{"scroll parent", true}, {"list scrolls", false}} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRuntime()
			r.width, r.height = 400, 400
			sel := &Selection{}
			var scrollID string
			view := func(f *Frame) {
				parent := f.Root()
				listStyle := Inline("height:100px;overflow-y:auto")
				if tc.outer {
					parent = parent.Scroll(Key("scroll"), Inline("height:100px"))
					scrollID = idKey(parent.element.identity)
					listStyle = Inline("")
				}
				list, _ := parent.List(sel, Key("list"), listStyle)
				if !tc.outer {
					scrollID = idKey(list.element.identity)
				}
				for _, v := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"} {
					list.ListItem(v, Inline("height:12px")) // 20px rows
				}
			}
			r.Build(view)
			list := r.lookup(idKey(r.committed.children[0].identity))
			if tc.outer {
				list = r.committed.children[0].children[0]
			}
			r.mu.Lock()
			r.setFocus(list, true)
			r.mu.Unlock()
			key := func(name string) {
				r.route(platformInput{Kind: "key", Key: keyEvent{Name: name, Pressed: true}})
				r.Redraw()
				r.Build(view)
			}
			key("end")
			if got := r.state.scroll[scrollID].H; got != 100 {
				t.Fatalf("end: scroll %g, want 100", got)
			}
			key("home")
			if got := r.state.scroll[scrollID].H; got != 0 {
				t.Fatalf("home: scroll %g", got)
			}
			key("page_down") // 5 rows fit: lead f, bottom at 120
			if lead, _ := sel.Lead(); lead != "f" || r.state.scroll[scrollID].H != 20 {
				t.Fatalf("page down: lead %q scroll %g", lead, r.state.scroll[scrollID].H)
			}
			item := resultByID(r.output.Tree, idKey(r.lookup(idKey(list.identity)).children[5].identity))
			port := resultByID(r.output.Tree, scrollID)
			if item.Border.Y+item.Border.H > port.Clip.Y+port.Clip.H || item.Border.Y < port.Clip.Y {
				t.Fatalf("lead not visible: %+v in %+v", item.Border, port.Clip)
			}
		})
	}
}

func TestListKeysLeaveFocusedChild(t *testing.T) {
	h := newList(&Selection{})
	h.checkbox = true
	h.build()
	h.r.mu.Lock()
	h.r.setFocus(h.item("c").children[1], true)
	h.r.mu.Unlock()
	h.build()
	h.key("down", false, false, false)
	h.key("space", false, false, false)
	h.r.route(platformInput{Kind: "key", Key: keyEvent{Name: "space"}}) // release
	h.build()
	if h.sel.Len() != 0 || h.toggled != 1 {
		t.Fatalf("selected %v toggled %d", h.selected(), h.toggled)
	}
}
