package ui

import (
	"testing"

	"github.com/stretchr/testify/mock"
)

func TestRequestFocusInput(t *testing.T) {
	r := dialogRuntime()
	req, value := false, ""
	view := func(f *Frame) {
		root := f.Root()
		root.Button("A", Key("a"))
		root.Input("", &value, Key("in"), RequestFocus(req))
	}
	r.Build(view)
	settle(r, view)
	if focusKey(r) != "" {
		t.Fatalf("false request focused %q", focusKey(r))
	}
	req = true
	r.Redraw()
	settle(r, view)
	req = false
	if focusKey(r) != "in" || !r.state.visible {
		t.Fatalf("request: focus %q visible %v", focusKey(r), r.state.visible)
	}
	r.route(platformInput{Kind: "key", Key: keyEvent{Name: "q", Text: "x", Pressed: true}})
	settle(r, view)
	if value != "x" {
		t.Fatalf("typing after request: value %q", value)
	}
	press(r, view, "tab")
	if focusKey(r) != "a" {
		t.Fatalf("tab after request: focus %q", focusKey(r))
	}
	r.Redraw()
	settle(r, view)
	if focusKey(r) != "a" {
		t.Fatalf("focus pulled back to %q", focusKey(r))
	}
}

func TestRequestFocusIgnoresNonFocusable(t *testing.T) {
	r := dialogRuntime()
	view := func(f *Frame) {
		root := f.Root()
		root.Button("A", Key("a"), Disabled(true), RequestFocus(true))
		root.Text("t", Key("t"), RequestFocus(true))
		root.Button("B", Key("b"))
	}
	r.Build(view)
	settle(r, view)
	if focusKey(r) != "" {
		t.Fatalf("focus %q, want none", focusKey(r))
	}
}

func TestRequestFocusFirstWins(t *testing.T) {
	r := dialogRuntime()
	view := func(f *Frame) {
		root := f.Root()
		root.Button("A", Key("a"))
		root.Button("B", Key("b"), RequestFocus(true))
		root.Button("C", Key("c"), RequestFocus(true))
	}
	r.Build(view)
	if focusKey(r) != "b" {
		t.Fatalf("focus %q, want b", focusKey(r))
	}
}

func TestRequestFocusBehindDialog(t *testing.T) {
	r := dialogRuntime()
	open, req := true, false
	view := func(f *Frame) {
		f.Root().Button("Behind", Key("behind"), RequestFocus(req))
		if d, ok := f.Dialog(&open); ok {
			d.Button("A", Key("a"))
			d.Button("B", Key("b"))
		}
	}
	r.Build(view)
	settle(r, view)
	press(r, view, "tab")
	if focusKey(r) != "b" {
		t.Fatalf("setup: focus %q", focusKey(r))
	}
	req = true
	r.Redraw()
	settle(r, view)
	if k := focusKey(r); k != "b" {
		t.Fatalf("request behind the dialog: focus %q, want b", k)
	}
	if r.Build(view) {
		t.Fatal("a held request behind the dialog keeps redrawing")
	}
}

func TestRequestFocusOnDialogOpen(t *testing.T) {
	r := dialogRuntime()
	open, req := false, false
	view := func(f *Frame) {
		f.Root().Button("Behind", Key("behind"))
		if d, ok := f.Dialog(&open); ok {
			d.Button("A", Key("a"))
			d.Button("B", Key("b"), RequestFocus(req))
		}
	}
	r.Build(view)
	press(r, view, "tab")
	if focusKey(r) != "behind" {
		t.Fatalf("setup: focus %q", focusKey(r))
	}
	// The request is sent only on the frame the dialog opens.
	open, req = true, true
	r.Redraw()
	r.Build(view)
	req = false
	if k := focusKey(r); k != "b" {
		t.Fatalf("request on the opening frame: focus %q, want b", k)
	}
	settle(r, view)
	if k := focusKey(r); k != "b" {
		t.Fatalf("request on dialog open: focus %q, want b", k)
	}
	press(r, view, "escape")
	settle(r, view)
	if k := focusKey(r); k != "behind" {
		t.Fatalf("close: focus %q, want behind", k)
	}
}

func TestRequestFocusSkipsHidden(t *testing.T) {
	r := dialogRuntime()
	view := func(f *Frame) {
		root := f.Root()
		root.Button("H", Key("h"), Inline("display:none"), RequestFocus(true))
		detached(f, "button").Button("D", Key("d"), RequestFocus(true))
		root.Button("V", Key("v"), RequestFocus(true))
	}
	r.Build(view)
	if k := focusKey(r); k != "v" {
		t.Fatalf("focus %q, want v", k)
	}
}

func TestRequestFocusPrefersDialog(t *testing.T) {
	r := dialogRuntime()
	open := true
	view := func(f *Frame) {
		f.Root().Button("Behind", Key("behind"), RequestFocus(true))
		if d, ok := f.Dialog(&open); ok {
			d.Button("A", Key("a"))
			d.Button("B", Key("b"), RequestFocus(true))
		}
	}
	r.Build(view)
	settle(r, view)
	if k := focusKey(r); k != "b" {
		t.Fatalf("focus %q, want b", k)
	}
}

func TestRequestFocusEnablesIME(t *testing.T) {
	r := dialogRuntime()
	ime := NewMockIME(t)
	enabled := 0
	ime.EXPECT().Enable().Run(func() { enabled++ }).Maybe()
	ime.EXPECT().Disable().Maybe()
	ime.EXPECT().CursorRect(mock.Anything, mock.Anything, mock.Anything, mock.Anything).Maybe()
	ime.EXPECT().Surrounding(mock.Anything, mock.Anything, mock.Anything).Maybe()
	ime.EXPECT().ContentType(mock.Anything, mock.Anything).Maybe()
	r.ime = ime
	value := ""
	view := func(f *Frame) { f.Root().Input("", &value, Key("in"), RequestFocus(true)) }
	r.Build(view)
	if focusKey(r) != "in" || enabled == 0 {
		t.Fatalf("request frame: focus %q, enabled %d", focusKey(r), enabled)
	}
}

func TestRequestFocusVirtualRow(t *testing.T) {
	r := dialogRuntime()
	view := func(f *Frame) {
		rows := f.Root().VirtualList(10, 20, nil, Inline("height:100px"))
		for i := rows.First(); i < rows.Last(); i++ {
			row := rows.Row(i, RequestFocus(i == 1)) // rows are not focusable
			row.Button("go", Key("go"), RequestFocus(i == 2))
		}
	}
	r.Build(view)
	for range 3 {
		r.Redraw()
		r.Build(view)
	}
	e := r.lookup(idKey(r.state.focus))
	if e == nil || e.typ != "button" || e.parent.index != 2 {
		t.Fatalf("focus %+v, want the button of row 2", e)
	}
}

func TestRequestFocusFalseAllocs(t *testing.T) {
	r := dialogRuntime()
	build := func(opt bool) func() {
		view := func(f *Frame) {
			root := f.Root()
			for range 20 {
				if opt {
					root.Button("A", RequestFocus(false))
				} else {
					root.Button("A")
				}
			}
		}
		r.Build(view)
		return func() { r.Redraw(); r.Build(view) }
	}
	plain := testing.AllocsPerRun(20, build(false))
	req := testing.AllocsPerRun(20, build(true))
	if req > plain {
		t.Fatalf("RequestFocus(false) added allocations: %v vs %v", req, plain)
	}
}
