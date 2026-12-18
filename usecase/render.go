package usecase

import (
	"fmt"
	"math"
	"strings"

	"github.com/xmengnet/go-mermaid/dagre"
	"github.com/xmengnet/go-mermaid/graph"
	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// 布局与绘制的尺寸口径。actor 小人固定 40x52，用例椭圆按标签
// 尺寸加内边距，系统边界在 dagre 给出的子节点包围盒外再留一圈
// 边距与标题高度。
const (
	ucFontSize    = 13.0
	ucDiagramPad  = 20.0
	ucActorGlyphW = 40.0
	ucActorGlyphH = 52.0
	ucEllipsePadX = 20.0
	ucEllipsePadY = 14.0
	ucMinEllipseW = 90.0
	ucMinEllipseH = 46.0
	ucRectPadX    = 14.0
	ucRectPadY    = 9.0
	ucNotePadX    = 10.0
	ucNotePadY    = 8.0
	ucClusterPad  = 12.0
)

// Options 调整布局间距。
type Options struct {
	// NodeSpacing 与 RankSpacing 默认取 dagre 的 50 / 60。
	NodeSpacing float64
	RankSpacing float64
	// Padding 是绘图四周的外边距；为 0 时使用 20。
	Padding float64
}

// Render 用 dagre 对已解析的 usecase-beta 图做布局，并绘制成 SVG。
func Render(d *Diagram, th render.Theme) (string, error) {
	return RenderWithOptions(d, th, Options{})
}

// RenderWithOptions 是带显式布局间距的 Render。
func RenderWithOptions(d *Diagram, th render.Theme, opts Options) (string, error) {
	lay, err := layoutDiagram(d, th, opts)
	if err != nil {
		return "", err
	}
	if lay == nil {
		return render.EmptySVG(), nil
	}
	return drawDiagram(lay, th), nil
}

// ucLayout 是一张图布局完成后的全部几何信息。
type ucLayout struct {
	nodes         []*ucNode
	byID          map[string]*ucNode
	boundaries    []*ucBoundary
	edges         []edgeInfo
	routes        [][]ucPoint
	labels        []*ucEdgeLabel
	width, height float64
	fontSize      float64
}

// layoutDiagram 跑 dagre 并把结果整理成可直接绘制的几何。
// 图里没有任何节点时返回 (nil, nil)。
func layoutDiagram(d *Diagram, th render.Theme, opts Options) (*ucLayout, error) {
	if d == nil {
		return nil, fmt.Errorf("usecase: nil diagram")
	}
	if len(d.Actors) == 0 && len(d.UseCases) == 0 && len(d.Notes) == 0 && len(d.Boundaries) == 0 {
		return nil, nil
	}
	fontSize := th.FontSize
	if fontSize <= 0 {
		fontSize = ucFontSize
	}

	nodes, byID := measureNodes(d, th, fontSize)
	boundaries := measureBoundaries(d, th, fontSize)

	g := graph.NewWithOptions(graph.Options{Directed: true, Multigraph: true, Compound: true})
	labels := map[string]*dagre.NodeLabel{}
	for _, n := range nodes {
		lbl := &dagre.NodeLabel{Width: n.w, Height: n.h}
		labels[n.id] = lbl
		g.SetNode(n.id, lbl)
	}
	for _, b := range boundaries {
		lbl := &dagre.NodeLabel{}
		if len(b.members) == 0 {
			// 空边界没有子节点，dagre 不会给它尺寸，这里先给一个。
			lbl.Width = b.labelW + 2*ucClusterPad + 16
			lbl.Height = b.labelH + 2*ucClusterPad + 16
		}
		labels[b.id] = lbl
		g.SetNode(b.id, lbl)
	}
	for _, b := range boundaries {
		for _, m := range b.members {
			if g.HasNode(m) {
				g.SetParent(m, b.id)
			}
		}
	}

	edges := make([]edgeInfo, 0, len(d.Relations)+len(d.Notes))
	for i, rel := range d.Relations {
		info := edgeInfo{name: fmt.Sprintf("rel-%d", i), from: rel.From, to: rel.To, rel: rel}
		if !g.HasNode(rel.From) || !g.HasNode(rel.To) {
			edges = append(edges, info)
			continue
		}
		lbl := &dagre.EdgeLabel{}
		if label := rel.DisplayLabel(); label != "" {
			st := text.Style{Family: th.FontFamily, Size: fontSize}
			w, h := text.MeasureLines([]string{label}, st)
			lbl.Width, lbl.Height = w+10, h+4
		}
		if rel.MinLen > 1 {
			lbl.Minlen = float64(rel.MinLen)
		}
		g.SetEdge(rel.From, rel.To, lbl, info.name)
		edges = append(edges, info)
	}
	for i, note := range d.Notes {
		noteID := fmt.Sprintf("__note_%d", i)
		info := edgeInfo{name: fmt.Sprintf("note-%d", i), from: noteID, to: note.Target, noteLink: true}
		if !g.HasNode(noteID) || !g.HasNode(note.Target) {
			edges = append(edges, info)
			continue
		}
		g.SetEdge(noteID, note.Target, &dagre.EdgeLabel{}, info.name)
		edges = append(edges, info)
	}

	nodeSpacing, rankSpacing := opts.NodeSpacing, opts.RankSpacing
	if nodeSpacing <= 0 {
		nodeSpacing = 50
	}
	if rankSpacing <= 0 {
		rankSpacing = 60
	}
	pad := opts.Padding
	if pad <= 0 {
		pad = ucDiagramPad
	}
	if err := layoutRun(g, dagre.Options{
		Rankdir: rankdir(d.Direction),
		Nodesep: nodeSpacing,
		Ranksep: rankSpacing,
		Edgesep: 12,
	}); err != nil {
		fallbackLayout(g, isHorizontal(d.Direction), nodeSpacing, rankSpacing)
	}

	for _, n := range nodes {
		if lbl := labels[n.id]; lbl != nil {
			n.x, n.y = lbl.X, lbl.Y
			if lbl.Width > 0 {
				n.w = lbl.Width
			}
			if lbl.Height > 0 {
				n.h = lbl.Height
			}
		}
	}
	for _, b := range boundaries {
		// dagre 的子图盒子是子节点包围盒的紧贴结果，而且跨多个 rank 的
		// 子图之间会互相压住。这里改用成员节点的实际包围盒重算，
		// 顶部再让出标题高度，四周留 ucClusterPad。
		if len(b.members) == 0 {
			if lbl := labels[b.id]; lbl != nil && lbl.Width > 0 && lbl.Height > 0 {
				b.x, b.y, b.w, b.h = lbl.X, lbl.Y, lbl.Width, lbl.Height
			}
			continue
		}
		minX, minY := math.Inf(1), math.Inf(1)
		maxX, maxY := math.Inf(-1), math.Inf(-1)
		for _, m := range b.members {
			n := byID[m]
			if n == nil {
				continue
			}
			minX = math.Min(minX, n.x-n.w/2)
			maxX = math.Max(maxX, n.x+n.w/2)
			minY = math.Min(minY, n.y-n.h/2)
			maxY = math.Max(maxY, n.y+n.h/2)
		}
		if math.IsInf(minX, 1) {
			continue
		}
		top := ucClusterPad + b.labelH + 4
		b.x = (minX + maxX) / 2
		b.w = maxX - minX + 2*ucClusterPad
		b.y = (minY - top + maxY + ucClusterPad) / 2
		b.h = maxY - minY + top + ucClusterPad
	}

	routes := make([][]ucPoint, len(edges))
	edgeLabels := make([]*ucEdgeLabel, len(edges))
	for i, e := range edges {
		if e.name == "" {
			continue
		}
		lbl, _ := g.Edge(e.from, e.to, e.name).(*dagre.EdgeLabel)
		if lbl == nil {
			continue
		}
		pts := make([]ucPoint, 0, len(lbl.Points))
		for _, p := range lbl.Points {
			pts = append(pts, ucPoint{p.X, p.Y})
		}
		if len(pts) < 2 {
			a, b := byID[e.from], byID[e.to]
			switch {
			case a != nil && b != nil:
				pts = []ucPoint{{a.x, a.y}, {b.x, b.y}}
			case a != nil:
				pts = []ucPoint{{a.x, a.y}, {a.x + 40, a.y}}
			case b != nil:
				pts = []ucPoint{{b.x - 40, b.y}, {b.x, b.y}}
			}
		}
		if len(pts) >= 2 {
			last := len(pts) - 1
			if a := byID[e.from]; a != nil {
				pts[0] = clipToNode(pts[0], pts[1], a)
			}
			if b := byID[e.to]; b != nil {
				pts[last] = clipToNode(pts[last], pts[last-1], b)
			}
		}
		routes[i] = pts
		if e.rel != nil {
			if label := e.rel.DisplayLabel(); label != "" {
				x, y := midpoint(pts)
				st := text.Style{Family: th.FontFamily, Size: fontSize}
				w := text.Measure(label, st)
				edgeLabels[i] = &ucEdgeLabel{text: label, x: x, y: y, w: w + 10, h: fontSize * text.LineHeightFactor}
			}
		}
	}

	minX, minY, maxX, maxY := ucBounds(nodes, boundaries, routes, edgeLabels)
	dx, dy := -minX+pad, -minY+pad
	for _, n := range nodes {
		n.x += dx
		n.y += dy
	}
	for _, b := range boundaries {
		b.x += dx
		b.y += dy
	}
	for i := range routes {
		for j := range routes[i] {
			routes[i][j].x += dx
			routes[i][j].y += dy
		}
	}
	for _, l := range edgeLabels {
		if l != nil {
			l.x += dx
			l.y += dy
		}
	}

	return &ucLayout{
		nodes:      nodes,
		byID:       byID,
		boundaries: boundaries,
		edges:      edges,
		routes:     routes,
		labels:     edgeLabels,
		width:      maxX - minX + pad*2,
		height:     maxY - minY + pad*2,
		fontSize:   fontSize,
	}, nil
}

// drawDiagram 把布局结果画成 SVG。
func drawDiagram(lay *ucLayout, th render.Theme) string {
	doc := render.NewDoc()
	doc.SetSize(lay.width, lay.height)

	// 分层绘制：先边界，再所有连线与标记，然后不透明节点形状，
	// 最后才是各类文字与标签底板。这样连线永远不会压在
	// 用例名或关系标签上。
	for _, b := range lay.boundaries {
		drawBoundaryShape(doc, b, th)
	}
	for i, e := range lay.edges {
		if len(lay.routes[i]) < 2 {
			continue
		}
		drawEdgeLine(doc, e, lay.routes[i], th)
	}
	for i, e := range lay.edges {
		if len(lay.routes[i]) < 2 {
			continue
		}
		drawEdgeMarkers(doc, e, lay.routes[i], th)
	}
	for _, n := range lay.nodes {
		drawNodeShape(doc, n, th)
	}
	for _, b := range lay.boundaries {
		drawBoundaryLabel(doc, b, th, lay.fontSize)
	}
	for _, n := range lay.nodes {
		drawNodeText(doc, n, th, lay.fontSize)
	}
	for _, l := range lay.labels {
		if l != nil {
			drawEdgeLabel(doc, l, th, lay.fontSize)
		}
	}
	return doc.String()
}

// ucPoint 是布局坐标系里的一个点。
type ucPoint struct{ x, y float64 }

// ucNode 是一个测量完成的 actor / 用例 / 注释节点。
type ucNode struct {
	id       string
	actor    *Actor
	usecase  *UseCase
	note     *Note
	lines    []string
	stereo   string
	ellipse  bool
	w, h     float64
	x, y     float64
	style    map[string]string
	boundary string
}

// ucBoundary 是一个测量完成的系统边界。
type ucBoundary struct {
	id      string
	label   string
	typ     BoundaryType
	style   map[string]string
	members []string
	index   int
	labelW  float64
	labelH  float64
	x, y    float64
	w, h    float64
}

// ucEdgeLabel 是一条关系标签的绘制位置。
type ucEdgeLabel struct {
	text string
	x, y float64
	w, h float64
}

// edgeInfo 记录一条待绘制连线的端点与语义。
type edgeInfo struct {
	name     string
	from     string
	to       string
	rel      *Relationship
	noteLink bool
}

// splitLabel 把标签按物理换行拆成多行。
func splitLabel(label string) []string {
	lines := strings.Split(strings.ReplaceAll(label, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		out = append(out, strings.TrimRight(line, " \t"))
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

// labelBlockHeight 返回「刻板印象 + 标签」整块文字的高度。
func labelBlockHeight(n *ucNode, fontSize float64) float64 {
	h := float64(len(n.lines)) * fontSize * text.LineHeightFactor
	if n.stereo != "" {
		h += fontSize * 0.85 * text.LineHeightFactor
	}
	return h
}

// measureLabel 返回标签块的最大行宽与总高度。
func measureLabel(n *ucNode, th render.Theme, fontSize float64) (w, h float64) {
	st := text.Style{Family: th.FontFamily, Size: fontSize}
	for _, line := range n.lines {
		if lw := text.Measure(line, st); lw > w {
			w = lw
		}
	}
	if n.stereo != "" {
		sst := text.Style{Family: th.FontFamily, Size: fontSize * 0.85}
		if sw := text.Measure("«"+n.stereo+"»", sst); sw > w {
			w = sw
		}
	}
	return w, labelBlockHeight(n, fontSize)
}

func measureNodes(d *Diagram, th render.Theme, fontSize float64) ([]*ucNode, map[string]*ucNode) {
	var out []*ucNode
	byID := map[string]*ucNode{}
	add := func(n *ucNode) {
		out = append(out, n)
		byID[n.id] = n
	}
	for _, a := range d.Actors {
		n := &ucNode{
			id: a.ID, actor: a,
			lines: splitLabel(a.Label), stereo: a.Stereotype,
			style: d.StyleOf(a.Classes, a.Styles), boundary: a.Boundary,
		}
		lw, lh := measureLabel(n, th, fontSize)
		n.w = math.Max(ucActorGlyphW, lw) + 12
		n.h = ucActorGlyphH + 6 + lh
		add(n)
	}
	for _, u := range d.UseCases {
		n := &ucNode{
			id: u.ID, usecase: u,
			lines: splitLabel(u.Label), stereo: u.Stereotype,
			style: d.StyleOf(u.Classes, u.Styles), boundary: u.Boundary,
		}
		lw, lh := measureLabel(n, th, fontSize)
		if u.Shape == ShapeRect {
			n.w = lw + 2*ucRectPadX
			n.h = lh + 2*ucRectPadY
		} else {
			n.ellipse = true
			n.w = math.Max(lw+2*ucEllipsePadX, ucMinEllipseW)
			n.h = math.Max(lh+2*ucEllipsePadY, ucMinEllipseH)
		}
		add(n)
	}
	for i, note := range d.Notes {
		n := &ucNode{
			id: fmt.Sprintf("__note_%d", i), note: note,
			lines: splitLabel(note.Label),
		}
		lw, lh := measureLabel(n, th, fontSize)
		n.w = lw + 2*ucNotePadX
		n.h = lh + 2*ucNotePadY
		add(n)
	}
	return out, byID
}

func measureBoundaries(d *Diagram, th render.Theme, fontSize float64) []*ucBoundary {
	st := text.Style{Family: th.FontFamily, Size: fontSize}
	out := make([]*ucBoundary, 0, len(d.Boundaries))
	for i, b := range d.Boundaries {
		cb := &ucBoundary{
			id: b.ID, label: b.Label, typ: b.Type, index: i,
			style: d.StyleOf(b.Classes, b.Styles),
		}
		cb.labelW, cb.labelH = text.MeasureLines(splitLabel(b.Label), st)
		for _, a := range d.Actors {
			if a.Boundary == b.ID {
				cb.members = append(cb.members, a.ID)
			}
		}
		for _, u := range d.UseCases {
			if u.Boundary == b.ID {
				cb.members = append(cb.members, u.ID)
			}
		}
		out = append(out, cb)
	}
	return out
}

// clipToNode 把 p 沿 next 方向移到节点轮廓上：椭圆按椭圆方程裁剪，
// 其余形状按包围盒裁剪。
func clipToNode(p, next ucPoint, n *ucNode) ucPoint {
	dx, dy := next.x-n.x, next.y-n.y
	if dx == 0 && dy == 0 {
		return p
	}
	if n.ellipse {
		rx, ry := n.w/2, n.h/2
		if rx <= 0 || ry <= 0 {
			return p
		}
		t := 1 / math.Sqrt((dx/rx)*(dx/rx)+(dy/ry)*(dy/ry))
		return ucPoint{n.x + dx*t, n.y + dy*t}
	}
	hw, hh := n.w/2, n.h/2
	t := math.Inf(1)
	if dx != 0 {
		t = math.Min(t, hw/math.Abs(dx))
	}
	if dy != 0 {
		t = math.Min(t, hh/math.Abs(dy))
	}
	if math.IsInf(t, 1) {
		return p
	}
	return ucPoint{n.x + dx*t, n.y + dy*t}
}

func midpoint(pts []ucPoint) (float64, float64) {
	if len(pts) == 0 {
		return 0, 0
	}
	total := 0.0
	for i := 0; i+1 < len(pts); i++ {
		total += math.Hypot(pts[i+1].x-pts[i].x, pts[i+1].y-pts[i].y)
	}
	if total == 0 {
		return pts[0].x, pts[0].y
	}
	remaining := total / 2
	for i := 0; i+1 < len(pts); i++ {
		seg := math.Hypot(pts[i+1].x-pts[i].x, pts[i+1].y-pts[i].y)
		if remaining <= seg && seg > 0 {
			t := remaining / seg
			return pts[i].x + (pts[i+1].x-pts[i].x)*t, pts[i].y + (pts[i+1].y-pts[i].y)*t
		}
		remaining -= seg
	}
	last := pts[len(pts)-1]
	return last.x, last.y
}

func ucBounds(nodes []*ucNode, boundaries []*ucBoundary, routes [][]ucPoint, labels []*ucEdgeLabel) (minX, minY, maxX, maxY float64) {
	minX, minY = math.Inf(1), math.Inf(1)
	maxX, maxY = math.Inf(-1), math.Inf(-1)
	expand := func(x0, y0, x1, y1 float64) {
		minX = math.Min(minX, x0)
		minY = math.Min(minY, y0)
		maxX = math.Max(maxX, x1)
		maxY = math.Max(maxY, y1)
	}
	for _, n := range nodes {
		expand(n.x-n.w/2, n.y-n.h/2, n.x+n.w/2, n.y+n.h/2)
	}
	for _, b := range boundaries {
		expand(b.x-b.w/2, b.y-b.h/2, b.x+b.w/2, b.y+b.h/2)
	}
	for _, pts := range routes {
		for _, p := range pts {
			expand(p.x, p.y, p.x, p.y)
		}
	}
	for _, l := range labels {
		if l == nil {
			continue
		}
		expand(l.x-l.w/2, l.y-l.h/2, l.x+l.w/2, l.y+l.h/2)
	}
	if math.IsInf(minX, 1) {
		return 0, 0, 0, 0
	}
	return
}

func rankdir(dir Direction) string {
	switch dir {
	case LR:
		return "LR"
	case RL:
		return "RL"
	case BT:
		return "BT"
	}
	return "TB"
}

func isHorizontal(dir Direction) bool {
	return dir == LR || dir == RL
}

// layoutRun 跑 dagre，并把内部失败转成 error，同时恢复 panic，
// 保证图表永远不会让调用方崩溃。
func layoutRun(g *graph.Graph, opts dagre.Options) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = errLayoutFallback
		}
	}()
	return dagre.Layout(g, opts)
}

var errLayoutFallback = errorString("dagre layout unavailable")

type errorString string

func (e errorString) Error() string { return string(e) }

// fallbackLayout 按最长路径分层把节点放到网格上，只在 dagre
// 报错时使用，这样图表仍然能画出来。
func fallbackLayout(g *graph.Graph, horizontal bool, nodeSep, rankSep float64) {
	if nodeSep <= 0 {
		nodeSep = 40
	}
	if rankSep <= 0 {
		rankSep = 60
	}
	nodes := g.Nodes()
	rank := make(map[string]int, len(nodes))
	visiting := make(map[string]bool, len(nodes))
	var visit func(v string) int
	visit = func(v string) int {
		if r, ok := rank[v]; ok {
			return r
		}
		if visiting[v] {
			return 0
		}
		visiting[v] = true
		best := 0
		for _, pred := range g.Predecessors(v) {
			if cand := visit(pred) + 1; cand > best {
				best = cand
			}
		}
		visiting[v] = false
		rank[v] = best
		return best
	}
	maxRank := 0
	for _, v := range nodes {
		if r := visit(v); r > maxRank {
			maxRank = r
		}
	}
	byRank := make([][]string, maxRank+1)
	for _, v := range nodes {
		byRank[rank[v]] = append(byRank[rank[v]], v)
	}
	size := func(v string) (float64, float64) {
		if lbl, ok := g.Node(v).(*dagre.NodeLabel); ok && lbl != nil {
			w, h := lbl.Width, lbl.Height
			if w <= 0 {
				w = 80
			}
			if h <= 0 {
				h = 40
			}
			return w, h
		}
		return 80, 40
	}
	mainOffset := 0.0
	for _, layer := range byRank {
		cross := 0.0
		layerDepth := 0.0
		for _, v := range layer {
			w, h := size(v)
			lbl, _ := g.Node(v).(*dagre.NodeLabel)
			if lbl == nil {
				continue
			}
			if horizontal {
				lbl.X, lbl.Y = mainOffset+h/2, cross+w/2
			} else {
				lbl.X, lbl.Y = cross+w/2, mainOffset+h/2
			}
			cross += w + nodeSep
			layerDepth = math.Max(layerDepth, h)
		}
		mainOffset += layerDepth + rankSep
	}
	for i := len(nodes) - 1; i >= 0; i-- {
		v := nodes[i]
		children := g.Children(v)
		if len(children) == 0 {
			continue
		}
		minX, minY := math.Inf(1), math.Inf(1)
		maxX, maxY := math.Inf(-1), math.Inf(-1)
		for _, c := range children {
			clbl, ok := g.Node(c).(*dagre.NodeLabel)
			if !ok || clbl == nil {
				continue
			}
			minX = math.Min(minX, clbl.X-clbl.Width/2)
			maxX = math.Max(maxX, clbl.X+clbl.Width/2)
			minY = math.Min(minY, clbl.Y-clbl.Height/2)
			maxY = math.Max(maxY, clbl.Y+clbl.Height/2)
		}
		if math.IsInf(minX, 1) {
			continue
		}
		const pad = 24.0
		lbl, ok := g.Node(v).(*dagre.NodeLabel)
		if !ok || lbl == nil {
			continue
		}
		lbl.Width = maxX - minX + 2*pad
		lbl.Height = maxY - minY + 2*pad
		lbl.X = (minX + maxX) / 2
		lbl.Y = (minY + maxY) / 2
	}
	for _, e := range g.Edges() {
		lbl, ok := g.Edge(e.V, e.W, e.Name).(*dagre.EdgeLabel)
		if !ok || lbl == nil {
			continue
		}
		from, ok1 := g.Node(e.V).(*dagre.NodeLabel)
		to, ok2 := g.Node(e.W).(*dagre.NodeLabel)
		if !ok1 || !ok2 || from == nil || to == nil {
			continue
		}
		lbl.Points = []dagre.Point{{X: from.X, Y: from.Y}, {X: to.X, Y: to.Y}}
		lbl.X = (from.X + to.X) / 2
		lbl.Y = (from.Y + to.Y) / 2
		lbl.HasXY = true
	}
}

// nodeColors 解析一个节点的填充、描边与描边宽度。
func nodeColors(style map[string]string, th render.Theme) (fill, stroke string, strokeWidth float64) {
	fill = th.NodeFill
	stroke = th.NodeStroke
	strokeWidth = 1
	if v := style["fill"]; v != "" {
		fill = v
	}
	if v := style["stroke"]; v != "" {
		stroke = v
	}
	if v := style["stroke-width"]; v != "" {
		if w, ok := parseLength(v); ok {
			strokeWidth = w
		}
	}
	return
}

// parseLength 解析 `2`、`2px` 这类长度值。
func parseLength(v string) (float64, bool) {
	v = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(v), "px"))
	var f float64
	if _, err := fmt.Sscanf(v, "%f", &f); err != nil {
		return 0, false
	}
	if f <= 0 {
		return 0, false
	}
	return f, true
}

func nodeTextColor(style map[string]string, th render.Theme) string {
	if v := style["color"]; v != "" {
		return v
	}
	return th.NodeText
}

func boundaryStroke(b *ucBoundary, th render.Theme) string {
	if v := b.style["stroke"]; v != "" {
		return v
	}
	if len(th.Palette) > 0 {
		return th.Palette[b.index%len(th.Palette)]
	}
	return th.ClusterStroke
}

func boundaryFill(b *ucBoundary, th render.Theme) string {
	if v := b.style["fill"]; v != "" {
		return v
	}
	return th.ClusterFill
}

func edgeColor(rel *Relationship, th render.Theme) string {
	if rel != nil {
		if v := rel.Styles["stroke"]; v != "" {
			return v
		}
		switch rel.Type {
		case RelInclude:
			return th.Accent
		case RelExtend:
			if len(th.Palette) > 1 {
				return th.Palette[1]
			}
			return th.Accent
		}
	}
	return th.LineStroke
}

func drawBoundaryShape(doc *render.Doc, b *ucBoundary, th render.Theme) {
	x0, y0 := b.x-b.w/2, b.y-b.h/2
	fill := boundaryFill(b, th)
	stroke := boundaryStroke(b, th)
	doc.Rect(x0, y0, b.w, b.h, 4, fill, stroke, 1, "")
	if b.typ != BoundaryPackage {
		return
	}
	// package 边界在左上角多画一个标题标签页：只画三条边，
	// 底边留空，标签页与主体就连成一体。
	tabW := b.labelW + 20
	tabH := b.labelH + 10
	doc.Path(fmt.Sprintf("M%.2f,%.2f L%.2f,%.2f L%.2f,%.2f L%.2f,%.2f",
		x0, y0+tabH, x0, y0, x0+tabW, y0, x0+tabW, y0+tabH), fill, stroke, 1, "")
}

func drawBoundaryLabel(doc *render.Doc, b *ucBoundary, th render.Theme, fontSize float64) {
	if b.label == "" {
		return
	}
	x0, y0 := b.x-b.w/2, b.y-b.h/2
	lines := splitLabel(b.label)
	style := render.TextStyle{
		Family: th.FontFamily, Size: fontSize, Bold: true,
		Color: th.ClusterText, Anchor: "start",
	}
	if v := b.style["color"]; v != "" {
		style.Color = v
	}
	if b.typ == BoundaryPackage {
		tabH := b.labelH + 10
		doc.TextLines(x0+10, y0+tabH/2, lines, style, "")
		return
	}
	doc.TextLines(x0+10, y0+ucClusterPad+b.labelH/2, lines, style, "")
}

func drawNodeShape(doc *render.Doc, n *ucNode, th render.Theme) {
	switch {
	case n.note != nil:
		drawNoteShape(doc, n, th)
	case n.actor != nil:
		drawActorShape(doc, n, th)
	default:
		drawUseCaseShape(doc, n, th)
	}
}

func drawActorShape(doc *render.Doc, n *ucNode, th render.Theme) {
	fill, stroke, sw := nodeColors(n.style, th)
	top := n.y - n.h/2
	cx := n.x
	const r = 8.0
	headY := top + r + 2
	headFill := fill
	if n.actor.Type == ActorHollow {
		headFill = "none"
	}
	doc.Circle(cx, headY, r, headFill, stroke, sw, "")
	bodyTop := headY + r
	bodyBottom := bodyTop + 18
	doc.Path(fmt.Sprintf("M%.2f,%.2f L%.2f,%.2f", cx, bodyTop, cx, bodyBottom), "none", stroke, sw, "")
	armY := bodyTop + 7
	doc.Path(fmt.Sprintf("M%.2f,%.2f L%.2f,%.2f", cx-13, armY, cx+13, armY), "none", stroke, sw, "")
	legY := top + ucActorGlyphH
	doc.Path(fmt.Sprintf("M%.2f,%.2f L%.2f,%.2f", cx, bodyBottom, cx-11, legY), "none", stroke, sw, "")
	doc.Path(fmt.Sprintf("M%.2f,%.2f L%.2f,%.2f", cx, bodyBottom, cx+11, legY), "none", stroke, sw, "")
	if n.actor.Business {
		doc.Path(fmt.Sprintf("M%.2f,%.2f L%.2f,%.2f", cx-16, legY, cx+16, top), "none", stroke, sw, "")
	}
}

func drawUseCaseShape(doc *render.Doc, n *ucNode, th render.Theme) {
	fill, stroke, sw := nodeColors(n.style, th)
	if n.ellipse {
		doc.Ellipse(n.x, n.y, n.w/2, n.h/2, fill, stroke, sw, "")
	} else {
		doc.Rect(n.x-n.w/2, n.y-n.h/2, n.w, n.h, 2, fill, stroke, sw, "")
	}
	if n.usecase != nil && n.usecase.Business {
		// 业务用例的斜杠：取包围盒内切 0.6 倍，保证落在椭圆里。
		doc.Path(fmt.Sprintf("M%.2f,%.2f L%.2f,%.2f",
			n.x-n.w*0.3, n.y+n.h*0.3, n.x+n.w*0.3, n.y-n.h*0.3), "none", stroke, sw, "")
	}
}

func drawNoteShape(doc *render.Doc, n *ucNode, th render.Theme) {
	x0, y0 := n.x-n.w/2, n.y-n.h/2
	fold := 8.0
	fill := th.LineLabelBg
	stroke := th.LineStroke
	if th.Dark {
		fill = "#2d333b"
	} else {
		fill = "#fff5ad"
		stroke = "#aaaa33"
	}
	doc.Path(fmt.Sprintf("M%.2f,%.2f L%.2f,%.2f L%.2f,%.2f L%.2f,%.2f L%.2f,%.2f Z",
		x0, y0, x0+n.w-fold, y0, x0+n.w, y0+fold, x0+n.w, y0+n.h, x0, y0+n.h),
		fill, stroke, 1, "")
	doc.Path(fmt.Sprintf("M%.2f,%.2f L%.2f,%.2f L%.2f,%.2f",
		x0+n.w-fold, y0, x0+n.w-fold, y0+fold, x0+n.w, y0+fold), "none", stroke, 1, "")
}

func drawNodeText(doc *render.Doc, n *ucNode, th render.Theme, fontSize float64) {
	switch {
	case n.note != nil:
		x0, y0 := n.x-n.w/2, n.y-n.h/2
		lh := fontSize * text.LineHeightFactor
		for i, line := range n.lines {
			doc.Text(x0+ucNotePadX, y0+ucNotePadY+float64(i)*lh+fontSize*0.9, line, render.TextStyle{
				Family: th.FontFamily, Size: fontSize, Color: th.LineText, Anchor: "start",
			}, "")
		}
	case n.actor != nil:
		top := n.y - n.h/2
		drawLabelBlock(doc, n.x, top+ucActorGlyphH+6, n, th, fontSize, "middle")
	default:
		blockH := labelBlockHeight(n, fontSize)
		drawLabelBlock(doc, n.x, n.y-blockH/2, n, th, fontSize, "middle")
	}
}

// drawLabelBlock 从 top 开始向下画「刻板印象 + 标签」整块文字。
func drawLabelBlock(doc *render.Doc, cx, top float64, n *ucNode, th render.Theme, fontSize float64, anchor string) {
	color := nodeTextColor(n.style, th)
	y := top
	if n.stereo != "" {
		size := fontSize * 0.85
		lh := size * text.LineHeightFactor
		doc.Text(cx, y+lh/2+size*0.36, "«"+n.stereo+"»", render.TextStyle{
			Family: th.FontFamily, Size: size, Italic: true, Color: color, Anchor: anchor,
		}, "")
		y += lh
	}
	lh := fontSize * text.LineHeightFactor
	for i, line := range n.lines {
		doc.Text(cx, y+float64(i)*lh+lh/2+fontSize*0.36, line, render.TextStyle{
			Family: th.FontFamily, Size: fontSize, Color: color, Anchor: anchor,
		}, "")
	}
}

func drawEdgeLine(doc *render.Doc, e edgeInfo, pts []ucPoint, th render.Theme) {
	color := th.LineStroke
	dash := ""
	if e.noteLink {
		dash = `stroke-dasharray="3 3"`
	} else if e.rel != nil {
		color = edgeColor(e.rel, th)
		if e.rel.Dashed {
			dash = `stroke-dasharray="6 4"`
		}
	}
	width := 1.0
	if e.rel != nil {
		if v := e.rel.Styles["stroke-width"]; v != "" {
			if w, ok := parseLength(v); ok {
				width = w
			}
		}
	}
	// 有端点标记时把线尾收回来，避免线头从空心箭头里穿出来。
	line := pts
	if e.rel != nil && e.rel.EndMark != MarkerNone {
		line = shortenEnd(line, 9)
	}
	if len(line) < 2 {
		line = pts
	}
	doc.Polyline(pointsOf(line), color, width, dash)
}

func drawEdgeMarkers(doc *render.Doc, e edgeInfo, pts []ucPoint, th render.Theme) {
	if e.rel == nil || len(pts) < 2 {
		return
	}
	color := edgeColor(e.rel, th)
	if e.rel.StartMark != MarkerNone {
		dir := unit(pts[1], pts[0])
		drawMarker(doc, pts[0], dir, e.rel.StartMark, color, th)
	}
	if e.rel.EndMark != MarkerNone {
		last := len(pts) - 1
		dir := unit(pts[last-1], pts[last])
		drawMarker(doc, pts[last], dir, e.rel.EndMark, color, th)
	}
}

func drawMarker(doc *render.Doc, tip, dir ucPoint, m Marker, color string, th render.Theme) {
	perp := ucPoint{-dir.y, dir.x}
	switch m {
	case MarkerPoint:
		base := ucPoint{tip.x - dir.x*10, tip.y - dir.y*10}
		doc.Polygon([]render.Point{
			{X: tip.x, Y: tip.y},
			{X: base.x + perp.x*4.5, Y: base.y + perp.y*4.5},
			{X: base.x - perp.x*4.5, Y: base.y - perp.y*4.5},
		}, color, color, 1, "")
	case MarkerOpenArrow:
		base := ucPoint{tip.x - dir.x*10, tip.y - dir.y*10}
		doc.Path(fmt.Sprintf("M%.2f,%.2f L%.2f,%.2f M%.2f,%.2f L%.2f,%.2f",
			base.x+perp.x*4.5, base.y+perp.y*4.5, tip.x, tip.y,
			base.x-perp.x*4.5, base.y-perp.y*4.5, tip.x, tip.y), "none", color, 1, "")
	case MarkerTriangle:
		base := ucPoint{tip.x - dir.x*12, tip.y - dir.y*12}
		doc.Polygon([]render.Point{
			{X: tip.x, Y: tip.y},
			{X: base.x + perp.x*6, Y: base.y + perp.y*6},
			{X: base.x - perp.x*6, Y: base.y - perp.y*6},
		}, th.LineLabelBg, color, 1, "")
	case MarkerCircle:
		c := ucPoint{tip.x - dir.x*4, tip.y - dir.y*4}
		doc.Circle(c.x, c.y, 4, th.LineLabelBg, color, 1, "")
	case MarkerCross:
		const s = 4.0
		doc.Path(fmt.Sprintf("M%.2f,%.2f L%.2f,%.2f M%.2f,%.2f L%.2f,%.2f",
			tip.x-s, tip.y-s, tip.x+s, tip.y+s,
			tip.x-s, tip.y+s, tip.x+s, tip.y-s), "none", color, 1, "")
	}
}

func drawEdgeLabel(doc *render.Doc, l *ucEdgeLabel, th render.Theme, fontSize float64) {
	doc.Rect(l.x-l.w/2, l.y-l.h/2, l.w, l.h, 2, th.LineLabelBg, "", 0, "")
	doc.Text(l.x, l.y+fontSize*0.36, l.text, render.TextStyle{
		Family: th.FontFamily, Size: fontSize, Color: th.LineText, Anchor: "middle",
	}, "")
}

func pointsOf(pts []ucPoint) []render.Point {
	out := make([]render.Point, len(pts))
	for i, p := range pts {
		out[i] = render.Point{X: p.x, Y: p.y}
	}
	return out
}

// unit 返回从 from 指向 to 的单位向量。
func unit(from, to ucPoint) ucPoint {
	dx, dy := to.x-from.x, to.y-from.y
	n := math.Hypot(dx, dy)
	if n == 0 {
		return ucPoint{0, -1}
	}
	return ucPoint{dx / n, dy / n}
}

// shortenEnd 把折线的最后一段沿其方向收短 d。
func shortenEnd(pts []ucPoint, d float64) []ucPoint {
	if len(pts) < 2 {
		return pts
	}
	out := make([]ucPoint, len(pts))
	copy(out, pts)
	last := len(out) - 1
	dir := unit(out[last-1], out[last])
	out[last] = ucPoint{out[last].x - dir.x*d, out[last].y - dir.y*d}
	return out
}
