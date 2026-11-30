package ui

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func detectPreviewKindAlloc(name string) uint8 {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".markdown":
		return 1
	case ".svg":
		return 2
	case ".html", ".htm":
		return 3
	default:
		return 0
	}
}

func detectPreviewKindZeroAlloc(name string) uint8 {
	switch {
	case hasASCIIExt(name, ".md"), hasASCIIExt(name, ".markdown"):
		return 1
	case hasASCIIExt(name, ".svg"):
		return 2
	case hasASCIIExt(name, ".html"), hasASCIIExt(name, ".htm"):
		return 3
	default:
		return 0
	}
}

func BenchmarkPreviewKind_LowerExt(b *testing.B) {
	names := []string{"README.md", "notes.txt", "icon.SVG", "index.HTML", "main.go", "doc.markdown"}
	b.ResetTimer()
	var sink uint8
	for i := 0; i < b.N; i++ {
		sink ^= detectPreviewKindAlloc(names[i%len(names)])
	}
	_ = sink
}

func BenchmarkPreviewKind_ZeroAlloc(b *testing.B) {
	names := []string{"README.md", "notes.txt", "icon.SVG", "index.HTML", "main.go", "doc.markdown"}
	b.ResetTimer()
	var sink uint8
	for i := 0; i < b.N; i++ {
		sink ^= detectPreviewKindZeroAlloc(names[i%len(names)])
	}
	_ = sink
}

const benchSampleSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 128"><rect x="8" y="8" width="112" height="112" rx="24" fill="#192633"/><path d="M36 64h56M64 36v56" stroke="#38c9e8" stroke-width="10" stroke-linecap="round"/></svg>`

func BenchmarkPreviewSVG_Uncached(b *testing.B) {
	svgBytes := []byte(benchSampleSVG)
	tester := ui.NewTester(func(c *ui.Context) {
		parsed, _ := ui.ParseSVG(svgBytes)
		ui.Scroll(c.Key("bench-svg-uncached")).Fill().Center().Children(func() {
			if parsed != nil {
				ui.Image(c, parsed).Size(256, 256)
			}
		})
	}, 960, 680)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tester.Frame()
	}
}

func BenchmarkPreviewSVG_Cached(b *testing.B) {
	parsed, err := ui.ParseSVG([]byte(benchSampleSVG))
	if err != nil {
		b.Fatal(err)
	}
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Scroll(c.Key("bench-svg-cached")).Fill().Center().Children(func() {
			ui.Image(c, parsed).Size(256, 256)
		})
	}, 960, 680)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tester.Frame()
	}
}

func BenchmarkPreviewWebView_BoxBaseline(b *testing.B) {
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Box(c.Key("bench-box-base")).Fill().Children(func() {
			ui.Box(c).Fill()
			ui.ButtonBase(c.Key("bench-fab-base")).Absolute().Top(8).Right(14).Height(22).Padding(2, 8).Children(func() {
				ui.Text(c, "Preview")
			})
		})
	}, 960, 680)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tester.Frame()
	}
}

func BenchmarkPreviewWebView_HolePlacement(b *testing.B) {
	wv := &mygo.WebView{}
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Box(c.Key("bench-wv-host")).Fill().Children(func() {
			ui.WebView(c, wv).Fill()
			ui.ButtonBase(c.Key("bench-fab-wv")).Absolute().Top(8).Right(14).Height(22).Padding(2, 8).Children(func() {
				ui.Text(c, "Preview")
			})
		})
	}, 960, 680)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tester.Frame()
	}
}

func buildBenchCSV(rows int) string {
	var b strings.Builder
	b.WriteString("id,name,role,region,latency_ms,status\n")
	for i := 0; i < rows; i++ {
		fmt.Fprintf(&b, "%d,worker-%d,node,ap-southeast-1,%d,ok\n", i, i, (i*7)%120)
	}
	return b.String()
}

func BenchmarkPreviewCSV_Uncached(b *testing.B) {
	src := buildBenchCSV(500)
	var ls ui.ListState
	tester := ui.NewTester(func(c *ui.Context) {
		r := csv.NewReader(strings.NewReader(src))
		records, _ := r.ReadAll()
		var cols []ui.TableColumn
		var rows [][]string
		if len(records) > 0 {
			for i, h := range records[0] {
				cols = append(cols, ui.TableColumn{Title: h, ID: fmt.Sprintf("c%d", i), MinWidth: 80})
			}
			rows = records[1:]
		}
		ui.Table(c.Key("bench-csv-uncached"), &ls, cols, len(rows), func(row, col int) {
			if row < len(rows) && col < len(rows[row]) {
				ui.Text(c, rows[row][col]).SingleLine()
			}
		}).Fill()
	}, 960, 680)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tester.Frame()
	}
}

func BenchmarkPreviewCSV_Cached(b *testing.B) {
	src := buildBenchCSV(500)
	records, err := csv.NewReader(strings.NewReader(src)).ReadAll()
	if err != nil {
		b.Fatal(err)
	}
	cols := make([]ui.TableColumn, len(records[0]))
	for i, h := range records[0] {
		cols[i] = ui.TableColumn{Title: h, ID: fmt.Sprintf("c%d", i), MinWidth: 80}
	}
	rows := records[1:]
	var ls ui.ListState
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Table(c.Key("bench-csv-cached"), &ls, cols, len(rows), func(row, col int) {
			if row < len(rows) && col < len(rows[row]) {
				ui.Text(c, rows[row][col]).SingleLine()
			}
		}).Fill()
	}, 960, 680)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tester.Frame()
	}
}

func buildBenchJSON(items int) []byte {
	var b bytes.Buffer
	b.WriteByte('[')
	for i := 0; i < items; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `{"id":%d,"name":"item-%d","active":true,"tags":["go","ui","gpad"]}`, i, i)
	}
	b.WriteByte(']')
	return b.Bytes()
}

func BenchmarkPreviewJSON_Uncached(b *testing.B) {
	raw := buildBenchJSON(400)
	lang := editor.LanguageFor("preview.json")
	st := &editor.State{ReadOnly: true}
	tester := ui.NewTester(func(c *ui.Context) {
		var out bytes.Buffer
		_ = json.Indent(&out, raw, "", "  ")
		buf := editor.NewBuffer(out.String())
		if lang != nil {
			buf.SetLanguage(lang)
		}
		st.Buffer = buf
		editor.View(c, st).Fill()
	}, 960, 680)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tester.Frame()
	}
}

func BenchmarkPreviewJSON_Cached(b *testing.B) {
	raw := buildBenchJSON(400)
	var out bytes.Buffer
	if err := json.Indent(&out, raw, "", "  "); err != nil {
		b.Fatal(err)
	}
	buf := editor.NewBuffer(out.String())
	if lang := editor.LanguageFor("preview.json"); lang != nil {
		buf.SetLanguage(lang)
	}
	st := &editor.State{Buffer: buf, ReadOnly: true}
	tester := ui.NewTester(func(c *ui.Context) {
		editor.View(c, st).Fill()
	}, 960, 680)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tester.Frame()
	}
}

func BenchmarkPreviewHTML_PatchScriptStrconvQuote(b *testing.B) {
	html := strings.Repeat("<div class=\"row\"><span>Hello Gopad++</span></div>\n", 300)
	b.ResetTimer()
	var sink int
	for i := 0; i < b.N; i++ {
		s := "(function(){var d=new DOMParser().parseFromString(" + strconv.Quote(html) + ",'text/html');document.head.innerHTML=d.head.innerHTML;document.body.innerHTML=d.body.innerHTML;})()"
		sink += len(s)
	}
	_ = sink
}

func BenchmarkPreviewHTML_PatchScriptJSONMarshal(b *testing.B) {
	html := strings.Repeat("<div class=\"row\"><span>Hello Gopad++</span></div>\n", 300)
	b.ResetTimer()
	var sink int
	for i := 0; i < b.N; i++ {
		q, _ := json.Marshal(html)
		s := "(function(){var d=new DOMParser().parseFromString(" + string(q) + ",'text/html');document.head.innerHTML=d.head.innerHTML;document.body.innerHTML=d.body.innerHTML;})()"
		sink += len(s)
	}
	_ = sink
}
