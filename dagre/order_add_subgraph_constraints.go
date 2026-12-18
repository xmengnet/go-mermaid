package dagre

import (
	"math"
	"sort"

	"github.com/xmengnet/go-mermaid/graph"
)

// 移植自 src/dagre/order/add-subgraph-constraints.js。

// addSubgraphConstraints 记录同一父节点下各子图之间的
// 排序约束，使这些约束在把子图的子节点展平进
// 父层之后仍然保留。
func addSubgraphConstraints(g, cg *graph.Graph, vs []string) {
	prev := map[string]string{}
	rootPrev := ""
	for _, v := range vs {
		child := g.Parent(v)
		for child != "" {
			parent := g.Parent(child)
			var prevChild string
			if parent != "" {
				prevChild = prev[parent]
				prev[parent] = child
			} else {
				prevChild = rootPrev
				rootPrev = child
			}
			if prevChild != "" && prevChild != child {
				cg.SetEdge(prevChild, child, nil)
				break
			}
			child = parent
		}
	}

	var dfs func(v string) float64
	dfs = func(v string) float64 {
		var children []string
		if v != "" {
			children = g.Children(v)
		} else {
			children = g.Children()
		}
		if len(children) == 0 {
			return nodeLabelOf(g, v).Float("order")
		}
		min := math.Inf(1)
		type subgraphOrder struct {
			v     string
			order float64
		}
		var subgraphs []subgraphOrder
		for _, child := range children {
			childMin := dfs(child)
			if len(g.Children(child)) > 0 {
				subgraphs = append(subgraphs, subgraphOrder{v: child, order: childMin})
			}
			if childMin < min {
				min = childMin
			}
		}
		sort.SliceStable(subgraphs, func(i, j int) bool { return subgraphs[i].order < subgraphs[j].order })
		if len(subgraphs) > 1 {
			for i := 1; i < len(subgraphs); i++ {
				cg.SetEdge(subgraphs[i-1].v, subgraphs[i].v, nil)
			}
		}
		return min
	}
	dfs("")
}
