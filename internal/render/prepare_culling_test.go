package render

import (
	"math"
	"testing"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/layout"
)

func TestPrepareBoundsReservationForClippedGlyphs(t *testing.T) {
	for _, op := range []string{"text", "preedit-text"} {
		t.Run(op, func(t *testing.T) {
			cmd := glyphCommand(t, "a")
			cmd.Op = op
			run := cmd.Runs[0]
			glyph := run.Glyphs[0]
			run.Glyphs = make([]layout.Glyph, 50000)
			for i := range run.Glyphs {
				run.Glyphs[i] = glyph
				run.Glyphs[i].Y = 10000
			}
			cmd.Runs = []layout.Run{run}
			p, err := NewPreparer(256, 2)
			if err != nil {
				t.Fatal(err)
			}
			f, err := p.Prepare([]layout.Command{cmd}, 1, 100, 100)
			if err != nil {
				t.Fatal(err)
			}
			if len(f.Quads) != 0 || cap(f.Quads) > maxQuadPrealloc {
				t.Fatalf("clipped glyphs: len=%d cap=%d", len(f.Quads), cap(f.Quads))
			}
		})
	}
}

func TestPrepareGrowsBeyondReservationForVisibleQuads(t *testing.T) {
	p, err := NewPreparer(256, 2)
	if err != nil {
		t.Fatal(err)
	}
	cmds := rectCommands(maxQuadPrealloc + 100)
	f, err := p.Prepare(cmds, 1, 100, len(cmds)+1)
	if err != nil || len(f.Quads) != len(cmds) {
		t.Fatalf("visible quads: got %d want %d, error %v", len(f.Quads), len(cmds), err)
	}
}

// A single-axis scroll container clips the other axis to [-limit, +limit];
// its text must still produce glyph quads.
func TestPrepareTextInUnboundedAxisClip(t *testing.T) {
	p, err := NewPreparer(256, 2)
	if err != nil {
		t.Fatal(err)
	}
	const limit = 1 << 24
	cmds := []layout.Command{
		{Op: "clip-push", Rect: layout.Rect{X: -limit, Y: 0, W: 2 * limit, H: 50}},
		glyphCommand(t, "a"),
		{Op: "clip-pop"},
	}
	f, err := p.Prepare(cmds, 1, 100, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Quads) == 0 {
		t.Fatal("text inside an unbounded-axis clip produced no quads")
	}
}

func TestPrepareSkipsBorderWithoutWidth(t *testing.T) {
	p, err := NewPreparer(256, 2)
	if err != nil {
		t.Fatal(err)
	}
	radii := [4]float64{4, 4, 4, 4}
	color := css.Color{A: 1}
	cmds := []layout.Command{
		{Op: "border", Rect: layout.Rect{W: 20, H: 10}, Radii: radii, Color: color, Opacity: 1},
		{Op: "border", Rect: layout.Rect{W: 20, H: 10}, Radii: radii, Color: color, Opacity: 1, Widths: layout.Edges{Top: math.NaN()}},
		{Op: "border", Rect: layout.Rect{W: 20, H: 10}, Radii: radii, Color: color, Opacity: 1, Widths: layout.Edges{Bottom: 1}},
	}
	f, err := p.Prepare(cmds, 1, 100, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Quads) != 1 || f.Quads[0].Op != "border" || f.Quads[0].Widths.Bottom != 1 {
		t.Fatalf("quads: %+v", f.Quads)
	}
}
