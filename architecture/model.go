package architecture

// NodeKind 区分服务与汇合点。
type NodeKind int

const (
	// Service 是带图标与标题的服务节点（`service`）。
	Service NodeKind = iota
	// Junction 是只用于走线的汇合点（`junction`）。
	Junction
)

// Direction 是边的端口方向，取值与上游 ARROW_DIRECTION 一致。
type Direction byte

// 四个端口方向。
const (
	Left   Direction = 'L'
	Right  Direction = 'R'
	Top    Direction = 'T'
	Bottom Direction = 'B'
)

// String 返回端口方向的单字母写法。
func (d Direction) String() string { return string(rune(d)) }

// IsX 报告方向是否沿水平轴（L/R）。
func (d Direction) IsX() bool { return d == Left || d == Right }

// IsY 报告方向是否沿垂直轴（T/B）。
func (d Direction) IsY() bool { return d == Top || d == Bottom }

// Node 是 `service` 或 `junction` 声明。
type Node struct {
	ID   string
	Kind NodeKind
	// Icon 是 `(icon)` 里的图标名；IconText 是 `("文字")` 里的字符串图标。
	// 两者互斥，可以都为空。
	Icon     string
	IconText string
	Title    string
	// In 是 `in 分组` 指定的父分组 id，空表示不在任何分组里。
	In string
	// Line 是声明所在的 1 起始行号。
	Line int
}

// Group 是 `group` 声明。
type Group struct {
	ID    string
	Icon  string
	Title string
	// In 是父分组 id，空表示顶层分组。
	In string
	// Line 是声明所在的 1 起始行号。
	Line int
}

// Edge 是一条端口到端口的连线。
type Edge struct {
	LHS string
	RHS string
	// LHSDir / RHSDir 是两端各自的端口方向。
	LHSDir Direction
	RHSDir Direction
	// LHSArrow / RHSArrow 记录 `--` 两侧的箭头标记（'<'、'>' 或 0）。
	// 上游把 `--` 之前的标记解析成 lhsInto、之后的解析成 rhsInto，
	// 箭头就画在对应的那一端。
	LHSArrow byte
	RHSArrow byte
	// LHSGroup / RHSGroup 表示该端带 `{group}` 修饰，连线从分组边框出/入。
	LHSGroup bool
	RHSGroup bool
	// Title 是 `-[标签]-` 里的标签。
	Title string
	// Line 是声明所在的 1 起始行号。
	Line int
}

// Alignment 是 `align row|column` 指令。
type Alignment struct {
	// Row 为 true 表示 `align row`（同一行），否则是 `align column`。
	Row     bool
	Members []string
	Line    int
}

// Diagram 是解析后的架构图。
type Diagram struct {
	// Title 来自 front-matter 的 title 或正文里的 `title` 语句。
	Title    string
	AccTitle string
	AccDescr string

	Groups     []*Group
	Services   []*Node
	Junctions  []*Node
	Edges      []*Edge
	Alignments []Alignment
}

// GroupByID 按 id 查找分组，找不到返回 nil。
func (d *Diagram) GroupByID(id string) *Group {
	for _, g := range d.Groups {
		if g.ID == id {
			return g
		}
	}
	return nil
}

// NodeByID 按 id 查找服务或汇合点，找不到返回 nil。
func (d *Diagram) NodeByID(id string) *Node {
	for _, n := range d.Services {
		if n.ID == id {
			return n
		}
	}
	for _, n := range d.Junctions {
		if n.ID == id {
			return n
		}
	}
	return nil
}
