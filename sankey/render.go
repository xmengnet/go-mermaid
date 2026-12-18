package sankey

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// Render 把 sankey 图绘制成 SVG。
//
// 布局移植自 d3-sankey 0.12.3（上游 `sankeyRenderer.ts` 用的就是它）：
// 先按 BFS 求每个节点的 depth/height，再按 nodeAlignment 把节点分到列，
// 用 ky 缩放把每列节点铺满高度，然后做 6 轮 relax + resolveCollisions
// 迭代，最后把每条流量的中心线与厚度算出来。节点条是矩形，流量是
// 一条三次贝塞尔中心线按厚度描边（d3 的 linkHorizontal），标签写在
// 节点条外侧。
//
// 输出只使用 render.Doc 的 rect / path / text / group，可通过
// internal/svgtest 的白名单校验。nil 图返回错误；既没有节点也没有
// 标题时返回 render.EmptySVG()。
func Render(d *Diagram, th render.Theme) (string, error) {
	if d == nil {
		return "", fmt.Errorf("sankey: nil diagram")
	}
	th = normalizeTheme(th)
	cfg := d.Config.normalized()
	title := strings.TrimSpace(d.Title)
	if len(d.Nodes) == 0 && title == "" {
		return render.EmptySVG(), nil
	}

	boxes, bands, err := layout(d, cfg)
	if err != nil {
		return "", err
	}

	doc := render.NewDoc()
	box := newBounds(0, 0, cfg.Width, cfg.Height)

	// 节点配色：上游用 d3.scaleOrdinal(d3.schemeTableau10)，按节点
	// 首次出现的顺序取色，正好与 render.Theme.Palette 的顺序一致。
	nodeColor := func(i int, id string) string {
		if c, ok := cfg.NodeColors[id]; ok && c != "" {
			return c
		}
		if len(th.Palette) == 0 {
			return th.NodeFill
		}
		return th.Palette[i%len(th.Palette)]
	}
	colorOf := make(map[*Node]string, len(boxes))
	for i, b := range boxes {
		colorOf[b.node] = nodeColor(i, b.node.ID)
	}

	// 流量：先画，压在节点条下面。
	doc.Group(`class="links"`, func() {
		for _, l := range bands {
			stroke := linkStroke(cfg.LinkColor, colorOf[l.source.node], colorOf[l.target.node])
			x0, x1 := l.source.x1, l.target.x0
			mx := (x0 + x1) / 2
			path := fmt.Sprintf("M%.2f,%.2f C%.2f,%.2f %.2f,%.2f %.2f,%.2f",
				x0, l.y0, mx, l.y0, mx, l.y1, x1, l.y1)
			width := l.width
			if width < 1 {
				width = 1
			}
			doc.Path(path, "none", stroke, width, `class="link" stroke-opacity="0.5"`)
			box.add(x0, math.Min(l.y0, l.y1)-width/2, x1, math.Max(l.y0, l.y1)+width/2)
		}
	})

	// 节点条。
	doc.Group(`class="nodes"`, func() {
		for _, b := range boxes {
			w := b.x1 - b.x0
			h := b.y1 - b.y0
			if w <= 0 || h <= 0 {
				continue
			}
			doc.Rect(b.x0, b.y0, w, h, 0, colorOf[b.node], "", 0, `class="node"`)
			box.add(b.x0, b.y0, b.x1, b.y1)
		}
	})

	// 标签。
	centralLayer := centralNodeLayer(boxes)
	doc.Group(`class="node-labels"`, func() {
		for _, b := range boxes {
			lines := labelLines(b.node, cfg)
			if len(lines) == 0 {
				continue
			}
			x, anchor := labelPosition(b, cfg, centralLayer)
			cy := (b.y0 + b.y1) / 2
			st := render.TextStyle{
				Family: th.FontFamily, Size: labelFontSize,
				Color: th.NodeText, Anchor: anchor,
			}
			if cfg.LabelStyle == "outlined" {
				drawLabelBackground(doc, x, cy, lines, anchor, th)
			}
			doc.TextLines(x, cy, lines, st, `class="sankey-label"`)
			box.addText(x, cy, lines, anchor, text.Style{Family: th.FontFamily, Size: labelFontSize})
		}
	})

	// 标题：上游 sankey 渲染器不画标题，这里补上并把 viewBox 向上撑开。
	if title != "" {
		titleY := -titleFontSize
		doc.Text(cfg.Width/2, titleY+titleFontSize*0.36, title, render.TextStyle{
			Family: th.FontFamily, Size: titleFontSize, Bold: true,
			Color: th.NodeText, Anchor: "middle",
		}, `class="sankeyTitle"`)
		box.addText(cfg.Width/2, titleY, []string{title}, "middle",
			text.Style{Family: th.FontFamily, Size: titleFontSize, Bold: true})
	}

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
	if th.LineLabelBg == "" {
		th.LineLabelBg = fallback.LineLabelBg
	}
	if len(th.Palette) == 0 {
		th.Palette = fallback.Palette
	}
	return th
}

// linkStroke 按 linkColor 配置决定流量颜色。gradient 需要
// linearGradient（不在保守 SVG 子集里），因此退化为 source 颜色。
func linkStroke(mode, source, target string) string {
	switch mode {
	case "source", "gradient":
		return source
	case "target":
		return target
	default:
		return mode
	}
}

// labelLines 返回节点标签的文本行：显示数值时是「ID + 数值」两行。
func labelLines(n *Node, cfg Config) []string {
	if n.ID == "" {
		return nil
	}
	if cfg.HideValues {
		return []string{n.ID}
	}
	return []string{n.ID, cfg.Prefix + formatValue(n.Value) + cfg.Suffix}
}

// formatValue 复刻上游 `Math.round(value * 100) / 100` 的两位小数口径。
func formatValue(v float64) string {
	r := math.Round(v*100) / 100
	return strconv.FormatFloat(r, 'f', -1, 64)
}

// centralNodeLayer 返回数值最大的节点所在列，供 outlined 标签定位使用。
func centralNodeLayer(boxes []*nodeBox) int {
	maxValue := 0.0
	layer := 0
	for _, b := range boxes {
		if b.value > maxValue {
			maxValue = b.value
			layer = b.layer
		}
	}
	return layer
}

// labelPosition 复刻上游 getLabelPosition：legacy 按节点条横坐标，
// outlined 按节点列相对中心列的位置。
func labelPosition(b *nodeBox, cfg Config, centralLayer int) (float64, string) {
	if cfg.LabelStyle == "outlined" {
		if b.layer < centralLayer {
			return b.x0 - labelOffset, "end"
		}
		return b.x1 + labelOffset, "start"
	}
	if b.x0 < cfg.Width/2 {
		return b.x1 + labelOffset, "start"
	}
	return b.x0 - labelOffset, "end"
}

// drawLabelBackground 在 outlined 模式下给标签垫一块底色矩形。
func drawLabelBackground(doc *render.Doc, x, cy float64, lines []string, anchor string, th render.Theme) {
	st := text.Style{Family: th.FontFamily, Size: labelFontSize}
	w, h := text.MeasureLines(lines, st)
	if w <= 0 || h <= 0 {
		return
	}
	pad := 2.0
	left := x
	switch anchor {
	case "start":
		left = x - pad
	case "end":
		left = x - w - pad
	default:
		left = x - w/2 - pad
	}
	doc.Rect(left, cy-h/2-pad/2, w+2*pad, h+pad, 2, th.LineLabelBg, "", 0, `class="sankey-label-bg"`)
}

// bounds 累积绘制内容的包围盒，用来把 viewBox 撑到能装下所有标签。
type bounds struct {
	minX, minY, maxX, maxY float64
}

func newBounds(x0, y0, x1, y1 float64) *bounds {
	return &bounds{minX: x0, minY: y0, maxX: x1, maxY: y1}
}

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

// addText 把一块居中于 (x, y) 的多行文本的包围盒并入。
func (b *bounds) addText(x, y float64, lines []string, anchor string, st text.Style) {
	if len(lines) == 0 {
		return
	}
	w, h := text.MeasureLines(lines, st)
	left := x
	switch anchor {
	case "start":
		left = x
	case "end":
		left = x - w
	default:
		left = x - w/2
	}
	b.add(left, y-h/2, left+w, y+h/2)
}

func (b *bounds) width() float64  { return b.maxX - b.minX }
func (b *bounds) height() float64 { return b.maxY - b.minY }

// nodeBox 是布局阶段的一个节点。
type nodeBox struct {
	node   *Node
	index  int
	depth  int
	height int
	layer  int
	value  float64

	x0, x1, y0, y1 float64

	sourceLinks []*linkBand
	targetLinks []*linkBand
}

// linkBand 是布局阶段的一条流量。
type linkBand struct {
	link   *Link
	index  int
	source *nodeBox
	target *nodeBox
	width  float64
	y0, y1 float64
}

// layout 复刻 d3-sankey 的完整布局流程。
func layout(d *Diagram, cfg Config) ([]*nodeBox, []*linkBand, error) {
	boxes := make([]*nodeBox, len(d.Nodes))
	byID := make(map[string]*nodeBox, len(d.Nodes))
	for i, n := range d.Nodes {
		b := &nodeBox{node: n, index: i}
		boxes[i] = b
		byID[n.ID] = b
	}
	bands := make([]*linkBand, len(d.Links))
	for i, l := range d.Links {
		s, ok := byID[l.Source.ID]
		if !ok {
			return nil, nil, fmt.Errorf("sankey: link source %q is not a known node", l.Source.ID)
		}
		t, ok := byID[l.Target.ID]
		if !ok {
			return nil, nil, fmt.Errorf("sankey: link target %q is not a known node", l.Target.ID)
		}
		b := &linkBand{link: l, index: i, source: s, target: t}
		bands[i] = b
		s.sourceLinks = append(s.sourceLinks, b)
		t.targetLinks = append(t.targetLinks, b)
	}

	for _, b := range boxes {
		var out, in float64
		for _, l := range b.sourceLinks {
			out += l.link.Value
		}
		for _, l := range b.targetLinks {
			in += l.link.Value
		}
		b.value = math.Max(out, in)
		b.node.Value = b.value
	}

	if err := computeDepths(boxes); err != nil {
		return nil, nil, err
	}
	computeHeights(boxes)
	columns := computeLayers(boxes, cfg)
	computeNodeBreadths(columns, cfg)
	computeLinkBreadths(boxes)
	return boxes, bands, nil
}

// computeDepths 按 BFS 给每个节点分配 depth（到源点的最长距离）。
func computeDepths(boxes []*nodeBox) error {
	n := len(boxes)
	current := append([]*nodeBox(nil), boxes...)
	x := 0
	for len(current) > 0 {
		for _, b := range current {
			b.depth = x
		}
		seen := make(map[*nodeBox]bool, len(current))
		var next []*nodeBox
		for _, b := range current {
			for _, l := range b.sourceLinks {
				if !seen[l.target] {
					seen[l.target] = true
					next = append(next, l.target)
				}
			}
		}
		x++
		if x > n {
			return fmt.Errorf("sankey: circular link")
		}
		current = next
	}
	return nil
}

// computeHeights 按反向 BFS 给每个节点分配 height（到汇点的最长距离）。
func computeHeights(boxes []*nodeBox) {
	n := len(boxes)
	current := append([]*nodeBox(nil), boxes...)
	x := 0
	for len(current) > 0 {
		for _, b := range current {
			b.height = x
		}
		seen := make(map[*nodeBox]bool, len(current))
		var next []*nodeBox
		for _, b := range current {
			for _, l := range b.targetLinks {
				if !seen[l.source] {
					seen[l.source] = true
					next = append(next, l.source)
				}
			}
		}
		x++
		if x > n {
			return
		}
		current = next
	}
}

// computeLayers 按 nodeAlignment 把节点分到列，并算出每列的横坐标。
func computeLayers(boxes []*nodeBox, cfg Config) [][]*nodeBox {
	maxDepth := 0
	for _, b := range boxes {
		if b.depth > maxDepth {
			maxDepth = b.depth
		}
	}
	x := maxDepth + 1
	kx := 0.0
	if x > 1 {
		kx = (cfg.Width - cfg.NodeWidth) / float64(x-1)
	}
	columns := make([][]*nodeBox, x)
	for _, b := range boxes {
		i := int(math.Floor(align(b, x, cfg.NodeAlignment)))
		if i < 0 {
			i = 0
		}
		if i > x-1 {
			i = x - 1
		}
		b.layer = i
		b.x0 = float64(i) * kx
		b.x1 = b.x0 + cfg.NodeWidth
		columns[i] = append(columns[i], b)
	}
	return columns
}

// align 复刻 d3-sankey 的四种 nodeAlign。
func align(b *nodeBox, n int, mode string) float64 {
	switch mode {
	case "left":
		return float64(b.depth)
	case "right":
		return float64(n - 1 - b.height)
	case "center":
		if len(b.targetLinks) > 0 {
			return float64(b.depth)
		}
		if len(b.sourceLinks) > 0 {
			m := math.Inf(1)
			for _, l := range b.sourceLinks {
				if d := float64(l.target.depth); d < m {
					m = d
				}
			}
			return m - 1
		}
		return 0
	default: // justify
		if len(b.sourceLinks) > 0 {
			return float64(b.depth)
		}
		return float64(n - 1)
	}
}

// computeNodeBreadths 先按 ky 缩放铺满高度，再做 6 轮 relax 迭代。
func computeNodeBreadths(columns [][]*nodeBox, cfg Config) {
	py := cfg.NodePadding
	maxLen := 0
	for _, col := range columns {
		if len(col) > maxLen {
			maxLen = len(col)
		}
	}
	if maxLen > 1 {
		if v := cfg.Height / float64(maxLen-1); v < py {
			py = v
		}
	}
	initializeNodeBreadths(columns, cfg, py)
	for i := 0; i < layoutIterations; i++ {
		alpha := math.Pow(0.99, float64(i))
		beta := math.Max(1-alpha, float64(i+1)/float64(layoutIterations))
		relaxRightToLeft(columns, alpha, beta, py, cfg.Height)
		relaxLeftToRight(columns, alpha, beta, py, cfg.Height)
	}
}

// initializeNodeBreadths 用统一的 ky 把每列节点铺开并居中。
func initializeNodeBreadths(columns [][]*nodeBox, cfg Config, py float64) {
	ky := math.Inf(1)
	for _, col := range columns {
		var sum float64
		for _, b := range col {
			sum += b.value
		}
		if sum <= 0 {
			continue
		}
		if v := (cfg.Height - float64(len(col)-1)*py) / sum; v < ky {
			ky = v
		}
	}
	if math.IsInf(ky, 1) {
		ky = 0
	}
	for _, col := range columns {
		y := 0.0
		for _, b := range col {
			b.y0 = y
			b.y1 = y + b.value*ky
			y = b.y1 + py
			for _, l := range b.sourceLinks {
				l.width = l.link.Value * ky
			}
		}
		if len(col) > 0 {
			y = (cfg.Height - y + py) / float64(len(col)+1)
			for i, b := range col {
				b.y0 += y * float64(i+1)
				b.y1 += y * float64(i+1)
			}
		}
		reorderLinks(col)
	}
}

// relaxLeftToRight 按入边把节点往理想位置拉，然后消解重叠。
func relaxLeftToRight(columns [][]*nodeBox, alpha, beta, py, height float64) {
	for i := 1; i < len(columns); i++ {
		col := columns[i]
		for _, target := range col {
			var y, w float64
			for _, l := range target.targetLinks {
				v := l.link.Value * float64(target.layer-l.source.layer)
				y += targetTop(l.source, l.target, py) * v
				w += v
			}
			if !(w > 0) {
				continue
			}
			dy := (y/w - target.y0) * alpha
			target.y0 += dy
			target.y1 += dy
			reorderNodeLinks(target)
		}
		sort.SliceStable(col, func(a, b int) bool { return col[a].y0 < col[b].y0 })
		resolveCollisions(col, beta, py, height)
	}
}

// relaxRightToLeft 按出边把节点往理想位置拉，然后消解重叠。
func relaxRightToLeft(columns [][]*nodeBox, alpha, beta, py, height float64) {
	for i := len(columns) - 2; i >= 0; i-- {
		col := columns[i]
		for _, source := range col {
			var y, w float64
			for _, l := range source.sourceLinks {
				v := l.link.Value * float64(l.target.layer-source.layer)
				y += sourceTop(l.source, l.target, py) * v
				w += v
			}
			if !(w > 0) {
				continue
			}
			dy := (y/w - source.y0) * alpha
			source.y0 += dy
			source.y1 += dy
			reorderNodeLinks(source)
		}
		sort.SliceStable(col, func(a, b int) bool { return col[a].y0 < col[b].y0 })
		resolveCollisions(col, beta, py, height)
	}
}

// resolveCollisions 以中间节点为支点，向两侧推开重叠的节点。
func resolveCollisions(nodes []*nodeBox, alpha, py, height float64) {
	if len(nodes) == 0 {
		return
	}
	i := len(nodes) >> 1
	subject := nodes[i]
	resolveCollisionsBottomToTop(nodes, subject.y0-py, i-1, alpha, py)
	resolveCollisionsTopToBottom(nodes, subject.y1+py, i+1, alpha, py)
	resolveCollisionsBottomToTop(nodes, height, len(nodes)-1, alpha, py)
	resolveCollisionsTopToBottom(nodes, 0, 0, alpha, py)
}

// resolveCollisionsTopToBottom 把重叠的节点往下推。
func resolveCollisionsTopToBottom(nodes []*nodeBox, y float64, i int, alpha, py float64) {
	for ; i < len(nodes); i++ {
		node := nodes[i]
		dy := (y - node.y0) * alpha
		if dy > 1e-6 {
			node.y0 += dy
			node.y1 += dy
		}
		y = node.y1 + py
	}
}

// resolveCollisionsBottomToTop 把重叠的节点往上推。
func resolveCollisionsBottomToTop(nodes []*nodeBox, y float64, i int, alpha, py float64) {
	for ; i >= 0; i-- {
		node := nodes[i]
		dy := (node.y1 - y) * alpha
		if dy > 1e-6 {
			node.y0 -= dy
			node.y1 -= dy
		}
		y = node.y0 - py
	}
}

// reorderNodeLinks 按对端节点的纵坐标重排两侧的流量顺序。
func reorderNodeLinks(node *nodeBox) {
	for _, l := range node.targetLinks {
		src := l.source
		sort.SliceStable(src.sourceLinks, func(a, b int) bool {
			return ascendingTargetBreadth(src.sourceLinks[a], src.sourceLinks[b])
		})
	}
	for _, l := range node.sourceLinks {
		dst := l.target
		sort.SliceStable(dst.targetLinks, func(a, b int) bool {
			return ascendingSourceBreadth(dst.targetLinks[a], dst.targetLinks[b])
		})
	}
}

// reorderLinks 按对端节点的纵坐标重排一列节点的流量顺序。
func reorderLinks(nodes []*nodeBox) {
	for _, node := range nodes {
		sort.SliceStable(node.sourceLinks, func(a, b int) bool {
			return ascendingTargetBreadth(node.sourceLinks[a], node.sourceLinks[b])
		})
		sort.SliceStable(node.targetLinks, func(a, b int) bool {
			return ascendingSourceBreadth(node.targetLinks[a], node.targetLinks[b])
		})
	}
}

func ascendingTargetBreadth(a, b *linkBand) bool {
	if a.target.y0 != b.target.y0 {
		return a.target.y0 < b.target.y0
	}
	return a.index < b.index
}

func ascendingSourceBreadth(a, b *linkBand) bool {
	if a.source.y0 != b.source.y0 {
		return a.source.y0 < b.source.y0
	}
	return a.index < b.index
}

// targetTop 返回能让 source→target 这条流量最顺的 target.y0。
func targetTop(source, target *nodeBox, py float64) float64 {
	y := source.y0 - float64(len(source.sourceLinks)-1)*py/2
	for _, l := range source.sourceLinks {
		if l.target == target {
			break
		}
		y += l.width + py
	}
	for _, l := range target.targetLinks {
		if l.source == source {
			break
		}
		y -= l.width
	}
	return y
}

// sourceTop 返回能让 source→target 这条流量最顺的 source.y0。
func sourceTop(source, target *nodeBox, py float64) float64 {
	y := target.y0 - float64(len(target.targetLinks)-1)*py/2
	for _, l := range target.targetLinks {
		if l.source == source {
			break
		}
		y += l.width + py
	}
	for _, l := range source.sourceLinks {
		if l.target == target {
			break
		}
		y -= l.width
	}
	return y
}

// computeLinkBreadths 把每条流量在两端节点条上的中心线位置算出来。
func computeLinkBreadths(boxes []*nodeBox) {
	for _, b := range boxes {
		y0 := b.y0
		y1 := y0
		for _, l := range b.sourceLinks {
			l.y0 = y0 + l.width/2
			y0 += l.width
		}
		for _, l := range b.targetLinks {
			l.y1 = y1 + l.width/2
			y1 += l.width
		}
	}
}
