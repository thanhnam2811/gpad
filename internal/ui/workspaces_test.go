package ui

import (
	"path/filepath"
	"testing"

	"gpad/internal/app"
	"gpad/internal/buffer"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestWorkspacePickerCreatesSwitchesAndRestoresDrafts(t *testing.T) {
	dir := t.TempDir()
	sessionDir := filepath.Join(dir, "session")
	root := t.TempDir()
	application := app.NewAppWithSessionDir(sessionDir)
	t.Cleanup(application.Stop)
	defaultDoc := application.NewTab("default draft.txt", "default draft\nsecond line")
	defaultDoc.State.GoTo(editor.Pos{Line: 1, Col: 3})
	defaultDoc.CaretPosition()
	gui := NewUI(application)
	tester := ui.NewTester(gui.Render, 960, 680)
	tester.Frame()

	gui.previewMode = PreviewSplit
	gui.folderSearch.root = dir
	gui.folderSearch.query = "old query"
	gui.largeFindQuery = "old find"
	gui.pendingJump = documentJump{doc: &buffer.Document{Loading: true}}

	clickWorkspaceTestLabel(t, tester, "File")
	clickWorkspaceTestLabel(t, tester, "Workspaces...")
	if !tester.HasText("Current: Default") || !tester.HasText("Active") {
		t.Fatalf("workspace picker does not show the current workspace: %v", tester.Texts())
	}
	tester.Type("Project")
	clickWorkspaceTestLabel(t, tester, "Workspace folder")
	tester.Key(ui.Cmd, ui.KeyA)
	tester.Type(root)
	clickWorkspaceTestLabel(t, tester, "Create")
	if got := application.CurrentWorkspace(); gui.workspacePicker.open || got.Name != "Project" || got.Root != root {
		t.Fatalf("workspace not created and selected: %+v", got)
	}
	if doc := application.ActiveDocument(); len(application.Tabs) != 1 || doc == nil || doc.Len() != 0 || doc.IsDirty() {
		t.Fatal("new workspace did not open on a clean blank tab")
	}
	if gui.previewMode != PreviewOff || gui.largeFindQuery != "" || gui.pendingJump.doc != nil || gui.folderSearch.query != "" {
		t.Fatal("old document-scoped UI state survived workspace creation")
	}
	tester.Key(ui.Cmd|ui.Shift, ui.KeyF)
	if !gui.folderSearch.open || gui.folderSearch.root != root {
		t.Fatal("folder search did not use the workspace's root")
	}
	tester.Key(0, ui.KeyEscape)
	namedDoc := application.NewTab("named draft.txt", "named work in progress")

	tester.Key(ui.Cmd|ui.Shift, ui.KeyP)
	tester.Type("workspaces")
	clickWorkspaceTestLabel(t, tester, "File: Workspaces...")
	if !gui.workspacePicker.open || gui.palette.open {
		t.Fatal("command palette did not open workspace picker")
	}
	clickWorkspaceTestLabel(t, tester, "Switch to Default")
	active := application.ActiveDocument()
	if gui.workspacePicker.open || active.ID != defaultDoc.ID || active.Content() != defaultDoc.Content() || !active.IsDirty() {
		t.Fatal("switch to Default did not restore the original draft")
	}
	if line, col := active.CaretPosition(); line != 2 || col != 4 {
		t.Fatalf("restored caret = %d:%d, want 2:4", line, col)
	}

	clickWorkspaceTestLabel(t, tester, "File")
	clickWorkspaceTestLabel(t, tester, "Workspaces...")
	clickWorkspaceTestLabel(t, tester, "Switch to Project")
	application.Stop()

	reopened := app.NewAppWithSessionDir(sessionDir)
	t.Cleanup(reopened.Stop)
	if reopened.CurrentWorkspace().Name != "Project" || reopened.ActiveDocument().ID != namedDoc.ID ||
		reopened.ActiveDocument().Content() != "named work in progress" {
		t.Fatal("restart did not retain the selected workspace and its draft")
	}
}

func TestWorkspacePickerShowsValidationErrors(t *testing.T) {
	application := newTestApp(t)
	doc := application.ActiveDocument()
	gui := NewUI(application)
	tester := ui.NewTester(gui.Render, 960, 680)
	tester.Frame()
	clickWorkspaceTestLabel(t, tester, "File")
	clickWorkspaceTestLabel(t, tester, "Workspaces...")
	tester.Type("Default")
	tester.Key(0, ui.KeyEnter)
	if !gui.workspacePicker.open || !tester.HasText("Could not create workspace:") ||
		application.ActiveDocument() != doc || gui.workspacePicker.name != "Default" {
		t.Fatalf("duplicate workspace failure did not keep the current workspace and form: %v", tester.Texts())
	}
	tester.Key(0, ui.KeyEscape)
	if gui.workspacePicker.open {
		t.Fatal("Escape did not close the workspace picker")
	}
}

func clickWorkspaceTestLabel(t *testing.T, tester *ui.Tester, label string) {
	t.Helper()
	if err := tester.Click(label); err != nil {
		t.Fatal(err)
	}
}
