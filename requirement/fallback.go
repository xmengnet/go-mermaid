package requirement

import (
	"math"

	"github.com/xmengnet/go-mermaid/dagre"
	"github.com/xmengnet/go-mermaid/graph"
)

// layoutRun 调用 dagre，并把 panic 转成错误：布局引擎在
// 退化输入上抛异常时，渲染器仍然能降级画图。
func layoutRun(g *graph.Graph, opts dagre.Options) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = errLayoutFallback
		}
	}()
	return dagre.Layout(g, opts)
}

// errLayoutFallback 表示 dagre 无法完成布局，改用了简单的
// 分层降级布局。
var errLayoutFallback = errorString("dagre layout unavailable")

type errorString string

func (e errorString) Error() string { return string(e) }

// fallbackLayout 按图的最长路径分层把节点放到网格上。
// 只在 dagre 报错或返回重叠布局时使用，这样图表仍然能画出来，
// 而不是整次渲染失败。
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

	mainOffset := 0.0
	for _, layer := range byRank {
		cross := 0.0
		layerDepth := 0.0
		for _, v := range layer {
			lbl, ok := g.Node(v).(*dagre.NodeLabel)
			if !ok || lbl == nil {
				continue
			}
			w, h := lbl.Width, lbl.Height
			if w <= 0 {
				w = 80
			}
			if h <= 0 {
				h = 40
			}
			if horizontal {
				lbl.X, lbl.Y = mainOffset+h/2, cross+w/2
				cross += w + nodeSep
				layerDepth = math.Max(layerDepth, h)
			} else {
				lbl.X, lbl.Y = cross+w/2, mainOffset+h/2
				cross += w + nodeSep
				layerDepth = math.Max(layerDepth, h)
			}
		}
		mainOffset += layerDepth + rankSep
	}

	// 节点中心之间的直线路由。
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
		if e.V == e.W {
			loop := selfLoopPoints(from)
			pts := make([]dagre.Point, 0, len(loop))
			for _, p := range loop {
				pts = append(pts, dagre.Point{X: p.x, Y: p.y})
			}
			lbl.Points = pts
			continue
		}
		lbl.Points = []dagre.Point{{X: from.X, Y: from.Y}, {X: to.X, Y: to.Y}}
		lbl.X = (from.X + to.X) / 2
		lbl.Y = (from.Y + to.Y) / 2
		lbl.HasXY = true
	}
}
