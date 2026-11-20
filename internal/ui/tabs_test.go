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

func TestTabPanelKeepsStatePerValue(t *testing.T) {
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
	h.selected = "b"
	h.r.Redraw()
	h.r.Build(h.view)
	panelB := h.r.lookup("root/k4:tabs").parent.children[2].identity.path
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

func TestAllocTabs(t *testing.T) {
	selected := "b"
	buttons := steadyAllocs(t, func(f *Frame) {
		root := f.Root()
		row := root.Row()
		for _, v := range []string{"a", "b", "c"} {
			row.Button(v, Key(v))
		}
		root.Box(Key("b")).Text("panel")
	})
	tabs := steadyAllocs(t, func(f *Frame) {
		root := f.Root()
		row := root.Tabs()
		for _, v := range []string{"a", "b", "c"} {
			row.Tab(v, v, &selected, Key(v))
		}
		root.TabPanel(selected).Text("panel")
	})
	t.Logf("buttons=%v tabs=%v", buttons, tabs)
	if tabs > buttons {
		t.Fatalf("tabs allocs %v > buttons %v", tabs, buttons)
	}
}
