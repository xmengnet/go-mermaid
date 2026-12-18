package railroad

import (
	"fmt"
	"math"
	"strings"

	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// 布局常量沿用上游 railroadTypes.ts 的 DEFAULT_RAILROAD_CONFIG：
// padding=10、verticalSeparation=8、horizontalSeparation=10、
// arcRadius=10、strokeWidth=2、markerRadius=5。字号取 render.Theme.FontSize。
const (
	rrPadding      = 10.0
	rrVSep         = 8.0
	rrHSep         = 10.0
	rrArcRadius    = 10.0
	rrStrokeWidth  = 2.0
	rrMarkerRadius = 5.0
)

// box 是一个已完成布局的铁路图片段：w/h 是外接尺寸，up/down 是相对
// 中心线的上下高度（up+down==h），draw 把片段画到以 (x,y) 为左上角的
// 位置，中心线落在 y+up。
type box struct {
	w, h, up, down float64
	draw           func(doc *render.Doc, x, y float64)
}

// renderer 持有一次渲染所需的字体、间距与配色。
type renderer struct {
	family   string
	fontSize float64

	pad, vsep, hsep, arcRadius, strokeWidth, markerRadius float64

	terminalFill, terminalStroke, terminalText          string
	nonTerminalFill, nonTerminalStroke, nonTerminalText string
	specialFill, specialStroke                          string
	line, ruleName, markerFill                          string
}

// normalizeTheme 补齐 render.Theme 的空字段，保证深浅主题都能出图。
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
	if th.Accent == "" {
		th.Accent = fb.Accent
	}
	if len(th.Palette) == 0 {
		th.Palette = fb.Palette
	}
	return th
}

// newRenderer 依据主题构造渲染器。终结符与特殊序列的填充色按深浅主题
// 取浅黄 / 深橄榄与浅紫 / 深紫，保证与 NodeText 有足够对比度；其余颜色
// 直接取主题字段，特殊序列描边取 Palette[6]。
func newRenderer(th render.Theme) *renderer {
	terminalFill := "#fff6c2"
	specialFill := "#f1e4ff"
	if th.Dark {
		terminalFill = "#3b3520"
		specialFill = "#2e2440"
	}
	specialStroke := "#b07aa1"
	if len(th.Palette) > 6 {
		specialStroke = th.Palette[6]
	}
	return &renderer{
		family:   th.FontFamily,
		fontSize: th.FontSize,

		pad: rrPadding, vsep: rrVSep, hsep: rrHSep,
		arcRadius: rrArcRadius, strokeWidth: rrStrokeWidth, markerRadius: rrMarkerRadius,

		terminalFill:      terminalFill,
		terminalStroke:    th.NodeStroke,
		terminalText:      th.NodeText,
		nonTerminalFill:   th.NodeFill,
		nonTerminalStroke: th.NodeStroke,
		nonTerminalText:   th.NodeText,
		specialFill:       specialFill,
		specialStroke:     specialStroke,
		line:              th.LineStroke,
		ruleName:          th.Accent,
		markerFill:        th.LineStroke,
	}
}

// measure 返回单行文本的宽高，使用 text 包（系统字体或估算器）。
func (r *renderer) measure(s string) (w, h float64) {
	return text.MeasureLines([]string{s}, text.Style{Family: r.family, Size: r.fontSize})
}

// baselineOffset 是让单行文本在垂直方向居中所需的基线偏移。
func (r *renderer) baselineOffset() float64 { return r.fontSize * 0.36 }

// layout 递归地把 AST 节点布局成 box。
func (r *renderer) layout(n *Node) *box {
	switch n.Kind {
	case KindTerminal:
		return r.terminal(n.Text)
	case KindNonTerminal:
		return r.nonTerminal(n.Text)
	case KindSpecial:
		return r.special(n.Text)
	case KindSequence:
		return r.sequence(n.Elements)
	case KindChoice:
		return r.choice(n.Elements)
	case KindOptional:
		return r.optional(n.Element)
	case KindRepetition:
		return r.repetition(n.Element, n.Min)
	}
	return r.terminal("?")
}

// terminal 绘制圆角框的终结符。
func (r *renderer) terminal(value string) *box {
	tw, th := r.measure(value)
	w := tw + 2*r.pad
	h := th + 2*r.pad
	return &box{
		w: w, h: h, up: h / 2, down: h / 2,
		draw: func(doc *render.Doc, x, y float64) {
			doc.Rect(x, y, w, h, 10, r.terminalFill, r.terminalStroke, r.strokeWidth, `class="railroad-terminal"`)
			doc.Text(x+w/2, y+h/2+r.baselineOffset(), value, render.TextStyle{
				Family: r.family, Size: r.fontSize, Color: r.terminalText, Anchor: "middle",
			}, `class="railroad-terminal-label"`)
		},
	}
}

// nonTerminal 绘制直角框的非终结符。
func (r *renderer) nonTerminal(name string) *box {
	tw, th := r.measure(name)
	w := tw + 2*r.pad
	h := th + 2*r.pad
	return &box{
		w: w, h: h, up: h / 2, down: h / 2,
		draw: func(doc *render.Doc, x, y float64) {
			doc.Rect(x, y, w, h, 0, r.nonTerminalFill, r.nonTerminalStroke, r.strokeWidth, `class="railroad-nonterminal"`)
			doc.Text(x+w/2, y+h/2+r.baselineOffset(), name, render.TextStyle{
				Family: r.family, Size: r.fontSize, Color: r.nonTerminalText, Anchor: "middle",
			}, `class="railroad-nonterminal-label"`)
		},
	}
}

// special 绘制虚线框的特殊序列，文本用 `? ... ?` 包裹。
func (r *renderer) special(value string) *box {
	label := "? " + value + " ?"
	tw, th := r.measure(label)
	w := tw + 2*r.pad
	h := th + 2*r.pad
	return &box{
		w: w, h: h, up: h / 2, down: h / 2,
		draw: func(doc *render.Doc, x, y float64) {
			doc.Rect(x, y, w, h, 0, r.specialFill, r.specialStroke, r.strokeWidth,
				`class="railroad-special" stroke-dasharray="4 3"`)
			doc.Text(x+w/2, y+h/2+r.baselineOffset(), label, render.TextStyle{
				Family: r.family, Size: r.fontSize, Color: r.nonTerminalText, Anchor: "middle",
			}, `class="railroad-special-label"`)
		},
	}
}

// sequence 把子表达式横向串接，并在相邻元素之间画连接线。
func (r *renderer) sequence(elems []*Node) *box {
	children := make([]*box, len(elems))
	for i, e := range elems {
		children[i] = r.layout(e)
	}
	totalW := 0.0
	maxUp, maxDown := 0.0, 0.0
	for _, c := range children {
		totalW += c.w
		if c.up > maxUp {
			maxUp = c.up
		}
		if c.down > maxDown {
			maxDown = c.down
		}
	}
	totalW += float64(len(children)-1) * r.hsep
	h := maxUp + maxDown
	return &box{
		w: totalW, h: h, up: maxUp, down: maxDown,
		draw: func(doc *render.Doc, x, y float64) {
			cx := x
			lineY := y + maxUp
			for i, c := range children {
				c.draw(doc, cx, y+(maxUp-c.up))
				if i < len(children)-1 {
					doc.Path(fmt.Sprintf("M %.2f %.2f L %.2f %.2f", cx+c.w, lineY, cx+c.w+r.hsep, lineY),
						"none", r.line, r.strokeWidth, `class="railroad-line"`)
				}
				cx += c.w + r.hsep
			}
		},
	}
}

// choice 把备选自上而下堆叠，左右各用一段分叉 / 汇合曲线接到中心线。
func (r *renderer) choice(alts []*Node) *box {
	children := make([]*box, len(alts))
	for i, a := range alts {
		children[i] = r.layout(a)
	}
	maxW := 0.0
	totalH := 0.0
	for _, c := range children {
		if c.w > maxW {
			maxW = c.w
		}
		totalH += c.h
	}
	totalH += float64(len(children)-1) * r.vsep
	arc := r.arcRadius
	totalW := maxW + arc*4
	centerY := totalH / 2
	return &box{
		w: totalW, h: totalH, up: centerY, down: totalH - centerY,
		draw: func(doc *render.Doc, x, y float64) {
			cy0 := y + centerY
			ey := 0.0
			for _, c := range children {
				elemY := y + ey
				elemCenterY := elemY + c.up
				elemX := x + arc*2 + (maxW-c.w)/2
				isBelow := elemCenterY > cy0+0.5
				isAbove := elemCenterY < cy0-0.5

				// 左侧分叉：从中心线 (x, cy0) 接到该备选的左端。
				left := &pathBuilder{}
				if !isBelow && !isAbove {
					left.moveTo(x, cy0).lineTo(elemX, elemCenterY)
				} else {
					off := arc
					if isAbove {
						off = -arc
					}
					left.moveTo(x, cy0).
						arcTo(arc, arc, 0, false, isBelow, x+arc, cy0+off).
						lineTo(x+arc, elemCenterY-off).
						arcTo(arc, arc, 0, false, !isBelow, x+arc*2, elemCenterY).
						lineTo(elemX, elemCenterY)
				}
				doc.Path(left.build(), "none", r.line, r.strokeWidth, `class="railroad-line"`)

				// 右侧汇合：从该备选右端接回中心线 (x+totalW, cy0)。
				right := &pathBuilder{}
				rightStart := elemX + c.w
				rightLaneX := x + totalW - arc*2
				if !isBelow && !isAbove {
					right.moveTo(rightStart, elemCenterY).lineTo(x+totalW, cy0)
				} else {
					off := arc
					if isAbove {
						off = -arc
					}
					right.moveTo(rightStart, elemCenterY).
						lineTo(rightLaneX, elemCenterY).
						arcTo(arc, arc, 0, false, !isBelow, x+totalW-arc, elemCenterY-off).
						lineTo(x+totalW-arc, cy0+off).
						arcTo(arc, arc, 0, false, isBelow, x+totalW, cy0)
				}
				doc.Path(right.build(), "none", r.line, r.strokeWidth, `class="railroad-line"`)

				c.draw(doc, elemX, elemY)
				ey += c.h + r.vsep
			}
		},
	}
}

// optional 在子表达式上方画一条可跳过的旁路。
func (r *renderer) optional(inner *Node) *box {
	c := r.layout(inner)
	arc := r.arcRadius
	arcHeight := arc * 2
	totalW := c.w + arc*4
	totalH := c.h + arcHeight
	elemX := arc * 2
	elemY := arcHeight
	centerY := elemY + c.up
	return &box{
		w: totalW, h: totalH, up: centerY, down: totalH - centerY,
		draw: func(doc *render.Doc, x, y float64) {
			cy := y + centerY
			doc.Path(fmt.Sprintf("M %.2f %.2f L %.2f %.2f", x, cy, x+arc*2, cy),
				"none", r.line, r.strokeWidth, `class="railroad-line"`)
			doc.Path(fmt.Sprintf("M %.2f %.2f L %.2f %.2f", x+elemX+c.w, cy, x+totalW, cy),
				"none", r.line, r.strokeWidth, `class="railroad-line"`)
			doc.Path(r.bypassPath(x, y, cy, totalW).build(), "none", r.line, r.strokeWidth, `class="railroad-line"`)
			c.draw(doc, x+elemX, y+elemY)
		},
	}
}

// repetition 在子表达式下方画回环；min==0 时再在上方加一条旁路。
func (r *renderer) repetition(inner *Node, min int) *box {
	c := r.layout(inner)
	arc := r.arcRadius
	arcHeight := arc * 2
	totalW := c.w + arc*4
	hasBypass := min == 0
	totalH := c.h + arcHeight
	if hasBypass {
		totalH += arcHeight
	}
	elemX := arc * 2
	elemY := 0.0
	if hasBypass {
		elemY = arcHeight
	}
	centerY := elemY + c.up
	return &box{
		w: totalW, h: totalH, up: centerY, down: totalH - centerY,
		draw: func(doc *render.Doc, x, y float64) {
			cy := y + centerY
			doc.Path(fmt.Sprintf("M %.2f %.2f L %.2f %.2f", x, cy, x+arc*2, cy),
				"none", r.line, r.strokeWidth, `class="railroad-line"`)
			doc.Path(fmt.Sprintf("M %.2f %.2f L %.2f %.2f", x+elemX+c.w, cy, x+totalW, cy),
				"none", r.line, r.strokeWidth, `class="railroad-line"`)

			loopY := y + elemY + c.h + arc
			loop := &pathBuilder{}
			loop.moveTo(x+elemX+c.w, cy).
				arcTo(arc, arc, 0, false, true, x+elemX+c.w+arc, cy+arc).
				lineTo(x+elemX+c.w+arc, loopY).
				arcTo(arc, arc, 0, false, true, x+elemX+c.w, loopY+arc).
				lineTo(x+arc*2, loopY+arc).
				arcTo(arc, arc, 0, false, true, x+arc, loopY).
				lineTo(x+arc, cy+arc).
				arcTo(arc, arc, 0, false, true, x+arc*2, cy)
			doc.Path(loop.build(), "none", r.line, r.strokeWidth, `class="railroad-line"`)

			if hasBypass {
				doc.Path(r.bypassPath(x, y, cy, totalW).build(), "none", r.line, r.strokeWidth, `class="railroad-line"`)
			}
			c.draw(doc, x+elemX, y+elemY)
		},
	}
}

// bypassPath 构造 optional / repetition 上方那条绕过子表达式的曲线。
func (r *renderer) bypassPath(x, y, cy, totalW float64) *pathBuilder {
	arc := r.arcRadius
	return (&pathBuilder{}).
		moveTo(x, cy).
		arcTo(arc, arc, 0, false, false, x+arc, cy-arc).
		lineTo(x+arc, y+arc).
		arcTo(arc, arc, 0, false, true, x+arc*2, y).
		lineTo(x+totalW-arc*2, y).
		arcTo(arc, arc, 0, false, true, x+totalW-arc, y+arc).
		lineTo(x+totalW-arc, cy-arc).
		arcTo(arc, arc, 0, false, false, x+totalW, cy)
}

// rule 布局一条规则：左侧规则名、起止端点圆点、中间的定义。
func (r *renderer) rule(rule *Rule) *box {
	def := r.layout(rule.Def)
	ruleName := rule.Name + " ="
	nameTextW, _ := r.measure(ruleName)
	nameW := nameTextW + 20
	definitionX := nameW + 20
	baselineY := math.Max(20, def.up)
	definitionY := baselineY - def.up
	h := math.Max(40, definitionY+def.h+r.pad*2)
	w := definitionX + def.w + 10 + r.markerRadius
	return &box{
		w: w, h: h, up: baselineY, down: h - baselineY,
		draw: func(doc *render.Doc, x, y float64) {
			base := y + baselineY
			doc.Text(x, base, ruleName, render.TextStyle{
				Family: r.family, Size: r.fontSize, Color: r.ruleName, Anchor: "start",
			}, `class="railroad-rule-name"`)
			doc.Circle(x+nameW, base, r.markerRadius, r.markerFill, "", 0, `class="railroad-start"`)
			doc.Circle(x+definitionX+def.w+10, base, r.markerRadius, r.markerFill, "", 0, `class="railroad-end"`)
			doc.Path(fmt.Sprintf("M %.2f %.2f L %.2f %.2f", x+nameW+r.markerRadius, base, x+definitionX, base),
				"none", r.line, r.strokeWidth, `class="railroad-line"`)
			doc.Path(fmt.Sprintf("M %.2f %.2f L %.2f %.2f", x+definitionX+def.w, base, x+definitionX+def.w+10-r.markerRadius, base),
				"none", r.line, r.strokeWidth, `class="railroad-line"`)
			def.draw(doc, x+definitionX, y+definitionY)
		},
	}
}

// Render 把铁路图绘制成 SVG。
//
// 输出只使用 render.Doc 的 rect / circle / path / text，可通过
// internal/svgtest 的白名单校验。nil 图返回错误；既没有规则也没有标题时
// 返回 render.EmptySVG()。颜色取 render.Theme 的 NodeFill / NodeStroke /
// NodeText / LineStroke / Accent 与 Palette，深浅主题下都保持可读。
func Render(d *Diagram, th render.Theme) (string, error) {
	if d == nil {
		return "", fmt.Errorf("railroad: nil diagram")
	}
	th = normalizeTheme(th)
	title := strings.TrimSpace(d.Title)
	if len(d.Rules) == 0 && title == "" {
		return render.EmptySVG(), nil
	}

	r := newRenderer(th)
	boxes := make([]*box, len(d.Rules))
	maxWidth := 0.0
	for i, rule := range d.Rules {
		boxes[i] = r.rule(rule)
		if boxes[i].w > maxWidth {
			maxWidth = boxes[i].w
		}
	}

	width := maxWidth + r.pad*2
	titleStyle := text.Style{Family: r.family, Size: r.fontSize, Bold: true}
	if title != "" {
		if tw := text.Measure(title, titleStyle) + r.pad*2; tw > width {
			width = tw
		}
	}

	doc := render.NewDoc()
	top := r.pad
	if title != "" {
		doc.Text(width/2, top+r.fontSize, title, render.TextStyle{
			Family: r.family, Size: r.fontSize, Bold: true, Color: r.ruleName, Anchor: "middle",
		}, `class="railroad-title"`)
		top += r.fontSize * 1.6
	}
	y := top
	for _, b := range boxes {
		b.draw(doc, r.pad, y)
		y += b.h + r.vsep
	}
	height := y + r.pad

	doc.MinX, doc.MinY = 0, 0
	doc.SetSize(width, height)
	return doc.String(), nil
}

// pathBuilder 累积 SVG path 的 d 字符串。
type pathBuilder struct {
	b strings.Builder
}

func (p *pathBuilder) moveTo(x, y float64) *pathBuilder {
	fmt.Fprintf(&p.b, "M %.2f %.2f ", x, y)
	return p
}

func (p *pathBuilder) lineTo(x, y float64) *pathBuilder {
	fmt.Fprintf(&p.b, "L %.2f %.2f ", x, y)
	return p
}

func (p *pathBuilder) arcTo(rx, ry, rot float64, large, sweep bool, x, y float64) *pathBuilder {
	fmt.Fprintf(&p.b, "A %.2f %.2f %.2f %d %d %.2f %.2f ", rx, ry, rot, b2i(large), b2i(sweep), x, y)
	return p
}

func (p *pathBuilder) build() string { return strings.TrimSpace(p.b.String()) }

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
