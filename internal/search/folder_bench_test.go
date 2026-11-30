package search

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func scanFolderScanner(file io.Reader, scratch []byte, matches *folderFileMatches) error {
	scanner := bufio.NewScanner(file)
	scanner.Buffer(scratch, len(scratch))
	scanner.Split(func(data []byte, atEOF bool) (int, []byte, error) {
		if i := bytes.IndexByte(data, '\n'); i >= 0 {
			return i + 1, bytes.TrimSuffix(data[:i], []byte{'\r'}), nil
		}
		if atEOF && len(data) > 0 {
			return len(data), data, nil
		}
		return 0, nil, nil
	})
	for scanner.Scan() {
		if err := matches.ctx.Err(); err != nil {
			return err
		}
		if err := matches.acceptLine(scanner.Bytes()); err != nil {
			return err
		}
	}
	if scanner.Err() == bufio.ErrTooLong {
		return errFolderLongLine
	}
	return scanner.Err()
}

func BenchmarkFindInFolder(b *testing.B) {
	rootPath := b.TempDir()
	var paths []string
	for dir := range 4 {
		relativeDir := fmt.Sprintf("group-%d", dir)
		if err := os.Mkdir(filepath.Join(rootPath, relativeDir), 0700); err != nil {
			b.Fatal(err)
		}
		for file := range 12 {
			path := filepath.Join(relativeDir, fmt.Sprintf("sample-%02d.txt", file))
			body := strings.Repeat("sample text with accented từ and indexing work\r\n", 85) +
				"find needle and needle on a line\n" + strings.Repeat("ế", 90) + "needle\n"
			if err := os.WriteFile(filepath.Join(rootPath, path), []byte(body), 0600); err != nil {
				b.Fatal(err)
			}
			paths = append(paths, path)
		}
	}
	const query = "needle"
	const limit = 256
	ctx := context.Background()
	want, err := FindInFolder(ctx, rootPath, query, limit)
	if err != nil || len(want.Matches) != 3*len(paths) {
		b.Fatalf("unexpected fixtures: %d matches, err=%v", len(want.Matches), err)
	}

	b.Run("EndToEnd", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			result, err := FindInFolder(ctx, rootPath, query, limit)
			if err != nil || len(result.Matches) != len(want.Matches) {
				b.Fatalf("got %d matches, err=%v", len(result.Matches), err)
			}
		}
	})
	for _, strategy := range []string{"ReadSlice", "Scanner"} {
		b.Run("Streaming/"+strategy, func(b *testing.B) {
			folder, err := os.OpenRoot(rootPath)
			if err != nil {
				b.Fatal(err)
			}
			defer folder.Close()
			queryBytes := []byte(query)
			run := func() []FolderMatch {
				hits := make([]FolderMatch, 0, limit)
				var scan func(*os.File, *folderFileMatches) error
				if strategy == "ReadSlice" {
					reader := bufio.NewReaderSize(nil, maxFolderLineBytes+2)
					scan = func(file *os.File, matches *folderFileMatches) error {
						reader.Reset(file)
						return scanFolderLines(reader, matches)
					}
				} else {
					scratch := make([]byte, maxFolderLineBytes+2)
					scan = func(file *os.File, matches *folderFileMatches) error {
						return scanFolderScanner(file, scratch, matches)
					}
				}
				for _, path := range paths {
					file, err := folder.Open(path)
					if err != nil {
						b.Fatal(err)
					}
					matches := folderFileMatches{
						ctx: ctx, query: queryBytes, matches: &hits, limit: limit,
						path: filepath.Join(rootPath, path), relativePath: path,
					}
					err = scan(file, &matches)
					_ = file.Close()
					if err != nil {
						b.Fatal(err)
					}
				}
				return hits
			}
			if got := run(); !slices.Equal(got, want.Matches) {
				b.Fatalf("streaming search does not match folder walk: %d/%d hits", len(got), len(want.Matches))
			}
			b.ReportAllocs()
			for b.Loop() {
				_ = run()
			}
		})
	}
}
