package ui

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"gpad/internal/keybind"
)

func filterPaletteRegex(actions []keybind.ActionDef, query string) []int {
	if query == "" {
		out := make([]int, len(actions))
		for i := range actions {
			out[i] = i
		}
		return out
	}
	var b strings.Builder
	b.WriteString("(?i)")
	for i := 0; i < len(query); i++ {
		if i > 0 {
			b.WriteString(".*")
		}
		b.WriteString(regexp.QuoteMeta(query[i : i+1]))
	}
	re, err := regexp.Compile(b.String())
	if err != nil {
		return nil
	}
	var out []int
	for i, a := range actions {
		if re.MatchString(a.Category + ": " + a.Title) {
			out = append(out, i)
		}
	}
	return out
}

func BenchmarkUI_CommandPaletteFilter(b *testing.B) {
	reg := keybind.NewRegistry()
	actions := reg.AllActions()
	lowered := make([]string, len(actions))
	for i, a := range actions {
		lowered[i] = strings.ToLower(a.Category + ": " + a.Title)
	}
	queries := []string{"sv", "mdpv", "cls", "pref"}

	b.Run("Candidate_A_RegexpCompileCaseInsensitive", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			res := filterPaletteRegex(actions, queries[i%len(queries)])
			if len(res) == 0 {
				b.Fatalf("expected match")
			}
		}
	})

	b.Run("Candidate_B_ZeroAllocFoldedSubsequence", func(b *testing.B) {
		dst := make([]int, 0, len(actions))
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			q := queries[i%len(queries)]
			dst = dst[:0]
			for idx, hay := range lowered {
				if matchSubsequenceFolded(hay, q) {
					dst = append(dst, idx)
				}
			}
			if len(dst) == 0 {
				b.Fatalf("expected match")
			}
		}
	})
}

func BenchmarkApp_ExternalChangeCheck_SteadyFrame(b *testing.B) {
	tmp := filepath.Join(b.TempDir(), "watched.go")
	if err := os.WriteFile(tmp, []byte("package main\n"), 0o600); err != nil {
		b.Fatal(err)
	}
	st, err := os.Stat(tmp)
	if err != nil {
		b.Fatal(err)
	}
	diskMod := st.ModTime().UnixNano()
	diskSize := st.Size()

	b.Run("Candidate_A_PerFrameOsStat", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			fi, err := os.Stat(tmp)
			if err != nil {
				b.Fatal(err)
			}
			_ = fi.ModTime().UnixNano() != diskMod || fi.Size() != diskSize
		}
	})

	b.Run("Candidate_B_BackgroundPollerAtomicFlag", func(b *testing.B) {
		var flag atomic.Bool
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_ = flag.Load()
		}
	})
}
