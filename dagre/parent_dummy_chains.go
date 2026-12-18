package dagre

import "github.com/xmengnet/go-mermaid/graph"

// 移植自 src/dagre/parent-dummy-chains.js。

// postorderNum 是由 postorder() 计算出的 low/lim 对。
type postorderNum struct {
	low int
	lim int
}

// parentDummyChains 把归一化边上的哑节点（dummy node）分配给
// 同时包含其两端的最深子图，使各边段能够在
// 所属簇（cluster）内部布局。
func parentDummyChains(g *graph.Graph) {
	nums := postorderNums(g)
	for _, v := range graphLabelOf(g).Strings("dummyChains") {
		node := nodeLabelOf(g, v)
		edgeObj, _ := node.Get("edgeObj")
		e, ok := edgeObj.(graph.EdgeRef)
		if !ok {
			continue
		}
		path, lca := findPath(g, nums, e.V, e.W)
		pathIdx := 0
		pathV := path[pathIdx]
		ascending := true
		for v != e.W {
			node = nodeLabelOf(g, v)
			if ascending {
				for pathIdx < len(path) && (path[pathIdx] != lca && nodeLabelOf(g, path[pathIdx]).Float("maxRank") < node.Float("rank")) {
					pathIdx++
				}
				if pathIdx < len(path) {
					pathV = path[pathIdx]
				}
				if pathV == lca {
					ascending = false
				}
			}
			if !ascending {
				for pathIdx < len(path)-1 && nodeLabelOf(g, path[pathIdx+1]).Float("minRank") <= node.Float("rank") {
					pathIdx++
				}
				pathV = path[pathIdx]
			}
			g.SetParent(v, pathV)
			succs := g.Successors(v)
			if len(succs) == 0 {
				break
			}
			v = succs[0]
		}
	}
}

func findPath(g *graph.Graph, nums map[string]postorderNum, v, w string) ([]string, string) {
	var vPath, wPath []string
	low := nums[v].low
	if nums[w].low < low {
		low = nums[w].low
	}
	lim := nums[v].lim
	if nums[w].lim > lim {
		lim = nums[w].lim
	}
	var lca string
	parent := v
	for {
		parent = g.Parent(parent)
		vPath = append(vPath, parent)
		if !(parent != "" && (nums[parent].low > low || lim > nums[parent].lim)) {
			break
		}
	}
	lca = parent
	parent = w
	for {
		parent = g.Parent(parent)
		// 上游不变式声称 lca 是 w 的祖先；这里仍然给遍历
		// 加个保护，避免畸形父链导致死循环。
		if parent == "" || parent == lca {
			break
		}
		wPath = append(wPath, parent)
	}
	for i, j := 0, len(wPath)-1; i < j; i, j = i+1, j-1 {
		wPath[i], wPath[j] = wPath[j], wPath[i]
	}
	return append(vPath, wPath...), lca
}

// postorderNums 为嵌套树的节点编号。
func postorderNums(g *graph.Graph) map[string]postorderNum {
	result := map[string]postorderNum{}
	lim := 0
	var dfs func(v string)
	dfs = func(v string) {
		low := lim
		for _, child := range g.Children(v) {
			dfs(child)
		}
		result[v] = postorderNum{low: low, lim: lim}
		lim++
	}
	for _, v := range g.Children() {
		dfs(v)
	}
	return result
}
