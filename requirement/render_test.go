package requirement

import (
	"encoding/xml"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/xmengnet/go-mermaid/dagre"
	"github.com/xmengnet/go-mermaid/graph"
	"github.com/xmengnet/go-mermaid/internal/svgtest"
	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// sample 是 Mermaid 官方文档里的需求图样例。
const sample = `requirementDiagram

requirement test_req {
id: test_id
text: the test text.
risk: high
verifymethod: test
}

functionalRequirement test_req2 {
id: test_id_2
text: the second test text.
risk: low
verifymethod: inspection
}

element test_entity {
type: simulation
}

element test_entity2 {
type: word doc
docref: reqs/req1
}

test_entity - satisfies -> test_req2
test_req - copies -> test_req2
test_req - contains -> test_entity2
`

// renderSample 渲染 src，并检查 SVG 能通过 svgtest 的保守子集校验。
// 把 MERMAID_DUMP 设为目录可保留 SVG 供肉眼检查。
func renderSample(t *testing.T, name, src string, th render.Theme) string {
	t.Helper()
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("%s: Parse: %v", name, err)
	}
	svg, err := Render(d, th)
	if err != nil {
		t.Fatalf("%s: Render: %v", name, err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("%s: svgtest.Parse: %v\n%s", name, err, svg)
	}
	if dir := os.Getenv("MERMAID_DUMP"); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name+".svg"), []byte(svg), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return svg
}

// el 是解析回来的一个 SVG 元素，坐标已折算成绝对坐标。
type el struct {
	tag   string
	attrs map[string]string
	text  string
	dx    float64
	dy    float64
}

// inspect 按绘制顺序摊平 SVG，并累加 translate 偏移。
func inspect(t *testing.T, svg string) []el {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(svg))
	var out []el
	type frame struct {
		dx, dy float64
		tag    string
	}
	stack := []frame{{}}
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch v := tok.(type) {
		case xml.StartElement:
			cur := stack[len(stack)-1]
			e := el{tag: v.Name.Local, attrs: map[string]string{}, dx: cur.dx, dy: cur.dy}
			for _, a := range v.Attr {
				e.attrs[a.Name.Local] = a.Value
			}
			if tr := e.attrs["transform"]; tr != "" {
				if m := translateRe.FindStringSubmatch(tr); m != nil {
					dx, _ := strconv.ParseFloat(m[1], 64)
					dy, _ := strconv.ParseFloat(m[2], 64)
					e.dx += dx
					e.dy += dy
				}
			}
			out = append(out, e)
			stack = append(stack, frame{e.dx, e.dy, e.tag})
		case xml.EndElement:
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			// 只把字符数据挂到 <text> 上，元素之间的换行不算内容。
			if len(out) > 0 && stack[len(stack)-1].tag == "text" {
				out[len(out)-1].text += string(v)
			}
		}
	}
	return out
}

var translateRe = regexp.MustCompile(`translate\(\s*([-\d.]+)[ ,]+([-\d.]+)\s*\)`)

var numberRe = regexp.MustCompile(`-?\d+(?:\.\d+)?`)

func (e el) num(name string) float64 {
	v, _ := strconv.ParseFloat(e.attrs[name], 64)
	return v
}

// texts 返回所有文本内容。
func texts(els []el) []string {
	var out []string
	for _, e := range els {
		if e.tag == "text" {
			out = append(out, e.text)
		}
	}
	return out
}

// boxRects 返回没有圆角的矩形（需求/元素方框）。
func boxRects(els []el) []el {
	var out []el
	for _, e := range els {
		if e.tag == "rect" && e.attrs["rx"] == "" {
			out = append(out, e)
		}
	}
	return out
}

// TestRender_OfficialSample 渲染官方样例并核对文字、标记与线型。
func TestRender_OfficialSample(t *testing.T) {
	svg := renderSample(t, "official", sample, render.DefaultTheme(false))
	els := inspect(t, svg)

	wantTexts := []string{
		"<<Requirement>>", "test_req", "ID: test_id", "Text: the test text.",
		"Risk: High", "Verification: Test",
		"<<Functional Requirement>>", "test_req2", "Risk: Low", "Verification: Inspection",
		"<<Element>>", "test_entity", "Type: simulation",
		"test_entity2", "Type: word doc", "Doc Ref: reqs/req1",
		"<<satisfies>>", "<<copies>>", "<<contains>>",
	}
	got := strings.Join(texts(els), "\n")
	for _, want := range wantTexts {
		if !strings.Contains(got, want) {
			t.Errorf("missing text %q in output", want)
		}
	}

	// 三个方框。
	if n := len(boxRects(els)); n != 4 {
		t.Errorf("box rects = %d, want 4", n)
	}

	// contains 关系画实线并在起点画一个带十字的圆；
	// 其余关系画虚线。
	var solid, dashed int
	for _, e := range els {
		if e.tag != "path" {
			continue
		}
		if e.attrs["stroke-dasharray"] != "" {
			dashed++
		} else if strings.Count(e.attrs["d"], "L") == 2 {
			solid++
		}
	}
	if dashed != 2 {
		t.Errorf("dashed paths = %d, want 2 (copies + satisfies)", dashed)
	}
	if solid < 1 {
		t.Errorf("solid relation paths = %d, want at least 1 (contains)", solid)
	}
	var circles int
	for _, e := range els {
		if e.tag == "circle" {
			circles++
			if r := e.num("r"); math.Abs(r-9) > 0.01 {
				t.Errorf("contains marker radius = %.2f, want 9", r)
			}
		}
	}
	if circles != 1 {
		t.Errorf("contains markers = %d, want 1", circles)
	}
}

// TestRender_GeometryWithinViewBox 检查所有几何都落在 viewBox 内。
func TestRender_GeometryWithinViewBox(t *testing.T) {
	for _, dark := range []bool{false, true} {
		svg := renderSample(t, "bounds", sample, render.DefaultTheme(dark))
		els := inspect(t, svg)
		minX, minY, w, h := viewBox(t, svg)
		check := func(what string, x, y float64) {
			t.Helper()
			if x < minX-0.5 || x > minX+w+0.5 || y < minY-0.5 || y > minY+h+0.5 {
				t.Errorf("dark=%v: %s at (%.2f,%.2f) outside viewBox %.2f %.2f %.2f %.2f",
					dark, what, x, y, minX, minY, w, h)
			}
		}
		for _, e := range els {
			switch e.tag {
			case "rect":
				x, y := e.num("x")+e.dx, e.num("y")+e.dy
				check("rect", x, y)
				check("rect", x+e.num("width"), y+e.num("height"))
			case "circle":
				cx, cy, r := e.num("cx")+e.dx, e.num("cy")+e.dy, e.num("r")
				check("circle", cx-r, cy-r)
				check("circle", cx+r, cy+r)
			case "text":
				check("text", e.num("x")+e.dx, e.num("y")+e.dy)
			case "path":
				nums := numberRe.FindAllString(e.attrs["d"], -1)
				for i := 0; i+1 < len(nums); i += 2 {
					x, _ := strconv.ParseFloat(nums[i], 64)
					y, _ := strconv.ParseFloat(nums[i+1], 64)
					check("path", x+e.dx, y+e.dy)
				}
			}
		}
	}
}

// TestRender_BoxesDoNotOverlap 检查需求/元素方框互不重叠。
func TestRender_BoxesDoNotOverlap(t *testing.T) {
	for _, dark := range []bool{false, true} {
		svg := renderSample(t, "overlap", sample, render.DefaultTheme(dark))
		boxes := boxRects(inspect(t, svg))
		for i := 0; i < len(boxes); i++ {
			for j := i + 1; j < len(boxes); j++ {
				a, b := boxes[i], boxes[j]
				ax, ay := a.num("x"), a.num("y")
				bx, by := b.num("x"), b.num("y")
				if ax < bx+b.num("width")-1 && bx < ax+a.num("width")-1 &&
					ay < by+b.num("height")-1 && by < ay+a.num("height")-1 {
					t.Errorf("dark=%v: boxes %d and %d overlap", dark, i, j)
				}
			}
		}
	}
}

// TestRender_Themes 检查浅色与深色主题都能渲染，且文字颜色随主题变化。
func TestRender_Themes(t *testing.T) {
	light := renderSample(t, "light", sample, render.DefaultTheme(false))
	dark := renderSample(t, "dark", sample, render.DefaultTheme(true))
	if light == dark {
		t.Fatal("light and dark output are identical")
	}
	lightFill := textFill(t, light)
	darkFill := textFill(t, dark)
	if lightFill == darkFill {
		t.Fatalf("text fill identical across themes: %q", lightFill)
	}
	if !strings.HasPrefix(lightFill, "#") || !strings.HasPrefix(darkFill, "#") {
		t.Fatalf("unexpected text fills: %q / %q", lightFill, darkFill)
	}
}

// textFill 返回第一段文字的 fill。
func textFill(t *testing.T, svg string) string {
	t.Helper()
	for _, e := range inspect(t, svg) {
		if e.tag == "text" {
			return e.attrs["fill"]
		}
	}
	t.Fatal("no text element")
	return ""
}

// TestRender_Empty 检查没有节点时返回占位 SVG。
func TestRender_Empty(t *testing.T) {
	d, err := Parse("requirementDiagram\n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	svg, err := Render(d, render.DefaultTheme(false))
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("svgtest.Parse: %v", err)
	}
	if svg != render.EmptySVG() {
		t.Errorf("empty diagram should return EmptySVG")
	}
}

// TestRender_NilDiagram 检查 nil 图返回错误而不是 panic。
func TestRender_NilDiagram(t *testing.T) {
	if _, err := Render(nil, render.DefaultTheme(false)); err == nil {
		t.Fatal("Render(nil) succeeded, want error")
	}
}

// TestRender_Title 检查标题被画出来，并让画布变高。
func TestRender_Title(t *testing.T) {
	withTitle := renderSample(t, "title", "---\ntitle: 需求标题\n---\nrequirementDiagram\nrequirement r {\nid: x\n}\n", render.DefaultTheme(false))
	without := renderSample(t, "notitle", "requirementDiagram\nrequirement r {\nid: x\n}\n", render.DefaultTheme(false))
	if !strings.Contains(strings.Join(texts(inspect(t, withTitle)), "\n"), "需求标题") {
		t.Error("title text missing")
	}
	minX, minY, w, h1 := viewBox(t, withTitle)
	_, _, _, h2 := viewBox(t, without)
	if h1 <= h2 {
		t.Errorf("title should grow the canvas: %.2f vs %.2f", h1, h2)
	}
	// 标题必须落在 viewBox 内，并且水平居中。
	for _, e := range inspect(t, withTitle) {
		if e.tag != "text" || e.text != "需求标题" {
			continue
		}
		x, y := e.num("x")+e.dx, e.num("y")+e.dy
		if x < minX || x > minX+w || y < minY || y > minY+h1 {
			t.Errorf("title at (%.2f,%.2f) outside viewBox", x, y)
		}
		if math.Abs(x-(minX+w/2)) > 0.5 {
			t.Errorf("title x = %.2f, want centered at %.2f", x, minX+w/2)
		}
	}
}

// TestRender_DirectionLR 检查 LR 方向把图排成横向。
func TestRender_DirectionLR(t *testing.T) {
	src := `requirementDiagram
direction LR
requirement a {
id: 1
}
requirement b {
id: 2
}
a - contains -> b
`
	svg := renderSample(t, "lr", src, render.DefaultTheme(false))
	w, h := svgtest.ImageSize(mustParse(t, svg))
	if w <= h {
		t.Errorf("LR layout should be wider than tall: %.1f x %.1f", w, h)
	}
}

// TestRender_UndefinedRelationSkipped 检查指向未定义节点的关系被跳过。
func TestRender_UndefinedRelationSkipped(t *testing.T) {
	src := `requirementDiagram
requirement a {
id: 1
}
a - contains -> ghost
`
	svg := renderSample(t, "ghost", src, render.DefaultTheme(false))
	if n := len(boxRects(inspect(t, svg))); n != 1 {
		t.Errorf("box rects = %d, want 1", n)
	}
}

// TestRender_SelfLoop 检查自环关系不会让渲染失败。
func TestRender_SelfLoop(t *testing.T) {
	src := `requirementDiagram
requirement a {
id: 1
}
a - traces -> a
`
	svg := renderSample(t, "selfloop", src, render.DefaultTheme(false))
	if !strings.Contains(strings.Join(texts(inspect(t, svg)), "\n"), "<<traces>>") {
		t.Error("self-loop label missing")
	}
}

// TestRender_StyleApplied 检查 style 语句的颜色落到方框上。
func TestRender_StyleApplied(t *testing.T) {
	src := `requirementDiagram
requirement a {
id: 1
}
style a fill:#ffcc00,stroke:#123456
`
	svg := renderSample(t, "style", src, render.DefaultTheme(false))
	var found bool
	for _, e := range boxRects(inspect(t, svg)) {
		if e.attrs["fill"] == "#ffcc00" && e.attrs["stroke"] == "#123456" {
			found = true
		}
	}
	if !found {
		t.Errorf("styled box not found in output:\n%s", svg)
	}
}

// TestRender_EstimatorMetrics 保证宽度估算器下也能通过子集校验
// （MERMAID_TEXT_METRICS=estimator 由外部环境变量切换）。
func TestRender_EstimatorMetrics(t *testing.T) {
	renderSample(t, "metrics", sample, render.DefaultTheme(false))
}

func mustParse(t *testing.T, svg string) *svgtest.Doc {
	t.Helper()
	doc, err := svgtest.Parse([]byte(svg))
	if err != nil {
		t.Fatalf("svgtest.Parse: %v", err)
	}
	return doc
}

// viewBox 返回 SVG 的 viewBox 四个数值。
func viewBox(t *testing.T, svg string) (minX, minY, w, h float64) {
	t.Helper()
	re := regexp.MustCompile(`viewBox="([-\d.]+) ([-\d.]+) ([-\d.]+) ([-\d.]+)"`)
	m := re.FindStringSubmatch(svg)
	if m == nil {
		t.Fatalf("no viewBox in %s", svg)
	}
	v := make([]float64, 4)
	for i := range v {
		v[i], _ = strconv.ParseFloat(m[i+1], 64)
	}
	return v[0], v[1], v[2], v[3]
}

// TestRender_TextFitsInsideBoxes 用与渲染器相同的度量重建每段文字的
// 包围盒，检查它没有溢出所属方框（防止正文被边框裁掉）。
func TestRender_TextFitsInsideBoxes(t *testing.T) {
	for _, dark := range []bool{false, true} {
		svg := renderSample(t, "fit", sample, render.DefaultTheme(dark))
		els := inspect(t, svg)
		boxes := boxRects(els)
		for _, e := range els {
			if e.tag != "text" {
				continue
			}
			size := e.num("font-size")
			bold := e.attrs["font-weight"] != ""
			w := text.Measure(e.text, text.Style{Family: render.DefaultTheme(dark).FontFamily, Size: size, Bold: bold})
			baseline := e.num("y") + e.dy
			x := e.num("x") + e.dx
			var host *el
			for i := range boxes {
				b := boxes[i]
				top, bottom := b.num("y"), b.num("y")+b.num("height")
				left, right := b.num("x"), b.num("x")+b.num("width")
				if baseline > top && baseline < bottom && x > left && x < right {
					host = &boxes[i]
					break
				}
			}
			if host == nil {
				continue // 关系标签有自己的底板，单独检查
			}
			if x-w/2 < host.num("x")-1 || x+w/2 > host.num("x")+host.num("width")+1 {
				t.Errorf("dark=%v: text %q (w=%.1f) overflows its box", dark, e.text, w)
			}
		}
	}
}

// TestFallbackLayout_PlacesNodes 检查 dagre 不可用时的降级布局
// 仍然把节点摆开并给出直线路由。
func TestFallbackLayout_PlacesNodes(t *testing.T) {
	g := graph.NewWithOptions(graph.Options{Directed: true, Multigraph: true})
	a := &dagre.NodeLabel{Width: 100, Height: 50}
	b := &dagre.NodeLabel{Width: 100, Height: 50}
	g.SetNode("a", a)
	g.SetNode("b", b)
	e := &dagre.EdgeLabel{}
	g.SetEdge("a", "b", e, "e1")

	fallbackLayout(g, false, 40, 60)
	if a.X == b.X && a.Y == b.Y {
		t.Fatal("fallback layout left both nodes at the same place")
	}
	if len(e.Points) != 2 {
		t.Fatalf("edge points = %d, want 2", len(e.Points))
	}
	if a.Y >= b.Y {
		t.Errorf("TB fallback should stack b below a: %.2f vs %.2f", a.Y, b.Y)
	}
}

// TestRenderWithOptions_Padding 检查外边距参数生效。
func TestRenderWithOptions_Padding(t *testing.T) {
	d, err := Parse("requirementDiagram\nrequirement r {\nid: x\n}\n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	small, err := RenderWithOptions(d, render.DefaultTheme(false), Options{Padding: 5})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	big, err := RenderWithOptions(d, render.DefaultTheme(false), Options{Padding: 40})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	_, _, w1, h1 := viewBox(t, small)
	_, _, w2, h2 := viewBox(t, big)
	if w2 <= w1 || h2 <= h1 {
		t.Errorf("padding should grow the canvas: %.1fx%.1f vs %.1fx%.1f", w1, h1, w2, h2)
	}
}
