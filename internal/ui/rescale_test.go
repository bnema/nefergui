package ui

import (
	"math"
	"testing"
	"testing/synctest"

	"bnema.dev/nefergui/internal/text"

	"github.com/stretchr/testify/mock"
)

// rescaleView stacks two 40x20 buttons: A at y 0-20, B at y 20-40.
func rescaleView(got *string) func(*Frame, *struct{}) {
	return func(f *Frame, _ *struct{}) {
		root := f.Root()
		if root.Button("A", Key("a"), Inline("display:block;width:40px;height:20px")).Activated() {
			*got += "a"
		}
		if root.Button("B", Key("b"), Inline("display:block;width:40px;height:20px")).Activated() {
			*got += "b"
		}
	}
}

// A click held behind a focus request keeps its surface spot when the host
// zooms before the replay. The host divides surface coordinates by its zoom
// and resizes the renderer to its size divided by the zoom: a 200x100
// surface at zoom 1 and a click at surface (10, 25) on B, then zoom 2 (the
// renderer is 100x50) before the next frame. At zoom 2 surface (10, 25) is
// logical (5, 12.5): A.
func TestRendererRescalePointer(t *testing.T) {
	for _, tc := range []struct {
		name      string
		factor    float64
		hook      string // "", "watch": record the press, "rewrite": secondary to primary, waiting again
		inHook    bool
		closed    bool
		want      string // the button the replayed click activates
		hookX     float64
		hookY     float64
		hookCalls int // presses the hook saw
	}{
		{name: "zoom in", factor: 0.5, want: "a"},
		{name: "zoom in, the hook sees the new spot", factor: 0.5, hook: "watch", want: "a", hookX: 5, hookY: 12.5, hookCalls: 1},
		// The hook rewrote the press before the zoom; its rewrite waits and
		// is rebased.
		{name: "zoom in, a rewrite that waits again keeps the new spot", factor: 0.5, hook: "rewrite", want: "a", hookX: 10, hookY: 25, hookCalls: 1},
		{name: "unchanged", factor: 1, want: "b"},
		{name: "zero", factor: 0, want: "b"},
		{name: "negative", factor: -2, want: "b"},
		{name: "NaN", factor: math.NaN(), want: "b"},
		{name: "infinite", factor: math.Inf(1), want: "b"},
		{name: "inside the hook", factor: 0.5, inHook: true, want: "b"},
		{name: "closed", factor: 0.5, closed: true, want: "b"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var hookX, hookY float64
				calls := 0
				var rd *Renderer
				cfg := RendererConfig{}
				if tc.hook != "" {
					cfg.Intercept = func(ev *Input) bool {
						if tc.hook == "rewrite" && (ev.Kind == InputPointerPress || ev.Kind == InputPointerRelease) {
							ev.Button = pointerPrimary
						}
						if ev.Kind != InputPointerPress {
							return false
						}
						calls++
						hookX, hookY = ev.X, ev.Y
						if tc.hook == "rewrite" {
							rd.Focus("a") // the rewritten press waits for this commit
						}
						return false
					}
				}
				tg := newMocktarget(t)
				var err error
				rd, err = newRenderer(cfg, tg, text.DirectorySource("../../testdata/fonts"))
				if err != nil {
					t.Fatal(err)
				}
				rd.rt.styles = dialogRuntime().styles
				tg.EXPECT().Resize(mock.Anything, mock.Anything).Return()
				drawOK(tg, nil).Maybe()
				var got string
				view := rescaleView(&got)
				var out Output
				render := func() {
					for range 4 {
						if _, err := rd.Render(&out, &struct{}{}, view); err != nil {
							t.Fatal(err)
						}
					}
				}
				rd.Resize(200, 100, 1)
				render()
				button := pointerPrimary
				if tc.hook == "rewrite" {
					button = pointerSecondary
				} else {
					rd.Focus("a") // the click waits for the next commit
				}
				rd.Input(&Input{Kind: InputPointerMotion, X: 10, Y: 25})
				rd.Input(&Input{Kind: InputPointerPress, X: 10, Y: 25, Button: button})
				rd.Input(&Input{Kind: InputPointerRelease, X: 10, Y: 25, Button: button})
				if len(rd.rt.held) == 0 {
					t.Fatal("the click did not wait")
				}
				rd.inHook, rd.closed = tc.inHook, tc.closed
				rd.RescalePointer(tc.factor)
				rd.inHook, rd.closed = false, false
				rd.Resize(100, 50, 2) // the host's size divided by zoom 2
				render()
				if got != tc.want {
					t.Errorf("activated %q, want %q", got, tc.want)
				}
				if calls != tc.hookCalls || hookX != tc.hookX || hookY != tc.hookY {
					t.Errorf("hook saw %d presses, the last at %v,%v; want %d at %v,%v", calls, hookX, hookY, tc.hookCalls, tc.hookX, tc.hookY)
				}
			})
		})
	}
}

// Waiting scroll events keep their spot; finger and continuous deltas
// follow the zoom, wheel deltas count notches and stay. The pointer
// position follows too: the next commit's hover hit-test uses it, and a
// passive scrollbar hover is hit-tested again.
func TestRendererRescalePointerAxis(t *testing.T) {
	for _, tc := range []struct {
		name   string
		source AxisSource
		dy     float64
		n120   int32
		wantDY float64
	}{
		{name: "finger", source: AxisSourceFinger, dy: 8, wantDY: 4},
		{name: "continuous", source: AxisSourceContinuous, dy: 8, wantDY: 4},
		{name: "wheel with notches", source: AxisSourceWheel, dy: 15, n120: 120, wantDY: 15},
		{name: "wheel without notches", source: AxisSourceWheel, dy: 15, wantDY: 15},
		{name: "wheel tilt", source: AxisSourceWheelTilt, dy: 15, wantDY: 15},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r := dialogRuntime()
				rd := &Renderer{rt: r}
				view := func(f *Frame) {
					root := f.Root()
					root.Button("A", Key("a"))
					root.Button("B", Key("b"))
				}
				r.Build(view)
				settle(r, view)
				rd.Input(&Input{Kind: InputPointerMotion, X: 5, Y: 25})
				r.state.barHover = scrollbarBar{id: "stale", vertical: true}
				rd.Focus("a")
				rd.Input(&Input{Kind: InputPointerAxis, X: 5, Y: 25, DY: tc.dy, Value120Y: tc.n120, Source: tc.source})
				rd.RescalePointer(0.5)
				if r.state.x != 2.5 || r.state.y != 12.5 {
					t.Fatalf("pointer = %v,%v, want 2.5,12.5", r.state.x, r.state.y)
				}
				if r.state.barHover.id != "" {
					t.Fatal("a passive scrollbar hover survived")
				}
				if e := r.held[0].in; e.Y != 12.5 || e.DY != tc.wantDY || e.Value120Y != tc.n120 {
					t.Fatalf("held axis: y %v dy %v notches %v; want y 12.5, dy %v, notches %v", e.Y, e.DY, e.Value120Y, tc.wantDY, tc.n120)
				}
				settle(r, view)
				if h := r.lookup(idKey(r.state.hover)); h == nil || h.key != "a" {
					t.Fatalf("hover = %v, want a", h)
				}
			})
		})
	}
}

// Applied input keeps the space it was resolved in: the origin of a press
// and a scrollbar drag in progress are not rebased.
func TestRendererRescalePointerKeepsApplied(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := dialogRuntime()
		rd := &Renderer{rt: r}
		r.state.pressX, r.state.pressY = 10, 30
		r.state.barDrag = scrollbarDrag{bar: scrollbarBar{id: "s", vertical: true}, from: 40}
		r.state.barHover = r.state.barDrag.bar
		rd.RescalePointer(0.5)
		if r.state.pressX != 10 || r.state.pressY != 30 || r.state.barDrag.from != 40 || r.state.barHover.id != "s" {
			t.Fatalf("applied state changed: press %v,%v drag from %v hover %q", r.state.pressX, r.state.pressY, r.state.barDrag.from, r.state.barHover.id)
		}
	})
}
