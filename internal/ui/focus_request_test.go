package ui

import (
	"testing"

	"bnema.dev/nefergui/internal/css"

	"github.com/stretchr/testify/mock"
)

func TestRendererFocusAtCommit(t *testing.T) {
	for _, tc := range []struct {
		name, viewKey, want string
		keys                []string
		press, trap, option bool
		closed, dropped     bool
	}{
		{name: "focusable", keys: []string{"second"}, want: "second"},
		{name: "container", keys: []string{"group"}, want: "first"},
		{name: "root", keys: []string{"root"}, want: "first"},
		{name: "layer", keys: []string{"overlay"}, want: "layer-button"},
		{name: "absent", keys: []string{"missing"}, dropped: true},
		{name: "not laid out", keys: []string{"hidden"}, dropped: true},
		{name: "outside trap", keys: []string{"second"}, trap: true, want: "dialog-button", dropped: true},
		{name: "beats RequestFocus", keys: []string{"second"}, option: true, want: "second"},
		{name: "last wins", keys: []string{"first", "second"}, want: "second"},
		{name: "from view", viewKey: "new", want: "new"},
		{name: "later press wins", keys: []string{"second"}, press: true, want: "first"},
		{name: "empty key", keys: []string{""}},
		{name: "empty does not replace request", keys: []string{"second", ""}, want: "second"},
		{name: "closed", keys: []string{"second"}, closed: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := dialogRuntime()
			rd := &Renderer{rt: r, closed: tc.closed}
			active, open := false, tc.trap
			view := func(f *Frame) {
				root := f.Root(Key("root"))
				group := root.Box(Key("group"))
				group.Button("Hidden", Key("hidden"), Inline("display:none"))
				group.Button("First", Key("first"), RequestFocus(active && tc.option))
				group.Button("Second", Key("second"))
				if active && tc.viewKey != "" {
					group.Button("New", Key("new"))
					rd.Focus(tc.viewKey)
					if rd.FocusWithin(tc.viewKey) {
						t.Fatal("Focus changed focus during the view")
					}
				}
				if tc.name == "layer" {
					layer, _ := f.Layer(Key("overlay"))
					layer.Stack().Rect(200, 0, 80, 20).Button("Layer", Key("layer-button"))
				}
				if d, ok := f.Dialog(&open); ok {
					d.Button("Dialog", Key("dialog-button"))
				}
			}
			r.Build(view)
			settle(r, view)
			before := focusKey(r)
			active = true
			for _, key := range tc.keys {
				rd.Focus(key)
			}
			if got := focusKey(r); got != before {
				t.Fatalf("before commit: focus = %q, want %q", got, before)
			}
			if tc.press {
				rd.Input(&Input{Kind: InputPointerPress, X: 5, Y: 5, Button: pointerPrimary})
				if len(r.held) != 1 || r.state.down || focusKey(r) != before {
					t.Fatal("press applied before the focus request committed")
				}
			}
			if tc.viewKey != "" {
				rd.Invalidate()
			}
			wantBuild := tc.viewKey != "" || (!tc.closed && tc.keys[0] != "")
			if built := r.Build(view); built != wantBuild {
				t.Fatalf("Build() = %v, want %v", built, wantBuild)
			}
			if got := focusKey(r); got != tc.want {
				t.Errorf("after commit: focus = %q, want %q", got, tc.want)
			}
			if wantVisible := tc.want != "" && !tc.trap && !tc.press; r.state.visible != wantVisible {
				t.Errorf("focus-visible = %v, want %v", r.state.visible, wantVisible)
			}
			if r.focusKeyRequest != "" || len(r.held) != 0 || r.transitions&transitionBarrier != 0 {
				t.Error("commit left a pending focus request, held input, or barrier")
			}
			if got := r.frame.Diagnostics(); (len(got) != 0) != (debugDiagnostics && tc.dropped) {
				t.Errorf("diagnostics = %q, dropped = %v", got, tc.dropped)
			}
		})
	}
}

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

func TestRendererFocusRequestWinner(t *testing.T) {
	for _, tc := range []struct {
		name, request, want string
		tabs, space         bool
	}{
		{name: "preserves armed Space", request: "a", want: "a", space: true},
		{name: "falls back when unresolved", request: "missing", want: "b"},
		{name: "preserves roving tab stop during resolution", request: "tabs", want: "a", tabs: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := dialogRuntime()
			rd := &Renderer{rt: r}
			request := false
			selected := "a"
			hits := 0
			view := func(f *Frame) {
				root := f.Root()
				if tc.tabs {
					tabs := root.Tabs(Key("tabs"))
					tabs.Tab("A", "a", &selected, Key("a"))
					tabs.Tab("B", "b", &selected, Key("b"), RequestFocus(request))
				} else {
					if root.Button("A", Key("a")).Activated() {
						hits++
					}
					root.Button("B", Key("b"), RequestFocus(request))
				}
			}
			r.Build(view)
			r.route(key("Tab"))
			if tc.space {
				r.route(key("Space"))
				if !r.state.space.same(r.state.focus) || r.state.space == nil {
					t.Fatal("Space not armed on initial focus")
				}
			}
			if focusKey(r) != "a" {
				t.Fatal("initial focus is not A")
			}
			request = true
			rd.Focus(tc.request)
			r.Build(view)
			request = false
			if got := focusKey(r); got != tc.want {
				t.Fatalf("commit focused %q, want %q", got, tc.want)
			}
			if tc.space {
				r.route(platformInput{Kind: "key", Key: keyEvent{Name: "space"}})
				r.Build(view)
				if hits != 1 {
					t.Fatalf("Space activated A %d times, want 1", hits)
				}
			}
		})
	}
}

func TestFocusWithinAfterRootKeyChange(t *testing.T) {
	for _, next := range []string{"new", ""} {
		t.Run("root="+next, func(t *testing.T) {
			r := dialogRuntime()
			rd := &Renderer{rt: r}
			r.styles = css.Compile(css.UA(), css.Parse(`button{width:80px;height:20px} button:focus-visible{outline:2px solid red}`))
			rootKey := "old"
			view := func(f *Frame) {
				if rootKey == "" {
					f.Root().Button("Go", Key("go"))
				} else {
					f.Root(Key(rootKey)).Button("Go", Key("go"))
				}
			}
			rd.Focus("old")
			r.Build(view)
			if !rd.FocusWithin("old") || !rd.HitWithin(5, 5, "old") {
				t.Fatal("original root must contain both focus and hit")
			}
			settle(r, view)
			rootKey = next
			rd.Invalidate()
			r.Build(view)
			if !rd.FocusWithin("go") || rd.FocusWithin("old") || rd.FocusWithin(next) != (next != "") {
				t.Errorf("retained focus has stale ancestry: old=%v new=%v", rd.FocusWithin("old"), rd.FocusWithin(next))
			}
			if rd.HitWithin(5, 5, "old") || rd.HitWithin(5, 5, next) != (next != "") {
				t.Fatal("hit does not match the committed root key")
			}
			if !r.Build(view) {
				t.Fatal("root key change did not request a follow-up build")
			}
			if got := r.committed.children[0].computed.Style.OutlineStyle; got != css.KeywordSolid {
				t.Fatalf("focus-visible outline style = %v, want solid", got)
			}
		})
	}
}
