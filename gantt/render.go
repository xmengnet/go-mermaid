package gantt

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// 布局常量，取自 mermaid 的 GanttDiagramConfig 默认值。
const (
	titleTopMargin       = 25.0
	barHeight            = 20.0
	barGap               = 4.0
	topPadding           = 50.0
	rightPadding         = 75.0
	leftPadding          = 75.0
	gridLineStartPadding = 35.0
	axisFontSize         = 10.0
	taskFontSize         = 11.0
	sectionTitleFontSize = 11.0
	ganttTitleFontSize   = 18.0
	numberSectionStyles  = 4
)

// palette 是 gantt styles.js 从 themeVariables 读取的颜色集合，
// 已针对 mermaid 的默认与深色主题解析。
type palette struct {
	sectionFill  [4]string
	sectionAlpha [4]float64
	sectionTitle string
	grid         string
	text         string
	title        string
	bar          [4]string
	barStroke    string
	barText      [4]string
	activeFill   string
	activeStroke string
	activeText   string
	doneFill     string
	doneStroke   string
	doneText     string
	critFill     string
	critStroke   string
	outsideText  string
	today        string
	excludeFill  string
	vertColor    string
	background   string
}

func themePalette(th render.Theme) palette {
	if th.Dark {
		return palette{
			sectionFill:  [4]string{"#a4a298", "#161b22", "#eae8d9", "#161b22"},
			sectionAlpha: [4]float64{0.2, 0.2, 0.2, 0.2},
			sectionTitle: "#f9fffe",
			grid:         "lightgrey",
			text:         "#cccccc",
			title:        "#f9fffe",
			bar:          [4]string{"#525252", "#525252", "#525252", "#525252"},
			barStroke:    "#b3b3b3",
			barText:      [4]string{"#d3c9c0", "#d3c9c0", "#d3c9c0", "#d3c9c0"},
			activeFill:   "#81b1db",
			activeStroke: "#c9d6e2",
			activeText:   "#1f242c",
			doneFill:     "lightgrey",
			doneStroke:   "grey",
			doneText:     "#2d2d2d",
			critFill:     "#e83737",
			critStroke:   "#e83737",
			outsideText:  "lightgrey",
			today:        "#db5757",
			excludeFill:  "#8f8d84",
			vertColor:    "#00bfff",
		}
	}
	return palette{
		sectionFill:  [4]string{"#6666ff", "#ffffff", "#fff400", "#ffffff"},
		sectionAlpha: [4]float64{0.10, 0.20, 0.20, 0.20},
		sectionTitle: "#333333",
		grid:         "lightgrey",
		text:         "#333333",
		title:        "#333333",
		bar:          [4]string{"#8a90dd", "#8a90dd", "#8a90dd", "#8a90dd"},
		barStroke:    "#534fbc",
		barText:      [4]string{"#ffffff", "#ffffff", "#ffffff", "#ffffff"},
		activeFill:   "#bfc7ff",
		activeStroke: "#534fbc",
		activeText:   "#000000",
		doneFill:     "lightgrey",
		doneStroke:   "grey",
		doneText:     "#000000",
		critFill:     "red",
		critStroke:   "#ff8888",
		outsideText:  "#000000",
		today:        "red",
		excludeFill:  "#eeeeee",
		vertColor:    "navy",
	}
}

// renderer 保存各绘制步骤共享的数据。
type renderer struct {
	d      *Diagram
	th     render.Theme
	pal    palette
	doc    *render.Doc
	width  float64
	height float64
	inner  float64
	min    time.Time
	max    time.Time

	tasks    []*Task // 按开始时间排序，垂直标记排在最后
	nonVert  int
	sections []string       // category 顺序（checkUnique）
	heights  map[string]int // categoryHeights
}

// Render 仅使用保守 SVG 子集（path、rect、circle、text 等），
// 把 Gantt 图表绘制为 SVG。
func Render(d *Diagram, th render.Theme) (string, error) {
	if d == nil {
		return "", fmt.Errorf("gantt: nil diagram")
	}
	if th.FontFamily == "" {
		th.FontFamily = text.DefaultFamily
	}
	r := &renderer{d: d, th: th, pal: themePalette(th), doc: render.NewDoc()}

	r.width = d.Width
	if r.width <= 0 {
		r.width = DefaultWidth
	}
	r.tasks = append(r.tasks, d.Tasks...)
	sort.SliceStable(r.tasks, func(i, j int) bool { return r.tasks[i].Start.Before(r.tasks[j].Start) })
	sort.SliceStable(r.tasks, func(i, j int) bool {
		return !r.tasks[i].Vert && r.tasks[j].Vert
	})
	for _, t := range r.tasks {
		if !t.Vert {
			r.nonVert++
		}
	}
	r.inner = r.width - leftPadding - rightPadding
	if r.inner < 0 {
		r.inner = 0
	}

	if len(r.tasks) > 0 {
		r.min = r.tasks[0].Start
		r.max = r.tasks[0].End
		for _, t := range r.tasks {
			if t.Start.Before(r.min) {
				r.min = t.Start
			}
			if t.End.After(r.max) {
				r.max = t.End
			}
		}
	}

	r.collectSections()
	r.height = 2*topPadding + float64(r.rows())*(barHeight+barGap)

	r.doc.MinX = 0
	r.doc.MinY = 0
	r.doc.SetSize(r.width, r.height)

	if th.Background != "" {
		r.doc.Rect(0, 0, r.width, r.height, 0, th.Background, "", 0, "")
	}

	// 绘制顺序从背景到前景：被排除日期的底色、section
	// 行带、时间网格、today marker、条形，最后才是所有
	// 文本标签（轴刻度、任务标签、section 标题、图表标题）。因此
	// 任何画线的元素都不会穿过字形，today marker 也同时位于
	// 条形和文本之下。
	r.drawExcludeDays()
	r.drawSectionBands()
	r.drawGridLines()
	r.drawToday()
	r.drawTaskShapes()
	r.drawAxisLabels()
	r.drawTaskLabels()
	r.drawSectionTitles()
	r.drawTitle()

	return r.doc.String(), nil
}

// collectSections 移植自 checkUnique + categoryHeights 的计算。在
// mermaid 的默认模式下每个任务独占一行；在 "compact" 模式下，
// 同一 section 中不重叠的任务共享行。
func (r *renderer) collectSections() {
	r.heights = map[string]int{}
	seen := map[string]bool{}
	for _, t := range r.tasks {
		if t.Vert {
			continue
		}
		if !seen[t.Section] {
			seen[t.Section] = true
			r.sections = append(r.sections, t.Section)
		}
	}
	if !r.compact() {
		for _, t := range r.tasks {
			if !t.Vert {
				r.heights[t.Section]++
			}
		}
		return
	}
	offset := 0
	for _, section := range r.sections {
		var group []*Task
		for _, t := range r.tasks {
			if !t.Vert && t.Section == section {
				group = append(group, t)
			}
		}
		rows := getMaxIntersections(group, offset) + 1
		offset += rows
		r.heights[section] = rows
	}
}

// compact 报告 mermaid 的 `displayMode: compact` 是否启用。
func (r *renderer) compact() bool { return strings.EqualFold(r.d.DisplayMode, "compact") }

// rows 是图表所需的条形行数。
func (r *renderer) rows() int {
	if !r.compact() {
		return r.nonVert
	}
	n := 0
	for _, section := range r.sections {
		n += r.heights[section]
	}
	return n
}

// getMaxIntersections 移植自 ganttRenderer.getMaxIntersections：它为
// 一个 section 中的每个任务分配行（order），并返回最高行号。
func getMaxIntersections(tasks []*Task, orderOffset int) int {
	timeline := make([]time.Time, len(tasks))
	sorted := append([]*Task(nil), tasks...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if !sorted[i].Start.Equal(sorted[j].Start) {
			return sorted[i].Start.Before(sorted[j].Start)
		}
		return sorted[i].Order < sorted[j].Order
	})
	maxIntersections := 0
	for _, t := range sorted {
		for j := range timeline {
			if timeline[j].IsZero() || !t.Start.Before(timeline[j]) {
				timeline[j] = t.End
				t.Order = j + orderOffset
				if j > maxIntersections {
					maxIntersections = j
				}
				break
			}
		}
	}
	return maxIntersections
}

// px 把时间映射为页面 x 坐标（d3 scaleTime + rangeRound + leftPadding）。
func (r *renderer) px(t time.Time) float64 {
	if r.max.Equal(r.min) {
		return leftPadding
	}
	frac := float64(t.Sub(r.min)) / float64(r.max.Sub(r.min))
	return leftPadding + math.Round(frac*r.inner)
}

// pxDelta 把时长映射为像素宽度。
func (r *renderer) pxDelta(from, to time.Time) float64 {
	return r.px(to) - r.px(from)
}

func (r *renderer) sectionIndex(section string) int {
	for i, s := range r.sections {
		if s == section {
			return i
		}
	}
	return 0
}

// drawExcludeDays 绘制被排除日期（周末等）的背景。
func (r *renderer) drawExcludeDays() {
	if (len(r.d.Excludes) == 0 && len(r.d.Includes) == 0) || len(r.tasks) == 0 {
		return
	}
	if r.max.Sub(r.min) > 5*365*24*time.Hour {
		return // mermaid 跳过超过五年的范围，我们也一样
	}
	type span struct{ start, end time.Time }
	var spans []span
	var cur *span
	loc := r.min.Location()
	day := time.Date(r.min.Year(), r.min.Month(), r.min.Day(), 0, 0, 0, 0, loc)
	last := time.Date(r.max.Year(), r.max.Month(), r.max.Day(), 0, 0, 0, 0, loc)
	for n := 0; !day.After(last) && n < 4000; n++ {
		if r.d.isInvalidDate(day) {
			if cur == nil {
				cur = &span{start: day, end: day}
			} else {
				cur.end = day
			}
		} else if cur != nil {
			spans = append(spans, *cur)
			cur = nil
		}
		day = day.AddDate(0, 0, 1)
	}
	if cur != nil {
		spans = append(spans, *cur)
	}
	for _, sp := range spans {
		x := r.px(sp.start)
		w := r.px(sp.end.AddDate(0, 0, 1).Add(-time.Millisecond)) - x
		r.doc.Rect(x, gridLineStartPadding, w, r.height-topPadding-gridLineStartPadding, 0,
			r.pal.excludeFill, "", 0, `class="exclude-range"`)
	}
}

// drawGridLines 绘制两个轴的垂直时间网格。Mermaid 总是绘制
// 底部轴，并在开启 `topAxis` 时绘制顶部轴。两组线都
// 留在绘图区带内（它们不会碰到轴标签，标签就在
// 带外），并且先于条形绘制。
func (r *renderer) drawGridLines() {
	if len(r.tasks) == 0 || !r.max.After(r.min) {
		return
	}
	ticks := r.ticks()
	if len(ticks) == 0 {
		return
	}
	bottomY := r.plotBottom()
	gridTop := gridLineStartPadding
	if gridTop > bottomY {
		gridTop = bottomY
	}
	line := func(x, y1, y2 float64) {
		r.doc.Raw(fmt.Sprintf(`<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="%s" stroke-width="1.00" opacity="0.80"/>`,
			x, y1, x, y2, r.pal.grid))
	}
	for _, t := range ticks {
		x := r.px(t)
		line(x, bottomY, gridTop)
	}

	if !r.d.TopAxis {
		return
	}
	// 顶部轴与底部轴镜像：从顶部轴线向下穿过
	// 绘图区，并夹紧到底部轴，避免较矮的图表使线条
	// 越过底部轴并划穿底部标签。
	for _, t := range ticks {
		x := r.px(t)
		line(x, r.plotTop(), bottomY)
	}
}

// drawAxisLabels 写入两个轴的刻度标签。它在所有
// 形状之后运行，因此没有网格线能穿过标签。
func (r *renderer) drawAxisLabels() {
	if len(r.tasks) == 0 || !r.max.After(r.min) {
		return
	}
	layout := r.axisLayout()
	ticks := r.ticks()
	if len(ticks) == 0 {
		return
	}
	axisText := render.TextStyle{Family: r.th.FontFamily, Size: axisFontSize, Color: r.pal.text}

	// 若刻度标签会与前一个重叠就跳过它。刻度线
	// 保留，因此轴仍保持分辨率；只稀释拥挤的文本。
	lastRight := math.Inf(-1)
	bottomY := r.plotBottom()
	for _, t := range ticks {
		label := formatAxisTime(t, layout)
		x := r.px(t)
		w := text.Measure(label, text.Style{Family: r.th.FontFamily, Size: axisFontSize})
		if x-w/2 <= lastRight+6 {
			continue
		}
		lastRight = x + w/2
		r.doc.Text(x, bottomY+3+axisFontSize, label, axisText, `class="tickLabel"`)
	}
	if !r.d.TopAxis {
		return
	}
	lastRight = math.Inf(-1)
	topY := topPadding
	for _, t := range ticks {
		label := formatAxisTime(t, layout)
		x := r.px(t)
		w := text.Measure(label, text.Style{Family: r.th.FontFamily, Size: axisFontSize})
		if x-w/2 <= lastRight+6 {
			continue
		}
		lastRight = x + w/2
		r.doc.Text(x, topY-3, label, axisText, `class="tickLabel"`)
	}
}

// axisLayout 解析刻度标签所用的 d3 时间格式。
func (r *renderer) axisLayout() string {
	if r.d.AxisFormat != "" {
		return r.d.AxisFormat
	}
	if strings.TrimSpace(r.d.DateFormat) == "D" {
		return "%d"
	}
	return "%Y-%m-%d"
}

// ticks 返回刻度时刻：d3 自动生成的刻度，或用户提供且
// 能解析的 `tickInterval`。
func (r *renderer) ticks() []time.Time {
	if unit, step, ok := parseTickInterval(r.d.TickInterval); ok {
		weekStart := time.Weekday(0)
		if unit == "w" {
			weekStart = weekdayOf(r.d.Weekday)
		}
		if ticks := generateTicksFrom(r.min, r.max, unit, step, weekStart); len(ticks) > 0 {
			return ticks
		}
	}
	return timeTicks(r.min, r.max)
}

// weekdayOf 映射 mermaid 的星期名称（解析器已校验过）。
func weekdayOf(name string) time.Weekday {
	switch strings.ToLower(name) {
	case "monday":
		return time.Monday
	case "tuesday":
		return time.Tuesday
	case "wednesday":
		return time.Wednesday
	case "thursday":
		return time.Thursday
	case "friday":
		return time.Friday
	case "saturday":
		return time.Saturday
	}
	return time.Sunday
}

// parseTickInterval 移植了 ganttRenderer.js 对 `tickInterval` 施加的
// /^([1-9]\d*)(millisecond|second|...|month)$/ 检查。
func parseTickInterval(s string) (string, int, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", 0, false
	}
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 || s[0] == '0' {
		return "", 0, false
	}
	step := 0
	for _, c := range s[:i] {
		step = step*10 + int(c-'0')
	}
	if step <= 0 {
		return "", 0, false
	}
	switch s[i:] {
	case "millisecond":
		return "ms", step, true
	case "second":
		return "s", step, true
	case "minute":
		return "m", step, true
	case "hour":
		return "h", step, true
	case "day":
		return "d", step, true
	case "week":
		return "w", step, true
	case "month":
		return "M", step, true
	}
	return "", 0, false
}

// drawSectionBands 绘制每个 section 的半透明行带。它
// 在网格和条形之前运行，因此色带只会给背景上色。
func (r *renderer) drawSectionBands() {
	gap := barHeight + barGap

	// section 色带，每个用到的行一个，按行顺序排列。
	orders := make([]int, 0, r.nonVert)
	seen := map[int]bool{}
	for _, t := range r.tasks {
		if t.Vert || seen[t.Order] {
			continue
		}
		seen[t.Order] = true
		orders = append(orders, t.Order)
	}
	sort.Ints(orders)
	for _, order := range orders {
		var owner *Task
		for _, t := range r.tasks {
			if !t.Vert && t.Order == order {
				owner = t
				break
			}
		}
		if owner == nil {
			continue
		}
		idx := r.sectionIndex(owner.Section) % numberSectionStyles
		r.doc.Rect(0, float64(order)*gap+topPadding-2, r.width-rightPadding/2, gap, 0,
			r.pal.sectionFill[idx], "", 0,
			fmt.Sprintf(`opacity="%s" class="section section%d"`, render.Number(r.pal.sectionAlpha[idx]), idx))
	}
}

// drawTaskShapes 绘制所有条形、milestone 和垂直标记。
func (r *renderer) drawTaskShapes() {
	gap := barHeight + barGap
	for _, t := range r.tasks {
		r.drawTaskShape(t, gap)
	}
}

// drawTaskLabels 写入每个任务标签。它是独立的一趟，
// 因此条形、网格和 today marker 都绘制在文本之下。
func (r *renderer) drawTaskLabels() {
	gap := barHeight + barGap
	for _, t := range r.tasks {
		r.drawTaskLabel(t, gap)
	}
}

// barBox 是形状与标签两趟共享的条形几何。
func (r *renderer) barBox(t *Task, gap float64) (x, y, w, h float64) {
	startX := r.px(t.Start)
	endTime := t.End
	if t.HasRenderEnd && !t.RenderEnd.IsZero() {
		endTime = t.RenderEnd
	}
	endX := r.px(endTime)

	x, y, w, h = startX, float64(t.Order)*gap+topPadding, endX-startX, barHeight
	if t.Milestone {
		center := startX + 0.5*(r.px(t.End)-startX)
		x = center - barHeight/2
		w = barHeight
	}
	if t.Vert {
		x = startX
		y = gridLineStartPadding
		w = 0.08 * barHeight
		h = float64(r.nonVert)*(barHeight+barGap) + barHeight*2
	}
	return x, y, w, h
}

// drawTaskShape 绘制一个条形、milestone 或垂直标记。
func (r *renderer) drawTaskShape(t *Task, gap float64) {
	x, y, w, h := r.barBox(t, gap)
	fill, stroke, _, _ := r.taskColors(t)
	class := "task"
	if t.Vert {
		class = "vert"
	}
	if len(t.Classes) > 0 {
		class += " " + strings.Join(t.Classes, " ")
	}
	if t.Milestone {
		r.drawMilestone(x+barHeight/2, y+barHeight/2, fill, stroke)
		return
	}
	r.doc.Rect(x, y, w, h, 3, fill, stroke, 2, fmt.Sprintf(`class="%s"`, class))
}

// drawTaskLabel 写入一个任务的标签：能放下时居中于条形，
// 否则推到一侧并留出空间（ganttRenderer.js 测量
// `endX - startX`）。
func (r *renderer) drawTaskLabel(t *Task, gap float64) {
	x, _, _, _ := r.barBox(t, gap)
	startX := r.px(t.Start)
	endX := r.px(t.End)
	if t.HasRenderEnd && !t.RenderEnd.IsZero() {
		endX = r.px(t.RenderEnd)
	}
	_, _, textColor, italic := r.taskColors(t)

	barStart, barEnd := startX, endX
	if t.Milestone {
		barStart, barEnd = x, x+barHeight
	}
	labelW := text.Measure(t.Text, text.Style{Family: r.th.FontFamily, Size: taskFontSize})
	anchor := "middle"
	labelX := barStart + 0.5*(barEnd-barStart)
	if t.Vert {
		labelX = startX
	} else if labelW > barEnd-barStart {
		if barEnd+labelW+1.5*leftPadding > r.width {
			labelX = barStart - 5
			anchor = "end"
		} else {
			labelX = barEnd + 5
			anchor = "start"
		}
		textColor = r.pal.outsideText
	}
	labelY := float64(t.Order)*gap + barHeight/2 + (taskFontSize/2 - 2) + topPadding
	labelSize := taskFontSize
	if t.Vert {
		labelY = gridLineStartPadding + float64(r.nonVert)*(barHeight+barGap) + 60
		labelSize = 15
	}
	r.doc.Text(labelX, labelY, t.Text,
		render.TextStyle{Family: r.th.FontFamily, Size: labelSize, Color: textColor, Anchor: anchor, Italic: italic},
		`class="taskText"`)
}

// drawMilestone 绘制 mermaid 的旋转正方形：一个 barHeight 的正方形
// 旋转 45 度并缩放 0.8。
func (r *renderer) drawMilestone(cx, cy float64, fill, stroke string) {
	half := 0.8 * barHeight * math.Sqrt2 / 2
	r.doc.Polygon([]render.Point{
		{X: cx, Y: cy - half},
		{X: cx + half, Y: cy},
		{X: cx, Y: cy + half},
		{X: cx - half, Y: cy},
	}, fill, stroke, 2, `class="milestone"`)
}

// taskColors 解析 gantt styles.js 中基于 class 的颜色。
func (r *renderer) taskColors(t *Task) (fill, stroke, text string, italic bool) {
	switch {
	case t.Active && t.Crit:
		fill, stroke, text = r.pal.activeFill, r.pal.critStroke, r.pal.activeText
	case t.Active:
		fill, stroke, text = r.pal.activeFill, r.pal.activeStroke, r.pal.activeText
	case t.Done && t.Crit:
		fill, stroke, text = r.pal.doneFill, r.pal.critStroke, r.pal.doneText
	case t.Done:
		fill, stroke, text = r.pal.doneFill, r.pal.doneStroke, r.pal.doneText
	case t.Crit:
		fill, stroke, text = r.pal.critFill, r.pal.critStroke, r.pal.barText[0]
	default:
		fill, stroke, text = r.pal.bar[0], r.pal.barStroke, r.pal.barText[0]
	}
	if t.Vert {
		// styles.js 保留条形填充，只重新给描边上色，然后
		// 用 15px 的 vertLineColor 绘制标签。
		fill, stroke, text = r.pal.bar[0], r.pal.vertColor, r.pal.vertColor
	}
	return fill, stroke, text, t.Milestone
}

// drawSectionTitles 在左侧写入 section 名称，垂直居中于
// 它们对应的行块。
func (r *renderer) drawSectionTitles() {
	gap := barHeight + barGap
	prev := 0
	for _, section := range r.sections {
		count := r.heights[section]
		y := float64(count)*gap/2 + float64(prev)*gap + topPadding
		prev += count
		lines := splitSectionName(section)
		r.doc.TextLines(10, y, lines, render.TextStyle{
			Family: r.th.FontFamily, Size: sectionTitleFontSize, Color: r.pal.sectionTitle, Anchor: "start",
		}, `class="sectionTitle"`)
	}
}

// splitSectionName 按 mermaid 的换行标记拆分 section 名称。
func splitSectionName(s string) []string {
	repl := strings.NewReplacer("<br/>", "\n", "<br />", "\n", "<br>", "\n", "<BR>", "\n", "<BR/>", "\n")
	return strings.Split(repl.Replace(s), "\n")
}

// drawToday 绘制垂直的 "today" 线。它在网格之后、
// 条形之前运行，因此能标出日期而不会划穿任务名
// 或条形；并且它被裁剪到绘图区带内：轴标签位于其上方和
// 下方，均在带外。
func (r *renderer) drawToday() {
	if r.d.TodayMarker == "off" || len(r.tasks) == 0 {
		return
	}
	today := r.d.now()
	x := r.px(today)
	if x < 0 || x > r.width {
		return // 超出绘制范围：mermaid 会裁剪后绘制，我们直接跳过
	}
	stroke, width, dash, opacity, ok := todayStyle(r.d.TodayMarker)
	if !ok {
		return
	}
	if stroke == "" {
		stroke = r.pal.today
	}
	if width <= 0 {
		width = 2
	}
	extra := `class="today"`
	if dash != "" {
		extra = fmt.Sprintf(`stroke-dasharray="%s" class="today"`, dash)
	}
	if opacity >= 0 {
		extra = fmt.Sprintf(`opacity="%s" %s`, render.Number(opacity), extra)
	}
	top, bottom := r.plotTop(), r.plotBottom()
	r.doc.Polyline([]render.Point{{X: x, Y: top}, {X: x, Y: bottom}},
		stroke, width, extra)
}

// plotTop 是第一行网格线所在的 y：顶部轴开启时为顶部轴线，
// 否则为固定的网格起点。
func (r *renderer) plotTop() float64 {
	if r.d.TopAxis {
		return topPadding
	}
	return gridLineStartPadding
}

// plotBottom 是底部轴线所在的 y；刻度标签位于其下方。
func (r *renderer) plotBottom() float64 { return r.height - 50 }

// todayStyle 解析 `todayMarker` 样式列表，例如
// "stroke-width:5px,stroke:#f00,opacity:0.5"。
func todayStyle(spec string) (stroke string, width float64, dash string, opacity float64, ok bool) {
	opacity = -1
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return "", 0, "", -1, true
	}
	for _, part := range strings.Split(spec, ",") {
		key, value, found := strings.Cut(part, ":")
		if !found {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		switch key {
		case "stroke":
			stroke = value
		case "stroke-width":
			width = parsePixels(value)
		case "stroke-dasharray":
			dash = value
		case "opacity":
			if v, err := parseFloat(value); err == nil {
				opacity = v
			}
		}
	}
	return stroke, width, dash, opacity, true
}

func parsePixels(s string) float64 {
	s = strings.TrimSuffix(strings.TrimSpace(s), "px")
	v, err := parseFloat(s)
	if err != nil {
		return 0
	}
	return v
}

func parseFloat(s string) (float64, error) {
	var v float64
	_, err := fmt.Sscanf(strings.TrimSpace(s), "%g", &v)
	return v, err
}

// drawTitle 写入图表标题。
func (r *renderer) drawTitle() {
	if r.d.Title == "" {
		return
	}
	r.doc.Text(r.width/2, titleTopMargin, r.d.Title,
		render.TextStyle{Family: r.th.FontFamily, Size: ganttTitleFontSize, Color: r.pal.title},
		`class="titleText"`)
}
