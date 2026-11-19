package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

func buildMarkdownSample(targetBytes int) string {
	block := "## Section Heading\n\nParagraph with **bold**, *italic*, `inline code`, and a [link](https://example.com).\n\n```go\nfunc hello() {\n\tprintln(\"gpad\")\n}\n```\n\n- Item A\n- Item B\n\n"
	var b strings.Builder
	b.Grow(targetBytes + len(block))
	for i := 0; b.Len() < targetBytes; i++ {
		b.WriteString(fmt.Sprintf("# Title %d\n\n", i))
		b.WriteString(block)
	}
	return b.String()
}

func benchmarkMarkdownSize(b *testing.B, name string, sizeBytes int) {
	sample := buildMarkdownSample(sizeBytes)

	b.Run(name+"_Steady/Candidate_A_NaivePerFrameBufferString", func(b *testing.B) {
		application := newTestApp(b)
		doc := application.NewTab("doc.md", sample)
		opts := &markdown.Options{WrapCode: true}

		render := func(c *ui.Context) {
			src := doc.Content()
			ui.Scroll(c.Key("bench-md-a")).Fill().Children(func() {
				markdown.View(c, src, opts).FillWidth()
			})
		}

		tester := ui.NewTester(render, 960, 680)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			tester.Frame()
		}
	})

	b.Run(name+"_Steady/Candidate_B_VersionCachedSnapshot", func(b *testing.B) {
		application := newTestApp(b)
		doc := application.NewTab("doc.md", sample)
		opts := &markdown.Options{WrapCode: true}
		var cachedID string
		var cachedVer uint64
		var cachedSrc string

		render := func(c *ui.Context) {
			ver := doc.Buffer.Version()
			if doc.ID != cachedID || ver != cachedVer {
				cachedID = doc.ID
				cachedVer = ver
				cachedSrc = doc.Content()
			}
			ui.Scroll(c.Key("bench-md-b")).Fill().Children(func() {
				markdown.View(c, cachedSrc, opts).FillWidth()
			})
		}

		tester := ui.NewTester(render, 960, 680)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			tester.Frame()
		}
	})

	b.Run(name+"_Typing/Candidate_B_VersionCachedSnapshot", func(b *testing.B) {
		application := newTestApp(b)
		doc := application.NewTab("doc.md", sample)
		opts := &markdown.Options{WrapCode: true}
		var cachedID string
		var cachedVer uint64
		var cachedSrc string

		render := func(c *ui.Context) {
			ver := doc.Buffer.Version()
			if doc.ID != cachedID || ver != cachedVer {
				cachedID = doc.ID
				cachedVer = ver
				cachedSrc = doc.Content()
			}
			ui.Scroll(c.Key("bench-md-tb")).Fill().Children(func() {
				markdown.View(c, cachedSrc, opts).FillWidth()
			})
		}

		tester := ui.NewTester(render, 960, 680)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			doc.Buffer.Edit(struct {
				Start, End int
				Text       string
			}{Start: len(sample), End: len(sample), Text: "x"})
			tester.Frame()
		}
	})

	b.Run(name+"_Typing/Candidate_C_AdaptiveVersionCacheAndLargeDocThrottle", func(b *testing.B) {
		application := newTestApp(b)
		doc := application.NewTab("doc.md", sample)
		opts := &markdown.Options{WrapCode: true}
		var cachedID string
		var cachedVer uint64
		var cachedSrc string
		var lastSync time.Time

		render := func(c *ui.Context) {
			ver := doc.Buffer.Version()
			if doc.ID != cachedID || cachedSrc == "" {
				cachedID = doc.ID
				cachedVer = ver
				cachedSrc = doc.Content()
				lastSync = time.Now()
			} else if ver != cachedVer {
				if doc.Len() < 128*1024 || time.Since(lastSync) >= 120*time.Millisecond {
					cachedVer = ver
					cachedSrc = doc.Content()
					lastSync = time.Now()
				}
			}
			ui.Scroll(c.Key("bench-md-tc")).Fill().Children(func() {
				markdown.View(c, cachedSrc, opts).FillWidth()
			})
		}

		tester := ui.NewTester(render, 960, 680)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			doc.Buffer.Edit(struct {
				Start, End int
				Text       string
			}{Start: len(sample), End: len(sample), Text: "x"})
			tester.Frame()
		}
	})

	b.Run(name+"_Steady/Candidate_D_AdaptiveVirtualizedChunkList", func(b *testing.B) {
		application := newTestApp(b)
		doc := application.NewTab("doc.md", sample)
		opts := &markdown.Options{WrapCode: true}
		var cachedID string
		var cachedVer uint64
		var cachedSrc string
		var cachedChunks []string
		var listState ui.ListState

		render := func(c *ui.Context) {
			ver := doc.Buffer.Version()
			if doc.ID != cachedID || ver != cachedVer {
				cachedID = doc.ID
				cachedVer = ver
				cachedSrc = doc.Content()
				if len(cachedSrc) >= markdownVirtualizeThreshold {
					cachedChunks = splitMarkdownChunks(cachedSrc, markdownChunkTargetBytes)
				} else {
					cachedChunks = nil
				}
			}
			if len(cachedChunks) > 0 {
				ui.List(c.Key("bench-md-ds"), &listState, len(cachedChunks), func(i int) {
					markdown.View(c, cachedChunks[i], opts).FillWidth()
				}).Fill().Padding(12, 16).Gap(12)
			} else {
				ui.Scroll(c.Key("bench-md-ds")).Fill().Padding(12, 16).Children(func() {
					markdown.View(c, cachedSrc, opts).FillWidth()
				})
			}
		}

		tester := ui.NewTester(render, 960, 680)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			tester.Frame()
		}
	})

	b.Run(name+"_Typing/Candidate_D_AdaptiveVirtualizedChunkList", func(b *testing.B) {
		application := newTestApp(b)
		doc := application.NewTab("doc.md", sample)
		opts := &markdown.Options{WrapCode: true}
		var cachedID string
		var cachedVer uint64
		var cachedSrc string
		var cachedChunks []string
		var lastSync time.Time
		var listState ui.ListState

		render := func(c *ui.Context) {
			ver := doc.Buffer.Version()
			if doc.ID != cachedID || (cachedSrc == "" && len(cachedChunks) == 0) {
				cachedID = doc.ID
				cachedVer = ver
				cachedSrc = doc.Content()
				if len(cachedSrc) >= markdownVirtualizeThreshold {
					cachedChunks = splitMarkdownChunks(cachedSrc, markdownChunkTargetBytes)
				} else {
					cachedChunks = nil
				}
				lastSync = time.Now()
			} else if ver != cachedVer {
				if doc.Len() < markdownVirtualizeThreshold || time.Since(lastSync) >= markdownLargeThrottleDelay {
					cachedVer = ver
					cachedSrc = doc.Content()
					if len(cachedSrc) >= markdownVirtualizeThreshold {
						cachedChunks = splitMarkdownChunks(cachedSrc, markdownChunkTargetBytes)
					} else {
						cachedChunks = nil
					}
					lastSync = time.Now()
				}
			}
			if len(cachedChunks) > 0 {
				ui.List(c.Key("bench-md-dt"), &listState, len(cachedChunks), func(i int) {
					markdown.View(c, cachedChunks[i], opts).FillWidth()
				}).Fill().Padding(12, 16).Gap(12)
			} else {
				ui.Scroll(c.Key("bench-md-dt")).Fill().Padding(12, 16).Children(func() {
					markdown.View(c, cachedSrc, opts).FillWidth()
				})
			}
		}

		tester := ui.NewTester(render, 960, 680)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			doc.Buffer.Edit(struct {
				Start, End int
				Text       string
			}{Start: len(sample), End: len(sample), Text: "x"})
			tester.Frame()
		}
	})
}

func BenchmarkUI_MarkdownPreview(b *testing.B) {
	benchmarkMarkdownSize(b, "4KB", 4*1024)
	benchmarkMarkdownSize(b, "256KB", 256*1024)
}
