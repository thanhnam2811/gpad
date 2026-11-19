package app

import (
	"fmt"
	"testing"

	"gpad/internal/buffer"
	"gpad/internal/session"
)

func BenchmarkApp_BatchClose20Tabs(b *testing.B) {
	makeDocs := func() []*buffer.Document {
		docs := make([]*buffer.Document, 20)
		for i := 0; i < 20; i++ {
			docs[i] = buffer.NewDocument(
				fmt.Sprintf("doc-%d", i),
				fmt.Sprintf("file_%d.go", i),
				fmt.Sprintf("package p%d\n", i),
				"",
			)
			docs[i].SetDirty(false)
		}
		return docs
	}

	b.Run("Candidate_A_PerTabPersist", func(b *testing.B) {
		mgr, err := session.NewManager(b.TempDir())
		if err != nil {
			b.Fatal(err)
		}
		defer mgr.Close()

		a := &App{SessionMgr: mgr}
		template := makeDocs()

		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			b.StopTimer()
			a.Tabs = append(a.Tabs[:0], template...)
			a.ActiveTab = 0
			b.StartTimer()

			// Simulate closing 19 tabs one by one with per-tab persistSession.
			for len(a.Tabs) > 1 {
				idx := len(a.Tabs) - 1
				a.Tabs = append(a.Tabs[:idx], a.Tabs[idx+1:]...)
				if a.ActiveTab >= len(a.Tabs) {
					a.ActiveTab = len(a.Tabs) - 1
				}
				if err := a.persistSession(); err != nil {
					b.Fatal(err)
				}
			}
		}
	})

	b.Run("Candidate_B_CloneSliceSinglePersist", func(b *testing.B) {
		mgr, err := session.NewManager(b.TempDir())
		if err != nil {
			b.Fatal(err)
		}
		defer mgr.Close()

		a := &App{SessionMgr: mgr}
		template := makeDocs()
		closeIDs := make([]string, 19)
		for i := 1; i < 20; i++ {
			closeIDs[i-1] = template[i].ID
		}

		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			b.StopTimer()
			a.Tabs = append(a.Tabs[:0], template...)
			a.ActiveTab = 0
			b.StartTimer()

			removeSet := make(map[string]struct{}, len(closeIDs))
			for _, id := range closeIDs {
				removeSet[id] = struct{}{}
			}
			filtered := make([]*buffer.Document, 0, len(a.Tabs))
			for _, d := range a.Tabs {
				if _, drop := removeSet[d.ID]; !drop {
					filtered = append(filtered, d)
				}
			}
			a.Tabs = filtered
			if a.ActiveTab >= len(a.Tabs) {
				a.ActiveTab = max(0, len(a.Tabs)-1)
			}
			if err := a.persistSession(); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("Candidate_C_InPlaceCompactSinglePersist", func(b *testing.B) {
		mgr, err := session.NewManager(b.TempDir())
		if err != nil {
			b.Fatal(err)
		}
		defer mgr.Close()

		a := &App{SessionMgr: mgr}
		template := makeDocs()
		closeIDs := make([]string, 19)
		for i := 1; i < 20; i++ {
			closeIDs[i-1] = template[i].ID
		}

		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			b.StopTimer()
			a.Tabs = append(a.Tabs[:0], template...)
			a.ActiveTab = 0
			b.StartTimer()

			removeSet := make(map[string]struct{}, len(closeIDs))
			for _, id := range closeIDs {
				removeSet[id] = struct{}{}
			}
			writeIdx := 0
			for _, d := range a.Tabs {
				if _, drop := removeSet[d.ID]; !drop {
					a.Tabs[writeIdx] = d
					writeIdx++
				}
			}
			for j := writeIdx; j < len(a.Tabs); j++ {
				a.Tabs[j] = nil
			}
			a.Tabs = a.Tabs[:writeIdx]
			if a.ActiveTab >= len(a.Tabs) {
				a.ActiveTab = max(0, len(a.Tabs)-1)
			}
			if err := a.persistSession(); err != nil {
				b.Fatal(err)
			}
		}
	})
}
