package treemap

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// 布局与绘制常量，对齐上游 renderer.ts。
const (
	// sectionHeaderHeight 是段表头高度（上游 SECTION_HEADER_HEIGHT）。
	sectionHeaderHeight = 25.0
	// sectionInnerPadding 是段内边距（上游 SECTION_INNER_PADDING）。
	sectionInnerPadding = 10.0
	// diagramMargin 是画布四周的外边距（上游 diagramPadding 默认 8）。
	diagramMargin = 8.0
	// titleAreaHeight 是标题占用的高度（上游 titleHeight）。
	titleAreaHeight  = 30.0
	titleFontSize    = 16.0
	sectionLabelSize = 12.0
	sectionValueSize = 10.0
)

// Render 按上游 treemapRenderer.ts 的口径布局并绘制 treemap。
//
// 布局使用 squarify 矩形切片（矩形按宽高比最优的贪心分行），段内边距、
// 表头高度与子树汇总口径与 d3-hierarchy treemap 一致；每次调用都会把
// 最终矩形写回 Node 的 X0/Y0/X1/Y1。空图（没有顶层节点）返回
// render.EmptySVG()。
func Render(d *Diagram, th render.Theme) (string, error) {
	if d == nil {
		return "", fmt.Errorf("treemap: nil diagram")
	}
	if d.Root == nil || len(d.Roots) == 0 {
		return render.EmptySVG(), nil
	}
	th = normalizeTheme(th)
	cfg := d.Config.normalized()
	r := &renderer{
		d:       d,
		th:      th,
		cfg:     cfg,
		surface: surfaceColor(th),
	}
	r.layout(d.Root.ValueSum <= 0)
	return r.render(), nil
}

type renderer struct {
	d       *Diagram
	th      render.Theme
	cfg     Config
	surface string
}

// layout 把整个画布切成树图区域：标题占顶部 30 单位，四周留 8 单位边距。
func (r *renderer) layout(equal bool) {
	w, h := r.cfg.Width, r.cfg.Height
	top := diagramMargin
	if strings.TrimSpace(r.d.Title) != "" {
		top += titleAreaHeight
	}
	r.layoutTree(r.d.Root, diagramMargin, top, diagramMargin+w, top+h, 0, equal)
}

// layoutTree 复刻 d3 treemap 的 padding 语义：父节点先把自身矩形按
// paddingStack（= paddingInner/2）收缩，然后子节点平铺在「内容区向外
// 扩 paddingInner/2」的矩形里，再各自收缩 paddingInner/2。效果是相邻
// 兄弟之间留出 paddingInner 的缝，而子节点贴着内容区边缘。
func (r *renderer) layoutTree(n *Node, x0, y0, x1, y1, shrink float64, equal bool) {
	n.X0, n.Y0, n.X1, n.Y1 = x0+shrink, y0+shrink, x1-shrink, y1-shrink
	if n.X1 < n.X0 {
		m := (n.X0 + n.X1) / 2
		n.X0, n.X1 = m, m
	}
	if n.Y1 < n.Y0 {
		m := (n.Y0 + n.Y1) / 2
		n.Y0, n.Y1 = m, m
	}
	if len(n.Children) == 0 {
		return
	}
	p := r.cfg.Padding / 2
	tx0 := n.X0 + sectionInnerPadding - p
	ty0 := n.Y0 + sectionHeaderHeight + sectionInnerPadding - p
	tx1 := n.X1 - sectionInnerPadding + p
	ty1 := n.Y1 - sectionInnerPadding + p
	if tx1 < tx0 {
		m := (tx0 + tx1) / 2
		tx0, tx1 = m, m
	}
	if ty1 < ty0 {
		m := (ty0 + ty1) / 2
		ty0, ty1 = m, m
	}
	squarify(n.Children, tx0, ty0, tx1, ty1, equal)
	for _, c := range n.Children {
		r.layoutTree(c, c.X0, c.Y0, c.X1, c.Y1, p, equal)
	}
}

type sqItem struct {
	node   *Node
	weight float64
}

// fallbackWeight 在全图数值总和为 0 时给出一套等权权重，避免出现
// 零尺寸的整张图（上游 d3 在这种情况下会得到 NaN 矩形）。
func fallbackWeight(n *Node) float64 {
	if len(n.Children) == 0 {
		return 1
	}
	sum := 0.0
	for _, c := range n.Children {
		sum += fallbackWeight(c)
	}
	if sum <= 0 {
		return 1
	}
	return sum
}

// squarify 是 Bruls 等人的 squarify 矩形切片算法：每次沿剩余矩形的短边
// 贪心凑出一行，直到加入下一个节点会让最差宽高比变差为止；行内节点按
// 权重比例切分。
func squarify(children []*Node, x0, y0, x1, y1 float64, equal bool) {
	items := make([]sqItem, 0, len(children))
	total := 0.0
	for _, c := range children {
		w := c.ValueSum
		if equal {
			w = fallbackWeight(c)
		}
		if math.IsNaN(w) || w <= 0 {
			c.X0, c.Y0, c.X1, c.Y1 = x0, y0, x0, y0
			continue
		}
		items = append(items, sqItem{node: c, weight: w})
		total += w
	}
	if len(items) == 0 || total <= 0 {
		return
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].weight > items[j].weight })

	rx0, ry0, rx1, ry1 := x0, y0, x1, y1
	rem := total
	i := 0
	for i < len(items) && rem > 0 {
		w, h := rx1-rx0, ry1-ry0
		if w <= 0 || h <= 0 {
			break
		}
		scale := w * h / rem
		dice := w < h
		rowWeight := items[i].weight
		best := rowWorst(items[i:i+1], rowWeight, w, h, scale, dice)
		j := i + 1
		for j < len(items) {
			cand := rowWeight + items[j].weight
			worst := rowWorst(items[i:j+1], cand, w, h, scale, dice)
			if worst > best {
				break
			}
			rowWeight = cand
			best = worst
			j++
		}
		if dice {
			rowH := rowWeight * scale / w
			cx := rx0
			for k := i; k < j; k++ {
				cw := items[k].weight / rowWeight * w
				c := items[k].node
				c.X0, c.Y0, c.X1, c.Y1 = cx, ry0, cx+cw, ry0+rowH
				cx += cw
			}
			ry0 += rowH
		} else {
			rowW := rowWeight * scale / h
			cy := ry0
			for k := i; k < j; k++ {
				ch := items[k].weight / rowWeight * h
				c := items[k].node
				c.X0, c.Y0, c.X1, c.Y1 = rx0, cy, rx0+rowW, cy+ch
				cy += ch
			}
			rx0 += rowW
		}
		rem -= rowWeight
		i = j
	}
	// 浮点尾差或未处理的零权重节点放到右下角的退化点。
	for ; i < len(items); i++ {
		c := items[i].node
		c.X0, c.Y0, c.X1, c.Y1 = rx1, ry1, rx1, ry1
	}
}

// rowWorst 返回把 items 排成一行时的最差宽高比（越接近 1 越好）。
func rowWorst(items []sqItem, rowWeight, w, h, scale float64, dice bool) float64 {
	if rowWeight <= 0 {
		return math.Inf(1)
	}
	worst := 0.0
	if dice {
		rowH := rowWeight * scale / w
		if rowH <= 0 {
			return math.Inf(1)
		}
		for _, it := range items {
			cw := it.weight / rowWeight * w
			if cw <= 0 {
				continue
			}
			if ratio := math.Max(cw/rowH, rowH/cw); ratio > worst {
				worst = ratio
			}
		}
		return worst
	}
	rowW := rowWeight * scale / h
	if rowW <= 0 {
		return math.Inf(1)
	}
	for _, it := range items {
		ch := it.weight / rowWeight * h
		if ch <= 0 {
			continue
		}
		if ratio := math.Max(rowW/ch, ch/rowW); ratio > worst {
			worst = ratio
		}
	}
	return worst
}

func (r *renderer) render() string {
	d := r.d
	th := r.th
	cfg := r.cfg
	hasTitle := strings.TrimSpace(d.Title) != ""

	docW := cfg.Width + 2*diagramMargin
	docH := cfg.Height + 2*diagramMargin + titleAreaHeight

	doc := render.NewDoc()
	doc.MinX, doc.MinY = 0, 0
	if hasTitle {
		doc.SetSize(docW, docH)
	} else {
		doc.SetSize(docW, docH-titleAreaHeight)
	}

	if th.Background != "" {
		doc.Rect(0, 0, doc.Width, doc.Height, 0, th.Background, "", 0, `class="treemap-background"`)
	}
	if hasTitle {
		doc.Text(diagramMargin+cfg.Width/2, diagramMargin+titleAreaHeight/2+titleFontSize*0.36, d.Title,
			render.TextStyle{
				Family: th.FontFamily, Size: titleFontSize, Bold: true,
				Color: th.NodeText, Anchor: "middle",
			}, `class="treemap-title"`)
	}

	colors := assignColors(d.Root, th)
	r.drawBranches(doc, d.Root, colors)
	r.drawLeaves(doc, d.Root, colors, countLeaves(d.Root))
	return doc.String()
}

// assignColors 按 section 名字首次出现的顺序分配调色板颜色（等价于上游
// 的 d3 scaleOrdinal）：段用自己的名字取色，叶节点继承最近祖先段的颜色，
// 没有段祖先的顶层叶节点用自己的名字取色。
func assignColors(root *Node, th render.Theme) map[*Node]string {
	out := make(map[*Node]string)
	palette := th.Palette
	if len(palette) == 0 {
		palette = []string{th.Accent}
	}
	nameIdx := map[string]int{}
	next := 0
	colorFor := func(name string) string {
		if i, ok := nameIdx[name]; ok {
			return palette[i%len(palette)]
		}
		i := next
		next++
		nameIdx[name] = i
		return palette[i%len(palette)]
	}
	var walk func(n *Node, inherited string)
	walk = func(n *Node, inherited string) {
		col := inherited
		if len(n.Children) > 0 {
			col = colorFor(n.Name)
		} else if n.IsLeaf && col == "" {
			col = colorFor(n.Name)
		}
		out[n] = col
		for _, c := range n.Children {
			walk(c, col)
		}
	}
	for _, c := range root.Children {
		walk(c, "")
	}
	return out
}

func countLeaves(root *Node) int {
	n := 0
	var walk func(*Node)
	walk = func(node *Node) {
		for _, c := range node.Children {
			if len(c.Children) == 0 {
				if c.IsLeaf {
					n++
				}
				continue
			}
			walk(c)
		}
	}
	walk(root)
	return n
}

func (r *renderer) drawBranches(doc *render.Doc, n *Node, colors map[*Node]string) {
	for _, c := range n.Children {
		if len(c.Children) == 0 {
			continue
		}
		if c.Width() > 0.5 && c.Height() > 0.5 {
			r.drawSection(doc, c, colors[c])
		}
		r.drawBranches(doc, c, colors)
	}
}

func (r *renderer) drawLeaves(doc *render.Doc, n *Node, colors map[*Node]string, leafCount int) {
	for _, c := range n.Children {
		if len(c.Children) > 0 {
			r.drawLeaves(doc, c, colors, leafCount)
			continue
		}
		if c.IsLeaf && c.Width() > 0.5 && c.Height() > 0.5 {
			r.drawLeaf(doc, c, colors[c], leafCount)
		}
	}
}

// drawSection 绘制一个带表头的 Section：整段矩形、表头底色、左侧粗体
// 标题（放不下时按上游口径截断为省略号）与右侧斜体合计数值。
func (r *renderer) drawSection(doc *render.Doc, n *Node, base string) {
	th := r.th
	st := r.styleFor(n, base, true)
	x0, y0 := n.X0, n.Y0
	w, h := n.Width(), n.Height()
	doc.Rect(x0, y0, w, h, 0, st.fill, st.stroke, st.strokeW, `class="treemap-section"`)

	hh := math.Min(sectionHeaderHeight, h)
	if w < 12 || hh < 8 {
		return
	}
	doc.Rect(x0, y0, w, hh, 0, st.header, "", 0, `class="treemap-section-header"`)
	if w < 16 {
		return
	}

	labelStyle := text.Style{Family: th.FontFamily, Size: sectionLabelSize, Bold: true}
	valueStyle := text.Style{Family: th.FontFamily, Size: sectionValueSize}
	valueText := ""
	if !r.cfg.HideValues && n.ValueSum > 0 {
		valueText = formatValue(n.ValueSum, r.cfg.ValueFormat)
	}
	const leftPad, rightPad = 6.0, 10.0
	avail := w - leftPad - rightPad
	if valueText != "" {
		vw := text.Measure(valueText, valueStyle)
		if vw > avail-10 {
			valueText = ""
		} else {
			avail -= vw + 10
		}
	}
	label := n.Name
	if label != "" && avail > 2 {
		label = truncateText(label, labelStyle, avail)
	} else if avail <= 2 {
		label = ""
	}
	centerY := y0 + hh/2
	if label != "" {
		doc.Text(x0+leftPad, centerY+sectionLabelSize*0.36, label, render.TextStyle{
			Family: th.FontFamily, Size: sectionLabelSize, Bold: true,
			Color: st.text, Anchor: "start",
		}, `class="treemap-section-label"`)
	}
	if valueText != "" {
		doc.Text(x0+w-rightPad, centerY+sectionValueSize*0.36, valueText, render.TextStyle{
			Family: th.FontFamily, Size: sectionValueSize, Italic: true,
			Color: st.text, Anchor: "end",
		}, `class="treemap-section-value"`)
	}
}

// drawLeaf 绘制叶子矩形、居中标签与紧随其下的数值。字号按上游口径自适应
// 收缩，放不下就不画（宁可缺标签也不让文字越出单元格）。
func (r *renderer) drawLeaf(doc *render.Doc, n *Node, base string, leafCount int) {
	th := r.th
	st := r.styleFor(n, base, false)
	x0, y0 := n.X0, n.Y0
	w, h := n.Width(), n.Height()
	doc.Rect(x0, y0, w, h, 0, st.fill, st.stroke, st.strokeW, `class="treemap-leaf"`)

	complex := leafCount > 20
	baseLabel, baseValue, minLabel, minValue := 38.0, 28.0, 8.0, 6.0
	pad, minDisplay, spacing := 4.0, 10.0, 2.0
	if complex {
		baseLabel, baseValue, minLabel, minValue = 16, 14, 4, 4
		pad, minDisplay, spacing = 2, 8, 1
	}
	availW := w - 2*pad
	availH := h - 2*pad
	if availW < minDisplay || availH < minDisplay {
		return
	}

	styleAt := func(size float64) text.Style {
		return text.Style{Family: th.FontFamily, Size: size}
	}
	labelText := n.Name
	labelSize := baseLabel
	labelW := text.Measure(labelText, styleAt(labelSize))
	for labelW > availW && labelSize > minLabel {
		labelSize--
		labelW = text.Measure(labelText, styleAt(labelSize))
	}

	valueText := ""
	if !r.cfg.HideValues && n.Value > 0 {
		valueText = formatValue(n.Value, r.cfg.ValueFormat)
	}
	valueSizeFor := func(ls float64) float64 {
		if valueText == "" {
			return 0
		}
		return math.Max(minValue, math.Min(baseValue, math.Round(ls*0.6)))
	}
	valueSize := valueSizeFor(labelSize)
	combined := labelSize + valueSize
	if valueText != "" {
		combined += spacing
	}
	for combined > availH && labelSize > minLabel {
		labelSize--
		valueSize = valueSizeFor(labelSize)
		combined = labelSize + valueSize
		if valueText != "" {
			combined += spacing
		}
	}
	labelW = text.Measure(labelText, styleAt(labelSize))
	if complex {
		if labelSize < minLabel || availH < minLabel {
			return
		}
		if labelW > availW {
			labelText = truncateText(labelText, styleAt(labelSize), availW)
			if labelText == "" {
				return
			}
		}
	} else if labelW > availW || labelSize < minLabel || availH < labelSize {
		return
	}

	cx := x0 + w/2
	cy := y0 + h/2
	if labelText != "" {
		doc.Text(cx, cy+labelSize*0.36, labelText, render.TextStyle{
			Family: th.FontFamily, Size: labelSize, Color: st.text, Anchor: "middle",
		}, `class="treemap-label"`)
	}
	if valueText != "" {
		valueTop := cy + labelSize/2 + spacing
		vw := text.Measure(valueText, text.Style{Family: th.FontFamily, Size: valueSize})
		if vw <= availW && valueTop+valueSize <= y0+h-4 {
			doc.Text(cx, valueTop+valueSize*0.8, valueText, render.TextStyle{
				Family: th.FontFamily, Size: valueSize, Color: st.text, Anchor: "middle",
			}, `class="treemap-value"`)
		}
	}
}

// nodeStyle 是节点实际绘制时使用的底色、表头底色、描边与文字色。
type nodeStyle struct {
	fill    string
	header  string
	stroke  string
	strokeW float64
	text    string
}

// styleFor 解析节点配色：基础色来自调色板（或 classDef 的 fill 覆盖），
// 段底 60% / 表头 78% / 叶底 30% 与画布底色混合（等价于上游的 fill-opacity
// 0.6/0.3）；文字色在混合后的底色上按 WCAG 对比度选深色或白色，保证
// 深浅主题都可读。
func (r *renderer) styleFor(n *Node, base string, branch bool) nodeStyle {
	c := base
	cd := r.d.ClassByName(n.Class)
	if cd != nil && cd.Fill != "" && isColorValue(cd.Fill) {
		c = cd.Fill
	}
	var st nodeStyle
	if branch {
		st.fill = blendColor(c, r.surface, 0.60)
		st.header = blendColor(c, r.surface, 0.78)
		st.stroke = shadeColor(c, r.th.Dark)
		st.strokeW = 2.0
		st.text = contrastText(st.header, r.th)
	} else {
		st.fill = blendColor(c, r.surface, 0.30)
		st.stroke = shadeColor(c, r.th.Dark)
		st.strokeW = 3.0
		st.text = contrastText(st.fill, r.th)
	}
	if cd != nil {
		if cd.Stroke != "" && isColorValue(cd.Stroke) {
			st.stroke = cd.Stroke
		}
		if cd.HasStrokeW {
			st.strokeW = cd.StrokeWidth
		}
		if cd.Color != "" && isColorValue(cd.Color) {
			st.text = cd.Color
		}
	}
	return st
}

// truncateText 把 s 截断到 maxW 宽度以内，末尾补省略号；连省略号都放
// 不下时返回空串。
func truncateText(s string, st text.Style, maxW float64) string {
	if s == "" || maxW <= 0 {
		return ""
	}
	if text.Measure(s, st) <= maxW {
		return s
	}
	const ellipsis = "…"
	rs := []rune(s)
	lo, hi := 0, len(rs)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if text.Measure(string(rs[:mid])+ellipsis, st) <= maxW {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	if lo == 0 {
		if text.Measure(ellipsis, st) <= maxW {
			return ellipsis
		}
		return ""
	}
	return string(rs[:lo]) + ellipsis
}

// normalizeTheme 用默认主题补齐调用方没填的字段。
func normalizeTheme(th render.Theme) render.Theme {
	def := render.DefaultTheme(th.Dark)
	if th.FontFamily == "" {
		th.FontFamily = def.FontFamily
	}
	if th.FontSize <= 0 {
		th.FontSize = def.FontSize
	}
	if th.NodeFill == "" {
		th.NodeFill = def.NodeFill
	}
	if th.NodeStroke == "" {
		th.NodeStroke = def.NodeStroke
	}
	if th.NodeText == "" {
		th.NodeText = def.NodeText
	}
	if th.LineStroke == "" {
		th.LineStroke = def.LineStroke
	}
	if th.LineText == "" {
		th.LineText = def.LineText
	}
	if th.LineLabelBg == "" {
		th.LineLabelBg = def.LineLabelBg
	}
	if th.ClusterFill == "" {
		th.ClusterFill = def.ClusterFill
	}
	if th.ClusterStroke == "" {
		th.ClusterStroke = def.ClusterStroke
	}
	if th.ClusterText == "" {
		th.ClusterText = def.ClusterText
	}
	if th.Accent == "" {
		th.Accent = def.Accent
	}
	if len(th.Palette) == 0 {
		th.Palette = def.Palette
	}
	return th
}

// surfaceColor 返回画布底色的替代值，用于按 fill-opacity 语义混合填充色。
func surfaceColor(th render.Theme) string {
	if th.LineLabelBg != "" {
		return th.LineLabelBg
	}
	if th.Dark {
		return "#161b22"
	}
	return "#ffffff"
}

// formatValue 近似实现上游 valueFormat 支持的常见 D3 格式：
// 千分位 `,`、`$` 前缀、固定小数 `.Nf`、百分比 `%`，以及 `$0,0`
// 这种「货币 + 千分位 + 0 位小数」的写法。更复杂的 D3 格式（科学计数法、
// 对齐填充等）不在本包范围内，会退回为按默认千分位格式输出。
func formatValue(v float64, format string) string {
	f := strings.TrimSpace(format)
	if f == "" {
		f = ","
	}
	prefix := ""
	if strings.HasPrefix(f, "$") {
		prefix = "$"
		f = f[1:]
	}
	percent := strings.Contains(f, "%")
	f = strings.ReplaceAll(f, "%", "")
	grouping := strings.Contains(f, ",")
	zeroPattern := strings.Contains(f, "0,0")
	decimals := -1
	if i := strings.IndexByte(f, '.'); i >= 0 {
		j := i + 1
		for j < len(f) && f[j] >= '0' && f[j] <= '9' {
			j++
		}
		if j > i+1 {
			if n, err := strconv.Atoi(f[i+1 : j]); err == nil {
				decimals = n
			}
		}
	}
	if zeroPattern {
		decimals = 0
		grouping = true
	}
	val := v
	if percent {
		val *= 100
	}
	var s string
	if decimals < 0 {
		s = strconv.FormatFloat(val, 'f', 2, 64)
		if strings.Contains(s, ".") {
			s = strings.TrimRight(s, "0")
			s = strings.TrimRight(s, ".")
		}
	} else {
		s = strconv.FormatFloat(val, 'f', decimals, 64)
	}
	if grouping {
		s = groupThousands(s)
	}
	if percent {
		s += "%"
	}
	return prefix + s
}

// groupThousands 给整数部分加千分位分隔符。
func groupThousands(s string) string {
	sign := ""
	if strings.HasPrefix(s, "-") {
		sign = "-"
		s = s[1:]
	}
	intPart, frac, hasFrac := strings.Cut(s, ".")
	var b strings.Builder
	for i := 0; i < len(intPart); i++ {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteByte(intPart[i])
	}
	out := sign + b.String()
	if hasFrac {
		out += "." + frac
	}
	return out
}

// contrastText 为底色挑选文字色：在 #1f2328 与白色之间选 WCAG 对比度
// 更高的一个；若都达不到 AA 正文的 4.5:1，再退到纯黑。
func contrastText(fill string, th render.Theme) string {
	r, g, b, ok := parseHexColor(fill)
	if !ok {
		return th.NodeText
	}
	const (
		darkText  = "#1f2328"
		blackText = "#000000"
		lightText = "#ffffff"
		minRatio  = 4.5
	)
	lum := relativeLuminance(r, g, b)
	darkLum := relativeLuminance(0x1f, 0x23, 0x28)
	lightRatio := contrastRatio(lum, 1.0)
	darkRatio := contrastRatio(lum, darkLum)
	if math.Max(lightRatio, darkRatio) >= minRatio {
		if lightRatio >= darkRatio {
			return lightText
		}
		return darkText
	}
	if contrastRatio(lum, 0) >= lightRatio {
		return blackText
	}
	return lightText
}

// shadeColor 在浅色主题把颜色压暗、深色主题提亮，用于段/叶描边。
func shadeColor(fill string, dark bool) string {
	r, g, b, ok := parseHexColor(fill)
	if !ok {
		return fill
	}
	if dark {
		const f = 0.28
		return formatHex(mixChannel(r, 255, f), mixChannel(g, 255, f), mixChannel(b, 255, f))
	}
	const f = 0.22
	return formatHex(mixChannel(r, 0, f), mixChannel(g, 0, f), mixChannel(b, 0, f))
}

// blendColor 把 base 以 alpha 比例混合到 surface 上；两者任一方不是
// 十六进制颜色时原样返回 base，让命名颜色也能直接生效。
func blendColor(base, surface string, alpha float64) string {
	br, bg, bb, ok := parseHexColor(base)
	if !ok {
		return base
	}
	sr, sg, sb, ok := parseHexColor(surface)
	if !ok {
		return base
	}
	return formatHex(
		mixChannel(sr, br, alpha),
		mixChannel(sg, bg, alpha),
		mixChannel(sb, bb, alpha),
	)
}

func mixChannel(from, to int, f float64) int {
	v := float64(from) + (float64(to)-float64(from))*f
	return int(math.Round(v))
}

func formatHex(r, g, b int) string {
	return fmt.Sprintf("#%02x%02x%02x", clampByte(r), clampByte(g), clampByte(b))
}

func clampByte(v int) int {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}

// isColorValue 与 internal/svgtest 的颜色白名单保持一致：只接受 #hex、
// rgb()/rgba()、纯字母的命名颜色以及 none/transparent。
func isColorValue(s string) bool {
	if s == "" {
		return false
	}
	if s == "none" || s == "transparent" {
		return true
	}
	if strings.HasPrefix(s, "#") {
		hex := s[1:]
		switch len(hex) {
		case 3, 4, 6, 8:
		default:
			return false
		}
		for i := 0; i < len(hex); i++ {
			if _, ok := hexNibble(hex[i]); !ok {
				return false
			}
		}
		return true
	}
	if strings.HasPrefix(s, "rgb(") || strings.HasPrefix(s, "rgba(") {
		if !strings.HasSuffix(s, ")") {
			return false
		}
		open := strings.IndexByte(s, '(')
		for _, r := range s[open+1 : len(s)-1] {
			if !(r >= '0' && r <= '9' || r == ',' || r == '.' || r == '%' || r == ' ') {
				return false
			}
		}
		return true
	}
	for _, r := range s {
		if !unicode.IsLetter(r) {
			return false
		}
	}
	return true
}

// parseHexColor 解析 #rgb、#rgba、#rrggbb 与 #rrggbbaa（忽略 alpha）。
func parseHexColor(s string) (r, g, b int, ok bool) {
	if len(s) < 4 || s[0] != '#' {
		return 0, 0, 0, false
	}
	hex := s[1:]
	if len(hex) == 3 || len(hex) == 4 {
		var v [3]int
		for i := 0; i < 3; i++ {
			x, ok := hexNibble(hex[i])
			if !ok {
				return 0, 0, 0, false
			}
			v[i] = x*16 + x
		}
		return v[0], v[1], v[2], true
	}
	if len(hex) < 6 {
		return 0, 0, 0, false
	}
	var v [3]int
	for i := 0; i < 3; i++ {
		hi, ok1 := hexNibble(hex[2*i])
		lo, ok2 := hexNibble(hex[2*i+1])
		if !ok1 || !ok2 {
			return 0, 0, 0, false
		}
		v[i] = hi*16 + lo
	}
	return v[0], v[1], v[2], true
}

func hexNibble(c byte) (int, bool) {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0'), true
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10, true
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10, true
	}
	return 0, false
}

// relativeLuminance 按 WCAG 2.x 定义计算 sRGB 颜色的相对亮度。
func relativeLuminance(r, g, b int) float64 {
	return 0.2126*srgbLinear(r) + 0.7152*srgbLinear(g) + 0.0722*srgbLinear(b)
}

func srgbLinear(c int) float64 {
	v := float64(c) / 255
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func contrastRatio(l1, l2 float64) float64 {
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

func luminanceOfHex(s string) (float64, bool) {
	r, g, b, ok := parseHexColor(s)
	if !ok {
		return 0, false
	}
	return relativeLuminance(r, g, b), true
}
