// Package render 用一组保守的 SVG 1.1 子集把布局完成的图绘制成 SVG：
// path、rect、circle、ellipse、polygon、text、group 等元素，以及
// transform 变换与基础的绘制（paint）属性。不使用 filter、foreignObject，
// 也不使用内嵌图片，因此同一份标记在浏览器、canvas 工具包与离屏
// 光栅化器中的绘制结果完全一致。
package render

import (
	"fmt"
	"html"
	"math"
	"strings"
	"unicode"

	"github.com/xmengnet/go-mermaid/text"
)

// Theme 是绘制图表所用的调色板与字体排版设置。
type Theme struct {
	Dark bool

	FontFamily string
	FontSize   float64

	NodeFill      string
	NodeStroke    string
	NodeText      string
	LineStroke    string
	LineText      string
	LineLabelBg   string
	ClusterFill   string
	ClusterStroke string
	ClusterText   string

	// Accent 与 Palette 供各类图表使用（pie/gantt/sequence 的注释框）。
	Accent  string
	Palette []string

	// Background 是页面底色；为空表示透明。
	Background string
}

// DefaultTheme 返回与 Mermaid 中性风格一致的调色板，可选亮色或暗色。
func DefaultTheme(dark bool) Theme {
	if dark {
		return Theme{
			Dark:          true,
			FontFamily:    text.DefaultFamily,
			FontSize:      13,
			NodeFill:      "#1f242c",
			NodeStroke:    "#4b5563",
			NodeText:      "#e6edf3",
			LineStroke:    "#9ba3af",
			LineText:      "#cbd5e1",
			LineLabelBg:   "#161b22",
			ClusterFill:   "#11161d",
			ClusterStroke: "#30363d",
			ClusterText:   "#8b949e",
			Accent:        "#58a6ff",
			Palette:       []string{"#4e79a7", "#f28e2b", "#e15759", "#76b7b2", "#59a14f", "#edc948", "#b07aa1", "#ff9da7", "#9c755f", "#bab0ac"},
		}
	}
	return Theme{
		Dark:          false,
		FontFamily:    text.DefaultFamily,
		FontSize:      13,
		NodeFill:      "#eeeeee",
		NodeStroke:    "#999999",
		NodeText:      "#333333",
		LineStroke:    "#666666",
		LineText:      "#333333",
		LineLabelBg:   "#ffffff",
		ClusterFill:   "#f8f8f8",
		ClusterStroke: "#d0d0d0",
		ClusterText:   "#666666",
		Accent:        "#0969da",
		Palette:       []string{"#4e79a7", "#f28e2b", "#e15759", "#76b7b2", "#59a14f", "#edc948", "#b07aa1", "#ff9da7", "#9c755f", "#bab0ac"},
	}
}

// TextStyle 是标签会用到的那部分文本属性。
type TextStyle struct {
	Family string
	Size   float64
	Bold   bool
	Italic bool
	Color  string
	Anchor string // 取值："start", "middle", "end"
}

// Doc 累积 SVG 标记。零值即可直接使用。
type Doc struct {
	Width  float64
	Height float64
	MinX   float64
	MinY   float64

	defs strings.Builder
	body strings.Builder
}

// NewDoc 返回一个背景透明的文档。
func NewDoc() *Doc { return &Doc{} }

// SetSize 以图表单位设置视口（viewport）尺寸。
func (d *Doc) SetSize(w, h float64) {
	d.Width, d.Height = finite(w), finite(h)
}

// Def 把标记追加到 <defs> 中。
func (d *Doc) Def(s string) {
	d.defs.WriteString(s)
	d.defs.WriteByte('\n')
}

// Raw 把已经转义好的标记追加到 body 中。
func (d *Doc) Raw(s string) {
	d.body.WriteString(s)
	d.body.WriteByte('\n')
}

// Group 用 attrs 打开一个 <g>，执行 fn，然后闭合它。
func (d *Doc) Group(attrs string, fn func()) {
	if attrs != "" {
		d.body.WriteString("<g " + attrs + ">")
	} else {
		d.body.WriteString("<g>")
	}
	fn()
	d.body.WriteString("</g>\n")
}

// Translate 打开一个平移到 (x,y) 的分组。
func (d *Doc) Translate(x, y float64, fn func()) {
	d.Group(fmt.Sprintf(`transform="translate(%.2f %.2f)"`, finite(x), finite(y)), fn)
}

// Transform 打开一个使用原始 transform 字符串的分组。
func (d *Doc) Transform(t string, fn func()) {
	d.Group(`transform="`+t+`"`, fn)
}

// Rect 绘制一个矩形（rect）。
func (d *Doc) Rect(x, y, w, h, rx float64, fill, stroke string, strokeWidth float64, extra string) {
	x, y, w, h, rx = finite(x), finite(y), finite(w), finite(h), finite(rx)
	d.body.WriteString(fmt.Sprintf(
		`<rect x="%.2f" y="%.2f" width="%.2f" height="%.2f"%s fill="%s"%s%s/>`+"\n",
		x, y, w, h, rxAttr(rx), color(fill), strokeAttrs(stroke, strokeWidth), attr(safeExtra(extra))))
}

// Circle 绘制一个圆（circle）。
func (d *Doc) Circle(cx, cy, r float64, fill, stroke string, strokeWidth float64, extra string) {
	cx, cy, r = finite(cx), finite(cy), finite(r)
	d.body.WriteString(fmt.Sprintf(
		`<circle cx="%.2f" cy="%.2f" r="%.2f" fill="%s"%s%s/>`+"\n",
		cx, cy, r, color(fill), strokeAttrs(stroke, strokeWidth), attr(safeExtra(extra))))
}

// Ellipse 绘制一个椭圆（ellipse）。
func (d *Doc) Ellipse(cx, cy, rx, ry float64, fill, stroke string, strokeWidth float64, extra string) {
	cx, cy, rx, ry = finite(cx), finite(cy), finite(rx), finite(ry)
	d.body.WriteString(fmt.Sprintf(
		`<ellipse cx="%.2f" cy="%.2f" rx="%.2f" ry="%.2f" fill="%s"%s%s/>`+"\n",
		cx, cy, rx, ry, color(fill), strokeAttrs(stroke, strokeWidth), attr(safeExtra(extra))))
}

// Path 绘制一条路径（path）。
func (d *Doc) Path(data, fill, stroke string, strokeWidth float64, extra string) {
	if data == "" {
		return
	}
	d.body.WriteString(fmt.Sprintf(
		`<path d="%s" fill="%s"%s%s%s/>`+"\n",
		data, color(fill), strokeAttrs(stroke, strokeWidth), dashAttr(extra), attr(safeExtra(stripDash(extra)))))
}

// Polygon 绘制一个闭合多边形（polygon）。
func (d *Doc) Polygon(points []Point, fill, stroke string, strokeWidth float64, extra string) {
	var b strings.Builder
	for i, p := range points {
		if i > 0 {
			b.WriteByte(' ')
		}
		fmt.Fprintf(&b, "%.2f,%.2f", finite(p.X), finite(p.Y))
	}
	d.body.WriteString(fmt.Sprintf(
		`<polygon points="%s" fill="%s"%s%s/>`+"\n",
		b.String(), color(fill), strokeAttrs(stroke, strokeWidth), attr(safeExtra(extra))))
}

// Polyline 绘制一条开放折线（polyline）。
func (d *Doc) Polyline(points []Point, stroke string, strokeWidth float64, extra string) {
	var b strings.Builder
	for i, p := range points {
		if i > 0 {
			b.WriteByte(' ')
		}
		fmt.Fprintf(&b, "%.2f,%.2f", finite(p.X), finite(p.Y))
	}
	d.body.WriteString(fmt.Sprintf(
		`<polyline points="%s" fill="none"%s%s/>`+"\n",
		b.String(), strokeAttrs(stroke, strokeWidth), attr(safeExtra(extra))))
}

// Point 是 diagram.Point 的简写别名。
type Point struct{ X, Y float64 }

// Text 在基线起点处绘制一行文本。
func (d *Doc) Text(x, y float64, s string, st TextStyle, extra string) {
	if s == "" {
		return
	}
	x, y = finite(x), finite(y)
	family := st.Family
	if family == "" {
		family = text.DefaultFamily
	}
	size := finite(st.Size)
	if size <= 0 {
		size = 16
	}
	anchor := st.Anchor
	if anchor == "" {
		anchor = "middle"
	}
	var style strings.Builder
	fmt.Fprintf(&style, `font-family="%s" font-size="%.2f"`, html.EscapeString(family), size)
	if st.Bold {
		style.WriteString(` font-weight="600"`)
	}
	if st.Italic {
		style.WriteString(` font-style="italic"`)
	}
	d.body.WriteString(fmt.Sprintf(
		`<text x="%.2f" y="%.2f" fill="%s" text-anchor="%s" %s%s>%s</text>`+"\n",
		x, y, color(st.Color), anchor, style.String(), attr(safeExtra(extra)), html.EscapeString(s)))
}

// TextLines 以 (x, y) 为中心绘制多行文本，其中 y 是
// 整块文本的中心。
func (d *Doc) TextLines(x, y float64, lines []string, st TextStyle, extra string) {
	if len(lines) == 0 {
		return
	}
	x, y = finite(x), finite(y)
	size := st.Size
	if size <= 0 {
		size = 16
	}
	lh := size * text.LineHeightFactor
	start := y - float64(len(lines)-1)*lh/2
	base := start + size*0.36
	for i, line := range lines {
		d.Text(x, base+float64(i)*lh, line, st, extra)
	}
}

// String 返回绘制完成的 SVG 文档。
func (d *Doc) String() string {
	w, h := finite(d.Width), finite(d.Height)
	if w <= 0 {
		w = 1
	}
	if h <= 0 {
		h = 1
	}
	minX, minY := d.MinX, d.MinY
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="%.2f %.2f %.2f %.2f" width="%.2f" height="%.2f" style="max-width:100%%;">`+"\n",
		minX, minY, w, h, w, h)
	if d.defs.Len() > 0 {
		b.WriteString("<defs>\n")
		b.WriteString(d.defs.String())
		b.WriteString("</defs>\n")
	}
	b.WriteString(d.body.String())
	b.WriteString("</svg>\n")
	return b.String()
}

func rxAttr(rx float64) string {
	if rx <= 0 {
		return ""
	}
	return fmt.Sprintf(` rx="%.2f"`, rx)
}

func strokeAttrs(stroke string, width float64) string {
	if stroke == "" || stroke == "none" {
		return ""
	}
	width = finite(width)
	if width <= 0 {
		width = 1
	}
	return fmt.Sprintf(` stroke="%s" stroke-width="%.2f"`, color(stroke), width)
}

func dashAttr(extra string) string {
	if extra == "" {
		return ""
	}
	for _, part := range strings.Fields(extra) {
		if strings.HasPrefix(part, "stroke-dasharray=") {
			value := strings.TrimPrefix(part, "stroke-dasharray=")
			value = strings.Trim(value, `"'`)
			return ` stroke-dasharray="` + safeAttrValue(value) + `"`
		}
	}
	return ""
}

func stripDash(extra string) string {
	if extra == "" {
		return ""
	}
	var keep []string
	for _, part := range strings.Fields(extra) {
		if !strings.HasPrefix(part, "stroke-dasharray=") {
			keep = append(keep, part)
		}
	}
	return strings.Join(keep, " ")
}

func attr(extra string) string {
	if extra == "" {
		return ""
	}
	return " " + extra
}

func color(c string) string {
	if c == "" || c == "none" || c == "transparent" {
		return "none"
	}
	// 只允许颜色语法。这是针对来自图表源码的样式值的
	// 安全边界：这里若放过引号或尖括号，构造出来的样式就能
	// 注入额外的 SVG 标签。
	for _, r := range c {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			continue
		}
		switch r {
		case '#', ',', '.', '%', '(', ')', '-', '/', ' ':
			continue
		}
		return "none"
	}
	return c
}

// safeExtra 重写属性片段（dash 数组、class 名），使用经过校验的
// 属性名与双引号包裹的取值，使构造出来的样式值无法
// 从所属元素里逃逸出去。
func safeExtra(s string) string {
	if s == "" {
		return ""
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		for i < len(s) && s[i] == ' ' {
			i++
		}
		start := i
		for i < len(s) && (isAttrChar(s[i]) || s[i] == '-' || s[i] == '_') {
			i++
		}
		if start == i {
			i++
			continue
		}
		name := s[start:i]
		if !allowedAttrName(name) {
			// 跳过该属性及其取值。
			if i < len(s) && s[i] == '=' {
				i++
				quote := byte(0)
				if i < len(s) && (s[i] == '"' || s[i] == '\'') {
					quote = s[i]
					i++
				}
				for i < len(s) && (quote == 0 && s[i] != ' ' || quote != 0 && s[i] != quote) {
					i++
				}
				if quote != 0 && i < len(s) {
					i++
				}
			}
			continue
		}
		if i >= len(s) || s[i] != '=' {
			continue
		}
		i++
		quote := byte(0)
		if i < len(s) && (s[i] == '"' || s[i] == '\'') {
			quote = s[i]
			i++
		}
		start = i
		for i < len(s) {
			if quote != 0 {
				if s[i] == quote {
					break
				}
			} else if s[i] == ' ' {
				break
			}
			i++
		}
		value := safeAttrValue(s[start:i])
		if quote != 0 && i < len(s) {
			i++
		}
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(name)
		b.WriteString(`="`)
		b.WriteString(value)
		b.WriteByte('"')
	}
	return b.String()
}

// allowedAttrName 是渲染器可作为额外片段透传的呈现（presentation）
// 属性白名单。事件处理器与 href 类属性
// 绝不应出现在生成的图表 SVG 中。
func allowedAttrName(name string) bool {
	switch name {
	case "stroke-dasharray", "class", "opacity", "fill-opacity", "stroke-opacity",
		"stroke-linecap", "stroke-linejoin", "stroke-dashoffset",
		"fill-rule", "clip-rule", "paint-order":
		return true
	}
	return strings.HasPrefix(name, "data-") || strings.HasPrefix(name, "aria-")
}

func isAttrChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
		c == ':' || c == '.' || c == '%' || c == '#' || c == ',' || c == '(' || c == ')' || c == '/'
}

func safeAttrValue(v string) string {
	var b strings.Builder
	for _, r := range v {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			continue
		}
		switch r {
		case ' ', ',', '.', '%', '(', ')', '-', '/', '#':
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Number 把 f 格式化成 SVG 输出所需的数值。
func Number(f float64) string {
	return fmt.Sprintf("%.2f", finite(f))
}

// finite 把 NaN/Inf 挡在 SVG 坐标之外；否则一次错误的除法
// 就会让整份文档在所有平台上都无法解析。
func finite(f float64) float64 {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	return f
}

// EmptySVG 是所有渲染器在图表没有可绘制内容时返回的
// 占位 SVG。
func EmptySVG() string {
	d := NewDoc()
	d.SetSize(100, 40)
	return d.String()
}
