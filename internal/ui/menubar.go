package ui

import (
	"fmt"
	"path/filepath"

	"gpad/internal/keybind"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type menuDef struct {
	id      string
	label   string
	width   float32
	content func()
}

// renderMenuBar renders the ultra-compact 22px in-window top menu bar.
func (u *UI) renderMenuBar(c *ui.Context, t *ui.Theme) {
	menus := []menuDef{
		{
			id:    "file",
			label: "File",
			width: 220,
			content: func() {
				renderMenuItem(c, t, "new-tab", "New Tab", u.keyRegistry.ShortcutString(keybind.ActionFileNew), false, func() {
					u.app.NewTab("", "")
					u.activeMenu = ""
				})
				renderMenuItem(c, t, "open-file", "Open File...", u.keyRegistry.ShortcutString(keybind.ActionFileOpen), false, func() { u.activeMenu = ""; u.openFileDialog() })
				renderMenuItem(c, t, "quick-open", "Quick Open...", u.keyRegistry.ShortcutString(keybind.ActionFileQuickOpen), false, u.OpenQuickOpen)
				renderMenuItem(c, t, "workspaces", "Workspaces...", u.keyRegistry.ShortcutString(keybind.ActionFileWorkspaces), false, u.OpenWorkspaces)
				renderMenuItem(c, t, "reopen-closed", "Reopen Closed Tab", u.keyRegistry.ShortcutString(keybind.ActionFileReopenClosed), false, func() {
					u.activeMenu = ""
					_, _ = u.app.ReopenClosedTab()
				})
				renderMenuItem(c, t, "save", "Save", u.keyRegistry.ShortcutString(keybind.ActionFileSave), false, func() { u.activeMenu = ""; u.saveFileDialog(false) })
				renderMenuItem(c, t, "save-as", "Save As...", u.keyRegistry.ShortcutString(keybind.ActionFileSaveAs), false, func() { u.activeMenu = ""; u.saveFileDialog(true) })
				renderMenuItem(c, t, "save-all", "Save All", u.keyRegistry.ShortcutString(keybind.ActionFileSaveAll), false, func() { u.activeMenu = ""; u.SaveAllFiles() })
				renderMenuSeparator(c, t)
				renderMenuItem(c, t, "close-tab", "Close Tab", u.keyRegistry.ShortcutString(keybind.ActionFileCloseTab), false, func() {
					u.activeMenu = ""
					u.RequestCloseTab(u.app.ActiveTab)
				})
				renderMenuItem(c, t, "close-other-tabs", "Close Other Tabs", "", false, func() {
					u.activeMenu = ""
					u.RequestCloseOtherTabs(u.app.ActiveTab)
				})
				renderMenuItem(c, t, "close-tabs-left", "Close Tabs to the Left", "", false, func() {
					u.activeMenu = ""
					u.RequestCloseTabsToLeft(u.app.ActiveTab)
				})
				renderMenuItem(c, t, "close-tabs-right", "Close Tabs to the Right", "", false, func() {
					u.activeMenu = ""
					u.RequestCloseTabsToRight(u.app.ActiveTab)
				})
				renderMenuItem(c, t, "close-clean-tabs", "Close Unmodified Tabs", "", false, func() {
					u.activeMenu = ""
					u.RequestCloseUnmodifiedTabs()
				})
				renderMenuItem(c, t, "close-all-tabs", "Close All Tabs", "", false, func() {
					u.activeMenu = ""
					u.RequestCloseAllTabs()
				})
				if recent := u.app.RecentFiles(); len(recent) > 0 {
					renderMenuSeparator(c, t)
					limit := min(6, len(recent))
					for i := 0; i < limit; i++ {
						p := recent[i]
						renderMenuItem(c, t, fmt.Sprintf("recent-%d", i), "Recent: "+filepath.Base(p), "", false, func() {
							u.activeMenu = ""
							_ = u.app.OpenFile(p)
						})
					}
					renderMenuItem(c, t, "clear-recent", "Clear Recent Files", "", false, func() {
						u.activeMenu = ""
						_ = u.app.ClearRecentFiles()
					})
				}
				renderMenuSeparator(c, t)
				renderMenuItem(c, t, "exit", "Exit", u.keyRegistry.ShortcutString(keybind.ActionFileExit), false, func() {
					u.activeMenu = ""
					u.RequestQuit()
				})
			},
		},
		{
			id:    "edit",
			label: "Edit",
			width: 210,
			content: func() {
				renderMenuItem(c, t, "undo", "Undo", u.keyRegistry.ShortcutString(keybind.ActionEditUndo), false, func() {
					u.activeMenu = ""
					if doc := u.app.ActiveDocument(); doc != nil && !doc.IsLoading() && doc.State != nil {
						doc.State.Run(editor.Undo)
					}
				})
				renderMenuItem(c, t, "redo", "Redo", u.keyRegistry.ShortcutString(keybind.ActionEditRedo), false, func() {
					u.activeMenu = ""
					if doc := u.app.ActiveDocument(); doc != nil && !doc.IsLoading() && doc.State != nil {
						doc.State.Run(editor.Redo)
					}
				})
				renderMenuSeparator(c, t)
				renderMenuItem(c, t, "cut", "Cut", u.keyRegistry.ShortcutString(keybind.ActionEditCut), false, func() {
					u.activeMenu = ""
					if doc := u.app.ActiveDocument(); doc != nil && !doc.IsLoading() && doc.State != nil {
						doc.State.Run(editor.Cut)
					}
				})
				renderMenuItem(c, t, "copy", "Copy", u.keyRegistry.ShortcutString(keybind.ActionEditCopy), false, func() {
					u.activeMenu = ""
					if doc := u.app.ActiveDocument(); doc != nil && !doc.IsLoading() && doc.State != nil {
						doc.State.Run(editor.Copy)
					}
				})
				renderMenuItem(c, t, "paste", "Paste", u.keyRegistry.ShortcutString(keybind.ActionEditPaste), false, func() {
					u.activeMenu = ""
					if doc := u.app.ActiveDocument(); doc != nil && !doc.IsLoading() && doc.State != nil {
						doc.State.Run(editor.Paste)
					}
				})
				renderMenuItem(c, t, "select-all", "Select All", u.keyRegistry.ShortcutString(keybind.ActionEditSelectAll), false, func() {
					u.activeMenu = ""
					if doc := u.app.ActiveDocument(); doc != nil && !doc.IsLoading() && doc.State != nil {
						doc.State.Run(editor.SelectAll)
					}
				})
				renderMenuSeparator(c, t)
				renderMenuItem(c, t, "duplicate-line", "Duplicate Line", u.keyRegistry.ShortcutString(keybind.ActionEditDupLine), false, func() {
					u.activeMenu = ""
					if doc := u.app.ActiveDocument(); doc != nil && !doc.IsLoading() && doc.State != nil {
						doc.State.Run(editor.DuplicateLinesDown)
					}
				})
				renderMenuItem(c, t, "delete-line", "Delete Line", u.keyRegistry.ShortcutString(keybind.ActionEditDelLine), false, func() {
					u.activeMenu = ""
					if doc := u.app.ActiveDocument(); doc != nil && !doc.IsLoading() && doc.State != nil {
						doc.State.Run(editor.DeleteLine)
					}
				})
				renderMenuItem(c, t, "toggle-comment", "Toggle Line Comment", u.keyRegistry.ShortcutString(keybind.ActionEditToggleComment), false, func() {
					u.activeMenu = ""
					if doc := u.app.ActiveDocument(); doc != nil && !doc.IsLoading() && doc.State != nil {
						doc.State.Run(editor.ToggleComment)
					}
				})
				renderMenuSeparator(c, t)
				renderMenuItem(c, t, "preferences", "Preferences...", u.keyRegistry.ShortcutString(keybind.ActionAppPreferences), false, func() {
					u.activeMenu = ""
					u.settingsOpen = true
				})
			},
		},
		{
			id:    "search",
			label: "Search",
			width: 220,
			content: func() {
				renderMenuItem(c, t, "find", "Find...", u.keyRegistry.ShortcutString(keybind.ActionSearchFind), false, func() {
					u.activeMenu = ""
					u.OpenFind()
				})
				renderMenuItem(c, t, "find-in-folder", "Find in Folder...", u.keyRegistry.ShortcutString(keybind.ActionSearchFindInFolder), false, u.OpenFolderSearch)
				renderMenuItem(c, t, "replace", "Replace...", u.keyRegistry.ShortcutString(keybind.ActionSearchReplace), false, func() {
					u.activeMenu = ""
					u.OpenFindReplace()
				})
				renderMenuItem(c, t, "find-next", "Find Next", u.keyRegistry.ShortcutString(keybind.ActionSearchFindNext), false, func() {
					u.activeMenu = ""
					u.FindNext()
				})
				renderMenuItem(c, t, "find-prev", "Find Previous", u.keyRegistry.ShortcutString(keybind.ActionSearchFindPrev), false, func() {
					u.activeMenu = ""
					u.FindPrevious()
				})
				renderMenuSeparator(c, t)
				renderMenuItem(c, t, "goto-line", "Go to Line...", u.keyRegistry.ShortcutString(keybind.ActionSearchGoToLine), false, func() {
					u.activeMenu = ""
					u.GoToLine()
				})
				renderMenuItem(c, t, "select-matches", "Select All Matches", u.keyRegistry.ShortcutString(keybind.ActionSearchSelectMatches), false, func() {
					u.activeMenu = ""
					u.SelectAllMatches()
				})
			},
		},
		{
			id:    "view",
			label: "View",
			width: 200,
			content: func() {
				wrapLabel := "Toggle Word Wrap"
				if doc := u.app.ActiveDocument(); doc != nil && !doc.IsLoading() && doc.State != nil && doc.State.IsSoftWrap() {
					wrapLabel = "✓ Word Wrap"
				}
				renderMenuItem(c, t, "word-wrap", wrapLabel, u.keyRegistry.ShortcutString(keybind.ActionViewToggleWrap), false, func() {
					u.activeMenu = ""
					u.ToggleWordWrap()
				})
				renderMenuItem(c, t, "line-numbers", "Toggle Line Numbers", "", false, func() {
					u.activeMenu = ""
					u.ToggleLineNumbers()
				})
				previewSupported := previewKindForDoc(u.app.ActiveDocument()) != PreviewKindNone
				previewSplitLabel := "Preview (Split)"
				if previewSupported && u.previewMode == PreviewSplit {
					previewSplitLabel = "✓ Preview (Split)"
				}
				renderMenuItem(c, t, "md-preview-split", previewSplitLabel, u.keyRegistry.ShortcutString(keybind.ActionViewMarkdownPreview), !previewSupported, func() {
					u.activeMenu = ""
					u.ToggleMarkdownPreview()
				})
				previewFullLabel := "Preview (Full)"
				if previewSupported && u.previewMode == PreviewFull {
					previewFullLabel = "✓ Preview (Full)"
				}
				renderMenuItem(c, t, "md-preview-full", previewFullLabel, u.keyRegistry.ShortcutString(keybind.ActionViewMarkdownPreviewFull), !previewSupported, func() {
					u.activeMenu = ""
					u.ToggleMarkdownPreviewFull()
				})
				renderMenuItem(c, t, "command-palette", "Command Palette...", u.keyRegistry.ShortcutString(keybind.ActionViewCommandPalette), false, func() {
					u.activeMenu = ""
					u.OpenCommandPalette()
				})
				renderMenuSeparator(c, t)
				renderMenuItem(c, t, "zoom-in", "Zoom In", u.keyRegistry.ShortcutString(keybind.ActionViewZoomIn), false, func() {
					u.activeMenu = ""
					u.ZoomIn()
				})
				renderMenuItem(c, t, "zoom-out", "Zoom Out", u.keyRegistry.ShortcutString(keybind.ActionViewZoomOut), false, func() {
					u.activeMenu = ""
					u.ZoomOut()
				})
				renderMenuItem(c, t, "zoom-reset", "Reset Zoom", u.keyRegistry.ShortcutString(keybind.ActionViewZoomReset), false, func() {
					u.activeMenu = ""
					u.ZoomReset()
				})
				renderMenuSeparator(c, t)
				renderMenuItem(c, t, "fullscreen", "Toggle Full Screen", u.keyRegistry.ShortcutString(keybind.ActionViewFullScreen), false, func() {
					u.activeMenu = ""
					u.ToggleFullScreen()
				})
			},
		},
		{
			id:    "doc",
			label: "Document",
			width: 220,
			content: func() {
				doc := u.app.ActiveDocument()
				renderMenuItem(c, t, "compare-disk", "Compare with Disk", "", doc == nil || doc.Path == "" || doc.IsLoading(), func() {
					u.compareWithDisk(doc)
				})
				renderMenuSeparator(c, t)
				lineEnding := "Line Ending: LF"
				encoding := "Encoding: UTF-8"
				if doc != nil {
					lineEnding = fmt.Sprintf("Line Ending: %s", doc.LineEndingDesc())
					encoding = fmt.Sprintf("Encoding: %s", doc.Encoding)
				}
				renderMenuItem(c, t, "format-doc", "Format Document", u.keyRegistry.ShortcutString(keybind.ActionDocFormat), !u.canFormatDocument(doc), func() {
					u.activeMenu = ""
					u.FormatActiveDocument()
				})
				renderMenuSeparator(c, t)
				renderMenuItem(c, t, "conv-lf", "Convert to LF (Unix)", "", false, func() {
					u.activeMenu = ""
					if doc != nil {
						doc.SetCRLF(false)
					}
				})
				renderMenuItem(c, t, "conv-crlf", "Convert to CRLF (Windows)", "", false, func() {
					u.activeMenu = ""
					if doc != nil {
						doc.SetCRLF(true)
					}
				})
				renderMenuSeparator(c, t)
				renderMenuItem(c, t, "info-enc", encoding, "", true, nil)
				renderMenuItem(c, t, "info-le", lineEnding, "", true, nil)
				renderMenuSeparator(c, t)
				renderMenuItem(c, t, "copy-doc-path", "Copy Document Path", "", false, func() {
					u.activeMenu = ""
					u.app.CopyFilePath(u.app.ActiveTab)
				})
			},
		},
		{
			id:    "help",
			label: "Help",
			width: 190,
			content: func() {
				renderMenuItem(c, t, "about", "About Gopad++", "", false, func() {
					u.activeMenu = ""
					u.aboutOpen = true
				})
			},
		},
	}

	var activeBtn ui.Element
	var activeContent func()
	var activeWidth float32

	ui.Row(c.Key("in-window-menubar")).FillWidth().Height(22).Background(t.Surface).Padding(0, 4).Gap(1).AlignItems(ui.Center).Children(func() {
		for _, m := range menus {
			menuItem := m
			btn := ui.ButtonBase(c.Key("menu-btn-"+menuItem.id)).Height(20).Padding(1, 7).Radius(3).FocusRing(false).AlignItems(ui.Center)

			isCurrent := u.activeMenu == menuItem.id

			if btn.Clicked() {
				if isCurrent {
					u.activeMenu = ""
				} else {
					u.activeMenu = menuItem.id
				}
			} else if u.activeMenu != "" && !isCurrent && btn.Hovered() {
				u.activeMenu = menuItem.id
			}

			isNowActive := u.activeMenu == menuItem.id
			if isNowActive || btn.Hovered() {
				btn.Background(t.SurfaceHover)
			}

			btn.Children(func() {
				ui.Text(c, menuItem.label).FontSize(11).TextColor(t.Text)
			})

			if isNowActive {
				activeBtn = btn
				activeContent = menuItem.content
				activeWidth = menuItem.width
			}
		}
	})

	// Render EXACTLY ONE PopoverBase attached to the active button (0 overlap possible)
	if u.activeMenu != "" && activeContent != nil {
		isOpen := true
		ui.PopoverBase(c, activeBtn, &isOpen, func(panel ui.Element) {
			panel.Background(t.Surface).Border(1, t.Border).Radius(4).Padding(3, 3).Width(activeWidth)
			ui.Column(c).FillWidth().Gap(1).Children(func() {
				activeContent()
			})
		})

		if !isOpen {
			u.activeMenu = ""
		}
	}
}
