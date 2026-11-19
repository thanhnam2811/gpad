package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSplitMarkdownChunksFenceSafe(t *testing.T) {
	pad := strings.Repeat("word ", 600) + "\n\n"
	src := "# Heading One\n\n" + pad + "```go\n// # comment inside fence\n\nfunc keepTogether() {}\n```\n\n# Heading Two\n\n" + pad + "End paragraph.\n"
	chunks := splitMarkdownChunks(src, 2048)
	if len(chunks) < 2 {
		t.Fatalf("expected multiple chunks, got %d", len(chunks))
	}
	if strings.Join(chunks, "") != src {
		t.Fatalf("joined chunks do not match original source")
	}
	for i, ch := range chunks {
		if strings.Count(ch, "```")%2 != 0 {
			t.Fatalf("chunk %d broke a fenced code block:\n%s", i, ch)
		}
	}
}

func TestMarkdownPreviewModesLinksAndLiveSync(t *testing.T) {
	dir := t.TempDir()
	subDir := filepath.Join(dir, "sub")
	if err := os.MkdirAll(subDir, 0o700); err != nil {
		t.Fatal(err)
	}
	linkedPath := filepath.Join(subDir, "notes.md")
	if err := os.WriteFile(linkedPath, []byte("# Linked Note\nHello from linked file.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mainPath := filepath.Join(dir, "readme.md")
	content := "# Preview Heading\n\nVisit [GoSite](https://go.dev) or [SubNote](sub/notes.md).\n"
	if err := os.WriteFile(mainPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	application := newTestApp(t)
	if err := application.OpenFile(mainPath); err != nil {
		t.Fatal(err)
	}
	gui := NewUI(application)
	tester := ui.NewTester(gui.Render, 960, 680)
	tester.Frame()

	// Toggle split preview via Ctrl+Shift+V shortcut.
	tester.Key(ui.Cmd|ui.Shift, ui.KeyV)
	if gui.previewMode != PreviewSplit {
		t.Fatalf("expected PreviewSplit after Ctrl+Shift+V, got %v", gui.previewMode)
	}
	if !tester.HasText("Preview Heading") {
		t.Fatalf("expected rendered markdown heading in split preview, texts: %v", tester.Texts())
	}

	// Live edit in editor buffer updates preview.
	doc := application.ActiveDocument()
	doc.Buffer.Edit(struct {
		Start, End int
		Text       string
	}{Start: doc.Len(), End: doc.Len(), Text: "\n## Live Updated Section\n"})
	tester.Frame()
	if !tester.HasText("Live Updated Section") {
		t.Fatalf("expected live edit reflected in markdown preview")
	}

	// Switch to Full preview via Ctrl+Alt+V.
	tester.Key(ui.Cmd|ui.Alt, ui.KeyV)
	if gui.previewMode != PreviewFull {
		t.Fatalf("expected PreviewFull after Ctrl+Alt+V, got %v", gui.previewMode)
	}

	// Click external link -> opens URL.
	if err := tester.Click("GoSite"); err != nil {
		t.Fatalf("Click GoSite link: %v", err)
	}
	if got := tester.OpenedURLs(); !slices.Equal(got, []string{"https://go.dev"}) {
		t.Fatalf("expected opened URL https://go.dev, got %v", got)
	}

	// Click relative file link -> opens sub/notes.md in a new tab.
	if err := tester.Click("SubNote"); err != nil {
		t.Fatalf("Click SubNote link: %v", err)
	}
	if application.ActiveDocument().Path != linkedPath {
		t.Fatalf("expected active tab switched to %s, got %s", linkedPath, application.ActiveDocument().Path)
	}
}

func TestMarkdownPreviewLargeVirtualized(t *testing.T) {
	largeMD := buildMarkdownSample(40 * 1024)
	application := newTestApp(t)
	application.NewTab("large.md", largeMD)
	gui := NewUI(application)
	gui.ToggleMarkdownPreviewFull()

	tester := ui.NewTester(gui.Render, 960, 680)
	tester.Frame()

	if len(gui.mdCache.chunks) < 4 {
		t.Fatalf("expected virtualized chunks >= 4 for 40KB doc, got %d", len(gui.mdCache.chunks))
	}
	if !tester.HasText("Title 0") {
		t.Fatalf("expected first heading rendered in virtualized preview")
	}
}
