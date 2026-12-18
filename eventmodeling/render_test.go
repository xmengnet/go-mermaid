package eventmodeling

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

// ---- 极简 SVG 检查器 ----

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
	pts   []render.Point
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

const sampleModel = `eventmodeling
title Order flow
tf 01 ui OrderUI
tf 02 cmd PlaceOrder
tf 03 evt OrderPlaced
tf 04 rmo OrderList
`

func TestRender_Simple(t *testing.T) {
	doc, _ := renderOK(t, sampleModel, render.DefaultTheme(false))
	if doc.width <= 0 || doc.height <= 0 {
		t.Fatalf("viewBox = %vx%v", doc.width, doc.height)
	}
	texts := doc.texts()
	for _, want := range []string{"OrderUI", "PlaceOrder", "OrderPlaced", "OrderList"} {
		if !containsText(texts, want) {
			t.Errorf("missing box text %q in %v", want, texts)
		}
	}
	for _, want := range []string{"UI/Automation", "Command/Read Model", "Events"} {
		if !containsText(texts, want) {
			t.Errorf("missing swimlane label %q", want)
		}
	}
}

func TestRender_GeometryWithinViewBox(t *testing.T) {
	doc, _ := renderOK(t, sampleModel, render.DefaultTheme(false))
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

func TestRender_BoxesAndSwimlanes(t *testing.T) {
	doc, _ := renderOK(t, sampleModel, render.DefaultTheme(false))
	if got := len(doc.byClass("em-box")); got != 4 {
		t.Errorf("boxes = %d, want 4", got)
	}
	if got := len(doc.byClass("em-swimlane")); got != 3 {
		t.Errorf("swimlanes = %d, want 3", got)
	}
}

func TestRender_Relations(t *testing.T) {
	doc, _ := renderOK(t, sampleModel, render.DefaultTheme(false))
	// 4 个框，第一个无前驱，其余 3 个各有一条推断关系。
	if got := len(doc.byClass("em-relation")); got != 3 {
		t.Errorf("relations = %d, want 3", got)
	}
	// 每条关系一个箭头三角。
	if got := doc.countTag("polygon"); got != 3 {
		t.Errorf("arrowheads = %d, want 3", got)
	}
}

func TestRender_ExplicitSources(t *testing.T) {
	src := `eventmodeling
tf 01 ui UI
tf 02 cmd Command
tf 03 evt Event ->> 01`
	doc, _ := renderOK(t, src, render.DefaultTheme(false))
	// 02 推断自 01，03 显式指向 01。
	if got := len(doc.byClass("em-relation")); got != 2 {
		t.Errorf("relations = %d, want 2", got)
	}
}

func TestRender_NamespaceLanes(t *testing.T) {
	src := `eventmodeling
tf 01 cmd Inventory.AddItem
tf 02 evt Inventory.ItemAdded
tf 03 cmd Inventory.RemoveItem`
	doc, _ := renderOK(t, src, render.DefaultTheme(false))
	// 同命名空间的 cmd 共享一条泳道，evt 另一条。
	if got := len(doc.byClass("em-swimlane")); got != 2 {
		t.Errorf("swimlanes = %d, want 2", got)
	}
	var cmdLane int
	for _, txt := range doc.texts() {
		if strings.TrimSpace(txt) == "C/RM: Inventory" {
			cmdLane++
		}
	}
	if cmdLane != 1 {
		t.Errorf("C/RM: Inventory lane count = %d, want 1", cmdLane)
	}
}

func TestRender_DataBlock(t *testing.T) {
	src := `eventmodeling
tf 01 cmd AddItem
tf 02 evt ItemAdded [[ItemAddedData]]

data ItemAddedData
{
  productId: 7
}`
	doc, _ := renderOK(t, src, render.DefaultTheme(false))
	if !containsText(doc.texts(), "productId: 7") {
		t.Errorf("data block text missing in %v", doc.texts())
	}
}

func TestRender_Themes(t *testing.T) {
	light, _ := renderOK(t, sampleModel, render.DefaultTheme(false))
	dark, _ := renderOK(t, sampleModel, render.DefaultTheme(true))

	lightBg := bgFill(t, light)
	darkBg := bgFill(t, dark)
	if lightBg == darkBg {
		t.Errorf("background identical across themes: %q", lightBg)
	}
	if avgRGB(darkBg) >= avgRGB(lightBg) {
		t.Errorf("dark background %q not darker than light %q", darkBg, lightBg)
	}
}

func bgFill(t *testing.T, doc *svgDoc) string {
	t.Helper()
	for _, e := range doc.byClass("em-background") {
		if f := e.attrs["fill"]; f != "" {
			return f
		}
	}
	t.Fatal("no background found")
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
	doc, _ := renderOK(t, "eventmodeling", render.DefaultTheme(false))
	if doc.width <= 0 || doc.height <= 0 {
		t.Errorf("viewBox = %vx%v", doc.width, doc.height)
	}
}

func TestRender_NilDiagram(t *testing.T) {
	if _, err := Render(nil, render.DefaultTheme(false)); err == nil {
		t.Error("Render(nil) should error")
	}
}

func TestRender_Deterministic(t *testing.T) {
	d := mustParse(t, sampleModel)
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
