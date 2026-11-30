package ui

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"gpad/internal/buffer"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
)

// PreviewMode controls how the active document and Markdown preview are arranged.
type PreviewMode uint8

const (
	PreviewOff PreviewMode = iota
	PreviewSplit
	PreviewFull
)

const (
	markdownVirtualizeThreshold = 32 * 1024
	markdownChunkTargetBytes    = 4096
	markdownLargeThrottleDelay  = 120 * time.Millisecond
)

type markdownPreviewCache struct {
	docID      string
	version    uint64
	src        string
	chunks     []string
	lastSync   time.Time
	listState  ui.ListState
	optsDir    string
	opts       *markdown.Options
	pendingURL string
}

// ToggleMarkdownPreview toggles split-pane live Markdown preview (Ctrl+Shift+V).
func (u *UI) ToggleMarkdownPreview() {
	if u.previewMode == PreviewSplit {
		u.previewMode = PreviewOff
	} else {
		u.previewMode = PreviewSplit
	}
	if u.previewSplitPct <= 0 || u.previewSplitPct >= 100 {
		u.previewSplitPct = 50
	}
}

// ToggleMarkdownPreviewFull toggles full-pane Markdown preview (Ctrl+Alt+V).
func (u *UI) ToggleMarkdownPreviewFull() {
	if u.previewMode == PreviewFull {
		u.previewMode = PreviewOff
	} else {
		u.previewMode = PreviewFull
	}
}

func (u *UI) markdownOptionsForDoc(doc *buffer.Document) *markdown.Options {
	baseDir := ""
	if doc != nil && doc.Path != "" {
		baseDir = filepath.Dir(doc.Path)
	}
	if u.mdCache.opts != nil && u.mdCache.optsDir == baseDir {
		return u.mdCache.opts
	}
	opts := &markdown.Options{
		WrapCode: true,
		OnLink: func(dest string) {
			u.handleMarkdownLink(baseDir, dest)
		},
	}
	if baseDir != "" {
		opts.LoadImage = markdown.FileImages(baseDir)
	}
	u.mdCache.optsDir = baseDir
	u.mdCache.opts = opts
	return opts
}

func (u *UI) handleMarkdownLink(baseDir, dest string) {
	if dest == "" || strings.HasPrefix(dest, "#") {
		return
	}
	if ui.SafeToOpen(dest) {
		u.mdCache.pendingURL = dest
		return
	}
	if strings.Contains(dest, "://") || strings.ContainsAny(dest, "\\\x00") || baseDir == "" {
		return
	}
	cleanRel := dest
	if idx := strings.IndexByte(cleanRel, '#'); idx >= 0 {
		cleanRel = cleanRel[:idx]
	}
	if cleanRel == "" {
		return
	}
	resolved := cleanRel
	if !filepath.IsAbs(resolved) {
		resolved = filepath.Join(baseDir, filepath.FromSlash(cleanRel))
	}
	resolved = filepath.Clean(resolved)
	if st, err := os.Stat(resolved); err == nil && st.Mode().IsRegular() {
		_ = u.app.OpenFile(resolved)
	}
}

func (u *UI) syncMarkdownPreviewCache(doc *buffer.Document) (src string, chunks []string) {
	ver := doc.Buffer.Version()
	if u.mdCache.docID != doc.ID || (u.mdCache.src == "" && len(u.mdCache.chunks) == 0 && doc.Len() > 0) {
		u.mdCache.docID = doc.ID
		u.mdCache.version = ver
		u.mdCache.src = doc.Content()
		if len(u.mdCache.src) >= markdownVirtualizeThreshold {
			u.mdCache.chunks = splitMarkdownChunks(u.mdCache.src, markdownChunkTargetBytes)
		} else {
			u.mdCache.chunks = nil
		}
		u.mdCache.lastSync = time.Now()
		u.mdCache.listState = ui.ListState{}
	} else if ver != u.mdCache.version {
		if doc.Len() < markdownVirtualizeThreshold || time.Since(u.mdCache.lastSync) >= markdownLargeThrottleDelay {
			u.mdCache.version = ver
			u.mdCache.src = doc.Content()
			if len(u.mdCache.src) >= markdownVirtualizeThreshold {
				u.mdCache.chunks = splitMarkdownChunks(u.mdCache.src, markdownChunkTargetBytes)
			} else {
				u.mdCache.chunks = nil
			}
			u.mdCache.lastSync = time.Now()
		}
	}
	return u.mdCache.src, u.mdCache.chunks
}

func (u *UI) renderEditorWithPreview(c *ui.Context, t *ui.Theme, doc *buffer.Document) {
	switch u.previewMode {
	case PreviewSplit:
		if u.previewSplitPct <= 0 || u.previewSplitPct >= 100 {
			u.previewSplitPct = 50
		}
		ui.SplitPercent(c.Key("md-split-"+doc.ID), &u.previewSplitPct, func() {
			editor.View(c, doc.State).Fill()
		}, func() {
			u.renderMarkdownPane(c, t, doc)
		}).FillWidth().Grow(1)
	case PreviewFull:
		u.renderMarkdownPane(c, t, doc)
	default:
		editor.View(c, doc.State).FillWidth().Grow(1)
	}
}

func (u *UI) renderMarkdownPane(c *ui.Context, t *ui.Theme, doc *buffer.Document) {
	opts := u.markdownOptionsForDoc(doc)
	src, chunks := u.syncMarkdownPreviewCache(doc)

	if len(chunks) > 0 {
		ui.List(c.Key("md-list-"+doc.ID), &u.mdCache.listState, len(chunks), func(i int) {
			markdown.View(c, chunks[i], opts).FillWidth()
		}).FillWidth().Grow(1).Background(t.Background).Padding(12, 16).Gap(12)
	} else {
		ui.Scroll(c.Key("md-scroll-"+doc.ID)).FillWidth().Grow(1).Background(t.Background).Padding(12, 16).Children(func() {
			markdown.View(c, src, opts).FillWidth()
		})
	}

	if u.mdCache.pendingURL != "" {
		c.OpenURL(u.mdCache.pendingURL)
		u.mdCache.pendingURL = ""
	}
}

// splitMarkdownChunks partitions Markdown src into zero-copy slices around
// targetBytes boundaries, keeping fenced code blocks intact.
func splitMarkdownChunks(src string, targetBytes int) []string {
	if len(src) == 0 {
		return nil
	}
	if targetBytes <= 0 || len(src) <= targetBytes {
		return []string{src}
	}

	est := len(src)/targetBytes + 2
	chunks := make([]string, 0, est)

	chunkStart := 0
	pos := 0
	inFence := false
	var fenceChar byte
	fenceLen := 0

	for pos < len(src) {
		nlIdx := strings.IndexByte(src[pos:], '\n')
		var lineEnd, nextPos int
		if nlIdx >= 0 {
			lineEnd = pos + nlIdx
			nextPos = lineEnd + 1
		} else {
			lineEnd = len(src)
			nextPos = len(src)
		}
		line := src[pos:lineEnd]
		if len(line) > 0 && line[len(line)-1] == '\r' {
			line = line[:len(line)-1]
		}

		// Track CommonMark top-level fenced code blocks (<= 3 leading spaces).
		lead := 0
		for lead < len(line) && lead < 4 && line[lead] == ' ' {
			lead++
		}
		if lead <= 3 && lead < len(line) {
			ch := line[lead]
			if ch == '`' || ch == '~' {
				cnt := 0
				for lead+cnt < len(line) && line[lead+cnt] == ch {
					cnt++
				}
				if !inFence {
					if cnt >= 3 && (ch == '~' || !strings.ContainsRune(line[lead+cnt:], '`')) {
						inFence = true
						fenceChar = ch
						fenceLen = cnt
					}
				} else if ch == fenceChar && cnt >= fenceLen {
					rest := line[lead+cnt:]
					onlyWS := true
					for i := 0; i < len(rest); i++ {
						if rest[i] != ' ' && rest[i] != '\t' {
							onlyWS = false
							break
						}
					}
					if onlyWS {
						inFence = false
					}
				}
			}
		}

		if !inFence && nextPos-chunkStart >= targetBytes && nextPos < len(src) {
			isBlank := true
			for i := 0; i < len(line); i++ {
				if line[i] != ' ' && line[i] != '\t' {
					isBlank = false
					break
				}
			}
			nextStartsHeading := src[nextPos] == '#'
			if isBlank || nextStartsHeading {
				chunks = append(chunks, src[chunkStart:nextPos])
				chunkStart = nextPos
			}
		}
		pos = nextPos
	}

	if chunkStart < len(src) {
		chunks = append(chunks, src[chunkStart:])
	}
	return chunks
}
