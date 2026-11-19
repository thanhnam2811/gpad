package buffer

import (
	"io"
	"os"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo/ui/editor"
)

// Document wraps an editor.Buffer with document-level metadata and metrics.
type Document struct {
	mu                   sync.RWMutex
	ID                   string
	Path                 string
	Title                string
	Buffer               *editor.Buffer
	State                *editor.State
	Encoding             string
	CRLF                 bool
	Dirty                bool
	LastSavedVersion     uint64
	metaVersion          uint64
	lastSavedMetaVersion uint64
	AppliedSettingsVer   uint64
	diskModTimeNano      int64
	diskSize             int64
	externalChanged      atomic.Bool
	Loading              bool
	hasLoadingCRLF       bool
	LoadingSize          int64
	ReadyCh              chan struct{}
	LoadError            error
	caretLine            int
	caretCol             int
}

// NewDocument creates a new Document instance from raw content.
func NewDocument(id, title, content string, path string) *Document {
	crlf := strings.Contains(content, "\r\n")
	buf := editor.NewBuffer(content)
	if path != "" {
		if lang := editor.LanguageFor(path); lang != nil {
			buf.SetLanguage(lang)
		}
	}

	st := &editor.State{
		Buffer:     buf,
		TopPadding: 4,
	}

	doc := &Document{
		ID:               id,
		Path:             path,
		Title:            title,
		Buffer:           buf,
		State:            st,
		Encoding:         "UTF-8",
		CRLF:             crlf,
		Dirty:            false,
		LastSavedVersion: buf.Version(),
		Loading:          false,
	}
	return doc
}

// SetBufferReady atomically updates the document with the loaded buffer and state.
func (d *Document) SetBufferReady(buf *editor.Buffer, st *editor.State) {
	d.mu.Lock()
	if !d.Loading && d.ReadyCh != nil {
		d.mu.Unlock()
		return
	}
	d.Buffer = buf
	if st != nil && st.TopPadding == 0 {
		st.TopPadding = 4
	}
	d.State = st
	if st != nil {
		pos := st.CursorPos()
		d.caretLine, d.caretCol = pos.Line+1, pos.Col+1
	}
	if buf != nil {
		if d.hasLoadingCRLF {
			ending := "\n"
			if d.CRLF {
				ending = "\r\n"
			}
			buf.SetLineEnding(ending)
		} else {
			d.CRLF = buf.LineEnding() == "\r\n"
		}
		d.LastSavedVersion = buf.Version()
	}
	d.hasLoadingCRLF = false
	d.Loading = false
	if d.ReadyCh != nil {
		close(d.ReadyCh)
	}
	d.mu.Unlock()
}

// InitLoadingSession initializes session metadata before the load worker starts.
func (d *Document) InitLoadingSession(line, col int, crlf, hasCRLF bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.caretLine, d.caretCol = line, col
	d.CRLF, d.hasLoadingCRLF = crlf, hasCRLF
}

// SessionCRLF reports the line ending and whether it is known.
func (d *Document) SessionCRLF() (crlf, known bool) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.CRLF, !d.Loading || d.hasLoadingCRLF
}

// IsLoading returns whether the document is still being loaded asynchronously.
func (d *Document) IsLoading() bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.Loading
}

// IsDirty returns true if document has unsaved modifications.
func (d *Document) IsDirty() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.Dirty {
		return true
	}
	if d.Buffer == nil {
		return false
	}
	return d.Buffer.Modified()
}

// SetDirty manually sets the dirty flag (e.g. when restoring an unsaved draft).
func (d *Document) SetDirty(dirty bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.Dirty = dirty
}

// CheckModified detects if the buffer version or line-ending metadata changed since last check.
func (d *Document) CheckModified() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	changed := false
	if d.Buffer != nil {
		v := d.Buffer.Version()
		if v != d.LastSavedVersion {
			d.LastSavedVersion = v
			d.Dirty = true
			changed = true
		}
	}
	if d.metaVersion != d.lastSavedMetaVersion {
		d.lastSavedMetaVersion = d.metaVersion
		changed = true
	}
	return changed
}

// MarkSaved resets the modified flag and syncs version.
func (d *Document) MarkSaved() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.Dirty = false
	d.lastSavedMetaVersion = d.metaVersion
	if d.Buffer != nil {
		d.Buffer.MarkSaved()
		d.LastSavedVersion = d.Buffer.Version()
	}
}

// InitCRLF configures the document's line ending without marking it dirty
// (used when initializing new tabs from defaults or restoring sessions).
func (d *Document) InitCRLF(crlf bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.CRLF = crlf
	if d.Buffer != nil {
		if crlf {
			d.Buffer.SetLineEnding("\r\n")
		} else {
			d.Buffer.SetLineEnding("\n")
		}
	}
}

// SetCRLF switches the document's line ending and marks it dirty if changed.
func (d *Document) SetCRLF(crlf bool) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	changed := d.CRLF != crlf
	d.CRLF = crlf
	if d.Buffer != nil {
		if crlf {
			d.Buffer.SetLineEnding("\r\n")
		} else {
			d.Buffer.SetLineEnding("\n")
		}
	}
	if changed {
		d.Dirty = true
		d.metaVersion++
	}
	return changed
}

// WriteSerialized streams the document text with its configured line ending (\n or \r\n).
func (d *Document) WriteSerialized(w io.Writer) (int64, error) {
	d.mu.Lock()
	buf := d.Buffer
	crlf := d.CRLF
	d.mu.Unlock()
	if buf == nil {
		return 0, nil
	}
	if crlf && buf.LineEnding() != "\r\n" {
		buf.SetLineEnding("\r\n")
	} else if !crlf && buf.LineEnding() != "\n" {
		buf.SetLineEnding("\n")
	}
	return buf.WriteTo(w)
}

// SerializedString returns the full document text including its configured line ending.
func (d *Document) SerializedString() string {
	d.mu.Lock()
	buf := d.Buffer
	crlf := d.CRLF
	d.mu.Unlock()
	if buf == nil {
		return ""
	}
	if !crlf {
		return buf.String()
	}
	var b strings.Builder
	b.Grow(buf.Len() + buf.LineCount())
	_, _ = d.WriteSerialized(&b)
	return b.String()
}

// ApplySaveTransforms optionally trims trailing horizontal whitespace and ensures
// a final newline in a single undoable transaction before saving.
func (d *Document) ApplySaveTransforms(trimTrailing, ensureFinalNewline bool) {
	if (!trimTrailing && !ensureFinalNewline) || d == nil {
		return
	}
	d.mu.Lock()
	buf := d.Buffer
	loading := d.Loading
	d.mu.Unlock()
	if buf == nil || loading {
		return
	}
	snap := buf.Snapshot()
	var edits []editor.Edit
	if trimTrailing {
		n := snap.LineCount()
		for i := 0; i < n; i++ {
			line := snap.Line(i)
			trimmedLen := len(line)
			for trimmedLen > 0 && (line[trimmedLen-1] == ' ' || line[trimmedLen-1] == '\t') {
				trimmedLen--
			}
			if trimmedLen < len(line) {
				start := snap.LineStart(i) + trimmedLen
				end := snap.LineEnd(i)
				edits = append(edits, editor.Edit{Start: start, End: end, Text: ""})
			}
		}
	}
	if ensureFinalNewline && snap.Len() > 0 {
		if snap.Slice(snap.Len()-1, snap.Len()) != "\n" {
			edits = append(edits, editor.Edit{Start: snap.Len(), End: snap.Len(), Text: "\n"})
		}
	}
	if len(edits) > 0 {
		buf.Edit(edits...)
		d.CheckModified()
	}
}

// Content returns the full text content of the document.
func (d *Document) Content() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.Buffer == nil {
		return ""
	}
	return d.Buffer.String()
}

// Len returns the byte length of the document text.
func (d *Document) Len() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.Buffer == nil {
		return 0
	}
	return d.Buffer.Len()
}

// LineCount returns total number of lines.
func (d *Document) LineCount() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.Buffer == nil {
		return 0
	}
	return d.Buffer.LineCount()
}

// LineEndingDesc returns "CRLF" or "LF".
func (d *Document) LineEndingDesc() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.CRLF {
		return "CRLF"
	}
	return "LF"
}

// CaretPosition returns current line and column (1-indexed) of primary caret.
// Call on the UI thread: editor.State belongs to that thread. Also caches
// the position for background session persistence.
func (d *Document) CaretPosition() (line, col int) {
	d.mu.RLock()
	st := d.State
	buf := d.Buffer
	d.mu.RUnlock()

	if st == nil || buf == nil {
		return 1, 1
	}
	pos := st.CursorPos()
	d.mu.Lock()
	d.caretLine, d.caretCol = pos.Line+1, pos.Col+1
	d.mu.Unlock()
	return pos.Line + 1, pos.Col + 1
}

// SetLoadError publishes a terminal load failure and releases readiness waiters.
func (d *Document) SetLoadError(err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.Loading {
		return
	}
	d.LoadError = err
	d.Loading = false
	if d.ReadyCh != nil {
		close(d.ReadyCh)
	}
}

func (d *Document) LoadingError() error {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.LoadError
}

// CachedCaretPosition is safe for autosave; it never touches editor.State.
func (d *Document) CachedCaretPosition() (int, int) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return max(1, d.caretLine), max(1, d.caretCol)
}

// RecordDiskStat snapshots file mtime/size and clears any external-change alert.
func (d *Document) RecordDiskStat(fi os.FileInfo) {
	if d == nil || fi == nil {
		return
	}
	d.mu.Lock()
	d.diskModTimeNano = fi.ModTime().UnixNano()
	d.diskSize = fi.Size()
	d.mu.Unlock()
	d.externalChanged.Store(false)
}

// DiskStat returns the last recorded disk mtime (UnixNano) and byte size.
func (d *Document) DiskStat() (modTimeNano int64, size int64, ok bool) {
	if d == nil {
		return 0, 0, false
	}
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.diskModTimeNano, d.diskSize, d.diskModTimeNano != 0
}

// HasExternalChange reports whether background polling saw an on-disk edit (PERF-023).
func (d *Document) HasExternalChange() bool {
	if d == nil {
		return false
	}
	return d.externalChanged.Load()
}

// MarkExternalChangeIfStatMatches sets the external-change flag only if the
// recorded stat matches expectedMod/expectedSize, avoiding races with concurrent saves.
func (d *Document) MarkExternalChangeIfStatMatches(expectedMod, expectedSize int64) {
	if d == nil {
		return
	}
	d.mu.RLock()
	same := d.diskModTimeNano == expectedMod && d.diskSize == expectedSize
	d.mu.RUnlock()
	if same {
		d.externalChanged.Store(true)
	}
}

// AcknowledgeExternalChange dismisses the external-change alert and updates the
// baseline stat from disk so it will only re-trigger on further edits.
func (d *Document) AcknowledgeExternalChange() {
	if d == nil {
		return
	}
	d.mu.RLock()
	path := d.Path
	d.mu.RUnlock()
	if path != "" {
		if fi, err := os.Stat(path); err == nil {
			d.RecordDiskStat(fi)
			return
		}
	}
	d.externalChanged.Store(false)
}
