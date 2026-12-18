package venn

import (
	"fmt"
	"math"
	"strings"

	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// 排版常量。上游按 width/1600 的比例缩放字号，这里改成固定字号，
// 让 800 宽与 400 宽的图都能保持可读。
const (
	titleFontSize  = 16.0
	setLabelSize   = 16.0
	interLabelSize = 14.0
	textNodeSize   = 12.0
	// circleFillOpacity 让重叠区域自然混色（上游 venn.js 的默认 0.35）。
	circleFillOpacity = "0.35"
	// labelRadiusRatio 是集合标签落在圆内的位置比例。
	labelRadiusRatio = 0.62
)

// Render 按上游 vennRenderer.ts 的口径布局并绘制 venn 图。
//
// 布局把每个单元素集合画成一个圆：1 个居中、2 个左右重叠、3 个等边三角形、
// 4 个及以上退化为网格；整组圆随后等比缩放到画布可用区域，因此任何输入都
// 不会越出 viewBox。没有可画的集合时返回 render.EmptySVG()。
func Render(d *Diagram, th render.Theme) (string, error) {
	if d == nil {
		return "", fmt.Errorf("venn: nil diagram")
	}
	th = normalizeTheme(th)
	cfg := d.Config.normalized()
	if len(d.Sets()) == 0 {
		return render.EmptySVG(), nil
	}
	r := &renderer{d: d, th: th, cfg: cfg}
	return r.render(), nil
}

type renderer struct {
	d   *Diagram
	th  render.Theme
	cfg Config
}

// circle 是一个已完成布局的集合圆。
type circle struct {
	set   string
	cx    float64
	cy    float64
	r     float64
	color string
}

func (r *renderer) render() string {
	doc := render.NewDoc()
	doc.SetSize(r.cfg.Width, r.cfg.Height)

	titleHeight := 0.0
	if strings.TrimSpace(r.d.Title) != "" {
		titleHeight = titleFontSize * 1.6
		doc.Text(r.cfg.Width/2, titleFontSize*1.1, r.d.Title, render.TextStyle{
			Family: r.th.FontFamily,
			Size:   titleFontSize,
			Bold:   true,
			Color:  r.th.NodeText,
			Anchor: "middle",
		}, "")
	}

	areaX := r.cfg.Padding
	areaY := r.cfg.Padding + titleHeight
	areaW := r.cfg.Width - 2*r.cfg.Padding
	areaH := r.cfg.Height - 2*r.cfg.Padding - titleHeight
	if areaW <= 0 || areaH <= 0 {
		return render.EmptySVG()
	}

	circles := r.layout(areaX, areaY, areaW, areaH)
	bySet := make(map[string]circle, len(circles))
	for _, c := range circles {
		bySet[c.set] = c
	}

	// 1. 圆（先画，标签压在上面）。
	for _, c := range circles {
		fill, stroke := r.setColors(c)
		doc.Circle(c.cx, c.cy, c.r, fill, stroke, 2, `fill-opacity="`+circleFillOpacity+`"`)
	}

	// 2. 集合标签：沿「圆心相对画布中心」方向落在圆内。
	acx := areaX + areaW/2
	acy := areaY + areaH/2
	for _, c := range circles {
		label := c.set
		for _, s := range r.d.Subsets {
			if len(s.Sets) == 1 && s.Sets[0] == c.set && s.HasLabel {
				label = s.Label
				break
			}
		}
		if label == "" {
			continue
		}
		x, y := labelPos(c, acx, acy)
		size := fitFontSize(label, setLabelSize, c.r*1.7, r.th.FontFamily)
		fill, _ := r.setColors(c)
		doc.Text(x, y+size*0.36, label, render.TextStyle{
			Family: r.th.FontFamily,
			Size:   size,
			Color:  r.textColorFor(fill),
			Anchor: "middle",
		}, "")
	}

	// 3. 交集标签：落在参与集合圆心的质心。
	labelled := make(map[string]bool, len(r.d.Subsets))
	for _, s := range r.d.Subsets {
		if len(s.Sets) < 2 || !s.HasLabel || s.Label == "" {
			continue
		}
		cx, cy, ok := centroid(s.Sets, bySet)
		if !ok {
			continue
		}
		labelled[s.Key()] = true
		color := r.th.NodeText
		if st := r.d.StyleFor(s.Sets); st != nil {
			if v, ok := st["color"]; ok && isColorValue(v) {
				color = v
			}
		}
		doc.Text(cx, cy+interLabelSize*0.36, s.Label, render.TextStyle{
			Family: r.th.FontFamily,
			Size:   interLabelSize,
			Color:  color,
			Anchor: "middle",
		}, "")
	}

	// 4. text 节点：按所属区域分组，在质心处纵向堆叠。
	r.drawTextNodes(doc, bySet, labelled)

	return doc.String()
}

// drawTextNodes 把 text 语句按区域分组后纵向堆叠在区域质心。
//
// 若同一区域已经画了交集标签，文字块整体下移一行，避免两者叠在一起。
func (r *renderer) drawTextNodes(doc *render.Doc, bySet map[string]circle, labelled map[string]bool) {
	if len(r.d.Texts) == 0 {
		return
	}
	groups := make(map[string][]TextNode)
	var order []string
	for _, t := range r.d.Texts {
		k := t.Key()
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], t)
	}
	lh := textNodeSize * text.LineHeightFactor
	for _, k := range order {
		nodes := groups[k]
		cx, cy, ok := centroid(nodes[0].Sets, bySet)
		if !ok {
			continue
		}
		if labelled[k] {
			cy += interLabelSize * 1.2
		}
		start := cy - float64(len(nodes)-1)*lh/2
		for i, n := range nodes {
			label := n.ID
			if n.HasLabel && n.Label != "" {
				label = n.Label
			}
			color := r.th.NodeText
			if st := r.d.StyleFor(n.Sets); st != nil {
				if v, ok := st["color"]; ok && isColorValue(v) {
					color = v
				}
			}
			doc.Text(cx, start+float64(i)*lh+textNodeSize*0.36, label, render.TextStyle{
				Family: r.th.FontFamily,
				Size:   textNodeSize,
				Color:  color,
				Anchor: "middle",
			}, "")
		}
	}
}

// layout 计算每个集合圆的圆心与半径，并等比缩放到可用区域。
func (r *renderer) layout(areaX, areaY, areaW, areaH float64) []circle {
	sets := r.d.Sets()
	sizes := make(map[string]float64, len(sets))
	for _, s := range r.d.Subsets {
		if len(s.Sets) == 1 {
			sizes[s.Sets[0]] = s.Size
		}
	}
	maxSize := 0.0
	for _, s := range sets {
		if v := sizes[s]; v > maxSize {
			maxSize = v
		}
	}
	if maxSize <= 0 {
		maxSize = 1
	}

	unit := make([]circle, len(sets))
	for i, s := range sets {
		rad := 100 * math.Sqrt(sizes[s]/maxSize)
		if rad < 45 {
			rad = 45
		}
		unit[i] = circle{set: s, r: rad, color: r.paletteColor(i)}
	}

	switch n := len(unit); {
	case n == 1:
		unit[0].cx, unit[0].cy = 0, 0
	case n == 2:
		d := 0.55 * (unit[0].r + unit[1].r)
		unit[0].cx, unit[0].cy = -d/2, 0
		unit[1].cx, unit[1].cy = d/2, 0
	case n == 3:
		avg := (unit[0].r + unit[1].r + unit[2].r) / 3
		radius := 0.62 * avg
		for i := 0; i < 3; i++ {
			ang := -math.Pi/2 + float64(i)*2*math.Pi/3
			unit[i].cx = radius * math.Cos(ang)
			unit[i].cy = radius * math.Sin(ang)
		}
	default:
		cols := int(math.Ceil(math.Sqrt(float64(n))))
		rows := (n + cols - 1) / cols
		const spacing = 150.0
		for i := range unit {
			c := i % cols
			row := i / cols
			unit[i].cx = (float64(c) - float64(cols-1)/2) * spacing
			unit[i].cy = (float64(row) - float64(rows-1)/2) * spacing
		}
	}

	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, c := range unit {
		minX = math.Min(minX, c.cx-c.r)
		maxX = math.Max(maxX, c.cx+c.r)
		minY = math.Min(minY, c.cy-c.r)
		maxY = math.Max(maxY, c.cy+c.r)
	}
	bw, bh := maxX-minX, maxY-minY
	scale := 1.0
	if bw > 0 && bh > 0 {
		scale = math.Min(areaW*0.94/bw, areaH*0.94/bh)
	}
	if !(scale > 0) || math.IsInf(scale, 0) || math.IsNaN(scale) {
		scale = 1
	}
	bcx, bcy := (minX+maxX)/2, (minY+maxY)/2
	acx, acy := areaX+areaW/2, areaY+areaH/2
	for i := range unit {
		unit[i].cx = acx + (unit[i].cx-bcx)*scale
		unit[i].cy = acy + (unit[i].cy-bcy)*scale
		unit[i].r *= scale
	}
	return unit
}

// labelPos 返回集合标签的落点：圆心朝画布中心的反方向、圆内 62% 处。
func labelPos(c circle, acx, acy float64) (float64, float64) {
	dx, dy := c.cx-acx, c.cy-acy
	l := math.Hypot(dx, dy)
	if l < 1e-6 {
		dx, dy, l = 0, -1, 1
	}
	return c.cx + dx/l*c.r*labelRadiusRatio, c.cy + dy/l*c.r*labelRadiusRatio
}

// centroid 返回给定集合对应圆心的质心。
func centroid(sets []string, bySet map[string]circle) (float64, float64, bool) {
	var sx, sy float64
	n := 0
	for _, s := range sets {
		c, ok := bySet[s]
		if !ok {
			continue
		}
		sx += c.cx
		sy += c.cy
		n++
	}
	if n == 0 {
		return 0, 0, false
	}
	return sx / float64(n), sy / float64(n), true
}

// fitFontSize 在标签过宽时按比例缩小字号，下限 9。
func fitFontSize(label string, size, maxWidth float64, family string) float64 {
	if maxWidth <= 0 {
		return size
	}
	w := text.Measure(label, text.Style{Family: family, Size: size})
	if w <= maxWidth || w <= 0 {
		return size
	}
	out := size * maxWidth / w
	if out < 9 {
		out = 9
	}
	return out
}

// paletteColor 取调色板中的第 i 个颜色。
func (r *renderer) paletteColor(i int) string {
	p := r.th.Palette
	if len(p) == 0 {
		return r.th.NodeStroke
	}
	return p[i%len(p)]
}

// setColors 返回集合圆的填充与描边，style 语句可以覆盖两者。
func (r *renderer) setColors(c circle) (fill, stroke string) {
	fill, stroke = c.color, c.color
	if st := r.d.StyleFor([]string{c.set}); st != nil {
		if v, ok := st["fill"]; ok && isColorValue(v) {
			fill = v
		}
		if v, ok := st["stroke"]; ok && isColorValue(v) {
			stroke = v
		}
	}
	return fill, stroke
}

// textColorFor 在深/浅两个候选之间选与「圆填充叠在页面底色上」对比度更高的一个。
//
// 圆用 35% 不透明度绘制，实际观感是填充色与页面底色的混色，所以文字色必须
// 按混色后的亮度来挑，否则浅色页面上会得到浅色文字。
func (r *renderer) textColorFor(fill string) string {
	return readableText(blend(fill, r.surface(), 0.35))
}

// surface 返回页面底色：优先用主题的 Background，否则按深浅主题取默认值。
func (r *renderer) surface() string {
	if r.th.Background != "" {
		return r.th.Background
	}
	if r.th.Dark {
		return "#0d1117"
	}
	return "#ffffff"
}

// normalizeTheme 补齐主题的零值字段。
func normalizeTheme(th render.Theme) render.Theme {
	if th.FontFamily == "" {
		th.FontFamily = text.DefaultFamily
	}
	if th.FontSize <= 0 {
		th.FontSize = 13
	}
	if th.NodeText == "" {
		th.NodeText = "#333333"
	}
	if th.NodeStroke == "" {
		th.NodeStroke = "#999999"
	}
	if len(th.Palette) == 0 {
		th.Palette = render.DefaultTheme(th.Dark).Palette
	}
	return th
}
