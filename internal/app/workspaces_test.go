package app

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui/editor"

	"gpad/internal/buffer"
	"gpad/internal/search"
	"gpad/internal/session"
)

func TestNamedWorkspaceKeepsLegacyAndNamedDraftsAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	mgr, err := session.NewManager(dir)
	if err != nil {
		t.Fatal(err)
	}
	legacy := session.SessionState{ActiveIndex: 0, Tabs: []session.TabSession{
		{ID: "one", Title: "one", IsDirty: true, Content: "default draft\n", CursorLine: 1, CursorCol: 5},
		{ID: "two", Title: "two", IsDirty: true, Content: "other default draft"},
	}}
	if err := mgr.SaveSnapshot(legacy); err != nil {
		t.Fatal(err)
	}
	if err := mgr.Close(); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "project")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}

	a := NewAppWithSessionDir(dir)
	t.Cleanup(a.Stop)
	settings := a.SettingsMgr
	if a.CurrentWorkspace().ID != DefaultWorkspaceID || a.ActiveDocument().Title != "one" {
		t.Fatal("legacy WAL did not open as Default")
	}
	if err := a.CreateWorkspace(" Work ", root); err != nil {
		t.Fatal(err)
	}
	work := a.CurrentWorkspace()
	if work.ID == DefaultWorkspaceID || work.Name != "Work" || work.Root != root || a.SettingsMgr != settings ||
		len(a.Tabs) != 1 || a.ActiveDocument().Len() != 0 {
		t.Fatalf("incorrect new workspace: %+v, tabs=%d", work, len(a.Tabs))
	}
	large := "first\nsecond\n" + strings.Repeat("drafts\n", (2<<20)/len("drafts\n"))
	draft := a.NewTab("named draft", large)
	draft.State.GoTo(editor.Pos{Line: 1, Col: 3})
	draft.CaretPosition()
	a.NewTab("other named", "small draft")
	a.MoveTab(2, 1)
	a.SwitchTab(2)
	if a.ActiveDocument() != draft {
		t.Fatal("bad test active tab")
	}
	namedState, err := a.SessionMgr.LoadSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	if path := namedState.Tabs[2].ShadowPath; filepath.Dir(path) != filepath.Join(a.SessionMgr.Dir(), "shadows") ||
		a.SessionMgr.Dir() == dir {
		t.Fatalf("named draft stored in wrong directory: %q", path)
	}

	a.mu.Lock()
	a.SearchOpen = true
	a.SearchQuery, a.LastSearchQ = "old", "old"
	a.SearchResults = search.Result{Count: 99}
	a.mu.Unlock()
	if err := a.SwitchWorkspace(DefaultWorkspaceID); err != nil {
		t.Fatal(err)
	}
	if len(a.Tabs) != 2 || a.Tabs[0].Content() != "default draft\n" || a.ActiveDocument() != a.Tabs[0] ||
		a.SearchQuery != "" || a.SearchOpen || a.GetSearchResults().Count != 0 {
		t.Fatal("Default tabs or search state were contaminated by named workspace")
	}
	if err := a.SwitchWorkspace(work.ID); err != nil {
		t.Fatal(err)
	}
	a.Stop()
	if err := os.Remove(root); err != nil {
		t.Fatal(err)
	}

	reopened := NewAppWithSessionDir(dir)
	t.Cleanup(reopened.Stop)
	if reopened.CurrentWorkspace() != work || len(reopened.Workspaces()) != 2 {
		t.Fatal("failed to restore active workspace and missing-root metadata")
	}
	if len(reopened.Tabs) != 3 || reopened.Tabs[1].Title != "other named" || reopened.ActiveDocument() != reopened.Tabs[2] ||
		reopened.ActiveDocument().Content() != large {
		t.Fatal("named tab ordering, selection or draft text lost at restart")
	}
	if line, col := reopened.ActiveDocument().CachedCaretPosition(); line != 2 || col != 4 {
		t.Fatalf("wrong restored caret %d:%d", line, col)
	}
}

func TestWorkspaceRestoresValidEmptyCheckpoint(t *testing.T) {
	dir := t.TempDir()
	a := NewAppWithSessionDir(dir)
	t.Cleanup(a.Stop)
	if err := a.CreateWorkspace("Empty", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	named := a.CurrentWorkspace().ID
	writeEmpty := func(id string) {
		t.Helper()
		mgr, err := session.NewManager(session.WorkspaceDir(dir, id))
		if err != nil {
			t.Fatal(err)
		}
		defer mgr.Close()
		if err := mgr.SaveSnapshot(session.SessionState{}); err != nil {
			t.Fatal(err)
		}
	}
	assertBlank := func(app *App, id string) {
		t.Helper()
		doc := app.ActiveDocument()
		if app.CurrentWorkspace().ID != id || len(app.Tabs) != 1 || doc == nil || doc.Len() != 0 || doc.Path != "" {
			t.Fatalf("workspace %q did not restore a blank tab", id)
		}
		if err := app.SessionError(); err != nil {
			t.Fatalf("workspace %q restored with an error: %v", id, err)
		}
	}

	writeEmpty(DefaultWorkspaceID)
	if err := a.SwitchWorkspace(DefaultWorkspaceID); err != nil {
		t.Fatal(err)
	}
	assertBlank(a, DefaultWorkspaceID)
	writeEmpty(named)
	if err := a.SwitchWorkspace(named); err != nil {
		t.Fatal(err)
	}
	assertBlank(a, named)

	a.Stop()
	writeEmpty(named)
	reopened := NewAppWithSessionDir(dir)
	t.Cleanup(reopened.Stop)
	assertBlank(reopened, named)
}

func TestNamedWorkspaceFailedSwitchKeepsCurrentWorkspace(t *testing.T) {
	dir := t.TempDir()
	a := NewAppWithSessionDir(dir)
	t.Cleanup(a.Stop)
	if err := a.CreateWorkspace("Broken", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	id := a.CurrentWorkspace().ID
	a.NewTab("shadow", strings.Repeat("x", 2<<20))
	snapshot, err := a.SessionMgr.LoadSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	shadow := snapshot.Tabs[a.ActiveTab].ShadowPath
	if shadow == "" {
		t.Fatal("draft has no shadow")
	}
	if err := a.SwitchWorkspace(DefaultWorkspaceID); err != nil {
		t.Fatal(err)
	}
	// Switching checkpoints the dirty tab again before leaving it. Locate
	// the final shadow instead of relying on the previous generation.
	other, snapshot, err := session.OpenManager(session.WorkspaceDir(dir, id))
	if err != nil {
		t.Fatal(err)
	}
	_ = other.Close()
	shadow = snapshot.Tabs[snapshot.ActiveIndex].ShadowPath
	if err := os.Remove(shadow); err != nil {
		t.Fatal(err)
	}
	wal := filepath.Join(session.WorkspaceDir(dir, id), "session.wal")
	f, err := os.OpenFile(wal, os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("torn WAL tail"); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(wal)
	if err != nil {
		t.Fatal(err)
	}
	keep := a.NewTab("keep", "cannot lose this draft")
	mgr := a.SessionMgr
	if err := a.SwitchWorkspace(id); err == nil {
		t.Fatal("switch to a workspace with a missing draft succeeded")
	}
	catalog, err := session.LoadWorkspaceCatalog(dir)
	if err != nil || catalog.ActiveID != DefaultWorkspaceID || a.CurrentWorkspace().ID != DefaultWorkspaceID ||
		a.SessionMgr != mgr || a.ActiveDocument() != keep || keep.Content() != "cannot lose this draft" {
		t.Fatalf("failed switch changed the current workspace: catalog=%+v err=%v", catalog, err)
	}
	// Delayed failures from documents no longer in the active session must
	// not surface as an error in the current session.
	stale := &buffer.Document{Path: shadow, Loading: true}
	a.loadDocument(shadow, stale, 0, 0)
	if stale.LoadingError() == nil || a.SessionError() != nil {
		t.Fatal("stale load failure crossed workspace boundary")
	}
	if after, err := os.ReadFile(wal); err != nil || !bytes.Equal(before, after) {
		t.Fatalf("failed restore rewrote destination WAL: %v", err)
	}
}

func TestNamedWorkspaceFailedSwitchDoesNotRepairCorruptFirstFrame(t *testing.T) {
	dir := t.TempDir()
	a := NewAppWithSessionDir(dir)
	t.Cleanup(a.Stop)
	if err := a.CreateWorkspace("Broken", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	id := a.CurrentWorkspace().ID
	if err := a.SwitchWorkspace(DefaultWorkspaceID); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(session.WorkspaceDir(dir, id), "session.wal")
	corrupt := []byte("GPW1not a valid first frame")
	if err := os.WriteFile(path, corrupt, 0600); err != nil {
		t.Fatal(err)
	}
	if err := a.SwitchWorkspace(id); err == nil {
		t.Fatal("corrupt first frame allowed switch")
	}
	if after, err := os.ReadFile(path); err != nil || !bytes.Equal(corrupt, after) {
		t.Fatalf("failed open rewrote destination WAL: %v", err)
	}
}

func TestNamedWorkspaceFailedCatalogCommitKeepsTabs(t *testing.T) {
	dir := t.TempDir()
	a := NewAppWithSessionDir(dir)
	t.Cleanup(a.Stop)
	doc := a.NewTab("keep", "draft")
	catalogPath := filepath.Join(dir, "workspaces.json")
	if err := os.Mkdir(catalogPath, 0700); err != nil {
		t.Fatal(err)
	}
	if err := a.CreateWorkspace("Unpublished", t.TempDir()); err == nil {
		t.Fatal("create succeeded without a writable catalog")
	}
	if a.CurrentWorkspace().ID != DefaultWorkspaceID || a.ActiveDocument() != doc || len(a.Workspaces()) != 1 {
		t.Fatal("failed commit changed the active workspace")
	}
	entries, err := os.ReadDir(filepath.Join(dir, "workspaces"))
	if err != nil || len(entries) != 0 {
		t.Fatalf("uncommitted workspace staged leftovers: %v err=%v", entries, err)
	}
}

func TestCreateWorkspaceValidatesNameAndResolvedFolder(t *testing.T) {
	a := NewAppWithSessionDir(t.TempDir())
	t.Cleanup(a.Stop)
	dir := t.TempDir()
	file := filepath.Join(dir, "not-directory")
	if err := os.WriteFile(file, []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, root string }{
		{"Default", dir}, {"  ", dir}, {"Missing", filepath.Join(dir, "missing")},
		{"No folder", ""}, {"File", file},
	} {
		if err := a.CreateWorkspace(tc.name, tc.root); err == nil {
			t.Errorf("unexpected create success for (%q, %q)", tc.name, tc.root)
		}
	}
	parent := filepath.Join(dir, "elsewhere")
	subdir := filepath.Join(parent, "nested")
	if err := os.MkdirAll(subdir, 0700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(subdir, link); err != nil {
		t.Fatal(err)
	}
	if err := a.CreateWorkspace("../Project", link+"/../"); err != nil {
		t.Fatal(err)
	}
	got := a.CurrentWorkspace()
	if got.Root != parent || got.Name != "../Project" || strings.Contains(got.ID, "/") {
		t.Fatalf("workspace name affected storage path or raw folder was cleaned too soon: %+v", got)
	}
	if err := a.CreateWorkspace("../project", dir); err == nil {
		t.Fatal("duplicate case-insensitive name succeeded")
	}
}

func TestNamedWorkspaceSwitchAndStopSerialize(t *testing.T) {
	dir := t.TempDir()
	a := NewAppWithSessionDir(dir)
	t.Cleanup(a.Stop)
	if err := a.CreateWorkspace("Work", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	a.NewTab("draft", "work text")
	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		_ = a.SwitchWorkspace(DefaultWorkspaceID)
	}()
	go func() {
		defer wg.Done()
		for range 10 {
			a.CheckAutoSave()
		}
	}()
	go func() {
		defer wg.Done()
		a.Stop()
	}()
	wg.Wait()
	if err := a.SwitchWorkspace(DefaultWorkspaceID); err == nil {
		t.Fatal("switch succeeded after Stop")
	}
	catalog, err := session.LoadWorkspaceCatalog(dir)
	if err != nil || catalog.Current() != a.CurrentWorkspace() {
		t.Fatalf("live workspace differs from catalog after concurrent stop: %v err=%v", catalog, err)
	}
}
