package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"gpad/internal/app"
	"gpad/internal/buffer"

	"github.com/egoist/mygo/ui"
)

func editDoc(doc *buffer.Document, prefix string) {
	doc.Buffer.Edit(struct {
		Start, End int
		Text       string
	}{Start: 0, End: 0, Text: prefix})
	doc.CheckModified()
}

func TestMultiTabCloseConfirmation_CancelAndSaveAll(t *testing.T) {
	dir := t.TempDir()
	pathA := filepath.Join(dir, "a.txt")
	pathB := filepath.Join(dir, "b.txt")
	pathC := filepath.Join(dir, "c.txt")
	for _, p := range []string{pathA, pathB, pathC} {
		if err := os.WriteFile(p, []byte("orig"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	application := newTestApp(t)
	if err := application.OpenFile(pathA); err != nil {
		t.Fatal(err)
	}
	if err := application.OpenFile(pathB); err != nil {
		t.Fatal(err)
	}
	if err := application.OpenFile(pathC); err != nil {
		t.Fatal(err)
	}

	// Make a.txt and c.txt dirty via buffer edit; leave b.txt clean.
	editDoc(application.Tabs[0], "A:")
	editDoc(application.Tabs[2], "C:")

	gui := NewUI(application)
	tester := ui.NewTester(gui.Render, 960, 680)
	tester.Frame()

	// Closing all tabs should close clean b.txt immediately and prompt for a.txt (1 of 2 unsaved).
	gui.RequestCloseAllTabs()
	tester.Frame()

	if len(application.Tabs) != 2 {
		t.Fatalf("expected clean tab to close immediately leaving 2 dirty tabs, got %d", len(application.Tabs))
	}
	if !gui.confirmClose.Open || !tester.HasText("(1 of 2 unsaved)") {
		t.Fatalf("expected confirm dialog showing (1 of 2 unsaved), texts: %v", tester.Texts())
	}

	// Cancel keeps both dirty tabs untouched.
	if err := tester.Click("Cancel"); err != nil {
		t.Fatalf("Click Cancel: %v", err)
	}
	if gui.confirmClose.Open || len(application.Tabs) != 2 {
		t.Fatalf("expected cancel to preserve both dirty tabs, open=%v len=%d", gui.confirmClose.Open, len(application.Tabs))
	}

	// Re-open close-all confirmation and click Save All.
	gui.RequestCloseAllTabs()
	tester.Frame()
	if err := tester.Click("Save All"); err != nil {
		t.Fatalf("Click Save All: %v", err)
	}
	if gui.confirmClose.Open {
		t.Fatalf("expected modal closed after Save All")
	}

	gotA, _ := os.ReadFile(pathA)
	gotC, _ := os.ReadFile(pathC)
	if string(gotA) != "A:orig" || string(gotC) != "C:orig" {
		t.Fatalf("expected both dirty files saved, got A=%q C=%q", gotA, gotC)
	}
	if len(application.Tabs) != 1 || application.Tabs[0].Path != "" {
		t.Fatalf("expected reset to single untitled tab, got %d tabs", len(application.Tabs))
	}
}

func TestMultiTabCloseConfirmation_DontSaveAllAndEscape(t *testing.T) {
	dir := t.TempDir()
	pathA := filepath.Join(dir, "a.txt")
	pathB := filepath.Join(dir, "b.txt")
	_ = os.WriteFile(pathA, []byte("initialA"), 0o600)
	_ = os.WriteFile(pathB, []byte("initialB"), 0o600)

	application := newTestApp(t)
	_ = application.OpenFile(pathA)
	_ = application.OpenFile(pathB)
	editDoc(application.Tabs[0], "dirty-")
	editDoc(application.Tabs[1], "dirty-")

	gui := NewUI(application)
	tester := ui.NewTester(gui.Render, 960, 680)
	tester.Frame()

	// Escape dismisses confirmation cleanly without closing dirty tabs.
	gui.RequestCloseAllTabs()
	tester.Frame()
	tester.Key(0, ui.KeyEscape)
	if gui.confirmClose.Open || len(application.Tabs) != 2 {
		t.Fatalf("expected Escape to cancel close queue, open=%v len=%d", gui.confirmClose.Open, len(application.Tabs))
	}

	// Don't Save All must discard even buffer-modified tabs without writing dirty edits.
	gui.RequestCloseAllTabs()
	tester.Frame()
	if err := tester.Click("Don't Save All"); err != nil {
		t.Fatalf("Click Don't Save All: %v", err)
	}
	if gui.confirmClose.Open {
		t.Fatalf("expected modal closed after Don't Save All")
	}
	gotA, _ := os.ReadFile(pathA)
	gotB, _ := os.ReadFile(pathB)
	if string(gotA) != "initialA" || string(gotB) != "initialB" {
		t.Fatalf("expected discarded files unchanged on disk, got A=%q B=%q", gotA, gotB)
	}
	if len(application.Tabs) != 1 || application.Tabs[0].Path != "" || application.Tabs[0].IsDirty() {
		t.Fatalf("expected single clean untitled tab after discard all")
	}
}

func TestMultiTabDirectionalAndUnmodifiedClose(t *testing.T) {
	application := newTestApp(t)
	// Replace initial clean untitled tab behavior by naming 5 tabs.
	application.NewTab("t1.txt", "")
	application.NewTab("t2.txt", "")
	application.NewTab("t3.txt", "")
	application.NewTab("t4.txt", "")
	// Tabs: [0]=Untitled 1, [1]=t1, [2]=t2, [3]=t3, [4]=t4
	editDoc(application.Tabs[2], "keep-dirty")

	gui := NewUI(application)
	tester := ui.NewTester(gui.Render, 960, 680)
	tester.Frame()

	// Close unmodified tabs keeps only dirty t2.txt.
	gui.RequestCloseUnmodifiedTabs()
	tester.Frame()
	if len(application.Tabs) != 1 || application.Tabs[0].Title != "t2.txt" {
		t.Fatalf("expected only dirty t2.txt remaining, got %d tabs", len(application.Tabs))
	}

	// Add clean tabs around t2.txt and verify Left / Right / Others.
	application.NewTab("left.txt", "")
	application.NewTab("mid.txt", "")
	application.NewTab("right.txt", "")
	// Reorder? Currently [0]=t2(dirty), [1]=left, [2]=mid, [3]=right.
	gui.RequestCloseTabsToLeft(2)
	// Left of 2 is [0]=t2(dirty) and [1]=left(clean) -> left closes, t2 prompts!
	tester.Frame()
	if !gui.confirmClose.Open || gui.confirmClose.Doc.Title != "t2.txt" {
		t.Fatalf("expected confirm prompt for dirty left tab t2.txt")
	}
	if err := tester.Click("Cancel"); err != nil {
		t.Fatalf("Click Cancel: %v", err)
	}
	if len(application.Tabs) != 3 {
		t.Fatalf("expected 3 tabs after clean left closed and dirty canceled, got %d", len(application.Tabs))
	}
	// CloseTabsToRight of index 1 (mid.txt) closes right.txt cleanly.
	gui.RequestCloseTabsToRight(1)
	if len(application.Tabs) != 2 {
		t.Fatalf("expected 2 tabs after CloseTabsToRight, got %d", len(application.Tabs))
	}

	// Programmatic CloseOtherTabs via NewUI's OnConfirmClose must NOT discard dirty tabs.
	application.CloseOtherTabs(1)
	if len(application.Tabs) != 2 || application.Tabs[0].Title != "t2.txt" {
		t.Fatalf("expected OnConfirmClose=Cancel to protect dirty t2.txt from programmatic CloseOtherTabs")
	}
	// Suppress unused import warning on app if needed
	_ = app.CloseActionCancel
}

func TestToolbarSaveAllSavesEachDirtyFile(t *testing.T) {
	dir := t.TempDir()
	path1 := filepath.Join(dir, "one.txt")
	path2 := filepath.Join(dir, "two.txt")
	_ = os.WriteFile(path1, []byte("1"), 0o600)
	_ = os.WriteFile(path2, []byte("2"), 0o600)

	application := newTestApp(t)
	_ = application.OpenFile(path1)
	_ = application.OpenFile(path2)
	editDoc(application.Tabs[0], "first-")
	editDoc(application.Tabs[1], "second-")
	application.SwitchTab(1)

	gui := NewUI(application)
	gui.SaveAllFiles()

	got1, _ := os.ReadFile(path1)
	got2, _ := os.ReadFile(path2)
	if string(got1) != "first-1" || string(got2) != "second-2" {
		t.Fatalf("expected both dirty files saved to their respective paths, got %q and %q", got1, got2)
	}
	if application.Tabs[0].IsDirty() || application.Tabs[1].IsDirty() {
		t.Fatalf("expected both tabs marked clean after SaveAllFiles")
	}
}

func TestConfirmOnExitAndTabListOverflow(t *testing.T) {
	application := newTestApp(t)
	for i := 1; i <= 10; i++ {
		application.NewTab(fmt.Sprintf("f%d.txt", i), "")
	}
	editDoc(application.Tabs[2], "unsaved-exit")

	gui := NewUI(application)
	gui.confirmOnExit = true
	quitCount := 0
	gui.SetQuitHandler(func() { quitCount++ })

	tester := ui.NewTester(gui.Render, 960, 680)
	tester.Frame()

	// Overflow > 8 tabs shows tab-switcher button "▾".
	if !tester.HasText("▾") {
		t.Fatalf("expected overflow tab switcher button '▾' when >8 tabs are open")
	}
	if err := tester.Click("▾"); err != nil {
		t.Fatalf("Click tab list button: %v", err)
	}
	if err := tester.Click("f1.txt"); err != nil {
		t.Fatalf("Click f1.txt in tab list popover: %v", err)
	}
	if application.ActiveDocument().Title != "f1.txt" {
		t.Fatalf("expected ActiveDocument switched to f1.txt, got %s", application.ActiveDocument().Title)
	}

	// OS close interception must block quit and prompt for dirty tab.
	if !gui.InterceptWindowClose() {
		t.Fatalf("expected InterceptWindowClose to prevent immediate close when dirty tab exists")
	}
	tester.Frame()
	if !gui.confirmClose.Open || !gui.confirmClose.QuittingAfter || quitCount != 0 {
		t.Fatalf("expected confirmClose modal open with QuittingAfter=true, quitCount=%d", quitCount)
	}

	if err := tester.Click("Don't Save"); err != nil {
		t.Fatalf("Click Don't Save: %v", err)
	}
	if quitCount != 1 {
		t.Fatalf("expected quit handler invoked once after confirming exit, got %d", quitCount)
	}
}

func TestClosingLastTabKeepsWindowOpen(t *testing.T) {
	application := newTestApp(t)
	gui := NewUI(application)
	quitCount := 0
	gui.SetQuitHandler(func() { quitCount++ })
	tester := ui.NewTester(gui.Render, 960, 680)
	tester.Frame()

	first := application.ActiveDocument()
	tab, ok := tester.Find(first.Title)
	if !ok {
		t.Fatalf("missing tab %q", first.Title)
	}
	tester.Move(tab.X+tab.W/2, tab.Y+tab.H/2)
	if err := tester.Click("✕"); err != nil {
		t.Fatal(err)
	}
	second := application.ActiveDocument()
	if len(application.Tabs) != 1 || second == nil || second == first || quitCount != 0 {
		t.Fatalf("close button left %d tabs and triggered quit %d times", len(application.Tabs), quitCount)
	}

	tester.Key(ui.Cmd, ui.KeyW)
	third := application.ActiveDocument()
	if len(application.Tabs) != 1 || third == nil || third == second || quitCount != 0 {
		t.Fatalf("Ctrl+W left %d tabs and triggered quit %d times", len(application.Tabs), quitCount)
	}
}

func TestConfirmOnExitSaveKeepsTabOrderAndActiveTab(t *testing.T) {
	dir := t.TempDir()
	application := app.NewAppWithSessionDir(filepath.Join(dir, "session"))
	t.Cleanup(application.Stop)
	for _, name := range []string{"first.txt", "second.txt", "third.txt"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("original"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := application.OpenFile(path); err != nil {
			t.Fatal(err)
		}
	}
	editDoc(application.Tabs[0], "first ")
	editDoc(application.Tabs[1], "second ")

	gui := NewUI(application)
	gui.confirmOnExit = true
	quitCount := 0
	gui.SetQuitHandler(func() { quitCount++ })
	tester := ui.NewTester(gui.Render, 960, 680)
	if !gui.InterceptWindowClose() {
		t.Fatal("window close bypassed confirmation")
	}
	tester.Frame()
	if err := tester.Click("Save All"); err != nil {
		t.Fatal(err)
	}
	if quitCount != 1 {
		t.Fatalf("save all triggered quit %d times", quitCount)
	}
	application.Stop()

	restored := app.NewAppWithSessionDir(filepath.Join(dir, "session"))
	t.Cleanup(restored.Stop)
	if got := len(restored.Tabs); got != 3 || restored.ActiveTab != 2 {
		t.Fatalf("restored %d tabs, active index %d", got, restored.ActiveTab)
	}
	for i, want := range []string{"first original", "second original", "original"} {
		if got := restored.Tabs[i].Content(); got != want {
			t.Errorf("tab %d content = %q, want %q", i, got, want)
		}
	}
}
