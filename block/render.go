package block

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// 排版常量。字号与留白对齐上游 block 的默认主题，块内边距取 flowchart
// 节点的 15/10，保证标签不贴边。
const (
	titleFontSize      = 16.0
	labelFontSize      = 13.0
	compositeLabelSize = 11.0
	edgeLabelSize      = 12.0
	nodePaddingX       = 15.0
	nodePaddingY       = 10.0
	minBlockWidth      = 40.0
	minBlockHeight     = 30.0
	maxLabelWidth      = 160.0
	diagramMargin      = 8.0
)

// Render 把块图绘制成 SVG。
//
// 布局完全复刻上游 block/layout.ts 的网格算法：复合块按 `columns` 把
// 子块排进网格，同一复合块内的子块被拉伸到同一宽度（按 widthInColumns
// 倍数）与同一高度，行高取该行最大高度。输出只使用 render.Doc 的
// rect / circle / ellipse / path / polygon / polyline / text / group，
// 可通过 internal/svgtest 的白名单校验。颜色取 render.Theme 字段与
// th.Palette，深浅主题下都保持可读。
func Render(d *Diagram, th render.Theme) (string, error) {
	if d == nil {
		return "", fmt.Errorf("block: nil diagram")
	}
	if d.Root == nil {
		return render.EmptySVG(), nil
	}
	th = normalizeTheme(th)
	d.Config = d.Config.normalized()
	d.index()

	r := &renderer{d: d, th: th, padding: d.Config.Padding}
	r.measure(d.Root)
	minX, minY, maxX, maxY := d.layout()

	title := strings.TrimSpace(d.Title)
	if len(d.Root.Children) == 0 && title == "" {
		return render.EmptySVG(), nil
	}

	doc := render.NewDoc()
	r.drawBlock(doc, d.Root)
	for _, e := range d.Edges {
		r.drawEdge(doc, e)
	}

	if title != "" {
		titleH := titleFontSize * 1.8
		cx := (minX + maxX) / 2
		baseline := minY - titleH/2 + titleFontSize*0.36
		doc.Text(cx, baseline, title, render.TextStyle{
			Family: th.FontFamily, Size: titleFontSize, Bold: true,
			Color: th.NodeText, Anchor: "middle",
		}, `class="block-title"`)
		tw := text.Measure(title, text.Style{Family: th.FontFamily, Size: titleFontSize, Bold: true})
		if cx-tw/2 < minX {
			minX = cx - tw/2
		}
		if cx+tw/2 > maxX {
			maxX = cx + tw/2
		}
		minY -= titleH
	}

	minX -= diagramMargin
	minY -= diagramMargin
	maxX += diagramMargin
	maxY += diagramMargin
	doc.MinX, doc.MinY = minX, minY
	doc.SetSize(maxX-minX, maxY-minY)
	return doc.String(), nil
}

// renderer 持有一次渲染所需的上下文。
type renderer struct {
	d       *Diagram
	th      render.Theme
	padding float64
}

// normalizeTheme 补齐主题里缺省的字段。
func normalizeTheme(th render.Theme) render.Theme {
	if th.FontFamily == "" {
		th.FontFamily = text.DefaultFamily
	}
	if th.FontSize <= 0 {
		th.FontSize = 13
	}
	fb := render.DefaultTheme(th.Dark)
	if th.NodeFill == "" {
		th.NodeFill = fb.NodeFill
	}
	if th.NodeStroke == "" {
		th.NodeStroke = fb.NodeStroke
	}
	if th.NodeText == "" {
		th.NodeText = fb.NodeText
	}
	if th.LineStroke == "" {
		th.LineStroke = fb.LineStroke
	}
	if th.LineText == "" {
		th.LineText = fb.LineText
	}
	if th.LineLabelBg == "" {
		th.LineLabelBg = fb.LineLabelBg
	}
	if th.ClusterFill == "" {
		th.ClusterFill = fb.ClusterFill
	}
	if th.ClusterStroke == "" {
		th.ClusterStroke = fb.ClusterStroke
	}
	if th.ClusterText == "" {
		th.ClusterText = fb.ClusterText
	}
	if len(th.Palette) == 0 {
		th.Palette = fb.Palette
	}
	return th
}

// measure 自底向上测量叶子块的尺寸，复合块的尺寸留给布局阶段计算。
func (r *renderer) measure(b *Block) {
	if b.Shape == ShapeComposite {
		for _, c := range b.Children {
			r.measure(c)
		}
		if strings.TrimSpace(b.Label) != "" {
			b.headerH = compositeLabelSize * 1.6
		}
		return
	}
	if b.Shape == ShapeSpace {
		b.W, b.H = 0, 0
		return
	}
	st := text.Style{Family: r.th.FontFamily, Size: labelFontSize}
	lines := text.Wrap(b.Label, st, maxLabelWidth)
	w, h := text.MeasureLines(lines, st)
	b.Lines = lines
	b.FontSize = labelFontSize
	b.W = w + 2*nodePaddingX
	b.H = h + 2*nodePaddingY
	if b.W < minBlockWidth {
		b.W = minBlockWidth
	}
	if b.H < minBlockHeight {
		b.H = minBlockHeight
	}
	switch b.Shape {
	case ShapeCircle, ShapeDoubleCircle:
		side := math.Max(b.W, b.H) * 1.1
		b.W, b.H = side, side
	case ShapeDiamond:
		b.W *= 1.4
		b.H *= 1.4
	case ShapeHexagon:
		b.W *= 1.2
	case ShapeLeanRight, ShapeLeanLeft, ShapeTrapezoid, ShapeInvTrapezoid, ShapeRectLeftInvArrow:
		b.W *= 1.15
	case ShapeBlockArrow:
		b.W *= 1.3
	}
}

// drawBlock 深度优先绘制块：先画容器，再画子块。
func (r *renderer) drawBlock(doc *render.Doc, b *Block) {
	if b.ID != "root" {
		switch b.Shape {
		case ShapeComposite:
			r.drawComposite(doc, b)
		case ShapeSpace:
			// 空格块只占位，不绘制。
		default:
			r.drawLeaf(doc, b)
		}
	}
	for _, c := range b.Children {
		r.drawBlock(doc, c)
	}
}

// drawComposite 绘制复合块容器：调色板描边 + 半透明填充 + 左上角标题。
func (r *renderer) drawComposite(doc *render.Doc, b *Block) {
	fill, stroke := r.compositeColors(b)
	x, y := b.X-b.W/2, b.Y-b.H/2
	extra := `class="block-composite"`
	if b.ColorIndex >= 0 {
		extra += fmt.Sprintf(` data-color-id="color-%d" fill-opacity="0.10"`, b.ColorIndex)
	}
	doc.Rect(x, y, b.W, b.H, 4, fill, stroke, 1.5, extra)
	if strings.TrimSpace(b.Label) == "" {
		return
	}
	maxW := b.W - r.padding
	lines, size := fitText(b.Label, maxW, compositeLabelSize*1.4, r.th.FontFamily, compositeLabelSize)
	if len(lines) == 0 {
		return
	}
	baseline := y + r.padding/2 + size*0.8
	doc.Text(x+r.padding/2, baseline, lines[0], render.TextStyle{
		Family: r.th.FontFamily, Size: size, Color: r.th.ClusterText, Anchor: "start",
	}, `class="block-composite-label"`)
}

// compositeColors 返回复合块的填充与描边：优先取调色板槽位，其次取
// 主题的 cluster 颜色，最后被 style 语句覆盖。
func (r *renderer) compositeColors(b *Block) (fill, stroke string) {
	fill = r.th.ClusterFill
	stroke = r.th.ClusterStroke
	if b.ColorIndex >= 0 && len(r.th.Palette) > 0 {
		c := r.th.Palette[b.ColorIndex%len(r.th.Palette)]
		fill, stroke = c, c
	}
	if v, ok := b.Styles["fill"]; ok {
		fill = v
	}
	if v, ok := b.Styles["stroke"]; ok {
		stroke = v
	}
	return fill, stroke
}

// leafStyle 解析叶子块的填充、描边、文字颜色、线宽与虚线。
func (r *renderer) leafStyle(b *Block) (fill, stroke, textColor string, strokeWidth float64, dash string) {
	fill = r.th.NodeFill
	stroke = r.th.NodeStroke
	textColor = r.th.NodeText
	strokeWidth = 1
	if v, ok := b.Styles["fill"]; ok {
		fill = v
	}
	if v, ok := b.Styles["stroke"]; ok {
		stroke = v
	}
	if v, ok := b.Styles["color"]; ok {
		textColor = v
	}
	if v, ok := b.Styles["stroke-width"]; ok {
		if f, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(v), "px"), 64); err == nil && f > 0 {
			strokeWidth = f
		}
	}
	if v, ok := b.Styles["stroke-dasharray"]; ok {
		dash = v
	}
	return fill, stroke, textColor, strokeWidth, dash
}

// drawLeaf 绘制一个叶子块。
func (r *renderer) drawLeaf(doc *render.Doc, b *Block) {
	fill, stroke, textColor, sw, dash := r.leafStyle(b)
	x, y := b.X-b.W/2, b.Y-b.H/2
	extra := `class="block-node"`
	if dash != "" {
		extra += ` stroke-dasharray="` + dash + `"`
	}
	switch b.Shape {
	case ShapeRound:
		doc.Rect(x, y, b.W, b.H, 5, fill, stroke, sw, extra)
	case ShapeStadium:
		doc.Rect(x, y, b.W, b.H, b.H/2, fill, stroke, sw, extra)
	case ShapeSubroutine:
		doc.Rect(x, y, b.W, b.H, 0, fill, stroke, sw, extra)
		doc.Polyline([]render.Point{{X: x + 6, Y: y}, {X: x + 6, Y: y + b.H}}, stroke, sw, "")
		doc.Polyline([]render.Point{{X: x + b.W - 6, Y: y}, {X: x + b.W - 6, Y: y + b.H}}, stroke, sw, "")
	case ShapeCylinder:
		r.drawCylinder(doc, b, fill, stroke, sw, extra)
	case ShapeCircle:
		doc.Circle(b.X, b.Y, math.Min(b.W, b.H)/2, fill, stroke, sw, extra)
	case ShapeDoubleCircle:
		rad := math.Min(b.W, b.H) / 2
		doc.Circle(b.X, b.Y, rad, fill, stroke, sw, extra)
		doc.Circle(b.X, b.Y, math.Max(rad-4, 1), "none", stroke, sw, "")
	case ShapeDiamond:
		doc.Polygon([]render.Point{
			{X: b.X, Y: y}, {X: x + b.W, Y: b.Y}, {X: b.X, Y: y + b.H}, {X: x, Y: b.Y},
		}, fill, stroke, sw, extra)
	case ShapeHexagon:
		inset := b.W * 0.15
		doc.Polygon([]render.Point{
			{X: x + inset, Y: y}, {X: x + b.W - inset, Y: y}, {X: x + b.W, Y: b.Y},
			{X: x + b.W - inset, Y: y + b.H}, {X: x + inset, Y: y + b.H}, {X: x, Y: b.Y},
		}, fill, stroke, sw, extra)
	case ShapeLeanRight:
		inset := b.W * 0.15
		doc.Polygon([]render.Point{
			{X: x + inset, Y: y}, {X: x + b.W, Y: y}, {X: x + b.W - inset, Y: y + b.H}, {X: x, Y: y + b.H},
		}, fill, stroke, sw, extra)
	case ShapeLeanLeft:
		inset := b.W * 0.15
		doc.Polygon([]render.Point{
			{X: x, Y: y}, {X: x + b.W - inset, Y: y}, {X: x + b.W, Y: y + b.H}, {X: x + inset, Y: y + b.H},
		}, fill, stroke, sw, extra)
	case ShapeTrapezoid:
		inset := b.W * 0.15
		doc.Polygon([]render.Point{
			{X: x + inset, Y: y}, {X: x + b.W - inset, Y: y}, {X: x + b.W, Y: y + b.H}, {X: x, Y: y + b.H},
		}, fill, stroke, sw, extra)
	case ShapeInvTrapezoid:
		inset := b.W * 0.15
		doc.Polygon([]render.Point{
			{X: x, Y: y}, {X: x + b.W, Y: y}, {X: x + b.W - inset, Y: y + b.H}, {X: x + inset, Y: y + b.H},
		}, fill, stroke, sw, extra)
	case ShapeRectLeftInvArrow:
		inset := b.W * 0.2
		doc.Polygon([]render.Point{
			{X: x + inset, Y: y}, {X: x + b.W, Y: y}, {X: x + b.W, Y: y + b.H},
			{X: x + inset, Y: y + b.H}, {X: x, Y: b.Y},
		}, fill, stroke, sw, extra)
	case ShapeBlockArrow:
		r.drawBlockArrow(doc, b, fill, stroke, sw, extra)
	default:
		doc.Rect(x, y, b.W, b.H, 0, fill, stroke, sw, extra)
	}
	r.drawLabel(doc, b, textColor)
}

// drawCylinder 绘制圆柱：闭合轮廓 + 顶部前沿弧线。
func (r *renderer) drawCylinder(doc *render.Doc, b *Block, fill, stroke string, sw float64, extra string) {
	x, y := b.X-b.W/2, b.Y-b.H/2
	rx, ry := b.W/2, math.Min(b.H*0.18, 12)
	d := fmt.Sprintf("M %s %s A %s %s 0 0 1 %s %s L %s %s A %s %s 0 0 1 %s %s Z",
		render.Number(x), render.Number(y+ry),
		render.Number(rx), render.Number(ry), render.Number(x+b.W), render.Number(y+ry),
		render.Number(x+b.W), render.Number(y+b.H-ry),
		render.Number(rx), render.Number(ry), render.Number(x), render.Number(y+b.H-ry))
	doc.Path(d, fill, stroke, sw, extra)
	rim := fmt.Sprintf("M %s %s A %s %s 0 0 0 %s %s",
		render.Number(x), render.Number(y+ry),
		render.Number(rx), render.Number(ry), render.Number(x+b.W), render.Number(y+ry))
	doc.Path(rim, "none", stroke, sw, "")
}

// drawBlockArrow 按朝向绘制块箭头，点集移植自上游 blockArrow.ts 的
// arrowPointFactories。上游坐标系以块底边为 y=0、顶边为 y=-height，
// 这里统一映射到左上角为原点的块坐标。
func (r *renderer) drawBlockArrow(doc *render.Doc, b *Block, fill, stroke string, sw float64, extra string) {
	x, y := b.X-b.W/2, b.Y-b.H/2
	w, h := b.W, b.H
	padding := 4.0
	// 箭头身宽由 midpoint 决定；块很高很窄时把 midpoint 收窄，避免出现负宽度。
	midpoint := math.Min(h/2, math.Max(w/2-padding, 0))
	pts := arrowPoints(directionKey(b.Directions), w, h, midpoint, padding)
	out := make([]render.Point, 0, len(pts))
	for _, p := range pts {
		out = append(out, render.Point{X: x + p[0], Y: y + h + p[1]})
	}
	doc.Polygon(out, fill, stroke, sw, extra)
}

// directionKey 把朝向列表归一成上游的 key（如 "right|left"）。
func directionKey(dirs []string) string {
	set := map[string]bool{}
	for _, d := range dirs {
		switch strings.ToLower(strings.TrimSpace(d)) {
		case "x":
			set["right"], set["left"] = true, true
		case "y":
			set["up"], set["down"] = true, true
		case "right", "left", "up", "down":
			set[strings.ToLower(strings.TrimSpace(d))] = true
		}
	}
	var parts []string
	for _, d := range []string{"right", "left", "up", "down"} {
		if set[d] {
			parts = append(parts, d)
		}
	}
	if len(parts) == 0 {
		return "point"
	}
	return strings.Join(parts, "|")
}

// arrowPoints 返回上游坐标系下的箭头多边形顶点。
func arrowPoints(key string, w, h, midpoint, padding float64) [][2]float64 {
	switch key {
	case "right":
		return [][2]float64{
			{midpoint, -padding}, {w - midpoint, -padding}, {w - midpoint, 0},
			{w, -h / 2}, {w - midpoint, -h}, {w - midpoint, -h + padding}, {midpoint, -h + padding},
		}
	case "left":
		return [][2]float64{
			{midpoint, 0}, {midpoint, -padding}, {w - midpoint, -padding},
			{w - midpoint, -h + padding}, {midpoint, -h + padding}, {midpoint, -h}, {0, -h / 2},
		}
	case "up":
		return [][2]float64{
			{midpoint, -padding}, {midpoint, -h + padding}, {0, -h + padding},
			{w / 2, -h}, {w, -h + padding}, {w - midpoint, -h + padding}, {w - midpoint, -padding},
		}
	case "down":
		return [][2]float64{
			{w / 2, 0}, {0, -padding}, {midpoint, -padding}, {midpoint, -h + padding},
			{w - midpoint, -h + padding}, {w - midpoint, -padding}, {w, -padding},
		}
	case "right|left":
		return [][2]float64{
			{midpoint, 0}, {midpoint, -padding}, {w - midpoint, -padding}, {w - midpoint, 0},
			{w, -h / 2}, {w - midpoint, -h}, {w - midpoint, -h + padding}, {midpoint, -h + padding},
			{midpoint, -h}, {0, -h / 2},
		}
	case "up|down":
		return [][2]float64{
			{w / 2, 0}, {0, -padding}, {midpoint, -padding}, {midpoint, -h + padding},
			{0, -h + padding}, {w / 2, -h}, {w, -h + padding}, {w - midpoint, -h + padding},
			{w - midpoint, -padding}, {w, -padding},
		}
	case "right|left|up|down":
		return [][2]float64{
			{0, 0}, {midpoint, 0}, {w / 2, 2 * padding}, {w - midpoint, 0}, {w, 0},
			{w, -h / 3}, {w, -h / 2}, {w, -2 * h / 3}, {w, -h},
			{w - midpoint, -h}, {w / 2, -h - 2*padding}, {midpoint, -h}, {0, -h},
			{0, -2 * h / 3}, {0, -h / 2}, {0, -h / 3},
		}
	case "right|left|up":
		return [][2]float64{
			{midpoint, 0}, {w - midpoint, 0}, {w, -h / 2}, {w - midpoint, -h}, {midpoint, -h}, {0, -h / 2},
		}
	case "right|left|down":
		return [][2]float64{
			{0, 0}, {midpoint, -h}, {w - midpoint, -h}, {w, 0},
		}
	case "right|up|down":
		return [][2]float64{
			{0, 0}, {w, -midpoint}, {w, -h + midpoint}, {0, -h},
		}
	case "left|up|down":
		return [][2]float64{
			{w, 0}, {0, -midpoint}, {0, -h + midpoint}, {w, -h},
		}
	case "right|up":
		return [][2]float64{
			{0, 0}, {w, -midpoint}, {0, -h},
		}
	case "right|down":
		return [][2]float64{
			{0, 0}, {w, 0}, {0, -h},
		}
	case "left|up":
		return [][2]float64{
			{w, 0}, {0, -midpoint}, {w, -h},
		}
	case "left|down":
		return [][2]float64{
			{w, 0}, {0, 0}, {w, -h},
		}
	}
	return [][2]float64{{0, 0}}
}

// drawLabel 把标签折行后居中画在块内。
func (r *renderer) drawLabel(doc *render.Doc, b *Block, color string) {
	if strings.TrimSpace(b.Label) == "" {
		return
	}
	maxW := b.W - 2*nodePaddingX
	maxH := b.H - 2*nodePaddingY
	switch b.Shape {
	case ShapeDiamond, ShapeHexagon:
		maxW = b.W * 0.6
	case ShapeCircle, ShapeDoubleCircle:
		maxW = b.W * 0.7
	}
	base := b.FontSize
	if base <= 0 {
		base = labelFontSize
	}
	lines, size := fitText(b.Label, maxW, maxH, r.th.FontFamily, base)
	if len(lines) == 0 {
		return
	}
	doc.TextLines(b.X, b.Y, lines, render.TextStyle{
		Family: r.th.FontFamily, Size: size, Color: color, Anchor: "middle",
	}, `class="block-label"`)
}

// drawEdge 绘制一条连线：直线 + 端点标记 + 可选标签。
func (r *renderer) drawEdge(doc *render.Doc, e *Edge) {
	from := r.d.byID[e.From]
	to := r.d.byID[e.To]
	if from == nil || to == nil {
		return
	}
	start := r.intersect(from, to.X, to.Y)
	end := r.intersect(to, from.X, from.Y)
	if start == end {
		return
	}
	width := 1.5
	if e.Thickness == "thick" {
		width = 3
	}
	extra := `class="block-edge"`
	if e.Pattern == "dotted" {
		extra += ` stroke-dasharray="4 3"`
	}
	doc.Polyline([]render.Point{start, end}, r.th.LineStroke, width, extra)
	r.drawMarker(doc, end, start, e.EndMarker)
	r.drawMarker(doc, start, end, e.StartMarker)

	if strings.TrimSpace(e.Label) == "" {
		return
	}
	mx, my := (start.X+end.X)/2, (start.Y+end.Y)/2
	st := text.Style{Family: r.th.FontFamily, Size: edgeLabelSize}
	w := text.Measure(e.Label, st)
	h := text.LineHeight(st)
	doc.Rect(mx-w/2-3, my-h/2, w+6, h, 2, r.th.LineLabelBg, "", 0, `class="block-edge-label-bg"`)
	doc.Text(mx, my+edgeLabelSize*0.36, e.Label, render.TextStyle{
		Family: r.th.FontFamily, Size: edgeLabelSize, Color: r.th.LineText, Anchor: "middle",
	}, `class="block-edge-label"`)
}

// intersect 返回从块中心指向 (tx,ty) 的射线与块边界的交点。
func (r *renderer) intersect(b *Block, tx, ty float64) render.Point {
	dx, dy := tx-b.X, ty-b.Y
	if dx == 0 && dy == 0 {
		return render.Point{X: b.X, Y: b.Y}
	}
	hw, hh := b.W/2, b.H/2
	switch b.Shape {
	case ShapeCircle, ShapeDoubleCircle:
		rad := math.Min(hw, hh)
		d := math.Hypot(dx, dy)
		return render.Point{X: b.X + dx/d*rad, Y: b.Y + dy/d*rad}
	}
	sx, sy := math.Inf(1), math.Inf(1)
	if dx != 0 {
		sx = hw / math.Abs(dx)
	}
	if dy != 0 {
		sy = hh / math.Abs(dy)
	}
	s := math.Min(sx, sy)
	return render.Point{X: b.X + dx*s, Y: b.Y + dy*s}
}

// drawMarker 在 tip 处画一个端点标记，from 用于确定朝向。
func (r *renderer) drawMarker(doc *render.Doc, tip, from render.Point, kind string) {
	if kind == "" {
		return
	}
	dx, dy := tip.X-from.X, tip.Y-from.Y
	d := math.Hypot(dx, dy)
	if d == 0 {
		return
	}
	ux, uy := dx/d, dy/d
	switch kind {
	case "arrow":
		size := 9.0
		bx, by := tip.X-ux*size, tip.Y-uy*size
		px, py := -uy, ux
		doc.Polygon([]render.Point{
			{X: tip.X, Y: tip.Y},
			{X: bx + px*size*0.45, Y: by + py*size*0.45},
			{X: bx - px*size*0.45, Y: by - py*size*0.45},
		}, r.th.LineStroke, "", 0, `class="block-arrowhead"`)
	case "circle":
		doc.Circle(tip.X, tip.Y, 4, r.th.LineLabelBg, r.th.LineStroke, 1.5, `class="block-marker"`)
	case "cross":
		size := 5.0
		px, py := -uy, ux
		doc.Polyline([]render.Point{
			{X: tip.X - px*size, Y: tip.Y - py*size},
			{X: tip.X + px*size, Y: tip.Y + py*size},
		}, r.th.LineStroke, 1.5, `class="block-marker"`)
		doc.Polyline([]render.Point{
			{X: tip.X - px*size + ux*size, Y: tip.Y - py*size + uy*size},
			{X: tip.X + px*size + ux*size, Y: tip.Y + py*size + uy*size},
		}, r.th.LineStroke, 1.5, `class="block-marker"`)
	}
}

// fitText 把标签放进 maxW×maxH 的区域：先尝试从 baseSize 开始缩小字号
// 并折行，直到所有行宽度与整体行高都放得下；最小字号仍放不下时截断到
// 可显示的最大行数，并在末行加省略号。
func fitText(label string, maxW, maxH float64, family string, baseSize float64) ([]string, float64) {
	if strings.TrimSpace(label) == "" {
		return nil, baseSize
	}
	if maxW < 1 {
		maxW = 1
	}
	if maxH < 1 {
		maxH = 1
	}
	for size := baseSize; size >= 7; size -= 0.5 {
		st := text.Style{Family: family, Size: size}
		lines := text.Wrap(label, st, maxW)
		if widestLine(lines, st) <= maxW+0.01 && float64(len(lines))*text.LineHeight(st) <= maxH+0.01 {
			return lines, size
		}
	}
	const minSize = 7.0
	st := text.Style{Family: family, Size: minSize}
	lines := text.Wrap(label, st, maxW)
	lh := text.LineHeight(st)
	maxLines := int(maxH / lh)
	if maxLines < 1 {
		maxLines = 1
	}
	if len(lines) > maxLines {
		lines = lines[:maxLines]
	}
	if len(lines) > 0 {
		last := []rune(lines[len(lines)-1])
		const ellipsis = "…"
		for len(last) > 0 && text.Measure(string(last)+ellipsis, st) > maxW {
			last = last[:len(last)-1]
		}
		lines[len(lines)-1] = string(last) + ellipsis
	}
	return lines, minSize
}

// widestLine 返回折行结果里最宽一行的像素宽度。
func widestLine(lines []string, st text.Style) float64 {
	w := 0.0
	for _, line := range lines {
		if lw := text.Measure(line, st); lw > w {
			w = lw
		}
	}
	return w
}
