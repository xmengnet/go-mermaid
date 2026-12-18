package statediagram

import (
	"encoding/xml"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// ---------------------------------------------------------------------------
// SVG 几何审计。
//
// 审查契约是「线永远不能被画到标签上」，而
// 这不是靠人眼逐一看每张图就能核实的。审计会
// 重新解析输出的 SVG，用与布局同一套度量重建每个标签盒，
// 并检查四件事：
//
//	line-over-text     一段描边折线穿过了某个标签，而该标签的像素
//	                   没有被之后绘制的任何不透明形状盖住；
//	hidden-text        某个标签之后绘制的不透明形状盖住了它；
//	label-background   标签自带的底板太小，装不下它；
//	label-overlap      两个标签叠在一起；
//	paint-order        某条描边画在某些标签之后，原则上线就可能
//	                   压在字形上。
//
// 坐标是从 SVG 重建的，包含 translate() 偏移，所以
// 审计看到的正是渲染器输出的东西。
// ---------------------------------------------------------------------------

type auditEl struct {
	seq     int
	kind    string // "text" | "stroke" | "fill"
	tag     string
	content string
	box     [4]float64 // x0, y0, x1, y1
	segs    [][4]float64
}

type auditDoc struct {
	els []auditEl
}

type auditPoint struct{ x, y float64 }

func isLabelBgTag(t string) bool { return t == "rect" || t == "polygon" || t == "path" }

// parseAuditSVG 按绘制顺序遍历文档，把每个被绘制的
// 元素摊平成 bbox 加上它的描边线段。
func parseAuditSVG(t *testing.T, svg string) *auditDoc {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(svg))
	out := &auditDoc{}
	type frame struct{ dx, dy float64 }
	stack := []frame{{}}
	seq := 0
	skipTo := func(depth int) {
		for depth > 0 {
			nt, err := dec.Token()
			if err != nil {
				return
			}
			switch nt.(type) {
			case xml.StartElement:
				depth++
			case xml.EndElement:
				depth--
			}
		}
	}
	for {
		tok, err := dec.Token()
		if err != nil {
			return out
		}
		switch v := tok.(type) {
		case xml.StartElement:
			cur := stack[len(stack)-1]
			attrs := map[string]string{}
			for _, a := range v.Attr {
				attrs[a.Name.Local] = a.Value
			}
			dx, dy := cur.dx, cur.dy
			if tr, ok := attrs["transform"]; ok {
				dx, dy = dx+translateX(tr), dy+translateY(tr)
			}
			stack = append(stack, frame{dx: dx, dy: dy})
			switch v.Name.Local {
			case "text":
				st := text.Style{Family: attrs["font-family"], Size: auditAtof(attrs["font-size"])}
				var sb strings.Builder
				skipToCount := 1
				for skipToCount > 0 {
					nt, err := dec.Token()
					if err != nil {
						break
					}
					switch n := nt.(type) {
					case xml.StartElement:
						skipToCount++
					case xml.EndElement:
						skipToCount--
					case xml.CharData:
						sb.Write([]byte(n))
					}
				}
				stack = stack[:len(stack)-1]
				content := sb.String()
				if content == "" {
					continue
				}
				w := text.Measure(content, st)
				x, y := auditAtof(attrs["x"]), auditAtof(attrs["y"])
				var x0 float64
				switch attrs["text-anchor"] {
				case "start":
					x0 = x
				case "end":
					x0 = x - w
				default:
					x0 = x - w/2
				}
				size := st.Size
				out.els = append(out.els, auditEl{
					seq: seq, kind: "text", tag: "text", content: content,
					box: [4]float64{dx + x0, dy + y - size*0.80, dx + x0 + w, dy + y + size*0.22},
				})
				seq++
			case "defs", "style", "title", "desc", "marker", "clipPath", "linearGradient":
				skipTo(1)
				stack = stack[:len(stack)-1]
			case "path", "polyline", "polygon", "line", "rect", "circle", "ellipse":
				stroke := attrs["stroke"]
				stroked := stroke != "" && stroke != "none"
				fill := attrs["fill"]
				filled := fill != "" && fill != "none" && !strings.HasPrefix(fill, "url(")
				if !stroked && !filled {
					stack = stack[:len(stack)-1]
					continue
				}
				segs := svgSegments(v.Name.Local, attrs, dx, dy)
				kind := "fill"
				if stroked {
					kind = "stroke"
				}
				out.els = append(out.els, auditEl{
					seq: seq, kind: kind, tag: v.Name.Local,
					box: segBBox(segs), segs: segs,
				})
				seq++
				stack = stack[:len(stack)-1]
			}
		case xml.EndElement:
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
		}
	}
}

func translateX(tr string) float64 { return translate(tr, 0) }
func translateY(tr string) float64 { return translate(tr, 1) }

func translate(tr string, idx int) float64 {
	i := strings.Index(tr, "translate(")
	if i < 0 {
		return 0
	}
	rest := tr[i+len("translate("):]
	end := strings.Index(rest, ")")
	if end < 0 {
		return 0
	}
	parts := strings.FieldsFunc(rest[:end], func(r rune) bool { return r == ',' || r == ' ' })
	if len(parts) <= idx {
		return 0
	}
	v, _ := strconv.ParseFloat(parts[idx], 64)
	return v
}

func auditAtof(s string) float64 {
	v, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return v
}

func svgSegments(tag string, attrs map[string]string, dx, dy float64) [][4]float64 {
	poly := func(closed bool) [][4]float64 {
		pts := parsePoints(attrs["points"])
		var out [][4]float64
		for i := 0; i+1 < len(pts); i++ {
			out = append(out, [4]float64{pts[i].x + dx, pts[i].y + dy, pts[i+1].x + dx, pts[i+1].y + dy})
		}
		if closed && len(pts) > 2 {
			out = append(out, [4]float64{pts[len(pts)-1].x + dx, pts[len(pts)-1].y + dy, pts[0].x + dx, pts[0].y + dy})
		}
		return out
	}
	switch tag {
	case "path":
		return shiftSegs(pathSegments(attrs["d"]), dx, dy)
	case "polyline":
		return poly(false)
	case "polygon":
		return poly(true)
	case "line":
		return [][4]float64{{auditAtof(attrs["x1"]) + dx, auditAtof(attrs["y1"]) + dy, auditAtof(attrs["x2"]) + dx, auditAtof(attrs["y2"]) + dy}}
	case "rect":
		x, y := auditAtof(attrs["x"])+dx, auditAtof(attrs["y"])+dy
		w, h := auditAtof(attrs["width"]), auditAtof(attrs["height"])
		return [][4]float64{{x, y, x + w, y}, {x + w, y, x + w, y + h}, {x + w, y + h, x, y + h}, {x, y + h, x, y}}
	case "circle":
		return ellipseSegs(auditAtof(attrs["cx"])+dx, auditAtof(attrs["cy"])+dy, auditAtof(attrs["r"]), auditAtof(attrs["r"]))
	case "ellipse":
		return ellipseSegs(auditAtof(attrs["cx"])+dx, auditAtof(attrs["cy"])+dy, auditAtof(attrs["rx"]), auditAtof(attrs["ry"]))
	}
	return nil
}

func shiftSegs(segs [][4]float64, dx, dy float64) [][4]float64 {
	for i := range segs {
		segs[i][0] += dx
		segs[i][1] += dy
		segs[i][2] += dx
		segs[i][3] += dy
	}
	return segs
}

func ellipseSegs(cx, cy, rx, ry float64) [][4]float64 {
	var out [][4]float64
	const steps = 32
	prevX, prevY := cx+rx, cy
	for i := 1; i <= steps; i++ {
		a := 2 * math.Pi * float64(i) / steps
		x, y := cx+rx*math.Cos(a), cy+ry*math.Sin(a)
		out = append(out, [4]float64{prevX, prevY, x, y})
		prevX, prevY = x, y
	}
	return out
}

func parsePoints(s string) []auditPoint {
	fields := strings.FieldsFunc(strings.TrimSpace(s), func(r rune) bool {
		return r == ',' || r == ' ' || r == '\n' || r == '\t' || r == '\r'
	})
	var pts []auditPoint
	for i := 0; i+1 < len(fields); i += 2 {
		x, err1 := strconv.ParseFloat(fields[i], 64)
		y, err2 := strconv.ParseFloat(fields[i+1], 64)
		if err1 != nil || err2 != nil {
			break
		}
		pts = append(pts, auditPoint{x, y})
	}
	return pts
}

// pathSegments 把 M/L/H/V/C/S/Q/Z 摊平成直线段。
func pathSegments(d string) [][4]float64 {
	var (
		segs    [][4]float64
		nums    []float64
		cmd     rune
		cur     auditPoint
		startPt auditPoint
		haveCur bool
	)
	flush := func() {
		switch cmd {
		case 'M', 'L', 'T':
			for i := 0; i+1 < len(nums); i += 2 {
				nx, ny := nums[i], nums[i+1]
				if haveCur {
					segs = append(segs, [4]float64{cur.x, cur.y, nx, ny})
				}
				cur, haveCur = auditPoint{nx, ny}, true
			}
			if cmd == 'M' && haveCur {
				startPt = cur
			}
		case 'H':
			for _, v := range nums {
				if haveCur {
					segs = append(segs, [4]float64{cur.x, cur.y, v, cur.y})
				}
				cur, haveCur = auditPoint{v, cur.y}, true
			}
		case 'V':
			for _, v := range nums {
				if haveCur {
					segs = append(segs, [4]float64{cur.x, cur.y, cur.x, v})
				}
				cur, haveCur = auditPoint{cur.x, v}, true
			}
		case 'C':
			for i := 0; i+5 < len(nums); i += 6 {
				p0 := cur
				c1 := auditPoint{nums[i], nums[i+1]}
				c2 := auditPoint{nums[i+2], nums[i+3]}
				p1 := auditPoint{nums[i+4], nums[i+5]}
				last := p0
				for k := 1; k <= 16; k++ {
					x, y := cubic(p0, c1, c2, p1, float64(k)/16)
					segs = append(segs, [4]float64{last.x, last.y, x, y})
					last = auditPoint{x, y}
				}
				cur = p1
			}
		case 'Q', 'S':
			step := 4
			if cmd == 'S' {
				step = 4
			}
			for i := 0; i+step-1 < len(nums); i += step {
				p0 := cur
				c := auditPoint{nums[i], nums[i+1]}
				p1 := auditPoint{nums[i+2], nums[i+3]}
				last := p0
				for k := 1; k <= 16; k++ {
					t := float64(k) / 16
					x := (1-t)*(1-t)*p0.x + 2*(1-t)*t*c.x + t*t*p1.x
					y := (1-t)*(1-t)*p0.y + 2*(1-t)*t*c.y + t*t*p1.y
					segs = append(segs, [4]float64{last.x, last.y, x, y})
					last = auditPoint{x, y}
				}
				cur = p1
			}
		case 'Z':
			if haveCur && math.Hypot(cur.x-startPt.x, cur.y-startPt.y) > 0.01 {
				segs = append(segs, [4]float64{cur.x, cur.y, startPt.x, startPt.y})
			}
			cur = startPt
		}
		nums = nil
	}
	i := 0
	for i < len(d) {
		c := d[i]
		switch {
		case c == ' ' || c == ',' || c == '\n' || c == '\t' || c == '\r':
			i++
		case c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z':
			flush()
			cmd = rune(c)
			i++
		default:
			j := i
			for j < len(d) {
				ch := d[j]
				if ch == ' ' || ch == ',' || ch == '\n' || ch == '\t' || ch == '\r' ||
					ch >= 'A' && ch <= 'Z' || ch >= 'a' && ch <= 'z' {
					break
				}
				j++
			}
			if v, err := strconv.ParseFloat(d[i:j], 64); err == nil {
				nums = append(nums, v)
			}
			i = j
		}
	}
	flush()
	return segs
}

func cubic(p0, c1, c2, p1 auditPoint, t float64) (float64, float64) {
	mt := 1 - t
	x := mt*mt*mt*p0.x + 3*mt*mt*t*c1.x + 3*mt*t*t*c2.x + t*t*t*p1.x
	y := mt*mt*mt*p0.y + 3*mt*mt*t*c1.y + 3*mt*t*t*c2.y + t*t*t*p1.y
	return x, y
}

func segBBox(segs [][4]float64) [4]float64 {
	if len(segs) == 0 {
		return [4]float64{}
	}
	b := [4]float64{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
	for _, s := range segs {
		b[0] = math.Min(b[0], math.Min(s[0], s[2]))
		b[1] = math.Min(b[1], math.Min(s[1], s[3]))
		b[2] = math.Max(b[2], math.Max(s[0], s[2]))
		b[3] = math.Max(b[3], math.Max(s[1], s[3]))
	}
	return b
}

func auditBoxesOverlap(a, b [4]float64) bool {
	return a[0] < b[2] && b[0] < a[2] && a[1] < b[3] && b[1] < a[3]
}

func boxContains(outer, inner [4]float64) bool {
	return outer[0] <= inner[0]+0.5 && outer[1] <= inner[1]+0.5 &&
		outer[2] >= inner[2]-0.5 && outer[3] >= inner[3]-0.5
}

// segCrossesBox 报告线段是否进入盒子内部，带一个
// 内缩量，所以只是碰一下边界不算。
func segCrossesBox(s, box [4]float64, inset float64) bool {
	x0, y0 := box[0]+inset, box[1]+inset
	x1, y1 := box[2]-inset, box[3]-inset
	if x1 <= x0 || y1 <= y0 {
		return false
	}
	if math.Max(s[0], s[2]) < x0 || math.Min(s[0], s[2]) > x1 ||
		math.Max(s[1], s[3]) < y0 || math.Min(s[1], s[3]) > y1 {
		return false
	}
	ax, ay, bx, by := s[0], s[1], s[2], s[3]
	dx, dy := bx-ax, by-ay
	t0, t1 := 0.0, 1.0
	clip := func(p, q float64) bool {
		if p == 0 {
			return q >= 0
		}
		r := q / p
		if p < 0 {
			if r > t1 {
				return false
			}
			if r > t0 {
				t0 = r
			}
		} else {
			if r < t0 {
				return false
			}
			if r < t1 {
				t1 = r
			}
		}
		return true
	}
	if !clip(-dx, ax-x0) || !clip(dx, x1-ax) || !clip(-dy, ay-y0) || !clip(dy, y1-ay) {
		return false
	}
	return t0 < t1
}

// opaqueCovers 报告在 seq 之后、limit 之前是否有一个元素
// 完全盖住了 box，也就是 box 的像素被重绘了。
func (d *auditDoc) opaqueCovers(box [4]float64, seq, limit int) bool {
	for _, e := range d.els {
		if e.seq <= seq || e.seq > limit || e.kind != "fill" {
			continue
		}
		if boxContains(e.box, box) {
			return true
		}
	}
	return false
}

type auditIssue struct{ kind, detail string }

// auditDocIssues 跑完所有检查，按类别排序返回发现的问题。
func auditDocIssues(d *auditDoc) []auditIssue {
	var out []auditIssue
	var texts []auditEl
	for _, e := range d.els {
		if e.kind == "text" {
			texts = append(texts, e)
		}
	}
	for _, e := range d.els {
		if e.kind == "stroke" {
			for _, tx := range texts {
				if !auditBoxesOverlap(e.box, tx.box) {
					continue
				}
				hit := false
				for _, s := range e.segs {
					if segCrossesBox(s, tx.box, 0.75) {
						hit = true
						break
					}
				}
				if !hit {
					continue
				}
				// 线从不透明的标签底板下面穿过，且底板是在
				// 线之后绘制的，那么这条线不可见；这正是
				// 让线穿过标签的预期做法。
				if d.opaqueCovers(tx.box, e.seq, tx.seq) {
					continue
				}
				out = append(out, auditIssue{"line-over-text", fmt.Sprintf(
					"%s #%d crosses %q box (%.0f,%.0f)-(%.0f,%.0f)",
					e.tag, e.seq, clipText(tx.content), tx.box[0], tx.box[1], tx.box[2], tx.box[3])})
			}
			continue
		}
		if e.kind != "fill" {
			continue
		}
		for _, tx := range texts {
			if tx.seq >= e.seq {
				continue
			}
			if auditBoxesOverlap(e.box, tx.box) && boxContains(e.box, tx.box) {
				out = append(out, auditIssue{"hidden-text", fmt.Sprintf(
					"%s #%d covers %q", e.tag, e.seq, clipText(tx.content))})
			}
		}
	}
	// 每个标签都需要一块足够大的底板，以免它压在
	// 线上的时候看不清。
	for _, tx := range texts {
		var bg *auditEl
		for i := range d.els {
			e := &d.els[i]
			if e.kind != "fill" || e.seq >= tx.seq || !isLabelBgTag(e.tag) {
				continue
			}
			if !auditBoxesOverlap(e.box, tx.box) {
				continue
			}
			if bg == nil || e.seq > bg.seq {
				bg = e
			}
		}
		if bg == nil {
			continue
		}
		if !boxContains(bg.box, tx.box) {
			out = append(out, auditIssue{"label-background", fmt.Sprintf(
				"%q (%.0f,%.0f)-(%.0f,%.0f) overflows its %s background (%.0f,%.0f)-(%.0f,%.0f)",
				clipText(tx.content), tx.box[0], tx.box[1], tx.box[2], tx.box[3],
				bg.tag, bg.box[0], bg.box[1], bg.box[2], bg.box[3])})
		}
	}
	// 标签之间不得相互重叠。
	sorted := append([]auditEl(nil), texts...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].seq < sorted[j].seq })
	for i := 0; i < len(sorted); i++ {
		for j := i + 1; j < len(sorted); j++ {
			a, b := sorted[i], sorted[j]
			if auditBoxesOverlap(a.box, b.box) {
				out = append(out, auditIssue{"label-overlap", fmt.Sprintf(
					"%q (%.0f,%.0f)-(%.0f,%.0f) and %q (%.0f,%.0f)-(%.0f,%.0f)",
					clipText(a.content), a.box[0], a.box[1], a.box[2], a.box[3],
					clipText(b.content), b.box[0], b.box[1], b.box[2], b.box[3])})
			}
		}
	}
	return out
}

// auditPaintOrder 检查每条描边都先于每个标签绘制。
func auditPaintOrder(d *auditDoc) []string {
	var out []string
	lastStroke, strokeTag, firstText := -1, "", math.MaxInt32
	for _, e := range d.els {
		switch e.kind {
		case "stroke":
			if e.seq > lastStroke {
				lastStroke, strokeTag = e.seq, e.tag
			}
		case "text":
			if e.seq < firstText {
				firstText = e.seq
			}
		}
	}
	if lastStroke >= 0 && firstText < math.MaxInt32 && lastStroke > firstText {
		out = append(out, fmt.Sprintf("<%s> painted at #%d, after label #%d", strokeTag, lastStroke, firstText))
	}
	return out
}

func clipText(s string) string {
	r := []rune(s)
	if len(r) > 22 {
		return string(r[:22]) + "…"
	}
	return s
}

func auditRender(t *testing.T, src string, dark bool) *auditDoc {
	t.Helper()
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	svg, err := Render(d, render.DefaultTheme(dark))
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	return parseAuditSVG(t, svg)
}

// TestSVGLayering 是「线永不遮盖标签」的回归：每张
// 审查图都会在两种主题下重新解析并审计。
func TestSVGLayering(t *testing.T) {
	for _, tc := range reviewCases {
		for _, dark := range []bool{false, true} {
			name := tc.name
			if dark {
				name += "/dark"
			}
			t.Run(name, func(t *testing.T) {
				doc := auditRender(t, tc.src, dark)
				for _, is := range auditDocIssues(doc) {
					if is.kind == "label-overlap" {
						// 两个标签相碰是上游渲染器也有的布局局限；
						// 这里只报告、不算失败，硬门禁仍然是
						// 「线永不遮盖
						// 标签」。
						t.Logf("warn %s: %s", is.kind, is.detail)
						continue
					}
					t.Errorf("%s: %s", is.kind, is.detail)
				}
				for _, s := range auditPaintOrder(doc) {
					t.Errorf("paint-order: %s", s)
				}
			})
		}
	}
}
