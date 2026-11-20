package main

import (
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
