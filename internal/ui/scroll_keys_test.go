package ui

import (
	"fmt"
	"testing"

	"bnema.dev/nefergui/internal/css"
	"testing/synctest"
	"time"
)

// settleVirtual builds frames until the list stops moving.
func settleVirtual(t *testing.T, h *virtualHarness) {
	t.Helper()
	for range 400 {
		time.Sleep(16 * time.Millisecond)
		if !h.r.Build(h.view) {
			return
		}
	}
	t.Fatal("never settled")
}

func vlScroll(h *virtualHarness) float64 { return h.r.state.scroll[idKey(h.list().identity)].H }

func TestScrollKeysNilSelectionFallThrough(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newVirtual(1000, 20)
		h.r.route(key("tab"))
		h.r.Build(h.view)
		if !h.r.state.focus.same(h.list().identity) {
			t.Fatal("list not focused")
		}
		h.r.route(key("down"))
		h.r.Build(h.view)
		down := key("down")
		down.Key.Repeat = true
		h.r.route(down) // chains from the destination, not the position
		settleVirtual(t, h)
		if got := vlScroll(h); got != 2*ScrollLineStep {
			t.Fatalf("scroll %v, want %v", got, 2*ScrollLineStep)
		}
		h.r.route(key("end"))
		settleVirtual(t, h)
		if got := vlScroll(h); got != 1000*20-200 {
			t.Fatalf("end scroll %v", got)
		}
	})
}

func TestScrollKeysSelectionConsumes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newVirtual(1000, 20)
		h.sel = &IndexSelection{}
		h.build()
		h.r.route(key("tab"))
		h.r.route(key("down"))
		h.r.Build(h.view)
		settleVirtual(t, h)
		if lead, ok := h.sel.Lead(); !ok || lead != 0 || vlScroll(h) != 0 {
			t.Fatalf("lead %v %v scroll %v", lead, ok, vlScroll(h))
		}
	})
}

func TestScrollKeysHoverFallbackAndCtrl(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newScrollHarness()
		var got []KeyPress
		view := func(f *Frame) {
			h.view(f)
			got = append(got, f.Keys()...)
		}
		ctrl := key("down")
		ctrl.Ctrl, ctrl.Key.Ctrl = true, true
		h.r.route(ctrl)
		h.r.Build(view)
		if h.y() != 0 || len(got) != 1 || got[0].Name != "down" || !got[0].Ctrl {
			t.Fatalf("ctrl+down: scroll %v keys %+v", h.y(), got)
		}
		// Without hover there is no scroller: the key is unconsumed.
		got = got[:0]
		h.r.route(key("page_down"))
		h.r.Build(view)
		if h.y() != 0 || len(got) != 1 {
			t.Fatalf("no scroller: scroll %v keys %+v", h.y(), got)
		}
		got = got[:0]
		h.r.route(platformInput{Kind: "motion", X: 10, Y: 10})
		h.r.route(key("page_down"))
		h.r.Build(view)
		h.settle(t)
		if h.y() != 360 || len(got) != 0 {
			t.Fatalf("hover page_down: scroll %v keys %+v", h.y(), got)
		}
		shiftSpace := key("space")
		shiftSpace.Shift = true
		h.r.route(shiftSpace)
		h.settle(t)
		if h.y() != 0 {
			t.Fatalf("shift+space scroll %v", h.y())
		}
	})
}

func TestScrollKeysMenuConsumes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newScrollHarness()
		open := true
		var got []KeyPress
		view := func(f *Frame) {
			got = append(got, f.Keys()...)
			root := f.Root()
			root.Scroll(Key("s")).Box(Inline(h.content))
			m, _ := root.MenuButton("File", Open(&open))
			m.Item("New")
		}
		h.r.Build(view)
		h.r.Redraw()
		h.r.Build(view)
		if top := h.r.topLayer(); top == nil || top.layerKind != layerMenu {
			t.Fatal("menu not open")
		}
		h.r.route(platformInput{Kind: "motion", X: 10, Y: 10})
		h.r.route(key("down"))
		h.r.route(key("end"))
		j := key("j")
		j.Key.Text = "j"
		h.r.route(j)
		h.r.Build(view)
		time.Sleep(time.Second)
		h.r.Build(view)
		if h.y() != 0 {
			t.Fatalf("scrolled under an open menu: %v", h.y())
		}
		if len(got) != 0 {
			t.Fatalf("keys reached the app under a menu: %+v", got)
		}
	})
}

func TestScrollKeysReportsUnconsumed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newScrollHarness()
		var got []KeyPress
		view := func(f *Frame) {
			h.view(f)
			got = append(got, f.Keys()...)
		}
		h.r.route(platformInput{Kind: "motion", X: 10, Y: 10})
		j := key("j")
		j.Key.Text = "j"
		h.r.route(j)
		h.r.route(key("down"))
		h.r.Build(view)
		if len(got) != 1 || got[0].Name != "j" || got[0].Text != "j" {
			t.Fatalf("keys %+v", got)
		}
		h.settle(t)
		if len(got) != 1 || h.y() != ScrollLineStep {
			t.Fatalf("keys reported twice or no scroll: %+v %v", got, h.y())
		}
	})
}

func TestScrollKeysEmptyKeysNoAllocs(t *testing.T) {
	h := newScrollHarness()
	n := 0
	with := func(f *Frame) { h.view(f); n += len(f.Keys()) }
	for range 3 {
		h.r.Redraw()
		h.r.Build(h.view)
		h.r.Redraw()
		h.r.Build(with)
	}
	base := testing.AllocsPerRun(10, func() { h.r.Redraw(); h.r.Build(h.view) })
	keys := testing.AllocsPerRun(10, func() { h.r.Redraw(); h.r.Build(with) })
	if keys > base || n != 0 {
		t.Fatalf("Keys allocs %v > %v (n %d)", keys, base, n)
	}
}

func TestRowsScrollToTopRowCapped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newVirtual(1_000_000, 20) // 20M px: capped
		var top []int
		jump := 0
		h2 := *h
		view := func(f *Frame) {
			rows := f.Root().VirtualList(h.count, h.rh, nil, Key("vl"), Inline(h.listHeight))
			h2.first, h2.last = rows.First(), rows.Last()
			for i := rows.First(); i < rows.Last(); i++ {
				rows.Row(i).Text("row")
			}
			for range jump {
				rows.ScrollTo(rows.TopRow() + 250_000)
			}
			jump = 0
			top = append(top, rows.TopRow())
		}
		build := func() bool { return h.r.Build(view) }
		h.r.Redraw()
		build()
		jump = 2 // chains within one frame
		h.r.Redraw()
		build()
		if top[len(top)-1] != 500_000 {
			t.Fatalf("same-frame TopRow %d", top[len(top)-1])
		}
		time.Sleep(16 * time.Millisecond)
		jump = 1 // chains from the destination while moving
		if !build() {
			t.Fatal("no frame while moving")
		}
		for range 400 {
			time.Sleep(16 * time.Millisecond)
			if !build() {
				break
			}
		}
		if got := top[len(top)-1]; got != 750_000 {
			t.Fatalf("TopRow %d, want 750000", got)
		}
		if h2.first > 750_000 || h2.last <= 750_000+200/20 {
			t.Fatalf("rows [%d,%d)", h2.first, h2.last)
		}
	})
}

// keysView wraps view and collects the frame's Keys.
func keysView(view func(*Frame), got *[]KeyPress) func(*Frame) {
	return func(f *Frame) { *got = append(*got, f.Keys()...); view(f) }
}

func TestScrollRequestAtPositionDoesNotWake(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newVirtual(1000, 20)
		view := func(f *Frame) {
			rows := f.Root().VirtualList(h.count, h.rh, nil, Key("vl"), Inline(h.listHeight))
			for i := rows.First(); i < rows.Last(); i++ {
				rows.Row(i).Text("row")
			}
			rows.ScrollTo(h.count - 1) // past the end: clamps to the tail
		}
		h.r.Redraw()
		frames := 0
		for h.r.Build(view) {
			time.Sleep(16 * time.Millisecond)
			if frames++; frames > 100 {
				t.Fatal("ScrollTo at the tail keeps waking")
			}
		}
		if got := vlScroll(h); got != 1000*20-200 {
			t.Fatalf("offset %v", got)
		}
	})
}

func TestScrollKeyAtEdgeIsUnconsumed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRuntime()
		r.styles = css.Compile(css.UA(), css.Parse(`scroll.o{width:200px;height:200px} scroll.i{width:200px;height:100px;flex-shrink:0} box.c{height:400px;flex-shrink:0}`))
		var got []KeyPress
		var outer, inner string
		view := keysView(func(f *Frame) {
			o := f.Root().Scroll(Class("o"))
			outer = idKey(o.element.identity)
			in := o.Scroll(Class("i"))
			inner = idKey(in.element.identity)
			in.Box(Class("c"))
			o.Box(Class("c"))
		}, &got)
		r.Build(view)
		r.route(platformInput{Kind: "motion", X: 10, Y: 10})
		r.route(key("up"))
		r.Build(view)
		if len(got) != 1 || got[0].Name != "up" {
			t.Fatalf("up at the top: keys %+v", got)
		}
		// Inner at its end: End then Down moves the outer scroller.
		r.route(key("end"))
		r.Build(view)
		for r.Build(view) {
			time.Sleep(16 * time.Millisecond)
		}
		if r.state.scroll[inner].H != 300 || r.state.scroll[outer].H != 0 {
			t.Fatalf("end: inner %v outer %v", r.state.scroll[inner].H, r.state.scroll[outer].H)
		}
		r.route(key("down"))
		for r.Build(view) {
			time.Sleep(16 * time.Millisecond)
		}
		if r.state.scroll[outer].H != ScrollLineStep {
			t.Fatalf("outer %v after down at inner end", r.state.scroll[outer].H)
		}
	})
}

func TestScrollKeyPageCappedList(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newVirtual(10_000_000, 20)
		var top int
		view := func(f *Frame) {
			rows := f.Root().VirtualList(h.count, h.rh, nil, Key("vl"), Inline(h.listHeight))
			for i := rows.First(); i < rows.Last(); i++ {
				rows.Row(i).Text("row")
			}
			top = rows.TopRow()
		}
		h.r.Build(view)
		h.r.route(key("tab"))
		h.r.route(key("page_down"))
		for h.r.Build(view) {
			time.Sleep(16 * time.Millisecond)
		}
		h.r.Redraw()
		h.r.Build(view)
		if want := int(0.9 * 200 / 20); top < want-1 || top > want+1 {
			t.Fatalf("page_down top row %d, want about %d", top, want)
		}
	})
}

func TestScrollKeysSliderShortcut(t *testing.T) {
	r := newRuntime()
	v := 0.5
	var got []KeyPress
	view := keysView(func(f *Frame) { f.Root().Slider("Volume", &v, 0, 1, 0.1) }, &got)
	r.Build(view)
	r.route(key("tab"))
	r.Build(view)
	s := key("s")
	s.Ctrl, s.Key.Ctrl = true, true
	r.route(s)
	r.Build(view)
	if len(got) != 1 || got[0].Name != "s" || !got[0].Ctrl {
		t.Fatalf("keys %+v", got)
	}
}

func TestKeyPressModifiers(t *testing.T) {
	h := newScrollHarness()
	rd := &Renderer{rt: h.r}
	var got []KeyPress
	view := keysView(h.view, &got)
	h.r.route(platformInput{Kind: "motion", X: 10, Y: 10})
	if rd.Input(&Input{Kind: InputKey, Keysym: 0xffe9, Pressed: true}) { // Alt_L
		t.Fatal("a pure modifier key asked for a redraw")
	}
	rd.Input(&Input{Kind: InputKey, Keysym: 0xff54, Pressed: true, Modifiers: ModAlt})   // Alt+Down
	rd.Input(&Input{Kind: InputKey, Keysym: 0xffc2, Pressed: true, Modifiers: ModSuper}) // Super+F5
	h.r.Build(view)
	if len(got) != 2 || got[0].Name != "down" || !got[0].Alt || got[1].Name != "f5" || !got[1].Super || h.y() != 0 {
		t.Fatalf("keys %+v scroll %v", got, h.y())
	}
}

func TestKeysGatedByDialog(t *testing.T) {
	r := newRuntime()
	open := true
	var got []KeyPress
	view := keysView(func(f *Frame) {
		f.Root().Text("app")
		if d, ok := f.Dialog(&open); ok {
			d.Button("OK")
		}
	}, &got)
	r.Build(view)
	r.Redraw()
	r.Build(view)
	j := key("j")
	j.Key.Text = "j"
	r.route(j)
	r.Build(view)
	if len(got) != 0 {
		t.Fatalf("keys reached the app under a dialog: %+v", got)
	}
}

func TestScrollMotionEventTimeBehindStep(t *testing.T) {
	var m scrollMotion
	m.Step(ms(100), 1000)
	m.ScrollBy(100, ms(90)) // event stamped before the last step
	if !m.last.Equal(ms(100)) {
		t.Fatalf("clock rewound to %v", m.last)
	}
}

func TestScrollFrameSnapshotRace(t *testing.T) {
	h := newVirtual(10000, 20)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := range 200 {
			h.r.route(platformInput{Kind: "axis", X: 10, Y: 10, DY: float64(i % 7)})
		}
	}()
	for range 50 {
		h.build()
	}
	<-done
}

func TestScrollKeyFocusAtEdgeIgnoresHover(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRuntime()
		r.styles = css.Compile(css.UA(), css.Parse(`scroll{width:200px;height:100px;flex-shrink:0} box.c{height:400px;flex-shrink:0} button{height:20px}`))
		var got []KeyPress
		var other string
		view := keysView(func(f *Frame) {
			root := f.Root()
			a := root.Scroll()
			a.Button("In")
			a.Box(Class("c"))
			b := root.Scroll()
			other = idKey(b.element.identity)
			b.Box(Class("c"))
		}, &got)
		r.Build(view)
		r.route(key("tab")) // focus the button inside the first scroller, at its top
		r.route(platformInput{Kind: "motion", X: 10, Y: 150})
		r.route(platformInput{Kind: "axis", X: 10, Y: 150, DY: 100}) // the hovered scroller could move up
		r.Build(view)
		r.route(key("up"))
		r.Build(view)
		for r.Build(view) {
			time.Sleep(16 * time.Millisecond)
		}
		if len(got) != 1 || got[0].Name != "up" || r.state.scroll[other].H != 100 {
			t.Fatalf("keys %+v, hovered scroller %v", got, r.state.scroll[other].H)
		}
	})
}

func TestScrollKeyFittingWrapperKeepsPointerFallback(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRuntime()
		r.styles = css.Compile(css.UA(), css.Parse(`box.w{overflow:auto;height:40px;flex-shrink:0} button{height:20px} scroll{width:200px;height:100px;flex-shrink:0} box.c{height:400px;flex-shrink:0}`))
		var list string
		view := func(f *Frame) {
			root := f.Root()
			root.Box(Class("w")).Button("In")
			s := root.Scroll()
			list = idKey(s.element.identity)
			s.Box(Class("c"))
		}
		r.Build(view)
		r.route(key("tab"))
		r.route(platformInput{Kind: "motion", X: 10, Y: 80})
		r.route(key("down"))
		for r.Build(view) {
			time.Sleep(16 * time.Millisecond)
		}
		if r.state.scroll[list].H != ScrollLineStep {
			t.Fatalf("list offset %v, want %v", r.state.scroll[list].H, ScrollLineStep)
		}
	})
}

// noKeyHarness builds a view with any scroller layout and records Frame.Keys.
type noKeyHarness struct {
	r    *runtime
	keys []KeyPress
	body func(f *Frame)
}

func (h *noKeyHarness) view(f *Frame) {
	h.body(f)
	h.keys = append(h.keys, f.Keys()...)
}

func (h *noKeyHarness) settle(t *testing.T) {
	t.Helper()
	for range 400 {
		time.Sleep(16 * time.Millisecond)
		if !h.r.Build(h.view) {
			return
		}
	}
	t.Fatal("never settled")
}

// scrolled reports any scroller away from its origin.
func (h *noKeyHarness) scrolled() bool {
	for _, s := range h.r.state.scroll {
		if s.H != 0 || s.W != 0 {
			return true
		}
	}
	return false
}

func TestNoKeyScrollLeavesKeysToTheApp(t *testing.T) {
	columns := []TableColumn{{Title: "a"}}
	layouts := map[string]func(on bool) func(f *Frame){
		"virtual list": func(on bool) func(f *Frame) {
			return func(f *Frame) {
				f.Root().VirtualList(1000, 20, nil, Inline("height:200px"), NoKeyScroll(on))
			}
		},
		"table": func(on bool) func(f *Frame) {
			return func(f *Frame) {
				f.Root().Table(columns, nil, 1000, 20, nil, Inline("height:200px"), NoKeyScroll(on))
			}
		},
		"list in an outer scroll": func(on bool) func(f *Frame) {
			return func(f *Frame) {
				outer := f.Root().Scroll(Key("outer"), Inline("height:400px"))
				outer.VirtualList(1000, 20, nil, Inline("height:200px"), NoKeyScroll(on))
				outer.Box(Inline("height:4000px"))
			}
		},
	}
	names := []string{"down", "page_down", "end", "space", "home"}
	for layout, build := range layouts {
		for _, on := range []bool{true, false} {
			for _, via := range []string{"focus", "pointer"} {
				t.Run(fmt.Sprintf("%s/on=%v/%s", layout, on, via), func(t *testing.T) {
					synctest.Test(t, func(t *testing.T) {
						h := &noKeyHarness{r: newRuntime(), body: build(on)}
						h.r.width, h.r.height = 400, 600
						h.r.Build(h.view)
						h.r.Redraw()
						h.r.Build(h.view)
						if via == "focus" {
							h.r.route(key("tab"))
							h.r.Build(h.view)
							if h.r.lookup(idKey(h.r.state.focus)) == nil {
								t.Fatal("nothing focused")
							}
						} else {
							h.r.route(platformInput{Kind: "motion", X: 10, Y: 60}) // below a table header
						}
						h.keys = nil
						sent := names
						if !on {
							sent = names[:4] // home would undo the scroll
						}
						for _, n := range sent {
							h.r.route(key(n))
							h.r.Build(h.view)
						}
						h.settle(t)
						if !on {
							if !h.scrolled() || len(h.keys) == len(sent) {
								t.Fatalf("default: scrolled %v keys %+v", h.scrolled(), h.keys)
							}
							return
						}
						if h.scrolled() || len(h.keys) != len(names) {
							t.Fatalf("scrolled %v keys %+v", h.scrolled(), h.keys)
						}
						for i, k := range h.keys {
							if k.Name != names[i] {
								t.Fatalf("keys %+v", h.keys)
							}
						}
					})
				})
			}
		}
	}
}

func TestNoKeyScrollKeepsWheel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newVirtual(1000, 20)
		h.noKeys = true
		h.build()
		h.r.route(platformInput{Kind: "motion", X: 10, Y: 10})
		h.r.route(platformInput{Kind: "axis", X: 10, Y: 10, DY: 40})
		settleVirtual(t, h)
		if vlScroll(h) == 0 {
			t.Fatal("wheel did not scroll")
		}
	})
}

func TestRowsVisible(t *testing.T) {
	for _, tc := range []struct {
		name   string
		count  int
		rh     float64
		height string
		want   int
	}{
		{"exact", 1000, 20, "height:200px", 10},
		{"partial row", 1000, 30, "height:200px", 6},
		{"taller row", 1000, 300, "height:200px", 1},
		{"few rows", 3, 20, "height:200px", 3},
		{"empty", 0, 20, "height:200px", 0},
		{"zero height", 1000, 20, "height:0px", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newVirtual(tc.count, tc.rh)
			h.listHeight = tc.height
			h.build()
			h.build()
			if h.visible != tc.want {
				t.Errorf("visible %d, want %d", h.visible, tc.want)
			}
		})
	}
	t.Run("mid-row scroll", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			h := newVirtual(1000, 30)
			h.r.route(platformInput{Kind: "motion", X: 10, Y: 10})
			h.r.route(platformInput{Kind: "axis", X: 10, Y: 10, DY: 45})
			settleVirtual(t, h)
			if vlScroll(h) == 0 || h.visible != 6 {
				t.Fatalf("scrolled %v: visible %d", vlScroll(h), h.visible)
			}
		})
	})
	// First frame, before layout: the viewport is the window height.
	r := newRuntime()
	r.width, r.height = 400, 600
	got := 0
	r.Build(func(f *Frame) {
		got = f.Root().VirtualList(1000, 20, nil, Inline("height:200px")).Visible()
	})
	if got != 30 {
		t.Fatalf("first frame visible %d, want 30", got)
	}
}
