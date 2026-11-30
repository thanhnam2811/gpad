package tooling

import (
	"strings"
	"unicode/utf8"
)

// LineIndex maps 1-based (line, column) coordinates to LF byte offsets without splitting strings.
type LineIndex struct {
	starts []int
	src    string
}

// NewLineIndex builds a line-start offset table for src.
func NewLineIndex(src string) LineIndex {
	est := strings.Count(src, "\n") + 1
	starts := make([]int, 1, est)
	starts[0] = 0
	for i := 0; i < len(src); i++ {
		if src[i] == '\n' {
			starts = append(starts, i+1)
		}
	}
	return LineIndex{starts: starts, src: src}
}

// Offset converts 1-based line and 1-based rune column into a clamped byte offset in src.
func (idx LineIndex) Offset(line, col int) int {
	if len(idx.src) == 0 {
		return 0
	}
	if line < 1 {
		line = 1
	}
	if line > len(idx.starts) {
		return len(idx.src)
	}
	lineStart := idx.starts[line-1]
	lineEnd := len(idx.src)
	if line < len(idx.starts) {
		lineEnd = idx.starts[line] - 1 // exclude '\n'
	}
	if col <= 1 {
		return lineStart
	}
	pos := lineStart
	for c := 1; c < col && pos < lineEnd; c++ {
		_, size := utf8.DecodeRuneInString(idx.src[pos:lineEnd])
		pos += size
	}
	return pos
}
