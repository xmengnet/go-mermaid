package venn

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

func TestParse_Basic(t *testing.T) {
	d := mustParse(t, `venn-beta
title foo bar
set A
set B
union A,B
`)
	if d.Title != "foo bar" {
		t.Errorf("Title = %q, want %q", d.Title, "foo bar")
	}
	if len(d.Subsets) != 3 {
		t.Fatalf("Subsets = %d, want 3", len(d.Subsets))
	}
	want := []struct {
		sets []string
		size float64
	}{
		{[]string{"A"}, 10},
		{[]string{"B"}, 10},
		{[]string{"A", "B"}, 2.5},
	}
	for i, w := range want {
		got := d.Subsets[i]
		if strings.Join(got.Sets, ",") != strings.Join(w.sets, ",") {
			t.Errorf("Subsets[%d].Sets = %v, want %v", i, got.Sets, w.sets)
		}
		if math.Abs(got.Size-w.size) > 1e-9 {
			t.Errorf("Subsets[%d].Size = %v, want %v", i, got.Size, w.size)
		}
		if got.HasLabel {
			t.Errorf("Subsets[%d] unexpectedly has a label", i)
		}
	}
	if got := d.Sets(); strings.Join(got, ",") != "A,B" {
		t.Errorf("Sets() = %v, want [A B]", got)
	}
}

func TestParse_BracketLabels(t *testing.T) {
	d := mustParse(t, `venn-beta
set A["Alpha"]
set B[Beta]
union A,B["AB"]
`)
	if !d.Subsets[0].HasLabel || d.Subsets[0].Label != "Alpha" {
		t.Errorf("Subsets[0] label = %q/%v, want Alpha/true", d.Subsets[0].Label, d.Subsets[0].HasLabel)
	}
	if !d.Subsets[1].HasLabel || d.Subsets[1].Label != "Beta" {
		t.Errorf("Subsets[1] label = %q/%v, want Beta/true", d.Subsets[1].Label, d.Subsets[1].HasLabel)
	}
	if !d.Subsets[2].HasLabel || d.Subsets[2].Label != "AB" {
		t.Errorf("Subsets[2] label = %q/%v, want AB/true", d.Subsets[2].Label, d.Subsets[2].HasLabel)
	}
}

func TestParse_Sizes(t *testing.T) {
	d := mustParse(t, `venn-beta
set A:20
set B["Beta"]:12
union A,B:5
`)
	if d.Subsets[0].Size != 20 {
		t.Errorf("Subsets[0].Size = %v, want 20", d.Subsets[0].Size)
	}
	if d.Subsets[1].Size != 12 || d.Subsets[1].Label != "Beta" {
		t.Errorf("Subsets[1] = %+v, want size 12 label Beta", d.Subsets[1])
	}
	if d.Subsets[2].Size != 5 {
		t.Errorf("Subsets[2].Size = %v, want 5", d.Subsets[2].Size)
	}
}

func TestParse_TextNodes(t *testing.T) {
	d := mustParse(t, `venn-beta
set A
set B
union A,B
  text indented
text A,B shared
text A "alpha node"
text A 42
text A,B node["labelled"]
`)
	if len(d.Texts) != 5 {
		t.Fatalf("Texts = %d, want 5", len(d.Texts))
	}
	// 缩进 text 归属最近一次 set/union（这里是 union A,B）。
	if d.Texts[0].ID != "indented" || strings.Join(d.Texts[0].Sets, ",") != "A,B" {
		t.Errorf("Texts[0] = %+v, want indented in A,B", d.Texts[0])
	}
	if d.Texts[1].ID != "shared" || strings.Join(d.Texts[1].Sets, ",") != "A,B" {
		t.Errorf("Texts[1] = %+v", d.Texts[1])
	}
	if d.Texts[2].ID != "alpha node" {
		t.Errorf("Texts[2].ID = %q, want %q", d.Texts[2].ID, "alpha node")
	}
	if d.Texts[3].ID != "42" {
		t.Errorf("Texts[3].ID = %q, want 42", d.Texts[3].ID)
	}
	if d.Texts[4].ID != "node" || !d.Texts[4].HasLabel || d.Texts[4].Label != "labelled" {
		t.Errorf("Texts[4] = %+v", d.Texts[4])
	}
}

func TestParse_Style(t *testing.T) {
	d := mustParse(t, `venn-beta
set A
set B
union A,B
style A,B fill: #ff0000, color: red
style A stroke: rgb(1, 2, 3)
`)
	if len(d.Styles) != 2 {
		t.Fatalf("Styles = %d, want 2", len(d.Styles))
	}
	st := d.StyleFor([]string{"B", "A"})
	if st["fill"] != "#ff0000" {
		t.Errorf("style fill = %q, want #ff0000", st["fill"])
	}
	if st["color"] != "red" {
		t.Errorf("style color = %q, want red", st["color"])
	}
	if got := d.StyleFor([]string{"A"})["stroke"]; got != "rgb(1, 2, 3)" {
		t.Errorf("style stroke = %q, want rgb(1, 2, 3)", got)
	}
}

func TestParse_Comments(t *testing.T) {
	d := mustParse(t, `%% leading comment
venn-beta
%% a comment line
set A %% trailing comment
set B
union A,B
`)
	if len(d.Subsets) != 3 {
		t.Fatalf("Subsets = %d, want 3", len(d.Subsets))
	}
	if d.Subsets[0].Sets[0] != "A" {
		t.Errorf("Subsets[0].Sets = %v, want [A]", d.Subsets[0].Sets)
	}
}

func TestParse_FrontmatterTitle(t *testing.T) {
	d := mustParse(t, `---
title: From Frontmatter
---
venn-beta
set A
`)
	if d.Title != "From Frontmatter" {
		t.Errorf("Title = %q, want %q", d.Title, "From Frontmatter")
	}
	// 正文 title 覆盖 front-matter。
	d = mustParse(t, `---
title: From Frontmatter
---
venn-beta
title From Body
set A
`)
	if d.Title != "From Body" {
		t.Errorf("Title = %q, want %q", d.Title, "From Body")
	}
}

func TestParse_HeaderCaseInsensitive(t *testing.T) {
	for _, src := range []string{"VENN-BETA\nset A\n", "  venn-beta  \nset A\n", "\n\nvenn-beta\nset A\n"} {
		d := mustParse(t, src)
		if len(d.Sets()) != 1 {
			t.Errorf("Parse(%q) sets = %v, want 1", src, d.Sets())
		}
	}
}

func TestParse_Errors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		line int
		want string
	}{
		{"missing header", "set A\n", 1, "expected venn-beta header"},
		{"empty", "", 0, "expected venn-beta header"},
		{"union single", "venn-beta\nset A\nunion A\n", 3, "union requires multiple identifiers"},
		{"union unknown", "venn-beta\nset A\nunion A,B\n", 3, "unknown set identifier: B"},
		{"bad keyword", "venn-beta\nnope A\n", 2, "unexpected keyword"},
		{"set without id", "venn-beta\nset\n", 2, "set requires an identifier"},
		{"bad size", "venn-beta\nset A:x\n", 2, "expected a number after ':'"},
		{"unterminated label", "venn-beta\nset A[\"x\"\n", 2, "unterminated"},
		{"accTitle unsupported", "venn-beta\naccTitle: hi\n", 2, "unexpected keyword"},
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
			if tc.line > 0 && !strings.HasPrefix(err.Error(), "venn: line ") {
				t.Errorf("Parse(%q) error = %q, want prefix %q", tc.src, err.Error(), "venn: line ")
			}
		})
	}
}

func TestParse_ErrorLineWithFrontmatter(t *testing.T) {
	_, err := Parse("---\ntitle: T\n---\nvenn-beta\nnope A\n")
	if err == nil {
		t.Fatal("Parse succeeded, want error")
	}
	var pe *ParseError
	if !errors.As(err, &pe) {
		t.Fatalf("error = %T, want *ParseError", err)
	}
	if pe.Line != 5 {
		t.Errorf("line = %d, want 5 (front-matter 行数已加回)", pe.Line)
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

func (d *svgDoc) texts() map[string]svgNode {
	out := map[string]svgNode{}
	for _, n := range d.byTag("text") {
		out[strings.TrimSpace(n.text)] = n
	}
	return out
}

// checkInside 断言所有圆与文字锚点都落在 viewBox 内。
func (d *svgDoc) checkInside(t *testing.T) {
	t.Helper()
	eps := 0.01
	for _, c := range d.byTag("circle") {
		cx := atof(t, c.attrs["cx"])
		cy := atof(t, c.attrs["cy"])
		r := atof(t, c.attrs["r"])
		if cx-r < d.minX-eps || cx+r > d.minX+d.w+eps ||
			cy-r < d.minY-eps || cy+r > d.minY+d.h+eps {
			t.Errorf("circle (%.2f,%.2f r=%.2f) 越出 viewBox (%.2f,%.2f %.2fx%.2f)",
				cx, cy, r, d.minX, d.minY, d.w, d.h)
		}
	}
	for _, tx := range d.byTag("text") {
		x := atof(t, tx.attrs["x"])
		y := atof(t, tx.attrs["y"])
		if x < d.minX-eps || x > d.minX+d.w+eps || y < d.minY-eps || y > d.minY+d.h+eps {
			t.Errorf("text %q 锚点 (%.2f,%.2f) 越出 viewBox", tx.text, x, y)
		}
	}
}

func renderOK(t *testing.T, d *Diagram, th render.Theme) *svgDoc {
	t.Helper()
	svg, err := Render(d, th)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	return parseSVG(t, svg)
}

func TestRender_TwoSets(t *testing.T) {
	d := mustParse(t, `venn-beta
title Two Sets
set A["Alpha"]
set B["Beta"]
union A,B["Both"]
`)
	doc := renderOK(t, d, render.DefaultTheme(false))
	if got := len(doc.byTag("circle")); got != 2 {
		t.Fatalf("circles = %d, want 2", got)
	}
	doc.checkInside(t)

	texts := doc.texts()
	for _, want := range []string{"Two Sets", "Alpha", "Beta", "Both"} {
		if _, ok := texts[want]; !ok {
			t.Errorf("缺少文本 %q，实际 %v", want, keys(texts))
		}
	}
	// 交集标签应落在两圆圆心连线的中点附近。
	circles := doc.byTag("circle")
	cx := (atof(t, circles[0].attrs["cx"]) + atof(t, circles[1].attrs["cx"])) / 2
	cy := (atof(t, circles[0].attrs["cy"]) + atof(t, circles[1].attrs["cy"])) / 2
	both := texts["Both"]
	if math.Abs(atof(t, both.attrs["x"])-cx) > 1 || math.Abs(atof(t, both.attrs["y"])-cy) > 12 {
		t.Errorf("交集标签 (%.2f,%.2f) 不在中点 (%.2f,%.2f) 附近",
			atof(t, both.attrs["x"]), atof(t, both.attrs["y"]), cx, cy)
	}
	// 两个圆必须真的重叠。
	r0 := atof(t, circles[0].attrs["r"])
	r1 := atof(t, circles[1].attrs["r"])
	dist := math.Hypot(atof(t, circles[0].attrs["cx"])-atof(t, circles[1].attrs["cx"]),
		atof(t, circles[0].attrs["cy"])-atof(t, circles[1].attrs["cy"]))
	if dist >= r0+r1 {
		t.Errorf("两圆未重叠：dist=%.2f r0+r1=%.2f", dist, r0+r1)
	}
}

func TestRender_ThreeSets(t *testing.T) {
	d := mustParse(t, `venn-beta
set A
set B
set C
union A,B
union A,C
union B,C
union A,B,C["All"]
`)
	doc := renderOK(t, d, render.DefaultTheme(false))
	if got := len(doc.byTag("circle")); got != 3 {
		t.Fatalf("circles = %d, want 3", got)
	}
	doc.checkInside(t)
	if _, ok := doc.texts()["All"]; !ok {
		t.Errorf("缺少三集合交集标签，实际 %v", keys(doc.texts()))
	}
}

func TestRender_SingleSet(t *testing.T) {
	d := mustParse(t, "venn-beta\nset Solo\n")
	doc := renderOK(t, d, render.DefaultTheme(false))
	circles := doc.byTag("circle")
	if len(circles) != 1 {
		t.Fatalf("circles = %d, want 1", len(circles))
	}
	doc.checkInside(t)
	if _, ok := doc.texts()["Solo"]; !ok {
		t.Errorf("缺少集合标签 Solo，实际 %v", keys(doc.texts()))
	}
}

func TestRender_ManySets(t *testing.T) {
	d := mustParse(t, `venn-beta
set A
set B
set C
set D
set E
`)
	doc := renderOK(t, d, render.DefaultTheme(false))
	if got := len(doc.byTag("circle")); got != 5 {
		t.Fatalf("circles = %d, want 5", got)
	}
	doc.checkInside(t)
}

func TestRender_Empty(t *testing.T) {
	d := mustParse(t, "venn-beta\n")
	svg, err := Render(d, render.DefaultTheme(false))
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	doc := parseSVG(t, svg)
	if got := len(doc.byTag("circle")); got != 0 {
		t.Errorf("circles = %d, want 0", got)
	}
	if _, err := Render(nil, render.DefaultTheme(false)); err == nil {
		t.Error("Render(nil) succeeded, want error")
	}
}

func TestRender_TextNodes(t *testing.T) {
	d := mustParse(t, `venn-beta
set A
set B
union A,B
text A,B shared
text A alpha
`)
	doc := renderOK(t, d, render.DefaultTheme(false))
	texts := doc.texts()
	for _, want := range []string{"shared", "alpha"} {
		if _, ok := texts[want]; !ok {
			t.Errorf("缺少 text 节点 %q，实际 %v", want, keys(texts))
		}
	}
	doc.checkInside(t)
}

func TestRender_StyleOverride(t *testing.T) {
	d := mustParse(t, `venn-beta
set A
set B
union A,B["Both"]
style A fill: #123456
style A,B color: #abcdef
`)
	doc := renderOK(t, d, render.DefaultTheme(false))
	var found bool
	for _, c := range doc.byTag("circle") {
		if c.attrs["fill"] == "#123456" {
			found = true
		}
	}
	if !found {
		t.Error("style fill 未作用到圆上")
	}
	if got := doc.texts()["Both"].attrs["fill"]; got != "#abcdef" {
		t.Errorf("交集文字色 = %q, want #abcdef", got)
	}
}

func TestRender_Themes(t *testing.T) {
	src := `venn-beta
title Theme Check
set A["Alpha"]
set B["Beta"]
union A,B["Both"]
text A,B shared
`
	d := mustParse(t, src)
	for _, dark := range []bool{false, true} {
		th := render.DefaultTheme(dark)
		doc := renderOK(t, d, th)
		doc.checkInside(t)
		surface := "#ffffff"
		if dark {
			surface = "#0d1117"
		}
		// 集合标签必须与「圆填充叠在页面底色上」的混色保持足够对比度。
		for i, set := range d.Sets() {
			label := set
			for _, s := range d.Subsets {
				if len(s.Sets) == 1 && s.Sets[0] == set && s.HasLabel {
					label = s.Label
				}
			}
			tx, ok := doc.texts()[label]
			if !ok {
				t.Fatalf("dark=%v 缺少标签 %q", dark, label)
			}
			bg := blend(th.Palette[i%len(th.Palette)], surface, 0.35)
			ratio := contrastRatio(luminanceOf(bg), luminanceOf(tx.attrs["fill"]))
			if ratio < 4.5 {
				t.Errorf("dark=%v 标签 %q 对比度 %.2f < 4.5（文字 %s / 底色 %s）",
					dark, label, ratio, tx.attrs["fill"], bg)
			}
		}
		// 交集与 text 节点用主题文字色，深浅主题下都应可读。
		for _, want := range []string{"Both", "shared"} {
			if got := doc.texts()[want].attrs["fill"]; got != th.NodeText {
				t.Errorf("dark=%v %q 文字色 = %q, want %q", dark, want, got, th.NodeText)
			}
		}
	}
}

func TestRender_Deterministic(t *testing.T) {
	d := mustParse(t, "venn-beta\nset A\nset B\nunion A,B\n")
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

func keys(m map[string]svgNode) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// TestRender_ExampleFile 保证随仓库发布的 examples/venn.mmd 始终可解析、
// 可渲染，并通过几何与白名单检查。
func TestRender_ExampleFile(t *testing.T) {
	data, err := os.ReadFile("../examples/venn.mmd")
	if err != nil {
		t.Fatalf("read example: %v", err)
	}
	d, err := Parse(string(data))
	if err != nil {
		t.Fatalf("Parse(example): %v", err)
	}
	if len(d.Sets()) == 0 {
		t.Fatal("example 没有集合")
	}
	for _, dark := range []bool{false, true} {
		doc := renderOK(t, d, render.DefaultTheme(dark))
		doc.checkInside(t)
		if got := len(doc.byTag("circle")); got != len(d.Sets()) {
			t.Errorf("dark=%v circles = %d, want %d", dark, got, len(d.Sets()))
		}
	}
}
