package text

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// sfntTable returns the bytes of a table of a single-font file, for patching.
func sfntTable(t *testing.T, data []byte, tag string) []byte {
	t.Helper()
	for i := range int(binary.BigEndian.Uint16(data[4:])) {
		record := data[12+16*i:]
		if string(record[:4]) == tag {
			from := binary.BigEndian.Uint32(record[8:])
			return data[from : from+binary.BigEndian.Uint32(record[12:])]
		}
	}
	t.Fatalf("no %s table", tag)
	return nil
}

// A cell has the same size whether its face was only mapped for drawing or is
// fully loaded for shaping.
func TestCellMetricsSurviveFullLoad(t *testing.T) {
	fixture, err := os.ReadFile(filepath.Join(fixtureDir, "NotoSans-Regular.ttf"))
	require.NoError(t, err)
	for _, tc := range []struct {
		name string
		typo bool // USE_TYPO_METRICS
	}{{"typo metrics", true}, {"hhea metrics", false}} {
		t.Run(tc.name, func(t *testing.T) {
			data := append([]byte(nil), fixture...)
			// Make hhea disagree with the typo metrics, as in Adwaita Mono.
			hhea := sfntTable(t, data, "hhea")
			for i, v := range []int16{900, -250, 130} { // ascender, descender, line gap
				binary.BigEndian.PutUint16(hhea[4+2*i:], uint16(v))
			}
			if !tc.typo {
				sfntTable(t, data, "OS/2")[63] &^= 1 << 7
			}
			path := filepath.Join(t.TempDir(), "patched.ttf")
			require.NoError(t, os.WriteFile(path, data, 0o600))
			face := &Face{Family: "Noto Sans", catalog: &Catalog{source: SystemSource{}}, path: path}
			require.True(t, face.rasterReady())
			require.Nil(t, face.Shape, "the face is only mapped")
			sizes := []float64{9, 13, 16, 17.5, 32}
			metrics := func() (out []CellMetrics) {
				// A new font each time: it caches its metrics.
				font := &CellFont{catalog: &Catalog{Faces: []*Face{face}}, requests: [4]Request{{Families: []string{"Noto Sans"}, Weight: 400}}}
				for _, size := range sizes {
					out = append(out, font.Metrics(size))
				}
				return out
			}
			before := metrics()
			require.True(t, face.ready())
			assert.Equal(t, before, metrics())
		})
	}
}
