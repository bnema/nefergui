package main

import (
	"testing"
	"time"

	"bnema.dev/nefergui"
)

func TestNewDocumentRequiresConfirmation(t *testing.T) {
	m := Model{Notes: "Keep this text", Page: "home"}
	m.requestNew()
	if m.Notes != "Keep this text" || !m.NewPending {
		t.Fatalf("first request discarded text: %+v", m)
	}
	m.NewPending = false // Cancel
	m.requestNew()
	if m.Notes != "Keep this text" || !m.NewPending {
		t.Fatalf("cancel failed to reset confirmation: %+v", m)
	}
	m.requestNew()
	if m.Notes != "" || m.NewPending {
		t.Fatalf("confirmation did not clear document: %+v", m)
	}
}

func TestFakeSaveEndsAndShowsAlert(t *testing.T) {
	var m Model
	start := time.Unix(100, 0)
	m.startSave(start)
	m.tickSave(start.Add(saveDuration / 2))
	if m.SaveUntil.IsZero() || m.Saved {
		t.Fatalf("save ended early: %+v", m)
	}
	m.tickSave(start.Add(saveDuration))
	if !m.SaveUntil.IsZero() || !m.Saved {
		t.Fatalf("save did not finish: %+v", m)
	}
}

func TestDataSortPermutesOrder(t *testing.T) {
	d := newDataSet(500)
	d.Sort.Column, d.Sort.Descending = 1, true
	d.sortRows()
	for i := 1; i < len(d.Order); i++ {
		if d.size[d.Order[i-1]] < d.size[d.Order[i]] {
			t.Fatalf("rows %d and %d out of order", i-1, i)
		}
	}
	d.Sort.Column, d.Sort.Descending = 0, false
	d.sortRows()
	if d.Names[d.Order[0]] != "file-00000.txt" {
		t.Fatalf("first by name = %s", d.Names[d.Order[0]])
	}
}

func TestSidebarOpensPages(t *testing.T) {
	m := Model{Page: "home"}
	m.openFile("data")
	if m.Page != "data" {
		t.Fatalf("page = %s: %+v", m.Page, m)
	}
	m.openFile("notes.txt")
	if m.Page != "data" || m.Status == "" {
		t.Fatalf("sample doc changed page: %+v", m)
	}
}

func TestModKeysFollowModifierKeys(t *testing.T) {
	var k modKeys
	if k = k.update(0, keyControlL, true); k.mods() != nefergui.ModCtrl {
		t.Fatalf("ctrl press = %v", k.mods())
	}
	if k = k.update(0, keyShiftL, true); k.mods() != nefergui.ModCtrl|nefergui.ModShift {
		t.Fatalf("shift press = %v", k.mods())
	}
	if k = k.update(nefergui.ModCtrl|nefergui.ModShift, keyShiftL, false); k.mods() != nefergui.ModCtrl {
		t.Fatalf("shift release = %v", k.mods())
	}
	if k = k.update(nefergui.ModCtrl, keyControlR, true); k.mods() != nefergui.ModCtrl {
		t.Fatalf("second ctrl press = %v", k.mods())
	}
	if k = k.update(nefergui.ModCtrl, keyControlL, false); k.mods() != nefergui.ModCtrl {
		t.Fatalf("one of two ctrl keys released = %v", k.mods())
	}
	if k = k.update(nefergui.ModCtrl, keyControlR, false); k.mods() != 0 {
		t.Fatalf("both ctrl keys released = %v", k.mods())
	}
	if k = k.update(nefergui.ModShift|nefergui.ModAlt, 'a', true); k.mods() != nefergui.ModShift {
		t.Fatalf("plain key resync = %v", k.mods())
	}
	if k = k.update(0, 'a', false); k.mods() != 0 {
		t.Fatalf("plain key without modifiers = %v", k.mods())
	}
}

func TestSidebarOpensTheOneSelectedItem(t *testing.T) {
	m := Model{Page: "home", Files: nefergui.Selection{Multiple: true}}
	m.Files.Set("home")
	m.Files.Toggle("settings")
	m.Files.Toggle("settings") // the lead is now settings, but only home is selected
	m.openSingle()
	if m.Page != "home" {
		t.Fatalf("opened %s, want home: %+v", m.Page, m)
	}
}
