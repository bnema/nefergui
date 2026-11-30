package ui

import (
	"testing"

	"bnema.dev/nefergui/internal/css"
)

func TestCursorResizeShapes(t *testing.T) {
	if cursorOf(css.KeywordColResize) != CursorColResize || cursorOf(css.KeywordRowResize) != CursorRowResize {
		t.Fatal("resize keywords map to the wrong shapes")
	}
	r := newRuntime()
	view := func(f *Frame) {
		root := f.Root()
		root.Box(Key("col"), Inline("height:20px;cursor:col-resize"))
		root.Box(Key("row"), Inline("height:20px;cursor:row-resize"))
	}
	r.Build(view)
	for _, c := range []struct {
		y    float64
		want Cursor
	}{{5, CursorColResize}, {25, CursorRowResize}} {
		r.route(platformInput{Kind: "motion", X: 2, Y: c.y})
		if got := cursorOf(r.cursor()); got != c.want {
			t.Errorf("y=%v shape %v, want %v", c.y, got, c.want)
		}
	}
}

func TestCursorPressModifiersReachState(t *testing.T) {
	type model struct{}
	var m model
	view := func(f *Frame, _ *model) { f.Root().Button("go", Key("go"), Inline("width:100px;height:20px")) }
	r, settle := settledRenderer(t, &m, view)
	for _, mods := range []Modifiers{0, ModShift, ModCtrl, ModShift | ModCtrl} {
		r.Input(&Input{Kind: InputPointerPress, X: 5, Y: 5, Button: 0x110, Pressed: true, Modifiers: mods})
		r.rt.mu.Lock()
		shift, ctrl := r.rt.state.pressMods&ModShift != 0, r.rt.state.pressMods&ModCtrl != 0
		r.rt.mu.Unlock()
		if shift != (mods&ModShift != 0) || ctrl != (mods&ModCtrl != 0) {
			t.Fatalf("mods %#x: press shift=%v ctrl=%v", uint8(mods), shift, ctrl)
		}
		r.Input(&Input{Kind: InputPointerRelease, X: 5, Y: 5, Button: 0x110})
		settle()
	}
}
