package swimlanes

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/xmengnet/go-mermaid/diagram"
	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// Render 布局并绘制一张 swimlane-beta 图。
//
// 它把布局结果写回 d（节点 X/Y、泳道矩形、边折线），只输出保守 SVG 子集：
// rect、circle、polygon、polyline、path 与 text，没有 filter、foreignObject
// 或 marker。空图返回 render.EmptySVG()。
func Render(d *Diagram, th render.Theme) (string, error) {
	if d == nil {
		return "", fmt.Errorf("swimlanes: nil diagram")
	}
	if len(d.Nodes) == 0 && len(d.Lanes) == 0 {
		return render.EmptySVG(), nil
	}
	th = normalizeTheme(th)
	d.layout(th)

	minX, minY, maxX, maxY := d.bounds()
	titleH := 0.0
	if strings.TrimSpace(d.Title) != "" {
		titleH = th.FontSize * 1.8
	}
	pad := viewportPad
	docMinX := minX - pad
	docMinY := minY - pad - titleH
	docW := (maxX - minX) + pad*2
	docH := (maxY - minY) + pad*2 + titleH

	doc := render.NewDoc()
	doc.MinX = docMinX
	doc.MinY = docMinY
	doc.SetSize(docW, docH)

	if th.Background != "" {
		doc.Rect(docMinX, docMinY, docW, docH, 0, th.Background, "", 0, `class="swimlanes-background"`)
	}

	horizontal := flowHorizontal(d.Direction)

	// 绘制顺序是刻意的：泳道色带 → 嵌套 subgraph 盒子 → 边 → 边标签 →
	// 节点 → 标题。后画的东西绝不能切到先画的文字。
	for _, l := range d.Lanes {
		drawLane(doc, l, th, horizontal)
	}
	d.drawGroups(doc, th)
	for _, e := range d.Edges {
		drawEdgePath(doc, e, th)
	}
	for _, e := range d.Edges {
		if e.Label != "" && len(e.Points) >= 2 {
			drawEdgeLabel(doc, e, th)
		}
	}
	for _, n := range d.Nodes {
		drawNode(doc, n, th)
	}
	if titleH > 0 {
		doc.Text(docMinX+docW/2, minY-pad-titleH*0.3, d.Title, render.TextStyle{
			Family: th.FontFamily, Size: th.FontSize * 1.15, Bold: true,
			Color: th.NodeText, Anchor: "middle",
		}, `class="swimlanes-title"`)
	}
	return doc.String(), nil
}

// normalizeTheme 补齐调用方没有设置的调色板字段。
func normalizeTheme(th render.Theme) render.Theme {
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

// bounds 返回全部泳道与节点的包围盒。
func (d *Diagram) bounds() (minX, minY, maxX, maxY float64) {
	minX, minY = math.Inf(1), math.Inf(1)
	maxX, maxY = math.Inf(-1), math.Inf(-1)
	add := func(x, y, w, h float64) {
		minX = math.Min(minX, x)
		minY = math.Min(minY, y)
		maxX = math.Max(maxX, x+w)
		maxY = math.Max(maxY, y+h)
	}
	for _, l := range d.Lanes {
		add(l.X, l.Y, l.Width, l.Height)
	}
	for _, n := range d.Nodes {
		add(n.X-n.Width/2, n.Y-n.Height/2, n.Width, n.Height)
	}
	if math.IsInf(minX, 1) {
		return 0, 0, 0, 0
	}
	return minX, minY, maxX, maxY
}

// drawLane 画一条泳道的色带、标题带与标题文字。
func drawLane(doc *render.Doc, l *Lane, th render.Theme, horizontal bool) {
	body, border, titleFill, titleText := laneColors(th, l.ColorIndex)
	doc.Rect(l.X, l.Y, l.Width, l.Height, 0, body, border, 1.5, `class="swimlane-body"`)

	bandX, bandY := l.X, l.Y
	bandW, bandH := l.Width, l.TitleHeight
	if horizontal {
		// 横向条带：标题带在左侧，竖排。
		bandW, bandH = l.TitleHeight, l.Height
	}
	// 合成泳道没有标题，标题带留白即可，不画色块。
	if l.Label == "" {
		return
	}
	doc.Rect(bandX, bandY, bandW, bandH, 0, titleFill, border, 1.5, `class="swimlane-title"`)

	st := render.TextStyle{
		Family: th.FontFamily, Size: th.FontSize, Bold: true,
		Color: titleText, Anchor: "middle",
	}
	cx := bandX + bandW/2
	cy := bandY + bandH/2
	// 标题沿标题带的长边排布：纵向泳道沿宽度，横向泳道沿高度。
	avail := bandW - 8
	if horizontal {
		avail = bandH - 8
	}
	lines := text.Wrap(l.Label, text.Style{Family: th.FontFamily, Size: th.FontSize, Bold: true}, avail)
	if horizontal {
		doc.Transform(fmt.Sprintf("rotate(-90 %.2f %.2f)", cx, cy), func() {
			doc.TextLines(cx, cy, lines, st, `class="swimlane-label"`)
		})
		return
	}
	doc.TextLines(cx, cy, lines, st, `class="swimlane-label"`)
}

// drawGroups 把嵌套 subgraph 画成虚线盒子。
func (d *Diagram) drawGroups(doc *render.Doc, th render.Theme) {
	for _, g := range d.Groups {
		minX, minY := math.Inf(1), math.Inf(1)
		maxX, maxY := math.Inf(-1), math.Inf(-1)
		count := 0
		for _, n := range d.Nodes {
			if !d.inGroup(n, g.ID) {
				continue
			}
			count++
			minX = math.Min(minX, n.X-n.Width/2)
			minY = math.Min(minY, n.Y-n.Height/2)
			maxX = math.Max(maxX, n.X+n.Width/2)
			maxY = math.Max(maxY, n.Y+n.Height/2)
		}
		if count == 0 {
			continue
		}
		const padX, padTop, padBottom = 10.0, 22.0, 10.0
		doc.Rect(minX-padX, minY-padTop, (maxX-minX)+padX*2, (maxY-minY)+padTop+padBottom,
			4, "none", th.ClusterStroke, 1.2,
			` stroke-dasharray="4 3" class="swimlane-group"`)
		if g.Label == "" {
			continue
		}
		doc.Text(minX-padX+6, minY-padTop+14, g.Label, render.TextStyle{
			Family: th.FontFamily, Size: th.FontSize * 0.9,
			Color: th.ClusterText, Anchor: "start",
		}, `class="swimlane-group-label"`)
	}
}

// inGroup 报告节点是否（直接或间接）属于指定 subgraph。
func (d *Diagram) inGroup(n *diagram.Node, groupID string) bool {
	seen := make(map[string]bool, 4)
	cur := n.Parent
	for cur != "" && !seen[cur] {
		if cur == groupID {
			return true
		}
		seen[cur] = true
		sg := d.subByID[cur]
		if sg == nil {
			return false
		}
		cur = sg.Parent
	}
	return false
}

// drawEdgePath 画一条边的折线与端点标记。
func drawEdgePath(doc *render.Doc, e *diagram.Edge, th render.Theme) {
	if e.Style == "invisible" || len(e.Points) < 2 {
		return
	}
	if e.Styles["stroke"] == "none" {
		return
	}
	stroke := th.LineStroke
	width := 1.5
	dash := ""
	switch e.Style {
	case "dotted":
		dash = "2 2"
	case "thick":
		width = 3
	}
	if v := e.Styles["stroke"]; v != "" {
		stroke = v
	}
	if v := e.Styles["stroke-width"]; v != "" {
		width = parsePx(v, width)
	}
	if v := e.Styles["stroke-dasharray"]; v != "" {
		dash = v
	}
	extra := ""
	if dash != "" {
		extra = ` stroke-dasharray="` + dash + `"`
	}
	doc.Polyline(toRenderPoints(e.Points), stroke, width, extra)

	lineTheme := th
	lineTheme.LineStroke = stroke
	if e.StartMarker != "" {
		drawMarker(doc, e.Points[0], unitVector(e.Points[0], e.Points[1]), e.StartMarker, lineTheme, true)
	}
	if e.EndMarker != "" {
		n := len(e.Points)
		drawMarker(doc, e.Points[n-1], unitVector(e.Points[n-2], e.Points[n-1]), e.EndMarker, lineTheme, false)
	}
}

// drawEdgeLabel 画边标签及其底色块。
func drawEdgeLabel(doc *render.Doc, e *diagram.Edge, th render.Theme) {
	st := text.Style{Family: th.FontFamily, Size: th.FontSize}
	if v := e.Styles["font-size"]; v != "" {
		st.Size = parsePx(v, st.Size)
	}
	lines := text.Wrap(e.Label, st, wrapWidth)
	tw, thgt := text.MeasureLines(lines, st)
	x, y := e.LabelX, e.LabelY
	const padX, padY = 4.0, 2.0
	doc.Rect(x-tw/2-padX, y-thgt/2-padY, tw+padX*2, thgt+padY*2, 2,
		th.LineLabelBg, "", 0, `class="edge-label-bg"`)
	color := th.LineText
	if v := e.Styles["color"]; v != "" {
		color = v
	}
	doc.TextLines(x, y, lines, render.TextStyle{
		Family: th.FontFamily, Size: st.Size, Color: color, Anchor: "middle",
	}, `class="edge-label"`)
}

// drawMarker 在端点画箭头、圆点或叉号。
func drawMarker(doc *render.Doc, p, dir diagram.Point, kind string, th render.Theme, atStart bool) {
	if atStart {
		dir = diagram.Point{X: -dir.X, Y: -dir.Y}
	}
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
		const r = 4.0
		doc.Path(linePath(c.X-r, c.Y-r, c.X+r, c.Y+r), "none", th.LineStroke, 1.6, "")
		doc.Path(linePath(c.X-r, c.Y+r, c.X+r, c.Y-r), "none", th.LineStroke, 1.6, "")
	}
}

// unitVector 返回从 a 指向 b 的单位向量；两点重合时返回零向量。
func unitVector(a, b diagram.Point) diagram.Point {
	dx, dy := b.X-a.X, b.Y-a.Y
	d := math.Hypot(dx, dy)
	if d < 1e-9 {
		return diagram.Point{}
	}
	return diagram.Point{X: dx / d, Y: dy / d}
}

// toRenderPoints 把 diagram.Point 转成 render.Point。
func toRenderPoints(pts []diagram.Point) []render.Point {
	out := make([]render.Point, len(pts))
	for i, p := range pts {
		out[i] = render.Point{X: p.X, Y: p.Y}
	}
	return out
}

// hexRGB 是 8 位 RGB 三元组。
type hexRGB struct{ r, g, b uint8 }

// parseHex 解析 `#rgb` / `#rrggbb` 形式的颜色。
func parseHex(s string) (hexRGB, bool) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "#") {
		return hexRGB{}, false
	}
	h := s[1:]
	switch len(h) {
	case 3:
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	case 6:
	default:
		return hexRGB{}, false
	}
	v, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return hexRGB{}, false
	}
	return hexRGB{r: uint8(v >> 16), g: uint8(v >> 8), b: uint8(v)}, true
}

// mixHex 按权重 t 把 a 混向 b，返回 `#rrggbb`。
func mixHex(a, b hexRGB, t float64) string {
	mix := func(x, y uint8) uint8 {
		return uint8(math.Round(float64(x)*(1-t) + float64(y)*t))
	}
	return fmt.Sprintf("#%02x%02x%02x", mix(a.r, b.r), mix(a.g, b.g), mix(a.b, b.b))
}

// readableOn 按相对亮度挑选在给定底色上可读的文字颜色。
func readableOn(c hexRGB) string {
	lum := (0.2126*float64(c.r) + 0.7152*float64(c.g) + 0.0722*float64(c.b)) / 255
	if lum > 0.6 {
		return "#1f2328"
	}
	return "#ffffff"
}

// laneColors 返回一条泳道的（底色、边框、标题带底色、标题文字色）。
//
// 配色口径：边框与标题带取 th.Palette 的槽位色，泳道底色是该色的浅/深
// 淡化版（浅色主题混白、深色主题混黑），标题文字按亮度自动取黑或白，
// 因此深浅两套主题都能读。
func laneColors(th render.Theme, index int) (body, border, titleFill, titleText string) {
	body = th.ClusterFill
	border = th.ClusterStroke
	titleFill = th.ClusterFill
	titleText = th.ClusterText
	if len(th.Palette) == 0 {
		return body, border, titleFill, titleText
	}
	c := th.Palette[index%len(th.Palette)]
	rgb, ok := parseHex(c)
	if !ok {
		return body, border, titleFill, titleText
	}
	border = c
	titleFill = c
	titleText = readableOn(rgb)
	if th.Dark {
		body = mixHex(rgb, hexRGB{r: 0x0d, g: 0x11, b: 0x17}, 0.84)
	} else {
		body = mixHex(rgb, hexRGB{r: 0xff, g: 0xff, b: 0xff}, 0.88)
	}
	return body, border, titleFill, titleText
}
