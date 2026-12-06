//go:build linux

package neferguitest_test

import (
	"testing"

	"bnema.dev/nefergui"
	"bnema.dev/nefergui/neferguitest"
	"github.com/stretchr/testify/require"
)

const (
	keyTab    = 0xff09
	keyDown   = 0xff54
	keyReturn = 0xff0d
	btnLeft   = 0x110
)

// listModel is an app-like view: a VirtualList of pressable rows, then an Input.
type listModel struct {
	sel       nefergui.IndexSelection
	query     string
	focused   bool  // Rows.Focused in the last frame
	activated []int // rows activated by Enter
	clicked   []int // rows whose Pressable activated
}

func listView(f *nefergui.Frame, m *listModel) {
	root := f.Root(nefergui.Inline("margin:0;padding:0"))
	rows := root.VirtualList(100, 20, &m.sel, nefergui.Inline("height:200px"))
	m.focused = rows.Focused()
	if i, ok := rows.Activated(); ok {
		m.activated = append(m.activated, i)
	}
	for i := rows.First(); i < rows.Last(); i++ {
		p, ev := rows.Row(i).Pressable(nefergui.Inline("height:20px"))
		p.Text("row")
		if ev.Activated() {
			m.clicked = append(m.clicked, i)
		}
	}
	root.Input("Search", &m.query)
}

func newList(t *testing.T) (*nefergui.Renderer, *listModel, func()) {
	t.Helper()
	r, err := neferguitest.NewRenderer(nefergui.RendererConfig{})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, r.Close()) })
	r.Resize(400, 300, 1)
	m := &listModel{}
	var out nefergui.Output
	settle := func() {
		t.Helper()
		for range 10 {
			ok, err := r.Render(&out, m, listView)
			require.NoError(t, err)
			if !ok {
				return
			}
			require.Zero(t, out.PlaneCount, "a headless frame has no planes")
		}
		t.Fatal("the view did not settle")
	}
	settle()
	return r, m, settle
}

func key(r *nefergui.Renderer, sym uint32, text string) {
	in := nefergui.Input{Kind: nefergui.InputKey, Keysym: sym, Pressed: true}
	if text != "" {
		in.Text = []byte(text)
	}
	r.Input(&in)
	in.Pressed, in.Text = false, nil
	r.Input(&in)
}

func TestKeyboardFocusAndActivation(t *testing.T) {
	r, m, settle := newList(t)
	require.False(t, m.focused)

	key(r, keyTab, "")
	settle()
	require.True(t, m.focused, "Tab focuses the list")

	key(r, keyDown, "")
	settle()
	key(r, keyDown, "")
	settle()
	lead, ok := m.sel.Lead()
	require.True(t, ok)
	require.Equal(t, 1, lead, "two Downs from no selection select row 1")
	key(r, keyReturn, "")
	settle()
	require.Equal(t, []int{1}, m.activated)
	require.True(t, m.focused)

	key(r, keyTab, "")
	settle()
	require.False(t, m.focused, "the second Tab leaves the list")
	key(r, 'h', "h")
	key(r, 'i', "i")
	settle()
	require.Equal(t, "hi", m.query, "typed text reaches the Input")
}

func TestPointerHitsRow(t *testing.T) {
	r, m, settle := newList(t)
	x, y := 50.0, 3*20+10.0 // middle of row 3
	r.Input(&nefergui.Input{Kind: nefergui.InputPointerMotion, X: x, Y: y})
	r.Input(&nefergui.Input{Kind: nefergui.InputPointerPress, X: x, Y: y, Button: btnLeft, Pressed: true})
	r.Input(&nefergui.Input{Kind: nefergui.InputPointerRelease, X: x, Y: y, Button: btnLeft})
	settle()
	require.Equal(t, []int{3}, m.clicked, "only the row under the pointer activates")
}
