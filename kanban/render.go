package kanban

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// 上游 kanbanRenderer 的几何常量：列宽 200、内边距 10、
// 卡片宽度 = 列宽 - 1.5 * padding、列高最小 50。
const (
	kanbanSectionWidth = 200.0
	kanbanPadding      = 10.0
	kanbanSectionGap   = 10.0
	kanbanCardRadius   = 5.0
	kanbanMinSectionH  = 50.0
	kanbanDiagramPad   = 10.0
	kanbanTitleSize    = 18.0
	kanbanTitleTop     = 25.0
)

// Options 调布局尺寸。
type Options struct {
	// SectionWidth 是列宽，默认 200。
	SectionWidth float64
	// Padding 是列内边距，默认 10。
	Padding float64
	// Gap 是列间距，默认 10（上游是 padding/2，这里略放宽，
	// 免得两条 1px 边框贴在一起）。
	Gap float64
}

// Render 把已解析的看板图绘制成 SVG。
func Render(d *Diagram, th render.Theme) (string, error) {
	return RenderWithOptions(d, th, Options{})
}

// RenderWithOptions 是显式指定尺寸的 Render。
func RenderWithOptions(d *Diagram, th render.Theme, opts Options) (string, error) {
	if d == nil {
		return "", fmt.Errorf("kanban: nil diagram")
	}
	if len(d.Columns) == 0 {
		return render.EmptySVG(), nil
	}
	fontSize := th.FontSize
	if fontSize <= 0 {
		fontSize = 13
	}
	width := opts.SectionWidth
	if width <= 0 {
		width = kanbanSectionWidth
	}
	pad := opts.Padding
	if pad <= 0 {
		pad = kanbanPadding
	}
	gap := opts.Gap
	if gap <= 0 {
		gap = kanbanSectionGap
	}

	lineH := fontSize * text.LineHeightFactor
	labelStyle := text.Style{Family: th.FontFamily, Size: fontSize, Bold: true}

	// 所有列共用同一个标题高度，卡片起始线因此对齐。
	labelH := 25.0
	labelLines := make([][]string, len(d.Columns))
	for i, col := range d.Columns {
		labelLines[i] = text.Wrap(col.Label, labelStyle, width-2*pad)
		if h := float64(len(labelLines[i]))*lineH + 6; h > labelH {
			labelH = h
		}
	}

	cardW := width - 1.5*pad
	columns := make([]*columnBox, 0, len(d.Columns))
	for i, col := range d.Columns {
		cb := &columnBox{col: col, labelLines: labelLines[i], w: width}
		cb.x = kanbanDiagramPad + float64(i)*(width+gap) + width/2
		cb.y = kanbanDiagramPad
		cursor := cb.y + labelH
		for _, card := range col.Cards {
			box := measureCard(card, th, fontSize, cardW, pad)
			box.x = cb.x
			box.y = cursor + box.h/2
			cursor += box.h + pad/2
			cb.cards = append(cb.cards, box)
		}
		cb.h = math.Max(labelH+(cursor-(cb.y+labelH))+5, kanbanMinSectionH)
		columns = append(columns, cb)
	}

	totalW := kanbanDiagramPad*2 + float64(len(columns))*width + float64(len(columns)-1)*gap
	totalH := kanbanDiagramPad * 2
	for _, cb := range columns {
		if bottom := cb.y + cb.h; bottom+kanbanDiagramPad > totalH {
			totalH = bottom + kanbanDiagramPad
		}
	}

	// 标题占一行，把整张图往下推。
	titleShift := 0.0
	if d.Title != "" {
		titleShift = kanbanTitleTop + kanbanTitleSize*text.LineHeightFactor
		totalH += titleShift
		for _, cb := range columns {
			cb.y += titleShift
			for _, box := range cb.cards {
				box.y += titleShift
			}
		}
	}

	doc := render.NewDoc()
	doc.SetSize(totalW, totalH)
	if d.Title != "" {
		doc.Text(totalW/2, kanbanTitleTop, d.Title, render.TextStyle{
			Family: th.FontFamily, Size: kanbanTitleSize,
			Color:  orDefault(th.NodeText, "#333333"),
			Anchor: "middle",
		}, "")
	}

	// 分两遍画：先所有列底板与标题，再所有卡片，
	// 这样卡片永远不会被列底板盖住。
	for i, cb := range columns {
		fill, stroke := sectionColors(i, th)
		doc.Rect(cb.x-cb.w/2, cb.y, cb.w, cb.h, kanbanCardRadius, fill, stroke, 1, `class="kanban-section"`)
	}
	for _, cb := range columns {
		top := cb.y + (labelH-float64(len(cb.labelLines))*lineH)/2
		for i, line := range cb.labelLines {
			doc.Text(cb.x, top+fontSize*0.8+float64(i)*lineH, line, render.TextStyle{
				Family: th.FontFamily, Size: fontSize, Bold: true,
				Color: orDefault(th.NodeText, "#333333"), Anchor: "middle",
			}, "")
		}
	}
	for _, cb := range columns {
		for _, box := range cb.cards {
			drawCard(doc, box, th, fontSize, pad)
		}
	}
	return doc.String(), nil
}

// columnBox 是一列测量完成的几何。
type columnBox struct {
	col        *Column
	labelLines []string
	x, y       float64
	w, h       float64
	cards      []*cardBox
}

// cardBox 是一张卡片测量完成的几何。
type cardBox struct {
	card    *Card
	lines   []string
	w, h    float64
	x, y    float64
	hasMeta bool
}

// measureCard 按卡片宽度折行并算出高度。
func measureCard(c *Card, th render.Theme, fontSize, width, pad float64) *cardBox {
	lineH := fontSize * text.LineHeightFactor
	labelStyle := text.Style{Family: th.FontFamily, Size: fontSize}
	inner := width - 2*pad
	// 图标画在右上角，折行时给它留出位置。
	if c.Icon != "" {
		inner -= text.Measure(c.Icon, text.Style{Family: th.FontFamily, Size: fontSize * 0.8}) + 8
	}
	lines := text.Wrap(c.Label, labelStyle, inner)
	hasMeta := c.Ticket != "" || c.Assigned != ""
	h := 2*pad + float64(len(lines))*lineH
	if hasMeta {
		h += 4 + lineH
	}
	return &cardBox{card: c, lines: lines, w: width, h: h, hasMeta: hasMeta}
}

// drawCard 画卡片底板、优先级竖条与全部文字。
func drawCard(doc *render.Doc, cb *cardBox, th render.Theme, fontSize, pad float64) {
	x0 := cb.x - cb.w/2
	y0 := cb.y - cb.h/2
	doc.Rect(x0, y0, cb.w, cb.h, kanbanCardRadius, th.NodeFill, th.NodeStroke, 1, `class="kanban-card"`)
	if col := priorityColor(cb.card.Priority); col != "" {
		doc.Rect(x0+2, y0+2.5, 4, cb.h-5, 2, col, "", 0, `class="kanban-priority"`)
	}
	lineH := fontSize * text.LineHeightFactor
	style := render.TextStyle{Family: th.FontFamily, Size: fontSize, Color: th.NodeText, Anchor: "start"}
	for i, line := range cb.lines {
		doc.Text(x0+pad, y0+pad+fontSize*0.8+float64(i)*lineH, line, style, "")
	}
	if cb.card.Icon != "" {
		doc.Text(x0+cb.w-pad, y0+pad+fontSize*0.8, cb.card.Icon, render.TextStyle{
			Family: th.FontFamily, Size: fontSize * 0.8, Color: th.LineText, Anchor: "end",
		}, "")
	}
	if !cb.hasMeta {
		return
	}
	metaStyle := render.TextStyle{
		Family: th.FontFamily, Size: fontSize * 0.85, Color: th.LineText, Anchor: "start",
	}
	base := y0 + pad + float64(len(cb.lines))*lineH + 4 + fontSize*0.8
	if cb.card.Ticket != "" {
		doc.Text(x0+pad, base, cb.card.Ticket, metaStyle, "")
	}
	if cb.card.Assigned != "" {
		metaStyle.Anchor = "end"
		doc.Text(x0+cb.w-pad, base, cb.card.Assigned, metaStyle, "")
	}
}

// priorityColor 返回优先级竖条的颜色，与上游 colorFromPriority 一致
// （Medium 不画竖条）。
func priorityColor(p string) string {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case "very high":
		return "#d32f2f"
	case "high":
		return "#f57c00"
	case "low":
		return "#1976d2"
	case "very low":
		return "#4fc3f7"
	}
	return ""
}

// sectionColors 返回第 i 列的底色与边框色：底色取调色板并向背景
// 淡化，边框用调色板原色，因此深浅主题下都清晰可辨。
func sectionColors(i int, th render.Theme) (fill, stroke string) {
	if len(th.Palette) == 0 {
		return th.ClusterFill, th.ClusterStroke
	}
	c := th.Palette[i%len(th.Palette)]
	bg := "#ffffff"
	if th.Dark {
		bg = "#0d1117"
	}
	return blend(c, bg, 0.86), c
}

// blend 把颜色 a 向 b 混合 t（0..1）。
func blend(a, b string, t float64) string {
	ar, ag, ab, ok1 := parseHex(a)
	br, bg, bb, ok2 := parseHex(b)
	if !ok1 || !ok2 {
		return a
	}
	mix := func(x, y float64) int { return int(math.Round(x*(1-t) + y*t)) }
	return fmt.Sprintf("#%02x%02x%02x", mix(ar, br), mix(ag, bg), mix(ab, bb))
}

// parseHex 解析 #rgb 或 #rrggbb。
func parseHex(s string) (r, g, b float64, ok bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	switch len(s) {
	case 3:
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	case 6:
	default:
		return 0, 0, 0, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return float64(v >> 16 & 0xff), float64(v >> 8 & 0xff), float64(v & 0xff), true
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}
