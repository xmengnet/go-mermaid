package classdiagram

import (
	"fmt"
	"math"
	"strings"

	"github.com/xmengnet/go-mermaid/dagre"
	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// Marker 的几何形状取自 classRenderer.js 的 insertMarkers：每个 marker
// 的 path 长 18 单位、高 12 单位，位于 20x28 的 viewBox 中，SVG 按 1:1
// 绘制。尖端落在 class 方框的边框上，形状其余部分
// 沿关系方向排布，效果等同于 `orient="auto"` 配 `refX=0`。
const (
	markerLength = 17.0
	markerHalf   = 6.0
)

// drawRelation 绘制折线以及两端的 marker，作用同
// 对应上游 svgDraw.drawEdge。
func drawRelation(doc *render.Doc, rel *Relation, pts []diagramPoint, th render.Theme) {
	drawRelationLine(doc, rel, pts, th)
	drawRelationMarkers(doc, rel, pts, th)
}

// drawRelationLine 只绘制关系路径本身，它是整张图
// 最底层的图层。
func drawRelationLine(doc *render.Doc, rel *Relation, pts []diagramPoint, th render.Theme) {
	extra := ""
	if rel.Line == LineDotted {
		extra = "stroke-dasharray=\"3 3\""
	}
	doc.Path(smoothPath(pts), "none", th.LineStroke, 1, extra)
}

// drawRelationMarkers 在两端绘制继承 / 组合 / 聚合 /
// 依赖关系的字形。这些字形画在基数底板之后，
// 这样 "0..*" 的背景就不会啃掉空心三角形的一部分；
// 但仍画在 class 方框之前，由方框在边框处裁掉尖端。
func drawRelationMarkers(doc *render.Doc, rel *Relation, pts []diagramPoint, th render.Theme) {
	if rel.Type1 != RelNone {
		drawMarker(doc, rel.Type1, pts[0], direction(pts[0], pts[1]), th)
	}
	if rel.Type2 != RelNone {
		last := len(pts) - 1
		drawMarker(doc, rel.Type2, pts[last], direction(pts[last], pts[last-1]), th)
	}
}

// drawMarker 绘制关系的一端。dir 从尖端指向关系内部，
// 也就是背离该 marker 所装饰的那个类。
func drawMarker(doc *render.Doc, t RelationType, tip diagramPoint, dir diagramPoint, th render.Theme) {
	perp := diagramPoint{-dir.y, dir.x}
	at := func(dist, side float64) diagramPoint {
		return diagramPoint{
			x: tip.x + dir.x*dist + perp.x*side,
			y: tip.y + dir.y*dist + perp.y*side,
		}
	}
	poly := func(points ...diagramPoint) string {
		var b strings.Builder
		for i, p := range points {
			if i == 0 {
				fmt.Fprintf(&b, "M%.2f,%.2f", p.x, p.y)
			} else {
				fmt.Fprintf(&b, " L%.2f,%.2f", p.x, p.y)
			}
		}
		b.WriteString(" Z")
		return b.String()
	}
	switch t {
	case RelExtension:
		// 空心三角形：`M 1,7 L18,13 V 1 Z`。
		doc.Path(poly(tip, at(markerLength, markerHalf), at(markerLength, -markerHalf)),
			"none", th.LineStroke, 1, "")
	case RelComposition:
		// 实心菱形：`M 18,7 L9,13 L1,7 L9,1 Z`。
		doc.Path(poly(tip, at(markerLength/2, markerHalf), at(markerLength, 0), at(markerLength/2, -markerHalf)),
			th.LineStroke, th.LineStroke, 1, "")
	case RelAggregation:
		// 空心菱形。
		doc.Path(poly(tip, at(markerLength/2, markerHalf), at(markerLength, 0), at(markerLength/2, -markerHalf)),
			th.NodeFill, th.LineStroke, 1, "")
	case RelDependency:
		// 实心开放箭头：`M 18,7 L9,13 L14,7 L9,1 Z`。
		doc.Path(poly(tip, at(12, markerHalf), at(9, 0), at(12, -markerHalf)),
			th.LineStroke, th.LineStroke, 1, "")
	case RelLollipop:
		doc.Circle(tip.x+dir.x*6, tip.y+dir.y*6, 5, th.NodeFill, th.LineStroke, 1, "")
	}
}

// direction 返回从 a 指向 b 的单位向量。
func direction(from, to diagramPoint) diagramPoint {
	dx, dy := to.x-from.x, to.y-from.y
	n := math.Hypot(dx, dy)
	if n == 0 {
		return diagramPoint{0, -1}
	}
	return diagramPoint{dx / n, dy / n}
}

// clipToBox 把 p 沿 next 的方向移动到目标方框的边框上，
// 这样关系线总是停在 class 方框边界处，而不会
// 扎进方框内部（等价于 dagre 的 assignNodeIntersects）。
func clipToBox(p, next diagramPoint, lbl *dagre.NodeLabel) diagramPoint {
	if lbl == nil || lbl.Width <= 0 || lbl.Height <= 0 {
		return p
	}
	dx, dy := next.x-lbl.X, next.y-lbl.Y
	if dx == 0 && dy == 0 {
		return p
	}
	hw, hh := lbl.Width/2, lbl.Height/2
	t := math.Inf(1)
	if dx != 0 {
		t = math.Min(t, hw/math.Abs(dx))
	}
	if dy != 0 {
		t = math.Min(t, hh/math.Abs(dy))
	}
	if math.IsInf(t, 1) {
		return p
	}
	return diagramPoint{x: lbl.X + dx*t, y: lbl.Y + dy*t}
}

// smoothPath 用这些点构造一条 Catmull-Rom 样条。dagre 对每条关系
// 只返回少量拐点；用样条串起它们就能复现 Mermaid 的
// curveBasis 观感，同时不会越过 class 方框。
func smoothPath(pts []diagramPoint) string {
	pts = dedupePoints(pts)
	if len(pts) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "M%.2f,%.2f", pts[0].x, pts[0].y)
	if len(pts) == 2 {
		fmt.Fprintf(&b, " L%.2f,%.2f", pts[1].x, pts[1].y)
		return b.String()
	}
	for i := 0; i+1 < len(pts); i++ {
		p0 := pts[i]
		if i > 0 {
			p0 = pts[i-1]
		}
		p1, p2 := pts[i], pts[i+1]
		p3 := p2
		if i+2 < len(pts) {
			p3 = pts[i+2]
		}
		c1 := diagramPoint{p1.x + (p2.x-p0.x)/6, p1.y + (p2.y-p0.y)/6}
		c2 := diagramPoint{p2.x - (p3.x-p1.x)/6, p2.y - (p3.y-p1.y)/6}
		fmt.Fprintf(&b, " C%.2f,%.2f %.2f,%.2f %.2f,%.2f", c1.x, c1.y, c2.x, c2.y, p2.x, p2.y)
	}
	return b.String()
}

// selfLoop 为类指向自身的关系返回一个小环，
// 这类自环 dagre 会在布局前去掉。
func selfLoop(lbl *dagre.NodeLabel) []diagramPoint {
	right := lbl.X + lbl.Width/2
	return []diagramPoint{
		{x: right, y: lbl.Y - 8},
		{x: right + 24, y: lbl.Y - 16},
		{x: right + 24, y: lbl.Y + 16},
		{x: right, y: lbl.Y + 8},
	}
}

// midpoint 返回折线中点，行为参考
// 对应上游 utils.calcLabelPosition。
func midpoint(pts []diagramPoint) (float64, float64) {
	if len(pts) == 0 {
		return 0, 0
	}
	if len(pts) == 1 {
		return pts[0].x, pts[0].y
	}
	total := 0.0
	for i := 0; i+1 < len(pts); i++ {
		total += math.Hypot(pts[i+1].x-pts[i].x, pts[i+1].y-pts[i].y)
	}
	if total == 0 {
		return pts[0].x, pts[0].y
	}
	remaining := total / 2
	for i := 0; i+1 < len(pts); i++ {
		seg := math.Hypot(pts[i+1].x-pts[i].x, pts[i+1].y-pts[i].y)
		if remaining <= seg && seg > 0 {
			t := remaining / seg
			return pts[i].x + (pts[i+1].x-pts[i].x)*t, pts[i].y + (pts[i+1].y-pts[i].y)*t
		}
		remaining -= seg
	}
	last := pts[len(pts)-1]
	return last.x, last.y
}

// drawLabel 按 Mermaid 的做法给边标签画出背景方框，
// 让底下的关系线依然清晰可读。
func drawLabel(doc *render.Doc, l *routeLabel, th render.Theme) {
	x0 := l.x - l.w/2
	y0 := l.y - l.h/2
	doc.Rect(x0, y0, l.w, l.h, 2, th.LineLabelBg, "", 0, "")
	doc.Text(l.x, l.y+classFontSize*0.36, l.text, render.TextStyle{
		Family: th.FontFamily, Size: classFontSize, Color: th.LineText, Anchor: "middle",
	}, "")
}

// drawCardinalities 按 utils.calcCardinalityPosition 的方式摆放
// "1" / "0..*" 文本，但会按线段长度做钳制，
// 这样很短的关系也不会把文字挤到 class 方框上。
func drawCardinalities(doc *render.Doc, rel *Relation, pts []diagramPoint, st render.TextStyle, th render.Theme) {
	if rel.Cardinality1 != "" {
		x, y := cardinalityPosition(rel.Type1 != RelNone, pts, true)
		drawCardinality(doc, x, y, rel.Cardinality1, st, th)
	}
	if rel.Cardinality2 != "" {
		x, y := cardinalityPosition(rel.Type2 != RelNone, pts, false)
		drawCardinality(doc, x, y, rel.Cardinality2, st, th)
	}
}

// drawCardinality 绘制一个 "1" / "0..*" 标记。它居中对齐在
// 关系线上，因此需要一块不透明底板：没有底板，关系线会
// 直接从数字中间穿过。
func drawCardinality(doc *render.Doc, x, y float64, s string, st render.TextStyle, th render.Theme) {
	doc.Text(x, y, s, st, "")
}

// drawCardinalityPlates 为每个基数标签绘制不透明底板，
// 且画在关系 marker 与 class 方框之前。
func drawCardinalityPlates(doc *render.Doc, rel *Relation, pts []diagramPoint, st render.TextStyle, th render.Theme) {
	if rel.Cardinality1 != "" {
		x, y := cardinalityPosition(rel.Type1 != RelNone, pts, true)
		drawTextPlate(doc, x, y, rel.Cardinality1, st, th)
	}
	if rel.Cardinality2 != "" {
		x, y := cardinalityPosition(rel.Type2 != RelNone, pts, false)
		drawTextPlate(doc, x, y, rel.Cardinality2, st, th)
	}
}

// drawTextPlate 为基线在 y 处的标签绘制不透明底板。
func drawTextPlate(doc *render.Doc, cx, baseline float64, s string, st render.TextStyle, th render.Theme) {
	size := st.Size
	if size <= 0 {
		size = classFontSize
	}
	w := text.Measure(s, text.Style{Family: st.Family, Size: size, Bold: st.Bold})
	doc.Rect(cx-w/2-labelPlatePadX, baseline-size*0.80-labelPlatePadY,
		w+2*labelPlatePadX, size*1.02+2*labelPlatePadY, 2, th.LineLabelBg, "", 0, "")
}

// 标签底板的内边距：足够容纳 1px 的关系线。
const (
	labelPlatePadX = 3.0
	labelPlatePadY = 1.5
)

func cardinalityPosition(hasMarker bool, pts []diagramPoint, first bool) (float64, float64) {
	if len(pts) < 2 {
		if len(pts) == 1 {
			return pts[0].x, pts[0].y
		}
		return 0, 0
	}
	ordered := make([]diagramPoint, len(pts))
	copy(ordered, pts)
	if !first {
		for i, j := 0, len(ordered)-1; i < j; i, j = i+1, j-1 {
			ordered[i], ordered[j] = ordered[j], ordered[i]
		}
	}
	seg := math.Hypot(ordered[1].x-ordered[0].x, ordered[1].y-ordered[0].y)
	if seg <= 0 {
		return ordered[0].x, ordered[0].y
	}
	distance := math.Min(25, seg*0.45)
	if hasMarker && distance < markerLength+8 {
		// 让标签避开 marker 字形：空心三角形长 17 单位，
		// 基数标签一旦压在它上面、又带了自己的背景，
		// 就会变得不可读。
		distance = math.Min(markerLength+8, seg*0.9)
	}
	center := pointAlong(ordered, distance)
	angle := math.Atan2(ordered[0].y-center.y, ordered[0].x-center.x)
	d := 5.0
	if hasMarker {
		d = 10
	}
	return math.Sin(angle)*d + center.x,
		-math.Cos(angle)*d + center.y
}

// pointAlong 沿折线行走 distance 个单位，实现参考
// 对应上游 utils.calculatePoint。
func pointAlong(pts []diagramPoint, distance float64) diagramPoint {
	if len(pts) == 0 {
		return diagramPoint{}
	}
	remaining := distance
	prev := pts[0]
	for _, p := range pts[1:] {
		seg := math.Hypot(p.x-prev.x, p.y-prev.y)
		if seg == 0 {
			return prev
		}
		if seg < remaining {
			remaining -= seg
			prev = p
			continue
		}
		t := remaining / seg
		return diagramPoint{prev.x + (p.x-prev.x)*t, prev.y + (p.y-prev.y)*t}
	}
	return pts[len(pts)-1]
}

// dedupePoints 丢弃与前一个点重复的点。当一条路径被裁剪到
// 某个拐点已经贴住的方框边框时就会出现这种重复；
// 穿过重复点的样条会打结（kink）。
func dedupePoints(pts []diagramPoint) []diagramPoint {
	if len(pts) < 2 {
		return pts
	}
	out := make([]diagramPoint, 0, len(pts))
	out = append(out, pts[0])
	for _, p := range pts[1:] {
		prev := out[len(out)-1]
		if math.Hypot(p.x-prev.x, p.y-prev.y) < 0.5 {
			continue
		}
		out = append(out, p)
	}
	if len(out) == 1 && len(pts) > 1 {
		out = append(out, pts[len(pts)-1])
	}
	return out
}
