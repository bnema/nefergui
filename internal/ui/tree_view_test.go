package ui

import (
	"slices"
	"testing"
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
}

func newTree(sel *Selection) *treeHarness {
	h := &treeHarness{r: newRuntime(), sel: sel, open: map[string]bool{"b": true, "c": true}}
	h.r.width, h.r.height = 400, 400
	h.build()
	return h
}

func (h *treeHarness) branch(n Node, label string) Node {
	g, ev := n.TreeBranch(label, label, h.open[label])
	if ev.Toggled() {
		h.toggled = append(h.toggled, label)
	}
	return g
}

func (h *treeHarness) view(f *Frame) {
	root := f.Root()
	tree, ev := root.Tree(h.sel, Key("tree"))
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
	h.r.route(platformInput{Kind: "press", X: x, Y: y, Button: pointerPrimary, Shift: shift, Ctrl: ctrl})
	h.r.route(platformInput{Kind: "release", X: x, Y: y, Button: pointerPrimary})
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
	if got := (Node{frame: &Frame{layout: h.r.output}, element: &element{prev: h.tree()}}).listOrder(); !slices.Equal(got, []string{"a", "b", "b1", "c", "c1", "d"}) {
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
