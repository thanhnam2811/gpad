package ui

import (
	"context"
	"fmt"
	"strings"

	"gpad/internal/search"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const folderSearchLimit = 200

type folderSearchState struct {
	open        bool
	root, query string
	message     string
	request     *folderSearchRequest
	worker      *folderSearchWorker
	result      *folderSearchResult
	list        ui.ListState
}

type folderSearchRequest struct {
	root, query string
}

type folderSearchWorker struct {
	request *folderSearchRequest
	done    chan folderSearchResult
	cancel  context.CancelFunc
}

type folderSearchResult struct {
	status, skipped string
	rows            []folderSearchRow
	err             error
}

type folderSearchRow struct {
	title, location, label string
	match                  search.FolderMatch
	warning                bool
}

// OpenFolderSearch opens the search panel, reusing the last chosen folder.
func (u *UI) OpenFolderSearch() {
	u.activeMenu = ""
	u.palette.open = false
	state := &u.folderSearch
	state.discardSearch()
	if state.root == "" {
		state.root = u.defaultWorkspaceFolder()
	}
	state.open = true
}

func (s *folderSearchState) discardSearch() {
	if s.worker != nil {
		s.worker.cancel()
	}
	s.request = nil
	s.result = nil
	s.message = ""
}

func (s *folderSearchState) startSearch(c *ui.Context) {
	s.discardSearch()
	s.request = &folderSearchRequest{root: s.root, query: s.query}
	s.updateSearch(c)
}

func (s *folderSearchState) updateSearch(c *ui.Context) {
	if worker := s.worker; worker != nil {
		select {
		case result := <-worker.done:
			worker.cancel()
			s.worker = nil
			if s.request == worker.request {
				s.request = nil
				s.result = &result
				s.list.ScrollTo(0, ui.Start)
			}
		default:
		}
	}
	if !s.open || s.request == nil || s.worker != nil {
		return
	}

	// Serialize generations so replacing a query releases the previous scan
	// before opening more files. Publish through the UI thread.
	ctx, cancel := context.WithCancel(context.Background())
	worker := &folderSearchWorker{
		request: s.request,
		done:    make(chan folderSearchResult, 1),
		cancel:  cancel,
	}
	s.worker = worker
	go func() {
		result, err := search.FindInFolder(ctx, worker.request.root, worker.request.query, folderSearchLimit)
		worker.done <- formatFolderSearch(result, err)
		c.Invalidate()
	}()
}

func formatFolderSearch(result search.FolderResult, err error) folderSearchResult {
	if err != nil {
		return folderSearchResult{err: err}
	}

	matches := fmt.Sprintf("%d matches", len(result.Matches))
	if result.Truncated {
		matches = fmt.Sprintf("First %d matches", len(result.Matches))
	}
	status := fmt.Sprintf("%s · %d files searched · %d skipped", matches, result.FilesSearched, result.FilesSkipped)
	if result.WarningCount > 0 {
		status += fmt.Sprintf(" · %d warnings", result.WarningCount)
	}

	var skipped []string
	if result.SkippedNonText > 0 {
		skipped = append(skipped, fmt.Sprintf("%d non-text", result.SkippedNonText))
	}
	if result.SkippedLongLines > 0 {
		skipped = append(skipped, fmt.Sprintf("%d with long lines", result.SkippedLongLines))
	}
	if result.SkippedSymlinks > 0 {
		skipped = append(skipped, fmt.Sprintf("%d symlinks", result.SkippedSymlinks))
	}
	if result.SkippedGit > 0 {
		skipped = append(skipped, fmt.Sprintf("%d .git entries", result.SkippedGit))
	}
	skipSummary := ""
	if len(skipped) > 0 {
		skipSummary = "Skipped " + strings.Join(skipped, ", ")
	}

	rows := make([]folderSearchRow, 0, len(result.Matches)+len(result.Warnings))
	var path string
	for _, match := range result.Matches {
		if match.Path != path {
			rows = append(rows, folderSearchRow{title: match.RelativePath})
			path = match.Path
		}
		rows = append(rows, folderSearchRow{
			match:    match,
			location: fmt.Sprintf("%d:%d", match.Line, match.Col),
			label:    fmt.Sprintf("Open %s:%d:%d", match.RelativePath, match.Line, match.Col),
		})
	}
	if len(result.Warnings) > 0 {
		rows = append(rows, folderSearchRow{title: "Warnings"})
		for _, warning := range result.Warnings {
			rows = append(rows, folderSearchRow{title: warning.Path + " — " + warning.Message, warning: true})
		}
	}
	return folderSearchResult{status: status, skipped: skipSummary, rows: rows}
}

func (u *UI) renderFolderSearch(c *ui.Context, t *ui.Theme) {
	state := &u.folderSearch
	state.updateSearch(c)
	if !state.open {
		return
	}

	ui.DialogBase(c, &state.open, func(backdrop, panel ui.Element) {
		if !state.open {
			return
		}
		backdrop.Background(ui.RGBA(0, 0, 0, 0.4))
		width, height := c.Size()
		panel.Width(min(720, max(0, width-24))).Height(min(480, max(0, height-24))).Clip().
			Background(t.Background).Border(1, t.Border).Radius(6).Label("Find in Folder")
		ui.Column(c.Key("folder-search")).Fill().Padding(8, 8).Gap(4).Children(func() {
			ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "Find in Folder").FontSize(12).FontWeight(700).TextColor(t.Text)
				if compactDialogButton(c, t, "folder-close", "Close").Clicked() {
					state.open = false
				}
			})
			state.renderSearchInputs(c, t)
			u.renderFolderSearchResults(c, t)
		})
	})
	if !state.open {
		state.discardSearch()
	}
}

func compactDialogButton(c *ui.Context, t *ui.Theme, key, label string) ui.Element {
	button := ui.ButtonBase(c.Key(key)).Height(24).Padding(2, 8).Radius(3).Border(1, t.Border)
	if button.Hovered() {
		button.Background(t.SurfaceHover)
	}
	button.Children(func() { ui.Text(c, label).FontSize(11).TextColor(t.Text) })
	return button
}

func (s *folderSearchState) renderSearchInputs(c *ui.Context, t *ui.Theme) {
	ui.Row(c).FillWidth().Gap(4).AlignItems(ui.Center).Children(func() {
		input := ui.TextInput(c.Key("folder-search-root"), &s.root).Grow(1).Basis(0).
			Placeholder("Folder path").Label("Folder path")
		if input.Changed() {
			s.discardSearch()
		}
		if compactDialogButton(c, t, "folder-browse", "Browse...").Clicked() {
			s.browseFolder()
		}
	})

	ui.Row(c).FillWidth().Gap(4).AlignItems(ui.Center).Children(func() {
		input := ui.TextInput(c.Key("folder-search-query"), &s.query).Grow(1).Basis(0).AutoFocus().
			Placeholder("Text to find (case sensitive)").Label("Search text")
		if input.Changed() {
			s.discardSearch()
		}
		if s.request != nil {
			if compactDialogButton(c, t, "folder-cancel", "Cancel").Clicked() {
				s.discardSearch()
				s.message = "Search canceled"
			}
		} else if compactDialogButton(c, t, "folder-find", "Search").Label("Start folder search").Clicked() {
			s.startSearch(c)
		}
		if input.Submitted() {
			s.startSearch(c)
		}
	})
}

func (s *folderSearchState) browseFolder() {
	path, err := chooseDirectory("Choose Folder", s.root)
	if err != nil {
		s.message = "Could not choose folder: " + err.Error()
	} else if path != "" && path != s.root {
		s.discardSearch()
		s.root = path
	}
}

func chooseDirectory(title, initial string) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:      mygo.FocusedWindow(),
		Title:       title,
		DefaultPath: initial,
		Directory:   true,
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

func (u *UI) renderFolderSearchResults(c *ui.Context, t *ui.Theme) {
	state := &u.folderSearch
	if state.message != "" {
		ui.Text(c, state.message).FillWidth().FontSize(11).TextColor(t.Text)
	}
	switch result := state.result; {
	case state.request != nil:
		ui.Text(c, "Searching…").FontSize(11).TextColor(t.TextMuted)
	case result == nil:
	case result.err != nil:
		ui.Text(c, "Search failed: "+result.err.Error()).FillWidth().FontSize(11).TextColor(t.Warning)
	default:
		ui.Text(c, result.status).FillWidth().FontSize(11).TextColor(t.TextMuted)
		if result.skipped != "" {
			ui.Text(c, result.skipped).FillWidth().FontSize(10).TextColor(t.TextMuted)
		}
		if len(result.rows) == 0 {
			return
		}
		ui.List(c.Key("folder-search-results"), &state.list, len(result.rows)).
			FillWidth().Grow(1).Basis(0).Rows(func(r ui.ListRow) {
			u.renderFolderSearchRow(c, t, result.rows[r.Index])
		})
	}
}

func (u *UI) renderFolderSearchRow(c *ui.Context, t *ui.Theme, row folderSearchRow) {
	if row.match.Path == "" {
		text := ui.Text(c, row.title).FillWidth().Height(22).Padding(2, 6).
			SingleLine().Ellipsis("…").Tooltip(row.title).FontSize(11)
		if row.warning {
			text.TextColor(t.Warning)
		} else {
			text.Background(t.Surface).TextColor(t.Text).FontWeight(600)
		}
		return
	}

	btn := ui.ButtonBase(c).FillWidth().Height(22).Padding(2, 6).Label(row.label)
	if btn.Hovered() {
		btn.Background(t.SurfaceHover)
	}
	btn.Children(func() {
		ui.Row(c).Fill().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, row.location).Width(64).SingleLine().FontSize(10).TextColor(t.TextMuted)
			ui.Text(c, row.match.Snippet).Grow(1).Basis(0).SingleLine().Ellipsis("…").FontSize(11).TextColor(t.Text)
		})
	})
	if btn.Clicked() {
		if err := u.app.OpenFile(row.match.Path); err != nil {
			u.folderSearch.message = "Open failed: " + err.Error()
			return
		}
		u.jumpToDocumentPosition(c, u.app.ActiveDocument(), row.match.Line, row.match.Col)
		u.folderSearch.open = false
	}
}
