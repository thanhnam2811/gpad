package settings

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestSettingsPersistenceAndSanitize(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "settings.json")
	mgr, err := NewManager(path)
	if err != nil {
		t.Fatalf("NewManager missing file failed: %v", err)
	}
	if got := mgr.Get(); got.DefaultLineEnding != "lf" || got.TabSize != 4 || got.FontSize != 13 || !got.AutoCloseBrackets {
		t.Fatalf("unexpected defaults: %+v", got)
	}
	v1 := mgr.Version()

	err = mgr.Update(func(s *Settings) {
		s.DefaultLineEnding = "crlf"
		s.WordWrap = true
		s.WrapColumn = 100
		s.TabSize = 2
		s.IndentStyle = "spaces"
		s.LineNumbers = "relative"
		s.ShowWhitespace = "trailing"
		s.AutoCloseBrackets = false
		s.TrimTrailingOnSave = true
		s.EnsureFinalNewline = true
		s.FontSize = 99 // clamped to 36
		s.Theme = "light"
		s.CloseBehavior = "confirm_on_exit"
	})
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	if mgr.Version() <= v1 {
		t.Fatalf("expected version to increment")
	}

	mgr2, err := NewManager(path)
	if err != nil {
		t.Fatalf("reload failed: %v", err)
	}
	got := mgr2.Get()
	if got.DefaultLineEnding != "crlf" || !got.WordWrap || got.WrapColumn != 100 || got.TabSize != 2 ||
		got.IndentStyle != "spaces" || got.LineNumbers != "relative" || got.ShowWhitespace != "trailing" ||
		got.AutoCloseBrackets || !got.TrimTrailingOnSave || !got.EnsureFinalNewline ||
		got.FontSize != 36 || got.Theme != "light" || got.CloseBehavior != "confirm_on_exit" {
		t.Fatalf("reloaded settings mismatch: %+v", got)
	}

	// Corrupt JSON falls back cleanly with error without panicking.
	if err := os.WriteFile(path, []byte("{bad-json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewManager(path); err == nil {
		t.Fatalf("expected error on corrupt JSON")
	}
}

func TestSettingsRecentFilesMRUAndCap(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	mgr, err := NewManager(path)
	if err != nil {
		t.Fatal(err)
	}

	base := t.TempDir()
	for i := 1; i <= 20; i++ {
		if err := mgr.AddRecent(filepath.Join(base, fmt.Sprintf("f%02d.txt", i))); err != nil {
			t.Fatal(err)
		}
	}
	recent := mgr.Get().RecentFiles
	if len(recent) != MaxRecentFiles {
		t.Fatalf("expected %d recent files, got %d", MaxRecentFiles, len(recent))
	}
	if filepath.Base(recent[0]) != "f20.txt" {
		t.Fatalf("expected newest at index 0, got %s", recent[0])
	}

	// Re-adding f10 promotes it without duplication.
	f10 := filepath.Join(base, "f10.txt")
	if err := mgr.AddRecent(f10); err != nil {
		t.Fatal(err)
	}
	recent = mgr.Get().RecentFiles
	if len(recent) != MaxRecentFiles || recent[0] != f10 {
		t.Fatalf("expected %s promoted to index 0, got %v", f10, recent)
	}

	if err := mgr.ClearRecent(); err != nil {
		t.Fatal(err)
	}
	if len(mgr.Get().RecentFiles) != 0 {
		t.Fatalf("expected recent files cleared")
	}
}

func TestSettingsFailedUpdateKeepsPublishedVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	manager, err := NewManager(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	version := manager.Version()
	if err := manager.Update(func(s *Settings) { s.TabSize = 8 }); err == nil {
		t.Fatal("expected writing over a directory to fail")
	}
	if got := manager.Get().TabSize; got != Defaults().TabSize {
		t.Fatalf("failed update published tab size %d", got)
	}
	if got := manager.Version(); got != version {
		t.Fatalf("failed update published version %d, want %d", got, version)
	}
}
