package dagre

import (
	"errors"
	"math"
	"strings"

	"github.com/xmengnet/go-mermaid/graph"
)

// errNilGraph 是 Layout/LayoutSize 在图参数为 nil 时返回的错误。
var errNilGraph = errors.New("dagre: nil graph")

// 移植自 src/dagre/layout.js。

// Layout 对 g 运行 dagre 布局，并把结果写回 g 持有的节点标签与边标签
// （支持哪些标签类型见包注释）。若图标签可写，它还会收到布局尺寸；
// 无论图标签是否可写，LayoutSize 都会返回该尺寸。
func Layout(g *graph.Graph, opts Options) error {
	_, _, err := LayoutSize(g, opts)
	return err
}

// LayoutSize 相当于 Layout 再加上最终的绘图尺寸（即 dagre 的
// graph().width/height，其中包含配置的边距）。
func LayoutSize(g *graph.Graph, opts Options) (width, height float64, err error) {
	if g == nil {
		return 0, 0, errNilGraph
	}
	timing := notime
	if opts.DebugTiming {
		timing = timeIt
	}
	var layoutGraph *graph.Graph
	var buildErr error
	timing("layout", func() {
		timing("  buildLayoutGraph", func() {
			layoutGraph, buildErr = buildLayoutGraph(g, opts)
		})
		if buildErr != nil {
			return
		}
		timing("  runLayout", func() { runLayout(layoutGraph, timing) })
		timing("  updateInputGraph", func() { updateInputGraph(g, layoutGraph) })
	})
	if buildErr != nil {
		return 0, 0, buildErr
	}
	return graphLabelOf(layoutGraph).Float("width"), graphLabelOf(layoutGraph).Float("height"), nil
}

// runLayout 按上游的顺序执行布局流水线。
func runLayout(g *graph.Graph, timing func(string, func())) {
	timing("    makeSpaceForEdgeLabels", func() { makeSpaceForEdgeLabels(g) })
	timing("    removeSelfEdges", func() { removeSelfEdges(g) })
	timing("    acyclic", func() { acyclicRun(g) })
	timing("    nestingGraph.run", func() { nestingGraphRun(g) })
	timing("    rank", func() { rank(asNonCompoundGraph(g)) })
	timing("    injectEdgeLabelProxies", func() { injectEdgeLabelProxies(g) })
	timing("    removeEmptyRanks", func() { removeEmptyRanks(g) })
	timing("    nestingGraph.cleanup", func() { nestingGraphCleanup(g) })
	timing("    normalizeRanks", func() { normalizeRanks(g) })
	timing("    assignRankMinMax", func() { assignRankMinMax(g) })
	timing("    removeEdgeLabelProxies", func() { removeEdgeLabelProxies(g) })
	timing("    normalize.run", func() { normalizeRun(g) })
	timing("    parentDummyChains", func() { parentDummyChains(g) })
	timing("    addBorderSegments", func() { addBorderSegments(g) })
	timing("    order", func() { order(g) })
	timing("    insertSelfEdges", func() { insertSelfEdges(g) })
	timing("    adjustCoordinateSystem", func() { coordinateSystemAdjust(g) })
	timing("    position", func() { position(g) })
	timing("    positionSelfEdges", func() { positionSelfEdges(g) })
	timing("    removeBorderNodes", func() { removeBorderNodes(g) })
	timing("    normalize.undo", func() { normalizeUndo(g) })
	timing("    fixupEdgeLabelCoords", func() { fixupEdgeLabelCoords(g) })
	timing("    undoCoordinateSystem", func() { coordinateSystemUndo(g) })
	timing("    translateGraph", func() { translateGraph(g) })
	timing("    assignNodeIntersects", func() { assignNodeIntersects(g) })
	timing("    reversePoints", func() { reversePointsForReversedEdges(g) })
	timing("    acyclic.undo", func() { acyclicUndo(g) })
}

// updateInputGraph 把布局图（layout graph）中的坐标回写到调用方的标签里，
// 与上游的 updateInputGraph 相同。
func updateInputGraph(inputGraph, layoutGraph *graph.Graph) {
	for _, v := range inputGraph.Nodes() {
		inputLabel := inputGraph.Node(v)
		if inputLabel == nil {
			continue
		}
		layoutLabel := nodeLabelOf(layoutGraph, v)
		applyNodeResult(inputLabel, layoutLabel, len(layoutGraph.Children(v)) > 0)
	}
	for _, e := range inputGraph.Edges() {
		inputLabel := inputGraph.Edge(e.V, e.W, e.Name)
		if inputLabel == nil {
			continue
		}
		layoutEdge, ok := layoutGraph.Edge(e.V, e.W, e.Name).(Attributes)
		if !ok {
			// 在 acyclicUndo 运行之前，被逆转的边是以相反方向存储的；
			// 上游在这里会崩溃，我们则直接跳过。
			continue
		}
		applyEdgeResult(inputLabel, layoutEdge)
	}
	label := graphLabelOf(layoutGraph)
	writeGraphResult(inputGraph.Graph(), label.Float("width"), label.Float("height"))
}

// buildLayoutGraph 把调用方的图转换成 dagre 所用的 multigraph（多重图）/
// compound graph（复合图），并套用 dagre 的默认值。
func buildLayoutGraph(inputGraph *graph.Graph, opts Options) (*graph.Graph, error) {
	g := graph.NewWithOptions(graph.Options{Directed: true, Multigraph: true, Compound: true})

	inputLabel, err := canonicalize(inputGraph.Graph())
	if err != nil {
		return nil, err
	}

	// _.merge({}, graphDefaults, selectNumberAttrs(graph, graphNumAttrs), _.pick(graph, graphAttrs))
	label := Attributes{
		"ranksep": 50.0,
		"edgesep": 20.0,
		"nodesep": 50.0,
		"rankdir": "tb",
	}
	for _, key := range []string{"nodesep", "edgesep", "ranksep", "marginx", "marginy"} {
		if v, ok := inputLabel.Get(key); ok {
			label.Set(key, number(v))
		}
	}
	for _, key := range []string{"acyclicer", "ranker", "rankdir", "align"} {
		if inputLabel.Has(key) {
			label.Set(key, inputLabel.Str(key))
		}
	}
	// 优先级为：Options 高于图标签，图标签高于 dagre 默认值。
	if opts.Rankdir != "" {
		label.Set("rankdir", opts.Rankdir)
	}
	if opts.Nodesep != 0 {
		label.Set("nodesep", opts.Nodesep)
	}
	if opts.Ranksep != 0 {
		label.Set("ranksep", opts.Ranksep)
	}
	if opts.Edgesep != 0 {
		label.Set("edgesep", opts.Edgesep)
	}
	if opts.MarginX != 0 {
		label.Set("marginx", opts.MarginX)
	}
	if opts.MarginY != 0 {
		label.Set("marginy", opts.MarginY)
	}
	if opts.Ranker != "" {
		label.Set("ranker", opts.Ranker)
	}
	if opts.Acyclicer != "" {
		label.Set("acyclicer", opts.Acyclicer)
	}
	if opts.Align != "" {
		label.Set("align", opts.Align)
	}
	g.SetGraph(label)

	for _, v := range inputGraph.Nodes() {
		node, err := canonicalize(inputGraph.Node(v))
		if err != nil {
			return nil, err
		}
		// _.defaults(selectNumberAttrs(node, nodeNumAttrs), nodeDefaults)
		attrs := Attributes{"width": 0.0, "height": 0.0}
		for key, value := range selectNumberAttrs(node, []string{"width", "height"}) {
			attrs.Set(key, value)
		}
		g.SetNode(v, attrs)
		if parent := inputGraph.Parent(v); parent != "" {
			g.SetParent(v, parent)
		}
	}

	for _, e := range inputGraph.Edges() {
		edge, err := canonicalize(inputGraph.Edge(e.V, e.W, e.Name))
		if err != nil {
			return nil, err
		}
		// _.merge({}, edgeDefaults, selectNumberAttrs(edge, edgeNumAttrs), _.pick(edge, edgeAttrs))
		attrs := Attributes{
			"minlen":      1.0,
			"weight":      1.0,
			"width":       0.0,
			"height":      0.0,
			"labeloffset": 10.0,
			"labelpos":    "r",
		}
		for key, value := range selectNumberAttrs(edge, []string{"minlen", "weight", "width", "height", "labeloffset"}) {
			attrs.Set(key, value)
		}
		if edge.Has("labelpos") {
			attrs.Set("labelpos", edge.Str("labelpos"))
		}
		g.SetEdge(e.V, e.W, attrs, e.Name)
	}
	return g, nil
}

// makeSpaceForEdgeLabels 把 minlen 与 rank 间距都加倍，
// 为边标签留出空间。
func makeSpaceForEdgeLabels(g *graph.Graph) {
	graphLabel := graphLabelOf(g)
	graphLabel.Set("ranksep", graphLabel.Float("ranksep")/2)
	for _, e := range g.Edges() {
		edge := edgeLabel(g, e.V, e.W, e.Name)
		edge.Set("minlen", edge.Float("minlen")*2)
		if strings.ToLower(edge.Str("labelpos")) != "c" {
			// 上游在这里对 rankdir 做大小写敏感的比较，这就是为什么 'tb'
			// （dagre 的默认值）与 'TB' 在带标签的边上表现不同。
			// 此处保持原样。
			if graphLabel.Str("rankdir") == "TB" || graphLabel.Str("rankdir") == "BT" {
				edge.Set("width", edge.Float("width")+edge.Float("labeloffset"))
			} else {
				edge.Set("height", edge.Float("height")+edge.Float("labeloffset"))
			}
		}
	}
}

// injectEdgeLabelProxies 会在每条带标签的边的中间 rank（层）插入一个
// 代理节点，这样 ranking 阶段就会把标签尺寸计算在内。
func injectEdgeLabelProxies(g *graph.Graph) {
	for _, e := range g.Edges() {
		edge := edgeLabel(g, e.V, e.W, e.Name)
		if edge.Float("width") != 0 && edge.Float("height") != 0 {
			v := nodeLabelOf(g, e.V)
			w := nodeLabelOf(g, e.W)
			label := Attributes{
				"rank": (w.Float("rank")-v.Float("rank"))/2 + v.Float("rank"),
				"e":    e,
			}
			addDummyNode(g, "edge-proxy", label, "_ep")
		}
	}
}

// assignRankMinMax 记录每个子图占据的 rank（层）区间。
func assignRankMinMax(g *graph.Graph) {
	maxRankValue := 0.0
	for _, v := range g.Nodes() {
		node := nodeLabelOf(g, v)
		if node.Has("borderTop") {
			node.Set("minRank", nodeLabelOf(g, node.Str("borderTop")).Float("rank"))
			node.Set("maxRank", nodeLabelOf(g, node.Str("borderBottom")).Float("rank"))
			if node.Float("maxRank") > maxRankValue {
				maxRankValue = node.Float("maxRank")
			}
		}
	}
	graphLabelOf(g).Set("maxRank", maxRankValue)
}

// removeEdgeLabelProxies 把代理节点所在的 rank 作为 labelRank 挪到边上。
func removeEdgeLabelProxies(g *graph.Graph) {
	for _, v := range g.Nodes() {
		node := nodeLabelOf(g, v)
		if node.Str("dummy") == "edge-proxy" {
			if e, ok := node.Get("e"); ok {
				if edgeObj, ok := e.(graph.EdgeRef); ok {
					edgeLabel(g, edgeObj.V, edgeObj.W, edgeObj.Name).Set("labelRank", node.Float("rank"))
				}
			}
			g.RemoveNode(v)
		}
	}
}

// translateGraph 整体平移，使绘图从边距处开始。
func translateGraph(g *graph.Graph) {
	minX := math.Inf(1)
	maxX := 0.0
	minY := math.Inf(1)
	maxY := 0.0
	graphLabel := graphLabelOf(g)
	marginX := graphLabel.Float("marginx")
	marginY := graphLabel.Float("marginy")

	getExtremes := func(attrs Attributes) {
		x := attrs.Float("x")
		y := attrs.Float("y")
		w := attrs.Float("width")
		h := attrs.Float("height")
		if x-w/2 < minX {
			minX = x - w/2
		}
		if x+w/2 > maxX {
			maxX = x + w/2
		}
		if y-h/2 < minY {
			minY = y - h/2
		}
		if y+h/2 > maxY {
			maxY = y + h/2
		}
	}
	for _, v := range g.Nodes() {
		getExtremes(nodeLabelOf(g, v))
	}
	for _, e := range g.Edges() {
		edge := edgeLabel(g, e.V, e.W, e.Name)
		if edge.Has("x") {
			getExtremes(edge)
		}
	}

	minX -= marginX
	minY -= marginY

	for _, v := range g.Nodes() {
		node := nodeLabelOf(g, v)
		node.Set("x", node.Float("x")-minX)
		node.Set("y", node.Float("y")-minY)
	}
	for _, e := range g.Edges() {
		edge := edgeLabel(g, e.V, e.W, e.Name)
		points := edge.Points("points")
		for i := range points {
			points[i].X -= minX
			points[i].Y -= minY
		}
		edge.SetPoints("points", points)
		if edge.Has("x") {
			edge.Set("x", edge.Float("x")-minX)
		}
		if edge.Has("y") {
			edge.Set("y", edge.Float("y")-minY)
		}
	}
	graphLabel.Set("width", maxX-minX+marginX)
	graphLabel.Set("height", maxY-minY+marginY)
}

// assignNodeIntersects 把每条边的首尾点移到其两端节点的
// 边框上。
func assignNodeIntersects(g *graph.Graph) {
	for _, e := range g.Edges() {
		edge := edgeLabel(g, e.V, e.W, e.Name)
		nodeV := nodeLabelOf(g, e.V)
		nodeW := nodeLabelOf(g, e.W)
		points := edge.Points("points")
		var p1, p2 Point
		if len(points) == 0 {
			points = []Point{}
			p1 = Point{X: nodeW.Float("x"), Y: nodeW.Float("y")}
			p2 = Point{X: nodeV.Float("x"), Y: nodeV.Float("y")}
		} else {
			p1 = points[0]
			p2 = points[len(points)-1]
		}
		points = append([]Point{intersectRect(nodeV, p1)}, points...)
		points = append(points, intersectRect(nodeW, p2))
		edge.SetPoints("points", points)
	}
}

// fixupEdgeLabelCoords 把标签偏移量应用到边标签上。
func fixupEdgeLabelCoords(g *graph.Graph) {
	for _, e := range g.Edges() {
		edge := edgeLabel(g, e.V, e.W, e.Name)
		if !edge.Has("x") {
			continue
		}
		labelpos := edge.Str("labelpos")
		if labelpos == "l" || labelpos == "r" {
			edge.Set("width", edge.Float("width")-edge.Float("labeloffset"))
		}
		switch labelpos {
		case "l":
			edge.Set("x", edge.Float("x")-edge.Float("width")/2-edge.Float("labeloffset"))
		case "r":
			edge.Set("x", edge.Float("x")+edge.Float("width")/2+edge.Float("labeloffset"))
		}
	}
}

// reversePointsForReversedEdges 恢复被 acyclicRun 逆转过的边的
// 点的顺序。
func reversePointsForReversedEdges(g *graph.Graph) {
	for _, e := range g.Edges() {
		edge := edgeLabel(g, e.V, e.W, e.Name)
		if edge.Bool("reversed") {
			points := edge.Points("points")
			for i, j := 0, len(points)-1; i < j; i, j = i+1, j-1 {
				points[i], points[j] = points[j], points[i]
			}
			edge.SetPoints("points", points)
		}
	}
}

// removeBorderNodes 把每个子图收缩到它的边界节点上，并移除
// 边界 dummy node。
func removeBorderNodes(g *graph.Graph) {
	for _, v := range g.Nodes() {
		if len(g.Children(v)) == 0 {
			continue
		}
		node := nodeLabelOf(g, v)
		t := nodeLabelOf(g, node.Str("borderTop"))
		b := nodeLabelOf(g, node.Str("borderBottom"))
		l := nodeLabelOf(g, lastBorderNode(node, "borderLeft"))
		r := nodeLabelOf(g, lastBorderNode(node, "borderRight"))
		node.Set("width", math.Abs(r.Float("x")-l.Float("x")))
		node.Set("height", math.Abs(b.Float("y")-t.Float("y")))
		node.Set("x", l.Float("x")+node.Float("width")/2)
		node.Set("y", t.Float("y")+node.Float("height")/2)
	}
	for _, v := range g.Nodes() {
		if nodeLabelOf(g, v).Str("dummy") == "border" {
			g.RemoveNode(v)
		}
	}
}

// lastBorderNode 返回 rank（层）最高的边界节点。
func lastBorderNode(node Attributes, prop string) string {
	raw, ok := node.Get(prop)
	if !ok {
		return ""
	}
	byRank, ok := raw.(map[int]string)
	if !ok {
		return ""
	}
	last := ""
	lastRank := 0
	first := true
	for rank, v := range byRank {
		if first || rank > lastRank {
			last = v
			lastRank = rank
			first = false
		}
	}
	return last
}

// selfEdge 是 removeSelfEdges 暂存在节点标签上的记录。
type selfEdge struct {
	e     graph.EdgeRef
	label Attributes
}

// removeSelfEdges 把自环从图中取出并记在对应的节点上，
// 以便 insertSelfEdges 把它们作为 dummy node 重新插入。
func removeSelfEdges(g *graph.Graph) {
	for _, e := range g.Edges() {
		if e.V != e.W {
			continue
		}
		node := nodeLabelOf(g, e.V)
		var edges []selfEdge
		if raw, ok := node.Get("selfEdges"); ok {
			if existing, ok := raw.([]selfEdge); ok {
				edges = existing
			}
		}
		edges = append(edges, selfEdge{e: e, label: edgeLabel(g, e.V, e.W, e.Name)})
		node.Set("selfEdges", edges)
		g.RemoveEdge(e.V, e.W, e.Name)
	}
}

// insertSelfEdges 把自环作为 dummy node 重新插入，并让它们排在其
// 节点旁边。
func insertSelfEdges(g *graph.Graph) {
	layers := buildLayerMatrix(g)
	for _, layer := range layers {
		orderShift := 0
		forEachLayerNode(layer, func(v string, i int) {
			node := nodeLabelOf(g, v)
			node.Set("order", float64(i+orderShift))
			var edges []selfEdge
			if raw, ok := node.Get("selfEdges"); ok {
				if existing, ok := raw.([]selfEdge); ok {
					edges = existing
				}
			}
			for _, se := range edges {
				orderShift++
				addDummyNode(g, "selfedge", Attributes{
					"width":  se.label.Float("width"),
					"height": se.label.Float("height"),
					"rank":   node.Float("rank"),
					"order":  float64(i + orderShift),
					"e":      se.e,
					"label":  se.label,
				}, "_se")
			}
			node.Delete("selfEdges")
		})
	}
}

// positionSelfEdges 让自环绕到其节点的右侧走线。
func positionSelfEdges(g *graph.Graph) {
	for _, v := range g.Nodes() {
		node := nodeLabelOf(g, v)
		if node.Str("dummy") != "selfedge" {
			continue
		}
		e, _ := node.Get("e")
		edgeObj, ok := e.(graph.EdgeRef)
		if !ok {
			continue
		}
		label, _ := node.Get("label")
		labelAttrs, ok := label.(Attributes)
		if !ok {
			g.RemoveNode(v)
			continue
		}
		selfNode := nodeLabelOf(g, edgeObj.V)
		x := selfNode.Float("x") + selfNode.Float("width")/2
		y := selfNode.Float("y")
		dx := node.Float("x") - x
		dy := selfNode.Float("height") / 2
		g.SetEdge(edgeObj.V, edgeObj.W, labelAttrs, edgeObj.Name)
		g.RemoveNode(v)
		labelAttrs.SetPoints("points", []Point{
			{X: x + (2*dx)/3, Y: y - dy},
			{X: x + (5*dx)/6, Y: y - dy},
			{X: x + dx, Y: y},
			{X: x + (5*dx)/6, Y: y + dy},
			{X: x + (2*dx)/3, Y: y + dy},
		})
		labelAttrs.Set("x", node.Float("x"))
		labelAttrs.Set("y", node.Float("y"))
	}
}

// selectNumberAttrs 只保留 attrs 中的数值属性。
func selectNumberAttrs(attrs Attributes, keys []string) Attributes {
	out := Attributes{}
	for _, key := range keys {
		if v, ok := attrs.Get(key); ok {
			out.Set(key, number(v))
		}
	}
	return out
}
