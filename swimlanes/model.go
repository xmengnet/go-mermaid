package swimlanes

import "github.com/xmengnet/go-mermaid/diagram"

// defaultLaneID 是承载「不属于任何 subgraph 的节点」的合成泳道 ID。
// 上游 helpers.ts 用 `__swimlane_default__`，这里保持一致。
const defaultLaneID = "__swimlane_default__"

// Lane 是一条泳道。
//
// 上游把「顶层 subgraph」当作泳道（lanes.ts 的 buildLaneModel），
// 嵌套 subgraph 只是泳道里的普通盒子。本包沿用该规则：
// Lane 对应一个 Parent 为空的 diagram.Subgraph，或一条合成泳道。
type Lane struct {
	// ID 是泳道对应的 subgraph ID；合成泳道为 defaultLaneID。
	ID string
	// Label 是泳道标题（subgraph 的显示名）；合成泳道为空。
	Label string
	// NodeIDs 是直接或间接属于该泳道的节点 ID，按源码顺序。
	NodeIDs []string
	// ColorIndex 是泳道在 render.Theme.Palette 中的配色槽位。
	ColorIndex int

	// 布局结果：左上角坐标与尺寸，由 Render 填入。
	X      float64
	Y      float64
	Width  float64
	Height float64
	// TitleHeight 是标题带沿泳道短边的厚度（上游 LANE_TITLE_BAND = 36）。
	TitleHeight float64
}

// Diagram 是一张解析后的 swimlane-beta 图。
//
// 它复用 flow 包的流程图模型（节点、边、subgraph、classDef），
// 只额外记录泳道划分与布局结果。
type Diagram struct {
	// Title 来自 YAML front-matter 的 title，或源码里的 `title` 语句。
	Title string
	// Direction 是图的流向，默认 TD。
	Direction diagram.Direction

	// Lanes 是泳道，按源码顺序；合成泳道排在最后。
	Lanes []*Lane
	// Nodes 是全部节点，按源码顺序；Node.Parent 指向所属 subgraph。
	Nodes []*diagram.Node
	// Edges 是全部边，按源码顺序。
	Edges []*diagram.Edge
	// Groups 是嵌套 subgraph（非泳道），按普通盒子绘制。
	Groups []*diagram.Subgraph
	// Classes 是 classDef 表，供节点样式覆盖使用。
	Classes map[string]*diagram.ClassDef

	// DefaultLaneID 是合成泳道的 ID；没有未分组节点时为空字符串。
	DefaultLaneID string

	// subByID 是 subgraph 索引，用于沿 Parent 链上溯泳道。
	subByID map[string]*diagram.Subgraph
}

// NodeByID 返回指定 ID 的节点，找不到时返回 nil。
func (d *Diagram) NodeByID(id string) *diagram.Node {
	if d == nil {
		return nil
	}
	for _, n := range d.Nodes {
		if n.ID == id {
			return n
		}
	}
	return nil
}

// LaneByID 返回指定 ID 的泳道，找不到时返回 nil。
func (d *Diagram) LaneByID(id string) *Lane {
	if d == nil {
		return nil
	}
	for _, l := range d.Lanes {
		if l.ID == id {
			return l
		}
	}
	return nil
}

// LaneOf 返回节点所在的泳道；节点不属于任何泳道时返回 nil。
func (d *Diagram) LaneOf(nodeID string) *Lane {
	n := d.NodeByID(nodeID)
	if n == nil {
		return nil
	}
	return d.laneOfNode(n)
}

// laneOfNode 沿 Parent 链上溯，返回第一个顶层 subgraph 对应的泳道。
func (d *Diagram) laneOfNode(n *diagram.Node) *Lane {
	if d == nil || n == nil {
		return nil
	}
	seen := make(map[string]bool, 4)
	cur := n.Parent
	for cur != "" && !seen[cur] {
		seen[cur] = true
		if l := d.LaneByID(cur); l != nil {
			return l
		}
		sg := d.subByID[cur]
		if sg == nil {
			break
		}
		cur = sg.Parent
	}
	if d.DefaultLaneID != "" {
		return d.LaneByID(d.DefaultLaneID)
	}
	return nil
}
