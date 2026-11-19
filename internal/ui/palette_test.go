package ui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestCommandPaletteFilterAndExecute(t *testing.T) {
	application := newTestApp(t)
	application.NewTab("main.go", "package main\n")
	gui := NewUI(application)

	tester := ui.NewTester(gui.Render, 960, 680)
	tester.Frame()

	// Ctrl+Shift+P opens Command Palette.
	tester.Key(ui.Cmd|ui.Shift, ui.KeyP)
	if !gui.palette.open || !tester.HasText("Command Palette") {
		t.Fatalf("expected Command Palette open, texts: %v", tester.Texts())
	}

	// Type filter query for Word Wrap and run via click.
	tester.Type("wrap")
	tester.Frame()
	if !tester.HasText("View: Toggle Word Wrap") {
		t.Fatalf("expected filtered command 'View: Toggle Word Wrap', texts: %v", tester.Texts())
	}
	if err := tester.Click("View: Toggle Word Wrap"); err != nil {
		t.Fatalf("Click View: Toggle Word Wrap: %v", err)
	}
	if gui.palette.open {
		t.Fatalf("expected palette closed after running action")
	}
	if !tester.HasText("Wrap: On") {
		t.Fatalf("expected Word Wrap toggled on via Command Palette")
	}

	// Re-open, exercise arrow navigation and Escape dismissal.
	tester.Key(ui.Cmd|ui.Shift, ui.KeyP)
	tester.Key(0, ui.KeyDown)
	if gui.palette.selected != 1 {
		t.Fatalf("expected selected index 1 after KeyDown, got %d", gui.palette.selected)
	}
	tester.Key(0, ui.KeyUp)
	if gui.palette.selected != 0 {
		t.Fatalf("expected selected index 0 after KeyUp, got %d", gui.palette.selected)
	}
	tester.Key(0, ui.KeyEscape)
	if gui.palette.open {
		t.Fatalf("expected palette closed on Escape")
	}
}

func TestExternalChangeBannerReloadAndKeep(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "live.txt")
	if err := os.WriteFile(path, []byte("initial"), 0o600); err != nil {
		t.Fatal(err)
	}

	application := newTestApp(t)
	if err := application.OpenFile(path); err != nil {
		t.Fatal(err)
	}
	doc := application.ActiveDocument()
	gui := NewUI(application)
	tester := ui.NewTester(gui.Render, 960, 680)
	tester.Frame()

	// Modify file externally.
	if err := os.WriteFile(path, []byte("from-disk"), 0o600); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(path, future, future)
	application.CheckExternalChanges()
	tester.Frame()

	if !tester.HasText("File changed on disk") {
		t.Fatalf("expected external change banner visible, texts: %v", tester.Texts())
	}

	// Keep Current dismisses banner.
	if err := tester.Click("Keep Current"); err != nil {
		t.Fatalf("Click Keep Current: %v", err)
	}
	if tester.HasText("File changed on disk") {
		t.Fatalf("expected banner dismissed after Keep Current")
	}

	// Modify again and click Reload.
	if err := os.WriteFile(path, []byte("reloaded-body"), 0o600); err != nil {
		t.Fatal(err)
	}
	future2 := future.Add(2 * time.Second)
	_ = os.Chtimes(path, future2, future2)
	application.CheckExternalChanges()
	tester.Frame()

	if err := tester.Click("Reload"); err != nil {
		t.Fatalf("Click Reload: %v", err)
	}
	if doc.Content() != "reloaded-body" || tester.HasText("File changed on disk") {
		t.Fatalf("expected reloaded body and cleared banner, got %q", doc.Content())
	}
}

func TestRecentFilesInFileMenu(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "recent_demo.go")
	_ = os.WriteFile(path, []byte("package demo\n"), 0o600)

	application := newTestApp(t)
	if err := application.OpenFile(path); err != nil {
		t.Fatal(err)
	}
	gui := NewUI(application)
	tester := ui.NewTester(gui.Render, 960, 680)
	tester.Frame()

	if err := tester.Click("File"); err != nil {
		t.Fatalf("Click File: %v", err)
	}
	if !tester.HasText("Recent: recent_demo.go") {
		t.Fatalf("expected recent file entry in File menu, texts: %v", tester.Texts())
	}
	if err := tester.Click("Clear Recent Files"); err != nil {
		t.Fatalf("Click Clear Recent Files: %v", err)
	}
	if len(application.RecentFiles()) != 0 {
		t.Fatalf("expected recent files cleared from File menu")
	}
}
