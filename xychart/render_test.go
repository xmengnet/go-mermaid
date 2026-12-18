package xychart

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
)

// shape 是 SVG 里的一个元素，ox/oy 是祖先 translate 累积的偏移。
type shape struct {
	tag    string
	attrs  map[string]string
	text   string
	ox, oy float64
}

// svgDoc 是测试用的轻量 SVG 视图。
type svgDoc struct {
	w, h   float64
	shapes []shape
}

func atof(t *testing.T, s string) float64 {
	t.Helper()
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		t.Fatalf("解析数值 %q: %v", s, err)
	}
	return v
}

// parseTranslate 从 transform 里取出 translate 的偏移。
func parseTranslate(s string) (float64, float64) {
	i := strings.Index(s, "translate(")
	if i < 0 {
		return 0, 0
	}
	rest := s[i+len("translate("):]
	j := strings.IndexByte(rest, ')')
	if j < 0 {
		return 0, 0
	}
	f := strings.FieldsFunc(rest[:j], func(r rune) bool { return r == ',' || r == ' ' })
	if len(f) < 2 {
		return 0, 0
	}
	x, _ := strconv.ParseFloat(f[0], 64)
	y, _ := strconv.ParseFloat(f[1], 64)
	return x, y
}

// inspect 解析渲染结果，并校验它只使用保守 SVG 子集。
func inspect(t *testing.T, svg string) *svgDoc {
	t.Helper()
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("svgtest.Parse: %v\n%s", err, svg)
	}
	dec := xml.NewDecoder(strings.NewReader(svg))
	doc := &svgDoc{}
	var stack []string
	var offsets [][2]float64
	curX, curY := 0.0, 0.0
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
			if e.Name.Local == "g" {
				dx, dy := parseTranslate(attrs["transform"])
				curX += dx
				curY += dy
				offsets = append(offsets, [2]float64{dx, dy})
			}
			if e.Name.Local == "svg" {
				f := strings.Fields(attrs["viewBox"])
				if len(f) != 4 {
					t.Fatalf("viewBox = %q", attrs["viewBox"])
				}
				doc.w, doc.h = atof(t, f[2]), atof(t, f[3])
				continue
			}
			doc.shapes = append(doc.shapes, shape{
				tag: e.Name.Local, attrs: attrs, ox: curX, oy: curY,
			})
		case xml.CharData:
			if len(stack) > 0 && stack[len(stack)-1] == "text" && len(doc.shapes) > 0 {
				doc.shapes[len(doc.shapes)-1].text += string(e)
			}
		case xml.EndElement:
			if e.Name.Local == "g" && len(offsets) > 0 {
				last := offsets[len(offsets)-1]
				curX -= last[0]
				curY -= last[1]
				offsets = offsets[:len(offsets)-1]
			}
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	return doc
}

// byClass 返回带指定 class 的元素。
func (d *svgDoc) byClass(class string) []shape {
	var out []shape
	for _, s := range d.shapes {
		if s.attrs["class"] == class {
			out = append(out, s)
		}
	}
	return out
}

// byTag 返回指定标签的元素。
func (d *svgDoc) byTag(tag string) []shape {
	var out []shape
	for _, s := range d.shapes {
		if s.tag == tag {
			out = append(out, s)
		}
	}
	return out
}

// texts 返回全部文字内容。
func (d *svgDoc) texts() []string {
	var out []string
	for _, s := range d.shapes {
		if s.tag == "text" {
			out = append(out, s.text)
		}
	}
	return out
}

// hasText 报告是否存在完全等于 s 的文字。
func (d *svgDoc) hasText(s string) bool {
	for _, t := range d.texts() {
		if t == s {
			return true
		}
	}
	return false
}

// pathPoints 从 path 的 d 属性里抽出 "M x,y L x,y" 形式的顶点。
func pathPoints(t *testing.T, d string) [][2]float64 {
	t.Helper()
	var out [][2]float64
	fields := strings.Fields(d)
	for i := 0; i < len(fields); i++ {
		if fields[i] != "M" && fields[i] != "L" {
			continue
		}
		if i+1 >= len(fields) {
			break
		}
		xy := strings.Split(fields[i+1], ",")
		if len(xy) != 2 {
			t.Fatalf("path 顶点 %q 不是 x,y", fields[i+1])
		}
		out = append(out, [2]float64{atof(t, xy[0]), atof(t, xy[1])})
	}
	return out
}

// plotArea 从两条轴线推出绘图区边界。
func plotArea(t *testing.T, d *svgDoc) (x0, y0, x1, y1 float64) {
	t.Helper()
	var haveH, haveV bool
	for _, s := range d.byClass("axis-line") {
		pts := pathPoints(t, s.attrs["d"])
		if len(pts) < 2 {
			continue
		}
		a, b := pts[0], pts[len(pts)-1]
		switch {
		case math.Abs(a[1]-b[1]) < 0.01:
			x0, x1 = math.Min(a[0], b[0]), math.Max(a[0], b[0])
			haveH = true
		case math.Abs(a[0]-b[0]) < 0.01:
			y0, y1 = math.Min(a[1], b[1]), math.Max(a[1], b[1])
			haveV = true
		}
	}
	if !haveH || !haveV {
		t.Fatalf("找不到完整的轴线（h=%v v=%v）", haveH, haveV)
	}
	return
}

// rectOf 返回 rect 元素的 x/y/w/h。
func rectOf(t *testing.T, s shape) (x, y, w, h float64) {
	t.Helper()
	return atof(t, s.attrs["x"]) + s.ox, atof(t, s.attrs["y"]) + s.oy,
		atof(t, s.attrs["width"]), atof(t, s.attrs["height"])
}

// circleOf 返回 circle 元素的 cx/cy/r。
func circleOf(t *testing.T, s shape) (cx, cy, r float64) {
	t.Helper()
	return atof(t, s.attrs["cx"]) + s.ox, atof(t, s.attrs["cy"]) + s.oy, atof(t, s.attrs["r"])
}

// within 判断 (x,y) 是否落在矩形内（带容差）。
func within(x, y, x0, y0, x1, y1, tol float64) bool {
	return x >= x0-tol && x <= x1+tol && y >= y0-tol && y <= y1+tol
}

const exampleSrc = `xychart-beta
    title "Sales Revenue"
    x-axis "Month" [jan, feb, mar, apr, may, jun, jul, aug, sep, oct, nov, dec]
    y-axis "Revenue (in $)" 4000 --> 11000
    bar "Bars" [5000, 6000, 7500, 8200, 9500, 10500, 11000, 10200, 9200, 8500, 7000, 6000]
    line "Trend" [5000, 6000, 7500, 8200, 9500, 10500, 11000, 10200, 9200, 8500, 7000, 6000]`

func renderExample(t *testing.T, src string, dark bool) *svgDoc {
	t.Helper()
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	svg, err := Render(d, render.DefaultTheme(dark))
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	return inspect(t, svg)
}

func TestRender_Example_Vertical(t *testing.T) {
	doc := renderExample(t, exampleSrc, false)

	if doc.w != 700 || doc.h != 500 {
		t.Errorf("viewBox = %vx%v, want 700x500", doc.w, doc.h)
	}

	bars := doc.byClass("bar")
	if len(bars) != 12 {
		t.Fatalf("bars = %d, want 12", len(bars))
	}
	points := doc.byClass("data-point")
	if len(points) != 12 {
		t.Fatalf("data points = %d, want 12", len(points))
	}

	x0, y0, x1, y1 := plotArea(t, doc)
	for i, b := range bars {
		x, y, w, h := rectOf(t, b)
		if w <= 0 || h <= 0 {
			t.Errorf("bar[%d] 尺寸非法: w=%v h=%v", i, w, h)
		}
		if x < x0-1 || x+w > x1+1 {
			t.Errorf("bar[%d] 横向越界: x=%v..%v, plot=%v..%v", i, x, x+w, x0, x1)
		}
		if y < y0-1 || y+h > y1+1 {
			t.Errorf("bar[%d] 纵向越界: y=%v..%v, plot=%v..%v", i, y, y+h, y0, y1)
		}
		if math.Abs(y+h-y1) > 1 {
			t.Errorf("bar[%d] 底边 %v 未贴住绘图区底边 %v", i, y+h, y1)
		}
	}
	for i, p := range points {
		cx, cy, r := circleOf(t, p)
		if r <= 0 {
			t.Errorf("point[%d] 半径 = %v", i, r)
		}
		if !within(cx, cy, x0, y0, x1, y1, 1) {
			t.Errorf("point[%d] 越界: (%v,%v), plot=%v,%v..%v,%v", i, cx, cy, x0, y0, x1, y1)
		}
	}

	// 文本内容：标题、轴标题、类别、图例。
	for _, want := range []string{
		"Sales Revenue", "Month", "Revenue (in $)", "Bars", "Trend",
		"jan", "feb", "dec",
	} {
		if !doc.hasText(want) {
			t.Errorf("缺少文字 %q", want)
		}
	}
}

func TestRender_YAxisTicks(t *testing.T) {
	doc := renderExample(t, exampleSrc, false)
	// 4000 --> 11000 按 d3 规则得到 500 的步长，共 15 个刻度。
	var labels []string
	for _, s := range doc.byClass("axis-label") {
		if s.attrs["text-anchor"] == "end" {
			labels = append(labels, s.text)
		}
	}
	if len(labels) != 15 {
		t.Fatalf("y 轴刻度 = %d (%v), want 15", len(labels), labels)
	}
	if labels[0] != "4000" || labels[len(labels)-1] != "11000" {
		t.Errorf("y 轴刻度范围 = %v..%v", labels[0], labels[len(labels)-1])
	}
	for i := 1; i < len(labels); i++ {
		prev := atof(t, labels[i-1])
		cur := atof(t, labels[i])
		if cur-prev != 500 {
			t.Errorf("刻度步长 = %v, want 500", cur-prev)
		}
	}
}

func TestRender_YAxisTicks_ZeroToHundred(t *testing.T) {
	doc := renderExample(t, "xychart\nx-axis [a, b]\ny-axis 0 --> 100\nbar [10, 20]", false)
	var labels []string
	for _, s := range doc.byClass("axis-label") {
		if s.attrs["text-anchor"] == "end" {
			labels = append(labels, s.text)
		}
	}
	if len(labels) != 11 {
		t.Fatalf("y 轴刻度 = %d (%v), want 11", len(labels), labels)
	}
	if labels[0] != "0" || labels[10] != "100" {
		t.Errorf("刻度 = %v", labels)
	}
}

func TestRender_YMapping_MonotonicAndLinear(t *testing.T) {
	doc := renderExample(t, exampleSrc, false)
	bars := doc.byClass("bar")
	values := []float64{5000, 6000, 7500, 8200, 9500, 10500, 11000, 10200, 9200, 8500, 7000, 6000}

	tops := make([]float64, len(bars))
	for i, b := range bars {
		_, y, _, _ := rectOf(t, b)
		tops[i] = y
	}
	// 数值越大，柱顶越靠上（y 越小）。
	for i := 1; i < 7; i++ {
		if !(tops[i] < tops[i-1]) {
			t.Errorf("bar[%d] 顶 %v 未高于 bar[%d] 顶 %v", i, tops[i], i-1, tops[i-1])
		}
	}
	// 线性映射：任意两点的 (Δy/Δv) 相同。
	slope := (tops[1] - tops[0]) / (values[1] - values[0])
	for i := 2; i < len(bars); i++ {
		got := (tops[i] - tops[0]) / (values[i] - values[0])
		if math.Abs(got-slope) > 1e-3 {
			t.Errorf("bar[%d] 斜率 = %v, want %v", i, got, slope)
		}
	}
	if slope >= 0 {
		t.Errorf("斜率 = %v, want < 0", slope)
	}
}

func TestRender_Horizontal(t *testing.T) {
	src := `xychart-beta horizontal
  title "Horizontal"
  x-axis [a, b, c]
  y-axis "value" 0 --> 100
  bar [10, 20, 30]
  line [5, 15, 25]`
	doc := renderExample(t, src, false)

	bars := doc.byClass("bar")
	if len(bars) != 3 {
		t.Fatalf("bars = %d, want 3", len(bars))
	}
	x0, y0, _, y1 := plotArea(t, doc)
	var widths []float64
	for i, b := range bars {
		x, y, w, h := rectOf(t, b)
		if math.Abs(x-x0) > 1 {
			t.Errorf("bar[%d] 左端 %v 未贴住绘图区左边 %v", i, x, x0)
		}
		if w <= 0 || h <= 0 {
			t.Errorf("bar[%d] 尺寸非法: w=%v h=%v", i, w, h)
		}
		if y < y0-1 || y+h > y1+1 {
			t.Errorf("bar[%d] 纵向越界: %v..%v, plot=%v..%v", i, y, y+h, y0, y1)
		}
		widths = append(widths, w)
	}
	// 数值越大，柱子越长。
	for i := 1; i < len(widths); i++ {
		if !(widths[i] > widths[i-1]) {
			t.Errorf("bar[%d] 长度 %v 未大于 bar[%d] 的 %v", i, widths[i], i-1, widths[i-1])
		}
	}
	// 类别沿竖直方向排布：三个柱子的 y 递增。
	for i := 1; i < len(bars); i++ {
		_, y0i, _, _ := rectOf(t, bars[i-1])
		_, y1i, _, _ := rectOf(t, bars[i])
		if !(y1i > y0i) {
			t.Errorf("bar[%d] 未排在 bar[%d] 下方", i, i-1)
		}
	}
	// 数值轴在顶部：刻度文字位于绘图区上方。
	for _, s := range doc.byClass("axis-label") {
		if s.attrs["text-anchor"] != "middle" {
			continue
		}
		y := atof(t, s.attrs["y"])
		if y > y0 {
			t.Errorf("顶部刻度 %q 的 y=%v 落在绘图区内（%v）", s.text, y, y0)
		}
	}
	if !doc.hasText("Horizontal") || !doc.hasText("value") {
		t.Errorf("缺少标题或轴标题: %v", doc.texts())
	}
}

func TestRender_LinearXAxis(t *testing.T) {
	src := "xychart\nx-axis 0 --> 10\ny-axis 0 --> 100\nline [10, 20, 30, 40, 50]"
	doc := renderExample(t, src, false)
	points := doc.byClass("data-point")
	if len(points) != 5 {
		t.Fatalf("points = %d, want 5", len(points))
	}
	x0, _, x1, _ := plotArea(t, doc)
	var xs []float64
	for _, p := range points {
		cx, _, _ := circleOf(t, p)
		xs = append(xs, cx)
	}
	// 5 个点等分 [0, 10]，首尾贴住绘图区两端（留 outerPadding）。
	if xs[0] > x0+40 || xs[4] < x1-40 {
		t.Errorf("x 范围 = %v..%v, plot = %v..%v", xs[0], xs[4], x0, x1)
	}
	step := xs[1] - xs[0]
	for i := 2; i < len(xs); i++ {
		if math.Abs((xs[i]-xs[i-1])-step) > 0.05 {
			t.Errorf("x 间距不均匀: %v vs %v", xs[i]-xs[i-1], step)
		}
	}
}

func TestRender_GridLines(t *testing.T) {
	doc := renderExample(t, exampleSrc, false)
	grid := doc.byClass("grid")
	// 网格线数量与 y 轴刻度一致。
	var yTicks int
	for _, s := range doc.byClass("axis-label") {
		if s.attrs["text-anchor"] == "end" {
			yTicks++
		}
	}
	if len(grid) != yTicks {
		t.Errorf("网格线 = %d, y 刻度 = %d", len(grid), yTicks)
	}
	x0, y0, x1, y1 := plotArea(t, doc)
	for i, g := range grid {
		pts := pathPoints(t, g.attrs["d"])
		if len(pts) != 2 {
			t.Fatalf("grid[%d] 顶点 = %d", i, len(pts))
		}
		if math.Abs(pts[0][0]-x0) > 1 || math.Abs(pts[1][0]-x1) > 1 {
			t.Errorf("grid[%d] 未横跨绘图区: %v..%v, plot=%v..%v", i, pts[0][0], pts[1][0], x0, x1)
		}
		if pts[0][1] < y0-1 || pts[0][1] > y1+1 {
			t.Errorf("grid[%d] y=%v 越界", i, pts[0][1])
		}
	}
}

func TestRender_DarkTheme(t *testing.T) {
	light := renderExample(t, exampleSrc, false)
	dark := renderExample(t, exampleSrc, true)

	// 深色主题下文字颜色必须比浅色主题更亮。
	lt := firstTextFill(t, light)
	dt := firstTextFill(t, dark)
	if luminance(t, lt) >= luminance(t, dt) {
		t.Errorf("浅色文字 %s 亮度 %v 未低于深色文字 %s 的 %v",
			lt, luminance(t, lt), dt, luminance(t, dt))
	}
	if luminance(t, dt) < 0.5 {
		t.Errorf("深色主题文字 %s 亮度 %v 过低", dt, luminance(t, dt))
	}
	if luminance(t, lt) > 0.5 {
		t.Errorf("浅色主题文字 %s 亮度 %v 过高", lt, luminance(t, lt))
	}

	// 两种主题下柱状颜色都来自调色板。
	pal := render.DefaultTheme(false).Palette
	for _, doc := range []*svgDoc{light, dark} {
		bars := doc.byClass("bar")
		if len(bars) == 0 {
			t.Fatal("没有柱子")
		}
		if got := bars[0].attrs["fill"]; got != pal[0] {
			t.Errorf("柱色 = %q, want %q", got, pal[0])
		}
	}
}

// firstTextFill 返回第一个文字元素的填充色。
func firstTextFill(t *testing.T, d *svgDoc) string {
	t.Helper()
	for _, s := range d.shapes {
		if s.tag == "text" {
			return s.attrs["fill"]
		}
	}
	t.Fatal("没有文字元素")
	return ""
}

// luminance 粗略计算 #rrggbb 的相对亮度（0..1）。
func luminance(t *testing.T, hex string) float64 {
	t.Helper()
	if len(hex) != 7 || hex[0] != '#' {
		t.Fatalf("颜色 %q 不是 #rrggbb", hex)
	}
	r := hexByte(t, hex[1:3])
	g := hexByte(t, hex[3:5])
	b := hexByte(t, hex[5:7])
	return (0.2126*r + 0.7152*g + 0.0722*b) / 255
}

// hexByte 把两位十六进制解析成 0..255 的浮点数。
func hexByte(t *testing.T, s string) float64 {
	t.Helper()
	v, err := strconv.ParseUint(s, 16, 8)
	if err != nil {
		t.Fatalf("解析十六进制 %q: %v", s, err)
	}
	return float64(v)
}

func TestRender_Background(t *testing.T) {
	d, err := Parse("xychart\nbar [1, 2]")
	if err != nil {
		t.Fatal(err)
	}
	th := render.DefaultTheme(true)
	th.Background = "#0d1117"
	svg, err := Render(d, th)
	if err != nil {
		t.Fatal(err)
	}
	doc := inspect(t, svg)
	bg := doc.byClass("xychart-background")
	if len(bg) != 1 {
		t.Fatalf("背景矩形 = %d, want 1", len(bg))
	}
	x, y, w, h := rectOf(t, bg[0])
	if x != 0 || y != 0 || w != 700 || h != 500 {
		t.Errorf("背景 = %v,%v %vx%v", x, y, w, h)
	}
	if bg[0].attrs["fill"] != "#0d1117" {
		t.Errorf("背景色 = %q", bg[0].attrs["fill"])
	}

	// 未设置 Background 时不画底色。
	doc = renderExample(t, "xychart\nbar [1, 2]", false)
	if len(doc.byClass("xychart-background")) != 0 {
		t.Error("未设置 Background 却画了底色")
	}
}

func TestRender_DataLabels(t *testing.T) {
	src := `xychart
  x-axis [a, b, c]
  y-axis 0 --> 100
  bar [10, 20, 30]`
	d, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	d.Config.ShowDataLabel = true
	svg, err := Render(d, render.DefaultTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	doc := inspect(t, svg)
	labels := doc.byClass("data-label")
	if len(labels) != 3 {
		t.Fatalf("数值标签 = %d, want 3", len(labels))
	}
	for i, want := range []string{"10", "20", "30"} {
		if labels[i].text != want {
			t.Errorf("label[%d] = %q, want %q", i, labels[i].text, want)
		}
	}
	// 标签落在柱子内部。
	bars := doc.byClass("bar")
	for i, l := range labels {
		x, y, w, h := rectOf(t, bars[i])
		lx := atof(t, l.attrs["x"])
		ly := atof(t, l.attrs["y"])
		if lx < x-1 || lx > x+w+1 {
			t.Errorf("label[%d] x=%v 不在柱子 %v..%v 内", i, lx, x, x+w)
		}
		if ly < y-1 || ly > y+h+1 {
			t.Errorf("label[%d] y=%v 不在柱子 %v..%v 内", i, ly, y, y+h)
		}
	}

	// 关闭时不画。
	d.Config.ShowDataLabel = false
	svg, err = Render(d, render.DefaultTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	if n := len(inspect(t, svg).byClass("data-label")); n != 0 {
		t.Errorf("关闭后仍有 %d 个数值标签", n)
	}
}

func TestRender_PointLabels(t *testing.T) {
	doc := renderExample(t, "xychart\nx-axis [a, b, c]\nline [1 \"one\", 2 \"two\", 3 \"three\"]", false)
	labels := doc.byClass("point-label")
	if len(labels) != 3 {
		t.Fatalf("点标签 = %d, want 3", len(labels))
	}
	for i, want := range []string{"one", "two", "three"} {
		if labels[i].text != want {
			t.Errorf("label[%d] = %q, want %q", i, labels[i].text, want)
		}
	}
}

func TestRender_Config(t *testing.T) {
	d, err := Parse(exampleSrc)
	if err != nil {
		t.Fatal(err)
	}
	d.Config.Width = 400
	d.Config.Height = 300
	d.Config.HideTitle = true
	d.Config.HideLegend = true
	svg, err := Render(d, render.DefaultTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	doc := inspect(t, svg)
	if doc.w != 400 || doc.h != 300 {
		t.Errorf("viewBox = %vx%v, want 400x300", doc.w, doc.h)
	}
	if doc.hasText("Sales Revenue") {
		t.Error("HideTitle 后仍画了标题")
	}
	if doc.hasText("Bars") || doc.hasText("Trend") {
		t.Error("HideLegend 后仍画了图例")
	}
	if len(doc.byClass("legend-label")) != 0 {
		t.Error("HideLegend 后仍有图例文字")
	}
}

func TestRender_AxisConfig(t *testing.T) {
	d, err := Parse("xychart\nx-axis [a, b]\ny-axis 0 --> 10\nbar [1, 2]")
	if err != nil {
		t.Fatal(err)
	}
	d.Config.XAxis.HideLabel = true
	d.Config.XAxis.HideTick = true
	d.Config.YAxis.HideTick = true
	d.Config.YAxis.HideAxisLine = true
	svg, err := Render(d, render.DefaultTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	doc := inspect(t, svg)
	for _, s := range doc.byClass("axis-label") {
		if s.attrs["text-anchor"] == "middle" {
			t.Errorf("x 轴 HideLabel 后仍有刻度文字 %q", s.text)
		}
	}
	if len(doc.byClass("tick")) != 0 {
		t.Error("y 轴 HideTick 后仍有刻度线")
	}
	// 只剩 x 轴一条轴线。
	if n := len(doc.byClass("axis-line")); n != 1 {
		t.Errorf("轴线 = %d, want 1", n)
	}
}

func TestRender_LabelRotation(t *testing.T) {
	d, err := Parse("xychart\nx-axis [alpha, beta, gamma]\nbar [1, 2, 3]")
	if err != nil {
		t.Fatal(err)
	}
	d.Config.XAxis.LabelRotation = -45
	svg, err := Render(d, render.DefaultTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(svg, "rotate(-45.00") {
		t.Errorf("缺少旋转 transform:\n%s", svg)
	}
	inspect(t, svg)
}

func TestRender_NoPlots(t *testing.T) {
	d, err := Parse("xychart\ntitle \"empty\"")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Render(d, render.DefaultTheme(false)); err == nil {
		t.Error("没有数据序列时 Render = nil error, want error")
	}
	if _, err := Render(nil, render.DefaultTheme(false)); err == nil {
		t.Error("Render(nil) = nil error, want error")
	}
}

func TestRender_DegenerateRanges(t *testing.T) {
	cases := map[string]string{
		"single bar":     "xychart\nbar [42]",
		"equal values":   "xychart\nx-axis [a, b]\nbar [5, 5]",
		"single line":    "xychart\nline [7]",
		"negative":       "xychart\nx-axis [a, b, c]\ny-axis -50 --> 50\nbar [-10, 0, 30]",
		"reversed range": "xychart\nx-axis [a, b]\ny-axis 100 --> 0\nbar [10, 20]",
		"zero range":     "xychart\nx-axis [a, b]\ny-axis 0 --> 0\nbar [0, 0]",
	}
	for name, src := range cases {
		for _, dark := range []bool{false, true} {
			doc := renderExample(t, src, dark)
			if doc.w <= 0 || doc.h <= 0 {
				t.Errorf("%s: viewBox = %vx%v", name, doc.w, doc.h)
			}
			for _, s := range doc.shapes {
				for _, k := range []string{"x", "y", "width", "height", "cx", "cy", "r"} {
					if v, ok := s.attrs[k]; ok {
						f := atof(t, v)
						if math.IsNaN(f) || math.IsInf(f, 0) {
							t.Errorf("%s: <%s %s=%q> 不是有限数", name, s.tag, k, v)
						}
					}
				}
			}
		}
	}
}

func TestRender_AllInputsParse(t *testing.T) {
	inputs := []string{
		exampleSrc,
		"xychart\nbar [1, 2, 3]",
		"xychart\nline [1, 2, 3]",
		"xychart horizontal\nx-axis [a, b]\nbar [1, 2]",
		"xychart\nx-axis 0 --> 10\nline [1, 2, 3]",
		"xychart\ntitle \"T\"\naccTitle: A\naccDescr: D\nx-axis [a]\nbar [1]",
		"xychart\nx-axis [a, b]\nbar \"B\" [1, 2]\nline \"L\" [2, 1]",
	}
	for _, src := range inputs {
		for _, dark := range []bool{false, true} {
			renderExample(t, src, dark)
		}
	}
}

func TestRender_TextWithinViewBox(t *testing.T) {
	// 文字锚点必须落在画布内（不依赖字体精确宽度）。
	for _, src := range []string{
		exampleSrc,
		"xychart horizontal\nx-axis [a, b, c]\ny-axis \"v\" 0 --> 100\nbar [10, 20, 30]",
	} {
		doc := renderExample(t, src, false)
		for _, s := range doc.byClass("axis-label") {
			x := atof(t, s.attrs["x"])
			y := atof(t, s.attrs["y"])
			if x < -1 || x > doc.w+1 || y < -1 || y > doc.h+1 {
				t.Errorf("刻度 %q 锚点 (%v,%v) 越出画布 %vx%v", s.text, x, y, doc.w, doc.h)
			}
		}
	}
}

func TestRender_Deterministic(t *testing.T) {
	d, err := Parse(exampleSrc)
	if err != nil {
		t.Fatal(err)
	}
	a, err := Render(d, render.DefaultTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	b, err := Render(d, render.DefaultTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Error("同一输入两次渲染结果不一致")
	}
}

func TestD3Ticks(t *testing.T) {
	cases := []struct {
		lo, hi float64
		count  int
		want   []float64
	}{
		{0, 100, 10, []float64{0, 10, 20, 30, 40, 50, 60, 70, 80, 90, 100}},
		{0, 120, 10, []float64{0, 10, 20, 30, 40, 50, 60, 70, 80, 90, 100, 110, 120}},
		{0, 1, 10, []float64{0, 0.1, 0.2, 0.3, 0.4, 0.5, 0.6, 0.7, 0.8, 0.9, 1}},
		{5, 5, 10, []float64{5}},
		// 反向 domain 与 d3 一致，返回降序刻度。
		{100, 0, 10, []float64{100, 90, 80, 70, 60, 50, 40, 30, 20, 10, 0}},
	}
	for _, c := range cases {
		got := d3Ticks(c.lo, c.hi, c.count)
		if len(got) != len(c.want) {
			t.Errorf("d3Ticks(%v,%v) = %v, want %v", c.lo, c.hi, got, c.want)
			continue
		}
		for i := range c.want {
			if math.Abs(got[i]-c.want[i]) > 1e-9 {
				t.Errorf("d3Ticks(%v,%v)[%d] = %v, want %v", c.lo, c.hi, i, got[i], c.want[i])
			}
		}
	}
	if got := d3Ticks(4000, 11000, 10); len(got) != 15 || got[0] != 4000 || got[14] != 11000 {
		t.Errorf("d3Ticks(4000,11000) = %v", got)
	}
}

func TestFormatNumber(t *testing.T) {
	cases := map[float64]string{
		0:                   "0",
		1:                   "1",
		1000:                "1000",
		0.1:                 "0.1",
		0.30000000000000004: "0.3",
		-45.5:               "-45.5",
		1e6:                 "1000000",
	}
	for v, want := range cases {
		if got := formatNumber(v); got != want {
			t.Errorf("formatNumber(%v) = %q, want %q", v, got, want)
		}
	}
}

func TestRender_DataLabels_LineFirst(t *testing.T) {
	// 折线在前、柱状在后时，数值标签应取柱状序列的值。
	d, err := Parse("xychart\nx-axis [a, b]\ny-axis 0 --> 100\nline [1, 2]\nbar [30, 40]")
	if err != nil {
		t.Fatal(err)
	}
	d.Config.ShowDataLabel = true
	svg, err := Render(d, render.DefaultTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	doc := inspect(t, svg)
	labels := doc.byClass("data-label")
	if len(labels) != 2 {
		t.Fatalf("数值标签 = %d, want 2", len(labels))
	}
	if labels[0].text != "30" || labels[1].text != "40" {
		t.Errorf("标签 = %q,%q, want 30,40", labels[0].text, labels[1].text)
	}
}

func TestRender_ExtremeValues(t *testing.T) {
	// 极端量级不应 panic，也不应产生海量刻度。
	cases := []string{
		"xychart\nx-axis [a, b]\ny-axis 0 --> 1000000000000000000000000000000\nbar [1, 2]",
		"xychart\nx-axis [a, b]\ny-axis -1000000000000000000000000000000 --> 1000000000000000000000000000000\nbar [1, 2]",
		"xychart\nx-axis [a, b]\ny-axis 0.0000001 --> 0.0000002\nbar [0.00000015, 0.00000018]",
		"xychart\nbar [0.000000000000000000000000000001, 0.000000000000000000000000000002]",
	}
	for _, src := range cases {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("Render(%q) panicked: %v", src, r)
				}
			}()
			renderExample(t, src, false)
		}()
	}
}

func TestRender_ExampleFile(t *testing.T) {
	data, err := os.ReadFile("../examples/xychart.mmd")
	if err != nil {
		t.Skipf("读取示例文件: %v", err)
	}
	d, err := Parse(string(data))
	if err != nil {
		t.Fatalf("示例文件解析失败: %v", err)
	}
	if d.Title == "" {
		t.Error("示例文件缺少标题")
	}
	if len(d.XAxis.Categories) == 0 {
		t.Error("示例文件缺少 x 轴类别")
	}
	var bars, lines int
	for _, p := range d.Plots {
		switch p.Type {
		case PlotBar:
			bars++
		case PlotLine:
			lines++
		}
	}
	if bars == 0 || lines == 0 {
		t.Errorf("示例文件应同时包含 bar 与 line，实际 bar=%d line=%d", bars, lines)
	}
	for _, dark := range []bool{false, true} {
		renderExample(t, string(data), dark)
	}
}

func TestRender_TinyCanvas(t *testing.T) {
	// 画布极小时布局不能出现负尺寸或越界坐标。
	for _, size := range [][2]float64{{1, 1}, {10, 10}, {50, 40}, {120, 80}} {
		d, err := Parse("xychart\ntitle \"T\"\nx-axis \"X\" [a, b, c]\ny-axis \"Y\" 0 --> 10\nbar \"B\" [1, 2, 3]\nline \"L\" [3, 2, 1]")
		if err != nil {
			t.Fatal(err)
		}
		d.Config.Width, d.Config.Height = size[0], size[1]
		svg, err := Render(d, render.DefaultTheme(false))
		if err != nil {
			t.Fatalf("%v: %v", size, err)
		}
		doc := inspect(t, svg)
		if doc.w != size[0] || doc.h != size[1] {
			t.Errorf("viewBox = %vx%v, want %v", doc.w, doc.h, size)
		}
		for _, s := range doc.shapes {
			for _, k := range []string{"x", "y", "width", "height", "cx", "cy", "r"} {
				if v, ok := s.attrs[k]; ok {
					if f := atof(t, v); math.IsNaN(f) || math.IsInf(f, 0) {
						t.Errorf("%v: <%s %s=%q> 不是有限数", size, s.tag, k, v)
					}
				}
			}
		}
	}
}

func TestRender_DataLabelsOutside(t *testing.T) {
	for _, src := range []string{
		"xychart\nx-axis [a, b]\ny-axis 0 --> 100\nbar [10, 20]",
		"xychart horizontal\nx-axis [a, b]\ny-axis 0 --> 100\nbar [10, 20]",
	} {
		d, err := Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		d.Config.ShowDataLabel = true
		d.Config.ShowDataLabelOutsideBar = true
		svg, err := Render(d, render.DefaultTheme(false))
		if err != nil {
			t.Fatal(err)
		}
		doc := inspect(t, svg)
		if n := len(doc.byClass("data-label")); n != 2 {
			t.Errorf("%q: 数值标签 = %d, want 2", src, n)
		}
	}
}
