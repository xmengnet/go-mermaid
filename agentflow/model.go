package agentflow

import "github.com/xmengnet/go-mermaid/diagram"

// Shape 是节点形状的规范 id，对应上游 shapes.ts 里的 canonical shape 名。
//
// 上游 v0.8.1 把其中一部分（circle、ellipse、stadium、cylinder、
// trapezoid 等）列为 removed，解析后会被降级成 roundedRect 并报
// SHAPE_REMOVED。本移植保留这些形状的几何渲染，见 doc.go 的说明。
type Shape string

// 形状常量。前七个是上游 v0.8.1 允许作者使用的形状，其余是
// 流程图内联语法仍然接受、但上游会降级的形状。
const (
	ShapeRoundedRect    Shape = "roundedRect"
	ShapeRect           Shape = "rect"
	ShapeSubroutine     Shape = "subroutine"
	ShapeLeanRight      Shape = "lean-right"
	ShapeDiamond        Shape = "diamond"
	ShapeHexagon        Shape = "hexagon"
	ShapeLinDoc         Shape = "lin-doc"
	ShapeFramedRect     Shape = "framed-rectangle"
	ShapeCollapsedGroup Shape = "collapsedGroup"

	ShapeCircle       Shape = "circle"
	ShapeDoubleCircle Shape = "doublecircle"
	ShapeEllipse      Shape = "ellipse"
	ShapeStadium      Shape = "stadium"
	ShapeCylinder     Shape = "cylinder"
	ShapeTrapezoid    Shape = "trapezoid"
	ShapeInvTrapezoid Shape = "inv_trapezoid"
	ShapeLeanLeft     Shape = "lean_left"
	ShapeOdd          Shape = "odd"
)

// Kind 是节点的语义类别，对应上游 types.ts 的 VertexKind。
//
// 形状与类别不是一一对应（tool 与 task 都可能落在 roundedRect 上），
// 所以类别由形状别名与元数据共同推导，见 kindFor。
type Kind string

// 节点类别常量。
const (
	KindTask      Kind = "task"
	KindTool      Kind = "tool"
	KindInput     Kind = "input"
	KindDecision  Kind = "decision"
	KindRefdoc    Kind = "refdoc"
	KindAction    Kind = "action"
	KindConnector Kind = "connector"
)

// EdgeSemantic 是边的语义，对应上游 §5.1 的 edgeSemantic。
type EdgeSemantic string

// 边语义常量。
const (
	// EdgeSequence 是 `-->`：控制或数据从源流向目标。
	EdgeSequence EdgeSemantic = "sequence"
	// EdgeReference 是 `-.-`：源查阅目标，不传递控制。
	EdgeReference EdgeSemantic = "reference"
	// EdgeFailure 是 `--x`：源的失败路径。
	EdgeFailure EdgeSemantic = "failure"
)

// Node 是一个节点（上游 FlowVertex）。
type Node struct {
	ID    string
	Label string
	Shape Shape
	Kind  Kind

	// Container 是所属容器 id；空串表示顶层。
	Container string
	// Class 是 `:::name` 或 `class` 语句指定的样式类。
	Class string
	// Metadata 是 `@{ ... }` 块里的键值对（扁平化）。
	Metadata map[string]string
	// Styles 是 `style` 语句与 classDef 合并后的 CSS 属性。
	Styles map[string]string

	// 布局结果，单位与 render 的图表单位一致。
	X, Y          float64
	Width, Height float64
	Lines         []string

	// collapsed 标记这个节点是折叠容器的替身。
	collapsed bool
}

// Edge 是一条边（上游 FlowEdge）。
type Edge struct {
	// ID 是 `e1@-->` 形式给出的边 id，可为空。
	ID string
	// From 与 To 是端点节点 id。
	From, To string
	// Label 是边标签。
	Label string
	// Semantic 是 `-->` / `-.-` / `--x` 的语义。
	Semantic EdgeSemantic
	// Stroke 取 "normal" 或 "dotted"。
	Stroke string
	// Marker 取 "arrow"、"cross" 或空（无端点标记）。
	Marker string

	Metadata map[string]string
	Styles   map[string]string

	Points      []diagram.Point
	LabelX      float64
	LabelY      float64
	HasLabelPos bool
}

// Container 是一个 `flow ... end` 容器（上游 FlowSubGraph）。
type Container struct {
	ID     string
	Title  string
	Parent string
	// Depth 是声明时的嵌套深度，0 表示顶层。
	Depth int
	// Collapsed 由 `@{ view: collapsed }` 置位。
	Collapsed bool
	Metadata  map[string]string
	// Styles 是 `style` 语句给出的 CSS 属性。
	Styles map[string]string

	X, Y          float64
	Width, Height float64
}

// Connector 是一个 `connector` 声明（上游 §8）。
type Connector struct {
	ID       string
	Title    string
	Metadata map[string]string
}

// Diagram 是一张解析完成的 agentflow 图。
type Diagram struct {
	// Title 来自 frontmatter 的 title 字段。
	Title string
	// AccTitle 与 AccDescr 来自 `accTitle:` / `accDescr:` 语句。
	AccTitle string
	AccDescr string
	// Direction 是整张图的流向，默认 TB。
	Direction diagram.Direction

	Nodes      []*Node
	Edges      []*Edge
	Containers []*Container
	Connectors []*Connector

	// ClassDefs 是 `classDef` 定义的样式类。
	ClassDefs map[string]map[string]string
	// LinkStyles 是 `linkStyle` 按边序号给出的样式。
	LinkStyles map[int]map[string]string

	// Warnings 收集解析期发现但未阻断渲染的问题。
	Warnings []string
}

// NodeMap 按 id 索引节点。
func (d *Diagram) NodeMap() map[string]*Node {
	out := make(map[string]*Node, len(d.Nodes))
	for _, n := range d.Nodes {
		out[n.ID] = n
	}
	return out
}

// ContainerMap 按 id 索引容器。
func (d *Diagram) ContainerMap() map[string]*Container {
	out := make(map[string]*Container, len(d.Containers))
	for _, c := range d.Containers {
		out[c.ID] = c
	}
	return out
}

// EdgeByID 返回指定 id 的边，没有则返回 nil。
func (d *Diagram) EdgeByID(id string) *Edge {
	for _, e := range d.Edges {
		if e.ID == id {
			return e
		}
	}
	return nil
}

func (d *Diagram) nodeByID(id string) *Node {
	for _, n := range d.Nodes {
		if n.ID == id {
			return n
		}
	}
	return nil
}

func (d *Diagram) containerByID(id string) *Container {
	for _, c := range d.Containers {
		if c.ID == id {
			return c
		}
	}
	return nil
}

func (d *Diagram) connectorByID(id string) *Connector {
	for _, c := range d.Connectors {
		if c.ID == id {
			return c
		}
	}
	return nil
}

func (d *Diagram) warn(msg string) {
	d.Warnings = append(d.Warnings, msg)
}
