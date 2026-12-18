package sankey

import (
	"encoding/xml"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/xmengnet/go-mermaid/internal/svgtest"
	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// svgShape 是测试里用到的元素快照。
type svgShape struct {
	tag    string
	attrs  map[string]string
	text   string
	nums   []float64 // path 的 d 或 polygon 的 points 里的数值
	class  string
	fill   string
	stroke string
}

type svgDoc struct {
	minX, minY, w, h float64
	shapes           []svgShape
}

func atof(t *testing.T, s string) float64 {
	t.Helper()
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		t.Fatalf("解析数值 %q: %v", s, err)
	}
	return v
}

// scanNumbers 从 path 的 d 或 points 里抽出全部数值。
func scanNumbers(s string) []float64 {
	var out []float64
	i := 0
	for i < len(s) {
		c := s[i]
		if c >= '0' && c <= '9' || c == '-' || c == '+' || c == '.' {
			j := i
			if s[j] == '-' || s[j] == '+' {
				j++
			}
			for j < len(s) && (s[j] >= '0' && s[j] <= '9' || s[j] == '.') {
				j++
			}
			if v, err := strconv.ParseFloat(s[i:j], 64); err == nil {
				out = append(out, v)
			}
			i = j
			continue
		}
		i++
	}
	return out
}

func inspect(t *testing.T, svg string) *svgDoc {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(svg))
	doc := &svgDoc{}
	var stack []string
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("解析 SVG: %v\n%s", err, svg)
		}
		switch e := tok.(type) {
		case xml.StartElement:
			attrs := make(map[string]string, len(e.Attr))
			for _, a := range e.Attr {
				attrs[a.Name.Local] = a.Value
			}
			stack = append(stack, e.Name.Local)
			if e.Name.Local == "svg" {
				f := strings.Fields(attrs["viewBox"])
				if len(f) != 4 {
					t.Fatalf("viewBox = %q", attrs["viewBox"])
				}
				doc.minX, doc.minY = atof(t, f[0]), atof(t, f[1])
				doc.w, doc.h = atof(t, f[2]), atof(t, f[3])
				continue
			}
			sh := svgShape{
				tag: e.Name.Local, attrs: attrs,
				class: attrs["class"], fill: attrs["fill"], stroke: attrs["stroke"],
			}
			if d, ok := attrs["d"]; ok {
				sh.nums = scanNumbers(d)
			}
			if p, ok := attrs["points"]; ok {
				sh.nums = scanNumbers(p)
			}
			doc.shapes = append(doc.shapes, sh)
		case xml.CharData:
			if len(stack) > 0 && stack[len(stack)-1] == "text" && len(doc.shapes) > 0 {
				doc.shapes[len(doc.shapes)-1].text += string(e)
			}
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	return doc
}

func (d *svgDoc) byTag(tag string) []svgShape {
	var out []svgShape
	for _, s := range d.shapes {
		if s.tag == tag {
			out = append(out, s)
		}
	}
	return out
}

func (d *svgDoc) texts() []string {
	var out []string
	for _, s := range d.shapes {
		if s.tag == "text" {
			out = append(out, s.text)
		}
	}
	return out
}

func (d *svgDoc) hasText(want string) bool {
	for _, s := range d.texts() {
		if s == want {
			return true
		}
	}
	return false
}

// checkInside 断言所有几何与文字都落在 viewBox 内。
func checkInside(t *testing.T, d *svgDoc) {
	t.Helper()
	const tol = 1.0
	right, bottom := d.minX+d.w, d.minY+d.h
	fail := func(what string, x0, y0, x1, y1 float64) {
		t.Helper()
		if x0 < d.minX-tol || y0 < d.minY-tol || x1 > right+tol || y1 > bottom+tol {
			t.Errorf("%s 越界: (%.2f,%.2f)-(%.2f,%.2f) 不在 viewBox (%.2f,%.2f)-(%.2f,%.2f) 内",
				what, x0, y0, x1, y1, d.minX, d.minY, right, bottom)
		}
	}
	for _, s := range d.shapes {
		switch s.tag {
		case "rect":
			x, y := atof(t, s.attrs["x"]), atof(t, s.attrs["y"])
			w, h := atof(t, s.attrs["width"]), atof(t, s.attrs["height"])
			fail("rect", x, y, x+w, y+h)
		case "circle":
			cx, cy := atof(t, s.attrs["cx"]), atof(t, s.attrs["cy"])
			r := atof(t, s.attrs["r"])
			fail("circle", cx-r, cy-r, cx+r, cy+r)
		case "path":
			if len(s.nums) < 2 {
				continue
			}
			xs, ys := evenOf(s.nums), oddOf(s.nums)
			fail("path", minOf(xs), minOf(ys), maxOf(xs), maxOf(ys))
		case "polygon", "polyline":
			if len(s.nums) < 2 {
				continue
			}
			xs, ys := evenOf(s.nums), oddOf(s.nums)
			fail(s.tag, minOf(xs), minOf(ys), maxOf(xs), maxOf(ys))
		case "text":
			x, y := atof(t, s.attrs["x"]), atof(t, s.attrs["y"])
			size := atof(t, s.attrs["font-size"])
			w := text.Measure(s.text, text.Style{Family: s.attrs["font-family"], Size: size})
			left := x
			switch s.attrs["text-anchor"] {
			case "start":
				left = x
			case "end":
				left = x - w
			default:
				left = x - w/2
			}
			fail("text "+strconv.Quote(s.text), left, y-size*0.85, left+w, y+size*0.3)
		}
	}
}

// evenOf 取偶数下标的数值（x 坐标）。
func evenOf(v []float64) []float64 {
	out := make([]float64, 0, len(v)/2+1)
	for i := 0; i < len(v); i += 2 {
		out = append(out, v[i])
	}
	return out
}

// oddOf 取奇数下标的数值（y 坐标）。
func oddOf(v []float64) []float64 {
	out := make([]float64, 0, len(v)/2+1)
	for i := 1; i < len(v); i += 2 {
		out = append(out, v[i])
	}
	return out
}

func minOf(v []float64) float64 {
	m := math.Inf(1)
	for _, x := range v {
		if x < m {
			m = x
		}
	}
	return m
}

func maxOf(v []float64) float64 {
	m := math.Inf(-1)
	for _, x := range v {
		if x > m {
			m = x
		}
	}
	return m
}

func renderOK(t *testing.T, d *Diagram, th render.Theme) (*svgDoc, string) {
	t.Helper()
	svg, err := Render(d, th)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("svgtest.Parse: %v\n%s", err, svg)
	}
	return inspect(t, svg), svg
}

const chainSrc = `sankey-beta
A,B,10
B,C,6
B,D,4
`

func TestRender_Chain(t *testing.T) {
	d := mustParse(t, chainSrc)
	doc, svg := renderOK(t, d, render.DefaultTheme(false))
	checkInside(t, doc)

	if got := len(doc.byTag("rect")); got != 4 {
		t.Errorf("rect 数量 = %d, want 4（4 个节点条）\n%s", got, svg)
	}
	if got := len(doc.byTag("path")); got != 3 {
		t.Errorf("path 数量 = %d, want 3（3 条流量）\n%s", got, svg)
	}
	for _, want := range []string{"A", "B", "C", "D"} {
		if !doc.hasText(want) {
			t.Errorf("缺少节点标签 %q，实际文本 %v", want, doc.texts())
		}
	}
	// 显示数值时每个节点还有一行数值。
	if !doc.hasText("10") || !doc.hasText("6") || !doc.hasText("4") {
		t.Errorf("缺少数值标签，实际文本 %v", doc.texts())
	}
}

func TestRender_ColumnLayout(t *testing.T) {
	d := mustParse(t, chainSrc)
	doc, _ := renderOK(t, d, render.DefaultTheme(false))
	rects := doc.byTag("rect")
	if len(rects) != 4 {
		t.Fatalf("rect 数量 = %d", len(rects))
	}
	// 节点按 A,B,C,D 顺序绘制：A 在第 0 列，B 在第 1 列，C/D 在第 2 列。
	x := func(i int) float64 { return atof(t, rects[i].attrs["x"]) }
	if !(x(0) < x(1) && x(1) < x(2)) {
		t.Errorf("列横坐标未递增: %v %v %v", x(0), x(1), x(2))
	}
	if math.Abs(x(2)-x(3)) > 0.01 {
		t.Errorf("同列节点横坐标应相同: %v vs %v", x(2), x(3))
	}
	// 节点条宽度等于 nodeWidth。
	for i, r := range rects {
		if w := atof(t, r.attrs["width"]); math.Abs(w-10) > 0.01 {
			t.Errorf("rects[%d].width = %v, want 10", i, w)
		}
	}
	// 高度与流量成正比：B 的流量 10，C 是 6，D 是 4。
	h := func(i int) float64 { return atof(t, rects[i].attrs["height"]) }
	if !(h(1) > h(2) && h(2) > h(3)) {
		t.Errorf("节点高度未按流量递减: %v %v %v", h(1), h(2), h(3))
	}
	if math.Abs(h(2)/h(3)-6.0/4.0) > 0.05 {
		t.Errorf("C/D 高度比 = %v, want 1.5", h(2)/h(3))
	}
}

func TestRender_LinkGeometry(t *testing.T) {
	d := mustParse(t, chainSrc)
	doc, _ := renderOK(t, d, render.DefaultTheme(false))
	rects := doc.byTag("rect")
	paths := doc.byTag("path")
	if len(paths) != 3 {
		t.Fatalf("path 数量 = %d", len(paths))
	}
	// 第一条流量 A→B：起点在 A 的右边缘，终点在 B 的左边缘。
	aRight := atof(t, rects[0].attrs["x"]) + atof(t, rects[0].attrs["width"])
	bLeft := atof(t, rects[1].attrs["x"])
	p := paths[0].nums
	if len(p) != 8 {
		t.Fatalf("path 数值个数 = %d, want 8 (%v)", len(p), p)
	}
	if math.Abs(p[0]-aRight) > 0.02 {
		t.Errorf("流量起点 x = %v, want %v", p[0], aRight)
	}
	if math.Abs(p[6]-bLeft) > 0.02 {
		t.Errorf("流量终点 x = %v, want %v", p[6], bLeft)
	}
	// 控制点在中点，形成平滑的带状曲线。
	if math.Abs(p[2]-(p[0]+p[6])/2) > 0.02 || math.Abs(p[4]-(p[0]+p[6])/2) > 0.02 {
		t.Errorf("控制点 x 不在中点: %v %v", p[2], p[4])
	}
	// 描边宽度等于流量厚度（A→B 的 10 是 B 的全部流入，厚度等于 B 的高度）。
	if w := atof(t, paths[0].attrs["stroke-width"]); math.Abs(w-atof(t, rects[1].attrs["height"])) > 0.05 {
		t.Errorf("流量厚度 = %v, want %v", w, atof(t, rects[1].attrs["height"]))
	}
	if got := paths[0].attrs["stroke-opacity"]; got != "0.5" {
		t.Errorf("stroke-opacity = %q, want 0.5", got)
	}
}

func TestRender_HideValues(t *testing.T) {
	d := mustParse(t, chainSrc)
	d.Config.HideValues = true
	doc, _ := renderOK(t, d, render.DefaultTheme(false))
	if doc.hasText("10") {
		t.Errorf("HideValues 时不应出现数值标签: %v", doc.texts())
	}
	if !doc.hasText("A") {
		t.Errorf("缺少节点标签: %v", doc.texts())
	}
}

func TestRender_PrefixSuffix(t *testing.T) {
	d := mustParse(t, chainSrc)
	d.Config.Prefix = "$"
	d.Config.Suffix = " kWh"
	doc, _ := renderOK(t, d, render.DefaultTheme(false))
	if !doc.hasText("$10 kWh") {
		t.Errorf("缺少带前后缀的数值标签: %v", doc.texts())
	}
}

func TestRender_ValueRounding(t *testing.T) {
	d := mustParse(t, "sankey\nA,B,1.239\n")
	doc, _ := renderOK(t, d, render.DefaultTheme(false))
	if !doc.hasText("1.24") {
		t.Errorf("数值未按两位小数取整: %v", doc.texts())
	}
}

func TestRender_NodeColors(t *testing.T) {
	d := mustParse(t, chainSrc)
	d.Config.NodeColors = map[string]string{"B": "#123456"}
	doc, _ := renderOK(t, d, render.DefaultTheme(false))
	var found bool
	for _, r := range doc.byTag("rect") {
		if r.fill == "#123456" {
			found = true
		}
	}
	if !found {
		t.Errorf("nodeColors 未生效: %v", doc.byTag("rect"))
	}
}

func TestRender_LinkColor(t *testing.T) {
	d := mustParse(t, chainSrc)
	th := render.DefaultTheme(false)

	// source：流量颜色等于源节点颜色。
	d.Config.LinkColor = "source"
	doc, _ := renderOK(t, d, th)
	rects := doc.byTag("rect")
	paths := doc.byTag("path")
	if paths[0].stroke != rects[0].fill {
		t.Errorf("linkColor=source 时流量颜色 %q != 源节点颜色 %q", paths[0].stroke, rects[0].fill)
	}

	// target：流量颜色等于目标节点颜色。
	d.Config.LinkColor = "target"
	doc, _ = renderOK(t, d, th)
	rects = doc.byTag("rect")
	paths = doc.byTag("path")
	if paths[0].stroke != rects[1].fill {
		t.Errorf("linkColor=target 时流量颜色 %q != 目标节点颜色 %q", paths[0].stroke, rects[1].fill)
	}

	// 字面颜色。
	d.Config.LinkColor = "#abcdef"
	doc, _ = renderOK(t, d, th)
	for _, p := range doc.byTag("path") {
		if p.stroke != "#abcdef" {
			t.Errorf("linkColor 字面值未生效: %q", p.stroke)
		}
	}

	// gradient 退化为 source 颜色（保守子集里没有 linearGradient）。
	d.Config.LinkColor = "gradient"
	doc, _ = renderOK(t, d, th)
	rects = doc.byTag("rect")
	paths = doc.byTag("path")
	if paths[0].stroke != rects[0].fill {
		t.Errorf("linkColor=gradient 应退化为源节点颜色: %q vs %q", paths[0].stroke, rects[0].fill)
	}
}

func TestRender_NodeAlignment(t *testing.T) {
	// 图 1：A→B→C 与 A→D。D 是深度 1 的汇点，left 把它留在第 1 列，
	// justify 把它推到最后一列。
	src1 := `sankey
A,B,1
B,C,1
A,D,1
`
	// 图 2：A→B→C→D 与 X→D。X 是高度 1 的源点，justify/left 把它留在
	// 第 0 列，right/center 把它推到第 2 列。
	src2 := `sankey
A,B,1
B,C,1
C,D,1
X,D,1
`
	xOf := func(src, mode string, index int) float64 {
		d := mustParse(t, src)
		d.Config.NodeAlignment = mode
		doc, _ := renderOK(t, d, render.DefaultTheme(false))
		rects := doc.byTag("rect")
		if index >= len(rects) {
			t.Fatalf("rect 数量 = %d, want > %d", len(rects), index)
		}
		return atof(t, rects[index].attrs["x"])
	}

	// 图 1 的节点顺序是 A,B,C,D，D 的下标是 3。
	if left, justify := xOf(src1, "left", 3), xOf(src1, "justify", 3); !(left < justify) {
		t.Errorf("left 应把汇点留在原列: left=%v justify=%v", left, justify)
	}
	// 图 2 的节点顺序是 A,B,C,D,X，X 的下标是 4。
	if right, justify := xOf(src2, "right", 4), xOf(src2, "justify", 4); !(right > justify) {
		t.Errorf("right 应把源点推到右侧: right=%v justify=%v", right, justify)
	}
	if center, justify := xOf(src2, "center", 4), xOf(src2, "justify", 4); !(center > justify) {
		t.Errorf("center 应把源点推到右侧: center=%v justify=%v", center, justify)
	}
	// 四种对齐都必须落在 viewBox 内。
	for _, mode := range []string{"justify", "left", "right", "center"} {
		d := mustParse(t, src2)
		d.Config.NodeAlignment = mode
		doc, _ := renderOK(t, d, render.DefaultTheme(false))
		checkInside(t, doc)
	}
}

func TestRender_LabelStyleOutlined(t *testing.T) {
	d := mustParse(t, chainSrc)
	d.Config.LabelStyle = "outlined"
	doc, _ := renderOK(t, d, render.DefaultTheme(false))
	var bg int
	for _, r := range doc.byTag("rect") {
		if r.class == "sankey-label-bg" {
			bg++
		}
	}
	if bg != 4 {
		t.Errorf("outlined 模式的底色矩形数量 = %d, want 4", bg)
	}
}

func TestRender_Title(t *testing.T) {
	d := mustParse(t, "---\ntitle: 能源流向\n---\nsankey\nA,B,1\n")
	doc, _ := renderOK(t, d, render.DefaultTheme(false))
	if !doc.hasText("能源流向") {
		t.Errorf("缺少标题: %v", doc.texts())
	}
	checkInside(t, doc)
}

func TestRender_Themes(t *testing.T) {
	d := mustParse(t, chainSrc)
	light, _ := renderOK(t, d, render.DefaultTheme(false))
	dark, _ := renderOK(t, d, render.DefaultTheme(true))
	checkInside(t, light)
	checkInside(t, dark)

	lightText := light.byTag("text")[0]
	darkText := dark.byTag("text")[0]
	if lightText.fill == darkText.fill {
		t.Errorf("深浅主题的文字颜色相同: %q", lightText.fill)
	}
	// 节点颜色来自 render.Theme.Palette，深浅主题共用同一套 Tableau10，
	// 因此这里只断言两套主题都能画出全部节点。
	if len(light.byTag("rect")) != len(dark.byTag("rect")) {
		t.Errorf("深浅主题的节点数量不同: %d vs %d",
			len(light.byTag("rect")), len(dark.byTag("rect")))
	}
}

func TestRender_Empty(t *testing.T) {
	d := mustParse(t, "sankey\n")
	svg, err := Render(d, render.DefaultTheme(false))
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("svgtest.Parse: %v", err)
	}
	if strings.Contains(svg, "<rect") {
		t.Errorf("空图不应绘制节点: %s", svg)
	}
}

func TestRender_NilDiagram(t *testing.T) {
	if _, err := Render(nil, render.DefaultTheme(false)); err == nil {
		t.Fatal("Render(nil) 应当报错")
	}
}

func TestRender_ZeroValueTheme(t *testing.T) {
	d := mustParse(t, chainSrc)
	doc, _ := renderOK(t, d, render.Theme{})
	checkInside(t, doc)
	if len(doc.byTag("rect")) != 4 {
		t.Errorf("零值主题下节点数量 = %d", len(doc.byTag("rect")))
	}
}

func TestRender_Deterministic(t *testing.T) {
	d := mustParse(t, chainSrc)
	first, err := Render(d, render.DefaultTheme(false))
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	second, err := Render(d, render.DefaultTheme(false))
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if first != second {
		t.Error("同一张图两次渲染结果不一致")
	}
}

// TestRender_ExampleFile 保证随仓库发布的 examples/sankey.mmd 始终可解析、
// 可渲染，并且几何都落在 viewBox 内。
func TestRender_ExampleFile(t *testing.T) {
	src, err := os.ReadFile("../examples/sankey.mmd")
	if err != nil {
		t.Fatalf("读取示例文件: %v", err)
	}
	d, err := Parse(string(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if d.Title == "" {
		t.Error("示例文件的 front-matter title 没有被解析出来")
	}
	if len(d.Nodes) == 0 || len(d.Links) == 0 {
		t.Fatalf("示例文件解析出 %d 个节点、%d 条流量", len(d.Nodes), len(d.Links))
	}
	for _, dark := range []bool{false, true} {
		doc, _ := renderOK(t, d, render.DefaultTheme(dark))
		checkInside(t, doc)
		if got := len(doc.byTag("rect")); got != len(d.Nodes) {
			t.Errorf("dark=%v 时节点条数量 = %d, want %d", dark, got, len(d.Nodes))
		}
		if got := len(doc.byTag("path")); got != len(d.Links) {
			t.Errorf("dark=%v 时流量数量 = %d, want %d", dark, got, len(d.Links))
		}
	}
}

func TestRender_CircularLink(t *testing.T) {
	d := mustParse(t, "sankey\nA,B,1\nB,A,1\n")
	if _, err := Render(d, render.DefaultTheme(false)); err == nil {
		t.Fatal("循环流量应当报错，而不是画出畸形几何")
	}
}

func TestRender_SingleLink(t *testing.T) {
	d := mustParse(t, "sankey\nA,B,1\n")
	doc, _ := renderOK(t, d, render.DefaultTheme(false))
	checkInside(t, doc)
	if got := len(doc.byTag("rect")); got != 2 {
		t.Errorf("节点条数量 = %d, want 2", got)
	}
	if got := len(doc.byTag("path")); got != 1 {
		t.Errorf("流量数量 = %d, want 1", got)
	}
}
