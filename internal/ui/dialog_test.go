package ui

import (
	"testing"

	"bnema.dev/nefergui/internal/css"
)

func dialogRuntime() *runtime {
	r := newRuntime()
	r.width, r.height = 400, 300
	r.styles = css.Compile(css.UA(), css.Parse(`button,text,menuarrow{display:block;width:80px;height:20px} select{width:100px;height:24px} menuitem{height:20px} dialog{width:200px;height:120px}`))
	return r
}

func TestDialogBlocksAndEscape(t *testing.T) {
	r := dialogRuntime()
	open := true
	behind, inside := 0, 0
	view := func(f *Frame) {
		if f.Root().Button("Behind").Activated() {
			behind++
		}
		if d, ok := f.Dialog(&open); ok {
			if d.Button("OK").Activated() {
				inside++
			}
		}
	}
	r.Build(view)
	click(r, view, 5, 5) // root button, under the backdrop
	settle(r, view)
	if behind != 0 || !open {
		t.Fatalf("press behind the backdrop: behind %d, open %v", behind, open)
	}
	click(r, view, 395, 295) // backdrop
	settle(r, view)
	if !open || r.topLayer() == nil {
		t.Fatal("backdrop press closed the dialog")
	}
	press(r, view, "escape")
	if open || r.topLayer() != nil {
		t.Fatal("escape did not close the dialog")
	}
	if inside != 0 {
		t.Fatal("dialog button activated")
	}
}

func focusKey(r *runtime) string {
	if e := r.lookup(idKey(r.state.focus)); e != nil {
		return e.key
	}
	return ""
}

func TestDialogFocusTrap(t *testing.T) {
	r := dialogRuntime()
	open := false
	view := func(f *Frame) {
		root := f.Root()
		if root.Button("Open", Key("open")).Activated() {
			open = true
		}
		root.Button("Other", Key("other"))
		if d, ok := f.Dialog(&open); ok {
			d.Button("A", Key("a"))
			if d.Button("Close", Key("close")).Activated() {
				open = false
			}
		}
	}
	r.Build(view)
	press(r, view, "tab")
	if focusKey(r) != "open" {
		t.Fatalf("focus %q before the dialog", focusKey(r))
	}
	press(r, view, "return")
	settle(r, view)
	if !open || focusKey(r) != "a" {
		t.Fatalf("open: focus %q, want a", focusKey(r))
	}
	for _, want := range []string{"close", "a", "close"} {
		press(r, view, "tab")
		if focusKey(r) != want {
			t.Fatalf("tab: focus %q, want %q", focusKey(r), want)
		}
	}
	press(r, view, "return")
	settle(r, view)
	if open || focusKey(r) != "open" {
		t.Fatalf("close: open %v, focus %q, want open", open, focusKey(r))
	}
}

func TestDialogSelect(t *testing.T) {
	r := dialogRuntime()
	open := true
	value := "A"
	view := func(f *Frame) {
		f.Root().Button("Behind")
		if d, ok := f.Dialog(&open); ok {
			d.Select("Letter", []string{"A", "B"}, &value)
		}
	}
	r.Build(view)
	settle(r, view)
	press(r, view, "down") // focused select opens on the current option
	press(r, view, "down")
	press(r, view, "return")
	if value != "B" || !open {
		t.Fatalf("value %q, open %v", value, open)
	}
}

func TestDialogNested(t *testing.T) {
	r := dialogRuntime()
	outer, inner := true, false
	view := func(f *Frame) {
		f.Root().Button("Behind", Key("behind"))
		if d, ok := f.Dialog(&outer, Key("outer")); ok {
			if d.Button("More", Key("more")).Activated() {
				inner = true
			}
			d.Button("X", Key("x"))
		}
		if d, ok := f.Dialog(&inner, Key("inner")); ok {
			d.Button("In", Key("in"))
			d.Button("In2", Key("in2"))
		}
	}
	r.Build(view)
	settle(r, view)
	if focusKey(r) != "more" {
		t.Fatalf("outer focus %q", focusKey(r))
	}
	press(r, view, "return")
	settle(r, view)
	if !inner || focusKey(r) != "in" {
		t.Fatalf("inner focus %q", focusKey(r))
	}
	for _, want := range []string{"in2", "in"} {
		press(r, view, "tab")
		if focusKey(r) != want {
			t.Fatalf("tab in inner: focus %q, want %q", focusKey(r), want)
		}
	}
	press(r, view, "escape")
	if inner || !outer || focusKey(r) != "more" {
		t.Fatalf("inner close: inner %v, outer %v, focus %q, want more", inner, outer, focusKey(r))
	}
}

func TestDialogBlankPressKeepsFocus(t *testing.T) {
	r := dialogRuntime()
	open := true
	view := func(f *Frame) {
		f.Root().Button("Behind", Key("behind"))
		if d, ok := f.Dialog(&open); ok {
			d.Button("A", Key("a"))
			d.Button("B", Key("b"))
			d.Button("C", Key("c"))
		}
	}
	r.Build(view)
	settle(r, view)
	press(r, view, "tab")
	press(r, view, "tab")
	if focusKey(r) != "c" {
		t.Fatalf("setup: focus %q", focusKey(r))
	}
	panel := resultByID(r.output.Tree, idKey(layerOf(r, 0).children[0].children[0].identity)).Border
	click(r, view, panel.X+panel.W-5, panel.Y+panel.H-5) // dialog padding
	settle(r, view)
	if k := focusKey(r); k == "a" || k == "b" {
		t.Fatalf("blank dialog press moved focus to %q", k)
	}
	press(r, view, "tab")
	if k := focusKey(r); k != "a" && k != "b" && k != "c" {
		t.Fatalf("tab after blank press: focus %q outside the dialog", k)
	}
}

func TestDialogEscapeRestoresOpener(t *testing.T) {
	r := dialogRuntime()
	open := false
	view := func(f *Frame) {
		if f.Root().Button("Open", Key("open")).Activated() {
			open = true
		}
		if d, ok := f.Dialog(&open); ok {
			d.Button("A", Key("a"))
		}
	}
	r.Build(view)
	press(r, view, "tab")
	press(r, view, "return")
	settle(r, view)
	if !open || focusKey(r) != "a" {
		t.Fatalf("setup: open %v, focus %q", open, focusKey(r))
	}
	press(r, view, "escape")
	settle(r, view)
	if open || focusKey(r) != "open" {
		t.Fatalf("escape: open %v, focus %q, want open", open, focusKey(r))
	}
}

func TestDialogHiddenThenShown(t *testing.T) {
	r := dialogRuntime()
	r.styles = css.Compile(css.UA(), css.Parse(`button,text{display:block;width:80px;height:20px} dialog{width:200px;height:120px} .hidden{display:none}`))
	open, hidden := false, false
	view := func(f *Frame) {
		if f.Root().Button("Open", Key("open")).Activated() {
			open = true
		}
		var opts []ContainerOption
		if hidden {
			opts = append(opts, Class("hidden"))
		}
		if d, ok := f.Dialog(&open, opts...); ok {
			d.Button("A", Key("a"))
			if d.Button("Close", Key("close")).Activated() {
				open = false
			}
		}
	}
	r.Build(view)
	press(r, view, "tab")
	press(r, view, "return")
	settle(r, view)
	press(r, view, "tab")
	if focusKey(r) != "close" {
		t.Fatalf("setup: focus %q", focusKey(r))
	}
	hidden = true
	r.Redraw()
	settle(r, view)
	hidden = false
	r.Redraw()
	settle(r, view)
	if focusKey(r) != "a" && focusKey(r) != "close" {
		t.Fatalf("re-shown dialog: focus %q not inside", focusKey(r))
	}
	press(r, view, "escape")
	settle(r, view)
	if open || focusKey(r) != "open" {
		t.Fatalf("close after re-show: open %v, focus %q, want open", open, focusKey(r))
	}
}

func TestDialogWithoutControlsClearsFocus(t *testing.T) {
	r := dialogRuntime()
	open := false
	opened := 0
	view := func(f *Frame) {
		if f.Root().Button("Open", Key("open")).Activated() {
			open = true
			opened++
		}
		if d, ok := f.Dialog(&open); ok {
			d.Text("Busy")
		}
	}
	r.Build(view)
	press(r, view, "tab")
	press(r, view, "return")
	settle(r, view)
	if !open || r.state.focus != nil {
		t.Fatalf("open %v, focus %q behind the dialog", open, focusKey(r))
	}
	press(r, view, "return")
	if opened != 1 {
		t.Fatalf("return activated the opener behind the dialog: %d", opened)
	}
	press(r, view, "escape")
	settle(r, view)
	if open || focusKey(r) != "open" {
		t.Fatalf("close: open %v, focus %q, want open", open, focusKey(r))
	}
}
