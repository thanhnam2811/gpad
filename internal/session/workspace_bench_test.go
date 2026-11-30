package session

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func BenchmarkWorkspaceReplay(b *testing.B) {
	const tabs = 32
	const checkpoints = 24
	state := SessionState{ActiveIndex: tabs - 1, Tabs: make([]TabSession, tabs)}
	for i := range state.Tabs {
		id := fmt.Sprintf("draft-%d", i)
		state.Tabs[i] = TabSession{
			ID: id, Title: id, IsDirty: true, Content: strings.Repeat("workspace draft line\n", 24),
		}
	}
	for _, strategy := range []string{"NormalHistory", "CompactedCheckpoint"} {
		b.Run(strategy, func(b *testing.B) {
			dir := b.TempDir()
			m, err := NewManager(dir)
			if err != nil {
				b.Fatal(err)
			}
			for range checkpoints - 1 {
				if err := m.SaveSnapshot(state); err != nil {
					b.Fatal(err)
				}
			}
			if strategy == "CompactedCheckpoint" {
				m.appends = 100
			}
			if err := m.SaveSnapshot(state); err != nil {
				b.Fatal(err)
			}
			if err := m.Close(); err != nil {
				b.Fatal(err)
			}
			for _, path := range []string{"DuplicateRead", "ReuseValidated"} {
				b.Run(path, func(b *testing.B) {
					read := func() *SessionState {
						m, got, err := OpenManager(dir)
						if err != nil {
							b.Fatal(err)
						}
						if path == "DuplicateRead" {
							got, err = m.LoadSnapshot()
						}
						_ = m.Close()
						if err != nil {
							b.Fatal(err)
						}
						return got
					}
					if got := read(); got == nil || !reflect.DeepEqual(*got, state) {
						b.Fatal("replayed snapshot differs from reference")
					}
					b.ReportAllocs()
					for b.Loop() {
						_ = read()
					}
				})
			}
		})
	}
}
