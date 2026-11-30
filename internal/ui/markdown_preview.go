package ui

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gpad/internal/buffer"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
)

// PreviewMode controls how the active document and its preview are arranged.
type PreviewMode uint8

const (
	PreviewOff PreviewMode = iota
	PreviewSplit
	PreviewFull
)

// PreviewKind identifies which native or WebView renderer handles the active file.
type PreviewKind uint8

const (
	PreviewKindNone PreviewKind = iota
	PreviewKindMarkdown
	PreviewKindSVG
	PreviewKindHTML
	PreviewKindCSV
	PreviewKindJSON
)

const (
	markdownVirtualizeThreshold = 32 * 1024
	markdownChunkTargetBytes    = 4096
	markdownLargeThrottleDelay  = 120 * time.Millisecond
	htmlLiveSyncThrottleDelay   = 150 * time.Millisecond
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

type svgPreviewCache struct {
	docID   string
	version uint64
	svg     *ui.SVG
	errMsg  string
}

type htmlPreviewCache struct {
	docID         string
	version       uint64
	lastSync      time.Time
	loadedDocID   string
	loadedBaseURL string
	webView       *mygo.WebView
	initErr       string
	initDone      bool
}

type csvPreviewCache struct {
	docID     string
	version   uint64
	cols      []ui.TableColumn
	rows      [][]string
	listState ui.ListState
	errMsg    string
}

type jsonPreviewCache struct {
	docID   string
	version uint64
	state   *editor.State
	errMsg  string
}

func hasASCIIExt(name, ext string) bool {
	if len(name) < len(ext) {
		return false
	}
	tail := name[len(name)-len(ext):]
	for i := 0; i < len(ext); i++ {
		c := tail[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != ext[i] {
			return false
		}
	}
	return true
}

func previewKindForDoc(doc *buffer.Document) PreviewKind {
	if doc == nil {
		return PreviewKindNone
	}
	name := doc.Path
	if name == "" {
		name = doc.Title
	}
	switch {
	case hasASCIIExt(name, ".md"), hasASCIIExt(name, ".markdown"):
		return PreviewKindMarkdown
	case hasASCIIExt(name, ".svg"):
		return PreviewKindSVG
	case hasASCIIExt(name, ".html"), hasASCIIExt(name, ".htm"), hasASCIIExt(name, ".xhtml"):
		return PreviewKindHTML
	case hasASCIIExt(name, ".csv"), hasASCIIExt(name, ".tsv"):
		return PreviewKindCSV
	case hasASCIIExt(name, ".json"):
		return PreviewKindJSON
	default:
		return PreviewKindNone
	}
}

// CyclePreviewMode cycles preview between Off -> Split -> Full -> Off for supported files.
func (u *UI) CyclePreviewMode() {
	if previewKindForDoc(u.app.ActiveDocument()) == PreviewKindNone {
		u.previewMode = PreviewOff
		return
	}
	switch u.previewMode {
	case PreviewOff:
		u.previewMode = PreviewSplit
	case PreviewSplit:
		u.previewMode = PreviewFull
	default:
		u.previewMode = PreviewOff
	}
	if u.previewSplitPct <= 0 || u.previewSplitPct >= 100 {
		u.previewSplitPct = 50
	}
}

// ToggleMarkdownPreview toggles split-pane live preview (Ctrl+Shift+V) for supported files.
func (u *UI) ToggleMarkdownPreview() {
	if previewKindForDoc(u.app.ActiveDocument()) == PreviewKindNone {
		u.previewMode = PreviewOff
		return
	}
	if u.previewMode == PreviewSplit {
		u.previewMode = PreviewOff
	} else {
		u.previewMode = PreviewSplit
	}
	if u.previewSplitPct <= 0 || u.previewSplitPct >= 100 {
		u.previewSplitPct = 50
	}
}

// ToggleMarkdownPreviewFull toggles full-pane preview (Ctrl+Alt+V) for supported files.
func (u *UI) ToggleMarkdownPreviewFull() {
	if previewKindForDoc(u.app.ActiveDocument()) == PreviewKindNone {
		u.previewMode = PreviewOff
		return
	}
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
	kind := previewKindForDoc(doc)
	mode := u.previewMode
	if kind == PreviewKindNone {
		mode = PreviewOff
	}

	ui.Box(c.Key("editor-preview-host")).FillWidth().Grow(1).Children(func() {
		switch mode {
		case PreviewSplit:
			if u.previewSplitPct <= 0 || u.previewSplitPct >= 100 {
				u.previewSplitPct = 50
			}
			ui.SplitPercent(c.Key("md-split-"+doc.ID), &u.previewSplitPct, func() {
				editor.View(c, doc.State).Fill()
			}, func() {
				u.renderPreviewPane(c, t, doc, kind)
			}).Fill()
		case PreviewFull:
			u.renderPreviewPane(c, t, doc, kind)
		default:
			editor.View(c, doc.State).Fill()
		}

		if kind != PreviewKindNone {
			u.renderFloatingPreviewButton(c, t, mode)
		}
	})
}

func (u *UI) renderFloatingPreviewButton(c *ui.Context, t *ui.Theme, mode PreviewMode) {
	items := [3]struct {
		key   string
		label string
		tip   string
		icon  *ui.SVG
		mode  PreviewMode
	}{
		{"floating-preview-off", "Code", "Code Only", IconCode, PreviewOff},
		{"floating-preview-split", "Split", "Split Preview (Ctrl+Shift+V)", IconSplitPane, PreviewSplit},
		{"floating-preview-full", "Full", "Full Preview (Ctrl+Alt+V)", IconPreview, PreviewFull},
	}

	ui.Row(c.Key("floating-preview-switch")).
		Absolute().Top(8).Right(14).
		Height(24).Padding(2, 2).Radius(5).
		Border(1, t.Border).Background(t.Surface).
		Gap(2).AlignItems(ui.Center).
		Children(func() {
			for _, item := range items {
				it := item
				active := mode == it.mode
				btn := ui.ButtonBase(c.Key(it.key)).
					Size(22, 18).Radius(3).Center().FocusRing(false).
					Label(it.label).Tooltip(it.tip)
				if active {
					btn.Background(t.SurfacePressed)
				} else if btn.Hovered() {
					btn.Background(t.SurfaceHover)
				}
				btn.Children(func() {
					color := t.TextMuted
					if active {
						color = t.Accent
					}
					ui.Icon(c, it.icon).Size(13, 13).TextColor(color)
				})
				if btn.Clicked() {
					u.previewMode = it.mode
					if it.mode == PreviewSplit && (u.previewSplitPct <= 0 || u.previewSplitPct >= 100) {
						u.previewSplitPct = 50
					}
				}
			}
		})
}

func (u *UI) renderPreviewPane(c *ui.Context, t *ui.Theme, doc *buffer.Document, kind PreviewKind) {
	switch kind {
	case PreviewKindMarkdown:
		u.renderMarkdownPane(c, t, doc)
	case PreviewKindSVG:
		u.renderSVGPane(c, t, doc)
	case PreviewKindHTML:
		u.renderHTMLPane(c, t, doc)
	case PreviewKindCSV:
		u.renderCSVPane(c, t, doc)
	case PreviewKindJSON:
		u.renderJSONPane(c, t, doc)
	}
}

func (u *UI) renderMarkdownPane(c *ui.Context, t *ui.Theme, doc *buffer.Document) {
	opts := u.markdownOptionsForDoc(doc)
	src, chunks := u.syncMarkdownPreviewCache(doc)

	if len(chunks) > 0 {
		ui.List(c.Key("md-list-"+doc.ID), &u.mdCache.listState, len(chunks), func(i int) {
			markdown.View(c, chunks[i], opts).FillWidth()
		}).Fill().Background(t.Background).Padding(12, 16).Gap(12)
	} else {
		ui.Scroll(c.Key("md-scroll-"+doc.ID)).Fill().Background(t.Background).Padding(12, 16).Children(func() {
			markdown.View(c, src, opts).FillWidth()
		})
	}

	if u.mdCache.pendingURL != "" {
		c.OpenURL(u.mdCache.pendingURL)
		u.mdCache.pendingURL = ""
	}
}

func (u *UI) renderSVGPane(c *ui.Context, t *ui.Theme, doc *buffer.Document) {
	ver := doc.Buffer.Version()
	if u.svgCache.docID != doc.ID || u.svgCache.version != ver {
		u.svgCache.docID = doc.ID
		u.svgCache.version = ver
		parsed, err := ui.ParseSVG([]byte(doc.Content()))
		if err != nil {
			u.svgCache.svg = nil
			u.svgCache.errMsg = err.Error()
		} else {
			u.svgCache.svg = parsed
			u.svgCache.errMsg = ""
		}
	}

	ui.Scroll(c.Key("svg-scroll-"+doc.ID)).Fill().Background(t.Background).Padding(16, 16).Center().Children(func() {
		if u.svgCache.errMsg != "" {
			ui.Text(c, "SVG preview error: "+u.svgCache.errMsg).FontSize(12).TextColor(t.TextMuted)
			return
		}
		if u.svgCache.svg != nil {
			ui.Image(c, u.svgCache.svg).MaxWidth(512).MaxHeight(512)
		}
	})
}

func (u *UI) renderHTMLPane(c *ui.Context, t *ui.Theme, doc *buffer.Document) {
	if u.hostWin == nil {
		ui.Column(c).Fill().Background(t.Background).Center().Padding(16, 16).Children(func() {
			ui.Text(c, "HTML preview requires a native WebView window").FontSize(12).TextColor(t.TextMuted)
		})
		return
	}
	if !u.htmlCache.initDone {
		u.htmlCache.initDone = true
		win := u.hostWin
		// NewWebView reparents the GtkGLArea into a GtkOverlay on Linux, which must
		// happen on the main loop between frames rather than inside Render().
		win.Update(func() {
			if u.htmlCache.webView != nil || u.htmlCache.initErr != "" {
				return
			}
			wv, err := win.NewWebView(mygo.WebViewOptions{
				BackgroundColor: "light-dark(#ffffff, #1e1e1e)",
			})
			if err != nil {
				u.htmlCache.initErr = err.Error()
			} else {
				u.htmlCache.webView = wv
			}
		})
	}
	if u.htmlCache.initErr != "" {
		ui.Column(c).Fill().Background(t.Background).Center().Padding(16, 16).Children(func() {
			ui.Text(c, "HTML preview unavailable: "+u.htmlCache.initErr).FontSize(12).TextColor(t.TextMuted)
		})
		return
	}
	if u.htmlCache.webView == nil {
		ui.Column(c).Fill().Background(t.Background).Center().Padding(16, 16).Children(func() {
			ui.Text(c, "Initializing HTML preview...").FontSize(12).TextColor(t.TextMuted)
		})
		return
	}

	ver := doc.Buffer.Version()
	if u.htmlCache.docID != doc.ID || (u.htmlCache.version != ver && time.Since(u.htmlCache.lastSync) >= htmlLiveSyncThrottleDelay) {
		u.htmlCache.docID = doc.ID
		u.htmlCache.version = ver
		u.htmlCache.lastSync = time.Now()
		baseURL := ""
		if doc.Path != "" {
			baseURL = "file://" + filepath.ToSlash(filepath.Dir(doc.Path)) + "/"
		}
		src := doc.Content()
		wv := u.htmlCache.webView
		if u.htmlCache.loadedDocID != doc.ID || u.htmlCache.loadedBaseURL != baseURL {
			u.htmlCache.loadedDocID = doc.ID
			u.htmlCache.loadedBaseURL = baseURL
			wv.Page().LoadHTML(src, baseURL)
		} else {
			script := buildHTMLPatchScript(src)
			go func() {
				if _, err := wv.Page().Eval(script); err != nil {
					wv.Page().LoadHTML(src, baseURL)
				}
			}()
		}
	}

	ui.WebView(c.Key("html-webview-"+doc.ID), u.htmlCache.webView).Fill()
}

func buildHTMLPatchScript(html string) string {
	encoded, _ := json.Marshal(html)
	return "(function(){var d=new DOMParser().parseFromString(" + string(encoded) + ",'text/html');if(!d||!d.documentElement)return;if(document.head&&d.head)document.head.innerHTML=d.head.innerHTML;if(document.body&&d.body)document.body.innerHTML=d.body.innerHTML;})()"
}

func (u *UI) renderCSVPane(c *ui.Context, t *ui.Theme, doc *buffer.Document) {
	ver := doc.Buffer.Version()
	if u.csvCache.docID != doc.ID || u.csvCache.version != ver {
		u.csvCache.docID = doc.ID
		u.csvCache.version = ver
		u.csvCache.listState = ui.ListState{}
		r := csv.NewReader(strings.NewReader(doc.Content()))
		name := doc.Path
		if name == "" {
			name = doc.Title
		}
		if hasASCIIExt(name, ".tsv") {
			r.Comma = '\t'
		}
		r.FieldsPerRecord = -1
		records, err := r.ReadAll()
		if err != nil {
			u.csvCache.cols = nil
			u.csvCache.rows = nil
			u.csvCache.errMsg = err.Error()
		} else if len(records) == 0 {
			u.csvCache.cols = nil
			u.csvCache.rows = nil
			u.csvCache.errMsg = ""
		} else {
			cols := make([]ui.TableColumn, len(records[0]))
			for i, h := range records[0] {
				title := h
				if title == "" {
					title = fmt.Sprintf("Col %d", i+1)
				}
				cols[i] = ui.TableColumn{Title: title, ID: fmt.Sprintf("c%d", i), MinWidth: 80}
			}
			u.csvCache.cols = cols
			u.csvCache.rows = records[1:]
			u.csvCache.errMsg = ""
		}
	}

	if u.csvCache.errMsg != "" {
		ui.Column(c).Fill().Background(t.Background).Center().Padding(16, 16).Children(func() {
			ui.Text(c, "CSV preview error: "+u.csvCache.errMsg).FontSize(12).TextColor(t.TextMuted)
		})
		return
	}
	if len(u.csvCache.cols) == 0 {
		ui.Column(c).Fill().Background(t.Background).Center().Padding(16, 16).Children(func() {
			ui.Text(c, "Empty table").FontSize(12).TextColor(t.TextMuted)
		})
		return
	}

	rows := u.csvCache.rows
	ui.Table(c.Key("csv-table-"+doc.ID), &u.csvCache.listState, u.csvCache.cols, len(rows), func(row, col int) {
		if row >= 0 && row < len(rows) && col >= 0 && col < len(rows[row]) {
			ui.Text(c, rows[row][col]).SingleLine().Ellipsis("…").FontSize(12).TextColor(t.Text)
		}
	}).Fill().Background(t.Background)
}

func (u *UI) renderJSONPane(c *ui.Context, t *ui.Theme, doc *buffer.Document) {
	ver := doc.Buffer.Version()
	if u.jsonCache.docID != doc.ID || u.jsonCache.version != ver {
		u.jsonCache.docID = doc.ID
		u.jsonCache.version = ver
		var out bytes.Buffer
		if err := json.Indent(&out, []byte(doc.Content()), "", "  "); err != nil {
			u.jsonCache.state = nil
			u.jsonCache.errMsg = err.Error()
		} else {
			buf := editor.NewBuffer(out.String())
			if lang := editor.LanguageFor("preview.json"); lang != nil {
				buf.SetLanguage(lang)
			}
			u.jsonCache.state = &editor.State{
				Buffer:     buf,
				ReadOnly:   true,
				TopPadding: 4,
			}
			u.jsonCache.errMsg = ""
		}
	}

	if u.jsonCache.errMsg != "" {
		ui.Column(c).Fill().Background(t.Background).Center().Padding(16, 16).Children(func() {
			ui.Text(c, "JSON preview error: "+u.jsonCache.errMsg).FontSize(12).TextColor(t.TextMuted)
		})
		return
	}
	if u.jsonCache.state != nil {
		editor.View(c, u.jsonCache.state).Fill()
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
