package ui

import (
	"slices"

	"bnema.dev/nefergui/internal/layout"
	"testing"
)

type tableHarness struct {
	r         *runtime
	columns   []TableColumn
	sel       *IndexSelection
	sort      *TableSort
	sorted    int
	resized   int
	count     int
	extra     Node
	changed   int
	activated []int
	first     int
	last      int
}

func newTable(sel *IndexSelection) *tableHarness {
	h := &tableHarness{r: newRuntime(), sel: sel, count: 1000, columns: []TableColumn{
		{Title: "Name", Width: 120},
		{Title: "Size", Width: 10, MinWidth: 60}, // below MinWidth
		{Title: "Kind"},                          // MinWidth defaults to 40
		{Title: "Modified", Width: 50},           // last: fills
	}}
	h.r.width, h.r.height = 500, 400
	h.build()
	h.build()
	return h
}

func (h *tableHarness) view(f *Frame) {
	t := f.Root().Table(h.columns, h.sort, h.count, 20, h.sel, Inline("height:300px"))
	h.first, h.last = t.First(), t.Last()
	for i := t.First(); i < t.Last(); i++ {
		row := t.Row(i)
		for range h.columns {
			row.Cell().Text("x")
		}
		if i == t.First() {
			h.extra = row.Cell()
			h.extra.Text("extra")
		}
	}
	if t.Resized() {
		h.resized++
	}
	if t.SortChanged() {
		h.sorted++
	}
	if t.Changed() {
		h.changed++
	}
	if i, ok := t.Activated(); ok {
		h.activated = append(h.activated, i)
	}
}

func (h *tableHarness) build() { h.r.Redraw(); h.r.Build(h.view) }

func (h *tableHarness) table() *element { return h.r.committed.children[0] }
func (h *tableHarness) head() *element  { return h.table().children[0] }
func (h *tableHarness) body() *element  { return h.table().children[1] }

func (h *tableHarness) row(i int) *element {
	for _, c := range h.body().children[0].children {
		if c.typ == "tablerow" && c.index == i {
			return c
		}
	}
	return nil
}

func (h *tableHarness) box(e *element) (x, w float64) {
	b := resultByID(h.r.output.Tree, idKey(e.identity)).Border
	return b.X, b.W
}

func TestTableColumnsAlign(t *testing.T) {
	h := newTable(nil)
	row := h.row(0)
	if row == nil || len(row.children) != len(h.columns) {
		t.Fatalf("row %v", row)
	}
	want := []float64{120, 60, 40}
	for k := range h.columns {
		hx, hw := h.box(h.head().children[k])
		cx, cw := h.box(row.children[k])
		if hx != cx || hw != cw {
			t.Fatalf("column %d header x %g w %g, cell x %g w %g", k, hx, hw, cx, cw)
		}
		if k < len(want) && hw != want[k] {
			t.Fatalf("column %d width %g, want %g", k, hw, want[k])
		}
	}
	tx, tw := h.box(h.table())
	lx, lw := h.box(h.head().children[3])
	if lx != tx+220 || lx+lw != tx+tw {
		t.Fatalf("last column [%g,%g] table [%g,%g]", lx, lx+lw, tx, tx+tw)
	}
	if h.extra.element == nil || h.extra.element.identity != inertIdentity {
		t.Fatal("extra cell not inert")
	}
	if h.first != 0 || h.last != 300/20+2 {
		t.Fatalf("range [%d,%d)", h.first, h.last)
	}
}

func TestTableColumnWidth(t *testing.T) {
	for _, tc := range []struct {
		c    TableColumn
		want float64
	}{
		{TableColumn{}, 40},
		{TableColumn{Width: 100}, 100},
		{TableColumn{Width: 30, MinWidth: -1}, 40},
		{TableColumn{Width: 30, MinWidth: 50}, 50},
		{TableColumn{Width: 80, MinWidth: 50}, 80},
	} {
		if got := columnWidth(tc.c); got != tc.want {
			t.Errorf("%+v: %g, want %g", tc.c, got, tc.want)
		}
	}
}

func TestTableSelectionAndKeys(t *testing.T) {
	h := newTable(&IndexSelection{Multiple: true})
	click := func(i int, shift, ctrl bool) {
		b := resultByID(h.r.output.Tree, idKey(h.row(i).identity)).Border
		x, y := b.X+b.W/2, b.Y+b.H/2
		h.r.route(platformInput{Kind: "motion", X: x, Y: y})
		at := tick()
		h.r.route(platformInput{Kind: "press", X: x, Y: y, Button: pointerPrimary, Mods: testMods(shift, ctrl), Time: at})
		h.r.route(platformInput{Kind: "release", X: x, Y: y, Button: pointerPrimary, Time: at})
		h.build()
	}
	click(2, false, false)
	click(4, true, false)
	if !h.r.state.focus.same(h.body().identity) {
		t.Fatalf("focus %v, want the body", h.r.state.focus)
	}
	key := func(name string, shift bool) {
		h.r.route(platformInput{Kind: "key", Key: keyEvent{Name: name, Pressed: true, Shift: shift}, Shift: shift})
		h.r.Build(h.view)
	}
	key("down", true)
	var got [][2]int
	for lo, hi := range h.sel.Ranges() {
		got = append(got, [2]int{lo, hi})
	}
	if !slices.Equal(got, [][2]int{{2, 6}}) || h.changed != 3 {
		t.Fatalf("ranges %v changed %d", got, h.changed)
	}
	key("end", false)
	if lead, _ := h.sel.Lead(); lead != 999 || h.row(999) == nil {
		t.Fatalf("end lead %d range [%d,%d)", lead, h.first, h.last)
	}
	key("return", false)
	if !slices.Equal(h.activated, []int{999}) {
		t.Fatalf("activated %v", h.activated)
	}
}

func newSortTable(sort *TableSort) *tableHarness {
	h := newTable(nil)
	h.columns[0].Sortable, h.columns[2].Sortable = true, true
	h.sort = sort
	h.build()
	h.build()
	return h
}

func (h *tableHarness) header(k int) *element { return h.head().children[k] }

func (h *tableHarness) clickOn(e *element) {
	b := resultByID(h.r.output.Tree, idKey(e.identity)).Border
	x, y := b.X+b.W/2, b.Y+b.H/2
	h.r.route(platformInput{Kind: "motion", X: x, Y: y})
	at := tick()
	h.r.route(platformInput{Kind: "press", X: x, Y: y, Button: pointerPrimary, Time: at})
	h.r.route(platformInput{Kind: "release", X: x, Y: y, Button: pointerPrimary, Time: at})
	h.build()
}

func (h *tableHarness) indicator(k int) *element {
	for _, c := range h.header(k).children {
		if c.typ == "sortindicator" {
			return c
		}
	}
	return nil
}

func TestTableSortClick(t *testing.T) {
	sort := &TableSort{Column: -1}
	h := newSortTable(sort)
	for k, want := range []bool{true, false, true, false} {
		if focusable(h.header(k)) != want {
			t.Fatalf("header %d focusable %v", k, !want)
		}
	}
	steps := []struct {
		col  int
		want TableSort
		dirs [3]uint8
	}{
		{0, TableSort{0, false}, [3]uint8{1, 0, 0}},
		{0, TableSort{0, true}, [3]uint8{2, 0, 0}},
		{2, TableSort{2, false}, [3]uint8{0, 0, 1}},
		{2, TableSort{2, true}, [3]uint8{0, 0, 2}},
		{0, TableSort{0, false}, [3]uint8{1, 0, 0}},
	}
	for n, st := range steps {
		h.clickOn(h.header(st.col))
		if *sort != st.want || h.sorted != n+1 {
			t.Fatalf("step %d: sort %+v sorted %d", n, *sort, h.sorted)
		}
		for k, d := range st.dirs {
			if got := h.indicator(k).sortDir; got != d {
				t.Fatalf("step %d: indicator %d dir %d, want %d", n, k, got, d)
			}
		}
		if !h.r.state.focus.same(h.header(st.col).identity) {
			t.Fatalf("step %d: focus %v", n, h.r.state.focus)
		}
	}
	h.clickOn(h.header(1)) // not sortable
	h.clickOn(h.header(3))
	if *sort != (TableSort{0, false}) || h.sorted != len(steps) {
		t.Fatalf("non-sortable header sorted: %+v %d", *sort, h.sorted)
	}
}

func TestTableSortNil(t *testing.T) {
	h := newSortTable(nil)
	for k := range h.columns {
		if focusable(h.header(k)) || h.indicator(k).sortDir != 0 {
			t.Fatalf("header %d active without a sort", k)
		}
	}
	h.clickOn(h.header(0))
	if h.sorted != 0 {
		t.Fatalf("sorted %d", h.sorted)
	}
}

func TestTableSortKeys(t *testing.T) {
	sort := &TableSort{Column: -1}
	h := newSortTable(sort)
	h.r.state.focus, h.r.state.visible = h.header(2).identity, true
	h.r.route(platformInput{Kind: "key", Key: keyEvent{Name: "return", Pressed: true}})
	h.build()
	if *sort != (TableSort{2, false}) || h.sorted != 1 {
		t.Fatalf("enter: %+v %d", *sort, h.sorted)
	}
	h.r.route(platformInput{Kind: "key", Key: keyEvent{Name: "space", Pressed: true}})
	h.r.route(platformInput{Kind: "key", Key: keyEvent{Name: "space"}})
	h.build()
	if *sort != (TableSort{2, true}) || h.sorted != 2 {
		t.Fatalf("space: %+v %d", *sort, h.sorted)
	}
}

func (h *tableHarness) resizer(k int) *element {
	for _, c := range h.header(k).children {
		if c.typ == "colresizer" {
			return c
		}
	}
	return nil
}

// drag presses column k's resizer and moves it by each dx in turn, building
// after every input, then releases.
func (h *tableHarness) drag(k int, dxs ...float64) {
	b := resultByID(h.r.output.Tree, idKey(h.resizer(k).identity)).Border
	x, y := b.X+b.W/2, b.Y+b.H/2
	in := func(kind string, x float64) {
		h.r.route(platformInput{Kind: kind, X: x, Y: y, Button: pointerPrimary})
		h.build()
	}
	in("motion", x)
	in("press", x)
	for _, dx := range dxs {
		in("motion", x+dx)
	}
	in("release", x+dxs[len(dxs)-1])
}

func (h *tableHarness) aligned(t *testing.T) {
	t.Helper()
	row := h.row(0)
	for k := range h.columns {
		hx, hw := h.box(h.header(k))
		cx, cw := h.box(row.children[k])
		if hx != cx || hw != cw {
			t.Fatalf("column %d header x %g w %g, cell x %g w %g", k, hx, hw, cx, cw)
		}
	}
}

func TestTableResize(t *testing.T) {
	sort := &TableSort{Column: -1}
	h := newSortTable(sort)
	body := h.body().identity
	h.r.state.focus = body
	h.drag(0, 30)
	if h.columns[0].Width != 150 || h.resized != 1 {
		t.Fatalf("widen: width %g resized %d", h.columns[0].Width, h.resized)
	}
	if _, w := h.box(h.header(0)); w != 150 {
		t.Fatalf("header width %g", w)
	}
	h.aligned(t)
	h.drag(0, -20, -60)
	if h.columns[0].Width != 90 || h.resized != 3 {
		t.Fatalf("shrink: width %g resized %d", h.columns[0].Width, h.resized)
	}
	h.aligned(t)
	h.drag(1, -500) // MinWidth 60
	if h.columns[1].Width != 60 {
		t.Fatalf("min clamp: width %g", h.columns[1].Width)
	}
	h.drag(2, -500) // default MinWidth 40
	if h.columns[2].Width != 40 {
		t.Fatalf("default min clamp: width %g", h.columns[2].Width)
	}
	h.aligned(t)
	n := h.resized
	h.drag(1, -10) // already at MinWidth: no change
	if h.resized != n {
		t.Fatalf("resized %d without a change", h.resized-n)
	}
	if *sort != (TableSort{Column: -1}) || h.sorted != 0 {
		t.Fatalf("resize sorted: %+v %d", *sort, h.sorted)
	}
	if !h.r.state.focus.same(body) {
		t.Fatalf("resizer took focus: %v", h.r.state.focus)
	}
	if focusable(h.resizer(0)) {
		t.Fatal("resizer focusable")
	}
	last := h.resizer(len(h.columns) - 1)
	if !last.disabled || resultByID(h.r.output.Tree, idKey(last.identity)) != nil {
		t.Fatal("last column resizer not hidden and inert")
	}
}

func TestTableResizerPressDoesNotSort(t *testing.T) {
	sort := &TableSort{Column: -1}
	h := newSortTable(sort)
	resizer := h.resizer(0)
	h.clickOn(resizer)
	if *sort != (TableSort{Column: -1}) || h.sorted != 0 {
		t.Fatalf("resizer press sorted: %+v %d", *sort, h.sorted)
	}
}

func TestTableSortIndicatorCommands(t *testing.T) {
	h := newSortTable(&TableSort{Column: -1})
	e := h.indicator(0)
	n := resultByID(h.r.output.Tree, idKey(e.identity))
	if n == nil || n.Content.W != 16 || n.Content.H != 16 {
		t.Fatalf("indicator box %+v", n)
	}
	var buf [16]layout.Command
	if cmds := sortCommands(buf[:0], e, n, e.computed.Style); len(cmds) != 0 {
		t.Fatalf("unsorted painted %d commands", len(cmds))
	}
	for _, dir := range []uint8{1, 2} {
		e.sortDir = dir
		cmds := sortCommands(buf[:0], e, n, e.computed.Style)
		if len(cmds) != 4 {
			t.Fatalf("dir %d: %d commands", dir, len(cmds))
		}
		first, last := cmds[0].Rect, cmds[len(cmds)-1].Rect
		if first.W != 8 || last.W >= first.W || first.H != 1 || cmds[0].Color != e.computed.Style.Color {
			t.Fatalf("dir %d: rows %+v %+v", dir, first, last)
		}
		if up := last.Y < first.Y; up != (dir == 1) {
			t.Fatalf("dir %d: widest row %g, narrowest %g", dir, first.Y, last.Y)
		}
	}
	if a := testing.AllocsPerRun(10, func() { sortCommands(buf[:0], e, n, e.computed.Style) }); a != 0 {
		t.Fatalf("allocs %g", a)
	}
}

// TestTableResizeBatched routes press and a past-threshold motion before a
// single build: the resize still starts from the width at press.
func TestTableResizeBatched(t *testing.T) {
	h := newSortTable(&TableSort{Column: -1})
	for _, want := range []float64{150, 180} {
		b := resultByID(h.r.output.Tree, idKey(h.resizer(0).identity)).Border
		x, y := b.X+b.W/2, b.Y+b.H/2
		in := func(kind string, x float64) {
			h.r.route(platformInput{Kind: kind, X: x, Y: y, Button: pointerPrimary})
		}
		in("motion", x)
		in("press", x)
		in("motion", x+30)
		h.build()
		if h.columns[0].Width != want {
			t.Fatalf("batched resize width %g want %g", h.columns[0].Width, want)
		}
		in("release", x+30)
		h.build()
	}
}

// TestTableResizeWholeGestureBatched routes press, motion and release before
// one build: the resize still applies from the width at press.
func TestTableResizeWholeGestureBatched(t *testing.T) {
	h := newSortTable(&TableSort{Column: -1})
	for _, want := range []float64{150, 180} {
		b := resultByID(h.r.output.Tree, idKey(h.resizer(0).identity)).Border
		x, y := b.X+b.W/2, b.Y+b.H/2
		for _, in := range []platformInput{{Kind: "motion", X: x, Y: y}, {Kind: "press", X: x, Y: y}, {Kind: "motion", X: x + 30, Y: y}, {Kind: "release", X: x + 30, Y: y}} {
			in.Button = pointerPrimary
			h.r.route(in)
		}
		h.build()
		if h.columns[0].Width != want {
			t.Fatalf("batched gesture width %g want %g", h.columns[0].Width, want)
		}
	}
}
