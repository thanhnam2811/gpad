package ui

import (
	"fmt"
	"strings"

	"gpad/internal/keybind"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type paletteEntry struct {
	action   keybind.ActionDef
	display  string
	haystack string
}

type paletteState struct {
	open        bool
	query       string
	lastQuery   string
	selected    int
	entries     []paletteEntry
	filtered    []int
	initialized bool
}

func (u *UI) ensurePaletteEntries() {
	if u.palette.initialized {
		return
	}
	actions := u.keyRegistry.AllActions()
	u.palette.entries = make([]paletteEntry, 0, len(actions))
	for _, a := range actions {
		if a.ID == keybind.ActionViewCommandPalette {
			continue
		}
		disp := a.Category + ": " + a.Title
		u.palette.entries = append(u.palette.entries, paletteEntry{
			action:   a,
			display:  disp,
			haystack: strings.ToLower(disp),
		})
	}
	u.palette.filtered = make([]int, 0, len(u.palette.entries))
	u.palette.initialized = true
	u.refilterPalette()
}

func (u *UI) refilterPalette() {
	u.palette.filtered = u.palette.filtered[:0]
	q := u.palette.query
	for i := range u.palette.entries {
		if matchSubsequenceFolded(u.palette.entries[i].haystack, q) {
			u.palette.filtered = append(u.palette.filtered, i)
		}
	}
	u.palette.lastQuery = q
	if u.palette.selected >= len(u.palette.filtered) {
		u.palette.selected = max(0, len(u.palette.filtered)-1)
	}
}

func foldLowerASCII(b byte) byte {
	if b >= 'A' && b <= 'Z' {
		return b + ('a' - 'A')
	}
	return b
}

func matchSubsequenceFolded(haystackLower, query string) bool {
	if query == "" {
		return true
	}
	qi := 0
	for i := 0; i < len(haystackLower) && qi < len(query); i++ {
		qc := foldLowerASCII(query[qi])
		if qc == ' ' {
			qi++
			if qi >= len(query) {
				return true
			}
			qc = foldLowerASCII(query[qi])
		}
		if haystackLower[i] == qc {
			qi++
		}
	}
	for qi < len(query) && query[qi] == ' ' {
		qi++
	}
	return qi == len(query)
}

// OpenCommandPalette toggles the command palette modal (Ctrl+Shift+P).
func (u *UI) OpenCommandPalette() {
	u.ensurePaletteEntries()
	u.palette.open = !u.palette.open
	if u.palette.open {
		u.palette.query = ""
		u.palette.selected = 0
		u.refilterPalette()
	}
}

func (u *UI) renderCommandPalette(c *ui.Context, t *ui.Theme) {
	if !u.palette.open {
		return
	}
	u.ensurePaletteEntries()
	if u.palette.query != u.palette.lastQuery {
		u.refilterPalette()
	}

	ui.Modal(c, &u.palette.open, func() {
		col := ui.Column(c.Key("palette-modal")).Width(460).Background(t.Surface).Border(1, t.Border).Radius(8).Padding(12, 12).Gap(8)
		if col.OverlayShortcut(0, ui.KeyUp) && len(u.palette.filtered) > 0 {
			u.palette.selected = (u.palette.selected - 1 + len(u.palette.filtered)) % len(u.palette.filtered)
		}
		if col.OverlayShortcut(0, ui.KeyDown) && len(u.palette.filtered) > 0 {
			u.palette.selected = (u.palette.selected + 1) % len(u.palette.filtered)
		}

		col.Children(func() {
			ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "Command Palette").FontSize(12).FontWeight(700).TextColor(t.Text)
				ui.Text(c, "Esc to close").FontSize(10).TextColor(t.TextMuted)
			})

			input := ui.TextInput(c.Key("palette-input"), &u.palette.query).FillWidth().AutoFocus().Placeholder("Type a command...")
			if input.Changed() {
				u.palette.selected = 0
				u.refilterPalette()
			}
			if input.Submitted() && len(u.palette.filtered) > 0 {
				entry := u.palette.entries[u.palette.filtered[u.palette.selected]]
				u.palette.open = false
				u.dispatchAction(entry.action.ID)
				return
			}

			if len(u.palette.filtered) == 0 {
				ui.Text(c, "No matching commands").FontSize(11).TextColor(t.TextMuted).Padding(6, 4)
				return
			}

			limit := min(8, len(u.palette.filtered))
			ui.Column(c).FillWidth().Gap(1).Children(func() {
				for rowIdx := 0; rowIdx < limit; rowIdx++ {
					entryIdx := u.palette.filtered[rowIdx]
					entry := u.palette.entries[entryIdx]
					selected := rowIdx == u.palette.selected
					shortcut := u.keyRegistry.ShortcutString(entry.action.ID)

					btn := ui.ButtonBase(c.Key(fmt.Sprintf("pal-item-%d", rowIdx))).FillWidth().Height(24).Padding(2, 8).Radius(4).FocusRing(false)
					if selected {
						btn.Background(t.SurfaceHover)
					} else if btn.Hovered() {
						btn.Background(t.SurfaceHover)
					}
					btn.Children(func() {
						ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
							ui.Text(c, entry.display).FontSize(11).TextColor(t.Text)
							if shortcut != "" {
								ui.Text(c, shortcut).FontSize(10).TextColor(t.TextMuted)
							}
						})
					})
					if btn.Clicked() {
						u.palette.open = false
						u.dispatchAction(entry.action.ID)
					}
				}
			})
		})
	})
}

func (u *UI) dispatchAction(id keybind.ActionID) {
	doc := u.app.ActiveDocument()
	switch id {
	case keybind.ActionFileNew:
		u.app.NewTab("", "")
	case keybind.ActionFileOpen:
		u.openFileDialog()
	case keybind.ActionFileQuickOpen:
		u.OpenQuickOpen()
	case keybind.ActionFileWorkspaces:
		u.OpenWorkspaces()
	case keybind.ActionFileSave:
		u.saveFileDialog(false)
	case keybind.ActionFileSaveAs:
		u.saveFileDialog(true)
	case keybind.ActionFileSaveAll:
		u.SaveAllFiles()
	case keybind.ActionFileReopenClosed:
		_, _ = u.app.ReopenClosedTab()
	case keybind.ActionFileCloseTab:
		u.RequestCloseTab(u.app.ActiveTab)
	case keybind.ActionFileCloseOthers:
		u.RequestCloseOtherTabs(u.app.ActiveTab)
	case keybind.ActionFileCloseLeft:
		u.RequestCloseTabsToLeft(u.app.ActiveTab)
	case keybind.ActionFileCloseRight:
		u.RequestCloseTabsToRight(u.app.ActiveTab)
	case keybind.ActionFileCloseClean:
		u.RequestCloseUnmodifiedTabs()
	case keybind.ActionFileCloseAll:
		u.RequestCloseAllTabs()
	case keybind.ActionTabMoveLeft:
		u.app.MoveActiveTabLeft()
	case keybind.ActionTabMoveRight:
		u.app.MoveActiveTabRight()
	case keybind.ActionFileExit:
		u.RequestQuit()

	case keybind.ActionEditUndo:
		if doc != nil && !doc.IsLoading() && doc.State != nil {
			doc.State.Run(editor.Undo)
		}
	case keybind.ActionEditRedo:
		if doc != nil && !doc.IsLoading() && doc.State != nil {
			doc.State.Run(editor.Redo)
		}
	case keybind.ActionEditCut:
		if doc != nil && !doc.IsLoading() && doc.State != nil {
			doc.State.Run(editor.Cut)
		}
	case keybind.ActionEditCopy:
		if doc != nil && !doc.IsLoading() && doc.State != nil {
			doc.State.Run(editor.Copy)
		}
	case keybind.ActionEditPaste:
		if doc != nil && !doc.IsLoading() && doc.State != nil {
			doc.State.Run(editor.Paste)
		}
	case keybind.ActionEditSelectAll:
		if doc != nil && !doc.IsLoading() && doc.State != nil {
			doc.State.Run(editor.SelectAll)
		}
	case keybind.ActionEditDupLine:
		if doc != nil && !doc.IsLoading() && doc.State != nil {
			doc.State.Run(editor.DuplicateLinesDown)
		}
	case keybind.ActionEditDelLine:
		if doc != nil && !doc.IsLoading() && doc.State != nil {
			doc.State.Run(editor.DeleteLine)
		}
	case keybind.ActionEditToggleComment:
		if doc != nil && !doc.IsLoading() && doc.State != nil {
			doc.State.Run(editor.ToggleComment)
		}

	case keybind.ActionSearchFind:
		u.OpenFind()
	case keybind.ActionSearchFindInFolder:
		u.OpenFolderSearch()
	case keybind.ActionSearchReplace:
		u.OpenFindReplace()
	case keybind.ActionSearchFindNext:
		u.FindNext()
	case keybind.ActionSearchFindPrev:
		u.FindPrevious()
	case keybind.ActionSearchGoToLine:
		u.GoToLine()
	case keybind.ActionSearchSelectMatches:
		u.SelectAllMatches()

	case keybind.ActionViewToggleWrap:
		u.ToggleWordWrap()
	case keybind.ActionViewToggleLineNums:
		u.ToggleLineNumbers()
	case keybind.ActionViewMarkdownPreview:
		u.ToggleMarkdownPreview()
	case keybind.ActionViewMarkdownPreviewFull:
		u.ToggleMarkdownPreviewFull()
	case keybind.ActionViewCommandPalette:
		u.OpenCommandPalette()
	case keybind.ActionViewZoomIn:
		u.ZoomIn()
	case keybind.ActionViewZoomOut:
		u.ZoomOut()
	case keybind.ActionViewZoomReset:
		u.ZoomReset()
	case keybind.ActionViewFullScreen:
		u.ToggleFullScreen()

	case keybind.ActionDocConvertLF:
		if doc != nil {
			doc.SetCRLF(false)
		}
	case keybind.ActionDocFormat:
		u.FormatActiveDocument()
	case keybind.ActionDocConvertCRLF:
		if doc != nil {
			doc.SetCRLF(true)
		}
	case keybind.ActionDocCopyPath:
		u.app.CopyFilePath(u.app.ActiveTab)
	case keybind.ActionDocCompareDisk:
		u.compareWithDisk(doc)

	case keybind.ActionAppPreferences:
		u.settingsOpen = true
	case keybind.ActionHelpAbout:
		u.aboutOpen = true
	}
}
