package tooling

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

func buildBenchJS(lines int) string {
	var b strings.Builder
	for i := 0; i < lines; i++ {
		fmt.Fprintf(&b, "export function fn%d(x: number): number { return x + %d; }\n", i, i)
	}
	return b.String()
}

func BenchmarkComputeMinimalEdit_100KB(b *testing.B) {
	oldText := buildBenchJS(2000)
	newText := strings.Replace(oldText, "fn1000(x: number)", "fn1000( x : number )", 1)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		span, ok := ComputeMinimalEdit(oldText, newText)
		if !ok || span.Start == 0 {
			b.Fatal("unexpected span")
		}
	}
}

func lineColOffsetSplit(src string, line, col int) int {
	lines := strings.Split(src, "\n")
	if line < 1 {
		line = 1
	}
	if line > len(lines) {
		return len(src)
	}
	off := 0
	for i := 0; i < line-1; i++ {
		off += len(lines[i]) + 1
	}
	l := lines[line-1]
	pos := 0
	for c := 1; c < col && pos < len(l); c++ {
		_, sz := utf8.DecodeRuneInString(l[pos:])
		pos += sz
	}
	return off + pos
}

func BenchmarkLineColToOffset_Split(b *testing.B) {
	src := buildBenchJS(1000)
	b.ResetTimer()
	var sink int
	for i := 0; i < b.N; i++ {
		for k := 1; k <= 50; k++ {
			sink += lineColOffsetSplit(src, k*19, 15)
		}
	}
	_ = sink
}

func BenchmarkLineColToOffset_LineIndex(b *testing.B) {
	src := buildBenchJS(1000)
	b.ResetTimer()
	var sink int
	for i := 0; i < b.N; i++ {
		idx := NewLineIndex(src)
		for k := 1; k <= 50; k++ {
			sink += idx.Offset(k*19, 15)
		}
	}
	_ = sink
}

func BenchmarkJSONNativeFormat_50KB(b *testing.B) {
	var raw bytes.Buffer
	raw.WriteByte('[')
	for i := 0; i < 600; i++ {
		if i > 0 {
			raw.WriteByte(',')
		}
		fmt.Fprintf(&raw, `{"id":%d,"name":"item-%d","enabled":true}`, i, i)
	}
	raw.WriteByte(']')
	src := raw.Bytes()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var out bytes.Buffer
		out.Grow(len(src) + len(src)/4)
		if err := json.Indent(&out, src, "", "  "); err != nil {
			b.Fatal(err)
		}
	}
}
