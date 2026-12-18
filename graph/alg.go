package graph

import "errors"

// 本文件移植 dagre（及其测试）依赖的 graphlib 算法：
// alg/dfs.js、alg/preorder.js、alg/postorder.js、alg/tarjan.js、
// alg/find-cycles.js、alg/topsort.js 与 alg/is-acyclic.js。

// DfsOrder 选择前序或后序遍历。
type DfsOrder int

const (
	// PreOrder 先访问节点，再访问其后继。
	PreOrder DfsOrder = iota
	// PostOrder 先访问后继，再访问节点。
	PostOrder
)

// Dfs 从给定的起始节点遍历图。某个起始节点
// 不在图里时返回错误（graphlib 在这种情况下抛异常）。
func Dfs(g *Graph, vs []string, order DfsOrder) ([]string, error) {
	navigation := func(v string) []string {
		if g.IsDirected() {
			return g.Successors(v)
		}
		return g.Neighbors(v)
	}
	acc := make([]string, 0, g.NodeCount())
	visited := make(map[string]bool, g.NodeCount())
	var doDfs func(v string)
	doDfs = func(v string) {
		if visited[v] {
			return
		}
		visited[v] = true
		if order == PreOrder {
			acc = append(acc, v)
		}
		for _, w := range navigation(v) {
			doDfs(w)
		}
		if order == PostOrder {
			acc = append(acc, v)
		}
	}
	for _, v := range vs {
		if !g.HasNode(v) {
			return nil, errors.New("graph: graph does not have node: " + v)
		}
		doDfs(v)
	}
	return acc, nil
}

// Preorder 返回从 vs 出发对 g 的前序遍历。
func Preorder(g *Graph, vs []string) ([]string, error) { return Dfs(g, vs, PreOrder) }

// Postorder 返回从 vs 出发对 g 的后序遍历。
func Postorder(g *Graph, vs []string) ([]string, error) { return Dfs(g, vs, PostOrder) }

// Tarjan 返回 g 的强连通分量。
func Tarjan(g *Graph) [][]string {
	index := 0
	type entry struct {
		onStack bool
		lowlink int
		index   int
	}
	var stack []string
	visited := make(map[string]*entry, g.NodeCount())
	var results [][]string
	var dfs func(v string)
	dfs = func(v string) {
		e := &entry{onStack: true, lowlink: index, index: index}
		index++
		visited[v] = e
		stack = append(stack, v)
		for _, w := range g.Successors(v) {
			we, ok := visited[w]
			if !ok {
				dfs(w)
				if we2 := visited[w]; we2.lowlink < e.lowlink {
					e.lowlink = we2.lowlink
				}
			} else if we.onStack {
				if we.index < e.lowlink {
					e.lowlink = we.index
				}
			}
		}
		if e.lowlink == e.index {
			var cmpt []string
			for {
				w := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				visited[w].onStack = false
				cmpt = append(cmpt, w)
				if v == w {
					break
				}
			}
			results = append(results, cmpt)
		}
	}
	for _, v := range g.Nodes() {
		if _, ok := visited[v]; !ok {
			dfs(v)
		}
	}
	return results
}

// FindCycles 返回构成环的那些强连通分量。
func FindCycles(g *Graph) [][]string {
	var out [][]string
	for _, cmpt := range Tarjan(g) {
		if len(cmpt) > 1 || (len(cmpt) == 1 && g.HasEdge(cmpt[0], cmpt[0])) {
			out = append(out, cmpt)
		}
	}
	return out
}

// ErrCycle 是 Topsort 遇到有环图时返回的错误。
var ErrCycle = errors.New("graph: graph has at least one cycle")

// Topsort 返回 g 的拓扑序（graphlib 的 topsort）。
func Topsort(g *Graph) ([]string, error) {
	visited := make(map[string]bool, g.NodeCount())
	onStack := make(map[string]bool, g.NodeCount())
	var results []string
	var visit func(node string) error
	visit = func(node string) error {
		if onStack[node] {
			return ErrCycle
		}
		if visited[node] {
			return nil
		}
		onStack[node] = true
		visited[node] = true
		for _, p := range g.Predecessors(node) {
			if err := visit(p); err != nil {
				return err
			}
		}
		delete(onStack, node)
		results = append(results, node)
		return nil
	}
	for _, v := range g.Sinks() {
		if err := visit(v); err != nil {
			return nil, err
		}
	}
	if len(visited) != g.NodeCount() {
		return nil, ErrCycle
	}
	return results, nil
}

// IsAcyclic 报告 g 是否不含有向环。
func IsAcyclic(g *Graph) bool {
	_, err := Topsort(g)
	return err == nil
}
