//go:build linux

package ui

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/layout"
	"bnema.dev/nefergui/internal/presentation/session"
	"bnema.dev/nefergui/internal/text"
	"github.com/stretchr/testify/mock"
)

type testModel struct {
	clicks int
	rects  []Rect
}

func testView(f *Frame, m *testModel) {
	root := f.Root()
	if root.Button("Go", Key("go"), Inline("width:60px;height:20px")).Activated() {
		m.clicks++
	}
	if m.rects != nil {
		_ = f.SetInputRects(m.rects)
	}
}

func newTestRenderer(t *testing.T) (*Renderer, *mocktarget) {
	t.Helper()
	tg := newMocktarget(t)
	r, err := newRenderer(RendererConfig{}, tg, text.DirectorySource("../../testdata/fonts"))
	if err != nil {
		t.Fatal(err)
	}
	return r, tg
}

func drawOK(tg *mocktarget, fill func(*session.Output)) *mocktarget_Draw_Call {
	return tg.EXPECT().Draw(mock.Anything, mock.Anything, mock.Anything).
		RunAndReturn(func(_ []layout.Command, _ float64, out *session.Output) (bool, error) {
			*out = session.Output{Buffer: 1, Width: 100, Height: 50}
			if fill != nil {
				fill(out)
			}
			return true, nil
		})
}

func TestKeysymNames(t *testing.T) {
	for sym, want := range map[uint32]string{
		0x20: "space", 0xff09: "tab", 0xfe20: "iso_left_tab", 0xff51: "left", 0xff53: "right",
		0xff52: "up", 0xff54: "down", 0xff50: "home", 0xff57: "end", 0xff55: "page_up",
		0xff56: "page_down", 0xff08: "backspace", 0xffff: "delete", 'a': "a", 'A': "a",
		'c': "c", 'x': "x", 'v': "v", 0xff0d: "return", 0xff8d: "kp_enter", 0xff1b: "escape",
		'z': "z", 'Z': "z", 'y': "y", 'Y': "y", 'q': "q", 'Q': "q", '7': "7", 0xffe1: "",
	} {
		if got := keysymName(sym); got != want {
			t.Errorf("keysym %#x: got %q want %q", sym, got, want)
		}
	}
}

func TestRendererRenderBeforeResizeAndWhenUnchanged(t *testing.T) {
	r, tg := newTestRenderer(t)
	var m testModel
	var out Output
	if ok, err := r.Render(&out, &m, testView); ok || err != nil {
		t.Fatalf("before Resize: ok=%v err=%v", ok, err)
	}
	tg.EXPECT().Resize(mock.Anything, mock.Anything).Return().Once()
	r.Resize(100, 50, 2)
	drawOK(tg, nil).Once()
	if ok, err := r.Render(&out, &m, testView); !ok || err != nil {
		t.Fatalf("first render: ok=%v err=%v", ok, err)
	}
	if out.Buffer != 1 || out.Width != 100 || len(out.Damage) != 1 || out.Damage[0] != (Rect{Width: 100, Height: 50}) {
		t.Fatalf("output: %+v", out)
	}
	// Nothing changed: no rebuild result, so no Draw (the mock has no further expectation).
	if ok, err := r.Render(&out, &m, testView); ok || err != nil {
		t.Fatalf("unchanged view: ok=%v err=%v", ok, err)
	}
}

func TestRendererHitWithin(t *testing.T) {
	for _, tc := range []struct {
		name, key     string
		x, y          float64
		layer         bool
		clip, capture bool
		unrendered    bool
		want          bool
	}{
		{name: "keyed element", key: "panel", x: 25, y: 25, want: true},
		{name: "descendant", key: "panel", x: 5, y: 5, want: true},
		{name: "outside key", key: "panel", x: 50, y: 25},
		{name: "outside layout", key: "root", x: -1, y: -1},
		{name: "keyed root", key: "root", x: 5, y: 5, want: true},
		{name: "covered by layer", key: "panel", x: 25, y: 25, layer: true},
		{name: "keyed layer", key: "overlay", x: 25, y: 25, layer: true, want: true},
		{name: "before first render", key: "panel", x: 25, y: 25, unrendered: true},
		{name: "capture does not extend region", key: "panel", x: 65, y: 5, capture: true},
		{name: "other region under capture", key: "other", x: 65, y: 5, capture: true, want: true},
		{name: "inside clipped descendant", key: "child", x: 5, y: 5, clip: true, want: true},
		{name: "outside ancestor clip", key: "child", x: 25, y: 5, clip: true},
		{name: "empty key", x: 5, y: 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, tg := newTestRenderer(t)
			tg.EXPECT().Resize(int32(100), int32(50)).Return().Once()
			r.Resize(100, 50, 1)
			if !tc.unrendered {
				drawOK(tg, nil).Once()
				var out Output
				view := func(f *Frame, _ *struct{}) {
					stack := f.Root(Key("root")).Stack(Inline("width:100px;height:50px"))
					panel := stack.Stack(Key("panel")).Rect(0, 0, 40, 40)
					if tc.capture {
						panel.Box().Rect(0, 0, 35, 25).Button("Grab", Key("grab"))
						stack.Box(Key("other")).Rect(60, 0, 30, 30)
					} else if tc.clip {
						panel.Stack(Inline("overflow:hidden")).Rect(0, 0, 15, 15).Box(Key("child")).Rect(0, 0, 35, 10)
					} else {
						panel.Box().Rect(0, 0, 10, 10)
					}
					if tc.layer {
						layer, _ := f.Layer(Key("overlay"))
						layer.Box(Inline("background:blue")).Rect(0, 0, 40, 40)
					}
				}
				if ok, err := r.Render(&out, &struct{}{}, view); !ok || err != nil {
					t.Fatalf("render: ok=%v err=%v", ok, err)
				}
			}
			if tc.capture {
				r.Input(&Input{Kind: InputPointerPress, X: 5, Y: 5, Button: pointerPrimary})
				if !keyedWithin(r.rt.state.capture, "grab") {
					t.Fatal("setup did not capture the button")
				}
			}
			if got := r.HitWithin(tc.x, tc.y, tc.key); got != tc.want {
				t.Errorf("HitWithin(%g, %g, %q) = %v, want %v", tc.x, tc.y, tc.key, got, tc.want)
			}
		})
	}
}

func TestRendererHitWithinFromView(t *testing.T) {
	r, tg := newTestRenderer(t)
	tg.EXPECT().Resize(int32(100), int32(50)).Return().Once()
	r.Resize(100, 50, 1)
	drawOK(tg, nil).Twice()
	var out Output
	for _, key := range []string{"first", "second"} {
		r.Invalidate()
		view := func(f *Frame, _ *struct{}) {
			f.Root(Key(key)).Box(Inline("width:20px;height:20px"))
			if r.HitWithin(5, 5, key) || r.HitWithin(5, 5, "first") != (key == "second") {
				t.Errorf("building %q: HitWithin must see only the previous commit", key)
			}
		}
		if ok, err := r.Render(&out, &struct{}{}, view); !ok || err != nil {
			t.Fatalf("render: ok=%v err=%v", ok, err)
		}
		if !r.HitWithin(5, 5, key) {
			t.Errorf("committed root %q does not hit", key)
		}
	}
}

func TestRendererKeepsFrameWhenNoBufferFree(t *testing.T) {
	r, tg := newTestRenderer(t)
	var m testModel
	var out Output
	tg.EXPECT().Resize(mock.Anything, mock.Anything).Return().Once()
	r.Resize(100, 50, 1)
	tg.EXPECT().Draw(mock.Anything, mock.Anything, mock.Anything).Return(false, nil).Once()
	tg.EXPECT().Waiting().Return(true).Once()
	if ok, err := r.Render(&out, &m, testView); ok || err != nil {
		t.Fatalf("no buffer: ok=%v err=%v", ok, err)
	}
	if !r.Pending() {
		t.Fatal("a built frame blocked on the GPU must report Pending")
	}
	drawOK(tg, nil).Once()
	if ok, err := r.Render(&out, &m, testView); !ok || err != nil {
		t.Fatalf("retry: ok=%v err=%v", ok, err)
	}
}

func TestRendererDrawError(t *testing.T) {
	r, tg := newTestRenderer(t)
	var m testModel
	var out Output
	tg.EXPECT().Resize(mock.Anything, mock.Anything).Return().Once()
	r.Resize(100, 50, 1)
	boom := errors.New("boom")
	tg.EXPECT().Draw(mock.Anything, mock.Anything, mock.Anything).Return(false, boom).Once()
	if ok, err := r.Render(&out, &m, testView); ok || !errors.Is(err, boom) {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
}

func TestRendererResizeReachesTargetInPhysicalPixels(t *testing.T) {
	r, tg := newTestRenderer(t)
	tg.EXPECT().Resize(int32(150), int32(75)).Return().Once()
	r.Resize(100, 50, 1.5)
	r.Resize(100, 50, 1.5) // unchanged: no second call
	r.Resize(0, 50, 1)     // invalid: ignored
	r.Resize(10, 10, 0)    // invalid: ignored
}

func TestRendererInputActivatesButtonAndRequestsRedraw(t *testing.T) {
	r, tg := newTestRenderer(t)
	var m testModel
	var out Output
	tg.EXPECT().Resize(mock.Anything, mock.Anything).Return().Once()
	r.Resize(200, 100, 1)
	drawOK(tg, nil).Maybe()
	for i := 0; i < 3; i++ {
		if _, err := r.Render(&out, &m, testView); err != nil {
			t.Fatal(err)
		}
	}
	if r.Input(&Input{Kind: InputPointerMotion, X: 5, Y: 5}) != true {
		t.Fatal("hover over a button needs a redraw")
	}
	r.Input(&Input{Kind: InputPointerPress, X: 5, Y: 5, Button: 0x110, Pressed: true})
	if !r.Input(&Input{Kind: InputPointerRelease, X: 5, Y: 5, Button: 0x110}) {
		t.Fatal("release did not request redraw")
	}
	for i := 0; i < 3; i++ {
		if _, err := r.Render(&out, &m, testView); err != nil {
			t.Fatal(err)
		}
	}
	if m.clicks != 1 {
		t.Fatalf("clicks=%d", m.clicks)
	}
	// Keyboard: Tab focuses, Return activates, text comes from Text.
	r.Input(&Input{Kind: InputPointerLeave})
	r.Input(&Input{Kind: InputKey, Keysym: 0xff09, Pressed: true})
	r.Input(&Input{Kind: InputKey, Keysym: 0xff0d, Pressed: true})
	for i := 0; i < 3; i++ {
		if _, err := r.Render(&out, &m, testView); err != nil {
			t.Fatal(err)
		}
	}
	if m.clicks != 2 {
		t.Fatalf("Return did not activate the focused button: clicks=%d", m.clicks)
	}
	if r.Input(&Input{Kind: 99}) || r.Input(nil) {
		t.Fatal("unknown input requested a redraw")
	}
	if r.Input(&Input{Kind: InputPointerAxis}) {
		t.Fatal("zero scroll requested a redraw")
	}
}

func TestRendererTextInputUsesTextBytes(t *testing.T) {
	value := ""
	view := func(f *Frame, v *string) { f.Root().Input("name", v, Key("name"), Inline("width:100px;height:20px")) }
	r, settle := settledRenderer(t, &value, view)
	r.Input(&Input{Kind: InputPointerPress, X: 5, Y: 5, Button: 0x110, Pressed: true})
	r.Input(&Input{Kind: InputPointerRelease, X: 5, Y: 5, Button: 0x110})
	settle()
	text := []byte("é")
	r.Input(&Input{Kind: InputKey, Keysym: 0xe9, Pressed: true, Text: text})
	text[0] = 0 // the caller may reuse the buffer after the call
	settle()
	if value != "é" {
		t.Fatalf("value=%q", value)
	}
}

func TestRendererOutputCarriesCursorAndInputRects(t *testing.T) {
	r, tg := newTestRenderer(t)
	m := testModel{rects: []Rect{{1, 2, 30, 20}}}
	var out Output
	tg.EXPECT().Resize(mock.Anything, mock.Anything).Return().Once()
	r.Resize(200, 100, 1)
	drawOK(tg, nil).Maybe()
	r.Input(&Input{Kind: InputPointerMotion, X: 5, Y: 5}) // over the button: pointer cursor
	if ok, err := r.Render(&out, &m, testView); !ok || err != nil {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if out.Cursor != CursorPointer || !out.InputRectsChanged || len(out.InputRects) != 1 || out.InputRects[0] != (Rect{1, 2, 30, 20}) {
		t.Fatalf("output: cursor=%v changed=%v rects=%v", out.Cursor, out.InputRectsChanged, out.InputRects)
	}
	// An unchanged region is not reported again.
	r.Invalidate()
	ok, err := r.Render(&out, &m, testView)
	if err != nil {
		t.Fatal(err)
	}
	if ok && out.InputRectsChanged && len(out.InputRects) != 0 {
		t.Fatalf("region reported twice: %+v", out)
	}
	// nil restores the whole surface: changed with no rects.
	m.rects = nil
	var nilView = func(f *Frame, _ *testModel) { f.Root(); _ = f.SetInputRects(nil) }
	r.Invalidate()
	if ok, err = r.Render(&out, &m, nilView); err != nil || !ok || !out.InputRectsChanged || out.InputRects != nil {
		t.Fatalf("nil region: ok=%v err=%v %+v", ok, err, out)
	}
}

func TestRendererForwardsReleasedAndClose(t *testing.T) {
	r, tg := newTestRenderer(t)
	tg.EXPECT().Released(uint64(3)).Return(nil).Once()
	if err := r.Released(3); err != nil {
		t.Fatal(err)
	}
	tg.EXPECT().Close().Return(nil).Once()
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	// After Close nothing reaches the target (the mock has no expectation).
	r.Resize(10, 10, 1)
	if r.Input(&Input{Kind: InputPointerMotion}) {
		t.Fatal("Input after Close requested a redraw")
	}
	if err := r.Released(3); err == nil {
		t.Fatal("Released after Close succeeded")
	}
	if err := r.Close(); err != nil { // second Close is a no-op
		t.Fatal(err)
	}
	var out Output
	var m testModel
	if _, err := r.Render(&out, &m, testView); err == nil {
		t.Fatal("Render after Close succeeded")
	}
}

func TestTextIntAndMasked(t *testing.T) {
	r := newRuntime()
	r.Build(func(f *Frame) {
		root := f.Root()
		root.TextInt("Count: ", -42)
		root.Masked(3)
		root.Masked(0)
		root.Masked(300)
	})
	c := r.committed.children
	if len(c) != 4 || c[0].text != "Count: -42" || c[1].text != "•••" || c[2].text != "" || len([]rune(c[3].text)) != 300 {
		t.Fatalf("texts: %q %q %q", c[0].text, c[1].text, c[2].text)
	}
}

// settledRenderer returns a 200x100 renderer for view and a settle function
// that renders until queued input has been applied.
func settledRenderer[T any](t *testing.T, model *T, view func(*Frame, *T)) (*Renderer, func()) {
	t.Helper()
	r, tg := newTestRenderer(t)
	tg.EXPECT().Resize(mock.Anything, mock.Anything).Return().Once()
	r.Resize(200, 100, 1)
	drawOK(tg, nil).Maybe()
	var out Output
	settle := func() {
		for i := 0; i < 3; i++ {
			if _, err := r.Render(&out, model, view); err != nil {
				t.Fatal(err)
			}
		}
	}
	settle()
	return r, settle
}

func TestModifierBits(t *testing.T) {
	// The values match neferclient's, so applications copy the bits as is.
	if ModShift != 1 || ModCtrl != 2 || ModAlt != 4 || ModSuper != 8 || ModCapsLock != 16 || ModNumLock != 32 {
		t.Fatal("modifier bit values changed")
	}
}

// Caps Lock and Num Lock must not change shortcuts, selection or activation.
func TestRendererLockModifiersDoNotChangeInput(t *testing.T) {
	inputView := func(f *Frame, v *string) { f.Root().Input("name", v, Key("name"), Inline("width:100px;height:20px")) }
	key := func(r *Renderer, keysym uint32, text string, mods Modifiers) {
		in := &Input{Kind: InputKey, Keysym: keysym, Pressed: true, Modifiers: mods}
		if text != "" {
			in.Text = []byte(text)
		}
		r.Input(in)
	}
	click := func(r *Renderer, x float64, mods Modifiers) {
		r.Input(&Input{Kind: InputPointerPress, X: x, Y: 5, Button: 0x110, Pressed: true, Modifiers: mods})
		r.Input(&Input{Kind: InputPointerRelease, X: x, Y: 5, Button: 0x110, Modifiers: mods})
	}
	for _, lock := range []Modifiers{0, ModCapsLock, ModNumLock, ModCapsLock | ModNumLock} {
		t.Run(fmt.Sprintf("lock=%#x", uint8(lock)), func(t *testing.T) {
			t.Run("CtrlA and ShiftLeft", func(t *testing.T) {
				value := "hello"
				r, settle := settledRenderer(t, &value, inputView)
				click(r, 5, lock)
				settle()
				key(r, 'a', "a", ModCtrl|lock) // select all
				settle()
				key(r, 'X', "X", lock)
				settle()
				if value != "X" {
					t.Fatalf("Ctrl+A then text: value=%q, want X", value)
				}
				key(r, 0xff51, "", ModShift|lock) // extend selection left
				settle()
				key(r, 'y', "y", lock)
				settle()
				if value != "y" {
					t.Fatalf("Shift+Left then text: value=%q, want y", value)
				}
			})
			t.Run("ShiftClick", func(t *testing.T) {
				value := "hello"
				r, settle := settledRenderer(t, &value, inputView)
				click(r, 1, lock)
				settle()
				click(r, 95, ModShift|lock) // select to the end
				settle()
				key(r, 'Z', "Z", lock)
				settle()
				if value != "Z" {
					t.Fatalf("Shift+click then text: value=%q, want Z", value)
				}
			})
			t.Run("TabReturn", func(t *testing.T) {
				m := testModel{}
				r, settle := settledRenderer(t, &m, testView)
				key(r, 0xff09, "", lock)
				key(r, 0xff0d, "", lock)
				settle()
				if m.clicks != 1 {
					t.Fatalf("Tab+Return clicks=%d, want 1", m.clicks)
				}
			})
		})
	}
}

type measureModel struct{ title, body string }

func measureView(f *Frame, m *measureModel) {
	root := f.Root(Inline("padding:4px"))
	root.Text(m.title)
	root.Text(m.body)
}

func TestRendererMeasureNaturalSizeBeforeResize(t *testing.T) {
	r, _ := newTestRenderer(t) // the mock target has no expectations: any target call fails
	m := measureModel{title: "Title", body: "short"}
	w, h, err := r.Measure(&m, measureView, 400)
	if err != nil {
		t.Fatal(err)
	}
	if w <= 8 || w >= 400 || h <= 8 || w != float64(int(w)) || h != float64(int(h)) {
		t.Fatalf("size %g x %g", w, h)
	}
	single := h
	m.body = "alpha beta gamma delta epsilon zeta eta theta iota kappa lambda mu nu xi omicron pi rho sigma tau"
	w, h, err = r.Measure(&m, measureView, 100)
	if err != nil {
		t.Fatal(err)
	}
	if w != 100 || h <= single+10 {
		t.Fatalf("wrapped size %g x %g, one-line height %g", w, h, single)
	}
}

func TestRendererMeasureValidation(t *testing.T) {
	r, _ := newTestRenderer(t)
	m := measureModel{}
	for _, bad := range []float64{0, -1, math.NaN(), math.Inf(1)} {
		if _, _, err := r.Measure(&m, measureView, bad); err == nil {
			t.Errorf("maxWidth %v accepted", bad)
		}
	}
	if _, _, err := r.Measure[measureModel](nil, measureView, 100); err == nil {
		t.Error("nil model accepted")
	}
	if _, _, err := r.Measure(&m, nil, 100); err == nil {
		t.Error("nil view accepted")
	}
	if w, h, err := r.Measure(&m, func(*Frame, *measureModel) {}, 100); err != nil || w != 0 || h != 0 {
		t.Errorf("view without root: %g x %g %v", w, h, err)
	}
	tg := r.target.(*mocktarget)
	tg.EXPECT().Close().Return(nil).Once()
	_ = r.Close()
	if _, _, err := r.Measure(&m, measureView, 100); err == nil {
		t.Error("closed renderer accepted")
	}
}

func TestRendererMeasureChangesNoState(t *testing.T) {
	r, tg := newTestRenderer(t)
	type model struct {
		clicks int
		text   string
	}
	m := model{text: "edit me"}
	view := func(f *Frame, m *model) {
		root := f.Root()
		if root.Button("Go", Key("go"), Inline("width:60px;height:20px")).Activated() {
			m.clicks++
		}
		root.Input("field", &m.text, Key("field"))
	}
	var out Output
	tg.EXPECT().Resize(mock.Anything, mock.Anything).Return().Once()
	r.Resize(200, 100, 1)
	drawOK(tg, nil).Maybe()
	render := func() {
		t.Helper()
		for i := 0; i < 3; i++ {
			if _, err := r.Render(&out, &m, view); err != nil {
				t.Fatal(err)
			}
		}
	}
	render()
	r.Input(&Input{Kind: InputPointerMotion, X: 5, Y: 5})
	r.Input(&Input{Kind: InputKey, Keysym: 0xff09, Pressed: true}) // Tab: focus the button
	render()
	draws := len(tg.Calls)
	rt := r.rt
	if rt.state.hover == nil || rt.state.focus == nil {
		t.Fatalf("setup: hover=%v focus=%v", rt.state.hover, rt.state.focus)
	}
	// Input queued but not yet built must survive Measure untouched.
	r.Input(&Input{Kind: InputPointerPress, X: 5, Y: 5, Button: 0x110, Pressed: true})
	r.Input(&Input{Kind: InputPointerRelease, X: 5, Y: 5, Button: 0x110})
	before := struct {
		state                interactionState
		committed            *element
		generation           uint64
		edits, pending, wake int
		styles               any
		engine               any
	}{rt.state, rt.committed, rt.generation, len(rt.edits), len(rt.pending), len(rt.wake), rt.styles, rt.textEngine}
	if before.pending == 0 || before.wake == 0 {
		t.Fatalf("setup: pending=%d wake=%d", before.pending, before.wake)
	}

	if _, _, err := r.Measure(&m, view, 300); err != nil {
		t.Fatal(err)
	}

	if rt.state.hover != before.state.hover || rt.state.focus != before.state.focus || rt.state.x != before.state.x || rt.state.y != before.state.y || rt.state.inside != before.state.inside || rt.state.down != before.state.down {
		t.Fatalf("interaction state changed: %+v -> %+v", before.state, rt.state)
	}
	if rt.committed != before.committed || rt.generation != before.generation {
		t.Fatal("committed tree or generation changed")
	}
	if len(rt.edits) != before.edits || rt.styles != before.styles || rt.textEngine != before.engine {
		t.Fatal("runtime parts changed")
	}
	if len(rt.pending) != before.pending || len(rt.wake) != before.wake {
		t.Fatalf("pending %d -> %d, wake %d -> %d", before.pending, len(rt.pending), before.wake, len(rt.wake))
	}
	if m.clicks != 0 || m.text != "edit me" {
		t.Fatalf("model changed: %+v", m)
	}
	if len(tg.Calls) != draws {
		t.Fatalf("target called by Measure: %d -> %d calls", draws, len(tg.Calls))
	}
	render()
	if m.clicks != 1 {
		t.Fatalf("the click queued before Measure was lost: clicks=%d", m.clicks)
	}
	if rt.state.hover == nil || rt.state.focus == nil {
		t.Fatalf("hover/focus lost after Render: %+v", rt.state)
	}
}

const measureLong = "alpha beta gamma delta epsilon zeta eta theta iota kappa lambda mu nu xi omicron pi rho sigma tau upsilon phi chi psi omega"

func TestRendererMeasureRootMargins(t *testing.T) {
	r, _ := newTestRenderer(t)
	m := measureModel{body: measureLong}
	view := func(f *Frame, m *measureModel) {
		root := f.Root(Inline("margin:20px;padding:3px"))
		root.Text(m.body)
	}
	const maxWidth = 300
	w, h, err := r.Measure(&m, view, maxWidth)
	if err != nil {
		t.Fatal(err)
	}
	// The widest wrapped line plus padding and margins: close to, never over, the limit.
	if w > maxWidth || w < maxWidth-60 {
		t.Fatalf("width %g, want within 60px below %d", w, maxWidth)
	}
	// Lay the same view out at the measured size, as a surface would.
	rt := newRuntime()
	rt.styles, rt.textEngine = r.rt.styles, r.rt.textEngine
	rt.width, rt.height = w, h
	rt.redraw = true
	if !rt.Build(func(f *Frame) { view(f, &m) }) {
		t.Fatal("build failed")
	}
	tree := rt.output.Tree
	if tree == nil {
		t.Fatal("no layout")
	}
	right, bottom := tree.Border.X+tree.Border.W+tree.Margin.Right, tree.Border.Y+tree.Border.H+tree.Margin.Bottom
	if right > w+0.01 || bottom > h+0.01 || bottom < h-1 {
		t.Fatalf("laid-out margin box %g x %g does not fit the measured %g x %g", right, bottom, w, h)
	}
	if tree.Border.X != 20 || tree.Border.Y != 20 {
		t.Fatalf("margins not applied: %+v", tree.Border)
	}
	if len(tree.Children) != 1 || len(tree.Children[0].Lines) < 2 {
		t.Fatalf("text did not wrap at the measured width: %+v", tree.Children)
	}
	// Without the margin, the same text must be shorter than with it: the
	// margin narrows the wrap width by 40px and adds 40px of height.
	_, plain, err := r.Measure(&m, func(f *Frame, m *measureModel) { f.Root(Inline("padding:3px")).Text(m.body) }, maxWidth)
	if err != nil {
		t.Fatal(err)
	}
	if h < plain+40 {
		t.Fatalf("height %g with margins, %g without: margins missing", h, plain)
	}
}

func TestRendererMeasurePercentHeightsAreIndefinite(t *testing.T) {
	r, _ := newTestRenderer(t)
	m := measureModel{title: "Title", body: "body"}
	build := func(rootStyle string) func(*Frame, *measureModel) {
		return func(f *Frame, m *measureModel) {
			root := f.Root(Inline(rootStyle))
			root.Text(m.title)
			root.Text(m.body)
		}
	}
	_, auto, err := r.Measure(&m, build("padding:4px"), 200)
	if err != nil {
		t.Fatal(err)
	}
	if auto <= 8 || auto > 200 {
		t.Fatalf("setup: content height %g", auto)
	}
	for _, style := range []string{
		"padding:4px;height:100%",
		"padding:4px;min-height:50%",
		"padding:4px;max-height:50%",
		"padding:4px;height:100%;min-height:50%;max-height:100%",
	} {
		_, h, err := r.Measure(&m, build(style), 200)
		if err != nil {
			t.Fatalf("%s: %v", style, err)
		}
		if h != auto {
			t.Errorf("%q: height %g, want the content height %g", style, h, auto)
		}
	}
	// Pixel heights still apply.
	if _, h, err := r.Measure(&m, build("height:123px"), 200); err != nil || h != 123 {
		t.Errorf("height:123px gave %g, %v", h, err)
	}
	var seen float64
	_, _, err = r.Measure(&m, func(f *Frame, m *measureModel) {
		_, seen = f.Size()
		f.Root().Text(m.title)
	}, 200)
	if err != nil || seen < 1<<20 {
		t.Errorf("Frame.Size height %g (err %v), want unbounded", seen, err)
	}
}

func TestRendererMeasureLayoutError(t *testing.T) {
	r, _ := newTestRenderer(t)
	m := measureModel{}
	flexStackWithRect := func(f *Frame, _ *measureModel) {
		root := f.Root()
		stack := root.Stack(Inline("display:flex"))
		stack.Box().Rect(0, 0, 10, 10)
	}
	_, _, err := r.Measure(&m, flexStackWithRect, 100)
	if err == nil || !strings.HasPrefix(err.Error(), "nefergui: measure: ") || !strings.Contains(err.Error(), "Rect") {
		t.Fatalf("flex Stack with a Rect child: %v", err)
	}
	deep := func(f *Frame, _ *measureModel) {
		n := f.Root()
		for i := 0; i < 300; i++ {
			n = n.Box()
		}
		n.Text("x")
	}
	_, _, err = r.Measure(&m, deep, 100)
	if !errors.Is(err, layout.ErrDepth) || !strings.HasPrefix(err.Error(), "nefergui: measure: ") {
		t.Fatalf("deep tree: %v, want a wrapped ErrDepth", err)
	}
	// The Renderer stays usable.
	if _, _, err := r.Measure(&m, measureView, 100); err != nil {
		t.Fatalf("after errors: %v", err)
	}
}

func TestRendererMeasureDoesNotAgeSharedCaches(t *testing.T) {
	r, _ := newTestRenderer(t)
	m := measureModel{title: "one", body: "two"}
	view := func(f *Frame, m *measureModel) {
		root := f.Root(Class("rendered"))
		root.Text(m.title)
		root.Text(m.body)
	}
	other := func(f *Frame, m *measureModel) {
		f.Root(Class("other")).Text("unrelated " + m.title)
	}
	rt := r.rt
	build := func() *css.Computed {
		t.Helper()
		rt.Redraw()
		if !rt.Build(func(f *Frame) { view(f, &m) }) {
			t.Fatal("build failed")
		}
		return rt.committed.computed
	}
	first := build()
	if first == nil {
		t.Fatal("no computed style")
	}
	// Each Build that called EndFrame would age the entries out: after three
	// builds of another view the "rendered" style would be recomputed.
	for i := 0; i < 3; i++ {
		if _, _, err := r.Measure(&m, other, 200); err != nil {
			t.Fatal(err)
		}
	}
	if again := build(); again != first {
		t.Fatal("Measure aged the shared style cache: the next Render recomputed the root style")
	}
}

func TestRendererIntercept(t *testing.T) {
	for _, tc := range []struct {
		name, mode string
		key        uint32
		click      bool
		calls      int
		hits       int
	}{
		{name: "consume press", mode: "consume", click: true, calls: 2},
		{name: "consume key", mode: "consume", key: keysymReturn, calls: 1},
		{name: "rewrite button", mode: "rewrite", click: true, calls: 2, hits: 1},
		{name: "modifier omitted", mode: "pass", key: 0xffe1},
		{name: "invalidate only", mode: "invalidate", key: 'i', calls: 1},
		{name: "nil hook", key: keysymReturn, hits: 1},
		{name: "focus and hold next key", mode: "focus", key: 'f', calls: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tg := newMocktarget(t)
			var rd *Renderer
			calls := 0
			cfg := RendererConfig{}
			if tc.mode != "" {
				cfg.Intercept = func(ev *Input) bool {
					calls++
					switch tc.mode {
					case "consume":
						return ev.Kind != InputPointerRelease
					case "rewrite":
						ev.Button = pointerPrimary
					case "invalidate":
						rd.Invalidate()
						return true
					case "focus":
						if ev.Keysym != 'f' {
							return false
						}
						if !rd.FocusWithin("first") || !rd.HitWithin(5, 5, "first") {
							t.Error("hook must see the committed layout and current focus")
						}
						rd.Invalidate()
						rd.Focus("second")
						return true
					}
					return false
				}
			}
			var err error
			rd, err = newRenderer(cfg, tg, text.DirectorySource("../../testdata/fonts"))
			if err != nil {
				t.Fatal(err)
			}
			r := rd.rt
			r.styles = pressRuntime("").styles
			var hits, second int
			view := func(f *Frame) {
				root := f.Root()
				if root.Button("First", Key("first")).Activated() {
					hits++
				}
				if root.Button("Second", Key("second")).Activated() {
					second++
				}
			}
			r.Build(view)
			r.route(key("Tab"))
			settle(r, view)
			if tc.click {
				button := pointerPrimary
				if tc.mode == "rewrite" {
					button = pointerSecondary
				}
				rd.Input(&Input{Kind: InputPointerPress, X: 5, Y: 5, Button: button})
				if tc.mode == "consume" && (r.state.down || r.transitions != 0) {
					t.Fatal("consumed press changed pointer state or transition bits")
				}
				rd.Input(&Input{Kind: InputPointerRelease, X: 5, Y: 5, Button: button})
			} else {
				need := rd.Input(&Input{Kind: InputKey, Keysym: tc.key, Pressed: true})
				if tc.mode == "invalidate" && (!need || len(r.keys) != 0 || len(r.held) != 0 || !r.Build(view) || !rd.FocusWithin("first")) {
					t.Fatal("Invalidate alone must request a build without routing the key or changing focus")
				}
				if tc.mode == "consume" && (r.transitions != 0 || len(r.pending) != 0) {
					t.Fatal("consumed key queued input or changed transition bits")
				}
			}
			if tc.mode == "focus" {
				rd.Input(&Input{Kind: InputKey, Keysym: keysymReturn, Pressed: true})
				if !rd.FocusWithin("first") || len(r.held) != 1 || calls != 1 {
					t.Fatal("key after Focus must wait without invoking the hook")
				}
				r.Build(view)
				if !rd.FocusWithin("second") || second != 0 {
					t.Fatal("focus must commit before the held activation reaches the view")
				}
			}
			settle(r, view)
			if calls != tc.calls || hits != tc.hits || (second == 1) != (tc.mode == "focus") {
				t.Errorf("hook calls = %d, first activations = %d, second activations = %d", calls, hits, second)
			}
		})
	}
}

func TestRendererInterceptLifecycle(t *testing.T) {
	for _, tc := range []struct {
		name string
		kind InputKind
		mode string
	}{
		{name: "focus-out cannot be consumed", kind: InputFocusOut, mode: "consume"},
		{name: "reset cannot be rewritten", kind: InputReset, mode: "rewrite"},
		{name: "focus-out cancels request", kind: InputFocusOut},
		{name: "panicking focus-out", kind: InputFocusOut, mode: "loss panic"},
		{name: "panicking reset", kind: InputReset, mode: "loss panic"},
		{name: "Render during focus-out", kind: InputFocusOut, mode: "render"},
		{name: "Render during normal input", mode: "render"},
		{name: "close during immediate input", mode: "close"},
		{name: "close during replay", mode: "close replay"},
		{name: "panic during replay", mode: "panic"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var rd *Renderer
			var seen string
			var render func() (bool, error)
			var err error
			tg := newMocktarget(t)
			rd, err = newRenderer(RendererConfig{Intercept: func(ev *Input) bool {
				if tc.kind != 0 && ev.Kind == tc.kind {
					seen += "loss"
					if tc.mode == "loss panic" {
						panic("loss notification")
					}
					if tc.mode == "render" {
						if ok, err := render(); ok || err != nil {
							t.Errorf("nested Render: %v, %v", ok, err)
						}
						if ev.Kind != tc.kind {
							t.Error("loss notification scratch changed")
						}
						if rd.FocusWithin("go") || len(rd.rt.held) != 0 {
							t.Error("hook saw state before cleanup")
						}
					}
					if tc.mode == "rewrite" {
						ev.Kind = InputFocusIn
					}
					return tc.mode == "consume"
				}
				if ev.Kind == InputKey {
					seen += string(rune(ev.Keysym))
					switch tc.mode {
					case "render":
						if ev.Keysym != '1' {
							t.Errorf("unexpected nested keysym %#x", ev.Keysym)
							return true
						}
						if ok, err := render(); ok || err != nil {
							t.Errorf("nested Render: %v, %v", ok, err)
						}
						if rd.Input(&Input{Kind: InputKey, Keysym: '2', Pressed: true}) {
							t.Error("nested Input routed")
						}
						if ev.Keysym != '1' {
							t.Error("normal notification scratch changed")
						}
					case "close", "close replay":
						if err := rd.Close(); err != nil {
							t.Error(err)
						}
					case "panic":
						if ev.Keysym == '2' {
							panic("interceptor panic")
						}
					}
				}
				return false
			}}, tg, text.DirectorySource("../../testdata/fonts"))
			if err != nil {
				t.Fatal(err)
			}
			rd.rt.styles = pressRuntime("").styles
			view := func(f *Frame, _ *struct{}) { f.Root().Button("Go", Key("go")) }
			var out Output
			render = func() (bool, error) { return rd.Render(&out, &struct{}{}, view) }
			tg.EXPECT().Resize(int32(100), int32(50)).Return().Once()
			rd.Resize(100, 50, 1)
			drawOK(tg, nil).Once()
			if ok, err := render(); !ok || err != nil {
				t.Fatalf("initial render: %v, %v", ok, err)
			}
			keyInput := func(k uint32) { rd.Input(&Input{Kind: InputKey, Keysym: k, Pressed: true}) }
			if tc.kind != 0 {
				rd.Input(&Input{Kind: InputPointerPress, X: 5, Y: 5, Button: pointerPrimary})
				rd.Focus("go")
				keyInput('1')
				func() {
					defer func() {
						if tc.mode == "loss panic" {
							if got := recover(); got != "loss notification" {
								t.Fatalf("panic = %v", got)
							}
						}
					}()
					rd.Input(&Input{Kind: tc.kind})
				}()
				if seen != "loss" || len(rd.rt.held) != 0 || rd.rt.focusKeyRequest != "" || rd.rt.state.down || rd.rt.state.capture != nil || rd.rt.state.inside || rd.FocusWithin("go") {
					t.Fatalf("cleanup incomplete: seen=%q held=%d request=%q down=%v", seen, len(rd.rt.held), rd.rt.focusKeyRequest, rd.rt.state.down)
				}
				if tc.mode == "loss panic" {
					keyInput('3')
					if seen != "loss3" || len(rd.rt.keys) != 1 || rd.rt.keys[0].Name != "3" {
						t.Fatalf("normal input rejected after panic: seen=%q keys=%v", seen, rd.rt.keys)
					}
				}
				return
			}
			if tc.mode == "render" {
				rd.Invalidate()
				keyInput('1')
				if seen != "1" || len(rd.rt.keys) != 1 {
					t.Fatalf("normal routing after nested Render: seen=%q keys=%v", seen, rd.rt.keys)
				}
				return
			}
			if tc.mode == "close" || tc.mode == "close replay" {
				if tc.mode == "close replay" {
					rd.Focus("go")
				}
				keyInput('1')
				if tc.mode == "close replay" {
					keyInput('2')
					drawOK(tg, nil).Once()
					if ok, err := render(); !ok || err != nil {
						t.Fatalf("render with ignored Close: %v, %v", ok, err)
					}
				}
				want := "1"
				if tc.mode == "close replay" {
					want = "12"
				}
				if rd.closed || seen != want || len(rd.rt.keys) != len(want) || len(rd.rt.held) != 0 {
					t.Fatalf("Close must be ignored: closed=%v seen=%q keys=%v held=%d", rd.closed, seen, rd.rt.keys, len(rd.rt.held))
				}
				return
			}
			rd.Focus("go")
			for k := uint32('1'); k <= '3'; k++ {
				keyInput(k)
			}
			func() {
				defer func() {
					if got := recover(); got != "interceptor panic" {
						t.Fatalf("panic = %v", got)
					}
				}()
				_, _ = render()
			}()
			if seen != "12" || len(rd.rt.held) != 1 {
				t.Fatalf("after panic: seen=%q held=%d, want 12 and one held", seen, len(rd.rt.held))
			}
			drawOK(tg, nil).Once()
			if ok, err := render(); !ok || err != nil || seen != "123" {
				t.Fatalf("retry: %v, %v, seen=%q", ok, err, seen)
			}
		})
	}
}

func TestRendererResizeInsideIntercept(t *testing.T) {
	for _, tc := range []struct {
		name   string
		replay bool
	}{
		{name: "immediate"},
		{name: "replay", replay: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tg := newMocktarget(t)
			var r *Renderer
			var err error
			calls := 0
			r, err = newRenderer(RendererConfig{Intercept: func(*Input) bool {
				calls++
				r.Resize(120, 60, 2)
				return true
			}}, tg, text.DirectorySource("../../testdata/fonts"))
			if err != nil {
				t.Fatal(err)
			}
			tg.EXPECT().Resize(int32(100), int32(50)).Return().Once()
			r.Resize(100, 50, 1)
			var out Output
			view := func(f *Frame, _ *struct{}) { f.Root().Button("Go", Key("go")) }
			if tc.replay {
				r.Focus("go")
			}
			r.Input(&Input{Kind: InputKey, Keysym: 'x', Pressed: true})
			if tc.replay && calls != 0 {
				t.Fatal("hook ran before replay")
			}
			tg.EXPECT().Draw(mock.Anything, float64(1), mock.Anything).RunAndReturn(func(_ []layout.Command, _ float64, out *session.Output) (bool, error) {
				*out = session.Output{Width: r.pw, Height: r.ph}
				return true, nil
			}).Once()
			if ok, err := r.Render(&out, &struct{}{}, view); !ok || err != nil || calls != 1 || out.Width != 100 || out.Height != 50 {
				t.Fatalf("render: ok=%v err=%v calls=%d size=%dx%d", ok, err, calls, out.Width, out.Height)
			}
			tg.EXPECT().Resize(int32(240), int32(120)).Return().Once()
			r.Resize(120, 60, 2)
			if r.pw != 240 || r.ph != 120 || r.scale != 2 {
				t.Fatal("Resize after Render did not apply")
			}
		})
	}
}
