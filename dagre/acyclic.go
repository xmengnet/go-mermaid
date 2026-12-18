package dagre

import "github.com/xmengnet/go-mermaid/graph"

// 移植自 src/dagre/acyclic.js（run/undo）。

// acyclicRun 通过逆转一个反馈弧集（feedback arc set，FAS）把图变为无环图。
// 算法由 graph label 上的 "acyclicer" 属性决定（"greedy" 选用 greedyFAS，
// 其他任何取值都使用深度优先搜索）。
func acyclicRun(g *graph.Graph) {
	var fas []graph.EdgeRef
	if graphLabelOf(g).Str("acyclicer") == "greedy" {
		fas = greedyFAS(g, func(e graph.EdgeRef) float64 {
			return edgeLabel(g, e.V, e.W, e.Name).Float("weight")
		})
	} else {
		fas = dfsFAS(g)
	}
	for _, e := range fas {
		label := edgeLabel(g, e.V, e.W, e.Name)
		g.RemoveEdge(e.V, e.W, e.Name)
		label.Set("forwardName", e.Name)
		label.Set("reversed", true)
		g.SetEdge(e.W, e.V, label, uniqueID("rev"))
	}
}

// dfsFAS 用深度优先搜索找出一个反馈弧集（FAS）。
func dfsFAS(g *graph.Graph) []graph.EdgeRef {
	var fas []graph.EdgeRef
	onStack := map[string]bool{}
	visited := map[string]bool{}
	var dfs func(v string)
	dfs = func(v string) {
		if visited[v] {
			return
		}
		visited[v] = true
		onStack[v] = true
		for _, e := range g.OutEdges(v) {
			if onStack[e.W] {
				fas = append(fas, e)
			} else {
				dfs(e.W)
			}
		}
		delete(onStack, v)
	}
	for _, v := range g.Nodes() {
		dfs(v)
	}
	return fas
}

// acyclicUndo 还原 acyclicRun 逆转过的边。
func acyclicUndo(g *graph.Graph) {
	for _, e := range g.Edges() {
		label := edgeLabel(g, e.V, e.W, e.Name)
		if !label.Bool("reversed") {
			continue
		}
		g.RemoveEdge(e.V, e.W, e.Name)
		forwardName := label.Str("forwardName")
		label.Delete("reversed")
		label.Delete("forwardName")
		g.SetEdge(e.W, e.V, label, forwardName)
	}
}

// graphLabelOf 把图标签作为 Attributes 返回（未设置时返回空值）。
func graphLabelOf(g *graph.Graph) Attributes {
	if attrs, ok := g.Graph().(Attributes); ok && attrs != nil {
		return attrs
	}
	return Attributes{}
}
