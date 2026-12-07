package ui

import (
	"math"
	"testing"
	"testing/synctest"
	"time"

	"bnema.dev/nefergui/internal/layout"
	"bnema.dev/nefergui/internal/text"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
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
// leave keeps its spot too.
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
				rd.Focus("a")
				rd.Input(&Input{Kind: InputPointerAxis, X: 5, Y: 25, DY: tc.dy, Value120Y: tc.n120, Source: tc.source})
				rd.RescalePointer(0.5)
				if r.state.x != 2.5 || r.state.y != 12.5 {
					t.Fatalf("pointer = %v,%v, want 2.5,12.5", r.state.x, r.state.y)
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

// A held leave keeps its spot for the hook too.
func TestRendererRescalePointerLeave(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var leaveX, leaveY float64
		rd := &Renderer{rt: dialogRuntime()}
		rd.intercept = func(ev *Input) bool {
			if ev.Kind == InputPointerLeave {
				leaveX, leaveY = ev.X, ev.Y
			}
			return false
		}
		rd.rt.interceptInput = rd.interceptEvent
		view := func(f *Frame) { f.Root().Button("A", Key("a")) }
		rd.rt.Build(view)
		settle(rd.rt, view)
		rd.Focus("a")
		rd.Input(&Input{Kind: InputPointerLeave, X: 10, Y: 30})
		rd.RescalePointer(0.5)
		settle(rd.rt, view)
		if leaveX != 5 || leaveY != 15 {
			t.Fatalf("hook saw the leave at %v,%v, want 5,15", leaveX, leaveY)
		}
	})
}

func TestRendererRescalePointerRowDrag(t *testing.T) {
	for _, tc := range []struct {
		name             string
		y                float64
		oldZoom, zoom    float64
		dragging, queued bool
	}{
		{"active drag", 90, 1, 1.1, true, false},
		{"queued row pressable motion", 90, 1, 1.1, true, true},
		{"stationary below threshold after zoom out", 33.8, 1.1, 1, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newRowsPress()
				tg := newMocktarget(t)
				tg.EXPECT().Resize(mock.Anything, mock.Anything).Return().Twice()
				rd := &Renderer{rt: h.r, target: tg}
				rd.Resize(int(math.Round(440/tc.oldZoom)), int(math.Round(660/tc.oldZoom)), tc.oldZoom)
				h.frame()
				h.route(platformInput{Kind: "press", X: 100, Y: 30})
				h.frame()
				h.route(platformInput{Kind: "motion", X: 100, Y: tc.y})
				if tc.queued {
					require.NotEmpty(t, h.r.pending)
				} else {
					h.frame()
				}
				factor := tc.oldZoom / tc.zoom
				rd.RescalePointer(factor)
				rd.Resize(int(math.Round(440/tc.zoom)), int(math.Round(660/tc.zoom)), tc.zoom)
				x, y := 100*tc.oldZoom/tc.zoom, tc.y*tc.oldZoom/tc.zoom
				originY := 30 * factor
				check := func(ev PressEvent, atY float64, dragging bool) {
					require.True(t, ev.Held())
					require.Equal(t, dragging, ev.Dragging())
					px, py := ev.Pointer()
					require.InDelta(t, x, px, 1e-6)
					require.InDelta(t, atY, py, 1e-6)
					ox, oy := ev.Origin()
					require.InDelta(t, x, ox, 1e-6)
					require.InDelta(t, originY, oy, 1e-6)
				}
				h.frame()
				check(h.press, y, tc.dragging)
				if tc.queued {
					check(h.rowPress[1], y, true)
				}
				h.route(platformInput{Kind: "motion", X: x, Y: y})
				h.frame()
				check(h.press, y, tc.dragging)
				check(h.rowPress[1], y, tc.dragging)
				if !tc.dragging {
					require.Equal(t, 1, h.r.state.clicks.clicks())
				}
				h.route(platformInput{Kind: "motion", X: x, Y: y + 1})
				h.frame()
				check(h.press, y+1, tc.dragging || (tc.y-30)*factor+1 > 4*factor)
			})
		})
	}
}

func TestRendererRescalePointerThumbDrag(t *testing.T) {
	for _, tc := range []struct {
		name                                   string
		vertical, clamp, beforeCommit, zoomOut bool
	}{
		{"vertical", true, false, false, false},
		{"horizontal", false, false, false, false},
		{"horizontal zoom out", false, false, false, true},
		{"vertical with offset clamped by new layout", true, true, false, false},
		{"motion and release before clamping commit", true, true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r := newRuntime()
				tg := newMocktarget(t)
				tg.EXPECT().Resize(int32(440), int32(440)).Return().Twice()
				rd := &Renderer{rt: r, target: tg}
				content := "width:4000px;height:4000px;flex-shrink:0"
				view := func(f *Frame) {
					style := "width:440px;height:440px;overflow:auto"
					if f.width == 400 {
						style = "width:400px;height:400px;overflow:auto"
					}
					f.Root().Box(Key("s"), Inline(style)).Box(Inline(content))
				}
				oldZoom, zoom := 1.0, 1.1
				oldSize, newSize := 440, 400
				if tc.zoomOut {
					oldZoom, zoom = zoom, oldZoom
					oldSize, newSize = newSize, oldSize
				}
				rd.Resize(oldSize, oldSize, oldZoom)
				settle(r, view)
				e := r.committed.children[0]
				id := idKey(e.identity)
				geom := func() scrollbarGeom {
					g, ok := r.barGeom(r.lookup(id), resultByID(r.output.Tree, id), tc.vertical)
					require.True(t, ok)
					return g
				}
				old := geom()
				x, y := old.thumb.X+old.thumb.W/2, old.thumb.Y+old.thumb.H/2
				point := func(kind InputKind) { rd.Input(&Input{Kind: kind, X: x, Y: y, Button: pointerPrimary}) }
				advance := func(delta float64) {
					if tc.vertical {
						y += delta
					} else {
						x += delta
					}
					point(InputPointerMotion)
				}
				offset := func() float64 {
					if tc.vertical {
						return r.state.scroll[id].H
					}
					return r.state.scroll[id].W
				}
				point(InputPointerPress)
				require.Equal(t, scrollbarBar{id: id, vertical: tc.vertical}, r.state.barDrag.bar)
				advance(80)
				settle(r, view)
				before := offset()
				require.Positive(t, before)
				factor := oldZoom / zoom
				rd.RescalePointer(factor)
				rd.Resize(newSize, newSize, zoom)
				x, y = (x*oldZoom)/zoom, (y*oldZoom)/zoom
				if tc.clamp {
					content = "height:600px;flex-shrink:0"
				} else {
					content = "width:3000px;height:3000px;flex-shrink:0"
				}
				if tc.beforeCommit {
					advance(-1)
					point(InputPointerRelease)
					require.Len(t, r.held, 2)
					require.Equal(t, before, offset())
					settle(r, view)
					g := geom()
					require.Empty(t, r.held)
					require.Empty(t, r.state.barDrag.bar.id)
					require.InDelta(t, r.snapScroll(g.span-g.span/g.travel), offset(), 1e-6)
					return
				}
				settle(r, view)
				g := geom()
				require.NotEqual(t, old.travel, g.travel)
				base := offset()
				if tc.clamp {
					require.Equal(t, g.span, base)
				} else {
					require.InDelta(t, before, base, 1)
				}
				point(InputPointerMotion)
				settle(r, view)
				require.Equal(t, base, offset(), "stationary thumb must not scroll")
				advance(-1)
				settle(r, view)
				require.InDelta(t, r.snapScroll(base-g.span/g.travel), offset(), 1e-6)
			})
		})
	}
}

// A resting pointer's scrollbar hover follows the zoom at the next commit:
// the scroller's bar is at x 192-200 of a 200px scroller.
func TestRendererRescalePointerScrollbarHover(t *testing.T) {
	for _, tc := range []struct {
		name   string
		x      float64
		factor float64
		hot    bool
	}{
		{name: "the pointer leaves the bar", x: 196, factor: 0.5, hot: false},
		{name: "the pointer stays over the bar", x: 196, factor: 1.01, hot: true},
		{name: "the pointer reaches the bar", x: 98, factor: 2, hot: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newScrollHarness()
				rd := &Renderer{rt: h.r}
				h.r.route(platformInput{Kind: "motion", X: tc.x, Y: 10})
				h.r.Build(h.view)
				rd.RescalePointer(tc.factor)
				h.r.Redraw()
				h.r.Build(h.view)
				if hot := h.r.state.barHover.id != ""; hot != tc.hot {
					t.Fatalf("bar hot = %v, want %v (pointer %v)", hot, tc.hot, h.r.state.x)
				}
				if tc.hot && (h.r.state.hover != nil || h.r.state.pressHover != nil) {
					t.Fatal("the widget under the bar is still hovered")
				}
			})
		})
	}
}

func TestRendererRescaleResizeDrag(t *testing.T) {
	for _, tc := range []struct {
		name                                              string
		table, held, moved, queued, beforeCommit, zoomOut bool
	}{
		{name: "vertical splitter", held: true, moved: true},
		{name: "splitter motion and release before commit", held: true, moved: true, beforeCommit: true},
		{name: "splitter zoom out", held: true, moved: true, zoomOut: true},
		{name: "table column zoom out", table: true, held: true, moved: true, zoomOut: true},
		{name: "table column", table: true, held: true, moved: true},
		{name: "vertical splitter with queued old motion", held: true, moved: true, queued: true},
		{name: "table column with queued old motion", table: true, held: true, moved: true, queued: true},
		{name: "splitter held before the drag threshold", held: true},
		{name: "no button down"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var r *runtime
				var view func(*Frame)
				var handle func() *element
				var size *float64
				if tc.table {
					h := newTable(nil)
					r, view, size = h.r, h.view, &h.columns[0].Width
					handle = func() *element { return h.resizer(0) }
				} else {
					h := newSplit(Vertical, 120, 0, 400)
					r, view, size, handle = h.r, h.view, h.size, h.splitter
				}
				tg := newMocktarget(t)
				tg.EXPECT().Resize(int32(440), int32(330)).Return().Twice()
				rd := &Renderer{rt: r, target: tg}
				oldZoom, zoom := 1.0, 1.1
				w, h := 440, 330
				if tc.zoomOut {
					oldZoom, zoom = zoom, oldZoom
					w, h = 400, 300
				}
				rd.Resize(w, h, oldZoom)
				settle(r, view)
				b := resultByID(r.output.Tree, idKey(handle().identity)).Border
				x, y := b.X+b.W/2, b.Y+b.H/2
				point := func(kind InputKind) { rd.Input(&Input{Kind: kind, X: x, Y: y, Button: pointerPrimary}) }
				advance := func(delta float64) {
					if tc.table {
						x += delta
					} else {
						y += delta
					}
					point(InputPointerMotion)
				}
				point(InputPointerMotion)
				if tc.held {
					point(InputPointerPress)
					settle(r, view)
					require.True(t, handle().identity.same(r.state.capture))
				}
				if tc.moved {
					advance(20)
					settle(r, view)
					require.InDelta(t, 140, *size, 1e-6)
				}
				if tc.queued {
					advance(7)
					require.NotEmpty(t, r.pending, "motion should already be routed, but not built")
				}
				factor := oldZoom / zoom
				rd.RescalePointer(factor)
				rd.Resize(int(math.Round(440/zoom)), int(math.Round(330/zoom)), zoom)
				x, y = (x*oldZoom)/zoom, (y*oldZoom)/zoom
				require.InDelta(t, x, r.state.x, 1e-6)
				require.InDelta(t, y, r.state.y, 1e-6)
				if tc.held {
					// Simulate the app deriving a fresh size from the room after Resize.
					*size = r.height / 3
				}
				want := *size
				if tc.beforeCommit {
					advance(1)
					point(InputPointerRelease)
					require.Len(t, r.held, 2)
					require.True(t, r.state.down)
					settle(r, view)
					require.Empty(t, r.held)
					require.False(t, r.state.down)
					require.InDelta(t, want+1, *size, 1e-6)
					return
				}
				settle(r, view)
				require.InDelta(t, want, *size, 1e-6, "queued old-space motion must not change the new size")
				*size += 3 // The zoom commit, not the next motion, owns the baseline.
				point(InputPointerMotion)
				settle(r, view)
				require.Equal(t, want+3, *size, "stationary pointer must not resize")
				advance(1)
				settle(r, view)
				if tc.moved {
					want++
				} else {
					want += 3
				}
				require.InDelta(t, want, *size, 1e-6, "one logical pixel of motion")
			})
		})
	}
}

func TestRendererRescalePressableDrag(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := pressRuntime("")
		rd := &Renderer{rt: r}
		var ev PressEvent
		view := func(f *Frame) {
			_, ev = f.Root().Pressable(Inline("width:100px;height:100px"))
		}
		settle(r, view)
		rd.Input(&Input{Kind: InputPointerPress, X: 20, Y: 30, Button: pointerPrimary})
		settle(r, view)
		rd.Input(&Input{Kind: InputPointerMotion, X: 40, Y: 60})
		require.NotEmpty(t, r.pending)
		rd.RescalePointer(0.5)
		settle(r, view)
		require.True(t, ev.Dragging())
		x, y := ev.Pointer()
		require.Equal(t, 20.0, x)
		require.Equal(t, 30.0, y)
		x, y = ev.Origin()
		require.Equal(t, 10.0, x)
		require.Equal(t, 15.0, y)
	})
}

func TestRendererRescaleContextMenu(t *testing.T) {
	for _, tc := range []struct {
		name          string
		x, y          float64
		queued, clamp bool
	}{
		{"open at pointer", 100, 80, false, false},
		{"queued opening press", 100, 80, true, false},
		{"open near viewport edge", 430, 320, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := selectRuntime()
			tg := newMocktarget(t)
			tg.EXPECT().Resize(int32(440), int32(330)).Return().Twice()
			rd := &Renderer{rt: r, target: tg}
			view := func(f *Frame) {
				area, _ := f.Root().Pressable(Inline("width:440px;height:330px"))
				m, _ := area.ContextMenu(Inline("width:100px;height:50px"))
				m.Item("Copy")
			}
			rd.Resize(440, 330, 1)
			settle(r, view)
			if tc.queued {
				rd.Input(&Input{Kind: InputPointerPress, X: tc.x, Y: tc.y, Button: pointerSecondary})
				require.NotEmpty(t, r.pending)
			} else {
				rightClick(r, view, tc.x, tc.y)
				require.NotNil(t, r.topLayer())
			}
			const zoom = 1.1
			rd.RescalePointer(1 / zoom)
			rd.Resize(400, 300, zoom)
			settle(r, view)
			top := r.topLayer()
			require.NotNil(t, top)
			panel := top.children[0]
			require.InDelta(t, tc.x/zoom, panel.anchor.X, 1e-6)
			require.InDelta(t, tc.y/zoom, panel.anchor.Y, 1e-6)
			b := resultByID(r.output.Tree, idKey(panel.identity)).Border
			require.GreaterOrEqual(t, b.X, 0.0)
			require.GreaterOrEqual(t, b.Y, 0.0)
			require.LessOrEqual(t, b.X+b.W, 400.000001)
			require.LessOrEqual(t, b.Y+b.H, 300.000001)
			if tc.clamp {
				require.Less(t, b.X, panel.anchor.X)
			} else {
				require.InDelta(t, panel.anchor.X, b.X, 1/zoom)
				require.InDelta(t, panel.anchor.Y, b.Y, 1/zoom)
			}
		})
	}
}

func TestRendererRescaleFling(t *testing.T) {
	for _, tc := range []struct {
		name     string
		vertical bool
		zoom     float64
	}{
		{"vertical zoom in", true, 1.1},
		{"horizontal zoom out", false, 0.5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r := newRuntime()
				tg := newMocktarget(t)
				tg.EXPECT().Resize(int32(440), int32(440)).Return().Twice()
				rd := &Renderer{rt: r, target: tg}
				view := func(f *Frame) {
					f.Root().Box(Key("s"), Inline("width:300px;height:300px;overflow:auto")).Box(Inline("width:4000px;height:4000px;flex-shrink:0"))
				}
				rd.Resize(440, 440, 1)
				settle(r, view)
				for range 4 {
					ev := Input{Kind: InputPointerAxis, X: 10, Y: 10, Source: AxisSourceFinger}
					if tc.vertical {
						ev.DY = 20
					} else {
						ev.DX = 20
					}
					rd.Input(&ev)
					time.Sleep(10 * time.Millisecond)
				}
				rd.Input(&Input{Kind: InputPointerAxis, X: 10, Y: 10, Source: AxisSourceFinger, StopY: tc.vertical, StopX: !tc.vertical})
				id := idKey(r.committed.children[0].identity)
				axes := r.state.motion[id]
				require.NotNil(t, axes)
				m := &axes.x
				if tc.vertical {
					m = &axes.y
				}
				require.Equal(t, scrollFling, m.mode)
				base, speed := m.pos, m.vel
				offset := r.state.scroll[id]
				rd.RescalePointer(1 / tc.zoom)
				size := int(math.Round(440 / tc.zoom))
				rd.Resize(size, size, tc.zoom)
				settle(r, view)
				require.Equal(t, base, m.pos)
				require.Equal(t, offset, r.state.scroll[id])
				require.InDelta(t, speed, m.vel*tc.zoom, 1e-6)
				const dt = 16 * time.Millisecond
				time.Sleep(dt)
				r.Build(view)
				want := base + speed/tc.zoom*scrollFlingTau*(1-math.Exp(-dt.Seconds()/scrollFlingTau))
				require.InDelta(t, want, m.pos, 1e-6)
			})
		})
	}
}

func TestRendererRescaleCommitBarrier(t *testing.T) {
	for _, tc := range []struct {
		name        string
		cleanup     InputKind
		failedBuild bool
	}{
		{name: "below-threshold click"},
		{name: "focus-out", cleanup: InputFocusOut},
		{name: "reset", cleanup: InputReset},
		{name: "failed build", failedBuild: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r := pressRuntime("")
				tg := newMocktarget(t)
				tg.EXPECT().Resize(int32(440), int32(330)).Return().Twice()
				rd := &Renderer{rt: r, target: tg}
				clicks := 0
				view := func(f *Frame) {
					style := "margin-left:200px;width:10px;height:20px"
					if f.width == 400 {
						style = "margin-left:181px;width:10px;height:20px"
					}
					_, ev := f.Root().Pressable(Inline(style))
					if ev.Activated() {
						clicks++
					}
				}
				rd.Resize(440, 330, 1)
				settle(r, view)
				rd.Input(&Input{Kind: InputPointerPress, X: 203, Y: 10, Button: pointerPrimary})
				settle(r, view)
				require.True(t, r.state.down)
				select {
				case <-r.wake:
				default:
				}
				const zoom float64 = 1.1
				rd.RescalePointer(1 / zoom)
				select {
				case <-r.wake:
				default:
					t.Fatal("RescalePointer did not wake the loop")
				}
				rd.Resize(400, 300, zoom)
				rd.Input(&Input{Kind: InputPointerMotion, X: 204 / zoom, Y: 10 / zoom})
				rd.Input(&Input{Kind: InputPointerRelease, X: 204 / zoom, Y: 10 / zoom, Button: pointerPrimary})
				require.Len(t, r.held, 2)
				require.True(t, r.state.down)
				if tc.cleanup != 0 {
					rd.Input(&Input{Kind: tc.cleanup})
					require.Empty(t, r.held)
					require.False(t, r.state.down)
					require.Nil(t, r.state.capture)
					settle(r, view)
					require.Zero(t, clicks)
					return
				}
				if tc.failedBuild {
					require.Panics(t, func() { r.Build(func(*Frame) { panic("failed view") }) })
					require.NotZero(t, r.transitions&transitionBarrier)
					require.Len(t, r.held, 2)
					require.True(t, r.state.down)
				}
				settle(r, view)
				require.Empty(t, r.held)
				require.False(t, r.state.down)
				require.Equal(t, 1, clicks)
			})
		})
	}
}

func TestRowsDragStartsAfterAxisAtSamePoint(t *testing.T) {
	h := newRowsPress()
	h.route(platformInput{Kind: "press", X: 100, Y: 30})
	h.frame()
	h.route(platformInput{Kind: "axis", X: 100, Y: 36})
	h.frame()
	require.False(t, h.press.Dragging())
	h.route(platformInput{Kind: "motion", X: 100, Y: 36})
	h.frame()
	require.True(t, h.press.Dragging())
	require.True(t, h.rowPress[1].Dragging())
}

func TestPointerDeltaIgnoresZoomRounding(t *testing.T) {
	surface, zoom := 13.0, 1.1
	from := surface * (1 / zoom)
	at := surface / zoom
	require.NotEqual(t, from, at)
	require.Zero(t, pointerDelta(at, from))
	require.InDelta(t, 1, pointerDelta(at+1, from), 1e-12)
}

func TestRendererRescaleUndeliveredPress(t *testing.T) {
	for _, kind := range []string{"click", "drag", "row end", "row secondary", "double held", "double routed"} {
		t.Run(kind, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newRowsPress()
				r := h.r
				rd := &Renderer{rt: r}
				var ev PressEvent
				view := h.view
				if kind != "row end" && kind != "row secondary" {
					view = func(f *Frame) { _, ev = f.Root().Pressable(Inline("width:300px;height:200px")) }
					r.Redraw()
					settle(r, view)
				}
				at := time.Now()
				send := func(k string, x, y float64, button uint32) {
					r.route(platformInput{Kind: k, X: x, Y: y, Button: button, Time: at})
				}
				const primary = pointerPrimary
				x, y := 100.0, 30.0
				switch kind {
				case "row secondary":
					send("press", x, y, pointerSecondary)
					send("motion", x, y+20, 0) // the secondary point is not the current point
				case "double held", "double routed":
					send("press", x, y, primary)
					settle(r, view)
					send("release", x, y, primary)
					settle(r, view)
					if kind == "double held" {
						rd.Focus("missing")
					}
					send("press", x, y, primary)
					if kind == "double held" {
						require.Len(t, r.held, 1)
					} else {
						require.NotEmpty(t, r.pending)
					}
				default:
					send("press", x, y, primary)
					settle(r, view)
					if kind != "click" {
						y += 40
						send("motion", x, y, 0)
					}
					send("release", x, y, primary)
					require.False(t, r.state.down)
				}
				rd.RescalePointer(0.5)
				require.True(t, r.Build(view))
				if kind == "double held" {
					require.True(t, r.Build(view))
				}
				if kind == "row end" || kind == "row secondary" {
					ev = h.press
				}
				px, py := ev.Pointer()
				require.Equal(t, x/2, px)
				require.Equal(t, y/2, py)
				if kind == "row secondary" {
					require.True(t, ev.SecondaryPressed())
					return
				}
				ox, oy := ev.Origin()
				require.Equal(t, 50.0, ox)
				require.Equal(t, 15.0, oy)
				switch kind {
				case "double held", "double routed":
					require.True(t, ev.Held())
					require.Equal(t, 2, ev.Clicks())
					require.True(t, ev.DoubleActivated())
				default:
					require.True(t, ev.Released())
					require.Equal(t, kind != "click", ev.DragEnded())
					rd.RescalePointer(0.5)
					require.Equal(t, 50.0, r.state.pressX, "delivered origin must not rescale again")
					require.Equal(t, 15.0, r.state.pressY)
				}
			})
		})
	}
}

func TestRendererRescaleClampedSplitterBaseline(t *testing.T) {
	for _, tc := range []struct {
		name, oldStyle, newStyle string
		o                        Orientation
	}{
		{"vertical", "width:300px;height:330px", "width:300px;height:300px", Vertical},
		{"horizontal", "width:440px;height:200px", "width:400px;height:200px", Horizontal},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRuntime()
			tg := newMocktarget(t)
			tg.EXPECT().Resize(int32(440), int32(330)).Return().Twice()
			rd := &Renderer{rt: r, target: tg}
			size := 120.0
			view := func(f *Frame) {
				style := tc.oldStyle
				if f.width == 400 {
					style = tc.newStyle
				}
				f.Root().SplitPane(tc.o, &size, 0, 500, Inline(style))
			}
			rd.Resize(440, 330, 1)
			settle(r, view)
			box := r.committed.children[0]
			b := resultByID(r.output.Tree, idKey(box.children[1].identity)).Border
			x, y := b.X+b.W/2, b.Y+b.H/2
			point := func(kind InputKind) { rd.Input(&Input{Kind: kind, X: x, Y: y, Button: pointerPrimary}) }
			move := func(delta float64) {
				if tc.o == Vertical {
					y += delta
				} else {
					x += delta
				}
				point(InputPointerMotion)
			}
			point(InputPointerPress)
			settle(r, view)
			move(20)
			settle(r, view)
			require.InDelta(t, 140, size, 1e-6)
			size = 490 // above the room in both layouts
			const zoom float64 = 1.1
			rd.RescalePointer(1 / zoom)
			rd.Resize(400, 300, zoom)
			x, y = x/zoom, y/zoom
			move(-1)
			require.Len(t, r.held, 1)
			require.True(t, r.Build(view))
			require.Empty(t, r.held)
			require.Equal(t, 490.0, size, "the zoom commit must not mutate the supplied size")
			box = r.committed.children[0]
			room, ok := splitRoom(r.output.Tree, box, box.children[1], tc.o)
			require.True(t, ok)
			settle(r, view)
			require.InDelta(t, room-1, size, 1e-6)
		})
	}
}

func TestUnrebasedDragArithmetic(t *testing.T) {
	for _, kind := range []string{"thumb snapping", "column addition order"} {
		t.Run(kind, func(t *testing.T) {
			if kind == "thumb snapping" {
				h := newScrollHarness()
				r := h.r
				id := h.id()
				r.setScroll(id, layout.Size{H: 0.25})
				r.route(platformInput{Kind: "press", X: 195, Y: 10, Button: pointerPrimary})
				require.Equal(t, 0.25, r.state.barDrag.scroll)
				r.route(platformInput{Kind: "motion", X: 195, Y: 10})
				require.Equal(t, r.snapScroll(0.25), h.y())
				return
			}
			h := newTable(nil)
			b := resultByID(h.r.output.Tree, idKey(h.resizer(0).identity)).Border
			x, y := b.X+b.W/2, b.Y+b.H/2
			h.r.route(platformInput{Kind: "press", X: x, Y: y, Button: pointerPrimary})
			h.build()
			start := h.columns[0].Width
			// A neighboring float where the two addition orders disagree.
			at := x + 5
			for i := 0; i < 32 && start+at-x == start+(at-x); i++ {
				at = math.Nextafter(at, math.Inf(1))
			}
			want := start + at - x
			require.NotEqual(t, start+(at-x), want)
			h.r.route(platformInput{Kind: "motion", X: at, Y: y})
			h.build()
			require.Equal(t, want, h.columns[0].Width)
		})
	}
}

func TestRebasedDragThreshold(t *testing.T) {
	for _, tc := range []struct {
		name          string
		row           bool
		oldZoom, zoom float64
	}{
		{"pressable zoom in", false, 1, 1.1},
		{"row zoom in", true, 1, 1.1},
		{"pressable zoom out", false, 1.1, 1},
		{"row zoom out", true, 1.1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newRowsPress()
			r := h.r
			view := h.view
			if !tc.row {
				view = func(f *Frame) { f.Root().Pressable(Inline("width:100px;height:100px")) }
				r.Redraw()
				settle(r, view)
			}
			rd := &Renderer{rt: r}
			r.route(platformInput{Kind: "press", X: 5, Y: 30, Button: pointerPrimary})
			settle(r, view)
			rd.RescalePointer(tc.oldZoom / tc.zoom)
			settle(r, view)
			motion := func(x float64) {
				r.route(platformInput{Kind: "motion", X: x * tc.oldZoom / tc.zoom, Y: 30 * tc.oldZoom / tc.zoom})
			}
			motion(9)
			require.False(t, r.state.dragged)
			require.False(t, r.state.listDragged)
			require.Equal(t, 1, r.state.clicks.clicks())
			motion(9.25)
			require.True(t, r.state.dragged)
			require.Equal(t, tc.row, r.state.listDragged)
		})
	}
}

func TestRendererRescaleElementAnchoredContextMenu(t *testing.T) {
	r := selectRuntime()
	tg := newMocktarget(t)
	tg.EXPECT().Resize(int32(440), int32(330)).Return().Twice()
	rd := &Renderer{rt: r, target: tg}
	open := true
	view := func(f *Frame) {
		style := "margin-left:40px;width:50px;height:20px"
		if f.width == 400 {
			style = "margin-left:120px;width:50px;height:20px"
		}
		area, _ := f.Root().Pressable(Key("trigger"), Inline(style))
		m, _ := area.ContextMenu(Open(&open), Inline("width:100px;height:50px"))
		m.Item("Copy")
	}
	check := func(x float64) {
		t.Helper()
		trigger := r.committed.children[0]
		b := resultByID(r.output.Tree, idKey(trigger.identity)).Border
		require.Equal(t, x, b.X)
		top := r.topLayer()
		require.NotNil(t, top)
		panel := top.children[0]
		require.False(t, panel.anchor.Point)
		p := resultByID(r.output.Tree, idKey(panel.identity)).Border
		require.InDelta(t, b.X, p.X, 1e-6)
		require.InDelta(t, b.Y+b.H, p.Y, 1e-6)
	}
	rd.Resize(440, 330, 1)
	settle(r, view)
	check(40)
	rd.RescalePointer(1 / 1.1)
	rd.Resize(400, 300, 1.1)
	settle(r, view)
	check(120)
}
