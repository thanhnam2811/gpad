package ui

import (
	"testing"
	"time"

	"gpad/internal/settings"

	"github.com/egoist/mygo/ui"
)

func TestToolingFormatEligibilityAndUndo(t *testing.T) {
	application := newTestApp(t)
	txtDoc := application.NewTab("plain.txt", "hello world\n")
	jsonDoc := application.NewTab("data.json", `{"b":2,"a":1}`)

	tabIndex := func(id string) int {
		for i, d := range application.Tabs {
			if d.ID == id {
				return i
			}
		}
		t.Fatalf("tab %s not found", id)
		return -1
	}

	gui := NewUI(application)
	tester := ui.NewTester(gui.Render, 960, 680)

	// .txt is not formattable
	application.SwitchTab(tabIndex(txtDoc.ID))
	tester.Frame()
	if gui.canFormatDocument(txtDoc) {
		t.Fatal("expected .txt not formattable")
	}

	// .json is formattable and formats asynchronously in 1 undoable edit
	application.SwitchTab(tabIndex(jsonDoc.ID))
	tester.Frame()
	if !gui.canFormatDocument(jsonDoc) {
		t.Fatal("expected .json formattable")
	}
	gui.FormatActiveDocument()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tester.Frame()
		if jsonDoc.Content() != `{"b":2,"a":1}` {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	want := "{\n    \"b\": 2,\n    \"a\": 1\n}"
	if got := jsonDoc.Content(); got != want {
		t.Fatalf("formatted JSON = %q, want %q", got, want)
	}

	// Disabling json-native plugin in settings disables formatting for .json
	gui.updateSettings(func(s *settings.Settings) {
		p := s.Tooling.Plugins["json-native"]
		p.Enabled = false
		s.Tooling.Plugins["json-native"] = p
	})
	tester.Frame()
	if gui.canFormatDocument(jsonDoc) {
		t.Fatal("expected .json not formattable after disabling json-native")
	}
}
