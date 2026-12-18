package wardley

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

// ---- 极简 SVG 检查器（只覆盖本包实际输出的元素与变换） ----

type affine struct{ a, b, c, d, e, f float64 }

func ident() affine { return affine{a: 1, d: 1} }

func (m affine) mul(n affine) affine {
	return affine{
		a: m.a*n.a + m.c*n.b,
		b: m.b*n.a + m.d*n.b,
		c: m.a*n.c + m.c*n.d,
		d: m.b*n.c + m.d*n.d,
		e: m.a*n.e + m.c*n.f + m.e,
		f: m.b*n.e + m.d*n.f + m.f,
	}
}

func (m affine) apply(x, y float64) (float64, float64) {
	return m.a*x + m.c*y + m.e, m.b*x + m.d*y + m.f
}

func parseTransform(s string) affine {
	out := ident()
	i := 0
	for i < len(s) {
		for i < len(s) && (s[i] == ' ' || s[i] == ',') {
			i++
		}
		start := i
		for i < len(s) && s[i] >= 'a' && s[i] <= 'z' {
			i++
		}
		name := s[start:i]
		if name == "" {
			break
		}
		for i < len(s) && s[i] != '(' {
			i++
		}
		if i >= len(s) {
			break
		}
		end := strings.IndexByte(s[i:], ')')
		if end < 0 {
			break
		}
		args := parseNums(s[i+1 : i+end])
		i += end + 1
		var fn affine
		switch name {
		case "translate":
			if len(args) == 1 {
				fn = affine{a: 1, d: 1, e: args[0]}
			} else if len(args) >= 2 {
				fn = affine{a: 1, d: 1, e: args[0], f: args[1]}
			}
		case "scale":
			if len(args) == 1 {
				fn = affine{a: args[0], d: args[0]}
			} else if len(args) >= 2 {
				fn = affine{a: args[0], d: args[1]}
			}
		case "rotate":
			if len(args) == 1 {
				r := args[0] * math.Pi / 180
				fn = affine{a: math.Cos(r), b: math.Sin(r), c: -math.Sin(r), d: math.Cos(r)}
			} else if len(args) >= 3 {
				r := args[0] * math.Pi / 180
				rot := affine{a: math.Cos(r), b: math.Sin(r), c: -math.Sin(r), d: math.Cos(r)}
				fn = affine{a: 1, d: 1, e: args[1], f: args[2]}.mul(rot).mul(affine{a: 1, d: 1, e: -args[1], f: -args[2]})
			}
		case "matrix":
			if len(args) == 6 {
				fn = affine{a: args[0], b: args[1], c: args[2], d: args[3], e: args[4], f: args[5]}
			}
		}
		out = out.mul(fn)
	}
	return out
}

func parseNums(s string) []float64 {
	var out []float64
	i := 0
	for i < len(s) {
		for i < len(s) && (s[i] == ' ' || s[i] == ',' || s[i] == '\t' || s[i] == '\n') {
			i++
		}
		start := i
		if i < len(s) && (s[i] == '-' || s[i] == '+') {
			i++
		}
		for i < len(s) && (s[i] >= '0' && s[i] <= '9' || s[i] == '.') {
			i++
		}
		if i == start {
			break
		}
		v, err := strconv.ParseFloat(s[start:i], 64)
		if err != nil {
			break
		}
		out = append(out, v)
	}
	return out
}

type svgElem struct {
	tag   string
	attrs map[string]string
	text  string
	pts   []render.Point // 绝对坐标下的代表点
}

type svgDoc struct {
	width, height float64
	elems         []svgElem
}

func (d *svgDoc) byClass(class string) []svgElem {
	var out []svgElem
	for _, e := range d.elems {
		if strings.Contains(" "+e.attrs["class"]+" ", " "+class+" ") {
			out = append(out, e)
		}
	}
	return out
}

func (d *svgDoc) texts() []string {
	var out []string
	for _, e := range d.elems {
		if e.tag == "text" && strings.TrimSpace(e.text) != "" {
			out = append(out, e.text)
		}
	}
	return out
}

func (d *svgDoc) countTag(tag string) int {
	n := 0
	for _, e := range d.elems {
		if e.tag == tag {
			n++
		}
	}
	return n
}

func inspect(t *testing.T, svg string) *svgDoc {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(svg))
	doc := &svgDoc{}
	var stack []affine
	cur := ident()
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("xml: %v", err)
		}
		switch tk := tok.(type) {
		case xml.StartElement:
			attrs := map[string]string{}
			for _, a := range tk.Attr {
				attrs[a.Name.Local] = a.Value
			}
			ctm := cur
			if tr, ok := attrs["transform"]; ok {
				ctm = cur.mul(parseTransform(tr))
			}
			if tk.Name.Local == "svg" {
				vb := parseNums(attrs["viewBox"])
				if len(vb) == 4 {
					doc.width, doc.height = vb[2], vb[3]
				}
			}
			e := svgElem{tag: tk.Name.Local, attrs: attrs}
			e.pts = elemPoints(tk.Name.Local, attrs, ctm)
			doc.elems = append(doc.elems, e)
			stack = append(stack, cur)
			cur = ctm
		case xml.EndElement:
			if len(stack) > 0 {
				cur = stack[len(stack)-1]
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			if len(doc.elems) > 0 {
				doc.elems[len(doc.elems)-1].text += string(tk)
			}
		}
	}
	return doc
}

func elemPoints(tag string, attrs map[string]string, ctm affine) []render.Point {
	f := func(k string) float64 {
		v, _ := strconv.ParseFloat(attrs[k], 64)
		return v
	}
	var local []render.Point
	switch tag {
	case "circle":
		cx, cy, r := f("cx"), f("cy"), f("r")
		local = []render.Point{{X: cx - r, Y: cy - r}, {X: cx + r, Y: cy + r}}
	case "ellipse":
		cx, cy, rx, ry := f("cx"), f("cy"), f("rx"), f("ry")
		local = []render.Point{{X: cx - rx, Y: cy - ry}, {X: cx + rx, Y: cy + ry}}
	case "rect":
		x, y, w, h := f("x"), f("y"), f("width"), f("height")
		local = []render.Point{{X: x, Y: y}, {X: x + w, Y: y + h}}
	case "line":
		local = []render.Point{{X: f("x1"), Y: f("y1")}, {X: f("x2"), Y: f("y2")}}
	case "text":
		local = []render.Point{{X: f("x"), Y: f("y")}}
	case "polygon", "polyline":
		nums := parseNums(attrs["points"])
		for i := 0; i+1 < len(nums); i += 2 {
			local = append(local, render.Point{X: nums[i], Y: nums[i+1]})
		}
	case "path":
		nums := parseNums(attrs["d"])
		for i := 0; i+1 < len(nums); i += 2 {
			local = append(local, render.Point{X: nums[i], Y: nums[i+1]})
		}
	}
	out := make([]render.Point, 0, len(local))
	for _, p := range local {
		x, y := ctm.apply(p.X, p.Y)
		out = append(out, render.Point{X: x, Y: y})
	}
	return out
}

func renderOK(t *testing.T, src string, th render.Theme) (*svgDoc, string) {
	t.Helper()
	d := mustParse(t, src)
	svg, err := Render(d, th)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("svgtest.Parse: %v\n%s", err, svg)
	}
	return inspect(t, svg), svg
}

func containsText(texts []string, want string) bool {
	for _, s := range texts {
		if strings.TrimSpace(s) == want {
			return true
		}
	}
	return false
}

// ---- 测试 ----

const sampleMap = `wardley-beta
title Tea Shop
anchor Business [0.95, 0.63]
anchor Public [0.95, 0.78]
component Kettle [0.45, 0.57]
component Cup [0.55, 0.62]
component Tea [0.63, 0.81]
component Water [0.38, 0.82]
component Power [0.30, 0.89]
Business -> Kettle
Kettle -> Water
Kettle -> Power
Tea -> Cup
note "Critical decision point" [0.65, 0.55]
`

func TestRender_Simple(t *testing.T) {
	doc, _ := renderOK(t, sampleMap, render.DefaultTheme(false))
	if doc.width != DefaultWidth || doc.height != DefaultHeight {
		t.Errorf("viewBox = %vx%v", doc.width, doc.height)
	}
	texts := doc.texts()
	for _, want := range []string{"Tea Shop", "Business", "Public", "Kettle", "Cup", "Tea", "Water", "Power", "Critical decision point", "Evolution", "Visibility"} {
		if !containsText(texts, want) {
			t.Errorf("missing text %q in %v", want, texts)
		}
	}
	// 默认四阶段标签。
	for _, want := range []string{"Genesis", "Custom Built", "Product", "Commodity"} {
		if !containsText(texts, want) {
			t.Errorf("missing stage %q", want)
		}
	}
}

func TestRender_GeometryWithinViewBox(t *testing.T) {
	doc, _ := renderOK(t, sampleMap, render.DefaultTheme(false))
	const tol = 0.6
	for _, e := range doc.elems {
		for _, p := range e.pts {
			if p.X < -tol || p.X > doc.width+tol || p.Y < -tol || p.Y > doc.height+tol {
				t.Errorf("<%s class=%q> point (%.2f,%.2f) outside viewBox %vx%v",
					e.tag, e.attrs["class"], p.X, p.Y, doc.width, doc.height)
			}
		}
	}
}

func TestRender_NodeCircles(t *testing.T) {
	doc, _ := renderOK(t, sampleMap, render.DefaultTheme(false))
	// 5 个 component 各一个圆；2 个 anchor 没有圆。
	if got := len(doc.byClass("wardley-node-circle")); got != 5 {
		t.Errorf("node circles = %d, want 5", got)
	}
}

func TestRender_Links(t *testing.T) {
	doc, _ := renderOK(t, sampleMap, render.DefaultTheme(false))
	if got := len(doc.byClass("wardley-link")); got != 4 {
		t.Errorf("links = %d, want 4", got)
	}
}

func TestRender_LinkArrowheads(t *testing.T) {
	src := `wardley-beta
component A [0.2, 0.2]
component B [0.6, 0.6]
A +> B`
	doc, _ := renderOK(t, src, render.DefaultTheme(false))
	// 前向流动应画一个实心三角（polygon）。
	if got := doc.countTag("polygon"); got != 1 {
		t.Errorf("polygons = %d, want 1 arrowhead", got)
	}
}

func TestRender_Pipeline(t *testing.T) {
	src := `wardley-beta
component Kettle [0.45, 0.57]
pipeline Kettle {
  component Campfire Kettle [0.35]
  component Electric Kettle [0.53]
}`
	doc, _ := renderOK(t, src, render.DefaultTheme(false))
	if got := len(doc.byClass("wardley-pipeline-box")); got != 1 {
		t.Errorf("pipeline boxes = %d, want 1", got)
	}
	if got := len(doc.byClass("wardley-pipeline-parent")); got != 1 {
		t.Errorf("pipeline parent squares = %d, want 1", got)
	}
	if got := len(doc.byClass("wardley-pipeline-evolution-link")); got != 1 {
		t.Errorf("pipeline evolution links = %d, want 1", got)
	}
	texts := doc.texts()
	for _, want := range []string{"Campfire Kettle", "Electric Kettle"} {
		if !containsText(texts, want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestRender_Strategies(t *testing.T) {
	src := `wardley-beta
component Build [0.3, 0.3] (build)
component Buy [0.4, 0.4] (buy)
component Out [0.5, 0.5] (outsource)
component Market [0.6, 0.6] (market)
component Inertia [0.7, 0.7] (inertia)`
	doc, _ := renderOK(t, src, render.DefaultTheme(false))
	for _, class := range []string{"wardley-build-overlay", "wardley-buy-overlay", "wardley-outsource-overlay", "wardley-market-overlay", "wardley-inertia"} {
		if len(doc.byClass(class)) == 0 {
			t.Errorf("missing %q", class)
		}
	}
	// market 有三个小圆点。
	if got := len(doc.byClass("wardley-market-dot")); got != 3 {
		t.Errorf("market dots = %d, want 3", got)
	}
}

func TestRender_Trend(t *testing.T) {
	src := `wardley-beta
component Kettle [0.35, 0.43]
evolve Kettle 0.62`
	doc, _ := renderOK(t, src, render.DefaultTheme(false))
	if len(doc.byClass("wardley-trend")) != 1 {
		t.Errorf("trends = %d, want 1", len(doc.byClass("wardley-trend")))
	}
}

func TestRender_Annotations(t *testing.T) {
	src := `wardley-beta
component API [0.6, 0.7]
annotations [0.10, 0.90]
annotation 1,[0.60, 0.65] "Critical component"
annotation 2,[0.50, 0.50] "Performance layer"`
	doc, _ := renderOK(t, src, render.DefaultTheme(false))
	if got := len(doc.byClass("wardley-annotation")); got != 2 {
		t.Errorf("annotation circles = %d, want 2", got)
	}
	if len(doc.byClass("wardley-annotations-box")) != 1 {
		t.Errorf("annotations box missing")
	}
	texts := doc.texts()
	if !containsText(texts, "1. Critical component") {
		t.Errorf("missing annotation text in %v", texts)
	}
	if !containsText(texts, "2. Performance layer") {
		t.Errorf("missing annotation text in %v", texts)
	}
}

func TestRender_Markers(t *testing.T) {
	src := `wardley-beta
accelerator "Cloud Native" [0.20, 0.85]
deaccelerator "Legacy Data" [0.40, 0.35]`
	doc, _ := renderOK(t, src, render.DefaultTheme(false))
	if len(doc.byClass("wardley-accelerator")) != 1 {
		t.Errorf("accelerators = %d", len(doc.byClass("wardley-accelerator")))
	}
	if len(doc.byClass("wardley-deaccelerator")) != 1 {
		t.Errorf("deaccelerators = %d", len(doc.byClass("wardley-deaccelerator")))
	}
	texts := doc.texts()
	if !containsText(texts, "Cloud Native") || !containsText(texts, "Legacy Data") {
		t.Errorf("marker labels missing in %v", texts)
	}
}

func TestRender_CustomSize(t *testing.T) {
	src := `wardley-beta
size [1200, 900]
component A [0.5, 0.5]`
	doc, _ := renderOK(t, src, render.DefaultTheme(false))
	if doc.width != 1200 || doc.height != 900 {
		t.Errorf("viewBox = %vx%v", doc.width, doc.height)
	}
}

func TestRender_Themes(t *testing.T) {
	light, _ := renderOK(t, sampleMap, render.DefaultTheme(false))
	dark, _ := renderOK(t, sampleMap, render.DefaultTheme(true))

	lightLabel := labelFill(t, light)
	darkLabel := labelFill(t, dark)
	if lightLabel == darkLabel {
		t.Errorf("node label fill identical across themes: %q", lightLabel)
	}
	// 深色主题下标签应偏亮（各通道均值更高）。
	if avgRGB(darkLabel) <= avgRGB(lightLabel) {
		t.Errorf("dark label %q not brighter than light %q", darkLabel, lightLabel)
	}
}

func labelFill(t *testing.T, doc *svgDoc) string {
	t.Helper()
	for _, e := range doc.byClass("wardley-node-label") {
		if f := e.attrs["fill"]; f != "" {
			return f
		}
	}
	t.Fatal("no node label found")
	return ""
}

func avgRGB(hex string) float64 {
	hex = strings.TrimPrefix(hex, "#")
	if len(hex) != 6 {
		return 0
	}
	var sum float64
	for i := 0; i < 3; i++ {
		v, _ := strconv.ParseInt(hex[i*2:i*2+2], 16, 64)
		sum += float64(v)
	}
	return sum / 3
}

func TestRender_Empty(t *testing.T) {
	doc, _ := renderOK(t, "wardley-beta", render.DefaultTheme(false))
	// 空图仍画坐标轴与默认阶段。
	if !containsText(doc.texts(), "Evolution") {
		t.Error("missing Evolution axis label")
	}
}

func TestRender_NilDiagram(t *testing.T) {
	if _, err := Render(nil, render.DefaultTheme(false)); err == nil {
		t.Error("Render(nil) should error")
	}
}

func TestRender_Deterministic(t *testing.T) {
	d := mustParse(t, sampleMap)
	a, err := Render(d, render.DefaultTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	b, err := Render(d, render.DefaultTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Error("Render is not deterministic")
	}
}
