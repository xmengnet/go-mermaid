package swimlanes

import (
	"math"
	"strconv"
	"strings"

	"github.com/xmengnet/go-mermaid/diagram"
	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// nodeSize 返回某个形状装下其标签所需的盒子。
//
// 口径与 flow 包一致：标签两个轴都加 nodePadding，矩形每边再加两倍，
// 菱形与圆形按对角线外接放大。
func nodeSize(shape diagram.Shape, lines []string, st text.Style) (w, h float64) {
	lw, lh := text.MeasureLines(lines, st)
	pad := nodePadding
	switch shape {
	case diagram.ShapeDiamond:
		return math.Max(lw+pad*4, 80), math.Max(lh+pad*3, 60)
	case diagram.ShapeCircle:
		d := math.Max(lw+pad*4, lh+pad*4)
		return d, d
	case diagram.ShapeDoubleCircle:
		d := math.Max(lw+pad*5, lh+pad*5)
		return d, d
	case diagram.ShapeStart:
		return 20, 20
	case diagram.ShapeEnd:
		return 24, 24
	case diagram.ShapeFork:
		return 80, 10
	case diagram.ShapeSubroutine:
		return lw + pad*4 + 12, lh + pad*2
	case diagram.ShapeCylinder:
		return lw + pad*4, lh + pad*3.4
	case diagram.ShapeHexagon, diagram.ShapeParallelogram, diagram.ShapeParallelogramAlt,
		diagram.ShapeTrapezoid, diagram.ShapeTrapezoidAlt, diagram.ShapeAsymmetric:
		return lw + pad*5, lh + pad*2
	default:
		return lw + pad*4, lh + pad*2
	}
}

// nodeColors 解析节点的填充、描边与文字颜色，允许 style/classDef 覆盖。
func nodeColors(n *diagram.Node, th render.Theme) (fill, stroke, textColor string, strokeWidth float64, dash string) {
	fill, stroke, textColor = th.NodeFill, th.NodeStroke, th.NodeText
	strokeWidth = 1.5
	if v := n.Styles["fill"]; v != "" {
		fill = v
	}
	if v := n.Styles["stroke"]; v != "" {
		stroke = v
	}
	if v := n.Styles["color"]; v != "" {
		textColor = v
	}
	if v := n.Styles["stroke-width"]; v != "" {
		strokeWidth = parsePx(v, strokeWidth)
	}
	if v := n.Styles["stroke-dasharray"]; v != "" {
		dash = v
	}
	return fill, stroke, textColor, strokeWidth, dash
}

// drawNode 在布局好的中心位置画一个节点。
func drawNode(doc *render.Doc, n *diagram.Node, th render.Theme) {
	x, y, w, h := n.X, n.Y, n.Width, n.Height
	fill, stroke, textColor, strokeWidth, dash := nodeColors(n, th)
	extra := ` class="swimlane-node"`
	if dash != "" {
		extra = ` stroke-dasharray="` + dash + `"` + extra
	}
	switch n.Shape {
	case diagram.ShapeRounded:
		doc.Rect(x-w/2, y-h/2, w, h, 5, fill, stroke, strokeWidth, extra)
	case diagram.ShapeStadium:
		doc.Rect(x-w/2, y-h/2, w, h, h/2, fill, stroke, strokeWidth, extra)
	case diagram.ShapeSubroutine:
		doc.Rect(x-w/2, y-h/2, w, h, 0, fill, stroke, strokeWidth, extra)
		doc.Path(linePath(x-w/2+5, y-h/2, x-w/2+5, y+h/2), "none", stroke, strokeWidth, "")
		doc.Path(linePath(x+w/2-5, y-h/2, x+w/2-5, y+h/2), "none", stroke, strokeWidth, "")
	case diagram.ShapeCylinder:
		drawCylinder(doc, x, y, w, h, fill, stroke, strokeWidth)
	case diagram.ShapeCircle:
		doc.Circle(x, y, math.Min(w, h)/2, fill, stroke, strokeWidth, extra)
	case diagram.ShapeDoubleCircle:
		r := math.Min(w, h) / 2
		doc.Circle(x, y, r, fill, stroke, strokeWidth, extra)
		doc.Circle(x, y, r-4, "none", stroke, strokeWidth, "")
	case diagram.ShapeStart:
		doc.Circle(x, y, math.Min(w, h)/2, stroke, "", 0, "")
	case diagram.ShapeEnd:
		r := math.Min(w, h) / 2
		doc.Circle(x, y, r, "none", stroke, strokeWidth, "")
		doc.Circle(x, y, r-3, "none", stroke, strokeWidth, "")
	case diagram.ShapeFork:
		doc.Rect(x-w/2, y-h/2, w, h, 0, stroke, "", 0, "")
	case diagram.ShapeDiamond:
		doc.Polygon([]render.Point{
			{X: x, Y: y - h/2}, {X: x + w/2, Y: y},
			{X: x, Y: y + h/2}, {X: x - w/2, Y: y},
		}, fill, stroke, strokeWidth, extra)
	case diagram.ShapeHexagon:
		inset := math.Min(w/4, h/2)
		doc.Polygon([]render.Point{
			{X: x - w/2, Y: y}, {X: x - w/2 + inset, Y: y - h/2},
			{X: x + w/2 - inset, Y: y - h/2}, {X: x + w/2, Y: y},
			{X: x + w/2 - inset, Y: y + h/2}, {X: x - w/2 + inset, Y: y + h/2},
		}, fill, stroke, strokeWidth, extra)
	case diagram.ShapeParallelogram:
		skew := math.Min(w/4, h)
		doc.Polygon([]render.Point{
			{X: x - w/2 + skew, Y: y - h/2}, {X: x + w/2, Y: y - h/2},
			{X: x + w/2 - skew, Y: y + h/2}, {X: x - w/2, Y: y + h/2},
		}, fill, stroke, strokeWidth, extra)
	case diagram.ShapeParallelogramAlt:
		skew := math.Min(w/4, h)
		doc.Polygon([]render.Point{
			{X: x - w/2, Y: y - h/2}, {X: x + w/2 - skew, Y: y - h/2},
			{X: x + w/2, Y: y + h/2}, {X: x - w/2 + skew, Y: y + h/2},
		}, fill, stroke, strokeWidth, extra)
	case diagram.ShapeTrapezoid:
		inset := math.Min(w/4, h)
		doc.Polygon([]render.Point{
			{X: x - w/2 + inset, Y: y - h/2}, {X: x + w/2 - inset, Y: y - h/2},
			{X: x + w/2, Y: y + h/2}, {X: x - w/2, Y: y + h/2},
		}, fill, stroke, strokeWidth, extra)
	case diagram.ShapeTrapezoidAlt:
		inset := math.Min(w/4, h)
		doc.Polygon([]render.Point{
			{X: x - w/2, Y: y - h/2}, {X: x + w/2, Y: y - h/2},
			{X: x + w/2 - inset, Y: y + h/2}, {X: x - w/2 + inset, Y: y + h/2},
		}, fill, stroke, strokeWidth, extra)
	case diagram.ShapeAsymmetric:
		inset := math.Min(w/4, h)
		doc.Polygon([]render.Point{
			{X: x - w/2, Y: y - h/2}, {X: x + w/2 - inset, Y: y - h/2},
			{X: x + w/2, Y: y}, {X: x + w/2 - inset, Y: y + h/2},
			{X: x - w/2, Y: y + h/2},
		}, fill, stroke, strokeWidth, extra)
	default:
		doc.Rect(x-w/2, y-h/2, w, h, 0, fill, stroke, strokeWidth, extra)
	}

	if len(n.Lines) == 0 {
		return
	}
	size := th.FontSize
	if v := n.Styles["font-size"]; v != "" {
		size = parsePx(v, size)
	}
	doc.TextLines(x, y, n.Lines, render.TextStyle{
		Family: th.FontFamily, Size: size, Color: textColor, Anchor: "middle",
	}, "")
}

// drawCylinder 画数据库圆柱：顶部椭圆 + 两侧竖线 + 底部弧。
func drawCylinder(doc *render.Doc, x, y, w, h float64, fill, stroke string, strokeWidth float64) {
	ry := math.Min(h/6, 12)
	top := y - h/2
	bottom := y + h/2
	doc.Path(
		"M "+num(x-w/2)+" "+num(top+ry)+
			" A "+num(w/2)+" "+num(ry)+" 0 0 1 "+num(x+w/2)+" "+num(top+ry)+
			" L "+num(x+w/2)+" "+num(bottom-ry)+
			" A "+num(w/2)+" "+num(ry)+" 0 0 1 "+num(x-w/2)+" "+num(bottom-ry)+
			" Z",
		fill, stroke, strokeWidth, "")
	doc.Path(
		"M "+num(x-w/2)+" "+num(top+ry)+
			" A "+num(w/2)+" "+num(ry)+" 0 0 0 "+num(x+w/2)+" "+num(top+ry),
		"none", stroke, strokeWidth, "")
}

// linePath 返回一条直线的 path 数据。
func linePath(x1, y1, x2, y2 float64) string {
	return "M " + num(x1) + " " + num(y1) + " L " + num(x2) + " " + num(y2)
}

// num 把浮点数格式化成 SVG 坐标。
func num(f float64) string {
	return strconv.FormatFloat(f, 'f', 2, 64)
}

// parsePx 解析 `12px` / `12` 这类长度值，失败时返回 fallback。
func parsePx(s string, fallback float64) float64 {
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "px"))
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return fallback
	}
	return v
}
