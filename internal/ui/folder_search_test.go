package ui

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestFindInFolderOpensGroupedMatchAtByteColumn(t *testing.T) {
	root := t.TempDir()
	first := filepath.Join(root, "a.txt")
	nested := filepath.Join(root, "nested")
	if err := os.Mkdir(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	for path, content := range map[string]string{
		first:                             "header\r\nπ needle found\r\nneedle again\r\n",
		filepath.Join(nested, "b.txt"):    "another needle\n",
		filepath.Join(root, "binary.bin"): "needle\x00",
	} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	application := newTestApp(t)
	gui := NewUI(application)
	gui.folderSearch.root = root
	tester := ui.NewTester(gui.Render, 960, 680)
	tester.Frame()
	tester.Key(ui.Cmd|ui.Shift, ui.KeyF)
	if !gui.folderSearch.open {
		t.Fatal("Ctrl+Shift+F did not open folder search")
	}
	tester.Type("needle")
	tester.Key(0, ui.KeyEnter)
	waitFolderSearch(t, gui, tester)
	for _, want := range []string{"a.txt", "nested/b.txt", "3 matches", "1 skipped", "1 non-text"} {
		if !tester.HasText(want) {
			t.Fatalf("expected %q, texts: %v", want, tester.Texts())
		}
	}
	if err := tester.Click("Open a.txt:2:4"); err != nil {
		t.Fatal(err)
	}
	if gui.folderSearch.open {
		t.Fatal("selecting result did not close folder search")
	}
	doc := application.ActiveDocument()
	if doc.Path != first {
		t.Fatalf("opened %q, want %q", doc.Path, first)
	}
	if line, col := doc.CaretPosition(); line != 2 || col != 4 {
		t.Fatalf("caret = %d:%d, want 2:4", line, col)
	}
}

func TestFindInFolderCancelAndReplacementIgnoreStaleCompletion(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "fresh.txt"), []byte("new query\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gui := NewUI(newTestApp(t))
	tester := ui.NewTester(gui.Render, 960, 680)
	tester.Frame()
	tester.Key(ui.Cmd|ui.Shift, ui.KeyF)
	state := &gui.folderSearch
	state.root = root

	// Install an occupied worker without racing disk latency, then allow its
	// obsolete result to arrive after a replacement has been requested.
	old := &folderSearchRequest{root: root, query: "obsolete"}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan folderSearchResult, 1)
	state.request = old
	state.worker = &folderSearchWorker{request: old, cancel: cancel, done: done}
	tester.Frame()
	if err := tester.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	if ctx.Err() != context.Canceled || !tester.HasText("Search canceled") {
		t.Fatal("Cancel did not stop the active search")
	}
	state.query = "new query"
	tester.Frame()
	if err := tester.Click("Start folder search"); err != nil {
		t.Fatal(err)
	}
	done <- folderSearchResult{status: "obsolete"}
	waitFolderSearch(t, gui, tester)
	if tester.HasText("obsolete") || !tester.HasText("fresh.txt") {
		t.Fatalf("replacement did not ignore the first result: %v", tester.Texts())
	}
	tester.Key(0, ui.KeyEscape)
	if state.open || state.result != nil || state.root != root {
		t.Fatal("Escape did not close the search and preserve its folder")
	}
}

func TestFindInFolderMenuAndPaletteReportInvalidFolder(t *testing.T) {
	gui := NewUI(newTestApp(t))
	tester := ui.NewTester(gui.Render, 960, 680)
	tester.Frame()
	if err := tester.Click("Search"); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click("Find in Folder..."); err != nil {
		t.Fatal(err)
	}
	if !gui.folderSearch.open {
		t.Fatal("Search menu did not open folder search")
	}
	tester.Key(0, ui.KeyEscape)

	tester.Key(ui.Cmd|ui.Shift, ui.KeyP)
	tester.Type("find in folder")
	if err := tester.Click("Search: Find in Folder..."); err != nil {
		t.Fatal(err)
	}
	if !gui.folderSearch.open || gui.palette.open {
		t.Fatal("command palette did not open folder search")
	}
	gui.folderSearch.root = filepath.Join(t.TempDir(), "missing")
	tester.Type("needle")
	tester.Key(0, ui.KeyEnter)
	waitFolderSearch(t, gui, tester)
	if !tester.HasText("Search failed:") {
		t.Fatalf("missing invalid folder error: %v", tester.Texts())
	}
}

func waitFolderSearch(t *testing.T, gui *UI, tester *ui.Tester) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for gui.folderSearch.result == nil && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
		tester.Frame()
	}
	if gui.folderSearch.result == nil {
		t.Fatal("folder search did not finish")
	}
}
