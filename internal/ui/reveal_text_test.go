package ui

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/layout"
	"bnema.dev/nefergui/internal/text"
	"github.com/stretchr/testify/require"
)

const (
	revealRow = 2   // a long line in two pieces
	farRow    = 500 // the longest line, built only near it
	rowPin    = 48  // row padding and the 40px gutter
)

var (
	revealLine = strings.Repeat("word ", 30)
	farLine    = strings.Repeat("word ", 60)
)

type revealHarness struct {
	r        *runtime
	key      string
	pinned   bool
	count    int
	ask      [][2]int // RevealText calls of the next build
	every    bool     // repeat ask each build
	scrollTo int      // row of a ScrollTo in the next build, or -1
}

func newReveal(t *testing.T, sheet string, pinned bool) *revealHarness {
	t.Helper()
	catalog, err := text.Load(text.DirectorySource("../../testdata/fonts"))
	require.NoError(t, err)
	h := &revealHarness{r: newRuntime(), key: "vl", pinned: pinned, count: 1000, scrollTo: -1}
	h.r.width, h.r.height = 400, 600
	h.r.setTextEngine(text.NewEngine(catalog))
	h.r.styles = css.Compile(css.UA(), css.Parse(sheet))
	h.build()
	h.build()
	return h
}

func (h *revealHarness) view(f *Frame) {
	rows := f.Root().VirtualList(h.count, 20, nil, Key(h.key))
	if h.scrollTo >= 0 {
		rows.ScrollTo(h.scrollTo)
		h.scrollTo = -1
	}
	for _, q := range h.ask {
		rows.RevealText(q[0], q[1])
	}
	if !h.every {
		h.ask = h.ask[:0]
	}
	for i := rows.First(); i < rows.Last(); i++ {
		row := rows.Row(i)
		row.Row(Pinned(h.pinned)).Text("12")
		switch i {
		case revealRow:
			row.Spans(revealLine[:50], nil, TextOffset(0))
			row.Spans(revealLine[50:], nil, TextOffset(50))
		case farRow:
			row.Spans(farLine, nil, TextOffset(0))
		case 3:
			row.Text("unmarked " + revealLine)
		case 4:
			row.Spans("", nil, TextOffset(0))
		case 5:
			row.Spans("x", nil, TextOffset(0))
		default:
			row.Spans("short", nil, TextOffset(0))
		}
	}
}

func (h *revealHarness) build() { h.r.Redraw(); h.r.Build(h.view) }

func (h *revealHarness) reveal(row, offset int) {
	h.ask = append(h.ask[:0], [2]int{row, offset})
	h.build()
}

func (h *revealHarness) id() string           { return idKey(h.r.committed.children[0].identity) }
func (h *revealHarness) offset() layout.Size  { return h.r.state.scroll[h.id()] }
func (h *revealHarness) list() *layout.Result { return h.r.output.Tree.Children[0] }

func (h *revealHarness) settle() {
	for range 200 {
		time.Sleep(16 * time.Millisecond)
		h.build()
	}
}

// char returns the screen extent of the character at offset of row i in the
// presented layout.
func (h *revealHarness) char(t *testing.T, i, offset int) (left, right float64) {
	t.Helper()
	content := h.r.committed.children[0].children[0]
	next := 0
	for _, row := range content.children {
		if row.typ != "vlrow" || row.index != i {
			continue
		}
		res := childResult(h.list().Children[0], row, &next)
		require.NotNil(t, res)
		var p textPiece
		first := 0
		for k, child := range row.children[1:] {
			first = k + 1
			p.find(child, res.Children[first], offset)
		}
		return layout.CharSpan(p.n, p.e.text, css.KeywordStart, p.offset)
	}
	t.Fatalf("row %d not built", i)
	return 0, 0
}

func (h *revealHarness) visible(t *testing.T, row, offset int) {
	t.Helper()
	left, right := h.char(t, row, offset)
	edge := 0.0
	if h.pinned {
		edge = rowPin
	}
	require.GreaterOrEqual(t, left, edge-0.5, "left of offset %d", offset)
	require.LessOrEqual(t, right, 200.5, "right of offset %d", offset)
}

func TestRevealTextVisible(t *testing.T) {
	for _, tc := range []struct {
		name         string
		pinned       bool
		from, offset int
		right        bool // scrolls right, leaving the margin there
	}{
		{"right", true, 0, 40, true},
		{"right without pinned box", false, 0, 40, true},
		{"second piece", true, 0, 90, true},
		{"left", true, 140, 60, false},
		{"left without pinned box", false, 140, 60, false},
		{"end", true, 0, len(revealLine), true},
		{"past the end", true, 0, 10000, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newReveal(t, pinnedSheet, tc.pinned)
			h.reveal(revealRow, tc.from)
			before := h.offset().W
			h.reveal(revealRow, tc.offset)
			offset := min(tc.offset, len(revealLine))
			h.visible(t, revealRow, offset)
			require.Zero(t, h.offset().H)
			left, right := h.char(t, revealRow, offset)
			// (200 - 48) / 4, or 200 / 4: less than 4em.
			margin, edge := 50.0, 0.0
			if tc.pinned {
				margin, edge = 38, rowPin
			}
			switch {
			case !tc.right:
				require.Less(t, h.offset().W, before)
				require.InDelta(t, edge+margin, left, 1)
			default:
				require.Greater(t, h.offset().W, before)
				require.InDelta(t, 200-margin, right, 1)
			}
		})
	}
}

func TestRevealTextNoScroll(t *testing.T) {
	for _, tc := range []struct {
		name, sheet string
		from        float64
		row, offset int
		want        float64
	}{
		{"already visible at zero", "", 0, revealRow, 3, 0},
		{"already visible scrolled", "", 100, revealRow, 20, 100},
		{"start goes back to zero", "", 300, revealRow, 0, 0},
		{"fits at zero with margin", "", 300, revealRow, 5, 0},
		{"row out of range", "", 100, 1000, 0, 100},
		{"negative row", "", 100, -1, 0, 100},
		{"row without marked text", "", 100, 3, 0, 100},
		{"no overflow-x", ` virtuallist{overflow-x:hidden}`, 0, revealRow, 90, 0},
		{"pinned box wider than viewport", ` vlrow>row{width:300px}`, 100, revealRow, 0, 100},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newReveal(t, pinnedSheet+tc.sheet, true)
			if tc.from > 0 {
				h.r.setScroll(h.id(), layout.Size{W: tc.from})
				h.build()
				h.build()
			}
			h.reveal(tc.row, tc.offset)
			require.Equal(t, tc.want, h.offset().W)
			require.Empty(t, h.r.textReveals)
			h.build() // the follow-up of the input-less redraw
			require.False(t, h.r.Build(h.view), "no redraw loop")
		})
	}
}

func TestRevealTextShortRows(t *testing.T) {
	for _, tc := range []struct {
		name string
		row  int
	}{{"empty row", 4}, {"one character row", 5}} {
		t.Run(tc.name, func(t *testing.T) {
			h := newReveal(t, pinnedSheet, true)
			h.reveal(revealRow, 90)
			require.Positive(t, h.offset().W)
			h.reveal(tc.row, 0)
			require.Zero(t, h.offset().W)
		})
	}
}

func TestRevealTextOneFrame(t *testing.T) {
	h := newReveal(t, pinnedSheet, true)
	h.r.setScroll(h.id(), layout.Size{H: (farRow - 1) * 20})
	// The first build of the far row also reveals its end, wider than any
	// line seen before.
	before := h.r.committed.children[0].widest
	h.reveal(farRow, len(farLine))
	require.Greater(t, h.r.committed.children[0].widest, before)
	h.visible(t, farRow, len(farLine))
	require.Equal(t, h.list().ContentSize.W-200, h.offset().W)
	require.Equal(t, h.offset().W, h.list().ScrollX)
}

func TestRevealTextPending(t *testing.T) {
	axis := func(in platformInput) func(*revealHarness) {
		return func(h *revealHarness) {
			in.Kind, in.X, in.Y = "axis", 10, 10
			h.r.route(in)
		}
	}
	for _, tc := range []struct {
		name  string
		then  func(*revealHarness)
		kept  bool
		moved int // offset the applied request reveals
	}{
		{"kept until built", func(*revealHarness) {}, true, 200},
		{"replaced", func(h *revealHarness) { h.reveal(farRow, 100) }, true, 100},
		{"vertical input", axis(platformInput{Source: AxisSourceFinger, DY: 5}), true, 200},
		{"touchpad", axis(platformInput{Source: AxisSourceFinger, DX: 5}), false, 0},
		{"tilt wheel", axis(platformInput{Source: AxisSourceWheelTilt, Value120X: 120}), false, 0},
		{"right key", func(h *revealHarness) {
			h.r.route(platformInput{Kind: "key", Key: keyEvent{Name: "tab", Pressed: true}})
			h.build()
			h.r.route(platformInput{Kind: "key", Key: keyEvent{Name: "right", Pressed: true}})
		}, false, 0},
		{"horizontal bar", func(h *revealHarness) {
			h.r.route(platformInput{Kind: "enter", X: 100, Y: 95})
			h.r.route(platformInput{Kind: "press", X: 100, Y: 95, Button: pointerPrimary})
			h.r.route(platformInput{Kind: "release", X: 100, Y: 95, Button: pointerPrimary})
		}, false, 0},
		{"horizontal bar drag", func(h *revealHarness) {
			g, ok := h.r.barGeom(h.r.committed.children[0], h.list(), false)
			require.True(t, ok)
			x, y := g.thumb.X+g.thumb.W/2, g.thumb.Y+g.thumb.H/2
			h.r.route(platformInput{Kind: "enter", X: x, Y: y})
			h.r.route(platformInput{Kind: "press", X: x, Y: y, Button: pointerPrimary})
			h.reveal(farRow, 200) // asked during the drag
			h.r.route(platformInput{Kind: "motion", X: x + 20, Y: y})
			h.r.route(platformInput{Kind: "release", X: x + 20, Y: y, Button: pointerPrimary})
		}, false, 0},
		{"new identity", func(h *revealHarness) { h.key = "other"; h.build() }, false, 0},
		{"row removed", func(h *revealHarness) { h.count = 100; h.build(); h.count = 1000 }, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newReveal(t, pinnedSheet, true)
				// Give the horizontal bar a range before the request.
				h.reveal(revealRow, 30)
				h.reveal(farRow, 200)
				require.Len(t, h.r.textReveals, 1)
				tc.then(h)
				h.settle()
				require.Equal(t, tc.kept, len(h.r.textReveals) == 1)
				h.scrollTo = farRow
				h.build()
				h.settle()
				require.Empty(t, h.r.textReveals)
				if tc.kept {
					h.visible(t, farRow, tc.moved)
					// Applied once: the user can scroll away.
					axis(platformInput{Source: AxisSourceFinger, DX: -1e6})(h)
					h.settle()
					require.Zero(t, h.offset().W)
				}
			})
		})
	}
}

func TestRevealTextKeepsVerticalMotion(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newReveal(t, pinnedSheet, true)
		// Finger inertia on Y.
		for range 4 {
			time.Sleep(8 * time.Millisecond)
			h.r.route(platformInput{Kind: "axis", X: 10, Y: 10, Source: AxisSourceFinger, DY: 4})
		}
		h.r.route(platformInput{Kind: "axis", X: 10, Y: 10, Source: AxisSourceFinger, StopY: true})
		h.build()
		a := h.r.state.motion[h.id()]
		require.True(t, a.y.Active())
		target, y := a.y.Target(), h.offset().H
		h.reveal(revealRow, 40)
		require.Positive(t, h.offset().W)
		require.True(t, a.y.Active())
		require.Equal(t, target, a.y.Target())
		require.Equal(t, y, h.offset().H)
	})
}

func TestRevealTextStopsHorizontalMotion(t *testing.T) {
	tilt := func(h *revealHarness) {
		h.r.route(platformInput{Kind: "axis", X: 10, Y: 10, Source: AxisSourceWheelTilt, Value120X: 120, Value120Y: 120})
	}
	fling := func(h *revealHarness) {
		for range 4 {
			time.Sleep(8 * time.Millisecond)
			h.r.route(platformInput{Kind: "axis", X: 10, Y: 10, Source: AxisSourceFinger, DX: 4})
		}
		h.r.route(platformInput{Kind: "axis", X: 10, Y: 10, Source: AxisSourceFinger, StopX: true})
	}
	for _, tc := range []struct {
		name, sheet string
		move        func(*revealHarness)
		offset      int // revealed while the list moves
		vertical    bool
	}{
		{"visible during a tilt", "", tilt, 40, true},
		{"visible during a fling", "", fling, 40, false},
		// A character wider than the room left of the edge keeps its offset.
		{"unchanged offset during a tilt", ` vlrow>row{width:188px}`, tilt, 40, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newReveal(t, pinnedSheet+tc.sheet, true)
				h.reveal(revealRow, 40)
				require.Positive(t, h.offset().W)
				tc.move(h)
				h.reveal(revealRow, tc.offset)
				at := h.offset().W
				h.settle()
				require.Equal(t, at, h.offset().W)
				if tc.vertical {
					require.Positive(t, h.offset().H, "the vertical motion goes on")
				}
			})
		})
	}
}

func TestPinnedStillFrameAllocs(t *testing.T) {
	var allocs [2]float64
	for i, pinned := range []bool{false, true} {
		h := newReveal(t, pinnedSheet, pinned)
		h.reveal(revealRow, 90)
		require.Positive(t, h.offset().W)
		for range 4 {
			h.build()
		}
		allocs[i] = testing.AllocsPerRun(20, h.build)
		// A repeated reveal of a visible position adds nothing either.
		h.ask, h.every = append(h.ask, [2]int{revealRow, 90}), true
		h.build()
		require.LessOrEqual(t, testing.AllocsPerRun(20, h.build), allocs[i])
	}
	if !raceEnabled {
		require.LessOrEqual(t, allocs[1], allocs[0])
	}
}
