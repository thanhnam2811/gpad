package app

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unsafe"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui/editor"
	"gpad/internal/buffer"
	"gpad/internal/fileio"
	"gpad/internal/search"
	"gpad/internal/session"
	"gpad/internal/settings"
)

// CloseAction defines the user response to an unsaved tab close confirmation.
type CloseAction int

const (
	CloseActionCancel CloseAction = iota
	CloseActionSave
	CloseActionDiscard
)

// CloseConfirmHandler is invoked when closing a modified document.
type CloseConfirmHandler func(doc *buffer.Document) CloseAction

const maxClosedTabs = 20

// ClosedTabEntry remembers metadata (and small untitled text) for Ctrl+Shift+T reopen.
type ClosedTabEntry struct {
	Path       string
	Title      string
	Content    string
	CursorLine int
	CursorCol  int
	CRLF       bool
}

// App manages global application state, tabs, and coordination across subsystems.
type App struct {
	mu                   sync.Mutex
	Tabs                 []*buffer.Document
	ActiveTab            int
	closedTabs           []ClosedTabEntry
	SearchOpen           bool
	SearchQuery          string
	LastSearchQ          string
	IsSearching          bool
	SearchResults        search.Result
	LastOpLatency        time.Duration
	StatusMessage        string
	SessionMgr           *session.Manager
	SettingsMgr          *settings.Manager
	SearchEngine         search.Engine
	tabCounter           int
	stopAutoSave         chan struct{}
	autoSaveDone         chan struct{}
	stopOnce             sync.Once
	persistErr           error
	sessionRetry         bool
	shadowPaths          map[string]bool
	restoreErr           error
	prunedCleanOnRestore bool
	OnConfirmClose       CloseConfirmHandler
	workspaceDir         string
	workspaces           session.WorkspaceCatalog
	workspaceErr         error
	workspaceMu          sync.Mutex
	workspaceStopped     bool

	searchMu         sync.Mutex
	searchTimer      *time.Timer
	searchCancel     context.CancelFunc
	searchGeneration uint64
	searchStopped    bool
}

// NewApp initializes a new application state with one default Untitled tab.
func NewApp() *App {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		homeDir = "."
	}
	sessionDir := filepath.Join(homeDir, ".config", "gpad", "session")
	return newAppWithPaths(sessionDir, defaultSettingsPath(homeDir))
}

func defaultSettingsPath(homeDir string) string {
	legacy := filepath.Join(homeDir, ".config", "gpad", "settings.json")
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" && filepath.IsAbs(xdg) {
		if _, err := os.Stat(legacy); err != nil {
			return filepath.Join(xdg, "gpad", "settings.json")
		}
	}
	return legacy
}

// NewAppWithSessionDir initializes App with custom session directory for clean isolation.
func NewAppWithSessionDir(sessionDir string) *App {
	return newAppWithPaths(sessionDir, filepath.Join(sessionDir, "settings.json"))
}

func newAppWithPaths(sessionDir, settingsPath string) *App {
	catalog, catalogErr := session.LoadWorkspaceCatalog(sessionDir)
	workspace := catalog.Current()
	var sessMgr *session.Manager
	var initial *session.SessionState
	var managerErr error
	if workspace.ID == session.DefaultWorkspaceID {
		sessMgr, managerErr = session.NewManager(sessionDir)
	} else {
		sessMgr, initial, managerErr = session.OpenManager(session.WorkspaceDir(sessionDir, workspace.ID))
	}
	settMgr, settErr := settings.NewManager(settingsPath)
	if settErr != nil {
		log.Printf("gpad settings: %v", settErr)
	}

	a := &App{
		Tabs:         make([]*buffer.Document, 0, 8),
		ActiveTab:    0,
		SessionMgr:   sessMgr,
		SettingsMgr:  settMgr,
		SearchEngine: search.NewAdaptiveSearchDispatcher(),
		tabCounter:   0,
		stopAutoSave: make(chan struct{}),
		autoSaveDone: make(chan struct{}),
		restoreErr:   managerErr,
		workspaceDir: sessionDir,
		workspaces:   catalog,
		workspaceErr: catalogErr,
	}

	// Try restoring session; if none or empty, open default Untitled-1
	_ = a.restoreSession(initial)
	if a.restoreErr != nil {
		a.recordSessionError(a.restoreErr)
	}
	if catalogErr != nil {
		a.recordSessionError(fmt.Errorf("load workspaces: %w", catalogErr))
	}
	if len(a.Tabs) == 0 {
		a.NewTab("", "")
	} else if a.prunedCleanOnRestore && a.restoreErr == nil {
		_ = a.persistSession()
	}

	// Start continuous background auto-save loop
	go a.startAutoSaveLoop()

	return a
}

// startAutoSaveLoop periodically checks for buffer edits and external disk updates.
func (a *App) startAutoSaveLoop() {
	defer close(a.autoSaveDone)
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	tick := 0
	for {
		select {
		case <-ticker.C:
			a.CheckAutoSave()
			tick++
			if tick%2 == 0 {
				a.CheckExternalChanges()
			}
		case <-a.stopAutoSave:
			return
		}
	}
}

// Stop halts the background autosave routine and closes sessions.
func (a *App) Stop() {
	a.stopOnce.Do(func() {
		if a.stopAutoSave != nil {
			close(a.stopAutoSave)
		}
		if a.autoSaveDone != nil {
			<-a.autoSaveDone
		}
		a.workspaceMu.Lock()
		defer a.workspaceMu.Unlock()
		a.workspaceStopped = true
		a.searchMu.Lock()
		a.searchStopped = true
		a.searchGeneration++
		if a.searchTimer != nil {
			a.searchTimer.Stop()
		}
		if a.searchCancel != nil {
			a.searchCancel()
		}
		a.searchMu.Unlock()
		a.persistSession()
		if a.SessionMgr != nil {
			a.recordSessionError(a.SessionMgr.Close())
		}
	})
}

// CheckAutoSave checks if any tab has been modified since last save and commits to WAL.
func (a *App) CheckAutoSave() {
	a.mu.Lock()
	modified := a.sessionRetry
	for _, doc := range a.Tabs {
		if doc != nil && doc.CheckModified() {
			modified = true
		}
	}
	a.mu.Unlock()

	if modified {
		a.persistSession()
	}
}

// NewTab creates a new tab. If title is empty, it generates "Untitled N".
func (a *App) NewTab(title, content string) *buffer.Document {
	a.mu.Lock()
	a.tabCounter++
	if title == "" {
		title = fmt.Sprintf("Untitled %d", a.tabCounter)
	}
	id := fmt.Sprintf("doc-%d-%d", time.Now().UnixNano(), a.tabCounter)
	doc := buffer.NewDocument(id, title, content, "")
	if content == "" && a.SettingsMgr != nil && a.SettingsMgr.Get().DefaultLineEnding == "crlf" {
		doc.InitCRLF(true)
	}
	if content != "" {
		doc.SetDirty(true)
	}

	a.Tabs = append(a.Tabs, doc)
	a.ActiveTab = len(a.Tabs) - 1
	a.mu.Unlock()

	a.refreshDocumentSearch()
	a.persistSession()
	return doc
}

func (a *App) newBlankUntitledLocked() *buffer.Document {
	a.tabCounter++
	newDoc := buffer.NewDocument(
		fmt.Sprintf("doc-%d-%d", time.Now().UnixNano(), a.tabCounter),
		fmt.Sprintf("Untitled %d", a.tabCounter),
		"",
		"",
	)
	if a.SettingsMgr != nil && a.SettingsMgr.Get().DefaultLineEnding == "crlf" {
		newDoc.InitCRLF(true)
	}
	return newDoc
}

// shadowDraftDir returns the directory where heavy file draft changes are persisted.
func (a *App) shadowDraftDir() string {
	if a.SessionMgr == nil || a.SessionMgr.Dir() == "" {
		homeDir, _ := os.UserHomeDir()
		return filepath.Join(homeDir, ".config", "gpad", "session", "shadows")
	}
	return filepath.Join(a.SessionMgr.Dir(), "shadows")
}

// CloseTab closes tab at index. If the document has unsaved modifications and
// OnConfirmClose is registered, it asks the user for confirmation.
// Returns true if the tab was closed, false if cancelled.
func (a *App) CloseTab(index int) bool {
	a.mu.Lock()
	if index < 0 || index >= len(a.Tabs) {
		a.mu.Unlock()
		return false
	}
	doc := a.Tabs[index]
	handler := a.OnConfirmClose
	a.mu.Unlock()

	if doc != nil && doc.IsDirty() && handler != nil {
		action := handler(doc)
		switch action {
		case CloseActionCancel:
			return false
		case CloseActionSave:
			if doc.Path == "" || doc.IsLoading() || doc.LoadingError() != nil {
				return false
			}
			if err := a.writeDocumentToPath(doc, doc.Path); err != nil {
				return false
			}
			doc.MarkSaved()
		case CloseActionDiscard:
			// User chose to discard unsaved changes
			// Draft cleanup follows successful checkpoint publication.
		}
	}

	a.mu.Lock()
	if index < 0 || index >= len(a.Tabs) || a.Tabs[index] != doc {
		// Tab changed concurrently
		a.mu.Unlock()
		return false
	}

	// Draft cleanup follows successful checkpoint publication.
	a.recordClosedTabLocked(doc)
	if index < a.ActiveTab {
		a.ActiveTab--
	}
	copy(a.Tabs[index:], a.Tabs[index+1:])
	a.Tabs[len(a.Tabs)-1] = nil
	a.Tabs = a.Tabs[:len(a.Tabs)-1]
	if len(a.Tabs) == 0 {
		newDoc := a.newBlankUntitledLocked()
		a.Tabs = append(a.Tabs, newDoc)
		a.ActiveTab = 0
		a.mu.Unlock()
		a.refreshDocumentSearch()
		a.persistSession()
		return true
	}

	if a.ActiveTab >= len(a.Tabs) {
		a.ActiveTab = len(a.Tabs) - 1
	} else if a.ActiveTab < 0 {
		a.ActiveTab = 0
	}
	a.mu.Unlock()

	a.refreshDocumentSearch()
	a.persistSession()
	return true
}

func (a *App) recordClosedTabLocked(doc *buffer.Document) {
	if doc == nil || doc.IsLoading() || doc.LoadingError() != nil {
		return
	}
	if doc.Path == "" && doc.Len() == 0 {
		return
	}
	if doc.Path == "" && doc.Len() >= 2*1024*1024 {
		return
	}
	line, col := doc.CachedCaretPosition()
	crlf, _ := doc.SessionCRLF()
	content := ""
	if doc.Path == "" {
		content = doc.SerializedString()
	}
	entry := ClosedTabEntry{
		Path:       doc.Path,
		Title:      doc.Title,
		Content:    content,
		CursorLine: line,
		CursorCol:  col,
		CRLF:       crlf,
	}
	if len(a.closedTabs) >= maxClosedTabs {
		copy(a.closedTabs, a.closedTabs[1:])
		a.closedTabs[len(a.closedTabs)-1] = entry
		return
	}
	a.closedTabs = append(a.closedTabs, entry)
}

// ReopenClosedTab restores the most recently closed tab (Ctrl+Shift+T).
func (a *App) ReopenClosedTab() (*buffer.Document, error) {
	a.mu.Lock()
	if len(a.closedTabs) == 0 {
		a.mu.Unlock()
		return nil, nil
	}
	entry := a.closedTabs[len(a.closedTabs)-1]
	a.closedTabs = a.closedTabs[:len(a.closedTabs)-1]
	a.mu.Unlock()

	if entry.Path != "" {
		if _, err := os.Stat(entry.Path); err == nil {
			if err := a.OpenFile(entry.Path); err != nil {
				return nil, err
			}
			doc := a.ActiveDocument()
			if doc != nil && entry.CursorLine > 0 && !doc.IsLoading() && doc.State != nil {
				doc.State.GoTo(editor.Pos{Line: entry.CursorLine - 1, Col: max(0, entry.CursorCol-1)})
				doc.CaretPosition()
			}
			return doc, nil
		}
	}

	doc := a.NewTab(entry.Title, entry.Content)
	doc.InitCRLF(entry.CRLF)
	if entry.Content == "" {
		doc.SetDirty(false)
	}
	if entry.CursorLine > 0 && doc.State != nil {
		doc.State.GoTo(editor.Pos{Line: entry.CursorLine - 1, Col: max(0, entry.CursorCol-1)})
		doc.CaretPosition()
	}
	return doc, nil
}

// RecentFiles returns the most-recently-used file paths stored in Settings.
func (a *App) RecentFiles() []string {
	if a.SettingsMgr == nil {
		return nil
	}
	return a.SettingsMgr.Get().RecentFiles
}

// ClearRecentFiles removes all recent file entries from Settings.
func (a *App) ClearRecentFiles() error {
	if a.SettingsMgr == nil {
		return nil
	}
	return a.SettingsMgr.ClearRecent()
}

func (a *App) recordRecent(path string) {
	if a.SettingsMgr != nil && path != "" {
		_ = a.SettingsMgr.AddRecent(path)
	}
}

// CheckExternalChanges polls open file-backed tabs for on-disk modifications (PERF-023).
func (a *App) CheckExternalChanges() {
	type target struct {
		doc  *buffer.Document
		path string
		mod  int64
		size int64
	}
	a.mu.Lock()
	targets := make([]target, 0, len(a.Tabs))
	for _, doc := range a.Tabs {
		if doc == nil || doc.Path == "" || doc.IsLoading() || doc.LoadingError() != nil || doc.HasExternalChange() {
			continue
		}
		if mod, size, ok := doc.DiskStat(); ok {
			targets = append(targets, target{doc: doc, path: doc.Path, mod: mod, size: size})
		}
	}
	a.mu.Unlock()

	for _, t := range targets {
		fi, err := os.Stat(t.path)
		if err != nil {
			continue
		}
		if fi.ModTime().UnixNano() != t.mod || fi.Size() != t.size {
			t.doc.MarkExternalChangeIfStatMatches(t.mod, t.size)
		}
	}
}

// ReloadDocument reloads doc from its disk path, resetting buffer and disk baseline stat.
func (a *App) ReloadDocument(doc *buffer.Document) error {
	if doc == nil || doc.Path == "" || doc.IsLoading() {
		return fmt.Errorf("no file path to reload")
	}
	fi, err := os.Stat(doc.Path)
	if err != nil {
		return err
	}
	payload, err := fileio.LoadFile(doc.Path)
	if err != nil {
		return err
	}
	defer payload.Close()

	str := unsafe.String(unsafe.SliceData(payload.Data), len(payload.Data))
	doc.Buffer.Reset(str)
	doc.InitCRLF(doc.Buffer.LineEnding() == "\r\n")
	doc.RecordDiskStat(fi)
	doc.MarkSaved()

	a.refreshDocumentSearch()
	return a.persistSession()
}

// FindTabIndexByID locates a document tab by its ID.
func (a *App) FindTabIndexByID(id string) (int, *buffer.Document) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for i, doc := range a.Tabs {
		if doc != nil && doc.ID == id {
			return i, doc
		}
	}
	return -1, nil
}

// ForceCloseTabsByIDs removes all tabs matching ids using in-place compaction
// and persists a single WAL checkpoint (PERF-020).
func (a *App) ForceCloseTabsByIDs(ids []string) int {
	if len(ids) == 0 {
		return 0
	}
	removeSet := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if id != "" {
			removeSet[id] = struct{}{}
		}
	}
	if len(removeSet) == 0 {
		return 0
	}

	a.mu.Lock()
	var activeDoc *buffer.Document
	if a.ActiveTab >= 0 && a.ActiveTab < len(a.Tabs) {
		activeDoc = a.Tabs[a.ActiveTab]
	}
	origLen := len(a.Tabs)
	writeIdx := 0
	newActiveIdx := -1
	for _, d := range a.Tabs {
		if d != nil {
			if _, drop := removeSet[d.ID]; drop {
				a.recordClosedTabLocked(d)
				continue
			}
		}
		if d == activeDoc && activeDoc != nil {
			newActiveIdx = writeIdx
		}
		a.Tabs[writeIdx] = d
		writeIdx++
	}
	closed := origLen - writeIdx
	for j := writeIdx; j < origLen; j++ {
		a.Tabs[j] = nil
	}
	a.Tabs = a.Tabs[:writeIdx]

	if len(a.Tabs) == 0 {
		newDoc := a.newBlankUntitledLocked()
		a.Tabs = append(a.Tabs, newDoc)
		a.ActiveTab = 0
	} else if newActiveIdx >= 0 {
		a.ActiveTab = newActiveIdx
	} else if a.ActiveTab >= len(a.Tabs) {
		a.ActiveTab = len(a.Tabs) - 1
	} else if a.ActiveTab < 0 {
		a.ActiveTab = 0
	}
	a.mu.Unlock()

	if closed > 0 {
		a.refreshDocumentSearch()
		a.persistSession()
	}
	return closed
}

// SwitchTab changes active tab index.
func (a *App) SwitchTab(index int) {
	a.mu.Lock()
	if index >= 0 && index < len(a.Tabs) {
		a.ActiveTab = index
	}
	a.mu.Unlock()

	a.refreshDocumentSearch()
	a.persistSession()
}

// NextTab cycles to next tab (Ctrl+Tab).
func (a *App) NextTab() {
	a.mu.Lock()
	if len(a.Tabs) > 1 {
		a.ActiveTab = (a.ActiveTab + 1) % len(a.Tabs)
	}
	a.mu.Unlock()

	a.refreshDocumentSearch()
	a.persistSession()
}

// PrevTab cycles to previous tab.
func (a *App) PrevTab() {
	a.mu.Lock()
	if len(a.Tabs) > 1 {
		a.ActiveTab = (a.ActiveTab - 1 + len(a.Tabs)) % len(a.Tabs)
	}
	a.mu.Unlock()

	a.refreshDocumentSearch()
	a.persistSession()
}

// MoveTab reorders a tab from fromIdx to toIdx in-place using overlapping slice copy (PERF-024)
// and updates ActiveTab and session state.
func (a *App) MoveTab(fromIdx, toIdx int) bool {
	a.mu.Lock()
	n := len(a.Tabs)
	if n <= 1 || fromIdx < 0 || fromIdx >= n {
		a.mu.Unlock()
		return false
	}
	if toIdx < 0 {
		toIdx = 0
	} else if toIdx >= n {
		toIdx = n - 1
	}
	if fromIdx == toIdx {
		a.mu.Unlock()
		return false
	}

	moved := a.Tabs[fromIdx]
	var activeDoc *buffer.Document
	if a.ActiveTab >= 0 && a.ActiveTab < n {
		activeDoc = a.Tabs[a.ActiveTab]
	}

	if fromIdx < toIdx {
		copy(a.Tabs[fromIdx:toIdx], a.Tabs[fromIdx+1:toIdx+1])
	} else {
		copy(a.Tabs[toIdx+1:fromIdx+1], a.Tabs[toIdx:fromIdx])
	}
	a.Tabs[toIdx] = moved

	if activeDoc != nil {
		switch {
		case activeDoc == moved:
			a.ActiveTab = toIdx
		case fromIdx < toIdx && a.ActiveTab > fromIdx && a.ActiveTab <= toIdx:
			a.ActiveTab--
		case fromIdx > toIdx && a.ActiveTab >= toIdx && a.ActiveTab < fromIdx:
			a.ActiveTab++
		}
	}
	a.mu.Unlock()

	_ = a.persistSession()
	return true
}

// MoveActiveTabLeft swaps the active tab one slot to the left.
func (a *App) MoveActiveTabLeft() bool {
	a.mu.Lock()
	idx := a.ActiveTab
	a.mu.Unlock()
	if idx <= 0 {
		return false
	}
	return a.MoveTab(idx, idx-1)
}

// MoveActiveTabRight swaps the active tab one slot to the right.
func (a *App) MoveActiveTabRight() bool {
	a.mu.Lock()
	idx := a.ActiveTab
	n := len(a.Tabs)
	a.mu.Unlock()
	if idx < 0 || idx >= n-1 {
		return false
	}
	return a.MoveTab(idx, idx+1)
}

// MoveTabByID reorders the tab identified by docID relative to targetID.
// When targetID is empty, the tab moves to the end of the tab strip.
func (a *App) MoveTabByID(docID, targetID string, insertAfter bool) bool {
	if docID == "" {
		return false
	}
	a.mu.Lock()
	n := len(a.Tabs)
	if n <= 1 {
		a.mu.Unlock()
		return false
	}
	fromIdx := -1
	targetIdx := -1
	for i, d := range a.Tabs {
		if d == nil {
			continue
		}
		if d.ID == docID {
			fromIdx = i
		}
		if targetID != "" && d.ID == targetID {
			targetIdx = i
		}
	}
	a.mu.Unlock()

	if fromIdx < 0 {
		return false
	}
	if targetID == "" {
		return a.MoveTab(fromIdx, n-1)
	}
	if targetIdx < 0 || fromIdx == targetIdx {
		return false
	}
	insertBefore := targetIdx
	if insertAfter {
		insertBefore = targetIdx + 1
	}
	if insertBefore == fromIdx || insertBefore == fromIdx+1 {
		return false
	}
	toIdx := insertBefore
	if fromIdx < insertBefore {
		toIdx = insertBefore - 1
	}
	return a.MoveTab(fromIdx, toIdx)
}

func (a *App) closeTargets(targets []*buffer.Document) {
	if len(targets) == 0 {
		return
	}
	a.mu.Lock()
	handler := a.OnConfirmClose
	a.mu.Unlock()

	idsToClose := make([]string, 0, len(targets))
	for _, doc := range targets {
		if doc == nil {
			continue
		}
		if doc.IsDirty() && handler != nil {
			action := handler(doc)
			switch action {
			case CloseActionCancel:
				if len(idsToClose) > 0 {
					a.ForceCloseTabsByIDs(idsToClose)
				}
				return
			case CloseActionSave:
				if doc.IsLoading() || doc.LoadingError() != nil || doc.Path == "" {
					if len(idsToClose) > 0 {
						a.ForceCloseTabsByIDs(idsToClose)
					}
					return
				}
				if err := a.writeDocumentToPath(doc, doc.Path); err != nil {
					if len(idsToClose) > 0 {
						a.ForceCloseTabsByIDs(idsToClose)
					}
					return
				}
				doc.MarkSaved()
			case CloseActionDiscard:
			}
		}
		idsToClose = append(idsToClose, doc.ID)
	}
	if len(idsToClose) > 0 {
		a.ForceCloseTabsByIDs(idsToClose)
	}
}

// CloseOtherTabs closes all tabs except the tab at index.
func (a *App) CloseOtherTabs(index int) {
	a.mu.Lock()
	if index < 0 || index >= len(a.Tabs) {
		a.mu.Unlock()
		return
	}
	target := a.Tabs[index]
	targets := make([]*buffer.Document, 0, len(a.Tabs)-1)
	for _, d := range a.Tabs {
		if d != target {
			targets = append(targets, d)
		}
	}
	a.mu.Unlock()

	a.closeTargets(targets)
}

// CloseTabsToRight closes all tabs positioned to the right of index.
func (a *App) CloseTabsToRight(index int) {
	a.mu.Lock()
	if index < -1 || index >= len(a.Tabs)-1 {
		a.mu.Unlock()
		return
	}
	targets := make([]*buffer.Document, len(a.Tabs)-(index+1))
	copy(targets, a.Tabs[index+1:])
	a.mu.Unlock()

	a.closeTargets(targets)
}

// CloseTabsToLeft closes all tabs positioned to the left of index.
func (a *App) CloseTabsToLeft(index int) {
	a.mu.Lock()
	if index <= 0 || index >= len(a.Tabs) {
		a.mu.Unlock()
		return
	}
	targets := make([]*buffer.Document, index)
	copy(targets, a.Tabs[:index])
	a.mu.Unlock()

	a.closeTargets(targets)
}

// CloseUnmodifiedTabs closes all tabs that do not have unsaved modifications.
func (a *App) CloseUnmodifiedTabs() {
	a.mu.Lock()
	targets := make([]*buffer.Document, 0, len(a.Tabs))
	for _, d := range a.Tabs {
		if d != nil && !d.IsDirty() {
			targets = append(targets, d)
		}
	}
	if len(targets) == 1 && len(a.Tabs) == 1 && targets[0].Path == "" && targets[0].Len() == 0 {
		a.mu.Unlock()
		return
	}
	a.mu.Unlock()

	a.closeTargets(targets)
}

// CloseAllTabs resets tabs to a single blank Untitled document, respecting confirmations.
func (a *App) CloseAllTabs() {
	a.mu.Lock()
	if len(a.Tabs) == 1 && a.Tabs[0] != nil && a.Tabs[0].Path == "" && !a.Tabs[0].IsDirty() {
		a.mu.Unlock()
		return
	}
	targets := make([]*buffer.Document, len(a.Tabs))
	copy(targets, a.Tabs)
	a.mu.Unlock()

	a.closeTargets(targets)
}

// CopyFilePath copies the active document's path or title to clipboard.
func (a *App) CopyFilePath(index int) {
	a.mu.Lock()
	if index < 0 || index >= len(a.Tabs) {
		a.mu.Unlock()
		return
	}
	doc := a.Tabs[index]
	path := doc.Path
	if path == "" {
		path = doc.Title
	}
	a.mu.Unlock()

	_ = mygo.Clipboard.Write(transfer.TextData(path))
}

// ActiveDocument returns the currently selected document.
func (a *App) ActiveDocument() *buffer.Document {
	a.mu.Lock()
	defer a.mu.Unlock()

	if len(a.Tabs) == 0 {
		return nil
	}
	if a.ActiveTab < 0 || a.ActiveTab >= len(a.Tabs) {
		a.ActiveTab = 0
	}
	return a.Tabs[a.ActiveTab]
}

// OpenFile loads a file into a new or active clean tab using zero-copy mapping.
// Large files (> 5MB) are loaded asynchronously in the background to prevent UI freezing.
func (a *App) OpenFile(path string) error {
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	size := fi.Size()
	title := filepath.Base(path)
	pathKey, _ := filepath.Abs(path)

	a.mu.Lock()
	// Folder search and the CLI may name the same file with absolute and
	// relative paths. Keep an existing tab's path, buffer and unsaved edits.
	for idx, t := range a.Tabs {
		if t == nil || t.Path == "" {
			continue
		}
		if t.Path != path {
			existingKey, _ := filepath.Abs(t.Path)
			if pathKey == "" || existingKey != pathKey {
				continue
			}
			// Lexical cleaning can collapse ".." across a symlink even
			// though the original spellings name different disk files.
			existingInfo, err := os.Stat(t.Path)
			if err != nil || !os.SameFile(fi, existingInfo) {
				continue
			}
		}
		a.ActiveTab = idx
		a.mu.Unlock()
		a.recordRecent(path)
		a.refreshDocumentSearch()
		return a.persistSession()
	}
	a.mu.Unlock()

	// If file is large (> 5MB), load asynchronously to keep UI thread at 120 FPS
	if size > 5*1024*1024 {
		doc := &buffer.Document{
			ID:          path,
			Path:        path,
			Title:       title,
			Encoding:    "UTF-8",
			CRLF:        false,
			Dirty:       false,
			Loading:     true,
			LoadingSize: size,
			ReadyCh:     make(chan struct{}),
		}
		doc.RecordDiskStat(fi)

		a.mu.Lock()
		if len(a.Tabs) == 1 && a.Tabs[0].Path == "" && !a.Tabs[0].IsDirty() && a.Tabs[0].Len() == 0 {
			a.Tabs[0] = doc
			a.ActiveTab = 0
		} else {
			a.Tabs = append(a.Tabs, doc)
			a.ActiveTab = len(a.Tabs) - 1
		}
		a.mu.Unlock()

		a.recordRecent(path)
		a.refreshDocumentSearch()
		sessionErr := a.persistSession()

		go func() {
			start := time.Now()
			a.loadDocument(path, doc, 0, 0)
			a.mu.Lock()
			if a.hasTabLocked(doc) {
				a.LastOpLatency = time.Since(start)
			}
			a.mu.Unlock()
		}()

		return sessionErr
	}

	// For standard files (<= 5MB), load synchronously
	start := time.Now()
	payload, err := fileio.LoadFile(path)
	if err != nil {
		return err
	}
	defer payload.Close()

	str := unsafe.String(unsafe.SliceData(payload.Data), len(payload.Data))
	doc := buffer.NewDocument(path, title, str, path)
	doc.RecordDiskStat(fi)

	a.mu.Lock()
	if len(a.Tabs) == 1 && a.Tabs[0].Path == "" && !a.Tabs[0].IsDirty() && a.Tabs[0].Len() == 0 {
		a.Tabs[0] = doc
		a.ActiveTab = 0
	} else {
		a.Tabs = append(a.Tabs, doc)
		a.ActiveTab = len(a.Tabs) - 1
	}

	a.LastOpLatency = time.Since(start)
	a.mu.Unlock()

	a.recordRecent(path)
	a.refreshDocumentSearch()
	return a.persistSession()
}

func (a *App) writeDocumentToPath(doc *buffer.Document, targetPath string) error {
	if a.SettingsMgr != nil {
		cfg := a.SettingsMgr.Get()
		doc.ApplySaveTransforms(cfg.TrimTrailingOnSave, cfg.EnsureFinalNewline)
	}
	if err := fileio.SaveStream(targetPath, func(w io.Writer) error {
		_, err := doc.WriteSerialized(w)
		return err
	}); err != nil {
		return err
	}
	if fi, err := os.Stat(targetPath); err == nil {
		doc.RecordDiskStat(fi)
	}
	return nil
}

// SaveActiveFile saves the currently active document to disk.
func (a *App) SaveActiveFile() error {
	return a.SaveDocument(a.ActiveDocument())
}

// SaveDocument writes doc to its existing disk Path, marks it saved, and updates session state.
func (a *App) SaveDocument(doc *buffer.Document) error {
	if doc == nil || doc.Path == "" || doc.IsLoading() || doc.LoadingError() != nil {
		return fmt.Errorf("no target file path specified")
	}

	start := time.Now()
	if err := a.writeDocumentToPath(doc, doc.Path); err != nil {
		return err
	}
	doc.MarkSaved()

	a.mu.Lock()
	a.LastOpLatency = time.Since(start)
	a.mu.Unlock()

	return a.persistSession()
}

// SaveAllDirty saves every dirty document that has a disk path in a single session
// checkpoint and returns any dirty untitled documents that require Save As.
func (a *App) SaveAllDirty() ([]*buffer.Document, error) {
	a.mu.Lock()
	tabs := make([]*buffer.Document, len(a.Tabs))
	copy(tabs, a.Tabs)
	a.mu.Unlock()

	start := time.Now()
	var untitled []*buffer.Document
	savedAny := false
	for _, doc := range tabs {
		if doc == nil || doc.IsLoading() || doc.LoadingError() != nil || !doc.IsDirty() {
			continue
		}
		if doc.Path == "" {
			untitled = append(untitled, doc)
			continue
		}
		if err := a.writeDocumentToPath(doc, doc.Path); err != nil {
			if savedAny {
				_ = a.persistSession()
			}
			return untitled, err
		}
		doc.MarkSaved()
		savedAny = true
	}
	if savedAny {
		a.mu.Lock()
		a.LastOpLatency = time.Since(start)
		a.mu.Unlock()
		if err := a.persistSession(); err != nil {
			return untitled, err
		}
	}
	return untitled, nil
}

// SaveActiveFileAs saves the active document to a new target path.
func (a *App) SaveActiveFileAs(targetPath string) error {
	return a.SaveDocumentAs(a.ActiveDocument(), targetPath)
}

// SaveDocumentAs saves doc to a new path while preserving the active tab.
func (a *App) SaveDocumentAs(doc *buffer.Document, targetPath string) error {
	if doc == nil || doc.IsLoading() || doc.LoadingError() != nil {
		return fmt.Errorf("no ready document to save")
	}

	start := time.Now()
	if err := a.writeDocumentToPath(doc, targetPath); err != nil {
		return err
	}
	a.mu.Lock()
	doc.Path = targetPath
	doc.Title = filepath.Base(targetPath)
	doc.MarkSaved()
	a.LastOpLatency = time.Since(start)
	a.mu.Unlock()

	a.recordRecent(targetPath)
	return a.persistSession()
}

// SaveSession writes tab metadata to session storage.
// Clean disk files omit content. Large drafts use immutable private shadow files
// published before the WAL checkpoint that references them.
func (a *App) SaveSession() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.saveSessionLocked()
}

func (a *App) saveSessionLocked() error {
	if a.restoreErr != nil {
		return fmt.Errorf("session recovery failed; preserving checkpoint: %w", a.restoreErr)
	}
	if a.SessionMgr == nil {
		return nil
	}

	if a.shadowPaths == nil {
		previous, err := a.SessionMgr.LoadSnapshot()
		if err != nil {
			return err
		}
		a.shadowPaths = make(map[string]bool)
		if previous != nil {
			for _, tab := range previous.Tabs {
				if tab.ShadowPath != "" {
					a.shadowPaths[tab.ShadowPath] = true
				}
			}
		}
	}

	state := session.SessionState{
		Tabs: make([]session.TabSession, 0, len(a.Tabs)),
	}
	activeIdx := a.ActiveTab

	shadowDir := a.shadowDraftDir()
	if err := os.MkdirAll(shadowDir, 0o700); err != nil {
		return err
	}
	if a.workspaces.ActiveID != "" && a.workspaces.ActiveID != session.DefaultWorkspaceID {
		info, err := os.Lstat(shadowDir)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("workspace drafts path is not a directory")
		}
	}
	if err := os.Chmod(shadowDir, 0o700); err != nil {
		return err
	}

	for i, doc := range a.Tabs {
		if doc == nil {
			if i < a.ActiveTab && activeIdx > 0 {
				activeIdx--
			}
			continue
		}
		loading := doc.IsLoading()
		if err := doc.LoadingError(); err != nil {
			if doc.IsDirty() {
				return fmt.Errorf("load %s: %w", doc.Path, err)
			}
			if i < a.ActiveTab && activeIdx > 0 {
				activeIdx--
			}
			continue
		}
		if loading && doc.IsDirty() {
			return fmt.Errorf("draft %s still loading", doc.Title)
		}
		line, col := doc.CachedCaretPosition()
		crlf, hasCRLF := doc.SessionCRLF()
		content := ""
		shadowPath := ""

		if doc.IsDirty() || doc.Path == "" {
			if doc.Len() < 2*1024*1024 {
				content = doc.SerializedString()
			} else {
				// Immutable draft generations keep the prior checkpoint valid
				// until the WAL snapshot referencing this generation is durable.
				f, err := os.CreateTemp(shadowDir, "draft-*.draft")
				if err != nil {
					return err
				}
				shadowPath = f.Name()
				if err := f.Close(); err != nil {
					return err
				}
				if err := fileio.SaveStream(shadowPath, func(w io.Writer) error {
					_, werr := doc.WriteSerialized(w)
					return werr
				}); err != nil {
					return err
				}
			}
		}

		state.Tabs = append(state.Tabs, session.TabSession{
			ID:         doc.ID,
			Title:      doc.Title,
			Path:       doc.Path,
			Content:    content,
			ShadowPath: shadowPath,
			CursorLine: line,
			CursorCol:  col,
			IsDirty:    doc.IsDirty(),
			CRLF:       crlf,
			HasCRLF:    hasCRLF,
		})
	}
	switch {
	case len(state.Tabs) == 0, activeIdx < 0:
		state.ActiveIndex = 0
	case activeIdx >= len(state.Tabs):
		state.ActiveIndex = len(state.Tabs) - 1
	default:
		state.ActiveIndex = activeIdx
	}

	if err := a.SessionMgr.SaveSnapshot(state); err != nil {
		return err
	}
	keep := make(map[string]bool)
	for _, tab := range state.Tabs {
		if tab.ShadowPath != "" {
			keep[tab.ShadowPath] = true
		}
	}
	// Only remove drafts referenced by the prior checkpoint. Unknown files may
	// be recovery artifacts and are preserved for manual recovery.
	previousPaths := a.shadowPaths
	a.shadowPaths = keep
	for path := range previousPaths {
		if filepath.Dir(path) == shadowDir && !keep[path] {
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	}
	return nil
}

type sessionTabLoad struct {
	doc       *buffer.Document
	path      string
	line, col int
}

// RestoreSession loads prior tabs and state from session storage.
func (a *App) RestoreSession() error {
	return a.restoreSession(nil)
}

func (a *App) restoreSession(initial *session.SessionState) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	loads, err := a.restoreSessionLocked(initial, a.workspaces.Current().ID != session.DefaultWorkspaceID, false)
	if err != nil {
		a.restoreErr = err
	}
	a.startSessionLoads(loads)
	return err
}

func (a *App) startSessionLoads(loads []sessionTabLoad) {
	for _, load := range loads {
		go a.loadDocument(load.path, load.doc, load.line, load.col)
	}
}

// restoreSessionLocked may also populate a staged App before a workspace switch.
// Dirty drafts load synchronously when staging so a read failure prevents the swap.
func (a *App) restoreSessionLocked(state *session.SessionState, named, stage bool) ([]sessionTabLoad, error) {
	if a.SessionMgr == nil {
		return nil, nil
	}

	if state == nil {
		var err error
		state, err = a.SessionMgr.LoadSnapshot()
		if err != nil {
			return nil, err
		}
	}
	if state == nil {
		if named {
			return nil, fmt.Errorf("workspace checkpoint is missing")
		}
		return nil, nil
	}
	if len(state.Tabs) == 0 {
		return nil, nil
	}

	a.Tabs = make([]*buffer.Document, 0, len(state.Tabs))
	a.shadowPaths = make(map[string]bool)
	var loads []sessionTabLoad
	adjustedActive := state.ActiveIndex
	for origIdx, t := range state.Tabs {
		var doc *buffer.Document
		var loadPath string

		// Draft recovery is transactional: never silently fall back to the
		// original file if unsaved content cannot be loaded.
		if t.ShadowPath != "" {
			if named && filepath.Clean(filepath.Dir(t.ShadowPath)) != filepath.Clean(a.shadowDraftDir()) {
				return loads, fmt.Errorf("draft does not belong to this workspace: %s", t.ShadowPath)
			}
			stat := os.Stat
			if named {
				shadowDir, dirErr := os.Lstat(a.shadowDraftDir())
				if dirErr != nil || !shadowDir.IsDir() {
					return loads, fmt.Errorf("workspace drafts directory is unavailable")
				}
				stat = os.Lstat
			}
			fi, err := stat(t.ShadowPath)
			if err != nil {
				return loads, fmt.Errorf("restore draft %s: %w", t.ShadowPath, err)
			}
			if !fi.Mode().IsRegular() {
				return loads, fmt.Errorf("restore draft %s: not a regular file", t.ShadowPath)
			}
			a.shadowPaths[t.ShadowPath] = true
			if fi.Size() > 5*1024*1024 && !stage {
				doc = &buffer.Document{ID: t.ID, Path: t.Path, Title: t.Title, Encoding: "UTF-8", Dirty: true, Loading: true, LoadingSize: fi.Size(), ReadyCh: make(chan struct{})}
				loadPath = t.ShadowPath
			} else {
				payload, err := fileio.LoadFile(t.ShadowPath)
				if err != nil {
					return loads, fmt.Errorf("restore draft %s: %w", t.ShadowPath, err)
				}
				str := unsafe.String(unsafe.SliceData(payload.Data), len(payload.Data))
				doc = buffer.NewDocument(t.ID, t.Title, str, t.Path)
				_ = payload.Close()
				doc.SetDirty(true)
			}
		}

		// Case 2: Clean file on disk whose content was omitted from WAL
		if doc == nil && !t.IsDirty && t.ShadowPath == "" && t.Path != "" && t.Content == "" {
			fi, err := os.Stat(t.Path)
			if err == nil && !fi.Mode().IsRegular() {
				err = fmt.Errorf("not a regular file")
			}
			if err == nil && fi.Size() > 5*1024*1024 {
				// Large file: restore tab metadata instantly, load rope in background
				doc = &buffer.Document{
					ID:          t.Path,
					Path:        t.Path,
					Title:       t.Title,
					Encoding:    "UTF-8",
					Loading:     true,
					LoadingSize: fi.Size(),
					ReadyCh:     make(chan struct{}),
				}
				loadPath = t.Path
			} else if err == nil {
				var payload *fileio.FilePayload
				payload, err = fileio.LoadFile(t.Path)
				if err == nil {
					str := unsafe.String(unsafe.SliceData(payload.Data), len(payload.Data))
					doc = buffer.NewDocument(t.Path, t.Title, str, t.Path)
					_ = payload.Close()
					doc.RecordDiskStat(fi)
				}
			}
			if err != nil {
				log.Printf("gpad session: skipping unavailable clean file %s: %v", t.Path, err)
				a.prunedCleanOnRestore = true
				if origIdx < state.ActiveIndex && adjustedActive > 0 {
					adjustedActive--
				}
				continue
			}
		}

		if doc == nil {
			doc = buffer.NewDocument(t.ID, t.Title, t.Content, t.Path)
		}

		if loadPath != "" {
			doc.InitLoadingSession(t.CursorLine, t.CursorCol, t.CRLF, t.HasCRLF)
			a.Tabs = append(a.Tabs, doc)
			loads = append(loads, sessionTabLoad{doc: doc, path: loadPath, line: t.CursorLine, col: t.CursorCol})
			continue
		}

		if t.HasCRLF {
			doc.InitCRLF(t.CRLF)
		}

		if t.IsDirty || t.ShadowPath != "" {
			doc.SetDirty(true)
		} else {
			doc.MarkSaved()
		}
		if t.CursorLine > 0 && doc.State != nil {
			doc.State.GoTo(editor.Pos{Line: t.CursorLine - 1, Col: max(0, t.CursorCol-1)})
			doc.CaretPosition()
		}
		a.Tabs = append(a.Tabs, doc)
	}

	if adjustedActive >= 0 && adjustedActive < len(a.Tabs) {
		a.ActiveTab = adjustedActive
	} else {
		a.ActiveTab = 0
	}

	if len(a.Tabs) > a.tabCounter {
		a.tabCounter = len(a.Tabs)
	}

	return loads, nil
}

// TriggerSearch initiates a debounced asynchronous search without freezing the UI thread.
func (a *App) TriggerSearch(query string) {
	a.searchMu.Lock()
	defer a.searchMu.Unlock()

	if a.searchStopped {
		return
	}
	a.searchGeneration++
	generation := a.searchGeneration
	// Cancel existing in-flight search
	if a.searchCancel != nil {
		a.searchCancel()
		a.searchCancel = nil
	}
	if a.searchTimer != nil {
		a.searchTimer.Stop()
	}

	if query == "" {
		a.mu.Lock()
		a.SearchQuery = ""
		a.LastSearchQ = ""
		a.IsSearching = false
		a.SearchResults = search.Result{}
		a.mu.Unlock()
		return
	}

	a.mu.Lock()
	a.SearchQuery = query
	a.IsSearching = true
	a.mu.Unlock()

	// 300ms debounce
	a.searchTimer = time.AfterFunc(300*time.Millisecond, func() {
		a.executeSearchGeneration(query, generation)
	})
}

// executeAsyncSearch runs search in background goroutine with zero-lock and cancellation support.
func (a *App) executeAsyncSearch(query string) {
	a.searchMu.Lock()
	generation := a.searchGeneration
	a.searchMu.Unlock()
	a.executeSearchGeneration(query, generation)
}

func (a *App) executeSearchGeneration(query string, generation uint64) {
	a.searchMu.Lock()
	if a.searchStopped || generation != a.searchGeneration {
		a.searchMu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.searchCancel = cancel
	a.searchMu.Unlock()
	defer cancel()

	doc := a.ActiveDocument()
	if doc == nil || len(query) == 0 || doc.IsLoading() || doc.LoadingError() != nil {
		a.searchMu.Lock()
		defer a.searchMu.Unlock()
		if generation != a.searchGeneration || a.searchStopped {
			return
		}
		a.mu.Lock()
		a.IsSearching = false
		a.SearchResults = search.Result{}
		a.mu.Unlock()
		return
	}
	a.mu.Lock()
	path := doc.Path
	a.mu.Unlock()
	version := doc.Buffer.Version()

	var res search.Result
	// CRITICAL ZERO-LOCK OPTIMIZATION:
	// For clean files on disk, search directly over mmap pages!
	// 0 locks on editor.Buffer, 0 allocations, 0ms UI freeze!
	if path != "" && !doc.IsDirty() {
		payload, err := fileio.LoadFile(path)
		if err == nil {
			res = a.SearchEngine.FindAllContext(ctx, payload.Data, []byte(query))
			_ = payload.Close()
		}
	} else {
		// For dirty/draft documents, search over content
		content := doc.Content()
		if ctx.Err() != nil {
			return
		}
		res = a.SearchEngine.FindAllContext(ctx, []byte(content), []byte(query))
	}

	a.searchMu.Lock()
	defer a.searchMu.Unlock()
	if ctx.Err() != nil || generation != a.searchGeneration || a.searchStopped {
		return
	}
	a.mu.Lock()
	if a.ActiveTab < 0 || a.ActiveTab >= len(a.Tabs) || a.Tabs[a.ActiveTab] != doc || doc.Path != path || doc.Buffer.Version() != version {
		a.IsSearching = false
		a.SearchResults = search.Result{}
		a.mu.Unlock()
		return
	}
	a.SearchResults = res
	a.LastOpLatency = res.Duration
	a.LastSearchQ = query
	a.IsSearching = false
	a.mu.Unlock()
}

// IsSearchingActive returns whether a background search is running.
func (a *App) IsSearchingActive() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.IsSearching
}

// GetSearchResults returns the current search results.
func (a *App) GetSearchResults() search.Result {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.SearchResults
}

// PerformSearch executes search synchronously (used by unit tests).
func (a *App) PerformSearch(query string) {
	doc := a.ActiveDocument()
	if doc == nil || len(query) == 0 {
		a.mu.Lock()
		a.SearchResults = search.Result{}
		a.mu.Unlock()
		return
	}

	content := doc.Content()
	res := a.SearchEngine.FindAll([]byte(content), []byte(query))
	a.mu.Lock()
	defer a.mu.Unlock()
	a.SearchResults = res
	a.LastOpLatency = res.Duration
	a.LastSearchQ = query
	a.IsSearching = false
}

// recordSessionError makes failures from workflows without error returns visible.
func (a *App) recordSessionError(err error) {
	if err == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.recordSessionErrorLocked(err)
}

func (a *App) recordSessionErrorLocked(err error) {
	a.persistErr = err
	a.sessionRetry = true
	a.StatusMessage = err.Error()
	log.Printf("gpad persistence: %v", err)
}

func (a *App) persistSession() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	err := a.saveSessionLocked()
	if err != nil {
		a.recordSessionErrorLocked(err)
	} else {
		a.sessionRetry = false
	}
	return err
}

// SessionError returns the most recent persistence failure, including shutdown.
func (a *App) SessionError() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.persistErr
}

// loadDocument always publishes a terminal result, including failures.
func (a *App) loadDocument(path string, doc *buffer.Document, line, col int) {
	payload, err := fileio.LoadFile(path)
	if err != nil {
		doc.SetLoadError(err)
		a.mu.Lock()
		if a.hasTabLocked(doc) {
			a.recordSessionErrorLocked(err)
		}
		a.mu.Unlock()
		return
	}
	defer payload.Close()
	// NewBuffer's rope clones each leaf; no mmap-backed string escapes this call.
	text := unsafe.String(unsafe.SliceData(payload.Data), len(payload.Data))
	buf := editor.NewBuffer(text)
	if lang := editor.LanguageFor(doc.Path); lang != nil {
		buf.SetLanguage(lang)
	}
	st := &editor.State{Buffer: buf}
	if line > 0 {
		st.GoTo(editor.Pos{Line: line - 1, Col: max(0, col-1)})
	}
	if path == doc.Path {
		if fi, serr := os.Stat(path); serr == nil {
			doc.RecordDiskStat(fi)
		}
	}
	doc.SetBufferReady(buf, st)
}

func (a *App) hasTabLocked(doc *buffer.Document) bool {
	for _, tab := range a.Tabs {
		if tab == doc {
			return true
		}
	}
	return false
}

// OperationLatency returns the last measured operation time safely across workers.
func (a *App) OperationLatency() time.Duration {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.LastOpLatency
}

// refreshDocumentSearch invalidates results from a previously active document.
func (a *App) refreshDocumentSearch() {
	a.mu.Lock()
	query := a.SearchQuery
	a.SearchResults = search.Result{}
	a.LastSearchQ = ""
	a.mu.Unlock()
	a.TriggerSearch(query)
}
