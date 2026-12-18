package erdiagram

import (
	"fmt"
	"math"
	"strings"

	"github.com/xmengnet/go-mermaid/dagre"
	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// edgeCornerRadius 是 Mermaid 的 DEFAULT_EDGE_CORNER_RADIUS
// （rendering-util/edgeCornerRadius.ts）。Mermaid 用 d3 的 curveBasis 绘制
// ER relationship；本移植版改用 Mermaid 的圆角折线生成器，从而保持相同的
// dagre 路由，同时拐角清晰、便于审查。
const edgeCornerRadius = 5.0

// placedEntity 是布局完成后的一个 entity。
type placedEntity struct {
	box *box
	x   float64
	y   float64
}

// route 是布局完成后的一条 relationship。
type route struct {
	r   *Relationship
	pts []dagre.Point
}

// trimmed 返回两端都已推到 entity 边框上的路由。
func (rt route) trimmed(placed map[string]*placedEntity) []dagre.Point {
	return trimToBoxes(rt.pts, rt.r, placed)
}

// labelPoint 返回 relationship 标签的中心：即已绘制路由的中点，因此标签
// 总落在两个 entity 框的正中间，而不会紧贴其中一个。Mermaid 把标签锚定在
// dagre 的标签虚节点（dummy）上，而对 ER 图产生的路由来说，那正是同一个
// 中点。
func (rt route) labelPoint(placed map[string]*placedEntity) (float64, float64) {
	return routeCenter(rt.trimmed(placed))
}

// 标签背景的内边距：Mermaid 绘制的 ER 标签背景矩形在每一侧都比文本宽 4px、
// 高 2px。
const (
	labelPadX = 4.0
	labelPadY = 2.0
)

// labelSize 返回标签背景框的尺寸。
func labelSize(label string, th render.Theme) (float64, float64) {
	st := text.Style{Family: th.FontFamily, Size: th.FontSize}
	w, h := text.MeasureLines([]string{label}, st)
	if w <= 0 || h <= 0 {
		return 0, 0
	}
	return w + 2*labelPadX, h + 2*labelPadY
}

// drawRelationshipRoute 绘制一条 relationship 连线及其 cardinality 标记。
// 标签由单独一遍（drawRelationshipLabel）绘制，因此它在 entity 表格之后
// 绘制，绝不会被表格埋住。
func drawRelationshipRoute(doc *render.Doc, rt route, placed map[string]*placedEntity, th render.Theme) {
	r := rt.r
	pts := rt.trimmed(placed)
	if len(pts) < 2 {
		return
	}
	extra := ""
	if r.Dashed() {
		// Mermaid 的 `.edge-pattern-dashed { stroke-dasharray: 8,8; }`。
		extra = `stroke-dasharray="8,8"`
	}
	doc.Path(roundedPath(pts, edgeCornerRadius), "none", th.LineStroke, 1, extra)

	bg := orDefault(th.LineLabelBg, "#ffffff")
	if r.Spec.CardB != "" && r.Spec.CardB != MDParent {
		drawCardinality(doc, pts[0], sub(pts[1], pts[0]), r.Spec.CardB, true, th.LineStroke, bg)
	}
	if r.Spec.CardA != "" && r.Spec.CardA != MDParent {
		n := len(pts)
		drawCardinality(doc, pts[n-1], sub(pts[n-1], pts[n-2]), r.Spec.CardA, false, th.LineStroke, bg)
	}
}

// drawRelationshipLabel 把角色（role）文本绘制在以路由中点为中心的不透明
// 背景框上，与 Mermaid 放置 ER 边标签的方式一致（`labelpos: 'c'`）。它是
// 渲染器的最后一遍，因此路由、标记和 entity 表格都无法覆盖这段文本。
func drawRelationshipLabel(doc *render.Doc, rt route, placed map[string]*placedEntity, th render.Theme) {
	label := rt.r.RoleA
	if label == "" {
		return
	}
	bgW, bgH := labelSize(label, th)
	if bgW <= 0 || bgH <= 0 {
		return
	}
	x, y := rt.labelPoint(placed)
	// 使用纯色背景而非 Mermaid 的 0.8 alpha：该框必须遮住下方的路由，
	// 角色文本才能保持可读。
	doc.Rect(x-bgW/2, y-bgH/2, bgW, bgH, 2,
		orDefault(th.LineLabelBg, "#ffffff"), "", 0, "")
	doc.Text(x, y+th.FontSize*0.36, label, render.TextStyle{
		Family: th.FontFamily, Size: th.FontSize, Color: orDefault(th.LineText, "#333333"), Anchor: "middle",
	}, "")
}

// trimToBoxes 把路由的首尾点推到 entity 表格的边框上，以防 dagre 返回了
// 落在框内部的点。
func trimToBoxes(points []dagre.Point, r *Relationship, placed map[string]*placedEntity) []dagre.Point {
	pts := make([]dagre.Point, len(points))
	copy(pts, points)
	if len(pts) < 2 {
		return pts
	}
	if a := placed[r.EntityA]; a != nil && len(pts) > 1 {
		pts[0] = pushOutside(pts[0], a, pts[1])
	}
	if b := placed[r.EntityB]; b != nil && len(pts) > 1 {
		n := len(pts)
		pts[n-1] = pushOutside(pts[n-1], b, pts[n-2])
	}
	return pts
}

// 当 p 落在 pe 的框内部时，pushOutside 沿从框中心指向 p 的方向把 p 移到
// 该框的边界上。
func pushOutside(p dagre.Point, pe *placedEntity, away dagre.Point) dagre.Point {
	hw := pe.box.width / 2
	hh := pe.box.height / 2
	dx := p.X - pe.x
	dy := p.Y - pe.y
	if math.Abs(dx) >= hw || math.Abs(dy) >= hh {
		return p
	}
	if dx == 0 && dy == 0 {
		// 退化情形：朝下一个路由点的方向前进。
		dx = away.X - pe.x
		dy = away.Y - pe.y
		if dx == 0 && dy == 0 {
			return p
		}
	}
	tx, ty := math.Inf(1), math.Inf(1)
	if dx != 0 {
		tx = hw / math.Abs(dx)
	}
	if dy != 0 {
		ty = hh / math.Abs(dy)
	}
	t := math.Min(tx, ty)
	return dagre.Point{X: pe.x + dx*t, Y: pe.y + dy*t}
}

// roundedPath 把路由渲染为以二次曲线连接拐角的直线段，是 Mermaid
// generateRoundedPath（edges.js）的直接移植。
func roundedPath(points []dagre.Point, radius float64) string {
	if len(points) < 2 {
		return ""
	}
	const epsilon = 1e-5
	var b strings.Builder
	size := len(points)
	for i := 0; i < size; i++ {
		curr := points[i]
		switch {
		case i == 0:
			fmt.Fprintf(&b, "M%.2f,%.2f", curr.X, curr.Y)
		case i == size-1:
			fmt.Fprintf(&b, "L%.2f,%.2f", curr.X, curr.Y)
		default:
			prev := points[i-1]
			next := points[i+1]
			dx1, dy1 := curr.X-prev.X, curr.Y-prev.Y
			dx2, dy2 := next.X-curr.X, next.Y-curr.Y
			len1 := math.Hypot(dx1, dy1)
			len2 := math.Hypot(dx2, dy2)
			if len1 < epsilon || len2 < epsilon {
				fmt.Fprintf(&b, "L%.2f,%.2f", curr.X, curr.Y)
				continue
			}
			nx1, ny1 := dx1/len1, dy1/len1
			nx2, ny2 := dx2/len2, dy2/len2
			dot := nx1*nx2 + ny1*ny2
			if dot > 1 {
				dot = 1
			}
			if dot < -1 {
				dot = -1
			}
			angle := math.Acos(dot)
			if angle < epsilon || math.Abs(math.Pi-angle) < epsilon {
				fmt.Fprintf(&b, "L%.2f,%.2f", curr.X, curr.Y)
				continue
			}
			cut := math.Min(radius/math.Sin(angle/2), math.Min(len1/2, len2/2))
			startX := curr.X - nx1*cut
			startY := curr.Y - ny1*cut
			endX := curr.X + nx2*cut
			endY := curr.Y + ny2*cut
			fmt.Fprintf(&b, "L%.2f,%.2f Q%.2f,%.2f %.2f,%.2f",
				startX, startY, curr.X, curr.Y, endX, endY)
		}
	}
	return b.String()
}

// routeCenter 返回路由的中点：即点列表的中间点，列表长度为偶数时取两个
// 中间点的平均值。dagre 会让 ER 边穿过它所跨越的各 rank 的虚节点（当边带
// 标签时还包括标签虚节点），因此这就是两个 entity 框之间的那个点。
func routeCenter(points []dagre.Point) (float64, float64) {
	n := len(points)
	if n == 0 {
		return 0, 0
	}
	if n%2 == 1 {
		return points[n/2].X, points[n/2].Y
	}
	a, b := points[n/2-1], points[n/2]
	return (a.X + b.X) / 2, (a.Y + b.Y) / 2
}

func sub(a, b dagre.Point) dagre.Point {
	return dagre.Point{X: a.X - b.X, Y: a.Y - b.Y}
}
