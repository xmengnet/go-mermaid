package ishikawa

import (
	"fmt"
	"math"
	"strings"

	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// 布局常量，对齐上游 ishikawaRenderer.ts。
const (
	// spineBaseLength 是主骨的基础长度（上游 SPINE_BASE_LENGTH）。
	spineBaseLength = 250.0
	// boneStub 是没有子原因时分支的短桩长度（上游 BONE_STUB）。
	boneStub = 30.0
	// boneBase / bonePerChild 决定水平子骨的长度（上游 BONE_BASE / BONE_PER_CHILD）。
	boneBase     = 60.0
	bonePerChild = 5.0
	// diagramPadding 是 viewBox 四周留白（上游 ishikawa.diagramPadding 默认 20）。
	diagramPadding = 20.0
	// subLabelChars 是子骨标签的折行宽度（上游 wrapText(child.text, 15)）。
	subLabelChars = 15
	// headLabelWidth 是鱼头文字的排版宽度基准（上游 110 / (fontSize*0.6)）。
	headLabelWidth = 110.0
)

// boneAngle 是分支与主骨的夹角（上游 82°）。
var boneAngle = 82 * math.Pi / 180

// Render 按上游 ishikawaRenderer.ts 的口径布局并绘制鱼骨图。
//
// 主骨水平，右端是鱼头（透镜形 path + 结果文字），左端是箭头；顶层原因
// 上下交替挂在主骨上，子骨按「偶数层水平、奇数层斜向」展开。viewBox 由
// 全部绘制元素的包围盒加 20 单位留白算出，因此不会裁切。没有鱼头时返回
// render.EmptySVG()。
func Render(d *Diagram, th render.Theme) (string, error) {
	if d == nil {
		return "", fmt.Errorf("ishikawa: nil diagram")
	}
	th = normalizeTheme(th)
	if d.Root == nil {
		return render.EmptySVG(), nil
	}
	r := &renderer{th: th, fs: th.FontSize, doc: render.NewDoc()}
	r.draw(d.Root)
	if !r.b.ok {
		return render.EmptySVG(), nil
	}
	pad := diagramPadding
	r.doc.MinX = r.b.minX - pad
	r.doc.MinY = r.b.minY - pad
	r.doc.SetSize(r.b.maxX-r.b.minX+2*pad, r.b.maxY-r.b.minY+2*pad)
	return r.doc.String(), nil
}

type renderer struct {
	th  render.Theme
	fs  float64
	doc *render.Doc
	b   bounds
}

// bounds 累积绘制元素的包围盒。
type bounds struct {
	minX, minY, maxX, maxY float64
	ok                     bool
}

func (b *bounds) add(x, y float64) {
	if !b.ok {
		b.minX, b.maxX, b.minY, b.maxY = x, x, y, y
		b.ok = true
		return
	}
	b.minX = math.Min(b.minX, x)
	b.maxX = math.Max(b.maxX, x)
	b.minY = math.Min(b.minY, y)
	b.maxY = math.Max(b.maxY, y)
}

func (b *bounds) addBox(x0, y0, x1, y1 float64) {
	b.add(x0, y0)
	b.add(x1, y1)
}

// draw 完成整张图的布局与绘制。
func (r *renderer) draw(root *Node) {
	causes := root.Children
	var upper, lower []*Node
	for i, c := range causes {
		if i%2 == 0 {
			upper = append(upper, c)
		} else {
			lower = append(lower, c)
		}
	}

	upTotal, upMax := sideStats(upper)
	loTotal, loMax := sideStats(lower)
	descendantTotal := upTotal + loTotal

	upperLen, lowerLen := spineBaseLength, spineBaseLength
	if descendantTotal > 0 {
		pool := spineBaseLength * 2
		minLen := spineBaseLength * 0.3
		upperLen = math.Max(minLen, pool*float64(upTotal)/float64(descendantTotal))
		lowerLen = math.Max(minLen, pool*float64(loTotal)/float64(descendantTotal))
	}
	minSpacing := r.fs * 2
	upperLen = math.Max(upperLen, float64(upMax)*minSpacing)
	lowerLen = math.Max(lowerLen, float64(loMax)*minSpacing)
	spineY := math.Max(upperLen, spineBaseLength)

	spineX := -20.0
	pairCount := (len(causes) + 1) / 2
	for p := 0; p < pairCount; p++ {
		left := spineX
		if i := p * 2; i < len(causes) {
			left = math.Min(left, r.drawBranch(causes[i], spineX, spineY, -1, upperLen))
		}
		if i := p*2 + 1; i < len(causes) {
			left = math.Min(left, r.drawBranch(causes[i], spineX, spineY, 1, lowerLen))
		}
		spineX = left
	}

	// 主骨：从左端画到鱼头，右端带箭头。
	r.line(spineX, spineY, 0, spineY, r.th.LineStroke, 2)
	r.arrow(0, spineY, 1, 0)
	r.drawHead(0, spineY, root.Text)
}

// drawBranch 画一条顶层原因分支（含子骨），返回它占据的最左 X。
func (r *renderer) drawBranch(n *Node, startX, startY float64, dir int, length float64) float64 {
	children := n.Children
	lineLen := length
	if len(children) == 0 {
		lineLen = length * 0.2
	}
	dx := -math.Cos(boneAngle) * lineLen
	dy := math.Sin(boneAngle) * lineLen * float64(dir)
	endX := startX + dx
	endY := startY + dy

	r.line(startX, startY, endX, endY, r.th.LineStroke, 1.5)
	r.arrow(startX, startY, startX-endX, startY-endY)

	minX := r.drawCauseLabel(n.Text, endX, endY, dir)
	minX = math.Min(minX, math.Min(startX, endX))
	if len(children) == 0 {
		return minX
	}

	entries, yOrder := flattenTree(children, dir)
	ys := make([]float64, len(entries))
	for slot, idx := range yOrder {
		ys[idx] = startY + dy*float64(slot+1)/float64(len(entries)+1)
	}

	type boneInfo struct {
		x0, y0, x1, y1 float64
		childCount     int
		childrenDrawn  int
	}
	bones := map[int]*boneInfo{
		-1: {x0: startX, y0: startY, x1: endX, y1: endY, childCount: len(children)},
	}
	diagonalX := -math.Cos(boneAngle)
	diagonalY := math.Sin(boneAngle) * float64(dir)

	for i, e := range entries {
		y := ys[i]
		par := bones[e.parentIndex]
		if par == nil {
			continue
		}
		var bx0, by0, bx1 float64
		if e.depth%2 == 0 {
			// 水平子骨：挂在父斜骨的目标 Y 上，向左延伸。
			dyP := par.y1 - par.y0
			t := 0.5
			if dyP != 0 {
				t = (y - par.y0) / dyP
			}
			bx0 = lerp(par.x0, par.x1, t)
			by0 = y
			if e.childCount > 0 {
				bx1 = bx0 - (boneBase + float64(e.childCount)*bonePerChild)
			} else {
				bx1 = bx0 - boneStub
			}
			r.line(bx0, y, bx1, y, r.th.LineStroke, 1.2)
			r.arrow(bx0, y, 1, 0)
			minX = math.Min(minX, r.subLabel(e.text, bx1, y))
		} else {
			// 斜向子骨：从父水平骨上均匀分布的点出发，斜向目标 Y。
			k := par.childrenDrawn
			par.childrenDrawn++
			bx0 = lerp(par.x0, par.x1, float64(par.childCount-k)/float64(par.childCount+1))
			by0 = par.y0
			bx1 = bx0 + diagonalX*((y-by0)/diagonalY)
			r.line(bx0, by0, bx1, y, r.th.LineStroke, 1.2)
			r.arrow(bx0, by0, bx0-bx1, by0-y)
			minX = math.Min(minX, r.subLabel(e.text, bx1, y))
		}
		minX = math.Min(minX, math.Min(bx0, bx1))
		if e.childCount > 0 {
			bones[i] = &boneInfo{x0: bx0, y0: by0, x1: bx1, y1: y, childCount: e.childCount}
		}
	}
	return minX
}

// labelEntry 是扁平化后的一个子骨标签。
type labelEntry struct {
	text        string
	depth       int
	parentIndex int
	childCount  int
}

// flattenTree 把子树扁平化，并按上游规则给出 Y 槽位顺序：
// 偶数层前序（靠近主骨）、奇数层后序（留在父斜骨楔形内）。
func flattenTree(children []*Node, dir int) (entries []labelEntry, yOrder []int) {
	var walk func(nodes []*Node, pid, depth int)
	walk = func(nodes []*Node, pid, depth int) {
		ordered := nodes
		if dir == -1 {
			ordered = make([]*Node, len(nodes))
			for i := range nodes {
				ordered[i] = nodes[len(nodes)-1-i]
			}
		}
		for _, child := range ordered {
			idx := len(entries)
			gc := child.Children
			entries = append(entries, labelEntry{
				text:        wrapText(child.Text, subLabelChars),
				depth:       depth,
				parentIndex: pid,
				childCount:  len(gc),
			})
			if depth%2 == 0 {
				yOrder = append(yOrder, idx)
				if len(gc) > 0 {
					walk(gc, idx, depth+1)
				}
			} else {
				if len(gc) > 0 {
					walk(gc, idx, depth+1)
				}
				yOrder = append(yOrder, idx)
			}
		}
	}
	walk(children, -1, 2)
	return entries, yOrder
}

// drawCauseLabel 画顶层原因的标签框，返回框的左边缘。
func (r *renderer) drawCauseLabel(text string, x, y float64, dir int) float64 {
	lines := splitLines(text)
	cy := y + 11*float64(dir)
	w, h := r.measure(lines, r.fs)
	x0, y0 := x-w/2-20, cy-h/2-2
	x1, y1 := x+w/2+20, cy+h/2+2
	r.doc.Rect(x0, y0, x1-x0, y1-y0, 0, r.th.NodeFill, r.th.NodeStroke, 1, "")
	r.b.addBox(x0, y0, x1, y1)
	r.textBlock(x, cy, lines, "middle", r.th.NodeText, r.fs)
	return x0
}

// subLabel 画一条子骨标签（右对齐），返回其左边缘。
func (r *renderer) subLabel(text string, x, y float64) float64 {
	lines := splitLines(text)
	w, _ := r.measure(lines, r.fs)
	r.textBlock(x, y, lines, "end", r.th.NodeText, r.fs)
	return x - w
}

// drawHead 画鱼头：透镜形 path 加结果文字。
func (r *renderer) drawHead(x, y float64, label string) {
	maxChars := int(math.Max(6, math.Floor(headLabelWidth/(r.fs*0.6))))
	lines := splitLines(wrapText(label, maxChars))
	tw, th := r.measure(lines, r.fs)
	w := math.Max(60, tw+6)
	h := math.Max(40, th*2+40)

	d := fmt.Sprintf("M %.2f %.2f L %.2f %.2f Q %.2f %.2f %.2f %.2f Z",
		x, y-h/2, x, y+h/2, x+w*2.4, y, x, y-h/2)
	r.doc.Path(d, r.th.NodeFill, r.th.NodeStroke, 1.5, "")
	r.b.addBox(x, y-h/2, x+w*1.2, y+h/2)

	tx := x + (w-tw)/2 + 3
	r.textBlock(tx, y, lines, "start", r.th.NodeText, r.fs)
}

// textBlock 画一块多行文字（以 (x,y) 为块中心），并把文字范围计入包围盒。
func (r *renderer) textBlock(x, y float64, lines []string, anchor, color string, size float64) {
	if len(lines) == 0 {
		return
	}
	w, h := r.measure(lines, size)
	r.doc.TextLines(x, y, lines, render.TextStyle{
		Family: r.th.FontFamily,
		Size:   size,
		Color:  color,
		Anchor: anchor,
	}, "")
	switch anchor {
	case "end":
		r.b.addBox(x-w, y-h/2, x, y+h/2)
	case "start":
		r.b.addBox(x, y-h/2, x+w, y+h/2)
	default:
		r.b.addBox(x-w/2, y-h/2, x+w/2, y+h/2)
	}
}

// line 画一条线段。
func (r *renderer) line(x1, y1, x2, y2 float64, stroke string, width float64) {
	r.doc.Polyline([]render.Point{{X: x1, Y: y1}, {X: x2, Y: y2}}, stroke, width, "")
	r.b.add(x1, y1)
	r.b.add(x2, y2)
}

// arrow 在 (tipX,tipY) 画一个指向 (dirX,dirY) 的实心箭头。
func (r *renderer) arrow(tipX, tipY, dirX, dirY float64) {
	l := math.Hypot(dirX, dirY)
	if l < 1e-9 {
		return
	}
	ux, uy := dirX/l, dirY/l
	const size = 6.0
	px, py := -uy*size, ux*size
	bx, by := tipX-ux*size*2, tipY-uy*size*2
	pts := []render.Point{
		{X: tipX, Y: tipY},
		{X: bx + px, Y: by + py},
		{X: bx - px, Y: by - py},
	}
	r.doc.Polygon(pts, r.th.LineStroke, "", 0, "")
	for _, p := range pts {
		r.b.add(p.X, p.Y)
	}
}

// measure 返回多行文字的宽高。
func (r *renderer) measure(lines []string, size float64) (float64, float64) {
	return text.MeasureLines(lines, text.Style{Family: r.th.FontFamily, Size: size})
}

// sideStats 返回一侧原因的后代总数与单条分支的最大后代数。
func sideStats(nodes []*Node) (total, max int) {
	for _, n := range nodes {
		d := countDescendants(n)
		total += d
		if d > max {
			max = d
		}
	}
	return total, max
}

func countDescendants(n *Node) int {
	sum := 0
	for _, c := range n.Children {
		sum += 1 + countDescendants(c)
	}
	return sum
}

// splitLines 按 `<br>` / `<br/>` / 换行拆成多行（上游 splitLines）。
func splitLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	var out []string
	for _, part := range strings.Split(s, "\n") {
		out = append(out, splitBR(part)...)
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

// splitBR 按 `<br>` / `<br/>` / `<br />` 拆分一行。
func splitBR(s string) []string {
	lower := strings.ToLower(s)
	var out []string
	start := 0
	for i := 0; i+3 <= len(lower); {
		if lower[i] != '<' || lower[i+1] != 'b' || lower[i+2] != 'r' {
			i++
			continue
		}
		j := i + 3
		for j < len(lower) && lower[j] == ' ' {
			j++
		}
		if j < len(lower) && lower[j] == '/' {
			j++
		}
		if j < len(lower) && lower[j] == '>' {
			out = append(out, s[start:i])
			start = j + 1
			i = j + 1
			continue
		}
		i++
	}
	out = append(out, s[start:])
	return out
}

// wrapText 按字符数折行（上游 wrapText 的口径，与字体度量无关）。
func wrapText(s string, maxChars int) string {
	if maxChars <= 0 || len([]rune(s)) <= maxChars {
		return s
	}
	var lines []string
	for _, word := range strings.Fields(s) {
		if n := len(lines); n > 0 && len([]rune(lines[n-1]))+1+len([]rune(word)) <= maxChars {
			lines[n-1] += " " + word
			continue
		}
		lines = append(lines, word)
	}
	return strings.Join(lines, "\n")
}

func lerp(a, b, t float64) float64 { return a + (b-a)*t }

// normalizeTheme 补齐主题的零值字段。
func normalizeTheme(th render.Theme) render.Theme {
	if th.FontFamily == "" {
		th.FontFamily = text.DefaultFamily
	}
	if th.FontSize <= 0 {
		th.FontSize = 14
	}
	if th.NodeFill == "" {
		th.NodeFill = "#eeeeee"
	}
	if th.NodeStroke == "" {
		th.NodeStroke = "#999999"
	}
	if th.NodeText == "" {
		th.NodeText = "#333333"
	}
	if th.LineStroke == "" {
		th.LineStroke = "#666666"
	}
	return th
}
