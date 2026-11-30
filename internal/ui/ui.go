package ui

import (
	"fmt"
	"gpad/internal/buildinfo"
	"math"
	"os/exec"
	"runtime"
	"strings"

	"gpad/internal/app"
	"gpad/internal/buffer"
	"gpad/internal/keybind"
	"gpad/internal/search"
	"gpad/internal/settings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// ConfirmCloseState stores data for the in-window confirm close modal and batch queue.
type ConfirmCloseState struct {
	Open          bool
	Doc           *buffer.Document
	TabIndex      int
	Error         string
	Queue         []string // remaining dirty document IDs awaiting confirmation
	DirtyIndex    int      // 1-based counter of current dirty prompt
	DirtyTotal    int      // total dirty documents in the batch
	QuittingAfter bool     // quit application after queue completes
}

// EditorContextMenuState stores data for the in-window editor context menu.
type EditorContextMenuState struct {
	Open   bool
	X, Y   float32
	Items  []*mygo.MenuItemSnapshot
	Chosen func(int)
}

// UI represents the native UI renderer.
type UI struct {
	app             *app.App
	keyRegistry     *keybind.Registry
	isDark          bool
	themeSet        bool
	largeFindOpen   bool
	largeFindQuery  string
	largeMatchIndex int

	// In-Window Popover Menu states (100% GPU rendered, zero native GTK popup)
	activeMenu         string // "", "file", "edit", "search", "view", "doc", "help"
	tabContextMenuOpen bool
	tabContextMenuIdx  int
	tabListMenuOpen    bool
	fontSize           float32

	// Quit & Close Confirmation state
	confirmOnExit         bool
	exitConfirmed         bool
	onQuit                func()
	onToggleFullScreen    func()
	settingsOpen          bool
	lastSyncedSettingsVer uint64

	// In-Window Editor Context Menu
	editorContextMenu EditorContextMenuState

	// In-Window Confirm Close Modal
	confirmClose ConfirmCloseState

	// File Preview state (Markdown, SVG, HTML, CSV/TSV, JSON)
	hostWin         *mygo.Window
	previewMode     PreviewMode
	previewSplitPct float32
	mdCache         markdownPreviewCache
	svgCache        svgPreviewCache
	htmlCache       htmlPreviewCache
	csvCache        csvPreviewCache
	jsonCache       jsonPreviewCache

	// Command Palette state
	palette paletteState

	quickOpen   quickOpenState
	pendingJump documentJump

	diskComparison  diskComparisonState
	diskWorker      *diskComparisonWorker
	folderSearch    folderSearchState
	workspacePicker workspacePickerState

	// In-Window About Modal
	aboutOpen bool

	// Plugin-based Format & Lint state
	tooling toolingState
}

type tabDragItem struct {
	DocID string
}

// NewUI initializes the UI renderer.
func NewUI(a *app.App) *UI {
	u := &UI{
		app:             a,
		keyRegistry:     keybind.NewRegistry(),
		isDark:          detectGnomeDarkMode(),
		fontSize:        13,
		previewSplitPct: 50,
		onQuit:          func() { mygo.App.Quit() },
		tooling:         newToolingState(),
	}

	cfg := u.currentSettings()
	u.fontSize = cfg.FontSize
	u.confirmOnExit = cfg.CloseBehavior == "confirm_on_exit"
	switch cfg.Theme {
	case "dark":
		u.isDark = true
	case "light":
		u.isDark = false
	}
	for actionStr, shortcutStr := range cfg.Keybindings {
		if b, err := keybind.ParseBinding(shortcutStr); err == nil {
			_ = u.keyRegistry.SetBinding(keybind.ActionID(actionStr), b)
		}
	}
	u.lastSyncedSettingsVer = u.currentSettingsVer()

	// Programmatic close requests must never discard unsaved modifications silently.
	a.OnConfirmClose = func(doc *buffer.Document) app.CloseAction {
		return app.CloseActionCancel
	}

	return u
}

func (u *UI) currentSettings() settings.Settings {
	if u.app != nil && u.app.SettingsMgr != nil {
		return u.app.SettingsMgr.Get()
	}
	return settings.Defaults()
}

func (u *UI) currentSettingsVer() uint64 {
	if u.app != nil && u.app.SettingsMgr != nil {
		return u.app.SettingsMgr.Version()
	}
	return 1
}

func (u *UI) updateSettings(fn func(*settings.Settings)) {
	if u.app != nil && u.app.SettingsMgr != nil {
		if err := u.app.SettingsMgr.Update(fn); err != nil {
			u.app.StatusMessage = "Settings save failed: " + err.Error()
		}
	}
}

func (u *UI) syncGlobalSettings() {
	ver := u.currentSettingsVer()
	if ver == u.lastSyncedSettingsVer {
		return
	}
	cfg := u.currentSettings()
	u.fontSize = cfg.FontSize
	u.confirmOnExit = cfg.CloseBehavior == "confirm_on_exit"
	switch cfg.Theme {
	case "dark":
		u.isDark = true
	case "light":
		u.isDark = false
	case "system":
		u.isDark = detectGnomeDarkMode()
	}
	u.lastSyncedSettingsVer = ver
}

func (u *UI) applySettingsToDoc(doc *buffer.Document) {
	if doc == nil || doc.IsLoading() || doc.State == nil {
		return
	}
	ver := u.currentSettingsVer()
	if doc.AppliedSettingsVer == ver {
		return
	}
	cfg := u.currentSettings()
	if doc.State.IsSoftWrap() != cfg.WordWrap {
		doc.State.ToggleSoftWrap()
	}
	doc.State.WrapColumn = cfg.WrapColumn
	if cfg.WrapColumn > 0 {
		doc.State.WrapGuides = []int{cfg.WrapColumn}
	} else {
		doc.State.WrapGuides = nil
	}
	doc.State.TabSize = cfg.TabSize
	switch cfg.IndentStyle {
	case "spaces":
		doc.State.Indent = editor.IndentSpaces
	case "tabs":
		doc.State.Indent = editor.IndentTabs
	default:
		doc.State.Indent = editor.IndentAuto
	}
	switch cfg.LineNumbers {
	case "relative":
		doc.State.LineNumbers = editor.LineNumbersRelative
	case "off":
		doc.State.LineNumbers = editor.LineNumbersOff
	default:
		doc.State.LineNumbers = editor.LineNumbersOn
	}
	switch cfg.ShowWhitespace {
	case "none":
		doc.State.Whitespace = editor.WhitespaceNone
	case "trailing":
		doc.State.Whitespace = editor.WhitespaceTrailing
	case "all":
		doc.State.Whitespace = editor.WhitespaceAll
	default:
		doc.State.Whitespace = editor.WhitespaceSelection
	}
	doc.State.NoAutoClose = !cfg.AutoCloseBrackets
	doc.State.Font.Size = cfg.FontSize
	doc.AppliedSettingsVer = ver
}

// SetFullScreenToggle registers the host window fullscreen toggle callback.
func (u *UI) SetFullScreenToggle(fn func()) {
	u.onToggleFullScreen = fn
}

// ToggleFullScreen invokes the registered fullscreen toggle handler.
func (u *UI) ToggleFullScreen() {
	if u.onToggleFullScreen != nil {
		u.onToggleFullScreen()
	}
}

// SetQuitHandler overrides the application quit callback (primarily for tests).
func (u *UI) SetQuitHandler(fn func()) {
	if fn == nil {
		u.onQuit = func() { mygo.App.Quit() }
		return
	}
	u.onQuit = fn
}

// SetHostWindow attaches the native window so HTML preview can lazily create a WebView.
func (u *UI) SetHostWindow(w *mygo.Window) {
	u.hostWin = w
}

func (u *UI) triggerQuit() {
	if u.onQuit != nil {
		u.onQuit()
		return
	}
	mygo.App.Quit()
}

// InterceptWindowClose handles OS window close events when Confirm on Exit is enabled.
func (u *UI) InterceptWindowClose() bool {
	if !u.confirmOnExit || u.exitConfirmed {
		return false
	}
	dirtyDocs := u.collectDirtyDocs()
	if len(dirtyDocs) == 0 {
		return false
	}
	u.RequestCloseTabs(dirtyDocs, true)
	return true
}

// RequestQuit triggers application exit, prompting to save modified tabs when configured.
func (u *UI) RequestQuit() {
	if !u.confirmOnExit {
		u.exitConfirmed = true
		u.triggerQuit()
		return
	}
	dirtyDocs := u.collectDirtyDocs()
	if len(dirtyDocs) == 0 {
		u.exitConfirmed = true
		u.triggerQuit()
		return
	}
	u.RequestCloseTabs(dirtyDocs, true)
}

func (u *UI) collectDirtyDocs() []*buffer.Document {
	var dirty []*buffer.Document
	for _, doc := range u.app.Tabs {
		if doc != nil && doc.IsDirty() {
			dirty = append(dirty, doc)
		}
	}
	return dirty
}

// ShowEditorContextMenu is called when an in-canvas right-click occurs on the editor.
func (u *UI) ShowEditorContextMenu(items []*mygo.MenuItemSnapshot, x, y float64, chosen func(int)) bool {
	u.editorContextMenu = EditorContextMenuState{
		Open:   true,
		X:      float32(x),
		Y:      float32(y),
		Items:  items,
		Chosen: chosen,
	}
	return true
}

// RequestCloseTab prompts the in-window modal if dirty, or closes immediately if clean.
func (u *UI) RequestCloseTab(idx int) {
	if idx < 0 || idx >= len(u.app.Tabs) {
		return
	}
	u.RequestCloseTabs([]*buffer.Document{u.app.Tabs[idx]}, false)
}

// RequestCloseOtherTabs closes all tabs except idx, prompting for dirty tabs.
func (u *UI) RequestCloseOtherTabs(idx int) {
	if idx < 0 || idx >= len(u.app.Tabs) {
		return
	}
	keep := u.app.Tabs[idx]
	targets := make([]*buffer.Document, 0, len(u.app.Tabs)-1)
	for _, d := range u.app.Tabs {
		if d != keep {
			targets = append(targets, d)
		}
	}
	u.RequestCloseTabs(targets, false)
}

// RequestCloseTabsToRight closes all tabs to the right of idx, prompting for dirty tabs.
func (u *UI) RequestCloseTabsToRight(idx int) {
	if idx < -1 || idx >= len(u.app.Tabs)-1 {
		return
	}
	targets := make([]*buffer.Document, len(u.app.Tabs)-(idx+1))
	copy(targets, u.app.Tabs[idx+1:])
	u.RequestCloseTabs(targets, false)
}

// RequestCloseTabsToLeft closes all tabs to the left of idx, prompting for dirty tabs.
func (u *UI) RequestCloseTabsToLeft(idx int) {
	if idx <= 0 || idx >= len(u.app.Tabs) {
		return
	}
	targets := make([]*buffer.Document, idx)
	copy(targets, u.app.Tabs[:idx])
	u.RequestCloseTabs(targets, false)
}

// RequestCloseUnmodifiedTabs closes all non-dirty tabs in one batch.
func (u *UI) RequestCloseUnmodifiedTabs() {
	var targets []*buffer.Document
	for _, d := range u.app.Tabs {
		if d != nil && !d.IsDirty() {
			targets = append(targets, d)
		}
	}
	if len(targets) == 1 && len(u.app.Tabs) == 1 && targets[0].Path == "" && targets[0].Len() == 0 {
		return
	}
	u.RequestCloseTabs(targets, false)
}

// RequestCloseAllTabs closes all tabs, prompting sequentially for any dirty tabs.
func (u *UI) RequestCloseAllTabs() {
	if len(u.app.Tabs) == 1 && u.app.Tabs[0] != nil && u.app.Tabs[0].Path == "" && !u.app.Tabs[0].IsDirty() {
		return
	}
	targets := make([]*buffer.Document, len(u.app.Tabs))
	copy(targets, u.app.Tabs)
	u.RequestCloseTabs(targets, false)
}

// RequestCloseTabs closes clean documents in one batch and queues dirty documents
// for sequential in-window confirmation.
func (u *UI) RequestCloseTabs(docs []*buffer.Document, quittingAfter bool) {
	var cleanIDs []string
	var dirtyDocs []*buffer.Document
	for _, doc := range docs {
		if doc == nil {
			continue
		}
		if doc.IsDirty() {
			dirtyDocs = append(dirtyDocs, doc)
		} else {
			cleanIDs = append(cleanIDs, doc.ID)
		}
	}
	if !quittingAfter && len(cleanIDs) > 0 {
		u.app.ForceCloseTabsByIDs(cleanIDs)
	}
	if len(dirtyDocs) == 0 {
		if quittingAfter {
			u.exitConfirmed = true
			u.triggerQuit()
		}
		return
	}

	firstDoc := dirtyDocs[0]
	firstIdx, _ := u.app.FindTabIndexByID(firstDoc.ID)
	if firstIdx < 0 {
		return
	}
	queue := make([]string, 0, len(dirtyDocs)-1)
	for _, d := range dirtyDocs[1:] {
		queue = append(queue, d.ID)
	}
	u.confirmClose = ConfirmCloseState{
		Open:          true,
		Doc:           firstDoc,
		TabIndex:      firstIdx,
		Queue:         queue,
		DirtyIndex:    1,
		DirtyTotal:    len(dirtyDocs),
		QuittingAfter: quittingAfter,
	}
}

func (u *UI) cancelConfirmClose() {
	u.confirmClose = ConfirmCloseState{}
	u.exitConfirmed = false
}

func (u *UI) advanceCloseQueue() {
	for len(u.confirmClose.Queue) > 0 {
		nextID := u.confirmClose.Queue[0]
		u.confirmClose.Queue = u.confirmClose.Queue[1:]
		idx, doc := u.app.FindTabIndexByID(nextID)
		if doc == nil || idx < 0 {
			continue
		}
		if !doc.IsDirty() {
			if !u.confirmClose.QuittingAfter {
				u.app.ForceCloseTabsByIDs([]string{doc.ID})
			}
			continue
		}
		u.confirmClose.DirtyIndex++
		u.confirmClose.Doc = doc
		u.confirmClose.TabIndex = idx
		u.confirmClose.Error = ""
		u.confirmClose.Open = true
		return
	}
	quitting := u.confirmClose.QuittingAfter
	u.confirmClose = ConfirmCloseState{}
	if quitting {
		u.exitConfirmed = true
		u.triggerQuit()
	}
}

func (u *UI) discardConfirmedTab() {
	doc := u.confirmClose.Doc
	tabIdx := u.confirmClose.TabIndex
	if doc == nil || tabIdx < 0 || tabIdx >= len(u.app.Tabs) || u.app.Tabs[tabIdx] != doc {
		u.confirmClose.Error = "Document changed while confirmation was open; close it again"
		return
	}
	u.app.ForceCloseTabsByIDs([]string{doc.ID})
	u.advanceCloseQueue()
}

func (u *UI) discardAllConfirmedTabs() {
	doc := u.confirmClose.Doc
	tabIdx := u.confirmClose.TabIndex
	if doc == nil || tabIdx < 0 || tabIdx >= len(u.app.Tabs) || u.app.Tabs[tabIdx] != doc {
		u.confirmClose.Error = "Document changed while confirmation was open; close it again"
		return
	}
	ids := make([]string, 0, 1+len(u.confirmClose.Queue))
	ids = append(ids, doc.ID)
	ids = append(ids, u.confirmClose.Queue...)
	u.app.ForceCloseTabsByIDs(ids)
	quitting := u.confirmClose.QuittingAfter
	u.confirmClose = ConfirmCloseState{}
	if quitting {
		u.exitConfirmed = true
		u.triggerQuit()
	}
}

func (u *UI) saveAllConfirmedTabs() {
	for u.confirmClose.Open && u.confirmClose.Doc != nil {
		doc := u.confirmClose.Doc
		tabIdx := u.confirmClose.TabIndex
		if tabIdx < 0 || tabIdx >= len(u.app.Tabs) || u.app.Tabs[tabIdx] != doc {
			u.confirmClose.Error = "Document changed while confirmation was open; close it again"
			return
		}
		if doc.Path == "" {
			path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
				Title:       "Save As - Gopad++",
				DefaultPath: doc.Title + ".txt",
			})
			if err != nil || path == "" {
				// User canceled Save As: stay on this document without losing it.
				return
			}
			if u.saveConfirmedTab(tabIdx, path) != nil {
				return
			}
		} else {
			if u.saveConfirmedTab(tabIdx, "") != nil {
				return
			}
		}
		u.advanceCloseQueue()
	}
}

// SaveAllFiles saves all dirty file-backed tabs in one checkpoint and prompts Save As
// for any dirty untitled tabs.
func (u *UI) SaveAllFiles() {
	untitled, err := u.app.SaveAllDirty()
	if err != nil {
		u.app.StatusMessage = "Save failed: " + err.Error()
		return
	}
	for _, doc := range untitled {
		if doc == nil {
			continue
		}
		idx, cur := u.app.FindTabIndexByID(doc.ID)
		if cur == nil || idx < 0 {
			continue
		}
		u.app.SwitchTab(idx)
		path, derr := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Title:       "Save As - Gopad++",
			DefaultPath: cur.Title + ".txt",
		})
		if derr != nil || path == "" {
			break
		}
		if serr := u.app.SaveActiveFileAs(path); serr != nil {
			u.app.StatusMessage = "Save failed: " + serr.Error()
			break
		}
	}
}

// detectGnomeDarkMode queries GNOME 46 color-scheme setting.
func detectGnomeDarkMode() bool {
	out, err := exec.Command("gsettings", "get", "org.gnome.desktop.interface", "color-scheme").Output()
	if err != nil {
		return true
	}
	return gnomeDarkPreference(string(out))
}

func gnomeDarkPreference(value string) bool {
	return strings.Trim(strings.TrimSpace(value), "\"'") == "prefer-dark"
}

const (
	minEditorFontSize     float32 = 8
	maxEditorFontSize     float32 = 36
	defaultEditorFontSize float32 = 13
)

// ToggleWordWrap toggles soft wrapping on the active editor document and persists the setting.
func (u *UI) ToggleWordWrap() {
	doc := u.app.ActiveDocument()
	if doc == nil || doc.IsLoading() || doc.State == nil {
		return
	}
	wrap := doc.State.ToggleSoftWrap()
	u.updateSettings(func(s *settings.Settings) {
		s.WordWrap = wrap
	})
}

// ToggleLineNumbers toggles line numbers in the gutter and persists the setting.
func (u *UI) ToggleLineNumbers() {
	doc := u.app.ActiveDocument()
	if doc == nil || doc.IsLoading() || doc.State == nil {
		return
	}
	next := "off"
	if doc.State.LineNumbers == editor.LineNumbersOff {
		doc.State.LineNumbers = editor.LineNumbersOn
		next = "on"
	} else {
		doc.State.LineNumbers = editor.LineNumbersOff
	}
	u.updateSettings(func(s *settings.Settings) {
		s.LineNumbers = next
	})
}

// ZoomIn increases the editor font size.
func (u *UI) ZoomIn() {
	if u.fontSize <= 0 {
		u.fontSize = defaultEditorFontSize
	}
	if u.fontSize < maxEditorFontSize {
		u.fontSize++
		u.applyFontSize()
		u.updateSettings(func(s *settings.Settings) { s.FontSize = u.fontSize })
	}
}

// ZoomOut decreases the editor font size.
func (u *UI) ZoomOut() {
	if u.fontSize <= 0 {
		u.fontSize = defaultEditorFontSize
	}
	if u.fontSize > minEditorFontSize {
		u.fontSize--
		u.applyFontSize()
		u.updateSettings(func(s *settings.Settings) { s.FontSize = u.fontSize })
	}
}

// ZoomReset restores the default editor font size.
func (u *UI) ZoomReset() {
	u.fontSize = defaultEditorFontSize
	u.applyFontSize()
	u.updateSettings(func(s *settings.Settings) { s.FontSize = u.fontSize })
}

func (u *UI) applyFontSize() {
	for _, doc := range u.app.Tabs {
		if doc != nil && !doc.IsLoading() && doc.State != nil {
			doc.State.Font.Size = u.fontSize
		}
	}
}

func (u *UI) shortcutAction(c *ui.Context, id keybind.ActionID) bool {
	b, ok := u.keyRegistry.TriggerBinding(id)
	if !ok {
		return false
	}
	return c.Shortcut(b.Mods, b.Key)
}

// Render builds the frame on each render cycle.
func (u *UI) Render(c *ui.Context) {
	u.syncGlobalSettings()

	// Theme synchronization with GNOME 46
	t := c.Theme()
	if u.isDark != t.Dark {
		if u.isDark {
			c.SetTheme(ui.DarkTheme())
		} else {
			c.SetTheme(ui.LightTheme())
		}
		t = c.Theme()
	}

	// Global keyboard shortcuts remain active when their menus are closed.
	if u.shortcutAction(c, keybind.ActionFileExit) {
		u.RequestQuit()
	}
	if u.shortcutAction(c, keybind.ActionFileOpen) {
		u.openFileDialog()
	}
	if u.shortcutAction(c, keybind.ActionFileQuickOpen) {
		u.OpenQuickOpen()
	}
	if u.shortcutAction(c, keybind.ActionFileWorkspaces) {
		u.OpenWorkspaces()
	}
	if u.shortcutAction(c, keybind.ActionFileSaveAs) {
		u.saveFileDialog(true)
	}
	if u.shortcutAction(c, keybind.ActionFileSaveAll) {
		u.SaveAllFiles()
	}
	if u.shortcutAction(c, keybind.ActionFileNew) {
		u.app.NewTab("", "")
	}
	if u.shortcutAction(c, keybind.ActionFileReopenClosed) {
		_, _ = u.app.ReopenClosedTab()
	}
	if u.shortcutAction(c, keybind.ActionFileCloseTab) {
		u.RequestCloseTab(u.app.ActiveTab)
	}
	if u.shortcutAction(c, keybind.ActionTabMoveLeft) {
		u.app.MoveActiveTabLeft()
	}
	if u.shortcutAction(c, keybind.ActionTabMoveRight) {
		u.app.MoveActiveTabRight()
	}
	if c.Shortcut(ui.Cmd, ui.KeyTab) {
		u.app.NextTab()
	}
	if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyTab) {
		u.app.PrevTab()
	}
	for i := 0; i < 9; i++ {
		if c.Shortcut(ui.Cmd, ui.Key(int(ui.Key1)+i)) {
			if i < len(u.app.Tabs) {
				u.app.SwitchTab(i)
			}
		}
	}
	if u.shortcutAction(c, keybind.ActionFileSave) {
		u.saveFileDialog(false)
	}
	if u.shortcutAction(c, keybind.ActionSearchFind) {
		u.OpenFind()
	}
	if u.shortcutAction(c, keybind.ActionSearchFindInFolder) {
		u.OpenFolderSearch()
	}
	if u.shortcutAction(c, keybind.ActionSearchReplace) {
		u.OpenFindReplace()
	}
	if u.shortcutAction(c, keybind.ActionSearchFindNext) {
		u.FindNext()
	}
	if u.shortcutAction(c, keybind.ActionSearchFindPrev) {
		u.FindPrevious()
	}
	if u.shortcutAction(c, keybind.ActionSearchGoToLine) {
		u.GoToLine()
	}
	if u.shortcutAction(c, keybind.ActionSearchSelectMatches) || c.Shortcut(ui.Cmd|ui.Shift, ui.KeyL) {
		u.SelectAllMatches()
	}
	if u.shortcutAction(c, keybind.ActionViewToggleWrap) {
		u.ToggleWordWrap()
	}
	if u.shortcutAction(c, keybind.ActionViewMarkdownPreview) {
		u.ToggleMarkdownPreview()
	}
	if u.shortcutAction(c, keybind.ActionViewMarkdownPreviewFull) {
		u.ToggleMarkdownPreviewFull()
	}
	if u.shortcutAction(c, keybind.ActionViewCommandPalette) {
		u.OpenCommandPalette()
	}
	if u.shortcutAction(c, keybind.ActionViewZoomIn) || c.Shortcut(ui.Cmd|ui.Shift, ui.KeyEqual) {
		u.ZoomIn()
	}
	if u.shortcutAction(c, keybind.ActionViewZoomOut) {
		u.ZoomOut()
	}
	if u.shortcutAction(c, keybind.ActionViewZoomReset) {
		u.ZoomReset()
	}
	if u.shortcutAction(c, keybind.ActionViewFullScreen) {
		u.ToggleFullScreen()
	}
	if u.shortcutAction(c, keybind.ActionAppPreferences) {
		u.settingsOpen = !u.settingsOpen
	}
	if u.shortcutAction(c, keybind.ActionDocFormat) {
		u.FormatActiveDocument()
	}

	u.applyPendingTooling()
	u.triggerLintIfNeeded(u.app.ActiveDocument(), u.currentSettings())
	u.applyPendingJump()

	// Main container - 0px margins, occupies full window
	mainCol := ui.Column(c).Fill().Padding(0).Gap(0)
	for _, droppedPath := range mainCol.DroppedFiles() {
		_ = u.app.OpenFile(droppedPath)
	}
	mainCol.Children(func() {
		// 1. In-Window High-Density Top Menu Bar (Height: 22px)
		u.renderMenuBar(c, t)

		// 2. SVG Vector Micro Toolbar (Height: 24px)
		u.renderToolbar(c, t)

		// 3. Compact Tab Bar (Height: 28px)
		u.renderTabBar(c, t)

		// 4. Main Code Editor Viewport (Fill remainder, 0px margins)
		u.renderEditor(c)

		// 5. Micro Status Bar (Height: 20px)
		u.renderStatusBar(c, t)
	})

	// In-Window Editor Context Menu (100% OpenGL, 0 GTK popup)
	if u.editorContextMenu.Open && len(u.editorContextMenu.Items) > 0 {
		ui.Overlay(c, func() {
			posX := u.editorContextMenu.X
			posY := u.editorContextMenu.Y
			if posX+200 > 940 {
				posX = 940 - 200
			}
			if posY+220 > 660 {
				posY = 660 - 220
			}

			panel := ui.Box(c.Key("ctx-panel")).Absolute().Left(posX).Top(posY)
			panel.Background(t.Surface).Border(1, t.Border).Radius(4).Padding(3, 3).Width(200)

			// Dismisses on Escape or whenever pointer presses anywhere outside the panel
			if panel.OverlayShortcut(0, ui.KeyEscape) || panel.PressedOutside() {
				u.editorContextMenu.Open = false
			}

			panel.Children(func() {
				ui.Column(c).FillWidth().Gap(1).Children(func() {
					for _, item := range u.editorContextMenu.Items {
						it := item
						if it == nil || !it.Visible {
							continue
						}
						if it.Type == 1 { // MenuItemSeparator
							renderMenuSeparator(c, t)
							continue
						}
						itemID := it.ID
						shortcut := it.Accelerator
						renderMenuItem(c, t, fmt.Sprintf("ctx-item-%d", itemID), it.Label, shortcut, !it.Enabled, func() {
							u.editorContextMenu.Open = false
							if u.editorContextMenu.Chosen != nil {
								u.editorContextMenu.Chosen(itemID)
							}
						})
					}
				})
			})
		})
	}

	// In-Window Confirmation Modal for Unsaved Changes (100% OpenGL, 0 GTK dialogs)
	if u.confirmClose.Open && u.confirmClose.Doc != nil {
		ui.Overlay(c, func() {
			doc := u.confirmClose.Doc
			tabIdx := u.confirmClose.TabIndex
			title := doc.Title
			if title == "" {
				title = "Untitled"
			}
			hasQueue := len(u.confirmClose.Queue) > 0
			panelWidth := float32(380)
			if hasQueue {
				panelWidth = 460
			}

			back := ui.Box(c.Key("confirm-backdrop")).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center().Background(ui.RGBA(0, 0, 0, 0.4)).Modal()
			if back.OverlayShortcut(0, ui.KeyEscape) {
				u.cancelConfirmClose()
				return
			}

			back.Children(func() {
				panel := ui.Column(c.Key("confirm-panel")).Width(panelWidth).Background(t.Surface).Border(1, t.Border).Radius(6).Padding(16, 16).Gap(12).Role(ui.RoleAlertDialog)
				if panel.OverlayShortcut(ui.Alt, ui.KeyD) {
					u.discardConfirmedTab()
					return
				}

				panel.Children(func() {
					ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "Gopad++").FontSize(14).FontWeight(600).TextColor(t.Text)
						if u.confirmClose.DirtyTotal > 1 {
							progress := fmt.Sprintf("(%d of %d unsaved)", u.confirmClose.DirtyIndex, u.confirmClose.DirtyTotal)
							ui.Text(c, progress).FontSize(11).TextColor(t.TextMuted)
						}
					})

					msg := fmt.Sprintf("Do you want to save changes to \"%s\"?", title)
					ui.Text(c, msg).FontSize(12).TextColor(t.Text)
					ui.Text(c, "Your changes will be lost if you don't save them.").FontSize(11).TextColor(t.TextMuted)
					if u.confirmClose.Error != "" {
						ui.Text(c, u.confirmClose.Error).FontSize(11).TextColor(t.Text)
					}

					ui.Row(c).FillWidth().Justify(ui.End).Gap(6).Margin(8, 0, 0, 0).Children(func() {
						cancelBtn := ui.ButtonBase(c.Key("confirm-cancel")).Height(24).Padding(2, 10).Radius(4).Border(1, t.Border)
						if cancelBtn.Hovered() {
							cancelBtn.Background(t.SurfaceHover)
						}
						cancelBtn.Children(func() {
							ui.Text(c, "Cancel").FontSize(11).TextColor(t.Text)
						})
						if cancelBtn.Clicked() {
							u.cancelConfirmClose()
						}

						if hasQueue {
							discardAllBtn := ui.ButtonBase(c.Key("confirm-discard-all")).Height(24).Padding(2, 10).Radius(4).Border(1, t.Border)
							if discardAllBtn.Hovered() {
								discardAllBtn.Background(t.SurfaceHover)
							}
							discardAllBtn.Children(func() {
								ui.Text(c, "Don't Save All").FontSize(11).TextColor(t.Text)
							})
							if discardAllBtn.Clicked() {
								u.discardAllConfirmedTabs()
							}
						}

						discardBtn := ui.ButtonBase(c.Key("confirm-discard")).Height(24).Padding(2, 10).Radius(4).Border(1, t.Border)
						if discardBtn.Hovered() {
							discardBtn.Background(t.SurfaceHover)
						}
						discardBtn.Children(func() {
							ui.Text(c, "Don't Save").FontSize(11).TextColor(t.Text)
						})
						if discardBtn.Clicked() {
							u.discardConfirmedTab()
						}

						if hasQueue {
							saveAllBtn := ui.ButtonBase(c.Key("confirm-save-all")).Height(24).Padding(2, 10).Radius(4).Border(1, t.Border)
							if saveAllBtn.Hovered() {
								saveAllBtn.Background(t.SurfaceHover)
							}
							saveAllBtn.Children(func() {
								ui.Text(c, "Save All").FontSize(11).TextColor(t.Text)
							})
							if saveAllBtn.Clicked() {
								u.saveAllConfirmedTabs()
							}
						}

						saveBtn := ui.ButtonBase(c.Key("confirm-save")).Height(24).Padding(2, 12).Radius(4).Background(t.Accent).AutoFocus()
						saveBtn.Children(func() {
							ui.Text(c, "Save").FontSize(11).TextColor(ui.RGB(255, 255, 255)).FontWeight(600)
						})
						if saveBtn.Clicked() {
							if doc.Path == "" {
								path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
									Title:       "Save As - Gopad++",
									DefaultPath: doc.Title + ".txt",
								})
								if err == nil && path != "" {
									if u.saveConfirmedTab(tabIdx, path) == nil {
										u.advanceCloseQueue()
									}
								}
							} else {
								if u.saveConfirmedTab(tabIdx, "") == nil {
									u.advanceCloseQueue()
								}
							}
						}
					})
				})
			})
		})
	}

	// In-Window About Gopad++ Modal (100% OpenGL GPU, zero GTK dialog)
	if u.aboutOpen {
		ui.Modal(c, &u.aboutOpen, func() {
			ui.Column(c).Width(420).Background(t.Surface).Border(1, t.Border).Radius(8).Padding(20, 20).Gap(14).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
					ui.Box(c).Size(38, 38).Radius(6).Background(t.SurfaceHover).Center().Children(func() {
						ui.Image(c, aboutIcon).Size(32, 32)
					})
					ui.Column(c).Gap(2).Children(func() {
						ui.Text(c, "Gopad++").FontSize(16).FontWeight(700).TextColor(t.Text)
						ui.Text(c, buildinfo.String()).FontSize(11).TextColor(t.TextMuted)
					})
				})

				renderMenuSeparator(c, t)

				ui.Column(c).Gap(6).Children(func() {
					renderAboutDetailRow(c, t, "Engine", "Pure Go & mygo/ui (Purego GPU OpenGL)")
					renderAboutDetailRow(c, t, "Host", runtime.GOOS+"/"+runtime.GOARCH)
					renderAboutDetailRow(c, t, "Performance", "Zero WebView • Zero Electron • 120Hz Target")
					renderAboutDetailRow(c, t, "License", "MIT Open Source")
				})

				ui.Row(c).FillWidth().Justify(ui.End).Margin(6, 0, 0, 0).Children(func() {
					okBtn := ui.ButtonBase(c.Key("about-ok-btn")).Height(26).Padding(2, 18).Radius(4).Background(t.Accent)
					okBtn.Children(func() {
						ui.Text(c, "OK").FontSize(11).FontWeight(600).TextColor(ui.RGB(255, 255, 255))
					})
					if okBtn.Clicked() {
						u.aboutOpen = false
					}
				})
			})
		})
	}

	u.renderSettingsModal(c, t)
	u.renderCommandPalette(c, t)
	u.renderQuickOpen(c, t)
	u.renderDiskComparison(c, t)
	u.renderFolderSearch(c, t)
	u.renderWorkspaces(c, t)
}

func renderAboutDetailRow(c *ui.Context, t *ui.Theme, label, val string) {
	ui.Row(c).FillWidth().Justify(ui.SpaceBetween).Children(func() {
		ui.Text(c, label).FontSize(11).FontWeight(600).TextColor(t.Text)
		ui.Text(c, val).FontSize(11).TextColor(t.TextMuted)
	})
}

func (u *UI) renderTabBar(c *ui.Context, t *ui.Theme) {
	tabBarBg := t.Surface
	activeTabBg := t.Background
	overflow := len(u.app.Tabs) > 8

	// Defer tab slice mutations (close, reorder, new tab) until after tab loops finish
	// so in-place compaction in App never leaves a remaining range iteration reading nil.
	var postTabAction func()
	deferTabAction := func(fn func()) {
		if postTabAction == nil {
			postTabAction = fn
		}
	}

	renderPills := func() {
		tabCount := len(u.app.Tabs)
		for i, doc := range u.app.Tabs {
			if doc == nil {
				continue
			}
			idx := i
			tabKey := doc.ID
			if tabKey == "" {
				tabKey = fmt.Sprintf("idx-%d", idx)
			}
			isActive := idx == u.app.ActiveTab
			bg := tabBarBg
			if isActive {
				bg = activeTabBg
			}

			// Individual tab pill: 26px high, flush at bottom (Radius: Top-Left=4, Top-Right=4, Bottom-Right=0, Bottom-Left=0)
			tabPill := ui.ButtonBase(c.Key("tab-pill-"+tabKey)).Height(26).Radius(4, 4, 0, 0).Padding(0, 8).FocusRing(false).AlignItems(ui.Center)
			if overflow {
				tabPill.Shrink(0)
			}
			isHovered := tabPill.Hovered()
			if !isActive && isHovered {
				tabPill.Background(t.SurfaceHover)
			} else {
				tabPill.Background(bg)
			}

			// Distinct active border at top and sides when active, seamless blend with editor background at bottom
			if isActive {
				tabPill.BorderWidth(1, 1, 0, 1).BorderColor(t.Border)
			}

			tabPill.Drag(tabDragItem{DocID: doc.ID})
			if tabPill.Dragging() {
				tabPill.Opacity(0.45)
			}
			if dragged, over := ui.DragOver[tabDragItem](tabPill); over && dragged.DocID != "" && dragged.DocID != doc.ID {
				if fromIdx, _ := u.app.FindTabIndexByID(dragged.DocID); fromIdx >= 0 {
					tabPill.DrawOver(func(p *ui.Painter, r ui.Rect) {
						barX := r.X
						if fromIdx < idx {
							barX = r.X + r.W - 2
						}
						p.Fill(ui.Rect{X: barX, Y: r.Y + 2, W: 2, H: r.H - 4}, t.Accent, 1)
					})
				}
			}
			if dropped, ok := ui.Drop[tabDragItem](tabPill); ok && dropped.DocID != "" && dropped.DocID != doc.ID {
				deferTabAction(func() {
					// The dropped tab takes the destination's former position.
					if fromIdx, _ := u.app.FindTabIndexByID(dropped.DocID); fromIdx >= 0 {
						u.app.MoveTab(fromIdx, idx)
					}
				})
			}

			// In-Window Tab Context Menu (Right Click)
			if tabPill.RightClicked() {
				u.tabContextMenuOpen = true
				u.tabContextMenuIdx = idx
			}

			isThisTabMenuOpen := u.tabContextMenuOpen && u.tabContextMenuIdx == idx
			ui.PopoverBase(c, tabPill, &isThisTabMenuOpen, func(panel ui.Element) {
				panel.Background(t.Surface).Border(1, t.Border).Radius(4).Padding(3, 3).Width(190)
				ui.Column(c).FillWidth().Gap(1).Children(func() {
					renderMenuItem(c, t, "tab-ctx-move-left-"+tabKey, "Move Tab Left", u.keyRegistry.ShortcutString(keybind.ActionTabMoveLeft), idx == 0, func() {
						u.tabContextMenuOpen = false
						deferTabAction(func() { u.app.MoveTab(idx, idx-1) })
					})
					renderMenuItem(c, t, "tab-ctx-move-right-"+tabKey, "Move Tab Right", u.keyRegistry.ShortcutString(keybind.ActionTabMoveRight), idx >= tabCount-1, func() {
						u.tabContextMenuOpen = false
						deferTabAction(func() { u.app.MoveTab(idx, idx+1) })
					})
					renderMenuSeparator(c, t)
					renderMenuItem(c, t, "tab-ctx-close-"+tabKey, "Close Tab", u.keyRegistry.ShortcutString(keybind.ActionFileCloseTab), false, func() {
						u.tabContextMenuOpen = false
						deferTabAction(func() { u.RequestCloseTab(idx) })
					})
					renderMenuItem(c, t, "tab-ctx-close-others-"+tabKey, "Close Other Tabs", "", false, func() {
						u.tabContextMenuOpen = false
						deferTabAction(func() { u.RequestCloseOtherTabs(idx) })
					})
					renderMenuItem(c, t, "tab-ctx-close-left-"+tabKey, "Close Tabs to the Left", "", false, func() {
						u.tabContextMenuOpen = false
						deferTabAction(func() { u.RequestCloseTabsToLeft(idx) })
					})
					renderMenuItem(c, t, "tab-ctx-close-right-"+tabKey, "Close Tabs to the Right", "", false, func() {
						u.tabContextMenuOpen = false
						deferTabAction(func() { u.RequestCloseTabsToRight(idx) })
					})
					renderMenuItem(c, t, "tab-ctx-close-clean-"+tabKey, "Close Unmodified Tabs", "", false, func() {
						u.tabContextMenuOpen = false
						deferTabAction(func() { u.RequestCloseUnmodifiedTabs() })
					})
					renderMenuSeparator(c, t)
					renderMenuItem(c, t, "tab-ctx-copy-path-"+tabKey, "Copy Full Path", "", false, func() {
						u.tabContextMenuOpen = false
						deferTabAction(func() { u.app.CopyFilePath(idx) })
					})
				})
			})

			if !isThisTabMenuOpen && u.tabContextMenuOpen && u.tabContextMenuIdx == idx {
				u.tabContextMenuOpen = false
			}

			// Content of tab pill
			var closedClicked bool
			tabPill.Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
					title := doc.Title
					if title == "" {
						title = "Untitled"
					}
					if doc.IsLoading() {
						title = title + " (loading...)"
					}

					textElem := ui.Text(c, title).FontSize(11).SingleLine()
					if isActive {
						textElem.TextColor(t.Text).FontWeight(600)
					} else {
						textElem.TextColor(t.TextMuted)
					}

					// Indicator slot with hover duality:
					if isHovered {
						closeBtn := ui.ButtonBase(c.Key("tab-x-"+tabKey)).Size(14, 14).Radius(3).Center().FocusRing(false)
						if closeBtn.Hovered() {
							closeBtn.Background(t.SurfaceHover)
						}
						closeBtn.Children(func() {
							ui.Text(c, "✕").FontSize(9).TextColor(t.Text)
						})
						if closeBtn.Clicked() {
							closedClicked = true
							deferTabAction(func() {
								u.RequestCloseTab(idx)
							})
						}
					} else if doc.IsDirty() {
						ui.Row(c).Size(14, 14).Center().Children(func() {
							ui.Text(c, "●").FontSize(8).TextColor(t.Warning)
						})
					} else {
						ui.Box(c).Size(14, 14)
					}
				})
			})

			if !closedClicked && tabPill.Clicked() {
				deferTabAction(func() {
					u.app.SwitchTab(idx)
				})
			}
		}
	}

	// Tab Bar container: Height 28px, 0px bottom padding, anchored directly to editor viewport
	ui.Row(c).FillWidth().Height(28).Background(tabBarBg).Padding(2, 4, 0, 4).Gap(2).AlignItems(ui.End).Children(func() {
		if overflow {
			ui.ScrollHorizontal(c.Key("tab-bar-scroll")).Grow(1).Shrink(1).Height(26).Gap(2).AlignItems(ui.End).Children(renderPills)
		} else {
			renderPills()
		}

		// New Tab Button "+"
		newTabBtn := ui.ButtonBase(c.Key("new-tab-btn")).Size(24, 24).Radius(4).Center().FocusRing(false).Margin(0, 0, 1, 0).Shrink(0)
		if newTabBtn.Hovered() {
			newTabBtn.Background(t.SurfaceHover)
		}
		newTabBtn.Children(func() {
			ui.Text(c, "+").FontSize(14).TextColor(t.TextMuted)
		})
		if newTabBtn.Clicked() {
			deferTabAction(func() {
				u.app.NewTab("", "")
			})
		}

		if overflow {
			listBtn := ui.ButtonBase(c.Key("tab-list-btn")).Size(22, 24).Radius(4).Center().FocusRing(false).Margin(0, 0, 1, 0).Shrink(0)
			if listBtn.Hovered() || u.tabListMenuOpen {
				listBtn.Background(t.SurfaceHover)
			}
			listBtn.Children(func() {
				ui.Text(c, "▾").FontSize(10).TextColor(t.TextMuted)
			})
			if listBtn.Clicked() {
				u.tabListMenuOpen = !u.tabListMenuOpen
			}
			ui.PopoverBase(c, listBtn, &u.tabListMenuOpen, func(panel ui.Element) {
				panel.Background(t.Surface).Border(1, t.Border).Radius(4).Padding(3, 3).Width(220)
				ui.Scroll(c.Key("tab-list-scroll")).MaxHeight(300).Children(func() {
					ui.Column(c).FillWidth().Gap(1).Children(func() {
						for i, doc := range u.app.Tabs {
							if doc == nil {
								continue
							}
							idx := i
							tabKey := doc.ID
							if tabKey == "" {
								tabKey = fmt.Sprintf("idx-%d", idx)
							}
							title := doc.Title
							if title == "" {
								title = "Untitled"
							}
							prefix := ""
							if doc.IsDirty() {
								prefix = "● "
							}
							shortcut := ""
							if idx == u.app.ActiveTab {
								shortcut = "Active"
							}
							renderMenuItem(c, t, "tab-jump-"+tabKey, prefix+title, shortcut, false, func() {
								u.tabListMenuOpen = false
								deferTabAction(func() {
									u.app.SwitchTab(idx)
								})
							})
						}
					})
				})
			})
		} else {
			// Empty space: double-clicking opens a new tab; dropping a tab moves it to the end.
			emptySpace := ui.Row(c.Key("tab-empty-space")).FillWidth().Height(26)
			if dragged, over := ui.DragOver[tabDragItem](emptySpace); over && dragged.DocID != "" {
				emptySpace.DrawOver(func(p *ui.Painter, r ui.Rect) {
					p.Fill(ui.Rect{X: r.X, Y: r.Y + 2, W: 2, H: r.H - 4}, t.Accent, 1)
				})
			}
			if dropped, ok := ui.Drop[tabDragItem](emptySpace); ok && dropped.DocID != "" {
				srcID := dropped.DocID
				deferTabAction(func() {
					u.app.MoveTabByID(srcID, "", true)
				})
			}
			if emptySpace.DoubleClicked() {
				deferTabAction(func() {
					u.app.NewTab("", "")
				})
			}
		}
	})

	if postTabAction != nil {
		postTabAction()
	}
}

// OpenFind opens the find bar in the active editor.
func (u *UI) OpenFind() {
	doc := u.app.ActiveDocument()
	if doc == nil {
		return
	}
	if doc.IsLoading() || doc.Len() >= 5*1024*1024 {
		u.largeFindOpen = true
		return
	}
	if doc.State != nil {
		doc.State.Run(editor.Find)
	}
}

// OpenFindReplace opens the find & replace bar in the active editor.
func (u *UI) OpenFindReplace() {
	doc := u.app.ActiveDocument()
	if doc == nil {
		return
	}
	if doc.IsLoading() || doc.Len() >= 5*1024*1024 {
		u.largeFindOpen = true
		return
	}
	if doc.State != nil {
		doc.State.Run(editor.FindReplace)
	}
}

// FindNext jumps to the next match.
func (u *UI) FindNext() {
	doc := u.app.ActiveDocument()
	if doc == nil || doc.IsLoading() {
		return
	}
	if u.largeFindOpen {
		res := u.app.GetSearchResults()
		if len(res.Matches) > 0 {
			u.largeMatchIndex = (u.largeMatchIndex + 1) % len(res.Matches)
			u.jumpToMatch(doc, res.Matches[u.largeMatchIndex])
		}
		return
	}
	if doc.State != nil {
		doc.State.Run(editor.FindNext)
	}
}

// FindPrevious jumps to the previous match.
func (u *UI) FindPrevious() {
	doc := u.app.ActiveDocument()
	if doc == nil || doc.IsLoading() {
		return
	}
	if u.largeFindOpen {
		res := u.app.GetSearchResults()
		if len(res.Matches) > 0 {
			u.largeMatchIndex = (u.largeMatchIndex - 1 + len(res.Matches)) % len(res.Matches)
			u.jumpToMatch(doc, res.Matches[u.largeMatchIndex])
		}
		return
	}
	if doc.State != nil {
		doc.State.Run(editor.FindPrevious)
	}
}

// GoToLine opens the go-to-line bar in the active editor.
func (u *UI) GoToLine() {
	if doc := u.app.ActiveDocument(); doc != nil && !doc.IsLoading() && doc.State != nil {
		doc.State.Run(editor.GoToLine)
	}
}

// SelectAllMatches selects all occurrences of the query as multi-carets.
func (u *UI) SelectAllMatches() {
	if doc := u.app.ActiveDocument(); doc != nil && !doc.IsLoading() && doc.State != nil {
		doc.State.Run(editor.SelectAllMatches)
	}
}

func (u *UI) jumpToMatch(doc *buffer.Document, m search.Match) {
	if doc == nil || doc.IsLoading() || doc.State == nil {
		return
	}
	if m.Line > 0 {
		doc.State.GoTo(editor.Pos{Line: m.Line - 1, Col: max(0, m.Col-1)})
		doc.State.Select(m.Offset, m.Offset+m.Length)
	}
}

func (u *UI) renderEditor(c *ui.Context) {
	doc := u.app.ActiveDocument()
	if doc == nil {
		ui.Column(c).FillWidth().Grow(1).Center().Children(func() {
			ui.Text(c, "No document open")
		})
		return
	}

	if doc.IsLoading() {
		ui.Column(c).FillWidth().Grow(1).Center().Children(func() {
			sizeMB := float64(doc.LoadingSize) / (1024 * 1024)
			loadingText := fmt.Sprintf("Loading \"%s\" (%.1f MB)... Please wait", doc.Title, sizeMB)
			ui.Text(c, loadingText).FontSize(13).TextColor(c.Theme().TextMuted)
		})
		return
	}

	if err := doc.LoadingError(); err != nil {
		ui.Column(c).FillWidth().Grow(1).Center().Children(func() { ui.Text(c, "Unable to load file: "+err.Error()).FontSize(13).TextColor(c.Theme().TextMuted) })
		return
	}
	if doc.State == nil {
		ui.Column(c).FillWidth().Grow(1).Center().Children(func() {
			ui.Text(c, "No document open")
		})
		return
	}

	t := c.Theme()

	// External file change banner (24px compact bar, checked via atomic flag PERF-023)
	if doc.Path != "" && doc.HasExternalChange() {
		ui.Row(c.Key("ext-change-bar")).FillWidth().Height(24).Background(t.Surface).Border(1, t.Warning).Padding(2, 8).Gap(8).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, "File changed on disk").FontSize(11).TextColor(t.Text)
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				compareBtn := ui.ButtonBase(c.Key("ext-compare-btn")).Height(18).Padding(1, 8).Radius(3).Border(1, t.Border).FocusRing(false)
				if compareBtn.Hovered() {
					compareBtn.Background(t.SurfaceHover)
				}
				compareBtn.Children(func() {
					ui.Text(c, "Compare").FontSize(10).TextColor(t.Text)
				})
				if compareBtn.Clicked() {
					u.compareWithDisk(doc)
				}

				reloadBtn := ui.ButtonBase(c.Key("ext-reload-btn")).Height(18).Padding(1, 8).Radius(3).Background(t.Accent).FocusRing(false)
				reloadBtn.Children(func() {
					ui.Text(c, "Reload").FontSize(10).FontWeight(600).TextColor(ui.RGB(255, 255, 255))
				})
				if reloadBtn.Clicked() {
					if err := u.app.ReloadDocument(doc); err != nil {
						u.app.StatusMessage = "Reload failed: " + err.Error()
					}
				}

				keepBtn := ui.ButtonBase(c.Key("ext-keep-btn")).Height(18).Padding(1, 8).Radius(3).Border(1, t.Border).FocusRing(false)
				if keepBtn.Hovered() {
					keepBtn.Background(t.SurfaceHover)
				}
				keepBtn.Children(func() {
					ui.Text(c, "Keep Current").FontSize(10).TextColor(t.Text)
				})
				if keepBtn.Clicked() {
					doc.AcknowledgeExternalChange()
				}
			})
		})
	}

	// If large file search bar is active, render docked bar above editor
	if u.largeFindOpen {
		ui.Row(c.Key("large-find-docked")).FillWidth().Height(28).Background(t.Surface).Border(1, t.Border).Padding(2, 8).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Find:").FontSize(11).TextColor(t.TextMuted)

			input := ui.TextInput(c.Key("large-find-input"), &u.largeFindQuery).Width(180)
			if input.Changed() {
				u.app.TriggerSearch(u.largeFindQuery)
				u.largeMatchIndex = 0
			}

			res := u.app.GetSearchResults()
			countStr := "0/0"
			if res.Count > 0 {
				countStr = fmt.Sprintf("%d/%d", u.largeMatchIndex+1, res.Count)
			}
			ui.Text(c, countStr).FontSize(11).TextColor(t.TextMuted)

			prevBtn := ui.ButtonBase(c.Key("large-find-prev")).Size(20, 20).Radius(3).Center()
			if prevBtn.Hovered() {
				prevBtn.Background(t.SurfaceHover)
			}
			prevBtn.Children(func() { ui.Text(c, "▲").FontSize(8) })
			if prevBtn.Clicked() && len(res.Matches) > 0 {
				u.largeMatchIndex = (u.largeMatchIndex - 1 + len(res.Matches)) % len(res.Matches)
				u.jumpToMatch(doc, res.Matches[u.largeMatchIndex])
			}

			nextBtn := ui.ButtonBase(c.Key("large-find-next")).Size(20, 20).Radius(3).Center()
			if nextBtn.Hovered() {
				nextBtn.Background(t.SurfaceHover)
			}
			nextBtn.Children(func() { ui.Text(c, "▼").FontSize(8) })
			if nextBtn.Clicked() && len(res.Matches) > 0 {
				u.largeMatchIndex = (u.largeMatchIndex + 1) % len(res.Matches)
				u.jumpToMatch(doc, res.Matches[u.largeMatchIndex])
			}

			closeBtn := ui.ButtonBase(c.Key("large-find-close")).Size(20, 20).Radius(3).Center()
			if closeBtn.Hovered() {
				closeBtn.Background(t.SurfaceHover)
			}
			closeBtn.Children(func() { ui.Text(c, "✕").FontSize(9) })
			if closeBtn.Clicked() {
				u.largeFindOpen = false
			}
		})
	}

	// Main code editor occupying entire central viewport
	if doc.State != nil {
		if doc.State.TopPadding == 0 {
			doc.State.TopPadding = 4
		}
		u.applySettingsToDoc(doc)
		if u.fontSize > 0 && doc.State.Font.Size != u.fontSize {
			doc.State.Font.Size = u.fontSize
		}
		if doc.State.OnInput == nil {
			doc.State.OnInput = func(ev ui.InputEvent) bool {
				if ev.Kind == ui.InputScroll && ev.Mods&ui.Cmd != 0 {
					if ev.DY < 0 {
						u.ZoomIn()
						return true
					} else if ev.DY > 0 {
						u.ZoomOut()
						return true
					}
				}
				return false
			}
		}
	}
	u.renderEditorWithPreview(c, t, doc)
}

func (u *UI) renderStatusBar(c *ui.Context, t *ui.Theme) {
	if err := u.app.SessionError(); err != nil {
		ui.Row(c).FillWidth().Height(20).Background(t.Surface).Padding(1, 8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Session save failed: "+err.Error()).FontSize(11).TextColor(t.TextMuted)
		})
		return
	}

	doc := u.app.ActiveDocument()
	line, col := 1, 1
	enc := "UTF-8"
	le := "LF"
	sizeStr := "0 B"
	tabSize := u.currentSettings().TabSize

	if doc != nil && !doc.IsLoading() {
		line, col = doc.CaretPosition()
		enc = doc.Encoding
		le = doc.LineEndingDesc()
		if doc.State != nil && doc.State.TabSize > 0 {
			tabSize = doc.State.TabSize
		}
		docLen := doc.Len()
		if docLen < 1024 {
			sizeStr = fmt.Sprintf("%d B", docLen)
		} else if docLen < 1024*1024 {
			sizeStr = fmt.Sprintf("%.1f KB", float64(docLen)/1024.0)
		} else {
			sizeStr = fmt.Sprintf("%.1f MB", float64(docLen)/(1024.0*1024.0))
		}
	}

	latUs := u.app.OperationLatency().Microseconds()
	zoomPct := 100
	if u.fontSize > 0 {
		zoomPct = int(math.Round(float64(u.fontSize) / float64(defaultEditorFontSize) * 100))
	}
	wrapStatus := "Wrap: Off"
	if doc != nil && !doc.IsLoading() && doc.State != nil && doc.State.IsSoftWrap() {
		wrapStatus = "Wrap: On"
	}

	ui.Row(c).FillWidth().Height(20).Background(t.Surface).Padding(1, 8).Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Text(c, fmt.Sprintf("Ln %d, Col %d  |  %s  |", line, col, enc)).FontSize(11).TextColor(t.TextMuted)

		renderStatusBtn(c, t, "sb-eol", le, func() {
			if doc != nil && !doc.IsLoading() {
				doc.SetCRLF(!doc.CRLF)
			}
		})
		ui.Text(c, "|  "+sizeStr+"  |").FontSize(11).TextColor(t.TextMuted)

		renderStatusBtn(c, t, "sb-tab", fmt.Sprintf("Tab: %d", tabSize), func() {
			next := 4
			switch tabSize {
			case 2:
				next = 4
			case 4:
				next = 8
			default:
				next = 2
			}
			u.updateSettings(func(s *settings.Settings) { s.TabSize = next })
		})
		ui.Text(c, "|").FontSize(11).TextColor(t.TextMuted)

		renderStatusBtn(c, t, "sb-zoom", fmt.Sprintf("%d%%", zoomPct), func() {
			u.ZoomReset()
		})
		ui.Text(c, "|").FontSize(11).TextColor(t.TextMuted)

		renderStatusBtn(c, t, "sb-wrap", wrapStatus, func() {
			u.ToggleWordWrap()
		})
		if errs, warns, hasLinter := u.activeDiagnosticStatus(doc, u.currentSettings()); hasLinter {
			ui.Text(c, fmt.Sprintf("|  ✕ %d  ⚠ %d", errs, warns)).FontSize(11).TextColor(t.TextMuted)
		}
		ui.Text(c, fmt.Sprintf("|  Latency: %d µs", latUs)).FontSize(11).TextColor(t.TextMuted)
	})
}

func renderStatusBtn(c *ui.Context, t *ui.Theme, key, label string, onClick func()) {
	btn := ui.ButtonBase(c.Key(key)).Height(18).Padding(0, 4).Radius(3).FocusRing(false).AlignItems(ui.Center)
	if btn.Hovered() {
		btn.Background(t.SurfaceHover)
	}
	btn.Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(t.TextMuted)
	})
	if btn.Clicked() && onClick != nil {
		onClick()
	}
}

// saveConfirmedTab saves the requested document and removes it for tab-only closes.
func (u *UI) saveConfirmedTab(index int, path string) error {
	doc := u.confirmClose.Doc
	if doc == nil || index < 0 || index >= len(u.app.Tabs) || u.app.Tabs[index] != doc {
		err := fmt.Errorf("document changed while confirmation was open; close it again")
		u.confirmClose.Error = err.Error()
		return err
	}
	var err error
	if path == "" {
		err = u.app.SaveDocument(doc)
	} else {
		err = u.app.SaveDocumentAs(doc, path)
	}
	if err != nil {
		u.confirmClose.Error = "Save failed: " + err.Error()
		return err
	}
	u.confirmClose.Error = ""
	if !u.confirmClose.QuittingAfter {
		u.app.ForceCloseTabsByIDs([]string{doc.ID})
	}
	return nil
}

func (u *UI) openFileDialog() {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "Open File - Gopad++"})
	if err == nil {
		for _, path := range paths {
			_ = u.app.OpenFile(path)
		}
	}
}

func (u *UI) saveFileDialog(saveAs bool) {
	doc := u.app.ActiveDocument()
	if doc == nil || doc.IsLoading() {
		return
	}
	if saveAs || doc.Path == "" {
		defaultPath := doc.Path
		if defaultPath == "" {
			defaultPath = doc.Title + ".txt"
		}
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Title: "Save As - Gopad++", DefaultPath: defaultPath})
		if err == nil && path != "" {
			_ = u.app.SaveActiveFileAs(path)
		}
	} else {
		_ = u.app.SaveActiveFile()
	}
}
