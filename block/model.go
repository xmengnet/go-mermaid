package block

// Shape 是块的轮廓形状，对应上游 blockTypes.ts 的 BlockType 与
// blockDB.ts 的 typeStr2Type 映射。
type Shape string

const (
	// ShapeRect 是默认的矩形（上游 type 'na' / 'square'）。
	ShapeRect Shape = "rect"
	// ShapeRound 是圆角矩形（`id("label")`）。
	ShapeRound Shape = "round"
	// ShapeCircle 是圆（`id(("label"))`）。
	ShapeCircle Shape = "circle"
	// ShapeDoubleCircle 是双圆（`id((("label")))`）。
	ShapeDoubleCircle Shape = "double-circle"
	// ShapeDiamond 是菱形（`id{"label"}`）。
	ShapeDiamond Shape = "diamond"
	// ShapeHexagon 是六边形（`id{{"label"}}`）。
	ShapeHexagon Shape = "hexagon"
	// ShapeStadium 是胶囊形（`id(["label"])` 或 `id(-"label"-)`）。
	ShapeStadium Shape = "stadium"
	// ShapeSubroutine 是双竖线矩形（`id[["label"]]`）。
	ShapeSubroutine Shape = "subroutine"
	// ShapeCylinder 是圆柱（`id[("label")]`）。
	ShapeCylinder Shape = "cylinder"
	// ShapeLeanRight 是右倾平行四边形（`id[//"label"/]`）。
	ShapeLeanRight Shape = "lean-right"
	// ShapeLeanLeft 是左倾平行四边形（`id[\\"label"\]`）。
	ShapeLeanLeft Shape = "lean-left"
	// ShapeTrapezoid 是上窄下宽的梯形（`id[/"label"\]`）。
	ShapeTrapezoid Shape = "trapezoid"
	// ShapeInvTrapezoid 是上宽下窄的倒梯形（`id[\"label"/]`）。
	ShapeInvTrapezoid Shape = "inv-trapezoid"
	// ShapeRectLeftInvArrow 是左侧带箭头的矩形（`id>"label"]`）。
	ShapeRectLeftInvArrow Shape = "rect-left-inv-arrow"
	// ShapeBlockArrow 是块箭头（`id<["label"](right)`）。
	ShapeBlockArrow Shape = "block-arrow"
	// ShapeComposite 是复合块（`block:id ... end`）。
	ShapeComposite Shape = "composite"
	// ShapeSpace 是占位空格（`space` / `space:N`），不绘制。
	ShapeSpace Shape = "space"
)

// Config 承载本包实现的 mermaid BlockDiagramConfig 子集。
// 零值表示使用 mermaid 的默认值；其余配置项未建模。
type Config struct {
	// Padding 是网格中相邻块之间、块与容器边框之间的留白，
	// 对应上游 block.padding，默认 8。
	Padding float64
}

// defaultPadding 是上游 block.padding 的默认值。
const defaultPadding = 8.0

// normalized 返回补齐默认值后的配置。
func (c Config) normalized() Config {
	if c.Padding <= 0 {
		c.Padding = defaultPadding
	}
	return c
}

// Block 是块图中的一个块：叶子块（矩形、圆、菱形等）或复合块
// （`block:id ... end` 的容器）。布局结果写回 X/Y/W/H。
type Block struct {
	// ID 是块的标识；复合块可以显式命名（`block:ID`），也可以由
	// 解析器生成（匿名 `block ... end`）。
	ID string
	// Label 是块内显示的文本；未写标签时默认等于 ID（复合块为空）。
	Label string
	// Shape 是轮廓形状。
	Shape Shape
	// WidthInColumns 是块横跨的列数（`id:2`），默认 1。
	WidthInColumns int
	// Columns 是复合块内部的列数；-1 表示自动（所有子块排成一行）。
	Columns int
	// Children 是复合块的子块，按声明顺序排列。
	Children []*Block
	// Classes 是 `class` 语句施加的样式类名。
	Classes []string
	// Styles 是合并后的样式属性（classDef 与 style 语句），
	// 键为 CSS 属性名（fill、stroke、color 等）。
	Styles map[string]string
	// Directions 是块箭头的朝向（right/left/up/down/x/y）。
	Directions []string
	// ColorIndex 是复合块在调色板中的槽位，-1 表示不取色。
	ColorIndex int

	// X/Y 是布局后的块中心坐标，W/H 是块尺寸。
	X, Y, W, H float64
	// Lines 是折行后的标签文本，FontSize 是最终字号，由渲染器填入。
	Lines    []string
	FontSize float64
	// headerH 是复合块为左上角标题预留的顶部高度，由渲染器测量时填入。
	headerH float64
}

// wic 返回块横跨的列数，至少为 1。
func (b *Block) wic() int {
	if b.WidthInColumns <= 0 {
		return 1
	}
	return b.WidthInColumns
}

// Edge 是块之间的一条连接（`A --> B`）。
type Edge struct {
	// ID 由源与目标拼成，仅用于调试。
	ID string
	// From/To 是源块与目标块的 ID。
	From string
	To   string
	// Label 是连线上的文字（`A -- "text" --> B`）。
	Label string
	// Thickness 取 "normal" 或 "thick"（`==`）。
	Thickness string
	// Pattern 取 "solid" 或 "dotted"（`-.`）。
	Pattern string
	// StartMarker/EndMarker 取 ""、"arrow"、"circle"、"cross"。
	StartMarker string
	EndMarker   string
}

// Diagram 是一张解析完成的块图。
type Diagram struct {
	// Title 是图表标题（front-matter 或 `title` 语句）。
	Title string
	// AccTitle/AccDescr 是无障碍标题与描述。
	AccTitle string
	AccDescr string
	// Root 是根复合块，其 Children 是顶层块。
	Root *Block
	// Edges 是全部连线，按声明顺序排列。
	Edges []*Edge
	// Classes 是 `classDef` 定义的样式类：类名 → 属性表。
	Classes map[string]map[string]string
	// Config 是布局配置。
	Config Config

	// byID 是 ID → 块的索引，解析与渲染时用于连线端点查找。
	byID map[string]*Block
}

// index 重建 ID → 块的索引。
func (d *Diagram) index() {
	d.byID = make(map[string]*Block, 16)
	var walk func(*Block)
	walk = func(b *Block) {
		if b == nil {
			return
		}
		d.byID[b.ID] = b
		for _, c := range b.Children {
			walk(c)
		}
	}
	walk(d.Root)
}
