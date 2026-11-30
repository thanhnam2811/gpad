package app

import (
	"fmt"
	"strings"
	"testing"
)

func BenchmarkWorkspaceSwitch(b *testing.B) {
	for _, tabs := range []int{4, 32} {
		b.Run(fmt.Sprintf("tabs%d/RoundTrip", tabs), func(b *testing.B) {
			a := NewAppWithSessionDir(b.TempDir())
			b.Cleanup(a.Stop)
			for i := 1; i < tabs; i++ {
				a.NewTab(fmt.Sprintf("default-%d", i), strings.Repeat("default draft line\n", 24))
			}
			if err := a.CreateWorkspace("Work", b.TempDir()); err != nil {
				b.Fatal(err)
			}
			id := a.CurrentWorkspace().ID
			for i := 1; i < tabs; i++ {
				a.NewTab(fmt.Sprintf("named-%d", i), strings.Repeat("named draft line\n", 24))
			}

			b.ReportAllocs()
			for b.Loop() {
				if err := a.SwitchWorkspace(DefaultWorkspaceID); err != nil {
					b.Fatal(err)
				}
				if err := a.SwitchWorkspace(id); err != nil {
					b.Fatal(err)
				}
			}
			if a.CurrentWorkspace().ID != id || len(a.Tabs) != tabs {
				b.Fatal("round trip restored wrong workspace")
			}
		})
	}
}
