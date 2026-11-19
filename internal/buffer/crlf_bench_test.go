package buffer

import (
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"gpad/internal/fileio"
)

func benchmarkSaveCRLF(b *testing.B, lines int) {
	line := "2026-11-18 INFO service=gpad component=editor message=\"benchmarking CRLF save path\"\r\n"
	content := strings.Repeat(line, lines)
	doc := NewDocument("bench-crlf", "bench.txt", content, "")
	doc.Buffer.SetLineEnding("\r\n")

	b.Run("Candidate_A_StringReplaceAll", func(b *testing.B) {
		out := filepath.Join(b.TempDir(), "cand_a.txt")
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			payload := []byte(strings.ReplaceAll(doc.Buffer.String(), "\n", "\r\n"))
			if err := fileio.SaveFile(out, payload); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("Candidate_B_PreSizedBytesBufferWriteTo", func(b *testing.B) {
		out := filepath.Join(b.TempDir(), "cand_b.txt")
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			var buf bytes.Buffer
			buf.Grow(doc.Len() + doc.LineCount())
			if _, err := doc.Buffer.WriteTo(&buf); err != nil {
				b.Fatal(err)
			}
			if err := fileio.SaveFile(out, buf.Bytes()); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("Candidate_C_StreamingTempFileWriter", func(b *testing.B) {
		out := filepath.Join(b.TempDir(), "cand_c.txt")
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			if err := fileio.SaveStream(out, func(w io.Writer) error {
				_, err := doc.Buffer.WriteTo(w)
				return err
			}); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkBuffer_SaveCRLF_1MB(b *testing.B) {
	benchmarkSaveCRLF(b, 12500) // ~1.05 MB
}

func BenchmarkBuffer_SaveCRLF_10MB(b *testing.B) {
	benchmarkSaveCRLF(b, 125000) // ~10.5 MB
}
