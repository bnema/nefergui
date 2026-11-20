package ui

import (
	"strings"
	"testing"

	"bnema.dev/nefergui/internal/css"
)

type tabsHarness struct {
	r        *runtime
	selected string
	disabled string
	changes  int
	values   map[string]string
	view     func(*Frame)
}

func newTabsHarness(selected string) *tabsHarness {
	h := &tabsHarness{r: newRuntime(), selected: selected, values: map[string]string{"a": "", "b": "", "c": ""}}
	h.r.styles = css.Compile(css.UA(), css.Parse(`tab {width:60px;height:24px} input {width:100px;height:24px}`))
	h.view = func(f *Frame) {
		root := f.Root()
		root.Button("Before", Key("before"))
		tabs := root.Tabs(Key("tabs"))
		for _, v := range []string{"a", "b", "c"} {
			if tabs.Tab(strings.ToUpper(v), v, &h.selected, Key(v), Disabled(v == h.disabled)).Changed() {
				h.changes++
			}
		}
		if h.selected != "" {
			v := h.values[h.selected]
			root.TabPanel(h.selected).Input("Field", &v, Key("field"))
			h.values[h.selected] = v
		}
		root.Button("After", Key("after"))
	}
	h.r.Build(h.view)
	return h
}

func (h *tabsHarness) build() { h.r.Build(h.view); h.r.Build(h.view) }

func (h *tabsHarness) press(name string) {
	h.r.route(key(name))
	h.r.Build(h.view)
	h.r.Build(h.view)
}

func (h *tabsHarness) focusKey() string {
	if h.r.state.focus == nil {
		return ""
	}
	return h.r.state.focus.key
}

func (h *tabsHarness) tab(v string) *element {
	return h.r.lookup("root/k4:tabs/k1:" + v)
}

func TestTabClickSelectsAndChecked(t *testing.T) {
	h := newTabsHarness("a")
	n := resultByID(h.r.output.Tree, idKey(h.tab("b").identity))
	click(h.r, h.view, n.Border.X+5, n.Border.Y+5)
	h.r.Build(h.view) // the settled follow-up frame
	if h.selected != "b" || h.changes != 1 || !h.tab("b").checked || h.tab("a").checked {
		t.Fatalf("click: selected=%q changes=%d", h.selected, h.changes)
	}
	click(h.r, h.view, n.Border.X+5, n.Border.Y+5)
	if h.changes != 1 {
		t.Fatal("click on the selected tab reported a change")
	}
}

func TestTabRovingTabStop(t *testing.T) {
	h := newTabsHarness("b")
	var stops []string
	for range 4 {
		h.press("tab")
		stops = append(stops, h.focusKey())
	}
	if got := strings.Join(stops, ","); got != "before,b,field,after" {
		t.Fatalf("Tab order %s", got)
	}

	h = newTabsHarness("")
	h.disabled = "a"
	h.r.Build(h.view)
	h.press("tab")
	h.press("tab")
	if h.focusKey() != "b" {
		t.Fatalf("no selection: focus %q, want first enabled tab", h.focusKey())
	}
	h.press("tab")
	if h.focusKey() != "after" {
		t.Fatalf("second tab stop %q", h.focusKey())
	}
}

func TestTabArrowsWrapAndSkipDisabled(t *testing.T) {
	h := newTabsHarness("a")
	h.disabled = "b"
	h.r.Build(h.view)
	h.press("tab")
	h.press("tab")
	for _, step := range []struct{ key, want string }{
		{"right", "c"}, {"right", "a"}, {"left", "c"}, {"home", "a"}, {"end", "c"}, {"down", "a"}, {"up", "c"},
	} {
		h.press(step.key)
		if h.selected != step.want || h.focusKey() != step.want || !h.r.state.visible {
			t.Fatalf("%s: selected=%q focus=%q visible=%v", step.key, h.selected, h.focusKey(), h.r.state.visible)
		}
	}
	h.r.route(platformInput{Kind: "key", Key: keyEvent{Name: "right", Pressed: true, Repeat: true}})
	h.r.Build(h.view)
	h.r.Build(h.view)
	if h.selected != "a" {
		t.Fatalf("repeat: %q", h.selected)
	}
}

func TestTabPanelIdentitiesDistinctPerValue(t *testing.T) {
	h := newTabsHarness("a")
	h.press("tab")
	h.press("tab")
	h.press("tab")
	if h.focusKey() != "field" {
		t.Fatalf("focus %q", h.focusKey())
	}
	h.r.route(platformInput{Kind: "key", Key: keyEvent{Text: "x", Pressed: true}})
	h.r.Build(h.view)
	if h.values["a"] != "x" {
		t.Fatalf("typed %q", h.values["a"])
	}
	panelA := h.r.lookup("root/k4:tabs").parent.children[2].identity.path
	editorA := h.r.edits[idKey(h.r.lookup("root/k4:tabs").parent.children[2].children[0].identity)]
	h.selected = "b"
	h.r.Redraw()
	h.r.Build(h.view)
	panelB := h.r.lookup("root/k4:tabs").parent.children[2].identity.path
	editorB := h.r.edits[idKey(h.r.lookup("root/k4:tabs").parent.children[2].children[0].identity)]
	if editorA == nil || editorA == editorB {
		t.Fatal("panels share an editor")
	}
	if panelA == panelB || h.values["b"] != "" {
		t.Fatalf("panels share identity %q or value %q", panelA, h.values["b"])
	}
	h.selected = "a"
	h.r.Redraw()
	h.r.Build(h.view)
	if h.values["a"] != "x" {
		t.Fatalf("panel a lost value %q", h.values["a"])
	}
}

func TestTabPanelAuthorKeyOverrides(t *testing.T) {
	r := newRuntime()
	r.Build(func(f *Frame) { f.Root().TabPanel("a", Key("mine")) })
	if got := r.committed.children[0].identity.key; got != "mine" {
		t.Fatalf("key %q", got)
	}
	r.Redraw()
	r.Build(func(f *Frame) { f.Root().TabPanel("a") })
	if got := r.committed.children[0].identity.key; got != "a" {
		t.Fatalf("value key %q", got)
	}
}

func TestTabStopAfterDragOffUnselectedTab(t *testing.T) {
	for _, c := range []struct{ key, want string }{{"tab", "field"}, {"iso_left_tab", "before"}} {
		h := newTabsHarness("a")
		n := resultByID(h.r.output.Tree, idKey(h.tab("c").identity))
		h.r.route(platformInput{Kind: "press", Button: pointerPrimary, X: n.Border.X + 3, Y: n.Border.Y + 3, Time: tick()})
		h.r.Build(h.view)
		h.r.route(platformInput{Kind: "motion", X: 500, Y: 500})
		h.r.route(platformInput{Kind: "release", Button: pointerPrimary, X: 500, Y: 500, Time: tick()})
		h.build()
		if h.focusKey() != "c" || h.selected != "a" {
			t.Fatalf("drag off: focus %q selected %q", h.focusKey(), h.selected)
		}
		h.press(c.key)
		if h.focusKey() != c.want {
			t.Fatalf("%s from unselected focused tab: focus %q want %q", c.key, h.focusKey(), c.want)
		}
	}
}

func TestTabStopSkipsHiddenTabs(t *testing.T) {
	for _, c := range []struct{ selected, want string }{{"b", "a"}, {"", "b"}} {
		r := newRuntime()
		r.styles = css.Compile(css.UA(), css.Parse(`tab {width:60px;height:24px} tab.hidden {display:none}`))
		selected := c.selected
		hidden := "b"
		if selected == "" {
			hidden = "a"
		}
		view := func(f *Frame) {
			tabs := f.Root().Tabs(Key("tabs"))
			for _, v := range []string{"a", "b", "c"} {
				if v == hidden {
					tabs.Tab(v, v, &selected, Key(v), Class("hidden"))
				} else {
					tabs.Tab(v, v, &selected, Key(v))
				}
			}
		}
		r.Build(view)
		r.route(key("tab"))
		r.Build(view)
		if r.state.focus == nil || r.state.focus.key != c.want {
			t.Fatalf("selected %q with %q hidden: focus %v want %q", c.selected, hidden, r.state.focus, c.want)
		}
	}
}
