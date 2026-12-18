package quadrant

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// 布局常量。它们按上游 quadrantBuilder.ts 的口径取值：画布默认 500×500，
// 象限方框外侧留 5 像素，外框 2 像素、内部分割线 1 像素。
const (
	defaultChartSize = 500.0
	minQuadrantSize  = 20.0
	labelEdgeMargin  = 4.0
)

type renderer struct {
	d   *Diagram
	th  render.Theme
	cfg Config

	showX, showY, showTitle bool
	xPos                    string

	xAxisTop, xAxisBottom float64
	yAxisLeft, yAxisRight float64
	titleSpace            float64

	left, top, width, height float64
	halfW, halfH             float64
}

// Render 按上游 quadrantBuilder.ts / quadrantRenderer.ts 的口径布局并绘制
// quadrantChart。输出只使用 render 包的保守 SVG 子集，不含 filter、
// foreignObject、style、marker、clipPath 或 use。
func Render(d *Diagram, th render.Theme) (string, error) {
	if d == nil {
		return "", fmt.Errorf("quadrant: nil diagram")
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
	r := &renderer{d: d, th: th, cfg: d.Config.withDefaults()}
	r.layout()
	return r.render(), nil
}

// layout 计算象限方框的位置与尺寸，口径与上游 calculateSpace 一致。
func (r *renderer) layout() {
	c := r.cfg
	r.showX = r.d.XAxisLeft != "" || r.d.XAxisRight != ""
	r.showY = r.d.YAxisBottom != "" || r.d.YAxisTop != ""
	r.showTitle = r.d.Title != ""

	// 图中有数据点时，上游强制把 x 轴标签放到方框下方。
	r.xPos = c.XAxisPosition
	if len(r.d.Points) > 0 {
		r.xPos = "bottom"
	}

	if r.showX {
		space := c.XAxisLabelPadding*2 + c.XAxisLabelFontSize
		if r.xPos == "top" {
			r.xAxisTop = space
		} else {
			r.xAxisBottom = space
		}
	}
	if r.showY {
		space := c.YAxisLabelPadding*2 + c.YAxisLabelFontSize
		if c.YAxisPosition == "right" {
			r.yAxisRight = space
		} else {
			r.yAxisLeft = space
		}
	}
	if r.showTitle {
		r.titleSpace = c.TitleFontSize + c.TitlePadding*2
	}

	r.left = c.QuadrantPadding + r.yAxisLeft
	r.top = c.QuadrantPadding + r.xAxisTop + r.titleSpace
	r.width = c.ChartWidth - 2*c.QuadrantPadding - r.yAxisLeft - r.yAxisRight
	r.height = c.ChartHeight - 2*c.QuadrantPadding - r.xAxisTop - r.xAxisBottom - r.titleSpace

	// 极端配置（画布过小）下保证方框仍有可绘制面积，并且不越出画布。
	if r.width < minQuadrantSize {
		r.width = minQuadrantSize
	}
	if r.height < minQuadrantSize {
		r.height = minQuadrantSize
	}
	if r.left+r.width > c.ChartWidth {
		r.left = math.Max(0, c.ChartWidth-r.width)
	}
	if r.top+r.height > c.ChartHeight {
		r.top = math.Max(0, c.ChartHeight-r.height)
	}
	r.halfW = r.width / 2
	r.halfH = r.height / 2
}

func (r *renderer) render() string {
	doc := render.NewDoc()
	doc.SetSize(r.cfg.ChartWidth, r.cfg.ChartHeight)

	r.drawQuadrants(doc)
	r.drawBorders(doc)
	r.drawAxisLabels(doc)
	r.drawPoints(doc)
	r.drawTitle(doc)
	return doc.String()
}

// quadrantBox 是一个已定位的象限。
type quadrantBox struct {
	x, y  float64
	text  string
	fill  string
	index int
}

func (r *renderer) quadrants() []quadrantBox {
	fills := r.quadrantFills()
	return []quadrantBox{
		{r.left + r.halfW, r.top, r.d.Quadrants[0], fills[0], 1},
		{r.left, r.top, r.d.Quadrants[1], fills[1], 2},
		{r.left, r.top + r.halfH, r.d.Quadrants[2], fills[2], 3},
		{r.left + r.halfW, r.top + r.halfH, r.d.Quadrants[3], fills[3], 4},
	}
}

func (r *renderer) drawQuadrants(doc *render.Doc) {
	style := r.textStyle(r.textColor(), false, "middle", r.cfg.QuadrantLabelFontSize)
	for _, q := range r.quadrants() {
		doc.Rect(q.x, q.y, r.halfW, r.halfH, 0, q.fill, "", 0,
			fmt.Sprintf(`class="quadrant quadrant-%d"`, q.index))
		if q.text == "" {
			continue
		}
		tx := q.x + r.halfW/2
		ty := q.y + r.halfH/2
		if len(r.d.Points) > 0 {
			// 有点时象限标题贴在象限顶边，与上游 quadrantTextTopPadding 一致。
			ty = q.y + r.cfg.QuadrantTextTopPadding + r.cfg.QuadrantLabelFontSize*0.8
		}
		doc.Text(tx, ty, q.text, style, `class="quadrant-label"`)
	}
}

func (r *renderer) drawBorders(doc *render.Doc) {
	ext := r.strokeColor()
	int := r.lineColor()
	extW := r.cfg.ExternalBorderWidth
	intW := r.cfg.InternalBorderWidth
	half := extW / 2

	line := func(x1, y1, x2, y2 float64, stroke string, w float64, class string) {
		doc.Path(fmt.Sprintf("M %.2f %.2f L %.2f %.2f", x1, y1, x2, y2), "none", stroke, w, class)
	}
	// 外框：上、右、下、左。
	line(r.left-half, r.top, r.left+r.width+half, r.top, ext, extW, `class="quadrant-border"`)
	line(r.left+r.width, r.top+half, r.left+r.width, r.top+r.height-half, ext, extW, `class="quadrant-border"`)
	line(r.left-half, r.top+r.height, r.left+r.width+half, r.top+r.height, ext, extW, `class="quadrant-border"`)
	line(r.left, r.top+half, r.left, r.top+r.height-half, ext, extW, `class="quadrant-border"`)
	// 内部分割线：竖、横。
	line(r.left+r.halfW, r.top+half, r.left+r.halfW, r.top+r.height-half, int, intW, `class="quadrant-divider"`)
	line(r.left+half, r.top+r.halfH, r.left+r.width-half, r.top+r.halfH, int, intW, `class="quadrant-divider"`)
}

func (r *renderer) drawAxisLabels(doc *render.Doc) {
	c := r.cfg
	bothX := r.d.XAxisRight != ""
	bothY := r.d.YAxisTop != ""

	xStyle := r.textStyle(r.textColor(), false, "middle", c.XAxisLabelFontSize)
	var xBaseline float64
	if r.xPos == "top" {
		xBaseline = c.XAxisLabelPadding + r.titleSpace + c.XAxisLabelFontSize*0.8
	} else {
		xBaseline = c.XAxisLabelPadding + r.top + r.height + c.QuadrantPadding + c.XAxisLabelFontSize*0.8
	}
	if r.d.XAxisLeft != "" && r.showX {
		x := r.left
		anchor := "start"
		if bothX {
			x = r.left + r.halfW/2
			anchor = "middle"
		}
		x = r.clampLabelX(r.d.XAxisLeft, c.XAxisLabelFontSize, x, anchor)
		doc.Text(x, xBaseline, r.d.XAxisLeft, r.textStyle(r.textColor(), false, anchor, c.XAxisLabelFontSize),
			`class="quadrant-axis-label"`)
	}
	if r.d.XAxisRight != "" && r.showX {
		x := r.clampLabelX(r.d.XAxisRight, c.XAxisLabelFontSize, r.left+r.halfW+r.halfW/2, "middle")
		doc.Text(x, xBaseline, r.d.XAxisRight, xStyle, `class="quadrant-axis-label"`)
	}

	if !r.showY {
		return
	}
	// y 轴标签旋转 -90 度：基线沿竖直方向，字形向 +x 方向展开。
	var xPos float64
	if c.YAxisPosition == "right" {
		xPos = c.ChartWidth - c.YAxisLabelPadding - c.YAxisLabelFontSize*0.2
	} else {
		xPos = c.YAxisLabelPadding + c.YAxisLabelFontSize*0.8
	}
	yStyle := r.textStyle(r.textColor(), false, "start", c.YAxisLabelFontSize)
	if r.d.YAxisBottom != "" {
		y := r.top + r.height
		if bothY {
			y -= r.halfH / 2
		}
		r.rotatedText(doc, xPos, r.clampRotatedY(r.d.YAxisBottom, c.YAxisLabelFontSize, y), r.d.YAxisBottom, yStyle,
			`class="quadrant-axis-label"`)
	}
	if r.d.YAxisTop != "" {
		y := r.top + r.halfH
		if bothY {
			y -= r.halfH / 2
		}
		r.rotatedText(doc, xPos, r.clampRotatedY(r.d.YAxisTop, c.YAxisLabelFontSize, y), r.d.YAxisTop, yStyle,
			`class="quadrant-axis-label"`)
	}
}

// clampLabelX 把水平标签夹在画布左右边界内，避免长标签越出 viewBox。
func (r *renderer) clampLabelX(s string, size, x float64, anchor string) float64 {
	w := text.Measure(s, text.Style{Family: r.th.FontFamily, Size: size})
	switch anchor {
	case "start":
		if max := r.cfg.ChartWidth - w - labelEdgeMargin; x > max {
			x = math.Max(max, labelEdgeMargin)
		}
	case "middle":
		if min := w/2 + labelEdgeMargin; x < min {
			x = min
		}
		if max := r.cfg.ChartWidth - w/2 - labelEdgeMargin; x > max {
			x = math.Max(max, w/2+labelEdgeMargin)
		}
	}
	return x
}

// clampRotatedY 保证旋转后的 y 轴标签不会顶出画布上边界。
func (r *renderer) clampRotatedY(s string, size, y float64) float64 {
	w := text.Measure(s, text.Style{Family: r.th.FontFamily, Size: size})
	if y < w {
		y = math.Min(w, r.cfg.ChartHeight-labelEdgeMargin)
	}
	return y
}

// rotatedText 画一段逆时针旋转 90 度的文字（y 轴标签）。
func (r *renderer) rotatedText(doc *render.Doc, x, y float64, s string, st render.TextStyle, extra string) {
	doc.Transform(fmt.Sprintf("rotate(-90 %.2f %.2f)", x, y), func() {
		doc.Text(x, y, s, st, extra)
	})
}

func (r *renderer) drawPoints(doc *render.Doc) {
	c := r.cfg
	for _, p := range r.d.Points {
		styles := r.pointStyles(p)
		cx := r.left + p.X*r.width
		cy := r.top + (1-p.Y)*r.height

		radius := c.PointRadius
		if v, ok := styles["radius"]; ok {
			if f, err := strconv.ParseFloat(v, 64); err == nil && f >= 0 {
				radius = f
			}
		}
		fill := r.pointColor()
		if v, ok := styles["color"]; ok {
			fill = v
		}
		stroke := ""
		strokeWidth := 0.0
		if v, ok := styles["stroke-width"]; ok {
			if f, err := strconv.ParseFloat(strings.TrimSuffix(v, "px"), 64); err == nil {
				strokeWidth = f
			}
		}
		// 与上游一致：没有 stroke-width 时 stroke-color 不起作用。
		if v, ok := styles["stroke-color"]; ok && strokeWidth > 0 {
			stroke = v
		}
		doc.Circle(cx, cy, radius, fill, stroke, strokeWidth, `class="quadrant-point"`)

		if p.Label == "" {
			continue
		}
		labelY := cy + radius + c.PointTextPadding + c.PointLabelFontSize*0.8
		if labelY > c.ChartHeight-labelEdgeMargin {
			labelY = cy - radius - c.PointTextPadding
		}
		if labelY < c.PointLabelFontSize {
			labelY = c.PointLabelFontSize
		}
		// 标签以点为中心，但整体夹在画布左右边界内。
		labelW := text.Measure(p.Label, text.Style{Family: r.th.FontFamily, Size: c.PointLabelFontSize})
		labelX := cx
		if min := labelW/2 + labelEdgeMargin; labelX < min {
			labelX = min
		}
		if max := c.ChartWidth - labelW/2 - labelEdgeMargin; labelX > max {
			labelX = math.Max(max, labelW/2+labelEdgeMargin)
		}
		doc.Text(labelX, labelY, p.Label,
			r.textStyle(r.textColor(), false, "middle", c.PointLabelFontSize), `class="quadrant-point-label"`)
	}
}

// pointStyles 合并类样式与点上的直接样式，直接样式优先
// （与上游「直接样式 > 类样式 > 主题」的优先级一致）。
func (r *renderer) pointStyles(p *Point) map[string]string {
	var out map[string]string
	if p.Class != "" {
		if def := r.d.Classes[p.Class]; def != nil {
			out = make(map[string]string, len(def.Styles))
			for k, v := range def.Styles {
				out[k] = v
			}
		}
	}
	if len(p.Styles) > 0 {
		if out == nil {
			out = make(map[string]string, len(p.Styles))
		}
		for k, v := range p.Styles {
			out[k] = v
		}
	}
	return out
}

func (r *renderer) drawTitle(doc *render.Doc) {
	if r.d.Title == "" {
		return
	}
	doc.Text(r.cfg.ChartWidth/2, r.cfg.TitlePadding+r.cfg.TitleFontSize*0.8, r.d.Title,
		r.textStyle(r.textColor(), true, "middle", r.cfg.TitleFontSize), `class="quadrant-title"`)
}

// quadrantFills 由调色板首色向背景色混合出四档浅色，对应上游
// quadrant1Fill..quadrant4Fill 逐级变浅的口径。
func (r *renderer) quadrantFills() [4]string {
	base := r.colorAt(0)
	bg := r.background()
	return [4]string{
		mixHex(base, bg, 0.72),
		mixHex(base, bg, 0.80),
		mixHex(base, bg, 0.88),
		mixHex(base, bg, 0.94),
	}
}

func (r *renderer) background() string {
	if r.th.Background != "" {
		return r.th.Background
	}
	if r.th.Dark {
		return "#0d1117"
	}
	return "#ffffff"
}

func (r *renderer) colorAt(i int) string {
	pal := r.th.Palette
	if len(pal) == 0 {
		return "#4e79a7"
	}
	if i < 0 {
		i = 0
	}
	return pal[i%len(pal)]
}

func (r *renderer) pointColor() string {
	if r.th.Accent != "" {
		return r.th.Accent
	}
	return r.colorAt(2)
}

func (r *renderer) textColor() string {
	if r.th.NodeText != "" {
		return r.th.NodeText
	}
	if r.th.Dark {
		return "#e6edf3"
	}
	return "#333333"
}

func (r *renderer) strokeColor() string {
	if r.th.NodeStroke != "" {
		return r.th.NodeStroke
	}
	if r.th.Dark {
		return "#4b5563"
	}
	return "#999999"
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

// textStyle 组装绘制用的文本样式；size 为 0 时使用主题字号。
func (r *renderer) textStyle(color string, bold bool, anchor string, size float64) render.TextStyle {
	if size <= 0 {
		size = r.th.FontSize
	}
	return render.TextStyle{
		Family: r.th.FontFamily,
		Size:   size,
		Bold:   bold,
		Color:  color,
		Anchor: anchor,
	}
}

// mixHex 把 a 向 b 混合 t（0..1），任一颜色解析失败时原样返回 a。
func mixHex(a, b string, t float64) string {
	ar, ag, ab, ok := parseHexColor(a)
	if !ok {
		return a
	}
	br, bg, bb, ok := parseHexColor(b)
	if !ok {
		return a
	}
	mix := func(x, y float64) uint8 {
		return clampByte(x + (y-x)*t)
	}
	return fmt.Sprintf("#%02x%02x%02x", mix(ar, br), mix(ag, bg), mix(ab, bb))
}

func clampByte(v float64) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(math.Round(v))
}

func parseHexColor(s string) (r, g, b float64, ok bool) {
	s = strings.TrimSpace(s)
	if len(s) == 4 && s[0] == '#' {
		s = string([]byte{'#', s[1], s[1], s[2], s[2], s[3], s[3]})
	}
	if len(s) != 7 || s[0] != '#' {
		return 0, 0, 0, false
	}
	parse := func(sub string) (float64, bool) {
		var v uint64
		for i := 0; i < len(sub); i++ {
			c := sub[i]
			var d uint64
			switch {
			case c >= '0' && c <= '9':
				d = uint64(c - '0')
			case c >= 'a' && c <= 'f':
				d = uint64(c-'a') + 10
			case c >= 'A' && c <= 'F':
				d = uint64(c-'A') + 10
			default:
				return 0, false
			}
			v = v*16 + d
		}
		return float64(v), true
	}
	var ok1, ok2, ok3 bool
	if r, ok1 = parse(s[1:3]); !ok1 {
		return 0, 0, 0, false
	}
	if g, ok2 = parse(s[3:5]); !ok2 {
		return 0, 0, 0, false
	}
	if b, ok3 = parse(s[5:7]); !ok3 {
		return 0, 0, 0, false
	}
	return r, g, b, true
}
