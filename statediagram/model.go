// Package statediagram 解析并渲染 Mermaid 状态图
// （stateDiagram / stateDiagram-v2），是 mermaid 12.4.1 的
// packages/mermaid/src/diagrams/state 的纯 Go 移植。
//
// 解析器遵循 parser/stateDiagram.jison 与 stateDb.ts：`[*]` 起止
// 伪状态、`state "description" as id`、`state id { ... }` 复合
// 状态（可嵌套）、`--` 并发区域、`A --> B : label` 迁移、
// `<<fork>>` / `<<join>>` / `<<choice>>`（以及 `[[fork]]` 写法）、
// 左/右/浮动注释、classDef + class + style、direction 与
// `hide empty description`。
//
// 渲染器复现 shapes.js 与 stateRenderer.js：圆角状态盒
// （带描述的状态把描述放在分隔线下方）、起始伪状态用
// 实心圆盘、结束伪状态用圆环、fork/join 用短横条、
// choice 用菱形、注释带折角、复合状态用框包住子状态、迁移画成
// 光滑曲线带填充箭头，标签后面垫底板。布局同样用 dagre，
// 与上游一致。
//
// 不支持（但明确说明而非静默失败）：`click` 链接会被
// 解析进模型，但 SVG 保持静态。
//
// 渲染永不 panic：起止于复合状态的迁移会挂到它内部的代表
// 状态上（dagre 无法直接路由到 cluster），之后再裁剪到
// cluster 边框。若布局引擎仍然失败，渲染器退回简单分层
// 网格，图表照样能画出来（见 fallback.go）。
package statediagram

import "github.com/xmengnet/go-mermaid/diagram"

// StateType 是状态节点的种类（上游 StateStmt.type）。
type StateType int

// stateDb.ts 里的状态种类。
const (
	StateDefault StateType = iota
	StateStart
	StateEnd
	StateFork
	StateJoin
	StateChoice
	StateDivider
	StateGroup // composite state with a `{ ... }` body
)

func (t StateType) String() string {
	switch t {
	case StateStart:
		return "start"
	case StateEnd:
		return "end"
	case StateFork:
		return "fork"
	case StateJoin:
		return "join"
	case StateChoice:
		return "choice"
	case StateDivider:
		return "divider"
	case StateGroup:
		return "group"
	}
	return "default"
}

// State 是一个状态节点。
type State struct {
	ID string
	// Descriptions 是文字描述，第一个作为标题下的
	// 标签。
	Descriptions []string
	Type         StateType
	// Parent 是所属复合状态的 id（根为 ""）。
	Parent string
	// Region 是 Parent 内的并发区域下标。
	Region int
	// Classes 是通过 `class` 语句套用的 classDef 名。
	Classes []string
	// Styles 是原始的 `style` 声明。
	Styles []string
	// Link 与 Tooltip 来自 click 语句。
	Link    string
	Tooltip string
}

// Label 返回状态的显示文字：没有描述时用它的 id，
// 有描述时显示描述（Mermaid 的行为）。
func (s *State) Label() string {
	if len(s.Descriptions) > 0 && s.Descriptions[0] != "" {
		return s.Descriptions[0]
	}
	return s.ID
}

// Transition 是一条 `A --> B : label` 边。
type Transition struct {
	From  string
	To    string
	Label string
}

// NotePosition 表示注释相对它所附着状态的位置。
type NotePosition string

// 解析器认识的注释位置。
const (
	NoteLeft     NotePosition = "left of"
	NoteRight    NotePosition = "right of"
	NoteFloating NotePosition = ""
)

// Note 是一个注释框。
type Note struct {
	ID       string
	Target   string
	Position NotePosition
	Text     string
}

// StyleClass 是一条 `classDef name fill:#f00` 声明。
type StyleClass struct {
	ID     string
	Styles []string
}

// Region 是复合状态的一个并发区域：
// 两条 `--` 分隔线之间的全部内容。
type Region struct {
	Parent string
	Index  int
	States []string
}

// Diagram 是一张解析后的状态图。
type Diagram struct {
	// Title 是无障碍标题（accTitle）。
	Title string
	// Description 是无障碍描述（accDescr）。
	Description string

	Direction diagram.Direction

	States       []*State
	Transitions  []*Transition
	Notes        []*Note
	Regions      []*Region
	StyleClasses map[string]*StyleClass

	// HideEmptyDescription 对应 `hide empty description`。
	HideEmptyDescription bool

	index map[string]*State
}

// State 按 id 返回状态，找不到返回 nil。
func (d *Diagram) State(id string) *State {
	if d == nil {
		return nil
	}
	if s, ok := d.index[id]; ok {
		return s
	}
	return nil
}

// Children 按声明顺序返回直接包含在给定复合
// 状态里的状态。
func (d *Diagram) Children(parent string) []*State {
	var out []*State
	for _, s := range d.States {
		if s.Parent == parent {
			out = append(out, s)
		}
	}
	return out
}

// StyleOf 解析应用到某个状态上的行内样式。
func (d *Diagram) StyleOf(s *State) map[string]string {
	if d == nil || s == nil {
		return nil
	}
	out := map[string]string{}
	for _, name := range s.Classes {
		sc := d.StyleClasses[name]
		if sc == nil {
			continue
		}
		applyStyles(out, sc.Styles)
	}
	applyStyles(out, s.Styles)
	if len(out) == 0 {
		return nil
	}
	return out
}

func (d *Diagram) stateOrCreate(id string) *State {
	if s, ok := d.index[id]; ok {
		return s
	}
	s := &State{ID: id}
	d.index[id] = s
	d.States = append(d.States, s)
	return s
}

func (d *Diagram) regionOf(parent string, index int) *Region {
	for _, r := range d.Regions {
		if r.Parent == parent && r.Index == index {
			return r
		}
	}
	r := &Region{Parent: parent, Index: index}
	d.Regions = append(d.Regions, r)
	return r
}
