package dagre

import "github.com/xmengnet/go-mermaid/graph"

// 移植自 src/dagre/rank/index.js。

// rank 使用配置的排名算法为每个节点分配 rank。
func rank(g *graph.Graph) {
	switch graphLabelOf(g).Str("ranker") {
	case "tight-tree":
		tightTreeRanker(g)
	case "longest-path":
		longestPathRanker(g)
	default:
		// network-simplex 以及其他未知值
		networkSimplexRanker(g)
	}
}

func longestPathRanker(g *graph.Graph) { longestPath(g) }

func tightTreeRanker(g *graph.Graph) {
	longestPath(g)
	feasibleTree(g)
}

func networkSimplexRanker(g *graph.Graph) { networkSimplex(g) }
