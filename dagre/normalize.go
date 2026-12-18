package dagre

import "github.com/xmengnet/go-mermaid/graph"

// 移植自 src/dagre/normalize.js（run/undo）。

// normalizeRun 把每条跨越多个 rank 的边拆成一条
// 哑节点（dummy node）链，使排序与定位可以像处理普通边
// 一样处理它。
func normalizeRun(g *graph.Graph) {
	graphLabelOf(g).Set("dummyChains", []string{})
	for _, e := range g.Edges() {
		normalizeEdge(g, e)
	}
}

func normalizeEdge(g *graph.Graph, e graph.EdgeRef) {
	v := e.V
	vRank := int(nodeLabelOf(g, v).Float("rank"))
	w := e.W
	wRank := int(nodeLabelOf(g, w).Float("rank"))
	edgeLabelAttrs := edgeLabel(g, v, w, e.Name)
	labelRank := int(edgeLabelAttrs.Float("labelRank"))
	if wRank == vRank+1 {
		return
	}
	g.RemoveEdge(v, w, e.Name)
	vRank++
	for i := 0; vRank < wRank; i, vRank = i+1, vRank+1 {
		edgeLabelAttrs.SetPoints("points", nil)
		attrs := Attributes{
			"width":     0.0,
			"height":    0.0,
			"edgeLabel": edgeLabelAttrs,
			"edgeObj":   e,
			"rank":      float64(vRank),
		}
		dummy := addDummyNode(g, "edge", attrs, "_d")
		if vRank == labelRank {
			attrs.Set("width", edgeLabelAttrs.Float("width"))
			attrs.Set("height", edgeLabelAttrs.Float("height"))
			attrs.Set("dummy", "edge-label")
			attrs.Set("labelpos", edgeLabelAttrs.Str("labelpos"))
		}
		g.SetEdge(v, dummy, Attributes{"weight": edgeLabelAttrs.Float("weight")}, e.Name)
		if i == 0 {
			raw := graphLabelOf(g).Strings("dummyChains")
			graphLabelOf(g).Set("dummyChains", append(raw, dummy))
		}
		v = dummy
	}
	g.SetEdge(v, w, Attributes{"weight": edgeLabelAttrs.Float("weight")}, e.Name)
}

// normalizeUndo 把哑节点链重新接回它们原本的边，
// 并把哑节点的坐标收集到 edge.points 中。
func normalizeUndo(g *graph.Graph) {
	for _, v := range graphLabelOf(g).Strings("dummyChains") {
		node := nodeLabelOf(g, v)
		origLabel, _ := node.Get("edgeLabel")
		edgeLabelAttrs, _ := origLabel.(Attributes)
		edgeObj, _ := node.Get("edgeObj")
		if e, ok := edgeObj.(graph.EdgeRef); ok {
			g.SetEdge(e.V, e.W, edgeLabelAttrs, e.Name)
		}
		for node.Has("dummy") {
			succs := g.Successors(v)
			w := ""
			if len(succs) > 0 {
				w = succs[0]
			}
			g.RemoveNode(v)
			edgeLabelAttrs.AppendPoint("points", Point{X: node.Float("x"), Y: node.Float("y")})
			if node.Str("dummy") == "edge-label" {
				edgeLabelAttrs.Set("x", node.Float("x"))
				edgeLabelAttrs.Set("y", node.Float("y"))
				edgeLabelAttrs.Set("width", node.Float("width"))
				edgeLabelAttrs.Set("height", node.Float("height"))
			}
			v = w
			if w == "" {
				break
			}
			node = nodeLabelOf(g, v)
		}
	}
}
