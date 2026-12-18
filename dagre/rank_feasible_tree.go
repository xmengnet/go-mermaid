package dagre

import (
	"github.com/xmengnet/go-mermaid/graph"
)

// 移植自 src/dagre/rank/feasible-tree.js。

// feasibleTree 构造图的紧生成树（tight spanning tree），并平移
// 节点 rank，直到每个节点都由紧边连接。
func feasibleTree(g *graph.Graph) *graph.Graph {
	t := graph.NewWithOptions(graph.Options{Directed: false})
	nodes := g.Nodes()
	if len(nodes) == 0 {
		return t
	}
	start := nodes[0]
	size := g.NodeCount()
	t.SetNode(start, Attributes{})
	for iter := 0; ; iter++ {
		tight := tightTree(t, g)
		if tight >= size {
			break
		}
		// 上游循环会收敛，但也要防止病态
		// 图让树停在未完成状态或永远循环。
		if iter > 1000 {
			break
		}
		edge := findMinSlackEdge(t, g)
		if edge == nil {
			break
		}
		delta := slack(g, *edge)
		if !t.HasNode(edge.V) {
			delta = -delta
		}
		shiftRanks(t, g, delta)
	}
	return t
}

// tightTree 扩展紧树，返回它能到达的节点数。
func tightTree(t, g *graph.Graph) int {
	var dfs func(v string)
	dfs = func(v string) {
		for _, e := range g.NodeEdges(v) {
			// w 是边的另一个端点（上游：`w = v === e.v ? e.w : e.v`）。
			w := e.V
			if e.V == v {
				w = e.W
			}
			if !t.HasNode(w) && slack(g, e) == 0 {
				t.SetNode(w, Attributes{})
				t.SetEdge(v, w, Attributes{})
				dfs(w)
			}
		}
	}
	for _, v := range t.Nodes() {
		dfs(v)
	}
	return t.NodeCount()
}

// findMinSlackEdge 返回 slack（松弛量）最小的交叉边。
func findMinSlackEdge(t, g *graph.Graph) *graph.EdgeRef {
	var best *graph.EdgeRef
	bestSlack := 0.0
	for _, e := range g.Edges() {
		if t.HasNode(e.V) == t.HasNode(e.W) {
			continue
		}
		if s := slack(g, e); best == nil || s < bestSlack {
			edge := e
			best = &edge
			bestSlack = s
		}
	}
	return best
}

// shiftRanks 将树中的每个节点平移 delta。
func shiftRanks(t, g *graph.Graph, delta float64) {
	for _, v := range t.Nodes() {
		label := nodeLabelOf(g, v)
		label.Set("rank", label.Float("rank")+delta)
	}
}
