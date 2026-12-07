package ui

import (
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/mock"
)

// A click on "Open" switches documents; its build still lays out the old
// one, the next build the new one. The key typed after the click, before
// any build, waits behind the activation; HoldInput keeps it waiting until
// the new document is committed, so it reaches the new field.
func TestRendererHoldInput(t *testing.T) {
	for _, tc := range []struct {
		name    string
		hold    bool
		closed  bool
		typed   bool // the key reached the new document's field
		waiting bool // the key still waits after the activation's build
	}{
		{name: "held: the key reaches the new document", hold: true, typed: true, waiting: true},
		{name: "not held: the key replays against the old one", typed: false},
		{name: "closed does nothing", hold: true, closed: true, typed: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r := dialogRuntime()
				rd := &Renderer{rt: r}
				doc, old, cur := "old", "", ""
				view := func(f *Frame) {
					root := f.Root()
					shown := doc // the document this build lays out
					if root.Button("Open", Key("open")).Activated() {
						doc = "new" // the next build lays it out
						if tc.hold {
							rd.closed = tc.closed
							rd.HoldInput()
							rd.closed = false
						}
					}
					if shown == "old" {
						root.Input("", &old, Key("old"), RequestFocus(true))
					} else {
						root.Input("", &cur, Key("new"), RequestFocus(true))
					}
				}
				r.Build(view)
				settle(r, view)
				rd.Input(&Input{Kind: InputPointerPress, X: 5, Y: 5, Button: pointerPrimary})
				rd.Input(&Input{Kind: InputPointerRelease, X: 5, Y: 5, Button: pointerPrimary})
				rd.Input(&Input{Kind: InputKey, Keysym: 'x', Text: []byte("x"), Pressed: true})
				r.Build(view) // the activation's build
				if doc != "new" {
					t.Fatal("Open was not activated by the first build")
				}
				if waiting := len(r.held) != 0; waiting != tc.waiting {
					t.Fatalf("the key waits = %v, want %v", waiting, tc.waiting)
				}
				settle(r, view)
				settle(r, view)
				if (cur == "x") != tc.typed || old != "" {
					t.Errorf("fields old=%q new=%q, want the new one typed = %v", old, cur, tc.typed)
				}
				if r.holdInput || r.transitions&transitionBarrier != 0 || len(r.held) != 0 {
					t.Error("the hold outlived the next build")
				}
			})
		})
	}
}

// With nothing held at the activation's commit, input sent before the next
// build waits for it and applies at that exact commit.
func TestRendererHoldInputNextCommit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := dialogRuntime()
		rd := &Renderer{rt: r}
		hold, value := false, ""
		view := func(f *Frame) {
			if hold {
				hold = false
				rd.HoldInput()
			}
			f.Root().Input("", &value, Key("in"), RequestFocus(true))
		}
		r.Build(view)
		settle(r, view)
		hold = true
		rd.Invalidate()
		r.Build(view) // commits the hold
		select {
		case <-r.wake:
		default:
			t.Fatal("no wake for the follow-up build")
		}
		rd.Input(&Input{Kind: InputKey, Keysym: 'x', Text: []byte("x"), Pressed: true})
		if len(r.held) != 1 {
			t.Fatalf("held = %d, want the key", len(r.held))
		}
		r.Build(view) // consumes the hold and replays the key after its commit
		if len(r.held) != 0 || value != "" {
			t.Fatalf("after the follow-up commit: held %d, value %q; want the key applied, not yet built", len(r.held), value)
		}
		r.Build(view)
		if value != "x" {
			t.Fatalf("value %q, want x", value)
		}
	})
}

// A build that fails drops its view's request: a later build does not hold.
// A hold installed before the failure survives it until a build commits.
func TestRendererHoldInputFailedBuild(t *testing.T) {
	for _, tc := range []struct {
		name      string
		installed bool // a hold committed before the failing build
	}{
		{name: "the failed view's request is dropped"},
		{name: "an installed hold survives the failure", installed: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r := dialogRuntime()
				rd := &Renderer{rt: r}
				hold, boom := false, false
				view := func(f *Frame) {
					if hold {
						hold = false
						rd.HoldInput()
					}
					if boom {
						rd.HoldInput()
						panic("view")
					}
					f.Root().Button("A", Key("a"))
				}
				r.Build(view)
				settle(r, view)
				if tc.installed {
					hold = true
					rd.Invalidate()
					r.Build(view)
				}
				boom = true
				rd.Invalidate()
				func() {
					defer func() {
						if v := recover(); v != "view" {
							t.Fatalf("recovered %v, want the view's panic", v)
						}
					}()
					r.Build(view)
				}()
				boom = false
				if got := r.transitions&transitionBarrier != 0; got != tc.installed {
					t.Fatalf("barrier after the failure = %v, want %v", got, tc.installed)
				}
				r.Build(view)
				if r.holdInput || r.transitions&transitionBarrier != 0 {
					t.Fatal("a hold reached the commit after the failure")
				}
			})
		})
	}
}

// HoldInput outside a view does nothing; focus-out and reset keep a hold
// already installed until the next build consumes it.
func TestRendererHoldInputLifetime(t *testing.T) {
	for _, tc := range []struct {
		name string
		lose InputKind // 0: none
		view bool      // HoldInput from the view rather than before the build
		held bool      // the key sent after the commit waits
	}{
		{name: "outside a view", held: false},
		{name: "from a view", view: true, held: true},
		{name: "from a view, then focus-out", view: true, lose: InputFocusOut, held: true},
		{name: "from a view, then reset", view: true, lose: InputReset, held: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r := dialogRuntime()
				rd := &Renderer{rt: r}
				hold, value := false, ""
				view := func(f *Frame) {
					if hold {
						hold = false
						rd.HoldInput()
					}
					f.Root().Input("", &value, Key("in"), RequestFocus(true))
				}
				r.Build(view)
				settle(r, view)
				if tc.view {
					hold = true
					rd.Invalidate()
				} else {
					rd.HoldInput()
					if r.holdInput {
						t.Fatal("HoldInput outside a view set a request")
					}
					if r.Build(view) {
						t.Fatal("HoldInput outside a view asked for a frame")
					}
				}
				r.Build(view)
				if tc.lose != 0 {
					rd.Input(&Input{Kind: tc.lose})
				}
				rd.Input(&Input{Kind: InputKey, Keysym: 'x', Text: []byte("x"), Pressed: true})
				if held := len(r.held) != 0; held != tc.held {
					t.Fatalf("the key waits = %v, want %v", held, tc.held)
				}
				settle(r, view)
				if r.holdInput || r.transitions&transitionBarrier != 0 || len(r.held) != 0 {
					t.Error("the hold outlived the next build")
				}
			})
		})
	}
}

// HoldInput from the commit (an IME port called with the runtime lock
// held) or from a layout that fails does nothing.
func TestRendererHoldInputOutsideTheView(t *testing.T) {
	for _, tc := range []struct {
		name string
		run  func(t *testing.T, r *runtime, rd *Renderer)
	}{
		{"from an IME callback during the commit", func(t *testing.T, r *runtime, rd *Renderer) {
			ime := NewMockIME(t)
			called := false
			ime.EXPECT().Enable().Run(func() {
				called = true
				rd.HoldInput()
				if r.holdInput {
					t.Error("HoldInput from the commit set a request")
				}
			}).Maybe()
			ime.EXPECT().Disable().Maybe()
			ime.EXPECT().Surrounding(mock.Anything, mock.Anything, mock.Anything).Maybe()
			ime.EXPECT().CursorRect(mock.Anything, mock.Anything, mock.Anything, mock.Anything).Maybe()
			ime.EXPECT().ContentType(mock.Anything, mock.Anything).Maybe()
			r.ime = ime
			value := ""
			view := func(f *Frame) { f.Root().Input("", &value, Key("in"), RequestFocus(true)) }
			for i := 0; i < 4 && !called; i++ {
				r.Redraw()
				r.Build(view)
			}
			if !called {
				t.Fatal("the IME was not enabled")
			}
			if r.holdInput || r.transitions&transitionBarrier != 0 {
				t.Fatal("the build that enabled the IME installed a hold")
			}
		}},
		{"an installed hold survives a layout error", func(t *testing.T, r *runtime, rd *Renderer) {
			hold, deep := true, false
			view := func(f *Frame) {
				if hold {
					hold = false
					rd.HoldInput()
				}
				n := f.Root()
				if deep {
					for range 300 {
						n = n.Box()
					}
				}
			}
			r.Build(view)
			deep = true
			r.Redraw()
			if r.Build(view) || r.layoutErr == nil {
				t.Fatal("the deep layout committed")
			}
			if r.transitions&transitionBarrier == 0 {
				t.Fatal("the installed hold did not survive the layout error")
			}
		}},
		{"from a view whose layout fails", func(t *testing.T, r *runtime, rd *Renderer) {
			view := func(f *Frame) {
				rd.HoldInput()
				n := f.Root()
				for range 300 { // deeper than layout allows
					n = n.Box()
				}
			}
			if r.Build(view) || r.layoutErr == nil {
				t.Fatal("the deep layout committed")
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r := dialogRuntime()
				rd := &Renderer{rt: r}
				tc.run(t, r, rd)
				r.Build(func(f *Frame) { f.Root() })
				if r.holdInput || r.transitions&transitionBarrier != 0 {
					t.Fatal("a hold was installed")
				}
			})
		})
	}
}
