package agentflow

import (
	"strings"
	"testing"

	"github.com/xmengnet/go-mermaid/diagram"
)

func mustParse(t *testing.T, src string) *Diagram {
	t.Helper()
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v\n源码:\n%s", err, src)
	}
	return d
}

func TestParse_Header_Direction(t *testing.T) {
	cases := []struct {
		header string
		want   diagram.Direction
	}{
		{"agentflow", diagram.TB},
		{"agentflow-beta", diagram.TB},
		{"agentflow TB", diagram.TB},
		{"agentflow TD", diagram.TD},
		{"agentflow BT", diagram.BT},
		{"agentflow LR", diagram.LR},
		{"agentflow RL", diagram.RL},
		{"agentflow-beta LR", diagram.LR},
	}
	for _, c := range cases {
		d := mustParse(t, c.header+"\n  a[\"A\"]\n")
		if d.Direction != c.want {
			t.Errorf("%q: Direction = %q, want %q", c.header, d.Direction, c.want)
		}
	}
}

func TestParse_Header_DirectionStatement(t *testing.T) {
	d := mustParse(t, "agentflow TB\n  direction LR\n  a[\"A\"]\n")
	if d.Direction != diagram.LR {
		t.Fatalf("Direction = %q, want LR", d.Direction)
	}
}

func TestParse_Header_Missing(t *testing.T) {
	_, err := Parse("flowchart TB\n  a --> b\n")
	if err == nil {
		t.Fatal("缺少 agentflow 头时应报错")
	}
	pe, ok := err.(*ParseError)
	if !ok {
		t.Fatalf("错误类型 = %T, want *ParseError", err)
	}
	if pe.Line != 1 {
		t.Fatalf("Line = %d, want 1", pe.Line)
	}
}

func TestParse_Header_UnknownDirection(t *testing.T) {
	_, err := Parse("agentflow XY\n  a\n")
	if err == nil {
		t.Fatal("未知方向应报错")
	}
	if pe := err.(*ParseError); pe.Line != 1 {
		t.Fatalf("Line = %d, want 1", pe.Line)
	}
}

func TestParse_Frontmatter_TitleAndLineOffset(t *testing.T) {
	d := mustParse(t, "---\ntitle: Coffee Team\n---\nagentflow TB\n  flow a[\"A\"]\n    b[\"B\"]\n  end\n")
	if d.Title != "Coffee Team" {
		t.Fatalf("Title = %q", d.Title)
	}

	// 未闭合的 flow 报错行号必须是源文件里的绝对行号（第 5 行）。
	_, err := Parse("---\ntitle: X\n---\nagentflow TB\n  flow a[\"A\"]\n")
	if err == nil {
		t.Fatal("未闭合的 flow 应报错")
	}
	if pe := err.(*ParseError); pe.Line != 5 {
		t.Fatalf("Line = %d, want 5", pe.Line)
	}
}

func TestParse_Comments(t *testing.T) {
	src := `%% 顶部注释
agentflow TB
  %% 行内注释
  a["A"] %% 尾随注释
  b["50%% off"]
  a --> b
`
	d := mustParse(t, src)
	if len(d.Nodes) != 2 {
		t.Fatalf("节点数 = %d, want 2", len(d.Nodes))
	}
	if got := d.NodeMap()["b"].Label; got != "50%% off" {
		t.Fatalf("b 的标签 = %q, want %q", got, "50%% off")
	}
}

func TestParse_NodeShapes_InlineSyntax(t *testing.T) {
	cases := []struct {
		src   string
		shape Shape
		label string
	}{
		{`a["Square"]`, ShapeRect, "Square"},
		{`a(Round)`, ShapeRoundedRect, "Round"},
		{`a((Circle))`, ShapeCircle, "Circle"},
		{`a(((Double)))`, ShapeDoubleCircle, "Double"},
		{`a([Stadium])`, ShapeStadium, "Stadium"},
		{`a[[Sub2]]`, ShapeSubroutine, "Sub2"},
		{`a[(Cyl)]`, ShapeCylinder, "Cyl"},
		{`a{Diamond}`, ShapeDiamond, "Diamond"},
		{`a{{Hex}}`, ShapeHexagon, "Hex"},
		{`a>Odd]`, ShapeOdd, "Odd"},
		{`a[/Trap/]`, ShapeTrapezoid, "Trap"},
		{`a[\Inv\]`, ShapeInvTrapezoid, "Inv"},
		{`a[/Lean\]`, ShapeLeanRight, "Lean"},
		{`a[\Lean/]`, ShapeLeanLeft, "Lean"},
		{`a(-Ellipse-)`, ShapeEllipse, "Ellipse"},
	}
	for _, c := range cases {
		d := mustParse(t, "agentflow TB\n  "+c.src+"\n")
		n := d.NodeMap()["a"]
		if n == nil {
			t.Fatalf("%q: 节点 a 缺失", c.src)
		}
		if n.Shape != c.shape {
			t.Errorf("%q: Shape = %q, want %q", c.src, n.Shape, c.shape)
		}
		if n.Label != c.label {
			t.Errorf("%q: Label = %q, want %q", c.src, n.Label, c.label)
		}
	}
}

func TestParse_NodeShapes_MetadataAliases(t *testing.T) {
	cases := []struct {
		alias string
		shape Shape
		kind  Kind
	}{
		{"task", ShapeRoundedRect, KindTask},
		{"tool", ShapeSubroutine, KindTool},
		{"input", ShapeLeanRight, KindInput},
		{"decision", ShapeDiamond, KindDecision},
		{"refdoc", ShapeLinDoc, KindRefdoc},
		{"action", ShapeHexagon, KindAction},
		{"round", ShapeRect, KindTask},
		{"hexagon", ShapeHexagon, KindAction},
		{"subroutine", ShapeSubroutine, KindTool},
	}
	for _, c := range cases {
		d := mustParse(t, "agentflow TB\n  a[\"A\"]@{ shape: "+c.alias+" }\n")
		n := d.NodeMap()["a"]
		if n.Shape != c.shape {
			t.Errorf("shape %q: Shape = %q, want %q", c.alias, n.Shape, c.shape)
		}
		if n.Kind != c.kind {
			t.Errorf("shape %q: Kind = %q, want %q", c.alias, n.Kind, c.kind)
		}
	}
}

func TestParse_NodeShapes_UnknownFallsBack(t *testing.T) {
	d := mustParse(t, "agentflow TB\n  a[\"A\"]@{ shape: nonsense }\n")
	if got := d.NodeMap()["a"].Shape; got != ShapeRoundedRect {
		t.Fatalf("Shape = %q, want roundedRect", got)
	}
	if len(d.Warnings) == 0 {
		t.Fatal("未知形状应记一条警告")
	}
}

func TestParse_NodeShapes_RemovedShapeWarns(t *testing.T) {
	d := mustParse(t, "agentflow TB\n  a[\"A\"]@{ shape: cylinder }\n")
	if got := d.NodeMap()["a"].Shape; got != ShapeCylinder {
		t.Fatalf("Shape = %q, want cylinder", got)
	}
	if len(d.Warnings) == 0 {
		t.Fatal("removed 形状应记一条警告")
	}
}

func TestParse_Edges_Semantics(t *testing.T) {
	cases := []struct {
		op       string
		semantic EdgeSemantic
		stroke   string
		marker   string
	}{
		{"-->", EdgeSequence, "normal", "arrow"},
		{"-.-", EdgeReference, "dotted", ""},
		{"--x", EdgeFailure, "normal", "cross"},
	}
	for _, c := range cases {
		d := mustParse(t, "agentflow TB\n  a[\"A\"] "+c.op+" b[\"B\"]\n")
		if len(d.Edges) != 1 {
			t.Fatalf("%q: 边数 = %d, want 1", c.op, len(d.Edges))
		}
		e := d.Edges[0]
		if e.Semantic != c.semantic {
			t.Errorf("%q: Semantic = %q, want %q", c.op, e.Semantic, c.semantic)
		}
		if e.Stroke != c.stroke {
			t.Errorf("%q: Stroke = %q, want %q", c.op, e.Stroke, c.stroke)
		}
		if e.Marker != c.marker {
			t.Errorf("%q: Marker = %q, want %q", c.op, e.Marker, c.marker)
		}
	}
}

func TestParse_Edges_Labels(t *testing.T) {
	d := mustParse(t, `agentflow TB
  a["A"]
  b["B"]
  c["C"]
  a -- yes --> b
  b -- no --x c
  a -->|inline| c
`)
	if len(d.Edges) != 3 {
		t.Fatalf("边数 = %d, want 3", len(d.Edges))
	}
	if got := d.Edges[0].Label; got != "yes" {
		t.Errorf("边 0 标签 = %q, want yes", got)
	}
	if got := d.Edges[1].Label; got != "no" {
		t.Errorf("边 1 标签 = %q, want no", got)
	}
	if d.Edges[1].Semantic != EdgeFailure {
		t.Errorf("边 1 语义 = %q, want failure", d.Edges[1].Semantic)
	}
	if got := d.Edges[2].Label; got != "inline" {
		t.Errorf("边 2 标签 = %q, want inline", got)
	}
}

func TestParse_Edges_Chain(t *testing.T) {
	d := mustParse(t, "agentflow TB\n  a --> b --> c --> d\n")
	if len(d.Nodes) != 4 {
		t.Fatalf("节点数 = %d, want 4", len(d.Nodes))
	}
	if len(d.Edges) != 3 {
		t.Fatalf("边数 = %d, want 3", len(d.Edges))
	}
	want := [][2]string{{"a", "b"}, {"b", "c"}, {"c", "d"}}
	for i, w := range want {
		if d.Edges[i].From != w[0] || d.Edges[i].To != w[1] {
			t.Errorf("边 %d = %s->%s, want %s->%s", i, d.Edges[i].From, d.Edges[i].To, w[0], w[1])
		}
	}
}

func TestParse_Edges_IDAndMetadata(t *testing.T) {
	d := mustParse(t, `agentflow TB
  a["A"]
  b["B"]
  a e1@--> b
  e1@{ instruction: "pass the context" }
`)
	if len(d.Edges) != 1 {
		t.Fatalf("边数 = %d, want 1", len(d.Edges))
	}
	e := d.Edges[0]
	if e.ID != "e1" {
		t.Fatalf("边 id = %q, want e1", e.ID)
	}
	if got := e.Metadata["instruction"]; got != "pass the context" {
		t.Fatalf("边元数据 instruction = %q", got)
	}
	if len(d.Nodes) != 2 {
		t.Fatalf("边 id 不应产生额外节点，节点数 = %d", len(d.Nodes))
	}
}

func TestParse_Edges_GroupedSources(t *testing.T) {
	d := mustParse(t, "agentflow TB\n  a & b --> c\n")
	if len(d.Edges) != 2 {
		t.Fatalf("边数 = %d, want 2", len(d.Edges))
	}
}

func TestParse_Containers_Nesting(t *testing.T) {
	d := mustParse(t, `agentflow TB
  flow team["Content Team"]
    flow researcher["Researcher"]
      gather["Gather"]@{ shape: task }
    end
    flow writer["Writer"]
      compose["Compose"]@{ shape: task }
    end
    researcher --> writer
  end
`)
	if len(d.Containers) != 3 {
		t.Fatalf("容器数 = %d, want 3", len(d.Containers))
	}
	byID := d.ContainerMap()
	if byID["team"].Parent != "" {
		t.Errorf("team.Parent = %q, want 空", byID["team"].Parent)
	}
	if byID["researcher"].Parent != "team" {
		t.Errorf("researcher.Parent = %q, want team", byID["researcher"].Parent)
	}
	if byID["researcher"].Depth != 1 {
		t.Errorf("researcher.Depth = %d, want 1", byID["researcher"].Depth)
	}
	if got := d.NodeMap()["gather"].Container; got != "researcher" {
		t.Errorf("gather.Container = %q, want researcher", got)
	}
}

func TestParse_Containers_Anonymous(t *testing.T) {
	d := mustParse(t, "agentflow TB\n  flow\n    a[\"A\"]\n  end\n")
	if len(d.Containers) != 1 {
		t.Fatalf("容器数 = %d, want 1", len(d.Containers))
	}
	if d.Containers[0].ID == "" {
		t.Fatal("匿名容器应有生成的 id")
	}
}

func TestParse_Global_KeepsNodesAtTopLevel(t *testing.T) {
	d := mustParse(t, `agentflow TB
  global
    corpus["Shared corpus"]@{ shape: refdoc }
  end
  flow summariser["Summariser"]
    summarise["Summarise"]@{ shape: task }
    summarise -.- corpus
  end
`)
	if got := d.NodeMap()["corpus"].Container; got != "" {
		t.Fatalf("global 里的节点应留在顶层，Container = %q", got)
	}
	if got := d.NodeMap()["summarise"].Container; got != "summariser" {
		t.Fatalf("summarise.Container = %q, want summariser", got)
	}
}

func TestParse_Containers_Collapsed(t *testing.T) {
	d := mustParse(t, `agentflow TB
  flow processing["Processing"]
    validate["Validate"]@{ shape: task }
  end
  processing@{ view: "collapsed" }
`)
	c := d.ContainerMap()["processing"]
	if c == nil {
		t.Fatal("processing 容器缺失")
	}
	if !c.Collapsed {
		t.Fatal("processing 应被标记为折叠")
	}
}

func TestParse_Connector(t *testing.T) {
	d := mustParse(t, `agentflow LR
  connector github["GitHub API"]
  github@{ protocol: "http", endpoint: "https://api.github.com" }
  title["Issue title"]@{ shape: input }
  create["create_issue"]@{ shape: tool, connectorRef: "github.create_issue" }
  title --> create
`)
	if len(d.Connectors) != 1 {
		t.Fatalf("连接器数 = %d, want 1", len(d.Connectors))
	}
	c := d.Connectors[0]
	if c.ID != "github" || c.Title != "GitHub API" {
		t.Fatalf("连接器 = %+v", c)
	}
	if got := c.Metadata["endpoint"]; got != "https://api.github.com" {
		t.Fatalf("endpoint = %q", got)
	}
	n := d.NodeMap()["github"]
	if n == nil {
		t.Fatal("连接器应同时作为节点参与布局")
	}
	if n.Kind != KindConnector {
		t.Fatalf("连接器节点 Kind = %q, want connector", n.Kind)
	}
}

func TestParse_Styles_ClassAndLinkStyle(t *testing.T) {
	d := mustParse(t, `agentflow TB
  a["A"]
  b["B"]
  a --> b
  style a fill:#ffcc00,stroke:#333,stroke-width:2px
  classDef hot fill:#ff0000
  class b hot
  linkStyle 0 stroke:#00ff00
`)
	if got := d.NodeMap()["a"].Styles["fill"]; got != "#ffcc00" {
		t.Errorf("a.fill = %q", got)
	}
	if got := d.NodeMap()["a"].Styles["stroke-width"]; got != "2px" {
		t.Errorf("a.stroke-width = %q", got)
	}
	if got := d.NodeMap()["b"].Styles["fill"]; got != "#ff0000" {
		t.Errorf("b.fill = %q", got)
	}
	if got := d.Edges[0].Styles["stroke"]; got != "#00ff00" {
		t.Errorf("边 0 stroke = %q", got)
	}
}

func TestParse_Accessibility(t *testing.T) {
	d := mustParse(t, `agentflow TB
  accTitle: Coffee flow
  accDescr: A short description
  a["A"]
`)
	if d.AccTitle != "Coffee flow" {
		t.Fatalf("AccTitle = %q", d.AccTitle)
	}
	if d.AccDescr != "A short description" {
		t.Fatalf("AccDescr = %q", d.AccDescr)
	}
}

func TestParse_Accessibility_MultilineDescr(t *testing.T) {
	d := mustParse(t, `agentflow TB
  accDescr {
    first line
    second line
  }
  a["A"]
`)
	if !strings.Contains(d.AccDescr, "first line") || !strings.Contains(d.AccDescr, "second line") {
		t.Fatalf("AccDescr = %q", d.AccDescr)
	}
}

func TestParse_Metadata_Multiline(t *testing.T) {
	d := mustParse(t, `agentflow TB
  fetch@{
    shape: tool
    params: "city :: String"
    returns: "Report"
    retry: 2
  }
`)
	n := d.NodeMap()["fetch"]
	if n == nil {
		t.Fatal("fetch 节点缺失")
	}
	if n.Shape != ShapeSubroutine {
		t.Fatalf("Shape = %q, want subroutine", n.Shape)
	}
	if got := n.Metadata["params"]; got != "city :: String" {
		t.Fatalf("params = %q", got)
	}
	if got := n.Metadata["retry"]; got != "2" {
		t.Fatalf("retry = %q", got)
	}
}

func TestParse_Metadata_TrailingComma(t *testing.T) {
	d := mustParse(t, "agentflow TB\n  a[\"A\"]@{ shape: input, }\n")
	if got := d.NodeMap()["a"].Shape; got != ShapeLeanRight {
		t.Fatalf("Shape = %q, want lean-right", got)
	}
}

func TestParse_Label_BreakTag(t *testing.T) {
	d := mustParse(t, "agentflow TB\n  a[\"line one<br/>line two\"]\n")
	if got := d.NodeMap()["a"].Label; got != "line one\nline two" {
		t.Fatalf("Label = %q", got)
	}
}

func TestParse_Errors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		line int
	}{
		{"unterminated flow", "agentflow TB\n  flow a[\"A\"]\n    b[\"B\"]\n", 2},
		{"unexpected end", "agentflow TB\n  a[\"A\"]\n  end\n", 3},
		{"bad direction", "agentflow TB\n  direction XY\n", 2},
		{"unterminated label", "agentflow TB\n  a[\"A\n", 2},
		{"missing node id", "agentflow TB\n  --> b\n", 2},
		{"duplicate container", "agentflow TB\n  flow a\n  end\n  flow a\n  end\n", 4},
	}
	for _, c := range cases {
		_, err := Parse(c.src)
		if err == nil {
			t.Errorf("%s: 应报错", c.name)
			continue
		}
		pe, ok := err.(*ParseError)
		if !ok {
			t.Errorf("%s: 错误类型 = %T", c.name, err)
			continue
		}
		if pe.Line != c.line {
			t.Errorf("%s: Line = %d, want %d (%v)", c.name, pe.Line, c.line, err)
		}
	}
}

func TestParse_NoPanic(t *testing.T) {
	inputs := []string{
		"",
		"agentflow",
		"agentflow TB",
		"agentflow TB\n  a[",
		"agentflow TB\n  a@{",
		"agentflow TB\n  a@{ shape: ",
		"agentflow TB\n  flow",
		"agentflow TB\n  connector",
		"agentflow TB\n  a -- ",
		"agentflow TB\n  a -->",
		"agentflow TB\n  a --> b -->",
		"agentflow TB\n  style",
		"agentflow TB\n  class",
		"agentflow TB\n  linkStyle x stroke:#fff",
		"agentflow TB\n  a & & b",
		"agentflow TB\n  a:::",
		"agentflow TB\n  a>",
		"agentflow TB\n  a{{",
		"agentflow TB\n  a(-",
		"agentflow TB\n  a[[",
		"agentflow TB\n  a[|x:y|",
		"agentflow TB\n  accDescr {",
		"agentflow TB\n  click a callback\n",
		"agentflow TB\n  a[\"x\"]@{ shape: input }\n  a --> a\n",
	}
	for _, src := range inputs {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("Parse(%q) panic: %v", src, r)
				}
			}()
			_, _ = Parse(src)
		}()
	}
}

func TestParse_EmptyDiagram(t *testing.T) {
	d := mustParse(t, "agentflow TB\n")
	if len(d.Nodes) != 0 || len(d.Edges) != 0 {
		t.Fatalf("空图应没有节点与边，得到 %d/%d", len(d.Nodes), len(d.Edges))
	}
}
