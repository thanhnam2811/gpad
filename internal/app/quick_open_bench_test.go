package app

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

type rankedQuickOpen struct {
	candidate int
	score     quickOpenScore
}

func rankQuickOpenRepeatedFold(index *QuickOpenIndex, query string, limit int) []QuickOpenResult {
	hits := make([]rankedQuickOpen, 0, len(index.candidates))
	for i, candidate := range index.candidates {
		score := scoreQuickOpen(strings.ToLower(candidate.Title), strings.ToLower(candidate.Path), query)
		if score != quickOpenNoMatch {
			hits = append(hits, rankedQuickOpen{candidate: i, score: score})
		}
	}
	slices.SortStableFunc(hits, func(a, b rankedQuickOpen) int { return int(a.score) - int(b.score) })
	results := make([]QuickOpenResult, 0, min(limit, len(hits)))
	for _, hit := range hits[:cap(results)] {
		results = append(results, index.candidates[hit.candidate].QuickOpenResult)
	}
	return results
}

func rankQuickOpenCachedSort(index *QuickOpenIndex, query string, limit int) []QuickOpenResult {
	hits := make([]rankedQuickOpen, 0, len(index.candidates))
	for i, candidate := range index.candidates {
		score := scoreQuickOpen(candidate.foldedTitle, candidate.foldedPath, query)
		if score != quickOpenNoMatch {
			hits = append(hits, rankedQuickOpen{candidate: i, score: score})
		}
	}
	slices.SortStableFunc(hits, func(a, b rankedQuickOpen) int { return int(a.score) - int(b.score) })
	results := make([]QuickOpenResult, 0, min(limit, len(hits)))
	for _, hit := range hits[:cap(results)] {
		results = append(results, index.candidates[hit.candidate].QuickOpenResult)
	}
	return results
}

func BenchmarkQuickOpenRanking(b *testing.B) {
	queries := []string{"handler", "rxh4", "test", "services/api-group7", "missing"}
	const limit = 12
	for _, size := range []int{24, 1024} {
		index := &QuickOpenIndex{}
		for i := 0; i < size; i++ {
			title := fmt.Sprintf("RequestXHandler%d.go", i)
			if i%3 == 0 {
				title = fmt.Sprintf("Handler%d_test.go", i)
			}
			path := fmt.Sprintf("/home/dev/Projects/Workspace/Services/API-Group%d/%s", i%10, title)
			index.candidates = append(index.candidates, quickOpenCandidateFor(QuickOpenResult{Title: title, Path: path}))
		}
		for _, candidate := range []struct {
			name string
			rank func(*QuickOpenIndex, string, int) []QuickOpenResult
		}{
			{"RepeatedFoldSort", rankQuickOpenRepeatedFold},
			{"CachedFoldSort", rankQuickOpenCachedSort},
			{"CachedFoldBounded", (*QuickOpenIndex).rank},
		} {
			b.Run(fmt.Sprintf("n%d/%s", size, candidate.name), func(b *testing.B) {
				for _, query := range queries {
					if !slices.Equal(candidate.rank(index, query, limit), rankQuickOpenCachedSort(index, query, limit)) {
						b.Fatalf("ranking mismatch for %q", query)
					}
				}
				b.ReportAllocs()
				i := 0
				for b.Loop() {
					_ = candidate.rank(index, queries[i%len(queries)], limit)
					i++
				}
			})
		}
	}
}
