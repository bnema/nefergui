package ui

import (
	"strings"
	"testing"
)

// textLines is a TextSource over plain strings; a "-" row has no text.
type textLines []string

func (l textLines) RowText(row int) string {
	if row < 0 || row >= len(l) || l[row] == "-" {
		return ""
	}
	return l[row]
}

var dragText TextSource = textLines{"hello brave world", "-", "foo-bar baz", "αβγ δε"}

func pos(row, off int) TextPos { return TextPos{row, off} }

type dragStep struct {
	op     string // press, extend, move, release
	p      TextPos
	clicks int
	anchor TextPos // extend only
	start  TextPos
	end    TextPos
	active bool
}

func runDrag(t *testing.T, d *TextDrag, steps []dragStep) {
	t.Helper()
	for i, s := range steps {
		switch s.op {
		case "press":
			d.Press(dragText, s.p, s.clicks)
		case "extend":
			d.Extend(dragText, s.anchor, s.p)
		case "move":
			d.Move(dragText, s.p)
		case "release":
			d.Release()
		}
		start, end := d.Range()
		if start != s.start || end != s.end || d.Active() != s.active {
			t.Fatalf("step %d %s %v: range %v-%v active %v, want %v-%v %v", i, s.op, s.p, start, end, d.Active(), s.start, s.end, s.active)
		}
	}
}

func TestTextDrag(t *testing.T) {
	for _, tc := range []struct {
		name  string
		cells bool
		word  func(string, int) (int, int)
		steps []dragStep
	}{
		{"chars forward, carets", false, nil, []dragStep{
			{op: "press", p: pos(0, 2), clicks: 1, start: pos(0, 2), end: pos(0, 2), active: true},
			{op: "move", p: pos(0, 7), start: pos(0, 2), end: pos(0, 7), active: true},
			{op: "move", p: pos(2, 3), start: pos(0, 2), end: pos(2, 3), active: true},
		}},
		{"chars backward, carets", false, nil, []dragStep{
			{op: "press", p: pos(2, 5), clicks: 1, start: pos(2, 5), end: pos(2, 5), active: true},
			{op: "move", p: pos(0, 4), start: pos(0, 4), end: pos(2, 5), active: true},
		}},
		{"chars forward, cells", true, nil, []dragStep{
			{op: "press", p: pos(0, 2), clicks: 1, start: pos(0, 2), end: pos(0, 2), active: true},
			{op: "move", p: pos(0, 7), start: pos(0, 2), end: pos(0, 7), active: true},
		}},
		{"chars backward, cells", true, nil, []dragStep{
			{op: "press", p: pos(0, 7), clicks: 1, start: pos(0, 7), end: pos(0, 7), active: true},
			{op: "move", p: pos(0, 2), start: pos(0, 2), end: pos(0, 7), active: true},
		}},
		{"words both ways", false, nil, []dragStep{
			{op: "press", p: pos(0, 8), clicks: 2, start: pos(0, 6), end: pos(0, 11), active: true}, // "brave"
			{op: "move", p: pos(0, 14), start: pos(0, 6), end: pos(0, 17), active: true},            // through "world"
			{op: "move", p: pos(0, 1), start: pos(0, 0), end: pos(0, 11), active: true},             // flips: anchor is the end of "brave"
		}},
		{"words, cells", true, nil, []dragStep{
			{op: "press", p: pos(3, 2), clicks: 2, start: pos(3, 0), end: pos(3, 4), active: true}, // "αβγ": last char at 4
			{op: "move", p: pos(3, 9), start: pos(3, 0), end: pos(3, 9), active: true},             // "δε": last char at 9
		}},
		{"custom word", false, func(s string, off int) (int, int) {
			// Words split only at spaces, so "foo-bar" is one word.
			start := strings.LastIndexByte(s[:off], ' ') + 1
			end := strings.IndexByte(s[off:], ' ')
			if end < 0 {
				return start, len(s)
			}
			return start, off + end
		}, []dragStep{
			{op: "press", p: pos(2, 1), clicks: 2, start: pos(2, 0), end: pos(2, 7), active: true},
		}},
		{"default word splits punctuation", false, nil, []dragStep{
			{op: "press", p: pos(2, 1), clicks: 2, start: pos(2, 0), end: pos(2, 3), active: true},
		}},
		{"rows", false, nil, []dragStep{
			{op: "press", p: pos(0, 3), clicks: 3, start: pos(0, 0), end: pos(0, 17), active: true},
			{op: "move", p: pos(2, 0), start: pos(0, 0), end: pos(2, 11), active: true},
			{op: "move", p: pos(1, 0), start: pos(0, 0), end: pos(1, 0), active: true}, // a row without text is empty
		}},
		{"rows backward, cells", true, nil, []dragStep{
			{op: "press", p: pos(2, 3), clicks: 3, start: pos(2, 0), end: pos(2, 10), active: true},
			{op: "move", p: pos(0, 3), start: pos(0, 0), end: pos(2, 10), active: true},
		}},
		{"word on a row without text", false, nil, []dragStep{
			{op: "press", p: pos(1, 0), clicks: 2, start: pos(1, 0), end: pos(1, 0), active: true},
			{op: "move", p: pos(2, 9), start: pos(1, 0), end: pos(2, 11), active: true},
		}},
		{"extend and release", false, nil, []dragStep{
			{op: "extend", anchor: pos(0, 3), p: pos(2, 2), start: pos(0, 3), end: pos(2, 2), active: true},
			{op: "release", start: pos(0, 3), end: pos(2, 2)},
			{op: "release", start: pos(0, 3), end: pos(2, 2)},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := &TextDrag{Cells: tc.cells, Word: tc.word}
			runDrag(t, d, tc.steps)
		})
	}
}

func TestTextDragExtendKeepsUnit(t *testing.T) {
	d := &TextDrag{}
	d.Press(dragText, pos(0, 8), 2)
	d.Release()
	d.Extend(dragText, pos(0, 1), pos(2, 1))
	if start, end := d.Range(); start != pos(0, 0) || end != pos(2, 3) {
		t.Fatalf("word extend: %v-%v", start, end)
	}
}

func TestAllocTextDragMove(t *testing.T) {
	for _, unit := range []int{1, 2, 3} {
		d := &TextDrag{}
		d.Press(dragText, pos(0, 1), unit)
		// Within one word, and repeatedly at the line end where TextAt
		// clamps past the text: one lookup each, then none.
		d.Move(dragText, pos(0, 7))
		if n := testing.AllocsPerRun(100, func() {
			d.Move(dragText, pos(0, 8))
			d.Move(dragText, pos(0, 9))
		}); n != 0 {
			t.Fatalf("clicks %d: Move in a word: %v allocations", unit, n)
		}
		d.Move(dragText, pos(0, 17))
		if n := testing.AllocsPerRun(100, func() { d.Move(dragText, pos(0, 17)) }); n != 0 {
			t.Fatalf("clicks %d: Move at the line end: %v allocations", unit, n)
		}
	}
}

func TestTextDragClearAndEmpty(t *testing.T) {
	var d TextDrag
	if !d.Empty() {
		t.Fatal("zero value has a selection")
	}
	d.Press(dragText, pos(0, 2), 1)
	if !d.Empty() || d.Unit() != TextChar || d.Anchor() != pos(0, 2) || d.Head() != pos(0, 2) {
		t.Fatal("a caret click is not empty")
	}
	d.Cells = true
	d.Press(dragText, pos(0, 2), 1)
	if d.Empty() {
		t.Fatal("a cell click selects one character")
	}
	d.Press(dragText, pos(0, 2), 3)
	if d.Unit() != TextRow {
		t.Fatalf("unit %v", d.Unit())
	}
	d.Clear()
	if !d.Empty() || d.Active() {
		t.Fatal("Clear kept the selection")
	}
}

// changingText is a TextSource whose row 0 can be replaced, like a live reload.
type changingText struct{ row string }

func (c *changingText) RowText(int) string { return c.row }

func TestTextDragRowTextShrinks(t *testing.T) {
	src := &changingText{row: "helloworld1 x"}
	d := TextDrag{Cells: true}
	d.Press(src, pos(0, 2), 2)
	src.row = "abc"
	d.Move(src, pos(0, 2)) // must look the word up again, not reuse [0, 11)
	if start, end := d.Range(); start != pos(0, 0) || end != pos(0, 2) {
		t.Fatalf("range %v-%v", start, end)
	}
}

func TestTextDragClampsCustomWord(t *testing.T) {
	for _, word := range []func(string, int) (int, int){
		func(s string, _ int) (int, int) { return -5, len(s) + 10 },
		func(string, int) (int, int) { return 4, 1 },
	} {
		d := TextDrag{Cells: true, Word: word}
		d.Press(dragText, pos(0, 2), 2)
		d.Move(dragText, pos(0, 3))
		start, end := d.Range()
		if start.Offset < 0 || end.Offset > len("hello brave world") || end.Before(start) {
			t.Fatalf("range %v-%v", start, end)
		}
	}
}
