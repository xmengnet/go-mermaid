package pie

import (
	"fmt"
	"math"
	"strings"

	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// 布局常量，直接取自 pieRenderer.ts。
const (
	chartMargin    = 40.0
	legendRectSize = 18.0
	legendSpacing  = 4.0
	chartHeight    = 450.0
	chartWidth     = chartHeight

	titleFontSize   = 25.0
	sectionFontSize = 17.0
	legendFontSize  = 17.0
	outerStroke     = 2.0
	sliceStroke     = 2.0
	sliceOpacity    = 0.7
)

// slice 是一个已绘制的扇形（wedge）。
type slice struct {
	label   string
	percent float64 // 占整块饼图的百分比，未取整
	a0, a1  float64 // 弧度，从十二点方向顺时针计算
}

// Render 把饼图绘制成 SVG。输出只使用保守 SVG 子集
// （svgtest 白名单里的元素），浏览器与离屏光栅化器都能画。
func Render(d *Diagram, th render.Theme) (string, error) {
	if d == nil {
		return "", fmt.Errorf("pie: nil diagram")
	}
	if th.Palette == nil {
		th.Palette = render.DefaultTheme(th.Dark).Palette
	}
	if th.FontFamily == "" {
		th.FontFamily = text.DefaultFamily
	}

	textPosition := d.Config.TextPosition
	if textPosition <= 0 || textPosition > 1 {
		textPosition = 0.75 // pie 配置的默认值
	}
	innerHole := d.Config.DonutHole
	if innerHole < 0 || innerHole > 0.9 {
		innerHole = 0
	}
	legendPosition := d.Config.LegendPosition
	if legendPosition == "" {
		legendPosition = "right"
	}

	radius := math.Min(chartWidth, chartHeight)/2 - chartMargin
	total := d.sum()
	slices := computeSlices(d, total)

	// 颜色按输入顺序分配给*所有* section，因此隐藏一个
	// 切片绝不会让其后切片的颜色发生偏移（pieRenderer.spec）。
	colorOf := func(label string) string {
		i := d.index(label)
		if i < 0 {
			i = 0
		}
		return th.Palette[i%len(th.Palette)]
	}

	labelColor := orDefault(th.NodeText, "#333333")
	titleColor := labelColor
	legendColor := labelColor
	// mermaid 的 pieStrokeColor/pieOuterStrokeColor 在所有主题里都是黑色。
	const sliceStrokeColor = "#000000"

	// 先量出 legend 的尺寸，viewBox 才能容纳它。
	legendStyle := text.Style{Family: th.FontFamily, Size: legendFontSize}
	legendLabels := make([]string, len(d.Sections))
	longestTextWidth := 0.0
	for i, s := range d.Sections {
		label := s.Label
		if d.ShowData {
			label = fmt.Sprintf("%s [%s]", s.Label, formatNumber(s.Value))
		}
		legendLabels[i] = label
		if w := text.Measure(label, legendStyle); w > longestTextWidth {
			longestTextWidth = w
		}
	}

	legendHeight := legendRectSize + legendSpacing
	totalLegendHeight := float64(len(d.Sections)) * legendHeight

	chartAndLegendWidth := chartWidth + chartMargin
	chartAndLegendHeight := chartHeight
	pieOffsetX, pieOffsetY := 0.0, 0.0
	var legendX, legendY func(i int) float64

	switch legendPosition {
	case "center":
		offset := legendHeight * float64(len(d.Sections)) / 2
		legendX = func(int) float64 { return -longestTextWidth/2 - (legendRectSize + legendSpacing) }
		legendY = func(i int) float64 { return float64(i)*legendHeight - offset }
	case "top":
		chartAndLegendHeight += totalLegendHeight
		pieOffsetY = totalLegendHeight + legendHeight
		legendX = func(int) float64 { return -longestTextWidth/2 - (legendRectSize + legendSpacing) }
		legendY = func(i int) float64 { return float64(i)*legendHeight - radius }
	case "bottom":
		chartAndLegendHeight += totalLegendHeight
		legendX = func(int) float64 { return -longestTextWidth/2 - (legendRectSize + legendSpacing) }
		legendY = func(i int) float64 { return float64(i)*legendHeight + radius + legendHeight }
	case "left":
		chartAndLegendWidth += legendRectSize + legendSpacing + longestTextWidth
		pieOffsetX = longestTextWidth + legendRectSize + legendSpacing
		offset := legendHeight * float64(len(d.Sections)) / 2
		legendX = func(int) float64 { return -radius - (legendRectSize + legendSpacing) }
		legendY = func(i int) float64 { return float64(i)*legendHeight - offset }
	default: // 默认 "right"
		chartAndLegendWidth += legendRectSize + legendSpacing + longestTextWidth
		offset := legendHeight * float64(len(d.Sections)) / 2
		legendX = func(int) float64 { return 12 * legendRectSize }
		legendY = func(i int) float64 { return float64(i)*legendHeight - offset }
	}

	// 标题以图表正方形为中心，可能超出该正方形，因此
	// 像 pieRenderer.ts 那样加宽 viewBox。
	titleWidth := text.Measure(d.Title, text.Style{Family: th.FontFamily, Size: titleFontSize})
	titleLeft := chartWidth/2 - titleWidth/2
	titleRight := chartWidth/2 + titleWidth/2
	viewBoxX := math.Min(0, titleLeft)
	viewBoxRight := math.Max(chartAndLegendWidth, titleRight)
	totalWidth := viewBoxRight - viewBoxX

	doc := render.NewDoc()
	doc.MinX = viewBoxX
	doc.MinY = 0
	doc.SetSize(totalWidth, chartAndLegendHeight)

	if th.Background != "" {
		doc.Rect(viewBoxX, 0, totalWidth, chartAndLegendHeight, 0, th.Background, "", 0, "")
	}

	doc.Group(`class="pie"`, func() {
		doc.Translate(chartWidth/2, chartHeight/2, func() {
			// 外圈：半径 + outerStrokeWidth/2，不填充。
			doc.Circle(0, 0, radius+outerStroke/2, "none", sliceStrokeColor, outerStroke, `class="pieOuterCircle"`)

			doc.Translate(pieOffsetX, pieOffsetY, func() {
				// 绘制顺序：先画所有扇形，再画所有百分比标签。
				// 若逐个扇形地画，后画切片的黑色边框会横穿
				// 先画切片的标签——把细切片放在带标签的切片
				// 旁边时必然如此。
				for _, s := range slices {
					doc.Path(arcPath(s.a0, s.a1, innerHole*radius, radius),
						colorOf(s.label), sliceStrokeColor, sliceStroke,
						fmt.Sprintf(`opacity="%s" class="pieCircle"`, render.Number(sliceOpacity)))
				}
				for _, s := range slices {
					// 百分比标签位于半径方向 textPosition 处。对
					// 窄扇形来说，默认半径处的弧比文字还窄，所以
					// 把标签向外推，直到弧能容纳它（上限取在
					// 外圈之前），而不是让它压在
					// 切片边界上。
					label := fmt.Sprintf("%d%%", int(math.Round(s.percent)))
					lx, ly := labelPoint(s, radius, textPosition, innerHole, label, sectionFontSize, th)
					doc.Text(lx, ly+sectionFontSize*0.35, label,
						render.TextStyle{
							Family: th.FontFamily, Size: sectionFontSize,
							Color: sliceLabelColor(colorOf(s.label), th),
						},
						`class="slice"`)
				}
			})

			// 标题：在已平移的 group 中位于 (0, -(height-50)/2)。
			if d.Title != "" {
				doc.Text(0, -(chartHeight-50)/2, d.Title,
					render.TextStyle{Family: th.FontFamily, Size: titleFontSize, Color: titleColor},
					`class="pieTitleText"`)
			}

			// legend 最后画，每行的色块先于它对应的文字。
			for i, s := range d.Sections {
				lx, ly := legendX(i), legendY(i)
				fill := colorOf(s.Label)
				doc.Translate(lx, ly, func() {
					doc.Rect(0, 0, legendRectSize, legendRectSize, 0, fill, fill, 1, `class="legend"`)
					doc.Text(legendRectSize+legendSpacing, legendRectSize-legendSpacing, legendLabels[i],
						render.TextStyle{Family: th.FontFamily, Size: legendFontSize, Color: legendColor, Anchor: "start"},
						`class="legendText"`)
				})
			}
		})
	})

	return doc.String(), nil
}

// computeSlices 移植 createPieArcs 与 pieRenderer.ts 的第二个过滤器：
// 占总和不到 1% 的 section 会在 d3 的 pie() 运行之前被丢弃，因此
// 剩下的扇形依然填满整个圆。
func computeSlices(d *Diagram, total float64) []slice {
	if total <= 0 {
		return nil
	}
	var kept []Section
	keptSum := 0.0
	for _, s := range d.Sections {
		if s.Value/total*100 >= 1 {
			kept = append(kept, s)
			keptSum += s.Value
		}
	}
	if keptSum <= 0 {
		return nil
	}
	out := make([]slice, 0, len(kept))
	angle := 0.0
	for _, s := range kept {
		span := s.Value / keptSum * 2 * math.Pi
		out = append(out, slice{
			label:   s.Label,
			percent: s.Value / total * 100,
			a0:      angle,
			a1:      angle + span,
		})
		angle += span
	}
	return out
}

// pointAt 返回 d3 圆弧在角度 a（从十二点方向顺时针）
// 与半径 r 处的坐标。
func pointAt(a, r float64) (float64, float64) {
	return r * math.Sin(a), -r * math.Cos(a)
}

// arcPath 生成与 d3 的圆弧生成器为饼图扇形（可带
// donut 孔）产出的相同路径数据。
func arcPath(a0, a1, inner, outer float64) string {
	if a1-a0 >= 2*math.Pi-1e-9 {
		// 整圆：用两段半圆弧拼成。
		return fmt.Sprintf("M0,%.2fA%.2f,%.2f 0 1 1 0,%.2fA%.2f,%.2f 0 1 1 0,%.2fZ",
			-outer, outer, outer, outer, outer, outer, -outer)
	}
	x0, y0 := pointAt(a0, outer)
	x1, y1 := pointAt(a1, outer)
	large := 0
	if a1-a0 > math.Pi {
		large = 1
	}
	var b strings.Builder
	fmt.Fprintf(&b, "M%.2f,%.2fA%.2f,%.2f 0 %d 1 %.2f,%.2f", x0, y0, outer, outer, large, x1, y1)
	if inner > 0 {
		ix1, iy1 := pointAt(a1, inner)
		ix0, iy0 := pointAt(a0, inner)
		fmt.Fprintf(&b, "L%.2f,%.2fA%.2f,%.2f 0 %d 0 %.2f,%.2fZ", ix1, iy1, inner, inner, large, ix0, iy0)
	} else {
		b.WriteString("L0,0Z")
	}
	return b.String()
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

// sliceLabelColor 为扇形填充色挑选百分比标签颜色：浅色扇形上用
// 深色文字，深色扇形上用浅色文字。扇形以 sliceOpacity 绘制，若
// 只看主题色就会得到无法辨认的搭配（白色压 Mermaid 的黄色、近白色
// 压深色主题的橙色）；从填充色推导标签颜色可让两种主题都清晰可读。
func sliceLabelColor(fill string, th render.Theme) string {
	r, g, b, ok := parseHexColor(fill)
	if !ok {
		return orDefault(th.NodeText, "#333333")
	}
	// sRGB 相对亮度，采用 Rec. 709 权重。
	lum := (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)) / 255
	if lum > 0.55 {
		return "#1f2328"
	}
	return "#ffffff"
}

// parseHexColor 解析 "#rgb" 与 "#rrggbb"；命名颜色和 rgb() 则回退到
// 主题文字颜色。
func parseHexColor(s string) (r, g, b int, ok bool) {
	if len(s) < 4 || s[0] != '#' {
		return 0, 0, 0, false
	}
	hex := s[1:]
	if len(hex) == 3 {
		hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
	}
	if len(hex) != 6 {
		return 0, 0, 0, false
	}
	v := 0
	for i := 0; i < 6; i++ {
		c := hex[i]
		var d int
		switch {
		case c >= '0' && c <= '9':
			d = int(c - '0')
		case c >= 'a' && c <= 'f':
			d = int(c-'a') + 10
		case c >= 'A' && c <= 'F':
			d = int(c-'A') + 10
		default:
			return 0, 0, 0, false
		}
		v = v*16 + d
	}
	return (v >> 16) & 0xff, (v >> 8) & 0xff, v & 0xff, true
}

// labelPoint 为百分比标签选择半径：即配置的 textPosition，
// 当窄扇形的弧比标签还窄时向外移动。半径最后 8% 留给
// 外圈描边。
func labelPoint(s slice, radius, textPosition, innerHole float64, label string, fontSize float64, th render.Theme) (float64, float64) {
	angle := s.a1 - s.a0
	r := radius * textPosition
	if angle > 0.001 {
		tw := text.Measure(label, text.Style{Family: th.FontFamily, Size: fontSize})
		need := (tw + 6) / angle
		if need > r {
			r = math.Min(need, radius*0.92)
		}
	}
	if innerHole > 0 {
		minR := radius*innerHole + fontSize
		if r < minR {
			r = math.Min(minR, radius*0.92)
		}
	}
	return pointAt((s.a0+s.a1)/2, r)
}
