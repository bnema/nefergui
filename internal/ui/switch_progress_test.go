package ui

import (
	"math"
	"testing"
	"testing/synctest"
	"time"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/layout"
)

func TestSwitchToggleByClickEnterSpace(t *testing.T) {
	r := newRuntime()
	r.styles = css.Compile(css.UA(), css.Parse(`switch {width:200px;height:24px;font-size:16px}`))
	on, changes := false, 0
	view := func(f *Frame) {
		if f.Root().Switch("Wifi", &on, Key("sw")).Changed() {
			changes++
		}
	}
	r.Build(view)
	n := resultByID(r.output.Tree, "root/k2:sw")
	if n == nil {
		t.Fatal("switch not laid out")
	}
	click(r, view, n.Border.X+5, n.Border.Y+5)
	if !on || changes != 1 {
		t.Fatalf("click: on=%v changes=%d", on, changes)
	}
	if !r.committed.children[0].checked {
		t.Fatal(":checked not set")
	}
	r.route(key("return"))
	r.Build(view)
	if on || changes != 2 {
		t.Fatalf("enter: on=%v changes=%d", on, changes)
	}
	r.route(key("space"))
	r.Build(view)
	r.route(platformInput{Kind: "key", Key: keyEvent{Name: "space"}})
	r.Build(view)
	if !on || changes != 3 {
		t.Fatalf("space: on=%v changes=%d", on, changes)
	}
}

func TestSwitchDisabledInert(t *testing.T) {
	r := newRuntime()
	r.styles = css.Compile(css.UA(), css.Parse(`switch {width:200px;height:24px}`))
	on := false
	view := func(f *Frame) { f.Root().Switch("Off", &on, Key("sw"), Disabled(true)) }
	r.Build(view)
	n := resultByID(r.output.Tree, "root/k2:sw")
	click(r, view, n.Border.X+5, n.Border.Y+5)
	r.route(key("tab"))
	r.Build(view)
	r.route(key("return"))
	r.Build(view)
	if on {
		t.Fatal("disabled switch toggled")
	}
}

func TestSwitchThumbAndCheckedCSS(t *testing.T) {
	r := demoRuntime(t)
	r.styles = css.Compile(css.UA(), css.Parse(`switch {width:200px;font-size:16px;color:#000000} switch:checked {accent-color:#00ff00}`))
	on := false
	view := func(f *Frame) { f.Root().Switch("Dark mode", &on, Key("sw")) }
	green := css.Color{G: 1, A: 1}
	thumbX := map[bool]float64{}
	for _, state := range []bool{false, true} {
		on = state
		r.Redraw()
		r.Build(view)
		cmds := ownCommands(r, "root/k2:sw")
		n := resultByID(r.output.Tree, "root/k2:sw")
		_, filled := accentRect(cmds, green)
		if filled != state {
			t.Fatalf("checked=%v: accent track %v in %+v", state, filled, cmds)
		}
		for _, cmd := range cmds {
			if cmd.Op == "rect" && cmd.Rect.W == 12 {
				thumbX[state] = cmd.Rect.X
			}
		}
		left := n.Border.X + n.BorderWidths.Left
		if got := thumbX[state]; got < left || got+12 > left+32 {
			t.Fatalf("checked=%v: thumb x %g outside the track at %g", state, got, left)
		}
	}
	if thumbX[true]-thumbX[false] != 16 {
		t.Fatalf("thumb did not move right: %v", thumbX)
	}
}

func progressFill(t *testing.T, r *runtime, id string) (rail, fill layout.Rect, ok bool) {
	t.Helper()
	cmds := ownCommands(r, id)
	accent := r.committed.children[0].computed.Style.AccentColor
	for _, cmd := range cmds {
		if cmd.Op != "rect" {
			continue
		}
		if cmd.Color == accent {
			fill, ok = cmd.Rect, true
		} else {
			rail = cmd.Rect
		}
	}
	return rail, fill, ok
}

func TestProgressDeterminateFill(t *testing.T) {
	r := newRuntime()
	r.styles = css.Compile(css.UA(), css.Parse(`progress {width:200px;font-size:16px;accent-color:#0000ff}`))
	for _, c := range []struct{ in, want float64 }{{0, 0}, {0.5, 0.5}, {1, 1}, {math.NaN(), 0}, {-1, 0}, {2, 1}} {
		view := func(f *Frame) { f.Root().Progress("Upload", c.in, Key("p")) }
		r.Redraw()
		r.Build(view)
		rail, fill, ok := progressFill(t, r, "root/k1:p")
		if rail.W != 200 {
			t.Fatalf("%v: rail %+v", c.in, rail)
		}
		if c.want == 0 {
			if ok {
				t.Fatalf("%v: unexpected fill %+v", c.in, fill)
			}
			continue
		}
		if !ok || fill.W != c.want*rail.W || fill.X != rail.X {
			t.Fatalf("%v: fill %+v rail %+v", c.in, fill, rail)
		}
	}
}

func TestProgressIndeterminateAnimatesWhileLaidOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRuntime()
		r.styles = css.Compile(css.UA(), css.Parse(`progress {width:200px;font-size:16px;accent-color:#0000ff} progress.hidden {display:none}`))
		hidden := false
		view := func(f *Frame) {
			if hidden {
				f.Root().ProgressIndeterminate("Loading", Key("p"), Class("hidden"))
			} else {
				f.Root().ProgressIndeterminate("Loading", Key("p"))
			}
		}
		rd := &Renderer{rt: r}
		time.Sleep(200 * time.Millisecond) // the segment is visible at this phase and the next
		r.Build(view)
		_, first, ok := progressFill(t, r, "root/k1:p")
		if !ok {
			t.Fatal("no segment")
		}
		if d, ok := rd.Deadline(); !ok || d.Sub(r.frame.now) != progressFrame {
			t.Fatalf("deadline %v %v", d, ok)
		}
		time.Sleep(500 * time.Millisecond)
		r.Redraw()
		r.Build(view)
		_, second, ok := progressFill(t, r, "root/k1:p")
		if !ok || second.X == first.X {
			t.Fatalf("segment did not move: %+v -> %+v", first, second)
		}
		hidden = true
		r.Redraw()
		r.Build(view)
		if _, ok := rd.Deadline(); ok {
			t.Fatal("display:none bar requested a wake")
		}
	})
}

func TestAllocSwitchAndProgress(t *testing.T) {
	on := true
	checkbox := steadyAllocs(t, func(f *Frame) { f.Root().Checkbox("A", &on, Key("a")) })
	sw := steadyAllocs(t, func(f *Frame) { f.Root().Switch("A", &on, Key("a")) })
	t.Logf("checkbox=%v switch=%v", checkbox, sw)
	if sw > checkbox {
		t.Fatalf("switch allocs %v > checkbox %v", sw, checkbox)
	}
	v := 0.5
	slider := steadyAllocs(t, func(f *Frame) { f.Root().Slider("A", &v, 0, 1, 0.1, Key("a")) })
	progress := steadyAllocs(t, func(f *Frame) { f.Root().Progress("A", v, Key("a")) })
	t.Logf("slider=%v progress=%v", slider, progress)
	if progress > slider {
		t.Fatalf("progress allocs %v > slider %v", progress, slider)
	}
	synctest.Test(t, func(t *testing.T) {
		indeterminate := steadyAllocs(t, func(f *Frame) { f.Root().ProgressIndeterminate("A", Key("a")) })
		if indeterminate > progress {
			t.Fatalf("indeterminate allocs %v > determinate %v", indeterminate, progress)
		}
	})
}
