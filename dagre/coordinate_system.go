package dagre

import (
	"strings"

	"github.com/xmengnet/go-mermaid/graph"
)

// 移植自 src/dagre/coordinate-system.js（adjust/undo）。布局总是自上而下
// 运行；对其他 rankdir（排列方向）会先交换输入的尺寸再做布局，
// 之后把坐标镜像变换回去。

// coordinateSystemAdjust 把图调整到所请求的 rankdir（排列方向）。
func coordinateSystemAdjust(g *graph.Graph) {
	rankDir := strings.ToLower(graphLabelOf(g).Str("rankdir"))
	if rankDir == "lr" || rankDir == "rl" {
		swapWidthHeight(g)
	}
}

// coordinateSystemUndo 把布局结果镜像回所请求的方向。
func coordinateSystemUndo(g *graph.Graph) {
	rankDir := strings.ToLower(graphLabelOf(g).Str("rankdir"))
	if rankDir == "bt" || rankDir == "rl" {
		reverseY(g)
	}
	if rankDir == "lr" || rankDir == "rl" {
		swapXY(g)
		swapWidthHeight(g)
	}
}

func swapWidthHeight(g *graph.Graph) {
	for _, v := range g.Nodes() {
		swapWidthHeightOne(nodeLabelOf(g, v))
	}
	for _, e := range g.Edges() {
		swapWidthHeightOne(edgeLabel(g, e.V, e.W, e.Name))
	}
}

func swapWidthHeightOne(attrs Attributes) {
	if attrs == nil {
		return
	}
	w := attrs.Float("width")
	attrs.Set("width", attrs.Float("height"))
	attrs.Set("height", w)
}

func reverseY(g *graph.Graph) {
	for _, v := range g.Nodes() {
		reverseYOne(nodeLabelOf(g, v))
	}
	for _, e := range g.Edges() {
		edge := edgeLabel(g, e.V, e.W, e.Name)
		points := edge.Points("points")
		for i := range points {
			points[i].Y = -points[i].Y
		}
		edge.SetPoints("points", points)
		if edge.Has("y") {
			reverseYOne(edge)
		}
	}
}

func reverseYOne(attrs Attributes) {
	if attrs == nil {
		return
	}
	attrs.Set("y", -attrs.Float("y"))
}

func swapXY(g *graph.Graph) {
	for _, v := range g.Nodes() {
		swapXYOne(nodeLabelOf(g, v))
	}
	for _, e := range g.Edges() {
		edge := edgeLabel(g, e.V, e.W, e.Name)
		points := edge.Points("points")
		for i := range points {
			points[i].X, points[i].Y = points[i].Y, points[i].X
		}
		edge.SetPoints("points", points)
		if edge.Has("x") {
			swapXYOne(edge)
		}
	}
}

func swapXYOne(attrs Attributes) {
	if attrs == nil {
		return
	}
	x := attrs.Float("x")
	attrs.Set("x", attrs.Float("y"))
	attrs.Set("y", x)
}
