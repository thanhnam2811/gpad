package search

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"unicode/utf8"
)

func writeFolderFixture(t *testing.T, root, rel, text string) string {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestFindInFolderReturnsDeterministicLiteralMatches(t *testing.T) {
	dir := t.TempDir()
	first := writeFolderFixture(t, dir, "a/e.txt", "mây [x] [x]\r\n[x] finally")
	second := writeFolderFixture(t, dir, "z.txt", "ignore [X]\nnext [x]")
	writeFolderFixture(t, dir, "a/.git/hidden", "[x] hidden\n")
	writeFolderFixture(t, dir, "b/.git", "[x] gitdir\n")
	writeFolderFixture(t, dir, "b/binary", "[x] preceding text\n\x00")
	writeFolderFixture(t, dir, "b/invalid", "[x] preceding text\n\xff")
	writeFolderFixture(t, dir, "b/overlong", "[x] preceding text\n"+strings.Repeat("x", maxFolderLineBytes+1))
	writeFolderFixture(t, dir, "b/nohit", "nothing\n")
	outside := writeFolderFixture(t, t.TempDir(), "outside", "[x] outside\n")
	if err := os.Symlink(outside, filepath.Join(dir, "link.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Dir(outside), filepath.Join(dir, "link-dir")); err != nil {
		t.Fatal(err)
	}

	result, err := FindInFolder(context.Background(), dir, "[x]", 20)
	if err != nil {
		t.Fatal(err)
	}
	want := []FolderMatch{
		{Path: first, RelativePath: "a/e.txt", Line: 1, Col: 6, Snippet: "mây [x] [x]"},
		{Path: first, RelativePath: "a/e.txt", Line: 1, Col: 10, Snippet: "mây [x] [x]"},
		{Path: first, RelativePath: "a/e.txt", Line: 2, Col: 1, Snippet: "[x] finally"},
		{Path: second, RelativePath: "z.txt", Line: 2, Col: 6, Snippet: "next [x]"},
	}
	if !slices.Equal(result.Matches, want) {
		t.Fatalf("matches = %+v", result.Matches)
	}
	if result.Truncated || result.FilesSearched != 3 || result.FilesSkipped != 5 || result.SkippedGit != 2 ||
		result.SkippedSymlinks != 2 || result.SkippedNonText != 2 || result.SkippedLongLines != 1 {
		t.Fatalf("unexpected traversal summary: %+v", result)
	}
}

func TestFindInFolderTruncatesOnlyForExtraTextHit(t *testing.T) {
	dir := t.TempDir()
	writeFolderFixture(t, dir, "a", "x x x x\n\x00")
	writeFolderFixture(t, dir, "b", "xxx")
	for _, tc := range []struct {
		limit     int
		want      int
		truncated bool
	}{{2, 2, true}, {3, 3, false}, {1001, 3, false}} {
		got, err := FindInFolder(context.Background(), dir, "x", tc.limit)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Matches) != tc.want || got.Truncated != tc.truncated || got.SkippedNonText != 1 {
			t.Fatalf("limit %d: unexpected result %+v", tc.limit, got)
		}
		for i, hit := range got.Matches {
			if hit.RelativePath != "b" || hit.Col != i+1 {
				t.Fatalf("unexpected match %+v", hit)
			}
		}
	}
}

func TestFindInFolderResolvesDotDotAfterSymlink(t *testing.T) {
	dir := t.TempDir()
	expected := writeFolderFixture(t, dir, "actual/file", "needle")
	writeFolderFixture(t, dir, "fallback", "needle")
	child := filepath.Join(dir, "actual", "child")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(child, link); err != nil {
		t.Fatal(err)
	}

	result, err := FindInFolder(context.Background(), link+"/..", "needle", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Matches) != 1 || result.Matches[0].Path != expected {
		t.Fatalf("search used the wrong directory: %+v", result.Matches)
	}
}

func TestFindInFolderSnippetsAndLineBound(t *testing.T) {
	dir := t.TempDir()
	writeFolderFixture(t, dir, "text", strings.Repeat("ế", 100)+"hit"+strings.Repeat("ắ", 100)+"\r\n"+
		strings.Repeat("a", maxFolderLineBytes-len("hit"))+"hit\r\n")
	got, err := FindInFolder(context.Background(), dir, "hit", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Matches) != 2 || got.SkippedLongLines != 0 {
		t.Fatalf("unexpected result %+v", got)
	}
	for _, hit := range got.Matches {
		if !utf8.ValidString(hit.Snippet) || len(hit.Snippet) > folderSnippetBytes+2*len("…") ||
			!strings.Contains(hit.Snippet, "hit") {
			t.Fatalf("unexpected snippet %q", hit.Snippet)
		}
	}
	if got.Matches[0].Col != 301 || got.Matches[1].Col != maxFolderLineBytes-2 {
		t.Fatalf("unexpected columns %+v", got.Matches)
	}
}

func TestFindInFolderReportsNonRegularChildrenAndCapsWarnings(t *testing.T) {
	dir := t.TempDir()
	for i := range maxFolderWarnings + 2 {
		if err := syscall.Mkfifo(filepath.Join(dir, "pipe"+string(rune('a'+i))), 0600); err != nil {
			t.Fatal(err)
		}
	}
	file := writeFolderFixture(t, dir, "private.txt", "match")
	if err := os.Chmod(file, 0); err != nil {
		t.Fatal(err)
	}
	wantWarnings := maxFolderWarnings + 2
	if f, err := os.Open(file); errors.Is(err, os.ErrPermission) {
		wantWarnings++
	} else if err == nil {
		_ = f.Close()
	}
	got, err := FindInFolder(context.Background(), dir, "match", 20)
	if err != nil {
		t.Fatal(err)
	}
	if got.WarningCount != wantWarnings || len(got.Warnings) != maxFolderWarnings || got.FilesSkipped != wantWarnings {
		t.Fatalf("warning summary %+v", got)
	}
}

func TestFindInFolderInvalidAndCanceled(t *testing.T) {
	dir := t.TempDir()
	path := writeFolderFixture(t, dir, "file", "needle")
	for _, tc := range []struct{ root, query string }{
		{"", "needle"}, {path, "needle"}, {filepath.Join(dir, "missing"), "needle"},
		{dir, ""}, {dir, "line\nline"}, {dir, "\xff"}, {dir, "\x00"},
	} {
		if _, err := FindInFolder(context.Background(), tc.root, tc.query, 10); err == nil {
			t.Errorf("unexpected success for (%q, %q)", tc.root, tc.query)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := FindInFolder(ctx, dir, "needle", 10); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled search returned %v", err)
	}
}
