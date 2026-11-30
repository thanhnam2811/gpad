package tooling

import (
	"path/filepath"
	"slices"
	"strings"

	"gpad/internal/settings"
)

// Registry holds registered formatter and linter plugins.
type Registry struct {
	formatters map[string]Formatter
	linters    map[string]Linter
	order      []string
}

// NewRegistry creates an empty plugin registry.
func NewRegistry() *Registry {
	return &Registry{
		formatters: make(map[string]Formatter),
		linters:    make(map[string]Linter),
	}
}

// NewDefaultRegistry returns a registry pre-populated with built-in plugins.
func NewDefaultRegistry() *Registry {
	r := NewRegistry()
	r.RegisterFormatter(&JSONFormatter{})
	r.RegisterFormatter(&GofmtFormatter{})
	r.RegisterFormatter(&OxfmtFormatter{})
	r.RegisterLinter(&OxlintLinter{})
	return r
}

func (r *Registry) RegisterFormatter(f Formatter) {
	id := f.Info().ID
	if _, exists := r.formatters[id]; !exists {
		if _, inL := r.linters[id]; !inL {
			r.order = append(r.order, id)
		}
	}
	r.formatters[id] = f
}

func (r *Registry) RegisterLinter(l Linter) {
	id := l.Info().ID
	if _, exists := r.linters[id]; !exists {
		if _, inF := r.formatters[id]; !inF {
			r.order = append(r.order, id)
		}
	}
	r.linters[id] = l
}

// Plugins returns metadata for all registered plugins in registration order.
func (r *Registry) Plugins() []PluginInfo {
	out := make([]PluginInfo, 0, len(r.order))
	for _, id := range r.order {
		if f, ok := r.formatters[id]; ok {
			out = append(out, f.Info())
		} else if l, ok := r.linters[id]; ok {
			out = append(out, l.Info())
		}
	}
	return out
}

func normalizeExt(pathOrTitle string) string {
	return strings.ToLower(filepath.Ext(pathOrTitle))
}

func isPluginEnabled(id string, cfg settings.ToolingSettings) bool {
	if p, ok := cfg.Plugins[id]; ok {
		return p.Enabled
	}
	return true
}

// ResolveFormatter returns the enabled Formatter for pathOrTitle, or nil if unsupported/disabled.
func (r *Registry) ResolveFormatter(pathOrTitle, docDir string, cfg settings.ToolingSettings) Formatter {
	ext := normalizeExt(pathOrTitle)
	if ext == "" {
		return nil
	}
	lang, ok := cfg.Languages[ext]
	if !ok || lang.Formatter == "" {
		return nil
	}
	if !isPluginEnabled(lang.Formatter, cfg) {
		return nil
	}
	f, ok := r.formatters[lang.Formatter]
	if !ok {
		return nil
	}
	if !slices.Contains(f.Info().Extensions, ext) {
		return nil
	}
	return f
}

// ResolveLinters returns all enabled Linters for pathOrTitle.
func (r *Registry) ResolveLinters(pathOrTitle, docDir string, cfg settings.ToolingSettings) []Linter {
	ext := normalizeExt(pathOrTitle)
	if ext == "" {
		return nil
	}
	lang, ok := cfg.Languages[ext]
	if !ok || len(lang.Linters) == 0 {
		return nil
	}
	var out []Linter
	for _, id := range lang.Linters {
		if !isPluginEnabled(id, cfg) {
			continue
		}
		l, ok := r.linters[id]
		if !ok {
			continue
		}
		if slices.Contains(l.Info().Extensions, ext) {
			out = append(out, l)
		}
	}
	return out
}
