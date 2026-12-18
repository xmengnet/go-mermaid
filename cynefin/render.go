package cynefin

import (
	"fmt"
	"html"
	"math"
	"strings"

	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// 排版常量，对齐上游 cynefinRenderer.ts。
const (
	// maxConfusionItems 是混乱域最多显示的条目数（上游 MAX_CONFUSION_ITEMS）。
	maxConfusionItems = 3
	// itemHeight / itemGap / itemPaddingX 是条目徽标的尺寸（上游同名常量）。
	itemHeight   = 26.0
	itemGap      = 4.0
	itemPaddingX = 10.0
	// confusionItemHeight / confusionItemGap 是混乱域椭圆内更紧凑的徽标尺寸。
	confusionItemHeight = 20.0
	confusionItemGap    = 3.0
	// boundarySegments 是波浪边界的分段数（上游 segments = 7）。
	boundarySegments = 7
)

// domainMeta 是每个域的决策模型与实践类型副标题（上游 DOMAIN_META）。
type domainMeta struct {
	model    string
	practice string
}

var domainMetaByDomain = map[DomainName]domainMeta{
	Complex:     {model: "Probe \u2192 Sense \u2192 Respond", practice: "Emergent Practices"},
	Complicated: {model: "Sense \u2192 Analyse \u2192 Respond", practice: "Good Practices"},
	Clear:       {model: "Sense \u2192 Categorise \u2192 Respond", practice: "Best Practices"},
	Chaotic:     {model: "Act \u2192 Sense \u2192 Respond", practice: "Novel Practices"},
	Confusion:   {practice: "Disorder"},
}

// quadrantOrder 是四个象限的绘制顺序（上游 quadrantDomains）。
var quadrantOrder = []DomainName{Complex, Complicated, Chaotic, Clear}

// Render 按上游 cynefinRenderer.ts 的口径布局并绘制 Cynefin 框架图。
//
// 画布是 width x height 的四象限，四周留 padding；象限之间画三条波浪边界，
// 中心叠一个混乱域椭圆。域名、副标题、条目徽标与迁移箭头都按上游坐标摆放。
// 波形由固定种子驱动，因此同一份输入每次渲染完全一致。
func Render(d *Diagram, th render.Theme) (string, error) {
	if d == nil {
		return "", fmt.Errorf("cynefin: nil diagram")
	}
	th = normalizeTheme(th)
	cfg := d.Config.normalized()
	r := &renderer{d: d, th: th, cfg: cfg, surface: surfaceColor(th)}
	return r.render(), nil
}

type renderer struct {
	d       *Diagram
	th      render.Theme
	cfg     Config
	surface string
}

// rect 是象限的局部矩形。
type rect struct {
	x, y, w, h float64
}

func (r rect) cx() float64 { return r.x + r.w/2 }
func (r rect) cy() float64 { return r.y + r.h/2 }

// layouts 返回四个象限与混乱域的布局（上游 getDomainLayouts）。
func (r *renderer) layouts() map[DomainName]rect {
	hw, hh := r.cfg.Width/2, r.cfg.Height/2
	return map[DomainName]rect{
		Complex:     {x: 0, y: 0, w: hw, h: hh},
		Complicated: {x: hw, y: 0, w: hw, h: hh},
		Chaotic:     {x: 0, y: hh, w: hw, h: hh},
		Clear:       {x: hw, y: hh, w: hw, h: hh},
		Confusion:   {x: hw * 0.7, y: hh * 0.7, w: hw * 0.6, h: hh * 0.6},
	}
}

func (r *renderer) render() string {
	cfg := r.cfg
	totalW := cfg.Width + 2*cfg.Padding
	totalH := cfg.Height + 2*cfg.Padding

	doc := render.NewDoc()
	doc.SetSize(totalW, totalH)
	// 无障碍信息用 <title> / <desc>（W3C 推荐做法，也在保守子集白名单内）。
	if r.d.AccTitle != "" {
		doc.Raw("<title>" + html.EscapeString(r.d.AccTitle) + "</title>")
	}
	if r.d.AccDescr != "" {
		doc.Raw("<desc>" + html.EscapeString(r.d.AccDescr) + "</desc>")
	}

	layouts := r.layouts()
	doc.Translate(cfg.Padding, cfg.Padding, func() {
		r.drawQuadrants(doc, layouts)
		r.drawBoundaries(doc)
		r.drawConfusion(doc, layouts)
		r.drawLabels(doc, layouts)
		r.drawItems(doc, layouts)
		r.drawTransitions(doc, layouts)
	})
	return doc.String()
}

// domainColor 取该域在调色板中的颜色。
func (r *renderer) domainColor(name DomainName) string {
	idx := 0
	for i, n := range DomainNames() {
		if n == name {
			idx = i
			break
		}
	}
	p := r.th.Palette
	if len(p) == 0 {
		return r.th.NodeStroke
	}
	return p[idx%len(p)]
}

// fillFor 返回该域按 alpha 与页面底色混出的不透明填充。
func (r *renderer) fillFor(name DomainName, alpha float64) string {
	return blend(r.domainColor(name), r.surface, alpha)
}

// drawQuadrants 画四个象限的底色矩形。
func (r *renderer) drawQuadrants(doc *render.Doc, layouts map[DomainName]rect) {
	for _, name := range quadrantOrder {
		l := layouts[name]
		doc.Rect(l.x, l.y, l.w, l.h, 0, r.fillFor(name, 0.4), "", 0, "")
	}
}

// drawBoundaries 画三条波浪边界：竖向 fold、横向 boundary、下方 cliff。
func (r *renderer) drawBoundaries(doc *render.Doc) {
	amp := r.cfg.BoundaryAmplitude
	seed := r.cfg.Seed
	stroke := blend(r.th.LineStroke, r.surface, 0.55)
	doc.Path(foldPath(r.cfg.Width, r.cfg.Height, seed, amp), "none", stroke, 1.5, "")
	doc.Path(horizontalPath(r.cfg.Width, r.cfg.Height, seed, amp), "none", stroke, 1.5, "")
	doc.Path(cliffPath(r.cfg.Width, r.cfg.Height), "none", stroke, 2.5, "")
}

// drawConfusion 画中心的混乱域椭圆。
func (r *renderer) drawConfusion(doc *render.Doc, layouts map[DomainName]rect) {
	rx := r.cfg.Width * 0.15
	ry := r.cfg.Height * 0.15
	doc.Ellipse(r.cfg.Width/2, r.cfg.Height/2, rx, ry,
		r.fillFor(Confusion, 0.5), blend(r.th.LineStroke, r.surface, 0.55), 1.5, "")
}

// drawLabels 画域名与副标题。
func (r *renderer) drawLabels(doc *render.Doc, layouts map[DomainName]rect) {
	showDesc := !r.cfg.HideDomainDescriptions
	nameSize := r.th.FontSize + 3
	subSize := r.th.FontSize - 1

	for _, name := range quadrantOrder {
		l := layouts[name]
		fill := r.fillFor(name, 0.4)
		y := l.cy()
		if showDesc {
			y -= 30
		}
		doc.Text(l.cx(), y+nameSize*0.36, domainTitle(name), render.TextStyle{
			Family: r.th.FontFamily,
			Size:   nameSize,
			Bold:   true,
			Color:  readableText(fill),
			Anchor: "middle",
		}, "")
		if !showDesc {
			continue
		}
		meta := domainMetaByDomain[name]
		color := readableText(fill)
		doc.Text(l.cx(), l.cy()-10+subSize*0.36, meta.model, render.TextStyle{
			Family: r.th.FontFamily,
			Size:   subSize,
			Color:  color,
			Anchor: "middle",
		}, "")
		doc.Text(l.cx(), l.cy()+5+subSize*0.36, meta.practice, render.TextStyle{
			Family: r.th.FontFamily,
			Size:   subSize,
			Color:  color,
			Anchor: "middle",
		}, "")
	}

	// 混乱域标签。
	confFill := r.fillFor(Confusion, 0.5)
	confY := r.cfg.Height / 2
	if showDesc {
		confY -= 10
	}
	doc.Text(r.cfg.Width/2, confY+nameSize*0.36, "Confusion", render.TextStyle{
		Family: r.th.FontFamily,
		Size:   nameSize,
		Bold:   true,
		Color:  readableText(confFill),
		Anchor: "middle",
	}, "")
	if showDesc {
		doc.Text(r.cfg.Width/2, r.cfg.Height/2+8+subSize*0.36, domainMetaByDomain[Confusion].practice, render.TextStyle{
			Family: r.th.FontFamily,
			Size:   subSize,
			Color:  readableText(confFill),
			Anchor: "middle",
		}, "")
	}
}

// drawItems 画每个域的条目徽标。
func (r *renderer) drawItems(doc *render.Doc, layouts map[DomainName]rect) {
	showDesc := !r.cfg.HideDomainDescriptions
	itemSize := r.th.FontSize - 2
	if itemSize < 9 {
		itemSize = 9
	}

	for _, name := range DomainNames() {
		dom := r.d.Domain(name)
		if dom == nil || len(dom.Items) == 0 {
			continue
		}
		l := layouts[name]
		isConfusion := name == Confusion

		items := dom.Items
		overflow := 0
		height, gap := itemHeight, itemGap
		if isConfusion {
			// 混乱域椭圆只有 height*0.15 的半高，徽标要更矮更紧，
			// 并把「条目 + 溢出徽标」的总数压到 3 个以内。
			height, gap = confusionItemHeight, confusionItemGap
			if len(items) > maxConfusionItems {
				overflow = len(items) - (maxConfusionItems - 1)
				items = items[:maxConfusionItems-1]
			}
		}

		startY := l.cy() + 15
		if isConfusion {
			startY = l.cy() + 18
			if showDesc {
				startY = l.cy() + 24
			}
		} else if showDesc {
			startY = l.cy() + 25
		}

		badgeFill := r.fillFor(name, 0.62)
		badgeText := readableText(badgeFill)
		for i, item := range items {
			r.drawBadge(doc, l.cx(), startY+float64(i)*(height+gap), height, item.Label, badgeFill, badgeText, itemSize)
		}
		if overflow > 0 {
			r.drawBadge(doc, l.cx(), startY+float64(len(items))*(height+gap), height,
				fmt.Sprintf("+%d", overflow), badgeFill, badgeText, itemSize)
		}
	}
}

// drawBadge 在 (cx, y) 画一个居中的条目徽标。
func (r *renderer) drawBadge(doc *render.Doc, cx, y, height float64, label, fill, color string, size float64) {
	w := text.Measure(label, text.Style{Family: r.th.FontFamily, Size: size}) + itemPaddingX*2
	doc.Rect(cx-w/2, y, w, height, 4, fill, "", 0, "")
	doc.Text(cx, y+height/2+size*0.36, label, render.TextStyle{
		Family: r.th.FontFamily,
		Size:   size,
		Color:  color,
		Anchor: "middle",
	}, "")
}

// drawTransitions 画域之间的迁移箭头。
func (r *renderer) drawTransitions(doc *render.Doc, layouts map[DomainName]rect) {
	if len(r.d.Transitions) == 0 {
		return
	}
	labelSize := r.th.FontSize - 2
	if labelSize < 9 {
		labelSize = 9
	}
	for _, t := range r.d.Transitions {
		from, ok := layouts[t.From]
		if !ok {
			continue
		}
		to, ok := layouts[t.To]
		if !ok {
			continue
		}
		x1, y1 := from.cx(), from.cy()
		x2, y2 := to.cx(), to.cy()
		mx, my := (x1+x2)/2, (y1+y2)/2
		dx, dy := x2-x1, y2-y1
		length := math.Hypot(dx, dy)
		if length < 1e-9 {
			continue
		}
		offset := length * 0.15
		nx, ny := -dy/length, dx/length
		cpx, cpy := mx+nx*offset, my+ny*offset

		doc.Path(fmt.Sprintf("M%.2f,%.2f Q%.2f,%.2f %.2f,%.2f", x1, y1, cpx, cpy, x2, y2),
			"none", r.th.LineStroke, 1.5, "")
		r.arrowHead(doc, x2, y2, x2-cpx, y2-cpy)
		if t.HasLabel && t.Label != "" {
			doc.Text(cpx, cpy-6, t.Label, render.TextStyle{
				Family: r.th.FontFamily,
				Size:   labelSize,
				Color:  r.th.LineText,
				Anchor: "middle",
			}, "")
		}
	}
}

// arrowHead 在 (tipX,tipY) 画一个指向 (dirX,dirY) 的实心箭头。
func (r *renderer) arrowHead(doc *render.Doc, tipX, tipY, dirX, dirY float64) {
	l := math.Hypot(dirX, dirY)
	if l < 1e-9 {
		return
	}
	ux, uy := dirX/l, dirY/l
	const size = 5.0
	px, py := -uy*size, ux*size
	bx, by := tipX-ux*size*2, tipY-uy*size*2
	doc.Polygon([]render.Point{
		{X: tipX, Y: tipY},
		{X: bx + px, Y: by + py},
		{X: bx - px, Y: by - py},
	}, r.th.LineStroke, "", 0, "")
}

// domainTitle 把域名首字母大写（上游 charAt(0).toUpperCase() + slice(1)）。
func domainTitle(name DomainName) string {
	s := string(name)
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// surfaceColor 返回页面底色：优先用主题的 Background，否则按深浅主题取默认值。
func surfaceColor(th render.Theme) string {
	if th.Background != "" {
		return th.Background
	}
	if th.Dark {
		return "#0d1117"
	}
	return "#ffffff"
}

// normalizeTheme 补齐主题的零值字段。
func normalizeTheme(th render.Theme) render.Theme {
	if th.FontFamily == "" {
		th.FontFamily = text.DefaultFamily
	}
	if th.FontSize <= 0 {
		th.FontSize = 13
	}
	if th.NodeText == "" {
		th.NodeText = "#333333"
	}
	if th.NodeStroke == "" {
		th.NodeStroke = "#999999"
	}
	if th.LineStroke == "" {
		th.LineStroke = "#666666"
	}
	if th.LineText == "" {
		th.LineText = "#333333"
	}
	if th.ClusterStroke == "" {
		th.ClusterStroke = "#d0d0d0"
	}
	if len(th.Palette) == 0 {
		th.Palette = render.DefaultTheme(th.Dark).Palette
	}
	return th
}

// ---------- 边界路径生成（上游 cynefinBoundaries.ts） ----------

// seededRandom 是上游的 mulberry32 伪随机数，返回 [0,1)。
func seededRandom(seed int64) float64 {
	t := int32(seed) + int32(0x6d2b79f5)
	t = imul(t^(int32(uint32(t)>>15)), t|1)
	t ^= t + imul(t^(int32(uint32(t)>>7)), 61)
	return float64(uint32(t^(int32(uint32(t)>>14)))) / 4294967296
}

// imul 复刻 JS 的 Math.imul：32 位有符号乘法取低 32 位。
func imul(a, b int32) int32 {
	return int32(int64(a) * int64(b))
}

type pt struct{ x, y float64 }

// foldPath 生成竖向波浪线（象限之间的 fold）。
func foldPath(width, height float64, seed int64, amplitude float64) string {
	cx := width / 2
	// amplitude 为 0 时所有抖动与偏移都是 0，得到一条直线（上游 boundaryAmplitude: 0）。
	amp := amplitude
	segH := height / boundarySegments
	points := make([]pt, boundarySegments+1)
	for i := 0; i <= boundarySegments; i++ {
		jitter := seededRandom(seed+int64(i)*17)*amp*2 - amp
		points[i] = pt{x: cx + jitter, y: float64(i) * segH}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "M%.2f,%.2f", points[0].x, points[0].y)
	for i := 0; i < boundarySegments; i++ {
		p0, p1 := points[i], points[i+1]
		midY := (p0.y + p1.y) / 2
		dir := 1.0
		if i%2 == 1 {
			dir = -1
		}
		offset := amp * 1.5 * dir * seededRandom(seed+int64(i)*31+7)
		fmt.Fprintf(&b, " C%.2f,%.2f %.2f,%.2f %.2f,%.2f",
			p0.x+offset, midY, p1.x-offset, midY, p1.x, p1.y)
	}
	return b.String()
}

// horizontalPath 生成横向波浪线（象限之间的 boundary）。
func horizontalPath(width, height float64, seed int64, amplitude float64) string {
	cy := height / 2
	amp := amplitude
	segW := width / boundarySegments
	points := make([]pt, boundarySegments+1)
	for i := 0; i <= boundarySegments; i++ {
		jitter := seededRandom(seed+int64(i)*23)*amp*2 - amp
		points[i] = pt{x: float64(i) * segW, y: cy + jitter}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "M%.2f,%.2f", points[0].x, points[0].y)
	for i := 0; i < boundarySegments; i++ {
		p0, p1 := points[i], points[i+1]
		midX := (p0.x + p1.x) / 2
		dir := 1.0
		if i%2 == 1 {
			dir = -1
		}
		offset := amp * 1.5 * dir * seededRandom(seed+int64(i)*37+11)
		fmt.Fprintf(&b, " C%.2f,%.2f %.2f,%.2f %.2f,%.2f",
			midX, p0.y+offset, midX, p1.y-offset, p1.x, p1.y)
	}
	return b.String()
}

// cliffPath 生成 Clear 与 Chaotic 之间的「悬崖」S 曲线。
func cliffPath(width, height float64) string {
	cx := width / 2
	topY := height * 0.5
	bottomY := height
	amp := width * 0.03
	return fmt.Sprintf(
		"M%.2f,%.2f C%.2f,%.2f %.2f,%.2f %.2f,%.2f C%.2f,%.2f %.2f,%.2f %.2f,%.2f",
		cx, topY,
		cx+amp, topY+(bottomY-topY)*0.2,
		cx-amp*1.5, topY+(bottomY-topY)*0.55,
		cx+amp*0.5, topY+(bottomY-topY)*0.75,
		cx-amp, topY+(bottomY-topY)*0.85,
		cx+amp*0.3, topY+(bottomY-topY)*0.95,
		cx, bottomY,
	)
}
