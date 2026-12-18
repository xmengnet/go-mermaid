package dagre

import (
	"math"

	"github.com/xmengnet/go-mermaid/graph"
)

// 移植自 src/dagre/rank/util.js。

// longestPath 为每个节点分配其到汇点（sink）的最长路径的 rank。
func longestPath(g *graph.Graph) {
	visited := map[string]bool{}
	var dfs func(v string) float64
	dfs = func(v string) float64 {
		label := nodeLabelOf(g, v)
		if visited[v] {
			return label.Float("rank")
		}
		visited[v] = true
		rank := math.Inf(1)
		for _, e := range g.OutEdges(v) {
			candidate := dfs(e.W) - edgeLabel(g, e.V, e.W, e.Name).Float("minlen")
			if candidate < rank {
				rank = candidate
			}
		}
		if math.IsInf(rank, 1) {
			rank = 0
		}
		label.Set("rank", rank)
		return rank
	}
	for _, v := range g.Sources() {
		dfs(v)
	}
}

// slack 返回一条边距离成为紧边还有多远。
func slack(g *graph.Graph, e graph.EdgeRef) float64 {
	return nodeLabelOf(g, e.W).Float("rank") - nodeLabelOf(g, e.V).Float("rank") - edgeLabel(g, e.V, e.W, e.Name).Float("minlen")
}
