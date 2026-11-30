package app

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"gpad/internal/buffer"
)

// QuickOpenResult identifies an open document or a file from the recent list.
type QuickOpenResult struct {
	DocID string
	Title string
	Path  string
}

type quickOpenCandidate struct {
	QuickOpenResult
	foldedTitle string
	foldedPath  string
}

// QuickOpenIndex is a searchable snapshot of open tabs and recent files.
type QuickOpenIndex struct {
	candidates []quickOpenCandidate
}

func quickOpenCandidateFor(result QuickOpenResult) quickOpenCandidate {
	return quickOpenCandidate{
		QuickOpenResult: result,
		foldedTitle:     strings.ToLower(result.Title),
		foldedPath:      strings.ToLower(result.Path),
	}
}

// NewQuickOpenIndex puts open tabs first, then recent files in MRU order.
func (a *App) NewQuickOpenIndex() *QuickOpenIndex {
	recent := a.RecentFiles()
	a.mu.Lock()
	index := &QuickOpenIndex{candidates: make([]quickOpenCandidate, 0, len(a.Tabs)+len(recent))}
	for _, doc := range a.Tabs {
		if doc != nil {
			index.candidates = append(index.candidates, quickOpenCandidateFor(QuickOpenResult{
				DocID: doc.ID, Title: doc.Title, Path: doc.Path,
			}))
		}
	}
	a.mu.Unlock()

	if len(recent) == 0 {
		return index
	}
	seen := make(map[string]bool, len(index.candidates)+len(recent))
	pathKey := func(path string) string {
		if abs, err := filepath.Abs(path); err == nil {
			return abs
		}
		return filepath.Clean(path)
	}
	for _, entry := range index.candidates {
		if entry.Path != "" {
			seen[pathKey(entry.Path)] = true
		}
	}
	for _, path := range recent {
		if path == "" {
			continue
		}
		key := pathKey(path)
		if seen[key] {
			continue
		}
		seen[key] = true
		index.candidates = append(index.candidates, quickOpenCandidateFor(QuickOpenResult{
			Title: filepath.Base(path), Path: path,
		}))
	}
	return index
}

// Search returns at most limit results and the requested 1-based line, if any.
// Results with equal match quality retain their order in the index.
func (index *QuickOpenIndex) Search(query string, limit int) ([]QuickOpenResult, int) {
	query, line := index.parseQuery(query)
	limit = min(limit, len(index.candidates))
	if limit <= 0 {
		return nil, line
	}
	if query == "" {
		results := make([]QuickOpenResult, 0, limit)
		for _, candidate := range index.candidates[:limit] {
			results = append(results, candidate.QuickOpenResult)
		}
		return results, line
	}
	return index.rank(query, limit), line
}

func (index *QuickOpenIndex) parseQuery(query string) (string, int) {
	query = strings.ToLower(strings.TrimSpace(query))
	sep := strings.LastIndexByte(query, ':')
	if sep <= 0 || sep == len(query)-1 {
		return query, 0
	}
	for i := sep + 1; i < len(query); i++ {
		if query[i] < '0' || query[i] > '9' {
			return query, 0
		}
	}
	line, err := strconv.Atoi(query[sep+1:])
	if err != nil || line < 1 {
		return query, 0
	}

	// A known literal filename or path takes precedence over a line suffix.
	for _, candidate := range index.candidates {
		if candidate.foldedTitle == query || candidate.foldedPath == query {
			return query, 0
		}
	}
	return strings.TrimRight(query[:sep], " \t"), line
}

type quickOpenScore uint8

const (
	quickOpenExactTitle quickOpenScore = iota
	quickOpenExactPath
	quickOpenPrefixTitle
	quickOpenSubstringTitle
	quickOpenSubstringPath
	quickOpenFuzzyTitle
	quickOpenFuzzyPath
	quickOpenNoMatch
)

func scoreQuickOpen(title, path, query string) quickOpenScore {
	switch {
	case title == query:
		return quickOpenExactTitle
	case path == query:
		return quickOpenExactPath
	case strings.HasPrefix(title, query):
		return quickOpenPrefixTitle
	case strings.Contains(title, query):
		return quickOpenSubstringTitle
	case strings.Contains(path, query):
		return quickOpenSubstringPath
	case quickOpenSubsequence(title, query):
		return quickOpenFuzzyTitle
	case quickOpenSubsequence(path, query):
		return quickOpenFuzzyPath
	default:
		return quickOpenNoMatch
	}
}

func quickOpenSubsequence(text, query string) bool {
	want, width := utf8.DecodeRuneInString(query)
	for _, r := range text {
		if r != want {
			continue
		}
		query = query[width:]
		if query == "" {
			return true
		}
		want, width = utf8.DecodeRuneInString(query)
	}
	return false
}

func (index *QuickOpenIndex) rank(query string, limit int) []QuickOpenResult {
	// Insertion after the last result of equal quality keeps ties stable.
	// Scores whose insertion point falls past the limit cannot enter the list.
	var ends [quickOpenNoMatch]int
	results := make([]QuickOpenResult, 0, limit)
	for _, candidate := range index.candidates {
		score := scoreQuickOpen(candidate.foldedTitle, candidate.foldedPath, query)
		if score == quickOpenNoMatch || ends[score] >= limit {
			continue
		}
		i := ends[score]
		if len(results) < limit {
			results = append(results, QuickOpenResult{})
		}
		copy(results[i+1:], results[i:])
		results[i] = candidate.QuickOpenResult
		for k := score; k < quickOpenNoMatch; k++ {
			ends[k]++
		}
	}
	return results
}

// OpenQuickOpen activates an open tab by ID or opens a recent file.
func (a *App) OpenQuickOpen(result QuickOpenResult) (*buffer.Document, error) {
	if result.DocID != "" {
		a.mu.Lock()
		for i, doc := range a.Tabs {
			if doc != nil && doc.ID == result.DocID {
				a.ActiveTab = i
				a.mu.Unlock()
				a.refreshDocumentSearch()
				return doc, a.persistSession()
			}
		}
		a.mu.Unlock()
		return nil, fmt.Errorf("tab %q is no longer open", result.Title)
	}
	if result.Path == "" {
		return nil, fmt.Errorf("no file selected")
	}
	if err := a.OpenFile(result.Path); err != nil {
		return nil, err
	}
	return a.ActiveDocument(), nil
}
