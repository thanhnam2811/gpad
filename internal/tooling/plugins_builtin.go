package tooling

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui/editor"
)

const MaxDiagnostics = 500

// JSONFormatter formats JSON natively using encoding/json.Indent.
type JSONFormatter struct{}

func (f *JSONFormatter) Info() PluginInfo {
	return PluginInfo{
		ID:         "json-native",
		Name:       "JSON Formatter (Native)",
		Extensions: []string{".json"},
		Caps:       CapFormat,
	}
}

func (f *JSONFormatter) Available(_ context.Context, _ string) bool { return true }

func (f *JSONFormatter) Format(_ context.Context, req FormatRequest) (FormatResult, error) {
	indent := "  "
	if req.TabSize == 4 {
		indent = "    "
	}
	var out bytes.Buffer
	out.Grow(len(req.Content) + len(req.Content)/4)
	if err := json.Indent(&out, []byte(req.Content), "", indent); err != nil {
		return FormatResult{}, err
	}
	formatted := out.String()
	return FormatResult{
		Formatted: formatted,
		Changed:   formatted != req.Content,
	}, nil
}

// GofmtFormatter formats Go files via `gofmt`.
type GofmtFormatter struct {
	CustomPath string
}

func (f *GofmtFormatter) Info() PluginInfo {
	return PluginInfo{
		ID:         "gofmt",
		Name:       "gofmt",
		Extensions: []string{".go"},
		Caps:       CapFormat,
	}
}

func (f *GofmtFormatter) Available(_ context.Context, docDir string) bool {
	return defaultResolver.resolveBinary("gofmt", docDir, f.CustomPath) != ""
}

func (f *GofmtFormatter) Format(ctx context.Context, req FormatRequest) (FormatResult, error) {
	docDir := filepath.Dir(req.Path)
	bin := defaultResolver.resolveBinary("gofmt", docDir, f.CustomPath)
	if bin == "" {
		return FormatResult{}, errors.New("gofmt not found in PATH")
	}
	return runStdinFormatter(ctx, bin, nil, docDir, req.Content)
}

// OxfmtFormatter formats JS/TS files via `oxfmt --stdin-filepath <path>`.
type OxfmtFormatter struct {
	CustomPath string
}

func (f *OxfmtFormatter) Info() PluginInfo {
	return PluginInfo{
		ID:         "oxfmt",
		Name:       "Oxc Formatter (oxfmt)",
		Extensions: []string{".js", ".jsx", ".ts", ".tsx", ".mjs", ".cjs"},
		Caps:       CapFormat,
	}
}

func (f *OxfmtFormatter) Available(_ context.Context, docDir string) bool {
	return defaultResolver.resolveBinary("oxfmt", docDir, f.CustomPath) != ""
}

func (f *OxfmtFormatter) Format(ctx context.Context, req FormatRequest) (FormatResult, error) {
	docDir := ""
	if req.Path != "" {
		docDir = filepath.Dir(req.Path)
	}
	bin := defaultResolver.resolveBinary("oxfmt", docDir, f.CustomPath)
	if bin == "" {
		return FormatResult{}, errors.New("oxfmt not found (install via npm i -g oxfmt)")
	}
	filename := req.Path
	if filename == "" {
		filename = "stdin.ts"
	}
	return runStdinFormatter(ctx, bin, []string{"--stdin-filepath", filename}, docDir, req.Content)
}

func runStdinFormatter(ctx context.Context, bin string, args []string, dir, input string) (FormatResult, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	if dir != "" && dir != "." {
		cmd.Dir = dir
	}
	cmd.Stdin = strings.NewReader(input)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return FormatResult{}, fmt.Errorf("%s: %s", filepath.Base(bin), msg)
	}
	formatted := stdout.String()
	return FormatResult{
		Formatted: formatted,
		Changed:   formatted != input,
	}, nil
}

// OxlintLinter lints saved JS/TS files via `oxlint --format json <path>`.
type OxlintLinter struct {
	CustomPath string
}

func (l *OxlintLinter) Info() PluginInfo {
	return PluginInfo{
		ID:         "oxlint",
		Name:       "Oxc Linter (oxlint)",
		Extensions: []string{".js", ".jsx", ".ts", ".tsx", ".mjs", ".cjs"},
		Caps:       CapLint,
	}
}

func (l *OxlintLinter) Available(_ context.Context, docDir string) bool {
	return defaultResolver.resolveBinary("oxlint", docDir, l.CustomPath) != ""
}

func (l *OxlintLinter) Lint(ctx context.Context, req LintRequest) ([]editor.Diagnostic, error) {
	if req.Path == "" {
		return nil, nil
	}
	docDir := filepath.Dir(req.Path)
	bin := defaultResolver.resolveBinary("oxlint", docDir, l.CustomPath)
	if bin == "" {
		return nil, nil
	}
	cmd := exec.CommandContext(ctx, bin, "--format", "json", req.Path)
	if docDir != "" && docDir != "." {
		cmd.Dir = docDir
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	// oxlint exits non-zero when lint diagnostics are found; parse stdout JSON if present.
	if stdout.Len() == 0 {
		if err != nil {
			msg := strings.TrimSpace(stderr.String())
			if msg == "" {
				msg = err.Error()
			}
			return nil, fmt.Errorf("oxlint: %s", msg)
		}
		return nil, nil
	}
	return ParseOxlintJSON(stdout.Bytes(), req.Content, MaxDiagnostics)
}

type oxlintReport struct {
	Diagnostics []struct {
		Message  string `json:"message"`
		Severity string `json:"severity"`
		Code     string `json:"code"`
		Labels   []struct {
			Span struct {
				Offset int `json:"offset"`
				Length int `json:"length"`
				Line   int `json:"line"`
				Column int `json:"column"`
			} `json:"span"`
		} `json:"labels"`
	} `json:"diagnostics"`
}

// ParseOxlintJSON converts `oxlint --format json` output into sorted, bounded editor.Diagnostics.
func ParseOxlintJSON(raw []byte, src string, maxDiags int) ([]editor.Diagnostic, error) {
	var rep oxlintReport
	if err := json.Unmarshal(raw, &rep); err != nil {
		return nil, err
	}
	if len(rep.Diagnostics) == 0 {
		return nil, nil
	}
	limit := len(rep.Diagnostics)
	if maxDiags > 0 && limit > maxDiags {
		limit = maxDiags
	}
	idx := NewLineIndex(src)
	out := make([]editor.Diagnostic, 0, limit)
	for i := 0; i < limit; i++ {
		d := rep.Diagnostics[i]
		sev := editor.SeverityWarning
		switch strings.ToLower(d.Severity) {
		case "error":
			sev = editor.SeverityError
		case "info", "advice":
			sev = editor.SeverityInfo
		case "hint":
			sev = editor.SeverityHint
		}
		start, end := 0, 0
		if len(d.Labels) > 0 {
			sp := d.Labels[0].Span
			if sp.Line > 0 {
				start = idx.Offset(sp.Line, sp.Column)
			} else if sp.Offset > 0 && sp.Offset <= len(src) {
				start = sp.Offset
			}
			length := sp.Length
			if length <= 0 {
				length = 1
			}
			end = min(len(src), start+length)
		}
		msg := d.Message
		if d.Code != "" {
			msg = d.Code + ": " + msg
		}
		out = append(out, editor.Diagnostic{
			Start:    start,
			End:      end,
			Severity: sev,
			Message:  msg,
			Source:   "oxlint",
		})
	}
	slices.SortStableFunc(out, func(a, b editor.Diagnostic) int { return a.Start - b.Start })
	return out, nil
}
