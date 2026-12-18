package radar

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

type svgShape struct {
	tag    string
	attrs  map[string]string
	text   string
	nums   []float64
	class  string
	fill   string
	stroke string
	// ox/oy 是祖先 <g transform="translate(...)"> 累积的偏移。
	ox, oy float64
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
	var offsets []float64 // 每层 <g> 的 (ox, oy)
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
				offsets = append(offsets, dx, dy)
			}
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
				ox: curX, oy: curY,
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
				if stack[len(stack)-1] == "g" && len(offsets) >= 2 {
					curX -= offsets[len(offsets)-2]
					curY -= offsets[len(offsets)-1]
					offsets = offsets[:len(offsets)-2]
				}
				stack = stack[:len(stack)-1]
			}
		}
	}
	return doc
}

// parseTranslate 解析 `translate(x y)` 或 `translate(x,y)`。
func parseTranslate(t string) (float64, float64) {
	t = strings.TrimSpace(t)
	if !strings.HasPrefix(t, "translate(") || !strings.HasSuffix(t, ")") {
		return 0, 0
	}
	inner := strings.TrimSuffix(strings.TrimPrefix(t, "translate("), ")")
	inner = strings.ReplaceAll(inner, ",", " ")
	f := strings.Fields(inner)
	if len(f) == 0 {
		return 0, 0
	}
	x, _ := strconv.ParseFloat(f[0], 64)
	y := 0.0
	if len(f) > 1 {
		y, _ = strconv.ParseFloat(f[1], 64)
	}
	return x, y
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

func (d *svgDoc) byClass(class string) []svgShape {
	var out []svgShape
	for _, s := range d.shapes {
		if s.class == class {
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
			x, y := atof(t, s.attrs["x"])+s.ox, atof(t, s.attrs["y"])+s.oy
			w, h := atof(t, s.attrs["width"]), atof(t, s.attrs["height"])
			fail("rect", x, y, x+w, y+h)
		case "circle":
			cx, cy := atof(t, s.attrs["cx"])+s.ox, atof(t, s.attrs["cy"])+s.oy
			r := atof(t, s.attrs["r"])
			fail("circle", cx-r, cy-r, cx+r, cy+r)
		case "path", "polygon", "polyline":
			if len(s.nums) < 2 {
				continue
			}
			xs, ys := evenOf(s.nums), oddOf(s.nums)
			fail(s.tag, minOf(xs)+s.ox, minOf(ys)+s.oy, maxOf(xs)+s.ox, maxOf(ys)+s.oy)
		case "text":
			x, y := atof(t, s.attrs["x"])+s.ox, atof(t, s.attrs["y"])+s.oy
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

func evenOf(v []float64) []float64 {
	out := make([]float64, 0, len(v)/2+1)
	for i := 0; i < len(v); i += 2 {
		out = append(out, v[i])
	}
	return out
}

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

const gradesSrc = `radar-beta
  axis m["Math"], s["Science"], e["English"]
  axis h["History"], g["Geography"], a["Art"]
  curve a["Alice"]{85, 90, 80, 70, 75, 90}
  curve b["Bob"]{70, 75, 85, 80, 90, 85}
  max 100
  min 0
`

func TestRender_Grades(t *testing.T) {
	d := mustParse(t, gradesSrc)
	doc, svg := renderOK(t, d, render.DefaultTheme(false))
	checkInside(t, doc)

	if got := len(doc.byClass("radarGraticule")); got != 5 {
		t.Errorf("圆环数量 = %d, want 5（默认 ticks）\n%s", got, svg)
	}
	if got := len(doc.byClass("radarAxisLine")); got != 6 {
		t.Errorf("轴线数量 = %d, want 6", got)
	}
	if got := len(doc.byClass("radarCurve")); got != 2 {
		t.Errorf("曲线数量 = %d, want 2", got)
	}
	if got := len(doc.byClass("radarLegendBox")); got != 2 {
		t.Errorf("图例方块数量 = %d, want 2", got)
	}
	for _, want := range []string{"Math", "Science", "English", "History", "Geography", "Art", "Alice", "Bob"} {
		if !doc.hasText(want) {
			t.Errorf("缺少文本 %q，实际 %v", want, doc.texts())
		}
	}
}

func TestRender_GraticulePolygon(t *testing.T) {
	d := mustParse(t, gradesSrc)
	d.Options.Graticule = "polygon"
	doc, _ := renderOK(t, d, render.DefaultTheme(false))
	checkInside(t, doc)

	if got := len(doc.byClass("radarGraticule")); got != 5 {
		t.Errorf("多边形环数量 = %d, want 5", got)
	}
	for _, s := range doc.byClass("radarGraticule") {
		if s.tag != "polygon" {
			t.Errorf("polygon 模式下圆环应为 <polygon>，得到 <%s>", s.tag)
		}
		if n := len(s.nums) / 2; n != 6 {
			t.Errorf("多边形环顶点数 = %d, want 6", n)
		}
	}
	// polygon 模式下曲线也是多边形。
	for _, s := range doc.byClass("radarCurve") {
		if s.tag != "polygon" {
			t.Errorf("polygon 模式下曲线应为 <polygon>，得到 <%s>", s.tag)
		}
	}
}

func TestRender_CurveGeometry(t *testing.T) {
	d := mustParse(t, `radar-beta
axis A,B,C,D
curve c{100,0,0,0}
max 100
min 0
`)
	doc, _ := renderOK(t, d, render.DefaultTheme(false))
	curves := doc.byClass("radarCurve")
	if len(curves) != 1 {
		t.Fatalf("曲线数量 = %d", len(curves))
	}
	nums := curves[0].nums
	if len(nums) < 8 {
		t.Fatalf("曲线路径数值过少: %v", nums)
	}
	// 半径 = min(600,600)/2 = 300；轴 0 在正上方，值 100 顶到最外圈。
	if math.Abs(nums[0]) > 0.02 || math.Abs(nums[1]+300) > 0.02 {
		t.Errorf("第一个顶点 = (%.2f,%.2f), want (0,-300)", nums[0], nums[1])
	}
	// 轴 1 在正右方，值 0 落在圆心。
	if math.Abs(nums[6]) > 0.02 || math.Abs(nums[7]) > 0.02 {
		t.Errorf("第二个顶点 = (%.2f,%.2f), want (0,0)", nums[6], nums[7])
	}
}

func TestRender_MinMaxScaling(t *testing.T) {
	d := mustParse(t, `radar-beta
axis A,B,C,D
curve c{50,100,0,75}
min 50
max 100
`)
	doc, _ := renderOK(t, d, render.DefaultTheme(false))
	nums := doc.byClass("radarCurve")[0].nums
	// 值 50 等于 min，落在圆心。
	if math.Abs(nums[0]) > 0.02 || math.Abs(nums[1]) > 0.02 {
		t.Errorf("min 值顶点 = (%.2f,%.2f), want (0,0)", nums[0], nums[1])
	}
	// 值 100 等于 max，顶到最外圈（轴 1 在正右方）。
	if math.Abs(nums[6]-300) > 0.02 || math.Abs(nums[7]) > 0.02 {
		t.Errorf("max 值顶点 = (%.2f,%.2f), want (300,0)", nums[6], nums[7])
	}
}

func TestRender_AutoMax(t *testing.T) {
	d := mustParse(t, `radar-beta
axis A,B,C,D
curve c{10,20,30,40}
`)
	doc, _ := renderOK(t, d, render.DefaultTheme(false))
	nums := doc.byClass("radarCurve")[0].nums
	// 自动取最大值 40：轴 3（正左方）的值 40 顶到最外圈。
	// 顶点顺序是 A,B,C,D，D 是第 4 个顶点，位于 nums[18],nums[19]。
	if len(nums) < 20 {
		t.Fatalf("曲线路径数值过少: %v", nums)
	}
	if math.Abs(nums[18]+300) > 0.02 || math.Abs(nums[19]) > 0.02 {
		t.Errorf("最大值顶点 = (%.2f,%.2f), want (-300,0)", nums[18], nums[19])
	}
}

func TestRender_HideLegend(t *testing.T) {
	d := mustParse(t, gradesSrc)
	d.Options.HideLegend = true
	doc, _ := renderOK(t, d, render.DefaultTheme(false))
	if got := len(doc.byClass("radarLegendBox")); got != 0 {
		t.Errorf("隐藏图例后仍有 %d 个图例方块", got)
	}
	if doc.hasText("Alice") {
		t.Errorf("隐藏图例后不应出现图例文本: %v", doc.texts())
	}
}

func TestRender_Title(t *testing.T) {
	d := mustParse(t, "---\ntitle: 成绩单\n---\nradar-beta\naxis A,B,C\ncurve c{1,2,3}\n")
	doc, _ := renderOK(t, d, render.DefaultTheme(false))
	if !doc.hasText("成绩单") {
		t.Errorf("缺少标题: %v", doc.texts())
	}
	checkInside(t, doc)
}

func TestRender_SkipsMismatchedCurve(t *testing.T) {
	d := mustParse(t, `radar-beta
axis A,B,C
curve good{1,2,3}
curve bad{1,2}
`)
	doc, _ := renderOK(t, d, render.DefaultTheme(false))
	if got := len(doc.byClass("radarCurve")); got != 1 {
		t.Errorf("曲线数量 = %d, want 1（条目数与轴数不符的曲线应被跳过）", got)
	}
}

func TestRender_Ticks(t *testing.T) {
	d := mustParse(t, "radar-beta\naxis A,B,C\ncurve c{1,2,3}\nticks 3\n")
	doc, _ := renderOK(t, d, render.DefaultTheme(false))
	if got := len(doc.byClass("radarGraticule")); got != 3 {
		t.Errorf("圆环数量 = %d, want 3", got)
	}
	// 最外圈半径等于 radius。
	outer := doc.byClass("radarGraticule")[2]
	if r := atof(t, outer.attrs["r"]); math.Abs(r-300) > 0.02 {
		t.Errorf("最外圈半径 = %v, want 300", r)
	}
}

func TestRender_AxisScaleFactor(t *testing.T) {
	d := mustParse(t, "radar-beta\naxis A,B,C,D\ncurve c{1,2,3,4}\n")
	d.Config.AxisScaleFactor = 0.5
	doc, _ := renderOK(t, d, render.DefaultTheme(false))
	lines := doc.byClass("radarAxisLine")
	if len(lines) != 4 {
		t.Fatalf("轴线数量 = %d", len(lines))
	}
	// 轴 0 在正上方，缩放 0.5 后终点是 (0,-150)。
	nums := lines[0].nums
	if math.Abs(nums[2]) > 0.02 || math.Abs(nums[3]+150) > 0.02 {
		t.Errorf("轴线终点 = (%.2f,%.2f), want (0,-150)", nums[2], nums[3])
	}
}

func TestRender_Themes(t *testing.T) {
	d := mustParse(t, gradesSrc)
	light, _ := renderOK(t, d, render.DefaultTheme(false))
	dark, _ := renderOK(t, d, render.DefaultTheme(true))
	checkInside(t, light)
	checkInside(t, dark)

	lightLabel := light.byClass("radarAxisLabel")[0]
	darkLabel := dark.byClass("radarAxisLabel")[0]
	if lightLabel.fill == darkLabel.fill {
		t.Errorf("深浅主题的轴标签颜色相同: %q", lightLabel.fill)
	}
	lightGraticule := light.byClass("radarGraticule")[0]
	darkGraticule := dark.byClass("radarGraticule")[0]
	if lightGraticule.fill == darkGraticule.fill {
		t.Errorf("深浅主题的圆环颜色相同: %q", lightGraticule.fill)
	}
	// 曲线颜色来自调色板，深浅主题共用。
	if light.byClass("radarCurve")[0].fill != dark.byClass("radarCurve")[0].fill {
		t.Errorf("曲线颜色不应随主题变化")
	}
}

func TestRender_Empty(t *testing.T) {
	d := mustParse(t, "radar-beta\n")
	svg, err := Render(d, render.DefaultTheme(false))
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("svgtest.Parse: %v", err)
	}
	if strings.Contains(svg, "<circle") {
		t.Errorf("空图不应绘制圆环: %s", svg)
	}
}

func TestRender_NilDiagram(t *testing.T) {
	if _, err := Render(nil, render.DefaultTheme(false)); err == nil {
		t.Fatal("Render(nil) 应当报错")
	}
}

func TestRender_ZeroValueTheme(t *testing.T) {
	d := mustParse(t, gradesSrc)
	doc, _ := renderOK(t, d, render.Theme{})
	checkInside(t, doc)
	if len(doc.byClass("radarCurve")) != 2 {
		t.Errorf("零值主题下曲线数量 = %d", len(doc.byClass("radarCurve")))
	}
}

func TestRender_Deterministic(t *testing.T) {
	d := mustParse(t, gradesSrc)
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

func TestRelativeRadius(t *testing.T) {
	cases := []struct {
		value, min, max, radius, want float64
	}{
		{5, 0, 10, 100, 50},
		{0, 0, 10, 100, 0},
		{10, 0, 10, 100, 100},
		{-5, 0, 10, 100, 0},
		{15, 0, 10, 100, 100},
		{5, -10, 10, 100, 75},
		{5, 10, 10, 100, 0},
	}
	for _, c := range cases {
		if got := relativeRadius(c.value, c.min, c.max, c.radius); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("relativeRadius(%v,%v,%v,%v) = %v, want %v",
				c.value, c.min, c.max, c.radius, got, c.want)
		}
	}
}

func TestClosedRoundCurve(t *testing.T) {
	// 张力为 0 时控制点退化成端点，路径等价于折线。
	pts := []render.Point{{X: 0, Y: 0}, {X: 100, Y: 0}, {X: 100, Y: 100}, {X: 0, Y: 100}}
	path, ctrl := closedRoundCurve(pts, 0)
	want := "M0.00,0.00 C0.00,0.00 100.00,0.00 100.00,0.00 C100.00,0.00 100.00,100.00 100.00,100.00 " +
		"C100.00,100.00 0.00,100.00 0.00,100.00 C0.00,100.00 0.00,0.00 0.00,0.00 Z"
	if path != want {
		t.Errorf("path = %q\nwant %q", path, want)
	}
	if len(ctrl) != 1+3*len(pts) {
		t.Errorf("控制点数量 = %d, want %d", len(ctrl), 1+3*len(pts))
	}

	// 张力 0.5 时控制点会外扩。
	_, ctrl = closedRoundCurve(pts, 0.5)
	if ctrl[1].Y >= 0 {
		t.Errorf("张力 0.5 时第一个控制点应外扩到 y<0，得到 %v", ctrl[1])
	}
}

// TestRender_ExampleFile 保证随仓库发布的 examples/radar.mmd 始终可解析、
// 可渲染，并且几何都落在 viewBox 内。
func TestRender_ExampleFile(t *testing.T) {
	src, err := os.ReadFile("../examples/radar.mmd")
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
	if len(d.Axes) != 4 || len(d.Curves) != 3 {
		t.Fatalf("示例文件解析出 %d 条轴、%d 条曲线", len(d.Axes), len(d.Curves))
	}
	if d.Options.Graticule != "polygon" || !d.Options.HasMax || d.Options.Max != 5 {
		t.Errorf("示例文件的选项 = %+v", d.Options)
	}
	for _, dark := range []bool{false, true} {
		doc, _ := renderOK(t, d, render.DefaultTheme(dark))
		checkInside(t, doc)
		if got := len(doc.byClass("radarCurve")); got != len(d.Curves) {
			t.Errorf("dark=%v 时曲线数量 = %d, want %d", dark, got, len(d.Curves))
		}
		if got := len(doc.byClass("radarAxisLine")); got != len(d.Axes) {
			t.Errorf("dark=%v 时轴线数量 = %d, want %d", dark, got, len(d.Axes))
		}
	}
}

func TestRender_FewAxes(t *testing.T) {
	// 轴很少（1~2 条）或没有曲线时也必须画出合法 SVG。
	for _, src := range []string{
		"radar-beta\naxis A\ncurve c{1}\n",
		"radar-beta\naxis A,B\ncurve c{1,2}\n",
		"radar-beta\naxis A,B\n",
		"radar-beta\naxis A,B\ncurve c{1,2}\ngraticule polygon\n",
		"radar-beta\naxis A,B,C\ncurve c{0,0,0}\n",
	} {
		d := mustParse(t, src)
		doc, _ := renderOK(t, d, render.DefaultTheme(false))
		checkInside(t, doc)
	}
}
