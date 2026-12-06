package ui

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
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
	changed    int
	activated  []int
	noKeys     bool // NoKeyScroll on the list
	visible    int  // Rows.Visible of the last frame
	keys       []KeyPress
}

func newVirtual(count int, rh float64) *virtualHarness {
	h := &virtualHarness{r: newRuntime(), count: count, rh: rh, listHeight: "height:200px"}
	h.r.width, h.r.height = 400, 600
	h.build()
	h.build()
	return h
}

func (h *virtualHarness) view(f *Frame) {
	opts := []ContainerOption{Key("vl"), Inline(h.listHeight)}
	if h.noKeys {
		opts = append(opts, NoKeyScroll(true))
	}
	rows := f.Root().VirtualList(h.count, h.rh, h.sel, opts...)
	h.first, h.last, h.built, h.visible = rows.First(), rows.Last(), 0, rows.Visible()
	h.keys = append(h.keys, f.Keys()...)
	for i := rows.First(); i < rows.Last(); i++ {
		rows.Row(i).Text("row")
		h.built++
	}
	if rows.Changed() {
		h.changed++
	}
	if i, ok := rows.Activated(); ok {
		h.activated = append(h.activated, i)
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
	c := (total - height) / (height - v - 3*rh)
	if math.Abs(o-(mid+c*(mid-3*rh))) > 1e-6 || spacer < 0 || first > int(o/rh) {
		t.Fatalf("middle o %g first %d spacer %g", o, first, spacer)
	}
	// Row floor(o/rh) sits at layout y = s + i·rh − o, which is within one row of the viewport top.
	i := int(o / rh)
	if y := spacer + float64(i-first)*rh; y > mid || y <= mid-rh {
		t.Fatalf("row %d at %g, viewport top %g", i, y, mid)
	}
	for _, s := range []float64{0, 5, 59.5, 60, 61, 1234.5, mid, end - 1, end} {
		if back := virtualScroll(count, rh, v, virtualOffset(count, rh, v, s)); math.Abs(back-s) > 1e-6 {
			t.Fatalf("round trip %g -> %g", s, back)
		}
	}
}

// TestVirtualWindowCappedTop pins the rows near the top of a capped list:
// a partly scrolled first row is still built, with no blank band above it.
func TestVirtualWindowCappedTop(t *testing.T) {
	const count, rh, v = 1_000_000, 20.0, 200.0
	if o, first, _, spacer := virtualWindow(count, rh, v, 5); o != 5 || first != 0 || spacer != 0 {
		t.Fatalf("o %g first %d spacer %g", o, first, spacer)
	}
	_, height := virtualExtent(count, rh)
	for s := 0.0; s <= height-v; s += (height - v) / 997 {
		o, first, _, spacer := virtualWindow(count, rh, v, s)
		if spacer < 0 || spacer+float64(int(o/rh)-first)*rh > s {
			t.Fatalf("s %g: o %g first %d spacer %g", s, o, first, spacer)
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

func (h *virtualHarness) row(i int) *element {
	for _, c := range h.list().children[0].children {
		if c.typ == "vlrow" && c.index == i {
			return c
		}
	}
	return nil
}

func (h *virtualHarness) click(i int, shift, ctrl bool) {
	b := resultByID(h.r.output.Tree, idKey(h.row(i).identity)).Border
	x, y := b.X+b.W/2, b.Y+b.H/2
	h.r.route(platformInput{Kind: "motion", X: x, Y: y})
	at := tick()
	h.r.route(platformInput{Kind: "press", X: x, Y: y, Button: pointerPrimary, Mods: testMods(shift, ctrl), Time: at})
	h.r.route(platformInput{Kind: "release", X: x, Y: y, Button: pointerPrimary, Time: at})
	h.build()
}

func (h *virtualHarness) key(name string, shift, ctrl bool) {
	h.r.route(platformInput{Kind: "key", Key: keyEvent{Name: name, Pressed: true, Shift: shift, Ctrl: ctrl}, Shift: shift, Ctrl: ctrl})
	h.r.Build(h.view) // one frame: the lead must show without a follow-up
}

func (h *virtualHarness) ranges() [][2]int {
	var out [][2]int
	for lo, hi := range h.sel.Ranges() {
		out = append(out, [2]int{lo, hi})
	}
	return out
}

// rowVisible reports whether row i is laid out fully inside the list viewport.
func (h *virtualHarness) rowVisible(i int) bool {
	e := h.row(i)
	if e == nil {
		return false
	}
	r := resultByID(h.r.output.Tree, idKey(e.identity))
	v := resultByID(h.r.output.Tree, idKey(h.list().identity)).Content
	return r != nil && r.Border.Y >= v.Y-1e-3 && r.Border.Y+r.Border.H <= v.Y+v.H+1e-3
}

func TestVirtualClickGestures(t *testing.T) {
	h := newVirtual(1000, 20)
	h.sel = &IndexSelection{Multiple: true}
	h.build()
	h.click(1, false, false)
	h.click(4, true, false)
	h.click(7, false, true)
	if got := h.ranges(); !slices.Equal(got, [][2]int{{1, 5}, {7, 8}}) || h.changed != 3 {
		t.Fatalf("ranges %v changed %d", got, h.changed)
	}
	if f := h.r.state.focus; !f.same(h.list().identity) {
		t.Fatalf("focus %v, want the list", f)
	}
	h.click(7, false, true)
	if got := h.ranges(); !slices.Equal(got, [][2]int{{1, 5}}) {
		t.Fatalf("ctrl untoggle %v", got)
	}
	h.activated = nil
	h.click(2, false, false)
	soon() // second press within the double click window
	h.click(2, false, false)
	if !slices.Equal(h.activated, []int{2}) {
		t.Fatalf("activated %v", h.activated)
	}
	single := &IndexSelection{}
	h.sel = single
	h.build()
	h.click(3, true, false)
	h.click(5, false, true)
	if got := h.ranges(); !slices.Equal(got, [][2]int{{5, 6}}) {
		t.Fatalf("single mode %v", got)
	}
}

func TestVirtualKeyGestures(t *testing.T) {
	type key struct {
		name        string
		shift, ctrl bool
	}
	k := func(name string) key { return key{name: name} }
	for _, tc := range []struct {
		name     string
		multiple bool
		keys     []key
		want     [][2]int
		lead     int
	}{
		{"down without lead", false, []key{k("down")}, [][2]int{{0, 1}}, 0},
		{"up without lead", false, []key{k("up")}, [][2]int{{99, 100}}, 99},
		{"down moves", false, []key{k("down"), k("down")}, [][2]int{{1, 2}}, 1},
		{"end then down clamps", false, []key{k("end"), k("down")}, [][2]int{{99, 100}}, 99},
		{"page down", false, []key{k("home"), k("page_down")}, [][2]int{{10, 11}}, 10},
		{"page up", false, []key{k("end"), k("page_up")}, [][2]int{{89, 90}}, 89},
		{"single shift is set", false, []key{k("home"), {"down", true, false}}, [][2]int{{1, 2}}, 1},
		{"single ctrl+a ignored", false, []key{k("home"), {"a", false, true}}, [][2]int{{0, 1}}, 0},
		{"shift range", true, []key{k("down"), {"down", true, false}, {"down", true, false}}, [][2]int{{0, 3}}, 2},
		{"ctrl moves lead", true, []key{k("down"), {"down", false, true}, {"down", false, true}}, [][2]int{{0, 1}}, 2},
		{"space sets lead", true, []key{k("down"), {"down", false, true}, k("space")}, [][2]int{{1, 2}}, 1},
		{"ctrl+space toggles", true, []key{k("down"), {"down", false, true}, {"space", false, true}}, [][2]int{{0, 2}}, 1},
		{"ctrl+a", true, []key{k("down"), k("down"), {"a", false, true}}, [][2]int{{0, 100}}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newVirtual(100, 20)
			h.sel = &IndexSelection{Multiple: tc.multiple}
			h.build()
			h.r.mu.Lock()
			h.r.setFocus(h.list(), true)
			h.r.mu.Unlock()
			h.build()
			for _, key := range tc.keys {
				h.key(key.name, key.shift, key.ctrl)
			}
			lead, _ := h.sel.Lead()
			if got := h.ranges(); !slices.Equal(got, tc.want) || lead != tc.lead {
				t.Fatalf("ranges %v lead %d, want %v %d", got, lead, tc.want, tc.lead)
			}
		})
	}
}

func TestVirtualEnterActivates(t *testing.T) {
	h := newVirtual(100, 20)
	h.sel = &IndexSelection{}
	h.build()
	h.r.mu.Lock()
	h.r.setFocus(h.list(), true)
	h.r.mu.Unlock()
	h.key("return", false, false) // no lead: nothing
	h.key("down", false, false)
	h.key("down", false, false)
	h.key("return", false, false)
	if !slices.Equal(h.activated, []int{1}) {
		t.Fatalf("activated %v", h.activated)
	}
}

func TestVirtualKeyRevealsLead(t *testing.T) {
	h := newVirtual(1_000_000, 20) // capped content
	h.sel = &IndexSelection{}
	h.build()
	h.r.mu.Lock()
	h.r.setFocus(h.list(), true)
	h.r.mu.Unlock()
	h.build()
	for range 10 { // leads 0..9: rows 0..9 fill the 200px viewport
		h.key("down", false, false)
	}
	scroll := h.r.state.scroll[idKey(h.list().identity)].H
	h.key("down", false, false) // row 10 is below the bottom edge
	if lead, _ := h.sel.Lead(); lead != 10 || !h.rowVisible(10) || h.r.state.scroll[idKey(h.list().identity)].H <= scroll {
		t.Fatalf("lead %d visible %v", lead, h.rowVisible(10))
	}
	h.key("end", false, false)
	if lead, _ := h.sel.Lead(); lead != 999_999 || !h.rowVisible(999_999) {
		t.Fatalf("end lead %d visible %v range [%d,%d)", lead, h.rowVisible(999_999), h.first, h.last)
	}
	h.key("home", false, false)
	if !h.rowVisible(0) {
		t.Fatalf("home row 0 hidden, range [%d,%d)", h.first, h.last)
	}
}

func TestVirtualCountShrinkClamps(t *testing.T) {
	h := newVirtual(100, 20)
	h.sel = &IndexSelection{Multiple: true}
	h.sel.selectRange(40, 90)
	h.build()
	h.changed = 0
	h.count = 50
	h.build()
	lead, hasLead := h.sel.Lead()
	if got := h.ranges(); !slices.Equal(got, [][2]int{{40, 50}}) || hasLead || h.changed != 1 {
		t.Fatalf("ranges %v lead %d %v changed %d", got, lead, hasLead, h.changed)
	}
	h.build()
	if h.changed != 1 {
		t.Fatalf("steady changed %d", h.changed)
	}
}

func TestVirtualOneTabStop(t *testing.T) {
	h := newVirtual(100, 20)
	h.r.route(platformInput{Kind: "key", Key: keyEvent{Name: "Tab", Pressed: true}})
	h.build()
	if !h.r.state.focus.same(h.list().identity) {
		t.Fatalf("tab focus %v", h.r.state.focus)
	}
	h.r.route(platformInput{Kind: "key", Key: keyEvent{Name: "Tab", Pressed: true}})
	h.build()
	if f := h.r.state.focus; f != nil && !f.same(h.list().identity) {
		t.Fatalf("second tab reached %v", f)
	}
}

func TestVirtualFocused(t *testing.T) {
	r := newRuntime()
	r.width, r.height = 400, 600
	var focused, withChild bool
	var names []string
	view := func(f *Frame) {
		root := f.Root()
		rows := root.VirtualList(100, 20, nil, Inline("height:200px"), NoKeyScroll(true))
		focused = rows.Focused() // before building any rows
		names = names[:0]
		for _, k := range f.Keys() {
			names = append(names, k.Name)
		}
		for i := rows.First(); i < rows.Last(); i++ {
			row := rows.Row(i)
			if i == 0 && withChild {
				row.Box().Button("row control")
			} else {
				row.Text("row")
			}
		}
		root.Button("outside")
	}
	build := func() {
		t.Helper()
		r.Redraw()
		require.True(t, r.Build(view))
	}
	build()
	require.False(t, focused)

	r.route(key("tab"))
	r.route(key("h"))
	r.route(key("left"))
	r.route(key("down")) // would scroll the list without NoKeyScroll
	build()
	require.True(t, focused)
	require.Equal(t, []string{"h", "left", "down"}, names)

	r.route(key("tab"))
	build()
	require.False(t, focused, "the next Tab reaches the outside button")

	list := r.committed.children[0]
	row := list.children[0].children[1] // the first row follows the virtual spacer
	b := resultByID(r.output.Tree, idKey(row.identity)).Border
	x, y := b.X+b.W/2, b.Y+b.H/2
	r.route(platformInput{Kind: "press", X: x, Y: y, Button: pointerPrimary})
	r.route(platformInput{Kind: "release", X: x, Y: y, Button: pointerPrimary})
	withChild = true
	build()
	require.True(t, focused, "a row click focuses the list")

	r.route(key("tab"))
	build()
	require.True(t, focused, "a nested row control has focus")
	r.route(key("tab"))
	build()
	require.False(t, focused)
}

func TestVirtualFocusedWithSelection(t *testing.T) {
	r := newRuntime()
	r.width, r.height = 400, 600
	var sel IndexSelection
	var focused bool
	var names []string
	view := func(f *Frame) {
		rows := f.Root().VirtualList(100, 20, &sel, Inline("height:200px"))
		focused = rows.Focused()
		for _, k := range f.Keys() {
			names = append(names, k.Name)
		}
	}
	require.True(t, r.Build(view))
	require.False(t, focused)

	want := []string{"left", "h", "l", "right"}
	r.route(key("tab"))
	for _, name := range want {
		r.route(key(name))
	}
	r.route(key("down")) // selection navigation still consumes this key
	require.True(t, r.Build(view))
	require.True(t, focused)
	require.Equal(t, want, names)
	require.True(t, sel.Has(0))
}

func TestVirtualFocusedAncestry(t *testing.T) {
	for _, tc := range []struct {
		name                     string
		remove, nested, anchored bool
		wantOuter, wantInner     bool
	}{
		{name: "removed then re-added", remove: true},
		{name: "nested lists", nested: true, wantOuter: true, wantInner: true},
		{name: "row-anchored layer", anchored: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRuntime()
			r.width, r.height = 400, 600
			show, request := true, true
			var outerFocused, innerFocused bool
			view := func(f *Frame) {
				if !show {
					f.Root() // commit a frame without the list
					return
				}
				outer := f.Root().VirtualList(1, 40, nil, RequestFocus(request && tc.remove))
				outerFocused = outer.Focused()
				row := outer.Row(0)
				switch {
				case tc.nested:
					inner := row.VirtualList(1, 20, nil, RequestFocus(request))
					innerFocused = inner.Focused()
					inner.Row(0).Text("inner row")
				case tc.anchored:
					layer, _ := f.Layer()
					layer.Box().Anchor(row, SideBelow, 0).Button("layer control", RequestFocus(request))
				}
			}
			build := func() {
				t.Helper()
				r.Redraw()
				require.True(t, r.Build(view))
				require.NoError(t, r.layoutErr)
			}
			build() // the focus request applies at commit
			require.NotNil(t, r.state.focus)
			request = false
			if tc.remove {
				build()
				require.True(t, outerFocused)
				show = false
				build()
				show = true
			}
			build()
			if tc.anchored {
				button := layerOf(r, 0).children[0].children[0]
				require.True(t, r.state.focus.same(button.identity), "the layer control retains focus")
			}
			require.Equal(t, tc.wantOuter, outerFocused, "outer list focus")
			require.Equal(t, tc.wantInner, innerFocused, "inner list focus")
		})
	}
}

func TestVirtualUnboundedDiagnostic(t *testing.T) {
	if !debugDiagnostics {
		t.Skip("debug diagnostics only")
	}
	for _, tc := range []struct {
		height string
		want   int
	}{{"height:100px", 0}, {"height:50000px", 1}} {
		r := newRuntime()
		r.width, r.height = 200, 50000
		var diags []string
		view := func(f *Frame) {
			f.Root().VirtualList(10000, 20, nil, Inline(tc.height))
			diags = f.Diagnostics()
		}
		r.Build(view)
		r.Redraw()
		r.Build(view)
		if len(diags) != tc.want {
			t.Fatalf("%s: diagnostics %v", tc.height, diags)
		}
	}
}

func TestVirtualEnterRepeatActivatesOnce(t *testing.T) {
	h := newVirtual(100, 20)
	h.sel = &IndexSelection{}
	h.build()
	h.r.mu.Lock()
	h.r.setFocus(h.list(), true)
	h.r.mu.Unlock()
	h.key("down", false, false)
	for _, repeat := range []bool{false, true, true} {
		h.r.route(platformInput{Kind: "key", Key: keyEvent{Name: "return", Pressed: true, Repeat: repeat}})
		h.build()
	}
	if len(h.activated) != 1 {
		t.Fatalf("held enter activated %v", h.activated)
	}
}

// TestVirtualTallRowsReachEnd uses rows too tall for the exact top zone to
// fit the capped scroll range: the proportional fallback still reaches the
// last row.
func TestVirtualTallRowsReachEnd(t *testing.T) {
	const count, rh, v = 3, 3e6, 200.0
	total, height := virtualExtent(count, rh)
	if total <= height || height-v-3*rh > 0 {
		t.Fatalf("not the degenerate case: T %g H %g", total, height)
	}
	o, first, last, spacer := virtualWindow(count, rh, v, height-v)
	if o != total-v || last != count || spacer < 0 {
		t.Fatalf("end o %g range [%d,%d) spacer %g", o, first, last, spacer)
	}
	if y := spacer + float64(last-first)*rh; math.Abs(y-height) > 1e-6 {
		t.Fatalf("last row bottom %g, content bottom %g", y, height)
	}
	for _, s := range []float64{0, 1234, height / 2, height - v} {
		if back := virtualScroll(count, rh, v, virtualOffset(count, rh, v, s)); math.Abs(back-s) > 1e-6 {
			t.Fatalf("round trip %g -> %g", s, back)
		}
	}
}
