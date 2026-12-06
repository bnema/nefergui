package ui

import (
	"math"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"bnema.dev/nefergui/internal/edit"
	"bnema.dev/nefergui/internal/text"
)

// clicks routes n complete primary clicks at x, y without building between them.
func clicks(r *runtime, n int, x, y float64) {
	for range n {
		at := tick()
		r.route(platformInput{Kind: "press", Button: pointerPrimary, X: x, Y: y, Time: at})
		r.route(platformInput{Kind: "release", Button: pointerPrimary, X: x, Y: y, Time: at})
	}
}

// drain builds until nothing is left to build, returning the builds it took.
// While input is held, each build must ask for the next one at once.
func drain(t *testing.T, r *runtime, view func(*Frame)) int {
	t.Helper()
	for n := 1; n <= 10; n++ {
		if !r.Build(view) {
			return n - 1
		}
		if len(r.pending) > 0 && (r.deadline.IsZero() || r.deadline.After(time.Now())) {
			t.Fatal("applied held input did not ask for a frame through the deadline")
		}
	}
	t.Fatal("never settled")
	return 0
}

func TestTrickleActivationBarrier(t *testing.T) {
	press := platformInput{Kind: "press", Button: pointerPrimary, X: 5, Y: 5}
	release := platformInput{Kind: "release", Button: pointerPrimary, X: 5, Y: 5}
	offTarget := release
	offTarget.X = 150
	secondary := press
	secondary.Button = pointerSecondary
	spaceUp := platformInput{Kind: "key", Key: keyEvent{Name: "space"}}
	text := platformInput{Kind: "key", Key: keyEvent{Name: "a", Text: "a", Pressed: true}}
	navigation := platformInput{Kind: "key", Key: keyEvent{Name: "down", Pressed: true, Repeat: true}}
	selectAll := key("a")
	selectAll.Ctrl = true
	splitPress, splitRelease, splitSecondary := press, release, secondary
	splitPress.X, splitRelease.X, splitSecondary.X = 31, 31, 31
	for _, tc := range []struct {
		name, widget, activation string
		noBarrier                bool
		setup, events            []platformInput
	}{
		{name: "activating release", events: []platformInput{press, release}, activation: "activate"},
		{name: "Enter", setup: []platformInput{key("Tab")}, events: []platformInput{key("Return")}, activation: "activate"},
		{name: "Space up", setup: []platformInput{key("Tab")}, events: []platformInput{key("space"), spaceUp}, activation: "activate"},
		{name: "layer Escape", widget: "layer", events: []platformInput{key("Escape")}, activation: "dismiss"},
		{name: "row select", widget: "list", events: []platformInput{press, release}, activation: "select"},
		{name: "row Return", widget: "list", setup: []platformInput{key("Tab")}, events: []platformInput{key("Return")}, activation: "select-key"},
		{name: "row Space", widget: "list", setup: []platformInput{key("Tab")}, events: []platformInput{key("space")}, activation: "select-key"},
		{name: "select all", widget: "multiple list", setup: []platformInput{key("Tab")}, events: []platformInput{selectAll}, activation: "select-key"},
		{name: "single select may ignore select all", widget: "list", setup: []platformInput{key("Tab")}, events: []platformInput{selectAll}, activation: "select-key"},
		{name: "value selection becomes single", widget: "value mode change", setup: []platformInput{key("Tab")}, events: []platformInput{selectAll}, activation: "select-key"},
		{name: "index selection becomes multiple", widget: "index mode change", setup: []platformInput{key("Tab")}, events: []platformInput{selectAll}, activation: "select-key"},
		{name: "splitter activate", widget: "splitter", events: []platformInput{splitPress, splitRelease}, activation: "activate", noBarrier: true},
		{name: "splitter secondary", widget: "splitter", events: []platformInput{splitSecondary}, activation: "secondary", noBarrier: true},
		{name: "splitter double press", widget: "splitter", setup: []platformInput{splitPress, splitRelease}, events: []platformInput{splitPress}, activation: "double-activate", noBarrier: true},
		{name: "submit", widget: "input", setup: []platformInput{key("Tab")}, events: []platformInput{key("Return")}, activation: "submit"},
		{name: "secondary", widget: "pressable", events: []platformInput{secondary}, activation: "secondary"},
		{name: "double activation", widget: "pressable", setup: []platformInput{press, release}, events: []platformInput{press}, activation: "double-activate"},
		{name: "off-target release", events: []platformInput{press, offTarget}},
		{name: "Enter during composition", widget: "composing input", setup: []platformInput{key("Tab")}, events: []platformInput{key("Return"), key("KP_Enter")}},
		{name: "typing", widget: "input", setup: []platformInput{key("Tab")}, events: []platformInput{text}},
		{name: "repeated row navigation", widget: "list", setup: []platformInput{key("Tab")}, events: []platformInput{navigation, navigation}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r := pressRuntime(`input,listitem{display:block;width:100px;height:20px}`)
				if tc.widget == "composing input" {
					r.ime, _ = newOrderedIME(t)
				}
				var value string
				sel := Selection{Multiple: tc.widget == "multiple list" || tc.widget == "value mode change"}
				var indexSel IndexSelection
				size := 30.0
				var seen int
				view := func(f *Frame) {
					root := f.Root()
					switch tc.widget {
					case "layer":
						layer, _ := f.Layer()
						layer.Box().Rect(0, 0, 20, 20)
					case "splitter":
						root.SplitPane(Horizontal, &size, 0, 100, Inline("width:100px;height:40px"))
					case "index mode change":
						root.VirtualList(1, 20, &indexSel, Inline("height:40px")).Row(0).Text("row")
					case "list", "multiple list", "value mode change":
						list, _ := root.List(&sel)
						list.ListItem("row")
					case "input", "composing input":
						root.Input("name", &value)
						if tc.widget == "composing input" {
							root.Button("Next", Key("next"))
						}
					case "pressable":
						root.Pressable()
					default:
						root.Button("go")
					}
					for _, k := range f.Keys() {
						if k.Name == "F2" {
							seen++
						}
					}
				}
				r.Build(view)
				for _, in := range tc.setup {
					r.route(in)
				}
				r.Build(view)
				if tc.widget == "composing input" {
					r.route(platformInput{Kind: "ime-done", IME: edit.IMEBatch{Preedit: "ni", Begin: 2, End: 2}})
					r.Build(view)
					if !r.composing(r.state.focus) {
						t.Fatal("setup did not start IME composition")
					}
				}
				if tc.widget == "value mode change" {
					sel.Multiple = false
				}
				if tc.widget == "index mode change" {
					indexSel.Multiple = true
				}
				for _, in := range tc.events {
					r.route(in)
				}
				if tc.widget == "composing input" {
					if len(r.pending) != 0 {
						t.Fatalf("Enter during composition queued input: %v", r.pending)
					}
					r.route(key("Tab"))
					if len(r.held) != 0 || focusKey(r) != "next" {
						t.Fatal("Enter during composition held the following Tab")
					}
					return
				}
				wantHeld := tc.activation != "" && !tc.noBarrier
				if tc.activation != "" && !slices.ContainsFunc(r.pending, func(e inputEvent) bool { return e.Kind == tc.activation }) {
					t.Fatalf("did not queue %q", tc.activation)
				}
				r.route(key("F2"))
				if wantHeld {
					if len(r.held) != 1 || len(r.keys) != 0 {
						t.Fatalf("before build: held = %d, keys = %v; want one held key", len(r.held), r.keys)
					}
					r.Build(view)
					if len(r.held) != 0 || len(r.keys) != 1 || seen != 0 {
						t.Fatalf("after commit: held = %d, keys = %v, seen = %d; want key replayed but not seen", len(r.held), r.keys, seen)
					}
				} else if len(r.held) != 0 || len(r.keys) != 1 {
					t.Fatalf("before build: held = %d, keys = %v; want one immediately applied key", len(r.held), r.keys)
				}
				r.Build(view)
				if seen != 1 {
					t.Fatalf("following key seen %d times, want 1", seen)
				}
			})
		})
	}
}

func TestTrickleTwoClicksActivateTwice(t *testing.T) {
	r := pressRuntime("")
	var hits int
	view := func(f *Frame) {
		if f.Root().Button("go", Key("go")).Activated() {
			hits++
		}
	}
	r.Build(view)
	clicks(r, 2, 5, 5)
	if builds := drain(t, r, view); hits != 2 {
		t.Fatalf("hits = %d after %d builds, want 2", hits, builds)
	}
}

func TestTrickleCheckboxToggledTwice(t *testing.T) {
	r := pressRuntime(`checkbox{display:block;width:50px;height:20px}`)
	var value bool
	var changes int
	view := func(f *Frame) {
		if f.Root().Checkbox("c", &value, Key("c")).Changed() {
			changes++
		}
	}
	r.Build(view)
	clicks(r, 2, 5, 5)
	drain(t, r, view)
	if changes != 2 || value {
		t.Fatalf("changes = %d, value = %v; want 2 changes back to false", changes, value)
	}
}

// Motion between clicks applies after the first click and before the second.
func TestTrickleKeepsMotionOrder(t *testing.T) {
	r := pressRuntime("")
	var hits int
	view := func(f *Frame) {
		root := f.Root()
		if root.Button("a", Key("a")).Activated() {
			hits++
		}
		root.Button("b", Key("b"))
	}
	r.Build(view)
	clicks(r, 1, 5, 5)
	r.route(platformInput{Kind: "press", Button: pointerPrimary, X: 5, Y: 5, Time: tick()})
	r.route(platformInput{Kind: "motion", X: 5, Y: 25})
	r.route(platformInput{Kind: "release", Button: pointerPrimary, X: 5, Y: 25})
	if r.state.y != 5 {
		t.Fatal("held motion applied before the build")
	}
	drain(t, r, view)
	if hits != 1 || r.state.y != 25 {
		t.Fatalf("hits = %d, y = %v; the release off the button must not activate", hits, r.state.y)
	}
}

func TestTrickleKeepsDoublePress(t *testing.T) {
	r := pressRuntime("")
	var doubles int
	view := func(f *Frame) {
		if _, ev := f.Root().Pressable(Key("row")); ev.DoubleActivated() {
			doubles++
		}
	}
	r.Build(view)
	at := tick()
	for range 2 {
		r.route(platformInput{Kind: "press", Button: pointerPrimary, X: 5, Y: 5, Time: at})
		r.route(platformInput{Kind: "release", Button: pointerPrimary, X: 5, Y: 5, Time: at})
	}
	drain(t, r, view)
	if doubles != 1 {
		t.Fatalf("double presses = %d, want 1", doubles)
	}
}

func TestTrickleEnterTwiceActivatesTwice(t *testing.T) {
	r := pressRuntime("")
	var hits int
	view := func(f *Frame) {
		if f.Root().Button("go", Key("go")).Activated() {
			hits++
		}
	}
	r.Build(view)
	r.route(key("Tab"))
	r.Build(view)
	r.route(key("Return"))
	r.route(key("Return"))
	drain(t, r, view)
	if hits != 2 {
		t.Fatalf("hits = %d, want 2", hits)
	}
}

// Typing, spaces included, lands in one build.
func TestTrickleDoesNotSlowTyping(t *testing.T) {
	r := pressRuntime(`input{display:block;width:100px;height:20px}`)
	var value string
	view := func(f *Frame) { f.Root().Input("name", &value, Key("name")) }
	r.Build(view)
	r.route(key("Tab"))
	r.Build(view)
	for _, c := range "a b c" {
		name := string(c)
		if c == ' ' {
			name = "space"
		}
		r.route(platformInput{Kind: "key", Key: keyEvent{Name: name, Text: string(c), Pressed: true}})
	}
	r.Build(view)
	if value != "a b c" || len(r.held) != 0 {
		t.Fatalf("value = %q, held = %d after one build", value, len(r.held))
	}
}

func TestTrickleResetDropsHeldInput(t *testing.T) {
	r := pressRuntime("")
	var hits int
	view := func(f *Frame) {
		if f.Root().Button("go", Key("go")).Activated() {
			hits++
		}
	}
	r.Build(view)
	clicks(r, 2, 5, 5)
	(&Renderer{rt: r}).Input(&Input{Kind: InputReset})
	if len(r.held) != 0 {
		t.Fatal("reset kept held input")
	}
	drain(t, r, view)
	if hits != 1 {
		t.Fatalf("hits = %d, want 1", hits)
	}
}

// A press built on its own frame, then release, press, release before the
// next build: the second click must not collapse into the first.
func TestTrickleReleaseThenClick(t *testing.T) {
	r := pressRuntime(`checkbox{display:block;width:50px;height:20px}`)
	var hits, changes int
	var value bool
	view := func(f *Frame) {
		root := f.Root()
		if root.Button("go", Key("go")).Activated() {
			hits++
		}
		if root.Checkbox("c", &value, Key("c")).Changed() {
			changes++
		}
	}
	r.Build(view)
	for _, y := range []float64{5, 25} {
		r.route(platformInput{Kind: "press", Button: pointerPrimary, X: 5, Y: y, Time: tick()})
		r.Build(view)
		r.route(platformInput{Kind: "release", Button: pointerPrimary, X: 5, Y: y})
		clicks(r, 1, 5, y)
		drain(t, r, view)
	}
	if hits != 2 || changes != 2 || value {
		t.Fatalf("hits = %d, changes = %d, value = %v", hits, changes, value)
	}
}

func TestTrickleSpaceReleaseThenSpace(t *testing.T) {
	r := pressRuntime("")
	var hits int
	view := func(f *Frame) {
		if f.Root().Button("go", Key("go")).Activated() {
			hits++
		}
	}
	r.Build(view)
	r.route(key("Tab"))
	r.Build(view)
	up := platformInput{Kind: "key", Key: keyEvent{Name: "space"}}
	r.route(key("space"))
	r.Build(view)
	r.route(up)
	r.route(key("space"))
	r.route(up)
	drain(t, r, view)
	if hits != 2 {
		t.Fatalf("hits = %d, want 2", hits)
	}
}

// A transition that queued nothing must not leave later input stuck.
func TestTrickleIgnoredPressDoesNotStall(t *testing.T) {
	r := pressRuntime("")
	var hits int
	view := func(f *Frame) {
		if f.Root().Button("go", Key("go")).Activated() {
			hits++
		}
	}
	r.Build(view)
	r.route(platformInput{Kind: "press", Button: pointerPrimary, X: math.NaN(), Y: 5})
	r.route(platformInput{Kind: "release", Button: pointerPrimary, X: math.NaN(), Y: 5})
	clicks(r, 1, 5, 5)
	drain(t, r, view)
	if hits != 1 || len(r.held) != 0 {
		t.Fatalf("hits = %d, held = %d", hits, len(r.held))
	}
}

// While input is held, Input reports a redraw and Deadline asks for a frame.
func TestTrickleRendererSignalsHeldInput(t *testing.T) {
	r := pressRuntime("")
	view := func(f *Frame) { f.Root().Button("go", Key("go")) }
	r.Build(view)
	r.Build(view)
	rd := &Renderer{rt: r}
	rd.Input(&Input{Kind: InputPointerPress, Button: pointerPrimary, X: 5, Y: 5})
	rd.Input(&Input{Kind: InputPointerRelease, Button: pointerPrimary, X: 5, Y: 5})
	rd.Input(&Input{Kind: InputPointerPress, Button: pointerPrimary, X: 5, Y: 5})
	r.mu.Lock()
	r.pending, r.redraw = r.pending[:0], false // only the held press remains
	r.mu.Unlock()
	if len(r.held) != 1 || !rd.Input(&Input{Kind: InputPointerMotion, X: 6, Y: 5}) {
		t.Fatal("Input did not report a redraw for held input")
	}
	r.Build(view)
	if at, ok := rd.Deadline(); !ok || at.After(time.Now()) {
		t.Fatalf("Deadline() = %v, %v after a build that applied held input", at, ok)
	}
}

func typeKeys(r *runtime, s string) {
	for _, c := range s {
		r.route(platformInput{Kind: "key", Key: keyEvent{Name: string(c), Text: string(c), Pressed: true}})
	}
}

// Enter in a single-line input ends the build's input, so each submit sees
// its own value.
func TestTrickleEnterInInputEndsBatch(t *testing.T) {
	for _, enter := range []string{"Return", "KP_Enter"} {
		r := pressRuntime(`input{display:block;width:100px;height:20px}`)
		var value string
		var submits []string
		view := func(f *Frame) {
			if f.Root().Input("name", &value, Key("name")).Submitted() {
				submits = append(submits, value)
				value = ""
			}
		}
		r.Build(view)
		r.route(key("Tab"))
		r.Build(view)
		typeKeys(r, "hi")
		r.route(key(enter))
		typeKeys(r, "yo")
		r.route(key(enter))
		drain(t, r, view)
		if len(submits) != 2 || submits[0] != "hi" || submits[1] != "yo" {
			t.Fatalf("%s: submits = %q", enter, submits)
		}
	}
}

// A click's up and an activating Enter in one batch would both activate the
// target once in the same build.
func TestTrickleClickThenEnterActivatesTwice(t *testing.T) {
	for _, enter := range []string{"Return", "KP_Enter"} {
		r := pressRuntime("")
		var hits int
		view := func(f *Frame) {
			if f.Root().Button("go", Key("go")).Activated() {
				hits++
			}
		}
		r.Build(view)
		r.route(key("Tab"))
		r.Build(view)
		r.route(platformInput{Kind: "press", Button: pointerPrimary, X: 5, Y: 5, Time: tick()})
		r.Build(view)
		r.route(platformInput{Kind: "release", Button: pointerPrimary, X: 5, Y: 5})
		r.route(key(enter))
		drain(t, r, view)
		if hits != 2 {
			t.Fatalf("%s: hits = %d, want 2", enter, hits)
		}
	}
}

func TestTrickleTypingBehindHeldClick(t *testing.T) {
	r := pressRuntime(`input{display:block;width:100px;height:20px}`)
	var value string
	var hits int
	view := func(f *Frame) {
		root := f.Root()
		if root.Button("go", Key("go")).Activated() {
			hits++
		}
		root.Input("name", &value, Key("name"))
	}
	r.Build(view)
	clicks(r, 2, 5, 5)                                                                       // the second click waits
	r.route(platformInput{Kind: "press", Button: pointerPrimary, X: 5, Y: 25, Time: tick()}) // focus the input
	r.route(platformInput{Kind: "release", Button: pointerPrimary, X: 5, Y: 25})
	typeKeys(r, "abc")
	if value != "" {
		t.Fatal("typing behind held input applied early")
	}
	drain(t, r, view)
	if hits != 2 || value != "abc" {
		t.Fatalf("hits = %d, value = %q", hits, value)
	}
}

func TestTrickleDragAcrossBatches(t *testing.T) {
	r := pressRuntime("")
	var dragged, ended, hits int
	view := func(f *Frame) {
		_, ev := f.Root().Pressable(Key("row"))
		if ev.Dragging() {
			dragged++
		}
		if ev.DragEnded() {
			ended++
		}
		if ev.Activated() {
			hits++
		}
	}
	r.Build(view)
	r.route(platformInput{Kind: "press", Button: pointerPrimary, X: 5, Y: 5, Time: tick()})
	r.Build(view)
	r.route(platformInput{Kind: "motion", X: 40, Y: 5})
	r.Build(view)
	r.route(platformInput{Kind: "release", Button: pointerPrimary, X: 40, Y: 5})
	clicks(r, 1, 40, 5) // waits behind the drag's release
	drain(t, r, view)
	if dragged == 0 || ended != 1 || hits != 1 {
		t.Fatalf("dragged = %d, ended = %d, hits = %d", dragged, ended, hits)
	}
}

func TestTrickleFocusOutAndCloseDropHeldInput(t *testing.T) {
	view := func(f *Frame) { f.Root().Button("go", Key("go")) }
	rd, tg := newTestRenderer(t)
	rd.rt.styles = pressRuntime("").styles
	rd.rt.Build(view)
	clicks(rd.rt, 2, 5, 5)
	rd.Input(&Input{Kind: InputFocusOut})
	if len(rd.rt.held) != 0 {
		t.Fatal("focus out kept held input")
	}
	rd.rt.Build(view)
	clicks(rd.rt, 2, 5, 5)
	if len(rd.rt.held) == 0 {
		t.Fatal("nothing held")
	}
	tg.EXPECT().Close().Return(nil).Once()
	if err := rd.Close(); err != nil || len(rd.rt.held) != 0 {
		t.Fatalf("Close kept held input: %v", err)
	}
}

// Holding and applying input reuses the queue: no allocation once warm.
func TestAllocTrickleHoldAndApply(t *testing.T) {
	r := pressRuntime("")
	view := func(f *Frame) { f.Root().Button("go", Key("go")) }
	r.Build(view)
	cycle := func() {
		r.transitions = 0
		r.route(platformInput{Kind: "press", Button: pointerPrimary, X: 5, Y: 5, Time: testClock})
		r.route(platformInput{Kind: "release", Button: pointerPrimary, X: 5, Y: 5, Time: testClock})
		r.route(platformInput{Kind: "press", Button: pointerPrimary, X: 5, Y: 5, Time: testClock})
		r.route(platformInput{Kind: "release", Button: pointerPrimary, X: 5, Y: 5, Time: testClock})
		r.transitions = 0
		r.applyHeld()
		r.pending = r.pending[:0]
		r.redraw = false
	}
	cycle()
	if n := testing.AllocsPerRun(20, cycle); n != 0 {
		t.Fatalf("hold and apply allocates %v per cycle", n)
	}
}

// Enter repeats and Enter during IME composition do not submit.
func TestTrickleEnterRepeatAndCompositionDoNotSubmit(t *testing.T) {
	r := pressRuntime(`input{display:block;width:100px;height:20px}`)
	ime, _ := newOrderedIME(t)
	r.ime = ime
	value := "hi"
	var submits int
	view := func(f *Frame) {
		if f.Root().Input("name", &value, Key("name")).Submitted() {
			submits++
		}
	}
	r.Build(view)
	r.route(key("Tab"))
	r.Build(view)
	r.route(key("Return"))
	for range 3 {
		r.route(platformInput{Kind: "key", Key: keyEvent{Name: "Return", Pressed: true, Repeat: true}})
	}
	drain(t, r, view)
	if submits != 1 {
		t.Fatalf("submits = %d after one Enter and repeats, want 1", submits)
	}
	r.route(platformInput{Kind: "ime-done", IME: edit.IMEBatch{Preedit: "ni", Begin: 2, End: 2}})
	r.Build(view)
	if !r.composing(r.state.focus) {
		t.Fatal("no composition")
	}
	r.route(key("Return"))
	drain(t, r, view)
	if submits != 1 {
		t.Fatalf("Enter during composition submitted: %d", submits)
	}
}

func TestTrickleInterceptReplay(t *testing.T) {
	for _, tc := range []struct {
		name, events string
		want         []string // interception sequence at receipt, then after each commit
		text         string
	}{
		{name: "press then key", events: "pk", want: []string{"p1 k2"}, text: "x"},
		{name: "activation then key", events: "prk", want: []string{"p1 r1", "p1 r1 k1"}},
		{name: "Tab then key", events: "tk", want: []string{"t1 k2"}, text: "x"},
		{name: "two presses then key", events: "psk", want: []string{"p1 s2 k2"}, text: "x"},
		{name: "hook focus", events: "fk", want: []string{"f1", "f1 k2"}, text: "x"},
		{name: "hook focus during replay", events: "bfk", want: []string{"b1", "b1 f1", "b1 f1 k2"}, text: "x"},
		{name: "replayed activation stops replay", events: "bprk", want: []string{"b1", "b1 p1 r1", "b1 p1 r1 k1"}},
		{name: "consumed replay transition", events: "bcek", want: []string{"b1", "b1 c1 e1", "b1 c1 e1 k1"}},
		{name: "mutated replay key", events: "fmk", want: []string{"f1", "f1 m2 k2"}, text: "yx"},
		{name: "focus-out discards unseen", events: "fko", want: []string{"f1 o0", "f1 o0"}},
		{name: "replay rewritten to focus-out drops tail", events: "bxk", want: []string{"b1", "b1 x1"}},
		{name: "replay rewritten to reset drops tail", events: "bzk", want: []string{"b1", "b1 z1"}},
		{name: "nil hook", events: "prk", want: []string{"", ""}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var rd *Renderer
			var seen []string
			var value string
			var hits int
			cfg := RendererConfig{}
			if tc.name != "nil hook" {
				cfg.Intercept = func(ev *Input) bool {
					var tag rune
					switch ev.Kind {
					case InputPointerPress:
						tag = 'p'
						if ev.Button == pointerSecondary {
							tag = 's'
						} else if ev.Repeat {
							tag = 'c'
						}
					case InputPointerRelease:
						tag = 'r'
					case InputFocusOut:
						tag = 'o'
					case InputKey:
						tag = rune(ev.Keysym)
						switch ev.Keysym {
						case keysymTab:
							tag = 't'
						case keysymReturn:
							tag = 'e'
						}
					}
					focus := '0'
					if rd.FocusWithin("first") {
						focus = '1'
					} else if rd.FocusWithin("second") {
						focus = '2'
					}
					seen = append(seen, string([]rune{tag, focus}))
					switch tag {
					case 'b':
						rd.Focus("first")
						return true
					case 'f':
						rd.Focus("second")
						return true
					case 'c':
						return true
					case 'x':
						ev.Kind = InputFocusOut
					case 'z':
						ev.Kind = InputReset
					case 'm':
						if string(ev.Text) != "z" || ev.Modifiers != ModCapsLock || ev.Time != time.Second {
							t.Errorf("replay lost public input fields: %+v", ev)
						}
						ev.Text[0] = 'y'
					case 'k':
						if string(ev.Text) != "x" {
							t.Errorf("replayed text = %q, want x", ev.Text)
						}
					}
					return false
				}
			}
			var err error
			rd, err = newRenderer(cfg, newMocktarget(t), text.DirectorySource("../../testdata/fonts"))
			if err != nil {
				t.Fatal(err)
			}
			r := rd.rt
			r.styles = pressRuntime(`input{display:block;width:100px;height:20px}`).styles
			view := func(f *Frame) {
				root := f.Root()
				if root.Button("First", Key("first")).Activated() {
					hits++
				}
				root.Input("Second", &value, Key("second"))
			}
			r.Build(view)
			r.route(key("Tab"))
			settle(r, view)
			for _, tag := range tc.events {
				ev := Input{Kind: InputKey, Keysym: uint32(tag), Pressed: true}
				switch tag {
				case 'p', 's', 'r':
					ev = Input{Kind: InputPointerPress, X: 5, Y: 25, Button: pointerPrimary}
					if tc.events == "prk" || tc.events == "bprk" {
						ev.Y = 5
					}
					switch tag {
					case 'r':
						ev.Kind = InputPointerRelease
					case 's':
						ev.Button = pointerSecondary
					}
				case 't':
					ev.Keysym = keysymTab
				case 'c':
					ev.Kind, ev.X, ev.Y, ev.Button, ev.Repeat = InputPointerPress, 5, 25, pointerPrimary, true
				case 'e':
					ev.Keysym = keysymReturn
				case 'k':
					ev.Text = []byte("x")
				case 'm':
					ev.Text, ev.Modifiers, ev.Time = []byte("z"), ModCapsLock, time.Second
				case 'o':
					ev.Kind = InputFocusOut
				}
				rd.Input(&ev)
				clear(ev.Text) // the caller can reuse its buffer as soon as Input returns
			}
			for i, want := range tc.want {
				if i > 0 {
					r.Build(view)
				}
				if got := strings.Join(seen, " "); got != want {
					t.Fatalf("after %d commits: intercepted %q, want %q", i, got, want)
				}
			}
			settle(r, view)
			if wantActivation := strings.Contains(tc.events, "pr") || strings.Contains(tc.events, "e"); (hits == 1) != wantActivation || hits > 1 {
				t.Errorf("button activations = %d, want exactly one: %v", hits, wantActivation)
			}
			if got := strings.Join(seen, " "); got != tc.want[len(tc.want)-1] || value != tc.text {
				t.Errorf("final sequence = %q, input text = %q, want %q", got, value, tc.text)
			}
		})
	}
}

func TestTrickleInputDuringBuild(t *testing.T) {
	for _, tc := range []struct {
		name              string
		failLayout, focus bool
	}{
		{name: "activation"},
		{name: "failed layout", failLayout: true},
		{name: "view focus", focus: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := pressRuntime(`input{display:block;width:100px;height:20px}`)
			rd := &Renderer{rt: r}
			var value string
			var hits, keys int
			view := func(f *Frame) {
				root := f.Root()
				if root.Button("Go", Key("go")).Activated() {
					hits++
				}
				root.Input("Name", &value, Key("name"))
				keys += len(f.Keys())
			}
			r.Build(view)
			click := func() {
				rd.Input(&Input{Kind: InputPointerPress, X: 5, Y: 5, Button: pointerPrimary})
				rd.Input(&Input{Kind: InputPointerRelease, X: 5, Y: 5, Button: pointerPrimary})
			}
			if tc.failLayout {
				click()
				if r.transitions&transitionBarrier == 0 {
					t.Fatal("setup did not install a barrier")
				}
			}
			r.Redraw()
			built := r.Build(func(f *Frame) {
				if tc.focus {
					rd.Focus("name")
					rd.Input(&Input{Kind: InputKey, Keysym: 'x', Text: []byte("x"), Pressed: true})
				} else if !tc.failLayout {
					click()
					rd.Input(&Input{Kind: InputKey, Keysym: 'x', Pressed: true})
				}
				if tc.failLayout {
					n := f.Root()
					for range 300 {
						n = n.Box()
					}
				} else {
					view(f)
				}
			})
			if built == tc.failLayout || (r.layoutErr != nil) != tc.failLayout {
				t.Fatalf("Build() = %v, layout error = %v", built, r.layoutErr)
			}
			if tc.failLayout {
				r.Build(func(f *Frame) {
					rd.Input(&Input{Kind: InputKey, Keysym: 'x', Pressed: true})
					if len(r.held) != 1 || len(r.keys) != 0 {
						t.Fatal("retry admitted a key before the failed build's barrier committed")
					}
					view(f)
				})
				if len(r.held) != 0 || len(r.keys) != 1 || keys != 0 {
					t.Fatal("key did not replay at the retry commit")
				}
				r.Build(view)
				if keys != 1 {
					t.Fatalf("view saw %d keys, want 1", keys)
				}
				return
			}
			if tc.focus {
				if !rd.FocusWithin("name") || len(r.held) != 0 {
					t.Fatal("view's Focus must resolve and replay input at this commit")
				}
				r.Build(view)
				if value != "x" {
					t.Fatalf("input value = %q, want x", value)
				}
				return
			}
			if hits != 0 || len(r.held) != 1 || len(r.keys) != 0 {
				t.Fatalf("before activation view: hits=%d held=%d routed keys=%d", hits, len(r.held), len(r.keys))
			}
			r.Build(view)
			if hits != 1 || keys != 0 || len(r.held) != 0 || len(r.keys) != 1 {
				t.Fatalf("after activation view: hits=%d seen keys=%d held=%d routed keys=%d", hits, keys, len(r.held), len(r.keys))
			}
			r.Build(view)
			if keys != 1 {
				t.Fatalf("key reached %d views, want 1", keys)
			}
		})
	}
}

func TestTrickleRewriteAdmissionAndReceipt(t *testing.T) {
	for _, tc := range []struct {
		name                string
		held, rewrite, axis bool
	}{
		{name: "immediate rewrite admission", rewrite: true},
		{name: "replay rewrite admission", held: true, rewrite: true},
		{name: "held press retains double-click timing", held: true},
		{name: "held key rewritten to press retains receipt", held: true, rewrite: true},
		{name: "held axis rewrite retains velocity", held: true, axis: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				calls := 0
				rd, err := newRenderer(RendererConfig{Intercept: func(ev *Input) bool {
					if tc.axis && ev.Kind == InputPointerAxis {
						ev.Time = 2*time.Second + 2*ev.Time
					}
					if tc.rewrite && (ev.Kind == InputPointerMotion || (ev.Kind == InputKey && ev.Keysym == 'p')) {
						calls++
						ev.Kind, ev.X, ev.Y, ev.Button = InputPointerPress, 5, 5, pointerPrimary
					}
					return false
				}}, newMocktarget(t), text.DirectorySource("../../testdata/fonts"))
				if err != nil {
					t.Fatal(err)
				}
				r := rd.rt
				r.styles = pressRuntime("").styles
				var doubles int
				view := func(f *Frame) {
					root := f.Root()
					if tc.axis {
						root.Scroll(Key("scroll"), Inline("width:100px;height:40px")).Box(Inline("height:300px"))
					} else if _, ev := root.Pressable(Key("row")); ev.DoubleActivated() {
						doubles++
					}
				}
				r.Build(view)
				if tc.axis {
					receipt := time.Now()
					rd.Focus("missing")
					for i := 1; i <= 3; i++ {
						rd.Input(&Input{Kind: InputPointerAxis, X: 5, Y: 5, DY: 10, Source: AxisSourceFinger, Time: time.Duration(i) * 5 * time.Millisecond})
						time.Sleep(10 * time.Millisecond)
					}
					rd.Input(&Input{Kind: InputPointerAxis, X: 5, Y: 5, Source: AxisSourceFinger, StopY: true, Time: 20 * time.Millisecond})
					time.Sleep(time.Second)
					r.Build(view)
					if !rd.clockAt.Equal(receipt) {
						t.Errorf("axis clock anchor = %v, want receipt %v", rd.clockAt, receipt)
					}
					if got := r.state.motion[idKey(r.Target(0))].y.vel; got < 950 || got > 1050 {
						t.Fatalf("axis velocity = %g, want approximately 1000", got)
					}
					return
				}
				pressEv := Input{Kind: InputPointerPress, X: 5, Y: 5, Button: pointerPrimary}
				releaseEv := pressEv
				releaseEv.Kind = InputPointerRelease
				if tc.name == "replay rewrite admission" {
					rd.Focus("missing")
					releaseEv.X = 250
				}
				if tc.name == "immediate rewrite admission" {
					releaseEv.X = 250
				}
				rd.Input(&pressEv)
				rd.Input(&releaseEv)
				time.Sleep(10 * time.Millisecond)
				switch tc.name {
				case "immediate rewrite admission":
					// An off-target release uses the up slot without activating.
					rd.Input(&Input{Kind: InputPointerMotion})
					if calls != 1 || r.state.down || len(r.held) != 1 {
						t.Fatalf("rewritten press applied early: calls=%d down=%v held=%d", calls, r.state.down, len(r.held))
					}
					r.Build(view)
					if calls != 1 || !r.state.down {
						t.Fatal("rewritten press did not replay exactly once")
					}
				case "replay rewrite admission":
					// The held release is off target, leaving only the slot limit.
					rd.Input(&Input{Kind: InputPointerMotion})
					r.Build(view)
					if calls != 1 || r.state.down || len(r.held) != 1 {
						t.Fatalf("rewritten replay press applied early: calls=%d down=%v held=%d", calls, r.state.down, len(r.held))
					}
					r.Build(view)
					if calls != 1 || !r.state.down {
						t.Fatal("rewritten replay press did not apply exactly once")
					}
				default:
					if tc.rewrite {
						rd.Input(&Input{Kind: InputKey, Keysym: 'p', Pressed: true})
					} else {
						rd.Input(&pressEv)
					}
					time.Sleep(time.Second)
					r.Build(view)
					r.Build(view)
					if doubles != 1 {
						t.Fatalf("double activations = %d, want 1", doubles)
					}
				}
			})
		})
	}
}
