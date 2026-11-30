package ui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestFloatingPreviewButtonVisibilityByFileType(t *testing.T) {
	application := newTestApp(t)
	txtDoc := application.NewTab("notes.txt", "plain text\n")
	mdDoc := application.NewTab("readme.md", "# Hello\n")
	svgDoc := application.NewTab("icon.svg", `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><circle cx="12" cy="12" r="10"/></svg>`)
	htmlDoc := application.NewTab("index.html", "<h1>Hello HTML</h1>")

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

	// 1. .txt -> floating 3-icon preview switch must be hidden
	application.SwitchTab(tabIndex(txtDoc.ID))
	tester.Frame()
	if _, ok := tester.Find("Split"); ok {
		t.Fatalf("expected floating preview switch to be hidden for .txt")
	}

	// 2. .md -> 3-icon switch visible; clicking Split / Full / Code switches directly
	application.SwitchTab(tabIndex(mdDoc.ID))
	tester.Frame()
	for _, lbl := range []string{"Code", "Split", "Full"} {
		if _, ok := tester.Find(lbl); !ok {
			t.Fatalf("expected floating switch button %q visible for .md, texts=%v", lbl, tester.Texts())
		}
	}
	if err := tester.Click("Split"); err != nil {
		t.Fatalf("click Split on .md: %v", err)
	}
	if gui.previewMode != PreviewSplit {
		t.Fatalf("expected PreviewSplit after clicking Split, got %v", gui.previewMode)
	}
	if err := tester.Click("Full"); err != nil {
		t.Fatalf("click Full on .md: %v", err)
	}
	if gui.previewMode != PreviewFull {
		t.Fatalf("expected PreviewFull after clicking Full, got %v", gui.previewMode)
	}
	if err := tester.Click("Code"); err != nil {
		t.Fatalf("click Code on .md: %v", err)
	}
	if gui.previewMode != PreviewOff {
		t.Fatalf("expected PreviewOff after clicking Code, got %v", gui.previewMode)
	}

	// 3. .svg -> floating 3-icon switch visible and switches to Split
	application.SwitchTab(tabIndex(svgDoc.ID))
	tester.Frame()
	if err := tester.Click("Split"); err != nil {
		t.Fatalf("click Split on .svg: %v", err)
	}
	if gui.previewMode != PreviewSplit {
		t.Fatalf("expected PreviewSplit for .svg, got %v", gui.previewMode)
	}

	// 4. .html -> floating 3-icon switch visible
	application.SwitchTab(tabIndex(htmlDoc.ID))
	tester.Frame()
	if _, ok := tester.Find("Full"); !ok {
		t.Fatalf("expected floating switch button Full visible for .html")
	}

	// 5. Switching back to .txt hides floating switch
	application.SwitchTab(tabIndex(txtDoc.ID))
	tester.Frame()
	if _, ok := tester.Find("Split"); ok {
		t.Fatalf("expected floating preview switch hidden when switching back to .txt")
	}
}

func TestAdditionalFileTypePreviews(t *testing.T) {
	application := newTestApp(t)
	csvDoc := application.NewTab("data.csv", "name,role\nAlice,admin\nBob,user\n")
	tsvDoc := application.NewTab("data.tsv", "id\tstatus\n42\tok\n")
	jsonDoc := application.NewTab("config.json", `{"app":"gpad","fast":true}`)
	badJSONDoc := application.NewTab("broken.json", `{"app":}`)
	xhtmlDoc := application.NewTab("page.xhtml", "<html><body><p>XHTML</p></body></html>")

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

	// CSV -> Split table preview
	application.SwitchTab(tabIndex(csvDoc.ID))
	tester.Frame()
	if err := tester.Click("Split"); err != nil {
		t.Fatalf("click Split on .csv: %v", err)
	}
	if !tester.HasText("Alice") || !tester.HasText("admin") {
		t.Fatalf("expected CSV cell values in table preview, texts=%v", tester.Texts())
	}

	// TSV -> Full table preview
	application.SwitchTab(tabIndex(tsvDoc.ID))
	tester.Frame()
	if err := tester.Click("Full"); err != nil {
		t.Fatalf("click Full on .tsv: %v", err)
	}
	if !tester.HasText("42") || !tester.HasText("ok") {
		t.Fatalf("expected TSV cell values in table preview, texts=%v", tester.Texts())
	}

	// JSON -> formatted preview
	application.SwitchTab(tabIndex(jsonDoc.ID))
	tester.Frame()
	if gui.jsonCache.errMsg != "" {
		t.Fatalf("unexpected JSON parse error: %s", gui.jsonCache.errMsg)
	}

	// Broken JSON -> inline error message
	application.SwitchTab(tabIndex(badJSONDoc.ID))
	tester.Frame()
	if !tester.HasText("JSON preview error") {
		t.Fatalf("expected JSON preview error message for broken.json, texts=%v", tester.Texts())
	}

	// XHTML -> HTML preview kind
	if got := previewKindForDoc(xhtmlDoc); got != PreviewKindHTML {
		t.Fatalf("expected PreviewKindHTML for .xhtml, got %v", got)
	}

	// HTML in-place patch script (json.Marshal escapes < and > as \u003c / \u003e)
	script := buildHTMLPatchScript("<h1>Hi</h1>")
	if !strings.Contains(script, "DOMParser") || !strings.Contains(script, `\u003ch1\u003eHi\u003c/h1\u003e`) {
		t.Fatalf("unexpected HTML patch script: %s", script)
	}
}
