package quadrant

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

type svgRect struct {
	x, y, w, h   float64
	fill, stroke string
	class        string
}

type svgCircle struct {
	cx, cy, r   float64
	fill        string
	stroke      string
	strokeWidth float64
	class       string
}

type svgText struct {
	x, y        float64
	size        float64
	anchor      string
	fill, class string
	weight      string
	content     string
}

type svgPath struct {
	d, stroke, class string
	strokeWidth      float64
}

type svgInfo struct {
	w, h    float64
	rects   []svgRect
	circles []svgCircle
	texts   []svgText
	paths   []svgPath
}

// inspectSVG 解析渲染结果。translate 的偏移会累加到子元素坐标上；
// rotate 只用于 y 轴标签，且绕锚点自身旋转，锚点坐标不变，因此忽略。
func inspectSVG(t *testing.T, svg string) *svgInfo {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(svg))
	info := &svgInfo{}
	var stack []render.Point
	cur := render.Point{}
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
				info.w, info.h = f[2], f[3]
			case "g":
				stack = append(stack, cur)
				dx, dy := translateOf(t, attrs["transform"])
				cur = render.Point{X: cur.X + dx, Y: cur.Y + dy}
			case "rect":
				info.rects = append(info.rects, svgRect{
					x: numAttr(t, attrs, "x") + cur.X, y: numAttr(t, attrs, "y") + cur.Y,
					w: numAttr(t, attrs, "width"), h: numAttr(t, attrs, "height"),
					fill: attrs["fill"], stroke: attrs["stroke"], class: attrs["class"],
				})
			case "circle":
				info.circles = append(info.circles, svgCircle{
					cx: numAttr(t, attrs, "cx") + cur.X, cy: numAttr(t, attrs, "cy") + cur.Y,
					r: numAttr(t, attrs, "r"), fill: attrs["fill"], stroke: attrs["stroke"],
					strokeWidth: numAttr(t, attrs, "stroke-width"), class: attrs["class"],
				})
			case "text":
				info.texts = append(info.texts, svgText{
					x: numAttr(t, attrs, "x") + cur.X, y: numAttr(t, attrs, "y") + cur.Y,
					size: numAttr(t, attrs, "font-size"), anchor: attrs["text-anchor"],
					fill: attrs["fill"], class: attrs["class"], weight: attrs["font-weight"],
				})
				curText = len(info.texts) - 1
			case "path":
				info.paths = append(info.paths, svgPath{
					d: attrs["d"], stroke: attrs["stroke"], class: attrs["class"],
					strokeWidth: numAttr(t, attrs, "stroke-width"),
				})
			}
		case xml.CharData:
			if curText >= 0 {
				info.texts[curText].content += string(e)
			}
		case xml.EndElement:
			switch e.Name.Local {
			case "text":
				curText = -1
			case "g":
				if len(stack) > 0 {
					cur = stack[len(stack)-1]
					stack = stack[:len(stack)-1]
				}
			}
		}
	}
	if info.w <= 0 || info.h <= 0 {
		t.Fatalf("invalid viewBox %+v", info)
	}
	return info
}

// translateOf 从 transform 里取出 translate 的偏移；rotate 返回 0。
func translateOf(t *testing.T, s string) (float64, float64) {
	t.Helper()
	if s == "" {
		return 0, 0
	}
	if strings.HasPrefix(s, "rotate(") {
		return 0, 0
	}
	if !strings.HasPrefix(s, "translate(") || !strings.HasSuffix(s, ")") {
		t.Fatalf("unexpected transform %q", s)
	}
	f := parseNums(t, s[len("translate("):len(s)-1])
	if len(f) != 2 {
		t.Fatalf("translate needs 2 args: %q", s)
	}
	return f[0], f[1]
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
		return 0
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

func (info *svgInfo) circlesWithClass(name string) []svgCircle {
	var out []svgCircle
	for _, c := range info.circles {
		if hasClass(c.class, name) {
			out = append(out, c)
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

func mustRender(t *testing.T, d *Diagram, th render.Theme) (*svgInfo, string) {
	t.Helper()
	svg, err := Render(d, th)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("svgtest.Parse: %v\n%s", err, svg)
	}
	return inspectSVG(t, svg), svg
}

// box 返回四个象限拼成的方框边界。
func (info *svgInfo) box(t *testing.T) (left, top, right, bottom float64) {
	t.Helper()
	qs := info.rectsWithClass("quadrant")
	if len(qs) != 4 {
		t.Fatalf("quadrant rects = %d, want 4", len(qs))
	}
	left, top = math.Inf(1), math.Inf(1)
	right, bottom = math.Inf(-1), math.Inf(-1)
	for _, q := range qs {
		left = math.Min(left, q.x)
		top = math.Min(top, q.y)
		right = math.Max(right, q.x+q.w)
		bottom = math.Max(bottom, q.y+q.h)
	}
	return left, top, right, bottom
}

func TestRender_DocsExample(t *testing.T) {
	d := mustParse(t, docsExample)
	info, _ := mustRender(t, d, render.DefaultTheme(false))

	// 画布是 500×500 的正方形；象限方框要扣掉标题带与轴标签带。
	if info.w != 500 || info.h != 500 {
		t.Errorf("canvas = %vx%v, want 500x500", info.w, info.h)
	}
	left, top, right, bottom := info.box(t)
	if left < 0 || top < 0 || right > info.w || bottom > info.h {
		t.Errorf("quadrant box [%v,%v]-[%v,%v] outside canvas", left, top, right, bottom)
	}
	cx, cy := (left+right)/2, (top+bottom)/2

	points := info.circlesWithClass("quadrant-point")
	if len(points) != 6 {
		t.Fatalf("points = %d, want 6", len(points))
	}
	labels := info.textsWithClass("quadrant-point-label")
	if len(labels) != 6 {
		t.Fatalf("point labels = %d, want 6", len(labels))
	}
	for i, p := range d.Points {
		got := points[i]
		if p.X >= 0.5 && got.cx < cx-0.01 {
			t.Errorf("point %q x=%v rendered at cx=%v, want right half (center %v)", p.Label, p.X, got.cx, cx)
		}
		if p.X < 0.5 && got.cx > cx+0.01 {
			t.Errorf("point %q x=%v rendered at cx=%v, want left half (center %v)", p.Label, p.X, got.cx, cx)
		}
		if p.Y >= 0.5 && got.cy > cy+0.01 {
			t.Errorf("point %q y=%v rendered at cy=%v, want top half (center %v)", p.Label, p.Y, got.cy, cy)
		}
		if p.Y < 0.5 && got.cy < cy-0.01 {
			t.Errorf("point %q y=%v rendered at cy=%v, want bottom half (center %v)", p.Label, p.Y, got.cy, cy)
		}
		if labels[i].content != p.Label {
			t.Errorf("label %d = %q, want %q", i, labels[i].content, p.Label)
		}
	}

	// 外框 4 条 + 内部分割线 2 条。
	if got := len(info.paths); got != 6 {
		t.Errorf("border paths = %d, want 6", got)
	}
	contents := strings.Join(info.textContents(), "|")
	for _, want := range []string{
		"Reach and engagement of campaigns", "Low Reach", "High Reach",
		"Low Engagement", "High Engagement", "We should expand", "May be improved",
	} {
		if !strings.Contains(contents, want) {
			t.Errorf("text %q missing from %q", want, contents)
		}
	}
}

func TestRender_GeometryInsideViewBox(t *testing.T) {
	for _, dark := range []bool{false, true} {
		d := mustParse(t, docsExample)
		info, _ := mustRender(t, d, render.DefaultTheme(dark))
		check := func(kind string, x, y, w, h float64) {
			t.Helper()
			if x < -0.01 || y < -0.01 || x+w > info.w+0.01 || y+h > info.h+0.01 {
				t.Errorf("dark=%v %s out of viewBox %.0fx%.0f: x=%v y=%v w=%v h=%v",
					dark, kind, info.w, info.h, x, y, w, h)
			}
		}
		for _, r := range info.rects {
			check("rect", r.x, r.y, r.w, r.h)
		}
		for _, c := range info.circles {
			check("circle", c.cx-c.r, c.cy-c.r, 2*c.r, 2*c.r)
		}
		for _, txt := range info.texts {
			check("text", txt.x, txt.y-txt.size, 0, txt.size*1.4)
		}
	}
}

func TestRender_AxisPosition(t *testing.T) {
	// 没有数据点时 x 轴标签在方框上方（默认 top）。
	d := mustParse(t, "quadrantChart\nx-axis Low --> High\ny-axis Bottom --> Top\n")
	info, _ := mustRender(t, d, render.DefaultTheme(false))
	_, top, _, _ := info.box(t)
	for _, txt := range info.textsWithClass("quadrant-axis-label") {
		if txt.content == "Low" || txt.content == "High" {
			if txt.y > top {
				t.Errorf("x-axis label %q y=%v, want above quadrant top %v", txt.content, txt.y, top)
			}
		}
	}

	// 有数据点时 x 轴标签被强制放到方框下方。
	d = mustParse(t, "quadrantChart\nx-axis Low --> High\nP: [0.5, 0.5]\n")
	info, _ = mustRender(t, d, render.DefaultTheme(false))
	_, _, _, bottom := info.box(t)
	for _, txt := range info.textsWithClass("quadrant-axis-label") {
		if txt.content == "Low" || txt.content == "High" {
			if txt.y < bottom {
				t.Errorf("x-axis label %q y=%v, want below quadrant bottom %v", txt.content, txt.y, bottom)
			}
		}
	}
}

func TestRender_QuadrantLabels(t *testing.T) {
	// 没有数据点时象限标题居中。
	d := mustParse(t, "quadrantChart\nquadrant-1 One\nquadrant-2 Two\nquadrant-3 Three\nquadrant-4 Four\n")
	info, _ := mustRender(t, d, render.DefaultTheme(false))
	left, top, right, bottom := info.box(t)
	labels := info.textsWithClass("quadrant-label")
	if len(labels) != 4 {
		t.Fatalf("quadrant labels = %d, want 4", len(labels))
	}
	for _, txt := range labels {
		wantX := left + (right-left)/4
		if txt.content == "One" || txt.content == "Four" {
			wantX = left + 3*(right-left)/4
		}
		wantY := top + (bottom-top)/4
		if txt.content == "Three" || txt.content == "Four" {
			wantY = top + 3*(bottom-top)/4
		}
		if math.Abs(txt.x-wantX) > 0.01 || math.Abs(txt.y-wantY) > 0.01 {
			t.Errorf("label %q at (%v,%v), want (%v,%v)", txt.content, txt.x, txt.y, wantX, wantY)
		}
	}

	// 有数据点时象限标题贴在象限顶边。
	d = mustParse(t, "quadrantChart\nquadrant-1 One\nP: [0.5, 0.5]\n")
	info, _ = mustRender(t, d, render.DefaultTheme(false))
	_, top, _, _ = info.box(t)
	for _, txt := range info.textsWithClass("quadrant-label") {
		if txt.y > top+20 {
			t.Errorf("label %q y=%v, want near quadrant top %v", txt.content, txt.y, top)
		}
	}
}

func TestRender_PointStyles(t *testing.T) {
	d := mustParse(t, `quadrantChart
Point A: [0.9, 0.0] radius: 12
Point B: [0.8, 0.1] color: #ff3300, radius: 10
Point C:::big: [0.7, 0.2]
Point D:::big: [0.6, 0.3] radius: 3
classDef big color: #109060, radius: 20, stroke-color: #310085, stroke-width: 4px
`)
	info, _ := mustRender(t, d, render.DefaultTheme(false))
	points := info.circlesWithClass("quadrant-point")
	if len(points) != 4 {
		t.Fatalf("points = %d, want 4", len(points))
	}
	if points[0].r != 12 {
		t.Errorf("point A r = %v, want 12", points[0].r)
	}
	if points[1].r != 10 || points[1].fill != "#ff3300" {
		t.Errorf("point B = %+v", points[1])
	}
	// 类样式生效。
	if points[2].r != 20 || points[2].fill != "#109060" {
		t.Errorf("point C = %+v", points[2])
	}
	if points[2].stroke != "#310085" || points[2].strokeWidth != 4 {
		t.Errorf("point C stroke = %q / %v", points[2].stroke, points[2].strokeWidth)
	}
	// 直接样式覆盖类样式。
	if points[3].r != 3 || points[3].fill != "#109060" {
		t.Errorf("point D = %+v", points[3])
	}
}

func TestRender_Themes(t *testing.T) {
	d := mustParse(t, docsExample)
	light, _ := mustRender(t, d, render.DefaultTheme(false))
	dark, _ := mustRender(t, d, render.DefaultTheme(true))

	lightQ := light.rectsWithClass("quadrant")
	darkQ := dark.rectsWithClass("quadrant")
	if len(lightQ) != 4 || len(darkQ) != 4 {
		t.Fatalf("quadrant rects = %d / %d", len(lightQ), len(darkQ))
	}
	// 四个象限的填充色互不相同。
	seen := map[string]bool{}
	for _, q := range lightQ {
		if seen[q.fill] {
			t.Errorf("duplicate quadrant fill %q", q.fill)
		}
		seen[q.fill] = true
	}
	if lightQ[0].fill == darkQ[0].fill {
		t.Errorf("quadrant fill identical across themes: %q", lightQ[0].fill)
	}

	lightTitle := light.textsWithClass("quadrant-title")
	darkTitle := dark.textsWithClass("quadrant-title")
	if len(lightTitle) != 1 || len(darkTitle) != 1 {
		t.Fatalf("titles = %d / %d", len(lightTitle), len(darkTitle))
	}
	if lightTitle[0].fill != "#333333" {
		t.Errorf("light title fill = %q, want #333333", lightTitle[0].fill)
	}
	if darkTitle[0].fill != "#e6edf3" {
		t.Errorf("dark title fill = %q, want #e6edf3", darkTitle[0].fill)
	}
}

func TestRender_Empty(t *testing.T) {
	d := mustParse(t, "quadrantChart\n")
	info, _ := mustRender(t, d, render.DefaultTheme(false))
	if got := len(info.rectsWithClass("quadrant")); got != 4 {
		t.Errorf("quadrant rects = %d, want 4", got)
	}
	if info.w != 500 || info.h != 500 {
		t.Errorf("canvas = %vx%v, want 500x500", info.w, info.h)
	}
}

func TestRender_SmallChart(t *testing.T) {
	d := mustParse(t, docsExample)
	d.Config.ChartWidth = 120
	d.Config.ChartHeight = 120
	info, _ := mustRender(t, d, render.DefaultTheme(false))
	if info.w != 120 || info.h != 120 {
		t.Fatalf("canvas = %vx%v", info.w, info.h)
	}
	for _, r := range info.rects {
		if r.x < -0.01 || r.y < -0.01 || r.x+r.w > info.w+0.01 || r.y+r.h > info.h+0.01 {
			t.Errorf("rect out of canvas: %+v", r)
		}
	}
}

func TestRender_CornerPoints(t *testing.T) {
	d := mustParse(t, `quadrantChart
x-axis Low --> High
y-axis Bottom --> Top
Bottom left corner: [0, 0]
Top right corner: [1, 1]
`)
	info, _ := mustRender(t, d, render.DefaultTheme(false))
	points := info.circlesWithClass("quadrant-point")
	if len(points) != 2 {
		t.Fatalf("points = %d, want 2", len(points))
	}
	left, top, right, bottom := info.box(t)
	if math.Abs(points[0].cx-left) > 0.01 || math.Abs(points[0].cy-bottom) > 0.01 {
		t.Errorf("point [0,0] at (%v,%v), want (%v,%v)", points[0].cx, points[0].cy, left, bottom)
	}
	if math.Abs(points[1].cx-right) > 0.01 || math.Abs(points[1].cy-top) > 0.01 {
		t.Errorf("point [1,1] at (%v,%v), want (%v,%v)", points[1].cx, points[1].cy, right, top)
	}
	// 角落上的点标签必须整体留在画布内。
	for _, txt := range info.textsWithClass("quadrant-point-label") {
		if txt.x < 0 || txt.x > info.w {
			t.Errorf("label %q x = %v outside canvas width %v", txt.content, txt.x, info.w)
		}
		if txt.y < 0 || txt.y > info.h {
			t.Errorf("label %q y = %v outside canvas height %v", txt.content, txt.y, info.h)
		}
	}
}

func TestRender_YAxisRight(t *testing.T) {
	d := mustParse(t, "quadrantChart\ny-axis Bottom --> Top\nP: [0.5, 0.5]\n")
	d.Config.YAxisPosition = "right"
	info, _ := mustRender(t, d, render.DefaultTheme(false))
	_, _, right, _ := info.box(t)
	found := false
	for _, txt := range info.textsWithClass("quadrant-axis-label") {
		if txt.content == "Bottom" || txt.content == "Top" {
			found = true
			if txt.x < right {
				t.Errorf("y-axis label %q x = %v, want right of quadrant %v", txt.content, txt.x, right)
			}
		}
	}
	if !found {
		t.Fatal("no y-axis labels rendered")
	}
}

func TestRender_NilDiagram(t *testing.T) {
	if _, err := Render(nil, render.DefaultTheme(false)); err == nil {
		t.Fatal("Render(nil) succeeded, want error")
	}
}

func TestRender_Deterministic(t *testing.T) {
	d := mustParse(t, docsExample)
	_, a := mustRender(t, d, render.DefaultTheme(false))
	_, b := mustRender(t, d, render.DefaultTheme(false))
	if a != b {
		t.Error("Render is not deterministic")
	}
}

func TestRender_LongAxisLabels(t *testing.T) {
	d := mustParse(t, "quadrantChart\n"+
		"x-axis A very long left axis label that keeps going --> Another very long right axis label\n"+
		"y-axis A very long bottom axis label that keeps going --> A very long top axis label\n"+
		"P: [0.5, 0.5]\n")
	info, _ := mustRender(t, d, render.DefaultTheme(false))
	for _, txt := range info.texts {
		if txt.x < 0 || txt.x > info.w {
			t.Errorf("text %q x = %v outside canvas width %v", txt.content, txt.x, info.w)
		}
		if txt.y < 0 || txt.y > info.h {
			t.Errorf("text %q y = %v outside canvas height %v", txt.content, txt.y, info.h)
		}
	}
}
