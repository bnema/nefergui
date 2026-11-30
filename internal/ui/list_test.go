package ui

import (
	"slices"
	"strings"
	"testing"
)

type listHarness struct {
	r          *runtime
	sel        *Selection
	items      []string
	disabled   string
	checkbox   bool
	itemHeight string
	checked    bool
	toggled    int
	changed    int
	activated  []string
	diagnostic []string
}

func newList(sel *Selection) *listHarness {
	h := &listHarness{r: newRuntime(), sel: sel, items: []string{"a", "b", "c", "d", "e"}}
	h.r.width, h.r.height = 400, 400
	h.build()
	return h
}

func (h *listHarness) view(f *Frame) {
	list, ev := f.Root().List(h.sel, Key("list"))
	for _, v := range h.items {
		item := list.ListItem(v, Disabled(v == h.disabled), Inline(h.itemHeight))
		item.Text(v)
		if h.checkbox && v == "c" {
			if item.Checkbox("check", &h.checked, Inline("height:20px;width:40px")).Changed() {
				h.toggled++
			}
		}
	}
	if ev.Changed() {
		h.changed++
	}
	if v, ok := ev.Activated(); ok {
		h.activated = append(h.activated, v)
	}
	h.diagnostic = f.Diagnostics()
}

func (h *listHarness) build() { h.r.Redraw(); h.r.Build(h.view) }

func (h *listHarness) list() *element { return h.r.committed.children[0] }

func (h *listHarness) item(v string) *element {
	for _, c := range h.list().children {
		if c.value == v {
			return c
		}
	}
	return nil
}

func (h *listHarness) click(v string, shift, ctrl bool) {
	b := resultByID(h.r.output.Tree, idKey(h.item(v).identity)).Border
	x, y := b.X+b.W-4, b.Y+b.H/2 // the right edge, clear of a nested checkbox label
	h.r.route(platformInput{Kind: "motion", X: x, Y: y})
	at := tick()
	h.r.route(platformInput{Kind: "press", X: x, Y: y, Button: pointerPrimary, Mods: testMods(shift, ctrl), Time: at})
	h.r.route(platformInput{Kind: "release", X: x, Y: y, Button: pointerPrimary, Time: at})
	h.build()
}

func (h *listHarness) selected() []string {
	out := slices.Collect(h.sel.All())
	slices.Sort(out)
	return out
}

func TestListClickGestures(t *testing.T) {
	type click struct {
		v           string
		shift, ctrl bool
	}
	for _, tc := range []struct {
		name     string
		multiple bool
		clicks   []click
		want     []string
		changed  int
	}{
		{"single click", false, []click{{v: "b"}, {v: "d"}}, []string{"d"}, 2},
		{"single ctrl is set", false, []click{{v: "b"}, {v: "d", ctrl: true}}, []string{"d"}, 2},
		{"single shift is set", false, []click{{v: "b"}, {v: "d", shift: true}}, []string{"d"}, 2},
		{"same click unchanged", false, []click{{v: "b"}, {v: "b"}}, []string{"b"}, 1},
		{"multiple ctrl toggles", true, []click{{v: "b"}, {v: "d", ctrl: true}, {v: "b", ctrl: true}, {v: "e", ctrl: true}}, []string{"d", "e"}, 4},
		{"multiple shift range", true, []click{{v: "b"}, {v: "d", shift: true}}, []string{"b", "c", "d"}, 2},
		{"shift range keeps anchor", true, []click{{v: "c"}, {v: "e", shift: true}, {v: "a", shift: true}}, []string{"a", "b", "c"}, 3},
		{"ctrl moves anchor", true, []click{{v: "a"}, {v: "c", ctrl: true}, {v: "e", shift: true}}, []string{"c", "d", "e"}, 3},
		{"shift without anchor", true, []click{{v: "c", shift: true}}, []string{"c"}, 1},
		{"plain click resets", true, []click{{v: "a"}, {v: "c", shift: true}, {v: "e"}}, []string{"e"}, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newList(&Selection{Multiple: tc.multiple})
			for _, c := range tc.clicks {
				h.click(c.v, c.shift, c.ctrl)
			}
			if got := h.selected(); !slices.Equal(got, tc.want) || h.changed != tc.changed {
				t.Fatalf("selected %v changed %d, want %v %d", got, h.changed, tc.want, tc.changed)
			}
			for _, v := range h.items {
				if h.item(v).checked != h.sel.Has(v) {
					t.Fatalf("item %s checked=%v", v, h.item(v).checked)
				}
			}
			if !h.r.state.focus.same(h.list().identity) {
				t.Fatal("click did not focus the list")
			}
		})
	}
}

func TestListDoubleClickActivates(t *testing.T) {
	h := newList(&Selection{})
	h.click("c", false, false)
	soon() // a double click
	h.click("c", false, false)
	if !slices.Equal(h.activated, []string{"c"}) || !h.sel.Has("c") {
		t.Fatalf("activated %v selected %v", h.activated, h.selected())
	}
}

func TestListNestedCheckboxKeepsItsEvent(t *testing.T) {
	h := newList(&Selection{})
	h.checkbox = true
	h.build()
	box := h.item("c").children[1]
	b := resultByID(h.r.output.Tree, idKey(box.identity)).Border
	h.r.route(platformInput{Kind: "press", X: b.X + 2, Y: b.Y + 2, Button: pointerPrimary})
	h.r.route(platformInput{Kind: "release", X: b.X + 2, Y: b.Y + 2, Button: pointerPrimary})
	h.build()
	if h.toggled != 1 || !h.checked || h.sel.Len() != 0 || h.changed != 0 {
		t.Fatalf("toggled %d checked %v selected %v", h.toggled, h.checked, h.selected())
	}
}

func TestListDisabledItemSkipped(t *testing.T) {
	h := newList(&Selection{Multiple: true})
	h.disabled = "c"
	h.build()
	h.click("c", false, false)
	if h.sel.Len() != 0 {
		t.Fatalf("disabled click selected %v", h.selected())
	}
	h.click("b", false, false)
	h.click("d", true, false)
	if got := h.selected(); !slices.Equal(got, []string{"b", "d"}) {
		t.Fatalf("range over disabled: %v", got)
	}
}

func TestListNilSelection(t *testing.T) {
	h := newList(nil)
	h.click("b", false, false)
	soon() // a double click
	h.click("b", false, false)
	if h.changed != 0 || !slices.Equal(h.activated, []string{"b"}) || h.item("b").checked {
		t.Fatalf("changed %d activated %v", h.changed, h.activated)
	}
}

func TestListItemOutsideListInert(t *testing.T) {
	r := newRuntime()
	r.width, r.height = 200, 200
	var diagnostics []string
	view := func(f *Frame) {
		f.Root().ListItem("x", Inline("height:20px"))
		diagnostics = f.Diagnostics()
	}
	r.Build(view)
	r.route(platformInput{Kind: "press", X: 5, Y: 5, Button: pointerPrimary})
	r.route(platformInput{Kind: "release", X: 5, Y: 5, Button: pointerPrimary})
	if selectContainer(r.committed.children[0]) != nil {
		t.Fatal("orphan item has a container")
	}
	for _, ev := range r.pending {
		if ev.Kind == "select" {
			t.Fatal("orphan item queued a select")
		}
	}
	if debugDiagnostics != (len(diagnostics) == 1 && strings.Contains(diagnostics[0], "outside a List")) {
		t.Fatalf("diagnostics %q", diagnostics)
	}
}
