package buffer

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"gpad/internal/fileio"
)

func TestCRLFSetWriteSerializedAndTransforms(t *testing.T) {
	doc := NewDocument("d1", "eol.txt", "line1  \t\nline2 ", "")
	if doc.CRLF {
		t.Fatalf("expected LF initially")
	}

	if !doc.SetCRLF(true) {
		t.Fatalf("expected SetCRLF(true) to report change")
	}
	if !doc.IsDirty() || !doc.CheckModified() {
		t.Fatalf("expected SetCRLF to mark document dirty and trigger autosave CheckModified")
	}

	var out bytes.Buffer
	if _, err := doc.WriteSerialized(&out); err != nil {
		t.Fatal(err)
	}
	if string(out.Bytes()) != "line1  \t\r\nline2 " {
		t.Fatalf("expected CRLF output, got %q", out.String())
	}

	doc.ApplySaveTransforms(true, true)
	out.Reset()
	if _, err := doc.WriteSerialized(&out); err != nil {
		t.Fatal(err)
	}
	if string(out.Bytes()) != "line1\r\nline2\r\n" {
		t.Fatalf("expected trimmed CRLF with final newline, got %q", out.String())
	}

	// Undo must revert save transforms in one step.
	if !doc.Buffer.Undo() {
		t.Fatalf("expected undo available")
	}
	if doc.Content() != "line1  \t\nline2 " {
		t.Fatalf("unexpected content after undo: %q", doc.Content())
	}

	// Verify SaveStream integration round-trip.
	target := filepath.Join(t.TempDir(), "stream.txt")
	doc.ApplySaveTransforms(true, true)
	if err := fileio.SaveStream(target, func(w io.Writer) error {
		_, err := doc.WriteSerialized(w)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != "line1\r\nline2\r\n" {
		t.Fatalf("SaveStream round-trip mismatch: %q %v", string(got), err)
	}
}
