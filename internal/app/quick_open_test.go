package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestQuickOpenIndexPrefersExistingTabsAndKeepsRecentOrder(t *testing.T) {
	dir := t.TempDir()
	open := filepath.Join(dir, "open.txt")
	if err := os.WriteFile(open, []byte("open"), 0600); err != nil {
		t.Fatal(err)
	}
	recent := filepath.Join(dir, "recent.txt")
	if err := os.WriteFile(recent, []byte("recent"), 0600); err != nil {
		t.Fatal(err)
	}
	a := NewAppWithSessionDir(t.TempDir())
	t.Cleanup(a.Stop)
	if err := a.OpenFile(open); err != nil {
		t.Fatal(err)
	}
	openDoc := a.ActiveDocument()
	draft := a.NewTab("Scratch 1", "unsaved")
	if err := a.SettingsMgr.AddRecent(recent); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "deleted.txt")
	if err := a.SettingsMgr.AddRecent(missing); err != nil {
		t.Fatal(err)
	}
	index := a.NewQuickOpenIndex()
	got, line := index.Search("", 20)
	want := []QuickOpenResult{
		{DocID: openDoc.ID, Title: "open.txt", Path: open},
		{DocID: draft.ID, Title: "Scratch 1"},
		{Title: "deleted.txt", Path: missing},
		{Title: "recent.txt", Path: recent},
	}
	if !slices.Equal(got, want) || line != 0 {
		t.Fatalf("results = %v, line = %d", got, line)
	}

	doc, err := a.OpenQuickOpen(got[0])
	if err != nil || doc != openDoc || a.ActiveDocument() != openDoc {
		t.Fatalf("open tab selected wrong document: %v", err)
	}
	doc, err = a.OpenQuickOpen(got[1])
	if err != nil || doc != draft || a.ActiveDocument() != draft {
		t.Fatalf("untitled tab selected wrong document: %v", err)
	}
	if _, err := a.OpenQuickOpen(got[2]); err == nil {
		t.Fatal("opening missing recent file succeeded")
	}
	doc, err = a.OpenQuickOpen(got[3])
	if err != nil || doc == nil || doc.Content() != "recent" || a.ActiveDocument() != doc {
		t.Fatalf("opening recent file failed: %v", err)
	}
}

func TestQuickOpenSearchRankingAndLineSuffix(t *testing.T) {
	index := &QuickOpenIndex{}
	for _, result := range []QuickOpenResult{
		{Title: "zmain.go", Path: "/src/zmain.go"},
		{Title: "MakeItNow.go", Path: "/src/MakeItNow.go"},
		{Title: "Main.go", Path: "/src/Main.go"},
		{Title: "unrelated.go", Path: "/work/main/setup/unrelated.go"},
		{Title: "MainActivity.go", Path: "/work/MainActivity.go"},
		{Title: "Main.go", Path: "/test/Main.go"},
		{Title: "Ångström.txt", Path: "/src/Ångström.txt"},
		{Title: "log:42", Path: "/test/log:42"},
	} {
		index.candidates = append(index.candidates, quickOpenCandidateFor(result))
	}
	for _, tc := range []struct {
		query string
		limit int
		paths []string
		line  int
	}{
		{"MAIN", 5, []string{"/src/Main.go", "/work/MainActivity.go", "/test/Main.go", "/src/zmain.go", "/work/main/setup/unrelated.go"}, 0},
		{"Main.go:19", 3, []string{"/src/Main.go", "/test/Main.go", "/src/zmain.go"}, 19},
		{"/TEST/main.go:2", 1, []string{"/test/Main.go"}, 2},
		{"minw", 2, []string{"/src/MakeItNow.go"}, 0},
		{"m/stp/unrel", 2, []string{"/work/main/setup/unrelated.go"}, 0},
		{"ÅTÖ", 1, []string{"/src/Ångström.txt"}, 0},
		{"log:42", 1, []string{"/test/log:42"}, 0},
		{"log:42:7", 1, []string{"/test/log:42"}, 7},
		{"main.go:0", 2, nil, 0},
		{"main.go:-1", 2, nil, 0},
		{"main.go:999999999999999999999999", 2, nil, 0},
	} {
		t.Run(tc.query, func(t *testing.T) {
			results, line := index.Search(tc.query, tc.limit)
			var paths []string
			for _, result := range results {
				paths = append(paths, result.Path)
			}
			if !slices.Equal(paths, tc.paths) || line != tc.line {
				t.Fatalf("paths = %v, line = %d", paths, line)
			}
		})
	}
}
