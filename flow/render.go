package flow

import (
	"math"
	"strings"

	"github.com/xmengnet/go-mermaid/dagre"
	"github.com/xmengnet/go-mermaid/diagram"
	"github.com/xmengnet/go-mermaid/graph"
	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// Options 在调色板之外微调流程图渲染。
type Options struct {
	// 图形四周留白，单位像素。0 表示用 8，即 Mermaid 默认值。
	Padding float64
	// NodeSpacing 与 RankSpacing 默认 50，是 Mermaid 的 dagre 默认值。
	NodeSpacing float64
	RankSpacing float64
}

// Render 用 dagre 布局类流程图并绘制成 SVG。
//
// 管线对应 Mermaid 12 的流程图渲染器（htmlLabels 关闭）：
// 先量标签，把每个节点与边交给 dagre，然后按顺序画 cluster、
// 边与节点。边路由是 dagre 的正交点，
// 再套上 Mermaid 的曲线样式。
func Render(d *diagram.Diagram, th render.Theme) (string, error) {
	return RenderWithOptions(d, th, Options{})
}

// RenderWithOptions 是显式指定布局间距的 Render。
func RenderWithOptions(d *diagram.Diagram, th render.Theme, opts Options) (string, error) {
	if d == nil || len(d.Nodes) == 0 {
		return render.EmptySVG(), nil
	}
	measureNodes(d, th)

	compound := canUseCompound(d)
	g := graph.NewWithOptions(graph.Options{Directed: true, Multigraph: true, Compound: compound})
	for _, n := range d.Nodes {
		g.SetNode(n.ID, &dagre.NodeLabel{Width: n.Width, Height: n.Height})
	}
	// 在 dagre 里 subgraph 是真正的 compound 节点，所以布局会为
	// 它们的边框与标题预留空间。否则两个同级 cluster 会
	// 互相挤进去（它们的盒子是在布局之后才算出来的）。
	if compound {
		for _, sg := range d.Subgraphs {
			st := text.Style{Family: th.FontFamily, Size: th.FontSize}
			w := text.Measure(sg.Label, st) + 24
			if w < 60 {
				w = 60
			}
			g.SetNode(sg.ID, &dagre.NodeLabel{Width: w, Height: 24})
		}
		for _, sg := range d.Subgraphs {
			if sg.Parent != "" {
				g.SetParent(sg.ID, sg.Parent)
			}
		}
		for _, n := range d.Nodes {
			if n.Parent != "" {
				g.SetParent(n.ID, n.Parent)
			}
		}
	}
	byID := d.NodeMap()
	for _, e := range d.Edges {
		if _, ok := byID[e.From]; !ok {
			continue
		}
		if _, ok := byID[e.To]; !ok {
			continue
		}
		el := &dagre.EdgeLabel{}
		if e.Label != "" {
			st := text.Style{Family: th.FontFamily, Size: th.FontSize}
			w, h := text.MeasureLines(text.Wrap(e.Label, st, 200), st)
			el.Width, el.Height = w+8, h+4
		}
		name := e.ID
		if name == "" {
			name = e.From + "->" + e.To
		}
		g.SetEdge(e.From, e.To, el, name)
	}

	nodeSpacing := opts.NodeSpacing
	if nodeSpacing <= 0 {
		nodeSpacing = 50
	}
	rankSpacing := opts.RankSpacing
	if rankSpacing <= 0 {
		rankSpacing = 50
	}
	layoutErr := dagre.Layout(g, dagre.Options{
		Rankdir: rankdir(d.Direction),
		Nodesep: nodeSpacing,
		Ranksep: rankSpacing,
		Edgesep: 10,
		MarginX: 8,
		MarginY: 8,
	})
	if layoutErr != nil {
		return "", layoutErr
	}

	// 把布局好的几何读回图表模型。
	for _, n := range d.Nodes {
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
	if compound {
		for _, sg := range d.Subgraphs {
			if lbl, ok := g.Node(sg.ID).(*dagre.NodeLabel); ok && lbl != nil && lbl.Width > 0 && lbl.Height > 0 {
				sg.X = lbl.X - lbl.Width/2
				sg.Y = lbl.Y - lbl.Height/2
				sg.Width = lbl.Width
				sg.Height = lbl.Height
			}
		}
	}
	for _, e := range d.Edges {
		if _, ok := byID[e.From]; !ok {
			continue
		}
		if _, ok := byID[e.To]; !ok {
			continue
		}
		name := e.ID
		if name == "" {
			name = e.From + "->" + e.To
		}
		// 解析器没分配 id 时，命名边可能对不上；回退到
		// 匿名边，路由仍然能读出来。
		lbl, _ := g.Edge(e.From, e.To, name).(*dagre.EdgeLabel)
		if lbl == nil {
			if v, ok := g.Edge(e.From, e.To).(*dagre.EdgeLabel); ok {
				lbl = v
			}
		}
		if lbl == nil {
			continue
		}
		e.Points = make([]diagram.Point, 0, len(lbl.Points))
		for _, p := range lbl.Points {
			e.Points = append(e.Points, diagram.Point{X: p.X, Y: p.Y})
		}
		if len(e.Points) < 2 {
			// dagre 没返回路由时的保守回退（例如因解析器
			// 边 id 不匹配而被隐藏的边）。
			from, to := byID[e.From], byID[e.To]
			if from != nil && to != nil {
				e.Points = []diagram.Point{{X: from.X, Y: from.Y}, {X: to.X, Y: to.Y}}
			}
		}
		if e.Label != "" {
			if lbl.HasXY {
				e.LabelX, e.LabelY = lbl.X, lbl.Y
				e.HasLabelPos = true
			}
		}
	}

	clusters := clusterBounds(d)

	// 所有几何都围绕原点布局；按包围盒平移，
	// 让 SVG 从 0,0 开始并带上 Mermaid 的图表留白。
	minX, minY, maxX, maxY := diagramBounds(d, clusters)
	pad := opts.Padding
	if pad <= 0 {
		pad = 8
	}
	shiftX := -minX + pad
	shiftY := -minY + pad
	titleH := 0.0
	if strings.TrimSpace(d.Title) != "" {
		titleH = th.FontSize * 1.8
		shiftY += titleH
	}
	for _, n := range d.Nodes {
		n.X += shiftX
		n.Y += shiftY
	}
	for _, sg := range clusters {
		sg.X += shiftX
		sg.Y += shiftY
	}
	for _, e := range d.Edges {
		for i := range e.Points {
			e.Points[i].X += shiftX
			e.Points[i].Y += shiftY
		}
		e.LabelX += shiftX
		e.LabelY += shiftY
	}

	doc := render.NewDoc()
	doc.SetSize(maxX-minX+pad*2, maxY-minY+pad*2+titleH)
	doc.MinX, doc.MinY = 0, 0

	if d.Title != "" {
		doc.Text(doc.Width/2, titleH*0.8, d.Title, render.TextStyle{
			Family: th.FontFamily, Size: th.FontSize * 1.1, Bold: true,
			Color: th.NodeText, Anchor: "middle",
		}, "")
	}

	// 绘制顺序是刻意的：subgraph 盒子（背景），然后所有
	// 路由与标记，然后所有路由标签，然后 subgraph 标题，最后
	// 节点。后画的东西绝不能切到先画的文字。
	for _, sg := range d.Subgraphs {
		if cb, ok := clusters[sg.ID]; ok {
			drawClusterBox(doc, cb, th)
		}
	}
	for _, e := range d.Edges {
		clipEdge(e, byID)
	}
	for _, e := range d.Edges {
		drawEdgePath(doc, e, th)
	}
	for _, e := range d.Edges {
		if e.Style != "invisible" && e.Label != "" && len(e.Points) >= 2 {
			drawEdgeLabel(doc, e, e.Points, th)
		}
	}
	for _, sg := range d.Subgraphs {
		if cb, ok := clusters[sg.ID]; ok {
			drawClusterTitle(doc, cb, th)
		}
	}
	for _, n := range sortedNodes(d) {
		drawNode(doc, n, th)
	}
	return doc.String(), nil
}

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

func diagramBounds(d *diagram.Diagram, clusters map[string]*diagram.Subgraph) (minX, minY, maxX, maxY float64) {
	minX, minY = math.Inf(1), math.Inf(1)
	maxX, maxY = math.Inf(-1), math.Inf(-1)
	for _, n := range d.Nodes {
		minX = math.Min(minX, n.X-n.Width/2)
		maxX = math.Max(maxX, n.X+n.Width/2)
		minY = math.Min(minY, n.Y-n.Height/2)
		maxY = math.Max(maxY, n.Y+n.Height/2)
	}
	for _, e := range d.Edges {
		for _, p := range e.Points {
			minX = math.Min(minX, p.X)
			maxX = math.Max(maxX, p.X)
			minY = math.Min(minY, p.Y)
			maxY = math.Max(maxY, p.Y)
		}
	}
	for _, sg := range clusters {
		minX = math.Min(minX, sg.X)
		maxX = math.Max(maxX, sg.X+sg.Width)
		minY = math.Min(minY, sg.Y)
		maxY = math.Max(maxY, sg.Y+sg.Height)
	}
	if math.IsInf(minX, 1) {
		return 0, 0, 0, 0
	}
	return
}

// canUseCompound 报告每个 subgraph 是否都能作为 dagre 的 compound 节点：
// 它的 id 不能与真实节点冲突，其父链也必须是
// 无环的。Mermaid 容忍 subgraph 复用节点 id；遇到这类
// 图，我们退回布局后再计算 cluster 盒子的做法。
func canUseCompound(d *diagram.Diagram) bool {
	if len(d.Subgraphs) == 0 {
		return false
	}
	nodes := d.NodeMap()
	subs := make(map[string]bool, len(d.Subgraphs))
	parents := make(map[string]string, len(d.Subgraphs))
	for _, sg := range d.Subgraphs {
		if sg.ID == "" || nodes[sg.ID] != nil || subs[sg.ID] {
			return false
		}
		subs[sg.ID] = true
		parents[sg.ID] = sg.Parent
	}
	for _, sg := range d.Subgraphs {
		seen := map[string]bool{}
		for p := sg.Parent; p != ""; p = parents[p] {
			if !subs[p] || seen[p] {
				return false
			}
			seen[p] = true
		}
	}
	return true
}
