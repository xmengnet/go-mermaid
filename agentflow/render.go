package agentflow

import (
	"fmt"
	"html"
	"math"
	"sort"
	"strings"

	"github.com/xmengnet/go-mermaid/dagre"
	"github.com/xmengnet/go-mermaid/diagram"
	"github.com/xmengnet/go-mermaid/graph"
	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// 节点内边距与折行宽度沿用 Mermaid 流程图的尺寸口径。
const (
	nodePadding = 15.0
	wrapWidth   = 200.0
	// diagramPadding 是整张图四周的留白（上游 agentflow.diagramPadding 默认 8）。
	diagramPadding = 8.0
	// clusterTitleHeight 是容器标题栏占用的高度。
	clusterTitleHeight = 36.0
)

// Options 在调色板之外微调布局。
type Options struct {
	// Padding 是图形四周留白，0 表示用 8。
	Padding float64
	// NodeSpacing 与 RankSpacing 默认 50，与 Mermaid 的 dagre 默认值一致。
	NodeSpacing float64
	RankSpacing float64
}

// Render 用 dagre 对已解析的 agentflow 图做布局，并绘制成 SVG。
//
// 管线是：量标签（text）→ 折叠容器归一 → dagre 复合布局 →
// 绘制容器、边、边标签、容器标题、节点。输出只使用保守 SVG 子集
// （rect、circle、ellipse、path、polygon、polyline、text），
// 没有 filter、foreignObject、style 或 marker。
func Render(d *Diagram, th render.Theme) (string, error) {
	return RenderWithOptions(d, th, Options{})
}

// RenderWithOptions 是带显式布局间距的 Render。
func RenderWithOptions(d *Diagram, th render.Theme, opts Options) (string, error) {
	if d == nil {
		return "", fmt.Errorf("agentflow: nil diagram")
	}
	if len(d.Nodes) == 0 {
		return render.EmptySVG(), nil
	}
	measureNodes(d, th)

	byContainer := d.ContainerMap()
	redirect := collapsedRedirect(d, byContainer)

	// 折叠容器变成单个节点参与布局，其成员不再单独摆放。
	var nodes []*Node
	for _, n := range d.Nodes {
		if _, hidden := redirect[n.ID]; hidden {
			continue
		}
		nodes = append(nodes, n)
	}
	for _, c := range d.Containers {
		if !c.Collapsed || hiddenByAncestor(c.ID, byContainer) {
			continue
		}
		n := collapsedNode(c, th)
		n.Container = visibleParent(c.Parent, byContainer)
		nodes = append(nodes, n)
	}

	g := graph.NewWithOptions(graph.Options{Directed: true, Multigraph: true, Compound: true})
	for _, n := range nodes {
		g.SetNode(n.ID, &dagre.NodeLabel{Width: n.Width, Height: n.Height})
	}
	// 容器在 dagre 里是真正的复合节点，布局会为边框与标题预留空间。
	titleStyle := text.Style{Family: th.FontFamily, Size: th.FontSize}
	for _, c := range d.Containers {
		if c.Collapsed || hiddenByAncestor(c.ID, byContainer) {
			continue
		}
		w := text.Measure(c.Title, titleStyle) + 32
		if w < 80 {
			w = 80
		}
		g.SetNode(clusterID(c.ID), &dagre.NodeLabel{Width: w, Height: clusterTitleHeight})
	}
	for _, c := range d.Containers {
		if c.Collapsed || hiddenByAncestor(c.ID, byContainer) {
			continue
		}
		if p := visibleParent(c.Parent, byContainer); p != "" {
			g.SetParent(clusterID(c.ID), clusterID(p))
		}
	}
	for _, n := range nodes {
		if p := visibleParent(n.Container, byContainer); p != "" {
			g.SetParent(n.ID, clusterID(p))
		}
	}

	// 容器端点（`flowA --> flowB`）没法交给 dagre：cluster 不是可连线的
	// 顶点。这类边在布局之后按两个盒子的边框直接连一条直线。
	visibleContainers := map[string]*Container{}
	for _, c := range d.Containers {
		if c.Collapsed || hiddenByAncestor(c.ID, byContainer) {
			continue
		}
		visibleContainers[c.ID] = c
	}
	manual := make([]bool, len(d.Edges))
	for i, e := range d.Edges {
		from, to := e.From, e.To
		if r, ok := redirect[from]; ok {
			from = r
		}
		if r, ok := redirect[to]; ok {
			to = r
		}
		if visibleContainers[from] != nil || visibleContainers[to] != nil {
			manual[i] = true
			continue
		}
		if !g.HasNode(from) || !g.HasNode(to) {
			continue
		}
		el := &dagre.EdgeLabel{}
		if e.Label != "" {
			w, h := text.MeasureLines(text.Wrap(e.Label, titleStyle, wrapWidth), titleStyle)
			el.Width, el.Height = w+8, h+4
		}
		g.SetEdge(from, to, el, fmt.Sprintf("e%d", i))
	}

	nodeSpacing, rankSpacing := opts.NodeSpacing, opts.RankSpacing
	if nodeSpacing <= 0 {
		nodeSpacing = 50
	}
	if rankSpacing <= 0 {
		rankSpacing = 50
	}
	if err := dagre.Layout(g, dagre.Options{
		Rankdir: rankdir(d.Direction),
		Nodesep: nodeSpacing,
		Ranksep: rankSpacing,
		Edgesep: 20,
		MarginX: 8,
		MarginY: 8,
	}); err != nil {
		return "", err
	}

	// 把布局几何读回模型。
	for _, n := range nodes {
		if lbl, ok := g.Node(n.ID).(*dagre.NodeLabel); ok && lbl != nil {
			n.X, n.Y = lbl.X, lbl.Y
			if lbl.Width > 0 {
				n.Width = lbl.Width
			}
			if lbl.Height > 0 {
				n.Height = lbl.Height
			}
		}
	}
	for _, c := range d.Containers {
		if c.Collapsed || hiddenByAncestor(c.ID, byContainer) {
			continue
		}
		if lbl, ok := g.Node(clusterID(c.ID)).(*dagre.NodeLabel); ok && lbl != nil && lbl.Width > 0 && lbl.Height > 0 {
			c.X = lbl.X - lbl.Width/2
			c.Y = lbl.Y - lbl.Height/2
			c.Width = lbl.Width
			c.Height = lbl.Height
		}
	}

	byID := make(map[string]*Node, len(nodes))
	for _, n := range nodes {
		byID[n.ID] = n
	}
	var routed []*routedEdge
	for i, e := range d.Edges {
		from, to := e.From, e.To
		if r, ok := redirect[from]; ok {
			from = r
		}
		if r, ok := redirect[to]; ok {
			to = r
		}
		fe, okF := resolveEndpoint(from, byID, visibleContainers)
		te, okT := resolveEndpoint(to, byID, visibleContainers)
		if !okF || !okT {
			continue
		}
		re := &routedEdge{e: e, from: fe, to: te}
		if manual[i] {
			fc, tc := fe.center(), te.center()
			re.points = []diagram.Point{fe.intersect(tc), te.intersect(fc)}
			re.labelX, re.labelY = (fc.X+tc.X)/2, (fc.Y+tc.Y)/2
			re.hasLabel = true
			routed = append(routed, re)
			continue
		}
		lbl, _ := g.Edge(from, to, fmt.Sprintf("e%d", i)).(*dagre.EdgeLabel)
		if lbl == nil {
			if v, ok := g.Edge(from, to).(*dagre.EdgeLabel); ok {
				lbl = v
			}
		}
		if lbl != nil {
			for _, p := range lbl.Points {
				re.points = append(re.points, diagram.Point{X: p.X, Y: p.Y})
			}
			if e.Label != "" && lbl.HasXY {
				re.labelX, re.labelY, re.hasLabel = lbl.X, lbl.Y, true
			}
		}
		if len(re.points) < 2 {
			fc, tc := fe.center(), te.center()
			re.points = []diagram.Point{fc, tc}
		}
		routed = append(routed, re)
	}

	// 所有几何都围绕原点布局；按包围盒平移，让 SVG 从 0,0 开始。
	minX, minY, maxX, maxY := bounds(nodes, routed, d.Containers, byContainer)
	pad := opts.Padding
	if pad <= 0 {
		pad = diagramPadding
	}
	shiftX := -minX + pad
	shiftY := -minY + pad
	titleH := 0.0
	if strings.TrimSpace(d.Title) != "" {
		titleH = th.FontSize * 2
		shiftY += titleH
	}
	for _, n := range nodes {
		n.X += shiftX
		n.Y += shiftY
	}
	for _, c := range d.Containers {
		c.X += shiftX
		c.Y += shiftY
	}
	for _, re := range routed {
		for i := range re.points {
			re.points[i].X += shiftX
			re.points[i].Y += shiftY
		}
		re.labelX += shiftX
		re.labelY += shiftY
	}

	doc := render.NewDoc()
	doc.SetSize(maxX-minX+pad*2, maxY-minY+pad*2+titleH)
	doc.MinX, doc.MinY = 0, 0

	// accTitle / accDescr 没有对应的 render 方法，这里用 Raw 输出
	// `<title>` / `<desc>`（两者都在 svgtest 的白名单里），内容经过
	// html.EscapeString 转义。
	if d.AccTitle != "" || d.AccDescr != "" {
		var b strings.Builder
		if d.AccTitle != "" {
			b.WriteString("<title>" + html.EscapeString(d.AccTitle) + "</title>\n")
		}
		if d.AccDescr != "" {
			b.WriteString("<desc>" + html.EscapeString(d.AccDescr) + "</desc>\n")
		}
		doc.Raw(b.String())
	}

	if d.Title != "" {
		doc.Text(doc.Width/2, titleH*0.75, d.Title, render.TextStyle{
			Family: th.FontFamily, Size: th.FontSize * 1.15, Bold: true,
			Color: th.NodeText, Anchor: "middle",
		}, "")
	}

	// 绘制顺序是刻意的：容器盒子（背景）→ 边 → 边标签 →
	// 容器标题 → 节点。后画的东西绝不会切到先画的文字。
	// 容器按嵌套深度从外到内绘制，配色槽位仍按声明顺序，
	// 这样插入一个容器不会让后面的容器换色。
	order := make([]int, len(d.Containers))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		return d.Containers[order[a]].Depth < d.Containers[order[b]].Depth
	})
	for _, idx := range order {
		c := d.Containers[idx]
		if c.Collapsed || hiddenByAncestor(c.ID, byContainer) {
			continue
		}
		drawContainer(doc, c, th, idx)
	}
	for _, re := range routed {
		clipEdge(re)
		// 把路由写回模型，调用方与测试可以直接读到几何。
		re.e.Points = re.points
		re.e.LabelX, re.e.LabelY = re.labelX, re.labelY
		re.e.HasLabelPos = re.hasLabel
	}
	for _, re := range routed {
		drawEdge(doc, re, th)
	}
	for _, re := range routed {
		drawEdgeLabel(doc, re, th)
	}
	for _, idx := range order {
		c := d.Containers[idx]
		if c.Collapsed || hiddenByAncestor(c.ID, byContainer) {
			continue
		}
		drawContainerTitle(doc, c, th)
	}
	sorted := append([]*Node(nil), nodes...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Y < sorted[j].Y })
	for _, n := range sorted {
		drawNode(doc, n, th)
	}
	return doc.String(), nil
}

// routedEdge 是一条已经拿到路由点的边。
type routedEdge struct {
	e              *Edge
	from, to       endpoint
	points         []diagram.Point
	labelX, labelY float64
	hasLabel       bool
}

// endpoint 是边的一个端点：普通节点，或者一个容器盒子。
type endpoint struct {
	node *Node
	box  *Container
}

func (ep endpoint) center() diagram.Point {
	if ep.node != nil {
		return diagram.Point{X: ep.node.X, Y: ep.node.Y}
	}
	return diagram.Point{X: ep.box.X + ep.box.Width/2, Y: ep.box.Y + ep.box.Height/2}
}

// intersect 返回从端点中心朝 target 的射线离开轮廓的交点。
func (ep endpoint) intersect(target diagram.Point) diagram.Point {
	if ep.node != nil {
		return intersectNode(ep.node, target)
	}
	c := ep.center()
	dx, dy := target.X-c.X, target.Y-c.Y
	if math.Abs(dx) < 1e-6 && math.Abs(dy) < 1e-6 {
		return c
	}
	hw, hh := ep.box.Width/2, ep.box.Height/2
	tx, ty := math.Inf(1), math.Inf(1)
	if dx != 0 {
		tx = hw / math.Abs(dx)
	}
	if dy != 0 {
		ty = hh / math.Abs(dy)
	}
	t := math.Min(tx, ty)
	return diagram.Point{X: c.X + dx*t, Y: c.Y + dy*t}
}

func resolveEndpoint(id string, nodes map[string]*Node, containers map[string]*Container) (endpoint, bool) {
	if n := nodes[id]; n != nil {
		return endpoint{node: n}, true
	}
	if c := containers[id]; c != nil && c.Width > 0 && c.Height > 0 {
		return endpoint{box: c}, true
	}
	return endpoint{}, false
}

func clusterID(id string) string { return "cluster::" + id }

func rankdir(d diagram.Direction) string {
	switch d {
	case diagram.LR:
		return "LR"
	case diagram.RL:
		return "RL"
	case diagram.BT:
		return "BT"
	default:
		return "TB"
	}
}

// collapsedRedirect 把落在折叠容器里的节点映射到该容器 id。
func collapsedRedirect(d *Diagram, byID map[string]*Container) map[string]string {
	out := map[string]string{}
	for _, n := range d.Nodes {
		for c := n.Container; c != ""; {
			cc := byID[c]
			if cc == nil {
				break
			}
			if cc.Collapsed {
				out[n.ID] = c
				break
			}
			c = cc.Parent
		}
	}
	return out
}

// hiddenByAncestor 报告容器是否被某个祖先折叠掉了（不含自身）。
func hiddenByAncestor(id string, byID map[string]*Container) bool {
	c := byID[id]
	if c == nil {
		return false
	}
	for p := c.Parent; p != ""; {
		pc := byID[p]
		if pc == nil {
			break
		}
		if pc.Collapsed {
			return true
		}
		p = pc.Parent
	}
	return false
}

// visibleParent 沿父链找到最近的未折叠容器。
func visibleParent(id string, byID map[string]*Container) string {
	for id != "" {
		c := byID[id]
		if c == nil {
			return ""
		}
		if !c.Collapsed {
			return id
		}
		id = c.Parent
	}
	return ""
}

func bounds(nodes []*Node, edges []*routedEdge, containers []*Container, byID map[string]*Container) (minX, minY, maxX, maxY float64) {
	minX, minY = math.Inf(1), math.Inf(1)
	maxX, maxY = math.Inf(-1), math.Inf(-1)
	for _, n := range nodes {
		minX = math.Min(minX, n.X-n.Width/2)
		maxX = math.Max(maxX, n.X+n.Width/2)
		minY = math.Min(minY, n.Y-n.Height/2)
		maxY = math.Max(maxY, n.Y+n.Height/2)
	}
	for _, re := range edges {
		for _, p := range re.points {
			minX = math.Min(minX, p.X)
			maxX = math.Max(maxX, p.X)
			minY = math.Min(minY, p.Y)
			maxY = math.Max(maxY, p.Y)
		}
	}
	for _, c := range containers {
		if c.Collapsed || hiddenByAncestor(c.ID, byID) || c.Width <= 0 || c.Height <= 0 {
			continue
		}
		minX = math.Min(minX, c.X)
		maxX = math.Max(maxX, c.X+c.Width)
		minY = math.Min(minY, c.Y)
		maxY = math.Max(maxY, c.Y+c.Height)
	}
	if math.IsInf(minX, 1) {
		return 0, 0, 0, 0
	}
	return
}

// ── 量尺寸 ──────────────────────────────────────────────────────────────

func measureNodes(d *Diagram, th render.Theme) {
	for _, n := range d.Nodes {
		st := labelStyle(th, n.Styles)
		n.Lines = wrapLabel(n.Label, st)
		n.Width, n.Height = nodeSize(n.Shape, n.Lines, st)
	}
}

func wrapLabel(label string, st text.Style) []string {
	if label == "" {
		return nil
	}
	return text.Wrap(label, st, wrapWidth)
}

func labelStyle(th render.Theme, styles map[string]string) text.Style {
	size := th.FontSize
	if v := styles["font-size"]; v != "" {
		size = parsePx(v, size)
	}
	return text.Style{Family: th.FontFamily, Size: size}
}

// nodeSize 返回某个形状装下其标签所需的盒子。
func nodeSize(shape Shape, lines []string, st text.Style) (w, h float64) {
	lw, lh := text.MeasureLines(lines, st)
	pad := nodePadding
	switch shape {
	case ShapeSubroutine:
		return lw + pad*4 + 12, lh + pad*2
	case ShapeDiamond:
		return math.Max(lw+pad*4, 80), math.Max(lh+pad*3, 60)
	case ShapeHexagon:
		return lw + pad*4 + 20, lh + pad*2
	case ShapeLeanRight, ShapeLeanLeft:
		return lw + pad*4 + 16, lh + pad*2
	case ShapeTrapezoid, ShapeInvTrapezoid:
		return lw + pad*4 + 16, lh + pad*2
	case ShapeOdd:
		return lw + pad*4 + 10, lh + pad*2
	case ShapeCircle:
		d := math.Max(lw+pad*3, lh+pad*3)
		return d, d
	case ShapeDoubleCircle:
		d := math.Max(lw+pad*4, lh+pad*4)
		return d, d
	case ShapeEllipse:
		return lw + pad*4, lh + pad*3
	case ShapeCylinder:
		return lw + pad*4, lh + pad*3
	case ShapeLinDoc:
		return lw + pad*4, lh + pad*2 + 8
	default:
		return lw + pad*4, lh + pad*2
	}
}

func collapsedNode(c *Container, th render.Theme) *Node {
	st := text.Style{Family: th.FontFamily, Size: th.FontSize}
	lines := wrapLabel(c.Title, st)
	w, h := nodeSize(ShapeCollapsedGroup, lines, st)
	return &Node{
		ID:        c.ID,
		Label:     c.Title,
		Shape:     ShapeCollapsedGroup,
		Kind:      KindTask,
		Lines:     lines,
		Width:     w,
		Height:    h,
		collapsed: true,
	}
}

// ── 配色 ────────────────────────────────────────────────────────────────

// nodeColors 按节点类别取调色板槽位，再与主题底色混合成实色填充，
// 这样深浅主题下文字都保持可读。
func nodeColors(n *Node, th render.Theme) (fill, stroke string, sw float64, dash, textColor string) {
	accent := th.NodeStroke
	if len(th.Palette) > 0 {
		accent = th.Palette[kindSlot(n.Kind)%len(th.Palette)]
	}
	fill = mixHex(th.NodeFill, accent, 0.22)
	stroke = accent
	sw = 1.4
	textColor = th.NodeText
	if v := n.Styles["fill"]; v != "" {
		fill = v
	}
	if v := n.Styles["stroke"]; v != "" {
		stroke = v
	}
	if v := n.Styles["color"]; v != "" {
		textColor = v
	}
	if v := n.Styles["stroke-width"]; v != "" {
		sw = parsePx(v, sw)
	}
	dash = n.Styles["stroke-dasharray"]
	return
}

// containerColors 让容器在类别槽位之上循环取色，避免与内部节点撞色。
func containerColors(c *Container, th render.Theme, index int) (fill, stroke string) {
	accent := th.ClusterStroke
	if len(th.Palette) > kindCount {
		slot := kindCount + index%(len(th.Palette)-kindCount)
		accent = th.Palette[slot%len(th.Palette)]
	}
	fill = mixHex(th.ClusterFill, accent, 0.12)
	stroke = accent
	if v := c.Styles["fill"]; v != "" {
		fill = v
	}
	if v := c.Styles["stroke"]; v != "" {
		stroke = v
	}
	return
}

// mixHex 把 accent 按比例 t 混进 base，两者都必须是十六进制颜色。
func mixHex(base, accent string, t float64) string {
	br, bg, bb, ok1 := parseHex(base)
	ar, ag, ab, ok2 := parseHex(accent)
	if !ok1 || !ok2 {
		return base
	}
	mix := func(a, b float64) int {
		v := a + (b-a)*t
		if v < 0 {
			v = 0
		}
		if v > 255 {
			v = 255
		}
		return int(math.Round(v))
	}
	return fmt.Sprintf("#%02x%02x%02x", mix(br, ar), mix(bg, ag), mix(bb, ab))
}

func parseHex(s string) (r, g, b float64, ok bool) {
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
	var vals [3]float64
	for i := 0; i < 3; i++ {
		v, err := parseHexByte(hex[i*2], hex[i*2+1])
		if err != nil {
			return 0, 0, 0, false
		}
		vals[i] = v
	}
	return vals[0], vals[1], vals[2], true
}

func parseHexByte(hi, lo byte) (float64, error) {
	h, err := hexVal(hi)
	if err != nil {
		return 0, err
	}
	l, err := hexVal(lo)
	if err != nil {
		return 0, err
	}
	return float64(h*16 + l), nil
}

func hexVal(c byte) (int, error) {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0'), nil
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10, nil
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10, nil
	}
	return 0, fmt.Errorf("agentflow: 非法十六进制字符 %q", c)
}

// ── 绘制：容器 ──────────────────────────────────────────────────────────

func drawContainer(doc *render.Doc, c *Container, th render.Theme, index int) {
	if c.Width <= 0 || c.Height <= 0 {
		return
	}
	fill, stroke := containerColors(c, th, index)
	doc.Rect(c.X, c.Y, c.Width, c.Height, 8, fill, stroke, 1.2, "")
}

func drawContainerTitle(doc *render.Doc, c *Container, th render.Theme) {
	if c.Width <= 0 || c.Height <= 0 || c.Title == "" {
		return
	}
	st := text.Style{Family: th.FontFamily, Size: th.FontSize}
	tw := text.Measure(c.Title, st)
	cx := c.X + c.Width/2
	cy := c.Y + 16
	doc.Rect(cx-tw/2-6, cy-9, tw+12, 18, 3, th.ClusterFill, "", 0, "")
	doc.Text(cx, cy+4, c.Title, render.TextStyle{
		Family: th.FontFamily, Size: th.FontSize, Color: th.ClusterText, Anchor: "middle",
	}, "")
}

// ── 绘制：节点 ──────────────────────────────────────────────────────────

func drawNode(doc *render.Doc, n *Node, th render.Theme) {
	x, y, w, h := n.X, n.Y, n.Width, n.Height
	fill, stroke, sw, dash, textColor := nodeColors(n, th)
	extra := dashExtra(dash)
	switch n.Shape {
	case ShapeRect:
		doc.Rect(x-w/2, y-h/2, w, h, 0, fill, stroke, sw, extra)
	case ShapeFramedRect:
		doc.Rect(x-w/2, y-h/2, w, h, 0, fill, stroke, sw, extra)
		doc.Rect(x-w/2+5, y-h/2+5, w-10, h-10, 0, "none", stroke, sw*0.8, "")
	case ShapeSubroutine:
		doc.Rect(x-w/2, y-h/2, w, h, 0, fill, stroke, sw, extra)
		doc.Path(linePath(x-w/2+6, y-h/2, x-w/2+6, y+h/2), "none", stroke, sw, "")
		doc.Path(linePath(x+w/2-6, y-h/2, x+w/2-6, y+h/2), "none", stroke, sw, "")
	case ShapeStadium:
		doc.Rect(x-w/2, y-h/2, w, h, h/2, fill, stroke, sw, extra)
	case ShapeCircle:
		doc.Circle(x, y, math.Min(w, h)/2, fill, stroke, sw, extra)
	case ShapeDoubleCircle:
		r := math.Min(w, h) / 2
		doc.Circle(x, y, r, fill, stroke, sw, extra)
		doc.Circle(x, y, r-4, "none", stroke, sw, "")
	case ShapeEllipse:
		doc.Ellipse(x, y, w/2, h/2, fill, stroke, sw, extra)
	case ShapeDiamond:
		doc.Polygon([]render.Point{
			{X: x, Y: y - h/2}, {X: x + w/2, Y: y},
			{X: x, Y: y + h/2}, {X: x - w/2, Y: y},
		}, fill, stroke, sw, extra)
	case ShapeHexagon:
		inset := math.Min(w/4, h/2)
		doc.Polygon([]render.Point{
			{X: x - w/2, Y: y}, {X: x - w/2 + inset, Y: y - h/2},
			{X: x + w/2 - inset, Y: y - h/2}, {X: x + w/2, Y: y},
			{X: x + w/2 - inset, Y: y + h/2}, {X: x - w/2 + inset, Y: y + h/2},
		}, fill, stroke, sw, extra)
	case ShapeLeanRight:
		skew := math.Min(w/4, h*0.6)
		doc.Polygon([]render.Point{
			{X: x - w/2 + skew, Y: y - h/2}, {X: x + w/2, Y: y - h/2},
			{X: x + w/2 - skew, Y: y + h/2}, {X: x - w/2, Y: y + h/2},
		}, fill, stroke, sw, extra)
	case ShapeLeanLeft:
		skew := math.Min(w/4, h*0.6)
		doc.Polygon([]render.Point{
			{X: x - w/2, Y: y - h/2}, {X: x + w/2 - skew, Y: y - h/2},
			{X: x + w/2, Y: y + h/2}, {X: x - w/2 + skew, Y: y + h/2},
		}, fill, stroke, sw, extra)
	case ShapeTrapezoid:
		inset := math.Min(w/6, h*0.6)
		doc.Polygon([]render.Point{
			{X: x - w/2 + inset, Y: y - h/2}, {X: x + w/2 - inset, Y: y - h/2},
			{X: x + w/2, Y: y + h/2}, {X: x - w/2, Y: y + h/2},
		}, fill, stroke, sw, extra)
	case ShapeInvTrapezoid:
		inset := math.Min(w/6, h*0.6)
		doc.Polygon([]render.Point{
			{X: x - w/2, Y: y - h/2}, {X: x + w/2, Y: y - h/2},
			{X: x + w/2 - inset, Y: y + h/2}, {X: x - w/2 + inset, Y: y + h/2},
		}, fill, stroke, sw, extra)
	case ShapeOdd:
		doc.Polygon([]render.Point{
			{X: x - w/2, Y: y - h/2}, {X: x + w/2 - 10, Y: y - h/2},
			{X: x + w/2, Y: y}, {X: x + w/2 - 10, Y: y + h/2},
			{X: x - w/2, Y: y + h/2},
		}, fill, stroke, sw, extra)
	case ShapeCylinder:
		drawCylinder(doc, x, y, w, h, fill, stroke, sw)
	case ShapeLinDoc:
		drawDocument(doc, x, y, w, h, fill, stroke, sw, extra)
	case ShapeCollapsedGroup:
		doc.Rect(x-w/2, y-h/2, w, h, 6, fill, stroke, sw, extra)
		// 折叠指示：左侧一个小三角。
		doc.Polygon([]render.Point{
			{X: x - w/2 + 8, Y: y - 5}, {X: x - w/2 + 14, Y: y},
			{X: x - w/2 + 8, Y: y + 5},
		}, stroke, "", 0, "")
	default:
		doc.Rect(x-w/2, y-h/2, w, h, 6, fill, stroke, sw, extra)
	}
	doc.TextLines(x, y, n.Lines, render.TextStyle{
		Family: th.FontFamily, Size: labelStyle(th, n.Styles).Size,
		Color: textColor, Anchor: "middle",
	}, "")
}

func drawCylinder(doc *render.Doc, x, y, w, h float64, fill, stroke string, sw float64) {
	rx, ry := w/2, math.Min(h*0.16, 10)
	top := y - h/2 + ry
	bottom := y + h/2 - ry
	d := "M " + num(x-rx) + " " + num(top) +
		" C " + num(x-rx) + " " + num(top-ry) + ", " + num(x+rx) + " " + num(top-ry) + ", " + num(x+rx) + " " + num(top) +
		" L " + num(x+rx) + " " + num(bottom) +
		" C " + num(x+rx) + " " + num(bottom+ry) + ", " + num(x-rx) + " " + num(bottom+ry) + ", " + num(x-rx) + " " + num(bottom) +
		" Z"
	doc.Path(d, fill, stroke, sw, "")
	doc.Path("M "+num(x-rx)+" "+num(top)+" C "+num(x-rx)+" "+num(top+ry)+", "+num(x+rx)+" "+num(top+ry)+", "+num(x+rx)+" "+num(top), "none", stroke, sw, "")
}

// drawDocument 画 lin-doc（文档）形状：矩形加波浪底边。
func drawDocument(doc *render.Doc, x, y, w, h float64, fill, stroke string, sw float64, extra string) {
	x0, x1 := x-w/2, x+w/2
	y0, y1 := y-h/2, y+h/2
	wave := math.Min(h*0.18, 10)
	d := "M " + num(x0) + " " + num(y0) +
		" L " + num(x1) + " " + num(y0) +
		" L " + num(x1) + " " + num(y1-wave) +
		" C " + num(x1-w*0.25) + " " + num(y1+wave) + ", " + num(x0+w*0.25) + " " + num(y1-wave*2) + ", " + num(x0) + " " + num(y1-wave) +
		" Z"
	doc.Path(d, fill, stroke, sw, extra)
}

// ── 绘制：边 ────────────────────────────────────────────────────────────

// clipEdge 把路由两端裁剪到节点轮廓，让描边不钻到形状底下，
// 箭头标记也正好落在边框上。
func clipEdge(re *routedEdge) {
	if len(re.points) < 2 {
		return
	}
	re.points[0] = re.from.intersect(re.points[1])
	re.points[len(re.points)-1] = re.to.intersect(re.points[len(re.points)-2])
}

func drawEdge(doc *render.Doc, re *routedEdge, th render.Theme) {
	pts := re.points
	if len(pts) < 2 {
		return
	}
	stroke := th.LineStroke
	width := 1.6
	dash := ""
	if re.e.Stroke == "dotted" {
		dash = "3,3"
	}
	if v := re.e.Styles["stroke"]; v != "" {
		stroke = v
	}
	if v := re.e.Styles["stroke-width"]; v != "" {
		width = parsePx(v, width)
	}
	if v := re.e.Styles["stroke-dasharray"]; v != "" {
		dash = v
	}
	if stroke == "none" {
		return
	}
	extra := dashExtra(dash)
	doc.Path(roundedPath(pts, 8), "none", stroke, width, extra)
	switch re.e.Marker {
	case "arrow":
		seg := dist(pts[len(pts)-2], pts[len(pts)-1])
		drawArrow(doc, pts[len(pts)-1], dirAt(pts, len(pts)-1), stroke, seg)
	case "cross":
		drawCross(doc, pts[len(pts)-1], dirAt(pts, len(pts)-1), stroke)
	}
}

func drawEdgeLabel(doc *render.Doc, re *routedEdge, th render.Theme) {
	if re.e.Label == "" || len(re.points) < 2 {
		return
	}
	st := text.Style{Family: th.FontFamily, Size: th.FontSize}
	lines := text.Wrap(re.e.Label, st, wrapWidth)
	tw, thgt := text.MeasureLines(lines, st)
	x, y := re.labelX, re.labelY
	if !re.hasLabel {
		x, y = longestMidpoint(re.points)
	}
	doc.Rect(x-tw/2-4, y-thgt/2-2, tw+8, thgt+4, 3, th.LineLabelBg, "", 0, "")
	color := th.LineText
	if v := re.e.Styles["color"]; v != "" {
		color = v
	}
	doc.TextLines(x, y, lines, render.TextStyle{
		Family: th.FontFamily, Size: th.FontSize, Color: color, Anchor: "middle",
	}, "")
}

// longestMidpoint 返回路由最长一段的中点，作为标签的落点。
func longestMidpoint(pts []diagram.Point) (float64, float64) {
	best := 0.0
	var at diagram.Point
	for i := 1; i < len(pts); i++ {
		d := dist(pts[i-1], pts[i])
		if d > best {
			best = d
			at = diagram.Point{X: (pts[i-1].X + pts[i].X) / 2, Y: (pts[i-1].Y + pts[i].Y) / 2}
		}
	}
	if best == 0 {
		at = pts[0]
	}
	return at.X, at.Y
}

// drawArrow 画箭头。seg 是最后一段的长度：短线段（例如相邻容器之间的
// 连线）用更小的箭头，否则箭头会盖满整条线。
func drawArrow(doc *render.Doc, tip, dir diagram.Point, stroke string, seg float64) {
	length := 11.0
	if seg > 0 && seg < 18 {
		length = math.Max(6, seg*0.7)
	}
	half := length * 0.45
	base := diagram.Point{X: tip.X - dir.X*length, Y: tip.Y - dir.Y*length}
	perp := diagram.Point{X: -dir.Y, Y: dir.X}
	doc.Polygon([]render.Point{
		{X: tip.X, Y: tip.Y},
		{X: base.X + perp.X*half, Y: base.Y + perp.Y*half},
		{X: base.X - perp.X*half, Y: base.Y - perp.Y*half},
	}, stroke, "", 0, "")
}

func drawCross(doc *render.Doc, tip, dir diagram.Point, stroke string) {
	c := diagram.Point{X: tip.X - dir.X*5, Y: tip.Y - dir.Y*5}
	r := 4.5
	doc.Path("M "+num(c.X-r)+" "+num(c.Y-r)+" L "+num(c.X+r)+" "+num(c.Y+r), "none", stroke, 1.8, "")
	doc.Path("M "+num(c.X-r)+" "+num(c.Y+r)+" L "+num(c.X+r)+" "+num(c.Y-r), "none", stroke, 1.8, "")
}

// dirAt 返回第 i 个点处的单位方向（沿进入该点的线段）。
func dirAt(pts []diagram.Point, i int) diagram.Point {
	if i <= 0 {
		i = 1
	}
	if i >= len(pts) {
		i = len(pts) - 1
	}
	dx := pts[i].X - pts[i-1].X
	dy := pts[i].Y - pts[i-1].Y
	d := math.Hypot(dx, dy)
	if d < 1e-9 {
		return diagram.Point{X: 1, Y: 0}
	}
	return diagram.Point{X: dx / d, Y: dy / d}
}

// roundedPath 把折线转成带圆角的 SVG path。
func roundedPath(pts []diagram.Point, radius float64) string {
	if len(pts) < 2 {
		return ""
	}
	if len(pts) == 2 {
		return linePath(pts[0].X, pts[0].Y, pts[1].X, pts[1].Y)
	}
	var b strings.Builder
	b.WriteString("M " + num(pts[0].X) + " " + num(pts[0].Y))
	for i := 1; i < len(pts)-1; i++ {
		prev, cur, next := pts[i-1], pts[i], pts[i+1]
		r := math.Min(radius, math.Min(dist(prev, cur)/2, dist(cur, next)/2))
		if r <= 0.5 {
			b.WriteString(" L " + num(cur.X) + " " + num(cur.Y))
			continue
		}
		a := toward(cur, prev, r)
		c := toward(cur, next, r)
		b.WriteString(" L " + num(a.X) + " " + num(a.Y))
		b.WriteString(" Q " + num(cur.X) + " " + num(cur.Y) + " " + num(c.X) + " " + num(c.Y))
	}
	last := pts[len(pts)-1]
	b.WriteString(" L " + num(last.X) + " " + num(last.Y))
	return b.String()
}

// toward 返回从 from 朝 to 走 d 距离后的点。
func toward(from, to diagram.Point, d float64) diagram.Point {
	dx, dy := to.X-from.X, to.Y-from.Y
	l := math.Hypot(dx, dy)
	if l < 1e-9 {
		return from
	}
	return diagram.Point{X: from.X + dx/l*d, Y: from.Y + dy/l*d}
}

func dist(a, b diagram.Point) float64 { return math.Hypot(b.X-a.X, b.Y-a.Y) }

// intersectNode 返回从节点中心朝 target 的射线离开节点轮廓的交点。
func intersectNode(n *Node, target diagram.Point) diagram.Point {
	dx := target.X - n.X
	dy := target.Y - n.Y
	if math.Abs(dx) < 1e-6 && math.Abs(dy) < 1e-6 {
		return diagram.Point{X: n.X, Y: n.Y}
	}
	hw, hh := n.Width/2, n.Height/2
	switch n.Shape {
	case ShapeCircle, ShapeDoubleCircle:
		r := math.Min(hw, hh)
		d := math.Hypot(dx, dy)
		return diagram.Point{X: n.X + dx/d*r, Y: n.Y + dy/d*r}
	case ShapeEllipse:
		d := math.Hypot(dx/hw, dy/hh)
		return diagram.Point{X: n.X + dx/d, Y: n.Y + dy/d}
	case ShapeDiamond:
		d := math.Abs(dx)/hw + math.Abs(dy)/hh
		return diagram.Point{X: n.X + dx/d, Y: n.Y + dy/d}
	}
	tx, ty := math.Inf(1), math.Inf(1)
	if dx != 0 {
		tx = hw / math.Abs(dx)
	}
	if dy != 0 {
		ty = hh / math.Abs(dy)
	}
	t := math.Min(tx, ty)
	return diagram.Point{X: n.X + dx*t, Y: n.Y + dy*t}
}

// ── 小工具 ──────────────────────────────────────────────────────────────

// dashExtra 把 `stroke-dasharray` 里的空格换成逗号：render 的额外属性
// 解析按空格切分，带空格的取值会被截断。
func dashExtra(dash string) string {
	dash = strings.TrimSpace(dash)
	if dash == "" {
		return ""
	}
	return ` stroke-dasharray="` + strings.ReplaceAll(dash, " ", ",") + `"`
}

func linePath(x1, y1, x2, y2 float64) string {
	return "M " + num(x1) + " " + num(y1) + " L " + num(x2) + " " + num(y2)
}

func num(f float64) string { return render.Number(f) }

// parsePx 从 `12px` 这类样式值里取出数字，取不到时返回 def。
func parsePx(s string, def float64) float64 {
	var f float64
	var seen bool
	neg := false
	if strings.HasPrefix(s, "-") {
		neg = true
		s = s[1:]
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= '0' && c <= '9' {
			f = f*10 + float64(c-'0')
			seen = true
		} else if c == '.' {
			frac := 0.1
			for i++; i < len(s); i++ {
				if s[i] < '0' || s[i] > '9' {
					break
				}
				f += float64(s[i]-'0') * frac
				frac /= 10
			}
			seen = true
			break
		} else if seen {
			break
		}
	}
	if !seen {
		return def
	}
	if neg {
		return -f
	}
	return f
}
