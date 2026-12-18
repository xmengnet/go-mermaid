package cynefin

import (
	"encoding/xml"
	"errors"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/xmengnet/go-mermaid/internal/svgtest"
	"github.com/xmengnet/go-mermaid/render"
)

// ---------- 解析测试 ----------

func mustParse(t *testing.T, src string) *Diagram {
	t.Helper()
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse(%q): %v", src, err)
	}
	return d
}

func TestParse_DomainsAndItems(t *testing.T) {
	d := mustParse(t, `cynefin-beta
  complex
    "Emergent practice"
    "Probe-sense-respond"
  clear
    "Best practice"
`)
	if len(d.Domains) != 2 {
		t.Fatalf("Domains = %d, want 2", len(d.Domains))
	}
	c := d.Domain(Complex)
	if c == nil || len(c.Items) != 2 {
		t.Fatalf("complex = %+v", c)
	}
	if c.Items[0].Label != "Emergent practice" || c.Items[1].Label != "Probe-sense-respond" {
		t.Errorf("complex items = %+v", c.Items)
	}
	if got := d.Domain(Clear); got == nil || len(got.Items) != 1 || got.Items[0].Label != "Best practice" {
		t.Errorf("clear = %+v", got)
	}
}

func TestParse_AllFiveDomains(t *testing.T) {
	d := mustParse(t, `cynefin-beta
  complex
    "A"
  complicated
    "B"
  clear
    "C"
  chaotic
    "D"
  confusion
    "E"
`)
	if len(d.Domains) != 5 {
		t.Fatalf("Domains = %d, want 5", len(d.Domains))
	}
	for _, name := range DomainNames() {
		if d.Domain(name) == nil {
			t.Errorf("缺少域 %q", name)
		}
	}
}

func TestParse_EmptyDomain(t *testing.T) {
	d := mustParse(t, "cynefin-beta\n  complex\n")
	c := d.Domain(Complex)
	if c == nil {
		t.Fatal("complex = nil")
	}
	if len(c.Items) != 0 {
		t.Errorf("items = %v, want none", c.Items)
	}
}

func TestParse_Transitions(t *testing.T) {
	d := mustParse(t, `cynefin-beta
  complex
    "A"
  complicated
    "B"
  complex --> complicated : "Pattern found"
  complicated --> complex
`)
	if len(d.Transitions) != 2 {
		t.Fatalf("Transitions = %d, want 2", len(d.Transitions))
	}
	tr := d.Transitions[0]
	if tr.From != Complex || tr.To != Complicated || !tr.HasLabel || tr.Label != "Pattern found" {
		t.Errorf("Transitions[0] = %+v", tr)
	}
	if d.Transitions[1].HasLabel {
		t.Errorf("Transitions[1] 不应有标签：%+v", d.Transitions[1])
	}
}

func TestParse_SelfLoopDropped(t *testing.T) {
	d := mustParse(t, `cynefin-beta
  complex
    "A"
  complex --> complex
  complex --> chaotic
`)
	if len(d.Transitions) != 1 {
		t.Fatalf("Transitions = %d, want 1（自环应被丢弃）", len(d.Transitions))
	}
	if d.Transitions[0].To != Chaotic {
		t.Errorf("Transitions[0] = %+v", d.Transitions[0])
	}
}

func TestParse_Accessibility(t *testing.T) {
	d := mustParse(t, `cynefin-beta
  title My Cynefin Map
  accTitle: Cynefin Overview
  accDescr: A diagram of the five domains
  complex
    "A"
`)
	if d.Title != "My Cynefin Map" {
		t.Errorf("Title = %q", d.Title)
	}
	if d.AccTitle != "Cynefin Overview" {
		t.Errorf("AccTitle = %q", d.AccTitle)
	}
	if d.AccDescr != "A diagram of the five domains" {
		t.Errorf("AccDescr = %q", d.AccDescr)
	}
}

func TestParse_AccDescrBrace(t *testing.T) {
	d := mustParse(t, "cynefin-beta\n  accDescr { multi word description }\n  complex\n")
	if d.AccDescr != "multi word description" {
		t.Errorf("AccDescr = %q", d.AccDescr)
	}
}

func TestParse_Comments(t *testing.T) {
	d := mustParse(t, `%% leading
cynefin-beta
  %% a comment
  complex
    "Item" %% trailing
  %% another
`)
	if len(d.Domains) != 1 || len(d.Domains[0].Items) != 1 {
		t.Fatalf("Domains = %+v", d.Domains)
	}
	if d.Domains[0].Items[0].Label != "Item" {
		t.Errorf("item = %q", d.Domains[0].Items[0].Label)
	}
}

func TestParse_HeaderVariants(t *testing.T) {
	for _, src := range []string{
		"cynefin-beta\n  complex\n",
		"cynefin-beta:\n  complex\n",
		"CYNEFIN-BETA\n  complex\n",
		"\n\ncynefin-beta\n  complex\n",
	} {
		d := mustParse(t, src)
		if d.Domain(Complex) == nil {
			t.Errorf("Parse(%q) 缺少 complex 域", src)
		}
	}
}

func TestParse_FrontmatterTitle(t *testing.T) {
	d := mustParse(t, "---\ntitle: From Frontmatter\n---\ncynefin-beta\n  complex\n")
	if d.Title != "From Frontmatter" {
		t.Errorf("Title = %q", d.Title)
	}
}

func TestParse_Errors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		line int
		want string
	}{
		{"missing header", "  complex\n", 1, "expected cynefin-beta header"},
		{"empty", "", 0, "expected cynefin-beta header"},
		{"item without domain", "cynefin-beta\n  \"orphan\"\n", 2, "item requires a domain block"},
		{"unquoted item", "cynefin-beta\n  complex\n  bare\n", 3, "unexpected statement"},
		{"bad transition source", "cynefin-beta\n  nope --> complex\n", 2, "invalid transition source"},
		{"bad transition target", "cynefin-beta\n  complex --> nope\n", 2, "invalid transition target"},
		{"unterminated item", "cynefin-beta\n  complex\n  \"open\n", 3, "unterminated string"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(tc.src)
			if err == nil {
				t.Fatalf("Parse(%q) succeeded, want error", tc.src)
			}
			var pe *ParseError
			if !errors.As(err, &pe) {
				t.Fatalf("Parse(%q) error = %T (%v), want *ParseError", tc.src, err, err)
			}
			if pe.Line != tc.line {
				t.Errorf("Parse(%q) line = %d, want %d", tc.src, pe.Line, tc.line)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Parse(%q) error = %q, want substring %q", tc.src, err.Error(), tc.want)
			}
		})
	}
}

func TestParse_ErrorLineWithFrontmatter(t *testing.T) {
	_, err := Parse("---\ntitle: T\n---\ncynefin-beta\n  bare\n")
	if err == nil {
		t.Fatal("Parse succeeded, want error")
	}
	var pe *ParseError
	if !errors.As(err, &pe) {
		t.Fatalf("error = %T, want *ParseError", err)
	}
	if pe.Line != 5 {
		t.Errorf("line = %d, want 5", pe.Line)
	}
}

// ---------- 渲染测试 ----------

type svgNode struct {
	tag   string
	attrs map[string]string
	text  string
}

type svgDoc struct {
	minX, minY, w, h float64
	nodes            []svgNode
}

func parseSVG(t *testing.T, s string) *svgDoc {
	t.Helper()
	if _, err := svgtest.Parse([]byte(s)); err != nil {
		t.Fatalf("svgtest.Parse: %v\n%s", err, s)
	}
	dec := xml.NewDecoder(strings.NewReader(s))
	out := &svgDoc{}
	var stack []*svgNode
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("decode SVG: %v", err)
		}
		switch e := tok.(type) {
		case xml.StartElement:
			n := &svgNode{tag: e.Name.Local, attrs: map[string]string{}}
			for _, a := range e.Attr {
				n.attrs[a.Name.Local] = a.Value
			}
			if e.Name.Local == "svg" {
				f := strings.Fields(n.attrs["viewBox"])
				if len(f) != 4 {
					t.Fatalf("viewBox = %q", n.attrs["viewBox"])
				}
				out.minX = atof(t, f[0])
				out.minY = atof(t, f[1])
				out.w = atof(t, f[2])
				out.h = atof(t, f[3])
			}
			out.nodes = append(out.nodes, *n)
			stack = append(stack, &out.nodes[len(out.nodes)-1])
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].text += string(e)
			}
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	return out
}

func atof(t *testing.T, s string) float64 {
	t.Helper()
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		t.Fatalf("parse number %q: %v", s, err)
	}
	return v
}

func (d *svgDoc) byTag(tag string) []svgNode {
	var out []svgNode
	for _, n := range d.nodes {
		if n.tag == tag {
			out = append(out, n)
		}
	}
	return out
}

func (d *svgDoc) textSet() map[string]bool {
	out := map[string]bool{}
	for _, n := range d.byTag("text") {
		out[strings.TrimSpace(n.text)] = true
	}
	return out
}

func (d *svgDoc) inside(x, y float64) bool {
	const eps = 0.01
	return x >= d.minX-eps && x <= d.minX+d.w+eps && y >= d.minY-eps && y <= d.minY+d.h+eps
}

// checkInside 断言所有几何都落在 viewBox 内。
func (d *svgDoc) checkInside(t *testing.T) {
	t.Helper()
	for _, n := range d.nodes {
		switch n.tag {
		case "rect":
			x, y := atof(t, n.attrs["x"]), atof(t, n.attrs["y"])
			w, h := atof(t, n.attrs["width"]), atof(t, n.attrs["height"])
			if !d.inside(x, y) || !d.inside(x+w, y+h) {
				t.Errorf("rect (%.2f,%.2f %.2fx%.2f) 越出 viewBox", x, y, w, h)
			}
		case "ellipse":
			cx, cy := atof(t, n.attrs["cx"]), atof(t, n.attrs["cy"])
			rx, ry := atof(t, n.attrs["rx"]), atof(t, n.attrs["ry"])
			if !d.inside(cx-rx, cy-ry) || !d.inside(cx+rx, cy+ry) {
				t.Errorf("ellipse (%.2f,%.2f %.2fx%.2f) 越出 viewBox", cx, cy, rx, ry)
			}
		case "polygon":
			nums := numbers(t, n.attrs["points"])
			for i := 0; i+1 < len(nums); i += 2 {
				if !d.inside(nums[i], nums[i+1]) {
					t.Errorf("polygon 点 (%.2f,%.2f) 越出 viewBox", nums[i], nums[i+1])
				}
			}
		case "text":
			if !d.inside(atof(t, n.attrs["x"]), atof(t, n.attrs["y"])) {
				t.Errorf("text %q 锚点越出 viewBox", n.text)
			}
		case "path":
			for _, p := range pathPoints(t, n.attrs["d"]) {
				if !d.inside(p[0], p[1]) {
					t.Errorf("path 点 (%.2f,%.2f) 越出 viewBox", p[0], p[1])
				}
			}
		}
	}
}

// pathPoints 抽取 path 的在曲线上的点（跳过控制点）。
func pathPoints(t *testing.T, d string) [][2]float64 {
	t.Helper()
	var out [][2]float64
	var cmd byte
	var nums []float64
	flush := func() {
		switch cmd {
		case 'M', 'L', 'T':
			for i := 0; i+1 < len(nums); i += 2 {
				out = append(out, [2]float64{nums[i], nums[i+1]})
			}
		case 'Q':
			for i := 0; i+3 < len(nums); i += 4 {
				out = append(out, [2]float64{nums[i+2], nums[i+3]})
			}
		case 'C':
			for i := 0; i+5 < len(nums); i += 6 {
				out = append(out, [2]float64{nums[i+4], nums[i+5]})
			}
		}
		nums = nums[:0]
	}
	cur := strings.Builder{}
	flushNum := func() {
		if cur.Len() == 0 {
			return
		}
		v, err := strconv.ParseFloat(cur.String(), 64)
		if err == nil {
			nums = append(nums, v)
		}
		cur.Reset()
	}
	for _, r := range d {
		switch {
		case r >= '0' && r <= '9' || r == '.' || r == '-' || r == '+':
			cur.WriteRune(r)
		case r == ' ' || r == ',':
			flushNum()
		default:
			flushNum()
			flush()
			cmd = byte(r)
		}
	}
	flushNum()
	flush()
	return out
}

// numbers 抽取属性里的全部数值。
func numbers(t *testing.T, s string) []float64 {
	t.Helper()
	var out []float64
	cur := strings.Builder{}
	flush := func() {
		if cur.Len() == 0 {
			return
		}
		v, err := strconv.ParseFloat(cur.String(), 64)
		if err == nil {
			out = append(out, v)
		}
		cur.Reset()
	}
	for _, r := range s {
		if r >= '0' && r <= '9' || r == '.' || r == '-' || r == '+' {
			cur.WriteRune(r)
			continue
		}
		flush()
	}
	flush()
	return out
}

func renderOK(t *testing.T, d *Diagram, th render.Theme) *svgDoc {
	t.Helper()
	svg, err := Render(d, th)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	return parseSVG(t, svg)
}

func TestRender_Quadrants(t *testing.T) {
	d := mustParse(t, `cynefin-beta
  complex
    "A"
  complicated
    "B"
  clear
    "C"
  chaotic
    "D"
`)
	doc := renderOK(t, d, render.DefaultTheme(false))
	doc.checkInside(t)

	// 四个象限矩形 + 四个条目徽标。
	rects := doc.byTag("rect")
	if len(rects) != 8 {
		t.Fatalf("rect = %d, want 8", len(rects))
	}
	// 前四个是象限，尺寸应为 width/2 x height/2。
	for i := 0; i < 4; i++ {
		if got := atof(t, rects[i].attrs["width"]); got != 400 {
			t.Errorf("象限 %d 宽 = %.2f, want 400", i, got)
		}
		if got := atof(t, rects[i].attrs["height"]); got != 300 {
			t.Errorf("象限 %d 高 = %.2f, want 300", i, got)
		}
	}
	// 象限位置：左上、右上、左下、右下。
	want := [][2]float64{{0, 0}, {400, 0}, {0, 300}, {400, 300}}
	for i, w := range want {
		x, y := atof(t, rects[i].attrs["x"]), atof(t, rects[i].attrs["y"])
		if x != w[0] || y != w[1] {
			t.Errorf("象限 %d 位置 = (%.0f,%.0f), want (%.0f,%.0f)", i, x, y, w[0], w[1])
		}
	}
}

func TestRender_Labels(t *testing.T) {
	d := mustParse(t, `cynefin-beta
  complex
  complicated
  clear
  chaotic
  confusion
`)
	doc := renderOK(t, d, render.DefaultTheme(false))
	texts := doc.textSet()
	for _, want := range []string{
		"Complex", "Complicated", "Clear", "Chaotic", "Confusion",
		"Probe \u2192 Sense \u2192 Respond", "Emergent Practices",
		"Sense \u2192 Analyse \u2192 Respond", "Good Practices",
		"Sense \u2192 Categorise \u2192 Respond", "Best Practices",
		"Act \u2192 Sense \u2192 Respond", "Novel Practices",
		"Disorder",
	} {
		if !texts[want] {
			t.Errorf("缺少文本 %q", want)
		}
	}
}

func TestRender_HideDescriptions(t *testing.T) {
	d := mustParse(t, "cynefin-beta\n  complex\n")
	d.Config.HideDomainDescriptions = true
	doc := renderOK(t, d, render.DefaultTheme(false))
	texts := doc.textSet()
	if !texts["Complex"] {
		t.Error("缺少域名 Complex")
	}
	if texts["Emergent Practices"] {
		t.Error("HideDomainDescriptions 为真时不应画副标题")
	}
}

func TestRender_ConfusionEllipse(t *testing.T) {
	d := mustParse(t, "cynefin-beta\n  confusion\n    \"A\"\n")
	doc := renderOK(t, d, render.DefaultTheme(false))
	ellipses := doc.byTag("ellipse")
	if len(ellipses) != 1 {
		t.Fatalf("ellipse = %d, want 1", len(ellipses))
	}
	e := ellipses[0]
	if got := atof(t, e.attrs["cx"]); got != 400 {
		t.Errorf("cx = %.2f, want 400", got)
	}
	if got := atof(t, e.attrs["cy"]); got != 300 {
		t.Errorf("cy = %.2f, want 300", got)
	}
	if got := atof(t, e.attrs["rx"]); got != 120 {
		t.Errorf("rx = %.2f, want 120", got)
	}
	if got := atof(t, e.attrs["ry"]); got != 90 {
		t.Errorf("ry = %.2f, want 90", got)
	}
}

func TestRender_ConfusionOverflow(t *testing.T) {
	d := mustParse(t, `cynefin-beta
  confusion
    "One"
    "Two"
    "Three"
    "Four"
    "Five"
`)
	doc := renderOK(t, d, render.DefaultTheme(false))
	texts := doc.textSet()
	if !texts["One"] || !texts["Two"] {
		t.Errorf("混乱域前两个条目应显示：%v", texts)
	}
	if texts["Three"] || texts["Four"] || texts["Five"] {
		t.Errorf("混乱域超出上限的条目不应显示：%v", texts)
	}
	if !texts["+3"] {
		t.Errorf("缺少溢出徽标 +3：%v", texts)
	}
}

func TestRender_Transitions(t *testing.T) {
	d := mustParse(t, `cynefin-beta
  complex
  complicated
  complex --> complicated : "Pattern found"
`)
	doc := renderOK(t, d, render.DefaultTheme(false))
	doc.checkInside(t)
	// 迁移曲线是一条 path（另有 3 条边界 path）。
	if got := len(doc.byTag("path")); got != 4 {
		t.Errorf("path = %d, want 4（3 条边界 + 1 条迁移）", got)
	}
	// 箭头是一个 polygon。
	if got := len(doc.byTag("polygon")); got != 1 {
		t.Errorf("polygon = %d, want 1", got)
	}
	if !doc.textSet()["Pattern found"] {
		t.Error("缺少迁移标签")
	}
}

func TestRender_Accessibility(t *testing.T) {
	d := mustParse(t, `cynefin-beta
  accTitle: Overview
  accDescr: Five domains
  complex
`)
	doc := renderOK(t, d, render.DefaultTheme(false))
	var title, desc string
	for _, n := range doc.nodes {
		switch n.tag {
		case "title":
			title = strings.TrimSpace(n.text)
		case "desc":
			desc = strings.TrimSpace(n.text)
		}
	}
	if title != "Overview" {
		t.Errorf("<title> = %q, want Overview", title)
	}
	if desc != "Five domains" {
		t.Errorf("<desc> = %q, want Five domains", desc)
	}
}

func TestRender_StraightBoundaries(t *testing.T) {
	d := mustParse(t, "cynefin-beta\n  complex\n")
	d.Config.StraightBoundaries = true
	doc := renderOK(t, d, render.DefaultTheme(false))
	// 直线边界：fold 的 x 恒定、horizontal 的 y 恒定。
	paths := doc.byTag("path")
	if len(paths) != 3 {
		t.Fatalf("path = %d, want 3", len(paths))
	}
	for _, p := range pathPoints(t, paths[0].attrs["d"]) {
		if math.Abs(p[0]-400) > 0.01 {
			t.Errorf("fold 直线 x = %.2f, want 400", p[0])
		}
	}
	for _, p := range pathPoints(t, paths[1].attrs["d"]) {
		if math.Abs(p[1]-300) > 0.01 {
			t.Errorf("horizontal 直线 y = %.2f, want 300", p[1])
		}
	}
}

func TestRender_Themes(t *testing.T) {
	d := mustParse(t, `cynefin-beta
  complex
    "A"
  complicated
    "B"
  clear
    "C"
  chaotic
    "D"
  confusion
    "E"
  complex --> complicated : "Go"
`)
	for _, dark := range []bool{false, true} {
		th := render.DefaultTheme(dark)
		doc := renderOK(t, d, th)
		doc.checkInside(t)
		surface := "#ffffff"
		if dark {
			surface = "#0d1117"
		}
		// 域名文字必须与象限填充保持足够对比度。
		for _, name := range quadrantOrder {
			label := domainTitle(name)
			var node *svgNode
			for i := range doc.nodes {
				if doc.nodes[i].tag == "text" && strings.TrimSpace(doc.nodes[i].text) == label {
					node = &doc.nodes[i]
					break
				}
			}
			if node == nil {
				t.Fatalf("dark=%v 缺少域名 %q", dark, label)
			}
			bg := blend(th.Palette[domainIndex(name)%len(th.Palette)], surface, 0.4)
			ratio := contrastRatio(luminanceOf(bg), luminanceOf(node.attrs["fill"]))
			if ratio < 4.5 {
				t.Errorf("dark=%v 域名 %q 对比度 %.2f < 4.5（文字 %s / 底色 %s）",
					dark, label, ratio, node.attrs["fill"], bg)
			}
		}
		// 迁移标签用主题线条文字色。
		for _, n := range doc.byTag("text") {
			if strings.TrimSpace(n.text) == "Go" && n.attrs["fill"] != th.LineText {
				t.Errorf("dark=%v 迁移标签色 = %q, want %q", dark, n.attrs["fill"], th.LineText)
			}
		}
	}
}

func TestRender_Deterministic(t *testing.T) {
	d := mustParse(t, "cynefin-beta\n  complex\n    \"A\"\n")
	th := render.DefaultTheme(false)
	a, err := Render(d, th)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Render(d, th)
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Error("两次渲染结果不一致")
	}
}

func TestRender_Empty(t *testing.T) {
	d := mustParse(t, "cynefin-beta\n")
	doc := renderOK(t, d, render.DefaultTheme(false))
	// 没有域时仍画出四个象限与边界。
	if got := len(doc.byTag("rect")); got != 4 {
		t.Errorf("rect = %d, want 4", got)
	}
	if _, err := Render(nil, render.DefaultTheme(false)); err == nil {
		t.Error("Render(nil) succeeded, want error")
	}
}

func TestSeededRandomDeterministic(t *testing.T) {
	a := seededRandom(42)
	b := seededRandom(42)
	if a != b {
		t.Errorf("seededRandom(42) = %v / %v", a, b)
	}
	if a < 0 || a >= 1 {
		t.Errorf("seededRandom(42) = %v, want [0,1)", a)
	}
}

func domainIndex(name DomainName) int {
	for i, n := range DomainNames() {
		if n == name {
			return i
		}
	}
	return 0
}

// TestRender_ExampleFile 保证随仓库发布的 examples/cynefin.mmd 始终可解析、
// 可渲染，并通过几何与白名单检查。
func TestRender_ExampleFile(t *testing.T) {
	data, err := os.ReadFile("../examples/cynefin.mmd")
	if err != nil {
		t.Fatalf("read example: %v", err)
	}
	d, err := Parse(string(data))
	if err != nil {
		t.Fatalf("Parse(example): %v", err)
	}
	if len(d.Domains) == 0 {
		t.Fatal("example 没有域")
	}
	for _, dark := range []bool{false, true} {
		doc := renderOK(t, d, render.DefaultTheme(dark))
		doc.checkInside(t)
		if got := len(doc.byTag("ellipse")); got != 1 {
			t.Errorf("dark=%v ellipse = %d, want 1", dark, got)
		}
	}
}
