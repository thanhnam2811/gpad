package fileio

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func BenchmarkCompareBoundedRead(b *testing.B) {
	const limit = 1 << 20
	for _, size := range []int{4 << 10, 256 << 10} {
		path := filepath.Join(b.TempDir(), "file")
		if err := os.WriteFile(path, make([]byte, size), 0600); err != nil {
			b.Fatal(err)
		}
		for _, candidate := range []struct {
			name string
			read func(f *os.File, size, limit int) ([]byte, error)
		}{
			{"ReadAllLimited", func(f *os.File, _, limit int) ([]byte, error) {
				return io.ReadAll(io.LimitReader(f, int64(limit)+1))
			}},
			{"ReadFullWithEOF", readBoundedExact},
		} {
			b.Run(fmt.Sprintf("size%d/%s", size, candidate.name), func(b *testing.B) {
				f, err := os.Open(path)
				if err != nil {
					b.Fatal(err)
				}
				defer f.Close()
				b.ReportAllocs()
				for b.Loop() {
					if _, err := f.Seek(0, io.SeekStart); err != nil {
						b.Fatal(err)
					}
					got, err := candidate.read(f, size, limit)
					if err != nil || len(got) != size {
						b.Fatalf("read %d bytes, error %v", len(got), err)
					}
				}
			})
		}
	}
}
