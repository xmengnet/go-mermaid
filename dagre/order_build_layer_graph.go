package dagre

import "github.com/xmengnet/go-mermaid/graph"

// 移植自 src/dagre/order/build-layer-graph.js。

// buildLayerGraph 构造给定 rank 的子图（以及跨越该 rank
// 的子图），其所有边都指向该层的节点，使 sortSubgraph
// 能够对它排序。
func buildLayerGraph(g *graph.Graph, rank int, relationship string) *graph.Graph {
	root := createRootNode(g)
	result := graph.NewWithOptions(graph.Options{Directed: true, Compound: true})
	result.SetGraph(Attributes{"root": root})
	result.SetDefaultNodeLabel(func(v string) any { return g.Node(v) })

	for _, v := range g.Nodes() {
		node := nodeLabelOf(g, v)
		parent := g.Parent(v)
		nodeRank := node.Float("rank")
		spans := node.Has("minRank") && node.Float("minRank") <= float64(rank) && float64(rank) <= node.Float("maxRank")
		if nodeRank != float64(rank) && !spans {
			continue
		}
		result.SetNode(v)
		if parent == "" {
			result.SetParent(v, root)
		} else {
			result.SetParent(v, parent)
		}
		var neighborEdges []graph.EdgeRef
		if relationship == "inEdges" {
			neighborEdges = g.InEdges(v)
		} else {
			neighborEdges = g.OutEdges(v)
		}
		for _, e := range neighborEdges {
			u := e.W
			if e.V != v {
				u = e.V
			}
			weight := 0.0
			if existing, ok := result.Edge(u, v).(Attributes); ok && existing != nil {
				weight = existing.Float("weight")
			}
			result.SetEdge(u, v, Attributes{"weight": edgeLabel(g, e.V, e.W, e.Name).Float("weight") + weight})
		}
		if node.Has("minRank") {
			left, right := "", ""
			if lefts, ok := node.Get("borderLeft"); ok {
				if m, ok := lefts.(map[int]string); ok {
					left = m[rank]
				}
			}
			if rights, ok := node.Get("borderRight"); ok {
				if m, ok := rights.(map[int]string); ok {
					right = m[rank]
				}
			}
			result.SetNode(v, Attributes{"borderLeft": left, "borderRight": right})
		}
	}
	return result
}

// createRootNode 返回一个未被 g 使用的全新 "_rootN" id。
func createRootNode(g *graph.Graph) string {
	var v string
	for {
		v = uniqueID("_root")
		if !g.HasNode(v) {
			break
		}
	}
	return v
}
