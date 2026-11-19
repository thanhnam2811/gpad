package settings

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"

	"gpad/internal/fileio"
)

const MaxRecentFiles = 15

// Settings defines persistent user preferences for Gopad++.
type Settings struct {
	DefaultLineEnding  string            `json:"default_line_ending"`
	WordWrap           bool              `json:"word_wrap"`
	WrapColumn         int               `json:"wrap_column"`
	TabSize            int               `json:"tab_size"`
	IndentStyle        string            `json:"indent_style"`
	LineNumbers        string            `json:"line_numbers"`
	ShowWhitespace     string            `json:"show_whitespace"`
	AutoCloseBrackets  bool              `json:"auto_close_brackets"`
	TrimTrailingOnSave bool              `json:"trim_trailing_on_save"`
	EnsureFinalNewline bool              `json:"ensure_final_newline"`
	FontSize           float32           `json:"font_size"`
	Theme              string            `json:"theme"`
	CloseBehavior      string            `json:"close_behavior"`
	Keybindings        map[string]string `json:"keybindings,omitempty"`
	RecentFiles        []string          `json:"recent_files,omitempty"`
}

// Defaults returns a fresh Settings struct populated with default values.
func Defaults() Settings {
	return Settings{
		DefaultLineEnding: "lf",
		WordWrap:          false,
		WrapColumn:        0,
		TabSize:           4,
		IndentStyle:       "auto",
		LineNumbers:       "on",
		ShowWhitespace:    "selection",
		AutoCloseBrackets: true,
		FontSize:          13,
		Theme:             "system",
		CloseBehavior:     "hot_exit",
	}
}

// Sanitize clamps and normalizes fields to valid supported values.
func (s *Settings) Sanitize() {
	if s.DefaultLineEnding != "crlf" {
		s.DefaultLineEnding = "lf"
	}
	switch s.WrapColumn {
	case 0, 80, 100, 120:
	default:
		if s.WrapColumn < 0 {
			s.WrapColumn = 0
		} else if s.WrapColumn > 200 {
			s.WrapColumn = 120
		}
	}
	switch s.TabSize {
	case 2, 4, 8:
	default:
		s.TabSize = 4
	}
	switch s.IndentStyle {
	case "auto", "spaces", "tabs":
	default:
		s.IndentStyle = "auto"
	}
	switch s.LineNumbers {
	case "on", "relative", "off":
	default:
		s.LineNumbers = "on"
	}
	switch s.ShowWhitespace {
	case "selection", "none", "trailing", "all":
	default:
		s.ShowWhitespace = "selection"
	}
	if s.FontSize < 8 || s.FontSize > 36 {
		if s.FontSize <= 0 {
			s.FontSize = 13
		} else if s.FontSize < 8 {
			s.FontSize = 8
		} else {
			s.FontSize = 36
		}
	}
	switch s.Theme {
	case "system", "dark", "light":
	default:
		s.Theme = "system"
	}
	if s.CloseBehavior != "confirm_on_exit" {
		s.CloseBehavior = "hot_exit"
	}
	if len(s.RecentFiles) > MaxRecentFiles {
		s.RecentFiles = append([]string(nil), s.RecentFiles[:MaxRecentFiles]...)
	}
}

func (s Settings) clone() Settings {
	out := s
	if s.Keybindings != nil {
		out.Keybindings = make(map[string]string, len(s.Keybindings))
		for k, v := range s.Keybindings {
			out.Keybindings[k] = v
		}
	}
	if s.RecentFiles != nil {
		out.RecentFiles = append([]string(nil), s.RecentFiles...)
	}
	return out
}

// Manager persists Settings atomically to JSON on disk and tracks version stamps.
type Manager struct {
	mu      sync.RWMutex
	path    string
	current Settings
	version atomic.Uint64
}

// NewManager loads settings from path, falling back to Defaults if missing.
func NewManager(path string) (*Manager, error) {
	m := &Manager{
		path:    path,
		current: Defaults(),
	}
	m.version.Store(1)

	if path == "" {
		return m, nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return m, nil
		}
		return m, err
	}

	loaded := Defaults()
	if err := json.Unmarshal(data, &loaded); err != nil {
		return m, err
	}
	loaded.Sanitize()
	m.current = loaded
	return m, nil
}

// Path returns the JSON configuration file path.
func (m *Manager) Path() string {
	if m == nil {
		return ""
	}
	return m.path
}

// Version returns a monotonically increasing stamp incremented on every Update/Reset.
func (m *Manager) Version() uint64 {
	if m == nil {
		return 1
	}
	return m.version.Load()
}

// Get returns a copy of the current sanitized settings.
func (m *Manager) Get() Settings {
	if m == nil {
		return Defaults()
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.current.clone()
}

// Update saves sanitized settings before publishing the new version.
func (m *Manager) Update(fn func(*Settings)) error {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	next := m.current.clone()
	if fn != nil {
		fn(&next)
	}
	next.Sanitize()
	if err := saveJSON(m.path, next); err != nil {
		return err
	}
	m.current = next
	m.version.Add(1)
	return nil
}

// Reset restores default settings (preserving RecentFiles unless cleared separately).
func (m *Manager) Reset() error {
	return m.Update(func(s *Settings) {
		recent := append([]string(nil), s.RecentFiles...)
		*s = Defaults()
		s.RecentFiles = recent
	})
}

// AddRecent records path at the front of RecentFiles (deduplicated, capped at MaxRecentFiles).
func (m *Manager) AddRecent(filePath string) error {
	if m == nil || filePath == "" {
		return nil
	}
	abs, err := filepath.Abs(filePath)
	if err == nil {
		filePath = abs
	}
	return m.Update(func(s *Settings) {
		out := make([]string, 0, min(len(s.RecentFiles)+1, MaxRecentFiles))
		out = append(out, filePath)
		for _, existing := range s.RecentFiles {
			if existing == "" || existing == filePath {
				continue
			}
			out = append(out, existing)
			if len(out) >= MaxRecentFiles {
				break
			}
		}
		s.RecentFiles = out
	})
}

// ClearRecent removes all entries from RecentFiles.
func (m *Manager) ClearRecent() error {
	return m.Update(func(s *Settings) {
		s.RecentFiles = nil
	})
}

func saveJSON(path string, s Settings) error {
	if path == "" {
		return nil
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return fileio.SaveFile(path, data)
}
