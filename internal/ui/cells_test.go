package ui

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"bnema.dev/nefergui/internal/text"
)

func TestCellsArea(t *testing.T) {
	styles := filepath.Join(t.TempDir(), "app.css")
	if err := os.WriteFile(styles, []byte(`app { padding: 10px; } cells { height: 100px; font-family: "Noto Sans"; font-size: 16px; }`), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := NewHeadlessRenderer(RendererConfig{Styles: styles}, text.DirectorySource("../../testdata/fonts"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	for _, scale := range []float64{1, 1.25, 2} {
		r.Resize(320, 200, scale)
		var area CellArea
		grid := CellGrid{Cols: 1, Rows: 1, Cells: []Cell{{Rune: 'x'}}}
		var out Output
		for range 2 { // the first frame has no committed layout to measure
			r.Invalidate()
			if ok, err := r.Render(&out, &grid, func(f *Frame, g *CellGrid) { area = f.Root().Cells(g) }); err != nil || !ok {
				t.Fatalf("scale %v: render = %v, %v", scale, ok, err)
			}
			_ = r.Released(out.Buffer)
		}
		// The grid starts on a whole physical pixel.
		if want := math.Round(10*scale) / scale; area.X != want || area.Y != want {
			t.Errorf("scale %v: origin = %v,%v, want %v", scale, area.X, area.Y, want)
		}
		if want := int(300 / area.Width); area.Cols != want || area.Rows != int(100/area.Height) {
			t.Errorf("scale %v: %dx%d cells of %vx%v, want %d columns", scale, area.Cols, area.Rows, area.Width, area.Height, want)
		}
		if col, row := area.At(area.X+area.Width*2.5, area.Y+area.Height*1.5); col != 2 || row != 1 {
			t.Errorf("scale %v: At = %d,%d, want 2,1", scale, col, row)
		}
		if col, row := area.At(-50, 9999); col != 0 || row != area.Rows-1 {
			t.Errorf("scale %v: clamped At = %d,%d", scale, col, row)
		}
	}
}
