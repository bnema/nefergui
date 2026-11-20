package ui

import (
	"testing"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/edit"
)

func layerRuntime(extra string) *runtime {
	r := newRuntime()
	r.width, r.height = 400, 300
	r.styles = css.Compile(css.UA(), css.Parse(`box,button,text,input,pressable{display:block;width:60px;height:20px}`+extra))
	return r
}

// layerOf returns the committed layer element at index i.
func layerOf(r *runtime, i int) *element {
	for _, c := range r.committed.children {
		if c.layer {
			if i == 0 {
				return c
			}
			i--
		}
	}
	return nil
}

func displayIndex(r *runtime, id string) int {
	for i, c := range r.output.Display {
		if c.ID == id {
			return i
		}
	}
	return -1
}

func TestLayerPaintsOnTop(t *testing.T) {
	r := layerRuntime(`.bg{background:blue}`)
	view := func(f *Frame) {
		f.Root().Box(Class("bg"), Key("under"))
		layer, _ := f.Layer()
		layer.Box(Class("bg"), Key("over")).Rect(0, 0, 60, 20)
	}
	if !r.Build(view) {
		t.Fatal(r.layoutErr)
	}
	under := idKey(r.committed.children[0].identity)
	over := idKey(layerOf(r, 0).children[0].identity)
	if u, o := displayIndex(r, under), displayIndex(r, over); u < 0 || o <= u {
		t.Fatalf("display order under %d over %d", u, o)
	}
	if got := r.hit(5, 5); got == nil || idKey(got.identity) != over {
		t.Fatal("layer child must hit first")
	}
}

func TestLayerIdentityStable(t *testing.T) {
	r := layerRuntime("")
	view := func(f *Frame) {
		root := f.Root()
		root.Element("layer")
		root.Box()
		f.Layer()
		f.Layer(Key("menu"))
	}
	if !r.Build(view) {
		t.Fatal(r.layoutErr)
	}
	r.Redraw()
	r.Build(view)
	first, keyed := layerOf(r, 0).identity, layerOf(r, 1).identity
	r.Redraw()
	r.Build(view)
	if layerOf(r, 0).identity != first || layerOf(r, 1).identity != keyed {
		t.Fatal("layer identities must be reused across steady frames")
	}
	plain := r.committed.children[0]
	if plain.layer || layoutKind(plain) == "layer" {
		t.Fatal("Element(\"layer\") must stay a normal box")
	}
	if plain.identity.same(first) || plain.identity.same(keyed) || idKey(first) == idKey(plain.identity) || idKey(first) == idKey(keyed) {
		t.Fatalf("identities collide: %s %s %s", idKey(plain.identity), idKey(first), idKey(keyed))
	}
}

func TestLayerBeforeRootPanics(t *testing.T) {
	r := layerRuntime("")
	defer func() {
		if got := recover(); got != "nefergui: Layer before Root" {
			t.Fatalf("panic %v", got)
		}
	}()
	r.Build(func(f *Frame) { f.Layer() })
}

func TestLayerInheritsRootCSS(t *testing.T) {
	r := layerRuntime(`app{color:red}`)
	view := func(f *Frame) {
		f.Root()
		layer, _ := f.Layer()
		layer.Text("hi")
	}
	r.Build(view)
	if c := layerOf(r, 0).children[0].computed.Style.Color; c.R != 1 || c.G != 0 {
		t.Fatalf("color %+v", c)
	}
}

func TestLayerAnchorToButton(t *testing.T) {
	r := layerRuntime(`app{padding:10px}`)
	var anchorID string
	view := func(f *Frame) {
		root := f.Root()
		root.Box()
		btn := root.Box(Key("open"))
		btn.Button("open")
		layer, _ := f.Layer()
		layer.Box(Key("menu")).Anchor(btn, SideBelow, 4)
		layer.Box(Key("point")).AnchorPoint(100, 50, SideRight)
		anchorID = idKey(btn.element.identity)
	}
	if !r.Build(view) {
		t.Fatal(r.layoutErr)
	}
	btn := resultByID(r.output.Tree, anchorID).Border
	menu := resultByID(r.output.Tree, idKey(layerOf(r, 0).children[0].identity)).Border
	if menu.X != btn.X || menu.Y != btn.Y+btn.H+4 || menu.W != 60 || menu.H != 20 {
		t.Fatalf("menu %+v below button %+v", menu, btn)
	}
	point := resultByID(r.output.Tree, idKey(layerOf(r, 0).children[1].identity)).Border
	if point.X != 100 || point.Y != 50 {
		t.Fatalf("point %+v", point)
	}
}

func TestLayerAnchorWrongParent(t *testing.T) {
	r := layerRuntime("")
	var diags []string
	view := func(f *Frame) {
		root := f.Root()
		box := root.Box(Key("box"))
		box.AnchorPoint(5, 5, SideBelow)
		layer, _ := f.Layer()
		layer.Box(Key("x")).Anchor(Node{}, SideBelow, 0)
		diags = f.Diagnostics()
	}
	if !r.Build(view) {
		t.Fatal(r.layoutErr)
	}
	if box := r.committed.children[0]; box.hasAnchor {
		t.Fatal("anchor outside a layer must be ignored")
	}
	if layerOf(r, 0).children[0].hasAnchor {
		t.Fatal("invalid anchor target must be ignored")
	}
	if debugDiagnostics && (len(diags) == 0 || diags[0] != "Anchor used on a node whose parent is not a Layer") {
		t.Fatalf("diagnostics %v", diags)
	}
}

func center(r *runtime, id string) (float64, float64) {
	b := resultByID(r.output.Tree, id).Border
	return b.X + b.W/2, b.Y + b.H/2
}

func TestLayerDismissOutsidePress(t *testing.T) {
	r := layerRuntime("")
	var dismissed, activated int
	var btnID string
	view := func(f *Frame) {
		root := f.Root()
		holder := root.Box(Key("holder"))
		if holder.Button("b", Key("b")).Activated() {
			activated++
		}
		btnID = idKey(holder.element.identity)
		layer, ev := f.Layer()
		layer.Box(Key("panel")).AnchorPoint(200, 200, SideBelow)
		if ev.Dismissed() {
			dismissed++
		}
	}
	r.Build(view)
	x, y := center(r, btnID)
	click(r, view, x, y)
	if dismissed != 1 || activated != 1 {
		t.Fatalf("dismissed %d activated %d", dismissed, activated)
	}
	// A press inside the layer does not dismiss it.
	x, y = center(r, idKey(layerOf(r, 0).children[0].identity))
	click(r, view, x, y)
	if dismissed != 1 {
		t.Fatalf("press inside dismissed: %d", dismissed)
	}
}

func TestLayerDismissNested(t *testing.T) {
	r := layerRuntime("")
	var d0, d1 int
	view := func(f *Frame) {
		f.Root()
		l0, e0 := f.Layer()
		l0.Box(Key("a")).Rect(0, 0, 60, 20)
		l1, e1 := f.Layer()
		l1.Box(Key("b")).Rect(100, 100, 60, 20)
		if e0.Dismissed() {
			d0++
		}
		if e1.Dismissed() {
			d1++
		}
	}
	r.Build(view)
	click(r, view, 5, 5)
	if d0 != 0 || d1 != 1 {
		t.Fatalf("layer0 %d layer1 %d", d0, d1)
	}
	click(r, view, 300, 250) // empty area: every layer
	if d0 != 1 || d1 != 2 {
		t.Fatalf("outside: layer0 %d layer1 %d", d0, d1)
	}
}

func TestLayerOpenerToggle(t *testing.T) {
	r := layerRuntime("")
	open, dismissed := false, 0
	var btnID string
	view := func(f *Frame) {
		root := f.Root()
		opener := root.Box(Key("opener"))
		if opener.Button("menu", Key("menu")).Activated() {
			open = !open
		}
		btnID = idKey(opener.element.identity)
		if open {
			layer, ev := f.Layer()
			layer.Box(Key("items")).Anchor(opener, SideBelow, 2)
			if ev.Dismissed() {
				dismissed++
				open = false
			}
		}
	}
	r.Build(view)
	x, y := center(r, btnID)
	click(r, view, x, y)
	if !open {
		t.Fatal("menu did not open")
	}
	click(r, view, x, y)
	r.Build(view)
	if open || dismissed != 0 {
		t.Fatalf("open %v dismissed %d", open, dismissed)
	}
}

func TestLayerEscape(t *testing.T) {
	r := layerRuntime("")
	ime, _ := newOrderedIME(t)
	r.ime = ime
	value := "abc"
	var d0, d1 int
	view := func(f *Frame) {
		f.Root()
		l0, e0 := f.Layer()
		l0.Box(Key("a")).Rect(0, 0, 60, 20)
		l1, e1 := f.Layer()
		l1.Box(Key("wrap")).Rect(100, 100, 60, 20).Input("name", &value, Key("name"))
		if e0.Dismissed() {
			d0++
		}
		if e1.Dismissed() {
			d1++
		}
	}
	r.Build(view)
	r.route(key("Tab"))
	r.Build(view)
	if r.state.focus == nil {
		t.Fatal("input not focused")
	}
	r.route(key("Escape"))
	r.Build(view)
	if d0 != 0 || d1 != 1 || value != "abc" {
		t.Fatalf("escape: layer0 %d layer1 %d value %q", d0, d1, value)
	}
	r.route(platformInput{Kind: "ime-done", IME: edit.IMEBatch{Preedit: "ni", Begin: 2, End: 2}})
	r.Build(view)
	r.route(key("Escape"))
	r.Build(view)
	if d1 != 1 {
		t.Fatal("escape while composing must not dismiss")
	}
}

func TestLayerWheelStops(t *testing.T) {
	r := layerRuntime(`scroll{height:100px} .tall{height:500px}`)
	view := func(f *Frame) {
		f.Root().Scroll(Key("s")).Box(Key("tall"), Class("tall"))
		layer, _ := f.Layer()
		layer.Box(Key("panel")).Rect(0, 0, 60, 20)
	}
	r.Build(view)
	sid := idKey(r.committed.children[0].identity)
	r.route(platformInput{Kind: "axis", X: 5, Y: 5, DY: 30})
	r.Build(view)
	if r.state.scroll[sid].H != 0 {
		t.Fatalf("wheel over layer scrolled root: %v", r.state.scroll[sid])
	}
	r.route(platformInput{Kind: "axis", X: 5, Y: 50, DY: 30})
	r.Build(view)
	if r.state.scroll[sid].H != 30 {
		t.Fatalf("wheel outside layer: %v", r.state.scroll[sid])
	}
}

func TestLayerEscapeSkipsHiddenLayers(t *testing.T) {
	r := layerRuntime(`.hidden{display:none}`)
	var d0, d1, d2 int
	view := func(f *Frame) {
		f.Root()
		l0, e0 := f.Layer()
		l0.Box(Key("menu")).Rect(0, 0, 60, 20)
		l1, e1 := f.Layer(Class("hidden"))
		l1.Box(Key("x")).Rect(100, 100, 60, 20)
		l2, e2 := f.Layer() // only a display:none child
		l2.Box(Key("gone"), Class("hidden")).Rect(0, 0, 60, 20)
		_, e3 := f.Layer() // empty
		if e3.Dismissed() {
			t.Error("empty layer dismissed")
		}
		for _, c := range []struct {
			ev LayerEvent
			n  *int
		}{{e0, &d0}, {e1, &d1}, {e2, &d2}} {
			if c.ev.Dismissed() {
				*c.n++
			}
		}
	}
	r.Build(view)
	r.route(key("Escape"))
	r.Build(view)
	if d0 != 1 || d1 != 0 || d2 != 0 {
		t.Fatalf("escape: %d %d %d", d0, d1, d2)
	}
	click(r, view, 300, 250)
	if d0 != 2 || d1 != 0 || d2 != 0 {
		t.Fatalf("outside press: %d %d %d", d0, d1, d2)
	}
}

func TestLayerDismissOnSecondaryPress(t *testing.T) {
	r := layerRuntime("")
	dismissed := 0
	view := func(f *Frame) {
		f.Root()
		l, ev := f.Layer()
		l.Box(Key("menu")).Rect(0, 0, 60, 20)
		if ev.Dismissed() {
			dismissed++
		}
	}
	r.Build(view)
	r.route(platformInput{Kind: "press", Button: pointerSecondary, X: 300, Y: 250, Time: tick()})
	r.Build(view)
	if dismissed != 1 {
		t.Fatalf("secondary press dismissed %d", dismissed)
	}
}

func TestLayerScrollInsideReceivesWheel(t *testing.T) {
	r := layerRuntime(`scroll{height:100px} .tall{height:500px}`)
	view := func(f *Frame) {
		f.Root()
		l, _ := f.Layer()
		l.Scroll(Key("s")).Rect(0, 0, 100, 100).Box(Key("tall"), Class("tall"))
	}
	r.Build(view)
	sid := idKey(layerOf(r, 0).children[0].identity)
	r.route(platformInput{Kind: "axis", X: 5, Y: 5, DY: 30})
	r.Build(view)
	if r.state.scroll[sid].H != 30 {
		t.Fatalf("layer scroll offset %v", r.state.scroll[sid])
	}
}

func TestLayerDuplicateKeyDiagnostic(t *testing.T) {
	r := layerRuntime("")
	var diags []string
	view := func(f *Frame) {
		f.Root()
		f.Layer(Key("menu"))
		f.Layer(Key("menu"))
		diags = f.Diagnostics()
	}
	r.Build(view)
	if debugDiagnostics && (len(diags) != 1 || diags[0] != `duplicate layer key "menu"`) {
		t.Fatalf("diagnostics %v", diags)
	}
}
