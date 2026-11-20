package ui

import (
	"slices"
	"testing"
)

func selected(s *Selection) []string {
	out := slices.Collect(s.All())
	slices.Sort(out)
	return out
}

func indexRanges(s *IndexSelection) [][2]int {
	var out [][2]int
	for lo, hi := range s.Ranges() {
		out = append(out, [2]int{lo, hi})
	}
	return out
}

func TestSelectionOps(t *testing.T) {
	order := []string{"a", "b", "c", "d", "e"}
	for _, tc := range []struct {
		name     string
		multiple bool
		ops      func(s *Selection)
		want     []string
		anchor   string
		lead     string
	}{
		{"set", false, func(s *Selection) { s.Set("a"); s.Set("c") }, []string{"c"}, "c", "c"},
		{"single toggle is set", false, func(s *Selection) { s.Set("a"); s.Toggle("b"); s.Toggle("b") }, []string{"b"}, "b", "b"},
		{"single range is set", false, func(s *Selection) { s.Set("a"); s.selectRange(order, 0, 3) }, []string{"d"}, "d", "d"},
		{"toggle", true, func(s *Selection) { s.Set("a"); s.Toggle("c"); s.Toggle("e"); s.Toggle("a") }, []string{"c", "e"}, "a", "a"},
		{"range keeps anchor", true, func(s *Selection) { s.Set("b"); s.selectRange(order, 1, 3); s.selectRange(order, 1, 0) }, []string{"a", "b"}, "b", "a"},
		{"range without anchor", true, func(s *Selection) { s.selectRange(order, 3, 4) }, []string{"d", "e"}, "d", "e"},
		{"range out of bounds ignored", true, func(s *Selection) { s.Set("a"); s.selectRange(order, 0, 9) }, []string{"a"}, "a", "a"},
		{"moveLead keeps set", true, func(s *Selection) { s.Set("a"); s.moveLead("d") }, []string{"a"}, "a", "d"},
		{"clear", true, func(s *Selection) { s.Set("a"); s.Toggle("b"); s.Clear() }, nil, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &Selection{Multiple: tc.multiple}
			tc.ops(s)
			if got := selected(s); !slices.Equal(got, tc.want) || s.Len() != len(tc.want) {
				t.Fatalf("selected %v len %d, want %v", got, s.Len(), tc.want)
			}
			lead, ok := s.Lead()
			if lead != tc.lead || ok != (tc.lead != "") || s.anchor != tc.anchor || s.hasAnchor != (tc.anchor != "") {
				t.Fatalf("anchor %q/%v lead %q/%v", s.anchor, s.hasAnchor, lead, ok)
			}
		})
	}
}

func TestSelectionZeroValue(t *testing.T) {
	var s Selection
	if s.Has("x") || s.Len() != 0 || len(selected(&s)) != 0 {
		t.Fatal("zero value not empty")
	}
	if _, ok := s.Lead(); ok {
		t.Fatal("zero value has a lead")
	}
	s.Clear()
}

func TestIndexSelectionOps(t *testing.T) {
	for _, tc := range []struct {
		name         string
		multiple     bool
		ops          func(s *IndexSelection)
		want         [][2]int
		anchor, lead int // -1: none
	}{
		{"set", false, func(s *IndexSelection) { s.Set(4); s.Set(2) }, [][2]int{{2, 3}}, 2, 2},
		{"single toggle is set", false, func(s *IndexSelection) { s.Set(1); s.Toggle(5); s.Toggle(5) }, [][2]int{{5, 6}}, 5, 5},
		{"single range is set", false, func(s *IndexSelection) { s.Set(1); s.selectRange(1, 6) }, [][2]int{{6, 7}}, 6, 6},
		{"single select all ignored", false, func(s *IndexSelection) { s.Set(1); s.SelectAll(10) }, [][2]int{{1, 2}}, 1, 1},
		{"toggle merges left", true, func(s *IndexSelection) { s.Set(3); s.Toggle(4) }, [][2]int{{3, 5}}, 4, 4},
		{"toggle merges right", true, func(s *IndexSelection) { s.Set(3); s.Toggle(2) }, [][2]int{{2, 4}}, 2, 2},
		{"toggle bridges", true, func(s *IndexSelection) { s.Set(1); s.Toggle(3); s.Toggle(2) }, [][2]int{{1, 4}}, 2, 2},
		{"toggle inserts", true, func(s *IndexSelection) { s.Set(1); s.Toggle(9); s.Toggle(5) }, [][2]int{{1, 2}, {5, 6}, {9, 10}}, 5, 5},
		{"toggle splits", true, func(s *IndexSelection) { s.selectRange(0, 9); s.Toggle(4) }, [][2]int{{0, 4}, {5, 10}}, 4, 4},
		{"toggle trims ends", true, func(s *IndexSelection) { s.selectRange(0, 9); s.Toggle(0); s.Toggle(9) }, [][2]int{{1, 9}}, 9, 9},
		{"toggle removes single", true, func(s *IndexSelection) { s.Set(3); s.Toggle(3) }, nil, 3, 3},
		{"range keeps anchor", true, func(s *IndexSelection) { s.Set(5); s.selectRange(5, 8); s.selectRange(5, 2) }, [][2]int{{2, 6}}, 5, 2},
		{"range replaces", true, func(s *IndexSelection) { s.Set(1); s.Toggle(20); s.selectRange(1, 3) }, [][2]int{{1, 4}}, 20, 3},
		{"select all", true, func(s *IndexSelection) { s.Set(3); s.SelectAll(10) }, [][2]int{{0, 10}}, 3, 3},
		{"select all clamps lead", true, func(s *IndexSelection) { s.Set(30); s.SelectAll(10) }, [][2]int{{0, 10}}, -1, -1},
		{"moveLead keeps ranges", true, func(s *IndexSelection) { s.Set(1); s.moveLead(7) }, [][2]int{{1, 2}}, 1, 7},
		{"negative ignored", true, func(s *IndexSelection) { s.Set(-1); s.Toggle(-1); s.selectRange(-1, 2) }, nil, -1, -1},
		{"clear", true, func(s *IndexSelection) { s.Set(1); s.Clear() }, nil, -1, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &IndexSelection{Multiple: tc.multiple}
			tc.ops(s)
			if got := indexRanges(s); !slices.Equal(got, tc.want) {
				t.Fatalf("ranges %v, want %v", got, tc.want)
			}
			n := 0
			for _, r := range tc.want {
				n += r[1] - r[0]
			}
			if s.Len() != n {
				t.Fatalf("len %d, want %d", s.Len(), n)
			}
			lead, ok := s.Lead()
			if ok != (tc.lead >= 0) || ok && lead != tc.lead || s.hasAnchor != (tc.anchor >= 0) || s.hasAnchor && s.anchor != tc.anchor {
				t.Fatalf("anchor %d/%v lead %d/%v", s.anchor, s.hasAnchor, lead, ok)
			}
		})
	}
}

func TestIndexSelectionHas(t *testing.T) {
	s := &IndexSelection{Multiple: true}
	s.selectRange(2, 4)
	s.Toggle(8)
	for i, want := range []bool{false, false, true, true, true, false, false, false, true, false} {
		if s.Has(i) != want {
			t.Fatalf("Has(%d)=%v", i, !want)
		}
	}
}

func TestIndexSelectionClamp(t *testing.T) {
	for _, tc := range []struct {
		count        int
		want         [][2]int
		anchor, lead bool
	}{
		{20, [][2]int{{0, 3}, {5, 8}, {10, 12}}, true, true},
		{11, [][2]int{{0, 3}, {5, 8}, {10, 11}}, true, false},
		{10, [][2]int{{0, 3}, {5, 8}}, true, false},
		{6, [][2]int{{0, 3}, {5, 6}}, true, false},
		{1, [][2]int{{0, 1}}, false, false},
		{0, nil, false, false},
	} {
		s := &IndexSelection{Multiple: true}
		s.selectRange(0, 2)
		s.Toggle(10)
		s.Toggle(11)
		for i := 5; i < 8; i++ {
			s.Toggle(i)
		}
		s.anchor, s.lead = 2, 11
		s.clamp(tc.count)
		if got := indexRanges(s); !slices.Equal(got, tc.want) || s.hasAnchor != tc.anchor || s.hasLead != tc.lead {
			t.Fatalf("count %d: ranges %v anchor %v lead %v", tc.count, got, s.hasAnchor, s.hasLead)
		}
	}
}

func TestIndexSelectionSelectAllMillion(t *testing.T) {
	s := &IndexSelection{Multiple: true}
	s.Toggle(5)
	s.Toggle(500)
	s.SelectAll(1_000_000)
	if len(s.ranges) != 1 || s.Len() != 1_000_000 || !s.Has(999_999) || s.Has(1_000_000) {
		t.Fatalf("ranges %v", s.ranges)
	}
}

func TestSelectionReadsDoNotAllocate(t *testing.T) {
	s := &Selection{Multiple: true}
	s.Set("a")
	s.Toggle("b")
	is := &IndexSelection{Multiple: true}
	is.selectRange(0, 9)
	is.Toggle(4)
	sink := 0
	allocs := testing.AllocsPerRun(100, func() {
		if s.Has("a") {
			sink++
		}
		sink += s.Len()
		if _, ok := s.Lead(); ok {
			sink++
		}
		for v := range s.All() {
			sink += len(v)
		}
		if is.Has(7) {
			sink++
		}
		sink += is.Len()
		if _, ok := is.Lead(); ok {
			sink++
		}
		for lo, hi := range is.Ranges() {
			sink += hi - lo
		}
	})
	if allocs != 0 {
		t.Fatalf("reads allocate %v", allocs)
	}
	// Repeating an operation that does not change the selection does not allocate.
	if n := testing.AllocsPerRun(100, func() { s.Set("a"); is.Set(3); is.selectRange(3, 8) }); n != 0 {
		t.Fatalf("unchanged ops allocate %v", n)
	}
	_ = sink
}
