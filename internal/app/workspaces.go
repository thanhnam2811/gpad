package app

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gpad/internal/buffer"
	"gpad/internal/search"
	"gpad/internal/session"
)

const DefaultWorkspaceID = session.DefaultWorkspaceID

type Workspace = session.Workspace

func (a *App) Workspaces() []Workspace {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.workspaces.List()
}

func (a *App) CurrentWorkspace() Workspace {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.workspaces.Current()
}

// CreateWorkspace creates a blank workspace for an existing folder and enters it.
func (a *App) CreateWorkspace(name, root string) error {
	if root == "" {
		return fmt.Errorf("select a workspace folder")
	}
	// Resolve the original spelling first so symlinks followed by ".."
	// refer to the same directory the file picker or caller selected.
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		return fmt.Errorf("workspace folder: %w", err)
	}
	root, err = filepath.Abs(resolved)
	if err != nil {
		return fmt.Errorf("workspace folder: %w", err)
	}
	folder, err := os.OpenRoot(root)
	if err != nil {
		return fmt.Errorf("workspace folder: %w", err)
	}
	f, err := folder.Open(".")
	if err == nil {
		_, err = f.ReadDir(1)
		_ = f.Close()
	}
	_ = folder.Close()
	if err != nil && err != io.EOF {
		return fmt.Errorf("workspace folder: %w", err)
	}
	return a.changeWorkspace("", strings.TrimSpace(name), root)
}

// SwitchWorkspace checkpoints the current session before entering the target.
// Call from the UI thread, like other document lifecycle operations.
func (a *App) SwitchWorkspace(id string) error {
	if id == "" {
		return fmt.Errorf("select a workspace")
	}
	return a.changeWorkspace(id, "", "")
}

func (a *App) changeWorkspace(id, name, root string) error {
	a.workspaceMu.Lock()
	defer a.workspaceMu.Unlock()
	if a.workspaceStopped {
		return fmt.Errorf("application is shutting down")
	}

	// Match TriggerSearch's lock order. Holding mu throughout the transaction
	// ensures autosave cannot checkpoint against the wrong session manager.
	a.searchMu.Lock()
	defer a.searchMu.Unlock()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.workspaceErr != nil {
		return fmt.Errorf("load workspaces: %w", a.workspaceErr)
	}
	if a.workspaceDir == "" || a.SessionMgr == nil {
		return fmt.Errorf("workspace storage is unavailable")
	}

	catalog := a.workspaces
	create := id == ""
	if !create {
		if _, ok := catalog.Lookup(id); !ok {
			return fmt.Errorf("workspace does not exist")
		}
		if id == catalog.Current().ID {
			return nil
		}
	}
	if err := a.saveSessionLocked(); err != nil {
		a.recordSessionErrorLocked(err)
		return fmt.Errorf("save current workspace: %w", err)
	}

	if create {
		workspace, err := catalog.NewWorkspace(a.workspaceDir, name, root)
		if err != nil {
			return err
		}
		id = workspace.ID
		catalog.Named = append(slices.Clone(catalog.Named), workspace)
	}
	catalog.ActiveID = id
	dir := session.WorkspaceDir(a.workspaceDir, id)
	var next *session.Manager
	published := false
	defer func() {
		if !published {
			if next != nil {
				_ = next.Close()
			}
			if create {
				_ = os.RemoveAll(dir)
			}
		}
	}()

	var err error
	var initial *session.SessionState
	if create {
		next, err = session.NewManager(dir)
	} else {
		next, initial, err = session.OpenManager(dir)
	}
	if err != nil {
		return fmt.Errorf("open workspace: %w", err)
	}
	staged := App{SessionMgr: next, SettingsMgr: a.SettingsMgr, workspaces: catalog}
	var loads []sessionTabLoad
	if !create {
		loads, err = staged.restoreSessionLocked(initial, id != DefaultWorkspaceID, true)
		if err != nil {
			return fmt.Errorf("restore workspace: %w", err)
		}
	}
	if len(staged.Tabs) == 0 {
		staged.Tabs = []*buffer.Document{staged.newBlankUntitledLocked()}
	}
	if create {
		if err := staged.saveSessionLocked(); err != nil {
			return fmt.Errorf("initialize workspace: %w", err)
		}
	}

	catalogErr := catalog.Save(a.workspaceDir)
	if catalogErr != nil {
		// Atomic replacement may have happened before a directory sync error.
		// If it did, keep the visible catalog and the live workspace aligned.
		current, err := session.LoadWorkspaceCatalog(a.workspaceDir)
		if err != nil || current.ActiveID != id || !slices.Equal(current.Named, catalog.Named) {
			return fmt.Errorf("save workspace catalog: %w", catalogErr)
		}
	}

	old := a.SessionMgr
	a.SessionMgr = next
	a.workspaces = catalog
	a.Tabs, a.ActiveTab = staged.Tabs, staged.ActiveTab
	a.tabCounter, a.shadowPaths = staged.tabCounter, staged.shadowPaths
	a.prunedCleanOnRestore = staged.prunedCleanOnRestore
	a.closedTabs = nil
	a.restoreErr, a.persistErr = nil, nil
	a.sessionRetry = false
	a.StatusMessage, a.LastOpLatency = "", 0
	a.clearWorkspaceSearchLocked()
	published = true
	a.startSessionLoads(loads)
	if err := old.Close(); err != nil {
		log.Printf("gpad workspace: close prior session: %v", err)
	}
	if catalogErr != nil {
		a.recordSessionErrorLocked(fmt.Errorf("sync workspace catalog: %w", catalogErr))
	}
	return nil
}

func (a *App) clearWorkspaceSearchLocked() {
	a.searchGeneration++
	if a.searchTimer != nil {
		a.searchTimer.Stop()
		a.searchTimer = nil
	}
	if a.searchCancel != nil {
		a.searchCancel()
		a.searchCancel = nil
	}
	a.SearchOpen, a.IsSearching = false, false
	a.SearchQuery, a.LastSearchQ = "", ""
	a.SearchResults = search.Result{}
}
