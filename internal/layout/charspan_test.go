package layout

import (
	"testing"

	"bnema.dev/nefergui/internal/css"
	"bnema.dev/nefergui/internal/text"
	"github.com/go-text/typesetting/di"
)

func TestCharSpan(t *testing.T) {
	line := func(s string) *Result { return hitResult(oneLine(monoRun(s, 0, 0, 10))) }
	// "e" + combining acute share one glyph cluster.
	marked := hitResult(oneLine(text.Run{Start: 0, End: 3, Advance: 20, Glyphs: []text.Glyph{
		{X: 0, Advance: 10, Cluster: 0},
		{X: 10, Advance: 10, Cluster: 2},
	}}))
	rtlLine := oneLine(text.Run{Start: 0, End: 3, Advance: 30, Direction: di.DirectionRTL, Glyphs: []text.Glyph{
		{X: 0, Advance: 10, Cluster: 2},
		{X: 10, Advance: 10, Cluster: 1},
		{X: 20, Advance: 10, Cluster: 0},
	}})
	rtlLine.Direction = di.DirectionRTL
	rtl := hitResult(rtlLine)
	// The content box starts at x 10.
	for _, tc := range []struct {
		name        string
		r           *Result
		s           string
		offset      int
		left, right float64
	}{
		{"empty text", hitResult(), "", 0, 10, 10},
		{"start", line("abcd"), "abcd", 0, 10, 20},
		{"negative", line("abcd"), "abcd", -1, 10, 20},
		{"middle", line("abcd"), "abcd", 2, 30, 40},
		{"end", line("abcd"), "abcd", 4, 50, 50},
		{"past the end", line("abcd"), "abcd", 99, 50, 50},
		{"multi-byte", line("héllo"), "héllo", 1, 20, 30},
		{"inside a rune", line("héllo"), "héllo", 2, 20, 30},
		{"after multi-byte", line("héllo"), "héllo", 3, 30, 40},
		{"combining base", marked, "e\u0301x", 0, 10, 20},
		{"combining mark", marked, "e\u0301x", 1, 10, 20},
		{"after combining mark", marked, "e\u0301x", 3, 20, 30},
		{"RTL start", rtl, "אבג", 0, 30, 40},
		{"RTL last", rtl, "אבג", 4, 10, 20},
		{"RTL end", rtl, "אבג", 6, 10, 10},
	} {
		t.Run(tc.name, func(t *testing.T) {
			left, right := CharSpan(tc.r, tc.s, css.KeywordLeft, tc.offset)
			if left != tc.left || right != tc.right {
				t.Errorf("got %v %v, want %v %v", left, right, tc.left, tc.right)
			}
		})
	}
}
