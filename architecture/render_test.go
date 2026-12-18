package architecture

import (
	"encoding/xml"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/xmengnet/go-mermaid/internal/svgtest"
	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// ---------------------------------------------------------------------------
// 渲染测试的几何审计。
//
// 断言全部基于输出的 SVG 本身：重新解析一遍，用与布局同一套 text 度量
// 还原每个节点的完整盒子（图标框 + 下方标题），再检查节点不重叠、
// 分组框包含成员、边数正确、viewBox 包住所有内容。这样既不依赖
// 系统字体的精确像素，也能在 MERMAID_TEXT_METRICS=estimator 下通过。
// ---------------------------------------------------------------------------

type svgPoint struct{ x, y float64 }

type svgRect struct {
	x, y, w, h float64
	dashed     bool
}

type svgCircle struct {
	cx, cy, r float64
}

type svgText struct {
	x, y   float64
	size   float64
	anchor string
	body   string
}

type svgDoc struct {
	viewBox  [4]float64
	rects    []svgRect
	circles  []svgCircle
	polygons [][]svgPoint
	paths    []string
	texts    []svgText
}

func parseSVG(t *testing.T, svg string) *svgDoc {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(svg))
	out := &svgDoc{}
	type frame struct{ dx, dy float64 }
	stack := []frame{{}}
	cur := func() frame { return stack[len(stack)-1] }
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch el := tok.(type) {
		case xml.StartElement:
			attrs := map[string]string{}
			for _, a := range el.Attr {
				attrs[a.Name.Local] = a.Value
			}
			dx, dy := cur().dx, cur().dy
			if tf := attrs["transform"]; tf != "" {
				var tx, ty float64
				if _, err := fmt.Sscanf(tf, "translate(%f %f)", &tx, &ty); err == nil {
					dx += tx
					dy += ty
				}
			}
			num := func(k string) float64 {
				v, _ := strconv.ParseFloat(attrs[k], 64)
				return v
			}
			switch el.Name.Local {
			case "svg":
				var vb [4]float64
				if _, err := fmt.Sscanf(attrs["viewBox"], "%f %f %f %f", &vb[0], &vb[1], &vb[2], &vb[3]); err != nil {
					t.Fatalf("bad viewBox %q", attrs["viewBox"])
				}
				out.viewBox = vb
			case "rect":
				out.rects = append(out.rects, svgRect{
					x: num("x") + dx, y: num("y") + dy, w: num("width"), h: num("height"),
					dashed: attrs["stroke-dasharray"] != "",
				})
			case "circle":
				out.circles = append(out.circles, svgCircle{cx: num("cx") + dx, cy: num("cy") + dy, r: num("r")})
			case "polygon":
				out.polygons = append(out.polygons, parsePoints(t, attrs["points"], dx, dy))
			case "path":
				out.paths = append(out.paths, attrs["d"])
			case "text":
				size := num("font-size")
				if size == 0 {
					size = 16
				}
				out.texts = append(out.texts, svgText{
					x: num("x") + dx, y: num("y") + dy, size: size,
					anchor: attrs["text-anchor"], body: "",
				})
			}
			stack = append(stack, frame{dx: dx, dy: dy})
		case xml.EndElement:
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			if len(out.texts) > 0 {
				if s := strings.TrimSpace(string(el)); s != "" {
					last := &out.texts[len(out.texts)-1]
					if last.body != "" {
						last.body += " "
					}
					last.body += s
				}
			}
		}
	}
	return out
}

func parsePoints(t *testing.T, s string, dx, dy float64) []svgPoint {
	t.Helper()
	fields := strings.Fields(s)
	pts := make([]svgPoint, 0, len(fields))
	for _, f := range fields {
		var x, y float64
		if _, err := fmt.Sscanf(f, "%f,%f", &x, &y); err != nil {
			t.Fatalf("bad point %q", f)
		}
		pts = append(pts, svgPoint{x + dx, y + dy})
	}
	return pts
}

// svgNodeBox 是从 SVG 还原出来的完整节点盒（图标框 + 标题）。
type svgNodeBox struct {
	label string
	x0    float64
	y0    float64
	x1    float64
	y1    float64
}

func (b svgNodeBox) overlaps(o svgNodeBox) bool {
	const eps = 0.5
	return b.x0 < o.x1-eps && o.x0 < b.x1-eps && b.y0 < o.y1-eps && o.y0 < b.y1-eps
}

// nodeBoxes 把 80×80 的图标框连同它下方的标题还原成完整节点盒。
func nodeBoxes(t *testing.T, doc *svgDoc, th render.Theme) []svgNodeBox {
	t.Helper()
	fontSize := th.FontSize
	if fontSize <= 0 {
		fontSize = 13
	}
	st := text.Style{Family: th.FontFamily, Size: fontSize}
	var out []svgNodeBox
	for _, r := range doc.rects {
		if math.Abs(r.w-iconSize) > 0.01 || math.Abs(r.h-iconSize) > 0.01 {
			continue
		}
		cx := r.x + r.w/2
		// 只认紧贴图标框下方的那一串文字，避免把更下面节点的标题算进来。
		var cand []svgText
		for _, tx := range doc.texts {
			if math.Abs(tx.x-cx) > 1 || tx.y <= r.y+r.h {
				continue
			}
			cand = append(cand, tx)
		}
		sort.Slice(cand, func(i, j int) bool { return cand[i].y < cand[j].y })
		var lines []string
		bottom := r.y + r.h
		for i, tx := range cand {
			if i > 0 && tx.y-cand[i-1].y > fontSize*text.LineHeightFactor*1.2 {
				break
			}
			lines = append(lines, tx.body)
			bottom = math.Max(bottom, tx.y+tx.size*0.3)
		}
		width := iconSize
		for _, l := range lines {
			width = math.Max(width, text.Measure(l, st)+8)
		}
		out = append(out, svgNodeBox{
			label: strings.Join(lines, " "),
			x0:    cx - width/2,
			y0:    r.y,
			x1:    cx + width/2,
			y1:    bottom,
		})
	}
	return out
}

func renderSample(t *testing.T, name, src string, th render.Theme) (*Diagram, *svgDoc, string) {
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
	return d, parseSVG(t, svg), svg
}

// samples 覆盖上游文档与 e2e 用例里的典型写法。
var samples = map[string]string{
	"groups": `architecture-beta
    group api(cloud)[API]

    service db(database)[Database] in api
    service disk1(disk)[Storage] in api
    service disk2(disk)[Storage] in api
    service server(server)[Server] in api
    service gateway(internet)[Gateway]

    db:L -- R:server
    disk1:T -- B:server
    disk2:T -- B:db
    server:T -- B:gateway
`,
	"arrows": `architecture-beta
  service servC(server)[Server 1]
  service servL(server)[Server 2]
  service servR(server)[Server 3]
  service servT(server)[Server 4]
  service servB(server)[Server 5]

  servC:L --> R:servL
  servC:R --> L:servR
  servC:T --> B:servT
  servC:B --> T:servB
`,
	"junctions": `architecture-beta
  service left_disk(disk)[Disk]
  service top_disk(disk)[Disk]
  service bottom_disk(disk)[Disk]
  service top_gateway(internet)[Gateway]
  service bottom_gateway(internet)[Gateway]
  junction juncC
  junction juncR

  left_disk:R -- L:juncC
  top_disk:B -- T:juncC
  bottom_disk:T -- B:juncC
  juncC:R -- L:juncR
  top_gateway:B -- T:juncR
  bottom_gateway:T -- B:juncR
`,
	"edge_labels": `architecture-beta
  group api(cloud)[API]
  service db(database)[Database] in api
  service server(server)[Server] in api
  db:R -[queries]- L:server
`,
	"group_edges": `architecture-beta
  group g1(cloud)[Group One]
  group g2(cloud)[Group Two]
  service a(server)[Server A] in g1
  service b(server)[Server B] in g2
  a{group}:B --> T:b{group}
`,
	"nested": `architecture-beta
  group sub1(cloud)[Subscription A]
  group vnet1(cloud)[VNet A] in sub1
  service vm1(server)[VM] in vnet1

  group sub2(cloud)[Subscription B]
  group shared(cloud)[Shared] in sub2
  service reg(database)[Registry] in shared

  group env(cloud)[Environment] in sub2
  group vnet(cloud)[VNet] in env
  group snet1(cloud)[App Subnet] in vnet
  service nsg(server)[NSG] in snet1
  service asp(server)[App Plan] in snet1
  service web(server)[Web App] in snet1

  group snet2(cloud)[PE Subnet] in vnet
  service pe1(server)[PE Blob] in snet2
  service pe2(server)[PE Bus] in snet2

  service storage(disk)[Storage] in env
  service container(disk)[Container] in env
  service bus(server)[Service Bus] in env
  service dns(server)[DNS Zone] in env

  service client(internet)[Client]

  reg:B --> T:web
  nsg:R --> L:asp
  asp:R --> L:web
  web:R --> L:pe1
  pe1:R --> L:storage
  storage:B --> T:container
  web:B --> T:pe2
  pe2:R -- L:bus
  vm1:R --> L:pe2
`,
	"chain": `architecture-beta
  service a(server)[A]
  service b(server)[B]
  service c(server)[C]
  a:R --> L:b
  b:R --> L:c
`,
	"icon_text": `architecture-beta
  service a("hello")[A]
  service b[No Icon]
  a:R -- L:b
`,
	"groups_only": `architecture-beta
  group a(cloud)[Alpha]
  group b(cloud)[Beta]
`,
	"empty_group": `architecture-beta
  group lonely(cloud)[Lonely]
  service a(server)[A]
`,
	"title": `architecture-beta
  title Simple Architecture Diagram
  accTitle: Accessibility Title
  accDescr: Accessibility Description
  service a(server)[A]
`,
}

func TestRender_Samples(t *testing.T) {
	for name, src := range samples {
		t.Run(name, func(t *testing.T) {
			for _, dark := range []bool{false, true} {
				th := render.DefaultTheme(dark)
				d, doc, svg := renderSample(t, name, src, th)

				// 边数：每条边一条 path。
				if got := len(doc.paths); got != len(d.Edges) {
					t.Fatalf("dark=%v: paths = %d, want %d\n%s", dark, got, len(d.Edges), svg)
				}
				// 节点不重叠。
				boxes := nodeBoxes(t, doc, th)
				want := len(d.Services)
				if got := len(boxes); got != want {
					t.Fatalf("dark=%v: node boxes = %d, want %d\n%s", dark, got, want, svg)
				}
				for i := 0; i < len(boxes); i++ {
					for j := i + 1; j < len(boxes); j++ {
						if boxes[i].overlaps(boxes[j]) {
							t.Fatalf("dark=%v: nodes overlap: %+v vs %+v\n%s", dark, boxes[i], boxes[j], svg)
						}
					}
				}
				// 文本内容：每个服务标题都出现在 SVG 里。
				var all strings.Builder
				for _, tx := range doc.texts {
					all.WriteString(tx.body)
					all.WriteByte('\n')
				}
				for _, n := range d.Services {
					if n.Title != "" && !strings.Contains(all.String(), n.Title) {
						t.Fatalf("dark=%v: missing title %q\n%s", dark, n.Title, svg)
					}
				}
				for _, g := range d.Groups {
					if g.Title != "" && !strings.Contains(all.String(), g.Title) {
						t.Fatalf("dark=%v: missing group title %q\n%s", dark, g.Title, svg)
					}
				}
				// viewBox 包住所有内容。
				checkViewBox(t, doc, svg)
			}
		})
	}
}

// checkViewBox 要求所有绘制内容都落在 viewBox 内。
func checkViewBox(t *testing.T, doc *svgDoc, svg string) {
	t.Helper()
	x0, y0 := doc.viewBox[0], doc.viewBox[1]
	x1, y1 := x0+doc.viewBox[2], y0+doc.viewBox[3]
	const tol = 0.6
	inside := func(x, y float64) bool {
		return x >= x0-tol && x <= x1+tol && y >= y0-tol && y <= y1+tol
	}
	for _, r := range doc.rects {
		if !inside(r.x, r.y) || !inside(r.x+r.w, r.y+r.h) {
			t.Fatalf("rect %+v outside viewBox %v\n%s", r, doc.viewBox, svg)
		}
	}
	for _, c := range doc.circles {
		if !inside(c.cx-c.r, c.cy-c.r) || !inside(c.cx+c.r, c.cy+c.r) {
			t.Fatalf("circle %+v outside viewBox %v\n%s", c, doc.viewBox, svg)
		}
	}
	for _, p := range doc.polygons {
		for _, pt := range p {
			if !inside(pt.x, pt.y) {
				t.Fatalf("polygon point %+v outside viewBox %v\n%s", pt, doc.viewBox, svg)
			}
		}
	}
	for _, d := range doc.paths {
		for _, v := range pathNumbers(d) {
			if v < math.Min(x0, y0)-tol || v > math.Max(x1, y1)+tol {
				t.Fatalf("path coordinate %.2f outside viewBox %v (%s)\n%s", v, doc.viewBox, d, svg)
			}
		}
	}
	for _, tx := range doc.texts {
		if !inside(tx.x, tx.y) {
			t.Fatalf("text %+v outside viewBox %v\n%s", tx, doc.viewBox, svg)
		}
	}
}

// pathNumbers 取出 path 数据里的所有数字（本渲染器只输出 M/L）。
func pathNumbers(d string) []float64 {
	var out []float64
	var cur strings.Builder
	flush := func() {
		if cur.Len() == 0 {
			return
		}
		if v, err := strconv.ParseFloat(cur.String(), 64); err == nil {
			out = append(out, v)
		}
		cur.Reset()
	}
	for i := 0; i < len(d); i++ {
		c := d[i]
		if c >= '0' && c <= '9' || c == '.' || c == '-' {
			cur.WriteByte(c)
			continue
		}
		flush()
	}
	flush()
	return out
}

func TestRender_GroupContainsMembers(t *testing.T) {
	for name, src := range samples {
		t.Run(name, func(t *testing.T) {
			th := render.DefaultTheme(false)
			d, doc, svg := renderSample(t, name, src, th)
			frames := map[string]svgRect{}
			for _, r := range doc.rects {
				if !r.dashed {
					continue
				}
				// 分组标题画在框内左上角，用它的文字反查分组。
				for _, tx := range doc.texts {
					if tx.anchor != "start" || tx.body == "" {
						continue
					}
					if tx.x >= r.x && tx.x <= r.x+r.w && tx.y >= r.y && tx.y <= r.y+40 {
						frames[tx.body] = r
					}
				}
			}
			boxes := nodeBoxes(t, doc, th)
			for _, g := range d.Groups {
				f, ok := frames[g.Title]
				if !ok {
					t.Fatalf("no frame for group %q\n%s", g.Title, svg)
				}
				for _, n := range d.Services {
					if n.In != g.ID {
						continue
					}
					var box *svgNodeBox
					for i := range boxes {
						if boxes[i].label == n.Title {
							box = &boxes[i]
							break
						}
					}
					if box == nil {
						t.Fatalf("no box for service %q\n%s", n.ID, svg)
					}
					if box.x0 < f.x-0.5 || box.x1 > f.x+f.w+0.5 || box.y0 < f.y-0.5 || box.y1 > f.y+f.h+0.5 {
						t.Fatalf("service %q %+v not inside group %q %+v\n%s", n.ID, *box, g.ID, f, svg)
					}
				}
			}
		})
	}
}

func TestRender_ArrowHeads(t *testing.T) {
	src := `architecture-beta
  service a(server)[A]
  service b(server)[B]
  service c(server)[C]
  a:R --> L:b
  b:R <-- L:c
  a:B <--> T:c
`
	_, doc, svg := renderSample(t, "arrows", src, render.DefaultTheme(false))
	if got, want := len(doc.polygons), 4; got != want {
		t.Fatalf("arrow polygons = %d, want %d\n%s", got, want, svg)
	}
	for _, p := range doc.polygons {
		if len(p) != 3 {
			t.Fatalf("arrow polygon has %d points, want 3\n%s", len(p), svg)
		}
	}
}

func TestRender_EdgeLabel(t *testing.T) {
	src := `architecture-beta
  service a(server)[A]
  service b(server)[B]
  a:R -[queries]- L:b
`
	_, doc, svg := renderSample(t, "label", src, render.DefaultTheme(false))
	found := false
	for _, tx := range doc.texts {
		if tx.body == "queries" {
			found = true
		}
	}
	if !found {
		t.Fatalf("edge label missing\n%s", svg)
	}
}

func TestRender_Themes(t *testing.T) {
	src := samples["groups"]
	light, _, lightSVG := renderSample(t, "light", src, render.DefaultTheme(false))
	dark, _, darkSVG := renderSample(t, "dark", src, render.DefaultTheme(true))
	if len(light.Services) != len(dark.Services) {
		t.Fatalf("theme changed the model")
	}
	lightTheme := render.DefaultTheme(false)
	darkTheme := render.DefaultTheme(true)
	if !strings.Contains(lightSVG, lightTheme.NodeFill) {
		t.Fatalf("light SVG missing NodeFill %q", lightTheme.NodeFill)
	}
	if !strings.Contains(darkSVG, darkTheme.NodeFill) {
		t.Fatalf("dark SVG missing NodeFill %q", darkTheme.NodeFill)
	}
	if strings.Contains(darkSVG, lightTheme.NodeFill) {
		t.Fatalf("dark SVG leaked the light NodeFill")
	}
}

func TestRender_EmptyDiagram(t *testing.T) {
	d := mustParse(t, "architecture-beta\n")
	svg, err := Render(d, render.DefaultTheme(false))
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("svgtest.Parse: %v\n%s", err, svg)
	}
}

func TestRender_NilDiagram(t *testing.T) {
	if _, err := Render(nil, render.DefaultTheme(false)); err == nil {
		t.Fatal("Render(nil) = nil error")
	}
}

func TestRender_Deterministic(t *testing.T) {
	src := samples["nested"]
	th := render.DefaultTheme(false)
	d := mustParse(t, src)
	first, err := Render(d, th)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	for i := 0; i < 3; i++ {
		again, err := Render(d, th)
		if err != nil {
			t.Fatalf("Render: %v", err)
		}
		if again != first {
			t.Fatalf("render %d differs from the first run", i)
		}
	}
}

func TestRender_Title(t *testing.T) {
	d, doc, svg := renderSample(t, "title", samples["title"], render.DefaultTheme(false))
	if d.Title != "Simple Architecture Diagram" {
		t.Fatalf("title = %q", d.Title)
	}
	found := false
	for _, tx := range doc.texts {
		if tx.body == d.Title {
			found = true
		}
	}
	if !found {
		t.Fatalf("title text missing\n%s", svg)
	}
	if doc.viewBox[1] >= 0 {
		t.Fatalf("viewBox should start above 0 to hold the title, got %v", doc.viewBox)
	}
}

func TestRender_JunctionDots(t *testing.T) {
	_, doc, svg := renderSample(t, "junctions", samples["junctions"], render.DefaultTheme(false))
	if len(doc.circles) != 2 {
		t.Fatalf("junction dots = %d, want 2\n%s", len(doc.circles), svg)
	}
}

// TestRender_EdgeCases 覆盖单节点、只有汇合点、超长标题、自环、无图标、
// 同一对节点多条边等边界写法。
func TestRender_EdgeCases(t *testing.T) {
	cases := map[string]string{
		"single_service": "architecture-beta\n  service a(server)[A]\n",
		"junction_only":  "architecture-beta\n  junction j\n",
		"long_title":     "architecture-beta\n  title A Very Long Title That Is Much Wider Than The Diagram Itself\n  service a(server)[A]\n",
		"self_edge":      "architecture-beta\n  service a(server)[A]\n  a:R -- L:a\n",
		"no_icon":        "architecture-beta\n  service a[A]\n  service b[B]\n  a:R -- L:b\n",
		"multi_edge":     "architecture-beta\n  service a(server)[A]\n  service b(server)[B]\n  a:R -- L:b\n  a:R --> L:b\n  a:B -- T:b\n",
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			for _, dark := range []bool{false, true} {
				_, doc, svg := renderSample(t, name, src, render.DefaultTheme(dark))
				checkViewBox(t, doc, svg)
			}
		})
	}
}

// TestRender_ExampleFile 确保 examples/architecture.mmd 能解析、渲染并通过几何检查。
func TestRender_ExampleFile(t *testing.T) {
	data, err := os.ReadFile("../examples/architecture.mmd")
	if err != nil {
		t.Fatalf("read example: %v", err)
	}
	src := string(data)
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(d.Groups) == 0 || len(d.Services) == 0 || len(d.Edges) == 0 || len(d.Junctions) == 0 {
		t.Fatalf("example should show groups, services, junctions and edges: %+v", d)
	}
	for _, dark := range []bool{false, true} {
		th := render.DefaultTheme(dark)
		_, doc, svg := renderSample(t, "example", src, th)
		if got := len(doc.paths); got != len(d.Edges) {
			t.Fatalf("dark=%v: paths = %d, want %d\n%s", dark, got, len(d.Edges), svg)
		}
		boxes := nodeBoxes(t, doc, th)
		for i := 0; i < len(boxes); i++ {
			for j := i + 1; j < len(boxes); j++ {
				if boxes[i].overlaps(boxes[j]) {
					t.Fatalf("dark=%v: nodes overlap: %+v vs %+v", dark, boxes[i], boxes[j])
				}
			}
		}
		checkViewBox(t, doc, svg)
	}
}
