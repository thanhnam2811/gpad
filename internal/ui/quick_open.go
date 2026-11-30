package ui

import (
	"gpad/internal/app"
	"gpad/internal/buffer"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

const quickOpenLimit = 8

type quickOpenState struct {
	open     bool
	index    *app.QuickOpenIndex
	query    string
	results  []app.QuickOpenResult
	line     int
	selected int
	err      string
}

// OpenQuickOpen shows a picker for currently open tabs and recent files.
func (u *UI) OpenQuickOpen() {
	u.activeMenu = ""
	u.palette.open = false
	index := u.app.NewQuickOpenIndex()
	results, line := index.Search("", quickOpenLimit)
	u.quickOpen = quickOpenState{open: true, index: index, results: results, line: line}
}

func (u *UI) renderQuickOpen(c *ui.Context, t *ui.Theme) {
	picker := &u.quickOpen
	if !picker.open {
		return
	}
	ui.Modal(c, &picker.open, func() {
		panel := ui.Column(c.Key("quick-open-panel")).Width(520).MaxWidthPercent(95).
			Background(t.Surface).Border(1, t.Border).Radius(6).Padding(8, 8).Gap(4)
		if count := len(picker.results); count > 0 {
			if panel.OverlayShortcut(0, ui.KeyUp) {
				picker.selected = (picker.selected + count - 1) % count
			}
			if panel.OverlayShortcut(0, ui.KeyDown) {
				picker.selected = (picker.selected + 1) % count
			}
		}

		panel.Children(func() {
			ui.Text(c, "Quick Open").FontSize(12).FontWeight(700).TextColor(t.Text)
			input := ui.TextInput(c.Key("quick-open-query"), &picker.query).FillWidth().AutoFocus().
				Placeholder("File name or path, optionally :line")
			if input.Changed() {
				picker.results, picker.line = picker.index.Search(picker.query, quickOpenLimit)
				picker.selected = 0
				picker.err = ""
			}
			if input.Submitted() && len(picker.results) > 0 {
				u.chooseQuickOpenResult(c, picker.results[picker.selected])
				if !picker.open {
					return
				}
			}
			if len(picker.results) == 0 {
				ui.Text(c, "No matching files or tabs").FontSize(11).TextColor(t.TextMuted).Padding(4, 4)
			}
			for i, result := range picker.results {
				row := ui.ButtonBase(c.Key(i)).FillWidth().Padding(3, 6).Radius(3).FocusRing(false)
				label := "Open " + result.Title
				if i == picker.selected {
					row.Background(t.SurfaceHover).Border(1, t.Accent)
				} else if row.Hovered() {
					row.Background(t.SurfaceHover)
				}
				if result.Path != "" {
					row.Tooltip(result.Path)
					label += " — " + result.Path
				}
				row.Label(label)
				row.Children(func() {
					ui.Column(c).FillWidth().Gap(1).Children(func() {
						ui.Text(c, result.Title).FontSize(11).TextColor(t.Text).FillWidth().SingleLine().Ellipsis("…")
						if result.Path != "" {
							ui.Text(c, result.Path).FontSize(10).TextColor(t.TextMuted).FillWidth().SingleLine().Ellipsis("…")
						}
					})
				})
				if row.Clicked() {
					picker.selected = i
					u.chooseQuickOpenResult(c, result)
					if !picker.open {
						return
					}
					input.Focus()
				}
			}
			if picker.err != "" {
				ui.Text(c, picker.err).FillWidth().FontSize(11).TextColor(t.Warning)
			}
		})
	})
	if !picker.open {
		*picker = quickOpenState{}
	}
}

func (u *UI) chooseQuickOpenResult(c *ui.Context, result app.QuickOpenResult) {
	doc, err := u.app.OpenQuickOpen(result)
	if err != nil {
		u.quickOpen.err = "Open failed: " + err.Error()
		return
	}
	if u.quickOpen.line > 0 {
		u.jumpToDocumentPosition(c, doc, u.quickOpen.line, 1)
	}
	u.quickOpen.open = false
}

// documentJump keeps the requested destination tied to the opened document
// while its buffer is loading. Coordinates are 1-based.
type documentJump struct {
	doc       *buffer.Document
	line, col int
}

func (u *UI) jumpToDocumentPosition(c *ui.Context, doc *buffer.Document, line, col int) {
	u.pendingJump = documentJump{doc: doc, line: line, col: col}
	if doc != nil && doc.IsLoading() && doc.ReadyCh != nil {
		ready := doc.ReadyCh
		go func() {
			<-ready
			c.Invalidate()
		}()
		return
	}
	u.applyPendingJump()
	c.Invalidate()
}

func (u *UI) applyPendingJump() {
	jump := u.pendingJump
	if jump.doc == nil || jump.doc.IsLoading() {
		return
	}
	u.pendingJump = documentJump{}
	_, current := u.app.FindTabIndexByID(jump.doc.ID)
	if current != jump.doc || current.LoadingError() != nil || current.State == nil {
		return
	}
	current.State.GoTo(editor.Pos{Line: max(0, jump.line-1), Col: max(0, jump.col-1)})
	current.CaretPosition()
}
