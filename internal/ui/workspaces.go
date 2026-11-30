package ui

import (
	"os"
	"path/filepath"

	"gpad/internal/app"

	"github.com/egoist/mygo/ui"
)

type workspacePickerState struct {
	open       bool
	current    app.Workspace
	entries    []app.Workspace
	name, root string
	err        string
	list       ui.ListState
}

// OpenWorkspaces shows the workspace switcher and creation form.
func (u *UI) OpenWorkspaces() {
	u.activeMenu = ""
	u.palette.open = false
	u.workspacePicker = workspacePickerState{
		open:    true,
		current: u.app.CurrentWorkspace(),
		entries: u.app.Workspaces(),
		root:    u.defaultWorkspaceFolder(),
	}
}

func (u *UI) defaultWorkspaceFolder() string {
	if root := u.app.CurrentWorkspace().Root; root != "" {
		return root
	}
	if doc := u.app.ActiveDocument(); doc != nil && doc.Path != "" {
		return filepath.Dir(doc.Path)
	}
	root, _ := os.Getwd()
	return root
}

func (u *UI) workspaceChanged(c *ui.Context) {
	u.workspacePicker.open = false
	u.activeMenu = ""
	u.tabContextMenuOpen = false
	u.tabListMenuOpen = false
	u.editorContextMenu = EditorContextMenuState{}
	u.cancelConfirmClose()

	u.largeFindOpen = false
	u.largeFindQuery = ""
	u.largeMatchIndex = 0
	u.previewMode = PreviewOff
	u.mdCache = markdownPreviewCache{}
	u.quickOpen = quickOpenState{}
	u.pendingJump = documentJump{}
	u.closeDiskComparison()
	u.folderSearch.discardSearch()
	u.folderSearch.open = false
	u.folderSearch.query = ""
	u.folderSearch.root = u.defaultWorkspaceFolder()
	c.Invalidate()
}

func (u *UI) renderWorkspaces(c *ui.Context, t *ui.Theme) {
	state := &u.workspacePicker
	if !state.open {
		return
	}

	ui.DialogBase(c, &state.open, func(backdrop, panel ui.Element) {
		if !state.open {
			return
		}
		backdrop.Background(ui.RGBA(0, 0, 0, 0.4))
		width, height := c.Size()
		panelHeight := float32(144 + 27*min(len(state.entries), 8))
		if state.err != "" {
			panelHeight += 36
		}
		panel.Width(min(560, max(0, width-24))).Height(min(panelHeight, max(0, height-24))).
			Clip().Background(t.Background).Border(1, t.Border).Radius(6).Label("Workspaces")
		ui.Column(c.Key("workspace-picker")).Fill().Padding(8, 8).Gap(5).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, "Workspaces").FontSize(12).FontWeight(700).TextColor(t.Text)
				ui.Text(c, "Current: "+state.current.Name).Grow(1).Basis(0).SingleLine().Ellipsis("…").
					FontSize(11).TextColor(t.TextMuted)
				if compactDialogButton(c, t, "workspace-close", "Close").Clicked() {
					state.open = false
				}
			})
			if !state.open {
				return
			}
			ui.List(c.Key("workspace-list"), &state.list, len(state.entries)).
				FillWidth().Grow(1).Basis(0).Rows(func(r ui.ListRow) {
				u.renderWorkspaceRow(c, t, state.entries[r.Index])
			})
			if state.open {
				u.renderWorkspaceCreation(c, t)
			}
		})
	})
	if !state.open {
		state.entries = nil
	}
}

func (u *UI) renderWorkspaceRow(c *ui.Context, t *ui.Theme, workspace app.Workspace) {
	state := &u.workspacePicker
	active := workspace.ID == state.current.ID
	var row ui.Element
	if active {
		row = ui.Row(c).Label(workspace.Name + " (active workspace)").Background(t.SurfaceHover)
	} else {
		row = ui.ButtonBase(c).Label("Switch to " + workspace.Name)
		if row.Hovered() {
			row.Background(t.SurfaceHover)
		}
	}
	row.FillWidth().Height(27).Padding(3, 6).Radius(3)
	if workspace.Root != "" {
		row.Tooltip(workspace.Root)
	}
	row.Children(func() {
		ui.Row(c).Fill().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, workspace.Name).MaxWidthPercent(40).SingleLine().Ellipsis("…").FontSize(11).TextColor(t.Text)
			ui.Text(c, workspace.Root).Grow(1).Basis(0).SingleLine().Ellipsis("…").FontSize(10).TextColor(t.TextMuted)
			if active {
				ui.Text(c, "Active").FontSize(10).TextColor(t.TextMuted)
			}
		})
	})
	if state.open && !active && row.Clicked() {
		if err := u.app.SwitchWorkspace(workspace.ID); err != nil {
			state.err = "Could not switch workspace: " + err.Error()
		} else {
			u.workspaceChanged(c)
		}
	}
}

func (u *UI) renderWorkspaceCreation(c *ui.Context, t *ui.Theme) {
	state := &u.workspacePicker
	ui.Text(c, "New workspace").FontSize(11).FontWeight(600).TextColor(t.Text)
	name := ui.TextInput(c.Key("workspace-name"), &state.name).FillWidth().AutoFocus().
		Placeholder("Workspace name").Label("Workspace name")
	if name.Changed() {
		state.err = ""
	}
	submit := name.Submitted()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(4).Children(func() {
		root := ui.TextInput(c.Key("workspace-root"), &state.root).Grow(1).Basis(0).
			Placeholder("Workspace folder").Label("Workspace folder")
		if root.Changed() {
			state.err = ""
		}
		submit = root.Submitted() || submit
		if compactDialogButton(c, t, "workspace-browse", "Browse...").Clicked() {
			path, err := chooseDirectory("Choose Workspace Folder", state.root)
			if err != nil {
				state.err = "Could not choose folder: " + err.Error()
			} else if path != "" {
				state.root = path
				state.err = ""
			}
		}
		submit = compactDialogButton(c, t, "workspace-create", "Create").Clicked() || submit
	})
	if submit {
		if err := u.app.CreateWorkspace(state.name, state.root); err != nil {
			state.err = "Could not create workspace: " + err.Error()
		} else {
			u.workspaceChanged(c)
		}
	}
	if state.open && state.err != "" {
		ui.Text(c, state.err).FillWidth().FontSize(11).TextColor(t.Warning)
	}
}
