package timeline

// Direction 是 timeline 的排列方向，与上游 timeline.jison 的 `LR`/`TD` 对齐。
type Direction string

const (
	// LR 表示从左到右排列，是默认方向。
	LR Direction = "LR"
	// TD 表示自上而下排列。本包会解析并保存该方向，但垂直布局尚未移植，
	// 渲染时仍然按横向时间轴绘制（见 doc.go）。
	TD Direction = "TD"
)

// Config 承载本包实现的 mermaid TimelineDiagramConfig 子集。
// 零值表示使用 mermaid 的默认行为；其余配置项未建模。
type Config struct {
	// DisableMulticolor 为 true 时，没有 section 的图里所有 period 与
	// event 共用 Palette 的第一个颜色。图中有 section 时，每个 section
	// 仍按声明顺序取色，与上游 timelineRenderer.ts 的行为一致。
	DisableMulticolor bool

	// Padding 是图表四周的留白（像素）。0 表示使用 mermaid 默认的 50。
	Padding float64
}

// Task 是一个 period（时间点）以及挂在它上面的事件列表。
// 它对应上游 timelineDb 里的 rawTask / task 结构。
type Task struct {
	// Period 是 period 标签文本，对应 jison 的 period token。
	Period string
	// Section 是所属 section 的名字；在第一个 section 声明之前为空字符串。
	Section string
	// SectionIndex 是所属 section 在 Diagram.Sections 中的下标；
	// 在第一个 section 声明之前为 -1。
	SectionIndex int
	// Events 是 period 上的事件文本，按声明顺序保存；
	// 文本中的 `<br/>` 保留原样，由渲染器负责折行。
	Events []string
}

// Diagram 是一张解析后的 timeline 图。
type Diagram struct {
	Title    string
	AccTitle string
	AccDescr string

	// Direction 来自 `timeline LR` / `timeline TD`，默认为 LR。
	Direction Direction

	// Sections 按声明顺序保存 section 名；重复声明会保留两次，
	// 与上游 timelineDb.addSection 一致。
	Sections []string
	// Tasks 按声明顺序保存 period。
	Tasks []*Task

	// Config 对应 mermaid 的 timeline 图配置。
	Config Config
}
