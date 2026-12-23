package ui

import (
	"testing"
	"testing/synctest"
	"time"

	"bnema.dev/nefergui/internal/css"
)

// submenuView is File > [New, More > [Deep, Deeper], Quit].
func submenuView(open *bool, deep *int) func(*Frame) {
	return func(f *Frame) {
		root := f.Root()
		root.Box(Key("pad"))
		m, ok := root.MenuButton("File", Key("file"))
		*open = ok
		m.Item("New")
		if sub, ok := m.Submenu("More"); ok {
			if sub.Item("Deep").Activated() {
				*deep++
			}
			sub.Item("Deeper")
		}
		m.Item("Quit")
	}
}

func submenuRuntime(extra string) *runtime {
	r := newRuntime()
	r.width, r.height = 400, 300
	r.styles = css.Compile(css.UA(), css.Parse(`text,menuarrow{display:block;height:20px} box{height:24px;width:20px} menubutton{width:80px;height:24px} menuitem{height:20px}`+extra))
	return r
}

func menuLayers(r *runtime) int {
	n := 0
	for _, l := range r.visibleLayers() {
		if l.layerKind == layerMenu {
			n++
		}
	}
	return n
}

func settle(r *runtime, view func(*Frame)) {
	r.Build(view)
	r.Build(view)
}

func hover(t *testing.T, r *runtime, view func(*Frame), item int) {
	t.Helper()
	var items []*element
	for _, c := range r.visibleLayers()[0].children[0].children {
		if c.typ == "menuitem" {
			items = append(items, c)
		}
	}
	res := resultByID(r.output.Tree, idKey(items[item].identity))
	x, y := res.Border.X+2, res.Border.Y+2
	r.route(platformInput{Kind: "motion", X: x, Y: y})
	settle(r, view)
}

// openFile clicks the File trigger, which sits below the 24 px pad box.
func openFile(r *runtime, view func(*Frame)) { click(r, view, 5, 30); settle(r, view) }

func TestSubmenuHoverDelay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := submenuRuntime("")
		var open bool
		var deep int
		view := submenuView(&open, &deep)
		r.Build(view)
		openFile(r, view)
		hover(t, r, view, 1)
		time.Sleep(200 * time.Millisecond)
		settle(r, view)
		if menuLayers(r) != 1 {
			t.Fatal("submenu open at 200 ms")
		}
		if _, ok := (&Renderer{rt: r}).Deadline(); !ok {
			t.Fatal("no deadline for the hover delay")
		}
		time.Sleep(100 * time.Millisecond)
		settle(r, view)
		if menuLayers(r) != 2 {
			t.Fatal("submenu closed at 300 ms")
		}
		// Moving to another parent item closes it after 300 ms, not before.
		hover(t, r, view, 2)
		time.Sleep(200 * time.Millisecond)
		settle(r, view)
		if menuLayers(r) != 2 {
			t.Fatal("submenu closed 200 ms after the pointer moved away")
		}
		time.Sleep(100 * time.Millisecond)
		settle(r, view)
		if menuLayers(r) != 1 {
			t.Fatal("submenu still open 300 ms after the pointer moved away")
		}
	})
}

func TestSubmenuKeys(t *testing.T) {
	r := submenuRuntime("")
	var open bool
	var deep int
	view := submenuView(&open, &deep)
	r.Build(view)
	openFile(r, view)
	press(r, view, "down")
	press(r, view, "down")
	press(r, view, "right")
	if menuLayers(r) != 2 {
		t.Fatal("right did not open the submenu")
	}
	if got := highlighted(r); len(got) != 1 || got[0] != 0 {
		t.Fatalf("submenu highlight %v, want [0]", got)
	}
	press(r, view, "left")
	if menuLayers(r) != 1 || !open {
		t.Fatal("left did not close only the submenu")
	}
	press(r, view, "right")
	press(r, view, "escape")
	if menuLayers(r) != 1 || !open {
		t.Fatal("escape did not close only the submenu")
	}
	press(r, view, "right")
	press(r, view, "return")
	if deep != 1 || open || menuLayers(r) != 0 {
		t.Fatalf("nested activation: deep %d, open %v, layers %d", deep, open, menuLayers(r))
	}
}

func TestSubmenuOutsidePress(t *testing.T) {
	r := submenuRuntime("")
	var open bool
	var deep int
	view := submenuView(&open, &deep)
	r.Build(view)
	openFile(r, view)
	x, y := menuItemBox(t, r, 1)
	click(r, view, x, y)
	settle(r, view)
	if menuLayers(r) != 2 {
		t.Fatal("click did not open the submenu")
	}
	click(r, view, 395, 295)
	settle(r, view)
	if open || menuLayers(r) != 0 {
		t.Fatal("outside press did not close every level")
	}
}

func TestSubmenuFlipsLeft(t *testing.T) {
	r := submenuRuntime(` menubutton{margin-left:230px}`)
	var open bool
	var deep int
	view := submenuView(&open, &deep)
	r.Build(view)
	click(r, view, 235, 30)
	settle(r, view)
	press(r, view, "down")
	press(r, view, "down")
	press(r, view, "right")
	layers := r.visibleLayers()
	if len(layers) != 2 {
		t.Fatal("submenu not open")
	}
	parent := resultByID(r.output.Tree, idKey(layers[0].children[0].identity))
	sub := resultByID(r.output.Tree, idKey(layers[1].children[0].identity))
	if sub.Border.X >= parent.Border.X {
		t.Fatalf("submenu x %v not left of parent x %v", sub.Border.X, parent.Border.X)
	}
}

// pointer rests on New, then Down highlights More and Right opens it: the
// stale pointer rest must not close the submenu again.
func TestSubmenuKeyAfterPointerRest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := submenuRuntime("")
		var open bool
		var deep int
		view := submenuView(&open, &deep)
		r.Build(view)
		openFile(r, view)
		hover(t, r, view, 0)
		time.Sleep(time.Second)
		settle(r, view)
		press(r, view, "down")
		press(r, view, "right")
		time.Sleep(time.Second)
		settle(r, view)
		if menuLayers(r) != 2 {
			t.Fatalf("submenu layers %d, want 2", menuLayers(r))
		}
	})
}

// pointer rests on More, then Down moves the highlight before the delay:
// the submenu must not open on its own.
func TestSubmenuRestThenKeyNoAutoOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := submenuRuntime("")
		var open bool
		var deep int
		view := submenuView(&open, &deep)
		r.Build(view)
		openFile(r, view)
		hover(t, r, view, 1)
		time.Sleep(100 * time.Millisecond)
		press(r, view, "down")
		time.Sleep(time.Second)
		settle(r, view)
		if menuLayers(r) != 1 {
			t.Fatalf("submenu opened from a stale pointer rest: layers %d", menuLayers(r))
		}
	})
}

// The pointer goes from More diagonally over Quit into the submenu within
// the delay: the submenu stays open.
func TestSubmenuDiagonalPath(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := submenuRuntime("")
		var open bool
		var deep int
		view := submenuView(&open, &deep)
		r.Build(view)
		openFile(r, view)
		hover(t, r, view, 1)
		time.Sleep(300 * time.Millisecond)
		settle(r, view)
		if menuLayers(r) != 2 {
			t.Fatal("submenu not open")
		}
		hover(t, r, view, 2) // crossing Quit
		time.Sleep(100 * time.Millisecond)
		x, y := menuItemBox(t, r, 0) // first item of the submenu (top layer)
		r.route(platformInput{Kind: "motion", X: x, Y: y})
		settle(r, view)
		time.Sleep(time.Second)
		settle(r, view)
		if menuLayers(r) != 2 {
			t.Fatal("submenu closed after the pointer reached it")
		}
	})
}

// After crossing Quit, the pointer rests on the submenu padding, then on a
// separator: neither is an item, and the submenu stays open.
func TestSubmenuRestOnPanel(t *testing.T) {
	for _, spot := range []string{"padding", "separator"} {
		synctest.Test(t, func(t *testing.T) {
			r := submenuRuntime("")
			view := func(f *Frame) {
				m, _ := f.Root().MenuButton("File")
				m.Item("New")
				if sub, ok := m.Submenu("More"); ok {
					sub.Item("Deep")
					sub.Separator()
					sub.Item("Deeper")
				}
				m.Item("Quit")
			}
			r.Build(view)
			click(r, view, 5, 5)
			settle(r, view)
			hover(t, r, view, 1)
			time.Sleep(300 * time.Millisecond)
			settle(r, view)
			if menuLayers(r) != 2 {
				t.Fatal("submenu not open")
			}
			hover(t, r, view, 2) // crossing Quit
			time.Sleep(100 * time.Millisecond)
			panel := r.topLayer().children[0]
			b := resultByID(r.output.Tree, idKey(panel.identity)).Border
			x, y := b.X+2, b.Y+2
			if spot == "separator" {
				sep := resultByID(r.output.Tree, idKey(panel.children[1].identity)).Border
				x, y = sep.X+10, sep.Y
			}
			if got := r.hit(x, y); got == nil || got.typ == "menuitem" || got.parent == nil {
				t.Fatalf("%s point hits %v", spot, got)
			}
			r.route(platformInput{Kind: "motion", X: x, Y: y})
			settle(r, view)
			time.Sleep(time.Second)
			settle(r, view)
			if menuLayers(r) != 2 {
				t.Fatalf("submenu closed while the pointer rests on its %s", spot)
			}
		})
	}
}

// The pointer crosses Quit into the submenu, then a key replaces the queued
// pointer highlight on Deep before a frame: the submenu still stays open.
func TestSubmenuKeyReplacesQueuedPointer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := submenuRuntime("")
		var open bool
		var deep int
		view := submenuView(&open, &deep)
		r.Build(view)
		openFile(r, view)
		hover(t, r, view, 1)
		time.Sleep(300 * time.Millisecond)
		settle(r, view)
		if menuLayers(r) != 2 {
			t.Fatal("submenu not open")
		}
		hover(t, r, view, 2) // crossing Quit
		time.Sleep(100 * time.Millisecond)
		panel := r.topLayer().children[0]
		b := resultByID(r.output.Tree, idKey(panel.children[0].identity)).Border
		r.route(platformInput{Kind: "motion", X: b.X + 2, Y: b.Y + 2}) // Deep
		r.route(key("down"))                                           // Deeper, replacing the pointer highlight
		settle(r, view)
		time.Sleep(time.Second)
		settle(r, view)
		if menuLayers(r) != 2 {
			t.Fatal("submenu closed after a key replaced the pointer highlight on it")
		}
	})
}

// A click on an entry whose submenu the pointer already opened by resting
// keeps it open; the next click closes it.
func TestSubmenuClickAfterHoverKeepsOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := submenuRuntime("")
		var open bool
		var deep int
		view := submenuView(&open, &deep)
		r.Build(view)
		openFile(r, view)
		hover(t, r, view, 1)
		time.Sleep(300 * time.Millisecond)
		settle(r, view)
		if menuLayers(r) != 2 {
			t.Fatal("submenu not open by hover")
		}
		x, y := r.state.x, r.state.y
		click(r, view, x, y)
		settle(r, view)
		time.Sleep(400 * time.Millisecond)
		settle(r, view)
		if menuLayers(r) != 2 || !open {
			t.Fatalf("click closed the hovered submenu: layers %d, open %v", menuLayers(r), open)
		}
		click(r, view, x, y)
		settle(r, view)
		if menuLayers(r) != 1 || !open {
			t.Fatalf("second click: layers %d, open %v", menuLayers(r), open)
		}
	})
}
