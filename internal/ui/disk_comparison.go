package ui

import (
	"context"
	"fmt"

	"gpad/internal/app"
	"gpad/internal/buffer"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type diskComparisonState struct {
	open    bool
	doc     *buffer.Document
	source  *editor.Buffer
	eol     string
	request *app.DiskComparisonRequest
	result  *diskComparisonResult
}

type diskComparisonResult struct {
	view               *editor.DiffState
	diskEOL, editorEOL string
	status             string
	err                error
}

type diskComparisonWorker struct {
	request *app.DiskComparisonRequest
	done    chan diskComparisonResult
	cancel  context.CancelFunc
}

func (u *UI) compareWithDisk(doc *buffer.Document) {
	u.activeMenu = ""
	u.closeDiskComparison()

	u.diskComparison = diskComparisonState{open: true, doc: doc}
	request, err := u.app.CaptureDiskComparison(doc)
	if err != nil {
		u.diskComparison.result = &diskComparisonResult{err: err}
		return
	}
	u.diskComparison.source = doc.Buffer
	u.diskComparison.eol = doc.LineEndingDesc()
	u.diskComparison.request = &request
}

func (u *UI) closeDiskComparison() {
	if u.diskWorker != nil {
		u.diskWorker.cancel()
	}
	u.diskComparison = diskComparisonState{}
}

func (u *UI) updateDiskComparison(c *ui.Context) {
	state := &u.diskComparison
	if state.open && (state.doc != u.app.ActiveDocument() || (state.request != nil && !state.matchesDocument())) {
		u.closeDiskComparison()
	}
	if worker := u.diskWorker; worker != nil {
		select {
		case result := <-worker.done:
			worker.cancel()
			u.diskWorker = nil
			if state.request == worker.request {
				state.result = &result
			}
		default:
		}
	}
	if state.request == nil || state.result != nil || u.diskWorker != nil {
		return
	}

	// The native diff model has no cancellation API. Start the latest request
	// only after the prior worker exits, even if the previous panel closed.
	ctx, cancel := context.WithCancel(context.Background())
	worker := &diskComparisonWorker{
		request: state.request,
		done:    make(chan diskComparisonResult, 1),
		cancel:  cancel,
	}
	u.diskWorker = worker
	go func() {
		worker.done <- loadDiskComparison(ctx, *worker.request)
		c.Invalidate()
	}()
}

func (state *diskComparisonState) matchesDocument() bool {
	doc, request := state.doc, state.request
	return doc.ID == request.DocID && doc.Path == request.Path && !doc.IsLoading() &&
		doc.Buffer == state.source && doc.Buffer.Version() == request.BufferVersion &&
		doc.LineEndingDesc() == state.eol
}

func loadDiskComparison(ctx context.Context, request app.DiskComparisonRequest) diskComparisonResult {
	comparison, err := request.Load(ctx)
	if err != nil {
		return diskComparisonResult{err: err}
	}

	view := &editor.DiffState{Old: comparison.Disk, New: comparison.Editor, Layout: editor.DiffSplit}
	added, deleted := view.Stats()
	if err := ctx.Err(); err != nil {
		return diskComparisonResult{err: err}
	}
	status := fmt.Sprintf("+%d / −%d lines", added, deleted)
	if comparison.EqualText {
		status = "Editor and disk are identical"
		if comparison.DiskEOL != comparison.EditorEOL {
			status = "Only line endings differ"
		}
	}
	return diskComparisonResult{view: view, diskEOL: comparison.DiskEOL, editorEOL: comparison.EditorEOL, status: status}
}

func (u *UI) renderDiskComparison(c *ui.Context, t *ui.Theme) {
	u.updateDiskComparison(c)
	state := &u.diskComparison
	if !state.open {
		return
	}
	ui.DialogBase(c, &state.open, func(backdrop, panel ui.Element) {
		if !state.open {
			return
		}
		backdrop.Background(ui.RGBA(0, 0, 0, 0.4))
		width, height := c.Size()
		panel.Width(max(0, width-24)).Height(max(0, height-24)).Clip().Background(t.Background).
			Border(1, t.Border).Radius(6).Label("Compare with Disk")
		ui.Column(c.Key("disk-comparison")).Fill().Children(func() {
			ui.Row(c).FillWidth().Height(32).Padding(4, 8).Gap(8).Background(t.Surface).AlignItems(ui.Center).Children(func() {
				back := ui.ButtonBase(c.Key("disk-compare-back")).Height(22).Padding(2, 8).Radius(3).Border(1, t.Border).AutoFocus()
				if back.Hovered() {
					back.Background(t.SurfaceHover)
				}
				back.Children(func() { ui.Text(c, "Back").FontSize(11).TextColor(t.Text) })
				if back.Clicked() {
					state.open = false
					return
				}
				ui.Text(c, "Compare with Disk").FontSize(12).FontWeight(700).TextColor(t.Text)
				if state.request != nil {
					ui.Text(c, state.request.Title).Grow(1).SingleLine().Ellipsis("…").FontSize(11).
						TextColor(t.TextMuted).Tooltip(state.request.Path)
				}
			})
			u.renderDiskComparisonBody(c, t, state.result)
		})
	})
	if !state.open {
		u.closeDiskComparison()
	}
}

func (u *UI) renderDiskComparisonBody(c *ui.Context, t *ui.Theme, result *diskComparisonResult) {
	switch {
	case result == nil:
		ui.Text(c, "Loading comparison…").Padding(6, 8).FontSize(11).TextColor(t.TextMuted)
	case result.err != nil:
		ui.Text(c, "Compare failed: "+result.err.Error()).FillWidth().Padding(6, 8).FontSize(11).TextColor(t.Warning)
	default:
		ui.Text(c, result.status).FillWidth().Padding(2, 8).FontSize(11).TextColor(t.TextMuted)
		ui.Row(c).FillWidth().Height(22).Background(t.Surface).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Disk · "+result.diskEOL).Grow(1).Basis(0).Padding(2, 8).FontSize(11).TextColor(t.Text)
			ui.Box(c).Width(1).FillHeight().Background(t.Border)
			ui.Text(c, "Editor · "+result.editorEOL).Grow(1).Basis(0).Padding(2, 8).FontSize(11).TextColor(t.Text)
		})
		result.view.Font.Size = u.fontSize
		editor.DiffView(c.Key("disk-diff-view"), result.view).Grow(1).Basis(0).FillWidth()
	}
}
