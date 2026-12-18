// Package diagram 是所有图表解析器与渲染器共享的布局模型。
// 它对应 Mermaid rendering-util 消费的数据：节点、集群（subgraph，子图）、
// 带 marker 样式的边，以及每张图各自的一张 theme class
// （主题样式类）表。
package diagram

// Direction 是图的流向。
type Direction string

const (
	TD Direction = "TD"
	TB Direction = "TB"
	LR Direction = "LR"
	RL Direction = "RL"
	BT Direction = "BT"
)

// Shape 是节点的轮廓形状。
type Shape string

const (
	ShapeRect             Shape = "rect"
	ShapeRounded          Shape = "rounded"
	ShapeStadium          Shape = "stadium"
	ShapeSubroutine       Shape = "subroutine"
	ShapeCylinder         Shape = "cylinder"
	ShapeCircle           Shape = "circle"
	ShapeDoubleCircle     Shape = "double-circle"
	ShapeDiamond          Shape = "diamond"
	ShapeHexagon          Shape = "hexagon"
	ShapeParallelogram    Shape = "parallelogram"
	ShapeParallelogramAlt Shape = "parallelogram-alt"
	ShapeTrapezoid        Shape = "trapezoid"
	ShapeTrapezoidAlt     Shape = "trapezoid-alt"
	ShapeAsymmetric       Shape = "asymmetric"
	ShapeData             Shape = "data" // ER 实体 / class 类框
	ShapeNote             Shape = "note"
	ShapeState            Shape = "state"
	ShapeFork             Shape = "fork"
	ShapeStart            Shape = "start" // 实心圆（state diagram 状态图起点）
	ShapeEnd              Shape = "end"   // 圆环（state diagram 状态图终点）
)

// Point 是图表坐标系中的一个点。
type Point struct {
	X float64
	Y float64
}

// Node 是一个已完成布局的方框。
type Node struct {
	ID     string
	Label  string
	Shape  Shape
	Class  string
	Styles map[string]string

	// Parent 是所属 subgraph（子图）的 ID（根级为空字符串 ""）。
	Parent string

	// Width/Height 是测量得到的方框尺寸，由渲染器填入。
	Width  float64
	Height float64
	// X/Y 是布局后的方框中心坐标。
	X float64
	Y float64

	// Lines 是折行后的标签文本，由渲染器填入。
	Lines []string

	// Direction 允许 subgraph 覆盖整张图的流向。
	Direction Direction
}

// Edge 是节点之间的一条连接。
type Edge struct {
	ID    string
	From  string
	To    string
	Label string
	Class string

	StartMarker string // 取值："", "arrow", "circle", "cross"
	EndMarker   string // 取值："", "arrow", "circle", "cross"
	Style       string // 取值："solid", "dotted", "thick"
	Curve       string // 取值："", "linear", "basis", "step", "bump"

	Styles map[string]string

	// Points 是从起点到终点的布线折线，由渲染器在
	// 布局完成后填入。
	Points []Point
	// LabelX/LabelY 是标签中心坐标，由渲染器填入。
	LabelX float64
	LabelY float64
	// HasLabelPos 表示布局给出了显式的标签锚点；
	// 没有它时，(0,0) 不能被误当成真实位置。
	HasLabelPos bool

	// MinLen 是 dagre 的 minlen；0 表示 1。
	MinLen int
}

// Subgraph 是一个集群（cluster）。
type Subgraph struct {
	ID        string
	Label     string
	Parent    string
	Direction Direction
	Class     string
	Styles    map[string]string

	X      float64
	Y      float64
	Width  float64
	Height float64
}

// ClassDef 是一个样式类定义。
type ClassDef struct {
	Name        string
	Fill        string
	Stroke      string
	StrokeWidth string
	Color       string
	FontSize    string
	FontWeight  string

	// Styles 保留全部声明，包括上面没有独立字段的属性
	// （stroke-dasharray、opacity 等）。解析器会填充它，
	// 这样渲染器解析某个类时不会丢掉声明。
	Styles map[string]string
}

// ShapeEllipse 是 `(-text-)` 形式的 flowchart 轮廓。它尚未出现在
// 经典渲染器的 switch 分支中；解析器把它映射到这里，好让该形状
// 在往返解析（round trip）后依然保留。
const ShapeEllipse Shape = "ellipse"

// Apply 把一份样式表合并到目标样式表上。
func Apply(dst map[string]string, src map[string]string) map[string]string {
	if len(src) == 0 {
		return dst
	}
	if dst == nil {
		dst = make(map[string]string, len(src))
	}
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

// Diagram 是一张解析后的 flowchart 式图：flowchart、class、state 与 ER
// 共用它。每个节点与每条边都保持其声明顺序。
type Diagram struct {
	Type      string
	Title     string
	Direction Direction
	Nodes     []*Node
	Edges     []*Edge
	Subgraphs []*Subgraph
	Classes   map[string]*ClassDef
}

// NodeByID 返回指定 ID 的节点，找不到时返回 nil。
func (d *Diagram) NodeByID(id string) *Node {
	for _, n := range d.Nodes {
		if n.ID == id {
			return n
		}
	}
	return nil
}

// NodeMap 按 ID 为节点建立索引。
func (d *Diagram) NodeMap() map[string]*Node {
	m := make(map[string]*Node, len(d.Nodes))
	for _, n := range d.Nodes {
		m[n.ID] = n
	}
	return m
}
