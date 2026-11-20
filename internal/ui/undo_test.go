package ui

import (
	"testing"

	"bnema.dev/nefergui/internal/edit"
	"github.com/stretchr/testify/mock"
)

type undoHarness struct {
	r       *runtime
	value   string
	changed bool
	view    func(*Frame)
}

func newUndoHarness(t *testing.T, typ string, password bool) *undoHarness {
	h := &undoHarness{r: newRuntime()}
	h.view = func(f *Frame) {
		if typ == "textarea" {
			h.changed = f.Root().Textarea("notes", &h.value, Key("e")).Changed()
		} else {
			h.changed = f.Root().Input("name", &h.value, Key("e"), Password(password)).Changed()
		}
	}
	h.r.Build(h.view)
	h.r.route(key("tab"))
	h.r.Build(h.view)
	return h
}

func (h *undoHarness) press(name, text string, ctrl, shift bool) {
	h.r.route(platformInput{Kind: "key", Key: keyEvent{Name: name, Text: text, Pressed: true, Ctrl: ctrl, Shift: shift}, Ctrl: ctrl, Shift: shift})
	h.r.Build(h.view)
}

func (h *undoHarness) typ(text string) {
	for _, c := range text {
		h.press("", string(c), false, false)
	}
}

func TestEditorUndoRedoKeys(t *testing.T) {
	for _, typ := range []string{"input", "textarea"} {
		h := newUndoHarness(t, typ, false)
		h.typ("hello world")
		if h.value != "hello world" {
			t.Fatalf("%s: typed %q", typ, h.value)
		}
		h.press("z", "z", true, false)
		if h.value != "hello " || !h.changed {
			t.Fatalf("%s: undo %q changed=%v", typ, h.value, h.changed)
		}
		h.press("z", "z", true, false)
		if h.value != "" {
			t.Fatalf("%s: second undo %q", typ, h.value)
		}
		h.press("z", "Z", true, true)
		if h.value != "hello " || !h.changed {
			t.Fatalf("%s: ctrl+shift+z %q", typ, h.value)
		}
		h.press("y", "y", true, false)
		if h.value != "hello world" || !h.changed {
			t.Fatalf("%s: ctrl+y %q", typ, h.value)
		}
		h.press("y", "y", true, false)
		if h.changed {
			t.Fatalf("%s: empty redo reported a change", typ)
		}
		h.press("z", "z", false, false)
		h.press("y", "y", false, false)
		if h.value != "hello worldzy" {
			t.Fatalf("%s: plain z/y %q", typ, h.value)
		}
	}
}

func TestEditorUndoPasswordIgnored(t *testing.T) {
	h := newUndoHarness(t, "input", true)
	h.typ("secret")
	h.press("z", "z", true, false)
	if h.value != "secret" || h.changed {
		t.Fatalf("password undo: %q", h.value)
	}
}

func TestEditorUndoBlockedWhileComposing(t *testing.T) {
	h := newUndoHarness(t, "input", false)
	ime := NewMockIME(t)
	ime.EXPECT().Enable().Maybe()
	ime.EXPECT().Disable().Maybe()
	ime.EXPECT().ContentType(false, false).Maybe()
	ime.EXPECT().Surrounding(mock.Anything, mock.Anything, mock.Anything).Maybe()
	ime.EXPECT().CursorRect(mock.Anything, mock.Anything, mock.Anything, mock.Anything).Maybe()
	h.typ("ab")
	editor := h.r.edits[idKey(h.r.Target(0))]
	editor.Focus(ime, false, false)
	h.r.route(platformInput{Kind: "ime-done", IME: edit.IMEBatch{Preedit: "x"}})
	h.r.Build(h.view)
	h.press("z", "z", true, false)
	if h.value != "ab" || len(h.r.pending) != 0 {
		t.Fatalf("undo while composing: %q", h.value)
	}
	// A queued undo that meets a preedit is ignored by the editor too.
	h.r.Queue(inputEvent{Target: h.r.Target(0), Kind: "undo"})
	h.r.Build(h.view)
	if h.value != "ab" || h.changed {
		t.Fatalf("queued undo while composing: %q", h.value)
	}
}

func TestEditorUndoExternalChangeClearsHistory(t *testing.T) {
	h := newUndoHarness(t, "input", false)
	h.typ("abc")
	h.value = "model"
	h.r.Build(h.view)
	h.press("z", "z", true, false)
	if h.value != "model" || h.changed {
		t.Fatalf("history survived external change: %q", h.value)
	}
}
