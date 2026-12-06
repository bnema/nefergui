//go:build linux

package ui

import (
	"testing"

	"bnema.dev/nefergui/internal/text"
	"github.com/stretchr/testify/require"
)

func TestHeadlessRendererExportsSizeOnly(t *testing.T) {
	r, err := NewHeadlessRenderer(RendererConfig{}, text.DirectorySource("../../testdata/fonts"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, r.Close()) })
	m := testModel{rects: []Rect{{Width: 10, Height: 10}}}
	var out Output
	r.Resize(100, 50, 2)
	require.False(t, r.Pending())

	ok, err := r.Render(&out, &m, testView)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, uint64(1), out.Buffer)
	require.Equal(t, int32(200), out.Width)
	require.Equal(t, int32(100), out.Height)
	require.Zero(t, out.PlaneCount)
	require.Zero(t, out.ReleaseFD)
	require.False(t, out.NewBuffer)
	require.False(t, out.NewTimelines)
	require.Empty(t, out.Retired)
	require.Equal(t, []Rect{{Width: 200, Height: 100}}, out.Damage)
	require.True(t, out.InputRectsChanged)
	require.Equal(t, m.rects, out.InputRects)
	require.NoError(t, r.Released(out.Buffer))

	r.Input(&Input{Kind: InputPointerPress, X: 5, Y: 5, Button: 0x110, Pressed: true})
	r.Input(&Input{Kind: InputPointerRelease, X: 5, Y: 5, Button: 0x110})
	for range 3 {
		_, err = r.Render(&out, &m, testView)
		require.NoError(t, err)
	}
	require.Equal(t, 1, m.clicks)
}
