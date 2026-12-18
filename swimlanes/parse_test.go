package swimlanes

import (
	"errors"
	"strings"
	"testing"

	"github.com/xmengnet/go-mermaid/diagram"
)

func mustParse(t *testing.T, src string) *Diagram {
	t.Helper()
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return d
}

func laneLabels(d *Diagram) []string {
	out := make([]string, len(d.Lanes))
	for i, l := range d.Lanes {
		out[i] = l.Label
	}
	return out
}

func TestParse_BasicFlowchart(t *testing.T) {
	d := mustParse(t, "swimlane-beta TD\n  A --> B\n")

	if d.Direction != diagram.TD {
		t.Fatalf("Direction = %q, want TD", d.Direction)
	}
	if len(d.Nodes) != 2 {
		t.Fatalf("len(Nodes) = %d, want 2", len(d.Nodes))
	}
	if len(d.Edges) != 1 {
		t.Fatalf("len(Edges) = %d, want 1", len(d.Edges))
	}
	// 没有 subgraph 时，全部节点进入一条合成泳道。
	if len(d.Lanes) != 1 {
		t.Fatalf("len(Lanes) = %d, want 1", len(d.Lanes))
	}
	if d.Lanes[0].ID != defaultLaneID {
		t.Fatalf("lane ID = %q, want %q", d.Lanes[0].ID, defaultLaneID)
	}
	if d.Lanes[0].Label != "" {
		t.Fatalf("合成泳道标题 = %q, want 空", d.Lanes[0].Label)
	}
	if got := strings.Join(d.Lanes[0].NodeIDs, ","); got != "A,B" {
		t.Fatalf("合成泳道节点 = %q, want A,B", got)
	}
	if d.DefaultLaneID != defaultLaneID {
		t.Fatalf("DefaultLaneID = %q, want %q", d.DefaultLaneID, defaultLaneID)
	}
}

func TestParse_LanesFromTopLevelSubgraphs(t *testing.T) {
	src := `swimlane-beta LR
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
	d := mustParse(t, src)

	if d.Direction != diagram.LR {
		t.Fatalf("Direction = %q, want LR", d.Direction)
	}
	if got := strings.Join(laneLabels(d), ","); got != "Dep1,Dep2" {
		t.Fatalf("泳道 = %q, want Dep1,Dep2", got)
	}
	if got := strings.Join(d.Lanes[0].NodeIDs, ","); got != "Start,Process1" {
		t.Fatalf("Dep1 节点 = %q", got)
	}
	if got := strings.Join(d.Lanes[1].NodeIDs, ","); got != "Process2,Process3" {
		t.Fatalf("Dep2 节点 = %q", got)
	}
	if d.DefaultLaneID != "" {
		t.Fatalf("不应有合成泳道，DefaultLaneID = %q", d.DefaultLaneID)
	}
	if len(d.Groups) != 0 {
		t.Fatalf("len(Groups) = %d, want 0", len(d.Groups))
	}
}

func TestParse_SubgraphLabelForm(t *testing.T) {
	src := "swimlane-beta LR\nsubgraph lane1[Performer A]\n  a[\"step one\"]\nend\n"
	d := mustParse(t, src)

	if len(d.Lanes) != 1 {
		t.Fatalf("len(Lanes) = %d, want 1", len(d.Lanes))
	}
	if d.Lanes[0].ID != "lane1" {
		t.Fatalf("lane ID = %q, want lane1", d.Lanes[0].ID)
	}
	if d.Lanes[0].Label != "Performer A" {
		t.Fatalf("lane Label = %q, want Performer A", d.Lanes[0].Label)
	}
	if n := d.NodeByID("a"); n == nil || n.Label != "step one" {
		t.Fatalf("节点 a 标签 = %v", n)
	}
}

func TestParse_NestedSubgraphIsGroup(t *testing.T) {
	src := `swimlane-beta LR
subgraph lane1[Performer A]
  subgraph ph1[Phase 1]
    a["step one"]
  end
end
`
	d := mustParse(t, src)

	if len(d.Lanes) != 1 {
		t.Fatalf("len(Lanes) = %d, want 1（只有顶层 subgraph 是泳道）", len(d.Lanes))
	}
	if len(d.Groups) != 1 || d.Groups[0].ID != "ph1" {
		t.Fatalf("Groups = %+v, want [ph1]", d.Groups)
	}
	// 节点在嵌套 subgraph 里，但仍归属外层泳道。
	if got := strings.Join(d.Lanes[0].NodeIDs, ","); got != "a" {
		t.Fatalf("lane1 节点 = %q, want a", got)
	}
	if l := d.LaneOf("a"); l == nil || l.ID != "lane1" {
		t.Fatalf("LaneOf(a) = %v, want lane1", l)
	}
}

func TestParse_SharedNodeStaysInFirstLane(t *testing.T) {
	src := `swimlane-beta LR
subgraph lane1[Performer A]
  a["step one"]
end
subgraph phase1[Phase 1]
  a
end
`
	d := mustParse(t, src)

	// 节点留在第一条泳道，被腾空的 phase1 按上游规则删除。
	if got := strings.Join(laneLabels(d), ","); got != "Performer A" {
		t.Fatalf("泳道 = %q, want 只有 Performer A", got)
	}
	if n := d.NodeByID("a"); n == nil || n.Parent != "lane1" {
		t.Fatalf("节点 a 的 Parent = %v, want lane1", n)
	}
}

func TestParse_AuthorEmptyLaneKept(t *testing.T) {
	src := "swimlane-beta LR\nsubgraph l1\n  a\nend\nsubgraph l2\nend\n"
	d := mustParse(t, src)

	if got := strings.Join(laneLabels(d), ","); got != "l1,l2" {
		t.Fatalf("泳道 = %q, want l1,l2（作者声明的空泳道要保留）", got)
	}
	if len(d.Lanes[1].NodeIDs) != 0 {
		t.Fatalf("l2 节点 = %v, want 空", d.Lanes[1].NodeIDs)
	}
}

func TestParse_Comments(t *testing.T) {
	src := `%% 文件头注释
swimlane-beta TD
  %% 行内注释
  A --> B
  %% 另一条注释
  B --> C
`
	d := mustParse(t, src)

	if len(d.Nodes) != 3 {
		t.Fatalf("len(Nodes) = %d, want 3", len(d.Nodes))
	}
	if len(d.Edges) != 2 {
		t.Fatalf("len(Edges) = %d, want 2", len(d.Edges))
	}
}

func TestParse_FrontmatterTitle(t *testing.T) {
	src := `---
title: 采购流程
config:
  theme: dark
---
swimlane-beta TD
  A --> B
`
	d := mustParse(t, src)

	if d.Title != "采购流程" {
		t.Fatalf("Title = %q, want 采购流程", d.Title)
	}
	if len(d.Nodes) != 2 {
		t.Fatalf("len(Nodes) = %d, want 2", len(d.Nodes))
	}
}

func TestParse_DirectionVariants(t *testing.T) {
	for _, dir := range []string{"TD", "TB", "LR", "RL", "BT"} {
		d := mustParse(t, "swimlane-beta "+dir+"\n  A --> B\n")
		if string(d.Direction) != dir {
			t.Fatalf("Direction = %q, want %q", d.Direction, dir)
		}
	}
	// 缺省方向是 TD。
	d := mustParse(t, "swimlane-beta\n  A --> B\n")
	if d.Direction != diagram.TD {
		t.Fatalf("缺省 Direction = %q, want TD", d.Direction)
	}
}

func TestParse_ErrorLineNumbers(t *testing.T) {
	cases := []struct {
		name string
		src  string
		line int
	}{
		{"缺少头", "", 1},
		{"头关键字错误", "flowchart TD\n A --> B\n", 1},
		{"方向非法", "swimlane-beta XX\n A\n", 1},
		{"end 多余", "swimlane-beta TD\n A --> B\n end\n", 3},
		{"边缺目标", "swimlane-beta TD\n A -->\n", 2},
		{
			"frontmatter 之后的行号",
			"---\ntitle: t\n---\nswimlane-beta TD\n A --> B\n end\n",
			6,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(tc.src)
			if err == nil {
				t.Fatalf("Parse(%q) 没有报错", tc.src)
			}
			var pe *ParseError
			if !errors.As(err, &pe) {
				t.Fatalf("错误类型 = %T, want *ParseError", err)
			}
			if pe.Line != tc.line {
				t.Fatalf("行号 = %d, want %d（%v）", pe.Line, tc.line, err)
			}
		})
	}
}

func TestParse_NoPanicOnGarbage(t *testing.T) {
	// 这些输入都必须返回错误而不是 panic。
	for _, src := range []string{
		"swimlane-beta TD\n  subgraph\n  end\n",
		"swimlane-beta TD\n  A[[[\n",
		"swimlane-beta TD\n  A --> B\n  end\n",
	} {
		if _, err := Parse(src); err == nil {
			t.Fatalf("Parse(%q) 没有报错", src)
		}
	}
	// 未闭合的 subgraph 与 flow 解析器一致：容忍，不报错也不 panic。
	if _, err := Parse("swimlane-beta TD\n  A --> B\n  subgraph x\n"); err != nil {
		t.Fatalf("未闭合 subgraph 不应报错：%v", err)
	}
}

func TestParse_NodeAndEdgeAccessors(t *testing.T) {
	d := mustParse(t, "swimlane-beta TD\n  subgraph L\n    A\n  end\n  B\n  A --> B\n")

	if d.NodeByID("A") == nil {
		t.Fatal("NodeByID(A) = nil")
	}
	if d.NodeByID("nope") != nil {
		t.Fatal("NodeByID(nope) 应为 nil")
	}
	if l := d.LaneByID("L"); l == nil || l.Label != "L" {
		t.Fatalf("LaneByID(L) = %v", l)
	}
	if l := d.LaneByID("nope"); l != nil {
		t.Fatal("LaneByID(nope) 应为 nil")
	}
	// B 不在任何 subgraph 里，归入合成泳道。
	if l := d.LaneOf("B"); l == nil || l.ID != defaultLaneID {
		t.Fatalf("LaneOf(B) = %v, want 合成泳道", l)
	}
	if l := d.LaneOf("nope"); l != nil {
		t.Fatal("LaneOf(nope) 应为 nil")
	}
}

func TestParse_HeaderWithTrailingStatement(t *testing.T) {
	// 头与第一条语句写在同一行时，后续语句不能被吞掉。
	d := mustParse(t, "swimlane-beta TD; A --> B\n")
	if len(d.Nodes) != 2 || len(d.Edges) != 1 {
		t.Fatalf("nodes=%d edges=%d, want 2/1", len(d.Nodes), len(d.Edges))
	}
	if d.Direction != diagram.TD {
		t.Fatalf("Direction = %q, want TD", d.Direction)
	}
}

func TestParse_HeaderIndented(t *testing.T) {
	d := mustParse(t, "  swimlane-beta LR\n  A --> B\n")
	if d.Direction != diagram.LR {
		t.Fatalf("Direction = %q, want LR", d.Direction)
	}
}
