package ishikawa

import (
	"encoding/xml"
	"errors"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/xmengnet/go-mermaid/internal/svgtest"
	"github.com/xmengnet/go-mermaid/render"
)

// ---------- 解析测试 ----------

func mustParse(t *testing.T, src string) *Diagram {
	t.Helper()
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse(%q): %v", src, err)
	}
	return d
}

func TestParse_BasicHierarchy(t *testing.T) {
	d := mustParse(t, `ishikawa-beta
    Blurry Photo
        Process
            Out of focus
        User
            Shaky hands
`)
	if d.Root == nil {
		t.Fatal("Root = nil")
	}
	if d.Root.Text != "Blurry Photo" {
		t.Errorf("Root.Text = %q, want %q", d.Root.Text, "Blurry Photo")
	}
	if len(d.Root.Children) != 2 {
		t.Fatalf("children = %d, want 2", len(d.Root.Children))
	}
	if d.Root.Children[0].Text != "Process" || d.Root.Children[1].Text != "User" {
		t.Errorf("children = %q, %q", d.Root.Children[0].Text, d.Root.Children[1].Text)
	}
	if got := d.Root.Children[0].Children[0].Text; got != "Out of focus" {
		t.Errorf("Process child = %q, want Out of focus", got)
	}
	if got := d.Root.Children[1].Children[0].Text; got != "Shaky hands" {
		t.Errorf("User child = %q, want Shaky hands", got)
	}
	// 上游把鱼头文字同时设为图表标题。
	if d.Title != "Blurry Photo" {
		t.Errorf("Title = %q, want Blurry Photo", d.Title)
	}
}

func TestParse_UnindentedRoot(t *testing.T) {
	d := mustParse(t, `ishikawa-beta
Problem
Cause A
  Subcause A1
Cause B
`)
	if d.Root.Text != "Problem" {
		t.Errorf("Root.Text = %q", d.Root.Text)
	}
	if len(d.Root.Children) != 2 {
		t.Fatalf("children = %d, want 2", len(d.Root.Children))
	}
	if got := d.Root.Children[0].Children[0].Text; got != "Subcause A1" {
		t.Errorf("Cause A child = %q", got)
	}
}

func TestParse_EffectIndentedMoreThanCauses(t *testing.T) {
	d := mustParse(t, `ishikawa-beta
    Problem
Cause A
  Subcause A1
Cause B
`)
	if d.Root.Text != "Problem" {
		t.Errorf("Root.Text = %q", d.Root.Text)
	}
	if len(d.Root.Children) != 2 {
		t.Fatalf("children = %d, want 2", len(d.Root.Children))
	}
	if got := d.Root.Children[0].Children[0].Text; got != "Subcause A1" {
		t.Errorf("Cause A child = %q", got)
	}
}

func TestParse_DeepNesting(t *testing.T) {
	d := mustParse(t, `ishikawa
Root
  A
    A1
      A1a
  B
`)
	if len(d.Root.Children) != 2 {
		t.Fatalf("children = %d, want 2", len(d.Root.Children))
	}
	a := d.Root.Children[0]
	if a.Text != "A" || len(a.Children) != 1 || a.Children[0].Text != "A1" {
		t.Fatalf("A 子树 = %+v", a)
	}
	if got := a.Children[0].Children[0].Text; got != "A1a" {
		t.Errorf("A1 child = %q, want A1a", got)
	}
}

func TestParse_Comments(t *testing.T) {
	d := mustParse(t, `%% leading comment
ishikawa-beta
%% another comment
Root
  %% comment inside
  Cause
`)
	if d.Root.Text != "Root" {
		t.Errorf("Root.Text = %q", d.Root.Text)
	}
	if len(d.Root.Children) != 1 || d.Root.Children[0].Text != "Cause" {
		t.Errorf("children = %+v", d.Root.Children)
	}
}

func TestParse_HeaderVariants(t *testing.T) {
	for _, src := range []string{
		"ishikawa\nRoot\n",
		"ISHIKAWA-BETA\nRoot\n",
		"  ishikawa  \nRoot\n",
		"\n\nishikawa-beta\nRoot\n",
	} {
		d := mustParse(t, src)
		if d.Root == nil || d.Root.Text != "Root" {
			t.Errorf("Parse(%q) root = %+v", src, d.Root)
		}
	}
}

func TestParse_HeaderWithInlineRoot(t *testing.T) {
	d := mustParse(t, "ishikawa-beta Root\n  Cause\n")
	if d.Root == nil || d.Root.Text != "Root" {
		t.Fatalf("root = %+v", d.Root)
	}
	if len(d.Root.Children) != 1 || d.Root.Children[0].Text != "Cause" {
		t.Errorf("children = %+v", d.Root.Children)
	}
}

func TestParse_FrontmatterTitle(t *testing.T) {
	d := mustParse(t, `---
title: Fishbone
---
ishikawa-beta
Root
`)
	if d.Title != "Fishbone" {
		t.Errorf("Title = %q, want Fishbone", d.Title)
	}
}

func TestParse_Empty(t *testing.T) {
	d := mustParse(t, "ishikawa-beta\n")
	if d.Root != nil {
		t.Errorf("Root = %+v, want nil", d.Root)
	}
	if d.Causes() != nil {
		t.Errorf("Causes() = %v, want nil", d.Causes())
	}
}

func TestParse_Errors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		line int
		want string
	}{
		{"missing header", "Root\n  Cause\n", 1, "expected ishikawa header"},
		{"empty", "", 0, "expected ishikawa header"},
		{"wrong header", "flowchart TD\n", 1, "expected ishikawa header"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(tc.src)
			if err == nil {
				t.Fatalf("Parse(%q) succeeded, want error", tc.src)
			}
			var pe *ParseError
			if !errors.As(err, &pe) {
				t.Fatalf("Parse(%q) error = %T (%v), want *ParseError", tc.src, err, err)
			}
			if pe.Line != tc.line {
				t.Errorf("Parse(%q) line = %d, want %d", tc.src, pe.Line, tc.line)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Parse(%q) error = %q, want substring %q", tc.src, err.Error(), tc.want)
			}
		})
	}
}

func TestParse_ErrorLineWithFrontmatter(t *testing.T) {
	_, err := Parse("---\ntitle: T\n---\nnot-ishikawa\n")
	if err == nil {
		t.Fatal("Parse succeeded, want error")
	}
	var pe *ParseError
	if !errors.As(err, &pe) {
		t.Fatalf("error = %T, want *ParseError", err)
	}
	if pe.Line != 4 {
		t.Errorf("line = %d, want 4", pe.Line)
	}
}

// ---------- 渲染测试 ----------

type svgNode struct {
	tag   string
	attrs map[string]string
	text  string
}

type svgDoc struct {
	minX, minY, w, h float64
	nodes            []svgNode
}

func parseSVG(t *testing.T, s string) *svgDoc {
	t.Helper()
	if _, err := svgtest.Parse([]byte(s)); err != nil {
		t.Fatalf("svgtest.Parse: %v\n%s", err, s)
	}
	dec := xml.NewDecoder(strings.NewReader(s))
	out := &svgDoc{}
	var stack []*svgNode
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("decode SVG: %v", err)
		}
		switch e := tok.(type) {
		case xml.StartElement:
			n := &svgNode{tag: e.Name.Local, attrs: map[string]string{}}
			for _, a := range e.Attr {
				n.attrs[a.Name.Local] = a.Value
			}
			if e.Name.Local == "svg" {
				f := strings.Fields(n.attrs["viewBox"])
				if len(f) != 4 {
					t.Fatalf("viewBox = %q", n.attrs["viewBox"])
				}
				out.minX = atof(t, f[0])
				out.minY = atof(t, f[1])
				out.w = atof(t, f[2])
				out.h = atof(t, f[3])
			}
			out.nodes = append(out.nodes, *n)
			stack = append(stack, &out.nodes[len(out.nodes)-1])
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].text += string(e)
			}
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	return out
}

func atof(t *testing.T, s string) float64 {
	t.Helper()
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		t.Fatalf("parse number %q: %v", s, err)
	}
	return v
}

func (d *svgDoc) byTag(tag string) []svgNode {
	var out []svgNode
	for _, n := range d.nodes {
		if n.tag == tag {
			out = append(out, n)
		}
	}
	return out
}

func (d *svgDoc) textSet() map[string]bool {
	out := map[string]bool{}
	for _, n := range d.byTag("text") {
		out[strings.TrimSpace(n.text)] = true
	}
	return out
}

func (d *svgDoc) inside(x, y float64) bool {
	const eps = 0.01
	return x >= d.minX-eps && x <= d.minX+d.w+eps && y >= d.minY-eps && y <= d.minY+d.h+eps
}

// checkInside 断言所有几何都落在 viewBox 内。
func (d *svgDoc) checkInside(t *testing.T) {
	t.Helper()
	for _, n := range d.nodes {
		switch n.tag {
		case "polyline", "polygon":
			nums := numbers(t, n.attrs["points"])
			for i := 0; i+1 < len(nums); i += 2 {
				if !d.inside(nums[i], nums[i+1]) {
					t.Errorf("<%s> 点 (%.2f,%.2f) 越出 viewBox", n.tag, nums[i], nums[i+1])
				}
			}
		case "rect":
			x, y := atof(t, n.attrs["x"]), atof(t, n.attrs["y"])
			w, h := atof(t, n.attrs["width"]), atof(t, n.attrs["height"])
			if !d.inside(x, y) || !d.inside(x+w, y+h) {
				t.Errorf("rect (%.2f,%.2f %.2fx%.2f) 越出 viewBox", x, y, w, h)
			}
		case "text":
			if !d.inside(atof(t, n.attrs["x"]), atof(t, n.attrs["y"])) {
				t.Errorf("text %q 锚点越出 viewBox", n.text)
			}
		case "path":
			for _, p := range pathPoints(t, n.attrs["d"]) {
				if !d.inside(p[0], p[1]) {
					t.Errorf("path 点 (%.2f,%.2f) 越出 viewBox", p[0], p[1])
				}
			}
		}
	}
}

// pathPoints 抽取 path 的「在曲线上」的点（M/L 的端点、Q/C 的终点），
// 跳过控制点——控制点可以落在包围盒之外，曲线本身不会。
func pathPoints(t *testing.T, d string) [][2]float64 {
	t.Helper()
	var out [][2]float64
	var cmd byte
	var nums []float64
	flush := func() {
		switch cmd {
		case 'M', 'L', 'T':
			for i := 0; i+1 < len(nums); i += 2 {
				out = append(out, [2]float64{nums[i], nums[i+1]})
			}
		case 'Q':
			for i := 0; i+3 < len(nums); i += 4 {
				out = append(out, [2]float64{nums[i+2], nums[i+3]})
			}
		case 'C':
			for i := 0; i+5 < len(nums); i += 6 {
				out = append(out, [2]float64{nums[i+4], nums[i+5]})
			}
		}
		nums = nums[:0]
	}
	cur := strings.Builder{}
	flushNum := func() {
		if cur.Len() == 0 {
			return
		}
		v, err := strconv.ParseFloat(cur.String(), 64)
		if err == nil {
			nums = append(nums, v)
		}
		cur.Reset()
	}
	for _, r := range d {
		switch {
		case r >= '0' && r <= '9' || r == '.' || r == '-' || r == '+':
			cur.WriteRune(r)
		case r == ' ' || r == ',':
			flushNum()
		default:
			flushNum()
			flush()
			cmd = byte(r)
		}
	}
	flushNum()
	flush()
	return out
}

// numbers 抽取属性里的全部数值（用于粗略的几何检查）。
func numbers(t *testing.T, s string) []float64 {
	t.Helper()
	var out []float64
	cur := strings.Builder{}
	flush := func() {
		if cur.Len() == 0 {
			return
		}
		v, err := strconv.ParseFloat(cur.String(), 64)
		if err == nil {
			out = append(out, v)
		}
		cur.Reset()
	}
	for _, r := range s {
		if r >= '0' && r <= '9' || r == '.' || r == '-' || r == '+' {
			cur.WriteRune(r)
			continue
		}
		flush()
	}
	flush()
	return out
}

func renderOK(t *testing.T, d *Diagram, th render.Theme) *svgDoc {
	t.Helper()
	svg, err := Render(d, th)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	return parseSVG(t, svg)
}

func TestRender_Basic(t *testing.T) {
	d := mustParse(t, `ishikawa-beta
Blurry Photo
  Process
    Out of focus
  User
    Shaky hands
`)
	doc := renderOK(t, d, render.DefaultTheme(false))
	doc.checkInside(t)

	texts := doc.textSet()
	for _, want := range []string{"Blurry Photo", "Process", "User", "Out of focus", "Shaky hands"} {
		if !texts[want] {
			t.Errorf("缺少文本 %q", want)
		}
	}
	// 鱼头是一个 path，主骨与分支是 polyline。
	if got := len(doc.byTag("path")); got != 1 {
		t.Errorf("path = %d, want 1（鱼头）", got)
	}
	// 主骨 + 2 条分支 + 2 条子骨 = 5 条折线。
	if got := len(doc.byTag("polyline")); got != 5 {
		t.Errorf("polyline = %d, want 5", got)
	}
	// 每个箭头是一个 polygon：主骨 1 + 分支 2 + 子骨 2 = 5。
	if got := len(doc.byTag("polygon")); got != 5 {
		t.Errorf("polygon = %d, want 5", got)
	}
	// 顶层原因各有一个标签框。
	if got := len(doc.byTag("rect")); got != 2 {
		t.Errorf("rect = %d, want 2", got)
	}
}

func TestRender_SpineIsHorizontal(t *testing.T) {
	d := mustParse(t, "ishikawa-beta\nRoot\n  A\n  B\n")
	doc := renderOK(t, d, render.DefaultTheme(false))
	var spine *svgNode
	longest := 0.0
	for i, n := range doc.byTag("polyline") {
		nums := numbers(t, n.attrs["points"])
		if len(nums) != 4 {
			continue
		}
		if math.Abs(nums[1]-nums[3]) < 1e-6 {
			w := math.Abs(nums[2] - nums[0])
			if w > longest {
				longest = w
				spine = &doc.byTag("polyline")[i]
			}
		}
	}
	if spine == nil {
		t.Fatal("找不到水平主骨")
	}
	nums := numbers(t, spine.attrs["points"])
	// 主骨右端应落在鱼头起点 x=0。
	if math.Abs(math.Max(nums[0], nums[2])) > 0.01 {
		t.Errorf("主骨右端 = %.2f, want 0", math.Max(nums[0], nums[2]))
	}
}

func TestRender_AlternatingSides(t *testing.T) {
	d := mustParse(t, `ishikawa-beta
Root
  A
  B
  C
  D
`)
	doc := renderOK(t, d, render.DefaultTheme(false))
	doc.checkInside(t)
	// 4 个原因 → 2 上 2 下，标签框应分布在主骨上下两侧。
	rects := doc.byTag("rect")
	if len(rects) != 4 {
		t.Fatalf("rect = %d, want 4", len(rects))
	}
	var above, below int
	// 主骨 Y 取最长水平折线的 Y。
	spineY := 0.0
	longest := 0.0
	for _, n := range doc.byTag("polyline") {
		nums := numbers(t, n.attrs["points"])
		if len(nums) == 4 && math.Abs(nums[1]-nums[3]) < 1e-6 {
			if w := math.Abs(nums[2] - nums[0]); w > longest {
				longest = w
				spineY = nums[1]
			}
		}
	}
	for _, r := range rects {
		cy := atof(t, r.attrs["y"]) + atof(t, r.attrs["height"])/2
		if cy < spineY {
			above++
		} else {
			below++
		}
	}
	if above != 2 || below != 2 {
		t.Errorf("上下分支 = %d/%d, want 2/2", above, below)
	}
}

func TestRender_MultilineLabels(t *testing.T) {
	d := mustParse(t, "ishikawa-beta\nRoot<br/>Two\n  Cause\n")
	doc := renderOK(t, d, render.DefaultTheme(false))
	texts := doc.textSet()
	if !texts["Root"] || !texts["Two"] {
		t.Errorf("多行鱼头未拆分：%v", texts)
	}
}

func TestRender_Empty(t *testing.T) {
	d := mustParse(t, "ishikawa-beta\n")
	svg, err := Render(d, render.DefaultTheme(false))
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	doc := parseSVG(t, svg)
	if got := len(doc.byTag("path")); got != 0 {
		t.Errorf("path = %d, want 0", got)
	}
	if _, err := Render(nil, render.DefaultTheme(false)); err == nil {
		t.Error("Render(nil) succeeded, want error")
	}
}

func TestRender_Themes(t *testing.T) {
	d := mustParse(t, `ishikawa-beta
Blurry Photo
  Process
    Out of focus
  User
    Shaky hands
`)
	for _, dark := range []bool{false, true} {
		th := render.DefaultTheme(dark)
		doc := renderOK(t, d, th)
		doc.checkInside(t)
		for _, n := range doc.byTag("text") {
			if got := n.attrs["fill"]; got != th.NodeText {
				t.Errorf("dark=%v 文字 %q 颜色 = %q, want %q", dark, n.text, got, th.NodeText)
			}
		}
		for _, n := range doc.byTag("polyline") {
			if got := n.attrs["stroke"]; got != th.LineStroke {
				t.Errorf("dark=%v 折线颜色 = %q, want %q", dark, got, th.LineStroke)
			}
		}
		for _, n := range doc.byTag("rect") {
			if got := n.attrs["fill"]; got != th.NodeFill {
				t.Errorf("dark=%v 标签框填充 = %q, want %q", dark, got, th.NodeFill)
			}
		}
	}
}

func TestRender_Deterministic(t *testing.T) {
	d := mustParse(t, "ishikawa-beta\nRoot\n  A\n    A1\n  B\n")
	th := render.DefaultTheme(false)
	a, err := Render(d, th)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Render(d, th)
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Error("两次渲染结果不一致")
	}
}

func TestWrapText(t *testing.T) {
	if got := wrapText("short", 15); got != "short" {
		t.Errorf("wrapText(short) = %q", got)
	}
	got := wrapText("Moved during exposure", 15)
	if !strings.Contains(got, "\n") {
		t.Errorf("wrapText 未折行：%q", got)
	}
	for _, line := range strings.Split(got, "\n") {
		if len([]rune(line)) > 15 {
			t.Errorf("行 %q 超过 15 字符", line)
		}
	}
}

func TestSplitLines(t *testing.T) {
	got := splitLines("a<br>b<br/>c<br />d\ne")
	want := []string{"a", "b", "c", "d", "e"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("splitLines = %v, want %v", got, want)
	}
}

// TestRender_ExampleFile 保证随仓库发布的 examples/ishikawa.mmd 始终可解析、
// 可渲染，并通过几何与白名单检查。
func TestRender_ExampleFile(t *testing.T) {
	data, err := os.ReadFile("../examples/ishikawa.mmd")
	if err != nil {
		t.Fatalf("read example: %v", err)
	}
	d, err := Parse(string(data))
	if err != nil {
		t.Fatalf("Parse(example): %v", err)
	}
	if d.Root == nil || len(d.Causes()) == 0 {
		t.Fatal("example 没有原因分支")
	}
	for _, dark := range []bool{false, true} {
		doc := renderOK(t, d, render.DefaultTheme(dark))
		doc.checkInside(t)
		if got := len(doc.byTag("rect")); got != len(d.Causes()) {
			t.Errorf("dark=%v rect = %d, want %d", dark, got, len(d.Causes()))
		}
	}
}
