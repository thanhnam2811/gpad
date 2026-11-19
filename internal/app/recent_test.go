package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAppReopenClosedTab(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.go")
	if err := os.WriteFile(path, []byte("package main\nfunc main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	a := NewAppWithSessionDir(t.TempDir())
	defer a.Stop()

	// Blank initial untitled tab should not enter closed stack.
	if err := a.OpenFile(path); err != nil {
		t.Fatal(err)
	}
	a.NewTab("notes.txt", "keep this draft")
	a.ActiveDocument().InitCRLF(true)
	draftID := a.ActiveDocument().ID

	// Close draft tab via ForceCloseTabsByIDs, then close file tab via CloseTab.
	a.ForceCloseTabsByIDs([]string{draftID})
	if !a.CloseTab(0) {
		t.Fatalf("expected file tab to close cleanly")
	}

	// Reopen #1 -> sample.go
	re1, err := a.ReopenClosedTab()
	if err != nil || re1 == nil || re1.Path != path {
		t.Fatalf("expected reopened %s, got %+v err=%v", path, re1, err)
	}

	// Reopen #2 -> notes.txt draft with CRLF preserved
	re2, err := a.ReopenClosedTab()
	if err != nil || re2 == nil || re2.Title != "notes.txt" || re2.Content() != "keep this draft" || !re2.CRLF {
		t.Fatalf("expected reopened notes.txt CRLF draft, got %+v err=%v", re2, err)
	}

	// Stack now empty -> returns nil, nil
	re3, err := a.ReopenClosedTab()
	if err != nil || re3 != nil {
		t.Fatalf("expected empty closed stack, got %+v err=%v", re3, err)
	}
}

func TestAppRecentFilesMRU(t *testing.T) {
	dir := t.TempDir()
	p1 := filepath.Join(dir, "one.txt")
	p2 := filepath.Join(dir, "two.txt")
	_ = os.WriteFile(p1, []byte("1"), 0o600)
	_ = os.WriteFile(p2, []byte("2"), 0o600)

	a := NewAppWithSessionDir(t.TempDir())
	defer a.Stop()

	if err := a.OpenFile(p1); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenFile(p2); err != nil {
		t.Fatal(err)
	}
	recent := a.RecentFiles()
	if len(recent) != 2 || recent[0] != p2 || recent[1] != p1 {
		t.Fatalf("unexpected recent MRU: %v", recent)
	}

	// Re-opening p1 promotes it to the top.
	if err := a.OpenFile(p1); err != nil {
		t.Fatal(err)
	}
	recent = a.RecentFiles()
	if len(recent) != 2 || recent[0] != p1 {
		t.Fatalf("expected %s promoted to front, got %v", p1, recent)
	}

	if err := a.ClearRecentFiles(); err != nil {
		t.Fatal(err)
	}
	if len(a.RecentFiles()) != 0 {
		t.Fatalf("expected recent cleared")
	}
}

func TestAppExternalChangeDetectionAndReload(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "watched.txt")
	if err := os.WriteFile(p, []byte("v1"), 0o600); err != nil {
		t.Fatal(err)
	}

	a := NewAppWithSessionDir(t.TempDir())
	defer a.Stop()

	if err := a.OpenFile(p); err != nil {
		t.Fatal(err)
	}
	doc := a.ActiveDocument()
	if doc.HasExternalChange() {
		t.Fatalf("expected no external change initially")
	}

	// Simulate external modification with bumped mtime & size.
	if err := os.WriteFile(p, []byte("v2-updated"), 0o600); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(p, future, future)

	a.CheckExternalChanges()
	if !doc.HasExternalChange() {
		t.Fatalf("expected HasExternalChange true after external edit")
	}

	// Acknowledge keeps current buffer and resets baseline stat.
	doc.AcknowledgeExternalChange()
	if doc.HasExternalChange() {
		t.Fatalf("expected HasExternalChange false after AcknowledgeExternalChange")
	}

	// A second external edit triggers again and ReloadDocument updates content.
	if err := os.WriteFile(p, []byte("v3-reloaded"), 0o600); err != nil {
		t.Fatal(err)
	}
	future2 := future.Add(2 * time.Second)
	_ = os.Chtimes(p, future2, future2)
	a.CheckExternalChanges()
	if !doc.HasExternalChange() {
		t.Fatalf("expected HasExternalChange true on second external edit")
	}

	if err := a.ReloadDocument(doc); err != nil {
		t.Fatal(err)
	}
	if doc.HasExternalChange() || doc.IsDirty() || doc.Content() != "v3-reloaded" {
		t.Fatalf("unexpected doc state after reload: changed=%v dirty=%v content=%q", doc.HasExternalChange(), doc.IsDirty(), doc.Content())
	}
}
