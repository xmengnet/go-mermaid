package treemap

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

type svgInfo struct {
	minX, minY, w, h float64
	rects            []svgRect
	texts            []svgText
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

func hasClass(class, want string) bool {
	for _, f := range strings.Fields(class) {
		if f == want {
			return true
		}
	}
	return false
}

func (info *svgInfo) rectsWithClass(name string) []svgRect {
	var out []svgRect
	for _, r := range info.rects {
		if hasClass(r.class, name) {
			out = append(out, r)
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

func (info *svgInfo) textContents() []string {
	out := make([]string, 0, len(info.texts))
	for _, txt := range info.texts {
		out = append(out, txt.content)
	}
	return out
}

func containsText(info *svgInfo, want string) bool {
	for _, txt := range info.texts {
		if txt.content == want {
			return true
		}
	}
	return false
}

// renderSVG 解析并渲染，同时用 svgtest 校验输出落在保守 SVG 子集内。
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

const docsBasic = `treemap-beta
"Category A"
    "Item A1": 10
    "Item A2": 20
"Category B"
    "Item B1": 15
    "Item B2": 25
`

const docsNested = `treemap
"Products"
    "Electronics"
        "Phones": 50
        "Computers": 30
    "Clothing"
        "Men": 40
        "Women": 40
`

func TestRender_DocsBasic(t *testing.T) {
	info, _ := renderSVG(t, docsBasic, render.DefaultTheme(false))

	if got := len(info.rectsWithClass("treemap-section")); got != 2 {
		t.Errorf("section rects = %d, want 2", got)
	}
	if got := len(info.rectsWithClass("treemap-leaf")); got != 4 {
		t.Errorf("leaf rects = %d, want 4", got)
	}
	for _, want := range []string{"Category A", "Category B", "Item A1", "Item A2", "Item B1", "Item B2"} {
		if !containsText(info, want) {
			t.Errorf("missing label %q in %v", want, info.textContents())
		}
	}
	// 段表头显示子树合计，叶子显示自身数值。
	if !containsText(info, "30") || !containsText(info, "40") {
		t.Errorf("missing section totals in %v", info.textContents())
	}
	if !containsText(info, "10") || !containsText(info, "25") {
		t.Errorf("missing leaf values in %v", info.textContents())
	}
}

func TestRender_GeometryWithinViewBox(t *testing.T) {
	for _, src := range []string{docsBasic, docsNested} {
		for _, dark := range []bool{false, true} {
			info, _ := renderSVG(t, src, render.DefaultTheme(dark))
			for _, r := range info.rects {
				if r.x < info.minX-0.01 || r.y < info.minY-0.01 {
					t.Errorf("rect origin (%.2f,%.2f) outside viewBox origin (%.2f,%.2f)", r.x, r.y, info.minX, info.minY)
				}
				if r.x+r.w > info.minX+info.w+0.01 || r.y+r.h > info.minY+info.h+0.01 {
					t.Errorf("rect (%.2f,%.2f %.2fx%.2f) exceeds viewBox %.2fx%.2f", r.x, r.y, r.w, r.h, info.w, info.h)
				}
			}
			for _, txt := range info.texts {
				if txt.x < info.minX-0.01 || txt.x > info.minX+info.w+0.01 {
					t.Errorf("text %q x=%.2f outside viewBox width %.2f", txt.content, txt.x, info.w)
				}
				if txt.y < info.minY-0.01 || txt.y > info.minY+info.h+0.01 {
					t.Errorf("text %q y=%.2f outside viewBox height %.2f", txt.content, txt.y, info.h)
				}
			}
		}
	}
}

func TestRender_HierarchyContainment(t *testing.T) {
	info, _ := renderSVG(t, docsNested, render.DefaultTheme(false))
	sections := info.rectsWithClass("treemap-section")
	leaves := info.rectsWithClass("treemap-leaf")
	if len(sections) != 3 {
		t.Fatalf("section rects = %d, want 3 (Products, Electronics, Clothing)", len(sections))
	}
	if len(leaves) != 4 {
		t.Fatalf("leaf rects = %d, want 4", len(leaves))
	}
	// 每个叶子矩形必须被某个段矩形完整包含（层级关系）。
	for _, leaf := range leaves {
		contained := false
		for _, sec := range sections {
			if rectContains(sec, leaf) {
				contained = true
				break
			}
		}
		if !contained {
			t.Errorf("leaf (%.2f,%.2f %.2fx%.2f) not contained in any section", leaf.x, leaf.y, leaf.w, leaf.h)
		}
	}
	// 子段必须被父段包含。
	for _, inner := range sections {
		for _, outer := range sections {
			if inner == outer {
				continue
			}
			if rectContains(outer, inner) && outer.w*outer.h < inner.w*inner.h {
				t.Errorf("section containment inverted")
			}
		}
	}
}

func rectContains(outer, inner svgRect) bool {
	const eps = 0.5
	return inner.x >= outer.x-eps && inner.y >= outer.y-eps &&
		inner.x+inner.w <= outer.x+outer.w+eps &&
		inner.y+inner.h <= outer.y+outer.h+eps
}

func TestRender_SiblingsDoNotOverlap(t *testing.T) {
	info, _ := renderSVG(t, docsBasic, render.DefaultTheme(false))
	leaves := info.rectsWithClass("treemap-leaf")
	for i := 0; i < len(leaves); i++ {
		for j := i + 1; j < len(leaves); j++ {
			if rectsOverlap(leaves[i], leaves[j]) {
				t.Errorf("leaf rects overlap: %+v and %+v", leaves[i], leaves[j])
			}
		}
	}
}

func rectsOverlap(a, b svgRect) bool {
	const eps = 0.5
	return a.x+eps < b.x+b.w && b.x+eps < a.x+a.w &&
		a.y+eps < b.y+b.h && b.y+eps < a.y+a.h
}

func TestRender_Title(t *testing.T) {
	info, _ := renderSVG(t, "treemap\ntitle My Treemap\n\"A\": 1\n", render.DefaultTheme(false))
	if !containsText(info, "My Treemap") {
		t.Errorf("missing title in %v", info.textContents())
	}
	if got := len(info.textsWithClass("treemap-title")); got != 1 {
		t.Errorf("title texts = %d, want 1", got)
	}
}

func TestRender_HideValues(t *testing.T) {
	d, err := Parse(docsBasic)
	if err != nil {
		t.Fatal(err)
	}
	d.Config.HideValues = true
	svg, err := Render(d, render.DefaultTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("svgtest.Parse: %v", err)
	}
	info := inspectSVG(t, svg)
	if got := len(info.textsWithClass("treemap-value")); got != 0 {
		t.Errorf("value texts = %d, want 0 when HideValues", got)
	}
	if got := len(info.textsWithClass("treemap-section-value")); got != 0 {
		t.Errorf("section value texts = %d, want 0 when HideValues", got)
	}
}

func TestRender_ValueFormat(t *testing.T) {
	d, err := Parse("treemap\n\"A\": 1234\n")
	if err != nil {
		t.Fatal(err)
	}
	d.Config.ValueFormat = "$0,0"
	svg, err := Render(d, render.DefaultTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("svgtest.Parse: %v", err)
	}
	info := inspectSVG(t, svg)
	if !containsText(info, "$1,234") {
		t.Errorf("missing formatted value $1,234 in %v", info.textContents())
	}
}

func TestRender_ClassDefFill(t *testing.T) {
	src := `treemap
"Main"
    "A": 20
    "B":::important
        "B1": 10
    "C": 5

classDef important fill:#f96,stroke:#333,stroke-width:2px;
`
	info, _ := renderSVG(t, src, render.DefaultTheme(false))
	// 至少有一个叶子/段使用了 classDef 的填充色（#f96 混合后仍偏橙）。
	found := false
	for _, r := range info.rects {
		if r.fill != "" && r.fill != "none" && strings.HasPrefix(r.fill, "#") {
			rr, gg, bb, ok := parseHexColor(r.fill)
			if ok && rr > gg && gg > bb {
				found = true
			}
		}
	}
	if !found {
		t.Errorf("no orange-ish fill from classDef found")
	}
}

func TestRender_DarkThemeReadable(t *testing.T) {
	for _, src := range []string{docsBasic, docsNested} {
		info, _ := renderSVG(t, src, render.DefaultTheme(true))
		checkTextContrast(t, info)
	}
}

func TestRender_LightThemeReadable(t *testing.T) {
	for _, src := range []string{docsBasic, docsNested} {
		info, _ := renderSVG(t, src, render.DefaultTheme(false))
		checkTextContrast(t, info)
	}
}

// checkTextContrast 对每个落在某个矩形内的文字，检查它与该矩形填充色的
// WCAG 对比度不低于 3:1（大字号 AA 门槛），保证深浅主题都可读。
func checkTextContrast(t *testing.T, info *svgInfo) {
	t.Helper()
	for _, txt := range info.texts {
		if txt.content == "" {
			continue
		}
		best := -1.0
		var bg string
		for _, r := range info.rects {
			if r.fill == "" || r.fill == "none" {
				continue
			}
			if txt.x >= r.x-0.5 && txt.x <= r.x+r.w+0.5 && txt.y >= r.y-0.5 && txt.y <= r.y+r.h+0.5 {
				area := r.w * r.h
				if best < 0 || area < best {
					best = area
					bg = r.fill
				}
			}
		}
		if bg == "" {
			continue
		}
		tl, ok1 := luminanceOfHex(txt.fill)
		bl, ok2 := luminanceOfHex(bg)
		if !ok1 || !ok2 {
			continue
		}
		if ratio := contrastRatio(tl, bl); ratio < 3.0 {
			t.Errorf("text %q contrast %.2f < 3.0 (fill %s on %s)", txt.content, ratio, txt.fill, bg)
		}
	}
}

func TestRender_Empty(t *testing.T) {
	d, err := Parse("treemap\n")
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

func TestRender_ZeroValuesFallback(t *testing.T) {
	// 所有叶子数值为 0 时退回等权布局，仍应画出互不重叠的矩形。
	info, _ := renderSVG(t, "treemap\n\"A\"\n  \"a\": 0\n  \"b\": 0\n", render.DefaultTheme(false))
	leaves := info.rectsWithClass("treemap-leaf")
	if len(leaves) != 2 {
		t.Fatalf("leaf rects = %d, want 2", len(leaves))
	}
	for _, r := range leaves {
		if r.w <= 0 || r.h <= 0 {
			t.Errorf("degenerate leaf rect %+v", r)
		}
	}
	if rectsOverlap(leaves[0], leaves[1]) {
		t.Errorf("zero-value leaves overlap")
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
		t.Errorf("render is not deterministic")
	}
}

func TestRender_NoForbiddenElements(t *testing.T) {
	_, svg := renderSVG(t, docsNested, render.DefaultTheme(true))
	for _, bad := range []string{"foreignObject", "<filter", "<style", "<marker", "<clipPath", "<use", "<image", "<script"} {
		if strings.Contains(svg, bad) {
			t.Errorf("output contains forbidden %q", bad)
		}
	}
}

func TestRender_FiniteCoordinates(t *testing.T) {
	info, _ := renderSVG(t, docsBasic, render.DefaultTheme(false))
	for _, r := range info.rects {
		if math.IsNaN(r.x) || math.IsInf(r.x, 0) || math.IsNaN(r.w) || math.IsInf(r.w, 0) {
			t.Errorf("non-finite rect %+v", r)
		}
	}
}
