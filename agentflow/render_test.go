package agentflow

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xmengnet/go-mermaid/internal/svgtest"
	"github.com/xmengnet/go-mermaid/render"
)

// renderSample 渲染 src，并检查 SVG 能通过 svgtest 的保守子集校验。
// 把 MERMAID_DUMP 设为目录可保留 SVG 供肉眼检查。
func renderSample(t *testing.T, name, src string, th render.Theme) (*Diagram, string) {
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
	return d, svg
}

// samples 覆盖主要语法：形状、边语义、容器、折叠、global、连接器、样式。
var samples = map[string]string{
	"basic": `agentflow TB
  flow reviewer["Review Agent"]
    changes["Gather changes"]@{ shape: input }
    analyse["Analyse diff"]@{ shape: task }
    lint["run_linter"]@{ shape: tool }
    ok["Clean?"]@{ shape: decision }
    changes --> analyse --> lint --> ok
  end
`,
	"shapes": `agentflow LR
  brief["Brief"]@{ shape: input }
  draft["Draft copy"]@{ shape: task }
  spellcheck["spell_check"]@{ shape: tool }
  guide["Style guide"]@{ shape: refdoc }
  publish["Publish"]@{ shape: action }
  brief --> draft --> spellcheck --> publish
  draft -.- guide
`,
	"edges": `agentflow TB
  check["Tests pass?"]@{ shape: decision }
  ship["Ship it"]@{ shape: action }
  fix["Fix the build"]@{ shape: task }
  logs["Build logs"]@{ shape: refdoc }
  check -- yes --> ship
  check -- no --> fix
  fix --x check
  fix -.- logs
`,
	"containers": `agentflow TB
  flow team["Content Team"]
    flow researcher["Researcher"]
      gather["Gather sources"]@{ shape: task }
    end
    flow writer["Writer"]
      compose["Compose draft"]@{ shape: task }
    end
    researcher --> writer
  end
`,
	"global": `agentflow TB
  global
    corpus["Shared corpus"]@{ shape: refdoc }
  end
  flow summariser["Summariser"]
    summarise["Summarise"]@{ shape: task }
    summarise -.- corpus
  end
  flow indexer["Indexer"]
    index["Build index"]@{ shape: task }
    index -.- corpus
  end
`,
	"collapsed": `agentflow TB
  flow intake["Intake"]
    receive["Receive request"]@{ shape: input }
  end
  flow processing["Processing"]
    validate["Validate"]@{ shape: task }
    enrich["Enrich"]@{ shape: task }
    validate --> enrich
  end
  processing@{ view: "collapsed" }
  flow output["Output"]
    publish["Publish"]@{ shape: action }
  end
  receive --> validate
  enrich --> publish
`,
	"connector": `agentflow LR
  connector github["GitHub API"]
  github@{ protocol: "http", endpoint: "https://api.github.com" }
  title["Issue title"]@{ shape: input }
  create["create_issue"]@{ shape: tool, connectorRef: "github.create_issue" }
  title --> create
`,
	"styles": `agentflow TB
  a["Alpha"]@{ shape: task }
  b["Beta"]@{ shape: task }
  a --> b
  style a fill:#ffcc00,stroke:#333,stroke-width:2px
  classDef hot fill:#ff0000
  class b hot
  linkStyle 0 stroke:#00ff00
`,
	"inline_shapes": `agentflow TB
  a["Square"]
  b(Round)
  c((Circle))
  d([Stadium])
  e[[Sub]]
  f[(Cyl)]
  g{Diamond}
  h{{Hex}}
  i>Odd]
  j[/Trap/]
  k[\Inv\]
  l(-Ellipse-)
  a --> b --> c --> d --> e --> f --> g --> h --> i --> j --> k --> l
`,
	"title": `---
title: Coffee Team
---
agentflow TB
  accTitle: Coffee flow
  accDescr: A short description
  a["A"]@{ shape: task }
  b["B"]@{ shape: task }
  a --> b
`,
	"lr_direction": `agentflow LR
  a["A"]@{ shape: task }
  b["B"]@{ shape: task }
  c["C"]@{ shape: task }
  a --> b --> c
`,
}

func TestRender_Samples(t *testing.T) {
	for name, src := range samples {
		for _, dark := range []bool{false, true} {
			label := name
			if dark {
				label += "_dark"
			}
			d, svg := renderSample(t, label, src, render.DefaultTheme(dark))
			checkViewBoxContainsAll(t, label, d, svg)
			checkNoNodeOverlap(t, label, d)
			checkEdgesDrawn(t, label, d, svg)
			checkLabelsPresent(t, label, d, svg)
		}
	}
}

// checkViewBoxContainsAll 断言所有节点盒子与边路由都落在 viewBox 内。
func checkViewBoxContainsAll(t *testing.T, name string, d *Diagram, svg string) {
	t.Helper()
	doc, err := svgtest.Parse([]byte(svg))
	if err != nil {
		t.Fatalf("%s: svgtest.Parse: %v", name, err)
	}
	w, h := svgtest.ImageSize(doc)
	const eps = 0.5
	for _, n := range laidOutNodes(d) {
		if n.X-n.Width/2 < -eps || n.Y-n.Height/2 < -eps ||
			n.X+n.Width/2 > float64(w)+eps || n.Y+n.Height/2 > float64(h)+eps {
			t.Errorf("%s: 节点 %s 超出 viewBox (%.1f,%.1f %.1fx%.1f) 于 %vx%v",
				name, n.ID, n.X, n.Y, n.Width, n.Height, w, h)
		}
	}
	for _, e := range d.Edges {
		for _, p := range e.Points {
			if p.X < -eps || p.Y < -eps || p.X > float64(w)+eps || p.Y > float64(h)+eps {
				t.Errorf("%s: 边 %s->%s 的路由点 (%.1f,%.1f) 超出 viewBox %vx%v",
					name, e.From, e.To, p.X, p.Y, w, h)
			}
		}
	}
}

// checkNoNodeOverlap 断言任意两个已布局节点的盒子不相交。
func checkNoNodeOverlap(t *testing.T, name string, d *Diagram) {
	t.Helper()
	nodes := laidOutNodes(d)
	for i := 0; i < len(nodes); i++ {
		for j := i + 1; j < len(nodes); j++ {
			a, b := nodes[i], nodes[j]
			ox := math.Min(a.X+a.Width/2, b.X+b.Width/2) - math.Max(a.X-a.Width/2, b.X-b.Width/2)
			oy := math.Min(a.Y+a.Height/2, b.Y+b.Height/2) - math.Max(a.Y-a.Height/2, b.Y-b.Height/2)
			if ox > 0.5 && oy > 0.5 {
				t.Errorf("%s: 节点 %s 与 %s 重叠 (%.1f x %.1f)", name, a.ID, b.ID, ox, oy)
			}
		}
	}
}

// checkEdgesDrawn 断言每条边都画出了描边路径。
func checkEdgesDrawn(t *testing.T, name string, d *Diagram, svg string) {
	t.Helper()
	if len(d.Edges) == 0 {
		return
	}
	got := strings.Count(svg, `fill="none"`)
	if got < len(d.Edges) {
		t.Errorf("%s: 描边路径数 = %d, 少于边数 %d", name, got, len(d.Edges))
	}
	for _, e := range d.Edges {
		if len(e.Points) < 2 {
			t.Errorf("%s: 边 %s->%s 没有路由点", name, e.From, e.To)
		}
	}
}

// checkLabelsPresent 断言节点与边标签都出现在 SVG 文本里。
func checkLabelsPresent(t *testing.T, name string, d *Diagram, svg string) {
	t.Helper()
	for _, n := range laidOutNodes(d) {
		for _, line := range n.Lines {
			if line == "" {
				continue
			}
			if !strings.Contains(svg, escapeText(line)) {
				t.Errorf("%s: 节点 %s 的标签 %q 未出现在 SVG 中", name, n.ID, line)
			}
		}
	}
	for _, e := range d.Edges {
		if e.Label == "" {
			continue
		}
		if !strings.Contains(svg, escapeText(e.Label)) {
			t.Errorf("%s: 边 %s->%s 的标签 %q 未出现在 SVG 中", name, e.From, e.To, e.Label)
		}
	}
}

// escapeText 复刻 render 包对文本的转义，用于在 SVG 里查找标签。
func escapeText(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&#34;", "'", "&#39;")
	return r.Replace(s)
}

// laidOutNodes 返回真正参与布局的节点：折叠容器里的成员没有几何。
func laidOutNodes(d *Diagram) []*Node {
	byID := d.ContainerMap()
	var out []*Node
	for _, n := range d.Nodes {
		hidden := false
		for c := n.Container; c != ""; {
			cc := byID[c]
			if cc == nil {
				break
			}
			if cc.Collapsed {
				hidden = true
				break
			}
			c = cc.Parent
		}
		if hidden {
			continue
		}
		out = append(out, n)
	}
	return out
}

func TestRender_Empty(t *testing.T) {
	d := mustParse(t, "agentflow TB\n")
	svg, err := Render(d, render.DefaultTheme(false))
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("svgtest.Parse: %v", err)
	}
}

func TestRender_Nil(t *testing.T) {
	if _, err := Render(nil, render.DefaultTheme(false)); err == nil {
		t.Fatal("nil 图应报错")
	}
}

func TestRender_Deterministic(t *testing.T) {
	src := samples["containers"]
	d1, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	d2, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	a, err := Render(d1, render.DefaultTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	b, err := Render(d2, render.DefaultTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatal("同一份源码两次渲染结果不一致")
	}
}

func TestRender_ThemeDiffers(t *testing.T) {
	src := samples["basic"]
	_, light := renderSample(t, "theme_light", src, render.DefaultTheme(false))
	_, dark := renderSample(t, "theme_dark", src, render.DefaultTheme(true))
	if light == dark {
		t.Fatal("深浅主题应产生不同的 SVG")
	}
	if !strings.Contains(light, render.DefaultTheme(false).NodeText) {
		t.Error("浅色主题缺少 NodeText 颜色")
	}
	if !strings.Contains(dark, render.DefaultTheme(true).NodeText) {
		t.Error("深色主题缺少 NodeText 颜色")
	}
}

func TestRender_EdgeMarkers(t *testing.T) {
	d, svg := renderSample(t, "markers", samples["edges"], render.DefaultTheme(false))
	var arrows, crosses int
	for _, e := range d.Edges {
		switch e.Marker {
		case "arrow":
			arrows++
		case "cross":
			crosses++
		}
	}
	if arrows == 0 || crosses == 0 {
		t.Fatalf("样例应同时包含箭头与叉号，得到 %d/%d", arrows, crosses)
	}
	// 箭头是实心三角形（polygon），叉号是两条 path。
	if strings.Count(svg, "<polygon") < arrows {
		t.Errorf("箭头多边形数不足：%d < %d", strings.Count(svg, "<polygon"), arrows)
	}
	if !strings.Contains(svg, `stroke-dasharray="3,3"`) {
		t.Error("reference 边应使用虚线")
	}
}

func TestRender_CollapsedContainer(t *testing.T) {
	d, svg := renderSample(t, "collapsed_only", samples["collapsed"], render.DefaultTheme(false))
	if !strings.Contains(svg, "Processing") {
		t.Error("折叠容器应画出标题")
	}
	for _, hidden := range []string{"Validate", "Enrich"} {
		if strings.Contains(svg, hidden) {
			t.Errorf("折叠容器的成员 %q 不应被绘制", hidden)
		}
	}
	// 跨边界的边应改接到折叠节点上。
	for _, e := range d.Edges {
		if e.From == "receive" && e.To == "validate" {
			if len(e.Points) < 2 {
				t.Error("跨折叠边界的边应仍有路由")
			}
		}
	}
}

func TestRender_InlineShapes(t *testing.T) {
	_, svg := renderSample(t, "inline_shapes", samples["inline_shapes"], render.DefaultTheme(false))
	for _, tag := range []string{"<rect", "<circle", "<ellipse", "<polygon", "<path"} {
		if !strings.Contains(svg, tag) {
			t.Errorf("内联形状样例应包含 %s", tag)
		}
	}
}

func TestRender_Title(t *testing.T) {
	_, svg := renderSample(t, "title", samples["title"], render.DefaultTheme(false))
	if !strings.Contains(svg, "Coffee Team") {
		t.Error("frontmatter 的 title 应被绘制")
	}
	if !strings.Contains(svg, "<title>Coffee flow</title>") {
		t.Error("accTitle 应输出为 <title>")
	}
	if !strings.Contains(svg, "<desc>A short description</desc>") {
		t.Error("accDescr 应输出为 <desc>")
	}
}

func TestRender_Options(t *testing.T) {
	d, err := Parse(samples["basic"])
	if err != nil {
		t.Fatal(err)
	}
	svg, err := RenderWithOptions(d, render.DefaultTheme(false), Options{
		Padding:     20,
		NodeSpacing: 80,
		RankSpacing: 90,
	})
	if err != nil {
		t.Fatalf("RenderWithOptions: %v", err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("svgtest.Parse: %v", err)
	}
}

func TestRender_ContainerEdges(t *testing.T) {
	src := `agentflow TB
  flow a["A"]
    a1["a1"]@{ shape: task }
  end
  flow b["B"]
    b1["b1"]@{ shape: task }
  end
  a --> b
`
	d, svg := renderSample(t, "container_edges", src, render.DefaultTheme(false))
	if len(d.Edges) != 1 {
		t.Fatalf("边数 = %d, want 1", len(d.Edges))
	}
	if len(d.Edges[0].Points) < 2 {
		t.Fatal("容器之间的边应有路由点")
	}
	checkViewBoxContainsAll(t, "container_edges", d, svg)
}

// TestRender_ExampleFile 保证 examples/agentflow.mmd 始终可解析、可渲染。
func TestRender_ExampleFile(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "examples", "agentflow.mmd"))
	if err != nil {
		t.Skipf("示例文件不可读: %v", err)
	}
	d, svg := renderSample(t, "example", string(data), render.DefaultTheme(false))
	if len(d.Edges) == 0 || len(d.Containers) == 0 {
		t.Fatalf("示例应同时包含边与容器，得到 %d/%d", len(d.Edges), len(d.Containers))
	}
	if len(d.Warnings) != 0 {
		t.Errorf("示例不应产生警告: %v", d.Warnings)
	}
	checkViewBoxContainsAll(t, "example", d, svg)
	checkNoNodeOverlap(t, "example", d)
	checkEdgesDrawn(t, "example", d, svg)
	checkLabelsPresent(t, "example", d, svg)
}
