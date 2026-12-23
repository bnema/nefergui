package ui

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"bnema.dev/nefergui/internal/layout"
)

// visibleRuntime builds view once in a 200x200 window.
func visibleRuntime(scale float64, sheet string, view func(*Frame)) *Renderer {
	r := pressRuntime(sheet)
	r.width, r.height, r.scale = 200, 200, scale
	r.Build(view)
	return &Renderer{rt: r}
}

// Painting rounds to device pixels, and so does VisibleHeight.
func TestVisibleHeightRounding(t *testing.T) {
	for _, tc := range []struct{ scale, above, shown float64 }{
		{1, 199.5, 0}, {1, 170.000000000004, 30}, {1, 170.4, 30}, {1, 170.6, 29},
		{1.25, 199.7, 0}, {1.25, 170.3, 30}, {1.25, 180, 20},
		{1.5, 199.8, 0}, {1.5, 170.2, 30}, {1.5, 180, 20},
		{2, 199.8, 0}, {2, 170.2, 30}, {2, 180, 20},
	} {
		t.Run(fmt.Sprintf("scale %g above %g", tc.scale, tc.above), func(t *testing.T) {
			r := visibleRuntime(tc.scale, `column{height:200px;overflow:hidden} box{display:block;flex-shrink:0;height:30px}`, func(f *Frame) {
				c := f.Root().Column()
				c.Box(Inline(fmt.Sprintf("height:%.12fpx", tc.above)))
				c.Box(Key("field"))
			})
			shown, height := r.VisibleHeight("field")
			assert.Equal(t, 30.0, height)
			assert.Equal(t, tc.shown, shown)
		})
	}
}

func TestVisibleHeightHorizontal(t *testing.T) {
	r := visibleRuntime(1, `row{display:flex;width:100px;overflow:hidden} box{display:block;flex-shrink:0;width:60px;height:30px}`, func(f *Frame) {
		row := f.Root().Row()
		row.Box(Key("whole"))
		row.Box(Key("partly"))
		row.Box(Key("outside"))
	})
	for key, want := range map[string]float64{"whole": 30, "partly": 30, "outside": 0} {
		shown, height := r.VisibleHeight(key)
		assert.Equal(t, want, shown, key)
		assert.Equal(t, 30.0, height, key)
	}
}

// What slid under a pinned gutter does not show.
func TestVisibleHeightPinned(t *testing.T) {
	view := func(f *Frame) {
		rows := f.Root().VirtualList(5, 20, nil, Key("vl"))
		for i := rows.First(); i < rows.Last(); i++ {
			row := rows.Row(i)
			row.Row(Pinned(true)).Box()
			cell := []ContainerOption{}
			if i == 0 {
				cell = append(cell, Key("cell"))
			}
			row.Box(cell...)
			row.Box(Inline("width:600px"))
		}
	}
	r := visibleRuntime(1, `virtuallist{width:200px;height:100px;overflow-x:auto} vlrow{display:flex}
row,box{flex-shrink:0;width:40px;height:20px} box{display:block}`, view)
	for _, tc := range []struct{ scroll, shown float64 }{{0, 20}, {20, 20}, {40, 0}} {
		r.rt.mu.Lock()
		r.rt.setScroll(idKey(r.rt.committed.children[0].identity), layout.Size{W: tc.scroll})
		r.rt.mu.Unlock()
		r.rt.Redraw()
		r.rt.Build(view)
		shown, height := r.VisibleHeight("cell")
		assert.Equal(t, 20.0, height)
		assert.Equal(t, tc.shown, shown, "scrolled %g", tc.scroll)
	}
}

// The window and scale are those of the layout, not of a pending resize.
func TestVisibleHeightCommittedWindow(t *testing.T) {
	view := func(f *Frame) {
		c := f.Root().Column()
		c.Box(Inline("height:180.3px;flex-shrink:0"))
		c.Box(Key("field"), Inline("height:30px;flex-shrink:0"))
	}
	r := visibleRuntime(1, `box{display:block}`, view)
	r.rt.route(platformInput{Kind: "resize", Width: 200, Height: 100, Scale: 2})
	shown, _ := r.VisibleHeight("field")
	assert.Equal(t, 20.0, shown)
	r.rt.Build(view)
	shown, _ = r.VisibleHeight("field")
	assert.Zero(t, shown)
}

// Of two elements with one key, the focused one answers.
func TestVisibleHeightPrefersFocus(t *testing.T) {
	value := ""
	view := func(f *Frame) {
		root := f.Root()
		root.Column(Key("a")).Box(Key("twice"), Inline("height:10px"))
		root.Column(Key("b")).Textarea("t", &value, Key("twice"), Inline("height:30px"), RequestFocus(true))
	}
	r := visibleRuntime(1, `box{display:block}`, view)
	assert.True(t, r.FocusWithin("twice"))
	_, height := r.VisibleHeight("twice")
	assert.Equal(t, 30.0, height)
	assert.Zero(t, testing.AllocsPerRun(20, func() { r.VisibleHeight("twice") }))
}
