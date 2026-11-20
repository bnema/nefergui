package ui

import (
	"slices"
	"testing"
)

type tableHarness struct {
	r         *runtime
	columns   []TableColumn
	sel       *IndexSelection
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
	t := f.Root().Table(h.columns, nil, h.count, 20, h.sel, Inline("height:300px"))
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
		h.r.route(platformInput{Kind: "press", X: x, Y: y, Button: pointerPrimary, Shift: shift, Ctrl: ctrl})
		h.r.route(platformInput{Kind: "release", X: x, Y: y, Button: pointerPrimary})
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
