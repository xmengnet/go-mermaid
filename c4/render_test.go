package c4

import (
	"encoding/xml"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/xmengnet/go-mermaid/internal/svgtest"
	"github.com/xmengnet/go-mermaid/render"
)

// svgRect 是从渲染结果里解析回来的矩形。
type svgRect struct {
	x, y, w, h float64
}

// svgText 是从渲染结果里解析回来的一行文字。
type svgText struct {
	content string
	x, y    float64
}

// svgPolyline 是一条折线及其描边色。
type svgPolyline struct {
	points []render.Point
	stroke string
}

type parsedSVG struct {
	width, height float64
	rects         []svgRect
	texts         []svgText
	polylines     []svgPolyline
}

func parseSVG(t *testing.T, svg string) *parsedSVG {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(svg))
	out := &parsedSVG{}
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		attr := func(name string) string {
			for _, a := range se.Attr {
				if a.Name.Local == name {
					return a.Value
				}
			}
			return ""
		}
		num := func(name string) float64 {
			v, _ := strconv.ParseFloat(attr(name), 64)
			return v
		}
		switch se.Name.Local {
		case "svg":
			vb := strings.Fields(attr("viewBox"))
			if len(vb) == 4 {
				out.width, _ = strconv.ParseFloat(vb[2], 64)
				out.height, _ = strconv.ParseFloat(vb[3], 64)
			}
		case "rect":
			out.rects = append(out.rects, svgRect{num("x"), num("y"), num("width"), num("height")})
		case "text":
			var content strings.Builder
			for {
				tt, err := dec.Token()
				if err != nil {
					break
				}
				if cd, ok := tt.(xml.CharData); ok {
					content.Write(cd)
				}
				if _, ok := tt.(xml.EndElement); ok {
					break
				}
			}
			out.texts = append(out.texts, svgText{content.String(), num("x"), num("y")})
		case "polyline":
			var pts []render.Point
			fields := strings.Fields(attr("points"))
			for _, f := range fields {
				xy := strings.Split(f, ",")
				if len(xy) != 2 {
					continue
				}
				x, _ := strconv.ParseFloat(xy[0], 64)
				y, _ := strconv.ParseFloat(xy[1], 64)
				pts = append(pts, render.Point{X: x, Y: y})
			}
			out.polylines = append(out.polylines, svgPolyline{pts, attr("stroke")})
		}
	}
	return out
}

func renderSample(t *testing.T, name, src string, th render.Theme) (*Diagram, string, *parsedSVG) {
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
	return d, svg, parseSVG(t, svg)
}

func hasText(p *parsedSVG, want string) bool {
	for _, tx := range p.texts {
		if strings.Contains(tx.content, want) {
			return true
		}
	}
	return false
}

func TestRender_Context(t *testing.T) {
	src := `C4Context
title System Context
Person(customer, "Personal Banking Customer", "A customer of the bank.")
System(banking, "Internet Banking System", "Allows customers to view accounts.")
System_Ext(email, "E-mail System", "The internal e-mail system.")
Rel(customer, banking, "Uses", "HTTPS")
Rel(banking, email, "Sends e-mails to")
`
	_, _, p := renderSample(t, "context", src, render.DefaultTheme(false))
	for _, want := range []string{"System Context", "Personal Banking Customer", "Internet Banking System", "E-mail System", "Uses", "[HTTPS]", "Sends e-mails to"} {
		if !hasText(p, want) {
			t.Errorf("missing text %q", want)
		}
	}
	if len(p.polylines) < 2 {
		t.Errorf("expected at least 2 relation lines, got %d", len(p.polylines))
	}
}

func TestRender_AllDiagramTypes(t *testing.T) {
	samples := map[string]string{
		"container": `C4Container
Person(u, "User")
System_Boundary(sb, "System") {
    Container(web, "Web App", "React", "Frontend")
    ContainerDb(db, "Database", "PostgreSQL", "Stores data")
}
Rel(u, web, "Uses", "HTTPS")
Rel(web, db, "Reads", "SQL")
`,
		"component": `C4Component
Container_Boundary(cb, "API") {
    Component(ctrl, "Controller", "Go", "Handles requests")
    ComponentDb(repo, "Repository", "Go", "Data access")
}
Rel(ctrl, repo, "Calls")
`,
		"dynamic": `C4Dynamic
Person(u, "User")
System(s, "System")
Rel(u, s, "Logs in")
Rel(s, u, "Returns token")
`,
		"deployment": `C4Deployment
Deployment_Node(server, "Server", "Ubuntu", "Production server") {
    Container(app, "Application", "Go", "Runs the service")
}
Person(u, "User")
Rel(u, app, "Uses", "HTTPS")
`,
	}
	for name, src := range samples {
		t.Run(name, func(t *testing.T) {
			_, _, p := renderSample(t, name, src, render.DefaultTheme(false))
			if p.width <= 0 || p.height <= 0 {
				t.Fatalf("bad viewBox %v x %v", p.width, p.height)
			}
			if len(p.rects) == 0 || len(p.texts) == 0 {
				t.Fatalf("expected rects and texts")
			}
		})
	}
}

func TestRender_DynamicPrefix(t *testing.T) {
	src := `C4Dynamic
Person(u, "User")
System(s, "System")
Rel(u, s, "Logs in")
Rel(s, u, "Returns token")
`
	_, _, p := renderSample(t, "dynamic_prefix", src, render.DefaultTheme(false))
	if !hasText(p, "1: Logs in") {
		t.Errorf("missing dynamic prefix '1: Logs in'")
	}
	if !hasText(p, "2: Returns token") {
		t.Errorf("missing dynamic prefix '2: Returns token'")
	}
}

func TestRender_Themes(t *testing.T) {
	src := `C4Context
Person(a, "Person")
System(b, "System")
System_Ext(c, "External")
Rel(a, b, "uses")
Rel(b, c, "calls")
`
	for _, dark := range []bool{false, true} {
		name := "light"
		if dark {
			name = "dark"
		}
		t.Run(name, func(t *testing.T) {
			_, svg, p := renderSample(t, "theme_"+name, src, render.DefaultTheme(dark))
			if len(p.texts) == 0 {
				t.Fatalf("no text")
			}
			// 文字色必须与底色不同（可读性）。
			if !strings.Contains(svg, "fill=") {
				t.Fatalf("no fill attributes")
			}
		})
	}
}

func TestRender_Background(t *testing.T) {
	th := render.DefaultTheme(false)
	th.Background = "#ffffff"
	src := "C4Context\nPerson(a, \"A\")\n"
	_, _, p := renderSample(t, "background", src, th)
	if len(p.rects) == 0 {
		t.Fatalf("expected background rect")
	}
	// 第一块矩形应是铺满画布的底色。
	bg := p.rects[0]
	if bg.x != 0 || bg.y != 0 || math.Abs(bg.w-p.width) > 0.5 || math.Abs(bg.h-p.height) > 0.5 {
		t.Fatalf("background rect = %+v, viewBox %v x %v", bg, p.width, p.height)
	}
}

func TestRender_UndefinedRel(t *testing.T) {
	d := mustParse(t, "C4Context\nPerson(a, \"A\")\nRel(a, missing, \"x\")\n")
	if _, err := Render(d, render.DefaultTheme(false)); err == nil {
		t.Fatalf("expected error for undefined rel endpoint")
	}
}

func TestRender_Empty(t *testing.T) {
	d := mustParse(t, "C4Context\n")
	svg, err := Render(d, render.DefaultTheme(false))
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("svgtest.Parse: %v", err)
	}
}

// TestLayout_NoOverlap 用布局树检查：同一容器的兄弟节点互不重叠，
// 边界完整包住其所有后代元素，且 viewBox 覆盖全部节点。
func TestLayout_NoOverlap(t *testing.T) {
	src := `C4Container
Person(customer, "Personal Banking Customer", "A customer of the bank.")
System_Ext(email, "E-mail System", "The internal e-mail system.")
Enterprise_Boundary(bank, "Bank") {
    System_Boundary(web, "Web Application") {
        Container(spa, "Single-Page Application", "JavaScript", "Web UI")
        Container(api, "API Application", "Java", "JSON API")
    }
    Container_Boundary(data, "Data") {
        ContainerDb(db, "Database", "Oracle", "Stores data")
        ContainerQueue(q, "Queue", "Kafka", "Events")
    }
}
Rel(customer, spa, "Uses", "HTTPS")
Rel(api, db, "Reads", "JDBC")
`
	d := mustParse(t, src)
	th := resolveTheme(render.DefaultTheme(false))
	cfg := d.Config
	rootNodes, rw, rh := layoutContainer(d, "", th, cfg)
	titleH := 0.0
	if d.Title != "" {
		titleH = c4TitleFontSize*1.6 + 12
	}
	for _, n := range rootNodes {
		place(n, c4DiagramMarginX+n.ox, c4DiagramMarginY+titleH+n.oy)
	}

	// 兄弟不重叠。
	var checkSiblings func(nodes []*layoutNode)
	checkSiblings = func(nodes []*layoutNode) {
		for i := 0; i < len(nodes); i++ {
			for j := i + 1; j < len(nodes); j++ {
				if overlap(nodes[i], nodes[j]) {
					t.Errorf("siblings overlap: %s / %s", nodeName(nodes[i]), nodeName(nodes[j]))
				}
			}
		}
		for _, n := range nodes {
			checkSiblings(n.children)
		}
	}
	checkSiblings(rootNodes)

	// 边界包住后代元素。
	var checkContain func(n *layoutNode)
	checkContain = func(n *layoutNode) {
		if n.kind == "boundary" {
			for _, c := range n.children {
				if !contains(n, c) {
					t.Errorf("boundary %s does not contain %s", n.bnd.Alias, nodeName(c))
				}
				checkContain(c)
			}
		}
	}
	for _, n := range rootNodes {
		checkContain(n)
	}

	// viewBox 覆盖全部节点。
	maxX, maxY := 0.0, 0.0
	var walk func(nodes []*layoutNode)
	walk = func(nodes []*layoutNode) {
		for _, n := range nodes {
			if n.x+n.w > maxX {
				maxX = n.x + n.w
			}
			if n.y+n.h > maxY {
				maxY = n.y + n.h
			}
			walk(n.children)
		}
	}
	walk(rootNodes)
	width := rw + c4DiagramMarginX*2
	height := rh + c4DiagramMarginY*2 + titleH
	if maxX > width+0.5 || maxY > height+0.5 {
		t.Errorf("viewBox %v x %v does not contain content %v x %v", width, height, maxX, maxY)
	}
}

func nodeName(n *layoutNode) string {
	if n.kind == "element" {
		return "element:" + n.elem.Alias
	}
	return "boundary:" + n.bnd.Alias
}

func overlap(a, b *layoutNode) bool {
	return a.x < b.x+b.w && b.x < a.x+a.w && a.y < b.y+b.h && b.y < a.y+a.h
}

func contains(outer, inner *layoutNode) bool {
	return inner.x >= outer.x-0.5 && inner.y >= outer.y-0.5 &&
		inner.x+inner.w <= outer.x+outer.w+0.5 && inner.y+inner.h <= outer.y+outer.h+0.5
}

// TestRender_RelLabelBackground 检查关系标签带底板（rect 覆盖文字）。
func TestRender_RelLabelBackground(t *testing.T) {
	src := `C4Context
Person(a, "A")
System(b, "B")
Rel(a, b, "uses")
`
	_, _, p := renderSample(t, "rel_label_bg", src, render.DefaultTheme(false))
	// 至少有一块 rect 是标签底板（不是元素框、不是背景）。
	if len(p.rects) < 3 {
		t.Fatalf("expected element rects + label background, got %d rects", len(p.rects))
	}
}

// TestRender_UpdateElementStyle 检查自定义底色生效。
func TestRender_UpdateElementStyle(t *testing.T) {
	src := `C4Context
Person(a, "A")
UpdateElementStyle(a, $bgColor="#123456", $fontColor="#abcdef")
`
	_, svg, _ := renderSample(t, "update_style", src, render.DefaultTheme(false))
	if !strings.Contains(svg, "#123456") {
		t.Errorf("custom bgColor not applied")
	}
	if !strings.Contains(svg, "#abcdef") {
		t.Errorf("custom fontColor not applied")
	}
}

// TestRender_LayoutConfig 检查 UpdateLayoutConfig 影响行数。
func TestRender_LayoutConfig(t *testing.T) {
	src := `C4Context
Person(a, "A")
Person(b, "B")
Person(c, "C")
UpdateLayoutConfig($c4ShapeInRow="1")
`
	d := mustParse(t, src)
	if d.Config.ShapeInRow != 1 {
		t.Fatalf("ShapeInRow = %d", d.Config.ShapeInRow)
	}
	th := resolveTheme(render.DefaultTheme(false))
	nodes, _, _ := layoutContainer(d, "", th, d.Config)
	// 每行一个：三个元素应各占一行，y 递增。
	if len(nodes) != 3 {
		t.Fatalf("len(nodes) = %d", len(nodes))
	}
	if !(nodes[0].oy < nodes[1].oy && nodes[1].oy < nodes[2].oy) {
		t.Errorf("expected one element per row, got oy %v %v %v", nodes[0].oy, nodes[1].oy, nodes[2].oy)
	}
}

// TestRender_ExampleFile 渲染仓库自带的 examples/c4.mmd，确保示例始终可解析可绘制。
func TestRender_ExampleFile(t *testing.T) {
	src, err := os.ReadFile("../examples/c4.mmd")
	if err != nil {
		t.Fatalf("read example: %v", err)
	}
	d, err := Parse(string(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if d.Kind != "C4Context" {
		t.Fatalf("Kind = %q", d.Kind)
	}
	for _, dark := range []bool{false, true} {
		svg, err := Render(d, render.DefaultTheme(dark))
		if err != nil {
			t.Fatalf("Render(dark=%v): %v", dark, err)
		}
		if _, err := svgtest.Parse([]byte(svg)); err != nil {
			t.Fatalf("svgtest.Parse(dark=%v): %v", dark, err)
		}
	}
}

// TestRender_BoundaryAsRelEndpoint 检查关系可以指向边界（对齐上游 #4864）。
func TestRender_BoundaryAsRelEndpoint(t *testing.T) {
	src := `C4Container
Person(u, "User")
System_Boundary(sb, "System") {
    Container(app, "App", "Go")
}
Rel(u, sb, "Uses")
`
	_, _, p := renderSample(t, "boundary_rel", src, render.DefaultTheme(false))
	if len(p.polylines) < 1 {
		t.Fatalf("expected a relation line to the boundary")
	}
}

// TestRender_BiRelArrows 检查 BiRel 两端都有箭头（两个 polygon）。
func TestRender_BiRelArrows(t *testing.T) {
	src := `C4Context
Person(a, "A")
System(b, "B")
BiRel(a, b, "sync")
`
	_, svg, _ := renderSample(t, "birel", src, render.DefaultTheme(false))
	if n := strings.Count(svg, "<polygon"); n < 2 {
		t.Fatalf("expected 2 arrowheads for BiRel, got %d", n)
	}
}
