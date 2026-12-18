package flow

import (
	"math"

	"github.com/xmengnet/go-mermaid/diagram"
	"github.com/xmengnet/go-mermaid/render"
)

// drawStartMarker 在源端画标记，指向源节点外部
// （即沿第一段反向）。
func drawStartMarker(doc *render.Doc, p diagram.Point, dir diagram.Point, kind string, th render.Theme) {
	drawMarker(doc, p, diagram.Point{X: -dir.X, Y: -dir.Y}, kind, th)
}

// drawEndMarker 在目标端画标记，指向目标节点
// （即沿最后一段正向）。
func drawEndMarker(doc *render.Doc, p diagram.Point, dir diagram.Point, kind string, th render.Theme) {
	drawMarker(doc, p, dir, kind, th)
}

func drawMarker(doc *render.Doc, p, dir diagram.Point, kind string, th render.Theme) {
	switch kind {
	case "arrow":
		tip := p
		base := diagram.Point{X: tip.X - dir.X*11, Y: tip.Y - dir.Y*11}
		perp := diagram.Point{X: -dir.Y, Y: dir.X}
		a := diagram.Point{X: base.X + perp.X*5, Y: base.Y + perp.Y*5}
		b := diagram.Point{X: base.X - perp.X*5, Y: base.Y - perp.Y*5}
		doc.Polygon([]render.Point{
			{X: tip.X, Y: tip.Y}, {X: a.X, Y: a.Y}, {X: b.X, Y: b.Y},
		}, th.LineStroke, "", 0, "")
	case "circle":
		c := diagram.Point{X: p.X - dir.X*4, Y: p.Y - dir.Y*4}
		doc.Circle(c.X, c.Y, 4, th.LineLabelBg, th.LineStroke, 1.5, "")
	case "cross":
		c := diagram.Point{X: p.X - dir.X*4, Y: p.Y - dir.Y*4}
		r := 4.0
		doc.Path("M "+num(c.X-r)+" "+num(c.Y-r)+" L "+num(c.X+r)+" "+num(c.Y+r), "none", th.LineStroke, 1.6, "")
		doc.Path("M "+num(c.X-r)+" "+num(c.Y+r)+" L "+num(c.X+r)+" "+num(c.Y-r), "none", th.LineStroke, 1.6, "")
	}
}

// intersectNode 返回从节点中心朝 target 的射线
// 离开节点轮廓的交点。
func intersectNode(n *diagram.Node, target diagram.Point) diagram.Point {
	dx := target.X - n.X
	dy := target.Y - n.Y
	if math.Abs(dx) < 1e-6 && math.Abs(dy) < 1e-6 {
		return diagram.Point{X: n.X, Y: n.Y}
	}
	hw, hh := n.Width/2, n.Height/2
	switch n.Shape {
	case diagram.ShapeCircle, diagram.ShapeDoubleCircle:
		r := math.Min(hw, hh)
		d := math.Hypot(dx, dy)
		return diagram.Point{X: n.X + dx/d*r, Y: n.Y + dy/d*r}
	case diagram.ShapeDiamond:
		d := math.Abs(dx)/hw + math.Abs(dy)/hh
		return diagram.Point{X: n.X + dx/d, Y: n.Y + dy/d}
	case diagram.ShapeStart:
		r := math.Min(hw, hh)
		d := math.Hypot(dx, dy)
		return diagram.Point{X: n.X + dx/d*r, Y: n.Y + dy/d*r}
	default:
		// 矩形求交：沿方向缩放，直到碰到某个轴的
		// 边界。多边形与其包围盒足够接近，
		// 这点差异会被标记遮住。
		tx, ty := math.Inf(1), math.Inf(1)
		if dx != 0 {
			tx = hw / math.Abs(dx)
		}
		if dy != 0 {
			ty = hh / math.Abs(dy)
		}
		t := math.Min(tx, ty)
		return diagram.Point{X: n.X + dx*t, Y: n.Y + dy*t}
	}
}
