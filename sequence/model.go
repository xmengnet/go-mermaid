// Package sequence 以 mermaid@12.4.1 的经典（classic）外观渲染 Mermaid 时序图，
// 不使用 HTML 标签，也不使用滤镜。
//
// 本包是 packages/mermaid/src/diagrams/sequence 的纯 Go 移植：语法来自
// parser/sequenceDiagram.jison，数据库语义来自 sequenceDb.ts，几何数据来自
// sequenceRenderer.ts/svgDraw.js。所有布局都基于实测文本（text 包）
// 计算，并通过 render 包输出，因此 SVG 中只包含保守 SVG 子集的元素。
//
// # 支持的语法
//
//	sequenceDiagram
//	participant Alice as "Alice Smith"      participant / actor 声明，可带别名，
//	actor Bob                               顺序任意；此后引用未声明的 id 会
//	                                        就地声明（participant：参与者；
//	                                        actor：角色）
//	box rgb(230,240,255) Services            participant 分组（一个带标签的
//	participant API                          方框，画在一组 participant 之后）
//	end
//	Alice->>Bob: text                        ->>  实线，实心箭头
//	Alice-->>Bob: text                       -->> 虚线，实心箭头
//	Alice->Bob: text                         ->   实线，无箭头（mermaid）
//	Alice-->Bob: text                        -->  虚线，无箭头（mermaid）
//	Alice-xBob: text                         -x   实线，叉形箭头
//	Alice--xBob: text                        --x  虚线，叉形箭头
//	Alice-)Bob: text                         -)   实线，实心点箭头
//	Alice--)Bob: text                        --)  虚线，实心点箭头
//	Alice<<->>Bob: text                      <<->> 双向，实线
//	Alice<<-->>Bob: text                     <<-->> 双向，虚线
//	Alice->>+Bob: text                       '+' 在消息之后激活（activate）接收方，
//	                                         '-' 停用（deactivate）发送方，
//	                                         与 mermaid 的行为一致
//	activate Bob / deactivate Bob            显式的激活条
//	Note left of Alice: text                 Note left of / right of / over
//	Note right of Bob: text                  （over 接受 "A" 或 "A,B"）
//	Note over Alice,Bob: text
//	loop Every minute ... end                loop
//	alt success / else failure ... end       带 else 分支的 alt
//	opt optional ... end                     opt
//	par a / and b ... end                    带 and 分支的 par
//	par_over a / and b ... end               par_over（绘制效果同 par）
//	critical a / option b ... end            带 option 分支的 critical
//	break give up ... end                    break
//	rect rgb(200,220,255) ... end            带底色的背景矩形
//	autonumber / autonumber off              开启 / 关闭编号
//	autonumber 10 / autonumber 10 5          起始编号 / 起始编号与步长
//	title Some title                         图表标题（渲染在上方）
//	%% comment, # comment, ; separators      注释被忽略 / 分号视为换行
//
// 文本可以用 mermaid 支持的 ":wrap:" 前缀显式换行（":nowrap:" 则禁用换行），
// 当长度超过 maxMessageTextWidth、maxNoteTextWidth 或 maxActorLabelWidth 时
// 也会自动换行，这样单个长标签就不会撑开整张图。"<br/>" 会另起一行，
// 与 mermaid 的 lineBreakRegex 完全一致。
//
// # 有意保留的偏差
//
// 下列 mermaid 12.4.1 特性会被解析，但绘制结果并不忠实；它们各自退化为
// 最接近的受支持构造，而不是直接失败：
//
//   - 半箭头（-|\, -|/, -\, -// 及其虚线/反向形式）绘制为带实心箭头的
//     实线（或虚线）消息；
//   - 中心连接（"A()->>B"、"A()<<->>()B"）会丢失 "()" 标记，按普通消息
//     绘制；
//   - participant/actor 之外的参与者形状（boundary、control、entity、
//     database、collections、queue）绘制为普通方框；
//   - actor 链接（"links"、"link"、"properties"、"details"）被丢弃，因此
//     不绘制弹出菜单；
//   - "create participant" 会预留该 participant 的列，并在发起创建的消息处
//     绘制其方框，但与 mermaid 不同，它在顶部行中仍保留原有顺序；
//     "destroy X" 则让 X 的生命线在销毁消息处终止；
//   - "critical"/"option" 与 "break" 分别按 "alt"/"else" 与 "opt" 绘制。
//
// Front matter、init 指令与主题覆盖不在此处理：由调用方解析主题后传给
// Render。全局的时序图配置（wrap、mirrorActors、rightAngles、
// hideUnusedParticipants、showSequenceNumbers、自定义字体）同理：本包始终
// 采用 mermaid 的经典默认值，标签仅在超过上文所述上限、或源码写了
// ":wrap:" 时才换行。
package sequence

// Direction 是时序图的横向阅读顺序。Mermaid 的时序图始终从左到右；
// 该字段的存在是为了让调用方能够对共享的图表模型做往返转换，
// 而 Render 除 LeftToRight 之外的取值一律拒绝。
type Direction string

const (
	// LeftToRight 是时序图唯一支持的方向。
	LeftToRight Direction = "LR"
	// RightToLeft 会被 Render 拒绝。
	RightToLeft Direction = "RL"
)

// ParticipantKind 是一个 participant（参与者）所绘制的形状。
type ParticipantKind int

const (
	// KindParticipant 绘制方框（mermaid 的默认形状）。
	KindParticipant ParticipantKind = iota
	// KindActor 绘制 "actor"（角色）的小人图形。
	KindActor
	// KindBoundary、KindControl、KindEntity、KindDatabase、KindCollections
	// 与 KindQueue 能被解析器接受（它们是合法的 mermaid 语法），但绘制时
	// 只是普通的 participant 方框。
	KindBoundary
	KindControl
	KindEntity
	KindDatabase
	KindCollections
	KindQueue
)

// Participant 是图中的一条生命线。
type Participant struct {
	// ID 是消息中引用的名字。
	ID string
	// Label 是方框内显示的文本；默认等于 ID，会被 "participant id as label"
	// 中的别名替换。
	Label string
	// Kind 选择该 participant 所绘制的形状。
	Kind ParticipantKind
	// Group 是该 participant 所属的分组，即 "box ... end" 语句给出的方框；
	// 没有时为 nil。
	Group *Group
	// Line 是声明在源码中的行号，从 1 开始（隐含声明时为 0）。
	Line int
	// Created 由 "create participant" 置位；此时方框绘制在发起创建的那条
	// 消息处。
	Created bool
	// Destroyed 由 "destroy" 置位；该消息之后生命线即终止。
	Destroyed bool

	// createOrder 与 destroyOrder 是 "create" 和 "destroy" 语句在条目流中的
	// 顺序，渲染器据此知道是哪条消息移动了方框。
	createOrder  int
	destroyOrder int
}

// Group 是 participant 分组：绘制为一串连续 participant 背后的带标签矩形
// （"box ... end"）。
type Group struct {
	// Label 是方框顶部可选的标题。
	Label string
	// Fill 是可选的背景色；为空时使用主题的 cluster 填充色。
	Fill string
	// Order 是 "box" 语句在条目流中的位置。
	Order int

	// parent 是方框嵌套时的外层分组。
	parent *Group
}

// ArrowKind 是消息的线型与箭头样式。
type ArrowKind int

const (
	// ArrowSolid 是 "->>"：实线，实心箭头。
	ArrowSolid ArrowKind = iota
	// ArrowDotted 是 "-->>"：虚线，实心箭头。
	ArrowDotted
	// ArrowSolidOpen 是 "->"：无箭头的实线，与 mermaid 的绘制方式一致。
	ArrowSolidOpen
	// ArrowDottedOpen 是 "-->"：无箭头的虚线。
	ArrowDottedOpen
	// ArrowSolidCross 是 "-x"：实线，叉形箭头。
	ArrowSolidCross
	// ArrowDottedCross 是 "--x"：虚线，叉形箭头。
	ArrowDottedCross
	// ArrowSolidPoint 是 "-)"：实线，实心点箭头。
	ArrowSolidPoint
	// ArrowDottedPoint 是 "--)"：虚线，实心点箭头。
	ArrowDottedPoint
	// ArrowBidirectional 是 "<<->>"：两端都有箭头，实线。
	ArrowBidirectional
	// ArrowBidirectionalDotted 是 "<<-->>"：两端都有箭头，虚线。
	ArrowBidirectionalDotted
)

// Dotted 报告该线型是否为虚线。
func (k ArrowKind) Dotted() bool {
	switch k {
	case ArrowDotted, ArrowDottedOpen, ArrowDottedCross, ArrowDottedPoint,
		ArrowBidirectionalDotted:
		return true
	}
	return false
}

// HasHead 报告线的箭头端是否带有标记。
func (k ArrowKind) HasHead() bool {
	switch k {
	case ArrowSolidOpen, ArrowDottedOpen:
		return false
	}
	return true
}

// Message 是两个 participant 之间的一条消息（信号）。
type Message struct {
	// From 与 To 是 participant 的 id。
	From string
	To   string
	// Text 是标签文本，其中的换行已按 mermaid 的规则归一化。
	Text string
	// Kind 选择线型与箭头样式。
	Kind ArrowKind
	// Activate 对应 mermaid 的 '+' 后缀：消息之后立即激活（activate）接收方。
	Activate bool
	// Deactivate 对应 mermaid 的 '-' 后缀：消息之后立即停用（deactivate）
	// 发送方。
	Deactivate bool
	// Wrap 强制标签按消息宽度换行（":wrap:"）。
	Wrap bool
	// Order 是在条目流中的位置；Line 是源码行号。
	Order int
	Line  int
}

func (m *Message) itemOrder() int { return m.Order }

// NotePlacement 是 Note 相对于其 participant 的位置。
type NotePlacement int

const (
	// NoteOver 把 Note 居中画在一个或两个 participant 上方。
	NoteOver NotePlacement = iota
	// NoteLeftOf 把 Note 放在某个 participant 的左侧。
	NoteLeftOf
	// NoteRightOf 把 Note 放在某个 participant 的右侧。
	NoteRightOf
)

// Note 是一条 "Note left of / right of / over" 注释。
type Note struct {
	Placement NotePlacement
	// Actors 保存一个 id；"over A,B" 时为两个。
	Actors []string
	Text   string
	// Wrap 强制按 Note 宽度换行（":wrap:"）。
	Wrap  bool
	Order int
	Line  int
}

func (n *Note) itemOrder() int { return n.Order }

// ActivationKind 表示 "activate"/"deactivate" 是开始还是结束一个激活条。
type ActivationKind int

const (
	// Activate 开始一个激活条。
	Activate ActivationKind = iota
	// Deactivate 结束该 participant 最内层的激活条。
	Deactivate
)

// Activation 是一条显式的 "activate X" / "deactivate X" 语句。
type Activation struct {
	Kind  ActivationKind
	Actor string
	Order int
	Line  int
}

func (a *Activation) itemOrder() int { return a.Order }

// Section 是 Block 内部的 "else"、"and" 或 "option" 分隔。
type Section struct {
	Label string
	Order int
	Line  int
}

func (s *Section) itemOrder() int { return s.Order }

// Numbering 是一条 "autonumber"（自动编号）语句，它可能出现多次，
// 也可以再次关闭编号。
type Numbering struct {
	// On 表示该语句之后编号是否开启。
	On bool
	// Start 与 Step 是起始编号与步长；语句未覆盖时 Start 为 0。
	Start float64
	Step  float64
	Order int
	Line  int
}

func (n *Numbering) itemOrder() int { return n.Order }

// BlockKind 是 Block 所绘制的控制结构。
type BlockKind int

const (
	// BlockLoop 是 "loop ... end"。
	BlockLoop BlockKind = iota
	// BlockAlt 是 "alt ... else ... end"。
	BlockAlt
	// BlockOpt 是 "opt ... end"。
	BlockOpt
	// BlockPar 是 "par ... and ... end"。
	BlockPar
	// BlockParOver 是 "par_over ... and ... end"：它的各个分支共用同一个 y 坐标。
	BlockParOver
	// BlockRect 是 "rect <color> ... end"，即带底色的背景。
	BlockRect
	// BlockCritical 是 "critical ... option ... end"，绘制效果同 alt。
	BlockCritical
	// BlockBreak 是 "break ... end"，绘制效果同 opt。
	BlockBreak
)

// Title 是 mermaid 在块标签框中打印的关键字。
func (k BlockKind) Title() string {
	switch k {
	case BlockLoop:
		return "loop"
	case BlockAlt, BlockCritical:
		return "alt"
	case BlockOpt:
		return "opt"
	case BlockPar, BlockParOver:
		return "par"
	case BlockBreak:
		return "break"
	}
	return ""
}

// Block 是一个控制结构：它拥有起始语句与其 "end" 之间的所有条目。
type Block struct {
	Kind BlockKind
	// Label 是关键字之后的文本（对 BlockRect 而言是颜色）。
	Label string
	// Fill 是 BlockRect 的背景色。
	Fill string
	// Items 是块内的语句，按源码顺序排列，其中也包含 Section。
	Items []Item
	// Sections 列出 "else"/"and"/"option" 这些分隔。
	Sections []*Section
	Order    int
	Line     int
}

func (b *Block) itemOrder() int { return b.Order }

// Item 是图表语句流中的一条：*Message、*Note、*Activation、*Numbering、
// *Section 或 *Block。渲染时按顺序遍历该流，因此块可以自然嵌套。
type Item interface {
	itemOrder() int
}

// Diagram 是一张解析完成的时序图。Participants、Messages、Notes 与 Blocks
// 是供检视用的扁平视图（包含嵌套的消息）；Items 则是 Render 遍历的有序
// 顶层语句流。
type Diagram struct {
	Direction    Direction
	Title        string
	Participants []*Participant
	Messages     []*Message
	Notes        []*Note
	Blocks       []*Block
	Groups       []*Group
	// Autonumber 报告源码中是否开启过编号；具体的 "autonumber" 语句位于
	// 条目流中。
	Autonumber bool
	// AutonumberStart 与 AutonumberStep 是最后见到的起始值与步长（默认均为 1）。
	AutonumberStart float64
	AutonumberStep  float64
	// Items 是按源码顺序排列的顶层语句流。
	Items []Item
}

// Participant 返回给定 id 的 participant，不存在时返回 nil。
func (d *Diagram) Participant(id string) *Participant {
	if d == nil {
		return nil
	}
	for _, p := range d.Participants {
		if p.ID == id {
			return p
		}
	}
	return nil
}

// index 把 participant 的 id 映射到它在 Participants 中的下标。
func (d *Diagram) index() map[string]int {
	out := make(map[string]int, len(d.Participants))
	for i, p := range d.Participants {
		out[p.ID] = i
	}
	return out
}
