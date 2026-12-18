package packet

import (
	"encoding/xml"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/xmengnet/go-mermaid/internal/svgtest"
	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

type svgRect struct {
	x, y, w, h   float64
	class        string
	start, end   int
	hasStartEnd  bool
	fill, stroke string
}

type svgText struct {
	x, y, size      float64
	anchor, class   string
	family, content string
	bold            bool
}

type svgInspect struct {
	minX, minY, w, h float64
	rects            []svgRect
	texts            []svgText
	rows             []string
}

func atof(t *testing.T, s string) float64 {
	t.Helper()
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		t.Fatalf("parse number %q: %v", s, err)
	}
	return v
}

func inspectSVG(t *testing.T, svg string) *svgInspect {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(svg))
	out := &svgInspect{}
	curText := -1
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("decode SVG: %v\n%s", err, svg)
		}
		switch e := tok.(type) {
		case xml.StartElement:
			attrs := make(map[string]string, len(e.Attr))
			for _, a := range e.Attr {
				attrs[a.Name.Local] = a.Value
			}
			switch e.Name.Local {
			case "svg":
				f := strings.Fields(attrs["viewBox"])
				if len(f) != 4 {
					t.Fatalf("viewBox = %q", attrs["viewBox"])
				}
				out.minX, out.minY = atof(t, f[0]), atof(t, f[1])
				out.w, out.h = atof(t, f[2]), atof(t, f[3])
			case "g":
				if _, ok := attrs["data-row"]; ok {
					out.rows = append(out.rows, attrs["data-row"])
				}
			case "rect":
				r := svgRect{
					x: atof(t, attrs["x"]), y: atof(t, attrs["y"]),
					w: atof(t, attrs["width"]), h: atof(t, attrs["height"]),
					class: attrs["class"], fill: attrs["fill"], stroke: attrs["stroke"],
				}
				if s, ok := attrs["data-start"]; ok {
					r.start, _ = strconv.Atoi(s)
				}
				if s, ok := attrs["data-end"]; ok {
					r.end, _ = strconv.Atoi(s)
				}
				out.rects = append(out.rects, r)
			case "text":
				tx := svgText{
					x: atof(t, attrs["x"]), y: atof(t, attrs["y"]),
					size: atof(t, attrs["font-size"]), anchor: attrs["text-anchor"],
					class: attrs["class"], family: attrs["font-family"],
					bold: attrs["font-weight"] != "" && attrs["font-weight"] != "normal",
				}
				out.texts = append(out.texts, tx)
				curText = len(out.texts) - 1
			}
		case xml.CharData:
			if curText >= 0 {
				out.texts[curText].content += string(e)
			}
		case xml.EndElement:
			if e.Name.Local == "text" {
				curText = -1
			}
		}
	}
	return out
}

func checkInside(t *testing.T, info *svgInspect) {
	t.Helper()
	const tol = 1.0
	right, bottom := info.minX+info.w, info.minY+info.h
	for _, r := range info.rects {
		if r.x < info.minX-tol || r.x+r.w > right+tol || r.y < info.minY-tol || r.y+r.h > bottom+tol {
			t.Errorf("rect (%.1f,%.1f %.1fx%.1f) outside viewBox [%.1f..%.1f]x[%.1f..%.1f]",
				r.x, r.y, r.w, r.h, info.minX, right, info.minY, bottom)
		}
	}
	for _, tx := range info.texts {
		st := text.Style{Family: tx.family, Size: tx.size, Bold: tx.bold}
		w := text.Measure(tx.content, st)
		left, r := tx.x-w/2, tx.x+w/2
		switch tx.anchor {
		case "start":
			left, r = tx.x, tx.x+w
		case "end":
			left, r = tx.x-w, tx.x
		}
		top, bot := tx.y-tx.size*0.8, tx.y+tx.size*0.3
		if left < info.minX-tol || r > right+tol || top < info.minY-tol || bot > bottom+tol {
			t.Errorf("text %q at (%.1f,%.1f) bounds [%.1f..%.1f]x[%.1f..%.1f] outside viewBox [%.1f..%.1f]x[%.1f..%.1f]",
				tx.content, tx.x, tx.y, left, r, top, bot, info.minX, right, info.minY, bottom)
		}
	}
}

func mustRender(t *testing.T, d *Diagram, th render.Theme) (string, *svgInspect) {
	t.Helper()
	svg, err := Render(d, th)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("svgtest.Parse: %v\n%s", err, svg)
	}
	info := inspectSVG(t, svg)
	checkInside(t, info)
	return svg, info
}

func hasClass(class, want string) bool {
	for _, f := range strings.Fields(class) {
		if f == want {
			return true
		}
	}
	return false
}

func textsWithClass(info *svgInspect, class string) []svgText {
	var out []svgText
	for _, tx := range info.texts {
		if hasClass(tx.class, class) {
			out = append(out, tx)
		}
	}
	return out
}

func rectsWithClass(info *svgInspect, class string) []svgRect {
	var out []svgRect
	for _, r := range info.rects {
		if hasClass(r.class, class) {
			out = append(out, r)
		}
	}
	return out
}

func labelsOf(info *svgInspect) []string {
	var out []string
	for _, tx := range info.texts {
		if hasClass(tx.class, "packetLabel") {
			out = append(out, tx.content)
		}
	}
	return out
}

func containsString(list []string, want string) bool {
	for _, s := range list {
		if strings.Contains(s, want) {
			return true
		}
	}
	return false
}

func TestRender_BasicLayout(t *testing.T) {
	d := mustParse(t, "packet\n0-7: \"foo\"\n8-15: \"bar\"\n")
	svg, info := mustRender(t, d, render.DefaultTheme(false))

	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("svgtest.Parse: %v", err)
	}
	rects := rectsWithClass(info, "packetBlock")
	if len(rects) != 2 {
		t.Fatalf("blocks = %d, want 2", len(rects))
	}
	// 与上游 renderer.spec.ts 相同的几何：bitWidth=32、paddingX=5。
	if rects[0].x != 1 || rects[0].w != 251 || rects[1].x != 257 || rects[1].w != 251 {
		t.Errorf("blocks = %+v, %+v", rects[0], rects[1])
	}
	if labels := labelsOf(info); !containsString(labels, "foo") || !containsString(labels, "bar") {
		t.Errorf("labels = %v", labels)
	}
	// 位号：0、7 在块上方；块内居中标签。
	bits := textsWithClass(info, "packetByte")
	var bitTexts []string
	for _, b := range bits {
		bitTexts = append(bitTexts, b.content)
	}
	for _, want := range []string{"0", "7", "8", "15"} {
		if !containsString(bitTexts, want) {
			t.Errorf("bit numbers %v missing %q", bitTexts, want)
		}
	}
	if len(bitTexts) != 4 {
		t.Errorf("bit number count = %d, want 4 (%v)", len(bitTexts), bitTexts)
	}
	for _, tx := range textsWithClass(info, "packetLabel") {
		if tx.anchor != "middle" {
			t.Errorf("label anchor = %q, want middle", tx.anchor)
		}
	}
}

func TestRender_TitleAndThemes(t *testing.T) {
	for _, dark := range []bool{false, true} {
		d := mustParse(t, "packet\ntitle TCP header\n+16: \"Source Port\"\n+16: \"Destination Port\"\n")
		svg, info := mustRender(t, d, render.DefaultTheme(dark))
		titles := textsWithClass(info, "packetTitle")
		if len(titles) != 1 || titles[0].content != "TCP header" {
			t.Errorf("dark=%v: titles = %+v\n%s", dark, titles, svg)
		}
		if !containsString(labelsOf(info), "Source Port") {
			t.Errorf("dark=%v: missing label", dark)
		}
	}
}

func TestRender_RowSplitting(t *testing.T) {
	d := mustParse(t, "packet\n0-10: \"test\"\n11-90: \"multiple\"\n")
	_, info := mustRender(t, d, render.DefaultTheme(false))
	if len(info.rows) != 3 {
		t.Fatalf("rows = %v, want 3", info.rows)
	}
	if got := len(rectsWithClass(info, "packetBlock")); got != 4 {
		t.Errorf("blocks = %d, want 4", got)
	}
	// 三行应该逐行往下排，且每行的第一个块都在第一列。
	var ys []float64
	for _, r := range rectsWithClass(info, "packetBlock") {
		found := false
		for _, y := range ys {
			if math.Abs(y-r.y) < 0.01 {
				found = true
			}
		}
		if !found {
			ys = append(ys, r.y)
		}
	}
	sort.Float64s(ys)
	if len(ys) != 3 {
		t.Fatalf("unique row y = %v", ys)
	}
	if !(ys[1] > ys[0] && ys[2] > ys[1]) {
		t.Errorf("rows should increase downward: %v", ys)
	}
}

func TestRender_BitOrderDescendingMirrorsRows(t *testing.T) {
	readBits := func(d *Diagram, th render.Theme) []int {
		_, info := mustRender(t, d, th)
		type pair struct {
			x int
			v int
		}
		var ps []pair
		for _, tx := range textsWithClass(info, "packetByte") {
			v, err := strconv.Atoi(tx.content)
			if err != nil {
				t.Fatalf("bit text %q: %v", tx.content, err)
			}
			ps = append(ps, pair{int(math.Round(tx.x * 100)), v})
		}
		sort.Slice(ps, func(i, j int) bool { return ps[i].x < ps[j].x })
		out := make([]int, len(ps))
		for i, p := range ps {
			out[i] = p.v
		}
		return out
	}

	asc := &Diagram{
		Config: Config{BitsPerRow: 16},
		Words: []Word{{
			{Start: 0, End: 7, Bits: 8, Label: "DATA"},
			{Start: 8, End: 11, Bits: 4, Label: "TYPE"},
			{Start: 12, End: 12, Bits: 1, Label: "EN"},
			{Start: 13, End: 15, Bits: 3, Label: "RESERVED"},
		}},
	}
	desc := &Diagram{
		Config: Config{BitsPerRow: 16, BitOrder: "descending"},
		Words:  asc.Words,
	}
	th := render.DefaultTheme(false)
	ascBits := readBits(asc, th)
	descBits := readBits(desc, th)
	wantAsc := []int{0, 7, 8, 11, 12, 13, 15}
	wantDesc := []int{15, 13, 12, 11, 8, 7, 0}
	if !equalInts(ascBits, wantAsc) {
		t.Errorf("ascending bit numbers = %v, want %v", ascBits, wantAsc)
	}
	if !equalInts(descBits, wantDesc) {
		t.Errorf("descending bit numbers = %v, want %v", descBits, wantDesc)
	}

	// 字段块在 descending 下左右镜像：按 x 排序后，宽度序列应互为倒序。
	_, ascInfo := mustRender(t, asc, th)
	_, descInfo := mustRender(t, desc, th)
	widths := func(info *svgInspect) []float64 {
		var blocks []svgRect
		for _, r := range rectsWithClass(info, "packetBlock") {
			blocks = append(blocks, r)
		}
		sort.Slice(blocks, func(i, j int) bool { return blocks[i].x < blocks[j].x })
		out := make([]float64, len(blocks))
		for i, b := range blocks {
			out[i] = b.w
		}
		return out
	}
	aw, dw := widths(ascInfo), widths(descInfo)
	if len(aw) != len(dw) {
		t.Fatalf("blocks: ascending %d, descending %d", len(aw), len(dw))
	}
	for i := range aw {
		if math.Abs(aw[i]-dw[len(dw)-1-i]) > 0.01 {
			t.Errorf("width[%d]: ascending %.2f, descending %.2f", i, aw[i], dw[len(dw)-1-i])
		}
	}
}

func TestRender_DescendingPartialRowFlushRight(t *testing.T) {
	d := mustParse(t, "packet\n0-7: \"foo\"\n")
	d.Config.BitOrder = "descending"
	_, info := mustRender(t, d, render.DefaultTheme(false))
	// 32 位一行只填 8 位：mirror 后从第 24 列开始。
	rects := rectsWithClass(info, "packetBlock")
	if len(rects) != 1 {
		t.Fatalf("blocks = %d", len(rects))
	}
	if want := 24*32 + 1.0; rects[0].x != want {
		t.Errorf("x = %.2f, want %.2f", rects[0].x, want)
	}
	if rects[0].w != 251 {
		t.Errorf("w = %.2f, want 251", rects[0].w)
	}
}

func TestRender_HideBits(t *testing.T) {
	d := mustParse(t, "packet\n0-7: \"foo\"\n8-15: \"bar\"\n")
	d.Config.HideBits = true
	_, info := mustRender(t, d, render.DefaultTheme(false))
	if got := len(textsWithClass(info, "packetByte")); got != 0 {
		t.Errorf("bit numbers = %d, want 0", got)
	}
	if got := len(rectsWithClass(info, "packetBlock")); got != 2 {
		t.Errorf("blocks = %d, want 2", got)
	}
}

func TestRender_CustomConfig(t *testing.T) {
	d := mustParse(t, "packet\n0-3: \"a\"\n4-7: \"b\"\n")
	d.Config = Config{RowHeight: 40, BitWidth: 20, BitsPerRow: 8, PaddingX: 2, PaddingY: 8, HideBits: true}
	_, info := mustRender(t, d, render.DefaultTheme(false))
	// 宽 = 8*20+2 = 162；高 = (40+8)*(1+1) - 40 = 56（无标题）。
	if info.w != 162 || info.h != 56 {
		t.Errorf("viewBox = %dx%d, want 162x56", int(info.w), int(info.h))
	}
	rects := rectsWithClass(info, "packetBlock")
	if len(rects) != 2 {
		t.Fatalf("blocks = %d", len(rects))
	}
	if rects[0].h != 40 || rects[0].w != 4*20-2 {
		t.Errorf("block = %+v", rects[0])
	}
}

func TestRender_LongLabelsStayInsideViewBox(t *testing.T) {
	src := `packet
0: "a very long field label that cannot possibly fit in one bit"
1: "another extraordinarily long label for the second bit"
2-3: "medium label here"
4-15: "normal field"
`
	d := mustParse(t, src)
	for _, dark := range []bool{false, true} {
		_, info := mustRender(t, d, render.DefaultTheme(dark))
		if len(rectsWithClass(info, "packetBlock")) != 4 {
			t.Errorf("dark=%v: blocks = %d", dark, len(rectsWithClass(info, "packetBlock")))
		}
	}
}

func TestRender_EmptyAndTitleOnly(t *testing.T) {
	svg, err := Render(mustParse(t, "packet\n"), render.DefaultTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("svgtest.Parse(empty): %v\n%s", err, svg)
	}

	d := mustParse(t, "packet\ntitle Only a title\n")
	_, info := mustRender(t, d, render.DefaultTheme(false))
	if titles := textsWithClass(info, "packetTitle"); len(titles) != 1 || titles[0].content != "Only a title" {
		t.Errorf("titles = %+v", titles)
	}
}

func TestRender_LongTitleExpandsViewBox(t *testing.T) {
	long := strings.Repeat("A very long packet title ", 12)
	d := mustParse(t, "packet\ntitle "+long+"\n0-7: \"a\"\n")
	_, info := mustRender(t, d, render.DefaultTheme(false))
	if info.minX >= 0 || info.minX+info.w <= 1026 {
		t.Errorf("viewBox should expand for long title: minX=%.2f w=%.2f", info.minX, info.w)
	}
}

func TestRender_NilDiagram(t *testing.T) {
	if _, err := Render(nil, render.DefaultTheme(false)); err == nil {
		t.Fatal("expected an error for nil diagram")
	}
}

func TestRender_UsesThemeColors(t *testing.T) {
	d := mustParse(t, "packet\n0-7: \"foo\"\n")
	th := render.DefaultTheme(true)
	th.NodeFill = "#111111"
	th.NodeStroke = "#222222"
	th.NodeText = "#333333"
	th.LineText = "#444444"
	svg, _ := mustRender(t, d, th)
	for _, want := range []string{`fill="#111111"`, `stroke="#222222"`, `fill="#333333"`, `fill="#444444"`} {
		if !strings.Contains(svg, want) {
			t.Errorf("SVG missing theme color %s:\n%s", want, svg)
		}
	}
}

func TestRender_EscapesMarkup(t *testing.T) {
	d := mustParse(t, "packet\n0-7: \"<script>alert(1)</script>\"\n")
	svg, _ := mustRender(t, d, render.DefaultTheme(false))
	lower := strings.ToLower(svg)
	for _, bad := range []string{"<script", "foreignobject", "<style", "<filter", "<marker", "<clippath", "<use"} {
		if strings.Contains(lower, bad) {
			t.Errorf("SVG contains forbidden markup %q", bad)
		}
	}
	if !strings.Contains(svg, "&lt;script&gt;") {
		t.Errorf("label should be XML-escaped:\n%s", svg)
	}
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
