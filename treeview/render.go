package treeview

import (
	"fmt"
	"strings"

	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// 布局与绘制常量，对齐上游 renderer.ts。
const (
	// iconSize 是内置文件夹/文件图标的边长（上游 ICON_SIZE）。
	iconSize = 14.0
	// iconGap 是图标与标签之间的间距（上游 ICON_GAP）。
	iconGap = 4.0
	// descGap 是标签右缘与描述列之间的间距（上游 DESC_GAP）。
	descGap = 16.0
	// labelLineFactor 是行高相对字号的倍数。
	labelLineFactor = 1.2
)

// 高亮背景与描边（对齐上游 themeVariables.treeView 的默认值）。
const (
	highlightFill   = "rgba(255,193,7,0.15)"
	highlightStroke = "#ffc107"
)

// Render 按上游 treeViewRenderer.ts 的口径布局并绘制目录树。
//
// 每个节点占一行，行高由字号与垂直留白决定；缩进按深度累加，父节点与
// 子节点之间用「水平短横 + 垂直主干」连接线表达层级；目录用粗体与文件夹
// 几何图标表达，文件用普通字重与文件几何图标表达。每次调用都会把最终
// 行矩形写回 Node 的 X/Y/W/H。空图（没有顶层节点）返回 render.EmptySVG()。
func Render(d *Diagram, th render.Theme) (string, error) {
	if d == nil {
		return "", fmt.Errorf("treeview: nil diagram")
	}
	if len(d.Roots) == 0 {
		return render.EmptySVG(), nil
	}
	th = normalizeTheme(th)
	cfg := d.Config.normalized()
	r := &renderer{d: d, th: th, cfg: cfg}
	r.layout()
	return r.render(), nil
}

type renderer struct {
	d   *Diagram
	th  render.Theme
	cfg Config

	rows       []*rowInfo
	totalWidth float64
	totalH     float64
	startY     float64
	descX      float64
}

// rowInfo 保存一行的布局结果，供绘制阶段复用。
type rowInfo struct {
	node       *Node
	showGlyph  bool
	labelX     float64
	labelWidth float64
	labelStyle text.Style
}

func (r *renderer) indentStep() float64 { return r.cfg.RowIndent + r.cfg.PaddingX }

// layout 计算所有行的位置、总宽高与描述列。
func (r *renderer) layout() {
	cfg := r.cfg
	rowHeight := cfg.FontSize*labelLineFactor + 2*cfg.PaddingY
	iconOffset := iconSize + iconGap

	if strings.TrimSpace(r.d.Title) != "" {
		r.startY = rowHeight
	}

	y := r.startY
	var walk func(n *Node)
	walk = func(n *Node) {
		depth := n.Depth - 1 // 合成根 Depth=0，顶层节点 Depth=1
		if depth < 0 {
			depth = 0
		}
		n.X = float64(depth) * r.indentStep()
		n.Y = y
		n.H = rowHeight

		showGlyph := r.showGlyph(n)
		labelStyle := text.Style{Family: r.th.FontFamily, Size: cfg.FontSize, Bold: n.IsDir}
		labelX := n.X + cfg.PaddingX
		if showGlyph {
			labelX += iconOffset
		}
		labelWidth := text.Measure(n.Name, labelStyle)
		n.W = cfg.PaddingX + labelWidth + cfg.PaddingX
		if showGlyph {
			n.W += iconOffset
		}

		r.rows = append(r.rows, &rowInfo{
			node: n, showGlyph: showGlyph, labelX: labelX,
			labelWidth: labelWidth, labelStyle: labelStyle,
		})
		if right := n.X + n.W; right > r.totalWidth {
			r.totalWidth = right
		}
		y += rowHeight

		for _, c := range n.Children {
			walk(c)
		}
	}
	for _, root := range r.d.Roots {
		walk(root)
	}
	r.totalH = y - r.startY

	// 描述列对齐到所有标签右缘的最大值之后。
	maxLabelRight := 0.0
	for _, ri := range r.rows {
		if right := ri.labelX + ri.labelWidth; right > maxLabelRight {
			maxLabelRight = right
		}
	}
	r.descX = maxLabelRight + descGap
	descStyle := text.Style{Family: r.th.FontFamily, Size: cfg.FontSize}
	for _, ri := range r.rows {
		if ri.node.Description == "" {
			continue
		}
		w := text.Measure(ri.node.Description, descStyle)
		if right := r.descX + w + cfg.PaddingX; right > r.totalWidth {
			r.totalWidth = right
		}
	}
}

// showGlyph 判断节点是否绘制内置几何图标。
func (r *renderer) showGlyph(n *Node) bool {
	if r.cfg.HideIcons {
		return false
	}
	if n.HasIcon && (n.Icon == "none" || n.Icon == "") {
		return false
	}
	return true
}

func (r *renderer) render() string {
	cfg := r.cfg
	th := r.th

	minX := -cfg.RowIndent
	width := r.totalWidth + cfg.RowIndent + cfg.PaddingX
	height := r.startY + r.totalH

	doc := render.NewDoc()
	doc.MinX, doc.MinY = minX, 0
	doc.SetSize(width, height)

	if th.Background != "" {
		doc.Rect(minX, 0, width, height, 0, th.Background, "", 0, `class="treeview-background"`)
	}
	if strings.TrimSpace(r.d.Title) != "" {
		doc.Text(minX+width/2, r.startY/2+cfg.FontSize*0.36, r.d.Title, render.TextStyle{
			Family: th.FontFamily, Size: cfg.FontSize, Bold: true,
			Color: th.NodeText, Anchor: "middle",
		}, `class="treeview-title"`)
	}

	r.drawHighlights(doc)
	r.drawLines(doc)
	r.drawGlyphs(doc)
	r.drawLabels(doc)
	r.drawDescriptions(doc)
	return doc.String()
}

// drawHighlights 为带 highlight 类的行绘制背景矩形。
func (r *renderer) drawHighlights(doc *render.Doc) {
	for _, ri := range r.rows {
		if !hasClass(ri.node.Class, "highlight") {
			continue
		}
		n := ri.node
		w := r.totalWidth + r.cfg.PaddingX - n.X
		if w <= 0 {
			continue
		}
		doc.Rect(n.X, n.Y+1, w, n.H-2, 3, highlightFill, highlightStroke, 1, `class="treeview-highlight"`)
	}
}

// drawLines 绘制连接线：每个节点一条水平短横，父节点一条垂直主干。
func (r *renderer) drawLines(doc *render.Doc) {
	cfg := r.cfg
	stroke := r.th.LineStroke
	for _, ri := range r.rows {
		n := ri.node
		cy := n.CenterY()
		doc.Polyline([]render.Point{
			{X: n.X - cfg.RowIndent, Y: cy},
			{X: n.X, Y: cy},
		}, stroke, cfg.LineThickness, `class="treeview-line"`)

		if len(n.Children) == 0 {
			continue
		}
		last := n.Children[len(n.Children)-1]
		x := n.X + cfg.PaddingX
		doc.Polyline([]render.Point{
			{X: x, Y: n.Y + n.H},
			{X: x, Y: last.CenterY() + cfg.LineThickness/2},
		}, stroke, cfg.LineThickness, `class="treeview-line"`)
	}
}

// drawGlyphs 绘制内置的文件夹/文件几何图标。
func (r *renderer) drawGlyphs(doc *render.Doc) {
	color := r.th.ClusterText
	for _, ri := range r.rows {
		if !ri.showGlyph {
			continue
		}
		n := ri.node
		gx := n.X + r.cfg.PaddingX
		gy := n.CenterY() - iconSize/2
		if n.IsDir {
			doc.Path(folderPath(gx, gy), color, "", 0, `class="treeview-icon treeview-icon-folder"`)
		} else {
			doc.Path(filePath(gx, gy), color, "", 0, `class="treeview-icon treeview-icon-file"`)
			doc.Path(fileFoldPath(gx, gy), "none", color, 1, `class="treeview-icon treeview-icon-file"`)
		}
	}
}

// folderPath 返回一个 14x14 的文件夹轮廓路径。
func folderPath(gx, gy float64) string {
	return fmt.Sprintf(
		"M %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f Z",
		gx, gy+4,
		gx+5, gy+4,
		gx+6.5, gy+6,
		gx+iconSize, gy+6,
		gx+iconSize, gy+13,
		gx, gy+13,
	)
}

// filePath 返回一个 14x14 的文件轮廓路径（右上角折角）。
func filePath(gx, gy float64) string {
	return fmt.Sprintf(
		"M %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f L %.2f %.2f Z",
		gx+2, gy+1,
		gx+9, gy+1,
		gx+12, gy+4,
		gx+12, gy+13,
		gx+2, gy+13,
	)
}

// fileFoldPath 返回文件右上角折角的描边路径。
func fileFoldPath(gx, gy float64) string {
	return fmt.Sprintf(
		"M %.2f %.2f L %.2f %.2f L %.2f %.2f",
		gx+9, gy+1,
		gx+9, gy+4,
		gx+12, gy+4,
	)
}

// drawLabels 绘制节点标签。
func (r *renderer) drawLabels(doc *render.Doc) {
	for _, ri := range r.rows {
		n := ri.node
		class := "treeview-label"
		if n.IsDir {
			class += " treeview-label-dir"
		}
		if n.Class != "" {
			class += " " + n.Class
		}
		doc.Text(ri.labelX, n.CenterY()+r.cfg.FontSize*0.36, n.Name, render.TextStyle{
			Family: ri.labelStyle.Family, Size: ri.labelStyle.Size, Bold: ri.labelStyle.Bold,
			Color: r.th.NodeText, Anchor: "start",
		}, `class="`+class+`"`)
	}
}

// drawDescriptions 在统一的描述列绘制行内描述。
func (r *renderer) drawDescriptions(doc *render.Doc) {
	for _, ri := range r.rows {
		if ri.node.Description == "" {
			continue
		}
		doc.Text(r.descX, ri.node.CenterY()+r.cfg.FontSize*0.36, ri.node.Description, render.TextStyle{
			Family: r.th.FontFamily, Size: r.cfg.FontSize, Italic: true,
			Color: r.th.ClusterText, Anchor: "start",
		}, `class="treeview-description"`)
	}
}

func hasClass(class, want string) bool {
	for _, f := range strings.Fields(class) {
		if f == want {
			return true
		}
	}
	return false
}

// normalizeTheme 用默认主题补齐调用方没填的字段。
func normalizeTheme(th render.Theme) render.Theme {
	def := render.DefaultTheme(th.Dark)
	if th.FontFamily == "" {
		th.FontFamily = def.FontFamily
	}
	if th.FontSize <= 0 {
		th.FontSize = def.FontSize
	}
	if th.NodeText == "" {
		th.NodeText = def.NodeText
	}
	if th.LineStroke == "" {
		th.LineStroke = def.LineStroke
	}
	if th.ClusterText == "" {
		th.ClusterText = def.ClusterText
	}
	return th
}
