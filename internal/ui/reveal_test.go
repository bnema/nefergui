package ui

import "testing"

func TestRevealOffset(t *testing.T) {
	for _, tc := range []struct {
		name                                string
		offset, view, start, end, max, want float64
	}{
		{"inside", 50, 100, 60, 80, 400, 50},
		{"above", 50, 100, 20, 40, 400, 20},
		{"below", 50, 100, 160, 180, 400, 80},
		{"partly below", 50, 100, 140, 160, 400, 60},
		{"larger than viewport aligns start", 50, 100, 120, 300, 400, 200},
		{"larger and above aligns start", 50, 100, 10, 300, 400, 10},
		{"clamped to max", 0, 100, 480, 500, 350, 350},
		{"clamped to zero", 50, 100, -10, 10, 400, 0},
		{"negative max", 0, 100, 150, 160, 0, 0},
	} {
		if got := revealOffset(tc.offset, tc.view, tc.start, tc.end, tc.max); got != tc.want {
			t.Errorf("%s: got %g, want %g", tc.name, got, tc.want)
		}
	}
}
