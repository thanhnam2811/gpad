package tooling

import (
	"context"
	"testing"

	"gpad/internal/settings"

	"github.com/egoist/mygo/ui/editor"
)

func TestComputeMinimalEditUTF8(t *testing.T) {
	if _, changed := ComputeMinimalEdit("abc", "abc"); changed {
		t.Fatal("expected changed=false for identical strings")
	}
	span, changed := ComputeMinimalEdit("hello world!", "hello gpad!")
	if !changed || span.Start != 6 || span.End != 10 || span.Text != "gpa" {
		t.Fatalf("unexpected span: %+v changed=%v", span, changed)
	}
	// Multi-byte UTF-8: "a😀b" -> "a😎b" must not split 4-byte emoji runes.
	span, changed = ComputeMinimalEdit("a😀b", "a😎b")
	if !changed || span.Start != 1 || span.End != 5 || span.Text != "😎" {
		t.Fatalf("unexpected UTF-8 span: %+v changed=%v", span, changed)
	}
}

func TestRegistryResolveByFileTypeAndSettings(t *testing.T) {
	reg := NewDefaultRegistry()
	cfg := settings.Defaults().Tooling

	// .txt has neither formatter nor linter
	if f := reg.ResolveFormatter("notes.txt", "", cfg); f != nil {
		t.Fatalf("expected nil formatter for .txt, got %s", f.Info().ID)
	}
	if ls := reg.ResolveLinters("notes.txt", "", cfg); len(ls) != 0 {
		t.Fatalf("expected 0 linters for .txt, got %d", len(ls))
	}

	// .json resolves json-native when enabled
	f := reg.ResolveFormatter("config.json", "", cfg)
	if f == nil || f.Info().ID != "json-native" {
		t.Fatalf("expected json-native formatter for .json, got %v", f)
	}

	// Explicit plugin disable turns off json-native
	disabledCfg := cfg.Clone()
	p := disabledCfg.Plugins["json-native"]
	p.Enabled = false
	disabledCfg.Plugins["json-native"] = p
	if f := reg.ResolveFormatter("config.json", "", disabledCfg); f != nil {
		t.Fatalf("expected nil formatter when json-native disabled, got %s", f.Info().ID)
	}

	// Explicit language disable (empty formatter) turns off .json formatting
	langDisabled := cfg.Clone()
	l := langDisabled.Languages[".json"]
	l.Formatter = ""
	langDisabled.Languages[".json"] = l
	if f := reg.ResolveFormatter("config.json", "", langDisabled); f != nil {
		t.Fatalf("expected nil formatter when .json formatter cleared, got %s", f.Info().ID)
	}
}

func TestJSONNativeFormat(t *testing.T) {
	p := &JSONFormatter{}
	res, err := p.Format(context.Background(), FormatRequest{
		Path:    "a.json",
		Content: `{"z":1,"a":[2,3],"n":1.00}`,
		TabSize: 2,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "{\n  \"z\": 1,\n  \"a\": [\n    2,\n    3\n  ],\n  \"n\": 1.00\n}"
	if !res.Changed || res.Formatted != want {
		t.Fatalf("got %q, want %q", res.Formatted, want)
	}
	if _, err := p.Format(context.Background(), FormatRequest{Path: "bad.json", Content: `{"z":}`}); err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestParseOxlintJSON(t *testing.T) {
	src := "const x = 1;\nlet y = 2;\n"
	raw := []byte(`{
		"diagnostics": [
			{
				"message": "Variable 'x' is never used",
				"severity": "warning",
				"code": "eslint(no-unused-vars)",
				"labels": [{"span": {"offset": 6, "length": 1, "line": 1, "column": 7}}]
			},
			{
				"message": "Syntax error",
				"severity": "error",
				"labels": [{"span": {"line": 2, "column": 5, "length": 1}}]
			}
		]
	}`)
	diags, err := ParseOxlintJSON(raw, src, 500)
	if err != nil {
		t.Fatalf("ParseOxlintJSON: %v", err)
	}
	if len(diags) != 2 {
		t.Fatalf("expected 2 diagnostics, got %d", len(diags))
	}
	if diags[0].Severity != editor.SeverityWarning || diags[0].Start != 6 || diags[0].End != 7 {
		t.Fatalf("unexpected diag[0]: %+v", diags[0])
	}
	if diags[1].Severity != editor.SeverityError || diags[1].Start != 17 || diags[1].End != 18 {
		t.Fatalf("unexpected diag[1]: %+v", diags[1])
	}
}
