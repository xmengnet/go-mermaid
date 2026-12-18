package wardley

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// 布局常量，对齐上游 wardleyRenderer.ts 的 getConfigValues 默认值。
const (
	padDefault      = 48.0
	nodeRadius      = 6.0
	nodeLabelOffset = 8.0
	axisFontSize    = 12.0
	labelFontSize   = 10.0
)

// squareSize 是 pipeline 父节点方块的边长（nodeRadius * 1.6）。
const squareSize = nodeRadius * 1.6

type pos struct {
	x, y float64
	node *Node
}

type renderer struct {
	d  *Diagram
	th render.Theme

	width, height   float64
	chartW, chartH  float64
	positions       map[string]*pos
	axisColor       string
	axisTextColor   string
	componentFill   string
	componentStroke string
	componentLabel  string
	linkStroke      string
	evolutionStroke string
	annotationFill  string
	background      string
}

// Render 按上游 wardleyRenderer.ts 的口径布局并绘制 wardley-beta 地图。
// 输出只使用 render 包的保守 SVG 子集，不含 filter、foreignObject、style、
// marker、clipPath 或 use。
func Render(d *Diagram, th render.Theme) (string, error) {
	if d == nil {
		return "", fmt.Errorf("wardley: nil diagram")
	}
	if th.FontFamily == "" {
		th.FontFamily = text.DefaultFamily
	}
	if th.FontSize <= 0 {
		th.FontSize = 13
	}
	if len(th.Palette) == 0 {
		th.Palette = render.DefaultTheme(th.Dark).Palette
	}
	r := &renderer{d: d, th: th}
	r.setupColors()
	r.layout()
	return r.draw(), nil
}

func (r *renderer) setupColors() {
	th := r.th
	r.background = th.Background
	if r.background == "" {
		if th.Dark {
			r.background = "#0d1117"
		} else {
			r.background = "#ffffff"
		}
	}
	r.axisColor = firstColor(th.LineStroke, "#666666")
	r.axisTextColor = firstColor(th.NodeText, th.LineText, "#333333")
	r.componentFill = firstColor(th.NodeFill, "#eeeeee")
	r.componentStroke = firstColor(th.NodeStroke, "#999999")
	r.componentLabel = firstColor(th.NodeText, "#333333")
	r.linkStroke = firstColor(th.LineStroke, "#666666")
	r.annotationFill = r.background
	r.evolutionStroke = th.Accent
	if len(th.Palette) > 2 {
		r.evolutionStroke = th.Palette[2]
	}
	if r.evolutionStroke == "" {
		r.evolutionStroke = "#dc3545"
	}
}

func firstColor(cs ...string) string {
	for _, c := range cs {
		if c != "" {
			return c
		}
	}
	return ""
}

func (r *renderer) layout() {
	r.width = r.d.Width
	if r.width <= 0 {
		r.width = DefaultWidth
	}
	r.height = r.d.Height
	if r.height <= 0 {
		r.height = DefaultHeight
	}
	r.chartW = r.width - 2*padDefault
	r.chartH = r.height - 2*padDefault

	r.positions = make(map[string]*pos, len(r.d.Nodes))
	for _, n := range r.d.Nodes {
		r.positions[n.ID] = &pos{x: r.projectX(n.X), y: r.projectY(n.Y), node: n}
	}

	// pipeline 父节点被移到包围盒中心上方（同上游）。
	for _, pl := range r.d.Pipelines {
		if len(pl.Components) == 0 {
			continue
		}
		comps := make([]*pos, 0, len(pl.Components))
		for _, id := range pl.Components {
			if p := r.positions[id]; p != nil {
				comps = append(comps, p)
			}
		}
		if len(comps) == 0 {
			continue
		}
		sort.SliceStable(comps, func(i, j int) bool { return comps[i].node.X < comps[j].node.X })
		minX, maxX := comps[0].x, comps[0].x
		y := comps[0].y
		for _, c := range comps {
			if c.x < minX {
				minX = c.x
			}
			if c.x > maxX {
				maxX = c.x
			}
			y = c.y
		}
		boxTop := y - (nodeRadius*4)/2
		if pp := r.positions[pl.NodeID]; pp != nil {
			pp.x = (minX + maxX) / 2
			pp.y = boxTop - squareSize/6
		}
	}
}

func (r *renderer) projectX(v float64) float64 {
	return padDefault + (v/100)*r.chartW
}

func (r *renderer) projectY(v float64) float64 {
	return r.height - padDefault - (v/100)*r.chartH
}

func (r *renderer) draw() string {
	doc := render.NewDoc()
	doc.SetSize(r.width, r.height)

	// 背景
	doc.Rect(0, 0, r.width, r.height, 0, r.background, "", 0, `class="wardley-background"`)

	r.drawTitle(doc)
	r.drawAxes(doc)
	r.drawStages(doc)
	r.drawPipelines(doc)
	r.drawLinks(doc)
	r.drawTrends(doc)
	r.drawNodes(doc)
	r.drawAnnotations(doc)
	r.drawNotes(doc)
	r.drawMarkers(doc)

	return doc.String()
}

func (r *renderer) drawTitle(doc *render.Doc) {
	if r.d.Title == "" {
		return
	}
	size := axisFontSize * 1.05
	doc.Text(r.width/2, padDefault/2+size*0.35, r.d.Title, render.TextStyle{
		Family: r.th.FontFamily,
		Size:   size,
		Bold:   true,
		Color:  r.axisTextColor,
		Anchor: "middle",
	}, `class="wardley-title"`)
}

func (r *renderer) drawAxes(doc *render.Doc) {
	// 横轴（底部）与纵轴（左侧）。
	r.line(doc, padDefault, r.height-padDefault, r.width-padDefault, r.height-padDefault, r.axisColor, 1, "")
	r.line(doc, padDefault, padDefault, padDefault, r.height-padDefault, r.axisColor, 1, "")

	// 横轴标签 "Evolution"。
	doc.Text(padDefault+r.chartW/2, r.height-padDefault/4, "Evolution", render.TextStyle{
		Family: r.th.FontFamily,
		Size:   axisFontSize,
		Bold:   true,
		Color:  r.axisTextColor,
		Anchor: "middle",
	}, `class="wardley-axis-label wardley-axis-label-x"`)

	// 纵轴标签 "Visibility"，绕锚点旋转 -90 度。
	cx := padDefault / 3
	cy := padDefault + r.chartH/2
	doc.Transform(fmt.Sprintf("rotate(-90 %.2f %.2f)", cx, cy), func() {
		doc.Text(cx, cy, "Visibility", render.TextStyle{
			Family: r.th.FontFamily,
			Size:   axisFontSize,
			Bold:   true,
			Color:  r.axisTextColor,
			Anchor: "middle",
		}, `class="wardley-axis-label wardley-axis-label-y"`)
	})
}

func (r *renderer) drawStages(doc *render.Doc) {
	stages := r.d.Axes.Stages
	if len(stages) == 0 {
		stages = DefaultStages
	}
	boundaries := r.d.Axes.StageBoundaries

	type span struct{ start, end float64 }
	spans := make([]span, 0, len(stages))
	if len(boundaries) == len(stages) {
		prev := 0.0
		for _, b := range boundaries {
			spans = append(spans, span{start: prev, end: b})
			prev = b
		}
	} else {
		w := 1.0 / float64(len(stages))
		for i := range stages {
			spans = append(spans, span{start: float64(i) * w, end: float64(i+1) * w})
		}
	}

	for i, stage := range stages {
		sp := spans[i]
		startX := padDefault + sp.start*r.chartW
		endX := padDefault + sp.end*r.chartW
		centerX := (startX + endX) / 2

		if i > 0 {
			r.line(doc, startX, padDefault, startX, r.height-padDefault, r.axisColor, 1,
				`stroke-dasharray="5 5" opacity="0.8" class="wardley-stage-divider"`)
		}
		doc.Text(centerX, r.height-padDefault/1.5, stage, render.TextStyle{
			Family: r.th.FontFamily,
			Size:   axisFontSize - 2,
			Color:  r.axisTextColor,
			Anchor: "middle",
		}, `class="wardley-stage-label"`)
	}
}

func (r *renderer) drawPipelines(doc *render.Doc) {
	for _, pl := range r.d.Pipelines {
		if len(pl.Components) == 0 {
			continue
		}
		comps := make([]*pos, 0, len(pl.Components))
		for _, id := range pl.Components {
			if p := r.positions[id]; p != nil {
				comps = append(comps, p)
			}
		}
		if len(comps) == 0 {
			continue
		}
		sort.SliceStable(comps, func(i, j int) bool { return comps[i].node.X < comps[j].node.X })

		// 相邻组件之间的虚线演化连线。
		for i := 0; i+1 < len(comps); i++ {
			r.line(doc, comps[i].x, comps[i].y, comps[i+1].x, comps[i+1].y, r.linkStroke, 1,
				`stroke-dasharray="4 4" class="wardley-pipeline-evolution-link"`)
		}

		minX, maxX := comps[0].x, comps[0].x
		y := comps[0].y
		for _, c := range comps {
			if c.x < minX {
				minX = c.x
			}
			if c.x > maxX {
				maxX = c.x
			}
			y = c.y
		}
		const boxPad = 15.0
		boxH := nodeRadius * 4
		boxTop := y - boxH/2
		doc.Rect(minX-boxPad, boxTop, maxX-minX+boxPad*2, boxH, 4, "none", r.axisColor, 1.5,
			`class="wardley-pipeline-box"`)
	}
}

func (r *renderer) drawLinks(doc *render.Doc) {
	for _, l := range r.d.Links {
		sp := r.positions[l.Source]
		tp := r.positions[l.Target]
		if sp == nil || tp == nil {
			continue
		}
		// 过滤掉 pipeline 子组件指向父节点的连线（同上游）。
		if r.isPipelineChildOf(l.Target, l.Source) {
			continue
		}
		sr := r.radiusFor(sp.node)
		tr := r.radiusFor(tp.node)
		dx := tp.x - sp.x
		dy := tp.y - sp.y
		dist := math.Hypot(dx, dy)
		if dist < 1e-6 {
			continue
		}
		ux, uy := dx/dist, dy/dist
		x1 := sp.x + ux*sr
		y1 := sp.y + uy*sr
		x2 := tp.x - ux*tr
		y2 := tp.y - uy*tr

		extra := `class="wardley-link"`
		if l.Dashed {
			extra = `stroke-dasharray="6 6" class="wardley-link wardley-link--dashed"`
		}
		r.line(doc, x1, y1, x2, y2, r.linkStroke, 1, extra)

		if l.Flow == FlowForward || l.Flow == FlowBidirectional {
			r.arrowHead(doc, x2, y2, ux, uy, r.linkStroke)
		}
		if l.Flow == FlowBackward || l.Flow == FlowBidirectional {
			r.arrowHead(doc, x1, y1, -ux, -uy, r.linkStroke)
		}

		if l.Label != "" {
			midX := (sp.x + tp.x) / 2
			midY := (sp.y + tp.y) / 2
			perpX := dy / dist
			perpY := -dx / dist
			lx := midX + perpX*8
			ly := midY + perpY*8
			angle := math.Atan2(dy, dx) * 180 / math.Pi
			if angle > 90 || angle < -90 {
				angle += 180
			}
			doc.Transform(fmt.Sprintf("rotate(%.2f %.2f %.2f)", angle, lx, ly), func() {
				doc.Text(lx, ly+labelFontSize*0.35, l.Label, render.TextStyle{
					Family: r.th.FontFamily,
					Size:   labelFontSize,
					Color:  r.axisTextColor,
					Anchor: "middle",
				}, `class="wardley-link-label"`)
			})
		}
	}
}

func (r *renderer) drawTrends(doc *render.Doc) {
	for _, t := range r.d.Trends {
		origin := r.positions[t.NodeID]
		if origin == nil {
			continue
		}
		tx := r.projectX(t.TargetX)
		ty := r.projectY(t.TargetY)
		dx := tx - origin.x
		dy := ty - origin.y
		dist := math.Hypot(dx, dy)
		if dist < 1e-6 {
			continue
		}
		ux, uy := dx/dist, dy/dist
		shorten := nodeRadius + 2
		ex, ey := tx, ty
		if dist > shorten {
			ex = tx - ux*shorten
			ey = ty - uy*shorten
		}
		r.line(doc, origin.x, origin.y, ex, ey, r.evolutionStroke, 1,
			`stroke-dasharray="4 4" class="wardley-trend"`)
		r.arrowHead(doc, ex, ey, ux, uy, r.evolutionStroke)
	}
}

func (r *renderer) drawNodes(doc *render.Doc) {
	overlayR := nodeRadius * 2
	buildFill := mixColor(r.componentFill, r.componentStroke, 0.15)
	buyFill := mixColor(r.componentFill, r.componentStroke, 0.45)
	outsourceFill := mixColor(r.componentFill, r.componentStroke, 0.75)

	for _, n := range r.d.Nodes {
		p := r.positions[n.ID]
		if p == nil {
			continue
		}
		// 策略覆盖圆先画（在节点后面）。
		switch n.Strategy {
		case StrategyOutsource:
			doc.Circle(p.x, p.y, overlayR, outsourceFill, r.componentStroke, 1, `class="wardley-outsource-overlay"`)
		case StrategyBuy:
			doc.Circle(p.x, p.y, overlayR, buyFill, r.componentStroke, 1, `class="wardley-buy-overlay"`)
		case StrategyBuild:
			doc.Circle(p.x, p.y, overlayR, buildFill, r.componentStroke, 1, `class="wardley-build-overlay"`)
		case StrategyMarket:
			r.drawMarket(doc, p)
		}

		// 普通节点圆（排除 market、pipeline 父节点与 anchor）。
		if !n.IsPipelineParent && n.Strategy != StrategyMarket && n.Class != ClassAnchor {
			doc.Circle(p.x, p.y, nodeRadius, r.componentFill, r.componentStroke, 1, `class="wardley-node-circle"`)
		}

		// pipeline 父节点方块。
		if n.IsPipelineParent {
			doc.Rect(p.x-squareSize/2, p.y-squareSize/2, squareSize, squareSize, 0,
				r.componentFill, r.componentStroke, 1, `class="wardley-pipeline-parent"`)
		}

		// inertia 竖线。
		if n.Inertia {
			r.drawInertia(doc, p, n)
		}

		// 标签。
		r.drawNodeLabel(doc, p, n)
	}
}

func (r *renderer) drawMarket(doc *render.Doc, p *pos) {
	overlayR := nodeRadius * 2
	smallR := nodeRadius * 0.7
	triR := nodeRadius * 1.2
	cos30 := math.Cos(math.Pi / 6)
	sin30 := math.Sin(math.Pi / 6)

	doc.Circle(p.x, p.y, overlayR, r.background, r.componentStroke, 1, `class="wardley-market-overlay"`)

	top := render.Point{X: p.x, Y: p.y - triR}
	bl := render.Point{X: p.x - triR*cos30, Y: p.y + triR*sin30}
	br := render.Point{X: p.x + triR*cos30, Y: p.y + triR*sin30}
	r.line(doc, top.X, top.Y, bl.X, bl.Y, r.componentStroke, 1, `class="wardley-market-line"`)
	r.line(doc, bl.X, bl.Y, br.X, br.Y, r.componentStroke, 1, `class="wardley-market-line"`)
	r.line(doc, br.X, br.Y, top.X, top.Y, r.componentStroke, 1, `class="wardley-market-line"`)

	doc.Circle(top.X, top.Y, smallR, r.background, r.componentStroke, 2, `class="wardley-market-dot"`)
	doc.Circle(bl.X, bl.Y, smallR, r.background, r.componentStroke, 2, `class="wardley-market-dot"`)
	doc.Circle(br.X, br.Y, smallR, r.background, r.componentStroke, 2, `class="wardley-market-dot"`)
}

func (r *renderer) drawInertia(doc *render.Doc, p *pos, n *Node) {
	offset := nodeRadius + 15
	lineH := nodeRadius * 2
	if n.IsPipelineParent {
		offset = squareSize/2 + 15
		lineH = squareSize
	}
	if n.Strategy != "" {
		offset += nodeRadius + 10
	}
	r.line(doc, p.x+offset, p.y-lineH/2, p.x+offset, p.y+lineH/2, r.componentStroke, 6,
		`class="wardley-inertia"`)
}

func (r *renderer) drawNodeLabel(doc *render.Doc, p *pos, n *Node) {
	var x, y float64
	anchor := "start"
	bold := false
	if n.Class == ClassAnchor {
		anchor = "middle"
		bold = true
		if n.HasLabelOffset {
			x = p.x + n.LabelOffsetX
			y = p.y + n.LabelOffsetY
		} else {
			x = p.x
			y = p.y - 3
		}
	} else {
		defX := nodeLabelOffset
		defY := -nodeLabelOffset
		if n.Strategy != "" && !n.HasLabelOffset {
			defX += 10
			defY -= 10
		}
		if n.HasLabelOffset {
			x = p.x + n.LabelOffsetX
			y = p.y + n.LabelOffsetY
		} else {
			x = p.x + defX
			y = p.y + defY
		}
	}
	doc.Text(x, y, n.Label, render.TextStyle{
		Family: r.th.FontFamily,
		Size:   labelFontSize,
		Bold:   bold,
		Color:  r.componentLabel,
		Anchor: anchor,
	}, `class="wardley-node-label"`)
}

func (r *renderer) drawAnnotations(doc *render.Doc) {
	if len(r.d.Annotations) == 0 {
		return
	}
	for _, a := range r.d.Annotations {
		pts := make([]render.Point, 0, len(a.Coordinates))
		for _, c := range a.Coordinates {
			pts = append(pts, render.Point{X: r.projectX(c.X), Y: r.projectY(c.Y)})
		}
		for i := 0; i+1 < len(pts); i++ {
			r.line(doc, pts[i].X, pts[i].Y, pts[i+1].X, pts[i+1].Y, r.axisColor, 1.5,
				`stroke-dasharray="4 4" class="wardley-annotation-line"`)
		}
		for _, pt := range pts {
			doc.Circle(pt.X, pt.Y, 10, r.annotationFill, r.axisColor, 1.5, `class="wardley-annotation"`)
			doc.Text(pt.X, pt.Y+3.5, fmt.Sprintf("%d", a.Number), render.TextStyle{
				Family: r.th.FontFamily,
				Size:   10,
				Bold:   true,
				Color:  r.axisTextColor,
				Anchor: "middle",
			}, `class="wardley-annotation-number"`)
		}
	}

	if r.d.AnnotationsBox == nil {
		return
	}
	r.drawAnnotationsBox(doc)
}

func (r *renderer) drawAnnotationsBox(doc *render.Doc) {
	const (
		boxPad     = 10.0
		lineHeight = 16.0
		fontSize   = 11.0
	)
	sorted := make([]*Annotation, 0, len(r.d.Annotations))
	for _, a := range r.d.Annotations {
		if a.Text != "" {
			sorted = append(sorted, a)
		}
	}
	if len(sorted) == 0 {
		return
	}
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Number < sorted[j].Number })

	lines := make([]string, len(sorted))
	maxW := 0.0
	for i, a := range sorted {
		lines[i] = fmt.Sprintf("%d. %s", a.Number, a.Text)
		if w := text.Measure(lines[i], text.Style{Family: r.th.FontFamily, Size: fontSize}); w > maxW {
			maxW = w
		}
	}

	boxW := maxW + boxPad*2 + 12
	boxH := float64(len(sorted))*lineHeight + boxPad*2 + fontSize/2

	boxX := r.projectX(r.d.AnnotationsBox.X)
	boxY := r.projectY(r.d.AnnotationsBox.Y)
	// 夹在图内。
	minX := padDefault
	maxX := r.width - padDefault - boxW
	minY := padDefault
	maxY := r.height - padDefault - boxH
	boxX = math.Max(minX, math.Min(boxX, maxX))
	boxY = math.Max(minY, math.Min(boxY, maxY))

	doc.Rect(boxX, boxY, boxW, boxH, 4, r.annotationFill, r.axisColor, 1.5,
		`class="wardley-annotations-box"`)
	for i, line := range lines {
		doc.Text(boxX+boxPad, boxY+boxPad+float64(i+1)*lineHeight, line, render.TextStyle{
			Family: r.th.FontFamily,
			Size:   fontSize,
			Color:  r.axisTextColor,
			Anchor: "start",
		}, `class="wardley-annotations-text"`)
	}
}

func (r *renderer) drawNotes(doc *render.Doc) {
	for _, n := range r.d.Notes {
		doc.Text(r.projectX(n.X), r.projectY(n.Y), n.Text, render.TextStyle{
			Family: r.th.FontFamily,
			Size:   11,
			Bold:   true,
			Color:  r.axisTextColor,
			Anchor: "start",
		}, `class="wardley-note"`)
	}
}

func (r *renderer) drawMarkers(doc *render.Doc) {
	const (
		arrowW = 60.0
		arrowH = 30.0
		headW  = 20.0
	)
	for _, m := range r.d.Accelerators {
		x := r.projectX(m.X)
		y := r.projectY(m.Y)
		d := fmt.Sprintf("M %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f Z",
			x, y-arrowH/2,
			x+arrowW-headW, y-arrowH/2,
			x+arrowW-headW, y-arrowH/2-8,
			x+arrowW, y,
			x+arrowW-headW, y+arrowH/2+8,
			x+arrowW-headW, y+arrowH/2,
			x, y+arrowH/2,
		)
		doc.Path(d, r.background, r.componentStroke, 1, `class="wardley-accelerator"`)
		doc.Text(x+arrowW/2, y+arrowH/2+15, m.Name, render.TextStyle{
			Family: r.th.FontFamily,
			Size:   10,
			Bold:   true,
			Color:  r.axisTextColor,
			Anchor: "middle",
		}, `class="wardley-accelerator-label"`)
	}
	for _, m := range r.d.Deaccelerators {
		x := r.projectX(m.X)
		y := r.projectY(m.Y)
		d := fmt.Sprintf("M %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f Z",
			x+arrowW, y-arrowH/2,
			x+headW, y-arrowH/2,
			x+headW, y-arrowH/2-8,
			x, y,
			x+headW, y+arrowH/2+8,
			x+headW, y+arrowH/2,
			x+arrowW, y+arrowH/2,
		)
		doc.Path(d, r.background, r.componentStroke, 1, `class="wardley-deaccelerator"`)
		doc.Text(x+arrowW/2, y+arrowH/2+15, m.Name, render.TextStyle{
			Family: r.th.FontFamily,
			Size:   10,
			Bold:   true,
			Color:  r.axisTextColor,
			Anchor: "middle",
		}, `class="wardley-deaccelerator-label"`)
	}
}

// ---- 绘制辅助 ----

func (r *renderer) line(doc *render.Doc, x1, y1, x2, y2 float64, stroke string, width float64, extra string) {
	d := fmt.Sprintf("M %.2f %.2f L %.2f %.2f", x1, y1, x2, y2)
	doc.Path(d, "none", stroke, width, extra)
}

// arrowHead 在 (tipX, tipY) 画一个指向 (dirX, dirY) 的实心小三角。
func (r *renderer) arrowHead(doc *render.Doc, tipX, tipY, dirX, dirY float64, color string) {
	const size = 9.0
	baseX := tipX - dirX*size
	baseY := tipY - dirY*size
	perpX := -dirY
	perpY := dirX
	half := size * 0.42
	doc.Polygon([]render.Point{
		{X: tipX, Y: tipY},
		{X: baseX + perpX*half, Y: baseY + perpY*half},
		{X: baseX - perpX*half, Y: baseY - perpY*half},
	}, color, "", 0, "")
}

func (r *renderer) radiusFor(n *Node) float64 {
	if n != nil && n.IsPipelineParent {
		return squareSize / math.Sqrt2
	}
	return nodeRadius
}

func (r *renderer) isPipelineChildOf(parentID, childID string) bool {
	for _, pl := range r.d.Pipelines {
		if pl.NodeID != parentID {
			continue
		}
		for _, c := range pl.Components {
			if c == childID {
				return true
			}
		}
	}
	return false
}

// mixColor 把两个十六进制颜色按 t（0..1）线性混合；解析失败时返回 a。
func mixColor(a, b string, t float64) string {
	ar, ag, ab, ok1 := parseHex(a)
	br, bg, bb, ok2 := parseHex(b)
	if !ok1 || !ok2 {
		return a
	}
	mix := func(x, y int) int {
		v := float64(x) + (float64(y)-float64(x))*t
		if v < 0 {
			v = 0
		}
		if v > 255 {
			v = 255
		}
		return int(math.Round(v))
	}
	return fmt.Sprintf("#%02x%02x%02x", mix(ar, br), mix(ag, bg), mix(ab, bb))
}

func parseHex(s string) (r, g, b int, ok bool) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "#") {
		return 0, 0, 0, false
	}
	h := s[1:]
	switch len(h) {
	case 3:
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	case 6:
	default:
		return 0, 0, 0, false
	}
	var v [3]int
	for i := 0; i < 3; i++ {
		n, err := parseHexByte(h[i*2 : i*2+2])
		if err != nil {
			return 0, 0, 0, false
		}
		v[i] = n
	}
	return v[0], v[1], v[2], true
}

func parseHexByte(s string) (int, error) {
	var n int
	for i := 0; i < len(s); i++ {
		c := s[i]
		var d int
		switch {
		case c >= '0' && c <= '9':
			d = int(c - '0')
		case c >= 'a' && c <= 'f':
			d = int(c-'a') + 10
		case c >= 'A' && c <= 'F':
			d = int(c-'A') + 10
		default:
			return 0, fmt.Errorf("非法十六进制字符 %q", c)
		}
		n = n*16 + d
	}
	return n, nil
}
