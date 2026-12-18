package journey

import (
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// 布局常量。它们按上游 journeyRenderer.ts / svgDraw.js 的横向口径取值：
// 任务卡 150×50、卡间距 50、section 色带高 50、分值每档 30 像素。
const (
	defaultPadding = 40.0

	cardWidth  = 150.0
	cardHeight = 50.0
	cardGap    = 50.0
	cardPadX   = 12.0

	bandHeight = 44.0
	bandGap    = 12.0
	bandPadX   = 10.0

	scoreRowHeight = 30.0
	faceRadius     = 15.0

	legendRowH   = 24.0
	legendDotR   = 6.0
	legendTextX  = 18.0
	maxLabelWide = 180.0

	actorDotR     = 5.0
	actorDotStep  = 13.0
	actorDotStart = 12.0

	axisGap  = 18.0
	scoreGap = 26.0
	titleGap = 14.0
)

var brPattern = regexp.MustCompile(`(?i)<br\s*/?>`)

// taskBox 是一张已定位的任务卡。
type taskBox struct {
	task  *Task
	x     float64
	lines []string
}

// sectionBand 是一条已定位的 section 色带。
type sectionBand struct {
	name  string
	x, w  float64
	lines []string
	color string
}

// legendRow 是角色图例里的一行。
type legendRow struct {
	name  string
	lines []string
	y, h  float64
}

type renderer struct {
	d  *Diagram
	th render.Theme

	padding float64
	cardW   float64

	actors     []string
	actorColor map[string]string
	legend     []*legendRow

	legendW float64

	bands       []*sectionBand
	boxes       []*taskBox
	contentL    float64
	bandTop     float64
	cardsTop    float64
	cardsBot    float64
	axisY       float64
	scoreTop    float64
	scoreBot    float64
	titleSize   float64
	titleH      float64
	width       float64
	height      float64
	hasBands    bool
	measureBody text.Style
	measureBold text.Style
}

// Render 按上游 journeyRenderer.ts 的横向口径布局并绘制 journey 图。
// 输出只使用 render 包的保守 SVG 子集，不含 filter、foreignObject、style、
// marker、clipPath 或 use。
func Render(d *Diagram, th render.Theme) (string, error) {
	if d == nil {
		return "", fmt.Errorf("journey: nil diagram")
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
	if len(d.Tasks) == 0 {
		return render.EmptySVG(), nil
	}

	r := &renderer{d: d, th: th}
	r.prepare()
	return r.render(), nil
}

// prepare 完成度量与定位，把结果写回 renderer 的字段。
func (r *renderer) prepare() {
	d := r.d
	r.padding = d.Config.Padding
	if r.padding <= 0 {
		r.padding = defaultPadding
	}

	r.measureBody = text.Style{Family: r.th.FontFamily, Size: r.th.FontSize}
	r.measureBold = text.Style{Family: r.th.FontFamily, Size: r.th.FontSize, Bold: true}
	r.titleSize = r.th.FontSize + 6

	// 1. 角色图例：名字去重排序后按 maxLabelWide 折行，图例宽度取最宽一行，
	// 每行高度按折行后的行数撑开，避免多行名字互相压住。
	r.actors = d.Actors()
	r.actorColor = make(map[string]string, len(r.actors))
	for i, a := range r.actors {
		r.actorColor[a] = r.colorAt(i + 3)
		lines := wrapText(a, r.measureBody, maxLabelWide)
		h := float64(len(lines)) * text.LineHeight(r.measureBody)
		if h < legendRowH {
			h = legendRowH
		}
		r.legend = append(r.legend, &legendRow{name: a, lines: lines, h: h})
		if w := maxLineWidth(lines, r.measureBody); w+legendTextX > r.legendW {
			r.legendW = w + legendTextX
		}
	}

	// 2. 任务卡宽度：先按默认宽度折行，再按实测最宽行撑开。
	r.cardW = cardWidth
	for _, t := range d.Tasks {
		lines := wrapText(t.Name, r.measureBody, cardWidth-2*cardPadX)
		if w := maxLineWidth(lines, r.measureBody); w+2*cardPadX > r.cardW {
			r.cardW = w + 2*cardPadX
		}
	}

	// 3. 水平排布：任务按声明顺序从左到右，section 色带覆盖它的全部任务。
	r.contentL = r.padding + r.legendW
	for i, t := range d.Tasks {
		x := r.contentL + float64(i)*(r.cardW+cardGap)
		r.boxes = append(r.boxes, &taskBox{
			task:  t,
			x:     x,
			lines: wrapText(t.Name, r.measureBody, r.cardW-2*cardPadX),
		})
	}
	r.bands = r.buildBands()
	r.hasBands = len(r.bands) > 0

	// 4. 垂直排布：标题 → section 色带 → 任务卡 → 活动轴 → 分值区。
	if d.Title != "" {
		r.titleH = r.titleSize*text.LineHeightFactor + titleGap
	}
	top := r.padding + r.titleH
	r.bandTop = top
	r.cardsTop = top
	if r.hasBands {
		r.cardsTop = top + bandHeight + bandGap
	}
	r.cardsBot = r.cardsTop + cardHeight
	r.axisY = r.cardsBot + axisGap
	r.scoreTop = r.axisY + scoreGap
	r.scoreBot = r.scoreTop + 5*scoreRowHeight

	r.width = r.contentL + float64(len(r.boxes))*(r.cardW+cardGap) - cardGap + r.padding
	r.height = r.scoreBot + r.padding

	// 5. 图例逐行堆叠；角色很多时把画布高度撑到能放下整列图例。
	y := r.cardsTop
	for _, row := range r.legend {
		row.y = y + row.h/2
		y += row.h
	}
	if y+r.padding > r.height {
		r.height = y + r.padding
	}

	// 6. section 标题按色带宽度折行。
	for _, b := range r.bands {
		inner := b.w - 2*bandPadX
		if inner < 20 {
			inner = 20
		}
		if b.name != "" {
			b.lines = wrapText(b.name, r.measureBold, inner)
		}
	}
}

// buildBands 把连续属于同一 section 的任务归入一条色带。
// 第一个 section 声明之前的任务没有色带（上游会给它们画一条空标签的
// 灰色色带，本包选择不画，避免出现无意义的色块）。
func (r *renderer) buildBands() []*sectionBand {
	var bands []*sectionBand
	for i, box := range r.boxes {
		name := box.task.Section
		if name == "" {
			continue
		}
		if i > 0 && r.boxes[i-1].task.Section == name && len(bands) > 0 {
			b := bands[len(bands)-1]
			b.w = box.x + r.cardW - b.x
			continue
		}
		bands = append(bands, &sectionBand{
			name:  name,
			x:     box.x,
			w:     r.cardW,
			color: r.colorAt(len(bands)),
		})
	}
	return bands
}

func (r *renderer) render() string {
	doc := render.NewDoc()
	doc.SetSize(r.width, r.height)

	r.drawTitle(doc)
	r.drawLegend(doc)
	r.drawBands(doc)
	r.drawTasks(doc)
	r.drawScores(doc)
	r.drawAxis(doc)
	return doc.String()
}

func (r *renderer) drawTitle(doc *render.Doc) {
	if r.d.Title == "" {
		return
	}
	doc.Text(r.padding, r.padding+r.titleSize*0.8, r.d.Title,
		r.textStyle(r.textColor(), true, "start", r.titleSize), `class="journey-title"`)
}

func (r *renderer) drawLegend(doc *render.Doc) {
	for _, row := range r.legend {
		cx := r.padding + legendDotR
		doc.Circle(cx, row.y, legendDotR, r.actorColor[row.name], r.strokeColor(), 1,
			`class="journey-legend-actor"`)
		doc.TextLines(r.padding+legendTextX, row.y, row.lines,
			r.textStyle(r.textColor(), false, "start", 0), `class="journey-legend-label"`)
	}
}

func (r *renderer) drawBands(doc *render.Doc) {
	for _, b := range r.bands {
		doc.Rect(b.x, r.bandTop, b.w, bandHeight, 4, b.color, strokeFor(b.color, r.th.Dark), 1,
			`class="journey-section"`)
		if len(b.lines) == 0 {
			continue
		}
		doc.TextLines(b.x+b.w/2, r.bandTop+bandHeight/2, b.lines,
			r.textStyle(contrastText(b.color), true, "middle", 0), `class="journey-section-label"`)
	}
}

func (r *renderer) drawTasks(doc *render.Doc) {
	for _, box := range r.boxes {
		doc.Rect(box.x, r.cardsTop, r.cardW, cardHeight, 4, r.cardFill(), r.strokeColor(), 1,
			`class="journey-task"`)
		doc.TextLines(box.x+r.cardW/2, r.cardsTop+cardHeight/2, box.lines,
			r.textStyle(r.textColor(), false, "middle", 0), `class="journey-task-label"`)

		// 责任人圆点画在卡片上边缘，与上游 drawTask 的 cy = task.y 一致。
		// 责任人很多时自动缩小间距与半径，保证整排圆点留在卡片宽度内。
		n := len(box.task.Actors)
		if n > 0 {
			step := actorDotStep
			if avail := r.cardW - actorDotStart - actorDotR; n > 1 && float64(n-1)*step > avail {
				step = avail / float64(n-1)
			}
			radius := actorDotR
			if step/2-0.5 < radius {
				radius = math.Max(step/2-0.5, 1)
			}
			for i, a := range box.task.Actors {
				cx := box.x + actorDotStart + float64(i)*step
				doc.Circle(cx, r.cardsTop, radius, r.actorColor[a], r.strokeColor(), 1,
					`class="journey-actor"`)
			}
		}
	}
}

func (r *renderer) drawScores(doc *render.Doc) {
	for _, box := range r.boxes {
		cx := box.x + r.cardW/2
		cy := r.scoreY(box.task.Score)

		// 任务到分值之间的虚线，与上游 task-line 的 4 2 虚线一致。
		doc.Path(fmt.Sprintf("M %.2f %.2f L %.2f %.2f", cx, r.cardsBot, cx, r.scoreBot),
			"none", r.lineColor(), 1, `stroke-dasharray="4,2" class="journey-task-line"`)

		r.drawFace(doc, cx, cy, box.task.Score)

		doc.Text(cx+faceRadius+8, cy+r.th.FontSize*0.36, formatScore(box.task.Score),
			r.textStyle(r.lineColor(), false, "start", 0), `class="journey-score"`)
	}
}

// drawFace 画一张表情：分值 > 3 微笑、< 3 沮丧、= 3 平嘴，
// 与上游 svgDraw.drawFace 的判定一致。
func (r *renderer) drawFace(doc *render.Doc, cx, cy, score float64) {
	doc.Translate(cx, cy, func() {
		doc.Circle(0, 0, faceRadius, r.cardFill(), r.strokeColor(), 1.5, `class="journey-face"`)
		eye := r.textColor()
		doc.Circle(-5, -5, 1.8, eye, "", 0, `class="journey-face-eye"`)
		doc.Circle(5, -5, 1.8, eye, "", 0, `class="journey-face-eye"`)
		switch {
		case score > 3:
			doc.Path("M -6 2 A 6 6 0 0 1 6 2", "none", eye, 1.5, `class="journey-face-mouth"`)
		case score < 3:
			doc.Path("M -6 6 A 6 6 0 0 0 6 6", "none", eye, 1.5, `class="journey-face-mouth"`)
		default:
			doc.Path("M -6 4 L 6 4", "none", eye, 1.5, `class="journey-face-mouth"`)
		}
	})
}

func (r *renderer) drawAxis(doc *render.Doc) {
	x2 := r.width - r.padding
	doc.Path(fmt.Sprintf("M %.2f %.2f L %.2f %.2f", r.contentL, r.axisY, x2-8, r.axisY),
		"none", r.lineColor(), 2, `class="journey-axis"`)
	doc.Polygon([]render.Point{
		{X: x2, Y: r.axisY},
		{X: x2 - 10, Y: r.axisY - 5},
		{X: x2 - 10, Y: r.axisY + 5},
	}, r.lineColor(), "", 0, `class="journey-axis-arrow"`)
}

// scoreY 把 0..5 的分值映射到分值区的纵坐标（5 在最上、0 在最下）。
func (r *renderer) scoreY(score float64) float64 {
	return r.scoreTop + (5-score)*scoreRowHeight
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

func (r *renderer) cardFill() string {
	if r.th.NodeFill != "" {
		return r.th.NodeFill
	}
	if r.th.Dark {
		return "#1f242c"
	}
	return "#eeeeee"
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

func (r *renderer) textColor() string {
	if r.th.NodeText != "" {
		return r.th.NodeText
	}
	if r.th.Dark {
		return "#e6edf3"
	}
	return "#333333"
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

// formatScore 把分值格式化成不带多余小数位的文本。
func formatScore(v float64) string {
	if v == math.Trunc(v) {
		return fmt.Sprintf("%.0f", v)
	}
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", v), "0"), ".")
}

// wrapText 按 `<br>` / `<br/>` 强制换行，再把每段在 maxWidth 内折行。
func wrapText(s string, st text.Style, maxWidth float64) []string {
	parts := brPattern.Split(s, -1)
	var out []string
	for _, part := range parts {
		for _, line := range text.Wrap(part, st, maxWidth) {
			out = append(out, strings.TrimSpace(line))
		}
	}
	if len(out) == 0 {
		out = []string{""}
	}
	return out
}

func maxLineWidth(lines []string, st text.Style) float64 {
	w := 0.0
	for _, ln := range lines {
		if lw := text.Measure(ln, st); lw > w {
			w = lw
		}
	}
	return w
}

// contrastText 按填充色的相对亮度选择深色或白色文字，使色带上的
// 标签在浅色和深色主题下都保持足够对比度。
func contrastText(fill string) string {
	lum, ok := relativeLuminance(fill)
	if !ok {
		return "#1f242c"
	}
	if lum < 0.22 {
		return "#ffffff"
	}
	return "#1f242c"
}

// strokeFor 给色带描边：深色主题下提亮，浅色主题下压暗。
func strokeFor(fill string, dark bool) string {
	rr, gg, bb, ok := parseHexColor(fill)
	if !ok {
		return fill
	}
	mix := func(v, target, t float64) float64 { return v + (target-v)*t }
	if dark {
		rr, gg, bb = mix(rr, 255, 0.25), mix(gg, 255, 0.25), mix(bb, 255, 0.25)
	} else {
		rr, gg, bb = mix(rr, 0, 0.2), mix(gg, 0, 0.2), mix(bb, 0, 0.2)
	}
	return fmt.Sprintf("#%02x%02x%02x", clampByte(rr), clampByte(gg), clampByte(bb))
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

func relativeLuminance(fill string) (float64, bool) {
	r, g, b, ok := parseHexColor(fill)
	if !ok {
		return 0, false
	}
	lin := func(v float64) float64 {
		v /= 255
		if v <= 0.03928 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b), true
}
