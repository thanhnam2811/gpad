package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestQuickOpenKeyboardLineAndDuplicatePaths(t *testing.T) {
	application := newTestApp(t)
	first := filepath.Join(t.TempDir(), "same.txt")
	second := filepath.Join(t.TempDir(), "same.txt")
	for _, path := range []string{first, second} {
		if err := os.WriteFile(path, []byte("one\ntwo\nthree\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := application.OpenFile(path); err != nil {
			t.Fatal(err)
		}
	}
	untitled := application.NewTab("", "draft")
	gui := NewUI(application)
	tester := ui.NewTester(gui.Render, 960, 680)
	tester.Frame()

	tester.Key(ui.Cmd, ui.KeyP)
	tester.Type("same.txt:3")
	if !gui.quickOpen.open || !tester.HasText(first) || !tester.HasText(second) {
		t.Fatalf("expected distinct paths in Quick Open, texts: %v", tester.Texts())
	}
	tester.Key(0, ui.KeyDown)
	tester.Key(0, ui.KeyEnter)
	doc := application.ActiveDocument()
	if gui.quickOpen.open || doc.Path != second || len(application.Tabs) != 3 {
		t.Fatalf("expected to activate the second matching existing file, active path: %q", doc.Path)
	}
	if line, col := doc.CaretPosition(); line != 3 || col != 1 {
		t.Fatalf("caret = %d:%d, want 3:1", line, col)
	}

	tester.Key(ui.Cmd, ui.KeyP)
	tester.Type(untitled.Title)
	if err := tester.Click("Open " + untitled.Title); err != nil {
		t.Fatal(err)
	}
	if gui.quickOpen.open || application.ActiveDocument() != untitled {
		t.Fatal("clicking the untitled result did not activate its tab")
	}
}

func TestQuickOpenMissingRecentAndEscape(t *testing.T) {
	application := newTestApp(t)
	path := filepath.Join(t.TempDir(), "lost.txt")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := application.OpenFile(path); err != nil {
		t.Fatal(err)
	}
	application.CloseTab(0)
	active := application.ActiveDocument()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}

	gui := NewUI(application)
	tester := ui.NewTester(gui.Render, 960, 680)
	tester.Frame()
	if err := tester.Click("File"); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click("Quick Open..."); err != nil {
		t.Fatal(err)
	}
	tester.Type("lost")
	tester.Key(0, ui.KeyEnter)
	if !gui.quickOpen.open || !tester.HasText("Open failed:") || application.ActiveDocument() != active {
		t.Fatalf("missing recent file should keep the picker and active tab, texts: %v", tester.Texts())
	}
	tester.Key(0, ui.KeyEscape)
	if gui.quickOpen.open || application.ActiveDocument() != active {
		t.Fatal("Escape did not dismiss Quick Open")
	}
}

func TestQuickOpenFromCommandPalette(t *testing.T) {
	gui := NewUI(newTestApp(t))
	tester := ui.NewTester(gui.Render, 960, 680)
	tester.Frame()
	tester.Key(ui.Cmd|ui.Shift, ui.KeyP)
	tester.Type("quick open")
	if err := tester.Click("File: Quick Open..."); err != nil {
		t.Fatal(err)
	}
	if gui.palette.open || !gui.quickOpen.open {
		t.Fatal("Quick Open did not replace the command palette")
	}
}
