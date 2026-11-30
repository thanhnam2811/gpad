package tooling

import (
	"context"

	"github.com/egoist/mygo/ui/editor"
)

// Capability identifies what a tooling plugin can do.
type Capability uint8

const (
	CapFormat Capability = 1 << iota
	CapLint
)

// PluginInfo describes a registered formatter or linter plugin.
type PluginInfo struct {
	ID         string
	Name       string
	Extensions []string
	Caps       Capability
}

// FormatRequest carries an immutable snapshot of the document to format.
type FormatRequest struct {
	Path    string
	Content string
	TabSize int
}

// FormatResult holds formatted text and whether any change occurred.
type FormatResult struct {
	Formatted string
	Changed   bool
}

// LintRequest carries the document path and immutable LF snapshot for linting.
type LintRequest struct {
	Path    string
	Content string
	Version uint64
}

// Formatter formats source text in memory (stdin -> stdout or native Go).
type Formatter interface {
	Info() PluginInfo
	Available(ctx context.Context, docDir string) bool
	Format(ctx context.Context, req FormatRequest) (FormatResult, error)
}

// Linter produces editor diagnostics for a document.
type Linter interface {
	Info() PluginInfo
	Available(ctx context.Context, docDir string) bool
	Lint(ctx context.Context, req LintRequest) ([]editor.Diagnostic, error)
}
