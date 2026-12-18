package c4

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// 布局与排版常量，对齐 mermaid 的 C4DiagramConfig 默认值
// （diagramMarginX 50、diagramMarginY 10、c4ShapeMargin 50、c4ShapePadding 20、
// width 216、height 60、personFontSize 14、boundaryFontSize 14、messageFontSize 12）。
const (
	c4ShapeMargin    = 50.0
	c4ShapePadding   = 20.0
	c4ShapeWidth     = 216.0
	c4ShapeHeight    = 60.0
	c4DiagramMarginX = 50.0
	c4DiagramMarginY = 10.0

	c4PersonFontSize     = 14.0
	c4StereotypeFontSize = 12.0
	c4DescrFontSize      = 12.0
	c4BoundaryFontSize   = 14.0
	c4MessageFontSize    = 12.0
	c4TitleFontSize      = 18.0

	c4IconSize = 24.0
	c4IconGap  = 8.0

	// c4MaxNaturalWidth 限制元素/边界按自然宽度撑开的幅度，超出后折行。
	c4MaxNaturalWidth = 260.0
)

// labelLine 是一行待绘制的文字。
type labelLine struct {
	text   string
	size   float64
	bold   bool
	italic bool
}

// layoutNode 是布局树上的一个节点：元素或边界。
type layoutNode struct {
	kind string // "element" | "boundary"
	elem *Element
	bnd  *Boundary

	w, h float64
	// ox/oy 是相对父容器内容区左上角的偏移。
	ox, oy float64
	// x/y 是绝对坐标（左上角），由 place 填入。
	x, y float64

	children []*layoutNode
	lines    []labelLine // 元素文字
	header   []labelLine // 边界头部文字
	headerH  float64
}

// Render 用确定性网格布局把解析后的 C4 图绘制成 SVG。
func Render(d *Diagram, th render.Theme) (string, error) {
	if d == nil {
		return "", fmt.Errorf("c4: nil diagram")
	}
	th = resolveTheme(th)
	if len(d.Elements) == 0 && len(d.Boundaries) == 0 {
		return render.EmptySVG(), nil
	}
	cfg := d.Config
	if cfg.ShapeInRow < 1 {
		cfg.ShapeInRow = 4
	}
	if cfg.BoundaryInRow < 1 {
		cfg.BoundaryInRow = 2
	}

	rootNodes, rw, rh := layoutContainer(d, "", th, cfg)
	titleH := 0.0
	if d.Title != "" {
		titleH = c4TitleFontSize*1.6 + 12
	}
	for _, n := range rootNodes {
		place(n, c4DiagramMarginX+n.ox, c4DiagramMarginY+titleH+n.oy)
	}

	width := rw + c4DiagramMarginX*2
	height := rh + c4DiagramMarginY*2 + titleH
	if width < 120 {
		width = 120
	}
	if height < 60 {
		height = 60
	}

	doc := render.NewDoc()
	doc.SetSize(width, height)
	if th.Background != "" {
		doc.Rect(0, 0, width, height, 0, th.Background, "", 0, "")
	}
	if d.Title != "" {
		doc.Text(width/2, c4DiagramMarginY+c4TitleFontSize, d.Title, render.TextStyle{
			Family: th.FontFamily, Size: c4TitleFontSize, Bold: true, Color: th.NodeText, Anchor: "middle",
		}, "")
	}

	boxes := map[string]*layoutNode{}
	collectBoxes(rootNodes, boxes)
	for _, n := range rootNodes {
		drawNode(doc, n, th)
	}
	if err := drawRels(doc, d, boxes, th); err != nil {
		return "", err
	}
	return doc.String(), nil
}

// ---- 布局 ----

func layoutContainer(d *Diagram, parent string, th render.Theme, cfg LayoutConfig) (nodes []*layoutNode, width, height float64) {
	var elemNodes, bndNodes []*layoutNode
	for _, e := range d.ChildElements(parent) {
		elemNodes = append(elemNodes, measureElementNode(e, th))
	}
	for _, b := range d.ChildBoundaries(parent) {
		bndNodes = append(bndNodes, layoutBoundary(d, b, th, cfg))
	}
	ew, eh := packGrid(elemNodes, cfg.ShapeInRow, c4ShapeMargin, c4ShapeMargin)
	bw, bh := packGrid(bndNodes, cfg.BoundaryInRow, c4ShapeMargin, c4ShapeMargin)

	switch {
	case len(elemNodes) > 0 && len(bndNodes) > 0:
		for _, n := range bndNodes {
			n.oy += eh + c4ShapeMargin
		}
		width = math.Max(ew, bw)
		height = eh + c4ShapeMargin + bh
	case len(bndNodes) > 0:
		width = bw
		height = bh
	default:
		width = ew
		height = eh
	}
	nodes = append(elemNodes, bndNodes...)
	return nodes, width, height
}

// packGrid 把节点按每行 perRow 个排成网格，写入相对偏移，返回整体宽高。
func packGrid(nodes []*layoutNode, perRow int, gapX, gapY float64) (width, height float64) {
	if len(nodes) == 0 {
		return 0, 0
	}
	if perRow < 1 {
		perRow = 1
	}
	var x, y, rowH, maxW float64
	col := 0
	for _, n := range nodes {
		if col == perRow {
			x = 0
			y += rowH + gapY
			rowH = 0
			col = 0
		}
		n.ox = x
		n.oy = y
		x += n.w + gapX
		if n.h > rowH {
			rowH = n.h
		}
		if x-gapX > maxW {
			maxW = x - gapX
		}
		col++
	}
	return maxW, y + rowH
}

func layoutBoundary(d *Diagram, b *Boundary, th render.Theme, cfg LayoutConfig) *layoutNode {
	children, cw, ch := layoutContainer(d, b.Alias, th, cfg)

	natural := 0.0
	if w := text.Measure(plainLabel(b.Label), text.Style{Family: th.FontFamily, Size: c4BoundaryFontSize + 2, Bold: true}); w > natural {
		natural = w
	}
	if b.Type != "" {
		if w := text.Measure("["+b.Type+"]", text.Style{Family: th.FontFamily, Size: c4BoundaryFontSize}); w > natural {
			natural = w
		}
	}
	if b.Descr != "" {
		if w := text.Measure(plainLabel(b.Descr), text.Style{Family: th.FontFamily, Size: c4BoundaryFontSize - 2}); w > natural {
			natural = w
		}
	}
	if natural > c4MaxNaturalWidth {
		natural = c4MaxNaturalWidth
	}
	w := math.Max(natural+c4ShapePadding*2, cw+c4ShapePadding*2)
	avail := w - c4ShapePadding*2
	header := boundaryHeaderLines(b, th, avail)
	headerH := 0.0
	for _, l := range header {
		headerH += l.size * text.LineHeightFactor
	}
	h := headerH + c4ShapePadding*2 + ch
	for _, c := range children {
		c.ox += c4ShapePadding
		c.oy += c4ShapePadding + headerH
	}
	return &layoutNode{
		kind: "boundary", bnd: b, w: w, h: h,
		children: children, header: header, headerH: headerH,
	}
}

func measureElementNode(e *Element, th render.Theme) *layoutNode {
	labelStyle := text.Style{Family: th.FontFamily, Size: c4PersonFontSize, Bold: true}
	stereoStyle := text.Style{Family: th.FontFamily, Size: c4StereotypeFontSize}
	descrStyle := text.Style{Family: th.FontFamily, Size: c4DescrFontSize}

	natural := 0.0
	if w := text.Measure(plainLabel(e.Label), labelStyle); w > natural {
		natural = w
	}
	if s := stereotypeText(e); s != "" {
		if w := text.Measure(s, stereoStyle); w > natural {
			natural = w
		}
	}
	if w := text.Measure(plainLabel(e.Descr), descrStyle); w > natural {
		natural = w
	}
	if natural > c4MaxNaturalWidth {
		natural = c4MaxNaturalWidth
	}

	w := c4ShapeWidth
	if minW := natural + c4ShapePadding*2 + c4IconSize + c4IconGap; minW > w {
		w = minW
	}
	avail := w - c4ShapePadding*2 - c4IconSize - c4IconGap
	lines := elementLines(e, th, avail)
	h := c4ShapePadding * 2
	for _, l := range lines {
		h += l.size * text.LineHeightFactor
	}
	minH := c4ShapeHeight
	if e.IsDB() {
		// 圆柱上下各留一个椭圆的高度，避免文字压到弧线。
		minH = c4ShapeHeight + 16
	}
	if h < minH {
		h = minH
	}
	return &layoutNode{kind: "element", elem: e, w: w, h: h, lines: lines}
}

func elementLines(e *Element, th render.Theme, avail float64) []labelLine {
	var out []labelLine
	labelStyle := text.Style{Family: th.FontFamily, Size: c4PersonFontSize, Bold: true}
	for _, l := range wrapText(e.Label, labelStyle, avail) {
		out = append(out, labelLine{text: l, size: c4PersonFontSize, bold: true})
	}
	if s := stereotypeText(e); s != "" {
		st := text.Style{Family: th.FontFamily, Size: c4StereotypeFontSize}
		for _, l := range wrapText(s, st, avail) {
			out = append(out, labelLine{text: l, size: c4StereotypeFontSize})
		}
	}
	if e.Descr != "" {
		st := text.Style{Family: th.FontFamily, Size: c4DescrFontSize}
		for _, l := range wrapText(e.Descr, st, avail) {
			out = append(out, labelLine{text: l, size: c4DescrFontSize})
		}
	}
	return out
}

func boundaryHeaderLines(b *Boundary, th render.Theme, avail float64) []labelLine {
	var out []labelLine
	labelStyle := text.Style{Family: th.FontFamily, Size: c4BoundaryFontSize + 2, Bold: true}
	for _, l := range wrapText(b.Label, labelStyle, avail) {
		out = append(out, labelLine{text: l, size: c4BoundaryFontSize + 2, bold: true})
	}
	if b.Type != "" {
		st := text.Style{Family: th.FontFamily, Size: c4BoundaryFontSize}
		for _, l := range wrapText("["+b.Type+"]", st, avail) {
			out = append(out, labelLine{text: l, size: c4BoundaryFontSize})
		}
	}
	if b.Descr != "" {
		st := text.Style{Family: th.FontFamily, Size: c4BoundaryFontSize - 2}
		for _, l := range wrapText(b.Descr, st, avail) {
			out = append(out, labelLine{text: l, size: c4BoundaryFontSize - 2})
		}
	}
	return out
}

// stereotypeText 返回元素 `[Stereotype]` 或 `[Stereotype: techn]` 行。
func stereotypeText(e *Element) string {
	st := e.Stereotype()
	if st == "" {
		return ""
	}
	if e.Techn != "" {
		return "[" + st + ": " + e.Techn + "]"
	}
	return "[" + st + "]"
}

// plainLabel 把 `<br>` 换成空格，供自然宽度测量使用。
func plainLabel(s string) string {
	s = strings.ReplaceAll(s, "<br/>", " ")
	s = strings.ReplaceAll(s, "<br>", " ")
	return s
}

func wrapText(s string, st text.Style, maxWidth float64) []string {
	if s == "" {
		return nil
	}
	s = strings.ReplaceAll(s, "<br/>", "\n")
	s = strings.ReplaceAll(s, "<br>", "\n")
	return text.Wrap(s, st, maxWidth)
}

func place(n *layoutNode, x, y float64) {
	n.x = x
	n.y = y
	for _, c := range n.children {
		place(c, x+c.ox, y+c.oy)
	}
}

func collectBoxes(nodes []*layoutNode, m map[string]*layoutNode) {
	for _, n := range nodes {
		switch n.kind {
		case "element":
			m[n.elem.Alias] = n
		case "boundary":
			m[n.bnd.Alias] = n
		}
		collectBoxes(n.children, m)
	}
}

// ---- 绘制 ----

func drawNode(doc *render.Doc, n *layoutNode, th render.Theme) {
	switch n.kind {
	case "boundary":
		drawBoundary(doc, n, th)
		for _, c := range n.children {
			drawNode(doc, c, th)
		}
	case "element":
		drawElement(doc, n, th)
	}
}

func drawBoundary(doc *render.Doc, n *layoutNode, th render.Theme) {
	b := n.bnd
	fill := th.ClusterFill
	stroke := th.ClusterStroke
	textColor := th.ClusterText
	if b.BgColor != "" {
		fill = b.BgColor
	}
	if b.BorderColor != "" {
		stroke = b.BorderColor
	}
	if b.FontColor != "" {
		textColor = b.FontColor
	}
	extra := ""
	if !b.IsDeploymentNode() {
		extra = `stroke-dasharray="7 7"`
	}
	doc.Rect(n.x, n.y, n.w, n.h, 2.5, fill, stroke, 1, extra)

	y := n.y + c4ShapePadding
	for _, l := range n.header {
		doc.Text(n.x+c4ShapePadding, y+l.size*0.8, l.text, render.TextStyle{
			Family: th.FontFamily, Size: l.size, Bold: l.bold, Italic: l.italic,
			Color: textColor, Anchor: "start",
		}, "")
		y += l.size * text.LineHeightFactor
	}
}

func drawElement(doc *render.Doc, n *layoutNode, th render.Theme) {
	e := n.elem
	fill, stroke, textColor := elementColors(e, th)
	switch {
	case e.IsDB():
		drawCylinder(doc, n, fill, stroke)
	case e.IsQueue():
		drawPipe(doc, n, fill, stroke)
	case e.Family() == "component":
		drawComponentBox(doc, n, fill, stroke)
	default:
		doc.Rect(n.x, n.y, n.w, n.h, 12, fill, stroke, 2, "")
	}
	drawIcon(doc, n, e, textColor)
	inset := 0.0
	if e.IsDB() {
		inset = 8
	}
	drawElementText(doc, n, th, textColor, inset)
}

func drawElementText(doc *render.Doc, n *layoutNode, th render.Theme, color string, inset float64) {
	textX := n.x + c4ShapePadding + c4IconSize + c4IconGap
	// 文字块在 [y+inset, y+h-inset] 内垂直居中。
	total := 0.0
	for _, l := range n.lines {
		total += l.size * text.LineHeightFactor
	}
	y := n.y + inset + (n.h-2*inset-total)/2
	for _, l := range n.lines {
		doc.Text(textX, y+l.size*0.8, l.text, render.TextStyle{
			Family: th.FontFamily, Size: l.size, Bold: l.bold, Italic: l.italic,
			Color: color, Anchor: "start",
		}, "")
		y += l.size * text.LineHeightFactor
	}
}

// drawCylinder 画数据库圆柱：底椭圆、柱体、顶椭圆与两条侧边线。
func drawCylinder(doc *render.Doc, n *layoutNode, fill, stroke string) {
	ry := 8.0
	cx := n.x + n.w/2
	doc.Ellipse(cx, n.y+n.h-ry, n.w/2, ry, fill, stroke, 2, "")
	doc.Rect(n.x, n.y+ry, n.w, n.h-2*ry, 0, fill, "", 0, "")
	doc.Ellipse(cx, n.y+ry, n.w/2, ry, fill, stroke, 2, "")
	doc.Polyline([]render.Point{{X: n.x, Y: n.y + ry}, {X: n.x, Y: n.y + n.h - ry}}, stroke, 2, "")
	doc.Polyline([]render.Point{{X: n.x + n.w, Y: n.y + ry}, {X: n.x + n.w, Y: n.y + n.h - ry}}, stroke, 2, "")
}

// drawPipe 画队列横管：右椭圆、管体、左椭圆与两条上下边线。
func drawPipe(doc *render.Doc, n *layoutNode, fill, stroke string) {
	rx := 8.0
	cy := n.y + n.h/2
	doc.Ellipse(n.x+n.w-rx, cy, rx, n.h/2, fill, stroke, 2, "")
	doc.Rect(n.x+rx, n.y, n.w-2*rx, n.h, 0, fill, "", 0, "")
	doc.Ellipse(n.x+rx, cy, rx, n.h/2, fill, stroke, 2, "")
	doc.Polyline([]render.Point{{X: n.x + rx, Y: n.y}, {X: n.x + n.w - rx, Y: n.y}}, stroke, 2, "")
	doc.Polyline([]render.Point{{X: n.x + rx, Y: n.y + n.h}, {X: n.x + n.w - rx, Y: n.y + n.h}}, stroke, 2, "")
}

// drawComponentBox 画组件框：圆角矩形加左侧两个凸耳。
func drawComponentBox(doc *render.Doc, n *layoutNode, fill, stroke string) {
	doc.Rect(n.x, n.y, n.w, n.h, 4, fill, stroke, 2, "")
	tabW, tabH := 12.0, 10.0
	doc.Rect(n.x-tabW/2, n.y+n.h*0.25, tabW, tabH, 2, fill, stroke, 2, "")
	doc.Rect(n.x-tabW/2, n.y+n.h*0.6, tabW, tabH, 2, fill, stroke, 2, "")
}

// drawIcon 在元素左侧画一个简单几何占位图标。
func drawIcon(doc *render.Doc, n *layoutNode, e *Element, color string) {
	x := n.x + c4ShapePadding
	y := n.y + (n.h-c4IconSize)/2
	s := c4IconSize
	switch {
	case e.Family() == "person":
		doc.Circle(x+s/2, y+s*0.28, s*0.16, color, "", 0, "")
		doc.Path(fmt.Sprintf("M%.2f %.2f Q%.2f %.2f %.2f %.2f L%.2f %.2f Q%.2f %.2f %.2f %.2f Z",
			x+s*0.12, y+s*0.95,
			x+s*0.12, y+s*0.55, x+s*0.5, y+s*0.55,
			x+s*0.88, y+s*0.55,
			x+s*0.88, y+s*0.95, x+s*0.5, y+s*0.95,
		), color, "", 0, "")
	case e.IsDB():
		ry := s * 0.16
		doc.Ellipse(x+s/2, y+s-ry, s*0.4, ry, color, "", 0, "")
		doc.Rect(x+s*0.1, y+ry, s*0.8, s-2*ry, 0, color, "", 0, "")
		doc.Ellipse(x+s/2, y+ry, s*0.4, ry, color, "", 0, "")
	case e.IsQueue():
		rx := s * 0.16
		doc.Ellipse(x+s-rx, y+s/2, rx, s*0.4, color, "", 0, "")
		doc.Rect(x+rx, y+s*0.1, s-2*rx, s*0.8, 0, color, "", 0, "")
		doc.Ellipse(x+rx, y+s/2, rx, s*0.4, color, "", 0, "")
	case e.Family() == "component":
		doc.Rect(x+s*0.15, y+s*0.1, s*0.8, s*0.8, 2, "none", color, 1.5, "")
		doc.Rect(x, y+s*0.28, s*0.3, s*0.14, 1, "none", color, 1.5, "")
		doc.Rect(x, y+s*0.58, s*0.3, s*0.14, 1, "none", color, 1.5, "")
	default:
		doc.Rect(x, y, s, s, 3, "none", color, 1.5, "")
		doc.Rect(x+s*0.22, y+s*0.22, s*0.56, s*0.56, 2, "none", color, 1.5, "")
	}
}

// ---- 关系 ----

// relGeom 是一条关系算好的端点与标签位置。
type relGeom struct {
	r         *Rel
	sx, sy    float64
	ex, ey    float64
	label     string
	lineColor string
	textColor string
}

func drawRels(doc *render.Doc, d *Diagram, boxes map[string]*layoutNode, th render.Theme) error {
	geoms := make([]relGeom, 0, len(d.Rels))
	for i, r := range d.Rels {
		from := boxes[r.From]
		to := boxes[r.To]
		if from == nil || to == nil {
			return fmt.Errorf("c4: 关系 %q -> %q 引用了未定义的元素或边界", r.From, r.To)
		}
		fcx, fcy := from.x+from.w/2, from.y+from.h/2
		tcx, tcy := to.x+to.w/2, to.y+to.h/2
		sx, sy := intersectRect(from, tcx, tcy)
		ex, ey := intersectRect(to, fcx, fcy)

		lineColor := th.LineStroke
		if r.LineColor != "" {
			lineColor = r.LineColor
		}
		textColor := th.LineText
		if r.TextColor != "" {
			textColor = r.TextColor
		}
		label := r.Label
		if d.Kind == "C4Dynamic" {
			label = fmt.Sprintf("%d: %s", i+1, label)
		}
		geoms = append(geoms, relGeom{r: r, sx: sx, sy: sy, ex: ex, ey: ey,
			label: label, lineColor: lineColor, textColor: textColor})
	}

	// 先画全部连线与箭头，再画全部标签，保证标签底板压在所有连线之上。
	for _, g := range geoms {
		doc.Polyline([]render.Point{{X: g.sx, Y: g.sy}, {X: g.ex, Y: g.ey}}, g.lineColor, 1, "")
		if g.r.Kind != RelBackKind {
			drawArrow(doc, g.ex, g.ey, g.sx, g.sy, g.lineColor)
		}
		if g.r.Kind == BiRelKind || g.r.Kind == RelBackKind {
			drawArrow(doc, g.sx, g.sy, g.ex, g.ey, g.lineColor)
		}
	}
	for _, g := range geoms {
		drawRelLabel(doc, g.r, g.label, (g.sx+g.ex)/2, (g.sy+g.ey)/2, th, g.textColor)
	}
	return nil
}

// intersectRect 求从矩形中心指向 (tx,ty) 的射线与矩形边界的交点。
func intersectRect(n *layoutNode, tx, ty float64) (float64, float64) {
	cx := n.x + n.w/2
	cy := n.y + n.h/2
	dx := tx - cx
	dy := ty - cy
	if dx == 0 && dy == 0 {
		return cx, cy
	}
	t := math.Inf(1)
	if dx != 0 {
		if v := (n.w / 2) / math.Abs(dx); v < t {
			t = v
		}
	}
	if dy != 0 {
		if v := (n.h / 2) / math.Abs(dy); v < t {
			t = v
		}
	}
	return cx + dx*t, cy + dy*t
}

// drawArrow 在 (tipX,tipY) 画一个指向该点的实心箭头，方向由 (fromX,fromY) 决定。
func drawArrow(doc *render.Doc, tipX, tipY, fromX, fromY float64, color string) {
	dx := tipX - fromX
	dy := tipY - fromY
	l := math.Hypot(dx, dy)
	if l == 0 {
		return
	}
	ux, uy := dx/l, dy/l
	size := 9.0
	bx := tipX - ux*size
	by := tipY - uy*size
	px, py := -uy, ux
	half := size * 0.45
	doc.Polygon([]render.Point{
		{X: bx + px*half, Y: by + py*half},
		{X: bx - px*half, Y: by - py*half},
		{X: tipX, Y: tipY},
	}, color, "", 0, "")
}

func drawRelLabel(doc *render.Doc, r *Rel, label string, cx, cy float64, th render.Theme, color string) {
	cx += r.OffsetX
	cy += r.OffsetY
	var lines []labelLine
	if label != "" {
		st := text.Style{Family: th.FontFamily, Size: c4MessageFontSize}
		for _, l := range wrapText(label, st, 0) {
			lines = append(lines, labelLine{text: l, size: c4MessageFontSize})
		}
	}
	if r.Techn != "" {
		st := text.Style{Family: th.FontFamily, Size: c4MessageFontSize}
		for _, l := range wrapText("["+r.Techn+"]", st, 0) {
			lines = append(lines, labelLine{text: l, size: c4MessageFontSize, italic: true})
		}
	}
	if len(lines) == 0 {
		return
	}
	w, h := 0.0, 0.0
	for _, l := range lines {
		if lw := text.Measure(l.text, text.Style{Family: th.FontFamily, Size: l.size, Bold: l.bold}); lw > w {
			w = lw
		}
		h += l.size * text.LineHeightFactor
	}
	padX, padY := 4.0, 2.0
	doc.Rect(cx-w/2-padX, cy-h/2-padY, w+padX*2, h+padY*2, 3, th.LineLabelBg, "", 0, "")
	y := cy - h/2
	for _, l := range lines {
		doc.Text(cx, y+l.size*0.8, l.text, render.TextStyle{
			Family: th.FontFamily, Size: l.size, Italic: l.italic, Color: color, Anchor: "middle",
		}, "")
		y += l.size * text.LineHeightFactor
	}
}

// ---- 配色 ----

func resolveTheme(th render.Theme) render.Theme {
	def := render.DefaultTheme(th.Dark)
	if th.FontFamily == "" {
		th.FontFamily = def.FontFamily
	}
	if th.FontSize <= 0 {
		th.FontSize = def.FontSize
	}
	if th.NodeFill == "" {
		th.NodeFill = def.NodeFill
	}
	if th.NodeStroke == "" {
		th.NodeStroke = def.NodeStroke
	}
	if th.NodeText == "" {
		th.NodeText = def.NodeText
	}
	if th.LineStroke == "" {
		th.LineStroke = def.LineStroke
	}
	if th.LineText == "" {
		th.LineText = def.LineText
	}
	if th.LineLabelBg == "" {
		th.LineLabelBg = def.LineLabelBg
	}
	if th.ClusterFill == "" {
		th.ClusterFill = def.ClusterFill
	}
	if th.ClusterStroke == "" {
		th.ClusterStroke = def.ClusterStroke
	}
	if th.ClusterText == "" {
		th.ClusterText = def.ClusterText
	}
	if len(th.Palette) == 0 {
		th.Palette = def.Palette
	}
	return th
}

func elementColors(e *Element, th render.Theme) (fill, stroke, textColor string) {
	fill = familyColor(e, th)
	if e.External() {
		fill = mix(fill, th.ClusterFill, 0.55)
	}
	if e.BgColor != "" {
		fill = e.BgColor
	}
	stroke = darken(fill, 0.25)
	if e.BorderColor != "" {
		stroke = e.BorderColor
	}
	textColor = contrastText(fill)
	if e.FontColor != "" {
		textColor = e.FontColor
	}
	return fill, stroke, textColor
}

func familyColor(e *Element, th render.Theme) string {
	pal := th.Palette
	if len(pal) == 0 {
		pal = render.DefaultTheme(th.Dark).Palette
	}
	idx := 1
	switch e.Family() {
	case "person":
		idx = 0
	case "system":
		idx = 1
	case "container":
		idx = 2
	case "component":
		idx = 3
	}
	return pal[idx%len(pal)]
}

func parseHex(s string) (r, g, b float64, ok bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return 0, 0, 0, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return float64((v>>16)&0xff) / 255, float64((v>>8)&0xff) / 255, float64(v&0xff) / 255, true
}

func hexColor(r, g, b float64) string {
	clamp := func(x float64) int {
		if x < 0 {
			return 0
		}
		if x > 1 {
			return 255
		}
		return int(math.Round(x * 255))
	}
	return fmt.Sprintf("#%02x%02x%02x", clamp(r), clamp(g), clamp(b))
}

func darken(c string, f float64) string {
	r, g, b, ok := parseHex(c)
	if !ok {
		return c
	}
	return hexColor(r*(1-f), g*(1-f), b*(1-f))
}

func mix(a, b string, t float64) string {
	ar, ag, ab, ok1 := parseHex(a)
	br, bg, bb, ok2 := parseHex(b)
	if !ok1 || !ok2 {
		return a
	}
	return hexColor(ar+(br-ar)*t, ag+(bg-ag)*t, ab+(bb-ab)*t)
}

func relLum(r, g, b float64) float64 {
	lin := func(c float64) float64 {
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
}

// contrastText 在白色与深色之间选与底色对比度更高的文字色。
func contrastText(fill string) string {
	r, g, b, ok := parseHex(fill)
	if !ok {
		return "#1a1f24"
	}
	l := relLum(r, g, b)
	white := 1.05 / (l + 0.05)
	dr, dg, db, _ := parseHex("#1a1f24")
	ld := relLum(dr, dg, db)
	dark := (math.Max(l, ld) + 0.05) / (math.Min(l, ld) + 0.05)
	if white >= dark {
		return "#ffffff"
	}
	return "#1a1f24"
}
