package xychart

import "math"

// Orientation 是图表的绘图方向，对应上游 `chartOrientation` 配置
// 以及 `xychart-beta horizontal` 头部标记。
type Orientation string

const (
	// Vertical 是默认的纵向图表：x 轴在底部，y 轴在左侧。
	Vertical Orientation = "vertical"
	// Horizontal 是横向图表：x 轴在左侧，y 轴在顶部。
	Horizontal Orientation = "horizontal"
)

// AxisType 是坐标轴的数据类型。
type AxisType string

const (
	// AxisBand 是分类轴（band）：刻度来自显式声明的类别列表。
	AxisBand AxisType = "band"
	// AxisLinear 是数值轴（linear）：刻度由 min..max 区间按 d3 规则生成。
	AxisLinear AxisType = "linear"
)

// PlotType 是数据序列的绘制方式。
type PlotType string

const (
	// PlotBar 是柱状序列，对应 `bar [..]`。
	PlotBar PlotType = "bar"
	// PlotLine 是折线序列，对应 `line [..]`。
	PlotLine PlotType = "line"
)

// Axis 描述一条坐标轴。
type Axis struct {
	// Type 是轴类型。x 轴可以是 band 或 linear；y 轴始终是 linear。
	Type AxisType
	// Title 是轴标题（`x-axis "标题"` 中的文本），为空表示不显示。
	Title string
	// Categories 是 band 轴的类别列表，按声明顺序保存。
	Categories []string
	// Min 与 Max 是 linear 轴的取值范围（`min --> max`）。
	// 二者可以相等（退化区间），y 轴也可以由数据自动推导。
	Min float64
	Max float64
}

// Plot 是一条已解析的数据序列。
//
// Values 与上游 xychartDb 的 plotData 对齐：band 轴下按类别顺序存放
// 数值（超过类别数量的部分在解析时已被截断），linear 轴下按输入顺序
// 存放，渲染器再把第 i 个值映射到 x 轴上等分的位置。
type Plot struct {
	// Type 是 bar 或 line。
	Type PlotType
	// Title 是图例标题；为空表示该序列不出现在图例中。
	Title string
	// Values 是数值序列。
	Values []float64
	// Labels 只对 line 序列有效：每个数据点可选的行内标签
	// （`line [1 "a", 2 "b"]`）。没有标签时为 nil。
	Labels []string
	// Index 是序列的声明序号（从 0 开始），决定它在调色板中的颜色。
	Index int
}

// AxisConfig 承载上游 XYChartAxisConfig 的配置项。
//
// 上游默认值均为“显示”，为零值可用的 Go 习惯，这里用 Hide* 反转表达：
// HideLabel 对应 `showLabel: false`，HideTitle 对应 `showTitle: false`，
// HideTick 对应 `showTick: false`，HideAxisLine 对应 `showAxisLine: false`。
type AxisConfig struct {
	// HideLabel 为 true 时隐藏刻度文字。
	HideLabel bool
	// LabelFontSize 是刻度文字字号，默认 14。
	LabelFontSize float64
	// LabelPadding 是刻度文字与轴线的间距，默认 5。
	LabelPadding float64
	// HideTitle 为 true 时隐藏轴标题。
	HideTitle bool
	// TitleFontSize 是轴标题字号，默认 16。
	TitleFontSize float64
	// TitlePadding 是轴标题与刻度文字的间距，默认 5。
	TitlePadding float64
	// HideTick 为 true 时隐藏刻度线。
	HideTick bool
	// TickLength 是刻度线长度，默认 5。
	TickLength float64
	// TickWidth 是刻度线宽度，默认 2。
	TickWidth float64
	// HideAxisLine 为 true 时隐藏轴线。
	HideAxisLine bool
	// AxisLineWidth 是轴线宽度，默认 2。
	AxisLineWidth float64
	// LabelRotation 是底部 x 轴刻度文字的旋转角度（度，-90..90），
	// 默认 0。超出范围的取值按 0 处理，与上游 baseAxis 一致。
	LabelRotation float64
}

// Config 承载上游 XYChartConfig 中本包实现的配置子集。
//
// 数值字段的零值表示「使用 mermaid 的默认值」（见各字段注释）；
// HideTitle / HideLegend 用反转布尔表达默认值为 true 的上游开关
// （`showTitle: false` / `showLegend: false`）。
type Config struct {
	// Width 是图表宽度，默认 700。
	Width float64
	// Height 是图表高度，默认 500。
	Height float64
	// TitleFontSize 是图表标题字号，默认 20。
	TitleFontSize float64
	// TitlePadding 是图表标题的上下留白，默认 10。
	TitlePadding float64
	// HideTitle 为 true 时不显示图表标题（上游 showTitle: false）。
	HideTitle bool
	// HideLegend 为 true 时不显示图例（上游 showLegend: false）。
	HideLegend bool
	// LegendFontSize 是图例文字字号，默认 14。
	LegendFontSize float64
	// LegendPadding 是图例四周的内边距，默认 10。
	LegendPadding float64
	// ShowDataLabel 为 true 时在柱子内（或外）显示对应数值，默认 false。
	ShowDataLabel bool
	// ShowDataLabelOutsideBar 为 true 时把数值标签放到柱子外侧，默认 false。
	ShowDataLabelOutsideBar bool
	// XAxis 是 x 轴配置。
	XAxis AxisConfig
	// YAxis 是 y 轴配置。
	YAxis AxisConfig
	// ChartOrientation 是绘图方向，默认 Vertical。
	// 解析器在遇到 `xychart-beta horizontal` 时会把它设为 Horizontal。
	ChartOrientation Orientation
	// PlotReservedSpacePercent 是绘图区至少保留的百分比，默认 50，
	// 有效范围 30..100（超出按边界裁剪）。
	PlotReservedSpacePercent float64
}

// Diagram 是一张已解析的 xychart 图。
type Diagram struct {
	Title    string
	AccTitle string
	AccDescr string

	// XAxis 与 YAxis 是解析后的坐标轴。
	XAxis Axis
	YAxis Axis
	// Plots 是按声明顺序保存的数据序列。
	Plots []Plot
	// Config 对应该图的配置。
	Config Config
}

// 上游 mermaid 的 xyChart 配置默认值。
const (
	defaultWidth                    = 700.0
	defaultHeight                   = 500.0
	defaultTitleFontSize            = 20.0
	defaultTitlePadding             = 10.0
	defaultLegendFontSize           = 14.0
	defaultLegendPadding            = 10.0
	defaultPlotReservedSpacePercent = 50.0
	minPlotReservedSpacePercent     = 30.0

	defaultLabelFontSize  = 14.0
	defaultLabelPadding   = 5.0
	defaultAxisTitleSize  = 16.0
	defaultAxisTitlePad   = 5.0
	defaultTickLength     = 5.0
	defaultTickWidth      = 2.0
	defaultAxisLineWidth  = 2.0
	barPaddingPercent     = 0.05
	barWidthToTickRatio   = 0.7
	maxOuterPaddingFactor = 0.2
)

// normalized 返回补齐默认值后的配置。
func (c Config) normalized() Config {
	if c.Width <= 0 {
		c.Width = defaultWidth
	}
	if c.Height <= 0 {
		c.Height = defaultHeight
	}
	if c.TitleFontSize <= 0 {
		c.TitleFontSize = defaultTitleFontSize
	}
	if c.TitlePadding <= 0 {
		c.TitlePadding = defaultTitlePadding
	}
	if c.LegendFontSize <= 0 {
		c.LegendFontSize = defaultLegendFontSize
	}
	if c.LegendPadding <= 0 {
		c.LegendPadding = defaultLegendPadding
	}
	if c.PlotReservedSpacePercent <= 0 {
		c.PlotReservedSpacePercent = defaultPlotReservedSpacePercent
	}
	if c.PlotReservedSpacePercent < minPlotReservedSpacePercent {
		c.PlotReservedSpacePercent = minPlotReservedSpacePercent
	}
	if c.PlotReservedSpacePercent > 100 {
		c.PlotReservedSpacePercent = 100
	}
	if c.ChartOrientation != Horizontal {
		c.ChartOrientation = Vertical
	}
	c.XAxis = c.XAxis.normalized()
	c.YAxis = c.YAxis.normalized()
	return c
}

// normalized 返回补齐默认值后的轴配置。
func (a AxisConfig) normalized() AxisConfig {
	if a.LabelFontSize <= 0 {
		a.LabelFontSize = defaultLabelFontSize
	}
	if a.LabelPadding <= 0 {
		a.LabelPadding = defaultLabelPadding
	}
	if a.TitleFontSize <= 0 {
		a.TitleFontSize = defaultAxisTitleSize
	}
	if a.TitlePadding <= 0 {
		a.TitlePadding = defaultAxisTitlePad
	}
	if a.TickLength <= 0 {
		a.TickLength = defaultTickLength
	}
	if a.TickWidth <= 0 {
		a.TickWidth = defaultTickWidth
	}
	if a.AxisLineWidth <= 0 {
		a.AxisLineWidth = defaultAxisLineWidth
	}
	if math.IsNaN(a.LabelRotation) || a.LabelRotation < -90 || a.LabelRotation > 90 {
		a.LabelRotation = 0
	}
	return a
}
