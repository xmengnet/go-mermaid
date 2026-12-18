package svgtest

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// affine 是二维仿射变换，约定为
//
//	x' = a*x + c*y + e
//	y' = b*x + d*y + f
//
// 与 SVG 的 matrix(a b c d e f) 参数顺序一致。
type affine struct {
	a, b, c, d, e, f float64
}

func identity() affine { return affine{a: 1, d: 1} }

// mul 返回先应用 n、再应用 m 的变换。
func (m affine) mul(n affine) affine {
	return affine{
		a: m.a*n.a + m.c*n.b,
		b: m.b*n.a + m.d*n.b,
		c: m.a*n.c + m.c*n.d,
		d: m.b*n.c + m.d*n.d,
		e: m.a*n.e + m.c*n.f + m.e,
		f: m.b*n.e + m.d*n.f + m.f,
	}
}

func (m affine) apply(x, y float64) (float64, float64) {
	return m.a*x + m.c*y + m.e, m.b*x + m.d*y + m.f
}

// scale 返回变换的等比缩放系数，用来把 stroke-width 等长度换算到设备像素。
func (m affine) scale() float64 {
	return math.Sqrt(math.Abs(m.a*m.d - m.b*m.c))
}

func translate(tx, ty float64) affine { return affine{a: 1, d: 1, e: tx, f: ty} }
func scaleBy(sx, sy float64) affine   { return affine{a: sx, d: sy} }

func rotateBy(deg float64) affine {
	r := deg * math.Pi / 180
	s, c := math.Sin(r), math.Cos(r)
	return affine{a: c, b: s, c: -s, d: c}
}

// parseTransform 解析 transform 属性（translate/rotate/scale/matrix 的组合）。
// 任何未知函数或参数个数错误都会报错，避免测试放过拼错的变换。
func parseTransform(s string) (affine, error) {
	out := identity()
	i := 0
	for {
		i = skipSeparators(s, i)
		if i >= len(s) {
			return out, nil
		}
		start := i
		for i < len(s) && s[i] >= 'a' && s[i] <= 'z' {
			i++
		}
		name := s[start:i]
		if name == "" {
			return affine{}, fmt.Errorf("transform %q: 位置 %d 缺少函数名", s, i)
		}
		i = skipSpaces(s, i)
		if i >= len(s) || s[i] != '(' {
			return affine{}, fmt.Errorf("transform %q: %s 缺少 '('", s, name)
		}
		end := strings.IndexByte(s[i:], ')')
		if end < 0 {
			return affine{}, fmt.Errorf("transform %q: %s 缺少 ')'", s, name)
		}
		args, err := parseNumbers(s[i+1 : i+end])
		if err != nil {
			return affine{}, fmt.Errorf("transform %q: %s 参数: %w", s, name, err)
		}
		i += end + 1

		var fn affine
		switch name {
		case "translate":
			switch len(args) {
			case 1:
				fn = translate(args[0], 0)
			case 2:
				fn = translate(args[0], args[1])
			default:
				return affine{}, fmt.Errorf("transform %q: translate 需要 1~2 个参数", s)
			}
		case "scale":
			switch len(args) {
			case 1:
				fn = scaleBy(args[0], args[0])
			case 2:
				fn = scaleBy(args[0], args[1])
			default:
				return affine{}, fmt.Errorf("transform %q: scale 需要 1~2 个参数", s)
			}
		case "rotate":
			switch len(args) {
			case 1:
				fn = rotateBy(args[0])
			case 3:
				fn = translate(args[1], args[2]).mul(rotateBy(args[0])).mul(translate(-args[1], -args[2]))
			default:
				return affine{}, fmt.Errorf("transform %q: rotate 需要 1 或 3 个参数", s)
			}
		case "matrix":
			if len(args) != 6 {
				return affine{}, fmt.Errorf("transform %q: matrix 需要 6 个参数", s)
			}
			fn = affine{a: args[0], b: args[1], c: args[2], d: args[3], e: args[4], f: args[5]}
		default:
			return affine{}, fmt.Errorf("transform %q: 不支持的函数 %s", s, name)
		}
		out = out.mul(fn)
	}
}

// parsePoints 解析 points 属性（"x,y x,y ..."）。
func parsePoints(s string) ([]point, error) {
	nums, err := parseNumbers(s)
	if err != nil {
		return nil, err
	}
	if len(nums)%2 != 0 {
		return nil, fmt.Errorf("points %q 的数值个数为奇数（%d）", s, len(nums))
	}
	pts := make([]point, 0, len(nums)/2)
	for i := 0; i+1 < len(nums); i += 2 {
		pts = append(pts, point{nums[i], nums[i+1]})
	}
	return pts, nil
}

func parseNumbers(s string) ([]float64, error) {
	var out []float64
	for i := 0; ; {
		i = skipSeparators(s, i)
		if i >= len(s) {
			return out, nil
		}
		num, next, err := scanNumber(s, i)
		if err != nil {
			return nil, err
		}
		out = append(out, num)
		i = next
	}
}

func skipSpaces(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r') {
		i++
	}
	return i
}

func skipSeparators(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r' || s[i] == ',') {
		i++
	}
	return i
}

// scanNumber 从 s[i] 读一个浮点数，返回数值与下一个位置。
func scanNumber(s string, i int) (float64, int, error) {
	start := i
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	digits := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
		digits++
	}
	if i < len(s) && s[i] == '.' {
		i++
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
			digits++
		}
	}
	if digits == 0 {
		return 0, start, fmt.Errorf("位置 %d 不是数值: %q", start, snippet(s, start))
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		j := i + 1
		if j < len(s) && (s[j] == '+' || s[j] == '-') {
			j++
		}
		expDigits := 0
		for j < len(s) && s[j] >= '0' && s[j] <= '9' {
			j++
			expDigits++
		}
		if expDigits > 0 {
			i = j
		}
	}
	v, err := strconv.ParseFloat(s[start:i], 64)
	if err != nil {
		return 0, start, fmt.Errorf("位置 %d 的数值非法: %q", start, s[start:i])
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, start, fmt.Errorf("位置 %d 的数值不是有限数: %q", start, s[start:i])
	}
	return v, i, nil
}

func snippet(s string, i int) string {
	if i >= len(s) {
		return ""
	}
	if len(s)-i > 16 {
		return s[i : i+16]
	}
	return s[i:]
}

// point 是坐标对。
type point struct{ x, y float64 }

// contour 是一条摊平后的轮廓，坐标已经过变换换到设备空间。
type contour struct {
	pts    []point
	closed bool
}

// pathTolerance 是曲线摊平时允许的最大弦高误差（设备像素）。
const pathTolerance = 0.15

// parsePath 解析 d 属性，并用 tf 把轮廓摊平到设备空间。
// 曲线与圆弧会细分成折线，最大偏差约 tol 像素。
func parsePath(d string, tf affine, tol float64) ([]contour, error) {
	p := &pathParser{s: d, tf: tf, tol: tol}
	if err := p.run(); err != nil {
		return nil, err
	}
	return p.out, nil
}

type pathParser struct {
	s   string
	i   int
	tf  affine
	tol float64

	out     []contour
	cur     contour
	curPt   point // 本地坐标的当前点
	subPt   point // 本地坐标的子路径起点
	hasCur  bool
	lastCtl point
	lastCmd byte
}

func (p *pathParser) run() error {
	var cmd byte
	for {
		p.i = skipSeparators(p.s, p.i)
		if p.i >= len(p.s) {
			break
		}
		if c := p.s[p.i]; isPathCmd(c) {
			cmd = c
			p.i++
		} else if cmd == 0 {
			return fmt.Errorf("path %q: 位置 %d 的数字前缺少命令", p.s, p.i)
		}
		switch cmd {
		case 'M', 'm':
			x, err := p.number()
			if err != nil {
				return err
			}
			y, err := p.number()
			if err != nil {
				return err
			}
			if cmd == 'm' && p.hasCur {
				x, y = p.curPt.x+x, p.curPt.y+y
			}
			p.begin(point{x, y})
			p.lastCtl = p.curPt
			p.lastCmd = cmd
			// 后续成对数值按 lineto 处理。
			if cmd == 'm' {
				cmd = 'l'
			} else {
				cmd = 'L'
			}
		case 'L', 'l':
			x, y, err := p.pair(cmd == 'l')
			if err != nil {
				return err
			}
			p.lineTo(x, y)
			p.afterLine(cmd)
		case 'H', 'h':
			x, err := p.number()
			if err != nil {
				return err
			}
			if cmd == 'h' {
				x += p.curPt.x
			}
			p.lineTo(x, p.curPt.y)
			p.afterLine(cmd)
		case 'V', 'v':
			y, err := p.number()
			if err != nil {
				return err
			}
			if cmd == 'v' {
				y += p.curPt.y
			}
			p.lineTo(p.curPt.x, y)
			p.afterLine(cmd)
		case 'C', 'c':
			c1x, c1y, err := p.pair(cmd == 'c')
			if err != nil {
				return err
			}
			c2x, c2y, err := p.pair(cmd == 'c')
			if err != nil {
				return err
			}
			x, y, err := p.pair(cmd == 'c')
			if err != nil {
				return err
			}
			p.cubicTo(point{c1x, c1y}, point{c2x, c2y}, point{x, y})
			p.lastCtl = point{c2x, c2y}
			p.lastCmd = cmd
		case 'S', 's':
			rel := cmd == 's'
			c2x, c2y, err := p.pair(rel)
			if err != nil {
				return err
			}
			x, y, err := p.pair(rel)
			if err != nil {
				return err
			}
			c1 := p.curPt
			if p.lastCmd == 'C' || p.lastCmd == 'c' || p.lastCmd == 'S' || p.lastCmd == 's' {
				c1 = point{2*p.curPt.x - p.lastCtl.x, 2*p.curPt.y - p.lastCtl.y}
			}
			p.cubicTo(c1, point{c2x, c2y}, point{x, y})
			p.lastCtl = point{c2x, c2y}
			p.lastCmd = cmd
		case 'Q', 'q':
			cx, cy, err := p.pair(cmd == 'q')
			if err != nil {
				return err
			}
			x, y, err := p.pair(cmd == 'q')
			if err != nil {
				return err
			}
			p.quadTo(point{cx, cy}, point{x, y})
			p.lastCtl = point{cx, cy}
			p.lastCmd = cmd
		case 'T', 't':
			x, y, err := p.pair(cmd == 't')
			if err != nil {
				return err
			}
			c := p.curPt
			if p.lastCmd == 'Q' || p.lastCmd == 'q' || p.lastCmd == 'T' || p.lastCmd == 't' {
				c = point{2*p.curPt.x - p.lastCtl.x, 2*p.curPt.y - p.lastCtl.y}
			}
			p.quadTo(c, point{x, y})
			p.lastCtl = c
			p.lastCmd = cmd
		case 'A', 'a':
			rel := cmd == 'a'
			rx, err := p.number()
			if err != nil {
				return err
			}
			ry, err := p.number()
			if err != nil {
				return err
			}
			rot, err := p.number()
			if err != nil {
				return err
			}
			large, err := p.flag()
			if err != nil {
				return err
			}
			sweep, err := p.flag()
			if err != nil {
				return err
			}
			x, y, err := p.pair(rel)
			if err != nil {
				return err
			}
			p.arcTo(rx, ry, rot, large, sweep, point{x, y})
			p.lastCtl = p.curPt
			p.lastCmd = cmd
		case 'Z', 'z':
			p.closeSub()
			p.lastCtl = p.curPt
			p.lastCmd = cmd
			cmd = 0
		default:
			return fmt.Errorf("path %q: 不支持的 path 命令 %q", p.s, string(cmd))
		}
	}
	p.flush()
	return nil
}

func isPathCmd(c byte) bool {
	switch c {
	case 'M', 'm', 'L', 'l', 'H', 'h', 'V', 'v', 'C', 'c', 'S', 's', 'Q', 'q', 'T', 't', 'A', 'a', 'Z', 'z':
		return true
	}
	return false
}

func (p *pathParser) number() (float64, error) {
	p.i = skipSeparators(p.s, p.i)
	v, next, err := scanNumber(p.s, p.i)
	if err != nil {
		return 0, fmt.Errorf("path %q: %w", p.s, err)
	}
	p.i = next
	return v, nil
}

// flag 读一个圆弧标志位（0 或 1）；SVG 允许标志位紧贴下一个数值。
func (p *pathParser) flag() (bool, error) {
	p.i = skipSeparators(p.s, p.i)
	if p.i >= len(p.s) || (p.s[p.i] != '0' && p.s[p.i] != '1') {
		return false, fmt.Errorf("path %q: 位置 %d 需要圆弧标志 0 或 1", p.s, p.i)
	}
	v := p.s[p.i] == '1'
	p.i++
	return v, nil
}

// pair 读一个坐标对；relative 时相对于当前点。
func (p *pathParser) pair(relative bool) (float64, float64, error) {
	x, err := p.number()
	if err != nil {
		return 0, 0, err
	}
	y, err := p.number()
	if err != nil {
		return 0, 0, err
	}
	if relative {
		x += p.curPt.x
		y += p.curPt.y
	}
	return x, y, nil
}

func (p *pathParser) dev(x, y float64) point {
	dx, dy := p.tf.apply(x, y)
	return point{dx, dy}
}

func (p *pathParser) ensureContour() {
	if !p.hasCur {
		p.begin(p.curPt)
	}
}

// begin 开始一条新的子路径。
func (p *pathParser) begin(at point) {
	p.flush()
	p.cur = contour{pts: []point{p.dev(at.x, at.y)}}
	p.curPt = at
	p.subPt = at
	p.hasCur = true
}

// flush 结束当前子路径（开放）并移入结果。
func (p *pathParser) flush() {
	if len(p.cur.pts) > 1 || (len(p.cur.pts) == 1 && p.cur.closed) {
		p.out = append(p.out, p.cur)
	}
	p.cur = contour{}
}

func (p *pathParser) lineTo(localX, localY float64) {
	p.ensureContour()
	p.cur.pts = append(p.cur.pts, p.dev(localX, localY))
	p.curPt = point{localX, localY}
}

func (p *pathParser) afterLine(cmd byte) {
	p.lastCtl = p.curPt
	p.lastCmd = cmd
}

func (p *pathParser) cubicTo(c1, c2, end point) {
	p.ensureContour()
	p0 := p.dev(p.curPt.x, p.curPt.y)
	d1 := p.dev(c1.x, c1.y)
	d2 := p.dev(c2.x, c2.y)
	d3 := p.dev(end.x, end.y)
	var seg []point
	flattenCubic(&seg, p0, d1, d2, d3, p.tol, 0)
	p.cur.pts = append(p.cur.pts, seg...)
	p.curPt = end
}

func (p *pathParser) quadTo(c, end point) {
	p.ensureContour()
	p0 := p.dev(p.curPt.x, p.curPt.y)
	d1 := p.dev(c.x, c.y)
	d2 := p.dev(end.x, end.y)
	var seg []point
	flattenQuad(&seg, p0, d1, d2, p.tol, 0)
	p.cur.pts = append(p.cur.pts, seg...)
	p.curPt = end
}

func (p *pathParser) arcTo(rx, ry, rot float64, large, sweep bool, end point) {
	p.ensureContour()
	samples := arcPoints(p.curPt.x, p.curPt.y, rx, ry, rot, large, sweep, end.x, end.y)
	for _, s := range samples {
		p.cur.pts = append(p.cur.pts, p.dev(s.x, s.y))
	}
	p.curPt = end
}

// closeSub 闭合当前子路径。以 Z 结束的轮廓 closed=true；
// 闭合后当前点回到子路径起点，若后面还有绘制命令则从那里开新子路径。
func (p *pathParser) closeSub() {
	if len(p.cur.pts) > 1 {
		p.cur.closed = true
	}
	p.flush()
	p.curPt = p.subPt
	p.hasCur = false
}

func flattenCubic(out *[]point, p0, p1, p2, p3 point, tol float64, depth int) {
	if depth >= 14 || (distToLine(p1, p0, p3) <= tol && distToLine(p2, p0, p3) <= tol) {
		*out = append(*out, p3)
		return
	}
	mid := func(a, b point) point { return point{(a.x + b.x) / 2, (a.y + b.y) / 2} }
	p01, p12, p23 := mid(p0, p1), mid(p1, p2), mid(p2, p3)
	p012, p123 := mid(p01, p12), mid(p12, p23)
	p0123 := mid(p012, p123)
	flattenCubic(out, p0, p01, p012, p0123, tol, depth+1)
	flattenCubic(out, p0123, p123, p23, p3, tol, depth+1)
}

func flattenQuad(out *[]point, p0, p1, p2 point, tol float64, depth int) {
	if depth >= 14 || distToLine(p1, p0, p2) <= 2*tol {
		*out = append(*out, p2)
		return
	}
	mid := func(a, b point) point { return point{(a.x + b.x) / 2, (a.y + b.y) / 2} }
	p01, p12 := mid(p0, p1), mid(p1, p2)
	p012 := mid(p01, p12)
	flattenQuad(out, p0, p01, p012, tol, depth+1)
	flattenQuad(out, p012, p12, p2, tol, depth+1)
}

// distToLine 返回点 p 到直线 ab 的距离；a 与 b 重合时返回到 a 的距离。
func distToLine(p, a, b point) float64 {
	dx, dy := b.x-a.x, b.y-a.y
	l2 := dx*dx + dy*dy
	if l2 == 0 {
		return math.Hypot(p.x-a.x, p.y-a.y)
	}
	t := ((p.x-a.x)*dx + (p.y-a.y)*dy) / l2
	px, py := a.x+t*dx, a.y+t*dy
	return math.Hypot(p.x-px, p.y-py)
}

// arcPoints 把 SVG 端点参数化的椭圆弧采样成折线（本地坐标，不含起点）。
func arcPoints(x1, y1, rx, ry, rot float64, large, sweep bool, x2, y2 float64) []point {
	rx, ry = math.Abs(rx), math.Abs(ry)
	if rx == 0 || ry == 0 || (x1 == x2 && y1 == y2) {
		return []point{{x2, y2}}
	}
	phi := rot * math.Pi / 180
	sinφ, cosφ := math.Sin(phi), math.Cos(phi)

	dx2, dy2 := (x1-x2)/2, (y1-y2)/2
	x1p := cosφ*dx2 + sinφ*dy2
	y1p := -sinφ*dx2 + cosφ*dy2

	lam := x1p*x1p/(rx*rx) + y1p*y1p/(ry*ry)
	if lam > 1 {
		s := math.Sqrt(lam)
		rx *= s
		ry *= s
	}

	num := rx*rx*ry*ry - rx*rx*y1p*y1p - ry*ry*x1p*x1p
	if num < 0 {
		num = 0
	}
	den := rx*rx*y1p*y1p + ry*ry*x1p*x1p
	coef := math.Sqrt(num / den)
	if large == sweep {
		coef = -coef
	}
	cxp := coef * rx * y1p / ry
	cyp := -coef * ry * x1p / rx

	cx := cosφ*cxp - sinφ*cyp + (x1+x2)/2
	cy := sinφ*cxp + cosφ*cyp + (y1+y2)/2

	ux, uy := (x1p-cxp)/rx, (y1p-cyp)/ry
	vx, vy := (-x1p-cxp)/rx, (-y1p-cyp)/ry
	theta1 := math.Atan2(uy, ux)
	dtheta := math.Atan2(ux*vy-uy*vx, ux*vx+uy*vy)
	if !sweep && dtheta > 0 {
		dtheta -= 2 * math.Pi
	} else if sweep && dtheta < 0 {
		dtheta += 2 * math.Pi
	}

	n := int(math.Ceil(math.Abs(dtheta) / (math.Pi / 16)))
	if n < 2 {
		n = 2
	}
	pts := make([]point, 0, n)
	for i := 1; i <= n; i++ {
		t := theta1 + dtheta*float64(i)/float64(n)
		px, py := rx*math.Cos(t), ry*math.Sin(t)
		pts = append(pts, point{
			x: cosφ*px - sinφ*py + cx,
			y: sinφ*px + cosφ*py + cy,
		})
	}
	return pts
}
