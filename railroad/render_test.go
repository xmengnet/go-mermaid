package railroad

import (
	"encoding/xml"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/xmengnet/go-mermaid/internal/svgtest"
	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

type svgRect struct {
	x, y, w, h   float64
	class        string
	fill, stroke string
	dash         string
}

type svgCircle struct {
	cx, cy, r float64
	class     string
	fill      string
}

type svgPath struct {
	d     string
	class string
}

type svgText struct {
	x, y, size      float64
	anchor, class   string
	family, content string
	bold            bool
}

type svgInspect struct {
	minX, minY, w, h float64
	rects            []svgRect
	circles          []svgCircle
	paths            []svgPath
	texts            []svgText
}

func atof(t *testing.T, s string) float64 {
	t.Helper()
	if s == "" {
		return 0
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		t.Fatalf("parse number %q: %v", s, err)
	}
	return v
}

func inspectSVG(t *testing.T, svg string) *svgInspect {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(svg))
	out := &svgInspect{}
	curText := -1
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("decode SVG: %v\n%s", err, svg)
		}
		switch e := tok.(type) {
		case xml.StartElement:
			attrs := make(map[string]string, len(e.Attr))
			for _, a := range e.Attr {
				attrs[a.Name.Local] = a.Value
			}
			switch e.Name.Local {
			case "svg":
				f := strings.Fields(attrs["viewBox"])
				if len(f) != 4 {
					t.Fatalf("viewBox = %q", attrs["viewBox"])
				}
				out.minX, out.minY = atof(t, f[0]), atof(t, f[1])
				out.w, out.h = atof(t, f[2]), atof(t, f[3])
			case "rect":
				out.rects = append(out.rects, svgRect{
					x: atof(t, attrs["x"]), y: atof(t, attrs["y"]),
					w: atof(t, attrs["width"]), h: atof(t, attrs["height"]),
					class: attrs["class"], fill: attrs["fill"], stroke: attrs["stroke"],
					dash: attrs["stroke-dasharray"],
				})
			case "circle":
				out.circles = append(out.circles, svgCircle{
					cx: atof(t, attrs["cx"]), cy: atof(t, attrs["cy"]),
					r: atof(t, attrs["r"]), class: attrs["class"], fill: attrs["fill"],
				})
			case "path":
				out.paths = append(out.paths, svgPath{d: attrs["d"], class: attrs["class"]})
			case "text":
				out.texts = append(out.texts, svgText{
					x: atof(t, attrs["x"]), y: atof(t, attrs["y"]),
					size: atof(t, attrs["font-size"]), anchor: attrs["text-anchor"],
					class: attrs["class"], family: attrs["font-family"],
					bold: attrs["font-weight"] != "" && attrs["font-weight"] != "normal",
				})
				curText = len(out.texts) - 1
			}
		case xml.CharData:
			if curText >= 0 {
				out.texts[curText].content += string(e)
			}
		case xml.EndElement:
			if e.Name.Local == "text" {
				curText = -1
			}
		}
	}
	return out
}

// parsePathPoints 从 path 的 d 字符串里取出所有落在路径上的点（M/L 的
// 端点、A 的终点），用于几何校验。
func parsePathPoints(d string) [][2]float64 {
	var pts [][2]float64
	var nums []float64
	var cmd byte
	flush := func() {
		switch cmd {
		case 'M', 'L':
			for k := 0; k+1 < len(nums); k += 2 {
				pts = append(pts, [2]float64{nums[k], nums[k+1]})
			}
		case 'A':
			for k := 0; k+6 < len(nums); k += 7 {
				pts = append(pts, [2]float64{nums[k+5], nums[k+6]})
			}
		}
		nums = nums[:0]
	}
	i := 0
	for i < len(d) {
		c := d[i]
		if c == ' ' || c == ',' {
			i++
			continue
		}
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') {
			flush()
			cmd = c
			i++
			continue
		}
		start := i
		if c == '-' || c == '+' {
			i++
		}
		for i < len(d) && ((d[i] >= '0' && d[i] <= '9') || d[i] == '.') {
			i++
		}
		v, _ := strconv.ParseFloat(d[start:i], 64)
		nums = append(nums, v)
	}
	flush()
	return pts
}

func checkInside(t *testing.T, info *svgInspect) {
	t.Helper()
	const tol = 1.0
	right, bottom := info.minX+info.w, info.minY+info.h
	inside := func(x, y float64) bool {
		return x >= info.minX-tol && x <= right+tol && y >= info.minY-tol && y <= bottom+tol
	}
	for _, r := range info.rects {
		if !inside(r.x, r.y) || !inside(r.x+r.w, r.y+r.h) {
			t.Errorf("rect (%.1f,%.1f %.1fx%.1f) outside viewBox [%.1f..%.1f]x[%.1f..%.1f]",
				r.x, r.y, r.w, r.h, info.minX, right, info.minY, bottom)
		}
	}
	for _, c := range info.circles {
		if !inside(c.cx-c.r, c.cy-c.r) || !inside(c.cx+c.r, c.cy+c.r) {
			t.Errorf("circle (%.1f,%.1f r%.1f) outside viewBox", c.cx, c.cy, c.r)
		}
	}
	for _, p := range info.paths {
		for _, pt := range parsePathPoints(p.d) {
			if !inside(pt[0], pt[1]) {
				t.Errorf("path point (%.1f,%.1f) outside viewBox [%.1f..%.1f]x[%.1f..%.1f]",
					pt[0], pt[1], info.minX, right, info.minY, bottom)
			}
		}
	}
	for _, tx := range info.texts {
		st := text.Style{Family: tx.family, Size: tx.size, Bold: tx.bold}
		w := text.Measure(tx.content, st)
		left, r := tx.x-w/2, tx.x+w/2
		switch tx.anchor {
		case "start":
			left, r = tx.x, tx.x+w
		case "end":
			left, r = tx.x-w, tx.x
		}
		top, bot := tx.y-tx.size*0.8, tx.y+tx.size*0.3
		if left < info.minX-tol || r > right+tol || top < info.minY-tol || bot > bottom+tol {
			t.Errorf("text %q at (%.1f,%.1f) bounds [%.1f..%.1f]x[%.1f..%.1f] outside viewBox",
				tx.content, tx.x, tx.y, left, r, top, bot)
		}
	}
}

func mustRender(t *testing.T, d *Diagram, th render.Theme) (string, *svgInspect) {
	t.Helper()
	svg, err := Render(d, th)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("svgtest.Parse: %v\n%s", err, svg)
	}
	info := inspectSVG(t, svg)
	checkInside(t, info)
	return svg, info
}

func hasClass(class, want string) bool {
	for _, f := range strings.Fields(class) {
		if f == want {
			return true
		}
	}
	return false
}

func rectsWithClass(info *svgInspect, class string) []svgRect {
	var out []svgRect
	for _, r := range info.rects {
		if hasClass(r.class, class) {
			out = append(out, r)
		}
	}
	return out
}

func circlesWithClass(info *svgInspect, class string) []svgCircle {
	var out []svgCircle
	for _, c := range info.circles {
		if hasClass(c.class, class) {
			out = append(out, c)
		}
	}
	return out
}

func pathsWithClass(info *svgInspect, class string) []svgPath {
	var out []svgPath
	for _, p := range info.paths {
		if hasClass(p.class, class) {
			out = append(out, p)
		}
	}
	return out
}

func textsWithClass(info *svgInspect, class string) []svgText {
	var out []svgText
	for _, tx := range info.texts {
		if hasClass(tx.class, class) {
			out = append(out, tx)
		}
	}
	return out
}

func near(a, b float64) bool { return math.Abs(a-b) < 0.6 }

func TestRender_TerminalRule(t *testing.T) {
	d := mustParse(t, `railroad-beta
rule = terminal("hello") ;`)
	_, info := mustRender(t, d, render.DefaultTheme(false))

	rects := rectsWithClass(info, "railroad-terminal")
	if len(rects) != 1 {
		t.Fatalf("terminal rects = %d", len(rects))
	}
	if starts := circlesWithClass(info, "railroad-start"); len(starts) != 1 {
		t.Errorf("start markers = %d", len(starts))
	}
	if ends := circlesWithClass(info, "railroad-end"); len(ends) != 1 {
		t.Errorf("end markers = %d", len(ends))
	}
	lines := pathsWithClass(info, "railroad-line")
	if len(lines) != 2 {
		t.Fatalf("line paths = %d, want 2", len(lines))
	}
	if labels := textsWithClass(info, "railroad-terminal-label"); len(labels) != 1 || labels[0].content != "hello" {
		t.Errorf("terminal labels = %+v", labels)
	}
	if names := textsWithClass(info, "railroad-rule-name"); len(names) != 1 || names[0].content != "rule =" {
		t.Errorf("rule names = %+v", names)
	}

	// 轨道线连续性：起点圆 -> 线 -> 方框 -> 线 -> 终点圆，全部落在同一中心线。
	box := rects[0]
	base := box.y + box.h/2
	start := circlesWithClass(info, "railroad-start")[0]
	end := circlesWithClass(info, "railroad-end")[0]
	if !near(start.cy, base) || !near(end.cy, base) {
		t.Errorf("markers not on center line: start.cy=%.2f end.cy=%.2f base=%.2f", start.cy, end.cy, base)
	}
	first := parsePathPoints(lines[0].d)
	second := parsePathPoints(lines[1].d)
	if len(first) < 2 || len(second) < 2 {
		t.Fatalf("line points: %d, %d", len(first), len(second))
	}
	if !near(first[0][0], start.cx+start.r) || !near(first[len(first)-1][0], box.x) {
		t.Errorf("start line %v does not bridge marker(%.1f) to box(%.1f)", first, start.cx+start.r, box.x)
	}
	if !near(second[0][0], box.x+box.w) || !near(second[len(second)-1][0], end.cx-end.r) {
		t.Errorf("end line %v does not bridge box(%.1f) to marker(%.1f)", second, box.x+box.w, end.cx-end.r)
	}
}

func TestRender_Sequence(t *testing.T) {
	d := mustParse(t, `railroad-beta
rule = sequence(terminal("a"), terminal("b")) ;`)
	_, info := mustRender(t, d, render.DefaultTheme(false))
	rects := rectsWithClass(info, "railroad-terminal")
	if len(rects) != 2 {
		t.Fatalf("terminal rects = %d", len(rects))
	}
	// 1 条元素间连接线 + 规则起止 2 条。
	lines := pathsWithClass(info, "railroad-line")
	if len(lines) != 3 {
		t.Fatalf("line paths = %d, want 3", len(lines))
	}
	// 两个方框在同一中心线上，连接线把右框左沿接到左框右沿。
	base := rects[0].y + rects[0].h/2
	if !near(rects[1].y+rects[1].h/2, base) {
		t.Errorf("boxes not aligned: %.2f vs %.2f", rects[1].y+rects[1].h/2, base)
	}
	// 连接线（第 3 条）从 box0 右沿连到 box1 左沿，且落在中心线上。
	conn := parsePathPoints(lines[2].d)
	if len(conn) < 2 {
		t.Fatalf("connector points = %d", len(conn))
	}
	if !near(conn[0][0], rects[0].x+rects[0].w) || !near(conn[len(conn)-1][0], rects[1].x) {
		t.Errorf("connector %v does not bridge box0(%.1f) to box1(%.1f)",
			conn, rects[0].x+rects[0].w, rects[1].x)
	}
	if !near(conn[0][1], base) || !near(conn[len(conn)-1][1], base) {
		t.Errorf("connector not on center line: %v base=%.2f", conn, base)
	}
}

func TestRender_Choice(t *testing.T) {
	d := mustParse(t, `railroad-beta
rule = choice(terminal("a"), terminal("b")) ;`)
	_, info := mustRender(t, d, render.DefaultTheme(false))
	if rects := rectsWithClass(info, "railroad-terminal"); len(rects) != 2 {
		t.Fatalf("terminal rects = %d", len(rects))
	}
	// 每个备选左右各一条分叉/汇合曲线 + 规则起止 2 条。
	lines := pathsWithClass(info, "railroad-line")
	if len(lines) != 6 {
		t.Errorf("line paths = %d, want 6", len(lines))
	}
	arcs := 0
	for _, p := range lines {
		if strings.Contains(p.d, "A") {
			arcs++
		}
	}
	if arcs < 4 {
		t.Errorf("arc paths = %d, want >= 4", arcs)
	}
}

func TestRender_Optional(t *testing.T) {
	d := mustParse(t, `railroad-beta
rule = optional(terminal("a")) ;`)
	_, info := mustRender(t, d, render.DefaultTheme(false))
	if rects := rectsWithClass(info, "railroad-terminal"); len(rects) != 1 {
		t.Fatalf("terminal rects = %d", len(rects))
	}
	// 2 条直连 + 1 条旁路 + 规则起止 2 条。
	if lines := pathsWithClass(info, "railroad-line"); len(lines) != 5 {
		t.Errorf("line paths = %d, want 5", len(lines))
	}
}

func TestRender_Repetition(t *testing.T) {
	zero := mustParse(t, `railroad-beta
rule = zeroOrMore(terminal("a")) ;`)
	_, info := mustRender(t, zero, render.DefaultTheme(false))
	// 2 条直连 + 1 条回环 + 1 条旁路 + 规则起止 2 条。
	if lines := pathsWithClass(info, "railroad-line"); len(lines) != 6 {
		t.Errorf("zeroOrMore line paths = %d, want 6", len(lines))
	}

	one := mustParse(t, `railroad-beta
rule = oneOrMore(terminal("a")) ;`)
	_, info = mustRender(t, one, render.DefaultTheme(false))
	// 无旁路：2 条直连 + 1 条回环 + 规则起止 2 条。
	if lines := pathsWithClass(info, "railroad-line"); len(lines) != 5 {
		t.Errorf("oneOrMore line paths = %d, want 5", len(lines))
	}
}

func TestRender_Special(t *testing.T) {
	d := mustParse(t, `railroad-beta
rule = special("any character") ;`)
	_, info := mustRender(t, d, render.DefaultTheme(false))
	specials := rectsWithClass(info, "railroad-special")
	if len(specials) != 1 {
		t.Fatalf("special rects = %d", len(specials))
	}
	if specials[0].dash == "" {
		t.Errorf("special rect should be dashed")
	}
	labels := textsWithClass(info, "railroad-special-label")
	if len(labels) != 1 || labels[0].content != "? any character ?" {
		t.Errorf("special labels = %+v", labels)
	}
}

func TestRender_AllSyntaxes(t *testing.T) {
	sources := map[string]string{
		"railroad": `railroad-beta
rule = sequence(terminal("a"), choice(terminal("b"), terminal("c"))) ;`,
		"abnf": `railroad-abnf-beta
rule = "a" ( "b" / "c" ) *"d" ;`,
		"ebnf": `railroad-ebnf-beta
rule = "a" ( "b" | "c" ) { "d" } ;`,
		"peg": `railroad-peg-beta
rule <- "a" ("b" / "c") "d"* ;`,
	}
	for name, src := range sources {
		t.Run(name, func(t *testing.T) {
			d := mustParse(t, src)
			for _, dark := range []bool{false, true} {
				_, info := mustRender(t, d, render.DefaultTheme(dark))
				if len(info.rects) == 0 {
					t.Errorf("dark=%v: no rects", dark)
				}
				if len(pathsWithClass(info, "railroad-line")) == 0 {
					t.Errorf("dark=%v: no track lines", dark)
				}
			}
		})
	}
}

func TestRender_MultipleRules(t *testing.T) {
	d := mustParse(t, `railroad-beta
a = terminal("x") ;
b = choice(terminal("y"), terminal("z")) ;
c = zeroOrMore(nonterminal("a")) ;`)
	_, info := mustRender(t, d, render.DefaultTheme(false))
	if names := textsWithClass(info, "railroad-rule-name"); len(names) != 3 {
		t.Errorf("rule names = %d, want 3", len(names))
	}
	if starts := circlesWithClass(info, "railroad-start"); len(starts) != 3 {
		t.Errorf("start markers = %d, want 3", len(starts))
	}
}

func TestRender_UsesThemeColors(t *testing.T) {
	d := mustParse(t, `railroad-beta
rule = nonterminal("expr") ;`)
	th := render.DefaultTheme(true)
	th.NodeFill = "#111111"
	th.NodeStroke = "#222222"
	th.NodeText = "#333333"
	th.LineStroke = "#444444"
	svg, _ := mustRender(t, d, th)
	for _, want := range []string{`fill="#111111"`, `stroke="#222222"`, `fill="#333333"`, `stroke="#444444"`} {
		if !strings.Contains(svg, want) {
			t.Errorf("SVG missing theme color %s:\n%s", want, svg)
		}
	}
}

func TestRender_EscapesMarkup(t *testing.T) {
	d := mustParse(t, `railroad-beta
rule = terminal("<script>alert(1)</script>") ;`)
	svg, _ := mustRender(t, d, render.DefaultTheme(false))
	lower := strings.ToLower(svg)
	for _, bad := range []string{"<script", "foreignobject", "<style", "<filter", "<marker", "<clippath", "<use"} {
		if strings.Contains(lower, bad) {
			t.Errorf("SVG contains forbidden markup %q", bad)
		}
	}
	if !strings.Contains(svg, "&lt;script&gt;") {
		t.Errorf("label should be XML-escaped:\n%s", svg)
	}
}

func TestRender_EmptyAndTitleOnly(t *testing.T) {
	svg, err := Render(mustParse(t, "railroad-beta\n"), render.DefaultTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("svgtest.Parse(empty): %v\n%s", err, svg)
	}

	d := mustParse(t, "railroad-beta\ntitle \"Only a title\"\n")
	_, info := mustRender(t, d, render.DefaultTheme(false))
	titles := textsWithClass(info, "railroad-title")
	if len(titles) != 1 || titles[0].content != "Only a title" {
		t.Errorf("titles = %+v", titles)
	}
}

func TestRender_NilDiagram(t *testing.T) {
	if _, err := Render(nil, render.DefaultTheme(false)); err == nil {
		t.Fatal("expected an error for nil diagram")
	}
}

func TestRender_LongLabelsStayInsideViewBox(t *testing.T) {
	d := mustParse(t, `railroad-beta
rule = sequence(
  terminal("a very long terminal label that keeps going"),
  nonterminal("another_extremely_long_nonterminal_name"),
  choice(terminal("x"), terminal("y"))
) ;`)
	for _, dark := range []bool{false, true} {
		_, info := mustRender(t, d, render.DefaultTheme(dark))
		if len(rectsWithClass(info, "railroad-terminal")) != 3 {
			t.Errorf("dark=%v: terminal rects = %d", dark, len(rectsWithClass(info, "railroad-terminal")))
		}
	}
}

func TestRender_ExampleFile(t *testing.T) {
	src, err := os.ReadFile("../examples/railroad.mmd")
	if err != nil {
		t.Fatalf("read example: %v", err)
	}
	d, err := Parse(string(src))
	if err != nil {
		t.Fatalf("Parse example: %v", err)
	}
	if len(d.Rules) == 0 {
		t.Fatal("example has no rules")
	}
	for _, dark := range []bool{false, true} {
		_, info := mustRender(t, d, render.DefaultTheme(dark))
		if len(pathsWithClass(info, "railroad-line")) == 0 {
			t.Errorf("dark=%v: no track lines", dark)
		}
	}
}
