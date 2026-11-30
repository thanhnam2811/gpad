package app

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/editor"

	"gpad/internal/buffer"
	"gpad/internal/fileio"
)

const (
	maxComparisonBytes     = 1 << 20
	maxComparisonLines     = 10_000
	maxComparisonLineBytes = 8 << 10
)

// DiskComparisonRequest captures the editor text at the time Compare was invoked.
type DiskComparisonRequest struct {
	DocID         string
	Title         string
	Path          string
	BufferVersion uint64
	snapshot      editor.Snapshot
	crlf          bool
}

// DiskComparison contains independent buffers for a read-only diff view.
type DiskComparison struct {
	Disk, Editor       *editor.Buffer
	DiskEOL, EditorEOL string
	EqualText          bool
}

// CaptureDiskComparison captures a ready file-backed tab on the UI thread.
func (a *App) CaptureDiskComparison(doc *buffer.Document) (DiskComparisonRequest, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if doc == nil || doc.Path == "" {
		return DiskComparisonRequest{}, fmt.Errorf("compare requires an open file")
	}
	if doc.IsLoading() || doc.LoadingError() != nil || doc.Buffer == nil {
		return DiskComparisonRequest{}, fmt.Errorf("document is not ready to compare")
	}
	snapshot := doc.Buffer.Snapshot()
	if snapshot.Len() > maxComparisonBytes || snapshot.LineCount() > maxComparisonLines {
		return DiskComparisonRequest{}, fmt.Errorf("editor copy exceeds the 1 MiB or 10,000-line comparison limit")
	}
	crlf, _ := doc.SessionCRLF()
	return DiskComparisonRequest{
		DocID: doc.ID, Title: doc.Title, Path: doc.Path,
		BufferVersion: snapshot.Version(), snapshot: snapshot, crlf: crlf,
	}, nil
}

// Load reads and prepares the comparison on a background worker.
func (r DiskComparisonRequest) Load(ctx context.Context) (DiskComparison, error) {
	if err := ctx.Err(); err != nil {
		return DiskComparison{}, err
	}
	diskData, err := fileio.ReadRegularFileBounded(r.Path, maxComparisonBytes)
	if err != nil {
		return DiskComparison{}, fmt.Errorf("read disk copy: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return DiskComparison{}, err
	}

	comp, err := prepareDiskComparison(string(diskData), r.snapshot.String(), r.crlf)
	if err != nil {
		return DiskComparison{}, err
	}
	if err := ctx.Err(); err != nil {
		return DiskComparison{}, err
	}
	return comp, nil
}

func prepareDiskComparison(diskText, editorText string, editorCRLF bool) (DiskComparison, error) {
	diskEOL, err := inspectComparisonText(diskText)
	if err != nil {
		return DiskComparison{}, fmt.Errorf("disk copy: %w", err)
	}
	editorEOL, err := inspectComparisonText(editorText)
	if err != nil {
		return DiskComparison{}, fmt.Errorf("editor copy: %w", err)
	}
	if editorEOL != "None" {
		editorEOL = "LF"
		if editorCRLF {
			editorEOL = "CRLF"
		}
	}
	disk := editor.NewBuffer(diskText)
	if diskEOL == "CRLF" || diskEOL == "Mixed" {
		diskText = strings.ReplaceAll(diskText, "\r\n", "\n")
	}
	// The snapshot already uses LF. Preserve a literal CR before one of
	// those newlines when NewBuffer normalizes its input.
	captured := editor.NewBuffer(strings.ReplaceAll(editorText, "\r\n", "\r\r\n"))
	return DiskComparison{
		Disk: disk, Editor: captured,
		DiskEOL: diskEOL, EditorEOL: editorEOL, EqualText: diskText == editorText,
	}, nil
}

func inspectComparisonText(text string) (string, error) {
	if !utf8.ValidString(text) || strings.IndexByte(text, 0) >= 0 {
		return "", fmt.Errorf("expected UTF-8 text")
	}
	var crlf, lf bool
	lines := 1
	for {
		line, rest, found := strings.Cut(text, "\n")
		isCRLF := found && strings.HasSuffix(line, "\r")
		lineBytes := len(line)
		if isCRLF {
			lineBytes--
		}
		if lineBytes > maxComparisonLineBytes {
			return "", fmt.Errorf("line exceeds the 8 KiB comparison limit")
		}
		if !found {
			break
		}
		lines++
		if lines > maxComparisonLines {
			return "", fmt.Errorf("exceeds the 10,000-line comparison limit")
		}
		crlf = crlf || isCRLF
		lf = lf || !isCRLF
		text = rest
	}
	switch {
	case crlf && lf:
		return "Mixed", nil
	case crlf:
		return "CRLF", nil
	case lf:
		return "LF", nil
	default:
		return "None", nil
	}
}
