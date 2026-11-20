package edit

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// History caps: the oldest entries drop first once either is exceeded.
const (
	MaxHistoryEntries = 200
	MaxHistoryBytes   = 1 << 20
)

const (
	kindTyping uint8 = iota
	kindDeleteBack
	kindDeleteFwd
	kindOther
)

// change replaces removed with inserted at start (UTF-8 bytes).
type change struct {
	start                      int
	removed, inserted          string
	cursorBefore, anchorBefore int
	cursorAfter, anchorAfter   int
	kind                       uint8
}

func (c change) size() int { return len(c.removed) + len(c.inserted) }

func (s *State) sealIfMoved(cursor, anchor int) {
	if s.Cursor != cursor || s.Anchor != anchor {
		s.sealed = true
	}
}

// ClearHistory drops every undo and redo entry.
func (s *State) ClearHistory() {
	clear(s.history)
	clear(s.redo)
	s.history, s.redo = s.history[:0], s.redo[:0]
	s.bytes = 0
	s.sealed = true
}

// CanUndo reports whether Undo would apply a change.
func (s *State) CanUndo() bool { return len(s.history) > 0 }

// CanRedo reports whether Redo would apply a change.
func (s *State) CanRedo() bool { return len(s.redo) > 0 }

func (s *State) record(c change) {
	if s.NoHistory {
		return
	}
	clear(s.redo)
	s.redo = s.redo[:0]
	if n := len(s.history); n > 0 && !s.sealed {
		prev := &s.history[n-1]
		if s.group && s.groupOpen {
			s.bytes -= prev.size()
			*prev = fold(s.Value, *prev, c)
			if prev.removed == "" && prev.inserted == "" {
				// The batch cancelled out: keep no entry that changes nothing.
				*prev = change{}
				s.history = s.history[:n-1]
				s.groupOpen = false
				return
			}
			s.bytes += prev.size()
			s.enforceCaps()
			return
		}
		if !s.group && s.merge(prev, c) {
			s.enforceCaps()
			return
		}
	}
	s.sealed = false
	if s.group {
		s.groupOpen = true
	}
	s.history = append(s.history, c)
	s.bytes += c.size()
	s.enforceCaps()
}

// merge coalesces typing runs and single-grapheme delete runs.
func (s *State) merge(prev *change, c change) bool {
	if prev.kind != c.kind {
		return false
	}
	switch c.kind {
	case kindTyping:
		if c.removed != "" || c.start != prev.start+len(prev.inserted) || endsInSpace(prev.inserted) {
			return false
		}
		prev.inserted += c.inserted
	case kindDeleteBack:
		if prev.inserted != "" || c.inserted != "" || c.start+len(c.removed) != prev.start {
			return false
		}
		prev.start = c.start
		prev.removed = c.removed + prev.removed
	case kindDeleteFwd:
		if prev.inserted != "" || c.inserted != "" || c.start != prev.start {
			return false
		}
		prev.removed += c.removed
	default:
		return false
	}
	s.bytes += c.size()
	prev.cursorAfter, prev.anchorAfter = c.cursorAfter, c.anchorAfter
	return true
}

func endsInSpace(text string) bool {
	r, _ := utf8.DecodeLastRuneInString(text)
	return text != "" && unicode.IsSpace(r)
}

// fold merges c into prev for an atomic batch. after is the text after c.
// The combined entry is the minimal byte diff from before prev to after c.
func fold(after string, prev, c change) change {
	mid := after[:c.start] + c.removed + after[c.start+len(c.inserted):]
	before := mid[:prev.start] + prev.removed + mid[prev.start+len(prev.inserted):]
	pre := 0
	for pre < len(before) && pre < len(after) && before[pre] == after[pre] {
		pre++
	}
	suf := 0
	for suf < len(before)-pre && suf < len(after)-pre && before[len(before)-1-suf] == after[len(after)-1-suf] {
		suf++
	}
	return change{
		// Clone: the slices would otherwise pin the whole before/after texts.
		start: pre, removed: strings.Clone(before[pre : len(before)-suf]), inserted: strings.Clone(after[pre : len(after)-suf]),
		cursorBefore: prev.cursorBefore, anchorBefore: prev.anchorBefore,
		cursorAfter: c.cursorAfter, anchorAfter: c.anchorAfter, kind: kindOther,
	}
}

func (s *State) enforceCaps() {
	if n := len(s.history); n > 0 && s.history[n-1].size() > MaxHistoryBytes {
		s.ClearHistory()
		return
	}
	drop := 0
	for len(s.history)-drop > MaxHistoryEntries || s.bytes > MaxHistoryBytes {
		s.bytes -= s.history[drop].size()
		drop++
	}
	if drop > 0 {
		n := copy(s.history, s.history[drop:])
		clear(s.history[n:])
		s.history = s.history[:n]
	}
}

// Undo reverts the newest history entry. It returns false when there is none.
func (s *State) Undo() bool {
	n := len(s.history)
	if n == 0 {
		return false
	}
	c := s.history[n-1]
	s.history[n-1] = change{}
	s.history = s.history[:n-1]
	s.bytes -= c.size()
	s.Value = s.Value[:c.start] + c.removed + s.Value[c.start+len(c.inserted):]
	s.Cursor, s.Anchor = clamp(s.Value, c.cursorBefore), clamp(s.Value, c.anchorBefore)
	s.redo = append(s.redo, c)
	s.sealed = true
	return true
}

// Redo re-applies the newest undone entry. It returns false when there is none.
func (s *State) Redo() bool {
	n := len(s.redo)
	if n == 0 {
		return false
	}
	c := s.redo[n-1]
	s.redo[n-1] = change{}
	s.redo = s.redo[:n-1]
	s.Value = s.Value[:c.start] + c.inserted + s.Value[c.start+len(c.removed):]
	s.Cursor, s.Anchor = clamp(s.Value, c.cursorAfter), clamp(s.Value, c.anchorAfter)
	s.history = append(s.history, c)
	s.bytes += c.size()
	s.sealed = true
	return true
}
