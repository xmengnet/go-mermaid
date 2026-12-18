package radar

import "fmt"

// 上游 mermaid 的 radar 配置默认值
// （packages/mermaid/src/schemas/config.schema.yaml 的 RadarDiagramConfig）。
const (
	defaultWidth           = 600.0
	defaultHeight          = 600.0
	defaultMargin          = 50.0
	defaultAxisScaleFactor = 1.0
	defaultAxisLabelFactor = 1.05
	defaultCurveTension    = 0.17
	defaultTicks           = 5
	// maxTicks 是上游 db.ts 的 MAX_TICKS：再多的圆环会让图不可读，
	// 同时也是防 DoS 的上限。
	maxTicks = 32

	// 以下字号与线宽取自上游 themes/theme-default.js 的 radar 段。
	axisLabelFontSize     = 12.0
	legendFontSize        = 12.0
	legendBoxSize         = 12.0
	legendLineHeight      = 20.0
	axisLabelPad          = 4.0
	axisStrokeWidth       = 2.0
	curveStrokeWidth      = 2.0
	graticuleStrokeWidth  = 1.0
	curveOpacity          = 0.5
	graticuleOpacity      = 0.3
	titleFontSize         = 16.0
	legendTextOffsetX     = 16.0
	baselineHangingFactor = 0.8
	baselineCentralFactor = 0.36
)

// Config 承载本包实现的 mermaid RadarDiagramConfig 子集。
// 零值表示使用 mermaid 的默认值；其余配置项未建模。
type Config struct {
	// Width 与 Height 是雷达图本体的尺寸（不含外边距），默认 600×600。
	Width  float64
	Height float64

	// MarginTop/MarginRight/MarginBottom/MarginLeft 是四周留白，默认 50。
	// 零值表示使用默认值，因此无法表达「恰好 0 留白」；需要贴边时
	// 请给一个很小的正数。
	MarginTop    float64
	MarginRight  float64
	MarginBottom float64
	MarginLeft   float64

	// AxisScaleFactor 缩放轴线长度，默认 1。
	AxisScaleFactor float64
	// AxisLabelFactor 缩放轴标签到圆心的距离，默认 1.05。
	AxisLabelFactor float64
	// CurveTension 是 Catmull-Rom 转三次贝塞尔的张力，默认 0.17。
	// 零值表示使用默认值，因此无法表达「张力恰好 0」（那等价于
	// graticule polygon 的折线画法）。
	CurveTension float64
}

// normalized 返回补齐默认值后的配置。
func (c Config) normalized() Config {
	if c.Width <= 0 {
		c.Width = defaultWidth
	}
	if c.Height <= 0 {
		c.Height = defaultHeight
	}
	if c.MarginTop <= 0 {
		c.MarginTop = defaultMargin
	}
	if c.MarginRight <= 0 {
		c.MarginRight = defaultMargin
	}
	if c.MarginBottom <= 0 {
		c.MarginBottom = defaultMargin
	}
	if c.MarginLeft <= 0 {
		c.MarginLeft = defaultMargin
	}
	if c.AxisScaleFactor <= 0 {
		c.AxisScaleFactor = defaultAxisScaleFactor
	}
	if c.AxisLabelFactor <= 0 {
		c.AxisLabelFactor = defaultAxisLabelFactor
	}
	if c.CurveTension <= 0 || c.CurveTension > 1 {
		c.CurveTension = defaultCurveTension
	}
	return c
}

// Axis 是雷达图的一条轴。
type Axis struct {
	// Name 是轴 ID（`axis A["标签"]` 里的 A）。
	Name string
	// Label 是显示文本，缺省时等于 Name。
	Label string
}

// Curve 是一条数据曲线。
type Curve struct {
	// Name 是曲线 ID（`curve c1["标签"]{...}` 里的 c1）。
	Name string
	// Label 是图例文本，缺省时等于 Name。
	Label string
	// Entries 按轴顺序保存数值；用 `axis: value` 写法时解析器会按轴
	// 顺序重排。
	Entries []float64
}

// Options 是图内 `showLegend` / `ticks` / `max` / `min` / `graticule`
// 语句解析出来的选项。
type Options struct {
	// HideLegend 为 true 时隐藏图例，对应上游 showLegend: false
	// （上游默认显示图例，因此这里用反向布尔量表达零值默认）。
	HideLegend bool
	// Ticks 是同心圆环（或多边形环）的数量，默认 5，上限 32。
	Ticks int
	// Max 是刻度上界；HasMax 为 false 时按数据自动取最大值
	// （上游 max: null）。
	Max    float64
	HasMax bool
	// Min 是刻度下界，默认 0。
	Min float64
	// Graticule 取 "circle"（默认）或 "polygon"。
	Graticule string
}

// normalized 返回补齐默认值后的选项。
func (o Options) normalized() Options {
	if o.Ticks <= 0 {
		o.Ticks = defaultTicks
	}
	if o.Ticks > maxTicks {
		o.Ticks = maxTicks
	}
	if o.Graticule != "polygon" {
		o.Graticule = "circle"
	}
	return o
}

// Diagram 是一张已解析的 radar 图。
type Diagram struct {
	Title    string
	AccTitle string
	AccDescr string

	// Config 是解析时生效的配置（已补齐默认值）。
	Config Config
	// Options 是图内语句给出的选项（已补齐默认值）。
	Options Options

	Axes   []Axis
	Curves []Curve
}

// ParseError 是带 1 起始行号的 radar 语法错误。
type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("radar: line %d: %s", e.Line, e.Msg)
	}
	return "radar: " + e.Msg
}
