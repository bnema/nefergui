package ui

import (
	"testing"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/text"
	"github.com/stretchr/testify/require"
)

const textWidthSheet = `
text{flex-shrink:0;white-space:nowrap}
column{font-size:18px;letter-spacing:1px}
.big{font-size:31px}
.bold{font-weight:bold}
.mono{font-family:monospace}
.boxed{padding:7px;margin:3px;border:2px solid #000}
.narrow{width:10px}
.hidden{display:none}
column.wide text{letter-spacing:3px}
vlrow:checked text{font-size:27px;font-weight:bold}
`

func textWidthRuntime(t *testing.T) *runtime {
	t.Helper()
	catalog, err := text.Load(text.DirectorySource("../../testdata/fonts"))
	require.NoError(t, err)
	r := newRuntime()
	r.width, r.height, r.scale = 800, 600, 1
	r.setTextEngine(text.NewEngine(catalog))
	r.styles = css.Compile(css.UA(), css.Parse(textWidthSheet))
	return r
}

func TestTextWidthMatchesLayout(t *testing.T) {
	for _, tc := range []struct {
		name, text, parent string
		options            []ContainerOption
	}{
		{"inherited", "Hello, world", "", nil},
		{"size", "Hello, world", "", []ContainerOption{Class("big")}},
		{"bold", "Hello, world", "", []ContainerOption{Class("bold"), Key("k")}},
		{"monospace", "iiii WWWW", "", []ContainerOption{Class("mono")}},
		{"multi-byte", "héllo — 日本語 e\u0301", "", nil},
		{"inline", "Hello, world", "", []ContainerOption{Inline("font-size:11px")}},
		{"box not counted", "Hello, world", "", []ContainerOption{Class("boxed")}},
		{"descendant rule", "Hello, world", "wide", nil},
		{"lines", "a\nlonger line", "", []ContainerOption{Inline("white-space:normal")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := textWidthRuntime(t)
			var got float64
			r.Build(func(f *Frame) {
				column := f.Root().Column(Class(tc.parent)).Row()
				got = column.TextWidth(tc.text, tc.options...)
				column.Text(tc.text, tc.options...)
			})
			n := r.output.Tree.Children[0].Children[0].Children[0]
			require.Positive(t, got)
			require.Equal(t, n.ContentSize.W, got)
		})
	}
}

func TestTextWidthIgnoresWidthLimits(t *testing.T) {
	r := textWidthRuntime(t)
	var plain, narrow float64
	r.Build(func(f *Frame) {
		row := f.Root().Row()
		plain, narrow = row.TextWidth("Hello, world"), row.TextWidth("Hello, world", Class("narrow"))
	})
	require.Greater(t, plain, 10.0)
	require.Equal(t, plain, narrow)
}

// A row is checked after it is styled; its texts use the checked style.
func TestTextWidthCheckedRow(t *testing.T) {
	r := textWidthRuntime(t)
	sel := &IndexSelection{}
	sel.Set(0)
	var got, plain float64
	r.Build(func(f *Frame) {
		rows := f.Root().VirtualList(2, 40, sel)
		for i := rows.First(); i < rows.Last(); i++ {
			row := rows.Row(i).Row()
			if i == 0 {
				got = row.TextWidth("checked")
			} else {
				plain = row.TextWidth("checked")
			}
			row.Text("checked")
		}
	})
	n := r.output.Tree.Children[0].Children[0].Children[1].Children[0].Children[0]
	require.Equal(t, n.ContentSize.W, got)
	require.Greater(t, got, plain)
}

func TestTextWidthAddsNothing(t *testing.T) {
	r := textWidthRuntime(t)
	measure := false
	var zero []float64
	var stale Node
	view := func(f *Frame) {
		root := f.Root()
		if measure {
			zero = []float64{root.TextWidth(""), root.TextWidth("x", Class("hidden")), stale.TextWidth("x"), Node{}.TextWidth("x")}
			root.TextWidth("before", Class("big"), Key("a"))
		}
		root.Text("a")
		if measure {
			root.TextWidth("between", Key("b"))
		}
		root.Button("b", Key("b"))
		stale = root
	}
	r.Build(view)
	ids := func() (out []string) {
		for _, c := range r.committed.children {
			out = append(out, idKey(c.identity))
		}
		return out
	}
	before := ids()
	measure = true
	r.Redraw()
	r.Build(view)
	require.Equal(t, before, ids())
	require.Equal(t, []float64{0, 0, 0, 0}, zero)
}

func TestTextWidthRepeatedAllocs(t *testing.T) {
	r := textWidthRuntime(t)
	allocs := -1.0
	r.Build(func(f *Frame) {
		row := f.Root().Column().Row()
		row.TextWidth("Hello, world", Class("bold"))
		allocs = testing.AllocsPerRun(20, func() { row.TextWidth("Hello, world", Class("bold")) })
	})
	if !raceEnabled {
		require.Zero(t, allocs)
	}
}
