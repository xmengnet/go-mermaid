// Package graph 是 graphlib 2.1.9 的纯 Go 移植（即 dagre-d3-es 7.0.14
// 内置于 src/graphlib/graph.js 的那一份）。
//
// 移植保留上游的函数名与语义，以便把 dagre
// 布局代码与 JavaScript 原版逐行比对：
//
//   - Graph 是有向多重图，可选 compound
//     （节点可以有父节点，即嵌套 subgraph），
//   - 边用 (v, w) 加可选 name 寻址，也可用边对象寻址，
//     [EdgeRef],
//   - 标签是动态类型（any），与 JavaScript 对象完全一致。
//
// 与 graphlib 有意的差异（都是不影响可观测布局行为的
// Go 习惯写法）：
//
//   - 「没有父节点」用空字符串表示，而不是不可见的
//     "\x00" 根哨兵，
//   - 查不到时返回零值（nil 标签、"" 父节点、nil 切片）
//     而不是 nil/undefined；调用方可用 HasNode 区分「节点不存在」，
//     HasNode,
//   - 节点/边遍历遵循 JavaScript 的 "for in" 顺序：类数组下标键
//     （规范的非负整数）按数值升序在前，其余键
//     按插入顺序在后。dagre 依赖这个顺序获得确定性的
//     分层结果。
package graph

import (
	"fmt"
	"reflect"
	"sort"
	"strconv"
)

const (
	// defaultEdgeName 是匿名边使用的名字（graphlib 用的是 '\x00'）。
	defaultEdgeName = "\x00"
	// graphNode 是 graphlib 的虚拟根父节点（"\x00"）。它不出现在
	// 公开 API 里，对它 Parent 返回 ""。
	graphNode = "\x00"
	// edgeKeyDelim 在边 id 中分隔 v、w 与 name。
	edgeKeyDelim = "\x01"
)

// EdgeRef 标识一条边。匿名边的 Name 为 ""。
type EdgeRef struct {
	V    string
	W    string
	Name string
}

// String 按 graphlib 边对象的格式渲染这个边引用。
func (e EdgeRef) String() string {
	if e.Name == "" {
		return e.V + "->" + e.W
	}
	return e.V + "->" + e.W + "(" + e.Name + ")"
}

// Options 对应 graphlib 的构造选项。零值是「有向、
// 非多重、非 compound 图」—— 等同于 `new graphlib.Graph()`。
type Options struct {
	Directed   bool
	Multigraph bool
	Compound   bool
}

// Graph 是一张 graphlib 图。
type Graph struct {
	isDirected   bool
	isMultigraph bool
	isCompound   bool

	label            any
	defaultNodeLabel func(v string) any
	defaultEdgeLabel func(v, w, name string) any

	nodes      *orderedMap[any]
	parent     *orderedMap[string]
	childrenOf *orderedMap[*orderedMap[struct{}]]

	in    *orderedMap[*orderedMap[*EdgeRef]]
	preds *orderedMap[*orderedMap[int]]
	out   *orderedMap[*orderedMap[*EdgeRef]]
	sucs  *orderedMap[*orderedMap[int]]

	edgeObjs   *orderedMap[*EdgeRef]
	edgeLabels *orderedMap[any]
}

// New 创建有向、非 compound 图，等同 `new graphlib.Graph()`。
func New() *Graph { return NewWithOptions(Options{Directed: true}) }

// NewWithOptions 按给定选项创建图。结构体里 Directed 默认为
// false，想要 graphlib 默认值就必须显式设置。
func NewWithOptions(opts Options) *Graph {
	g := &Graph{
		isDirected:   opts.Directed,
		isMultigraph: opts.Multigraph,
		isCompound:   opts.Compound,
		nodes:        newOrderedMap[any](),
		in:           newOrderedMap[*orderedMap[*EdgeRef]](),
		preds:        newOrderedMap[*orderedMap[int]](),
		out:          newOrderedMap[*orderedMap[*EdgeRef]](),
		sucs:         newOrderedMap[*orderedMap[int]](),
		edgeObjs:     newOrderedMap[*EdgeRef](),
		edgeLabels:   newOrderedMap[any](),
	}
	g.parent = newOrderedMap[string]()
	g.childrenOf = newOrderedMap[*orderedMap[struct{}]]()
	if g.isCompound {
		g.childrenOf.Set(graphNode, newOrderedMap[struct{}]())
	}
	return g
}

// NewDirected 创建有向图（NewWithOptions 的便捷封装）。
func NewDirected() *Graph { return NewWithOptions(Options{Directed: true}) }

// NewCompound 创建有向、多重、compound 图 —— 这正是 dagre
// 内部使用的形状（`new Graph({ multigraph: true, compound: true })`）。
func NewCompound() *Graph {
	return NewWithOptions(Options{Directed: true, Multigraph: true, Compound: true})
}

/* === Graph functions ========= */

// IsDirected 报告边方向是否有意义。
func (g *Graph) IsDirected() bool { return g.isDirected }

// IsMultigraph 报告是否允许平行边。
func (g *Graph) IsMultigraph() bool { return g.isMultigraph }

// IsCompound 报告节点是否可以有父节点。
func (g *Graph) IsCompound() bool { return g.isCompound }

// SetGraph 设置图标签。
func (g *Graph) SetGraph(label any) *Graph {
	g.label = label
	return g
}

// Graph 返回图标签（未设置时为 nil）。
func (g *Graph) Graph() any { return g.label }

/* === Node functions ========== */

// SetDefaultNodeLabel 设置「无显式标签节点」的标签生成函数。
func (g *Graph) SetDefaultNodeLabel(fn func(v string) any) *Graph {
	g.defaultNodeLabel = fn
	return g
}

// SetDefaultNodeLabelValue 设置常量默认节点标签。
func (g *Graph) SetDefaultNodeLabelValue(value any) *Graph {
	return g.SetDefaultNodeLabel(func(string) any { return value })
}

// NodeCount 返回节点数。
func (g *Graph) NodeCount() int { return g.nodes.Len() }

// Nodes 按 graphlib 的迭代顺序返回节点 id。
func (g *Graph) Nodes() []string { return g.nodes.Keys() }

// Sources 返回没有入边的节点。
func (g *Graph) Sources() []string {
	var out []string
	for _, v := range g.Nodes() {
		if in := g.in.GetOr(v, nil); in == nil || in.Len() == 0 {
			out = append(out, v)
		}
	}
	return out
}

// Sinks 返回没有出边的节点。
func (g *Graph) Sinks() []string {
	var out []string
	for _, v := range g.Nodes() {
		if o := g.out.GetOr(v, nil); o == nil || o.Len() == 0 {
			out = append(out, v)
		}
	}
	return out
}

// SetNodes 插入全部节点；可选标签会应用到每个节点。
func (g *Graph) SetNodes(vs []string, label ...any) *Graph {
	for _, v := range vs {
		g.SetNode(v, label...)
	}
	return g
}

// SetNode 插入或更新节点。没有标签时，新建节点使用默认节点标签
// 函数。
func (g *Graph) SetNode(v string, label ...any) *Graph {
	if g.nodes.Has(v) {
		if len(label) > 0 {
			g.nodes.Set(v, label[0])
		}
		return g
	}
	var l any
	if len(label) > 0 {
		l = label[0]
	} else if g.defaultNodeLabel != nil {
		l = g.defaultNodeLabel(v)
	}
	g.nodes.Set(v, l)
	if g.isCompound {
		g.parent.Set(v, graphNode)
		g.childrenOf.Set(v, newOrderedMap[struct{}]())
		root := g.childrenOf.GetOr(graphNode, nil)
		if root == nil {
			root = newOrderedMap[struct{}]()
			g.childrenOf.Set(graphNode, root)
		}
		root.Set(v, struct{}{})
	}
	g.in.Set(v, newOrderedMap[*EdgeRef]())
	g.preds.Set(v, newOrderedMap[int]())
	g.out.Set(v, newOrderedMap[*EdgeRef]())
	g.sucs.Set(v, newOrderedMap[int]())
	return g
}

// Node 返回 v 的标签（v 不在图里时为 nil）。
func (g *Graph) Node(v string) any {
	label, _ := g.nodes.Get(v)
	return label
}

// HasNode 报告 v 是否在图中。
func (g *Graph) HasNode(v string) bool { return g.nodes.Has(v) }

// RemoveNode 移除 v 以及与它相连的所有边。v 的子节点会
// 上移到顶层，与 graphlib 一致。
func (g *Graph) RemoveNode(v string) *Graph {
	if !g.nodes.Has(v) {
		return g
	}
	if g.isCompound {
		g.removeFromParentsChildList(v)
		g.parent.Delete(v)
		for _, child := range g.Children(v) {
			g.SetParent(child)
		}
		g.childrenOf.Delete(v)
	}
	for _, e := range g.in.GetOr(v, nil).Values() {
		g.RemoveEdge(e.V, e.W, e.Name)
	}
	g.in.Delete(v)
	g.preds.Delete(v)
	for _, e := range g.out.GetOr(v, nil).Values() {
		g.RemoveEdge(e.V, e.W, e.Name)
	}
	g.out.Delete(v)
	g.sucs.Delete(v)
	g.nodes.Delete(v)
	return g
}

// SetParent 设置 v 的父节点。不给参数（或父节点为空）时 v 被
// 移到顶层。若这个赋值会成环则 panic（graphlib 是抛异常）——
// dagre 从不这样做。
func (g *Graph) SetParent(v string, parent ...string) *Graph {
	if !g.isCompound {
		panic("graph: cannot set parent in a non-compound graph")
	}
	p := graphNode
	if len(parent) > 0 && parent[0] != "" {
		p = parent[0]
		for ancestor := p; ancestor != "" && ancestor != graphNode; {
			if ancestor == v {
				panic(fmt.Sprintf("graph: setting %s as parent of %s would create a cycle", p, v))
			}
			ancestor = g.Parent(ancestor)
		}
		g.SetNode(p)
	}
	g.SetNode(v)
	g.removeFromParentsChildList(v)
	g.parent.Set(v, p)
	kids := g.childrenOf.GetOr(p, nil)
	if kids == nil {
		kids = newOrderedMap[struct{}]()
		g.childrenOf.Set(p, kids)
	}
	kids.Set(v, struct{}{})
	return g
}

func (g *Graph) removeFromParentsChildList(v string) {
	p, ok := g.parent.Get(v)
	if !ok {
		return
	}
	if kids := g.childrenOf.GetOr(p, nil); kids != nil {
		kids.Delete(v)
	}
}

// Parent 返回 v 的父节点；v 没有父节点或不在图中时返回 ""。
func (g *Graph) Parent(v string) string {
	if !g.isCompound {
		return ""
	}
	p, ok := g.parent.Get(v)
	if !ok || p == graphNode {
		return ""
	}
	return p
}

// Children 返回 v 的直接子节点；不给参数时返回
// 顶层节点。节点不存在时返回 nil。
func (g *Graph) Children(v ...string) []string {
	name := graphNode
	if len(v) > 0 {
		name = v[0]
	}
	if g.isCompound {
		kids := g.childrenOf.GetOr(name, nil)
		if kids == nil {
			return nil
		}
		return kids.Keys()
	}
	if name == graphNode {
		return g.Nodes()
	}
	if g.HasNode(name) {
		return []string{}
	}
	return nil
}

// Predecessors 返回有边指向 v 的节点（v 不存在时返回 nil）。
func (g *Graph) Predecessors(v string) []string {
	p := g.preds.GetOr(v, nil)
	if p == nil {
		return nil
	}
	return p.Keys()
}

// Successors 返回 v 有边指出的节点（v 不存在时返回 nil）。
func (g *Graph) Successors(v string) []string {
	s := g.sucs.GetOr(v, nil)
	if s == nil {
		return nil
	}
	return s.Keys()
}

// Neighbors 返回 v 的前驱与后继（v 不存在时返回 nil）。
func (g *Graph) Neighbors(v string) []string {
	preds := g.Predecessors(v)
	if preds == nil {
		return nil
	}
	seen := make(map[string]bool, len(preds))
	out := make([]string, 0, len(preds))
	for _, u := range preds {
		seen[u] = true
		out = append(out, u)
	}
	for _, u := range g.Successors(v) {
		if !seen[u] {
			seen[u] = true
			out = append(out, u)
		}
	}
	return out
}

// IsLeaf 报告 v 是否有后继（无向图时看是否有邻居）。
func (g *Graph) IsLeaf(v string) bool {
	var neighbors []string
	if g.isDirected {
		neighbors = g.Successors(v)
	} else {
		neighbors = g.Neighbors(v)
	}
	return len(neighbors) == 0
}

// FilterNodes 返回只保留 keep 接受的节点的副本。
// 与被剔除节点相连的边一并丢弃；被移除节点的子节点
// 折叠到最近的幸存祖先之下。
func (g *Graph) FilterNodes(keep func(v string) bool) *Graph {
	copyG := NewWithOptions(Options{Directed: g.isDirected, Multigraph: g.isMultigraph, Compound: g.isCompound})
	copyG.SetGraph(g.Graph())
	for _, v := range g.Nodes() {
		if keep(v) {
			copyG.SetNode(v, g.Node(v))
		}
	}
	for _, e := range g.Edges() {
		if copyG.HasNode(e.V) && copyG.HasNode(e.W) {
			copyG.SetEdge(e.V, e.W, g.Edge(e.V, e.W, e.Name), e.Name)
		}
	}
	parents := make(map[string]string)
	var findParent func(v string) string
	findParent = func(v string) string {
		parent := g.Parent(v)
		if parent == "" || copyG.HasNode(parent) {
			parents[v] = parent
			return parent
		}
		if p, ok := parents[parent]; ok {
			return p
		}
		return findParent(parent)
	}
	if g.isCompound {
		for _, v := range copyG.Nodes() {
			copyG.SetParent(v, findParent(v))
		}
	}
	return copyG
}

/* === Edge functions ========== */

// SetDefaultEdgeLabel 设置「无显式标签边」的标签生成函数。
func (g *Graph) SetDefaultEdgeLabel(fn func(v, w, name string) any) *Graph {
	g.defaultEdgeLabel = fn
	return g
}

// SetDefaultEdgeLabelValue 设置常量默认边标签。
func (g *Graph) SetDefaultEdgeLabelValue(value any) *Graph {
	return g.SetDefaultEdgeLabel(func(string, string, string) any { return value })
}

// EdgeCount 返回边数。
func (g *Graph) EdgeCount() int { return g.edgeObjs.Len() }

// Edges 按 graphlib 的迭代顺序返回所有边。
func (g *Graph) Edges() []EdgeRef {
	objs := g.edgeObjs.Values()
	out := make([]EdgeRef, len(objs))
	for i, e := range objs {
		out[i] = *e
	}
	return out
}

// SetPath 依次穿过 vs 创建一条边链。
func (g *Graph) SetPath(vs []string, label ...any) *Graph {
	for i := 1; i < len(vs); i++ {
		if len(label) > 0 {
			g.SetEdge(vs[i-1], vs[i], label[0])
		} else {
			g.SetEdge(vs[i-1], vs[i], nil)
		}
	}
	return g
}

// SetEdge 创建或更新边 (v, w) / name。显式传 nil 标签
// 视为「未提供标签」，回退到默认边标签。
func (g *Graph) SetEdge(v, w string, label any, name ...string) *Graph {
	// 带类型的 nil（例如以 map 类型返回的未定 nil）同样算
	// 「未提供标签」，调用方不必操心。
	valueSpecified := !isNilValue(label)
	edgeName := ""
	if len(name) > 0 {
		edgeName = name[0]
	}
	e := edgeArgsToID(g.isDirected, v, w, edgeName)
	if g.edgeLabels.Has(e) {
		if valueSpecified {
			g.edgeLabels.Set(e, label)
		}
		return g
	}
	if edgeName != "" && !g.isMultigraph {
		panic("graph: cannot set a named edge when isMultigraph = false")
	}
	g.SetNode(v)
	g.SetNode(w)
	if valueSpecified {
		g.edgeLabels.Set(e, label)
	} else {
		var l any
		if g.defaultEdgeLabel != nil {
			l = g.defaultEdgeLabel(v, w, edgeName)
		}
		g.edgeLabels.Set(e, l)
	}
	edgeObj := edgeArgsToObj(g.isDirected, v, w, edgeName)
	g.edgeObjs.Set(e, edgeObj)
	incrementOrInitEntry(g.preds.GetOr(edgeObj.W, nil), edgeObj.V)
	incrementOrInitEntry(g.sucs.GetOr(edgeObj.V, nil), edgeObj.W)
	g.in.GetOr(edgeObj.W, nil).Set(e, edgeObj)
	g.out.GetOr(edgeObj.V, nil).Set(e, edgeObj)
	return g
}

// EdgeObj 返回 e 所引用边的标签。
func (g *Graph) EdgeObj(e EdgeRef) any {
	label, _ := g.edgeLabels.Get(edgeArgsToID(g.isDirected, e.V, e.W, e.Name))
	return label
}

// Edge 返回边 (v, w) / name 的标签。
func (g *Graph) Edge(v, w string, name ...string) any {
	edgeName := ""
	if len(name) > 0 {
		edgeName = name[0]
	}
	label, _ := g.edgeLabels.Get(edgeArgsToID(g.isDirected, v, w, edgeName))
	return label
}

// HasEdge 报告边 (v, w) / name 是否存在。
func (g *Graph) HasEdge(v, w string, name ...string) bool {
	edgeName := ""
	if len(name) > 0 {
		edgeName = name[0]
	}
	return g.edgeLabels.Has(edgeArgsToID(g.isDirected, v, w, edgeName))
}

// HasEdgeObj 报告所引用的边是否存在。
func (g *Graph) HasEdgeObj(e EdgeRef) bool {
	return g.edgeLabels.Has(edgeArgsToID(g.isDirected, e.V, e.W, e.Name))
}

// RemoveEdge 移除边 (v, w) / name。
func (g *Graph) RemoveEdge(v, w string, name ...string) *Graph {
	edgeName := ""
	if len(name) > 0 {
		edgeName = name[0]
	}
	e := edgeArgsToID(g.isDirected, v, w, edgeName)
	edge, ok := g.edgeObjs.Get(e)
	if !ok {
		return g
	}
	g.edgeLabels.Delete(e)
	g.edgeObjs.Delete(e)
	decrementOrRemoveEntry(g.preds.GetOr(edge.W, nil), edge.V)
	decrementOrRemoveEntry(g.sucs.GetOr(edge.V, nil), edge.W)
	if in := g.in.GetOr(edge.W, nil); in != nil {
		in.Delete(e)
	}
	if out := g.out.GetOr(edge.V, nil); out != nil {
		out.Delete(e)
	}
	return g
}

// RemoveEdgeObj 移除所引用的边。
func (g *Graph) RemoveEdgeObj(e EdgeRef) *Graph { return g.RemoveEdge(e.V, e.W, e.Name) }

// InEdges 返回指向 v 的边；给出 u 时只返回从 u
// 出发的边。v 不在图中时返回 nil。
func (g *Graph) InEdges(v string, u ...string) []EdgeRef {
	in := g.in.GetOr(v, nil)
	if in == nil {
		return nil
	}
	edges := in.Values()
	out := make([]EdgeRef, 0, len(edges))
	for _, e := range edges {
		if len(u) == 0 || e.V == u[0] {
			out = append(out, *e)
		}
	}
	if len(u) > 0 && len(out) == 0 {
		return []EdgeRef{}
	}
	return out
}

// OutEdges 返回从 v 出去的边；给出 w 时只返回指向 w
// 的边。v 不在图中时返回 nil。
func (g *Graph) OutEdges(v string, w ...string) []EdgeRef {
	out := g.out.GetOr(v, nil)
	if out == nil {
		return nil
	}
	edges := out.Values()
	res := make([]EdgeRef, 0, len(edges))
	for _, e := range edges {
		if len(w) == 0 || e.W == w[0] {
			res = append(res, *e)
		}
	}
	if len(w) > 0 && len(res) == 0 {
		return []EdgeRef{}
	}
	return res
}

// NodeEdges 返回所有与 v 相连的边（入边在前，与 graphlib 一致）。
func (g *Graph) NodeEdges(v string, u ...string) []EdgeRef {
	inEdges := g.InEdges(v, u...)
	if inEdges == nil {
		return nil
	}
	return append(inEdges, g.OutEdges(v, u...)...)
}

/* === helpers ================ */

// isNilValue 报告 v 是否为 nil，包括装在接口里的
// 带类型 nil map/指针/切片。
func isNilValue(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Map, reflect.Pointer, reflect.Slice, reflect.Func, reflect.Interface, reflect.Chan:
		return rv.IsNil()
	}
	return false
}

func incrementOrInitEntry(m *orderedMap[int], k string) {
	if m == nil {
		return
	}
	n, _ := m.Get(k)
	m.Set(k, n+1)
}

func decrementOrRemoveEntry(m *orderedMap[int], k string) {
	if m == nil {
		return
	}
	n, ok := m.Get(k)
	if !ok {
		return
	}
	if n <= 1 {
		m.Delete(k)
		return
	}
	m.Set(k, n-1)
}

func edgeArgsToID(isDirected bool, v, w, name string) string {
	if !isDirected && v > w {
		v, w = w, v
	}
	if name == "" {
		name = defaultEdgeName
	}
	return v + edgeKeyDelim + w + edgeKeyDelim + name
}

func edgeArgsToObj(isDirected bool, v, w, name string) *EdgeRef {
	if !isDirected && v > w {
		v, w = w, v
	}
	return &EdgeRef{V: v, W: w, Name: name}
}

/* === ordered map (JavaScript property order) ========== */

// orderedMap 是按键遍历顺序模拟 JavaScript "for in" 的 map：
// 类数组下标键先按升序，其余按插入顺序。
type orderedMap[V any] struct {
	values map[string]V
	order  []string
}

func newOrderedMap[V any]() *orderedMap[V] {
	return &orderedMap[V]{values: make(map[string]V)}
}

func (o *orderedMap[V]) Len() int {
	if o == nil {
		return 0
	}
	return len(o.order)
}

func (o *orderedMap[V]) Set(k string, v V) {
	if _, ok := o.values[k]; ok {
		o.values[k] = v
		return
	}
	o.values[k] = v
	o.order = append(o.order, k)
}

// SetOrKeep 仅在 k 不存在时插入 v。
func (o *orderedMap[V]) Get(k string) (V, bool) {
	if o == nil {
		var zero V
		return zero, false
	}
	v, ok := o.values[k]
	return v, ok
}

// GetOr 返回 k 对应的值；k 不存在时返回 dflt。
func (o *orderedMap[V]) GetOr(k string, dflt V) V {
	if o == nil {
		return dflt
	}
	if v, ok := o.values[k]; ok {
		return v
	}
	return dflt
}

func (o *orderedMap[V]) Has(k string) bool {
	if o == nil {
		return false
	}
	_, ok := o.values[k]
	return ok
}

func (o *orderedMap[V]) Delete(k string) {
	if o == nil {
		return
	}
	if _, ok := o.values[k]; !ok {
		return
	}
	delete(o.values, k)
	for i, key := range o.order {
		if key == k {
			o.order = append(o.order[:i], o.order[i+1:]...)
			break
		}
	}
}

// Keys 按 JavaScript 属性顺序返回键。
func (o *orderedMap[V]) Keys() []string {
	if o == nil {
		return nil
	}
	out := make([]string, len(o.order))
	copy(out, o.order)
	return sortJSKeys(out)
}

// Values 按 JavaScript 属性顺序返回值。
func (o *orderedMap[V]) Values() []V {
	if o == nil {
		return nil
	}
	keys := o.Keys()
	out := make([]V, len(keys))
	for i, k := range keys {
		out[i] = o.values[k]
	}
	return out
}

// sortJSKeys 按 JavaScript 对象的顺序重排键：类整数的键
// （规范数组下标）按升序在前，其余按插入顺序在后。
func sortJSKeys(keys []string) []string {
	var idx []string
	var rest []string
	for _, k := range keys {
		if isArrayIndex(k) {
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

// isArrayIndex 报告 k 是否为规范数组下标（"0"、"123"……），
// JavaScript 会把这类键按数值排在所有其他键之前。
func isArrayIndex(k string) bool {
	if k == "" || (len(k) > 1 && k[0] == '0') {
		return false
	}
	for i := 0; i < len(k); i++ {
		if k[i] < '0' || k[i] > '9' {
			return false
		}
	}
	n, err := strconv.ParseUint(k, 10, 64)
	if err != nil {
		return false
	}
	return n < 4294967295
}
