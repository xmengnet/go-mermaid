package dagre

import "github.com/xmengnet/go-mermaid/graph"

// 移植自 src/dagre/order/barycenter.js。

// barycenterEntry 是上游的 {v, barycenter?, weight?} 对象。hasBarycenter
// 扮演「该属性已定义」的角色。
type barycenterEntry struct {
	v             string
	barycenter    float64
	hasBarycenter bool
	weight        float64
}

// barycenter 计算每个可移动节点的所有前驱的加权平均
// order（重心）。
func barycenter(g *graph.Graph, movable []string) []*barycenterEntry {
	entries := make([]*barycenterEntry, 0, len(movable))
	for _, v := range movable {
		inV := g.InEdges(v)
		if len(inV) == 0 {
			entries = append(entries, &barycenterEntry{v: v})
			continue
		}
		sum := 0.0
		weight := 0.0
		for _, e := range inV {
			edgeWeight := edgeLabel(g, e.V, e.W, e.Name).Float("weight")
			nodeU := nodeLabelOf(g, e.V)
			sum += edgeWeight * nodeU.Float("order")
			weight += edgeWeight
		}
		entries = append(entries, &barycenterEntry{
			v:             v,
			barycenter:    sum / weight,
			hasBarycenter: true,
			weight:        weight,
		})
	}
	return entries
}
