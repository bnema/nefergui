package edit

import (
	"strings"
	"testing"
	"unsafe"
)

func typeText(s *State, text string) {
	for _, r := range text {
		s.Insert(string(r))
	}
}

func TestUndoWordGroupingAndWhitespaceBoundary(t *testing.T) {
	var s State
	typeText(&s, "hello world")
	if !s.Undo() || s.Value != "hello " || s.Cursor != 6 || s.Anchor != 6 {
		t.Fatalf("first undo: %q %d", s.Value, s.Cursor)
	}
	if !s.Undo() || s.Value != "" || s.Cursor != 0 {
		t.Fatalf("second undo: %q", s.Value)
	}
	if s.Undo() {
		t.Fatal("undo on empty history")
	}
	if !s.Redo() || s.Value != "hello " || !s.Redo() || s.Value != "hello world" || s.Cursor != 11 {
		t.Fatalf("redo: %q %d", s.Value, s.Cursor)
	}
	if s.Redo() {
		t.Fatal("redo on empty stack")
	}
}

func TestUndoDeleteRunsGroup(t *testing.T) {
	var s State
	s.Sync("abcdef")
	s.Move(4, false)
	s.Delete(true, false)
	s.Delete(true, false)
	if s.Value != "abef" {
		t.Fatal(s.Value)
	}
	s.Delete(false, false)
	s.Delete(false, false)
	if s.Value != "ab" {
		t.Fatal(s.Value)
	}
	if !s.Undo() || s.Value != "abef" || s.Cursor != 2 {
		t.Fatalf("forward run: %q %d", s.Value, s.Cursor)
	}
	if !s.Undo() || s.Value != "abcdef" || s.Cursor != 4 {
		t.Fatalf("backward run: %q %d", s.Value, s.Cursor)
	}
}

func TestUndoCaretMoveSealsGroup(t *testing.T) {
	var s State
	typeText(&s, "ab")
	s.Move(0, false)
	s.Move(2, false)
	typeText(&s, "cd")
	if !s.Undo() || s.Value != "ab" {
		t.Fatal(s.Value)
	}
	s.Select(0, 1)
	s.Select(0, 1) // unchanged selection does not matter
	if !s.Undo() || s.Value != "" {
		t.Fatal(s.Value)
	}
}

func TestUndoPasteCutAndIMEAreSingleSteps(t *testing.T) {
	var s State
	typeText(&s, "ab")
	clip := NewMockClipboard(t)
	clip.EXPECT().ReadText(MaxClipboardBytes+1).Return([]byte("XY"), nil).Once()
	clip.EXPECT().WriteText([]byte("bX")).Return(nil).Once()
	if ok, _ := s.Paste(clip); !ok || s.Value != "abXY" {
		t.Fatal(s.Value)
	}
	if ok, _ := s.PasteAsync([]byte("Z"), nil); !ok {
		t.Fatal("async paste")
	}
	typeText(&s, "q")
	s.Select(1, 3)
	if ok, _ := s.Cut(clip, false); !ok || s.Value != "aYZq" {
		t.Fatal(s.Value)
	}
	s.Move(len(s.Value), false)
	s.Done(IMEBatch{DeleteBefore: 1, Commit: "é"})
	if s.Value != "aYZé" {
		t.Fatal(s.Value)
	}
	for _, want := range []string{"aYZq", "abXYZq", "abXYZ", "abXY", "ab", ""} {
		if !s.Undo() || s.Value != want {
			t.Fatalf("undo: got %q want %q", s.Value, want)
		}
	}
}

func TestUndoRestoresSelectionAndRedoClearedByEdit(t *testing.T) {
	var s State
	s.Sync("hello")
	s.Select(1, 4)
	s.Insert("X")
	if !s.Undo() || s.Value != "hello" || s.Anchor != 1 || s.Cursor != 4 {
		t.Fatalf("%q %d %d", s.Value, s.Anchor, s.Cursor)
	}
	if !s.Redo() || s.Value != "hXo" || s.Cursor != 2 || s.Anchor != 2 {
		t.Fatalf("%q %d %d", s.Value, s.Anchor, s.Cursor)
	}
	s.Undo()
	s.Insert("Y")
	if s.CanRedo() || s.Redo() {
		t.Fatal("redo survived a new edit")
	}
}

func TestUndoSyncNoHistoryAndClear(t *testing.T) {
	var s State
	typeText(&s, "ab")
	s.Sync("ab")
	if !s.CanUndo() {
		t.Fatal("same value cleared history")
	}
	s.Sync("other")
	if s.CanUndo() || s.CanRedo() {
		t.Fatal("external change kept history")
	}
	typeText(&s, "x")
	s.ClearHistory()
	if s.Undo() {
		t.Fatal("ClearHistory")
	}
	s.NoHistory = true
	typeText(&s, "secret")
	if s.Undo() {
		t.Fatal("NoHistory recorded")
	}
}

func TestUndoCaps(t *testing.T) {
	var s State
	for i := 0; i < MaxHistoryEntries+5; i++ {
		s.Move(len(s.Value), false)
		s.sealed = true
		s.Insert("x ")
	}
	if len(s.history) != MaxHistoryEntries {
		t.Fatal(len(s.history))
	}
	n := 0
	for s.Undo() {
		n++
	}
	if n != MaxHistoryEntries || s.Value != strings.Repeat("x ", 5) {
		t.Fatalf("%d %q", n, s.Value)
	}

	s = State{}
	half := strings.Repeat("a", MaxHistoryBytes/2+1)
	if _, err := s.PasteAsync([]byte(half), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PasteAsync([]byte(half), nil); err != nil {
		t.Fatal(err)
	}
	if len(s.history) != 1 || s.bytes != len(half) {
		t.Fatalf("byte cap: %d %d", len(s.history), s.bytes)
	}

	s = State{}
	typeText(&s, "ab")
	s.Select(0, len(s.Value))
	if _, err := s.PasteAsync([]byte(strings.Repeat("b", MaxClipboardBytes)), nil); err != nil {
		t.Fatal(err)
	}
	// removed "ab" plus 1 MiB inserted exceeds the cap on its own.
	if s.CanUndo() {
		t.Fatal("oversize entry kept history")
	}
}

func checkBytes(t *testing.T, s *State, when string) {
	t.Helper()
	sum := 0
	for _, c := range s.history {
		sum += c.size()
	}
	if s.bytes != sum {
		t.Fatalf("%s: bytes=%d, entries sum to %d", when, s.bytes, sum)
	}
}

func TestUndoEntriesDoNotAliasValue(t *testing.T) {
	var s State
	s.Sync(strings.Repeat("a", 100_000))
	s.Select(10, 20)
	previous := s.Value
	s.Insert("x")
	c := s.history[len(s.history)-1]
	base := uintptr(unsafe.Pointer(unsafe.StringData(previous)))
	data := uintptr(unsafe.Pointer(unsafe.StringData(c.removed)))
	if data >= base && data < base+uintptr(len(previous)) {
		t.Fatal("removed text aliases the value")
	}
	// A folded IME entry must not alias the texts it was diffed from.
	s.Move(len(s.Value), false)
	s.Done(IMEBatch{DeleteBefore: 1, Commit: "é"})
	c = s.history[len(s.history)-1]
	for _, part := range []string{c.removed, c.inserted} {
		p := uintptr(unsafe.Pointer(unsafe.StringData(part)))
		base = uintptr(unsafe.Pointer(unsafe.StringData(s.Value)))
		if p >= base && p < base+uintptr(len(s.Value)) {
			t.Fatalf("folded entry %q aliases the value", part)
		}
	}
}

func TestUndoCancelledIMEBatchLeavesNoEntry(t *testing.T) {
	var s State
	s.Sync("abc")
	s.Move(3, false)
	s.Done(IMEBatch{DeleteBefore: 1, Commit: "c"})
	if s.Value != "abc" || s.CanUndo() || s.Undo() {
		t.Fatalf("no-op batch recorded: %q %d entries", s.Value, len(s.history))
	}
	checkBytes(t, &s, "cancelled batch")
}

func TestUndoTypingOverSelectionMerges(t *testing.T) {
	var s State
	s.Sync("hello")
	s.Select(0, len(s.Value))
	typeText(&s, "world")
	if !s.Undo() || s.Value != "hello" || s.Anchor != 0 || s.Cursor != 5 {
		t.Fatalf("one undo: %q %d %d", s.Value, s.Anchor, s.Cursor)
	}
	if s.CanUndo() {
		t.Fatal("typing over a selection made several steps")
	}
}

func TestRedoBytesInvariant(t *testing.T) {
	var s State
	typeText(&s, "hello world")
	checkBytes(t, &s, "typing")
	s.Delete(true, false)
	s.Delete(true, false)
	checkBytes(t, &s, "delete run")
	s.Undo()
	checkBytes(t, &s, "undo")
	s.Redo()
	checkBytes(t, &s, "redo")
	s.Undo()
	s.Undo()
	s.Insert("!")
	checkBytes(t, &s, "edit after undo")
	for range MaxHistoryEntries + 3 {
		s.sealed = true
		s.Insert("x ")
	}
	checkBytes(t, &s, "entry cap")
	half := strings.Repeat("b", MaxHistoryBytes/2+1)
	if _, err := s.PasteAsync([]byte(half), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PasteAsync([]byte(half), nil); err != nil {
		t.Fatal(err)
	}
	checkBytes(t, &s, "byte cap")
}
