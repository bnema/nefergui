package ui

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"bnema.dev/nefergui/internal/text"
	"github.com/stretchr/testify/require"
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

// cellsHarness renders a grid filling the surface and never invalidates.
type cellsHarness struct {
	r      *Renderer
	out    Output
	grid   CellGrid
	area   CellArea
	builds int
}

func newCellsHarness(t *testing.T) *cellsHarness {
	t.Helper()
	styles := filepath.Join(t.TempDir(), "app.css")
	require.NoError(t, os.WriteFile(styles, []byte(`app { display: flex; flex-direction: column; height: 100%; } cells { flex-grow: 1; font-family: "Noto Sans"; font-size: 16px; }`), 0o600))
	r, err := NewHeadlessRenderer(RendererConfig{Styles: styles}, text.DirectorySource("../../testdata/fonts"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = r.Close() })
	return &cellsHarness{r: r, grid: CellGrid{Cols: 1, Rows: 1, Cells: []Cell{{Rune: 'x'}}}}
}

func (h *cellsHarness) render(t *testing.T) bool {
	t.Helper()
	ok, err := h.r.Render(&h.out, &h.grid, func(f *Frame, g *CellGrid) {
		h.builds++
		h.area = f.Root().Cells(g)
	})
	require.NoError(t, err)
	if ok {
		require.NoError(t, h.r.Released(h.out.Buffer))
	}
	return ok
}

// follow renders the frame the last one asked for without any input.
func (h *cellsHarness) follow(t *testing.T) {
	t.Helper()
	deadline, ok := h.r.Deadline()
	require.True(t, ok, "no further frame scheduled")
	require.False(t, deadline.After(time.Now()), "the further frame is not immediate")
	require.True(t, h.render(t))
}

// fits reports the columns and rows of a surface filled by the grid.
func (h *cellsHarness) fits(width, height float64) (cols, rows int) {
	return int(width / h.area.Width), int(height / h.area.Height)
}

func TestCellsAreaAfterFirstFrame(t *testing.T) {
	h := newCellsHarness(t)
	h.r.Resize(320, 200, 1)
	require.True(t, h.render(t))
	require.Zero(t, h.area.Cols)
	h.follow(t)
	cols, rows := h.fits(320, 200)
	require.Equal(t, [2]int{cols, rows}, [2]int{h.area.Cols, h.area.Rows})
}

func TestCellsAreaAfterResize(t *testing.T) {
	for _, scale := range []float64{1, 2} {
		h := newCellsHarness(t)
		h.r.Resize(320, 200, 1)
		require.True(t, h.render(t))
		h.follow(t)
		h.r.Resize(640, 400, scale)
		require.True(t, h.render(t))
		h.follow(t)
		cols, rows := h.fits(640, 400)
		require.Equal(t, [2]int{cols, rows}, [2]int{h.area.Cols, h.area.Rows}, "scale %v", scale)
	}
}

func TestCellsAreaSettles(t *testing.T) {
	h := newCellsHarness(t)
	h.r.Resize(320, 200, 1)
	require.True(t, h.render(t))
	h.follow(t)
	for _, size := range [][2]int{{640, 400}, {100, 5}} { // the last one fits no row
		h.r.Resize(size[0], size[1], 1)
		require.True(t, h.render(t))
		h.follow(t)
		builds := h.builds
		_, ok := h.r.Deadline()
		require.False(t, ok, "%v: a further frame is scheduled", size)
		require.False(t, h.render(t))
		require.Equal(t, builds, h.builds)
	}
}
