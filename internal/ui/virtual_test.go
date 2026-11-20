package ui

import (
	"math"
	"testing"
	"time"
)

type virtualHarness struct {
	r          *runtime
	count      int
	rh         float64
	sel        *IndexSelection
	first      int
	last       int
	built      int
	listHeight string
}

func newVirtual(count int, rh float64) *virtualHarness {
	h := &virtualHarness{r: newRuntime(), count: count, rh: rh, listHeight: "height:200px"}
	h.r.width, h.r.height = 400, 600
	h.build()
	h.build()
	return h
}

func (h *virtualHarness) view(f *Frame) {
	rows := f.Root().VirtualList(h.count, h.rh, h.sel, Key("vl"), Inline(h.listHeight))
	h.first, h.last, h.built = rows.First(), rows.Last(), 0
	for i := rows.First(); i < rows.Last(); i++ {
		rows.Row(i).Text("row")
		h.built++
	}
}

func (h *virtualHarness) build() { h.r.Redraw(); h.r.Build(h.view) }

func (h *virtualHarness) list() *element { return h.r.committed.children[0] }

func TestVirtualRange(t *testing.T) {
	for _, tc := range []struct {
		name             string
		count            int
		viewport, offset float64
		first, last      int
	}{
		{"top", 1000, 200, 0, 0, 12},
		{"middle", 1000, 200, 5000, 248, 262},
		{"middle unaligned", 1000, 200, 5010, 248, 263},
		{"end", 1000, 200, 1e9, 988, 1000},
		{"count below viewport", 3, 200, 50, 0, 3},
		{"empty", 0, 200, 0, 0, 0},
	} {
		first, last := virtualRange(tc.count, 20, tc.viewport, tc.offset)
		if first != tc.first || last != tc.last {
			t.Errorf("%s: [%d,%d), want [%d,%d)", tc.name, first, last, tc.first, tc.last)
		}
	}
}

func TestVirtualBuildsViewportRows(t *testing.T) {
	h := newVirtual(1_000_000, 20)
	if h.first != 0 || h.last != 12 || h.built > 200/20+5 {
		t.Fatalf("range [%d,%d) built %d", h.first, h.last, h.built)
	}
	content := h.list().children[0]
	if len(content.children) != 1+h.built {
		t.Fatalf("content children %d", len(content.children))
	}
	if r := resultByID(h.r.output.Tree, idKey(content.identity)); r.Border.H != virtualCap {
		t.Fatalf("content height %g", r.Border.H)
	}
	row := content.children[1]
	if r := resultByID(h.r.output.Tree, idKey(row.identity)); r.Border.H != 20 || row.index != 0 || !row.identity.indexed {
		t.Fatalf("row %+v", r.Border)
	}
}

func TestVirtualWheelMovesRangeSameFrame(t *testing.T) {
	h := newVirtual(1000, 20)
	h.r.route(platformInput{Kind: "motion", X: 10, Y: 10})
	h.r.route(platformInput{Kind: "axis", X: 10, Y: 10, DY: 5000})
	h.r.Build(h.view)
	if h.first != 248 || h.last != 262 {
		t.Fatalf("range after wheel [%d,%d)", h.first, h.last)
	}
	content := h.list().children[0]
	spacer := resultByID(h.r.output.Tree, idKey(content.children[0].identity))
	first := resultByID(h.r.output.Tree, idKey(content.children[1].identity))
	list := resultByID(h.r.output.Tree, idKey(h.list().identity))
	if spacer.Border.H != 248*20 || first.Border.Y != list.Content.Y+248*20-5000 {
		t.Fatalf("spacer %g first row y %g", spacer.Border.H, first.Border.Y)
	}
	h.r.route(platformInput{Kind: "axis", X: 10, Y: 10, DY: 1e9})
	h.r.Build(h.view)
	if h.first != 988 || h.last != 1000 {
		t.Fatalf("range at end [%d,%d)", h.first, h.last)
	}
}

func TestVirtualViewportGrowthWakes(t *testing.T) {
	h := newVirtual(1000, 20)
	if !h.r.deadline.IsZero() {
		t.Fatalf("steady deadline %v", h.r.deadline)
	}
	h.listHeight = "height:400px"
	h.build() // built for the old 200px viewport, laid out at 400px
	if h.r.deadline.IsZero() || h.r.deadline.After(time.Now()) {
		t.Fatalf("growth deadline %v", h.r.deadline)
	}
	h.r.Build(h.view) // the deadline alone drives the follow-up
	if h.last != 22 || !h.r.deadline.IsZero() {
		t.Fatalf("follow-up range [%d,%d) deadline %v", h.first, h.last, h.r.deadline)
	}
}

func TestVirtualInvalidArgsInert(t *testing.T) {
	for _, tc := range []struct {
		count int
		rh    float64
	}{{-1, 20}, {10, 0}, {10, -5}, {10, math.NaN()}, {10, math.Inf(1)}} {
		h := newVirtual(tc.count, tc.rh)
		if h.first != 0 || h.last != 0 || h.built != 0 || len(h.list().children) != 0 {
			t.Fatalf("%v: range [%d,%d) children %d", tc, h.first, h.last, len(h.list().children))
		}
	}
}

func TestVirtualRowOutsideRangeInert(t *testing.T) {
	r := newRuntime()
	r.width, r.height = 400, 400
	view := func(f *Frame) {
		rows := f.Root().VirtualList(100, 20, nil, Inline("height:100px"))
		rows.Row(50).Box().Text("hidden")
		rows.Row(0)
	}
	r.Build(view)
	content := r.committed.children[0].children[0]
	if len(content.children) != 2 || content.children[1].index != 0 {
		t.Fatalf("content children %d", len(content.children))
	}
}

func TestVirtualCheckedAndClamp(t *testing.T) {
	sel := &IndexSelection{Multiple: true}
	sel.SelectAll(50)
	h := &virtualHarness{r: newRuntime(), count: 10, rh: 20, sel: sel, listHeight: "height:100px"}
	h.r.width, h.r.height = 400, 400
	h.build()
	if sel.Len() != 10 {
		t.Fatalf("clamped len %d", sel.Len())
	}
	for _, row := range h.list().children[0].children[1:] {
		if !row.checked {
			t.Fatalf("row %d not checked", row.index)
		}
	}
}

func TestVirtualWindowCapped(t *testing.T) {
	const count, rh, v = 1_000_000, 20.0, 200.0
	total, height := virtualExtent(count, rh)
	if total != 2e7 || height != virtualCap {
		t.Fatalf("extent %g %g", total, height)
	}
	if o, first, _, spacer := virtualWindow(count, rh, v, 0); o != 0 || first != 0 || spacer != 0 {
		t.Fatalf("top o %g first %d spacer %g", o, first, spacer)
	}
	end := height - v
	o, first, last, spacer := virtualWindow(count, rh, v, end)
	if last != count || o != total-v {
		t.Fatalf("end o %g range [%d,%d)", o, first, last)
	}
	// Bottom of the last row, in layout space, meets the viewport bottom.
	if y := spacer + float64(last-first)*rh; math.Abs(y-(end+v)) > 1e-6 {
		t.Fatalf("last row bottom %g, viewport bottom %g", y, end+v)
	}
	mid := end / 2
	o, first, _, spacer = virtualWindow(count, rh, v, mid)
	if math.Abs(o-(total-v)/2) > 1e-6 || spacer < 0 || first > int(o/rh) {
		t.Fatalf("middle o %g first %d spacer %g", o, first, spacer)
	}
	// Row floor(o/rh) sits at layout y = s + i·rh − o, which is within one row of the viewport top.
	i := int(o / rh)
	if y := spacer + float64(i-first)*rh; y > mid || y <= mid-rh {
		t.Fatalf("row %d at %g, viewport top %g", i, y, mid)
	}
	for _, s := range []float64{0, 1234.5, mid, end} {
		if back := virtualScroll(count, rh, v, virtualOffset(count, rh, v, s)); math.Abs(back-s) > 1e-6 {
			t.Fatalf("round trip %g -> %g", s, back)
		}
	}
}

func TestVirtualWindowUncapped(t *testing.T) {
	for _, s := range []float64{0, 5000, 5010, 1e9} {
		o, first, last, spacer := virtualWindow(1000, 20, 200, s)
		f, l := virtualRange(1000, 20, 200, s)
		if o != math.Min(s, 19800) || first != f || last != l || spacer != float64(f)*20 {
			t.Fatalf("s %g: o %g [%d,%d) spacer %g", s, o, first, last, spacer)
		}
		if virtualScroll(1000, 20, 200, o) != o {
			t.Fatalf("inverse %g", o)
		}
	}
}

func TestVirtualReachesLastRow(t *testing.T) {
	h := newVirtual(1_000_000, 20)
	h.r.route(platformInput{Kind: "motion", X: 10, Y: 10})
	h.r.route(platformInput{Kind: "axis", X: 10, Y: 10, DY: 1e9})
	h.r.Build(h.view)
	if h.last != 1_000_000 {
		t.Fatalf("range at end [%d,%d)", h.first, h.last)
	}
	content := h.list().children[0]
	last := resultByID(h.r.output.Tree, idKey(content.children[len(content.children)-1].identity))
	list := resultByID(h.r.output.Tree, idKey(h.list().identity))
	if math.Abs(last.Border.Y+last.Border.H-(list.Content.Y+list.Content.H)) > 1e-3 {
		t.Fatalf("last row bottom %g, viewport bottom %g", last.Border.Y+last.Border.H, list.Content.Y+list.Content.H)
	}
}
