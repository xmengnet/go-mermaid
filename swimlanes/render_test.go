package swimlanes

import (
	"encoding/xml"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/xmengnet/go-mermaid/internal/svgtest"
	"github.com/xmengnet/go-mermaid/render"
)

// svgEl 是测试里用到的最小 SVG 元素视图。
type svgEl struct {
	tag   string
	attrs map[string]string
	text  string
}

// collectEls 把 SVG 里的叶子元素收集成扁平列表。
func collectEls(t *testing.T, svg string) []svgEl {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(svg))
	var out []svgEl
	var stack []*svgEl
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch v := tok.(type) {
		case xml.StartElement:
			el := &svgEl{tag: v.Name.Local, attrs: make(map[string]string, len(v.Attr))}
			for _, a := range v.Attr {
				el.attrs[a.Name.Local] = a.Value
			}
			stack = append(stack, el)
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].text += string(v)
			}
		case xml.EndElement:
			if len(stack) == 0 {
				continue
			}
			el := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			out = append(out, *el)
		}
	}
	return out
}

func byClass(els []svgEl, class string) []svgEl {
	var out []svgEl
	for _, el := range els {
		if el.attrs["class"] == class {
			out = append(out, el)
		}
	}
	return out
}

func byTag(els []svgEl, tag string) []svgEl {
	var out []svgEl
	for _, el := range els {
		if el.tag == tag {
			out = append(out, el)
		}
	}
	return out
}

func attrF(t *testing.T, el svgEl, name string) float64 {
	t.Helper()
	v, err := strconv.ParseFloat(el.attrs[name], 64)
	if err != nil {
		t.Fatalf("<%s> 的 %s = %q 不是数字", el.tag, name, el.attrs[name])
	}
	return v
}

// rectBox 返回 rect 元素的 (x, y, w, h)。
func rectBox(t *testing.T, el svgEl) (x, y, w, h float64) {
	t.Helper()
	return attrF(t, el, "x"), attrF(t, el, "y"), attrF(t, el, "width"), attrF(t, el, "height")
}

var viewBoxRe = regexp.MustCompile(`viewBox="(-?[0-9.]+) (-?[0-9.]+) ([0-9.]+) ([0-9.]+)"`)

func parseViewBox(t *testing.T, svg string) (minX, minY, w, h float64) {
	t.Helper()
	m := viewBoxRe.FindStringSubmatch(svg)
	if m == nil {
		t.Fatalf("SVG 里没有 viewBox：\n%s", svg)
	}
	vals := make([]float64, 4)
	for i := 0; i < 4; i++ {
		v, err := strconv.ParseFloat(m[i+1], 64)
		if err != nil {
			t.Fatalf("viewBox %q: %v", m[0], err)
		}
		vals[i] = v
	}
	return vals[0], vals[1], vals[2], vals[3]
}

func mustRender(t *testing.T, d *Diagram, th render.Theme) string {
	t.Helper()
	svg, err := Render(d, th)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("svgtest.Parse: %v\n%s", err, svg)
	}
	return svg
}

const twoLaneSrc = `swimlane-beta TD
  subgraph Dep1
   Start
   Process1
  end
  subgraph Dep2
  Process2
  Process3
  end

  Start --> Process1 --> Process2 --> Process3
`

// assertLanesHoldNodes 检查每条泳道的矩形都包住自己的节点，且节点两两不重叠。
func assertLanesHoldNodes(t *testing.T, d *Diagram) {
	t.Helper()
	const eps = 0.01
	for _, l := range d.Lanes {
		for _, id := range l.NodeIDs {
			n := d.NodeByID(id)
			if n == nil {
				t.Fatalf("泳道 %q 引用了不存在的节点 %q", l.ID, id)
			}
			if n.X-n.Width/2 < l.X-eps || n.X+n.Width/2 > l.X+l.Width+eps ||
				n.Y-n.Height/2 < l.Y-eps || n.Y+n.Height/2 > l.Y+l.Height+eps {
				t.Fatalf("节点 %q（%.2f,%.2f %.2fx%.2f）不在泳道 %q（%.2f,%.2f %.2fx%.2f）内",
					id, n.X, n.Y, n.Width, n.Height, l.ID, l.X, l.Y, l.Width, l.Height)
			}
		}
	}
	for i := 0; i < len(d.Nodes); i++ {
		for j := i + 1; j < len(d.Nodes); j++ {
			a, b := d.Nodes[i], d.Nodes[j]
			if math.Abs(a.X-b.X) < (a.Width+b.Width)/2-eps &&
				math.Abs(a.Y-b.Y) < (a.Height+b.Height)/2-eps {
				t.Fatalf("节点 %q 与 %q 重叠", a.ID, b.ID)
			}
		}
	}
}

// assertInsideViewBox 检查所有泳道与节点都落在 viewBox 内。
func assertInsideViewBox(t *testing.T, svg string, d *Diagram) {
	t.Helper()
	minX, minY, w, h := parseViewBox(t, svg)
	const eps = 0.01
	check := func(name string, x, y, rw, rh float64) {
		if x < minX-eps || y < minY-eps || x+rw > minX+w+eps || y+rh > minY+h+eps {
			t.Fatalf("%s（%.2f,%.2f %.2fx%.2f）超出 viewBox（%.2f,%.2f %.2fx%.2f）",
				name, x, y, rw, rh, minX, minY, w, h)
		}
	}
	for _, l := range d.Lanes {
		check("泳道 "+l.ID, l.X, l.Y, l.Width, l.Height)
	}
	for _, n := range d.Nodes {
		check("节点 "+n.ID, n.X-n.Width/2, n.Y-n.Height/2, n.Width, n.Height)
	}
}

func TestRender_Basic(t *testing.T) {
	d := mustParse(t, twoLaneSrc)
	svg := mustRender(t, d, render.DefaultTheme(false))
	els := collectEls(t, svg)

	if got := len(byClass(els, "swimlane-body")); got != len(d.Lanes) {
		t.Fatalf("泳道色带数 = %d, want %d", got, len(d.Lanes))
	}
	if got := len(byClass(els, "swimlane-title")); got != len(d.Lanes) {
		t.Fatalf("泳道标题带数 = %d, want %d", got, len(d.Lanes))
	}
	if got := len(byClass(els, "swimlane-node")); got != len(d.Nodes) {
		t.Fatalf("节点形状数 = %d, want %d", got, len(d.Nodes))
	}
	if got := len(byTag(els, "polyline")); got != len(d.Edges) {
		t.Fatalf("边折线数 = %d, want %d", got, len(d.Edges))
	}

	// 文本内容：泳道标题与节点标签都要出现。
	var texts []string
	for _, el := range byTag(els, "text") {
		texts = append(texts, strings.TrimSpace(el.text))
	}
	joined := strings.Join(texts, "|")
	for _, want := range []string{"Dep1", "Dep2", "Start", "Process1", "Process2", "Process3"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("SVG 文本缺少 %q：%s", want, joined)
		}
	}

	assertLanesHoldNodes(t, d)
	assertInsideViewBox(t, svg, d)
}

func TestRender_LaneBandsMatchModel(t *testing.T) {
	d := mustParse(t, twoLaneSrc)
	svg := mustRender(t, d, render.DefaultTheme(false))
	bodies := byClass(collectEls(t, svg), "swimlane-body")

	if len(bodies) != len(d.Lanes) {
		t.Fatalf("泳道色带数 = %d, want %d", len(bodies), len(d.Lanes))
	}
	for i, l := range d.Lanes {
		x, y, w, h := rectBox(t, bodies[i])
		if math.Abs(x-l.X) > 0.01 || math.Abs(y-l.Y) > 0.01 ||
			math.Abs(w-l.Width) > 0.01 || math.Abs(h-l.Height) > 0.01 {
			t.Fatalf("泳道 %q 的色带（%.2f,%.2f %.2fx%.2f）与模型（%.2f,%.2f %.2fx%.2f）不一致",
				l.ID, x, y, w, h, l.X, l.Y, l.Width, l.Height)
		}
	}
}

func TestRender_TD_LanesAreColumns(t *testing.T) {
	d := mustParse(t, twoLaneSrc)
	mustRender(t, d, render.DefaultTheme(false))

	if len(d.Lanes) != 2 {
		t.Fatalf("len(Lanes) = %d, want 2", len(d.Lanes))
	}
	for _, l := range d.Lanes {
		if l.Height <= l.Width {
			t.Fatalf("TD 的泳道应是纵向列，%q 得到 %.2fx%.2f", l.ID, l.Width, l.Height)
		}
	}
	// 泳道沿 X 依次排开，互不重叠。
	if d.Lanes[0].X+d.Lanes[0].Width > d.Lanes[1].X+0.01 {
		t.Fatalf("泳道在 X 轴上重叠：%v / %v", d.Lanes[0], d.Lanes[1])
	}
}

func TestRender_LR_LanesAreRows(t *testing.T) {
	src := `swimlane-beta LR
subgraph Requestor
  24[Inform Supply Chain Associate]
end
subgraph Approver
  25[Submit chosen RFQ for Approval]
end
24 --> 25
`
	d := mustParse(t, src)
	svg := mustRender(t, d, render.DefaultTheme(false))

	if len(d.Lanes) != 2 {
		t.Fatalf("len(Lanes) = %d, want 2", len(d.Lanes))
	}
	for _, l := range d.Lanes {
		if l.Width <= l.Height {
			t.Fatalf("LR 的泳道应是横向条带，%q 得到 %.2fx%.2f", l.ID, l.Width, l.Height)
		}
	}
	if d.Lanes[0].Y+d.Lanes[0].Height > d.Lanes[1].Y+0.01 {
		t.Fatalf("泳道在 Y 轴上重叠：%v / %v", d.Lanes[0], d.Lanes[1])
	}
	// 标题带在左侧：标题带宽度等于 laneTitleBand。
	titles := byClass(collectEls(t, svg), "swimlane-title")
	if len(titles) != 2 {
		t.Fatalf("泳道标题带数 = %d, want 2", len(titles))
	}
	for _, el := range titles {
		if w := attrF(t, el, "width"); math.Abs(w-laneTitleBand) > 0.01 {
			t.Fatalf("LR 标题带宽度 = %.2f, want %.2f", w, laneTitleBand)
		}
	}
	assertLanesHoldNodes(t, d)
}

func TestRender_CrossLaneEdgeIsOrthogonal(t *testing.T) {
	d := mustParse(t, twoLaneSrc)
	svg := mustRender(t, d, render.DefaultTheme(false))

	// Process1（Dep1）→ Process2（Dep2）是跨泳道边，应走三段正交折线。
	var cross *svgEl
	for _, el := range byTag(collectEls(t, svg), "polyline") {
		pts := strings.Fields(el.attrs["points"])
		if len(pts) == 4 {
			cross = &el
			break
		}
	}
	if cross == nil {
		t.Fatalf("没有找到 4 点正交折线：\n%s", svg)
	}
	pts := strings.Fields(cross.attrs["points"])
	// 第 1、2 点同 y，第 2、3 点同 x，第 3、4 点同 y。
	parse := func(s string) (float64, float64) {
		xy := strings.Split(s, ",")
		x, _ := strconv.ParseFloat(xy[0], 64)
		y, _ := strconv.ParseFloat(xy[1], 64)
		return x, y
	}
	x0, y0 := parse(pts[0])
	x1, y1 := parse(pts[1])
	x2, y2 := parse(pts[2])
	x3, y3 := parse(pts[3])
	if math.Abs(y0-y1) > 0.01 || math.Abs(x1-x2) > 0.01 || math.Abs(y2-y3) > 0.01 {
		t.Fatalf("跨泳道折线不是正交的：%v", pts)
	}
	if math.Abs(x0-x1) < 0.01 || math.Abs(y1-y2) < 0.01 || math.Abs(x2-x3) < 0.01 {
		t.Fatalf("跨泳道折线退化了：%v", pts)
	}
}

func TestRender_SameLaneEdgeIsStraight(t *testing.T) {
	d := mustParse(t, "swimlane-beta TD\nsubgraph L\n  A\n  B\nend\nA --> B\n")
	svg := mustRender(t, d, render.DefaultTheme(false))

	polys := byTag(collectEls(t, svg), "polyline")
	if len(polys) != 1 {
		t.Fatalf("边折线数 = %d, want 1", len(polys))
	}
	if got := len(strings.Fields(polys[0].attrs["points"])); got != 2 {
		t.Fatalf("同泳道边应是两点直线，得到 %d 点", got)
	}
}

func TestRender_Themes(t *testing.T) {
	for _, dark := range []bool{false, true} {
		name := "light"
		if dark {
			name = "dark"
		}
		t.Run(name, func(t *testing.T) {
			d := mustParse(t, twoLaneSrc)
			th := render.DefaultTheme(dark)
			svg := mustRender(t, d, th)
			els := collectEls(t, svg)

			bodies := byClass(els, "swimlane-body")
			titles := byClass(els, "swimlane-title")
			if len(bodies) != len(d.Lanes) || len(titles) != len(d.Lanes) {
				t.Fatalf("泳道色带/标题带数 = %d/%d, want %d", len(bodies), len(titles), len(d.Lanes))
			}

			// 泳道底色必须与主题明暗一致：浅色主题偏亮，深色主题偏暗。
			for _, el := range bodies {
				lum := luminance(t, el.attrs["fill"])
				if dark && lum > 0.5 {
					t.Fatalf("深色主题的泳道底色太亮：%s", el.attrs["fill"])
				}
				if !dark && lum < 0.5 {
					t.Fatalf("浅色主题的泳道底色太暗：%s", el.attrs["fill"])
				}
			}
			// 标题文字必须与标题带底色形成对比。
			for _, el := range titles {
				band := luminance(t, el.attrs["fill"])
				text := titleTextColor(t, els, el)
				if math.Abs(band-luminance(t, text)) < 0.25 {
					t.Fatalf("标题文字 %s 与标题带 %s 对比不足", text, el.attrs["fill"])
				}
			}
			// 节点文字用主题的 NodeText。
			var nodeTexts int
			for _, el := range byTag(els, "text") {
				if el.attrs["class"] != "" {
					continue
				}
				nodeTexts++
				if el.attrs["fill"] != th.NodeText {
					t.Fatalf("节点文字颜色 = %q, want %q", el.attrs["fill"], th.NodeText)
				}
			}
			if nodeTexts != len(d.Nodes) {
				t.Fatalf("节点文字数 = %d, want %d", nodeTexts, len(d.Nodes))
			}
		})
	}
}

// titleTextColor 找出与标题带同位置的标题文字颜色。
func titleTextColor(t *testing.T, els []svgEl, band svgEl) string {
	t.Helper()
	bx, by, bw, bh := rectBox(t, band)
	for _, el := range els {
		if el.tag != "text" || el.attrs["class"] != "swimlane-label" {
			continue
		}
		x := attrF(t, el, "x")
		y := attrF(t, el, "y")
		if x >= bx-1 && x <= bx+bw+1 && y >= by-1 && y <= by+bh+1 {
			return el.attrs["fill"]
		}
	}
	t.Fatalf("没有找到标题带（%.2f,%.2f %.2fx%.2f）里的标题文字", bx, by, bw, bh)
	return ""
}

func luminance(t *testing.T, hex string) float64 {
	t.Helper()
	rgb, ok := parseHex(hex)
	if !ok {
		t.Fatalf("颜色 %q 不是 #rrggbb", hex)
	}
	return (0.2126*float64(rgb.r) + 0.7152*float64(rgb.g) + 0.0722*float64(rgb.b)) / 255
}

func TestRender_Title(t *testing.T) {
	src := "---\ntitle: Order Flow\n---\n" + twoLaneSrc
	d := mustParse(t, src)
	svg := mustRender(t, d, render.DefaultTheme(false))

	var found bool
	for _, el := range byTag(collectEls(t, svg), "text") {
		if strings.TrimSpace(el.text) == "Order Flow" {
			found = true
		}
	}
	if !found {
		t.Fatalf("SVG 里没有标题文字：\n%s", svg)
	}
	assertInsideViewBox(t, svg, d)
}

func TestRender_EmptyDiagram(t *testing.T) {
	d := mustParse(t, "swimlane-beta TD\n")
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
		t.Fatal("Render(nil) 应返回错误")
	}
}

func TestRender_DefaultLaneForLooseNodes(t *testing.T) {
	src := `swimlane-beta TD
subgraph Lane1
  A
end
B
A --> B
`
	d := mustParse(t, src)
	svg := mustRender(t, d, render.DefaultTheme(false))

	if len(d.Lanes) != 2 {
		t.Fatalf("len(Lanes) = %d, want 2（一条声明泳道 + 一条合成泳道）", len(d.Lanes))
	}
	if d.Lanes[1].ID != defaultLaneID {
		t.Fatalf("第二条泳道 = %q, want %q", d.Lanes[1].ID, defaultLaneID)
	}
	if got := strings.Join(d.Lanes[1].NodeIDs, ","); got != "B" {
		t.Fatalf("合成泳道节点 = %q, want B", got)
	}
	assertLanesHoldNodes(t, d)
	assertInsideViewBox(t, svg, d)
}

func TestRender_ShapesAndStyles(t *testing.T) {
	src := `swimlane-beta TD
subgraph L
  A[Rect]
  B(Rounded)
  C((Circle))
  D{Diamond}
end
A --> B --> C --> D
`
	d := mustParse(t, src)
	svg := mustRender(t, d, render.DefaultTheme(false))
	els := collectEls(t, svg)

	if got := len(byClass(els, "swimlane-node")); got != 4 {
		t.Fatalf("节点形状数 = %d, want 4", got)
	}
	if got := len(byTag(els, "circle")); got == 0 {
		t.Fatal("圆形节点没有画成 <circle>")
	}
	if got := len(byTag(els, "polygon")); got == 0 {
		t.Fatal("菱形节点没有画成 <polygon>")
	}
	assertLanesHoldNodes(t, d)
}

func TestRender_EdgeLabel(t *testing.T) {
	src := "swimlane-beta TD\nsubgraph L\n  A\n  B\nend\nA -- yes --> B\n"
	d := mustParse(t, src)
	svg := mustRender(t, d, render.DefaultTheme(false))

	var found bool
	for _, el := range byTag(collectEls(t, svg), "text") {
		if strings.TrimSpace(el.text) == "yes" {
			found = true
		}
	}
	if !found {
		t.Fatalf("SVG 里没有边标签：\n%s", svg)
	}
}

func TestRender_Deterministic(t *testing.T) {
	a := mustRender(t, mustParse(t, twoLaneSrc), render.DefaultTheme(false))
	b := mustRender(t, mustParse(t, twoLaneSrc), render.DefaultTheme(false))
	if a != b {
		t.Fatal("同一输入两次渲染结果不一致")
	}
}

func TestRender_DefaultLaneHasNoTitleBand(t *testing.T) {
	d := mustParse(t, "swimlane-beta TD\n  A --> B\n")
	svg := mustRender(t, d, render.DefaultTheme(false))
	els := collectEls(t, svg)

	if got := len(byClass(els, "swimlane-body")); got != 1 {
		t.Fatalf("泳道色带数 = %d, want 1", got)
	}
	if got := len(byClass(els, "swimlane-title")); got != 0 {
		t.Fatalf("合成泳道不应画标题带，得到 %d 个", got)
	}
	if got := len(byClass(els, "swimlane-label")); got != 0 {
		t.Fatalf("合成泳道不应有标题文字，得到 %d 个", got)
	}
}

func TestRender_NestedGroupBox(t *testing.T) {
	src := `swimlane-beta LR
subgraph lane1[Performer A]
  subgraph ph1[Phase 1]
    a["step one"]
  end
end
`
	d := mustParse(t, src)
	svg := mustRender(t, d, render.DefaultTheme(false))
	els := collectEls(t, svg)

	groups := byClass(els, "swimlane-group")
	if len(groups) != 1 {
		t.Fatalf("嵌套 subgraph 盒子数 = %d, want 1", len(groups))
	}
	var found bool
	for _, el := range byTag(els, "text") {
		if strings.TrimSpace(el.text) == "Phase 1" {
			found = true
		}
	}
	if !found {
		t.Fatalf("SVG 里没有嵌套 subgraph 标题：\n%s", svg)
	}
	assertLanesHoldNodes(t, d)
}

func TestRender_Background(t *testing.T) {
	d := mustParse(t, twoLaneSrc)
	th := render.DefaultTheme(false)
	th.Background = "#ffffff"
	svg := mustRender(t, d, th)

	if !strings.Contains(svg, `class="swimlanes-background"`) {
		t.Fatalf("设置了 Background 却没有背景矩形：\n%s", svg)
	}
}

// upstreamFixture 取自上游 e2e/diagrams/swimlanes/pr-check/4-car-fun-sales-tb.mmd，
// 覆盖五条泳道、Yes/No 分支、`&` 扇入与 classDef/style。
const upstreamFixture = `swimlane-beta TD
  A --> B --> C --> D --> E --> F --> G
  D --> H --> I --Yes--> J --> E
  I --No--> K --> L --> M & N
  subgraph Car
  A
  end
  subgraph Sales
  B
  M
  end
  subgraph Constr
  C
  D
  E
  H
  L
  N
  end
  subgraph Legal
  I
  J
  K
  end
  subgraph Fun
  F
  G
  end
  classDef hot fill:#fdd,stroke:#c00
  class A hot
  style B fill:#dfd
`

func TestRender_UpstreamFixture(t *testing.T) {
	d := mustParse(t, upstreamFixture)
	svg := mustRender(t, d, render.DefaultTheme(false))
	els := collectEls(t, svg)

	want := map[string]string{
		"Car":    "A",
		"Sales":  "B,M",
		"Constr": "C,D,E,H,L,N",
		"Legal":  "I,J,K",
		"Fun":    "F,G",
	}
	if len(d.Lanes) != len(want) {
		t.Fatalf("len(Lanes) = %d, want %d", len(d.Lanes), len(want))
	}
	for _, l := range d.Lanes {
		if got := strings.Join(l.NodeIDs, ","); got != want[l.Label] {
			t.Fatalf("泳道 %q 节点 = %q, want %q", l.Label, got, want[l.Label])
		}
	}

	assertLanesHoldNodes(t, d)
	assertInsideViewBox(t, svg, d)

	// classDef 与 style 的填充色要落到节点形状上。
	var hot, green bool
	for _, el := range byClass(els, "swimlane-node") {
		switch el.attrs["fill"] {
		case "#fdd":
			hot = true
		case "#dfd":
			green = true
		}
	}
	if !hot || !green {
		t.Fatalf("classDef/style 的填充色没有生效（hot=%v green=%v）", hot, green)
	}
}
