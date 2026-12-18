package dagre

import (
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/xmengnet/go-mermaid/graph"
)

// 移植自 src/dagre/util.js。

// idCounter 对应 lodash 中供 _.uniqueId 使用的模块级计数器。
// 所有前缀共享同一个计数器，与 lodash 完全一致。
var idCounter int64

func uniqueID(prefix string) string {
	return fmt.Sprintf("%s%d", prefix, atomic.AddInt64(&idCounter, 1))
}

// addDummyNode 插入一个带指定类型与属性的新哑节点（dummy node）。
func addDummyNode(g *graph.Graph, typ string, attrs Attributes, name string) string {
	var v string
	for {
		v = uniqueID(name)
		if !g.HasNode(v) {
			break
		}
	}
	attrs["dummy"] = typ
	g.SetNode(v, attrs)
	return v
}

// simplify 返回一个新图，其中平行边被合并为一条边，其
// 权重为原边权重之和，minlen 为原边中的最大值。
func simplify(g *graph.Graph) *graph.Graph {
	simplified := graph.New()
	simplified.SetGraph(g.Graph())
	for _, v := range g.Nodes() {
		simplified.SetNode(v, g.Node(v))
	}
	for _, e := range g.Edges() {
		simpleLabel := Attributes{"weight": 0.0, "minlen": 1.0}
		if prev, ok := simplified.Edge(e.V, e.W).(Attributes); ok && prev != nil {
			simpleLabel = prev
		}
		label := edgeLabel(g, e.V, e.W, e.Name)
		simplified.SetEdge(e.V, e.W, Attributes{
			"weight": simpleLabel.Float("weight") + label.Float("weight"),
			"minlen": math.Max(simpleLabel.Float("minlen"), label.Float("minlen")),
		})
	}
	return simplified
}

// asNonCompoundGraph 返回 g 去掉复合节点的副本（有
// 子节点的节点被丢弃，其余节点保留其标签）。
func asNonCompoundGraph(g *graph.Graph) *graph.Graph {
	simplified := graph.NewWithOptions(graph.Options{Directed: true, Multigraph: g.IsMultigraph()})
	simplified.SetGraph(g.Graph())
	for _, v := range g.Nodes() {
		if len(g.Children(v)) == 0 {
			simplified.SetNode(v, g.Node(v))
		}
	}
	for _, e := range g.Edges() {
		simplified.SetEdge(e.V, e.W, g.Edge(e.V, e.W, e.Name), e.Name)
	}
	return simplified
}

// successorWeights 为每个节点映射到每个后继的权重之和。
func successorWeights(g *graph.Graph) map[string]map[string]float64 {
	out := make(map[string]map[string]float64, g.NodeCount())
	for _, v := range g.Nodes() {
		sucs := map[string]float64{}
		for _, e := range g.OutEdges(v) {
			sucs[e.W] += edgeLabel(g, e.V, e.W, e.Name).Float("weight")
		}
		out[v] = sucs
	}
	return out
}

// predecessorWeights 为每个节点映射到每个前驱的权重之和。
func predecessorWeights(g *graph.Graph) map[string]map[string]float64 {
	out := make(map[string]map[string]float64, g.NodeCount())
	for _, v := range g.Nodes() {
		preds := map[string]float64{}
		for _, e := range g.InEdges(v) {
			preds[e.V] += edgeLabel(g, e.V, e.W, e.Name).Float("weight")
		}
		out[v] = preds
	}
	return out
}

// intersectRect 求从 rect 中心到 point 的线段离开矩形的交点。
// point 等于中心时上游会抛出异常；我们则返回
// 中心，这样畸形输入也不会中断布局。
func intersectRect(rect Attributes, point Point) Point {
	x := rect.Float("x")
	y := rect.Float("y")
	dx := point.X - x
	dy := point.Y - y
	w := rect.Float("width") / 2
	h := rect.Float("height") / 2
	if dx == 0 && dy == 0 {
		return Point{X: x, Y: y}
	}
	var sx, sy float64
	if math.Abs(dy)*w > math.Abs(dx)*h {
		if dy < 0 {
			h = -h
		}
		sx = (h * dx) / dy
		sy = h
	} else {
		if dx < 0 {
			w = -w
		}
		sx = w
		sy = (w * dy) / dx
	}
	return Point{X: x + sx, Y: y + sy}
}

// buildLayerMatrix 返回 layering[rank][order] = 节点 id。各层用
// "" 填充空洞，对应 JS 实现中的稀疏数组。
func buildLayerMatrix(g *graph.Graph) [][]string {
	layering := make([][]string, maxRank(g)+1)
	for _, v := range g.Nodes() {
		label := nodeLabelOf(g, v)
		if !label.Has("rank") || !label.Has("order") {
			// 上游执行 layering[rank][order]；当 order 未定义时会
			// 变成一个非索引属性，所有 lodash 数组迭代都会
			// 忽略它，所以这类节点根本不属于分层（这正是
			// 把子图节点排除在各层之外的原因）。
			continue
		}
		rank := label.Float("rank")
		order := label.Float("order")
		if rank != math.Trunc(rank) || order != math.Trunc(order) {
			// JavaScript 会把它挂成非索引属性，所有
			// 数组迭代都会跳过。
			continue
		}
		ri, oi := int(rank), int(order)
		if ri < 0 || ri >= len(layering) || oi < 0 {
			continue
		}
		for len(layering[ri]) <= oi {
			layering[ri] = append(layering[ri], "")
		}
		layering[ri][oi] = v
	}
	return layering
}

// forEachLayerNode 遍历一个（可能稀疏的）层的节点，跳过
// 空洞的方式与 _.forEach 相同。
func forEachLayerNode(layer []string, fn func(v string, i int)) {
	for i, v := range layer {
		if v == "" {
			continue
		}
		fn(v, i)
	}
}

// normalizeRanks 平移每个 rank，使最小 rank 变为 0。
func normalizeRanks(g *graph.Graph) {
	min := math.Inf(1)
	for _, v := range g.Nodes() {
		if r := nodeLabelOf(g, v).Float("rank"); r < min {
			min = r
		}
	}
	if math.IsInf(min, 1) {
		return
	}
	for _, v := range g.Nodes() {
		label := nodeLabelOf(g, v)
		if label.Has("rank") {
			label.Set("rank", label.Float("rank")-min)
		}
	}
}

// removeEmptyRanks 压缩 rank 空间，保留每个第 nodeRankFactor 个
// rank（用于给嵌套图的 rank 留出空间）。
func removeEmptyRanks(g *graph.Graph) {
	offset := math.Inf(1)
	for _, v := range g.Nodes() {
		if r := nodeLabelOf(g, v).Float("rank"); r < offset {
			offset = r
		}
	}
	if math.IsInf(offset, 1) {
		return
	}
	layers := map[int][]string{}
	for _, v := range g.Nodes() {
		rank := nodeLabelOf(g, v).Float("rank") - offset
		if rank != math.Trunc(rank) {
			// JS 中的非索引属性：永远不会被访问。
			continue
		}
		ri := int(rank)
		layers[ri] = append(layers[ri], v)
	}
	delta := 0
	nodeRankFactor := g.Graph().(Attributes).Float("nodeRankFactor")
	if nodeRankFactor <= 0 {
		nodeRankFactor = 1
	}
	maxLayer := -1
	for r := range layers {
		if r > maxLayer {
			maxLayer = r
		}
	}
	for i := 0; i <= maxLayer; i++ {
		vs, ok := layers[i]
		if !ok {
			if float64(i)/nodeRankFactor != math.Trunc(float64(i)/nodeRankFactor) {
				delta--
			}
			continue
		}
		if delta != 0 {
			for _, v := range vs {
				label := nodeLabelOf(g, v)
				label.Set("rank", label.Float("rank")+float64(delta))
			}
		}
	}
}

// addBorderNode 添加一个零尺寸的边界哑节点（util.addBorderNode）。
func addBorderNode(g *graph.Graph, prefix string) string {
	return addDummyNode(g, "border", Attributes{"width": 0.0, "height": 0.0}, prefix)
}

// addBorderNodeRO 添加一个带 rank 与 order 的零尺寸边界哑节点。
func addBorderNodeRO(g *graph.Graph, prefix string, rank, order int) string {
	return addDummyNode(g, "border", Attributes{
		"width":  0.0,
		"height": 0.0,
		"rank":   float64(rank),
		"order":  float64(order),
	}, prefix)
}

// maxRank 返回 g 中最大的 rank（没有时为 0）。
func maxRank(g *graph.Graph) int {
	max := 0
	for _, v := range g.Nodes() {
		rank := nodeLabelOf(g, v).Float("rank")
		if rank == math.Trunc(rank) && int(rank) > max {
			max = int(rank)
		}
	}
	return max
}

// partition 把 items 拆成 (accepted, rejected)。
func partition[T any](items []T, fn func(T) bool) (lhs, rhs []T) {
	for _, item := range items {
		if fn(item) {
			lhs = append(lhs, item)
		} else {
			rhs = append(rhs, item)
		}
	}
	return lhs, rhs
}

// time 运行 fn 并打印耗时，对应 dagre 的 util.time。
func timeIt(name string, fn func()) {
	start := time.Now()
	defer func() {
		fmt.Fprintf(os.Stdout, "%s time: %dms\n", name, time.Since(start).Milliseconds())
	}()
	fn()
}

// notime 运行 fn 但不计时。
func notime(name string, fn func()) { fn() }

// truthyNumber 对应 JavaScript 数字的真值判断：0 与 NaN 为假。
func truthyNumber(v float64) bool { return v != 0 && !math.IsNaN(v) }

// jsKeyOrder 像 JavaScript 对象一样重排键：规范数组索引
// 升序在前，其余按插入顺序。
func jsKeyOrder(keys []string) []string {
	var idx, rest []string
	for _, k := range keys {
		if isArrayIndexKey(k) {
			idx = append(idx, k)
		} else {
			rest = append(rest, k)
		}
	}
	if len(idx) == 0 {
		return keys
	}
	sort.Slice(idx, func(i, j int) bool {
		a, _ := strconv.ParseUint(idx[i], 10, 64)
		b, _ := strconv.ParseUint(idx[j], 10, 64)
		return a < b
	})
	return append(idx, rest...)
}

func isArrayIndexKey(k string) bool {
	if k == "" || (len(k) > 1 && k[0] == '0') {
		return false
	}
	for i := 0; i < len(k); i++ {
		if k[i] < '0' || k[i] > '9' {
			return false
		}
	}
	n, err := strconv.ParseUint(k, 10, 64)
	return err == nil && n < 4294967295
}

// nodeLabelOf 把节点标签作为 Attributes 返回；当布局内部节点
// 插入时没有标签（哑节点与簇节点），则创建空 map。
// 若不这样，之后对 nil map 的 Set 会 panic。
func nodeLabelOf(g *graph.Graph, v string) Attributes {
	attrs, ok := g.Node(v).(Attributes)
	if ok && attrs != nil {
		return attrs
	}
	attrs = Attributes{}
	if g.HasNode(v) {
		g.SetNode(v, attrs)
	}
	return attrs
}

// edgeLabel 把边 (v, w) / name 的标签作为 Attributes 返回，
// 当内部边插入时没有标签则创建空 map。
func edgeLabel(g *graph.Graph, v, w, name string) Attributes {
	attrs, ok := g.Edge(v, w, name).(Attributes)
	if ok && attrs != nil {
		return attrs
	}
	attrs = Attributes{}
	if g.HasEdge(v, w, name) {
		g.SetEdge(v, w, attrs, name)
	}
	return attrs
}
