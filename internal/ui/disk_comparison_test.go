package ui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestCompareWithDiskFromExternalChangePreservesEditor(t *testing.T) {
	application := newTestApp(t)
	path := filepath.Join(t.TempDir(), "changed.txt")
	if err := os.WriteFile(path, []byte("header\nold line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := application.OpenFile(path); err != nil {
		t.Fatal(err)
	}
	doc := application.ActiveDocument()
	editDoc(doc, "draft\n")
	doc.State.GoTo(editor.Pos{Line: 1, Col: 3})
	wantCaret := doc.State.CursorPos()
	wantContent := doc.Content()

	diskText := "header\nchanged on disk\n"
	if err := os.WriteFile(path, []byte(diskText), 0o600); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(path, future, future); err != nil {
		t.Fatal(err)
	}
	application.CheckExternalChanges()

	gui := NewUI(application)
	tester := ui.NewTester(gui.Render, 960, 680)
	tester.Frame()
	if err := tester.Click("Compare"); err != nil {
		t.Fatal(err)
	}
	result := waitDiskComparison(t, gui, tester)
	if result.err != nil || result.view == nil {
		t.Fatalf("compare failed: %v", result.err)
	}
	view := result.view
	if view.Editable || view.Layout != editor.DiffSplit || view.Old.String() != diskText || view.New.String() != wantContent {
		t.Fatal("expected detached read-only disk/editor panes")
	}
	if !tester.HasText("Disk · LF") || !tester.HasText("Editor · LF") {
		t.Fatalf("missing diff panes: %v", tester.Texts())
	}
	tester.ClickAt(600, 130)
	tester.Type("discarded input")
	if view.New.String() != wantContent || doc.Content() != wantContent {
		t.Fatal("typing into the comparison changed the editor")
	}
	if err := tester.Click("Back"); err != nil {
		t.Fatal(err)
	}
	if gui.diskComparison.open || application.ActiveDocument() != doc ||
		doc.State.CursorPos() != wantCaret || !doc.IsDirty() || !doc.HasExternalChange() {
		t.Fatal("closing comparison changed the document, caret, or edit status")
	}
}

func TestCompareWithDiskShowsIdenticalAndEOLDifferences(t *testing.T) {
	application := newTestApp(t)
	path := filepath.Join(t.TempDir(), "eol.txt")
	if err := os.WriteFile(path, []byte("one\r\ntwo\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := application.OpenFile(path); err != nil {
		t.Fatal(err)
	}
	doc := application.ActiveDocument()
	gui := NewUI(application)
	tester := ui.NewTester(gui.Render, 960, 680)
	tester.Frame()

	if err := tester.Click("Document"); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click("Compare with Disk"); err != nil {
		t.Fatal(err)
	}
	waitDiskComparison(t, gui, tester)
	if !tester.HasText("Editor and disk are identical") {
		t.Fatalf("missing identical status: %v", tester.Texts())
	}
	tester.Key(0, ui.KeyEscape)
	if gui.diskComparison.open {
		t.Fatal("Escape did not dismiss comparison")
	}

	doc.SetCRLF(false)
	tester.Key(ui.Cmd|ui.Shift, ui.KeyP)
	tester.Type("compare with disk")
	if err := tester.Click("Document: Compare with Disk"); err != nil {
		t.Fatal(err)
	}
	waitDiskComparison(t, gui, tester)
	if !tester.HasText("Only line endings differ") || !tester.HasText("Disk · CRLF") || !tester.HasText("Editor · LF") {
		t.Fatalf("missing EOL difference: %v", tester.Texts())
	}
}

func TestCompareWithDiskUnavailableAndStale(t *testing.T) {
	application := newTestApp(t)
	path := filepath.Join(t.TempDir(), "removed.txt")
	if err := os.WriteFile(path, []byte("original\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := application.OpenFile(path); err != nil {
		t.Fatal(err)
	}
	doc := application.ActiveDocument()
	other := application.NewTab("other.txt", "draft")
	application.SwitchTab(0)

	gui := NewUI(application)
	tester := ui.NewTester(gui.Render, 960, 680)
	tester.Frame()
	gui.compareWithDisk(doc)
	tester.Frame()
	application.SwitchTab(1)
	tester.Frame()
	if gui.diskComparison.open || application.ActiveDocument() != other {
		t.Fatal("changing tabs did not prevent a stale comparison")
	}

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	application.SwitchTab(0)
	gui.compareWithDisk(doc)
	tester.Frame()
	result := waitDiskComparison(t, gui, tester)
	if result.err == nil || result.view != nil || !tester.HasText("Compare failed:") {
		t.Fatalf("unavailable disk file did not report an error: %v", tester.Texts())
	}
	if doc.Content() != "original\n" {
		t.Fatal("compare failure mutated the editor")
	}
}

func waitDiskComparison(t *testing.T, gui *UI, tester *ui.Tester) *diskComparisonResult {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for gui.diskComparison.result == nil && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
		tester.Frame()
	}
	if gui.diskComparison.result == nil {
		t.Fatal("comparison did not finish")
	}
	return gui.diskComparison.result
}
