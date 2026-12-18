package dagre

import "github.com/xmengnet/go-mermaid/graph"

// 移植自 src/dagre/position/index.js。

// position 先为每个节点分配 y 坐标（基于 rank），再分配
// x 坐标（Brandes-Köpf），两者都写入节点标签。
func position(g *graph.Graph) {
	simple := asNonCompoundGraph(g)
	positionY(simple)
	for v, x := range positionX(simple) {
		nodeLabelOf(simple, v).Set("x", x)
	}
}

// positionY 根据每个节点的 rank 分配 y 坐标。
func positionY(g *graph.Graph) {
	layering := buildLayerMatrix(g)
	rankSep := graphLabelOf(g).Float("ranksep")
	prevY := 0.0
	for _, layer := range layering {
		maxHeight := 0.0
		forEachLayerNode(layer, func(v string, _ int) {
			if h := nodeLabelOf(g, v).Float("height"); h > maxHeight {
				maxHeight = h
			}
		})
		forEachLayerNode(layer, func(v string, _ int) {
			nodeLabelOf(g, v).Set("y", prevY+maxHeight/2)
		})
		prevY += maxHeight + rankSep
	}
}
