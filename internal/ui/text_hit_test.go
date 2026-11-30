package ui

import (
	"testing"
	"testing/synctest"
	"time"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/layout"
	"bnema.dev/nefergui/internal/text"
)

// textHitRuntime has real fonts, so texts are shaped like in an app.
func textHitRuntime(t *testing.T) *runtime {
	t.Helper()
	catalog, err := text.Load(text.DirectorySource("../../testdata/fonts"))
	if err != nil {
		t.Fatal(err)
	}
	r := newRuntime()
	r.width, r.height = 400, 300
	r.setTextEngine(text.NewEngine(catalog))
	r.styles = css.Compile(css.UA(), css.Parse(`text {font-size:16px} row {gap:10px}`))
	return r
}

// The line "helloabcdxyz" split at 5 and 9, after an unmarked gutter.
var textHitPieces = []struct {
	s    string
	base int
}{{"hello", 0}, {"abcd", 5}, {"xyz", 9}}

// glyphPoint is a point inside glyph k of laid-out text n, in surface space.
func glyphPoint(n *layout.Result, k int, frac float64) (x, y float64) {
	line := &n.Lines[0]
	g := line.Runs[0].Glyphs[k]
	return layout.LineOrigin(n, css.KeywordStart, line) + g.X + frac*g.Advance, n.Content.Y + line.Height/2
}

func TestNodeTextAt(t *testing.T) {
	r := textHitRuntime(t)
	type query struct{ x, y float64 }
	var queries []query
	var hits []TextHit
	var oks []bool
	split := true
	view := func(f *Frame) {
		row := f.Root().Row(Key("line"))
		hits, oks = hits[:0], oks[:0]
		for _, q := range queries {
			h, ok := row.TextAt(q.x, q.y)
			hits, oks = append(hits, h), append(oks, ok)
		}
		row.Text("12", Inline("width:30px"))
		if split {
			for _, p := range textHitPieces {
				row.Text(p.s, TextOffset(p.base))
			}
		} else {
			row.Text("helloabcdxyz", TextOffset(0))
		}
	}
	r.Build(view)
	r.Redraw()
	r.Build(view)
	line := r.output.Tree.Children[0]
	gutter, p1, p2 := line.Children[0], line.Children[2], line.Children[3]
	x0, y := glyphPoint(p1, 0, 0.2)
	x1, _ := glyphPoint(p1, 2, 0.8)
	gap := (p1.Content.X + p1.Content.W + p2.Content.X) / 2
	queries = []query{
		{x0, y},                               // first glyph of "abcd", left half
		{x1, y},                               // third glyph, right half
		{gap - 1, y},                          // gap after "abcd": its end
		{gutter.Content.X + 5, y},             // gutter: start of the line
		{p2.Content.X + p2.Content.W + 50, y}, // past the end
		{x0, -100},                            // above clamps to the line
		{x0, 1000},                            // below clamps to the line
	}
	want := []TextHit{
		{Row: -1, Cell: 5, Caret: 5, Inside: true},
		{Row: -1, Cell: 7, Caret: 8, Inside: true},
		{Row: -1, Cell: 9, Caret: 9},
		{Row: -1, Cell: 0, Caret: 0},
		{Row: -1, Cell: 12, Caret: 12},
		{Row: -1, Cell: 5, Caret: 5, Inside: true},
		{Row: -1, Cell: 5, Caret: 5, Inside: true},
	}
	r.Redraw()
	r.Build(view)
	for i := range want {
		if !oks[i] || hits[i] != want[i] {
			t.Errorf("query %d %+v: got %+v %v, want %+v", i, queries[i], hits[i], oks[i], want[i])
		}
	}
	// The current frame joins the pieces: TextAt still resolves against
	// the previous frame's split.
	split = false
	r.Redraw()
	r.Build(view)
	if !oks[0] || hits[0] != want[0] {
		t.Fatalf("after re-split: %+v %v", hits[0], oks[0])
	}
	// The next frame sees the joined text, at the same offsets.
	x, y := glyphPoint(r.output.Tree.Children[0].Children[1], 5, 0.2)
	queries = []query{{x, y}}
	r.Redraw()
	r.Build(view)
	if !oks[0] || hits[0] != (TextHit{Row: -1, Cell: 5, Caret: 5, Inside: true}) {
		t.Fatalf("joined: %+v %v", hits[0], oks[0])
	}
}

func TestNodeTextAtWithoutMarks(t *testing.T) {
	r := textHitRuntime(t)
	var ok, okNew bool
	view := func(f *Frame) {
		row := f.Root().Row(Key("line"))
		_, ok = row.TextAt(10, 10)
		row.Text("plain")
	}
	r.Build(view)
	r.Redraw()
	r.Build(view)
	if ok {
		t.Fatal("hit without marked text")
	}
	r.Build(func(f *Frame) {
		_, okNew = f.Root().Row(Key("fresh")).TextAt(10, 10)
	})
	if okNew {
		t.Fatal("hit on a new node")
	}
}

// rowsTextHarness is a VirtualList of 20 px rows: a gutter, then the
// row's text marked at base 0, except every fifth row, which has no mark.
type rowsTextHarness struct {
	r        *runtime
	x, y     float64
	hit      TextHit
	ok       bool
	scrollTo int  // row to scroll to on the next frame; 0 for none
	noQuery  bool // skip TextAt this frame
}

func (h *rowsTextHarness) view(f *Frame) {
	rows := f.Root().VirtualList(100, 20, nil, Key("vl"), Inline("height:100px"))
	if !h.noQuery {
		h.hit, h.ok = rows.TextAt(h.x, h.y)
	}
	if h.scrollTo > 0 {
		rows.ScrollTo(h.scrollTo)
		h.scrollTo = 0
	}
	for i := rows.First(); i < rows.Last(); i++ {
		row := rows.Row(i).Row(Inline("height:20px"))
		row.Text("00", Inline("width:30px"))
		if i%5 == 4 {
			row.Text("unmarked")
		} else {
			row.Text("rowtext", TextOffset(0))
		}
	}
}

func (h *rowsTextHarness) at(x, y float64) (TextHit, bool) {
	h.x, h.y = x, y
	h.r.Redraw()
	h.r.Build(h.view)
	return h.hit, h.ok
}

func TestRowsTextAt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := &rowsTextHarness{r: textHitRuntime(t)}
		if _, ok := h.at(50, 10); ok {
			t.Fatal("hit on a new list")
		}
		h.r.Redraw()
		h.r.Build(h.view)
		list := h.r.output.Tree.Children[0]
		top := list.Content.Y
		x := list.Content.X + 45 // over the text, past the 30 px gutter and the gap
		for _, tc := range []struct {
			name string
			y    float64
			row  int
		}{{"first row", top + 5, 0}, {"third row", top + 45, 2}, {"above", top - 50, 0}, {"below", top + 500, 4}} {
			hit, ok := h.at(x, tc.y)
			if !ok || hit.Row != tc.row {
				t.Errorf("%s: %+v %v, want row %d", tc.name, hit, ok, tc.row)
			}
		}
		if hit, ok := h.at(x, top+85); !ok || hit != (TextHit{Row: 4}) {
			t.Errorf("unmarked row: %+v %v", hit, ok)
		}
		if hit, ok := h.at(list.Content.X+2, top+5); !ok || hit != (TextHit{Row: 0}) {
			t.Errorf("gutter: %+v %v", hit, ok)
		}
		// Scroll by 3 rows: the rows under the viewport follow.
		h.scrollTo = 3
		h.r.Redraw()
		h.r.Build(h.view)
		for range 100 {
			time.Sleep(16 * time.Millisecond)
			h.r.Build(h.view)
		}
		if s := h.r.state.scroll[idKey(h.r.committed.children[0].identity)].H; s != 60 {
			t.Fatalf("scroll %v", s)
		}
		for _, tc := range []struct {
			name string
			y    float64
			row  int
		}{{"top after scroll", top + 5, 3}, {"above after scroll", top - 50, 3}, {"below after scroll", top + 500, 7}} {
			hit, ok := h.at(x, tc.y)
			if !ok || hit.Row != tc.row {
				t.Errorf("%s: %+v %v, want row %d", tc.name, hit, ok, tc.row)
			}
		}
	})
}

func TestAllocTextAt(t *testing.T) {
	h := &rowsTextHarness{r: textHitRuntime(t)}
	h.at(0, 0)
	h.at(0, 0)
	list := h.r.output.Tree.Children[0]
	x, y := list.Content.X+45, list.Content.Y+45
	var rowsAllocs, nodeAllocs float64
	h.r.Redraw()
	h.r.Build(func(f *Frame) {
		rows := f.Root().VirtualList(100, 20, nil, Key("vl"), Inline("height:100px"))
		rows.TextAt(x, y) // warm the index
		rowsAllocs = testing.AllocsPerRun(50, func() { rows.TextAt(x, y) })
		nodeAllocs = testing.AllocsPerRun(50, func() { rows.box.TextAt(x, y) })
	})
	if rowsAllocs != 0 || nodeAllocs != 0 {
		t.Fatalf("TextAt allocations: rows %v, node %v", rowsAllocs, nodeAllocs)
	}
}

// selectionLoop is the documented selection loop on a 100-row VirtualList
// of marked texts behind a gutter.
type selectionLoop struct {
	r     *runtime
	lines textLines
	drag  TextDrag
}

func (s *selectionLoop) view(f *Frame) {
	rows := f.Root().VirtualList(len(s.lines), 20, nil, Key("vl"), Inline("height:100px"))
	press := rows.Press()
	switch {
	case press.Pressed():
		if h, ok := rows.TextAt(press.Pointer()); ok {
			s.drag.Press(s.lines, TextPos{h.Row, h.Caret}, press.Clicks())
		}
	case press.Dragging():
		x, y := press.Pointer()
		rows.DragScroll(y)
		if h, ok := rows.TextAt(x, y); ok {
			s.drag.Move(s.lines, TextPos{h.Row, h.Caret})
		}
	}
	if press.Released() {
		s.drag.Release()
	}
	for i := rows.First(); i < rows.Last(); i++ {
		row := rows.Row(i).Row(Inline("height:20px"))
		row.Text("00", Inline("width:30px"))
		row.Text(s.lines[i], TextOffset(0))
	}
}

func TestSelectionLoopEndToEnd(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &selectionLoop{r: textHitRuntime(t)}
		for range 100 {
			s.lines = append(s.lines, "line text")
		}
		frame := func() {
			time.Sleep(16 * time.Millisecond)
			s.r.Redraw()
			s.r.Build(s.view)
		}
		frame()
		frame()
		list := s.r.output.Tree.Children[0]
		x, top := list.Content.X+32, list.Content.Y+10 // left edge of row 0's text
		s.r.route(platformInput{Kind: "motion", X: x, Y: top})
		s.r.route(platformInput{Kind: "press", Button: pointerPrimary, X: x, Y: top})
		frame()
		if !s.drag.Active() || s.drag.Anchor() != (TextPos{0, 0}) {
			t.Fatalf("press: active %v anchor %v", s.drag.Active(), s.drag.Anchor())
		}
		// Drag below the list: it scrolls, and the head follows the rows.
		below := list.Content.Y + list.Content.H + 60
		s.r.route(platformInput{Kind: "motion", X: x + 200, Y: below})
		for range 30 {
			frame()
		}
		head := s.drag.Head()
		if head.Row < 10 || head.Offset != len("line text") {
			t.Fatalf("head after drag-scroll: %v", head)
		}
		s.r.route(platformInput{Kind: "release", Button: pointerPrimary, X: x + 200, Y: below})
		frame()
		start, end := s.drag.Range()
		if s.drag.Active() || start != (TextPos{0, 0}) || end != head {
			t.Fatalf("after release: active %v range %v-%v", s.drag.Active(), start, end)
		}
	})
}

// TestTextAtAfterAFrameWithoutQueries guards the view index: the two layout
// arenas reuse root addresses every other frame, so an index kept from an
// older frame would map IDs to stale results.
func TestTextAtAfterAFrameWithoutQueries(t *testing.T) {
	r := textHitRuntime(t)
	swap, query := false, true
	var x, y float64
	var hit TextHit
	view := func(f *Frame) {
		row := f.Root().Row(Key("line"))
		if query {
			hit, _ = row.TextAt(x, y)
		}
		// Keyed boxes keep their IDs; swapping moves "b" to the left.
		if swap {
			row.Box(Key("b")).Text("bbbb", TextOffset(100))
			row.Box(Key("a")).Text("aaaa", TextOffset(0))
		} else {
			row.Box(Key("a")).Text("aaaa", TextOffset(0))
			row.Box(Key("b")).Text("bbbb", TextOffset(100))
		}
	}
	build := func() { r.Redraw(); r.Build(view) }
	for range 6 {
		build()
	}
	left := r.output.Tree.Children[0].Children[0]
	x, y = left.Content.X+2, left.Content.Y+left.Content.H/2
	build() // queries: the index now maps this layout
	if hit.Cell != 0 {
		t.Fatalf("before swap: %+v", hit)
	}
	swap, query = true, false
	build() // "b" moves left; no query, so the index is not refreshed here
	query = true
	build() // reads the swapped layout, laid out in the arena the index saw
	if hit.Cell != 100 {
		t.Fatalf("after swap: %+v, want Cell 100", hit)
	}
}

func TestRowsTextAtAfterAScrollWithoutQueries(t *testing.T) {
	h := &rowsTextHarness{r: textHitRuntime(t)}
	for range 6 {
		h.at(0, 0)
	}
	list := h.r.output.Tree.Children[0]
	x, y := list.Content.X+45, list.Content.Y+5
	if hit, _ := h.at(x, y); hit.Row != 0 {
		t.Fatalf("before scroll: %+v", hit)
	}
	// One frame without queries lays the list out scrolled by 3 rows.
	h.r.mu.Lock()
	h.r.setScroll(idKey(h.r.committed.children[0].identity), layout.Size{H: 60})
	h.r.mu.Unlock()
	h.noQuery = true
	h.r.Redraw()
	h.r.Build(h.view)
	h.noQuery = false
	if hit, _ := h.at(x, y); hit.Row != 3 {
		t.Fatalf("after scroll: %+v, want row 3", hit)
	}
}

func TestTextAtInHorizontallyScrolledContent(t *testing.T) {
	r := textHitRuntime(t)
	var x, y float64
	var hit TextHit
	view := func(f *Frame) {
		s := f.Root().Scroll(Key("s"), Inline("width:100px;height:40px;overflow-x:auto"))
		hit, _ = s.TextAt(x, y)
		s.Row(Inline("width:600px")).Text("abcdefghijklmnopqrstuvwxyz0123456789", TextOffset(0))
	}
	r.Build(view)
	r.Redraw()
	r.Build(view)
	r.mu.Lock()
	r.setScroll(idKey(r.committed.children[0].identity), layout.Size{W: 50})
	r.mu.Unlock()
	r.Redraw()
	r.Build(view)
	piece := r.output.Tree.Children[0].Children[0].Children[0]
	if piece.Border.X >= r.output.Tree.Children[0].Content.X {
		t.Fatalf("not scrolled: text at %v", piece.Border.X)
	}
	x, y = glyphPoint(piece, 10, 0.2) // "k", now near the left of the viewport
	r.Redraw()
	r.Build(view)
	if hit.Cell != 10 || hit.Caret != 10 || !hit.Inside {
		t.Fatalf("hit %+v, want cell 10", hit)
	}
}
