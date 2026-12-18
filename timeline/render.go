package timeline

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// 布局常量。它们按上游 timelineRenderer.ts / svgDraw.js 的横向口径取值：
// 单列文本按固定宽度折行，卡片圆角 6，事件行之间留 10 像素。
const (
	defaultPadding = 50.0

	maxTextWidth = 180.0 // 单列文本（period / event）折行宽度
	minColWidth  = 130.0 // 一列的最小宽度（含左右内边距）
	colPadX      = 12.0  // 卡片左右内边距
	colGap       = 20.0  // 相邻列之间的空隙；section 色带会跨过内部空隙

	bandPadX      = 12.0 // section 色带左右内边距
	bandPadY      = 10.0 // section 色带上下内边距
	minBandH      = 44.0
	periodGap     = 18.0 // section 色带与 period 行之间
	eventBlockGap = 16.0 // period 行与事件块之间
	cardPadX      = 10.0 // period / event 卡片左右内边距（仅用于测量说明）
	cardPadY      = 10.0 // 卡片上下内边距
	minCardH      = 42.0
	eventRowGap   = 10.0 // 事件行之间

	cornerRadius  = 6.0
	axisGap       = 28.0
	axisStroke    = 3.0
	axisHalf      = 6.0 // 箭头半高
	axisArrow     = 14.0
	connectorTail = 8.0 // 连接虚线越过最后一张事件卡的长度
	titleGap      = 18.0
)

var brPattern = regexp.MustCompile(`(?i)<br\s*/?>`)

// column 是布局后的一列：对应一个 period（或空 section 的占位列）。
type column struct {
	task    *Task
	idx     int // 全局列下标，用作 data-col
	section int // 所属 section 下标，-1 表示第一个 section 之前
	x, w    float64
	color   string

	periodLines []string
	eventLines  [][]string
}

// band 是一条 section 色带。没有 section 的图只有一条不绘制的伪色带，
// 颜色改为按列分配。
type band struct {
	index   int // section 下标；伪色带与隐式前导段为 -1
	ordinal int // 在 bands 中的序号，决定调色板取色位置
	title   string
	draw    bool
	cols    []*column
	lines   []string
	x, w    float64
	height  float64
	color   string
}

type renderer struct {
	d  *Diagram
	th render.Theme
}

// Render 按上游 timelineRenderer.ts 的横向时间轴口径布局并绘制 timeline 图。
// 输出只使用 render 包的保守 SVG 子集，不含 filter、foreignObject、style、
// marker、clipPath 或 use。
func Render(d *Diagram, th render.Theme) (string, error) {
	if d == nil {
		return "", fmt.Errorf("timeline: nil diagram")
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
	if len(d.Tasks) == 0 && len(d.Sections) == 0 {
		return render.EmptySVG(), nil
	}

	r := &renderer{d: d, th: th}
	return r.render()
}

func (r *renderer) render() (string, error) {
	d := r.d
	padding := d.Config.Padding
	if padding <= 0 {
		padding = defaultPadding
	}
	hasSections := len(d.Sections) > 0

	bands := r.buildBands(hasSections)

	periodStyle := r.boldStyle()
	eventStyle := r.bodyStyle()

	// 1. 度量列宽：period 与 event 都按 maxTextWidth 折行，列宽取两者
	// 实测宽度的最大值并加上内边距。
	for _, b := range bands {
		for _, c := range b.cols {
			if c.task == nil {
				continue
			}
			c.periodLines = wrapText(c.task.Period, periodStyle, maxTextWidth)
			pw := maxLineWidth(c.periodLines, periodStyle)
			ew := 0.0
			for _, ev := range c.task.Events {
				lines := wrapText(ev, eventStyle, maxTextWidth)
				c.eventLines = append(c.eventLines, lines)
				if w := maxLineWidth(lines, eventStyle); w > ew {
					ew = w
				}
			}
			contentW := math.Max(pw, ew)
			c.w = math.Max(minColWidth, contentW+2*colPadX)
		}
		// 空 section 也占据一列宽，色带仍然可见。
		if b.draw && len(b.cols) == 0 {
			b.cols = append(b.cols, &column{w: minColWidth})
		}
	}

	// 2. 水平排布：列按声明顺序从左到右，section 色带的宽度覆盖它的
	// 全部列（包括列之间的空隙），相邻色带之间留 colGap。
	x := padding
	globalCol := 0
	for bi, b := range bands {
		b.x = x
		for ci, c := range b.cols {
			if ci > 0 {
				x += colGap
			}
			c.x = x
			c.idx = globalCol
			globalCol++
			x += c.w
		}
		b.w = x - b.x
		if bi < len(bands)-1 {
			x += colGap
		}
	}
	contentRight := x

	// 3. section 标题折行与统一色带高度。
	sectionStyle := r.boldStyle()
	maxBandH := 0.0
	if hasSections {
		for _, b := range bands {
			if !b.draw {
				continue
			}
			if b.title != "" {
				inner := b.w - 2*bandPadX
				if inner < 20 {
					inner = 20
				}
				b.lines = wrapText(b.title, sectionStyle, inner)
			}
			h := float64(len(b.lines))*text.LineHeight(sectionStyle) + 2*bandPadY
			if h < minBandH {
				h = minBandH
			}
			b.height = h
			if h > maxBandH {
				maxBandH = h
			}
		}
	}

	// 4. 统一的 period 行高度与逐行事件高度。同一事件行在不同列之间
	// 共用最大高度，保证按行顶对齐且互不重叠。
	periodLineH := text.LineHeight(periodStyle)
	maxPeriodH := 0.0
	hasTasks := false
	maxRows := 0
	for _, b := range bands {
		for _, c := range b.cols {
			if c.task == nil {
				continue
			}
			hasTasks = true
			h := float64(len(c.periodLines))*periodLineH + 2*cardPadY
			if h < minCardH {
				h = minCardH
			}
			if h > maxPeriodH {
				maxPeriodH = h
			}
			if n := len(c.task.Events); n > maxRows {
				maxRows = n
			}
		}
	}
	eventLineH := text.LineHeight(eventStyle)
	rowHeights := make([]float64, maxRows)
	if hasTasks {
		for _, b := range bands {
			for _, c := range b.cols {
				if c.task == nil {
					continue
				}
				for ri, lines := range c.eventLines {
					h := float64(len(lines))*eventLineH + 2*cardPadY
					if h < minCardH {
						h = minCardH
					}
					if h > rowHeights[ri] {
						rowHeights[ri] = h
					}
				}
			}
		}
	}

	// 5. 垂直排布：标题 → section 色带 → period 卡片 → 事件行 → 时间轴。
	titleSize := r.th.FontSize * 1.7
	if titleSize < 16 {
		titleSize = 16
	}
	titleStyle := text.Style{Family: r.th.FontFamily, Size: titleSize, Bold: true}

	y := padding
	titleBaseline := 0.0
	if d.Title != "" {
		titleBaseline = y + titleSize
		y = titleBaseline + titleGap
	}
	contentTop := y
	bandTop := contentTop
	bandBottom := contentTop
	if hasSections {
		bandBottom = bandTop + maxBandH
	}
	periodTop := bandBottom
	if hasSections {
		periodTop += periodGap
	}
	periodBottom := periodTop + maxPeriodH
	eventTop := periodBottom
	eventsBottom := periodBottom
	rowY := make([]float64, maxRows)
	if maxRows > 0 {
		eventTop = periodBottom + eventBlockGap
		cy := eventTop
		for ri := range rowHeights {
			rowY[ri] = cy
			cy += rowHeights[ri] + eventRowGap
		}
		eventsBottom = cy - eventRowGap
	}
	axisY := eventsBottom + axisGap
	height := axisY + axisHalf + padding

	// 6. 画布尺寸：容纳列、时间轴箭头与标题。
	titleW := 0.0
	if d.Title != "" {
		titleW = text.Measure(d.Title, titleStyle)
	}
	totalW := math.Max(contentRight+axisArrow+padding, titleW+2*padding)

	doc := render.NewDoc()
	doc.SetSize(totalW, height)

	if r.th.Background != "" {
		doc.Rect(0, 0, totalW, height, 0, r.th.Background, "", 0, `class="timeline-background"`)
	}

	lineColor := r.lineColor()
	titleColor := r.textColor()

	// 先画连接虚线，卡片与色带会盖住它们，只在间隙中露出。
	for _, b := range bands {
		for _, c := range b.cols {
			if c.task == nil || len(c.eventLines) == 0 {
				continue
			}
			cx := c.x + c.w/2
			y1 := periodBottom
			y2 := eventsBottom + connectorTail
			if y2 <= y1 {
				continue
			}
			doc.Path(
				"M "+render.Number(cx)+" "+render.Number(y1)+" L "+render.Number(cx)+" "+render.Number(y2),
				"none", lineColor, 1.5,
				`class="timeline-connector" stroke-dasharray="4,4"`,
			)
		}
	}

	// section 色带（每条色带是一整块矩形，覆盖该 section 的所有列）。
	if hasSections {
		for _, b := range bands {
			if !b.draw {
				continue
			}
			stroke := strokeFor(b.color, r.th.Dark)
			doc.Rect(b.x, bandTop, b.w, maxBandH, cornerRadius, b.color, stroke, 1.5,
				fmt.Sprintf(`class="timeline-section" data-section="%d"`, b.index))
			if len(b.lines) > 0 {
				doc.TextLines(b.x+b.w/2, bandTop+maxBandH/2, b.lines,
					render.TextStyle{
						Family: r.th.FontFamily, Size: r.th.FontSize, Bold: true,
						Color: contrastText(b.color), Anchor: "middle",
					},
					fmt.Sprintf(`class="timeline-section-text" data-section="%d"`, b.index))
			}
		}
	}

	// period 标签卡片。
	for _, b := range bands {
		for _, c := range b.cols {
			if c.task == nil {
				continue
			}
			stroke := strokeFor(c.color, r.th.Dark)
			doc.Rect(c.x, periodTop, c.w, maxPeriodH, cornerRadius, c.color, stroke, 1.5,
				fmt.Sprintf(`class="timeline-period" data-section="%d" data-col="%d"`, c.section, c.idx))
			if len(c.periodLines) > 0 {
				doc.TextLines(c.x+c.w/2, periodTop+maxPeriodH/2, c.periodLines,
					render.TextStyle{
						Family: r.th.FontFamily, Size: r.th.FontSize, Bold: true,
						Color: contrastText(c.color), Anchor: "middle",
					},
					fmt.Sprintf(`class="timeline-period-text" data-section="%d" data-col="%d"`, c.section, c.idx))
			}
		}
	}

	// event 卡片：第 r 个事件在所有列里共用 rowY[r] 与 rowHeights[r]。
	for _, b := range bands {
		for _, c := range b.cols {
			if c.task == nil {
				continue
			}
			stroke := strokeFor(c.color, r.th.Dark)
			for ri, lines := range c.eventLines {
				doc.Rect(c.x, rowY[ri], c.w, rowHeights[ri], cornerRadius, c.color, stroke, 1.5,
					fmt.Sprintf(`class="timeline-event" data-section="%d" data-col="%d" data-row="%d"`,
						c.section, c.idx, ri))
				if len(lines) > 0 {
					doc.TextLines(c.x+c.w/2, rowY[ri]+rowHeights[ri]/2, lines,
						render.TextStyle{
							Family: r.th.FontFamily, Size: r.th.FontSize,
							Color: contrastText(c.color), Anchor: "middle",
						},
						fmt.Sprintf(`class="timeline-event-text" data-section="%d" data-col="%d" data-row="%d"`,
							c.section, c.idx, ri))
				}
			}
		}
	}

	// 标题居中在顶部。
	if d.Title != "" {
		doc.Text(totalW/2, titleBaseline, d.Title,
			render.TextStyle{
				Family: r.th.FontFamily, Size: titleSize, Bold: true,
				Color: titleColor, Anchor: "middle",
			},
			`class="timeline-title"`)
	}

	// 横向时间轴与箭头。
	doc.Path(
		"M "+render.Number(padding)+" "+render.Number(axisY)+" L "+render.Number(contentRight)+" "+render.Number(axisY),
		"none", lineColor, axisStroke, `class="timeline-axis"`)
	doc.Polygon([]render.Point{
		{X: contentRight, Y: axisY - axisHalf},
		{X: contentRight + axisArrow, Y: axisY},
		{X: contentRight, Y: axisY + axisHalf},
	}, lineColor, "", 0, `class="timeline-axis-arrow"`)
	for _, b := range bands {
		for _, c := range b.cols {
			if c.task == nil {
				continue
			}
			doc.Circle(c.x+c.w/2, axisY, 4, c.color, strokeFor(c.color, r.th.Dark), 1.5,
				`class="timeline-marker"`)
		}
	}

	return doc.String(), nil
}

// buildBands 把 tasks 按 section 分组，并分配调色板颜色。
func (r *renderer) buildBands(hasSections bool) []*band {
	d := r.d
	var bands []*band
	if !hasSections {
		b := &band{index: -1, title: "", draw: false}
		for _, t := range d.Tasks {
			b.cols = append(b.cols, &column{task: t, section: -1})
		}
		bands = append(bands, b)
	} else {
		lead := &band{index: -1, title: "", draw: true}
		hasLead := false
		secBands := make([]*band, len(d.Sections))
		for si, name := range d.Sections {
			secBands[si] = &band{index: si, title: name, draw: true}
		}
		for _, t := range d.Tasks {
			si := t.SectionIndex
			if si < 0 {
				hasLead = true
				lead.cols = append(lead.cols, &column{task: t, section: -1})
				continue
			}
			if si >= len(secBands) {
				si = len(secBands) - 1
			}
			secBands[si].cols = append(secBands[si].cols, &column{task: t, section: si})
		}
		if hasLead {
			bands = append(bands, lead)
		}
		bands = append(bands, secBands...)
	}

	if hasSections {
		for oi, b := range bands {
			b.ordinal = oi
			b.color = r.colorAt(oi)
			for _, c := range b.cols {
				c.color = b.color
			}
		}
		return bands
	}

	// 没有 section 时每列各取一个颜色；禁用多色时全部用第一个颜色。
	for _, b := range bands {
		for gi, c := range b.cols {
			idx := gi
			if d.Config.DisableMulticolor {
				idx = 0
			}
			c.color = r.colorAt(idx)
		}
	}
	return bands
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

func (r *renderer) bodyStyle() text.Style {
	return text.Style{Family: r.th.FontFamily, Size: r.th.FontSize}
}

func (r *renderer) boldStyle() text.Style {
	return text.Style{Family: r.th.FontFamily, Size: r.th.FontSize, Bold: true}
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

// wrapText 按 `<br>` / `<br/>` 强制换行，再把每段在 maxWidth 内折行。
// 事件为空字符串时返回单行空字符串，仍然按一行高度绘制卡片。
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

// contrastText 按填充色的相对亮度选择深色或白色文字，使色带与卡片上的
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

// strokeFor 给色带/卡片描边：深色主题下提亮，浅色主题下压暗。
func strokeFor(fill string, dark bool) string {
	rr, gg, bb, ok := parseHexColor(fill)
	if !ok {
		return fill
	}
	mix := func(v, target, t float64) float64 {
		return v + (target-v)*t
	}
	if dark {
		rr = mix(rr, 255, 0.25)
		gg = mix(gg, 255, 0.25)
		bb = mix(bb, 255, 0.25)
	} else {
		rr = mix(rr, 0, 0.2)
		gg = mix(gg, 0, 0.2)
		bb = mix(bb, 0, 0.2)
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
		n, err := strconv.ParseUint(sub, 16, 8)
		if err != nil {
			return 0, false
		}
		return float64(n), true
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
