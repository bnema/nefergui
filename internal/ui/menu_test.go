package ui

import (
	"testing"

	"bnema.dev/nefergui/internal/css"
)

func menuRuntime() *runtime {
	r := newRuntime()
	r.width, r.height = 400, 300
	r.styles = css.Compile(css.UA(), css.Parse(`text{display:block;height:20px} menubutton{width:80px;height:24px} menuitem{height:20px}`))
	return r
}

// menuItemBox is the border box of committed menu item i of the top menu layer.
func menuItemBox(t *testing.T, r *runtime, i int) (x, y float64) {
	t.Helper()
	l := r.topLayer()
	if l == nil {
		t.Fatal("no menu open")
	}
	var items []*element
	for _, c := range l.children[0].children {
		if c.typ == "menuitem" {
			items = append(items, c)
		}
	}
	res := resultByID(r.output.Tree, idKey(items[i].identity))
	return res.Border.X + 2, res.Border.Y + 2
}

func TestMenuClickToggles(t *testing.T) {
	r := menuRuntime()
	open := false
	view := func(f *Frame) {
		_, open = f.Root().MenuButton("File")
	}
	r.Build(view)
	click(r, view, 5, 5)
	if !open || r.topLayer() == nil {
		t.Fatal("click did not open the menu")
	}
	click(r, view, 5, 5)
	if open || r.topLayer() != nil {
		t.Fatal("second click did not close the menu")
	}
}

func TestMenuItemActivation(t *testing.T) {
	r := menuRuntime()
	hits, off := 0, 0
	open := false
	view := func(f *Frame) {
		var m Menu
		m, open = f.Root().MenuButton("File")
		if m.Item("New").Activated() {
			hits++
		}
		m.Separator()
		if m.Item("Off", Disabled(true)).Activated() {
			off++
		}
	}
	r.Build(view)
	click(r, view, 5, 5)
	x, y := menuItemBox(t, r, 1)
	click(r, view, x, y)
	if off != 0 || !open {
		t.Fatalf("disabled item: activations %d, open %v", off, open)
	}
	x, y = menuItemBox(t, r, 0)
	click(r, view, x, y)
	r.Build(view) // the settled follow-up frame
	if hits != 1 || open || r.topLayer() != nil {
		t.Fatalf("activation: hits %d, open %v", hits, open)
	}
}

func TestMenuOpenOption(t *testing.T) {
	r := menuRuntime()
	b := false
	hits := 0
	view := func(f *Frame) {
		m, _ := f.Root().MenuButton("File", Open(&b))
		if m.Item("New").Activated() {
			hits++
		}
	}
	r.Build(view)
	if r.topLayer() != nil {
		t.Fatal("open while b is false")
	}
	b = true
	r.Redraw()
	r.Build(view)
	if r.topLayer() == nil {
		t.Fatal("b = true did not open the menu")
	}
	x, y := menuItemBox(t, r, 0)
	click(r, view, x, y)
	if hits != 1 || b {
		t.Fatalf("activation: hits %d, b %v", hits, b)
	}
	b = true
	r.Redraw()
	r.Build(view)
	b = false
	r.Redraw()
	r.Build(view)
	if r.topLayer() != nil || b {
		t.Fatal("b = false did not close the menu")
	}
}

// highlighted lists the committed highlighted item indexes of the top menu.
func highlighted(r *runtime) []int {
	var got []int
	l := r.topLayer()
	if l == nil {
		return nil
	}
	i := 0
	for _, c := range l.children[0].children {
		if c.typ == "menuitem" {
			if c.highlighted {
				got = append(got, i)
			}
			i++
		}
	}
	return got
}

func press(r *runtime, view func(*Frame), name string) {
	r.route(key(name))
	r.Build(view)
	r.Build(view) // settled follow-up frame
}

func fourItems(hits *[4]int, open *bool) func(*Frame) {
	return func(f *Frame) {
		root := f.Root()
		m, ok := root.MenuButton("File", Key("file"))
		*open = ok
		for i, label := range []string{"A", "B", "Off", "D"} {
			if m.Item(label, Disabled(label == "Off")).Activated() {
				hits[i]++
			}
		}
		root.MenuButton("Next", Key("next"))
	}
}

func TestMenuKeyNavigation(t *testing.T) {
	r := menuRuntime()
	var hits [4]int
	var open bool
	view := fourItems(&hits, &open)
	r.Build(view)
	click(r, view, 5, 5)
	for _, step := range []struct {
		key  string
		want int
	}{{"down", 0}, {"down", 1}, {"down", 3}, {"down", 0}, {"up", 3}, {"up", 1}, {"home", 0}, {"end", 3}} {
		press(r, view, step.key)
		if got := highlighted(r); len(got) != 1 || got[0] != step.want {
			t.Fatalf("%s: highlighted %v, want [%d]", step.key, got, step.want)
		}
	}
	press(r, view, "return")
	if hits != [4]int{0, 0, 0, 1} || open {
		t.Fatalf("return: hits %v, open %v", hits, open)
	}
	click(r, view, 5, 5)
	press(r, view, "up")
	press(r, view, "space")
	if hits != [4]int{0, 0, 0, 2} || open {
		t.Fatalf("space: hits %v, open %v", hits, open)
	}
}

func TestMenuPointerThenKey(t *testing.T) {
	r := menuRuntime()
	var hits [4]int
	var open bool
	view := fourItems(&hits, &open)
	r.Build(view)
	click(r, view, 5, 5)
	x, y := menuItemBox(t, r, 0)
	r.route(platformInput{Kind: "motion", X: x, Y: y})
	r.Build(view)
	r.Build(view)
	if got := highlighted(r); len(got) != 1 || got[0] != 0 {
		t.Fatalf("pointer: highlighted %v", got)
	}
	press(r, view, "down")
	if got := highlighted(r); len(got) != 1 || got[0] != 1 {
		t.Fatalf("down after pointer: highlighted %v", got)
	}
}

func TestMenuTabCloses(t *testing.T) {
	r := menuRuntime()
	var hits [4]int
	var open bool
	view := fourItems(&hits, &open)
	r.Build(view)
	click(r, view, 5, 5)
	if !open {
		t.Fatal("not open")
	}
	press(r, view, "tab")
	if open || r.topLayer() != nil {
		t.Fatal("tab did not close the menu")
	}
	if e := r.lookup(idKey(r.state.focus)); e == nil || e.key != "next" {
		t.Fatal("tab did not move focus to the next trigger")
	}
}

func TestMenuItemHoverIsHighlight(t *testing.T) {
	r := menuRuntime()
	var hits [4]int
	var open bool
	view := fourItems(&hits, &open)
	r.Build(view)
	click(r, view, 5, 5)
	x, y := menuItemBox(t, r, 0)
	r.route(platformInput{Kind: "motion", X: x, Y: y})
	r.Build(view)
	r.Build(view)
	press(r, view, "down")
	l := r.topLayer()
	var hovered []int
	i := 0
	for _, c := range l.children[0].children {
		if c.typ == "menuitem" {
			if r.state.flags(c)&css.Hover != 0 {
				hovered = append(hovered, i)
			}
			i++
		}
	}
	if len(hovered) != 1 || hovered[0] != 1 {
		t.Fatalf(":hover items %v, want [1] while the pointer rests on item 0", hovered)
	}
}

func TestMenuDownOpensFocusedTrigger(t *testing.T) {
	r := menuRuntime()
	var open bool
	view := func(f *Frame) {
		var m Menu
		m, open = f.Root().MenuButton("File")
		m.Item("Off", Disabled(true))
		m.Item("B")
	}
	r.Build(view)
	press(r, view, "tab")
	if open {
		t.Fatal("open after tab")
	}
	press(r, view, "down")
	if got := highlighted(r); !open || len(got) != 1 || got[0] != 1 {
		t.Fatalf("down: open %v, highlighted %v, want [1]", open, got)
	}
}

func TestMenuEnterOpensWithHighlight(t *testing.T) {
	for _, name := range []string{"return", "space"} {
		r := menuRuntime()
		var open bool
		view := func(f *Frame) {
			var m Menu
			m, open = f.Root().MenuButton("File")
			m.Item("A")
		}
		r.Build(view)
		press(r, view, "tab")
		press(r, view, name)
		if name == "space" {
			r.route(platformInput{Kind: "key", Key: keyEvent{Name: "space"}})
			r.Build(view)
			r.Build(view)
		}
		if got := highlighted(r); !open || len(got) != 1 || got[0] != 0 {
			t.Fatalf("%s: open %v, highlighted %v", name, open, got)
		}
	}
}

func TestMenuHighlightScroll(t *testing.T) {
	r := menuRuntime()
	r.height = 200
	view := func(f *Frame) {
		m, _ := f.Root().MenuButton("File")
		for range 40 {
			m.Item("item")
		}
	}
	r.Build(view)
	click(r, view, 5, 5)
	press(r, view, "end")
	l := r.topLayer()
	panel := resultByID(r.output.Tree, idKey(l.children[0].identity))
	items := l.children[0].children
	last := resultByID(r.output.Tree, idKey(items[len(items)-1].identity))
	if !panel.Clipped || last.Border.Y < panel.Clip.Y || last.Border.Y+last.Border.H > panel.Clip.Y+panel.Clip.H {
		t.Fatalf("last item %+v outside clip %+v", last.Border, panel.Clip)
	}
}

// Items and separators stretch to the panel content width, with real text,
// both when the panel min-width and when the longest label sets its width.
func TestMenuItemsFillPanel(t *testing.T) {
	for _, long := range []string{"Open", "A much longer item label than min-width"} {
		r := demoRuntime(t)
		r.width, r.height = 800, 600
		open := true
		view := func(f *Frame) {
			m, _ := f.Root().MenuButton("File", Open(&open))
			m.Item("New")
			m.Separator()
			m.Item(long)
			m.Item("Quit")
		}
		r.Redraw()
		if !r.Build(view) {
			t.Fatal("build failed")
		}
		l := r.topLayer()
		if l == nil || l.layerKind != layerMenu {
			t.Fatal("menu not open")
		}
		panel := resultByID(r.output.Tree, idKey(l.children[0].identity))
		for _, c := range l.children[0].children {
			res := resultByID(r.output.Tree, idKey(c.identity))
			if res.Border.X != panel.Content.X || res.Border.W != panel.Content.W {
				t.Fatalf("%q: %s border %+v, panel content %+v", long, c.typ, res.Border, panel.Content)
			}
		}
	}
}

// Picking an item with the pointer keeps focus on the trigger, so Down
// reopens the menu.
func TestMenuItemPressKeepsTriggerFocus(t *testing.T) {
	r := menuRuntime()
	var open bool
	var hits [4]int
	view := fourItems(&hits, &open)
	r.Build(view)
	click(r, view, 5, 5)
	if !open {
		t.Fatal("menu did not open")
	}
	x, y := menuItemBox(t, r, 0)
	click(r, view, x, y)
	r.Build(view)
	if hits[0] != 1 || open {
		t.Fatalf("pick: hits=%v open=%v", hits, open)
	}
	if e := r.lookup(idKey(r.state.focus)); e == nil || e.typ != "menubutton" {
		t.Fatalf("focus after pick: %+v", e)
	}
	press(r, view, "down")
	if !open {
		t.Fatal("Down did not reopen the menu")
	}
}

func TestMenuPointerRehighlights(t *testing.T) {
	r := menuRuntime()
	var hits [4]int
	var open bool
	view := fourItems(&hits, &open)
	r.Build(view)
	click(r, view, 5, 5)
	x, y := menuItemBox(t, r, 0)
	r.route(platformInput{Kind: "motion", X: x, Y: y})
	settle(r, view)
	press(r, view, "down")
	if got := highlighted(r); len(got) != 1 || got[0] != 1 {
		t.Fatalf("down: highlighted %v", got)
	}
	// Moving inside the same item takes the highlight back.
	r.route(platformInput{Kind: "motion", X: x + 1, Y: y})
	settle(r, view)
	if got := highlighted(r); len(got) != 1 || got[0] != 0 {
		t.Fatalf("motion: highlighted %v, want [0]", got)
	}
}

func TestMenuKeysBeforeBuild(t *testing.T) {
	r := menuRuntime()
	var hits [4]int
	var open bool
	view := fourItems(&hits, &open)
	r.Build(view)
	click(r, view, 5, 5)
	settle(r, view)
	r.route(key("down"))
	r.route(key("down"))
	settle(r, view)
	if got := highlighted(r); len(got) != 1 || got[0] != 1 {
		t.Fatalf("down, down: highlighted %v, want [1]", got)
	}
	r.route(key("down"))
	r.route(key("return"))
	settle(r, view)
	if hits != [4]int{0, 0, 0, 1} || open {
		t.Fatalf("down, return: hits %v, open %v", hits, open)
	}
}

func TestMenuTabWithoutFocusMoveRedraws(t *testing.T) {
	r := menuRuntime()
	var open bool
	view := func(f *Frame) {
		var m Menu
		m, open = f.Root().MenuButton("File")
		m.Item("A")
	}
	r.Build(view)
	press(r, view, "tab")
	press(r, view, "down")
	if !open {
		t.Fatal("setup: menu closed")
	}
	r.redraw = false
	r.route(key("tab")) // the trigger is the only focusable control
	if !r.redraw || len(r.pending) == 0 {
		t.Fatal("tab dismissal did not request a frame")
	}
	settle(r, view)
	if open {
		t.Fatal("tab did not close the menu")
	}
}

// duringBuild wraps view so the next Build routes keys while it runs, after
// the generation increment and before the commit.
func duringBuild(r *runtime, view func(*Frame), keys *[]string) func(*Frame) {
	return func(f *Frame) {
		view(f)
		for _, k := range *keys {
			r.route(key(k))
		}
		*keys = nil
	}
}

func TestMenuKeysDuringBuild(t *testing.T) {
	r := menuRuntime()
	var hits [4]int
	var open bool
	var keys []string
	view := duringBuild(r, fourItems(&hits, &open), &keys)
	r.Build(view)
	click(r, view, 5, 5)
	settle(r, view)
	r.route(key("down")) // A
	settle(r, view)
	r.route(key("down")) // B, queued before the build
	keys = []string{"down"}
	r.Build(view) // routes down (D, skipping Off) while B is still being built
	settle(r, view)
	if got := highlighted(r); len(got) != 1 || got[0] != 3 {
		t.Fatalf("down during build: highlighted %v, want [3]", got)
	}
	r.route(key("home"))
	settle(r, view)
	keys = []string{"down"}
	r.Redraw()
	r.Build(view) // routes down to B while A is committed
	r.route(key("return"))
	settle(r, view)
	if hits != [4]int{0, 1, 0, 0} || open {
		t.Fatalf("down during build, return: hits %v, open %v", hits, open)
	}
}

func TestMenuPendingDoesNotLeakIntoReopenedMenu(t *testing.T) {
	r := menuRuntime()
	var hits [4]int
	var open bool
	var keys []string
	view := duringBuild(r, fourItems(&hits, &open), &keys)
	r.Build(view)
	click(r, view, 5, 5)
	settle(r, view)
	r.route(key("down"))
	r.route(key("down")) // pending B
	r.route(key("escape"))
	settle(r, view)
	if open {
		t.Fatal("escape did not close the menu")
	}
	click(r, view, 5, 5)
	settle(r, view)
	if got := highlighted(r); len(got) != 0 {
		t.Fatalf("reopened menu: highlighted %v, want none", got)
	}
	r.route(key("down"))
	settle(r, view)
	if got := highlighted(r); len(got) != 1 || got[0] != 0 {
		t.Fatalf("reopened menu, down: highlighted %v, want [0]", got)
	}
}

func TestMenuPendingSurvivesFailedBuild(t *testing.T) {
	r := menuRuntime()
	var hits [4]int
	var open bool
	deep := false
	view := func(f *Frame) {
		root := f.Root()
		m, ok := root.MenuButton("File", Key("file"))
		open = ok
		for i, label := range []string{"A", "B", "Off", "D"} {
			if m.Item(label, Disabled(label == "Off")).Activated() {
				hits[i]++
			}
		}
		if deep {
			n := root
			for range 300 { // deeper than layout allows
				n = n.Box()
			}
		}
	}
	r.Build(view)
	click(r, view, 5, 5)
	settle(r, view)
	r.route(key("down")) // A
	settle(r, view)
	r.route(key("down")) // pending B
	deep = true
	failed := !r.Build(view)
	deep = false
	if !failed || r.layoutErr == nil {
		t.Fatal("too deep layout committed")
	}
	r.route(key("down")) // continues from pending B to D
	settle(r, view)
	if got := highlighted(r); len(got) != 1 || got[0] != 3 {
		t.Fatalf("down, failed build, down: highlighted %v, want [3]", got)
	}
	if !open {
		t.Fatal("menu closed")
	}
}

func TestMenuKeysFromOtherGoroutineDuringBuild(t *testing.T) {
	r := menuRuntime()
	var hits [4]int
	var open bool
	base := fourItems(&hits, &open)
	r.Build(base)
	click(r, base, 5, 5)
	settle(r, base)
	r.route(key("down")) // A
	settle(r, base)
	r.route(key("down")) // pending B
	building, routed := make(chan struct{}), make(chan struct{})
	go func() {
		<-building
		r.route(key("down")) // D, from pending B
		close(routed)
	}()
	r.Build(func(f *Frame) {
		base(f)
		close(building)
		<-routed
	})
	settle(r, base)
	if got := highlighted(r); len(got) != 1 || got[0] != 3 {
		t.Fatalf("down from another goroutine during build: highlighted %v, want [3]", got)
	}
}

func TestMenuPointerHighlightDuringBuild(t *testing.T) {
	r := menuRuntime()
	var hits [4]int
	var open bool
	base := fourItems(&hits, &open)
	r.Build(base)
	click(r, base, 5, 5)
	settle(r, base)
	r.route(key("down")) // A
	settle(r, base)
	var items []*element
	for _, c := range r.topLayer().children[0].children {
		if c.typ == "menuitem" {
			items = append(items, c)
		}
	}
	res := resultByID(r.output.Tree, idKey(items[3].identity))
	r.Redraw()
	r.Build(func(f *Frame) {
		base(f)
		r.route(platformInput{Kind: "motion", X: res.Border.X + 2, Y: res.Border.Y + 2}) // D
	})
	r.route(key("up")) // continues from pending D to B
	settle(r, base)
	if got := highlighted(r); len(got) != 1 || got[0] != 1 {
		t.Fatalf("pointer during build, up: highlighted %v, want [1]", got)
	}
}

func TestMenuKeysWrapBeforeBuild(t *testing.T) {
	r := menuRuntime()
	var hits [4]int
	var open bool
	view := fourItems(&hits, &open)
	r.Build(view)
	click(r, view, 5, 5)
	settle(r, view)
	r.route(key("down")) // A
	r.route(key("down")) // B
	settle(r, view)
	r.route(key("down")) // D
	r.route(key("down")) // wraps to A, an earlier item than D
	settle(r, view)
	if got := highlighted(r); len(got) != 1 || got[0] != 0 {
		t.Fatalf("down, down wrapping in one frame: highlighted %v, want [0]", got)
	}
}
