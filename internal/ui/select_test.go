package ui

import (
	"testing"

	"bnema.dev/nefergui/internal/css"
)

func selectRuntime() *runtime {
	r := newRuntime()
	r.width, r.height = 400, 300
	r.styles = css.Compile(css.UA(), css.Parse(`text,menuarrow{display:block;height:20px} select{width:120px;height:24px} menuitem{height:20px} pressable{width:400px;height:300px}`))
	return r
}

func selectText(r *runtime) string {
	return r.committed.children[0].children[0].text
}

func TestSelectPick(t *testing.T) {
	r := selectRuntime()
	value := "B"
	changes := 0
	view := func(f *Frame) {
		if f.Root().Select("Letter", []string{"A", "B", "C"}, &value).Changed() {
			changes++
		}
	}
	r.Build(view)
	if got := selectText(r); got != "B" {
		t.Fatalf("shown %q", got)
	}
	click(r, view, 5, 5)
	settle(r, view)
	if got := highlighted(r); len(got) != 1 || got[0] != 1 {
		t.Fatalf("highlight on open %v, want [1]", got)
	}
	items := r.topLayer().children[0].children
	if r.state.flags(items[1])&css.Checked == 0 || r.state.flags(items[0])&css.Checked != 0 {
		t.Fatal("current option not the only checked item")
	}
	press(r, view, "down")
	press(r, view, "return")
	if value != "C" || changes != 1 || r.topLayer() != nil {
		t.Fatalf("pick: value %q, changes %d", value, changes)
	}
	if got := selectText(r); got != "C" {
		t.Fatalf("shown after pick %q", got)
	}
	// Keyboard open highlights the current option too.
	press(r, view, "down")
	if got := highlighted(r); len(got) != 1 || got[0] != 2 {
		t.Fatalf("keyboard open highlight %v, want [2]", got)
	}
	// Picking the current value closes without a change.
	press(r, view, "return")
	if value != "C" || changes != 1 || r.topLayer() != nil {
		t.Fatalf("same pick: value %q, changes %d, open %v", value, changes, r.topLayer() != nil)
	}
}

func TestSelectNeverOpens(t *testing.T) {
	for name, sel := range map[string]func(*Frame){
		"nil":      func(f *Frame) { f.Root().Select("x", []string{"A"}, nil) },
		"disabled": func(f *Frame) { v := "A"; f.Root().Select("x", []string{"A"}, &v, Disabled(true)) },
	} {
		r := selectRuntime()
		r.Build(sel)
		click(r, sel, 5, 5)
		settle(r, sel)
		if r.topLayer() != nil {
			t.Fatalf("%s select opened", name)
		}
	}
}

func TestSelectUnknownValue(t *testing.T) {
	r := selectRuntime()
	value := "Z"
	r.Build(func(f *Frame) { f.Root().Select("x", []string{"A"}, &value) })
	if got := selectText(r); got != "" || value != "Z" {
		t.Fatalf("shown %q, value %q", got, value)
	}
}

func rightClick(r *runtime, view func(*Frame), x, y float64) {
	at := tick()
	r.route(platformInput{Kind: "press", Button: pointerSecondary, X: x, Y: y, Time: at})
	r.Build(view)
	r.route(platformInput{Kind: "release", Button: pointerSecondary, X: x, Y: y, Time: at})
	settle(r, view)
}

func TestContextMenuAtPoint(t *testing.T) {
	r := selectRuntime()
	view := func(f *Frame) {
		area, _ := f.Root().Pressable()
		m, _ := area.ContextMenu()
		m.Item("Copy")
	}
	r.Build(view)
	for _, p := range [][2]float64{{50, 60}, {120, 30}} {
		rightClick(r, view, p[0], p[1])
		l := r.topLayer()
		if l == nil {
			t.Fatalf("no menu at %v", p)
		}
		b := resultByID(r.output.Tree, idKey(l.children[0].identity)).Border
		if b.X != p[0] || b.Y != p[1] {
			t.Fatalf("panel at %v,%v, want %v", b.X, b.Y, p)
		}
	}
	rightClick(r, view, 390, 290)
	b := resultByID(r.output.Tree, idKey(r.topLayer().children[0].identity)).Border
	if b.X+b.W > 400 || b.Y+b.H > 300 {
		t.Fatalf("panel %+v not clamped to the viewport", b)
	}
}

func TestContextMenuNotPressable(t *testing.T) {
	for name, target := range map[string]func(Node) Node{
		"box": func(n Node) Node { return n.Box() },
		"menubutton": func(n Node) Node {
			n.MenuButton("File")
			return Node{n.frame, n.element.children[len(n.element.children)-1], n.generation}
		},
	} {
		r := selectRuntime()
		var diags []string
		view := func(f *Frame) {
			if _, ok := target(f.Root()).ContextMenu(); ok {
				t.Fatalf("context menu opened on a %s", name)
			}
			diags = f.Diagnostics()
		}
		r.Build(view)
		rightClick(r, view, 5, 5)
		if r.topLayer() != nil {
			t.Fatalf("%s: a menu opened", name)
		}
		if debugDiagnostics && (len(diags) != 1 || diags[0] != "ContextMenu used on a node that is not a Pressable") {
			t.Fatalf("%s: diagnostics %q", name, diags)
		}
		if !debugDiagnostics && len(diags) != 0 {
			t.Fatalf("%s: diagnostics without debug %q", name, diags)
		}
	}
}

func TestContextMenuOptions(t *testing.T) {
	r := selectRuntime()
	r.styles = css.Compile(css.UA(), css.Parse(`text,menuarrow{display:block;height:20px} menuitem{height:20px} pressable{width:100px;height:40px} .ctx{min-width:300px}`))
	b := true
	var diags []string
	view := func(f *Frame) {
		area, _ := f.Root().Pressable()
		m, _ := area.ContextMenu(Open(&b), Class("ctx"), ID("menu"), Key("k"), Tooltip("t"))
		m.Item("Copy")
		diags = f.Diagnostics()
	}
	r.Build(view)
	l := r.topLayer()
	if l == nil {
		t.Fatal("Open(true) did not open the menu")
	}
	panel := l.children[0]
	b0 := resultByID(r.output.Tree, idKey(panel.identity)).Border
	if b0.X != 0 || b0.Y != 40 {
		t.Fatalf("panel at %v,%v, want below the pressable at 0,40", b0.X, b0.Y)
	}
	if panel.id != "menu" || b0.W < 300 {
		t.Fatalf("panel id %q width %v; ID and Class not applied", panel.id, b0.W)
	}
	if panel.identity.explicit {
		t.Fatal("Key applied to the panel")
	}
	want := 0
	if debugDiagnostics {
		want = 1
	}
	if len(diags) != want || (want == 1 && diags[0] != "ContextMenu ignores Key, RequestFocus and Tooltip") {
		t.Fatalf("diagnostics %q", diags)
	}
	// A secondary press moves it to the point.
	rightClick(r, view, 30, 20)
	b1 := resultByID(r.output.Tree, idKey(r.topLayer().children[0].identity)).Border
	if b1.X != 30 || b1.Y != 20 {
		t.Fatalf("panel at %v,%v after a right-click, want 30,20", b1.X, b1.Y)
	}
}

func TestContextMenuRequestFocusDiagnostic(t *testing.T) {
	for _, tc := range []struct {
		name    string
		options []MenuOption
		ignored bool
	}{
		{name: "no options"},
		{name: "RequestFocus only", options: []MenuOption{RequestFocus(true)}, ignored: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := selectRuntime()
			r.Build(func(f *Frame) {
				area, _ := f.Root().Pressable()
				area.ContextMenu(tc.options...)
			})
			diags := r.frame.Diagnostics()
			if tc.ignored && debugDiagnostics {
				if len(diags) != 1 || diags[0] != "ContextMenu ignores Key, RequestFocus and Tooltip" {
					t.Fatalf("expected RequestFocus diagnostic, got %q", diags)
				}
			} else if len(diags) != 0 {
				t.Fatalf("unexpected diagnostics %q", diags)
			}
		})
	}
}
