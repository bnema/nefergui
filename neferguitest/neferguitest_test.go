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

// focusModel has two keyed lists, a nested one inside a keyed column, under
// a keyed root; a column elsewhere reuses the key "box", and a layer holds a
// third list. inView is FocusWithin("b") read during the build.
type focusModel struct {
	r       *nefergui.Renderer
	request bool
	inView  bool
}

func focusView(f *nefergui.Frame, m *focusModel) {
	root := f.Root(nefergui.Key("root"), nefergui.Inline("margin:0;padding:0"))
	root.VirtualList(3, 20, nil, nefergui.Key("a"), nefergui.Inline("height:60px")).Row(0).Text("a")
	box := root.Column(nefergui.Key("box"))
	box.VirtualList(3, 20, nil, nefergui.Key("b"), nefergui.Inline("height:60px"), nefergui.RequestFocus(m.request)).Row(0).Text("b")
	root.Column(nefergui.Key("other")).Column(nefergui.Key("box")).Text("same key, elsewhere")
	layer, _ := f.Layer(nefergui.Key("layer"))
	c := layer.Column(nefergui.Inline("width:100px;height:60px"))
	c.Rect(0, 200, 100, 60)
	c.VirtualList(3, 20, nil, nefergui.Key("c"), nefergui.Inline("height:60px")).Row(0).Text("c")
	m.request = false
	m.inView = m.r.FocusWithin("b")
}

func TestFocusWithin(t *testing.T) {
	press := func(r *nefergui.Renderer, x, y float64) {
		r.Input(&nefergui.Input{Kind: nefergui.InputPointerMotion, X: x, Y: y})
		r.Input(&nefergui.Input{Kind: nefergui.InputPointerPress, X: x, Y: y, Button: btnLeft, Pressed: true})
		r.Input(&nefergui.Input{Kind: nefergui.InputPointerRelease, X: x, Y: y, Button: btnLeft})
	}
	for _, tt := range []struct {
		name    string
		act     func(r *nefergui.Renderer, m *focusModel)
		render  bool // build a frame between the act and the check
		a, b, c bool // FocusWithin("a"), ("b"), ("c")
		box     bool // FocusWithin("box"): an ancestor, its key used twice
		root    bool // FocusWithin("root"): the keyed root
		layer   bool // FocusWithin("layer")
		inView  bool // FocusWithin("b") during the last build
	}{
		{"nothing focused", func(*nefergui.Renderer, *focusModel) {}, false, false, false, false, false, false, false, false},
		{"Tab counts before the next build", func(r *nefergui.Renderer, _ *focusModel) { key(r, keyTab, "") }, false, true, false, false, false, true, false, false},
		{"two Tabs reach the nested list and its parents", func(r *nefergui.Renderer, _ *focusModel) {
			key(r, keyTab, "")
			key(r, keyTab, "")
		}, false, false, true, false, true, true, false, false},
		{"a press counts before the next build", func(r *nefergui.Renderer, _ *focusModel) { press(r, 10, 70) }, false, false, true, false, true, true, false, false},
		{"a list in a layer, a child of the root", func(r *nefergui.Renderer, _ *focusModel) { press(r, 10, 210) }, false, false, false, true, false, true, true, false},
		{"a RequestFocus counts once committed, and in the next view", func(_ *nefergui.Renderer, m *focusModel) { m.request = true }, true, false, true, false, true, true, false, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, err := neferguitest.NewRenderer(nefergui.RendererConfig{})
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, r.Close()) })
			r.Resize(400, 300, 1)
			m := &focusModel{r: r}
			var out nefergui.Output
			settle := func() {
				for range 10 {
					ok, err := r.Render(&out, m, focusView)
					require.NoError(t, err)
					if !ok {
						return
					}
				}
				t.Fatal("the view did not settle")
			}
			settle()
			tt.act(r, m)
			if tt.render {
				r.Invalidate()
				ok, err := r.Render(&out, m, focusView)
				require.NoError(t, err)
				require.True(t, ok)
				require.False(t, m.inView, "RequestFocus is pending during the requesting build")
				require.True(t, r.FocusWithin("b"), "RequestFocus applies at commit")
				settle()
			}
			require.Equal(t, tt.a, r.FocusWithin("a"), "a")
			require.Equal(t, tt.b, r.FocusWithin("b"), "b")
			require.Equal(t, tt.c, r.FocusWithin("c"), "c")
			require.Equal(t, tt.box, r.FocusWithin("box"), "box")
			require.Equal(t, tt.root, r.FocusWithin("root"), "root")
			require.Equal(t, tt.layer, r.FocusWithin("layer"), "layer")
			require.Equal(t, tt.inView, m.inView, "during the build")
			require.False(t, r.FocusWithin("missing"), "missing")
			require.False(t, r.FocusWithin(""), "the empty key")
			require.NoError(t, r.Close())
			require.False(t, r.FocusWithin("root"), "closed")
		})
	}
}

func TestInheritedWhiteSpaceNoWrap(t *testing.T) {
	r, err := neferguitest.NewRenderer(nefergui.RendererConfig{})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, r.Close()) })
	view := func(f *nefergui.Frame, whiteSpace *string) {
		root := f.Root(nefergui.Inline("display:flex; flex-direction:column; margin:0; padding:0; white-space:" + *whiteSpace))
		root.Text("alpha beta gamma delta epsilon zeta eta theta")
	}
	nowrap, normal := "nowrap", "normal"
	_, wideHeight, err := r.Measure(&normal, view, 800)
	require.NoError(t, err)
	_, nowrapHeight, err := r.Measure(&nowrap, view, 85)
	require.NoError(t, err)
	_, wrappedHeight, err := r.Measure(&normal, view, 85)
	require.NoError(t, err)
	require.Equal(t, wideHeight, nowrapHeight, "inherited nowrap keeps the single-line height")
	require.Greater(t, wrappedHeight, nowrapHeight, "normal wraps at the same width")
}
