package mindmap

import (
	"fmt"
	"math"
	"strings"

	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// 布局与渲染常量。
const (
	// rankGap 是相邻层级列之间的净空（上游 getData 的 rankSpacing 原为 50）。
	rankGap = 56.0
	// siblingGap 是同侧相邻子树之间的净空（上游 nodeSpacing 原为 50）。
	siblingGap = 24.0
	// viewportPad 是内容四周的外边距。
	viewportPad = 24.0
	// titleFontSize 与 titleGap 控制顶部标题的字号与到内容的距离。
	titleFontSize = 18.0
	titleGap      = 14.0
	// branchSectionCount 是上游 MAX_SECTIONS - 1：非根节点的分支编号在
	// 0..10 之间轮换。
	branchSectionCount = 11
	// nodeStrokeWidth 是形状描边宽度。
	nodeStrokeWidth = 1.5
)

// treeNode 是布局阶段的树节点，携带层级、所在侧与子树高度。
type treeNode struct {
	node     *Node
	depth    int
	side     int // -1 左，+1 右，0 根
	children []*treeNode
	subH     float64 // 整棵子树占用的垂直高度
}

// Render 布局并绘制一张 mindmap。
//
// 它把布局结果写回 d.Nodes（X/Y/Width/Height/Padding/Lines/Section），
// 只输出保守 SVG 子集。空图（没有根节点）返回 render.EmptySVG()。
func Render(d *Diagram, th render.Theme) (string, error) {
	if d == nil {
		return "", fmt.Errorf("mindmap: nil diagram")
	}
	if d.Root == nil {
		return render.EmptySVG(), nil
	}
	th = normalizeTheme(th)
	cfg := d.Config.normalized()

	nodes := d.Nodes
	if len(nodes) == 0 {
		nodes = flattenTree(d.Root)
	}

	// 1. 测量节点，2. 分配分支色号，3. 左右展开树布局。
	st := text.Style{Family: th.FontFamily, Size: th.FontSize}
	for _, n := range nodes {
		measureNode(n, st, cfg)
	}
	assignSections(d.Root, cfg.ColorBy)

	root := buildTree(d.Root, 0, 0)
	for _, c := range root.children {
		measureSubtree(c)
	}
	left, right := splitSides(root)

	d.Root.X, d.Root.Y = 0, 0
	placeSide(left, columnCenters(root, -1))
	placeSide(right, columnCenters(root, 1))

	// 4. 计算视口（包含所有节点、标题与边距）。
	contentMinX, contentMaxX, contentMinY, contentMaxY := contentBounds(nodes)
	viewMinX, viewMaxX := contentMinX, contentMaxX
	viewMinY := contentMinY
	viewMaxY := contentMaxY

	hasTitle := strings.TrimSpace(d.Title) != ""
	titleX, titleY := 0.0, 0.0
	if hasTitle {
		titleX = (contentMinX + contentMaxX) / 2
		titleY = contentMinY - titleGap
		tw, _ := text.MeasureLines([]string{d.Title},
			text.Style{Family: th.FontFamily, Size: titleFontSize, Bold: true})
		viewMinX = math.Min(viewMinX, titleX-tw/2)
		viewMaxX = math.Max(viewMaxX, titleX+tw/2)
		viewMinY = math.Min(viewMinY, titleY-titleFontSize)
	}

	minX := viewMinX - viewportPad
	minY := viewMinY - viewportPad
	maxX := viewMaxX + viewportPad
	maxY := viewMaxY + viewportPad
	width := maxX - minX
	height := maxY - minY

	doc := render.NewDoc()
	doc.MinX = minX
	doc.MinY = minY
	doc.SetSize(width, height)

	if th.Background != "" {
		doc.Rect(minX, minY, width, height, 0, th.Background, "", 0, `class="mindmap-background"`)
	}

	// 先画连线，再画节点（形状 + 标签），最后画标题。
	drawEdges(doc, root, th)
	drawNodes(doc, root, th)
	if hasTitle {
		doc.Text(titleX, titleY, d.Title, render.TextStyle{
			Family: th.FontFamily, Size: titleFontSize, Bold: true,
			Color: th.NodeText, Anchor: "middle",
		}, `class="mindmap-title"`)
	}
	return doc.String(), nil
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
	if len(th.Palette) == 0 {
		th.Palette = def.Palette
	}
	return th
}

func flattenTree(n *Node) []*Node {
	if n == nil {
		return nil
	}
	out := []*Node{n}
	for _, c := range n.Children {
		out = append(out, flattenTree(c)...)
	}
	return out
}

// measureNode 按上游 svgDraw.ts drawNode 的口径算节点尺寸：
// 标签先按 maxNodeWidth 折行，再量出最宽行与总行高；高度加
// fontSize*1.1*0.5 与内边距，宽度加两倍内边距。
func measureNode(n *Node, st text.Style, cfg Config) {
	label := labelText(n.Descr)
	lines := text.Wrap(label, st, cfg.MaxNodeWidth)
	if len(lines) == 0 {
		lines = []string{""}
	}
	lw, lh := text.MeasureLines(lines, st)

	pad := cfg.Padding
	switch n.Shape {
	case ShapeRoundedRect, ShapeRect, ShapeHexagon:
		// 上游对这些形状把 padding 翻倍。
		pad *= 2
	}
	w := lw + 2*pad
	h := lh + st.Size*1.1*0.5 + pad

	switch n.Shape {
	case ShapeCircle:
		// 圆要装下整个文字包围盒：直径不小于矩形的对角线加内边距。
		d := math.Max(math.Max(w, h), math.Hypot(lw, lh)+pad)
		if d < 44 {
			d = 44
		}
		w, h = d, d
	case ShapeCloud, ShapeBang:
		// 云朵的鼓包与 bang 的圆角会吃掉一部分盒内空间。
		w += pad * 0.8
		h += pad * 0.5
	case ShapeHexagon:
		// 六边形的左右尖角占用额外宽度（上游把多边形画得比节点框更宽）。
		w += h * 0.5
	}
	if w < 32 {
		w = 32
	}
	if h < 28 {
		h = 28
	}

	n.Lines = lines
	n.Padding = pad
	n.Width = w
	n.Height = h
}

// labelText 把上游 drawNode 的 `<br>` / `<br/>` 换成换行符（不区分大小写）。
func labelText(s string) string {
	if s == "" || !strings.Contains(strings.ToLower(s), "<br") {
		return s
	}
	lower := strings.ToLower(s)
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == '<' {
			if next, ok := matchBR(lower, i); ok {
				b.WriteByte('\n')
				i = next
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

func matchBR(lower string, i int) (int, bool) {
	if !strings.HasPrefix(lower[i:], "<br") {
		return 0, false
	}
	j := i + 3
	if j < len(lower) && lower[j] == '/' {
		j++
	}
	if j < len(lower) && lower[j] == '>' {
		return j + 1, true
	}
	return 0, false
}

// assignSections 复现上游 MindmapDB.assignSections：
//   - "branch"：根的子节点按出现顺序取得 section 0..10（模 11），后代继承；
//   - "depth"：深度 d>=1 的节点取得 (d-1) mod 11，与分支无关；
//   - 根节点始终是 RootSection。
func assignSections(root *Node, colorBy string) {
	root.Section = RootSection
	if colorBy == "depth" {
		var walk func(n *Node, depth int)
		walk = func(n *Node, depth int) {
			if n != root {
				n.Section = (depth - 1) % branchSectionCount
			}
			for _, c := range n.Children {
				walk(c, depth+1)
			}
		}
		for _, c := range root.Children {
			walk(c, 1)
		}
		return
	}
	for i, c := range root.Children {
		assignBranch(c, i%branchSectionCount)
	}
}

func assignBranch(n *Node, section int) {
	n.Section = section
	for _, c := range n.Children {
		assignBranch(c, section)
	}
}

func buildTree(n *Node, depth, side int) *treeNode {
	t := &treeNode{node: n, depth: depth, side: side}
	for _, c := range n.Children {
		t.children = append(t.children, buildTree(c, depth+1, side))
	}
	return t
}

// measureSubtree 计算子树占用的垂直高度：子子树高度之和加间距，
// 不小于节点自身高度。
func measureSubtree(t *treeNode) float64 {
	total := 0.0
	for _, c := range t.children {
		total += measureSubtree(c)
	}
	if len(t.children) > 1 {
		total += siblingGap * float64(len(t.children)-1)
	}
	if total < t.node.Height {
		total = t.node.Height
	}
	t.subH = total
	return total
}

// splitSides 把根的子分支按子树高度贪心分到左右两侧（更空的一侧优先，
// 相同时先右后左），并让每个分支及其全部后代固定在同一侧。
func splitSides(root *treeNode) (left, right []*treeNode) {
	sumL, sumR := 0.0, 0.0
	for _, c := range root.children {
		if sumR <= sumL {
			setSide(c, 1)
			right = append(right, c)
			sumR += c.subH
		} else {
			setSide(c, -1)
			left = append(left, c)
			sumL += c.subH
		}
	}
	return left, right
}

func setSide(t *treeNode, side int) {
	t.side = side
	for _, c := range t.children {
		setSide(c, side)
	}
}

// columnCenters 计算某一侧各深度列的节点中心 X。列宽取该侧该层
// 最宽节点，列间净空为 rankGap；根节点中心在 X=0。
func columnCenters(root *treeNode, side int) map[int]float64 {
	maxW := map[int]float64{}
	var walk func(t *treeNode)
	walk = func(t *treeNode) {
		if w := t.node.Width; w > maxW[t.depth] {
			maxW[t.depth] = w
		}
		for _, c := range t.children {
			walk(c)
		}
	}
	for _, c := range root.children {
		if c.side == side {
			walk(c)
		}
	}

	maxDepth := 0
	for d := range maxW {
		if d > maxDepth {
			maxDepth = d
		}
	}

	centers := make(map[int]float64, maxDepth)
	edge := float64(side) * root.node.Width / 2
	for d := 1; d <= maxDepth; d++ {
		w, ok := maxW[d]
		if !ok {
			continue
		}
		center := edge + float64(side)*(rankGap+w/2)
		centers[d] = center
		edge = center + float64(side)*w/2
	}
	return centers
}

// placeSide 把同一侧的根子分支垂直居中堆叠在根节点（Y=0）两侧。
func placeSide(list []*treeNode, cols map[int]float64) {
	if len(list) == 0 {
		return
	}
	total := 0.0
	for _, c := range list {
		total += c.subH
	}
	total += siblingGap * float64(len(list)-1)
	start := -total / 2
	for _, c := range list {
		placeSubtree(c, start+c.subH/2, cols)
		start += c.subH + siblingGap
	}
}

// placeSubtree 把节点放在给定列与给定垂直中心，并把子分支围绕它堆叠。
func placeSubtree(t *treeNode, centerY float64, cols map[int]float64) {
	t.node.X = cols[t.depth]
	t.node.Y = centerY
	if len(t.children) == 0 {
		return
	}
	total := 0.0
	for _, c := range t.children {
		total += c.subH
	}
	total += siblingGap * float64(len(t.children)-1)
	start := centerY - total/2
	for _, c := range t.children {
		placeSubtree(c, start+c.subH/2, cols)
		start += c.subH + siblingGap
	}
}

// contentBounds 返回所有节点外接框的并集。
func contentBounds(nodes []*Node) (minX, maxX, minY, maxY float64) {
	first := true
	for _, n := range nodes {
		l, r := n.X-n.Width/2, n.X+n.Width/2
		t, b := n.Y-n.Height/2, n.Y+n.Height/2
		if first {
			minX, maxX, minY, maxY = l, r, t, b
			first = false
			continue
		}
		minX = math.Min(minX, l)
		maxX = math.Max(maxX, r)
		minY = math.Min(minY, t)
		maxY = math.Max(maxY, b)
	}
	return minX, maxX, minY, maxY
}

// sectionColor 返回分支色号对应的调色板颜色；根节点（-1）返回空串。
func sectionColor(section int, th render.Theme) string {
	if section < 0 || len(th.Palette) == 0 {
		return ""
	}
	return th.Palette[section%len(th.Palette)]
}

// nodeColors 是节点绘制用的颜色集合。
type nodeColors struct {
	fill        string
	stroke      string
	strokeWidth float64
	text        string
}

func colorsFor(t *treeNode, th render.Theme) nodeColors {
	n := t.node
	if n.IsRoot {
		c := nodeColors{fill: th.NodeFill, stroke: th.NodeStroke, strokeWidth: nodeStrokeWidth, text: th.NodeText}
		if n.Shape == ShapeDefault {
			c.stroke = ""
			c.strokeWidth = 0
		}
		return c
	}
	fill := sectionColor(n.Section, th)
	if fill == "" {
		fill = th.NodeFill
	}
	c := nodeColors{
		fill:        fill,
		stroke:      shadeColor(fill, th.Dark),
		strokeWidth: nodeStrokeWidth,
		text:        contrastText(fill, th),
	}
	if n.Shape == ShapeDefault {
		// 上游 defaultBkg 只有填充没有描边。
		c.stroke = ""
		c.strokeWidth = 0
	}
	return c
}

// edgeStroke 返回指向子节点的连线颜色：子节点分支色在浅色主题压暗、
// 深色主题提亮的版本。
func edgeStroke(child *Node, th render.Theme) string {
	fill := sectionColor(child.Section, th)
	if fill == "" {
		return th.LineStroke
	}
	return shadeColor(fill, th.Dark)
}

// edgeWidth 让连线随深度变细（根到第一层 3.5，逐层 -0.5，下限 1.5）。
func edgeWidth(depth int) float64 {
	w := 4.0 - 0.5*float64(depth)
	if w < 1.5 {
		w = 1.5
	}
	return w
}

func drawEdges(doc *render.Doc, root *treeNode, th render.Theme) {
	var walk func(t *treeNode)
	walk = func(t *treeNode) {
		for _, c := range t.children {
			px, py, cx, cy := edgeEndpoints(t.node, c.node, c.side)
			doc.Path(edgeCurve(px, py, cx, cy), "none", edgeStroke(c.node, th), edgeWidth(c.depth),
				`class="mindmap-edge"`)
			walk(c)
		}
	}
	walk(root)
}

// edgeEndpoints 返回父节点朝子分支一侧的边缘中心与子节点靠近父节点的
// 边缘中心。side > 0 表示子节点在右侧。
func edgeEndpoints(parent, child *Node, side int) (px, py, cx, cy float64) {
	py, cy = parent.Y, child.Y
	if side > 0 {
		return parent.X + parent.Width/2, py, child.X - child.Width/2, cy
	}
	return parent.X - parent.Width/2, py, child.X + child.Width/2, cy
}

// edgeCurve 生成从 (x0,y0) 到 (x1,y1) 的三次贝塞尔曲线（C）。
func edgeCurve(x0, y0, x1, y1 float64) string {
	half := (x1 - x0) * 0.5
	return "M " + render.Number(x0) + " " + render.Number(y0) +
		" C " + render.Number(x0+half) + " " + render.Number(y0) +
		" " + render.Number(x1-half) + " " + render.Number(y1) +
		" " + render.Number(x1) + " " + render.Number(y1)
}

func drawNodes(doc *render.Doc, root *treeNode, th render.Theme) {
	var walk func(t *treeNode)
	walk = func(t *treeNode) {
		n := t.node
		c := colorsFor(t, th)
		drawShape(doc, n, c)
		if hasVisibleText(n.Lines) {
			doc.TextLines(n.X, n.Y, n.Lines, render.TextStyle{
				Family: th.FontFamily, Size: th.FontSize, Color: c.text, Anchor: "middle",
			}, `class="mindmap-label"`)
		}
		for _, ch := range t.children {
			walk(ch)
		}
	}
	walk(root)
}

func hasVisibleText(lines []string) bool {
	for _, l := range lines {
		if strings.TrimSpace(l) != "" {
			return true
		}
	}
	return false
}

func drawShape(doc *render.Doc, n *Node, c nodeColors) {
	x := n.X - n.Width/2
	y := n.Y - n.Height/2
	w, h := n.Width, n.Height
	extra := `class="mindmap-node shape-` + n.Shape.String() + `"`

	switch n.Shape {
	case ShapeDefault:
		rx := math.Min(5, h/2)
		doc.Rect(x, y, w, h, rx, c.fill, "", 0, extra)
	case ShapeRect:
		doc.Rect(x, y, w, h, 0, c.fill, c.stroke, c.strokeWidth, extra)
	case ShapeRoundedRect:
		rx := math.Min(n.Padding, h/2)
		doc.Rect(x, y, w, h, rx, c.fill, c.stroke, c.strokeWidth, extra)
	case ShapeCircle:
		doc.Circle(n.X, n.Y, math.Min(w, h)/2, c.fill, c.stroke, c.strokeWidth, extra)
	case ShapeCloud:
		doc.Path(cloudPath(x, y, w, h), c.fill, c.stroke, c.strokeWidth, extra)
	case ShapeBang:
		// bang 用两端半圆的胶囊轮廓近似上游的圆角鼓包形状。
		rx := math.Min(w, h) / 2
		doc.Rect(x, y, w, h, rx, c.fill, c.stroke, c.strokeWidth, extra)
	case ShapeHexagon:
		inset := math.Min(w/4, h/2)
		doc.Polygon([]render.Point{
			{X: x + inset, Y: y},
			{X: x + w - inset, Y: y},
			{X: x + w, Y: y + h/2},
			{X: x + w - inset, Y: y + h},
			{X: x + inset, Y: y + h},
			{X: x, Y: y + h/2},
		}, c.fill, c.stroke, c.strokeWidth, extra)
	}
}

// cloudPath 生成单位方框内的云朵轮廓（8 个鼓包），所有端点与控制点都落在
// 节点外接框内，因此曲线不会越界。
func cloudPath(x, y, w, h float64) string {
	p := func(px, py float64) string {
		return render.Number(x+px*w) + " " + render.Number(y+py*h)
	}
	var b strings.Builder
	b.WriteString("M " + p(0.22, 0.36))
	b.WriteString(" Q " + p(0.10, 0.16) + " " + p(0.32, 0.12))
	b.WriteString(" Q " + p(0.40, 0.00) + " " + p(0.56, 0.10))
	b.WriteString(" Q " + p(0.70, 0.02) + " " + p(0.80, 0.16))
	b.WriteString(" Q " + p(0.98, 0.14) + " " + p(0.96, 0.38))
	b.WriteString(" Q " + p(1.00, 0.58) + " " + p(0.84, 0.64))
	b.WriteString(" Q " + p(0.90, 0.84) + " " + p(0.66, 0.82))
	b.WriteString(" Q " + p(0.56, 1.00) + " " + p(0.40, 0.88))
	b.WriteString(" Q " + p(0.16, 0.98) + " " + p(0.14, 0.74))
	b.WriteString(" Q " + p(0.00, 0.62) + " " + p(0.22, 0.36))
	b.WriteString(" Z")
	return b.String()
}

// contrastText 为填充色挑选标签颜色，保证深浅主题都可读：先在主题的深色
// 文字 #1f2328 与白色之间选 WCAG 对比度更高的一个；若两者都达不到 AA
// 正文要求的 4.5:1（例如 Mermaid 调色板里的 #e15759、#9c755f 这类中间
// 亮度），再退到纯黑以获得最大对比度。填充色不是 #rgb/#rrggbb 时回退到
// 主题的 NodeText。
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

// shadeColor 在浅色主题把颜色压暗、深色主题提亮，用于描边与连线，
// 对应上游 styles.ts 对 lineColor 的 darken/lighten 处理。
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

func mixChannel(c, target int, f float64) int {
	v := float64(c) + (float64(target)-float64(c))*f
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

// parseHexColor 解析 #rgb 与 #rrggbb（忽略 #rrggbbaa 的 alpha）。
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
