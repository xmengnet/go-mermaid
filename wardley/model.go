package wardley

// 画布默认尺寸，对齐上游 WardleyDiagramConfig 的 width / height 默认值。
const (
	DefaultWidth  = 900.0
	DefaultHeight = 600.0
)

// DefaultStages 是未声明 evolution 时的默认演化阶段，
// 对齐上游 wardleyRenderer.ts 的 DEFAULT_STAGES。
var DefaultStages = []string{"Genesis", "Custom Built", "Product", "Commodity"}

// 节点类别，对齐上游 addNode 传入的 className。
const (
	ClassAnchor            = "anchor"
	ClassComponent         = "component"
	ClassPipelineComponent = "pipeline-component"
)

// 策略装饰器的取值，对齐上游 STRATEGY 终结符。
const (
	StrategyBuild     = "build"
	StrategyBuy       = "buy"
	StrategyOutsource = "outsource"
	StrategyMarket    = "market"
)

// 链接的流动方向，对齐上游 getFlowFromPort / extractFlowFromArrow。
const (
	FlowNone          = ""
	FlowForward       = "forward"
	FlowBackward      = "backward"
	FlowBidirectional = "bidirectional"
)

// Point 是图上的一个点，X 为演化（0..100），Y 为可见度（0..100）。
type Point struct {
	X float64
	Y float64
}

// Node 是地图上的一个点：anchor、component 或 pipeline 子组件。
//
// X 是演化程度、Y 是可见度，取值 0..100（0..1 的源码写法在解析时乘以
// 100），与上游 WardleyNode.x / y 保持一致。
type Node struct {
	ID    string
	Label string
	X     float64
	Y     float64
	Class string

	// LabelOffsetX / LabelOffsetY 只在 HasLabelOffset 为真时有效，
	// 单位是投影后的像素。
	LabelOffsetX   float64
	LabelOffsetY   float64
	HasLabelOffset bool

	// InPipeline 表示该节点是某个 pipeline 的子组件。
	InPipeline bool
	// IsPipelineParent 表示该节点是某个 pipeline 的父节点。
	IsPipelineParent bool
	// Inertia 表示节点带 `(inertia)` 装饰器。
	Inertia bool
	// Strategy 是 ""、"build"、"buy"、"outsource" 或 "market"。
	Strategy string
}

// Link 是两个节点之间的一条依赖或流动连线。
type Link struct {
	Source string
	Target string
	Dashed bool
	Label  string
	// Flow 是 ""、"forward"、"backward" 或 "bidirectional"。
	Flow string
}

// Trend 是 `evolve` 语句给出的演化箭头：从节点当前位置指向目标演化位置。
type Trend struct {
	NodeID  string
	TargetX float64
	TargetY float64
}

// Pipeline 是一组共享父节点可见度的演化阶段组件。
type Pipeline struct {
	NodeID     string
	Components []string
}

// Note 是一条画在指定坐标的便签。
type Note struct {
	Text string
	X    float64
	Y    float64
}

// Annotation 是编号注解：圆圈加编号，可选一段写进注解框的文字。
type Annotation struct {
	Number      int
	Coordinates []Point
	Text        string
}

// Marker 是 accelerator 或 deaccelerator 描述的力。
type Marker struct {
	Name string
	X    float64
	Y    float64
}

// Axes 是演化阶段的配置。StageBoundaries 只收录显式写了 `@` 的边界，
// 长度与 Stages 不一致时渲染器退回等宽分列（同上游）。
type Axes struct {
	Stages          []string
	StageBoundaries []float64
}

// Diagram 是解析后的 Wardley 地图。
type Diagram struct {
	Title    string
	AccTitle string
	AccDescr string

	// Width / Height 是画布尺寸；未写 `size` 时为默认的 900x600。
	Width  float64
	Height float64
	// HasSize 表示源码里显式写了 `size [w, h]`。
	HasSize bool

	Axes Axes

	Nodes          []*Node
	Links          []*Link
	Trends         []*Trend
	Pipelines      []*Pipeline
	Notes          []*Note
	Annotations    []*Annotation
	AnnotationsBox *Point
	Accelerators   []*Marker
	Deaccelerators []*Marker

	// ByID 是按 ID 索引的节点表。
	ByID map[string]*Node
}

// NodeByID 按 ID 查找节点，找不到返回 nil。
func (d *Diagram) NodeByID(id string) *Node {
	if d == nil {
		return nil
	}
	return d.ByID[id]
}

// ResolveNodeID 把名字解析成节点 ID：先按 ID 精确匹配，再按标签匹配
// （pipeline 子组件的 ID 是 `父节点_子名称` 的合成形式），都不匹配时
// 原样返回，与上游 WardleyBuilder.resolveNodeId 一致。
func (d *Diagram) ResolveNodeID(name string) string {
	if d == nil {
		return name
	}
	if _, ok := d.ByID[name]; ok {
		return name
	}
	for _, n := range d.Nodes {
		if n.Label == name {
			return n.ID
		}
	}
	return name
}

// PipelineByID 按父节点 ID 查找 pipeline，找不到返回 nil。
func (d *Diagram) PipelineByID(id string) *Pipeline {
	if d == nil {
		return nil
	}
	for _, p := range d.Pipelines {
		if p.NodeID == id {
			return p
		}
	}
	return nil
}
