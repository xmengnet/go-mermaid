package treeview

import (
	"encoding/xml"
	"io"
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/xmengnet/go-mermaid/internal/svgtest"
	"github.com/xmengnet/go-mermaid/render"
)

// --- 测试用的 SVG 解析（渲染器不使用 transform，坐标都是绝对值） ---

type svgRect struct {
	x, y, w, h   float64
	fill, stroke string
	class        string
}

type svgText struct {
	x, y, size   float64
	anchor, fill string
	class        string
	content      string
}

type svgPath struct {
	d, fill, stroke, class string
}

type svgPolyline struct {
	points []render.Point
	stroke string
	class  string
}

type svgInfo struct {
	minX, minY, w, h float64
	rects            []svgRect
	texts            []svgText
	paths            []svgPath
	polylines        []svgPolyline
}

func inspectSVG(t *testing.T, svg string) *svgInfo {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(svg))
	info := &svgInfo{}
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
				f := parseNums(t, attrs["viewBox"])
				if len(f) != 4 {
					t.Fatalf("viewBox = %q", attrs["viewBox"])
				}
				info.minX, info.minY, info.w, info.h = f[0], f[1], f[2], f[3]
			case "rect":
				info.rects = append(info.rects, svgRect{
					x: numAttr(t, attrs, "x"), y: numAttr(t, attrs, "y"),
					w: numAttr(t, attrs, "width"), h: numAttr(t, attrs, "height"),
					fill: attrs["fill"], stroke: attrs["stroke"], class: attrs["class"],
				})
			case "text":
				info.texts = append(info.texts, svgText{
					x: numAttr(t, attrs, "x"), y: numAttr(t, attrs, "y"),
					size: numAttr(t, attrs, "font-size"), anchor: attrs["text-anchor"],
					fill: attrs["fill"], class: attrs["class"],
				})
				curText = len(info.texts) - 1
			case "path":
				info.paths = append(info.paths, svgPath{
					d: attrs["d"], fill: attrs["fill"], stroke: attrs["stroke"], class: attrs["class"],
				})
			case "polyline":
				info.polylines = append(info.polylines, svgPolyline{
					points: parsePointList(t, attrs["points"]), stroke: attrs["stroke"], class: attrs["class"],
				})
			}
		case xml.CharData:
			if curText >= 0 {
				info.texts[curText].content += string(e)
			}
		case xml.EndElement:
			if e.Name.Local == "text" {
				curText = -1
			}
		}
	}
	if info.w <= 0 || info.h <= 0 {
		t.Fatalf("invalid viewBox %+v", info)
	}
	return info
}

func parseNums(t *testing.T, s string) []float64 {
	t.Helper()
	fields := strings.Fields(strings.ReplaceAll(s, ",", " "))
	out := make([]float64, 0, len(fields))
	for _, f := range fields {
		v, err := strconv.ParseFloat(f, 64)
		if err != nil {
			t.Fatalf("parse number %q: %v", f, err)
		}
		out = append(out, v)
	}
	return out
}

func numAttr(t *testing.T, attrs map[string]string, key string) float64 {
	t.Helper()
	v, ok := attrs[key]
	if !ok {
		t.Fatalf("missing attr %q in %v", key, attrs)
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		t.Fatalf("attr %s=%q: %v", key, v, err)
	}
	return f
}

func parsePointList(t *testing.T, s string) []render.Point {
	t.Helper()
	fields := strings.Fields(strings.ReplaceAll(s, ",", " "))
	if len(fields)%2 != 0 {
		t.Fatalf("odd point list %q", s)
	}
	out := make([]render.Point, 0, len(fields)/2)
	for i := 0; i < len(fields); i += 2 {
		x, err := strconv.ParseFloat(fields[i], 64)
		if err != nil {
			t.Fatalf("point x %q: %v", fields[i], err)
		}
		y, err := strconv.ParseFloat(fields[i+1], 64)
		if err != nil {
			t.Fatalf("point y %q: %v", fields[i+1], err)
		}
		out = append(out, render.Point{X: x, Y: y})
	}
	return out
}

// luminanceOfHex 计算 #rrggbb 颜色的 WCAG 相对亮度，用于可读性断言。
func luminanceOfHex(s string) (float64, bool) {
	if len(s) != 7 || s[0] != '#' {
		return 0, false
	}
	var rgb [3]int
	for i := 0; i < 3; i++ {
		hi, ok1 := hexNibble(s[1+2*i])
		lo, ok2 := hexNibble(s[2+2*i])
		if !ok1 || !ok2 {
			return 0, false
		}
		rgb[i] = hi*16 + lo
	}
	lin := func(c int) float64 {
		v := float64(c) / 255
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(rgb[0]) + 0.7152*lin(rgb[1]) + 0.0722*lin(rgb[2]), true
}

func hexNibble(c byte) (int, bool) {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0'), true
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10, true
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10, true
	}
	return 0, false
}

func (info *svgInfo) pathsWithClass(name string) []svgPath {
	var out []svgPath
	for _, p := range info.paths {
		if hasClass(p.class, name) {
			out = append(out, p)
		}
	}
	return out
}

func (info *svgInfo) textsWithClass(name string) []svgText {
	var out []svgText
	for _, txt := range info.texts {
		if hasClass(txt.class, name) {
			out = append(out, txt)
		}
	}
	return out
}

func (info *svgInfo) textByContent(content string) (svgText, bool) {
	for _, txt := range info.texts {
		if txt.content == content {
			return txt, true
		}
	}
	return svgText{}, false
}

func (info *svgInfo) textContents() []string {
	out := make([]string, 0, len(info.texts))
	for _, txt := range info.texts {
		out = append(out, txt.content)
	}
	return out
}

func renderSVG(t *testing.T, src string, th render.Theme) (*svgInfo, string) {
	t.Helper()
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	svg, err := Render(d, th)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("svgtest.Parse: %v\n%s", err, svg)
	}
	return inspectSVG(t, svg), svg
}

const docsBasic = `treeView-beta
    my-project/
        src/
            index.js
        package.json
        README.md
`

const docsBox = `treeView-beta
├── src/
│   ├── index.ts
│   └── utils.ts
├── package.json
└── README.md
`

func TestRender_Basic(t *testing.T) {
	info, _ := renderSVG(t, docsBasic, render.DefaultTheme(false))
	for _, want := range []string{"my-project", "src", "index.js", "package.json", "README.md"} {
		if _, ok := info.textByContent(want); !ok {
			t.Errorf("missing label %q in %v", want, info.textContents())
		}
	}
	if got := len(info.pathsWithClass("treeview-icon-folder")); got != 2 {
		t.Errorf("folder glyphs = %d, want 2", got)
	}
	if got := len(info.pathsWithClass("treeview-icon-file")); got < 3 {
		t.Errorf("file glyph paths = %d, want >= 3", got)
	}
	if len(info.polylines) == 0 {
		t.Error("no connector lines")
	}
}

func TestRender_GeometryWithinViewBox(t *testing.T) {
	for _, src := range []string{docsBasic, docsBox} {
		for _, dark := range []bool{false, true} {
			info, _ := renderSVG(t, src, render.DefaultTheme(dark))
			for _, r := range info.rects {
				if r.x < info.minX-0.01 || r.y < info.minY-0.01 ||
					r.x+r.w > info.minX+info.w+0.01 || r.y+r.h > info.minY+info.h+0.01 {
					t.Errorf("rect (%.2f,%.2f %.2fx%.2f) outside viewBox %.2fx%.2f", r.x, r.y, r.w, r.h, info.w, info.h)
				}
			}
			for _, txt := range info.texts {
				if txt.x < info.minX-0.01 || txt.x > info.minX+info.w+0.01 {
					t.Errorf("text %q x=%.2f outside viewBox", txt.content, txt.x)
				}
				if txt.y < info.minY-0.01 || txt.y > info.minY+info.h+0.01 {
					t.Errorf("text %q y=%.2f outside viewBox", txt.content, txt.y)
				}
			}
			for _, p := range info.polylines {
				for _, pt := range p.points {
					if pt.X < info.minX-0.01 || pt.X > info.minX+info.w+0.01 ||
						pt.Y < info.minY-0.01 || pt.Y > info.minY+info.h+0.01 {
						t.Errorf("line point (%.2f,%.2f) outside viewBox", pt.X, pt.Y)
					}
				}
			}
		}
	}
}

func TestRender_Indentation(t *testing.T) {
	info, _ := renderSVG(t, docsBasic, render.DefaultTheme(false))
	proj, _ := info.textByContent("my-project")
	src, _ := info.textByContent("src")
	idx, _ := info.textByContent("index.js")
	pkg, _ := info.textByContent("package.json")
	if !(proj.x < src.x && src.x < idx.x) {
		t.Errorf("indentation not increasing: my-project=%.2f src=%.2f index.js=%.2f", proj.x, src.x, idx.x)
	}
	if math.Abs(pkg.x-src.x) > 0.01 {
		t.Errorf("siblings should share x: src=%.2f package.json=%.2f", src.x, pkg.x)
	}
}

func TestRender_ConnectorLines(t *testing.T) {
	info, _ := renderSVG(t, docsBasic, render.DefaultTheme(false))
	// 至少存在一条垂直主干（x1==x2）与若干水平短横（y1==y2）。
	var vertical, horizontal int
	for _, p := range info.polylines {
		if len(p.points) != 2 {
			continue
		}
		a, b := p.points[0], p.points[1]
		if math.Abs(a.X-b.X) < 0.01 {
			vertical++
		}
		if math.Abs(a.Y-b.Y) < 0.01 {
			horizontal++
		}
	}
	if vertical == 0 {
		t.Error("no vertical spine lines")
	}
	if horizontal < 5 {
		t.Errorf("horizontal stubs = %d, want >= 5", horizontal)
	}
}

func TestRender_Descriptions(t *testing.T) {
	src := `treeView-beta
    src/
        index.js ## app entry point
        config.ts ## runtime configuration
    package.json ## project manifest
`
	info, _ := renderSVG(t, src, render.DefaultTheme(false))
	descs := info.textsWithClass("treeview-description")
	if len(descs) != 3 {
		t.Fatalf("description texts = %d, want 3", len(descs))
	}
	// 所有描述对齐到同一列。
	x0 := descs[0].x
	for _, d := range descs {
		if math.Abs(d.x-x0) > 0.01 {
			t.Errorf("descriptions not aligned: %.2f vs %.2f", d.x, x0)
		}
	}
	if _, ok := info.textByContent("app entry point"); !ok {
		t.Errorf("missing description text in %v", info.textContents())
	}
}

func TestRender_Highlight(t *testing.T) {
	src := `treeView-beta
    src/
        App.tsx :::highlight
        index.js
    package.json
`
	info, _ := renderSVG(t, src, render.DefaultTheme(false))
	hl := info.textsWithClass("treeview-label")
	found := false
	for _, txt := range hl {
		if hasClass(txt.class, "highlight") {
			found = true
		}
	}
	if !found {
		t.Errorf("highlight class not applied to label")
	}
	if got := len(info.rects); got == 0 {
		t.Error("no highlight background rect")
	}
}

func TestRender_Title(t *testing.T) {
	info, _ := renderSVG(t, "treeView-beta\ntitle My Tree\n  file.ts\n", render.DefaultTheme(false))
	if _, ok := info.textByContent("My Tree"); !ok {
		t.Errorf("missing title in %v", info.textContents())
	}
	if got := len(info.textsWithClass("treeview-title")); got != 1 {
		t.Errorf("title texts = %d, want 1", got)
	}
}

func TestRender_HideIcons(t *testing.T) {
	d, err := Parse(docsBasic)
	if err != nil {
		t.Fatal(err)
	}
	d.Config.HideIcons = true
	svg, err := Render(d, render.DefaultTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("svgtest.Parse: %v", err)
	}
	info := inspectSVG(t, svg)
	if got := len(info.pathsWithClass("treeview-icon-folder")) + len(info.pathsWithClass("treeview-icon-file")); got != 0 {
		t.Errorf("glyph paths = %d, want 0 when HideIcons", got)
	}
}

func TestRender_IconNone(t *testing.T) {
	info, _ := renderSVG(t, "treeView-beta\n  file.ts icon(none)\n  other.ts\n", render.DefaultTheme(false))
	// 只有 other.ts 有文件图标（file.ts 被 icon(none) 抑制）。
	fileGlyphs := info.pathsWithClass("treeview-icon-file")
	// 每个文件图标由「轮廓 + 折角」两条 path 组成。
	if got := len(fileGlyphs); got != 2 {
		t.Errorf("file glyph paths = %d, want 2 (one file)", got)
	}
}

func TestRender_ThemeReadable(t *testing.T) {
	for _, dark := range []bool{false, true} {
		info, _ := renderSVG(t, docsBasic, render.DefaultTheme(dark))
		labels := info.textsWithClass("treeview-label")
		if len(labels) == 0 {
			t.Fatal("no labels")
		}
		for _, txt := range labels {
			lum, ok := luminanceOfHex(txt.fill)
			if !ok {
				continue
			}
			if dark && lum < 0.5 {
				t.Errorf("dark theme label %q fill %s too dark (lum %.2f)", txt.content, txt.fill, lum)
			}
			if !dark && lum > 0.5 {
				t.Errorf("light theme label %q fill %s too light (lum %.2f)", txt.content, txt.fill, lum)
			}
		}
	}
}

func TestRender_BoxDrawing(t *testing.T) {
	info, _ := renderSVG(t, docsBox, render.DefaultTheme(false))
	for _, want := range []string{"src", "index.ts", "utils.ts", "package.json", "README.md"} {
		if _, ok := info.textByContent(want); !ok {
			t.Errorf("missing label %q in %v", want, info.textContents())
		}
	}
	src, _ := info.textByContent("src")
	idx, _ := info.textByContent("index.ts")
	if !(src.x < idx.x) {
		t.Errorf("box-drawing indentation wrong: src=%.2f index.ts=%.2f", src.x, idx.x)
	}
}

func TestRender_Empty(t *testing.T) {
	d, err := Parse("treeView-beta\n")
	if err != nil {
		t.Fatal(err)
	}
	svg, err := Render(d, render.DefaultTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("svgtest.Parse: %v", err)
	}
	if svg != render.EmptySVG() {
		t.Errorf("empty diagram should return EmptySVG")
	}
}

func TestRender_NilDiagram(t *testing.T) {
	if _, err := Render(nil, render.DefaultTheme(false)); err == nil {
		t.Fatal("Render(nil) should error")
	}
}

func TestRender_Deterministic(t *testing.T) {
	d1, _ := Parse(docsBasic)
	d2, _ := Parse(docsBasic)
	s1, err := Render(d1, render.DefaultTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	s2, err := Render(d2, render.DefaultTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	if s1 != s2 {
		t.Error("render is not deterministic")
	}
}

func TestRender_NoForbiddenElements(t *testing.T) {
	_, svg := renderSVG(t, docsBasic, render.DefaultTheme(true))
	for _, bad := range []string{"foreignObject", "<filter", "<style", "<marker", "<clipPath", "<use", "<image", "<script"} {
		if strings.Contains(svg, bad) {
			t.Errorf("output contains forbidden %q", bad)
		}
	}
}

func TestRender_FiniteCoordinates(t *testing.T) {
	info, _ := renderSVG(t, docsBasic, render.DefaultTheme(false))
	for _, p := range info.polylines {
		for _, pt := range p.points {
			if math.IsNaN(pt.X) || math.IsInf(pt.X, 0) || math.IsNaN(pt.Y) || math.IsInf(pt.Y, 0) {
				t.Errorf("non-finite line point %+v", pt)
			}
		}
	}
}
