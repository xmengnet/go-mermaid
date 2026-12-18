package radar

import (
	"fmt"
	"math"
	"strings"

	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// Render 把 radar 图绘制成 SVG。
//
// 几何口径移植自 `radar/renderer.ts`：先按 width/height 与四周留白算出
// 画布尺寸与圆心，再依次画同心圆环（或同心多边形环）、轴线与轴标签、
// 数据曲线（circle 模式是 Catmull-Rom 转三次贝塞尔的闭合曲线，
// polygon 模式是折线多边形）、图例与标题。数值到半径的映射用
// relativeRadius：先按 [min,max] 裁剪，再线性映射到 [0,radius]。
//
// 输出只使用 render.Doc 的 circle / polygon / path / rect / text / group，
// 可通过 internal/svgtest 的白名单校验。nil 图返回错误；既没有轴也没有
// 标题时返回 render.EmptySVG()。上游给根 <svg> 加了 overflow:visible，
// 本库不允许该属性，因此改为把 viewBox 撑到能装下所有标签。
func Render(d *Diagram, th render.Theme) (string, error) {
	if d == nil {
		return "", fmt.Errorf("radar: nil diagram")
	}
	th = normalizeTheme(th)
	cfg := d.Config.normalized()
	opts := d.Options.normalized()
	title := strings.TrimSpace(d.Title)
	if len(d.Axes) == 0 && title == "" {
		return render.EmptySVG(), nil
	}

	totalW := cfg.Width + cfg.MarginLeft + cfg.MarginRight
	totalH := cfg.Height + cfg.MarginTop + cfg.MarginBottom
	cx := cfg.MarginLeft + cfg.Width/2
	cy := cfg.MarginTop + cfg.Height/2
	radius := math.Min(cfg.Width, cfg.Height) / 2

	minValue := opts.Min
	maxValue := minValue + 1
	if opts.HasMax {
		maxValue = opts.Max
	} else {
		best := math.Inf(-1)
		for _, c := range d.Curves {
			for _, v := range c.Entries {
				if v > best {
					best = v
				}
			}
		}
		if !math.IsInf(best, -1) {
			maxValue = best
		}
	}
	if maxValue <= minValue {
		maxValue = minValue + 1
	}

	doc := render.NewDoc()
	box := newBounds(0, 0, totalW, totalH)
	box.ox, box.oy = cx, cy

	doc.Translate(cx, cy, func() {
		drawGraticule(doc, box, d.Axes, radius, opts, th)
		drawAxes(doc, box, d.Axes, radius, cfg, th)
		drawCurves(doc, box, d, radius, minValue, maxValue, opts, cfg, th)
		drawLegend(doc, box, d.Curves, opts, cfg, th)
		if title != "" {
			drawTitle(doc, box, title, cfg, th)
		}
	})

	doc.MinX, doc.MinY = box.minX, box.minY
	doc.SetSize(box.width(), box.height())
	return doc.String(), nil
}

// normalizeTheme 补齐主题里本包会用到的字段。
func normalizeTheme(th render.Theme) render.Theme {
	if th.FontFamily == "" {
		th.FontFamily = text.DefaultFamily
	}
	if th.FontSize <= 0 {
		th.FontSize = 13
	}
	fallback := render.DefaultTheme(th.Dark)
	if th.NodeText == "" {
		th.NodeText = fallback.NodeText
	}
	if th.LineText == "" {
		th.LineText = fallback.LineText
	}
	if th.LineStroke == "" {
		th.LineStroke = fallback.LineStroke
	}
	if th.ClusterStroke == "" {
		th.ClusterStroke = fallback.ClusterStroke
	}
	if len(th.Palette) == 0 {
		th.Palette = fallback.Palette
	}
	return th
}

// paletteColor 按曲线序号取调色板颜色。
func paletteColor(th render.Theme, i int) string {
	if len(th.Palette) == 0 {
		return th.LineStroke
	}
	return th.Palette[i%len(th.Palette)]
}

// drawGraticule 画同心圆环或同心多边形环。
func drawGraticule(doc *render.Doc, box *bounds, axes []Axis, radius float64, opts Options, th render.Theme) {
	if len(axes) == 0 {
		return
	}
	extra := fmt.Sprintf(`class="radarGraticule" fill-opacity="%.2f"`, graticuleOpacity)
	for i := 0; i < opts.Ticks; i++ {
		r := radius * float64(i+1) / float64(opts.Ticks)
		if opts.Graticule == "polygon" {
			pts := make([]render.Point, len(axes))
			for j := range axes {
				angle := 2*math.Pi*float64(j)/float64(len(axes)) - math.Pi/2
				pts[j] = render.Point{X: r * math.Cos(angle), Y: r * math.Sin(angle)}
			}
			doc.Polygon(pts, th.ClusterStroke, th.ClusterStroke, graticuleStrokeWidth, extra)
			box.addPointsLocal(pts)
			continue
		}
		doc.Circle(0, 0, r, th.ClusterStroke, th.ClusterStroke, graticuleStrokeWidth, extra)
		box.addLocal(-r, -r, r, r)
	}
}

// drawAxes 画轴线与轴标签。
func drawAxes(doc *render.Doc, box *bounds, axes []Axis, radius float64, cfg Config, th render.Theme) {
	if len(axes) == 0 {
		return
	}
	for i, ax := range axes {
		angle := 2*math.Pi*float64(i)/float64(len(axes)) - math.Pi/2
		cosA, sinA := math.Cos(angle), math.Sin(angle)
		x2 := radius * cfg.AxisScaleFactor * cosA
		y2 := radius * cfg.AxisScaleFactor * sinA
		doc.Path(fmt.Sprintf("M0,0 L%.2f,%.2f", x2, y2), "none", th.LineStroke, axisStrokeWidth,
			`class="radarAxisLine"`)
		box.addLocal(math.Min(0, x2), math.Min(0, y2), math.Max(0, x2), math.Max(0, y2))

		lx := radius*cfg.AxisLabelFactor*cosA + axisLabelPad*cosA
		ly := radius*cfg.AxisLabelFactor*sinA + axisLabelPad*sinA
		anchor := "middle"
		switch {
		case cosA > 0.01:
			anchor = "start"
		case cosA < -0.01:
			anchor = "end"
		}
		// 上游用 dominant-baseline 的 hanging/auto/central 把标签推离轴线，
		// 这里换算成基线偏移。
		baseline := ly
		switch {
		case sinA > 0.01:
			baseline = ly + axisLabelFontSize*baselineHangingFactor
		case sinA < -0.01:
			baseline = ly
		default:
			baseline = ly + axisLabelFontSize*baselineCentralFactor
		}
		st := render.TextStyle{
			Family: th.FontFamily, Size: axisLabelFontSize,
			Color: th.LineText, Anchor: anchor,
		}
		doc.Text(lx, baseline, ax.Label, st, `class="radarAxisLabel"`)
		box.addTextLocal(lx, baseline, ax.Label, anchor,
			text.Style{Family: th.FontFamily, Size: axisLabelFontSize})
	}
}

// drawCurves 画数据曲线。条目数与轴数不一致的曲线会被跳过（与上游
// renderer.ts 的 drawCurves 一致）。
func drawCurves(doc *render.Doc, box *bounds, d *Diagram, radius, minValue, maxValue float64, opts Options, cfg Config, th render.Theme) {
	if len(d.Axes) == 0 {
		return
	}
	extra := fmt.Sprintf(`class="radarCurve" fill-opacity="%.2f"`, curveOpacity)
	for i, c := range d.Curves {
		if len(c.Entries) != len(d.Axes) {
			continue
		}
		color := paletteColor(th, i)
		pts := make([]render.Point, len(c.Entries))
		for j, v := range c.Entries {
			angle := 2*math.Pi*float64(j)/float64(len(d.Axes)) - math.Pi/2
			r := relativeRadius(v, minValue, maxValue, radius)
			pts[j] = render.Point{X: r * math.Cos(angle), Y: r * math.Sin(angle)}
		}
		if opts.Graticule == "polygon" {
			doc.Polygon(pts, color, color, curveStrokeWidth, extra)
			box.addPointsLocal(pts)
			continue
		}
		path, ctrl := closedRoundCurve(pts, cfg.CurveTension)
		doc.Path(path, color, color, curveStrokeWidth, extra)
		box.addPointsLocal(ctrl)
	}
}

// drawLegend 在右上角画图例。
func drawLegend(doc *render.Doc, box *bounds, curves []Curve, opts Options, cfg Config, th render.Theme) {
	if opts.HideLegend || len(curves) == 0 {
		return
	}
	legendX := ((cfg.Width/2 + cfg.MarginRight) * 3) / 4
	legendY := (-(cfg.Height/2 + cfg.MarginTop) * 3) / 4
	extra := fmt.Sprintf(`class="radarLegendBox" fill-opacity="%.2f"`, curveOpacity)
	for i, c := range curves {
		y := legendY + float64(i)*legendLineHeight
		color := paletteColor(th, i)
		doc.Rect(legendX, y, legendBoxSize, legendBoxSize, 0, color, color, 1, extra)
		box.addLocal(legendX, y, legendX+legendBoxSize, y+legendBoxSize)

		baseline := y + legendFontSize*baselineHangingFactor
		st := render.TextStyle{
			Family: th.FontFamily, Size: legendFontSize,
			Color: th.LineText, Anchor: "start",
		}
		doc.Text(legendX+legendTextOffsetX, baseline, c.Label, st, `class="radarLegendText"`)
		box.addTextLocal(legendX+legendTextOffsetX, baseline, c.Label, "start",
			text.Style{Family: th.FontFamily, Size: legendFontSize})
	}
}

// drawTitle 把标题画在画布顶端（上游的 y = -height/2 - marginTop 换算到
// 绝对坐标正好是 0）。
func drawTitle(doc *render.Doc, box *bounds, title string, cfg Config, th render.Theme) {
	y := -cfg.Height/2 - cfg.MarginTop + titleFontSize*baselineHangingFactor
	st := render.TextStyle{
		Family: th.FontFamily, Size: titleFontSize,
		Color: th.NodeText, Anchor: "middle",
	}
	doc.Text(0, y, title, st, `class="radarTitle"`)
	box.addTextLocal(0, y, title, "middle", text.Style{Family: th.FontFamily, Size: titleFontSize})
}

// relativeRadius 把数值映射成半径：先按 [minValue,maxValue] 裁剪，
// 再线性映射到 [0,radius]。
func relativeRadius(v, minValue, maxValue, radius float64) float64 {
	if maxValue <= minValue {
		return 0
	}
	c := math.Min(math.Max(v, minValue), maxValue)
	return radius * (c - minValue) / (maxValue - minValue)
}

// closedRoundCurve 把闭合折线转成 Catmull-Rom 样条的三次贝塞尔路径，
// 同时返回全部控制点（供包围盒计算使用，因为贝塞尔曲线可能略微
// 超出折线本身）。
func closedRoundCurve(points []render.Point, tension float64) (string, []render.Point) {
	n := len(points)
	if n == 0 {
		return "", nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "M%.2f,%.2f", points[0].X, points[0].Y)
	ctrl := make([]render.Point, 0, n*3+1)
	ctrl = append(ctrl, points[0])
	for i := 0; i < n; i++ {
		p0 := points[(i-1+n)%n]
		p1 := points[i]
		p2 := points[(i+1)%n]
		p3 := points[(i+2)%n]
		cp1 := render.Point{
			X: p1.X + (p2.X-p0.X)*tension,
			Y: p1.Y + (p2.Y-p0.Y)*tension,
		}
		cp2 := render.Point{
			X: p2.X - (p3.X-p1.X)*tension,
			Y: p2.Y - (p3.Y-p1.Y)*tension,
		}
		fmt.Fprintf(&b, " C%.2f,%.2f %.2f,%.2f %.2f,%.2f",
			cp1.X, cp1.Y, cp2.X, cp2.Y, p2.X, p2.Y)
		ctrl = append(ctrl, cp1, cp2, p2)
	}
	b.WriteString(" Z")
	return b.String(), ctrl
}

// bounds 累积绘制内容的包围盒。ox/oy 是 Translate 分组的偏移，
// addLocal 系列方法接收分组内的局部坐标。
type bounds struct {
	minX, minY, maxX, maxY float64
	ox, oy                 float64
}

func newBounds(x0, y0, x1, y1 float64) *bounds {
	return &bounds{minX: x0, minY: y0, maxX: x1, maxY: y1}
}

// add 并入一个绝对坐标矩形。
func (b *bounds) add(x0, y0, x1, y1 float64) {
	if x0 < b.minX {
		b.minX = x0
	}
	if y0 < b.minY {
		b.minY = y0
	}
	if x1 > b.maxX {
		b.maxX = x1
	}
	if y1 > b.maxY {
		b.maxY = y1
	}
}

// addLocal 并入一个分组内局部坐标矩形。
func (b *bounds) addLocal(x0, y0, x1, y1 float64) {
	b.add(x0+b.ox, y0+b.oy, x1+b.ox, y1+b.oy)
}

// addPointsLocal 并入一组局部坐标点。
func (b *bounds) addPointsLocal(pts []render.Point) {
	if len(pts) == 0 {
		return
	}
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, p := range pts {
		minX = math.Min(minX, p.X)
		minY = math.Min(minY, p.Y)
		maxX = math.Max(maxX, p.X)
		maxY = math.Max(maxY, p.Y)
	}
	b.addLocal(minX, minY, maxX, maxY)
}

// addTextLocal 并入一段以 baseline 为基线的局部坐标文本。
func (b *bounds) addTextLocal(x, baseline float64, s, anchor string, st text.Style) {
	if s == "" {
		return
	}
	w := text.Measure(s, st)
	left := x
	switch anchor {
	case "start":
		left = x
	case "end":
		left = x - w
	default:
		left = x - w/2
	}
	b.addLocal(left, baseline-st.Size*baselineHangingFactor, left+w, baseline+st.Size*0.25)
}

func (b *bounds) width() float64  { return b.maxX - b.minX }
func (b *bounds) height() float64 { return b.maxY - b.minY }
