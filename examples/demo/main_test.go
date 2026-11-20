package main

import (
	"bnema.dev/nefergui"
	"testing"
	"time"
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
		t.Fatalf("page = %s", m.Page)
	}
	m.openFile("notes.txt")
	if m.Page != "data" || m.Status == "" {
		t.Fatalf("sample doc changed page: %+v", m.Page)
	}
}

func TestTrackModsFollowsModifierKeys(t *testing.T) {
	if got := trackMods(0, keyControlL, true); got != nefergui.ModCtrl {
		t.Fatalf("ctrl press = %v", got)
	}
	if got := trackMods(nefergui.ModCtrl|nefergui.ModShift, keyControlR, false); got != nefergui.ModShift {
		t.Fatalf("ctrl release = %v", got)
	}
	if got := trackMods(nefergui.ModShift|nefergui.ModAlt, 'a', true); got != nefergui.ModShift {
		t.Fatalf("plain key = %v", got)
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
