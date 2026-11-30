package ui

import (
	"slices"
	"strings"
	"testing"

	"bnema.dev/nefergui/internal/css"
)

// treeHarness builds:
//
//	a
//	b (branch)
//	  b1
//	  c (branch)
//	    c1
//	d
type treeHarness struct {
	r          *runtime
	sel        *Selection
	open       map[string]bool
	toggled    []string
	changed    int
	activated  []string
	diagnostic []string
	outside    bool
	style      string
	disabled   string // value of a disabled branch
}

func newTree(sel *Selection) *treeHarness {
	h := &treeHarness{r: newRuntime(), sel: sel, open: map[string]bool{"b": true, "c": true}}
	h.r.width, h.r.height = 400, 400
	h.build()
	return h
}

func (h *treeHarness) branch(n Node, label string) Node {
	g, ev := n.TreeBranch(label, label, h.open[label], Disabled(label == h.disabled))
	if ev.Toggled() {
		h.toggled = append(h.toggled, label)
	}
	return g
}

func (h *treeHarness) view(f *Frame) {
	root := f.Root()
	tree, ev := root.Tree(h.sel, Key("tree"), Inline(h.style))
	tree.TreeItem("a", "a")
	if g := h.branch(tree, "b"); h.open["b"] {
		g.TreeItem("b1", "b1")
		if g := h.branch(g, "c"); h.open["c"] {
			g.TreeItem("c1", "c1")
		}
	}
	tree.TreeItem("d", "d")
	if h.outside {
		root.Column().TreeItem("x", "x")
	}
	if ev.Changed() {
		h.changed++
	}
	if v, ok := ev.Activated(); ok {
		h.activated = append(h.activated, v)
	}
	h.diagnostic = f.Diagnostics()
}

func (h *treeHarness) build() { h.r.Redraw(); h.r.Build(h.view) }

func (h *treeHarness) tree() *element { return h.r.committed.children[0] }

// find returns the committed element of type typ under the treeitem value.
func (h *treeHarness) find(value, typ string) *element {
	var found *element
	var walk func(e *element)
	walk = func(e *element) {
		for _, c := range e.children {
			if found != nil {
				return
			}
			if c.typ == "treeitem" && c.identity.key == value {
				for _, r := range c.children {
					if r.typ == "treerow" {
						if typ == "treerow" {
							found = r
							return
						}
						for _, t := range r.children {
							if t.typ == typ {
								found = t
								return
							}
						}
					}
				}
			}
			walk(c)
		}
	}
	walk(h.tree())
	return found
}

func (h *treeHarness) press(e *element, shift, ctrl bool) {
	b := resultByID(h.r.output.Tree, idKey(e.identity)).Border
	x, y := b.X+b.W/2, b.Y+b.H/2
	if e.typ == "treerow" {
		x = b.X + b.W - 4 // clear of the chevron
	}
	h.r.route(platformInput{Kind: "motion", X: x, Y: y})
	at := tick()
	h.r.route(platformInput{Kind: "press", X: x, Y: y, Button: pointerPrimary, Mods: testMods(shift, ctrl), Time: at})
	h.r.route(platformInput{Kind: "release", X: x, Y: y, Button: pointerPrimary, Time: at})
	h.build()
}

func (h *treeHarness) click(v string, shift, ctrl bool) { h.press(h.find(v, "treerow"), shift, ctrl) }

func (h *treeHarness) selected() []string {
	out := slices.Collect(h.sel.All())
	slices.Sort(out)
	return out
}

func TestTreeNesting(t *testing.T) {
	h := newTree(&Selection{})
	if got := (Node{frame: &Frame{layout: h.r.output, owner: h.r}, element: &element{prev: h.tree()}}).listOrder(); !slices.Equal(got, []string{"a", "b", "b1", "c", "c1", "d"}) {
		t.Fatalf("order %v", got)
	}
	a := resultByID(h.r.output.Tree, idKey(h.find("a", "treerow").identity)).Content
	c1 := resultByID(h.r.output.Tree, idKey(h.find("c1", "treerow").identity)).Content
	if c1.X-a.X != 32 {
		t.Fatalf("c1 indent %g", c1.X-a.X)
	}
	if h.find("a", "treetoggle") != nil || h.find("b", "treetoggle") == nil {
		t.Fatal("only branches have a chevron")
	}
	if !focusable(h.tree()) || focusable(h.find("a", "treerow")) {
		t.Fatal("the tree is the only Tab stop")
	}
}

func TestTreeCollapsedNotBuilt(t *testing.T) {
	h := newTree(&Selection{})
	h.open["b"] = false
	h.build()
	if h.find("b1", "treerow") != nil || h.find("c1", "treerow") != nil {
		t.Fatal("collapsed children built")
	}
	if h.find("b", "treetoggle").expanded || len(h.diagnostic) != 0 {
		t.Fatalf("chevron expanded, diagnostics %v", h.diagnostic)
	}
	cmds := chevronCommands(nil, h.find("b", "treetoggle"), resultByID(h.r.output.Tree, idKey(h.find("b", "treetoggle").identity)), h.find("b", "treetoggle").computed.Style)
	if len(cmds) == 0 || cmds[0].Rect.W != 1 {
		t.Fatalf("collapsed chevron %v", cmds)
	}
	open := h.find("c", "treetoggle")
	if open != nil {
		t.Fatal("c under collapsed b")
	}
	h.open["b"] = true
	h.build()
	open = h.find("b", "treetoggle")
	cmds = chevronCommands(nil, open, resultByID(h.r.output.Tree, idKey(open.identity)), open.computed.Style)
	if len(cmds) == 0 || cmds[0].Rect.H != 1 || cmds[0].Rect.W <= 1 {
		t.Fatalf("expanded chevron %v", cmds)
	}
}

func TestTreeChevronToggles(t *testing.T) {
	h := newTree(&Selection{})
	h.press(h.find("c", "treetoggle"), false, false)
	if !slices.Equal(h.toggled, []string{"c"}) || h.sel.Len() != 0 || h.changed != 0 {
		t.Fatalf("toggled %v selected %v", h.toggled, h.selected())
	}
	if !h.r.state.focus.same(h.tree().identity) {
		t.Fatalf("focus %v", h.r.state.focus)
	}
}

func TestTreeDisabledBranchDoesNotToggle(t *testing.T) {
	sel := &Selection{}
	h := newTree(sel)
	h.disabled, h.open["c"] = "c", false
	h.build()
	if toggle := h.find("c", "treetoggle"); !toggle.disabled {
		t.Fatal("chevron of a disabled branch is enabled")
	}
	h.press(h.find("c", "treetoggle"), false, false)
	sel.Set("c") // the lead can sit on a disabled row set by the app
	h.focus()
	h.key("right", false, false)
	if len(h.toggled) != 0 {
		t.Fatalf("disabled branch toggled %v", h.toggled)
	}
}

func TestTreeHiddenLeadIsNoLead(t *testing.T) {
	sel := &Selection{}
	h := newTree(sel)
	sel.Set("c1")
	h.open["c"] = false // collapsing c hides the lead
	h.build()
	h.focus()
	h.key("return", false, false)
	h.key("space", false, false)
	if len(h.activated) != 0 || !slices.Equal(h.selected(), []string{"c1"}) {
		t.Fatalf("hidden lead used: activated %v selected %v", h.activated, h.selected())
	}
	h.key("down", false, false)
	if lead, _ := sel.Lead(); lead != "a" {
		t.Fatalf("down from a hidden lead went to %q", lead)
	}
}

func TestTreeBatchedKeysInOrder(t *testing.T) {
	sel := &Selection{}
	h := newTree(sel)
	sel.Set("b")
	h.focus()
	for _, name := range []string{"right", "down"} {
		h.r.route(platformInput{Kind: "key", Key: keyEvent{Name: name, Pressed: true}})
	}
	h.build()
	if lead, _ := sel.Lead(); lead != "c" {
		t.Fatalf("right then down in one build: lead %q, want c", lead)
	}
}

func TestTreeClickGestures(t *testing.T) {
	h := newTree(&Selection{Multiple: true})
	h.click("a", false, false)
	h.click("c", true, false) // range across levels in depth-first order
	if got := h.selected(); !slices.Equal(got, []string{"a", "b", "b1", "c"}) {
		t.Fatalf("shift range %v", got)
	}
	h.click("c1", false, true)
	h.click("b", false, true)
	if got := h.selected(); !slices.Equal(got, []string{"a", "b1", "c", "c1"}) || h.changed != 4 {
		t.Fatalf("ctrl toggles %v changed %d", got, h.changed)
	}
	if !h.r.state.focus.same(h.tree().identity) || len(h.toggled) != 0 {
		t.Fatalf("focus %v toggled %v", h.r.state.focus, h.toggled)
	}
	h.click("d", false, false)
	soon() // a double click
	h.click("d", false, false)
	if !slices.Equal(h.activated, []string{"d"}) {
		t.Fatalf("activated %v", h.activated)
	}
}

func TestTreeSingleMode(t *testing.T) {
	h := newTree(&Selection{})
	h.click("a", false, false)
	h.click("c1", true, false)
	h.click("b1", false, true)
	if got := h.selected(); !slices.Equal(got, []string{"b1"}) {
		t.Fatalf("single %v", got)
	}
}

func TestTreeItemOutsideTreeInert(t *testing.T) {
	h := newTree(&Selection{})
	h.outside = true
	h.build()
	if debugDiagnostics && len(h.diagnostic) != 1 {
		t.Fatalf("diagnostics %v", h.diagnostic)
	}
	if selectContainer(h.r.committed.children[1].children[0].children[0]) != nil {
		t.Fatal("outside row has a container")
	}
}

func TestTreeCollapsedAllocs(t *testing.T) {
	if raceEnabled {
		t.Skip("allocation counts differ under the race detector")
	}
	names := make([]string, 20)
	for i := range names {
		names[i] = string(rune('a' + i))
	}
	// A frame of collapsed branches costs no more than the same frame of
	// leaves: the detached groups live in the arena.
	measure := func(branches bool) float64 {
		r := newRuntime()
		r.width, r.height = 400, 400
		sel := &Selection{}
		view := func(f *Frame) {
			tree, _ := f.Root().Tree(sel)
			for _, v := range names {
				if branches {
					tree.TreeBranch(v, v, false)
				} else {
					tree.TreeItem(v, v)
				}
			}
		}
		for range 3 {
			r.Redraw()
			r.Build(view)
		}
		return testing.AllocsPerRun(50, func() { r.Redraw(); r.Build(view) })
	}
	leaves, collapsed := measure(false), measure(true)
	t.Logf("leaves %g, collapsed branches %g", leaves, collapsed)
	if collapsed > leaves {
		t.Fatalf("collapsed branches %g allocs, leaves %g", collapsed, leaves)
	}
}

func (h *treeHarness) key(name string, shift, ctrl bool) {
	h.r.route(platformInput{Kind: "key", Key: keyEvent{Name: name, Pressed: true, Shift: shift, Ctrl: ctrl}, Shift: shift, Ctrl: ctrl})
	h.build()
}

func (h *treeHarness) focus() {
	h.r.mu.Lock()
	h.r.setFocus(h.tree(), true)
	h.r.mu.Unlock()
	h.build()
}

func TestTreeKeys(t *testing.T) {
	type key struct {
		name        string
		shift, ctrl bool
	}
	k := func(name string) key { return key{name: name} }
	for _, tc := range []struct {
		name     string
		multiple bool
		closed   []string // collapsed branches
		keys     []key
		want     []string
		lead     string
		toggled  []string
	}{
		{"down walks depth first", false, nil, []key{k("down"), k("down"), k("down"), k("down")}, []string{"c"}, "c", nil},
		{"up without lead is last", false, nil, []key{k("up")}, []string{"d"}, "d", nil},
		{"end", false, nil, []key{k("end")}, []string{"d"}, "d", nil},
		{"collapsed rows skipped", false, []string{"b"}, []key{k("down"), k("down"), k("down")}, []string{"d"}, "d", nil},
		{"page down", false, nil, []key{k("home"), k("page_down")}, []string{"d"}, "d", nil},
		{"right on collapsed toggles", false, []string{"c"}, []key{k("end"), k("up"), k("right")}, []string{"c"}, "c", []string{"c"}},
		{"right on expanded goes to first child", false, nil, []key{k("down"), k("down"), k("right")}, []string{"b1"}, "b1", nil},
		{"right on leaf does nothing", false, nil, []key{k("down"), k("right")}, []string{"a"}, "a", nil},
		{"left on expanded toggles", false, nil, []key{k("down"), k("down"), k("left")}, []string{"b"}, "b", []string{"b"}},
		{"left from deep leaf goes to parent", false, nil, []key{k("end"), k("up"), k("left")}, []string{"c"}, "c", nil},
		{"left twice climbs", false, []string{"c"}, []key{k("end"), k("up"), k("left")}, []string{"b"}, "b", nil},
		{"left on top level leaf does nothing", false, nil, []key{k("down"), k("left")}, []string{"a"}, "a", nil},
		{"shift left same as plain", true, nil, []key{k("end"), k("up"), {"left", true, false}}, []string{"c"}, "c", nil},
		{"ctrl right same as plain", true, nil, []key{k("down"), k("down"), {"right", false, true}}, []string{"b1"}, "b1", nil},
		{"shift range across levels", true, nil, []key{k("down"), {"down", true, false}, {"down", true, false}}, []string{"a", "b", "b1"}, "b1", nil},
		{"ctrl moves lead, space toggles", true, nil, []key{k("down"), {"down", false, true}, {"down", false, true}, {"space", false, true}}, []string{"a", "b1"}, "b1", nil},
		{"ctrl+a selects visible", true, []string{"c"}, []key{k("down"), {"a", false, true}}, []string{"a", "b", "b1", "c", "d"}, "a", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newTree(&Selection{Multiple: tc.multiple})
			for _, v := range tc.closed {
				h.open[v] = false
			}
			h.build()
			h.focus()
			for _, key := range tc.keys {
				h.key(key.name, key.shift, key.ctrl)
			}
			lead, _ := h.sel.Lead()
			if got := h.selected(); !slices.Equal(got, tc.want) || lead != tc.lead || !slices.Equal(h.toggled, tc.toggled) {
				t.Fatalf("selected %v lead %q toggled %v, want %v %q %v", got, lead, h.toggled, tc.want, tc.lead, tc.toggled)
			}
		})
	}
}

func TestTreeEnterActivates(t *testing.T) {
	h := newTree(&Selection{})
	h.focus()
	h.key("down", false, false)
	h.key("return", false, false)
	if !slices.Equal(h.activated, []string{"a"}) {
		t.Fatalf("activated %v", h.activated)
	}
}

func TestTreeKeyRevealsLead(t *testing.T) {
	h := newTree(&Selection{})
	h.style = "height:40px;overflow-y:auto"
	h.build()
	h.focus()
	h.key("end", false, false)
	id := idKey(h.tree().identity)
	row := resultByID(h.r.output.Tree, idKey(h.find("d", "treerow").identity)).Border
	view := resultByID(h.r.output.Tree, id).Clip
	if h.r.state.scroll[id].H <= 0 || row.Y+row.H > view.Y+view.H+1e-3 || row.Y < view.Y-1e-3 {
		t.Fatalf("row %+v view %+v", row, view)
	}
}

func TestTreePageStepIsVisibleRows(t *testing.T) {
	h := newTree(&Selection{})
	h.style = "height:60px;overflow-y:auto"
	h.build()
	h.focus()
	h.key("home", false, false)
	rowH := resultByID(h.r.output.Tree, idKey(h.find("a", "treerow").identity)).Border.H
	page := int(60 / rowH)
	h.key("page_down", false, false)
	order := []string{"a", "b", "b1", "c", "c1", "d"}
	if lead, _ := h.sel.Lead(); lead != order[min(page, len(order)-1)] || page < 2 {
		t.Fatalf("page %d (row %g) lead %q", page, rowH, lead)
	}
}

// A chevron too small to paint must not drop the chevrons deferred before it.
func TestTinyChevronKeepsEarlierChevrons(t *testing.T) {
	r := newRuntime()
	r.width, r.height = 300, 300
	r.styles = css.Compile(css.UA(), css.Parse(`treerow.tiny treetoggle { width: 2px; height: 2px; }`))
	view := func(f *Frame) {
		tree, _ := f.Root().Tree(nil)
		tree.TreeBranch("a", "a", false)
		tree.TreeBranch("b", "b", false)
		tree.TreeBranch("c", "c", false, Class("tiny"))
	}
	r.Build(view)
	r.Redraw()
	r.Build(view)
	toggles := map[string]string{} // toggle id -> branch value
	var walk func(e *element)
	walk = func(e *element) {
		if e.typ == "treetoggle" {
			toggles[idKey(e.identity)] = e.parent.value
		}
		for _, c := range e.children {
			walk(c)
		}
	}
	walk(r.committed)
	if len(toggles) != 3 {
		t.Fatalf("toggles %v", toggles)
	}
	painted := map[string]bool{}
	for _, c := range r.output.Display {
		for id, v := range toggles {
			if c.Op == "rect" && (c.ID == id || strings.HasPrefix(c.ID, id+"/")) {
				painted[v] = true
			}
		}
	}
	if !painted["a"] || !painted["b"] || painted["c"] {
		t.Fatalf("painted chevrons %v", painted)
	}
}

// Widgets under two detached nodes share the inert identity but not state.
func TestDetachedWidgetsOwnState(t *testing.T) {
	r := newRuntime()
	var a, b *widgetState
	r.Build(func(f *Frame) {
		f.Root()
		a = f.widget(detached(f, "box").Box().element)
		b = f.widget(detached(f, "box").Box().element)
	})
	if a == nil || a == b || len(r.widgets) != 0 {
		t.Fatalf("shared state %p %p, stored %d", a, b, len(r.widgets))
	}
}
