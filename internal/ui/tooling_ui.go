package ui

import (
	"context"
	"path/filepath"
	"sync/atomic"
	"time"

	"gpad/internal/buffer"
	"gpad/internal/settings"
	"gpad/internal/tooling"

	"github.com/egoist/mygo/ui/editor"
)

const formatToolTimeout = 3 * time.Second

type diagCount struct {
	errors   int
	warnings int
}

type formatDelivery struct {
	docID   string
	version uint64
	span    tooling.EditSpan
	changed bool
	err     error
}

type lintDeliveryBox struct {
	docID    string
	delivery tooling.LintDelivery
}

type toolingState struct {
	registry      *tooling.Registry
	coordinator   *tooling.Coordinator
	pendingLint   atomic.Pointer[lintDeliveryBox]
	pendingFormat atomic.Pointer[formatDelivery]
	diagCounts    map[string]diagCount
	lastLintDocID string
	lastLintPath  string
	lastLintVer   uint64
}

func newToolingState() toolingState {
	reg := tooling.NewDefaultRegistry()
	return toolingState{
		registry:    reg,
		coordinator: tooling.NewCoordinator(reg),
		diagCounts:  make(map[string]diagCount),
	}
}

func (u *UI) canFormatDocument(doc *buffer.Document) bool {
	if doc == nil || doc.IsLoading() || doc.LoadingError() != nil || doc.State == nil {
		return false
	}
	name := doc.Path
	if name == "" {
		name = doc.Title
	}
	return u.tooling.registry.ResolveFormatter(name, filepath.Dir(name), u.currentSettings().Tooling) != nil
}

// FormatActiveDocument runs the configured formatter for the active document and applies
// a single UTF-8-safe edit so Ctrl+Z undoes the entire format in one step.
func (u *UI) FormatActiveDocument() {
	doc := u.app.ActiveDocument()
	if !u.canFormatDocument(doc) {
		return
	}
	name := doc.Path
	if name == "" {
		name = doc.Title
	}
	cfg := u.currentSettings()
	f := u.tooling.registry.ResolveFormatter(name, filepath.Dir(name), cfg.Tooling)
	if f == nil {
		return
	}

	ver := doc.Buffer.Version()
	snap := doc.Buffer.Snapshot()
	req := tooling.FormatRequest{
		Path:    name,
		Content: snap.String(),
		TabSize: cfg.TabSize,
	}
	docID := doc.ID
	win := u.hostWin

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), formatToolTimeout)
		defer cancel()
		res, err := f.Format(ctx, req)
		if err != nil {
			u.tooling.pendingFormat.Store(&formatDelivery{docID: docID, version: ver, err: err})
			if win != nil {
				win.Invalidate()
			}
			return
		}
		if !res.Changed {
			u.tooling.pendingFormat.Store(&formatDelivery{docID: docID, version: ver, changed: false})
			if win != nil {
				win.Invalidate()
			}
			return
		}
		span, changed := tooling.ComputeMinimalEdit(req.Content, res.Formatted)
		u.tooling.pendingFormat.Store(&formatDelivery{
			docID:   docID,
			version: ver,
			span:    span,
			changed: changed,
		})
		if win != nil {
			win.Invalidate()
		}
	}()
}

func (u *UI) applyPendingTooling() {
	if fd := u.tooling.pendingFormat.Swap(nil); fd != nil {
		if fd.err != nil {
			u.app.StatusMessage = "Format failed: " + fd.err.Error()
		} else if fd.changed {
			if doc := u.app.ActiveDocument(); doc != nil && doc.ID == fd.docID && doc.Buffer != nil && doc.Buffer.Version() == fd.version {
				doc.Buffer.Edit(editor.Edit{
					Start: fd.span.Start,
					End:   fd.span.End,
					Text:  fd.span.Text,
				})
				u.app.StatusMessage = "Formatted document"
			}
		}
	}

	if ld := u.tooling.pendingLint.Swap(nil); ld != nil {
		for _, doc := range u.app.Tabs {
			if doc != nil && doc.ID == ld.docID && doc.Buffer != nil &&
				doc.Path == ld.delivery.Path && doc.Buffer.Version() == ld.delivery.Version {
				if doc.State != nil {
					doc.State.SetDiagnostics(ld.delivery.Version, ld.delivery.Diagnostics)
				}
				u.tooling.diagCounts[doc.ID] = diagCount{
					errors:   ld.delivery.Errors,
					warnings: ld.delivery.Warnings,
				}
				break
			}
		}
	}
}

func (u *UI) triggerLintIfNeeded(doc *buffer.Document, cfg settings.Settings) {
	if doc == nil || doc.IsLoading() || doc.LoadingError() != nil || doc.Buffer == nil {
		return
	}
	if !cfg.Tooling.LintOnSave || doc.Path == "" || doc.Dirty {
		return
	}
	ver := doc.Buffer.Version()
	if u.tooling.lastLintDocID == doc.ID && u.tooling.lastLintPath == doc.Path && u.tooling.lastLintVer == ver {
		return
	}
	linters := u.tooling.registry.ResolveLinters(doc.Path, filepath.Dir(doc.Path), cfg.Tooling)
	if len(linters) == 0 {
		delete(u.tooling.diagCounts, doc.ID)
		return
	}
	u.tooling.lastLintDocID = doc.ID
	u.tooling.lastLintPath = doc.Path
	u.tooling.lastLintVer = ver

	snap := doc.Buffer.Snapshot()
	docID := doc.ID
	win := u.hostWin
	u.tooling.coordinator.StartLint(tooling.LintRequest{
		Path:    doc.Path,
		Content: snap.String(),
		Version: ver,
	}, cfg.Tooling, func(d tooling.LintDelivery) {
		u.tooling.pendingLint.Store(&lintDeliveryBox{docID: docID, delivery: d})
		if win != nil {
			win.Invalidate()
		}
	})
}

func (u *UI) activeDiagnosticStatus(doc *buffer.Document, cfg settings.Settings) (errs, warns int, visible bool) {
	if doc == nil || doc.IsLoading() || doc.Path == "" {
		return 0, 0, false
	}
	if len(u.tooling.registry.ResolveLinters(doc.Path, filepath.Dir(doc.Path), cfg.Tooling)) == 0 {
		return 0, 0, false
	}
	c := u.tooling.diagCounts[doc.ID]
	return c.errors, c.warnings, true
}
