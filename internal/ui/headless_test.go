//go:build linux

package ui

import (
	"os"
	"testing"

	"bnema.dev/nefergui/internal/text"
	"github.com/stretchr/testify/require"
)

func TestHeadlessRendererExportsSizeOnly(t *testing.T) {
	noto, err := os.ReadFile("../../neferguitest/NotoSans-Regular.ttf")
	require.NoError(t, err)
	r, err := NewHeadlessRenderer(RendererConfig{}, text.MemorySource{"NotoSans-Regular.ttf": noto})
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
	require.Equal(t, -1, out.ReleaseFD)
	require.Equal(t, -1, out.Acquire.FD)
	require.Equal(t, -1, out.Release.FD)
	require.False(t, out.NewBuffer)
	require.False(t, out.NewTimelines)
	require.Empty(t, out.Retired)
	require.Equal(t, []Rect{{Width: 200, Height: 100}}, out.Damage)
	require.True(t, out.InputRectsChanged)
	require.Equal(t, m.rects, out.InputRects)
	require.NoError(t, r.Released(out.Buffer))

	r.Input(&Input{Kind: InputPointerPress, X: 5, Y: 5, Button: 0x110, Pressed: true})
	r.Input(&Input{Kind: InputPointerRelease, X: 5, Y: 5, Button: 0x110})
	settled := false
	for range 10 {
		ok, err = r.Render(&out, &m, testView)
		require.NoError(t, err)
		if !ok {
			settled = true
			break
		}
	}
	require.True(t, settled, "the view settles")
	require.Equal(t, 1, m.clicks)
}
