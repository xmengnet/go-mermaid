package svgtest

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gobolditalic"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

// Image 把文档光栅化成 w×h 的 RGBA 图。bg 为 nil 时背景保持透明。
//
// 尺寸映射遵循 SVG 的 preserveAspectRatio 默认值（xMidYMid meet）：
// 按 viewBox 等比缩放并居中。测试通常直接用 ImageSize 得到的宽高调用，
// 此时缩放系数为 1；要更高分辨率的预览图传 2 倍尺寸即可。
func (d *Doc) Image(w, h int, bg color.Color) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	if bg != nil {
		draw.Draw(dst, dst.Bounds(), image.NewUniform(bg), image.Point{}, draw.Src)
	}
	if d == nil || d.root == nil || w <= 0 || h <= 0 || d.width <= 0 || d.height <= 0 {
		return dst
	}
	scale := math.Min(float64(w)/d.width, float64(h)/d.height)
	tx := (float64(w)-d.width*scale)/2 - d.minX*scale
	ty := (float64(h)-d.height*scale)/2 - d.minY*scale
	base := affine{a: scale, d: scale, e: tx, f: ty}
	r := &rasterizer{dst: dst}
	r.walk(d.root, base, defaultStyle())
	return dst
}

// style 是当前元素的绘制样式（含从祖先继承来的值）。
type style struct {
	fill, stroke                        string
	strokeWidth                         float64
	opacity, fillOpacity, strokeOpacity float64
	dash                                []float64
	fontSize                            float64
	fontWeight                          int
	italic                              bool
	anchor                              string
}

func defaultStyle() style {
	return style{
		fill:          "black",
		stroke:        "none",
		strokeWidth:   1,
		opacity:       1,
		fillOpacity:   1,
		strokeOpacity: 1,
		fontSize:      16,
		fontWeight:    400,
		anchor:        "start",
	}
}

func (s style) apply(n *node) style {
	for name, v := range n.attrs {
		switch name {
		case "fill":
			s.fill = v
		case "stroke":
			s.stroke = v
		case "stroke-width":
			s.strokeWidth = atof(v)
		case "opacity":
			s.opacity = clamp01(atof(v))
		case "fill-opacity":
			s.fillOpacity = clamp01(atof(v))
		case "stroke-opacity":
			s.strokeOpacity = clamp01(atof(v))
		case "stroke-dasharray":
			if d, err := parseDashArray(v); err == nil {
				s.dash = d
			}
		case "font-size":
			s.fontSize = atof(v)
		case "font-weight":
			switch v {
			case "bold":
				s.fontWeight = 700
			case "normal":
				s.fontWeight = 400
			default:
				s.fontWeight = int(atof(v))
			}
		case "font-style":
			s.italic = v != "normal"
		case "text-anchor":
			s.anchor = v
		}
	}
	return s
}

type rasterizer struct {
	dst *image.RGBA
}

func (r *rasterizer) walk(n *node, ctm affine, st style) {
	st = st.apply(n)
	if t, ok := n.attrs["transform"]; ok {
		if tf, err := parseTransform(t); err == nil {
			ctm = ctm.mul(tf)
		}
	}
	switch n.tag {
	case "svg", "g":
		for _, kid := range n.kids {
			r.walk(kid, ctm, st)
		}
	case "defs", "title", "desc", "tspan":
		// 不绘制：本库不使用 defs/marker，tspan 只是文本子节点。
	case "rect":
		r.rect(n, ctm, st)
	case "circle":
		r.ellipseShape(n, ctm, st, true)
	case "ellipse":
		r.ellipseShape(n, ctm, st, false)
	case "line":
		r.line(n, ctm, st)
	case "polygon":
		r.polygon(n, ctm, st, true)
	case "polyline":
		r.polygon(n, ctm, st, false)
	case "path":
		r.path(n, ctm, st)
	case "text":
		r.text(n, ctm, st)
	}
}

func (n *node) num(name string) float64 {
	if v, ok := n.attrs[name]; ok {
		return atof(v)
	}
	return 0
}

func (r *rasterizer) rect(n *node, ctm affine, st style) {
	x, y := n.num("x"), n.num("y")
	w, h := n.num("width"), n.num("height")
	if w <= 0 || h <= 0 {
		return
	}
	rx := n.num("rx")
	if v, ok := n.attrs["ry"]; ok && rx == 0 {
		rx = atof(v)
	}
	if limit := math.Min(w, h) / 2; rx > limit {
		rx = limit
	}
	var cs []contour
	if rx <= 0 {
		cs = []contour{{pts: []point{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}}, closed: true}}
	} else {
		seg := arcSegments(rx * ctm.scale())
		if seg < 4 {
			seg = 4
		}
		pts := make([]point, 0, 4*(seg+1))
		corners := []struct{ cx, cy, a0 float64 }{
			{x + w - rx, y + rx, -90},
			{x + w - rx, y + h - rx, 0},
			{x + rx, y + h - rx, 90},
			{x + rx, y + rx, 180},
		}
		for _, c := range corners {
			for i := 0; i <= seg; i++ {
				a := (c.a0 + 90*float64(i)/float64(seg)) * math.Pi / 180
				pts = append(pts, point{c.cx + rx*math.Cos(a), c.cy + rx*math.Sin(a)})
			}
		}
		cs = []contour{{pts: pts, closed: true}}
	}
	r.paint(transformContours(cs, ctm), st, true, true, ctm)
}

func (r *rasterizer) ellipseShape(n *node, ctm affine, st style, circle bool) {
	cx, cy := n.num("cx"), n.num("cy")
	rx, ry := n.num("rx"), n.num("ry")
	if circle {
		rx, ry = n.num("r"), n.num("r")
	}
	if rx <= 0 || ry <= 0 {
		return
	}
	seg := arcSegments(math.Max(rx, ry) * ctm.scale())
	pts := make([]point, 0, seg)
	for i := 0; i < seg; i++ {
		a := 2 * math.Pi * float64(i) / float64(seg)
		pts = append(pts, point{cx + rx*math.Cos(a), cy + ry*math.Sin(a)})
	}
	r.paint(transformContours([]contour{{pts: pts, closed: true}}, ctm), st, true, true, ctm)
}

func (r *rasterizer) line(n *node, ctm affine, st style) {
	cs := transformContours([]contour{{pts: []point{
		{n.num("x1"), n.num("y1")},
		{n.num("x2"), n.num("y2")},
	}}}, ctm)
	r.paint(cs, st, false, true, ctm)
}

func (r *rasterizer) polygon(n *node, ctm affine, st style, closed bool) {
	pts, err := parsePoints(n.attrs["points"])
	if err != nil || len(pts) == 0 {
		return
	}
	cs := transformContours([]contour{{pts: pts, closed: closed}}, ctm)
	r.paint(cs, st, closed, true, ctm)
}

func (r *rasterizer) path(n *node, ctm affine, st style) {
	cs, err := parsePath(n.attrs["d"], ctm, pathTolerance)
	if err != nil {
		return
	}
	r.paint(cs, st, true, true, ctm)
}

func (r *rasterizer) paint(cs []contour, st style, filled, stroked bool, ctm affine) {
	if filled && st.fill != "" && st.fill != "none" && st.fill != "transparent" {
		if c, ok := parseColor(st.fill, st.opacity*st.fillOpacity); ok {
			fillContours(r.dst, cs, c)
		}
	}
	if stroked && st.stroke != "" && st.stroke != "none" && st.stroke != "transparent" {
		if c, ok := parseColor(st.stroke, st.opacity*st.strokeOpacity); ok {
			width := st.strokeWidth * ctm.scale()
			dash := scaleDash(st.dash, ctm.scale())
			strokeContours(r.dst, cs, width, dash, c)
		}
	}
}

// transformContours 把轮廓从用户坐标变换到设备坐标。
func transformContours(cs []contour, m affine) []contour {
	out := make([]contour, 0, len(cs))
	for _, c := range cs {
		pts := make([]point, len(c.pts))
		for i, p := range c.pts {
			x, y := m.apply(p.x, p.y)
			pts[i] = point{x, y}
		}
		out = append(out, contour{pts: pts, closed: c.closed})
	}
	return out
}

// fillContours 用非零环绕规则填充轮廓；x/image/vector 自带抗锯齿。
func fillContours(dst *image.RGBA, cs []contour, col color.NRGBA) {
	z := vector.NewRasterizer(dst.Bounds().Dx(), dst.Bounds().Dy())
	added := false
	for _, c := range cs {
		if len(c.pts) < 3 {
			continue
		}
		z.MoveTo(float32(c.pts[0].x), float32(c.pts[0].y))
		for _, p := range c.pts[1:] {
			z.LineTo(float32(p.x), float32(p.y))
		}
		z.ClosePath()
		added = true
	}
	if !added {
		return
	}
	z.Draw(dst, dst.Bounds(), image.NewUniform(col), image.Point{})
}

// strokeContours 以「像素中心到折线的距离」计算覆盖率来描边：
// 端点与拐角自然得到圆角连接，也避免了自交路径的绕数问题。
func strokeContours(dst *image.RGBA, cs []contour, width float64, dash []float64, col color.NRGBA) {
	if width <= 0 {
		return
	}
	half := width / 2
	for _, c := range cs {
		if len(c.pts) < 2 {
			continue
		}
		pts := c.pts
		if c.closed {
			pts = make([]point, 0, len(c.pts)+1)
			pts = append(pts, c.pts...)
			pts = append(pts, c.pts[0])
		}
		for _, seg := range dashSegments(pts, dash) {
			strokeSegment(dst, seg[0], seg[1], half, col)
		}
	}
}

// dashSegments 按 dash 模式把折线切成可见线段；空 dash 返回全部线段。
func dashSegments(pts []point, dash []float64) [][2]point {
	var out [][2]point
	if len(dash) == 0 {
		for i := 0; i+1 < len(pts); i++ {
			out = append(out, [2]point{pts[i], pts[i+1]})
		}
		return out
	}
	pat := dash
	if len(pat)%2 == 1 {
		pat = append(append([]float64(nil), pat...), pat...)
	}
	total := 0.0
	for _, d := range pat {
		total += d
	}
	if total <= 0 {
		return dashSegments(pts, nil)
	}
	idx := 0
	remain := pat[0]
	for i := 0; i+1 < len(pts); i++ {
		a, b := pts[i], pts[i+1]
		segLen := math.Hypot(b.x-a.x, b.y-a.y)
		if segLen == 0 {
			continue
		}
		pos := 0.0
		for pos < segLen {
			for remain <= 1e-9 {
				idx = (idx + 1) % len(pat)
				remain = pat[idx]
			}
			step := math.Min(remain, segLen-pos)
			if idx%2 == 0 {
				t0, t1 := pos/segLen, (pos+step)/segLen
				p0 := point{a.x + (b.x-a.x)*t0, a.y + (b.y-a.y)*t0}
				p1 := point{a.x + (b.x-a.x)*t1, a.y + (b.y-a.y)*t1}
				out = append(out, [2]point{p0, p1})
			}
			pos += step
			remain -= step
		}
	}
	return out
}

func scaleDash(dash []float64, s float64) []float64 {
	if len(dash) == 0 {
		return nil
	}
	out := make([]float64, len(dash))
	for i, d := range dash {
		out[i] = d * s
	}
	return out
}

func strokeSegment(dst *image.RGBA, a, b point, half float64, col color.NRGBA) {
	minX := int(math.Floor(math.Min(a.x, b.x) - half - 1))
	maxX := int(math.Ceil(math.Max(a.x, b.x) + half + 1))
	minY := int(math.Floor(math.Min(a.y, b.y) - half - 1))
	maxY := int(math.Ceil(math.Max(a.y, b.y) + half + 1))
	bounds := dst.Bounds()
	if minX < bounds.Min.X {
		minX = bounds.Min.X
	}
	if minY < bounds.Min.Y {
		minY = bounds.Min.Y
	}
	if maxX > bounds.Max.X-1 {
		maxX = bounds.Max.X - 1
	}
	if maxY > bounds.Max.Y-1 {
		maxY = bounds.Max.Y - 1
	}
	dx, dy := b.x-a.x, b.y-a.y
	l2 := dx*dx + dy*dy
	for y := minY; y <= maxY; y++ {
		py := float64(y) + 0.5
		for x := minX; x <= maxX; x++ {
			px := float64(x) + 0.5
			var dist float64
			if l2 == 0 {
				dist = math.Hypot(px-a.x, py-a.y)
			} else {
				t := ((px-a.x)*dx + (py-a.y)*dy) / l2
				if t < 0 {
					t = 0
				} else if t > 1 {
					t = 1
				}
				dist = math.Hypot(px-(a.x+t*dx), py-(a.y+t*dy))
			}
			cov := half + 0.5 - dist
			if cov <= 0 {
				continue
			}
			if cov > 1 {
				cov = 1
			}
			blend(dst, x, y, col, cov)
		}
	}
}

// blend 以 src-over 把 c 按覆盖率 cov 叠到预乘 alpha 的 RGBA 目标上。
func blend(dst *image.RGBA, x, y int, c color.NRGBA, cov float64) {
	sa := float64(c.A) / 255 * cov
	if sa <= 0 {
		return
	}
	i := dst.PixOffset(x, y)
	dr, dg, db := float64(dst.Pix[i]), float64(dst.Pix[i+1]), float64(dst.Pix[i+2])
	da := float64(dst.Pix[i+3])
	inv := 1 - sa
	outR := float64(c.R)*sa + dr*inv
	outG := float64(c.G)*sa + dg*inv
	outB := float64(c.B)*sa + db*inv
	outA := sa*255 + da*inv
	dst.Pix[i] = clampByte(outR)
	dst.Pix[i+1] = clampByte(outG)
	dst.Pix[i+2] = clampByte(outB)
	dst.Pix[i+3] = clampByte(outA)
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}

// arcSegments 按半径与弦高误差估算整圆需要的折线段数。
func arcSegments(radius float64) int {
	if radius <= pathTolerance {
		return 8
	}
	n := int(math.Ceil(math.Pi * math.Sqrt(radius/(2*pathTolerance))))
	if n < 8 {
		n = 8
	}
	if n > 720 {
		n = 720
	}
	return n
}

func (r *rasterizer) text(n *node, ctm affine, st style) {
	s := n.text
	if strings.TrimSpace(s) == "" {
		return
	}
	x, y := ctm.apply(n.num("x"), n.num("y"))
	size := st.fontSize * ctm.scale()
	if size <= 0.5 {
		return
	}
	face := textFace(st.fontWeight >= 600, st.italic, size)
	if face == nil {
		return
	}
	col, ok := parseColor(st.fill, st.opacity*st.fillOpacity)
	if !ok {
		return
	}
	w := float64(font.MeasureString(face, s)) / 64
	switch st.anchor {
	case "middle":
		x -= w / 2
	case "end":
		x -= w
	}
	d := font.Drawer{
		Dst:  r.dst,
		Src:  image.NewUniform(col),
		Face: face,
		Dot:  fixed.Point26_6{X: fixed.Int26_6(x * 64), Y: fixed.Int26_6(y * 64)},
	}
	d.DrawString(s)
}

// 文本用内嵌的 Go 字体绘制：它没有中文字形，但测试与预览图的标签基本都是
// ASCII，且不需要读系统字体就能在裸容器里得到确定结果。
var (
	fontsOnce                                         sync.Once
	fontRegular, fontBold, fontItalic, fontBoldItalic *opentype.Font
	fontErr                                           error

	faceMu    sync.Mutex
	faceCache = map[faceKey]font.Face{}
)

type faceKey struct {
	bold, italic bool
	size100      int
}

func parseFonts() {
	if fontRegular, fontErr = opentype.Parse(goregular.TTF); fontErr != nil {
		return
	}
	if fontBold, fontErr = opentype.Parse(gobold.TTF); fontErr != nil {
		return
	}
	if fontItalic, fontErr = opentype.Parse(goitalic.TTF); fontErr != nil {
		return
	}
	fontBoldItalic, fontErr = opentype.Parse(gobolditalic.TTF)
}

func textFace(bold, italic bool, size float64) font.Face {
	fontsOnce.Do(parseFonts)
	if fontErr != nil {
		return nil
	}
	key := faceKey{bold: bold, italic: italic, size100: int(math.Round(size * 100))}
	if key.size100 <= 0 {
		return nil
	}
	faceMu.Lock()
	defer faceMu.Unlock()
	if f, ok := faceCache[key]; ok {
		return f
	}
	base := fontRegular
	switch {
	case bold && italic:
		base = fontBoldItalic
	case bold:
		base = fontBold
	case italic:
		base = fontItalic
	}
	f, err := opentype.NewFace(base, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return nil
	}
	faceCache[key] = f
	return f
}

var namedColors = map[string]color.NRGBA{
	"black":        {R: 0, G: 0, B: 0, A: 255},
	"white":        {R: 255, G: 255, B: 255, A: 255},
	"red":          {R: 255, G: 0, B: 0, A: 255},
	"green":        {R: 0, G: 128, B: 0, A: 255},
	"blue":         {R: 0, G: 0, B: 255, A: 255},
	"gray":         {R: 128, G: 128, B: 128, A: 255},
	"grey":         {R: 128, G: 128, B: 128, A: 255},
	"lightgray":    {R: 211, G: 211, B: 211, A: 255},
	"darkgray":     {R: 169, G: 169, B: 169, A: 255},
	"yellow":       {R: 255, G: 255, B: 0, A: 255},
	"orange":       {R: 255, G: 165, B: 0, A: 255},
	"purple":       {R: 128, G: 0, B: 128, A: 255},
	"transparent":  {R: 0, G: 0, B: 0, A: 0},
	"currentcolor": {R: 0, G: 0, B: 0, A: 255},
}

// parseColor 解析 SVG 颜色，并把额外的透明度乘进 alpha。
func parseColor(s string, alpha float64) (color.NRGBA, bool) {
	s = strings.TrimSpace(s)
	if s == "" || s == "none" {
		return color.NRGBA{}, false
	}
	alpha = clamp01(alpha)
	if s[0] == '#' {
		var c color.NRGBA
		hex := s[1:]
		switch len(hex) {
		case 3, 4:
			v := make([]int, len(hex))
			for i := 0; i < len(hex); i++ {
				d, err := strconv.ParseUint(string(hex[i]), 16, 8)
				if err != nil {
					return color.NRGBA{}, false
				}
				v[i] = int(d) * 17
			}
			c.R, c.G, c.B, c.A = uint8(v[0]), uint8(v[1]), uint8(v[2]), 255
			if len(v) == 4 {
				c.A = uint8(v[3])
			}
		case 6, 8:
			r, err1 := strconv.ParseUint(hex[0:2], 16, 8)
			g, err2 := strconv.ParseUint(hex[2:4], 16, 8)
			b, err3 := strconv.ParseUint(hex[4:6], 16, 8)
			if err1 != nil || err2 != nil || err3 != nil {
				return color.NRGBA{}, false
			}
			c.R, c.G, c.B, c.A = uint8(r), uint8(g), uint8(b), 255
			if len(hex) == 8 {
				a, err := strconv.ParseUint(hex[6:8], 16, 8)
				if err != nil {
					return color.NRGBA{}, false
				}
				c.A = uint8(a)
			}
		default:
			return color.NRGBA{}, false
		}
		c.A = uint8(math.Round(float64(c.A) * alpha))
		return c, c.A > 0
	}
	if strings.HasPrefix(s, "rgb(") || strings.HasPrefix(s, "rgba(") {
		open := strings.IndexByte(s, '(')
		inner := strings.TrimSuffix(s[open+1:], ")")
		inner = strings.ReplaceAll(inner, "/", ",")
		parts := strings.FieldsFunc(inner, func(r rune) bool {
			return r == ',' || r == ' ' || r == '\t'
		})
		if len(parts) < 3 {
			return color.NRGBA{}, false
		}
		comp := func(p string) (uint8, bool) {
			if strings.HasSuffix(p, "%") {
				v, err := strconv.ParseFloat(strings.TrimSuffix(p, "%"), 64)
				if err != nil {
					return 0, false
				}
				return clampByte(v * 255 / 100), true
			}
			v, err := strconv.ParseFloat(p, 64)
			if err != nil {
				return 0, false
			}
			return clampByte(v), true
		}
		r, ok1 := comp(parts[0])
		g, ok2 := comp(parts[1])
		b, ok3 := comp(parts[2])
		if !ok1 || !ok2 || !ok3 {
			return color.NRGBA{}, false
		}
		a := 255.0
		if len(parts) >= 4 {
			v, err := strconv.ParseFloat(parts[3], 64)
			if err != nil {
				return color.NRGBA{}, false
			}
			a = clamp01(v) * 255
		}
		c := color.NRGBA{R: r, G: g, B: b, A: clampByte(a * alpha)}
		return c, c.A > 0
	}
	c, ok := namedColors[strings.ToLower(s)]
	if !ok {
		return color.NRGBA{}, false
	}
	c.A = uint8(math.Round(float64(c.A) * alpha))
	return c, c.A > 0
}

func atof(s string) float64 {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	return f
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
