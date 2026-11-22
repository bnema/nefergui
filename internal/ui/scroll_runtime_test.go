package ui

import (
	"math"
	"testing"
	"testing/synctest"
	"time"

	"bnema.dev/nefergui/internal/css"
)

// scrollHarness is a 400px scroller over 4000px of content.
type scrollHarness struct {
	r       *runtime
	content string
}

func newScrollHarness() *scrollHarness {
	h := &scrollHarness{r: newRuntime(), content: "height:4000px"}
	h.r.width, h.r.height = 400, 600
	h.r.styles = css.Compile(css.UA(), css.Parse(`scroll {width:200px;height:400px}`))
	h.r.Build(h.view)
	return h
}

func (h *scrollHarness) view(f *Frame) {
	f.Root().Scroll(Key("s")).Box(Inline(h.content))
}

func (h *scrollHarness) id() string { return idKey(h.r.committed.children[0].identity) }

func (h *scrollHarness) y() float64 { return h.r.state.scroll[h.id()].H }

// frame waits one 16ms frame and builds; it reports whether a frame was built.
func (h *scrollHarness) frame() bool {
	time.Sleep(16 * time.Millisecond)
	return h.r.Build(h.view)
}

// settle builds frames until no motion remains.
func (h *scrollHarness) settle(t *testing.T) int {
	t.Helper()
	for i := 0; i < 400; i++ {
		if !h.frame() {
			return i
		}
	}
	t.Fatal("motion never settled")
	return 0
}

func wheel(v120 int32) platformInput {
	return platformInput{Kind: "axis", X: 10, Y: 10, Source: AxisSourceWheel, Value120Y: v120}
}

func TestScrollWheelAnimatesToNotch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newScrollHarness()
		want := wheelStep(400)
		h.r.route(wheel(120))
		h.r.Build(h.view)
		if !h.r.deadline.Equal(h.r.frame.now) {
			t.Fatalf("no frame requested while animating: %v", h.r.deadline)
		}
		frames, last := 0, h.y()
		for h.frame() {
			if h.y() < last {
				t.Fatalf("wheel animation went backwards: %v < %v", h.y(), last)
			}
			last = h.y()
			frames++
		}
		if frames < 3 {
			t.Fatalf("wheel jumped in %d frames", frames)
		}
		if a := h.r.state.motion[h.id()]; a.y.Pos() != want || h.y() != math.Round(want) {
			t.Fatalf("landed at %v (offset %v), want %v", a.y.Pos(), h.y(), want)
		}
	})
}

func TestScrollWheelIgnoresContinuousDelta(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newScrollHarness()
		in := wheel(240)
		in.DY = 30
		h.r.route(in)
		h.settle(t)
		if want := 2 * wheelStep(400); h.r.state.motion[h.id()].y.Pos() != want {
			t.Fatalf("pos %v, want %v", h.r.state.motion[h.id()].y.Pos(), want)
		}
		// Without value120, 15 continuous units are one notch.
		h.r.route(platformInput{Kind: "axis", X: 10, Y: 10, Source: AxisSourceWheel, DY: 15})
		h.settle(t)
		if want := 3 * wheelStep(400); math.Abs(h.r.state.motion[h.id()].y.Pos()-want) > 1e-9 {
			t.Fatalf("fallback pos %v, want %v", h.r.state.motion[h.id()].y.Pos(), want)
		}
	})
}

func TestScrollFingerFlings(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newScrollHarness()
		rd := &Renderer{rt: h.r}
		for i := 1; i <= 6; i++ {
			rd.Input(&Input{Kind: InputPointerAxis, X: 10, Y: 10, DY: 20, Source: AxisSourceFinger})
			if h.y() != float64(20*i) {
				t.Fatalf("finger offset %v, want %d", h.y(), 20*i)
			}
			time.Sleep(8 * time.Millisecond)
		}
		h.r.Build(h.view)
		if !rd.Input(&Input{Kind: InputPointerAxis, X: 10, Y: 10, Source: AxisSourceFinger, StopY: true}) {
			t.Fatal("stop without deltas was dropped")
		}
		lifted := h.y()
		h.settle(t)
		if h.y() < lifted+200 {
			t.Fatalf("no fling: %v after lift at %v", h.y(), lifted)
		}
	})
}

func TestScrollFingerRestNoFling(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newScrollHarness()
		rd := &Renderer{rt: h.r}
		rd.Input(&Input{Kind: InputPointerAxis, X: 10, Y: 10, DY: 50, Source: AxisSourceFinger})
		time.Sleep(8 * time.Millisecond)
		rd.Input(&Input{Kind: InputPointerAxis, X: 10, Y: 10, DY: 50, Source: AxisSourceFinger})
		h.r.Build(h.view)
		time.Sleep(200 * time.Millisecond)
		rd.Input(&Input{Kind: InputPointerAxis, X: 10, Y: 10, Source: AxisSourceFinger, StopY: true})
		h.r.Build(h.view)
		if h.frame() || h.y() != 100 {
			t.Fatalf("rested finger flung to %v", h.y())
		}
	})
}

func TestScrollPressCancels(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newScrollHarness()
		h.r.route(wheel(600))
		h.r.Build(h.view)
		h.frame()
		h.r.route(platformInput{Kind: "press", X: 10, Y: 10, Button: pointerPrimary})
		h.r.route(platformInput{Kind: "release", X: 10, Y: 10, Button: pointerPrimary})
		h.r.Build(h.view)
		stopped := h.y()
		h.settle(t)
		if h.y() != stopped || stopped == 0 {
			t.Fatalf("press did not stop motion: %v then %v", stopped, h.y())
		}
	})
}

func TestScrollContentShrinkClamps(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newScrollHarness()
		h.r.route(wheel(120 * 100))
		h.r.Build(h.view)
		h.frame()
		h.content = "height:600px"
		h.settle(t)
		if h.y() != 200 {
			t.Fatalf("offset %v, want clamped 200", h.y())
		}
		if a := h.r.state.motion[h.id()]; a.active() || a.y.Pos() != 200 {
			t.Fatalf("motion not clamped: %+v", a.y)
		}
	})
}

func TestScrollWheelVirtualListRows(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newVirtual(1000, 20)
		h.r.route(platformInput{Kind: "motion", X: 10, Y: 10})
		h.r.route(platformInput{Kind: "axis", X: 10, Y: 10, Source: AxisSourceWheel, Value120Y: 120 * 20})
		id := idKey(h.list().identity)
		for i := 0; i < 60; i++ {
			built := h.r.Build(h.view)
			off := h.r.state.scroll[id].H
			if first := int(off / 20); h.first > first || h.last < int((off+200)/20) {
				t.Fatalf("frame %d: rows [%d,%d) for offset %v", i, h.first, h.last, off)
			}
			if !built && i > 0 {
				break
			}
			time.Sleep(16 * time.Millisecond)
		}
		if off := h.r.state.scroll[id].H; off != math.Round(20*wheelStep(200)) {
			t.Fatalf("final offset %v", off)
		}
	})
}

func TestScrollAnimationFrameAllocs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newScrollHarness()
		h.content = "height:400000px"
		for range 3 {
			h.r.Redraw()
			h.r.Build(h.view)
		}
		idle := testing.AllocsPerRun(10, func() {
			h.r.Redraw()
			h.r.Build(h.view)
		})
		h.r.route(wheel(120 * 1000))
		h.r.Build(h.view)
		moving := testing.AllocsPerRun(10, func() {
			time.Sleep(4 * time.Millisecond)
			if !h.r.Build(h.view) {
				panic("animation stopped")
			}
		})
		if moving > idle {
			t.Fatalf("animation frame allocs %v > idle frame %v", moving, idle)
		}
	})
}

func TestRendererEventTimeAnchor(t *testing.T) {
	var r Renderer
	now := time.Unix(100, 0)
	if got := r.eventTime(0, now); !got.Equal(now) {
		t.Fatalf("unknown ts: %v", got)
	}
	if got := r.eventTime(5*time.Second, now); !got.Equal(now) {
		t.Fatalf("first ts anchors to now: %v", got)
	}
	later := now.Add(50 * time.Millisecond)
	if got := r.eventTime(5*time.Second+20*time.Millisecond, later); !got.Equal(now.Add(20 * time.Millisecond)) {
		t.Fatalf("mapped %v", got)
	}
	// A timestamp in the future of now re-anchors.
	if got := r.eventTime(9*time.Second, later); !got.Equal(later) {
		t.Fatalf("future ts: %v", got)
	}
	// So does one more than a second behind.
	idle := later.Add(10 * time.Second)
	if got := r.eventTime(9*time.Second+time.Millisecond, idle); !got.Equal(idle) {
		t.Fatalf("stale ts: %v", got)
	}
}
