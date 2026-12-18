package quadrant

// Point 是象限图里的一个数据点，对应上游 quadrantBuilder 的
// QuadrantPointInputType。
type Point struct {
	// Label 是点旁边的文字（`Point A: [0.3, 0.6]` 里的 `Point A`）。
	Label string
	// X 与 Y 是 0..1 的归一化坐标，渲染时映射到象限方框内。
	X float64
	Y float64
	// Class 是 `:::class` 引用的样式类名，为空表示没有类。
	Class string
	// Styles 是点后面直接写的样式（`radius: 12, color: #f00`），
	// 优先级高于 Class 引用的类样式。
	Styles map[string]string
}

// ClassDef 是一条 `classDef` 声明，保存一组点样式。
type ClassDef struct {
	// Styles 的键是 radius、color、stroke-color、stroke-width 之一。
	Styles map[string]string
}

// Config 承载本包实现的 mermaid QuadrantChartConfig 子集。
// 零值表示使用 mermaid 的默认值；其余配置项未建模。
type Config struct {
	// ChartWidth 与 ChartHeight 是画布尺寸，默认 500×500。
	ChartWidth  float64
	ChartHeight float64

	// TitleFontSize 与 TitlePadding 控制标题字号与上下留白，默认 20 / 10。
	TitleFontSize float64
	TitlePadding  float64

	// QuadrantPadding 是象限方框外侧的留白，默认 5。
	QuadrantPadding float64

	// XAxisLabelPadding / YAxisLabelPadding 是轴标签与方框的间距，默认 5。
	XAxisLabelPadding float64
	YAxisLabelPadding float64
	// XAxisLabelFontSize / YAxisLabelFontSize 是轴标签字号，默认 16。
	XAxisLabelFontSize float64
	YAxisLabelFontSize float64

	// QuadrantLabelFontSize 是象限标题字号，默认 16。
	QuadrantLabelFontSize float64
	// QuadrantTextTopPadding 是有点时象限标题距象限顶边的距离，默认 5。
	QuadrantTextTopPadding float64

	// PointTextPadding 是点标签与点的间距，默认 5。
	PointTextPadding float64
	// PointLabelFontSize 是点标签字号，默认 12。
	PointLabelFontSize float64
	// PointRadius 是点的默认半径，默认 5。
	PointRadius float64

	// XAxisPosition 取 "top" 或 "bottom"，默认 "top"；图中有数据点时
	// 上游强制把 x 轴标签放到下方，本包同样如此。
	XAxisPosition string
	// YAxisPosition 取 "left" 或 "right"，默认 "left"。
	YAxisPosition string

	// InternalBorderWidth / ExternalBorderWidth 是内部分割线与外框的
	// 线宽，默认 1 / 2。
	InternalBorderWidth float64
	ExternalBorderWidth float64
}

// withDefaults 把零值字段填成 mermaid 的默认值。
func (c Config) withDefaults() Config {
	set := func(v *float64, def float64) {
		if *v <= 0 {
			*v = def
		}
	}
	set(&c.ChartWidth, defaultChartSize)
	set(&c.ChartHeight, defaultChartSize)
	set(&c.TitleFontSize, 20)
	set(&c.TitlePadding, 10)
	set(&c.QuadrantPadding, 5)
	set(&c.XAxisLabelPadding, 5)
	set(&c.YAxisLabelPadding, 5)
	set(&c.XAxisLabelFontSize, 16)
	set(&c.YAxisLabelFontSize, 16)
	set(&c.QuadrantLabelFontSize, 16)
	set(&c.QuadrantTextTopPadding, 5)
	set(&c.PointTextPadding, 5)
	set(&c.PointLabelFontSize, 12)
	set(&c.PointRadius, 5)
	set(&c.InternalBorderWidth, 1)
	set(&c.ExternalBorderWidth, 2)
	if c.XAxisPosition != "bottom" {
		c.XAxisPosition = "top"
	}
	if c.YAxisPosition != "right" {
		c.YAxisPosition = "left"
	}
	return c
}

// Diagram 是一张解析后的 quadrantChart 图。
type Diagram struct {
	Title    string
	AccTitle string
	AccDescr string

	// XAxisLeft / XAxisRight 是 `x-axis <left> --> <right>` 的两端标签。
	XAxisLeft  string
	XAxisRight string
	// YAxisBottom / YAxisTop 是 `y-axis <bottom> --> <top>` 的两端标签。
	YAxisBottom string
	YAxisTop    string

	// Quadrants 依次保存 quadrant-1..quadrant-4 的标题：
	// 1 右上、2 左上、3 左下、4 右下。
	Quadrants [4]string

	// Points 按声明顺序保存数据点。
	Points []*Point
	// Classes 是 classDef 定义的样式类。
	Classes map[string]*ClassDef

	Config Config
}
