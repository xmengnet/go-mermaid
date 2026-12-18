// Package dagre 是 dagre-d3-es 7.0.14 的 src/dagre 布局引擎（即上游 dagre 3.x）的
// 纯 Go 逐文件移植。每个文件都保留其来源 JavaScript 模块的名字（Go 文件名把
// "-" 换成 "_"），每个函数也保留上游的名字，因此两套
// 实现可以并排 diff 对照。
//
// # 公开 API
//
//	g := graph.NewWithOptions(graph.Options{Directed: true, Multigraph: true, Compound: true})
//	g.SetNode("a", &dagre.NodeLabel{Width: 50, Height: 40})
//	g.SetNode("b", &dagre.NodeLabel{Width: 50, Height: 40})
//	g.SetEdge("a", "b", &dagre.EdgeLabel{Minlen: 1, Weight: 1})
//	if err := dagre.Layout(g, dagre.Options{Rankdir: "TB"}); err != nil { ... }
//
// Layout 会把结果写回传给它的那些标签：
//
//   - *NodeLabel：X、Y（对 compound node 还有 Rank、Order 以及 Width/Height），
//   - Attributes / map[string]any："x"、"y"、"rank"、"order"，对 compound node
//     还有 "width"、"height"，
//   - *EdgeLabel：Points，以及 dagre 放置了标签时的 X/Y（HasXY）。
//
// 当图标签（graph label）是 Attributes/map[string]any/*GraphLabel 时，
// 它会收到 "width" 与 "height"（即布局的包围盒）；即便图标签不可写，
// LayoutSize 也能返回同样的数值。
//
// # 忠实性说明
//
// 这份移植有意保留上游的怪癖，因为 mermaid 的渲染是
// 针对它们调校过的：
//
//   - 只有当边跨越多个 rank（层）时才会得到 x/y 标签位置
//     （dagre 会创建一个 "edge-label" dummy node（哑节点））；短边
//     只有 points。
//   - makeSpaceForEdgeLabels 会把 rankdir 与 "TB"/"BT" 做大小写敏感的比较，
//     而其他所有地方都会把它转成小写，所以 'tb'（dagre 自己的默认值）与
//     'TB' 在带标签的边上表现不同。Options
//     会把这个值原样传递，不做任何处理。
//   - 默认的边间距是 20，而不是 dagre 的 README 提到的 10：
//     src/dagre/layout.js 里写的是 `graphDefaults = { ranksep: 50,
//     edgesep: 20, nodesep: 50, rankdir: 'tb' }`。
//
// # 已知差异
//
// 如果一张图的边只有自环（self loop），而它的节点又都位于 cluster（簇）里，
// 那么与 dagre-d3-es 7.0.14 相比，cluster 块的次序可能呈镜像：
// 因为没有真实的边，每种分层在交叉数（crossing count）上都打平，
// 而上游保留的是另一种分层。除此之外（所有参考用例，
// 包括嵌套 cluster 与环）都逐位一致。
//
// # 未移植的部分
//
//   - src/dagre/debug.js（dagre 测试套件使用的 ASCII 布局转储）
//     没有包含在内；Options.DebugTiming 覆盖了来自 util.time 的
//     各阶段耗时统计。
//   - util.successorWeights/predecessorWeights 为保持 API 一致而移植，
//     但布局流水线并不使用它们（上游同样不用）。
//   - dagre-js 层（src/dagre-js：形状绘制、箭头、d3 集成）
//     不在范围内：mermaid 的渲染器自己绘制 SVG。
//
// # 与 JavaScript 实现的一致性验证
//
// 参考数据生成器不属于构建的一部分（见
// dagre/testdata/reference/README.md）。它会安装
// dagre-d3-es@7.0.14，并为 layout_reference_test.go 中的用例
// 转储节点中心点、边上的点以及图尺寸：
//
//	cd /tmp/dagre-ref && npm i dagre-d3-es@7.0.14
//	node dump.mjs out                     # script kept in the README
//	cp out/*.json <repo>/dagre/testdata/reference/
//
// 随后 layout_reference_test.go 会重建同样的图、运行 Layout，
// 并要求每个坐标的误差都在 0.5px 以内。
package dagre

// Point 是二维点（对应 dagre 的 {x, y}）。
type Point struct {
	X float64
	Y float64
}

// NodeLabel 是公开的节点标签。节点也可以用 Attributes map 打标签；
// 这个结构体就是带类型的便捷形式。
type NodeLabel struct {
	Width  float64
	Height float64

	// 输出字段。
	X     float64
	Y     float64
	Rank  int
	Order int
}

// EdgeLabel 是公开的边标签。
type EdgeLabel struct {
	// 输出字段。
	Points []Point
	X      float64
	Y      float64
	// HasXY 报告 dagre 是否分配了标签位置。上游只对跨越多个
	// rank（层）的边这样做。
	HasXY bool

	// 输入字段（全部可选，零值表示 "使用 dagre 的默认值"）。
	Width       float64
	Height      float64
	Minlen      float64
	Weight      float64
	Labelpos    string
	Labeloffset float64
}

// GraphLabel 是图标签（graph label）的带类型形式。Layout 会把 Width/Height
// 写进去，并读取那些 Options 没有覆盖的选项字段。
type GraphLabel struct {
	Rankdir   string
	Nodesep   float64
	Ranksep   float64
	Edgesep   float64
	MarginX   float64
	MarginY   float64
	Ranker    string
	Acyclicer string
	Align     string

	// 输出字段。
	Width  float64
	Height float64
}

// Options 用于配置 Layout。零值表示 "使用 dagre 的默认值"：
// rankdir tb、nodesep 50、ranksep 50、edgesep 20、marginx 0、marginy 0、
// ranker network-simplex、align none、acyclicer dfs。
type Options struct {
	// Rankdir 取 TB、BT、LR 或 RL。dagre 自己的默认值是小写的 "tb"；
	// 该值会原样传递，因为 makeSpaceForEdgeLabels 会做
	// 大小写敏感的比较（见包注释）。
	Rankdir string
	// Nodesep 是同一 rank（层）内节点之间的间距（默认 50）。
	Nodesep float64
	// Ranksep 是相邻 rank（层）之间的间距（默认 50）。
	Ranksep float64
	// Edgesep 是边/边 dummy node 之间的间距（默认 20）。
	Edgesep float64
	// MarginX 与 MarginY 加在绘图四周（默认 0）。
	MarginX float64
	MarginY float64
	// Ranker 取 "network-simplex"（默认）、"tight-tree" 或 "longest-path"。
	Ranker string
	// Align 取 ""、"UL"、"UR"、"DL" 或 "DR"。
	Align string
	// Acyclicer 取 ""（用深度优先搜索求反馈弧集 FAS，这是默认值）
	// 或 "greedy"。
	Acyclicer string
	// DebugTiming 向标准输出打印一张各阶段耗时表。
	DebugTiming bool
}

// DefaultOptions 以 Options 值的形式返回 dagre 的默认配置。
func DefaultOptions() Options {
	return Options{
		Rankdir: "tb",
		Nodesep: 50,
		Ranksep: 50,
		Edgesep: 20,
		Ranker:  "network-simplex",
	}
}

// withDefaults 用 dagre 的默认值填充零值字段。
func (o Options) withDefaults() Options {
	def := DefaultOptions()
	if o.Rankdir == "" {
		o.Rankdir = def.Rankdir
	}
	if o.Nodesep == 0 {
		o.Nodesep = def.Nodesep
	}
	if o.Ranksep == 0 {
		o.Ranksep = def.Ranksep
	}
	if o.Edgesep == 0 {
		o.Edgesep = def.Edgesep
	}
	if o.Ranker == "" {
		o.Ranker = def.Ranker
	}
	return o
}
