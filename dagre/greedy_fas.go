package dagre

import (
	"math"

	"github.com/xmengnet/go-mermaid/graph"
	"github.com/xmengnet/go-mermaid/graph/data"
)

// 移植自 src/dagre/greedy-fas.js。

// fasEntry 是单个节点在贪心算法中的状态（对应上游 {v, in, out} 三个桶
// 条目）。链表里存放指针，这样重新分桶时条目身份（identity）保持不变。
type fasEntry struct {
	v   string
	in  float64
	out float64
	// element 承载链表链接（上游把这些链接直接存在条目对象上）。
	element *data.Element[*fasEntry]
}

func (e *fasEntry) String() string { return e.v }

func defaultWeightFn(graph.EdgeRef) float64 { return 1 }

// greedyFAS 返回一个反馈弧集（FAS）：做法是反复删除 sink（出度为 0）和
// source（入度为 0）节点，当没有别的可删时，就删除 out-in 差值
// 最大的那个节点。
func greedyFAS(g *graph.Graph, weightFn func(graph.EdgeRef) float64) []graph.EdgeRef {
	if g.NodeCount() <= 1 {
		return nil
	}
	if weightFn == nil {
		weightFn = defaultWeightFn
	}
	state := buildState(g, weightFn)
	results := doGreedyFAS(state.graph, state.buckets, state.zeroIdx)
	out := make([]graph.EdgeRef, 0, len(results))
	for _, e := range results {
		// 上游会把记录下来的节点对映射回真实的图，而一个节点对
		// 可能展开成多条平行边。
		out = append(out, g.OutEdges(e.V, e.W)...)
	}
	return out
}

// fasState 对应上游的 {graph, buckets, zeroIdx}。元素按节点保存，
// 因为 JS 的条目对象自身就携带链表链接，正是这一点让重新分桶时
// 能把条目在链表之间移动。
type fasState struct {
	graph   *graph.Graph
	buckets []*data.List[*fasEntry]
	zeroIdx int
}

func doGreedyFAS(g *graph.Graph, buckets []*data.List[*fasEntry], zeroIdx int) []graph.EdgeRef {
	var results []graph.EdgeRef
	sources := buckets[len(buckets)-1]
	sinks := buckets[0]
	for g.NodeCount() > 0 {
		for {
			elem, ok := sinks.Dequeue()
			if !ok {
				break
			}
			removeNode(g, buckets, zeroIdx, elem, false)
		}
		for {
			elem, ok := sources.Dequeue()
			if !ok {
				break
			}
			removeNode(g, buckets, zeroIdx, elem, false)
		}
		if g.NodeCount() > 0 {
			for i := len(buckets) - 2; i > 0; i-- {
				elem, ok := buckets[i].Dequeue()
				if ok {
					results = append(results, removeNode(g, buckets, zeroIdx, elem, true)...)
					break
				}
			}
		}
	}
	return results
}

func removeNode(g *graph.Graph, buckets []*data.List[*fasEntry], zeroIdx int, elem *data.Element[*fasEntry], collectPredecessors bool) []graph.EdgeRef {
	var results []graph.EdgeRef
	entry := elem.Value
	for _, e := range g.InEdges(entry.v) {
		weight := g.Edge(e.V, e.W, e.Name).(float64)
		uEntry := g.Node(e.V).(*fasEntry)
		if collectPredecessors {
			results = append(results, graph.EdgeRef{V: e.V, W: e.W, Name: e.Name})
		}
		uEntry.out -= weight
		assignBucket(buckets, zeroIdx, uEntry)
	}
	for _, e := range g.OutEdges(entry.v) {
		weight := g.Edge(e.V, e.W, e.Name).(float64)
		wEntry := g.Node(e.W).(*fasEntry)
		wEntry.in -= weight
		assignBucket(buckets, zeroIdx, wEntry)
	}
	g.RemoveNode(entry.v)
	return results
}

func buildState(g *graph.Graph, weightFn func(graph.EdgeRef) float64) *fasState {
	fasGraph := graph.New()
	maxIn := 0.0
	maxOut := 0.0
	for _, v := range g.Nodes() {
		entry := &fasEntry{v: v}
		entry.element = data.NewElement(entry)
		fasGraph.SetNode(v, entry)
	}
	for _, e := range g.Edges() {
		prevWeight, _ := fasGraph.Edge(e.V, e.W).(float64)
		weight := weightFn(e)
		fasGraph.SetEdge(e.V, e.W, prevWeight+weight)
		vEntry := fasGraph.Node(e.V).(*fasEntry)
		vEntry.out += weight
		if vEntry.out > maxOut {
			maxOut = vEntry.out
		}
		wEntry := fasGraph.Node(e.W).(*fasEntry)
		wEntry.in += weight
		if wEntry.in > maxIn {
			maxIn = wEntry.in
		}
	}
	count := int(math.Ceil(maxOut+maxIn)) + 3
	buckets := make([]*data.List[*fasEntry], count)
	for i := range buckets {
		buckets[i] = data.New[*fasEntry]()
	}
	zeroIdx := int(maxIn) + 1
	for _, v := range fasGraph.Nodes() {
		assignBucket(buckets, zeroIdx, fasGraph.Node(v).(*fasEntry))
	}
	return &fasState{graph: fasGraph, buckets: buckets, zeroIdx: zeroIdx}
}

func assignBucket(buckets []*data.List[*fasEntry], zeroIdx int, entry *fasEntry) {
	if entry.out == 0 {
		buckets[0].Enqueue(entry.element)
	} else if entry.in == 0 {
		buckets[len(buckets)-1].Enqueue(entry.element)
	} else {
		idx := int(entry.out-entry.in) + zeroIdx
		if idx < 0 {
			idx = 0
		}
		if idx >= len(buckets) {
			idx = len(buckets) - 1
		}
		buckets[idx].Enqueue(entry.element)
	}
}
