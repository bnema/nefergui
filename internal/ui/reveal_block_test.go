package ui

import (
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// composerList is a 200px list of 1000 rows of 20px with one block: a comment
// of the given height above a composer.
type composerList struct {
	r                  *runtime
	count, after       int
	estimate, comment  float64
	field              float64
	value, block, key  string
	to                 int // ScrollTo request, or -1
	by                 float64
	listKey            string
	reveal, focusField bool
	sel                *IndexSelection
	drag               bool // DragScroll past the bottom edge
}

func newComposerList(t testing.TB, after int, estimate float64) *composerList {
	h := &composerList{r: textHitRuntime(t.(*testing.T)), count: 1000, after: after, estimate: estimate, comment: 570, field: 30, block: "thread", key: "composer", to: -1, listKey: "vl"}
	h.settle()
	return h
}

func (h *composerList) view(f *Frame) {
	rows := f.Root().VirtualList(h.count, 20, h.sel, Key(h.listKey), Inline("height:200px"),
		Blocks([]Block{{After: h.after, Key: "thread", Estimate: h.estimate}}))
	if h.to >= 0 {
		rows.ScrollTo(h.to)
		h.to = -1
	}
	if h.reveal {
		rows.RevealBlock(h.block, h.key)
		h.reveal = false
	}
	if h.by != 0 {
		rows.ScrollBy(h.by)
		h.by = 0
	}
	if h.drag {
		rows.DragScroll(400)
	}
	add := func(i int) {
		for _, b := range rows.BlocksAfter(i) {
			node, _ := rows.Block(b.Key)
			node.Box(Key("comment"), Inline(fmt.Sprintf("height:%gpx", h.comment)))
			node.Textarea("reply", &h.value, Key("composer"), Inline(fmt.Sprintf("min-height:%gpx", h.field)), RequestFocus(h.focusField))
			h.focusField = false
		}
	}
	add(rows.First() - 1)
	for i := rows.First(); i < rows.Last(); i++ {
		rows.Row(i)
		add(i)
	}
}

func (h *composerList) build() { h.r.Redraw(); h.r.Build(h.view) }

func (h *composerList) settle() {
	for range 4 {
		h.build()
	}
}

// run builds as the app does, until no frame is asked for.
func (h *composerList) run(t *testing.T) {
	t.Helper()
	h.r.Redraw()
	for range 30 {
		if !h.r.Build(h.view) {
			require.Empty(t, h.r.blockReveals, "nothing pending")
			return
		}
	}
	t.Fatal("never idle")
}

func (h *composerList) list() *element { return h.r.committed.children[0] }

func (h *composerList) offset() float64 {
	return h.list().vm.offset(h.r.state.scroll[idKey(h.list().identity)].H)
}

func (h *composerList) scrollTo(i int) {
	h.to = i
	h.build()
	h.finish()
}

// finish ends the animations and settles.
func (h *composerList) finish() {
	for id, a := range h.r.state.motion {
		if a.active() {
			cur := h.r.state.scroll[id]
			cur.H = h.r.snapScroll(a.y.Target())
			h.r.setScroll(id, cur)
		}
	}
	h.settle()
}

// field is the composer's top from the viewport's, with its shown and whole
// height.
func (h *composerList) fieldAt(t *testing.T) (y, shown, height float64) {
	t.Helper()
	shown, height = (&Renderer{rt: h.r}).VisibleHeight("composer")
	require.Positive(t, height, "composer is laid out")
	e := h.r.keyedLayoutElement(h.r.committed, "composer")
	n := resultByID(h.r.output.Tree, idKey(e.identity))
	return n.Border.Y - resultByID(h.r.output.Tree, idKey(h.list().identity)).Content.Y, shown, height
}

func TestRevealBlock(t *testing.T) {
	for _, tc := range []struct {
		name            string
		after, from     int
		estimate, field float64
		bottom          bool // the field ends at the bottom edge, else at the top
	}{
		{"bottom of a tall block in view", 100, 100, 600, 30, true},
		{"block just above the view", 100, 101, 600, 30, false},
		{"block below the view", 500, 100, 600, 30, true},
		{"block above the view", 100, 800, 600, 30, false},
		{"block far below, estimate too small", 500, 0, 10, 30, true},
		{"block far below, estimate too large", 500, 0, 5000, 30, true},
		{"block far above, estimate too small", 100, 900, 10, 30, false},
		{"block far above, estimate too large", 100, 900, 5000, 30, false},
		{"before the first row", -1, 500, 10, 30, false},
		{"after the last row", 999, 0, 10, 30, true},
		{"after the first row", 0, 500, 600, 30, false},
		{"field taller than the viewport, below", 500, 0, 10, 300, false},
		{"field taller than the viewport, above", 100, 900, 10, 300, false},
	} {
		for _, scale := range []float64{1, 1.25, 1.5, 2} {
			t.Run(fmt.Sprintf("%s scale %g", tc.name, scale), func(t *testing.T) {
				h := newComposerList(t, tc.after, tc.estimate)
				h.r.scale, h.field, h.comment = scale, tc.field, 570.3
				h.settle()
				h.scrollTo(tc.from)
				h.reveal = true
				h.run(t)
				y, shown, height := h.fieldAt(t)
				px := 1/scale + 0.01
				assert.InDelta(t, min(height, 200), shown, px, "shown")
				if height <= 200 {
					assert.Equal(t, height, shown, "nothing hidden")
				}
				if tc.bottom {
					assert.InDelta(t, 200-height, y, px)
				} else {
					assert.InDelta(t, 0, y, px)
				}
			})
		}
	}
}

func TestRevealBlockAlreadyVisible(t *testing.T) {
	h := newComposerList(t, 100, 600)
	h.scrollTo(100)
	h.reveal = true
	h.run(t)
	for _, by := range []float64{-7, -100} {
		h.by = by
		h.build()
		h.finish()
		before := h.offset()
		h.reveal = true
		h.run(t)
		if by == -7 {
			assert.NotEqual(t, before, h.offset(), "partly shown")
		}
		before = h.offset()
		h.reveal = true
		h.run(t)
		assert.Equal(t, before, h.offset())
	}
}

// The focused field is kept out of the built range: revealing it goes back.
func TestRevealBlockFocusedFieldGrows(t *testing.T) {
	h := newComposerList(t, 100, 600)
	h.scrollTo(101)
	h.focusField = true
	h.settle()
	h.scrollTo(500)
	_, shown, _ := h.fieldAt(t)
	require.Zero(t, shown)

	h.reveal = true
	h.value = "one\ntwo\nthree\nfour" // taller in the same frame
	h.run(t)
	_, shown, height := h.fieldAt(t)
	assert.Greater(t, height, 60.0)
	assert.InDelta(t, height, shown, 1)

	// Typing keeps growing it; an app reveals again on each change.
	for range 5 {
		h.value += "\nmore"
		h.reveal = true
		h.run(t)
		_, shown, height = h.fieldAt(t)
		assert.InDelta(t, height, shown, 1)
	}
}

func TestRevealBlockDropped(t *testing.T) {
	for _, tc := range []struct {
		name string
		user func(h *composerList)
	}{
		{"wheel", func(h *composerList) {
			h.r.route(platformInput{Kind: "axis", X: 10, Y: 10, DY: -15, Value120Y: -120, Source: AxisSourceWheel})
		}},
		{"touchpad", func(h *composerList) {
			h.r.route(platformInput{Kind: "axis", X: 10, Y: 10, DY: -40, Source: AxisSourceContinuous})
		}},
		{"key", func(h *composerList) {
			h.r.route(platformInput{Kind: "motion", X: 10, Y: 10})
			h.r.route(key("Page_Up"))
		}},
		{"scrollbar", func(h *composerList) {
			h.r.route(platformInput{Kind: "motion", X: 396, Y: 20})
			h.r.route(platformInput{Kind: "press", X: 396, Y: 20, Button: pointerPrimary})
			h.r.route(platformInput{Kind: "release", X: 396, Y: 20, Button: pointerPrimary})
		}},
		{"ScrollTo", func(h *composerList) { h.to = 3 }},
		{"ScrollBy", func(h *composerList) { h.by = -500 }},
		{"new list key", func(h *composerList) { h.listKey = "other" }},
		{"newer call for a missing block", func(h *composerList) { h.block, h.reveal = "none", true }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newComposerList(t, 500, 10)
				h.reveal = true
				h.build() // near the block, which is not measured yet
				require.Len(t, h.r.blockReveals, 1)
				tc.user(h)
				h.build()
				assert.Empty(t, h.r.blockReveals)
			})
		})
	}
}

func TestRevealBlockMissing(t *testing.T) {
	for _, tc := range []struct {
		name, block, key string
		from             int
		moves            bool
	}{
		{"block", "none", "composer", 0, false},
		{"empty key", "thread", "", 0, false},
		{"key in a built block", "thread", "none", 101, false},
		{"key in a block not built", "thread", "none", 0, true},
		{"the block's own key", "thread", "thread", 101, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newComposerList(t, 100, 600)
			h.scrollTo(tc.from)
			before := h.offset()
			h.block, h.key, h.reveal = tc.block, tc.key, true
			h.run(t)
			assert.Equal(t, tc.moves, before != h.offset())
		})
	}
}

func TestVisibleHeight(t *testing.T) {
	h := newComposerList(t, 100, 600)
	r := &Renderer{rt: h.r}
	check := func(key string, shown, height float64) {
		t.Helper()
		s, got := r.VisibleHeight(key)
		assert.InDelta(t, shown, s, 0.01, "%s shown", key)
		assert.InDelta(t, height, got, 0.01, "%s height", key)
	}
	check("composer", 0, 0) // not built
	check("", 0, 0)
	h.scrollTo(100)
	h.by = 30
	h.build()
	h.finish()
	check("comment", 200, 570) // clipped by the list
	check("composer", 0, 30)   // off screen
	check("vl", 200, 200)      // the list itself
	h.reveal = true
	h.run(t)
	check("composer", 30, 30)
	h.by = -10
	h.build()
	h.finish()
	check("composer", 20, 30)
	h.r.height = 150 // the window clips the list too
	h.settle()
	check("vl", 150, 200)
	check("composer", 0, 30)
	// Callable during a build.
	h.r.Redraw()
	h.r.Build(func(f *Frame) {
		h.view(f)
		check("vl", 150, 200)
	})
	check("missing", 0, 0)
	r.closed = true
	check("vl", 0, 0)
}

func TestAllocVisibleHeight(t *testing.T) {
	h := newComposerList(t, 100, 600)
	h.scrollTo(101)
	r := &Renderer{rt: h.r}
	r.VisibleHeight("composer") // indexes the layout
	assert.Zero(t, testing.AllocsPerRun(20, func() {
		r.VisibleHeight("composer")
		r.VisibleHeight("missing")
	}))
}

// A capped list scrolls several virtual pixels per layout pixel: the field
// still ends in view, to that precision.
func TestRevealBlockCapped(t *testing.T) {
	for _, from := range []int{0, 900_000} {
		h := newComposerList(t, 500_000, 10)
		h.count = 1_000_000
		h.settle()
		h.scrollTo(from)
		h.reveal = true
		h.run(t)
		_, shown, height := h.fieldAt(t)
		assert.InDelta(t, height, shown, 2.5, "from %d", from)
	}
}

// A field that keeps moving does not keep the request pending.
func TestRevealBlockRetriesAreBounded(t *testing.T) {
	h := newComposerList(t, 100, 600)
	h.scrollTo(100)
	h.reveal = true
	view := func(f *Frame) {
		// Out of reach each time it is looked at.
		h.comment += 300
		h.view(f)
	}
	h.r.Redraw()
	builds := 0
	for range 30 {
		if !h.r.Build(view) {
			break
		}
		builds++
	}
	assert.Equal(t, 9, builds, "8 tries, then one build showing the last move")
	assert.Empty(t, h.r.blockReveals)
}

// Each of these drops a request still waiting for its block to be measured.
func TestRevealBlockDroppedByDrivers(t *testing.T) {
	for _, tc := range []struct {
		name string
		run  func(t *testing.T, h *composerList)
	}{
		{"scrollbar drag", func(t *testing.T, h *composerList) {
			h.r.route(platformInput{Kind: "motion", X: 396, Y: 2})
			h.r.route(platformInput{Kind: "press", X: 396, Y: 2, Button: pointerPrimary})
			h.build()
			h.reveal = true
			h.build()
			require.Len(t, h.r.blockReveals, 1)
			h.r.route(platformInput{Kind: "motion", X: 396, Y: 80})
		}},
		{"DragScroll", func(t *testing.T, h *composerList) {
			h.drag = true
			h.build() // starts the clock
			time.Sleep(16 * time.Millisecond)
			h.reveal = true
		}},
		{"selection key", func(t *testing.T, h *composerList) {
			h.sel = &IndexSelection{}
			h.sel.Set(3)
			h.build()
			h.r.mu.Lock()
			h.r.setFocus(h.list(), true)
			h.r.mu.Unlock()
			h.reveal = true
			h.build()
			require.Len(t, h.r.blockReveals, 1)
			h.r.route(key("down"))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newComposerList(t, 500, 10)
				tc.run(t, h)
				h.build()
				assert.Empty(t, h.r.blockReveals)
			})
		})
	}
}

// RevealBlock is newer than a ScrollTo asked earlier in the same frame, also
// when it has nothing to move.
func TestRevealBlockReplacesScrollToOfTheFrame(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newComposerList(t, 100, 600)
		h.scrollTo(100)
		before := h.offset()
		h.to, h.key, h.reveal = 3, "none", true
		h.build()
		h.finish()
		assert.Equal(t, before, h.offset())
	})
}

// A scroll in progress would carry an element that already shows away.
func TestRevealBlockStopsMotion(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newComposerList(t, 100, 600)
		h.scrollTo(100)
		h.reveal = true
		h.run(t)
		h.by = -500
		h.build()
		before := h.offset()
		h.reveal = true
		h.build()
		for range 20 {
			time.Sleep(16 * time.Millisecond)
			h.r.Build(h.view)
		}
		assert.Equal(t, before, h.offset())
	})
}

// A field growing in the frame of the reveal ends at the bottom edge, wholly in
// view, and stays there. With a row showing below the block the anchor keeps it
// there; without one the reveal moves. Either way they do not fight.
func TestRevealBlockGrowingInView(t *testing.T) {
	for _, comment := range []float64{570, 570.3} {
		for _, scale := range []float64{1, 1.25, 2} {
			h := newComposerList(t, 100, 600)
			h.r.scale, h.comment = scale, comment
			h.settle()
			h.scrollTo(100)
			h.reveal = true
			h.run(t)
			for i := range 8 {
				h.value += "line\n"
				h.reveal = true
				h.run(t)
				y, shown, height := h.fieldAt(t)
				assert.InDelta(t, height, shown, 0.01, "comment %g scale %g step %d", comment, scale, i)
				// The gap under the field is the rounding to device pixels.
				gap := 200 - height - y
				assert.GreaterOrEqual(t, gap, -0.01, "comment %g scale %g step %d", comment, scale, i)
				assert.LessOrEqual(t, gap, 1.5/scale, "comment %g scale %g step %d", comment, scale, i)
				at := h.offset()
				h.settle()
				assert.Equal(t, at, h.offset(), "comment %g scale %g step %d", comment, scale, i)
			}
		}
	}
}
