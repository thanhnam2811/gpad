package app

import (
	"fmt"
	"testing"

	"gpad/internal/buffer"
)

func BenchmarkApp_MoveTab24Tabs(b *testing.B) {
	makeDocs := func() []*buffer.Document {
		docs := make([]*buffer.Document, 24)
		for i := 0; i < 24; i++ {
			docs[i] = buffer.NewDocument(
				fmt.Sprintf("doc-%d", i),
				fmt.Sprintf("file_%d.go", i),
				"",
				"",
			)
		}
		return docs
	}

	b.Run("Candidate_A_SliceCloneRebuild", func(b *testing.B) {
		a := &App{Tabs: makeDocs(), ActiveTab: 0}
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			fromIdx := 0
			toIdx := 23
			if i%2 == 1 {
				fromIdx, toIdx = 23, 0
			}
			moved := a.Tabs[fromIdx]
			rebuilt := make([]*buffer.Document, 0, len(a.Tabs))
			for j, d := range a.Tabs {
				if j == fromIdx {
					continue
				}
				if len(rebuilt) == toIdx {
					rebuilt = append(rebuilt, moved)
				}
				rebuilt = append(rebuilt, d)
			}
			if len(rebuilt) == toIdx {
				rebuilt = append(rebuilt, moved)
			}
			a.Tabs = rebuilt
			a.ActiveTab = toIdx
		}
	})

	b.Run("Candidate_B_InPlaceCopyShift", func(b *testing.B) {
		a := &App{Tabs: makeDocs(), ActiveTab: 0}
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			fromIdx := 0
			toIdx := 23
			if i%2 == 1 {
				fromIdx, toIdx = 23, 0
			}
			moved := a.Tabs[fromIdx]
			if fromIdx < toIdx {
				copy(a.Tabs[fromIdx:toIdx], a.Tabs[fromIdx+1:toIdx+1])
			} else {
				copy(a.Tabs[toIdx+1:fromIdx+1], a.Tabs[toIdx:fromIdx])
			}
			a.Tabs[toIdx] = moved
			a.ActiveTab = toIdx
		}
	})
}
