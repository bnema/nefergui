package ui

import (
	"testing"
	"testing/synctest"
	"time"

	"bnema.dev/nefergui/internal/css"
)

func tooltipRuntime() *runtime {
	r := newRuntime()
	r.width, r.height = 400, 300
	r.styles = css.Compile(css.UA(), css.Parse(`button,text,menuarrow{display:block;width:80px;height:20px} pressable{width:200px;height:40px} menubutton{width:80px;height:24px} menuitem{height:20px} tooltip{width:60px;height:20px}`))
	return r
}

// tooltipLayer is the committed tooltip layer, or nil.
func tooltipLayer(r *runtime) *element {
	for _, c := range r.committed.children {
		if c.layer && c.layerKind == layerTooltip && len(c.children) > 0 {
			return c
		}
	}
	return nil
}

func move(r *runtime, view func(*Frame), x, y float64) {
	r.route(platformInput{Kind: "motion", X: x, Y: y})
	settle(r, view)
}

func TestTooltipDelayOnButton(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := tooltipRuntime()
		hits := 0
		view := func(f *Frame) {
			root := f.Root()
			if root.Button("Save", Tooltip("Save the file")).Activated() {
				hits++
			}
			root.Button("Under", Key("under"))
		}
		r.Build(view)
		move(r, view, 5, 5)
		time.Sleep(400 * time.Millisecond)
		settle(r, view)
		if tooltipLayer(r) != nil {
			t.Fatal("tooltip shown at 400 ms")
		}
		if _, ok := (&Renderer{rt: r}).Deadline(); !ok {
			t.Fatal("no deadline for the tooltip")
		}
		time.Sleep(100 * time.Millisecond)
		settle(r, view)
		l := tooltipLayer(r)
		if l == nil {
			t.Fatal("tooltip hidden at 500 ms")
		}
		tip := resultByID(r.output.Tree, idKey(l.children[0].identity)).Border
		button := r.output.Tree.Children[0].Border
		if tip.Y < button.Y+button.H || l.children[0].children[0].text != "Save the file" {
			t.Fatalf("tooltip %+v not below button %+v", tip, button)
		}
		// The tooltip passes clicks through to what is under it.
		if got := r.hit(tip.X+1, tip.Y+1); got == nil || got.key != "under" {
			t.Fatal("a point over the tooltip does not hit the button beneath")
		}
	})
}

func TestTooltipOnPressableChild(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := tooltipRuntime()
		view := func(f *Frame) {
			p, _ := f.Root().Pressable(Tooltip("Row"))
			p.Text("label")
		}
		r.Build(view)
		move(r, view, 5, 5)
		time.Sleep(500 * time.Millisecond)
		settle(r, view)
		if tooltipLayer(r) == nil {
			t.Fatal("no tooltip over the pressable text")
		}
	})
}

func TestTooltipHiddenByPress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := tooltipRuntime()
		view := func(f *Frame) { f.Root().Button("Save", Tooltip("x")) }
		r.Build(view)
		move(r, view, 5, 5)
		time.Sleep(500 * time.Millisecond)
		settle(r, view)
		click(r, view, 5, 5)
		settle(r, view)
		time.Sleep(time.Second)
		settle(r, view)
		if tooltipLayer(r) != nil {
			t.Fatal("tooltip shown again after a press")
		}
		move(r, view, 300, 200)
		move(r, view, 5, 5)
		time.Sleep(500 * time.Millisecond)
		settle(r, view)
		if tooltipLayer(r) == nil {
			t.Fatal("tooltip not back after leaving and returning")
		}
	})
}

func TestTooltipEscapeClosesMenu(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := tooltipRuntime()
		var open bool
		view := func(f *Frame) {
			var m Menu
			m, open = f.Root().MenuButton("File", Tooltip("File menu"))
			m.Item("New")
		}
		r.Build(view)
		click(r, view, 5, 5)
		settle(r, view)
		move(r, view, 300, 5) // leave the trigger, so the press no longer hides its tooltip
		move(r, view, 6, 6)
		time.Sleep(500 * time.Millisecond)
		settle(r, view)
		if !open || tooltipLayer(r) == nil {
			t.Fatalf("setup: open %v, tooltip %v", open, tooltipLayer(r) != nil)
		}
		press(r, view, "escape")
		if open {
			t.Fatal("escape did not close the menu")
		}
	})
}

func TestTooltipStableWithinOwner(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := tooltipRuntime()
		view := func(f *Frame) {
			p, _ := f.Root().Pressable(Tooltip("Row"))
			p.Text("label") // 80x20 inside the 200x40 pressable
		}
		r.Build(view)
		move(r, view, 150, 30) // owner padding
		time.Sleep(500 * time.Millisecond)
		settle(r, view)
		if tooltipLayer(r) == nil {
			t.Fatal("setup: no tooltip")
		}
		move(r, view, 5, 5) // child text
		if tooltipLayer(r) == nil {
			t.Fatal("tooltip hidden when moving onto the owner's child")
		}
		move(r, view, 150, 30)
		if tooltipLayer(r) == nil {
			t.Fatal("tooltip hidden when moving back to the owner")
		}
	})
}

func TestTooltipAddedUnderRestingPointer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := tooltipRuntime()
		tip := false
		view := func(f *Frame) {
			if tip {
				f.Root().Button("Save", Tooltip("Save the file"))
			} else {
				f.Root().Button("Save")
			}
		}
		r.Build(view)
		move(r, view, 5, 5)
		tip = true
		r.Redraw()
		settle(r, view)
		time.Sleep(500 * time.Millisecond)
		settle(r, view)
		if tooltipLayer(r) == nil {
			t.Fatal("tooltip added under a resting pointer never shows")
		}
	})
}
