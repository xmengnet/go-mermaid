package requirement

import (
	"fmt"
	"math"
	"strings"

	"github.com/xmengnet/go-mermaid/dagre"
	"github.com/xmengnet/go-mermaid/diagram"
	"github.com/xmengnet/go-mermaid/graph"
	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// requirementBox 形状的几何常量（见上游 shapes/requirementBox.ts）：
// padding 20、名字与正文之间的 gap 20。
const (
	reqBoxPadding = 20.0
	reqBoxGap     = 20.0
	reqMinWidth   = 90.0
	reqDiagramPad = 20.0
	reqTitleSize  = 18.0
	reqTitleTop   = 25.0
)

// Options 调布局间距。
type Options struct {
	// NodeSpacing 与 RankSpacing 默认 dagre 的 50。
	NodeSpacing float64
	RankSpacing float64
	// Padding 是图形四周的边距；0 使用 Mermaid 的 20。
	Padding float64
}

// Render 用 dagre 布局解析后的需求图并绘制成 SVG。
func Render(d *Diagram, th render.Theme) (string, error) {
	return RenderWithOptions(d, th, Options{})
}

// RenderWithOptions 是显式指定布局间距的 Render。
func RenderWithOptions(d *Diagram, th render.Theme, opts Options) (string, error) {
	if d == nil {
		return "", fmt.Errorf("requirement: nil diagram")
	}
	if len(d.Requirements) == 0 && len(d.Elements) == 0 {
		return render.EmptySVG(), nil
	}
	fontSize := th.FontSize
	if fontSize <= 0 {
		fontSize = 13
	}
	boxes := measureNodes(d, th, fontSize)

	g := graph.NewWithOptions(graph.Options{Directed: true, Multigraph: true, Compound: true})
	labels := map[string]*dagre.NodeLabel{}
	for _, b := range boxes {
		lbl := &dagre.NodeLabel{Width: b.w, Height: b.h}
		labels[b.name] = lbl
		g.SetNode(b.name, lbl)
	}
	// 关系。每条关系都有自己的 edge 名，这样同一对节点之间的
	// 平行关系各自保留自己的走线。
	edgeNames := make([]string, len(d.Relations))
	for i, rel := range d.Relations {
		if !g.HasNode(rel.Src) || !g.HasNode(rel.Dst) {
			continue
		}
		lbl := &dagre.EdgeLabel{}
		label := relationLabel(rel.Type)
		st := text.Style{Family: th.FontFamily, Size: fontSize}
		w, h := text.MeasureLines([]string{label}, st)
		lbl.Width, lbl.Height = w+8, h+4
		name := fmt.Sprintf("rel-%d", i)
		edgeNames[i] = name
		g.SetEdge(rel.Src, rel.Dst, lbl, name)
	}

	nodeSpacing, rankSpacing := opts.NodeSpacing, opts.RankSpacing
	if nodeSpacing <= 0 {
		nodeSpacing = 50
	}
	if rankSpacing <= 0 {
		rankSpacing = 50
	}
	pad := opts.Padding
	if pad <= 0 {
		pad = reqDiagramPad
	}
	horizontal := d.Direction == diagram.LR || d.Direction == diagram.RL

	readGeometry := func() (routes [][]point, edgeLabels []*routeLabel) {
		for _, b := range boxes {
			if lbl := labels[b.name]; lbl != nil {
				b.x, b.y = lbl.X, lbl.Y
				if lbl.Width > 0 {
					b.w = lbl.Width
				}
				if lbl.Height > 0 {
					b.h = lbl.Height
				}
			}
		}
		routes = make([][]point, len(d.Relations))
		edgeLabels = make([]*routeLabel, len(d.Relations))
		for i, rel := range d.Relations {
			if edgeNames[i] == "" {
				continue
			}
			lbl, _ := g.Edge(rel.Src, rel.Dst, edgeNames[i]).(*dagre.EdgeLabel)
			if lbl == nil {
				continue
			}
			pts := make([]point, 0, len(lbl.Points))
			for _, p := range lbl.Points {
				pts = append(pts, point{p.X, p.Y})
			}
			if len(pts) < 2 {
				a, b := labels[rel.Src], labels[rel.Dst]
				switch {
				case rel.Src == rel.Dst && a != nil:
					pts = selfLoopPoints(a)
				case a != nil && b != nil:
					pts = []point{{a.X, a.Y}, {b.X, b.Y}}
				}
			}
			if len(pts) >= 2 {
				// 把关系截停在方框边界上，这样标记总是落在
				// 边框上，而不是方框内部。
				if a := labels[rel.Src]; a != nil {
					pts[0] = clipToBox(pts[0], pts[1], a)
				}
				last := len(pts) - 1
				if b := labels[rel.Dst]; b != nil {
					pts[last] = clipToBox(pts[last], pts[last-1], b)
				}
			}
			routes[i] = pts
			if len(pts) < 2 {
				continue
			}
			// Mermaid 把标签放在布线后边的中点
			// （utils.calcLabelPosition），而不是 dagre 的标签锚点。
			x, y := midpoint(pts)
			label := relationLabel(rel.Type)
			w := text.Measure(label, text.Style{Family: th.FontFamily, Size: fontSize})
			edgeLabels[i] = &routeLabel{text: label, x: x, y: y, w: w + 8, h: fontSize * text.LineHeightFactor}
		}
		return routes, edgeLabels
	}

	if err := layoutRun(g, dagre.Options{
		Rankdir: rankdir(d.Direction),
		Nodesep: nodeSpacing,
		Ranksep: rankSpacing,
		Edgesep: 10,
	}); err != nil {
		fallbackLayout(g, horizontal, nodeSpacing, rankSpacing)
	}
	routes, edgeLabels := readGeometry()
	if boxesOverlap(boxes) {
		// 退化的布局（方框互相重叠）比直接用普通网格更糟。
		fallbackLayout(g, horizontal, nodeSpacing, rankSpacing)
		routes, edgeLabels = readGeometry()
	}

	minX, minY, maxX, maxY := bounds(boxes, routes, edgeLabels)
	// 标题占一行，把内容整体再往下推。
	titleShift := 0.0
	if d.Title != "" {
		titleShift = reqTitleTop + reqTitleSize*text.LineHeightFactor
	}
	shiftX, shiftY := -minX+pad, -minY+pad+titleShift

	doc := render.NewDoc()
	for _, b := range boxes {
		b.x += shiftX
		b.y += shiftY
	}
	for i := range routes {
		for j := range routes[i] {
			routes[i][j].x += shiftX
			routes[i][j].y += shiftY
		}
	}
	for _, l := range edgeLabels {
		if l != nil {
			l.x += shiftX
			l.y += shiftY
		}
	}

	// 分三遍画，保证任何线条都不会落到文字上：先画关系线与
	// 标记，再画不透明的方框，最后画带各自底板的
	// 关系标签。
	for i, rel := range d.Relations {
		if len(routes[i]) < 2 {
			continue
		}
		drawRelation(doc, rel, routes[i], th)
	}
	for _, b := range boxes {
		drawBox(doc, b, th, fontSize)
	}
	for _, l := range edgeLabels {
		if l != nil {
			drawEdgeLabel(doc, l, th, fontSize)
		}
	}
	width := maxX - minX + pad*2
	doc.SetSize(width, maxY-minY+pad*2+titleShift)
	if d.Title != "" {
		doc.Text(width/2, reqTitleTop, d.Title, render.TextStyle{
			Family: th.FontFamily, Size: reqTitleSize,
			Color:  orDefault(th.NodeText, "#333333"),
			Anchor: "middle",
		}, "")
	}
	return doc.String(), nil
}

// point 是图表坐标系里的一个点。
type point struct{ x, y float64 }

// routeLabel 是一条关系标签的锚点与底板尺寸。
type routeLabel struct {
	text string
	x, y float64
	w, h float64
}

// nodeBox 是一个测量完成的需求/元素方框。
type nodeBox struct {
	name    string
	header  string
	title   string
	body    []string
	w, h    float64
	x, y    float64
	divider float64 // 分隔线相对盒子顶部的偏移
	fill    string
	stroke  string
	color   string
}

// measureNodes 按上游 getData 的顺序（先需求后元素）测量所有方框。
func measureNodes(d *Diagram, th render.Theme, fontSize float64) []*nodeBox {
	lineH := fontSize * text.LineHeightFactor
	headerStyle := text.Style{Family: th.FontFamily, Size: fontSize}
	titleStyle := text.Style{Family: th.FontFamily, Size: fontSize, Bold: true}
	bodyStyle := headerStyle
	out := make([]*nodeBox, 0, len(d.Requirements)+len(d.Elements))
	for _, r := range d.Requirements {
		b := &nodeBox{name: r.Name, header: "<<" + string(r.Type) + ">>", title: r.Name}
		if r.ID != "" {
			b.body = append(b.body, "ID: "+r.ID)
		}
		if r.Text != "" {
			b.body = append(b.body, "Text: "+r.Text)
		}
		if r.Risk != "" {
			b.body = append(b.body, "Risk: "+string(r.Risk))
		}
		if r.VerifyMethod != "" {
			b.body = append(b.body, "Verification: "+string(r.VerifyMethod))
		}
		finishBox(b, d, th, fontSize, lineH, headerStyle, titleStyle, bodyStyle)
		out = append(out, b)
	}
	for _, e := range d.Elements {
		b := &nodeBox{name: e.Name, header: "<<Element>>", title: e.Name}
		if e.Type != "" {
			b.body = append(b.body, "Type: "+e.Type)
		}
		if e.DocRef != "" {
			b.body = append(b.body, "Doc Ref: "+e.DocRef)
		}
		finishBox(b, d, th, fontSize, lineH, headerStyle, titleStyle, bodyStyle)
		out = append(out, b)
	}
	return out
}

// finishBox 计算方框尺寸、分隔线位置与配色。
func finishBox(b *nodeBox, d *Diagram, th render.Theme, fontSize, lineH float64,
	headerStyle, titleStyle, bodyStyle text.Style) {
	width := text.Measure(b.header, headerStyle)
	if w := text.Measure(b.title, titleStyle); w > width {
		width = w
	}
	for _, line := range b.body {
		if w := text.Measure(line, bodyStyle); w > width {
			width = w
		}
	}
	// 测量字体与绘制字体可能略有差异，留一点余量，
	// 保证正文行永远不会碰到边框。
	b.w = math.Max(width*1.04+reqBoxPadding+8, reqMinWidth)
	b.h = reqBoxPadding + 2*lineH + reqBoxGap + float64(len(b.body))*lineH
	b.divider = reqBoxPadding/2 + 2*lineH + reqBoxGap/2
	style := d.StylesOf(b.name)
	b.fill = orDefault(style["fill"], th.NodeFill)
	b.stroke = orDefault(style["stroke"], th.NodeStroke)
	b.color = orDefault(style["color"], th.NodeText)
}

// drawBox 画方框、分隔线与全部文字。
func drawBox(doc *render.Doc, b *nodeBox, th render.Theme, fontSize float64) {
	x0 := b.x - b.w/2
	y0 := b.y - b.h/2
	doc.Rect(x0, y0, b.w, b.h, 0, b.fill, b.stroke, 1, "")
	if len(b.body) > 0 {
		doc.Path(fmt.Sprintf("M%.2f,%.2f L%.2f,%.2f", x0, y0+b.divider, x0+b.w, y0+b.divider),
			"none", b.stroke, 1, "")
	}
	lineH := fontSize * text.LineHeightFactor
	contentTop := y0 + reqBoxPadding/2
	baseline := func(top float64) float64 { return top + fontSize*0.8 }
	doc.Text(b.x, baseline(contentTop), b.header, render.TextStyle{
		Family: th.FontFamily, Size: fontSize, Color: b.color, Anchor: "middle",
	}, "")
	doc.Text(b.x, baseline(contentTop+lineH), b.title, render.TextStyle{
		Family: th.FontFamily, Size: fontSize, Bold: true, Color: b.color, Anchor: "middle",
	}, "")
	bodyTop := contentTop + 2*lineH + reqBoxGap
	for i, line := range b.body {
		doc.Text(b.x, baseline(bodyTop+float64(i)*lineH), line, render.TextStyle{
			Family: th.FontFamily, Size: fontSize, Color: b.color, Anchor: "middle",
		}, "")
	}
}

// drawRelation 画一条关系：线型、起点/终点标记。
func drawRelation(doc *render.Doc, rel *Relation, pts []point, th render.Theme) {
	extra := ""
	if rel.Type != RelContains {
		extra = `stroke-dasharray="10,7"`
	}
	doc.Path(polylinePath(pts), "none", th.LineStroke, 1, extra)
	if rel.Type == RelContains {
		drawContainsMarker(doc, pts[0], pts[1], th)
		return
	}
	drawArrowMarker(doc, pts[len(pts)-1], pts[len(pts)-2], th)
}

// drawContainsMarker 画 requirement_contains 标记：一个带十字的圆，
// 圆心落在起点沿关系方向 10 单位处。
func drawContainsMarker(doc *render.Doc, at, next point, th render.Theme) {
	dir := direction(at, next)
	perp := point{-dir.y, dir.x}
	cx, cy := at.x+dir.x*10, at.y+dir.y*10
	doc.Circle(cx, cy, 9, "none", th.LineStroke, 1, "")
	doc.Path(fmt.Sprintf("M%.2f,%.2f L%.2f,%.2f",
		cx-dir.x*9, cy-dir.y*9, cx+dir.x*9, cy+dir.y*9), "none", th.LineStroke, 1, "")
	doc.Path(fmt.Sprintf("M%.2f,%.2f L%.2f,%.2f",
		cx-perp.x*9, cy-perp.y*9, cx+perp.x*9, cy+perp.y*9), "none", th.LineStroke, 1, "")
}

// drawArrowMarker 画 requirement_arrow 标记：一个开口箭头，
// 尖端落在终点上，两条倒刺向后 20 单位、向两侧各 10 单位。
func drawArrowMarker(doc *render.Doc, tip, prev point, th render.Theme) {
	dir := direction(prev, tip)
	perp := point{-dir.y, dir.x}
	b1 := point{tip.x - dir.x*20 + perp.x*10, tip.y - dir.y*20 + perp.y*10}
	b2 := point{tip.x - dir.x*20 - perp.x*10, tip.y - dir.y*20 - perp.y*10}
	doc.Path(fmt.Sprintf("M%.2f,%.2f L%.2f,%.2f L%.2f,%.2f",
		b1.x, b1.y, tip.x, tip.y, b2.x, b2.y), "none", th.LineStroke, 1, "")
}

// drawEdgeLabel 画关系标签与它的不透明底板。
func drawEdgeLabel(doc *render.Doc, l *routeLabel, th render.Theme, fontSize float64) {
	doc.Rect(l.x-l.w/2, l.y-l.h/2, l.w, l.h, 2, th.LineLabelBg, "", 0, "")
	doc.Text(l.x, l.y+fontSize*0.36, l.text, render.TextStyle{
		Family: th.FontFamily, Size: fontSize, Color: th.LineText, Anchor: "middle",
	}, "")
}

// relationLabel 返回画在关系线上的标签，与上游一致：`<<contains>>`。
func relationLabel(t RelationType) string { return "<<" + string(t) + ">>" }

// polylinePath 把路由点连成折线路径。
func polylinePath(pts []point) string {
	if len(pts) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "M%.2f,%.2f", pts[0].x, pts[0].y)
	for _, p := range pts[1:] {
		fmt.Fprintf(&b, " L%.2f,%.2f", p.x, p.y)
	}
	return b.String()
}

func direction(from, to point) point {
	dx, dy := to.x-from.x, to.y-from.y
	n := math.Hypot(dx, dy)
	if n == 0 {
		return point{0, -1}
	}
	return point{dx / n, dy / n}
}

func midpoint(pts []point) (float64, float64) {
	if len(pts) == 0 {
		return 0, 0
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

// clipToBox 把 p 沿 next 方向移到方框边框上。
func clipToBox(p, next point, lbl *dagre.NodeLabel) point {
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
	return point{x: lbl.X + dx*t, y: lbl.Y + dy*t}
}

func selfLoopPoints(lbl *dagre.NodeLabel) []point {
	top := lbl.Y - lbl.Height/2
	bottom := lbl.Y + lbl.Height/2
	right := lbl.X + lbl.Width/2
	return []point{
		{x: right, y: top + 10},
		{x: right + 26, y: top + 4},
		{x: right + 26, y: bottom - 4},
		{x: right, y: bottom - 10},
	}
}

// boxesOverlap 判断两个方框是否互相压在一起，
// 任何正确的 dagre 布局都不会出现这种情况。
func boxesOverlap(boxes []*nodeBox) bool {
	for i := 0; i < len(boxes); i++ {
		for j := i + 1; j < len(boxes); j++ {
			a, b := boxes[i], boxes[j]
			if math.Abs(a.x-b.x) < (a.w+b.w)/2-1 && math.Abs(a.y-b.y) < (a.h+b.h)/2-1 {
				return true
			}
		}
	}
	return false
}

// bounds 返回方框、路由与标签的包围盒。
func bounds(boxes []*nodeBox, routes [][]point, labels []*routeLabel) (minX, minY, maxX, maxY float64) {
	minX, minY = math.Inf(1), math.Inf(1)
	maxX, maxY = math.Inf(-1), math.Inf(-1)
	add := func(x0, y0, x1, y1 float64) {
		minX = math.Min(minX, x0)
		minY = math.Min(minY, y0)
		maxX = math.Max(maxX, x1)
		maxY = math.Max(maxY, y1)
	}
	for _, b := range boxes {
		add(b.x-b.w/2, b.y-b.h/2, b.x+b.w/2, b.y+b.h/2)
	}
	for _, pts := range routes {
		for _, p := range pts {
			add(p.x, p.y, p.x, p.y)
		}
	}
	for _, l := range labels {
		if l == nil {
			continue
		}
		add(l.x-l.w/2, l.y-l.h/2, l.x+l.w/2, l.y+l.h/2)
	}
	if math.IsInf(minX, 1) {
		return 0, 0, 1, 1
	}
	return minX, minY, maxX, maxY
}

func rankdir(dir diagram.Direction) string {
	switch dir {
	case diagram.LR:
		return "LR"
	case diagram.RL:
		return "RL"
	case diagram.BT:
		return "BT"
	}
	return "TB"
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}
