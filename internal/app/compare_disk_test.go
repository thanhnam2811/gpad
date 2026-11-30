package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"

	"gpad/internal/buffer"
)

func TestDiskComparisonUsesCapturedEditorAndCurrentDisk(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.txt")
	if err := os.WriteFile(path, []byte("original\n"), 0600); err != nil {
		t.Fatal(err)
	}
	a := &App{}
	if err := a.OpenFile(path); err != nil {
		t.Fatal(err)
	}
	doc := a.ActiveDocument()
	doc.Buffer.Edit(editor.Edit{Start: 0, End: len("original"), Text: "captured"})
	doc.SetCRLF(true)
	request, err := a.CaptureDiskComparison(doc)
	if err != nil {
		t.Fatal(err)
	}
	if request.DocID != doc.ID || request.Path != path || request.BufferVersion != doc.Buffer.Version() {
		t.Fatalf("incorrect capture metadata: %+v", request)
	}

	doc.Buffer.Edit(editor.Edit{Start: 0, End: len("captured"), Text: "later"})
	doc.SetCRLF(false)
	if err := os.WriteFile(path, []byte("captured\n"), 0600); err != nil {
		t.Fatal(err)
	}
	comp, err := request.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !comp.EqualText || comp.DiskEOL != "LF" || comp.EditorEOL != "CRLF" {
		t.Fatalf("expected only a line-ending difference, got %+v", comp)
	}
	if comp.Disk.String() != "captured\n" || comp.Editor.String() != "captured\n" {
		t.Fatalf("wrong texts: disk=%q editor=%q", comp.Disk.String(), comp.Editor.String())
	}
	if doc.Content() != "later\n" || !doc.IsDirty() {
		t.Fatalf("live document changed: %q, dirty=%v", doc.Content(), doc.IsDirty())
	}
	comp.Editor.Edit(editor.Edit{Start: 0, Text: "detached "})
	if doc.Content() != "later\n" {
		t.Fatal("comparison buffer aliases the live editor")
	}
}

func TestDiskComparisonValidatesTextAndLineEndings(t *testing.T) {
	for _, tc := range []struct {
		name string
		text string
		eol  string
		err  string
	}{
		{"LF", "one\n", "LF", ""},
		{"CRLF", "one\r\n", "CRLF", ""},
		{"mixed", "one\r\ntwo\n", "Mixed", ""},
		{"no newline", "one", "None", ""},
		{"empty", "", "None", ""},
		{"binary", "one\x00", "", "UTF-8"},
		{"invalid UTF-8", "one\xff", "", "UTF-8"},
		{"many lines", strings.Repeat("\n", maxComparisonLines), "", "10,000-line"},
		{"long line", strings.Repeat("x", maxComparisonLineBytes+1), "", "8 KiB"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			eol, err := inspectComparisonText(tc.text)
			if tc.err != "" {
				if err == nil || !strings.Contains(err.Error(), tc.err) {
					t.Fatalf("error = %v, want %q", err, tc.err)
				}
			} else if err != nil || eol != tc.eol {
				t.Fatalf("line ending = %q, error = %v", eol, err)
			}
		})
	}
}

func TestDiskComparisonRejectsUnsupportedSource(t *testing.T) {
	a := &App{}
	if _, err := a.CaptureDiskComparison(a.NewTab("untitled", "draft")); err == nil {
		t.Fatal("untitled comparison succeeded")
	}
	loading := &buffer.Document{Path: "loading.txt", Loading: true}
	if _, err := a.CaptureDiskComparison(loading); err == nil {
		t.Fatal("loading comparison succeeded")
	}
	large := buffer.NewDocument("id", "large.txt", strings.Repeat("x", maxComparisonBytes+1), "large.txt")
	if _, err := a.CaptureDiskComparison(large); err == nil {
		t.Fatal("oversize comparison succeeded")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (DiskComparisonRequest{}).Load(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled load returned %v", err)
	}
}
