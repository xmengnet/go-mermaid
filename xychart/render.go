package xychart

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// 布局与绘制常量，口径与上游 chartBuilder 一致。
const (
	// textHeightFactor 把字号换算成文字包围盒高度。上游用真实 bbox，
	// 这里按 1.2em 估算，与常见无衬线字体的行高一致。
	textHeightFactor = 1.2
	// baselineMiddle 是 dominant-baseline: middle 对应的基线偏移（em）。
	baselineMiddle = 0.36
	// baselineTop 是 dominant-baseline: text-before-edge 对应的基线偏移（em）。
	baselineTop = 0.8
	// lineStrokeWidth 是折线与图例折线标记的线宽。
	lineStrokeWidth = 2.0
	// pointLabelFontSize 是折线数据点标签的字号。
	pointLabelFontSize = 12.0
	// pointLabelOffset 是折线数据点标签相对数据点的偏移。
	pointLabelOffset = 10.0
	// dataPointRadius 是折线数据点圆点的半径。
	dataPointRadius = 2.5
	// dataLabelOffset 是柱状数值标签相对柱顶的偏移。
	dataLabelOffset = 10.0
	// dataLabelRightMargin 是横向柱状数值标签的右侧留白。
	dataLabelRightMargin = 10.0
	// dataLabelCharWidthFactor 是数值标签字符宽度的估算系数。
	dataLabelCharWidthFactor = 0.7
	// gridStrokeWidth 是网格线的线宽。
	gridStrokeWidth = 1.0
	// maxTickIndex 与 maxTickCount 是刻度生成的防御性上限：极端量级下
	// start/step 会溢出 int，或产生海量刻度。
	maxTickIndex = 1e9
	maxTickCount = 10000
)

// rect 是图表坐标系里的一个矩形。
type rect struct{ x, y, w, h float64 }

// axisPos 是坐标轴在画布上的摆放位置。
type axisPos int

const (
	posLeft axisPos = iota
	posBottom
	posTop
)

// axis 是一条坐标轴的布局与绘制状态，对应上游 BaseAxis 及其子类。
type axis struct {
	cfg      AxisConfig
	typ      AxisType
	title    string
	cats     []string
	domLo    float64
	domHi    float64
	pos      axisPos
	rect     rect
	rangeLo  float64
	rangeHi  float64
	outerPad float64

	showTitle, showLabel, showTick, showAxisLine bool
	titleTextHeight                              float64
	rotationRad                                  float64

	family     string
	labelColor string
	titleColor string
	tickColor  string
	lineColor  string
}

// setRange 设置坐标轴在画布上的取值范围。左/右轴沿 y 方向铺开，
// 上/下轴沿 x 方向铺开，与上游 setRange 一致。
func (a *axis) setRange(lo, hi float64) {
	a.rangeLo, a.rangeHi = lo, hi
	if a.pos == posLeft {
		a.rect.h = hi - lo
	} else {
		a.rect.w = hi - lo
	}
}

// getRange 返回扣掉两端 outerPadding 之后的实际取值范围。
func (a *axis) getRange() (float64, float64) {
	return a.rangeLo + a.outerPad, a.rangeHi - a.outerPad
}

// tickValues 返回刻度文字，band 轴是类别列表，linear 轴按 d3 规则生成。
func (a *axis) tickValues() []string {
	if a.typ == AxisBand {
		return a.cats
	}
	ticks := d3Ticks(a.domLo, a.domHi, 10)
	out := make([]string, len(ticks))
	for i, v := range ticks {
		out[i] = formatNumber(v)
	}
	return out
}

// tickNumbers 返回 linear 轴的刻度数值；band 轴返回 nil。
func (a *axis) tickNumbers() []float64 {
	if a.typ == AxisBand {
		return nil
	}
	return d3Ticks(a.domLo, a.domHi, 10)
}

// scaleBand 把类别序号映射到画布坐标。等价于 d3 scaleBand 在
// paddingInner=1、paddingOuter=0、align=0.5 时的取值：首尾类别分别
// 落在取值范围的两端，只有一个类别时居中。
func (a *axis) scaleBand(idx int) float64 {
	lo, hi := a.getRange()
	n := len(a.cats)
	switch {
	case n == 0:
		return lo
	case n == 1:
		return (lo + hi) / 2
	}
	step := (hi - lo) / float64(n-1)
	return lo + step*float64(idx)
}

// scaleLinear 把数值映射到画布坐标。左轴（y 轴）的 domain 反向，
// 使最大值落在顶部，与上游 LinearAxis.recalculateScale 一致。
func (a *axis) scaleLinear(v float64) float64 {
	lo, hi := a.getRange()
	dlo, dhi := a.domLo, a.domHi
	if a.pos == posLeft {
		dlo, dhi = a.domHi, a.domLo
	}
	if dhi == dlo {
		return (lo + hi) / 2
	}
	return lo + (v-dlo)/(dhi-dlo)*(hi-lo)
}

// tickDistance 是相邻刻度之间的平均距离。
func (a *axis) tickDistance() float64 {
	n := len(a.tickValues())
	if n == 0 {
		return 0
	}
	lo, hi := a.getRange()
	return math.Abs(lo-hi) / float64(n)
}

// textDimension 返回一组文字在给定字号下的最大宽度与包围盒高度。
func (a *axis) textDimension(strs []string, size float64) (float64, float64) {
	if len(strs) == 0 {
		return 0, 0
	}
	w := 0.0
	for _, s := range strs {
		if m := text.Measure(s, text.Style{Family: a.family, Size: size}); m > w {
			w = m
		}
	}
	return w, size * textHeightFactor
}

// labelDimension 返回刻度文字的最大宽度与高度。
func (a *axis) labelDimension() (float64, float64) {
	return a.textDimension(a.tickValues(), a.cfg.LabelFontSize)
}

// offsetByRotation 是刻度文字旋转后在某个方向上的半宽/半高补偿，
// 与上游 calculateOffsetByRotation 一致。
func (a *axis) offsetByRotation(ref string) float64 {
	if a.rotationRad == 0 {
		return 0
	}
	lw, lh := a.labelDimension()
	if ref == "width" {
		return math.Sin(a.rotationRad) * lw / 2
	}
	return math.Sin(a.rotationRad) * lh / 2
}

// recalculateOuterPaddingToDrawBar 在存在柱状序列时把两端留白撑到
// 半个柱宽，避免首尾柱子被裁掉，与上游同名方法一致。
func (a *axis) recalculateOuterPaddingToDrawBar() {
	if barWidthToTickRatio*a.tickDistance() > a.outerPad*2 {
		a.outerPad = math.Floor(barWidthToTickRatio * a.tickDistance() / 2)
	}
}

// calculateSpace 计算坐标轴占用的空间，返回消耗的宽高。
func (a *axis) calculateSpace(availW, availH float64) (float64, float64) {
	if a.pos == posLeft {
		a.calculateSpaceVertical(availW, availH)
	} else {
		a.calculateSpaceHorizontal(availW, availH)
	}
	return a.rect.w, a.rect.h
}

// calculateSpaceVertical 计算竖排坐标轴（左轴）占用的宽度。
func (a *axis) calculateSpaceVertical(availW, availH float64) {
	w := availW
	if !a.cfg.HideAxisLine && w > a.cfg.AxisLineWidth {
		w -= a.cfg.AxisLineWidth
		a.showAxisLine = true
	}
	if !a.cfg.HideLabel {
		lw, lh := a.labelDimension()
		a.outerPad = math.Min(lh/2, maxOuterPaddingFactor*availH)
		widthRequired := lw + a.cfg.LabelPadding*2
		if widthRequired <= w {
			w -= widthRequired
			a.showLabel = true
		}
	}
	if !a.cfg.HideTick && w >= a.cfg.TickLength {
		a.showTick = true
		w -= a.cfg.TickLength
	}
	if !a.cfg.HideTitle && a.title != "" {
		_, th := a.textDimension([]string{a.title}, a.cfg.TitleFontSize)
		widthRequired := th + a.cfg.TitlePadding*2
		a.titleTextHeight = th
		if widthRequired <= w {
			w -= widthRequired
			a.showTitle = true
		}
	}
	a.rect.w = availW - w
	a.rect.h = availH
}

// calculateSpaceHorizontal 计算横排坐标轴（下轴 / 上轴）占用的高度。
func (a *axis) calculateSpaceHorizontal(availW, availH float64) {
	h := availH
	if !a.cfg.HideAxisLine && h > a.cfg.AxisLineWidth {
		h -= a.cfg.AxisLineWidth
		a.showAxisLine = true
	}
	if !a.cfg.HideLabel {
		lw, lh := a.labelDimension()
		a.outerPad = math.Min(lw/2, maxOuterPaddingFactor*availW)
		heightRequired := lh
		if a.pos == posBottom && a.rotationRad != 0 {
			heightRequired = math.Max(heightRequired,
				math.Abs(math.Sin(a.rotationRad)*lw)+math.Abs(math.Cos(a.rotationRad)*lh))
		}
		heightRequired += a.cfg.LabelPadding * 2
		if heightRequired <= h {
			h -= heightRequired
			a.showLabel = true
		}
	}
	if !a.cfg.HideTick && h >= a.cfg.TickLength {
		a.showTick = true
		h -= a.cfg.TickLength
	}
	if !a.cfg.HideTitle && a.title != "" {
		_, th := a.textDimension([]string{a.title}, a.cfg.TitleFontSize)
		heightRequired := th + a.cfg.TitlePadding*2
		a.titleTextHeight = th
		if heightRequired <= h {
			h -= heightRequired
			a.showTitle = true
		}
	}
	a.rect.w = availW
	a.rect.h = availH - h
}

// chartTitle 是图表标题组件，对应上游 ChartTitle。
type chartTitle struct {
	show       bool
	text       string
	rect       rect
	titleWidth float64
	fontSize   float64
	padding    float64
	family     string
	color      string
}

// calculateSpace 计算标题占用的空间。
func (t *chartTitle) calculateSpace(availW, availH float64) (float64, float64) {
	tw := text.Measure(t.text, text.Style{Family: t.family, Size: t.fontSize})
	th := t.fontSize * textHeightFactor
	widthRequired := math.Max(tw, availW)
	heightRequired := th + 2*t.padding
	if heightRequired <= availH && t.text != "" {
		t.rect.w = widthRequired
		t.rect.h = heightRequired
		t.titleWidth = tw
		t.show = true
	}
	return t.rect.w, t.rect.h
}

// alignTo 把标题居中在 [start, end] 区间上，并夹在画布内。
func (t *chartTitle) alignTo(start, end, chartWidth float64) {
	halfWidth := math.Min(t.titleWidth, chartWidth) / 2
	center := (start + end) / 2
	if center < halfWidth {
		center = halfWidth
	}
	if max := chartWidth - halfWidth; center > max {
		center = max
	}
	t.rect.x = center - halfWidth
	t.rect.w = halfWidth * 2
}

// legendItem 是图例里的一条记录。
type legendItem struct {
	title string
	bar   bool
	color string
}

// legend 是图例组件，对应上游 ChartLegend。
type legend struct {
	items    []legendItem
	rect     rect
	fontSize float64
	padding  float64
	family   string
	color    string
}

// calculateSpace 计算图例占用的空间；放不下时整块图例被丢弃，
// 与上游一致。
func (l *legend) calculateSpace(availW, availH float64) (float64, float64) {
	if len(l.items) == 0 {
		l.rect.w, l.rect.h = 0, 0
		return 0, 0
	}
	markerSize := l.fontSize * 0.75
	markerSpacing := l.fontSize * 0.35
	itemSpacing := l.fontSize * 0.5
	textW := 0.0
	for _, it := range l.items {
		if w := text.Measure(it.title, text.Style{Family: l.family, Size: l.fontSize}); w > textW {
			textW = w
		}
	}
	widthRequired := l.padding*2 + markerSize + markerSpacing + textW
	heightRequired := l.padding*2 + float64(len(l.items))*l.fontSize +
		float64(len(l.items)-1)*itemSpacing
	if widthRequired <= availW && heightRequired <= availH {
		l.rect.w = widthRequired
		l.rect.h = heightRequired
	} else {
		l.items = nil
		l.rect.w, l.rect.h = 0, 0
	}
	return l.rect.w, l.rect.h
}

// plotBox 是绘图区组件，对应上游 BasePlot。
type plotBox struct{ rect rect }

// calculateSpace 让绘图区占满可用空间。
func (p *plotBox) calculateSpace(availW, availH float64) (float64, float64) {
	p.rect.w, p.rect.h = availW, availH
	return availW, availH
}

// renderer 持有一次渲染所需的全部状态。
type renderer struct {
	d   *Diagram
	th  render.Theme
	cfg Config

	title  chartTitle
	legend legend
	xAxis  axis
	yAxis  axis
	plot   plotBox
}

// Render 按上游 chartBuilder 的布局口径绘制 xychart-beta / xychart。
//
// 输出只使用 render 包的保守 SVG 子集：坐标轴与刻度是 path，柱状是
// rect，折线是 path，数据点是 circle，文字是 text，不含 filter、
// foreignObject、style、marker、clipPath 或 use。
func Render(d *Diagram, th render.Theme) (string, error) {
	if d == nil {
		return "", fmt.Errorf("xychart: nil diagram")
	}
	if len(d.Plots) == 0 {
		return "", fmt.Errorf("xychart: no plot to render, please provide a plot with some data")
	}
	if th.FontFamily == "" {
		th.FontFamily = text.DefaultFamily
	}
	if th.FontSize <= 0 {
		th.FontSize = 13
	}
	if len(th.Palette) == 0 {
		th.Palette = render.DefaultTheme(th.Dark).Palette
	}
	r := &renderer{d: d, th: th, cfg: d.Config.normalized()}
	r.init()
	r.layout()
	return r.draw(), nil
}

// init 把解析结果装配成各个绘制组件。
func (r *renderer) init() {
	c := r.cfg
	r.title = chartTitle{
		text:     r.d.Title,
		fontSize: c.TitleFontSize,
		padding:  c.TitlePadding,
		family:   r.th.FontFamily,
		color:    r.textColor(),
	}
	if c.HideTitle {
		r.title.text = ""
	}

	r.xAxis = axis{
		cfg:        c.XAxis,
		typ:        r.d.XAxis.Type,
		title:      r.d.XAxis.Title,
		cats:       r.d.XAxis.Categories,
		domLo:      r.d.XAxis.Min,
		domHi:      r.d.XAxis.Max,
		family:     r.th.FontFamily,
		labelColor: r.labelColor(),
		titleColor: r.textColor(),
		tickColor:  r.lineColor(),
		lineColor:  r.lineColor(),
	}
	r.yAxis = axis{
		cfg:        c.YAxis,
		typ:        AxisLinear,
		title:      r.d.YAxis.Title,
		domLo:      r.d.YAxis.Min,
		domHi:      r.d.YAxis.Max,
		family:     r.th.FontFamily,
		labelColor: r.labelColor(),
		titleColor: r.textColor(),
		tickColor:  r.lineColor(),
		lineColor:  r.lineColor(),
	}
	r.xAxis.rotationRad = c.XAxis.LabelRotation * math.Pi / 180
	r.yAxis.rotationRad = c.YAxis.LabelRotation * math.Pi / 180

	if !c.HideLegend {
		for i, p := range r.d.Plots {
			if p.Title == "" {
				continue
			}
			r.legend.items = append(r.legend.items, legendItem{
				title: p.Title,
				bar:   p.Type == PlotBar,
				color: r.plotColor(i),
			})
		}
	}
	r.legend.fontSize = c.LegendFontSize
	r.legend.padding = c.LegendPadding
	r.legend.family = r.th.FontFamily
	r.legend.color = r.labelColor()
}

// layout 按上游 Orchestrator 的顺序分配空间。
func (r *renderer) layout() {
	c := r.cfg
	availW, availH := c.Width, c.Height
	chartW := math.Floor(availW * c.PlotReservedSpacePercent / 100)
	chartH := math.Floor(availH * c.PlotReservedSpacePercent / 100)
	usedW, usedH := r.plot.calculateSpace(chartW, chartH)
	availW -= usedW
	availH -= usedH

	if c.ChartOrientation == Horizontal {
		r.layoutHorizontal(availW, availH, chartW, chartH)
	} else {
		r.layoutVertical(availW, availH, chartW, chartH)
	}
}

// layoutVertical 是纵向图表的空间分配：标题在上、x 轴在下、y 轴在左、
// 图例在绘图区右侧。
func (r *renderer) layoutVertical(availW, availH, chartW, chartH float64) {
	c := r.cfg
	_, titleH := r.title.calculateSpace(c.Width, availH)
	plotY := titleH
	availH -= titleH

	r.xAxis.pos = posBottom
	_, xH := r.xAxis.calculateSpace(availW, availH)
	availH -= xH

	r.yAxis.pos = posLeft
	yW, _ := r.yAxis.calculateSpace(availW, availH)
	plotX := yW
	availW -= yW

	legendW, legendH := r.legend.calculateSpace(availW, chartH)
	availW -= legendW
	if availW > 0 {
		chartW += availW
		availW = 0
	}
	if availH > 0 {
		chartH += availH
		availH = 0
	}

	r.plot.calculateSpace(chartW, chartH)
	r.plot.rect.x, r.plot.rect.y = plotX, plotY
	r.title.alignTo(plotX, plotX+chartW, c.Width)
	r.legend.rect.x = plotX + chartW
	r.legend.rect.y = plotY + math.Max((chartH-legendH)/2, 0)

	// setRange 会把轴线长度设成绘图区尺寸，这里只补上左上角坐标。
	r.xAxis.setRange(plotX, plotX+chartW)
	r.xAxis.rect.x, r.xAxis.rect.y = plotX, plotY+chartH
	r.yAxis.setRange(plotY, plotY+chartH)
	r.yAxis.rect.x, r.yAxis.rect.y = 0, plotY
	if r.hasBar() {
		r.xAxis.recalculateOuterPaddingToDrawBar()
	}
}

// layoutHorizontal 是横向图表的空间分配：标题在上、x 轴在左、y 轴在
// 顶部、图例在绘图区右侧。
func (r *renderer) layoutHorizontal(availW, availH, chartW, chartH float64) {
	c := r.cfg
	_, titleH := r.title.calculateSpace(c.Width, availH)
	titleYEnd := titleH
	availH -= titleH

	r.xAxis.pos = posLeft
	xW, _ := r.xAxis.calculateSpace(availW, availH)
	availW -= xW
	plotX := xW

	r.yAxis.pos = posTop
	_, yH := r.yAxis.calculateSpace(availW, availH)
	availH -= yH
	plotY := titleYEnd + yH

	legendW, legendH := r.legend.calculateSpace(availW, chartH)
	availW -= legendW
	if availW > 0 {
		chartW += availW
		availW = 0
	}
	if availH > 0 {
		chartH += availH
		availH = 0
	}

	r.plot.calculateSpace(chartW, chartH)
	r.plot.rect.x, r.plot.rect.y = plotX, plotY
	r.title.alignTo(plotX, plotX+chartW, c.Width)
	r.legend.rect.x = plotX + chartW
	r.legend.rect.y = plotY + math.Max((chartH-legendH)/2, 0)

	// setRange 会把轴线长度设成绘图区尺寸，这里只补上左上角坐标。
	r.yAxis.setRange(plotX, plotX+chartW)
	r.yAxis.rect.x, r.yAxis.rect.y = plotX, titleYEnd
	r.xAxis.setRange(plotY, plotY+chartH)
	r.xAxis.rect.x, r.xAxis.rect.y = 0, plotY
	if r.hasBar() {
		r.xAxis.recalculateOuterPaddingToDrawBar()
	}
}

// hasBar 报告是否存在柱状序列。
func (r *renderer) hasBar() bool {
	for _, p := range r.d.Plots {
		if p.Type == PlotBar {
			return true
		}
	}
	return false
}

// draw 按「背景 → 标题 → 网格 → 绘图区 → 图例 → 坐标轴」的顺序输出。
func (r *renderer) draw() string {
	doc := render.NewDoc()
	doc.SetSize(r.cfg.Width, r.cfg.Height)
	if r.th.Background != "" {
		doc.Rect(0, 0, r.cfg.Width, r.cfg.Height, 0, r.th.Background, "", 0,
			`class="xychart-background"`)
	}
	r.drawTitle(doc)
	r.drawGrid(doc)
	r.drawPlot(doc)
	r.drawLegend(doc)
	r.drawAxis(doc, &r.xAxis)
	r.drawAxis(doc, &r.yAxis)
	return doc.String()
}

// drawTitle 绘制图表标题。
func (r *renderer) drawTitle(doc *render.Doc) {
	t := r.title
	if !t.show {
		return
	}
	x := t.rect.x + t.rect.w/2
	y := t.rect.y + t.rect.h/2
	doc.Text(x, y+baselineMiddle*t.fontSize, t.text,
		render.TextStyle{Family: t.family, Size: t.fontSize, Color: t.color, Anchor: "middle"},
		`class="xychart-title"`)
}

// drawGrid 在数值轴的每个刻度处画一条浅色网格线。
func (r *renderer) drawGrid(doc *render.Doc) {
	color := r.gridColor()
	if color == "" {
		return
	}
	ticks := r.yAxis.tickNumbers()
	if len(ticks) == 0 {
		return
	}
	p := r.plot.rect
	for _, v := range ticks {
		if r.cfg.ChartOrientation == Horizontal {
			x := r.yAxis.scaleLinear(v)
			doc.Path(fmt.Sprintf("M %.2f,%.2f L %.2f,%.2f", x, p.y, x, p.y+p.h),
				"none", color, gridStrokeWidth, `class="grid"`)
			continue
		}
		y := r.yAxis.scaleLinear(v)
		doc.Path(fmt.Sprintf("M %.2f,%.2f L %.2f,%.2f", p.x, y, p.x+p.w, y),
			"none", color, gridStrokeWidth, `class="grid"`)
	}
}

// drawPlot 绘制全部数据序列。
func (r *renderer) drawPlot(doc *render.Doc) {
	for i, p := range r.d.Plots {
		color := r.plotColor(i)
		switch p.Type {
		case PlotBar:
			r.drawBars(doc, p, color)
		case PlotLine:
			r.drawLine(doc, p, color)
		}
	}
	if r.cfg.ShowDataLabel {
		r.drawDataLabels(doc)
	}
}

// drawBars 绘制一条柱状序列。
func (r *renderer) drawBars(doc *render.Doc, p Plot, color string) {
	barWidth := math.Min(r.xAxis.outerPad*2, r.xAxis.tickDistance()) * (1 - barPaddingPercent)
	half := barWidth / 2
	pb := r.plot.rect
	for _, pt := range r.plotPoints(p) {
		cat := r.catPos(pt)
		val := r.yAxis.scaleLinear(pt.y)
		if r.cfg.ChartOrientation == Horizontal {
			doc.Rect(pb.x, cat-half, val-pb.x, barWidth, 0, color, "", 0, `class="bar"`)
			continue
		}
		doc.Rect(cat-half, val, barWidth, pb.y+pb.h-val, 0, color, "", 0, `class="bar"`)
	}
}

// drawLine 绘制一条折线序列，以及它的数据点与逐点标签。
func (r *renderer) drawLine(doc *render.Doc, p Plot, color string) {
	pts := r.plotPoints(p)
	if len(pts) == 0 {
		return
	}
	var b strings.Builder
	coords := make([][2]float64, len(pts))
	for i, pt := range pts {
		cat := r.catPos(pt)
		val := r.yAxis.scaleLinear(pt.y)
		var x, y float64
		if r.cfg.ChartOrientation == Horizontal {
			x, y = val, cat
		} else {
			x, y = cat, val
		}
		coords[i] = [2]float64{x, y}
		if i == 0 {
			fmt.Fprintf(&b, "M %.2f,%.2f", x, y)
		} else {
			fmt.Fprintf(&b, " L %.2f,%.2f", x, y)
		}
	}
	doc.Path(b.String(), "none", color, lineStrokeWidth, `class="line"`)

	for _, c := range coords {
		doc.Circle(c[0], c[1], dataPointRadius, color, "", 0, `class="data-point"`)
	}

	if len(p.Labels) == 0 {
		return
	}
	st := render.TextStyle{Family: r.th.FontFamily, Size: pointLabelFontSize, Color: color}
	for i, c := range coords {
		if i >= len(p.Labels) || p.Labels[i] == "" {
			continue
		}
		if r.cfg.ChartOrientation == Horizontal {
			st.Anchor = "start"
			doc.Text(c[0]+pointLabelOffset, c[1]+baselineMiddle*pointLabelFontSize, p.Labels[i], st,
				`class="point-label"`)
			continue
		}
		st.Anchor = "middle"
		doc.Text(c[0], c[1]-pointLabelOffset, p.Labels[i], st, `class="point-label"`)
	}
}

// drawDataLabels 在柱子上（或外侧）标注数值，对应上游 showDataLabel。
// 上游把数值标签挂在 rect 上、取值来自第一条序列；这里改为取第一条
// 柱状序列，避免「折线在前、柱状在后」时把折线的数值标到柱子上。
func (r *renderer) drawDataLabels(doc *render.Doc) {
	var first *Plot
	for i := range r.d.Plots {
		if r.d.Plots[i].Type == PlotBar {
			first = &r.d.Plots[i]
			break
		}
	}
	if first == nil {
		return
	}
	values := first.Values
	barWidth := math.Min(r.xAxis.outerPad*2, r.xAxis.tickDistance()) * (1 - barPaddingPercent)
	half := barWidth / 2
	pb := r.plot.rect
	horizontal := r.cfg.ChartOrientation == Horizontal

	type bar struct {
		x, y, w, h float64
		label      string
	}
	var bars []bar
	for i, pt := range r.plotPoints(*first) {
		if i >= len(values) {
			break
		}
		cat := r.catPos(pt)
		val := r.yAxis.scaleLinear(pt.y)
		var b bar
		if horizontal {
			b = bar{x: pb.x, y: cat - half, w: val - pb.x, h: barWidth}
		} else {
			b = bar{x: cat - half, y: val, w: barWidth, h: pb.y + pb.h - val}
		}
		b.label = formatNumber(pt.y)
		if b.w > 0 && b.h > 0 {
			bars = append(bars, b)
		}
	}
	if len(bars) == 0 {
		return
	}

	size := 0.0
	for i, b := range bars {
		var cand float64
		if horizontal {
			cand = b.h * 0.7
			for cand > 0 && cand*float64(len(b.label))*dataLabelCharWidthFactor > b.w-dataLabelRightMargin {
				cand--
			}
		} else {
			cand = b.w / (float64(len(b.label)) * dataLabelCharWidthFactor)
			for cand > 0 && !fitsInBar(b.x, b.y, b.w, b.h, b.label, cand) {
				cand--
			}
		}
		if i == 0 || cand < size {
			size = cand
		}
	}
	size = math.Floor(size)
	if size <= 0 {
		return
	}

	st := render.TextStyle{Family: r.th.FontFamily, Size: size, Color: r.textColor()}
	for _, b := range bars {
		if horizontal {
			x := b.x + b.w - dataLabelRightMargin
			st.Anchor = "end"
			if r.cfg.ShowDataLabelOutsideBar {
				x = b.x + b.w + dataLabelRightMargin
				st.Anchor = "start"
			}
			doc.Text(x, b.y+b.h/2+baselineMiddle*size, b.label, st, `class="data-label"`)
			continue
		}
		y := b.y + dataLabelOffset
		if r.cfg.ShowDataLabelOutsideBar {
			y = b.y - dataLabelOffset
		}
		st.Anchor = "middle"
		doc.Text(b.x+b.w/2, y+baselineTop*size, b.label, st, `class="data-label"`)
	}
}

// fitsInBar 判断给定字号的数值标签能否完整放进柱子里。
func fitsInBar(x, y, w, h float64, label string, size float64) bool {
	textWidth := size * float64(len(label)) * dataLabelCharWidthFactor
	centerX := x + w/2
	if centerX-textWidth/2 < x || centerX+textWidth/2 > x+w {
		return false
	}
	return y+dataLabelOffset+size <= y+h
}

// drawLegend 绘制图例。
func (r *renderer) drawLegend(doc *render.Doc) {
	l := r.legend
	if len(l.items) == 0 {
		return
	}
	markerSize := l.fontSize * 0.75
	markerSpacing := l.fontSize * 0.35
	itemSpacing := l.fontSize * 0.5
	rowHeight := l.fontSize + itemSpacing
	startX := l.rect.x + l.padding
	startY := l.rect.y + l.padding
	st := render.TextStyle{Family: l.family, Size: l.fontSize, Color: l.color, Anchor: "start"}
	for i, it := range l.items {
		if it.bar {
			doc.Rect(startX, startY+float64(i)*rowHeight, markerSize, markerSize, 0, it.color, "", 0,
				`class="legend-marker"`)
		} else {
			markerY := startY + float64(i)*rowHeight + markerSize/2
			doc.Path(fmt.Sprintf("M %.2f,%.2f L %.2f,%.2f", startX, markerY, startX+markerSize, markerY),
				"none", it.color, lineStrokeWidth, `class="legend-marker"`)
		}
		doc.Text(startX+markerSize+markerSpacing,
			startY+float64(i)*rowHeight+markerSize/2+baselineMiddle*l.fontSize,
			it.title, st, `class="legend-label"`)
	}
}

// drawAxis 按坐标轴的位置绘制轴线、刻度、刻度文字与轴标题。
func (r *renderer) drawAxis(doc *render.Doc, a *axis) {
	switch a.pos {
	case posLeft:
		r.drawLeftAxis(doc, a)
	case posBottom:
		r.drawBottomAxis(doc, a)
	case posTop:
		r.drawTopAxis(doc, a)
	}
}

// drawLeftAxis 绘制左侧竖轴。
func (r *renderer) drawLeftAxis(doc *render.Doc, a *axis) {
	rc := a.rect
	if a.showAxisLine {
		x := rc.x + rc.w - a.cfg.AxisLineWidth/2
		doc.Path(fmt.Sprintf("M %.2f,%.2f L %.2f,%.2f", x, rc.y, x, rc.y+rc.h),
			"none", a.lineColor, a.cfg.AxisLineWidth, `class="axis-line"`)
	}
	if a.showLabel {
		x := rc.x + rc.w - a.cfg.LabelPadding
		if a.showTick {
			x -= a.cfg.TickLength
		}
		if a.showAxisLine {
			x -= a.cfg.AxisLineWidth
		}
		st := render.TextStyle{Family: a.family, Size: a.cfg.LabelFontSize, Color: a.labelColor, Anchor: "end"}
		for _, t := range a.tickValues() {
			y := a.scaleTick(t)
			doc.Text(x, y+baselineMiddle*a.cfg.LabelFontSize, t, st, `class="axis-label"`)
		}
	}
	if a.showTick {
		x := rc.x + rc.w
		if a.showAxisLine {
			x -= a.cfg.AxisLineWidth
		}
		for _, t := range a.tickValues() {
			y := a.scaleTick(t)
			doc.Path(fmt.Sprintf("M %.2f,%.2f L %.2f,%.2f", x, y, x-a.cfg.TickLength, y),
				"none", a.tickColor, a.cfg.TickWidth, `class="tick"`)
		}
	}
	if a.showTitle {
		x := rc.x + a.cfg.TitlePadding + a.cfg.TitleFontSize/2
		y := rc.y + rc.h/2
		st := render.TextStyle{Family: a.family, Size: a.cfg.TitleFontSize, Color: a.titleColor, Anchor: "middle"}
		doc.Transform(fmt.Sprintf("rotate(-90 %.2f %.2f)", x, y), func() {
			doc.Text(x, y+baselineMiddle*a.cfg.TitleFontSize, a.title, st, `class="axis-title"`)
		})
	}
}

// drawBottomAxis 绘制底部横轴。
func (r *renderer) drawBottomAxis(doc *render.Doc, a *axis) {
	rc := a.rect
	if a.showAxisLine {
		y := rc.y + a.cfg.AxisLineWidth/2
		doc.Path(fmt.Sprintf("M %.2f,%.2f L %.2f,%.2f", rc.x, y, rc.x+rc.w, y),
			"none", a.lineColor, a.cfg.AxisLineWidth, `class="axis-line"`)
	}
	if a.showLabel {
		y := rc.y + a.cfg.LabelPadding
		if a.showTick {
			y += a.cfg.TickLength
		}
		if a.showAxisLine {
			y += a.cfg.AxisLineWidth
		}
		y += math.Abs(a.offsetByRotation("width"))
		st := render.TextStyle{Family: a.family, Size: a.cfg.LabelFontSize, Color: a.labelColor, Anchor: "middle"}
		for _, t := range a.tickValues() {
			x := a.scaleTick(t) + a.offsetByRotation("height")
			by := y + baselineTop*a.cfg.LabelFontSize
			if a.rotationRad == 0 {
				doc.Text(x, by, t, st, `class="axis-label"`)
				continue
			}
			doc.Transform(fmt.Sprintf("rotate(%.2f %.2f %.2f)", a.rotationRad*180/math.Pi, x, by), func() {
				doc.Text(x, by, t, st, `class="axis-label"`)
			})
		}
	}
	if a.showTick {
		y := rc.y
		if a.showAxisLine {
			y += a.cfg.AxisLineWidth
		}
		for _, t := range a.tickValues() {
			x := a.scaleTick(t)
			doc.Path(fmt.Sprintf("M %.2f,%.2f L %.2f,%.2f", x, y, x, y+a.cfg.TickLength),
				"none", a.tickColor, a.cfg.TickWidth, `class="tick"`)
		}
	}
	if a.showTitle {
		x := a.rangeLo + (a.rangeHi-a.rangeLo)/2
		y := rc.y + rc.h - a.cfg.TitlePadding - a.titleTextHeight
		st := render.TextStyle{Family: a.family, Size: a.cfg.TitleFontSize, Color: a.titleColor, Anchor: "middle"}
		doc.Text(x, y+baselineTop*a.cfg.TitleFontSize, a.title, st, `class="axis-title"`)
	}
}

// drawTopAxis 绘制顶部横轴（横向图表的数值轴）。
func (r *renderer) drawTopAxis(doc *render.Doc, a *axis) {
	rc := a.rect
	if a.showAxisLine {
		y := rc.y + rc.h - a.cfg.AxisLineWidth/2
		doc.Path(fmt.Sprintf("M %.2f,%.2f L %.2f,%.2f", rc.x, y, rc.x+rc.w, y),
			"none", a.lineColor, a.cfg.AxisLineWidth, `class="axis-line"`)
	}
	if a.showLabel {
		y := rc.y + a.cfg.LabelPadding
		if a.showTitle {
			y += a.titleTextHeight + a.cfg.TitlePadding*2
		}
		st := render.TextStyle{Family: a.family, Size: a.cfg.LabelFontSize, Color: a.labelColor, Anchor: "middle"}
		for _, t := range a.tickValues() {
			x := a.scaleTick(t)
			doc.Text(x, y+baselineTop*a.cfg.LabelFontSize, t, st, `class="axis-label"`)
		}
	}
	if a.showTick {
		y := rc.y + rc.h
		if a.showAxisLine {
			y -= a.cfg.AxisLineWidth
		}
		for _, t := range a.tickValues() {
			x := a.scaleTick(t)
			doc.Path(fmt.Sprintf("M %.2f,%.2f L %.2f,%.2f", x, y, x, y-a.cfg.TickLength),
				"none", a.tickColor, a.cfg.TickWidth, `class="tick"`)
		}
	}
	if a.showTitle {
		x := rc.x + rc.w/2
		y := rc.y + a.cfg.TitlePadding
		st := render.TextStyle{Family: a.family, Size: a.cfg.TitleFontSize, Color: a.titleColor, Anchor: "middle"}
		doc.Text(x, y+baselineTop*a.cfg.TitleFontSize, a.title, st, `class="axis-title"`)
	}
}

// scaleTick 把刻度文字映射到画布坐标。band 轴按类别序号，linear 轴按数值。
func (a *axis) scaleTick(t string) float64 {
	if a.typ == AxisBand {
		for i, c := range a.cats {
			if c == t {
				return a.scaleBand(i)
			}
		}
		return a.scaleBand(0)
	}
	v, err := strconv.ParseFloat(t, 64)
	if err != nil {
		return a.scaleLinear(a.domLo)
	}
	return a.scaleLinear(v)
}

// plotPoint 是绘图区里的一个数据点：band 轴用 idx，linear 轴用 x。
type plotPoint struct {
	idx int
	x   float64
	y   float64
}

// plotPoints 把一条序列展开成绘图区坐标。band 轴下超出类别数的数据被
// 丢弃（解析阶段已截断，这里再兜一次底）；linear 轴下第 i 个值落在
// [min, max] 的等分点上，与上游 transformDataWithoutCategory 一致。
func (r *renderer) plotPoints(p Plot) []plotPoint {
	pts := make([]plotPoint, 0, len(p.Values))
	if r.d.XAxis.Type == AxisBand {
		n := len(r.d.XAxis.Categories)
		for i, v := range p.Values {
			if i >= n {
				break
			}
			pts = append(pts, plotPoint{idx: i, y: v})
		}
		return pts
	}
	lo, hi := r.d.XAxis.Min, r.d.XAxis.Max
	if len(p.Values) == 1 {
		return []plotPoint{{x: lo, y: p.Values[0]}}
	}
	step := (hi - lo) / float64(len(p.Values)-1)
	for i, v := range p.Values {
		pts = append(pts, plotPoint{x: lo + float64(i)*step, y: v})
	}
	return pts
}

// catPos 返回数据点在类别轴（x 轴）上的画布坐标。
func (r *renderer) catPos(pt plotPoint) float64 {
	if r.d.XAxis.Type == AxisBand {
		return r.xAxis.scaleBand(pt.idx)
	}
	return r.xAxis.scaleLinear(pt.x)
}

// 主题取色：优先用 render.Theme 的字段，缺失时按深浅主题回退。

func (r *renderer) textColor() string {
	if r.th.NodeText != "" {
		return r.th.NodeText
	}
	if r.th.Dark {
		return "#e6edf3"
	}
	return "#333333"
}

func (r *renderer) labelColor() string {
	if r.th.LineText != "" {
		return r.th.LineText
	}
	return r.textColor()
}

func (r *renderer) lineColor() string {
	if r.th.LineStroke != "" {
		return r.th.LineStroke
	}
	if r.th.Dark {
		return "#9ba3af"
	}
	return "#666666"
}

func (r *renderer) gridColor() string {
	if r.th.ClusterStroke != "" {
		return r.th.ClusterStroke
	}
	if r.th.Dark {
		return "#30363d"
	}
	return "#e5e7eb"
}

func (r *renderer) plotColor(i int) string {
	pal := r.th.Palette
	if len(pal) == 0 {
		return "#4e79a7"
	}
	if i < 0 {
		i = 0
	}
	return pal[i%len(pal)]
}

// formatNumber 把数值格式化成刻度/标签文字。先按 12 位有效数字收敛，
// 再以最短十进制形式输出，避免 d3 刻度里 0.30000000000000004 这类
// 浮点噪声出现在标签上。
func formatNumber(v float64) string {
	if v == 0 {
		return "0"
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return ""
	}
	s := strconv.FormatFloat(v, 'g', 12, 64)
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	return s
}

// d3 的刻度算法常量。
var (
	e10 = math.Sqrt(50)
	e5  = math.Sqrt(10)
	e2  = math.Sqrt(2)
)

// d3Ticks 复刻 d3-array 的 ticks(start, stop, count)：按 1/2/5×10^n
// 的步长生成落在 [start, stop] 内的刻度值。
func d3Ticks(start, stop float64, count int) []float64 {
	if count <= 0 || math.IsNaN(start) || math.IsNaN(stop) ||
		math.IsInf(start, 0) || math.IsInf(stop, 0) {
		return nil
	}
	if start == stop {
		return []float64{start}
	}
	reverse := stop < start
	if reverse {
		start, stop = stop, start
	}
	step := tickIncrement(start, stop, count)
	if step == 0 || math.IsInf(step, 0) || math.IsNaN(step) {
		return nil
	}
	// 极端量级下 start/step 可能溢出 int，先按浮点判断再转换。
	var f1, f2 float64
	if step > 0 {
		f1 = math.Ceil(start / step)
		f2 = math.Floor(stop / step)
	} else {
		f1 = math.Floor(start * -step)
		f2 = math.Floor(stop * -step)
	}
	if math.Abs(f1) > maxTickIndex || math.Abs(f2) > maxTickIndex || f2-f1 > maxTickCount {
		return nil
	}
	i1, i2 := int(f1), int(f2)
	if i2 < i1 {
		return nil
	}
	out := make([]float64, 0, i2-i1+1)
	for i := i1; i <= i2; i++ {
		if step > 0 {
			out = append(out, float64(i)*step)
		} else {
			out = append(out, float64(i)/-step)
		}
	}
	if reverse {
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
	}
	return out
}

// tickIncrement 复刻 d3-array 的 tickIncrement：返回相邻刻度的步长，
// 负值表示步长小于 1（此时刻度是 1/|step| 的整数倍）。
func tickIncrement(start, stop float64, count int) float64 {
	step := (stop - start) / math.Max(0, float64(count))
	if step <= 0 {
		return 0
	}
	power := math.Floor(math.Log10(step))
	err := step / math.Pow(10, power)
	factor := 1.0
	switch {
	case err >= e10:
		factor = 10
	case err >= e5:
		factor = 5
	case err >= e2:
		factor = 2
	}
	if power >= 0 {
		return factor * math.Pow(10, power)
	}
	return -math.Pow(10, -power) / factor
}
