package eventmodeling

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// 布局常量，对齐上游 db.ts 的 diagramProps。
const (
	swimlaneMinHeight = 70.0
	swimlanePadding   = 15.0
	swimlaneGap       = 10.0
	boxPadding        = 10.0
	boxOverlap        = 90.0
	boxMinWidth       = 80.0
	boxMaxWidth       = 450.0
	boxMinHeight      = 80.0
	boxMaxHeight      = 750.0
	contentStartX     = 250.0
	boxTextPadding    = 10.0
	viewPadding       = 30.0
)

// boxTextColor 是框内文字颜色。框填充始终是浅色语义色，因此固定用深色文字，
// 深浅主题下都清晰。
const boxTextColor = "#1f2328"

type swimlane struct {
	index     int
	label     string
	namespace string
	y         float64
	height    float64
	maxHeight float64
	r         float64
}

type box struct {
	x, w, h, r float64
	swimlane   *swimlane
	frame      *Frame
	nameLines  []string
	dataLines  []string
	fill       string
	stroke     string
}

type relation struct {
	sourceBox *box
	targetBox *box
}

type renderer struct {
	d  *Diagram
	th render.Theme

	swimlanes map[int]*swimlane
	boxes     []*box
	relations []*relation
	maxR      float64

	background     string
	swimlaneFill   string
	swimlaneStroke string
	swimlaneText   string
	relationStroke string
}

// Render 按上游 db.ts / renderer.ts 的口径布局并绘制 eventmodeling 图。
// 输出只使用 render 包的保守 SVG 子集，不含 filter、foreignObject、style、
// marker、clipPath 或 use。
func Render(d *Diagram, th render.Theme) (string, error) {
	if d == nil {
		return "", fmt.Errorf("eventmodeling: nil diagram")
	}
	if th.FontFamily == "" {
		th.FontFamily = text.DefaultFamily
	}
	if th.FontSize <= 0 {
		th.FontSize = 13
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
	r.swimlaneFill = firstColor(th.ClusterFill, "#f8f8f8")
	r.swimlaneStroke = firstColor(th.ClusterStroke, "#d0d0d0")
	r.swimlaneText = firstColor(th.ClusterText, th.NodeText, "#666666")
	r.relationStroke = firstColor(th.LineStroke, "#666666")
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
	r.swimlanes = map[int]*swimlane{}
	var prevSwimlane *swimlane
	var lastBox *box

	for i, f := range r.d.Frames {
		nameLines, dataLines, textW, textH := r.measureFrame(f)

		idx, label, ns := r.swimlaneProps(f)
		sw := r.swimlanes[idx]
		if sw == nil {
			sw = &swimlane{
				index:     idx,
				label:     label,
				namespace: ns,
				y:         float64(idx)*swimlaneMinHeight + swimlaneGap,
				height:    swimlaneMinHeight,
				maxHeight: swimlaneMinHeight,
			}
			r.swimlanes[idx] = sw
		}

		w := clamp(textW+2*boxTextPadding, boxMinWidth, boxMaxWidth) + 2*boxPadding
		h := clamp(textH+2*boxTextPadding, boxMinHeight, boxMaxHeight) + 2*boxPadding

		x := r.calculateX(sw, prevSwimlane, lastBox)
		rr := x + w + boxPadding
		if rr > r.maxR {
			r.maxR = rr
		}
		sw.r = x + w
		if h > sw.maxHeight {
			sw.maxHeight = h
		}
		sw.height = math.Max(swimlaneMinHeight, sw.maxHeight) + 2*swimlanePadding

		fill, stroke := boxColors(f.Type)
		b := &box{
			x:         x,
			w:         w,
			h:         h,
			r:         rr,
			swimlane:  sw,
			frame:     f,
			nameLines: nameLines,
			dataLines: dataLines,
			fill:      fill,
			stroke:    stroke,
		}
		r.boxes = append(r.boxes, b)
		prevSwimlane = sw
		lastBox = b
		r.recalcSwimlaneY()

		// 关系（箭头）。
		if len(f.Sources) > 0 {
			for _, srcName := range f.Sources {
				src := r.d.ByFrame[srcName]
				if src == nil {
					continue
				}
				if sb := findBoxByFrame(r.boxes, src); sb != nil {
					r.relations = append(r.relations, &relation{sourceBox: sb, targetBox: b})
				}
			}
		} else {
			if i == 0 {
				continue
			}
			if f.Reset {
				continue
			}
			if sb := findBoxByLineIndex(r.boxes, sw.index, i-1); sb != nil {
				r.relations = append(r.relations, &relation{sourceBox: sb, targetBox: b})
			}
		}
	}
}

func (r *renderer) measureFrame(f *Frame) (nameLines, dataLines []string, w, h float64) {
	maxW := boxMaxWidth - 2*boxTextPadding
	nameStyle := text.Style{Family: r.th.FontFamily, Size: 16, Bold: true}
	nameLines = text.Wrap(f.EntityName, nameStyle, maxW)
	if len(nameLines) == 0 {
		nameLines = []string{f.EntityName}
	}
	for _, ln := range nameLines {
		if lw := text.Measure(ln, nameStyle); lw > w {
			w = lw
		}
	}
	h = float64(len(nameLines)) * 16 * text.LineHeightFactor

	var data string
	if f.DataInline != "" {
		data = trimInlineData(f.DataInline)
	} else if f.DataRef != "" {
		if de := r.d.ByData[f.DataRef]; de != nil {
			data = strings.TrimSpace(de.Value)
		}
	}
	if data != "" {
		dataStyle := text.Style{Family: r.th.FontFamily, Size: 13}
		for _, raw := range strings.Split(data, "\n") {
			wrapped := text.Wrap(raw, dataStyle, maxW)
			if len(wrapped) == 0 {
				wrapped = []string{""}
			}
			dataLines = append(dataLines, wrapped...)
		}
		for len(dataLines) > 0 && strings.TrimSpace(dataLines[len(dataLines)-1]) == "" {
			dataLines = dataLines[:len(dataLines)-1]
		}
		for _, ln := range dataLines {
			if lw := text.Measure(ln, dataStyle); lw > w {
				w = lw
			}
		}
		if len(dataLines) > 0 {
			h += 6 + float64(len(dataLines))*13*text.LineHeightFactor
		}
	}
	return nameLines, dataLines, w, h
}

func (r *renderer) swimlaneProps(f *Frame) (int, string, string) {
	group := groupOf(f.Type)
	base, lo, hi := groupRange(group)
	ns := f.Namespace
	if ns != "" {
		for _, sw := range r.swimlanes {
			if sw.namespace == ns && sw.index >= lo && sw.index < hi {
				return sw.index, sw.label, ns
			}
		}
		return r.findNextAvailableIndex(lo, hi), groupPrefix(group) + ns, ns
	}
	return base, groupLabel(group), ""
}

func (r *renderer) findNextAvailableIndex(lo, hi int) int {
	max := lo
	for idx := range r.swimlanes {
		if idx > lo && idx < hi && idx > max {
			max = idx
		}
	}
	return max + 1
}

func (r *renderer) calculateX(sw, prev *swimlane, lastBox *box) float64 {
	if prev == nil {
		return contentStartX
	}
	if prev.index == sw.index && sw.r > 0 {
		return sw.r + boxPadding
	}
	if lastBox == nil {
		return contentStartX
	}
	return lastBox.r - boxOverlap + boxPadding
}

func (r *renderer) recalcSwimlaneY() {
	sorted := r.sortedSwimlanes()
	if len(sorted) == 0 {
		return
	}
	sorted[0].y = 0
	for i := 1; i < len(sorted); i++ {
		sorted[i].y = sorted[i-1].y + sorted[i-1].height + swimlaneGap
	}
}

func (r *renderer) sortedSwimlanes() []*swimlane {
	out := make([]*swimlane, 0, len(r.swimlanes))
	for _, sw := range r.swimlanes {
		out = append(out, sw)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].index < out[j].index })
	return out
}

func (r *renderer) draw() string {
	contentW := r.maxR + swimlanePadding
	contentH := 0.0
	for _, sw := range r.swimlanes {
		if sw.y+sw.height > contentH {
			contentH = sw.y + sw.height
		}
	}
	if contentW <= 0 {
		contentW = 200
	}
	if contentH <= 0 {
		contentH = 80
	}
	totalW := contentW + 2*viewPadding
	totalH := contentH + 2*viewPadding

	doc := render.NewDoc()
	doc.SetSize(totalW, totalH)
	doc.Rect(0, 0, totalW, totalH, 0, r.background, "", 0, `class="em-background"`)

	doc.Translate(viewPadding, viewPadding, func() {
		r.drawSwimlanes(doc)
		r.drawBoxes(doc)
		r.drawRelations(doc)
	})
	return doc.String()
}

func (r *renderer) drawSwimlanes(doc *render.Doc) {
	for _, sw := range r.sortedSwimlanes() {
		doc.Rect(0, sw.y, r.maxR+swimlanePadding, sw.height, 3, r.swimlaneFill, r.swimlaneStroke, 1,
			`class="em-swimlane"`)
		doc.Text(30, sw.y+30, sw.label, render.TextStyle{
			Family: r.th.FontFamily,
			Size:   14,
			Bold:   true,
			Color:  r.swimlaneText,
			Anchor: "start",
		}, `class="em-swimlane-label"`)
	}
}

func (r *renderer) drawBoxes(doc *render.Doc) {
	for _, b := range r.boxes {
		y := b.swimlane.y + swimlanePadding
		doc.Rect(b.x, y, b.w, b.h, 3, b.fill, b.stroke, 1, `class="em-box"`)

		nameH := float64(len(b.nameLines)) * 16 * text.LineHeightFactor
		dataH := 0.0
		if len(b.dataLines) > 0 {
			dataH = 6 + float64(len(b.dataLines))*13*text.LineHeightFactor
		}
		totalH := nameH + dataH
		startY := y + (b.h-totalH)/2
		cx := b.x + b.w/2

		ny := startY
		for _, ln := range b.nameLines {
			doc.Text(cx, ny+16*0.8, ln, render.TextStyle{
				Family: r.th.FontFamily,
				Size:   16,
				Bold:   true,
				Color:  boxTextColor,
				Anchor: "middle",
			}, `class="em-box-name"`)
			ny += 16 * text.LineHeightFactor
		}
		if len(b.dataLines) > 0 {
			dy := startY + nameH + 6
			for _, ln := range b.dataLines {
				doc.Text(cx, dy+13*0.8, ln, render.TextStyle{
					Family: r.th.FontFamily,
					Size:   13,
					Color:  boxTextColor,
					Anchor: "middle",
				}, `class="em-box-data"`)
				dy += 13 * text.LineHeightFactor
			}
		}
	}
}

func (r *renderer) drawRelations(doc *render.Doc) {
	for _, rel := range r.relations {
		sb := rel.sourceBox
		tb := rel.targetBox
		sourceBoxY := sb.swimlane.y + swimlanePadding
		targetBoxY := tb.swimlane.y + swimlanePadding
		upwards := sourceBoxY > targetBoxY

		sourceX := sb.x + sb.w*2/3
		targetX := tb.x + tb.w/3

		var sourceY, targetY float64
		if upwards {
			sourceY = sourceBoxY
			targetY = targetBoxY + tb.h
		} else {
			sourceY = sourceBoxY + sb.h
			targetY = targetBoxY
		}

		r.line(doc, sourceX, sourceY, targetX, targetY, r.relationStroke, 1, `class="em-relation"`)

		dx := targetX - sourceX
		dy := targetY - sourceY
		dist := math.Hypot(dx, dy)
		if dist > 1e-6 {
			r.arrowHead(doc, targetX, targetY, dx/dist, dy/dist, r.relationStroke)
		}
	}
}

// ---- 绘制辅助 ----

func (r *renderer) line(doc *render.Doc, x1, y1, x2, y2 float64, stroke string, width float64, extra string) {
	d := fmt.Sprintf("M %.2f %.2f L %.2f %.2f", x1, y1, x2, y2)
	doc.Path(d, "none", stroke, width, extra)
}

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

// ---- 布局辅助 ----

func findBoxByFrame(boxes []*box, f *Frame) *box {
	for _, b := range boxes {
		if b.frame.Name == f.Name {
			return b
		}
	}
	return nil
}

func findBoxByLineIndex(boxes []*box, targetSwimlane, lineIndex int) *box {
	if lineIndex < 0 {
		return nil
	}
	for i := lineIndex; i >= 0; i-- {
		if i >= len(boxes) {
			continue
		}
		if boxes[i].swimlane.index != targetSwimlane {
			return boxes[i]
		}
	}
	return nil
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func trimInlineData(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 {
		if s[0] == '{' && s[len(s)-1] == '}' {
			return strings.TrimSpace(s[1 : len(s)-1])
		}
		if (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
			return s[1 : len(s)-1]
		}
	}
	return s
}

// groupOf 把节点类型归到三条基础泳道之一。
func groupOf(t EntityType) string {
	switch t {
	case EntityUI, EntityProcessor:
		return "ui"
	case EntityReadModel, EntityCommand:
		return "cmd"
	default:
		return "evt"
	}
}

// groupRange 返回基础泳道索引与命名空间子泳道的索引区间 [lo, hi)。
func groupRange(group string) (base, lo, hi int) {
	switch group {
	case "ui":
		return 0, 0, 100
	case "cmd":
		return 100, 100, 200
	default:
		return 200, 200, 300
	}
}

func groupLabel(group string) string {
	switch group {
	case "ui":
		return "UI/Automation"
	case "cmd":
		return "Command/Read Model"
	default:
		return "Events"
	}
}

func groupPrefix(group string) string {
	switch group {
	case "ui":
		return "UI/A: "
	case "cmd":
		return "C/RM: "
	default:
		return "Stream: "
	}
}

// boxColors 返回节点类型的填充与描边，对齐上游 calculateEntityVisualProps。
func boxColors(t EntityType) (fill, stroke string) {
	switch t {
	case EntityUI:
		return "#ffffff", "#dbdada"
	case EntityProcessor:
		return "#edb3f6", "#b88cbf"
	case EntityReadModel:
		return "#d3f1a2", "#a3b732"
	case EntityCommand:
		return "#bcd6fe", "#679ac3"
	case EntityEvent:
		return "#ffb778", "#c19a0f"
	default:
		return "#ff0000", "#000000"
	}
}
