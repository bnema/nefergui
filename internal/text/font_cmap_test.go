package text

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// TestLazySkipsFacesTheCmapRulesOut checks that a named face behind a loaded
// one lacking the glyph is not loaded when its cmap lacks it too: ▾ is in
// none of the sans-serif faces, so only Noto Sans and Noto Sans Symbols 2
// load, and Adwaita Sans is never read whole.
func TestLazySkipsFacesTheCmapRulesOut(t *testing.T) {
	src, _ := fixtureSource(t)
	c, err := Load(src)
	require.NoError(t, err)
	l, err := NewEngine(c).Measure("▾", Request{Families: []string{"sans-serif"}, Size: 16}, 0)
	require.NoError(t, err)
	run := l.Lines[0].Runs[0]
	assert.Equal(t, "Noto Sans Symbols 2", run.Face.Family)
	assert.False(t, run.Glyphs[0].Missing)
	loaded := map[string]bool{}
	for _, f := range c.Faces {
		loaded[f.Family] = f.Shape != nil
	}
	assert.Equal(t, map[string]bool{"Adwaita Sans": false, "IBM Plex Sans JP": false, "Noto Sans": true, "Noto Sans Arabic": false, "Noto Sans Devanagari": false, "Noto Sans Symbols 2": true}, loaded)
}

// TestCmapLacksMatchesFaceCovers checks that the cmap probe answers as the
// loaded face does, for each fixture font, on text of several scripts,
// format characters and a variation selector.
func TestCmapLacksMatchesFaceCovers(t *testing.T) {
	fonts, err := filepath.Glob(filepath.Join(fixtureDir, "*.ttf"))
	require.NoError(t, err)
	clusters := []string{"A", "é", "▾", "→", "日", "س", "क", "😀", "a\u200db", "✓\ufe0f", "\U0001F600\U0001F3FD"}
	for _, path := range fonts {
		t.Run(filepath.Base(path), func(t *testing.T) {
			src := NewMockLazySource(t)
			src.EXPECT().Open(mock.Anything).RunAndReturn(func(string) (io.ReadCloser, error) { return os.Open(path) })
			probe := &Face{catalog: &Catalog{source: src}, path: path}
			loaded := &Face{catalog: &Catalog{source: src}, path: path}
			require.True(t, loaded.ready())
			for _, s := range clusters {
				cluster := []rune(s)
				assert.Equal(t, !faceCovers(loaded, cluster), probe.cmapLacks(cluster), "cluster %q", s)
			}
			assert.False(t, loaded.cmapLacks([]rune("▾")), "a loaded face answers with faceCovers")
		})
	}
}

// TestCmapLacksReadsAnyReader checks the probe on a source that serves bytes,
// not files, and that an unreadable cmap leaves the decision to the load.
func TestCmapLacksReadsAnyReader(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(fixtureDir, "NotoSans-Regular.ttf"))
	require.NoError(t, err)
	src := NewMockLazySource(t)
	src.EXPECT().Open("noto").RunAndReturn(func(string) (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(data)), nil }).Once()
	src.EXPECT().Open("broken").RunAndReturn(func(string) (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader([]byte("broken"))), nil }).Once()
	noto := &Face{catalog: &Catalog{source: src}, path: "noto"}
	assert.True(t, noto.cmapLacks([]rune("▾")))
	assert.False(t, noto.cmapLacks([]rune("A")), "the cmap is read once")
	broken := &Face{catalog: &Catalog{source: src}, path: "broken"}
	assert.False(t, broken.cmapLacks([]rune("▾")))
}

// TestCmapDroppedOnLoad checks that a probed face forgets its cmap once
// loaded: the loaded face answers coverage.
func TestCmapDroppedOnLoad(t *testing.T) {
	path := filepath.Join(fixtureDir, "NotoSans-Regular.ttf")
	src := NewMockLazySource(t)
	src.EXPECT().Open(path).RunAndReturn(func(string) (io.ReadCloser, error) { return os.Open(path) }).Twice()
	f := &Face{catalog: &Catalog{source: src}, path: path}
	require.True(t, f.cmapLacks([]rune("▾")))
	require.NotNil(t, f.cmap)
	require.True(t, f.ready())
	assert.Nil(t, f.cmap)
}

// TestCmapRejectsOversizedFile checks that a face the full load would
// refuse for its size is not ruled out by its cmap: the load decides. The
// file is sparse, so it takes no disk space.
func TestCmapRejectsOversizedFile(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(fixtureDir, "NotoSans-Regular.ttf"))
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "big.ttf")
	require.NoError(t, os.WriteFile(path, data, 0o644))
	require.NoError(t, os.Truncate(path, maxFontBytes+1))
	src := NewMockLazySource(t)
	src.EXPECT().Open(path).RunAndReturn(func(string) (io.ReadCloser, error) { return os.Open(path) }).Once()
	f := &Face{catalog: &Catalog{source: src}, path: path}
	assert.False(t, f.cmapLacks([]rune("▾")))
	assert.Nil(t, f.cmap)
}
