package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func BenchmarkDiskComparisonView(b *testing.B) {
	var disk, current strings.Builder
	for line := range 1024 {
		fmt.Fprintf(&disk, "line %04d original text\n", line)
		if line%16 == 0 {
			fmt.Fprintf(&current, "line %04d edited text\n", line)
		} else {
			fmt.Fprintf(&current, "line %04d original text\n", line)
		}
	}
	oldBuffer, newBuffer := editor.NewBuffer(disk.String()), editor.NewBuffer(current.String())

	b.Run("ColdDiffState", func(b *testing.B) {
		tester := ui.NewTester(func(c *ui.Context) {
			state := &editor.DiffState{Old: oldBuffer, New: newBuffer, Layout: editor.DiffSplit}
			editor.DiffView(c, state).Fill()
		}, 900, 540)
		b.ReportAllocs()
		b.ResetTimer()
		for range b.N {
			tester.Frame()
		}
	})

	b.Run("RetainedDiffState", func(b *testing.B) {
		state := &editor.DiffState{Old: oldBuffer, New: newBuffer, Layout: editor.DiffSplit}
		state.Stats()
		tester := ui.NewTester(func(c *ui.Context) {
			editor.DiffView(c, state).Fill()
		}, 900, 540)
		tester.Frame()
		b.ReportAllocs()
		b.ResetTimer()
		for range b.N {
			tester.Frame()
		}
	})
}
