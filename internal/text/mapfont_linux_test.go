package text

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Only a font that is drawn from its mapping keeps it.
func TestOpenRasterUnmaps(t *testing.T) {
	for _, tc := range []struct {
		name, fixture string // no fixture: not a font
		index         int
		mapped, fails bool
	}{
		{name: "static", fixture: "NotoSans-Regular.ttf", mapped: true},
		{name: "variable", fixture: "AdwaitaSans-Regular.ttf"},
		{name: "not a font", fails: true},
		{name: "face out of range", fixture: "NotoSans-Regular.ttf", index: 1, fails: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := []byte("broken")
			if tc.fixture != "" {
				var err error
				data, err = os.ReadFile(filepath.Join(fixtureDir, tc.fixture))
				require.NoError(t, err)
			}
			path := filepath.Join(t.TempDir(), "font.ttf")
			require.NoError(t, os.WriteFile(path, data, 0o600))
			f := &Face{catalog: &Catalog{source: SystemSource{}}, path: path, index: tc.index}
			raster, err := f.openRaster()
			assert.Equal(t, tc.fails, err != nil, "error %v", err)
			assert.Equal(t, tc.mapped, raster != nil)
			maps, err := os.ReadFile("/proc/self/maps")
			require.NoError(t, err)
			assert.Equal(t, tc.mapped, strings.Contains(string(maps), path))
		})
	}
}
