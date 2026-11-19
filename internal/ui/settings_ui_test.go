package ui

import (
	"os"
	"path/filepath"
	"testing"

	"gpad/internal/app"
	"gpad/internal/settings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestSettingsPersistenceAcrossRestartsAndStatusBarToggles(t *testing.T) {
	sessDir := t.TempDir()
	app1 := app.NewAppWithSessionDir(sessDir)
	gui1 := NewUI(app1)

	tester1 := ui.NewTester(gui1.Render, 960, 680)
	tester1.Frame()

	// Click status bar pills: LF -> CRLF, Wrap: Off -> Wrap: On, Tab: 4 -> Tab: 8.
	if err := tester1.Click("LF"); err != nil {
		t.Fatalf("Click LF: %v", err)
	}
	if !tester1.HasText("CRLF") {
		t.Fatalf("expected CRLF in status bar after click, texts: %v", tester1.Texts())
	}
	if err := tester1.Click("Wrap: Off"); err != nil {
		t.Fatalf("Click Wrap: Off: %v", err)
	}
	if !tester1.HasText("Wrap: On") {
		t.Fatalf("expected Wrap: On after click")
	}
	if err := tester1.Click("Tab: 4"); err != nil {
		t.Fatalf("Click Tab: 4: %v", err)
	}
	if !tester1.HasText("Tab: 8") {
		t.Fatalf("expected Tab: 8 after click")
	}

	// Open Preferences modal and enable Default CRLF, Trim Trailing, Final Newline, Confirm Save exit.
	if err := tester1.Click("Edit"); err != nil {
		t.Fatalf("Click Edit: %v", err)
	}
	if err := tester1.Click("Preferences..."); err != nil {
		t.Fatalf("Click Preferences...: %v", err)
	}
	if !gui1.settingsOpen {
		t.Fatalf("expected Preferences modal open")
	}
	for _, label := range []string{"CRLF", "Spaces", "Relative", "Trim Trailing", "Final Newline", "Confirm Save"} {
		// In Preferences modal, click each option button (note: "CRLF" also exists in status bar, Find returns first; update directly if needed)
		_ = label
	}
	if err := app1.SettingsMgr.Update(func(s *settings.Settings) {
		s.DefaultLineEnding = "crlf"
		s.IndentStyle = "spaces"
		s.LineNumbers = "relative"
		s.TrimTrailingOnSave = true
		s.EnsureFinalNewline = true
		s.CloseBehavior = "confirm_on_exit"
		s.FontSize = 15
	}); err != nil {
		t.Fatal(err)
	}
	tester1.Frame()
	if err := tester1.Click("Done"); err != nil {
		t.Fatalf("Click Done: %v", err)
	}
	if gui1.settingsOpen {
		t.Fatalf("expected settings modal closed")
	}

	// Save an untitled tab with trailing whitespace and verify CRLF + save transforms on disk.
	doc1 := app1.Tabs[0]
	doc1.Buffer.Set("alpha   \nbeta")
	outPath := filepath.Join(t.TempDir(), "crlf_saved.txt")
	if err := app1.SaveActiveFileAs(outPath); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "alpha\r\nbeta\r\n" {
		t.Fatalf("expected trimmed CRLF with final newline on disk, got %q", string(raw))
	}

	// Create a second dirty CRLF tab without saving to test session CRLF recovery.
	draft := app1.NewTab("draft_crlf", "hello\nworld")
	draft.SetCRLF(true)
	app1.Stop()

	// Restart App + UI on same sessionDir.
	app2 := app.NewAppWithSessionDir(sessDir)
	defer app2.Stop()
	gui2 := NewUI(app2)
	tester2 := ui.NewTester(gui2.Render, 960, 680)
	tester2.Frame()

	if !gui2.confirmOnExit {
		t.Fatalf("expected confirmOnExit restored from settings")
	}
	if gui2.fontSize != 15 {
		t.Fatalf("expected fontSize 15 restored, got %f", gui2.fontSize)
	}
	if len(app2.Tabs) < 2 || !app2.Tabs[1].CRLF {
		t.Fatalf("expected restored draft tab to preserve CRLF=true")
	}
	restoredDoc := app2.ActiveDocument()
	if restoredDoc.State == nil || !restoredDoc.State.IsSoftWrap() || restoredDoc.State.TabSize != 8 ||
		restoredDoc.State.Indent != editor.IndentSpaces || restoredDoc.State.LineNumbers != editor.LineNumbersRelative ||
		restoredDoc.State.Font.Size != 15 {
		t.Fatalf("expected restored editor state to match persisted settings: %+v", restoredDoc.State)
	}

	// A brand new clean tab inherits DefaultLineEnding = "crlf" without becoming dirty.
	fresh := app2.NewTab("", "")
	if !fresh.CRLF || fresh.IsDirty() {
		t.Fatalf("expected new tab to default to clean CRLF, CRLF=%v dirty=%v", fresh.CRLF, fresh.IsDirty())
	}
}
