package mindmap

import "strings"

// Shape 是 mindmap 节点的轮廓形状。
//
// 数值与上游 mindmapDb.ts 的 nodeType 对齐（DEFAULT=0 … HEXAGON=6）。
type Shape int

// mindmap 节点形状（对齐 mindmapDb.ts 的 nodeType 与 getType）。
const (
	// ShapeDefault 是无形状定界符的纯文本节点（上游 DEFAULT / NO_BORDER）。
	ShapeDefault Shape = iota
	// ShapeRoundedRect 是 `id(Rounded)`（上游 ROUNDED_RECT）。
	ShapeRoundedRect
	// ShapeRect 是 `id[Square]`（上游 RECT）。
	ShapeRect
	// ShapeCircle 是 `id((Circle))`（上游 CIRCLE）。
	ShapeCircle
	// ShapeCloud 是 `id)Cloud(`（上游 CLOUD）。
	ShapeCloud
	// ShapeBang 是 `id))Bang((`（上游 BANG）。
	ShapeBang
	// ShapeHexagon 是 `id{{Hexagon}}`（上游 HEXAGON）。
	ShapeHexagon
)

// String 返回形状的稳定英文名，与上游 type2Str / 图形名保持一致。
func (s Shape) String() string {
	switch s {
	case ShapeDefault:
		return "no-border"
	case ShapeRoundedRect:
		return "rounded-rect"
	case ShapeRect:
		return "rect"
	case ShapeCircle:
		return "circle"
	case ShapeCloud:
		return "cloud"
	case ShapeBang:
		return "bang"
	case ShapeHexagon:
		return "hexagon"
	}
	return "unknown"
}

// RootSection 是根节点的 Section 取值（上游根节点没有 section）。
const RootSection = -1

// Node 是 mindmap 树上的一个节点。
type Node struct {
	// ID 是按源码出现顺序分配的 0 起始编号（上游 MindmapNode.id）。
	ID int
	// NodeID 是源码里显式写出的节点 id；没有 id 时与 Descr 相同。
	NodeID string
	// Descr 是节点标签文字（上游 MindmapNode.descr）。
	Descr string
	// Level 是相对根节点缩进宽度的层级：根为 0，子节点等于该行缩进宽度
	// 减去根行缩进宽度（上游 MindmapNode.level），因此不要求每层 +1。
	// 树上的真实深度由 Children 体现。
	Level int
	// Shape 是节点形状。
	Shape Shape
	// Class 是 `:::class` 声明的样式类名（不影响几何，仅保留数据）。
	Class string
	// Icon 是 `::icon(...)` 声明的图标名（本库不渲染图标，仅保留数据）。
	Icon string
	// IsRoot 标记这张图唯一的根节点。
	IsRoot bool
	// Children 按源码顺序保存子节点。
	Children []*Node

	// 以下字段由 Render 的布局写回（见包文档）。
	// X/Y 是节点中心坐标；Width/Height 是节点外接框尺寸。
	X, Y          float64
	Width, Height float64
	// Padding 是该节点实际使用的内边距（rect/rounded/hexagon 为配置值的两倍）。
	Padding float64
	// Lines 是折行后的标签文本（含 <br> 转换后的换行）。
	Lines []string
	// Section 是着色分组编号；根节点为 RootSection（-1）。
	Section int
}

// Config 承载本包实现的 mermaid MindmapDiagramConfig 子集。
// 零值表示使用 mermaid 的默认值。
type Config struct {
	// Padding 是节点内边距，默认 10（上游 mindmap.padding）。
	// rect、rounded-rect 与 hexagon 会按上游规则取两倍。
	Padding float64
	// MaxNodeWidth 是标签折行宽度，默认 200（上游 mindmap.maxNodeWidth）。
	MaxNodeWidth float64
	// ColorBy 是着色模式：空字符串或 "branch" 按顶级分支上色，
	// "depth" 按节点深度上色（上游 mindmap.colorBy，12.2 起支持）。
	ColorBy string
}

// 上游 mermaid 的 mindmap 配置默认值。
const (
	defaultPadding      = 10.0
	defaultMaxNodeWidth = 200.0
)

// normalized 返回补齐默认值后的配置。
func (c Config) normalized() Config {
	if c.Padding <= 0 {
		c.Padding = defaultPadding
	}
	if c.MaxNodeWidth <= 0 {
		c.MaxNodeWidth = defaultMaxNodeWidth
	}
	c.ColorBy = strings.ToLower(strings.TrimSpace(c.ColorBy))
	if c.ColorBy != "depth" {
		c.ColorBy = "branch"
	}
	return c
}

// Diagram 是一张解析后的 mindmap。
type Diagram struct {
	// Title 来自 YAML front-matter 的 title。
	Title string
	// AccTitle / AccDescr 来自可访问性行（accTitle:、accDescr:、accDescr { ... }）。
	AccTitle string
	AccDescr string

	// Root 是唯一的根节点；空图（只有 mindmap 头）时为 nil。
	Root *Node
	// Nodes 是深度优先前序（与源码顺序一致）的全部节点，含 Root。
	Nodes []*Node

	// Config 对应 mermaid 的 mindmap 图配置。
	Config Config
}

// NodeByNodeID 按源码里写的节点 id 查找第一个匹配节点，找不到返回 nil。
func (d *Diagram) NodeByNodeID(nodeID string) *Node {
	if d == nil {
		return nil
	}
	for _, n := range d.Nodes {
		if n.NodeID == nodeID {
			return n
		}
	}
	return nil
}
