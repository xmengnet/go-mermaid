package dagre

import (
	"sort"

	"github.com/xmengnet/go-mermaid/graph"
)

// 移植自 src/dagre/order/cross-count.js。

// crossCount 统计一个分层（layering）中的边交叉数。
func crossCount(g *graph.Graph, layering [][]string) int {
	cc := 0
	for i := 1; i < len(layering); i++ {
		cc += twoLayerCrossCount(g, layering[i-1], layering[i])
	}
	return cc
}

// twoLayerCrossCount 统计一对层之间的交叉数，使用上游的
// 累加器树技巧（Fenwick 树式加权计数）。
func twoLayerCrossCount(g *graph.Graph, northLayer, southLayer []string) int {
	southPos := make(map[string]int, len(southLayer))
	for i, v := range southLayer {
		if v == "" {
			continue
		}
		southPos[v] = i
	}

	type entry struct {
		pos    int
		weight float64
	}
	var southEntries []entry
	for _, v := range northLayer {
		if v == "" {
			continue
		}
		var entries []entry
		for _, e := range g.OutEdges(v) {
			pos, ok := southPos[e.W]
			if !ok {
				// 上游会压入 pos === undefined；对于归一化后的图这
				// 不会发生（每条边只跨一个 rank），因此直接跳过，
				// 而不是用 NaN 污染计数。
				continue
			}
			entries = append(entries, entry{pos: pos, weight: edgeLabel(g, e.V, e.W, e.Name).Float("weight")})
		}
		sort.SliceStable(entries, func(i, j int) bool { return entries[i].pos < entries[j].pos })
		southEntries = append(southEntries, entries...)
	}

	firstIndex := 1
	for firstIndex < len(southLayer) {
		firstIndex <<= 1
	}
	treeSize := 2*firstIndex - 1
	firstIndex--
	tree := make([]float64, treeSize)
	cc := 0.0
	for _, e := range southEntries {
		index := e.pos + firstIndex
		if index < 0 || index >= len(tree) {
			continue
		}
		tree[index] += e.weight
		weightSum := 0.0
		for index > 0 {
			if index%2 == 1 {
				weightSum += tree[index+1]
			}
			index = (index - 1) >> 1
			tree[index] += e.weight
		}
		cc += e.weight * weightSum
	}
	return int(cc)
}
