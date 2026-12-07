package ui

import (
	"testing"
	"testing/synctest"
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
		typed   bool   // the key reached the new document's field
		waiting bool   // the key still waits after the activation's build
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

// Focus-out, reset and Close drop a hold not yet committed.
func TestRendererHoldInputDropped(t *testing.T) {
	for _, tc := range []struct {
		name string
		lose func(rd *Renderer)
	}{
		{"focus-out", func(rd *Renderer) { rd.Input(&Input{Kind: InputFocusOut}) }},
		{"reset", func(rd *Renderer) { rd.Input(&Input{Kind: InputReset}) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r := dialogRuntime()
				rd := &Renderer{rt: r}
				rd.HoldInput()
				if !r.holdInput {
					t.Fatal("HoldInput did not set the hold")
				}
				tc.lose(rd)
				if r.holdInput {
					t.Error("the hold survived")
				}
			})
		})
	}
}
