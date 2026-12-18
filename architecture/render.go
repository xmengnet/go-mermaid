package architecture

import (
	"fmt"
	"math"
	"strings"
	"unicode"

	"github.com/xmengnet/go-mermaid/dagre"
	"github.com/xmengnet/go-mermaid/graph"
	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// 与上游 architecture 配置对齐的几何常量：iconSize 80、padding 40。
// 汇合点在上游是不可见锚点，这里画成小圆点，因此尺寸单独给。
const (
	iconSize      = 80.0
	labelGap      = 4.0
	labelMaxWidth = iconSize * 1.5
	junctionSize  = 24.0
	arrowSize     = 12.0
	framePad      = 10.0
	groupIconSize = 22.0
	diagramPad    = 20.0
	titleSize     = 18.0
	titleMargin   = 10.0
	nodeSpacing   = 40.0
	rankSpacing   = 60.0
	edgeSpacing   = 20.0
)

// Render 用 dagre 布局解析后的架构图并绘制成 SVG。
func Render(d *Diagram, th render.Theme) (string, error) {
	if d == nil {
		return "", fmt.Errorf("architecture: nil diagram")
	}
	if len(d.Services) == 0 && len(d.Junctions) == 0 && len(d.Groups) == 0 {
		return render.EmptySVG(), nil
	}
	fontSize := th.FontSize
	if fontSize <= 0 {
		fontSize = 13
	}
	st := text.Style{Family: th.FontFamily, Size: fontSize}

	boxes, byID := measureNodes(d, st)
	g, labels, metas := buildGraph(d, boxes, byID, st)
	if err := dagre.Layout(g, dagre.Options{
		Rankdir: rankdirFor(d),
		Nodesep: nodeSpacing,
		Ranksep: rankSpacing,
		Edgesep: edgeSpacing,
	}); err != nil {
		return "", fmt.Errorf("architecture: layout: %w", err)
	}

	for _, b := range boxes {
		if lbl := labels[b.node.ID]; lbl != nil {
			b.x, b.y = lbl.X, lbl.Y
			if lbl.Width > 0 {
				b.w = lbl.Width
			}
			if lbl.Height > 0 {
				b.h = lbl.Height
			}
		}
	}

	frames := buildFrames(d, g, labels, byID, fontSize)
	frameByID := make(map[string]*frame, len(frames))
	for i, f := range frames {
		frameByID[f.group.ID] = f
		// 分组图标框用调色板里的颜色描边，让不同分组一眼可分。
		if len(th.Palette) > 0 {
			f.accent = th.Palette[i%len(th.Palette)]
		}
	}

	routes := buildRoutes(d, g, metas, byID, frameByID, st)

	minX, minY, maxX, maxY := bounds(boxes, frames, routes)
	width := maxX - minX + diagramPad*2
	height := maxY - minY + diagramPad*2
	title := strings.TrimSpace(d.Title)
	// 标题居中画在图形上方；标题比图形还宽时把视口加宽，避免文字被裁掉。
	if title != "" {
		tw := text.Measure(title, text.Style{Family: th.FontFamily, Size: titleSize})
		if extra := (tw + diagramPad*2 - width) / 2; extra > 0 {
			width += extra * 2
			minX -= extra
		}
	}
	dx, dy := -minX+diagramPad, -minY+diagramPad
	for _, b := range boxes {
		b.x += dx
		b.y += dy
	}
	for _, f := range frames {
		f.x0 += dx
		f.x1 += dx
		f.y0 += dy
		f.y1 += dy
	}
	for _, r := range routes {
		for i := range r.pts {
			r.pts[i].x += dx
			r.pts[i].y += dy
		}
		if r.label != nil {
			r.label.x += dx
			r.label.y += dy
		}
	}

	doc := render.NewDoc()

	// 绘制顺序：分组框 → 连线 → 边标签 → 节点 → 节点文字。
	// 这样连线永远压在分组框之上、节点之下，标签最后画不会被盖住。
	for _, f := range frames {
		drawFrame(doc, f, th, fontSize)
	}
	for _, r := range routes {
		drawRoute(doc, r, th)
	}
	for _, r := range routes {
		if r.label != nil {
			drawEdgeLabel(doc, r.label, th, fontSize)
		}
	}
	for _, b := range boxes {
		drawNode(doc, b, th, fontSize)
	}
	for _, b := range boxes {
		drawNodeLabel(doc, b, th, fontSize)
	}

	if title != "" {
		baseline := -titleMargin
		doc.Text(width/2, baseline, title, render.TextStyle{
			Family: th.FontFamily, Size: titleSize,
			Color:  orDefault(th.NodeText, "#333333"),
			Anchor: "middle",
		}, "")
		height += titleMargin + titleSize*text.LineHeightFactor
		doc.MinY = -(titleMargin + titleSize*text.LineHeightFactor)
	}
	doc.SetSize(width, height)
	return doc.String(), nil
}

// nodeBox 是一个服务或汇合点在布局中的盒子。
type nodeBox struct {
	node   *Node
	x, y   float64
	w, h   float64
	lines  []string
	labelH float64
}

// frame 是一个分组框。
type frame struct {
	group    *Group
	x0, y0   float64
	x1, y1   float64
	children []string
	found    bool
	// accent 是该分组的强调色（取自 th.Palette），用于图标占位框的描边。
	accent string
}

// route 是一条边的走线与标签。
type route struct {
	edge  *Edge
	pts   []point
	label *edgeLabel
}

type edgeLabel struct {
	text string
	x, y float64
	w, h float64
}

type point struct{ x, y float64 }

// measureNodes 按上游 iconSize 计算每个节点的盒子尺寸。
func measureNodes(d *Diagram, st text.Style) ([]*nodeBox, map[string]*nodeBox) {
	boxes := make([]*nodeBox, 0, len(d.Services)+len(d.Junctions))
	byID := make(map[string]*nodeBox, len(d.Services)+len(d.Junctions))
	add := func(n *Node) {
		b := &nodeBox{node: n}
		if n.Kind == Junction {
			b.w, b.h = junctionSize, junctionSize
		} else {
			if n.Title != "" {
				b.lines = text.Wrap(n.Title, st, labelMaxWidth)
			}
			lw, lh := text.MeasureLines(b.lines, st)
			b.w = math.Max(iconSize, lw+8)
			b.h = iconSize
			if lh > 0 {
				b.labelH = lh
				b.h += labelGap + lh
			}
		}
		boxes = append(boxes, b)
		byID[n.ID] = b
	}
	for _, n := range d.Services {
		add(n)
	}
	for _, n := range d.Junctions {
		add(n)
	}
	return boxes, byID
}

// edgeMeta 记录一条边在布局图里的名字与是否被反向。
type edgeMeta struct {
	name     string
	reversed bool
}

// buildGraph 把架构图翻译成 dagre 的 compound 图：服务与汇合点是叶子，
// 分组是 cluster。
func buildGraph(d *Diagram, boxes []*nodeBox, byID map[string]*nodeBox, st text.Style) (*graph.Graph, map[string]*dagre.NodeLabel, []edgeMeta) {
	g := graph.NewWithOptions(graph.Options{Directed: true, Multigraph: true, Compound: true})
	labels := make(map[string]*dagre.NodeLabel, len(boxes)+len(d.Groups))
	for _, b := range boxes {
		lbl := &dagre.NodeLabel{Width: b.w, Height: b.h}
		labels[b.node.ID] = lbl
		g.SetNode(b.node.ID, lbl)
	}
	for _, gr := range d.Groups {
		lbl := &dagre.NodeLabel{}
		labels[gr.ID] = lbl
		g.SetNode(gr.ID, lbl)
	}
	for _, gr := range d.Groups {
		if gr.In != "" {
			g.SetParent(gr.ID, gr.In)
		}
	}
	for _, b := range boxes {
		if b.node.In != "" {
			g.SetParent(b.node.ID, b.node.In)
		}
	}
	// 空分组没有子节点，dagre 会把它当成 0 尺寸的叶子；给一个最小尺寸，
	// 否则分组框会退化成一个点。
	for _, gr := range d.Groups {
		if len(g.Children(gr.ID)) == 0 {
			labels[gr.ID].Width, labels[gr.ID].Height = 140, 70
		}
	}

	metas := make([]edgeMeta, len(d.Edges))
	for i, e := range d.Edges {
		name := fmt.Sprintf("e%d", i)
		lbl := &dagre.EdgeLabel{Minlen: 1, Weight: 1}
		if e.Title != "" {
			w, h := text.MeasureLines([]string{e.Title}, st)
			lbl.Width, lbl.Height = w+8, h+4
		}
		from, to := e.LHS, e.RHS
		// 端口朝左/朝上的边，对端应该排在更靠前的一层；反向喂给 dagre
		// 才能得到正确的分层，绘制时再按原始端口取点。
		reversed := e.LHSDir == Left || e.LHSDir == Top
		if reversed {
			from, to = to, from
		}
		g.SetEdge(from, to, lbl, name)
		metas[i] = edgeMeta{name: name, reversed: reversed}
	}
	return g, labels, metas
}

// rankdirFor 由端口方向推断分层方向：横向边多于纵向边时用 LR。
func rankdirFor(d *Diagram) string {
	horizontal, vertical := 0, 0
	for _, e := range d.Edges {
		switch {
		case e.LHSDir.IsX() && e.RHSDir.IsX():
			horizontal++
		case e.LHSDir.IsY() && e.RHSDir.IsY():
			vertical++
		}
	}
	if horizontal > vertical {
		return "LR"
	}
	return "TB"
}

// buildFrames 由成员盒自底向上算出分组框。
//
// 不用 dagre 的 cluster 包围盒，是因为它把 border node 也算进高度，
// 相邻 cluster 的包围盒会互相压住 10px 左右；直接对成员取并集再留白，
// 既能保证「分组框包含成员」，也能保证兄弟框互不重叠。
func buildFrames(d *Diagram, g *graph.Graph, labels map[string]*dagre.NodeLabel, byID map[string]*nodeBox, fontSize float64) []*frame {
	reserve := math.Max(fontSize*text.LineHeightFactor, groupIconSize) + 8
	byGroup := make(map[string]*frame, len(d.Groups))
	for _, gr := range d.Groups {
		byGroup[gr.ID] = &frame{group: gr}
	}
	done := make(map[string]bool, len(d.Groups))
	var compute func(id string) *frame
	compute = func(id string) *frame {
		f := byGroup[id]
		if f == nil || done[id] {
			return f
		}
		done[id] = true
		f.children = g.Children(id)
		x0, y0 := math.Inf(1), math.Inf(1)
		x1, y1 := math.Inf(-1), math.Inf(-1)
		found := false
		for _, child := range f.children {
			if b := byID[child]; b != nil {
				x0 = math.Min(x0, b.x-b.w/2)
				y0 = math.Min(y0, b.y-b.h/2)
				x1 = math.Max(x1, b.x+b.w/2)
				y1 = math.Max(y1, b.y+b.h/2)
				found = true
				continue
			}
			if cf := compute(child); cf != nil && cf.found {
				x0 = math.Min(x0, cf.x0)
				y0 = math.Min(y0, cf.y0)
				x1 = math.Max(x1, cf.x1)
				y1 = math.Max(y1, cf.y1)
				found = true
			}
		}
		if !found {
			// 空分组：dagre 把它当叶子节点，用它的位置与最小尺寸。
			if lbl := labels[id]; lbl != nil && lbl.Width > 0 && lbl.Height > 0 {
				x0, y0 = lbl.X-lbl.Width/2, lbl.Y-lbl.Height/2
				x1, y1 = lbl.X+lbl.Width/2, lbl.Y+lbl.Height/2
				found = true
			}
		}
		if !found {
			return f
		}
		f.x0, f.y0 = x0-framePad, y0-framePad-reserve
		f.x1, f.y1 = x1+framePad, y1+framePad
		f.found = true
		return f
	}
	frames := make([]*frame, 0, len(d.Groups))
	for _, gr := range d.Groups {
		if f := compute(gr.ID); f != nil && f.found {
			frames = append(frames, f)
		}
	}
	return frames
}

// buildRoutes 把 dagre 的边折线换成端口到端口的走线。
func buildRoutes(d *Diagram, g *graph.Graph, metas []edgeMeta, byID map[string]*nodeBox, frames map[string]*frame, st text.Style) []*route {
	routes := make([]*route, 0, len(d.Edges))
	for i, e := range d.Edges {
		r := &route{edge: e}
		meta := metas[i]
		var pts []point
		if lbl, ok := g.Edge(edgeFrom(e, meta), edgeTo(e, meta), meta.name).(*dagre.EdgeLabel); ok && lbl != nil {
			for _, p := range lbl.Points {
				pts = append(pts, point{p.X, p.Y})
			}
		}
		if meta.reversed {
			for l, r := 0, len(pts)-1; l < r; l, r = l+1, r-1 {
				pts[l], pts[r] = pts[r], pts[l]
			}
		}
		lhs, rhs := byID[e.LHS], byID[e.RHS]
		if len(pts) < 2 {
			if lhs == nil || rhs == nil {
				continue
			}
			pts = []point{{lhs.x, lhs.y}, {rhs.x, rhs.y}}
		}
		if lhs != nil {
			pts[0] = portPoint(lhs, e.LHSDir)
			if e.LHSGroup {
				if f := frames[lhs.node.In]; f != nil {
					pts[0] = frameBorder(f, e.LHSDir, pts[0])
				}
			}
		}
		if rhs != nil {
			pts[len(pts)-1] = portPoint(rhs, e.RHSDir)
			if e.RHSGroup {
				if f := frames[rhs.node.In]; f != nil {
					pts[len(pts)-1] = frameBorder(f, e.RHSDir, pts[len(pts)-1])
				}
			}
		}
		r.pts = cleanRoute(pts)
		if e.Title != "" {
			mid := polylineMidpoint(r.pts)
			w, h := text.MeasureLines([]string{e.Title}, st)
			r.label = &edgeLabel{text: e.Title, x: mid.x, y: mid.y, w: w + 10, h: h + 4}
		}
		routes = append(routes, r)
	}
	return routes
}

// cleanRoute 去掉落在两端包围盒之外的中间点（`{group}` 修饰会把端点
// 推到分组边框上，dagre 原来的折点可能落在新端点之外），再合并共线点。
func cleanRoute(pts []point) []point {
	if len(pts) < 3 {
		return pts
	}
	a, b := pts[0], pts[len(pts)-1]
	loX, hiX := math.Min(a.x, b.x)-0.5, math.Max(a.x, b.x)+0.5
	loY, hiY := math.Min(a.y, b.y)-0.5, math.Max(a.y, b.y)+0.5
	kept := make([]point, 0, len(pts))
	kept = append(kept, a)
	for _, p := range pts[1 : len(pts)-1] {
		if p.x < loX || p.x > hiX || p.y < loY || p.y > hiY {
			continue
		}
		kept = append(kept, p)
	}
	kept = append(kept, b)
	out := kept[:1]
	for i := 1; i < len(kept)-1; i++ {
		if collinear(out[len(out)-1], kept[i], kept[i+1]) {
			continue
		}
		out = append(out, kept[i])
	}
	return append(out, kept[len(kept)-1])
}

// collinear 判断 b 是否落在 a→c 的直线上（垂直距离不超过 0.5px）。
func collinear(a, b, c point) bool {
	cross := math.Abs((b.x-a.x)*(c.y-a.y) - (b.y-a.y)*(c.x-a.x))
	base := math.Hypot(c.x-a.x, c.y-a.y)
	if base == 0 {
		return true
	}
	return cross/base <= 0.5
}

func edgeFrom(e *Edge, meta edgeMeta) string {
	if meta.reversed {
		return e.RHS
	}
	return e.LHS
}

func edgeTo(e *Edge, meta edgeMeta) string {
	if meta.reversed {
		return e.LHS
	}
	return e.RHS
}

// portPoint 返回节点盒上某个端口方向的锚点。
func portPoint(b *nodeBox, dir Direction) point {
	switch dir {
	case Left:
		return point{b.x - b.w/2, b.y}
	case Right:
		return point{b.x + b.w/2, b.y}
	case Top:
		return point{b.x, b.y - b.h/2}
	default:
		return point{b.x, b.y + b.h/2}
	}
}

// frameBorder 把点推到分组框的对应边框外侧。
func frameBorder(f *frame, dir Direction, p point) point {
	const out = 2.0
	switch dir {
	case Left:
		return point{f.x0 - out, clamp(p.y, f.y0+2, f.y1-2)}
	case Right:
		return point{f.x1 + out, clamp(p.y, f.y0+2, f.y1-2)}
	case Top:
		return point{clamp(p.x, f.x0+2, f.x1-2), f.y0 - out}
	default:
		return point{clamp(p.x, f.x0+2, f.x1-2), f.y1 + out}
	}
}

func clamp(v, lo, hi float64) float64 {
	if hi < lo {
		return (lo + hi) / 2
	}
	return math.Max(lo, math.Min(hi, v))
}

// polylineMidpoint 返回折线按弧长计的中点。
func polylineMidpoint(pts []point) point {
	if len(pts) == 0 {
		return point{}
	}
	total := 0.0
	for i := 1; i < len(pts); i++ {
		total += math.Hypot(pts[i].x-pts[i-1].x, pts[i].y-pts[i-1].y)
	}
	if total == 0 {
		return pts[0]
	}
	half := total / 2
	for i := 1; i < len(pts); i++ {
		seg := math.Hypot(pts[i].x-pts[i-1].x, pts[i].y-pts[i-1].y)
		if seg >= half {
			t := half / seg
			return point{
				pts[i-1].x + (pts[i].x-pts[i-1].x)*t,
				pts[i-1].y + (pts[i].y-pts[i-1].y)*t,
			}
		}
		half -= seg
	}
	return pts[len(pts)-1]
}

// bounds 汇总所有绘制内容的包围盒。
func bounds(boxes []*nodeBox, frames []*frame, routes []*route) (minX, minY, maxX, maxY float64) {
	minX, minY = math.Inf(1), math.Inf(1)
	maxX, maxY = math.Inf(-1), math.Inf(-1)
	grow := func(x0, y0, x1, y1 float64) {
		minX = math.Min(minX, x0)
		minY = math.Min(minY, y0)
		maxX = math.Max(maxX, x1)
		maxY = math.Max(maxY, y1)
	}
	for _, b := range boxes {
		grow(b.x-b.w/2, b.y-b.h/2, b.x+b.w/2, b.y+b.h/2)
	}
	for _, f := range frames {
		grow(f.x0, f.y0, f.x1, f.y1)
	}
	for _, r := range routes {
		for _, p := range r.pts {
			grow(p.x, p.y, p.x, p.y)
		}
		if r.label != nil {
			grow(r.label.x-r.label.w/2, r.label.y-r.label.h/2, r.label.x+r.label.w/2, r.label.y+r.label.h/2)
		}
	}
	if math.IsInf(minX, 1) {
		return 0, 0, 0, 0
	}
	return minX, minY, maxX, maxY
}

// drawFrame 画分组框与它的图标占位、标题。
func drawFrame(doc *render.Doc, f *frame, th render.Theme, fontSize float64) {
	doc.Rect(f.x0, f.y0, f.x1-f.x0, f.y1-f.y0, 6,
		orDefault(th.ClusterFill, "none"), orDefault(th.ClusterStroke, "#d0d0d0"), 1,
		`stroke-dasharray="8 4"`)
	x := f.x0 + 8
	y := f.y0 + 6
	if f.group.Icon != "" {
		drawIconBox(doc, x, y, groupIconSize, f.group.Icon, th, fontSize, f.accent)
		x += groupIconSize + 6
	}
	if f.group.Title != "" {
		doc.Text(x, y+groupIconSize*0.72, f.group.Title, render.TextStyle{
			Family: th.FontFamily, Size: fontSize, Bold: true,
			Color: orDefault(th.ClusterText, "#666666"), Anchor: "start",
		}, "")
	}
}

// drawIconBox 画图标占位：圆角方框 + 图标名首字母。stroke 非空时覆盖
// 主题的 NodeStroke（分组图标用它区分分组）。
func drawIconBox(doc *render.Doc, x, y, size float64, icon string, th render.Theme, fontSize float64, stroke string) {
	doc.Rect(x, y, size, size, size*0.14,
		orDefault(th.NodeFill, "#eeeeee"), orDefault(stroke, orDefault(th.NodeStroke, "#999999")), 1, "")
	letter := iconInitial(icon)
	if letter == "" {
		return
	}
	doc.Text(x+size/2, y+size/2+size*0.16, letter, render.TextStyle{
		Family: th.FontFamily, Size: size * 0.44, Bold: true,
		Color: orDefault(th.NodeText, "#333333"), Anchor: "middle",
	}, "")
}

// iconInitial 取图标名的首字母；`包名:图标名` 只取图标名部分。
func iconInitial(icon string) string {
	name := icon
	if k := strings.LastIndexAny(name, ":/-"); k >= 0 && k+1 < len(name) {
		name = name[k+1:]
	}
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return strings.ToUpper(string(r))
		}
	}
	return ""
}

// drawRoute 画一条边的折线与箭头。
func drawRoute(doc *render.Doc, r *route, th render.Theme) {
	if len(r.pts) < 2 {
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "M%.2f,%.2f", r.pts[0].x, r.pts[0].y)
	for _, p := range r.pts[1:] {
		fmt.Fprintf(&b, " L%.2f,%.2f", p.x, p.y)
	}
	doc.Path(b.String(), "none", orDefault(th.LineStroke, "#666666"), 1.5, "")
	if r.edge.LHSArrow != 0 {
		drawArrowHead(doc, r.pts[0], r.edge.LHSDir, th)
	}
	if r.edge.RHSArrow != 0 {
		drawArrowHead(doc, r.pts[len(r.pts)-1], r.edge.RHSDir, th)
	}
}

// drawArrowHead 在端口处画一个指向节点的实心三角。
func drawArrowHead(doc *render.Doc, tip point, dir Direction, th render.Theme) {
	dx, dy := outward(dir)
	bx, by := tip.x+dx*arrowSize, tip.y+dy*arrowSize
	px, py := -dy, dx
	doc.Polygon([]render.Point{
		{X: tip.x, Y: tip.y},
		{X: bx + px*arrowSize/2, Y: by + py*arrowSize/2},
		{X: bx - px*arrowSize/2, Y: by - py*arrowSize/2},
	}, orDefault(th.LineStroke, "#666666"), "", 0, "")
}

// outward 返回从节点指向外侧的单位向量。
func outward(dir Direction) (float64, float64) {
	switch dir {
	case Left:
		return -1, 0
	case Right:
		return 1, 0
	case Top:
		return 0, -1
	default:
		return 0, 1
	}
}

// drawEdgeLabel 画边标签与它的底板。
func drawEdgeLabel(doc *render.Doc, l *edgeLabel, th render.Theme, fontSize float64) {
	doc.Rect(l.x-l.w/2, l.y-l.h/2, l.w, l.h, 3, orDefault(th.LineLabelBg, "#ffffff"), "", 0, "")
	doc.TextLines(l.x, l.y, []string{l.text}, render.TextStyle{
		Family: th.FontFamily, Size: fontSize,
		Color: orDefault(th.LineText, "#333333"), Anchor: "middle",
	}, "")
}

// drawNode 画节点本体：服务是图标框，汇合点是小圆点。
func drawNode(doc *render.Doc, b *nodeBox, th render.Theme, fontSize float64) {
	if b.node.Kind == Junction {
		doc.Circle(b.x, b.y, junctionSize*0.18,
			orDefault(th.LineStroke, "#666666"), orDefault(th.LineStroke, "#666666"), 1, "")
		return
	}
	x0 := b.x - iconSize/2
	y0 := b.y - b.h/2
	drawIconBox(doc, x0, y0, iconSize, b.node.Icon, th, fontSize, "")
	if b.node.IconText != "" {
		lines := text.Wrap(b.node.IconText, text.Style{Family: th.FontFamily, Size: fontSize}, iconSize-10)
		if max := int((iconSize - 6) / (fontSize * text.LineHeightFactor)); max > 0 && len(lines) > max {
			lines = lines[:max]
		}
		doc.TextLines(b.x, y0+iconSize/2, lines, render.TextStyle{
			Family: th.FontFamily, Size: fontSize,
			Color: orDefault(th.NodeText, "#333333"), Anchor: "middle",
		}, "")
	}
}

// drawNodeLabel 画服务标题。
func drawNodeLabel(doc *render.Doc, b *nodeBox, th render.Theme, fontSize float64) {
	if b.node.Kind == Junction || len(b.lines) == 0 {
		return
	}
	y0 := b.y - b.h/2
	doc.TextLines(b.x, y0+iconSize+labelGap+b.labelH/2, b.lines, render.TextStyle{
		Family: th.FontFamily, Size: fontSize,
		Color: orDefault(th.NodeText, "#333333"), Anchor: "middle",
	}, "")
}

// orDefault 在主题字段为空时回退到中性色，保证任何主题都能出图。
func orDefault(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}
