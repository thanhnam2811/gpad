package tooling

import (
	"context"
	"path/filepath"
	"sync"
	"time"

	"gpad/internal/settings"

	"github.com/egoist/mygo/ui/editor"
)

const defaultToolTimeout = 3 * time.Second

// LintDelivery carries completed diagnostics back to the UI thread.
type LintDelivery struct {
	DocID       string
	Path        string
	Version     uint64
	Diagnostics []editor.Diagnostic
	Errors      int
	Warnings    int
	Err         error
}

// Coordinator runs background lint jobs with single-flight coalescing.
type Coordinator struct {
	reg    *Registry
	mu     sync.Mutex
	cancel context.CancelFunc
	gen    uint64
}

// NewCoordinator creates a lint coordinator backed by reg.
func NewCoordinator(reg *Registry) *Coordinator {
	return &Coordinator{reg: reg}
}

// Cancel aborts any in-flight lint job.
func (c *Coordinator) Cancel() {
	c.mu.Lock()
	if c.cancel != nil {
		c.cancel()
		c.cancel = nil
	}
	c.gen++
	c.mu.Unlock()
}

// StartLint runs enabled linters asynchronously for req and invokes deliver on completion.
func (c *Coordinator) StartLint(req LintRequest, cfg settings.ToolingSettings, deliver func(LintDelivery)) {
	linters := c.reg.ResolveLinters(req.Path, filepath.Dir(req.Path), cfg)
	if len(linters) == 0 {
		deliver(LintDelivery{DocID: "", Path: req.Path, Version: req.Version})
		return
	}

	c.mu.Lock()
	if c.cancel != nil {
		c.cancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), defaultToolTimeout)
	c.cancel = cancel
	c.gen++
	myGen := c.gen
	c.mu.Unlock()

	go func() {
		defer cancel()
		var all []editor.Diagnostic
		var firstErr error
		for _, l := range linters {
			if ctx.Err() != nil {
				return
			}
			ds, err := l.Lint(ctx, req)
			if err != nil && firstErr == nil {
				firstErr = err
				continue
			}
			all = append(all, ds...)
		}
		if ctx.Err() != nil {
			return
		}
		c.mu.Lock()
		stale := myGen != c.gen
		c.mu.Unlock()
		if stale {
			return
		}
		errs, warns := CountSeverities(all)
		deliver(LintDelivery{
			Path:        req.Path,
			Version:     req.Version,
			Diagnostics: all,
			Errors:      errs,
			Warnings:    warns,
			Err:         firstErr,
		})
	}()
}

// CountSeverities counts error and warning diagnostics in a single pass.
func CountSeverities(ds []editor.Diagnostic) (errorsCount, warningsCount int) {
	for _, d := range ds {
		switch d.Severity {
		case editor.SeverityError:
			errorsCount++
		case editor.SeverityWarning:
			warningsCount++
		}
	}
	return errorsCount, warningsCount
}
