package layout

import (
	"testing"
	"unicode/utf8"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/text"
	"github.com/go-text/typesetting/di"
)

// monoRun lays s out as one LTR run, one glyph per rune, w pixels each,
// starting at rune start and line x.
func monoRun(s string, start int, x, w float64) text.Run {
	run := text.Run{Start: start, End: start + utf8.RuneCountInString(s), X: x}
	for i := range utf8.RuneCountInString(s) {
		run.Glyphs = append(run.Glyphs, text.Glyph{X: x + float64(i)*w, Advance: w, Cluster: start + i})
	}
	run.Advance = float64(len(run.Glyphs)) * w
	return run
}

func hitResult(lines ...text.Line) *Result {
	return &Result{Content: Rect{X: 10, Y: 20, W: 200, H: 100}, Lines: lines}
}

func oneLine(runs ...text.Run) text.Line {
	w := 0.0
	for _, r := range runs {
		w += r.Advance
	}
	return text.Line{Runs: runs, Width: w, Height: 20}
}

type textHit struct {
	x, y        float64
	cell, caret int
	inside      bool
}

func checkHits(t *testing.T, r *Result, s string, align css.Keyword, hits []textHit) {
	t.Helper()
	for _, h := range hits {
		cell, caret, inside := HitText(r, s, align, h.x, h.y)
		if cell != h.cell || caret != h.caret || inside != h.inside {
			t.Errorf("%q at %v,%v: got %d %d %v, want %d %d %v", s, h.x, h.y, cell, caret, inside, h.cell, h.caret, h.inside)
		}
	}
}

func TestHitTextMonospace(t *testing.T) {
	s := "abcd"
	r := hitResult(oneLine(monoRun(s, 0, 0, 10)))
	checkHits(t, r, s, css.KeywordStart, []textHit{
		{10, 25, 0, 0, true},   // left edge of a
		{14, 25, 0, 0, true},   // before the midpoint
		{15, 25, 0, 1, true},   // midpoint rounds up
		{29.9, 25, 1, 2, true}, // end of b
		{49, 25, 3, 4, true},
		{5, 25, 0, 0, false},  // left of the line
		{60, 25, 4, 4, false}, // right of the line
		{20, 0, 1, 1, true},   // above clamps to the first line
		{20, 500, 1, 1, true}, // below clamps to the last line
	})
}

func TestHitTextWrappedLines(t *testing.T) {
	s := "ab cd"
	r := hitResult(oneLine(monoRun("ab ", 0, 0, 10)), oneLine(monoRun("cd", 3, 0, 10)))
	checkHits(t, r, s, css.KeywordStart, []textHit{
		{15, 25, 0, 1, true},
		{15, 45, 3, 4, true},
		{5, 45, 3, 3, false},  // left of line 2: its start
		{50, 45, 5, 5, false}, // right of line 2: its end
		{50, 25, 3, 3, false}, // right of line 1: its end
	})
}

func TestHitTextScrollAndCenter(t *testing.T) {
	s := "abcd"
	r := hitResult(oneLine(monoRun(s, 0, 0, 10)))
	r.ScrollX = 5
	checkHits(t, r, s, css.KeywordStart, []textHit{{5, 25, 0, 0, true}, {15, 25, 1, 1, true}})
	r.ScrollX = 0
	// Center: (200-40)/2 = 80, so the line starts at 90.
	checkHits(t, r, s, css.KeywordCenter, []textHit{{89, 25, 0, 0, false}, {95, 25, 0, 1, true}, {125, 25, 3, 4, true}})
}

func TestHitTextLigatureSplitsEvenly(t *testing.T) {
	s := "a=>b"
	run := text.Run{Start: 0, End: 4, Advance: 40, Glyphs: []text.Glyph{
		{X: 0, Advance: 10, Cluster: 0},
		{X: 10, Advance: 20, Cluster: 1}, // "=>" ligature
		{X: 30, Advance: 10, Cluster: 3},
	}}
	r := hitResult(oneLine(run))
	checkHits(t, r, s, css.KeywordStart, []textHit{
		{22, 25, 1, 1, true}, // first half of "=": caret before it
		{27, 25, 1, 2, true}, // second half of "=": caret between = and >
		{32, 25, 2, 2, true}, // first half of ">"
		{38, 25, 2, 3, true},
	})
}

func TestHitTextCombiningMarks(t *testing.T) {
	s := "éx" // e + combining acute, x
	run := text.Run{Start: 0, End: 3, Advance: 20, Glyphs: []text.Glyph{
		{X: 0, Advance: 10, Cluster: 0},
		{X: 10, Advance: 10, Cluster: 2},
	}}
	r := hitResult(oneLine(run))
	checkHits(t, r, s, css.KeywordStart, []textHit{
		{12, 25, 0, 0, true},
		{16, 25, 0, 3, true}, // never between e and its mark
		{22, 25, 3, 3, true},
	})
}

func TestHitTextRTL(t *testing.T) {
	s := "אבג" // 3 runes, 2 bytes each, drawn right to left
	run := text.Run{Direction: di.DirectionRTL, Start: 0, End: 3, Advance: 30, Glyphs: []text.Glyph{
		{X: 0, Advance: 10, Cluster: 2},
		{X: 10, Advance: 10, Cluster: 1},
		{X: 20, Advance: 10, Cluster: 0},
	}}
	line := oneLine(run)
	line.Direction = di.DirectionRTL
	r := hitResult(line)
	r.Content.W = 30
	checkHits(t, r, s, css.KeywordStart, []textHit{
		{12, 25, 4, 6, true},  // left half of ג: caret after it (logical end)
		{18, 25, 4, 4, true},  // right half of ג
		{38, 25, 0, 0, true},  // right half of א: caret at the start
		{5, 25, 6, 6, false},  // left of an RTL line: its end
		{45, 25, 0, 0, false}, // right of an RTL line: its start
	})
}

func TestAllocHitText(t *testing.T) {
	s := "a=>b é xyz"
	r := hitResult(oneLine(monoRun(s, 0, 0, 10)))
	n := testing.AllocsPerRun(100, func() {
		HitText(r, s, css.KeywordCenter, 75, 25)
	})
	if n != 0 {
		t.Fatalf("HitText allocations: %v", n)
	}
}

func TestHitTextZeroWidthCluster(t *testing.T) {
	s := "a\u200bb" // a, zero-width space, b
	run := text.Run{Start: 0, End: 3, Advance: 20, Glyphs: []text.Glyph{
		{X: 0, Advance: 8, Cluster: 0},
		{X: 10, Advance: 0, Cluster: 1}, // after a 2 px gap
		{X: 10, Advance: 10, Cluster: 2},
	}}
	r := hitResult(oneLine(run)) // the line starts at x = 10
	// x = 19 is in the gap: the zero-width cluster is the first that ends
	// past x, and must give its start, not a NaN index.
	checkHits(t, r, s, css.KeywordStart, []textHit{{19, 25, 1, 1, true}, {22, 25, 4, 4, true}})
}

func TestHitTextWrappedLineEndsBeforeItsBreak(t *testing.T) {
	s := "ab\ncd"
	first := monoRun("ab", 0, 0, 10)
	first.End = 3 // the run takes the line break
	r := hitResult(oneLine(first), oneLine(monoRun("cd", 3, 0, 10)))
	checkHits(t, r, s, css.KeywordStart, []textHit{
		{100, 25, 2, 2, false}, // right of line 1: before "\n"
		{100, 45, 5, 5, false},
	})
}

func TestHitTextGraphemeApproximation(t *testing.T) {
	// A flag (two regional indicators) and a thumbs-up with a skin tone,
	// each shaped as one 20 px glyph: one base each.
	s := "\U0001F1EB\U0001F1F7\U0001F44D\U0001F3FD"
	run := text.Run{Start: 0, End: 4, Advance: 40, Glyphs: []text.Glyph{
		{X: 0, Advance: 20, Cluster: 0},
		{X: 20, Advance: 20, Cluster: 2},
	}}
	r := hitResult(oneLine(run))
	checkHits(t, r, s, css.KeywordStart, []textHit{
		{28, 25, 0, 8, true},  // right half of the flag: after both indicators
		{48, 25, 8, 16, true}, // right half of the thumb: after its modifier
	})
}
