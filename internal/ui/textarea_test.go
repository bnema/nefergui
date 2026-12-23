package ui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"bnema.dev/nefergui/internal/edit"
	"bnema.dev/nefergui/internal/layout"
)

func enter(name string, ctrl, shift, repeat bool) platformInput {
	return platformInput{Kind: "key", Ctrl: ctrl, Shift: shift, Key: keyEvent{Name: name, Pressed: true, Ctrl: ctrl, Shift: shift, Repeat: repeat}}
}

func TestTextareaSubmit(t *testing.T) {
	for _, tc := range []struct {
		name    string
		in      platformInput
		submits int
		value   string
	}{
		{"enter", enter("Return", false, false, false), 0, "hi\n"},
		{"shift+enter", enter("Return", false, true, false), 0, "hi\n"},
		{"ctrl+return", enter("Return", true, false, false), 1, "hi"},
		{"ctrl+keypad enter", enter("KP_Enter", true, false, false), 1, "hi"},
		{"ctrl+shift+enter", enter("Return", true, true, false), 1, "hi"},
		{"ctrl+enter repeat", enter("Return", true, false, true), 0, "hi"},
		{"enter repeat", enter("Return", false, false, true), 0, "hi\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := pressRuntime(`textarea{display:block;width:100px;height:60px}`)
			value, submits := "hi", 0
			view := func(f *Frame) {
				if f.Root().Textarea("note", &value, Key("note")).Submitted() {
					submits++
				}
			}
			r.Build(view)
			r.route(key("Tab"))
			r.Build(view)
			r.route(tc.in)
			drain(t, r, view)
			assert.Equal(t, tc.submits, submits)
			assert.Equal(t, tc.value, value)
		})
	}
}

func TestTextareaSubmitNotWhileComposing(t *testing.T) {
	r := pressRuntime(`textarea{display:block;width:100px;height:60px}`)
	ime, _ := newOrderedIME(t)
	r.ime = ime
	value, submits := "hi", 0
	view := func(f *Frame) {
		if f.Root().Textarea("note", &value, Key("note")).Submitted() {
			submits++
		}
	}
	r.Build(view)
	r.route(key("Tab"))
	r.Build(view)
	r.route(platformInput{Kind: "ime-done", IME: edit.IMEBatch{Preedit: "ni", Begin: 2, End: 2}})
	r.Build(view)
	require.True(t, r.composing(r.state.focus))
	r.route(enter("Return", true, false, false))
	drain(t, r, view)
	assert.Zero(t, submits)
	assert.Equal(t, "hi", value)
}

func TestTextareaGrowsBetweenMinAndMaxHeight(t *testing.T) {
	r := textHitRuntime(t)
	value := ""
	view := func(f *Frame) {
		root := f.Root().Column()
		root.Textarea("note", &value, Key("note"), Inline("width:200px;min-height:40px;max-height:100px"), RequestFocus(value == ""))
		root.Text("below")
	}
	build := func() (area, below *layout.Result) {
		for range 2 {
			r.Redraw()
			r.Build(view)
		}
		column := r.output.Tree.Children[0]
		return column.Children[0], column.Children[1]
	}
	area, _ := build()
	assert.Equal(t, 40.0, area.Border.H)

	value = strings.Repeat("wrapped words ", 3) // no line break
	area, below := build()
	require.Greater(t, len(area.Lines), 1)
	assert.Equal(t, area.ContentSize.H, area.Border.H)
	assert.Greater(t, area.Border.H, 40.0)
	assert.Equal(t, area.Border.Y+area.Border.H, below.Border.Y)

	value = strings.Repeat("wrapped words ", 30)
	r.route(key("End")) // the caret is where the last value left it
	for range 30 {
		r.route(key("Down"))
	}
	area, below = build()
	assert.Equal(t, 100.0, area.Border.H)
	assert.Equal(t, 100.0, below.Border.Y)
	assert.Greater(t, area.ContentSize.H, 100.0)
	assert.Positive(t, area.ScrollY, "the caret is kept in view")
}

// The wheel scrolls an overflowing textarea only with an overflow style.
func TestTextareaWheel(t *testing.T) {
	for _, tc := range []struct {
		style  string
		scroll bool
	}{{"", false}, {"overflow-y:auto", true}} {
		r := textHitRuntime(t)
		value := strings.Repeat("line\n", 30)
		view := func(f *Frame) {
			f.Root().Textarea("note", &value, Key("note"), Inline("width:200px;max-height:100px;"+tc.style))
		}
		r.Build(view)
		r.route(platformInput{Kind: "axis", X: 10, Y: 10, DY: 30})
		r.Redraw()
		r.Build(view)
		assert.Equal(t, tc.scroll, r.output.Tree.Children[0].ScrollY > 0, "%q", tc.style)
	}
}

// threadList is a list with one block holding an editor, driven the way an app
// opens and closes a comment box.
type threadList struct {
	r                    *runtime
	blocks               []Block
	value                string
	focusArea, focusList bool
	submits              int
	keys                 []string
}

func newThreadList(t *testing.T) *threadList {
	h := &threadList{r: textHitRuntime(t)}
	h.build()
	return h
}

func (h *threadList) view(f *Frame) {
	for _, k := range f.Keys() {
		h.keys = append(h.keys, k.Name)
	}
	rows := f.Root().VirtualList(100, 20, nil, Key("vl"), Inline("height:200px"), Blocks(h.blocks), RequestFocus(h.focusList))
	for i := rows.First(); i < rows.Last(); i++ {
		rows.Row(i)
		for _, b := range rows.BlocksAfter(i) {
			node, _ := rows.Block(b.Key)
			if node.Textarea("comment", &h.value, Inline("height:60px"), RequestFocus(h.focusArea)).Submitted() {
				h.submits++
			}
		}
	}
	h.focusArea, h.focusList = false, false
}

func (h *threadList) build() { h.r.Redraw(); h.r.Build(h.view) }

func (h *threadList) send(in platformInput) {
	h.r.route(in)
	h.build()
	h.build()
}

func (h *threadList) open() {
	h.blocks, h.focusArea = []Block{{After: 2, Key: "thread", Estimate: 60}}, true
	h.build()
}

func (h *threadList) focused() string {
	if e := h.r.lookup(idKey(h.r.state.focus)); e != nil {
		return e.typ
	}
	return ""
}

func TestBlockEditorFocus(t *testing.T) {
	h := newThreadList(t)
	h.open() // the block and its editor are built for the first time
	require.Equal(t, "textarea", h.focused())
	h.send(platformInput{Kind: "key", Key: keyEvent{Name: "x", Text: "x", Pressed: true}})
	assert.Equal(t, "x", h.value)
	h.send(enter("Return", true, false, false))
	assert.Equal(t, 1, h.submits)

	// Removing the block drops the focus; it does not go to the list.
	h.blocks = nil
	h.build()
	h.build()
	assert.Empty(t, h.focused())

	// The app asks for it with the frame that removes the block.
	h.open()
	require.Equal(t, "textarea", h.focused())
	h.blocks, h.focusList = nil, true
	h.build()
	h.build()
	assert.Equal(t, "virtuallist", h.focused())
}

func TestBlockEditorEscape(t *testing.T) {
	for _, tc := range []struct {
		name  string
		click bool
		focus string // after Escape
	}{
		{"focus requested", false, ""},
		{"focus from a click", true, "textarea"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newThreadList(t)
			h.open()
			if tc.click {
				h.send(key("Tab")) // leave the editor, then press it
				h.r.route(platformInput{Kind: "motion", X: 10, Y: 90})
				h.r.route(platformInput{Kind: "press", X: 10, Y: 90, Button: pointerPrimary})
				h.build()
				h.send(platformInput{Kind: "release", X: 10, Y: 90, Button: pointerPrimary})
			}
			require.Equal(t, "textarea", h.focused())
			h.keys = nil
			h.send(key("escape"))
			assert.Equal(t, []string{"escape"}, h.keys)
			assert.Equal(t, tc.focus, h.focused())
		})
	}
}
