package ui

import (
	"iter"
	"slices"
	"sort"
)

// Selection is an app-owned set of selected item values with an anchor (the
// start of a Shift range) and a lead (the keyboard position). The zero value
// is usable: single mode and empty. In single mode, Toggle and ranges behave
// like Set. Operations allocate only when the selection changes; reads never
// allocate.
type Selection struct {
	Multiple           bool
	set                map[string]struct{}
	anchor, lead       string
	hasAnchor, hasLead bool
	rev                uint64 // bumped when the set changes
}

// Has reports whether v is selected.
func (s *Selection) Has(v string) bool { _, ok := s.set[v]; return ok }

// Len returns the number of selected values.
func (s *Selection) Len() int { return len(s.set) }

// Lead returns the keyboard position, when there is one.
func (s *Selection) Lead() (string, bool) { return s.lead, s.hasLead }

// All yields the selected values in no particular order.
func (s *Selection) All() iter.Seq[string] {
	return func(yield func(string) bool) {
		for v := range s.set {
			if !yield(v) {
				return
			}
		}
	}
}

// Set selects only v; v becomes the anchor and the lead.
func (s *Selection) Set(v string) {
	if !(len(s.set) == 1 && s.Has(v)) {
		clear(s.set)
		s.add(v)
		s.rev++
	}
	s.anchor, s.lead, s.hasAnchor, s.hasLead = v, v, true, true
}

// Toggle flips v in multiple mode and makes it the anchor and the lead. In
// single mode it is Set.
func (s *Selection) Toggle(v string) {
	if !s.Multiple {
		s.Set(v)
		return
	}
	if s.Has(v) {
		delete(s.set, v)
	} else {
		s.add(v)
	}
	s.rev++
	s.anchor, s.lead, s.hasAnchor, s.hasLead = v, v, true, true
}

// Clear empties the selection and forgets the anchor and the lead.
func (s *Selection) Clear() {
	if len(s.set) > 0 {
		s.rev++
	}
	clear(s.set)
	s.anchor, s.lead, s.hasAnchor, s.hasLead = "", "", false, false
}

func (s *Selection) add(v string) {
	if s.set == nil {
		s.set = make(map[string]struct{})
	}
	s.set[v] = struct{}{}
}

// selectRange replaces the selection with order[from..to] inclusive, in
// either direction. It keeps the anchor (order[from] when there is none) and
// sets the lead to order[to]. In single mode it is Set(order[to]).
func (s *Selection) selectRange(order []string, from, to int) {
	if from < 0 || to < 0 || from >= len(order) || to >= len(order) {
		return
	}
	if !s.Multiple {
		s.Set(order[to])
		return
	}
	lo, hi := min(from, to), max(from, to)
	same := len(s.set) == hi-lo+1
	for i := lo; same && i <= hi; i++ {
		same = s.Has(order[i])
	}
	if !same {
		clear(s.set)
		for _, v := range order[lo : hi+1] {
			s.add(v)
		}
		s.rev++
	}
	if !s.hasAnchor {
		s.anchor, s.hasAnchor = order[from], true
	}
	s.lead, s.hasLead = order[to], true
}

// moveLead moves the keyboard position without changing the selection.
func (s *Selection) moveLead(v string) { s.lead, s.hasLead = v, true }

// IndexSelection is Selection for index-addressed rows, stored as sorted,
// disjoint and merged half-open ranges, so selecting a million rows costs
// one range. The zero value is usable: single mode and empty. Negative
// indexes are ignored.
type IndexSelection struct {
	Multiple           bool
	ranges             []indexRange
	anchor, lead       int
	hasAnchor, hasLead bool
	rev                uint64 // bumped when the set changes
}

// only reports whether the selection is exactly [lo, hi).
func (s *IndexSelection) only(lo, hi int) bool {
	return len(s.ranges) == 1 && s.ranges[0] == indexRange{lo, hi}
}

type indexRange struct{ lo, hi int }

// find returns the position of the first range with hi > i.
func (s *IndexSelection) find(i int) int {
	return sort.Search(len(s.ranges), func(k int) bool { return s.ranges[k].hi > i })
}

// Has reports whether index i is selected.
func (s *IndexSelection) Has(i int) bool {
	k := s.find(i)
	return k < len(s.ranges) && s.ranges[k].lo <= i
}

// Len returns the number of selected indexes.
func (s *IndexSelection) Len() int {
	n := 0
	for _, r := range s.ranges {
		n += r.hi - r.lo
	}
	return n
}

// Lead returns the keyboard position, when there is one.
func (s *IndexSelection) Lead() (int, bool) { return s.lead, s.hasLead }

// Ranges yields the selected half-open ranges [lo, hi) in ascending order.
func (s *IndexSelection) Ranges() iter.Seq2[int, int] {
	return func(yield func(int, int) bool) {
		for _, r := range s.ranges {
			if !yield(r.lo, r.hi) {
				return
			}
		}
	}
}

// Set selects only i; i becomes the anchor and the lead.
func (s *IndexSelection) Set(i int) {
	if i < 0 {
		return
	}
	if !s.only(i, i+1) {
		s.ranges = append(s.ranges[:0], indexRange{i, i + 1})
		s.rev++
	}
	s.anchor, s.lead, s.hasAnchor, s.hasLead = i, i, true, true
}

// Toggle flips i in multiple mode and makes it the anchor and the lead. In
// single mode it is Set.
func (s *IndexSelection) Toggle(i int) {
	if i < 0 {
		return
	}
	if !s.Multiple {
		s.Set(i)
		return
	}
	k := s.find(i)
	switch {
	case k < len(s.ranges) && s.ranges[k].lo <= i: // remove: shrink or split
		r := s.ranges[k]
		switch {
		case r.lo == i && r.hi == i+1:
			s.ranges = slices.Delete(s.ranges, k, k+1)
		case r.lo == i:
			s.ranges[k].lo++
		case r.hi == i+1:
			s.ranges[k].hi--
		default:
			s.ranges[k].hi = i
			s.ranges = slices.Insert(s.ranges, k+1, indexRange{i + 1, r.hi})
		}
	default: // add, merging with neighbours
		left := k > 0 && s.ranges[k-1].hi == i
		right := k < len(s.ranges) && s.ranges[k].lo == i+1
		switch {
		case left && right:
			s.ranges[k-1].hi = s.ranges[k].hi
			s.ranges = slices.Delete(s.ranges, k, k+1)
		case left:
			s.ranges[k-1].hi++
		case right:
			s.ranges[k].lo--
		default:
			s.ranges = slices.Insert(s.ranges, k, indexRange{i, i + 1})
		}
	}
	s.rev++
	s.anchor, s.lead, s.hasAnchor, s.hasLead = i, i, true, true
}

// SelectAll selects indexes [0, count) in multiple mode, keeping the anchor
// and the lead within range. It does nothing in single mode.
func (s *IndexSelection) SelectAll(count int) {
	if !s.Multiple {
		return
	}
	switch {
	case count <= 0 && len(s.ranges) > 0:
		s.ranges = s.ranges[:0]
		s.rev++
	case count > 0 && !s.only(0, count):
		s.ranges = append(s.ranges[:0], indexRange{0, count})
		s.rev++
	}
	s.clamp(count)
}

// Clear empties the selection and forgets the anchor and the lead.
func (s *IndexSelection) Clear() {
	if len(s.ranges) > 0 {
		s.rev++
	}
	s.ranges = s.ranges[:0]
	s.anchor, s.lead, s.hasAnchor, s.hasLead = 0, 0, false, false
}

// selectRange replaces the selection with a..b inclusive, in either
// direction. It keeps the anchor (a when there is none) and sets the lead to
// b. In single mode it is Set(b).
func (s *IndexSelection) selectRange(a, b int) {
	if a < 0 || b < 0 {
		return
	}
	if !s.Multiple {
		s.Set(b)
		return
	}
	if lo, hi := min(a, b), max(a, b)+1; !s.only(lo, hi) {
		s.ranges = append(s.ranges[:0], indexRange{lo, hi})
		s.rev++
	}
	if !s.hasAnchor {
		s.anchor, s.hasAnchor = a, true
	}
	s.lead, s.hasLead = b, true
}

// moveLead moves the keyboard position without changing the selection.
func (s *IndexSelection) moveLead(i int) {
	if i >= 0 {
		s.lead, s.hasLead = i, true
	}
}

// clamp drops indexes at or past count, and the anchor and lead past the end.
func (s *IndexSelection) clamp(count int) {
	count = max(count, 0)
	k := s.find(count - 1) // first range with hi > count-1, i.e. hi >= count
	if k < len(s.ranges) {
		n := len(s.ranges)
		if s.ranges[k].lo < count {
			if s.ranges[k].hi != count {
				s.ranges[k].hi = count
				s.rev++
			}
			k++
		}
		if k < n {
			s.ranges = s.ranges[:k]
			s.rev++
		}
	}
	if s.anchor >= count {
		s.anchor, s.hasAnchor = 0, false
	}
	if s.lead >= count {
		s.lead, s.hasLead = 0, false
	}
}
