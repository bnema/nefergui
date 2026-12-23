package render

import (
	"bytes"
	"fmt"
	"testing"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/layout"
	"bnema.dev/nefergui/internal/presentation/vkdevice"
	"bnema.dev/nefergui/internal/text"
)

func cjkEngine(t testing.TB) *text.Engine {
	t.Helper()
	catalog, err := text.Load(text.DirectorySource("../../testdata/fonts"))
	if err != nil {
		t.Fatal(err)
	}
	return text.NewEngine(catalog)
}

// cjkGrid is a grid of distinct ideographs, starting at first.
func cjkGrid(cols, rows int, first rune) *layout.CellGrid {
	g := &layout.CellGrid{Cols: cols, Rows: rows, Cells: make([]layout.Cell, cols*rows)}
	for i := range g.Cells {
		g.Cells[i] = layout.Cell{Rune: first + rune(i), Fg: cellWhite}
	}
	return g
}

func cjkCommand(e *text.Engine, g *layout.CellGrid, id string, w, h float64) layout.Command {
	return layout.Command{Op: "cells", ID: id, Opacity: 1, Rect: layout.Rect{W: w, H: h}, Cells: &layout.CellPaint{Grid: g, Font: e.CellFont([]string{"IBM Plex Sans JP"}), Size: 14}}
}

// textCommand is ordinary text; glyphs counts what it draws.
func textCommand(t testing.TB, e *text.Engine, s string, size float64) (cmd layout.Command, glyphs int) {
	t.Helper()
	measured, err := e.Measure(s, text.Request{Families: []string{"Noto Sans"}, Size: size}, 0)
	if err != nil {
		t.Fatal(err)
	}
	cmd = layout.Command{Op: "text", Color: css.Color{A: 1}, Opacity: 1}
	for _, line := range measured.Lines {
		for _, shaped := range line.Runs {
			r := layout.Run{Face: shaped.Face, FaceID: shaped.Face.ID, Size: size}
			for _, g := range shaped.Glyphs {
				r.Glyphs = append(r.Glyphs, layout.Glyph{ID: uint32(g.ID), X: 6 + g.X, Y: 40 + g.Y})
				glyphs++
			}
			cmd.Runs = append(cmd.Runs, r)
		}
	}
	return cmd, glyphs
}

// preparedText checks that a frame draws all the glyphs of its text, and that
// its cells use at most limit atlas pages.
func preparedText(t *testing.T, p *Preparer, scale float64, want, limit int, commands ...layout.Command) {
	t.Helper()
	frame, err := p.Prepare(commands, scale, 12000, 7000)
	if err != nil {
		t.Fatal(err)
	}
	got, pages := 0, map[float32]bool{}
	for _, q := range frame.Quads {
		switch q.Op {
		case "glyph":
			got++
		case "cells":
			for _, v := range *q.Cells {
				if v.KindLayer[0] == 1 {
					pages[v.KindLayer[1]] = true
				}
			}
		}
	}
	if got != want {
		t.Fatalf("%d text glyphs, want %d", got, want)
	}
	if len(pages) > limit {
		t.Fatalf("cells use %d atlas pages, want at most %d", len(pages), limit)
	}
}

// A grid larger than the atlas never makes the text around it fail, whether it
// is new, unchanged or changed, and whether the text comes before or after it.
func TestPrepareCellsLeavesAtlasRoomForText(t *testing.T) {
	for _, tt := range []struct {
		name         string
		size, pages  int
		scale, w, h  float64
		cols, rows   int
		limit, grids int
	}{
		{"production scale 1", 1024, 4, 1, 3840, 2100, 270, 100, 3, 1},
		{"production scale 2", 1024, 4, 2, 3840, 2100, 270, 100, 3, 1},
		{"production scale 3", 1024, 4, 3, 3840, 2100, 270, 100, 3, 1},
		{"four small pages", 128, 4, 1, 800, 600, 40, 20, 3, 1},
		{"two grids", 128, 4, 1, 800, 600, 40, 20, 3, 2},
		{"two pages", 128, 2, 1, 800, 600, 40, 20, 1, 1},
		{"single page", 128, 1, 1, 800, 600, 40, 20, 1, 1}, // grids get what text leaves
	} {
		for _, before := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/text before=%v", tt.name, before), func(t *testing.T) {
				p, err := NewPreparer(tt.size, tt.pages)
				if err != nil {
					t.Fatal(err)
				}
				e := cjkEngine(t)
				var grids []layout.Command
				var first *layout.CellGrid
				for i := range tt.grids {
					g := cjkGrid(tt.cols, tt.rows, 0x4e00+rune(i*tt.cols*tt.rows))
					if first == nil {
						first = g
					}
					grids = append(grids, cjkCommand(e, g, fmt.Sprint(i), tt.w, tt.h))
				}
				frame := func(s string) {
					t.Helper()
					line, n := textCommand(t, e, s, 14)
					commands := append(append([]layout.Command{}, grids...), line)
					if before {
						commands = append([]layout.Command{line}, grids...)
					}
					preparedText(t, p, tt.scale, n, tt.limit, commands...)
				}
				frame("Ready")
				frame("Ready")
				frame("Ready?Jumps")
				// A kept glyph beside ever new ones fills the free page.
				for i := range 12 {
					frame("R" + string([]rune{'a' + rune(i), 'A' + rune(i), '0' + rune(i%10)}) + "ΔΛΞΠΣΦΨΩЖЙЛФЦЧШЩЭЮЯ"[i*2:i*2+4])
				}
				first.Cells[0].Rune = 'z'
				frame("Ready")
			})
		}
	}
}

// A glyph cached on a page grids may not use in this frame is drawn from a
// page they may use.
func TestPrepareCellsCopiesGlyphToCellPage(t *testing.T) {
	p, err := NewPreparer(40, 2) // two cell-sized masks a page, one page for grids
	if err != nil {
		t.Fatal(err)
	}
	f := cellFont(t)
	g := &layout.CellGrid{Cols: 2, Rows: 2, Cells: make([]layout.Cell, 4)}
	for i, runes := range [][4]rune{{0x2580, 0x2584}, {0x258c}, {0x258c, 0, 0x2580}} {
		want := 0
		for j, r := range runes {
			g.Cells[j] = layout.Cell{Rune: r, Fg: cellWhite}
			if r != 0 {
				want++
			}
		}
		frame, err := p.Prepare(cellCommand(f, g), 1, 8000, 8000)
		if err != nil {
			t.Fatal(err)
		}
		if got := len(instanceBounds(frame)); got != want {
			t.Fatalf("frame %d: %d glyphs, want %d", i, got, want)
		}
	}
}

// Text kept on a page that grids filled earlier keeps that page in use, while
// the grid holds the other one: new text must still find room.
func TestPrepareCellsTextAfterStaleGlyphs(t *testing.T) {
	p, err := NewPreparer(40, 2)
	if err != nil {
		t.Fatal(err)
	}
	e, f := cjkEngine(t), cellFont(t)
	boxes := func(first rune) layout.Command {
		g := &layout.CellGrid{Cols: 8, Rows: 1, Cells: make([]layout.Cell, 8)}
		for i := range g.Cells {
			g.Cells[i] = layout.Cell{Rune: first + rune(i), Fg: cellWhite}
		}
		return cellCommand(f, g)[0]
	}
	old, n := textCommand(t, e, ".", 14)
	preparedText(t, p, 1, n, 1, old)
	preparedText(t, p, 1, 0, 1, boxes(0x2580))
	grid := boxes(0x2590)
	preparedText(t, p, 1, 0, 1, grid)
	both, n := textCommand(t, e, ".W", 30)
	preparedText(t, p, 1, n+1, 1, grid, old, both)
}

// Text glyphs cached over every full page still leave room for new ones beside
// a grid.
func TestPrepareCellsTextScatteredOverFullPages(t *testing.T) {
	p, err := NewPreparer(64, 2) // four glyphs of this size a page
	if err != nil {
		t.Fatal(err)
	}
	e := cjkEngine(t)
	grid := cellCommand(cellFont(t), &layout.CellGrid{Cols: 1, Rows: 1, Cells: make([]layout.Cell, 1)})[0]
	for _, s := range []string{"ABCD", "EFGH", "AEW"} {
		line, n := textCommand(t, e, s, 30)
		preparedText(t, p, 1, n, 1, grid, line)
	}
}

// The pages a removed grid filled do not crowd out later text.
func TestPrepareCellsTextAfterRemovedGrid(t *testing.T) {
	p, err := NewPreparer(64, 2)
	if err != nil {
		t.Fatal(err)
	}
	e := cjkEngine(t)
	grid := cellCommand(cellFont(t), &layout.CellGrid{Cols: 1, Rows: 1, Cells: make([]layout.Cell, 1)})[0]
	for i, s := range []string{"ABCD", "EFGH", "AEW"} {
		line, n := textCommand(t, e, s, 30)
		commands := []layout.Command{line}
		if i == 0 {
			commands = append(commands, grid)
		}
		preparedText(t, p, 1, n, 1, commands...)
	}
}

// An unchanged grid larger than the atlas does not rasterize its refused
// characters again, and draws them once it has room.
func TestPrepareCellsFullAtlasStopsRasterizing(t *testing.T) {
	p, err := NewPreparer(128, 2)
	if err != nil {
		t.Fatal(err)
	}
	e := cjkEngine(t)
	g := cjkGrid(20, 10, 0x4e00)
	commands := []layout.Command{cjkCommand(e, g, "grid", 800, 600)}
	rasters := func() int {
		t.Helper()
		before := p.cellRasters
		preparedText(t, p, 1, 0, 1, commands...)
		return p.cellRasters - before
	}
	first := rasters()
	if held := len(instanceGlyphs(t, p, commands)); held == 0 || held >= len(g.Cells)/2 || first > held+1 {
		t.Fatalf("%d rasterized for %d drawn characters", first, held)
	}
	rasters() // the pages the first frame filled are now kept
	for i := range 5 {
		if n := rasters(); n != 0 {
			t.Fatalf("frame %d: %d characters rasterized again", i, n)
		}
	}
	// A change retries, at the cost of the one refusal.
	g.Cells[len(g.Cells)-1].Rune = 0x5000
	if n := rasters(); n > 1 {
		t.Fatalf("%d rasterized after a change", n)
	}
}

func instanceGlyphs(t *testing.T, p *Preparer, commands []layout.Command) (out [][4]float32) {
	t.Helper()
	frame, err := p.Prepare(commands, 1, 8000, 8000)
	if err != nil {
		t.Fatal(err)
	}
	instances, _ := ListInstances(frame)
	for _, v := range instances {
		if v.KindLayer[0] == 1 {
			out = append(out, v.Bounds)
		}
	}
	return out
}

// Once a grid has filled pages, text glyphs may be scattered over all of them:
// a later frame without any grid must still find room for new ones.
func TestPrepareCellsTextOnlyFrameAfterFullAtlas(t *testing.T) {
	p, err := NewPreparer(64, 2) // four glyphs of this size a page
	if err != nil {
		t.Fatal(err)
	}
	e := cjkEngine(t)
	g := &layout.CellGrid{Cols: 1, Rows: 1, Cells: []layout.Cell{{Rune: 0x2588, Fg: cellWhite}}}
	grid := cellCommand(cellFont(t), g)[0]
	for _, s := range []string{"ABCD", "EFGHI"} {
		line, n := textCommand(t, e, s, 30)
		preparedText(t, p, 1, n, 1, line, grid)
	}
	line, n := textCommand(t, e, "AEW", 30)
	preparedText(t, p, 1, n, 0, line)
}

// atlasMirror is the GPU copy of the atlas pages, kept from Frame.Uploads.
type atlasMirror map[int][]byte

// draw prepares a frame and checks that the uploads leave the mirror equal to
// the atlas, and that every glyph shows the same pixels as in a fresh preparer
// with room for everything.
func (m atlasMirror) draw(t *testing.T, p *Preparer, commands ...layout.Command) {
	t.Helper()
	frame, err := p.Prepare(commands, 1, 8000, 8000)
	if err != nil {
		t.Fatal(err)
	}
	size := p.Atlas.Size
	for _, u := range frame.Uploads {
		if m[u.Page] == nil {
			m[u.Page] = make([]byte, size*size)
		}
		for y := range u.Rect.Dy() {
			copy(m[u.Page][(u.Rect.Min.Y+y)*size+u.Rect.Min.X:], u.Bytes[y*u.Rect.Dx():(y+1)*u.Rect.Dx()])
		}
	}
	p.Submitted(frame.Uploads) // or the next frame resends whole pages
	got, _ := ListInstances(frame)
	p.Atlas.MarkAllDirty()
	for _, u := range p.Atlas.Uploads() {
		if !bytes.Equal(m[u.Page], u.Bytes) {
			t.Fatalf("the uploads do not give page %d of the atlas", u.Page)
		}
	}
	fresh, err := NewPreparer(256, 8)
	if err != nil {
		t.Fatal(err)
	}
	if frame, err = fresh.Prepare(commands, 1, 8000, 8000); err != nil {
		t.Fatal(err)
	}
	all, _ := ListInstances(frame)
	want := map[[4]float32]vkdevice.Instance{}
	for _, v := range all {
		if v.KindLayer[0] == 1 {
			want[v.Bounds] = v
		}
	}
	for _, v := range got {
		if v.KindLayer[0] != 1 {
			continue
		}
		if w, ok := want[v.Bounds]; !ok || !sameMask(p, fresh, v, w) {
			t.Fatalf("the glyph at %v shows other pixels", v.Bounds)
		}
	}
}

// A grid drawn first evicts the glyphs of an unchanged one drawn after it,
// which must not keep showing their old place.
func TestPrepareCellsGridEvictsAnotherGrid(t *testing.T) {
	p, err := NewPreparer(40, 1) // room for two cell-sized masks
	if err != nil {
		t.Fatal(err)
	}
	f := cellFont(t)
	grid := func(id string, x float64, runes ...rune) (layout.Command, *layout.CellGrid) {
		g := &layout.CellGrid{Cols: len(runes), Rows: 1}
		for _, r := range runes {
			g.Cells = append(g.Cells, layout.Cell{Rune: r, Fg: cellWhite})
		}
		cmd := cellCommand(f, g)[0]
		cmd.ID, cmd.Rect.X = id, x
		return cmd, g
	}
	first, changing := grid("first", 10, ' ', ' ')
	second, _ := grid("second", 500, 0x2580, 0x2584)
	mirror := atlasMirror{}
	mirror.draw(t, p, first, second)
	changing.Cells[0].Rune, changing.Cells[1].Rune = 0x258c, 0x2590
	mirror.draw(t, p, first, second)
	if p.Atlas.Evictions() == 0 {
		t.Fatal("the test did not evict the page")
	}
}

// Text needing more than the page grids leave it restarts the frame, once: the
// next frames keep the atlas.
func TestPrepareCellsLargeTextBesideFullGrid(t *testing.T) {
	p, err := NewPreparer(128, 4)
	if err != nil {
		t.Fatal(err)
	}
	e := cjkEngine(t)
	grid := cjkCommand(e, cjkGrid(40, 20, 0x4e00), "grid", 800, 600)
	line, n := textCommand(t, e, "ABCDEFGHIJKLMNOPQRSTUVWXYZ", 40)
	mirror := atlasMirror{}
	mirror.draw(t, p, grid)
	mirror.draw(t, p, grid, line) // restarts
	preparedText(t, p, 1, n, 3, grid, line)
	evictions := p.Atlas.Evictions()
	if evictions == 0 {
		t.Fatal("the frame did not restart")
	}
	for range 3 {
		preparedText(t, p, 1, n, 3, grid, line)
	}
	if got := p.Atlas.Evictions(); got != evictions {
		t.Fatalf("%d evictions in unchanged frames", got-evictions)
	}
}

// Text that does not fit in the atlas by itself still fails, with a grid too.
func TestPrepareCellsKeepsTextAtlasErrors(t *testing.T) {
	p, err := NewPreparer(64, 2)
	if err != nil {
		t.Fatal(err)
	}
	e := cjkEngine(t)
	line, _ := textCommand(t, e, "ABCDEFGHIJKLMNOPQRSTUVWXYZ", 30)
	grid := cjkCommand(e, cjkGrid(10, 4, 0x4e00), "grid", 800, 600)
	for _, commands := range [][]layout.Command{{line}, {grid, line}} {
		if _, err := p.Prepare(commands, 1, 8000, 8000); err == nil {
			t.Fatal("text larger than the atlas was accepted")
		}
	}
}
