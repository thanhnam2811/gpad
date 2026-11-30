package search

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf8"
)

const (
	maxFolderMatches   = 1000
	maxFolderLineBytes = 256 << 10
	maxFolderWarnings  = 8
	folderSnippetBytes = 160
)

var (
	errFolderNonText  = errors.New("expected UTF-8 text")
	errFolderLongLine = errors.New("line exceeds the 256 KiB search limit")
	errFolderLimited  = errors.New("folder search result limit reached")
)

// FolderMatch locates one non-overlapping literal occurrence in a file.
// Line and Col are 1-based; Col counts bytes in UTF-8.
type FolderMatch struct {
	Path, RelativePath string
	Line, Col          int
	Snippet            string
}

// FolderWarning describes a path that could not be searched.
type FolderWarning struct {
	Path, Message string
}

// FolderResult is the result of a deterministic walk. Warnings contains only
// the first few diagnostics and WarningCount includes any omitted warnings.
type FolderResult struct {
	Matches          []FolderMatch
	FilesSearched    int
	FilesSkipped     int
	SkippedSymlinks  int
	SkippedGit       int
	SkippedNonText   int
	SkippedLongLines int
	WarningCount     int
	Warnings         []FolderWarning
	Truncated        bool
}

// FindInFolder searches case-sensitive UTF-8 text, one line at a time.
// Positive limits above 1000 and nonpositive limits use the 1000-hit cap.
func FindInFolder(ctx context.Context, root, query string, limit int) (FolderResult, error) {
	if err := ctx.Err(); err != nil {
		return FolderResult{}, err
	}
	if query == "" || len(query) > maxFolderLineBytes || !utf8.ValidString(query) ||
		strings.ContainsAny(query, "\r\n\x00") {
		return FolderResult{}, fmt.Errorf("enter a nonempty UTF-8 query on one line")
	}
	if root == "" {
		return FolderResult{}, fmt.Errorf("select a folder to search")
	}
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return FolderResult{}, fmt.Errorf("resolve search folder: %w", err)
	}
	absRoot, err := filepath.Abs(resolvedRoot)
	if err != nil {
		return FolderResult{}, err
	}
	folder, err := os.OpenRoot(absRoot)
	if err != nil {
		return FolderResult{}, fmt.Errorf("open search folder: %w", err)
	}
	defer folder.Close()
	if limit <= 0 || limit > maxFolderMatches {
		limit = maxFolderMatches
	}

	result := FolderResult{Matches: make([]FolderMatch, 0, limit)}
	queryBytes := []byte(query)
	reader := bufio.NewReaderSize(nil, maxFolderLineBytes+2) // allow CRLF at the limit
	err = fs.WalkDir(folder.FS(), ".", func(rel string, entry fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			if rel == "." {
				return walkErr
			}
			result.warn(rel, walkErr)
			return nil
		}
		if rel != "." && entry.Name() == ".git" {
			result.SkippedGit++
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			result.FilesSkipped++
			result.SkippedSymlinks++
			return nil
		}
		if !entry.Type().IsRegular() {
			result.FilesSkipped++
			result.warn(rel, fmt.Errorf("not a regular file"))
			return nil
		}

		before := len(result.Matches)
		matches := folderFileMatches{
			ctx: ctx, query: queryBytes, matches: &result.Matches, limit: limit,
			path: filepath.Join(absRoot, rel), relativePath: rel,
		}
		err := searchFolderFile(folder, reader, &matches)
		if err != nil {
			clear(result.Matches[before:])
			result.Matches = result.Matches[:before]
			if canceled := ctx.Err(); canceled != nil {
				return canceled
			}
			result.FilesSkipped++
			switch {
			case errors.Is(err, errFolderNonText):
				result.SkippedNonText++
			case errors.Is(err, errFolderLongLine):
				result.SkippedLongLines++
			default:
				result.warn(rel, err)
			}
			return nil
		}
		result.FilesSearched++
		if matches.truncated {
			result.Truncated = true
			return errFolderLimited
		}
		return nil
	})
	if err := ctx.Err(); err != nil {
		return FolderResult{}, err
	}
	if err != nil && !errors.Is(err, errFolderLimited) {
		return FolderResult{}, err
	}
	return result, nil
}

func (r *FolderResult) warn(path string, err error) {
	r.WarningCount++
	if len(r.Warnings) < maxFolderWarnings {
		r.Warnings = append(r.Warnings, FolderWarning{Path: path, Message: err.Error()})
	}
}

func searchFolderFile(folder *os.Root, reader *bufio.Reader, matches *folderFileMatches) error {
	// Pin the root and refuse replacement symlinks or pipes as well as
	// those already filtered out by the traversal.
	file, err := folder.OpenFile(matches.relativePath, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("not a regular file")
	}
	reader.Reset(file)
	return scanFolderLines(reader, matches)
}

func scanFolderLines(reader *bufio.Reader, matches *folderFileMatches) error {
	for {
		if err := matches.ctx.Err(); err != nil {
			return err
		}
		line, err := reader.ReadSlice('\n')
		switch err {
		case nil:
			// Only trim CR when it belongs to the CRLF terminator.
			line = line[:len(line)-1]
			line = bytes.TrimSuffix(line, []byte{'\r'})
		case io.EOF:
			if len(line) == 0 {
				return nil
			}
		case bufio.ErrBufferFull:
			return errFolderLongLine
		default:
			return err
		}
		if err := matches.acceptLine(line); err != nil {
			return err
		}
		if err == io.EOF {
			return nil
		}
	}
}

type folderFileMatches struct {
	ctx                context.Context
	query              []byte
	matches            *[]FolderMatch
	limit              int
	path, relativePath string
	line               int
	truncated          bool
}

func (m *folderFileMatches) acceptLine(line []byte) error {
	if len(line) > maxFolderLineBytes {
		return errFolderLongLine
	}
	if bytes.IndexByte(line, 0) >= 0 || !utf8.Valid(line) {
		return errFolderNonText
	}
	m.line++
	if m.truncated {
		return nil
	}
	for start := 0; start < len(line); {
		found := bytes.Index(line[start:], m.query)
		if found < 0 {
			break
		}
		col := start + found
		if len(*m.matches) == m.limit {
			m.truncated = true
			break
		}
		*m.matches = append(*m.matches, FolderMatch{
			Path: m.path, RelativePath: m.relativePath,
			Line: m.line, Col: col + 1, Snippet: folderSnippet(line, col),
		})
		start = col + len(m.query)
	}
	return nil
}

func folderSnippet(line []byte, col int) string {
	if len(line) <= folderSnippetBytes {
		return string(line)
	}
	start := max(0, min(col-folderSnippetBytes/3, len(line)-folderSnippetBytes))
	end := start + folderSnippetBytes
	for !utf8.RuneStart(line[start]) {
		start++
	}
	for end < len(line) && !utf8.RuneStart(line[end]) {
		end--
	}
	var prefix, suffix string
	if start > 0 {
		prefix = "…"
	}
	if end < len(line) {
		suffix = "…"
	}
	return prefix + string(line[start:end]) + suffix
}
