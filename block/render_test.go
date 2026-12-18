package block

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
)

type svgRect struct {
	x, y, w, h float64
	class      string
	fill       string
	stroke     string
	colorID    string
}

type svgText struct {
	x, y    float64
	content string
	fill    string
	class   string
}

type svgDoc struct {
	minX, minY, w, h float64
	rects            []svgRect
	texts            []svgText
	polygons         int
	circles          int
	polylines        int
	paths            int
}

func atof(t *testing.T, s string) float64 {
	t.Helper()
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		t.Fatalf("parse number %q: %v", s, err)
	}
	return v
}

// inspect 把 SVG 解析成便于断言的几何结构。
func inspect(t *testing.T, svg string) *svgDoc {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(svg))
	out := &svgDoc{}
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
					colorID: attrs["data-color-id"],
				})
			case "text":
				out.texts = append(out.texts, svgText{
					x: atof(t, attrs["x"]), y: atof(t, attrs["y"]),
					fill: attrs["fill"], class: attrs["class"],
				})
				curText = len(out.texts) - 1
			case "polygon":
				out.polygons++
			case "circle":
				out.circles++
			case "polyline":
				out.polylines++
			case "path":
				out.paths++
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

// renderSrc 解析并渲染一份源码，同时校验 SVG 白名单。
func renderSrc(t *testing.T, src string, dark bool) (*svgDoc, string) {
	t.Helper()
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	svg, err := Render(d, render.DefaultTheme(dark))
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("svgtest.Parse: %v\n%s", err, svg)
	}
	return inspect(t, svg), svg
}

// leaves 返回所有叶子块矩形（class="block-node"）。
func (d *svgDoc) leaves() []svgRect {
	var out []svgRect
	for _, r := range d.rects {
		if r.class == "block-node" {
			out = append(out, r)
		}
	}
	return out
}

// composites 返回所有复合块矩形（class="block-composite"）。
func (d *svgDoc) composites() []svgRect {
	var out []svgRect
	for _, r := range d.rects {
		if r.class == "block-composite" {
			out = append(out, r)
		}
	}
	return out
}

var renderCases = []struct {
	name string
	src  string
}{
	{"simple", "block\n  a\n  b\n"},
	{"columns", "block\n  columns 2\n  a\n  b\n  c\n  d\n"},
	{"nested", "block\n  block:g\n    a\n    b\n  end\n  c\n"},
	{"space", "block\n  columns 3\n  space\n  mid\n  space\n"},
	{"edges", "block\n  a --> b\n  b -- \"x\" --> c\n"},
	{"shapes", "block\n  a((\"c\"))\n  b{\"d\"}\n  c([\"s\"])\n  d[(\"cyl\")]\n  e{{\"h\"}}\n  f[//\"lr\"/]\n"},
	{"classdef", "block\n  classDef hot fill:#f00,stroke:#900\n  a[\"A\"]\n  class a hot\n"},
	{"style", "block\n  a[\"A\"]\n  style a fill:#0f0,stroke:#090,stroke-width:3px\n"},
	{"blockarrow", "block\n  a<[\"go\"]>(right)\n  b<[\"up\"]>(up)\n"},
	{"title", "block\n  title My Title\n  a\n"},
	{"wide", "block\n  columns 3\n  a:3\n  b\n  c\n"},
	{"deep", "block\n  block:o\n    block:i\n      a\n    end\n  end\n"},
}

func TestRender_ValidSVG(t *testing.T) {
	for _, c := range renderCases {
		for _, dark := range []bool{false, true} {
			name := c.name + "/light"
			if dark {
				name = c.name + "/dark"
			}
			t.Run(name, func(t *testing.T) {
				renderSrc(t, c.src, dark)
			})
		}
	}
}

func TestRender_ColumnGrid(t *testing.T) {
	doc, _ := renderSrc(t, "block\n  columns 2\n  a\n  b\n  c\n  d\n", false)
	leaves := doc.leaves()
	if len(leaves) != 4 {
		t.Fatalf("leaves = %d, want 4", len(leaves))
	}
	const eps = 0.5
	// 同一列的两个块 x 相同。
	if math.Abs(leaves[0].x-leaves[2].x) > eps {
		t.Errorf("column 0 x: %v vs %v", leaves[0].x, leaves[2].x)
	}
	if math.Abs(leaves[1].x-leaves[3].x) > eps {
		t.Errorf("column 1 x: %v vs %v", leaves[1].x, leaves[3].x)
	}
	// 同一行的两个块 y 相同。
	if math.Abs(leaves[0].y-leaves[1].y) > eps {
		t.Errorf("row 0 y: %v vs %v", leaves[0].y, leaves[1].y)
	}
	if math.Abs(leaves[2].y-leaves[3].y) > eps {
		t.Errorf("row 1 y: %v vs %v", leaves[2].y, leaves[3].y)
	}
	// 列从左到右、行从上到下。
	if leaves[0].x >= leaves[1].x {
		t.Errorf("column order: %v >= %v", leaves[0].x, leaves[1].x)
	}
	if leaves[0].y >= leaves[2].y {
		t.Errorf("row order: %v >= %v", leaves[0].y, leaves[2].y)
	}
}

func TestRender_ColumnsOneStacksVertically(t *testing.T) {
	doc, _ := renderSrc(t, "block\n  columns 1\n  a\n  b\n  c\n", false)
	leaves := doc.leaves()
	if len(leaves) != 3 {
		t.Fatalf("leaves = %d, want 3", len(leaves))
	}
	const eps = 0.5
	for i := 1; i < len(leaves); i++ {
		if math.Abs(leaves[i].x-leaves[0].x) > eps {
			t.Errorf("block %d x = %v, want %v", i, leaves[i].x, leaves[0].x)
		}
		if leaves[i].y <= leaves[i-1].y {
			t.Errorf("block %d y = %v, want > %v", i, leaves[i].y, leaves[i-1].y)
		}
	}
}

func TestRender_AutoColumnsSingleRow(t *testing.T) {
	doc, _ := renderSrc(t, "block\n  a\n  b\n  c\n", false)
	leaves := doc.leaves()
	if len(leaves) != 3 {
		t.Fatalf("leaves = %d, want 3", len(leaves))
	}
	const eps = 0.5
	for i := 1; i < len(leaves); i++ {
		if math.Abs(leaves[i].y-leaves[0].y) > eps {
			t.Errorf("block %d y = %v, want %v", i, leaves[i].y, leaves[0].y)
		}
		if leaves[i].x <= leaves[i-1].x {
			t.Errorf("block %d x = %v, want > %v", i, leaves[i].x, leaves[i-1].x)
		}
	}
}

func TestRender_NestedContainsChildren(t *testing.T) {
	doc, _ := renderSrc(t, "block\n  block:g\n    a\n    b\n  end\n  c\n", false)
	comps := doc.composites()
	if len(comps) != 1 {
		t.Fatalf("composites = %d, want 1", len(comps))
	}
	comp := comps[0]
	leaves := doc.leaves()
	if len(leaves) != 3 {
		t.Fatalf("leaves = %d, want 3", len(leaves))
	}
	const eps = 0.5
	// 前两个叶子块（a、b）在复合块内部。
	for _, r := range leaves[:2] {
		if r.x < comp.x-eps || r.y < comp.y-eps ||
			r.x+r.w > comp.x+comp.w+eps || r.y+r.h > comp.y+comp.h+eps {
			t.Errorf("child %+v not inside composite %+v", r, comp)
		}
	}
	// 第三个叶子块（c）在复合块外部。
	c := leaves[2]
	if c.x >= comp.x && c.x+c.w <= comp.x+comp.w && c.y >= comp.y && c.y+c.h <= comp.y+comp.h {
		t.Errorf("sibling %+v unexpectedly inside composite %+v", c, comp)
	}
}

func TestRender_SiblingsDoNotOverlap(t *testing.T) {
	doc, _ := renderSrc(t, "block\n  columns 2\n  a\n  b\n  c\n  d\n", false)
	leaves := doc.leaves()
	for i := 0; i < len(leaves); i++ {
		for j := i + 1; j < len(leaves); j++ {
			if rectsOverlap(leaves[i], leaves[j]) {
				t.Errorf("blocks %d and %d overlap: %+v %+v", i, j, leaves[i], leaves[j])
			}
		}
	}
}

func TestRender_ViewBoxContainsAll(t *testing.T) {
	for _, c := range renderCases {
		t.Run(c.name, func(t *testing.T) {
			doc, _ := renderSrc(t, c.src, false)
			const eps = 0.5
			for _, r := range doc.rects {
				if r.x < doc.minX-eps || r.y < doc.minY-eps ||
					r.x+r.w > doc.minX+doc.w+eps || r.y+r.h > doc.minY+doc.h+eps {
					t.Errorf("rect %+v outside viewBox %v,%v %vx%v", r, doc.minX, doc.minY, doc.w, doc.h)
				}
			}
			for _, tx := range doc.texts {
				if tx.x < doc.minX-eps || tx.x > doc.minX+doc.w+eps ||
					tx.y < doc.minY-eps || tx.y > doc.minY+doc.h+eps {
					t.Errorf("text %+v outside viewBox", tx)
				}
			}
		})
	}
}

func TestRender_TextContent(t *testing.T) {
	doc, svg := renderSrc(t, "block\n  a[\"Alpha\"]\n  b[\"Beta\"]\n", false)
	if !strings.Contains(svg, "Alpha") || !strings.Contains(svg, "Beta") {
		t.Fatalf("labels missing from SVG:\n%s", svg)
	}
	var found int
	for _, tx := range doc.texts {
		if tx.class == "block-label" {
			found++
		}
	}
	if found != 2 {
		t.Fatalf("block-label texts = %d, want 2", found)
	}
}

func TestRender_TitleAboveContent(t *testing.T) {
	doc, svg := renderSrc(t, "block\n  title My Title\n  a\n", false)
	if !strings.Contains(svg, "My Title") {
		t.Fatalf("title missing:\n%s", svg)
	}
	var titleY float64
	var hasTitle bool
	for _, tx := range doc.texts {
		if tx.class == "block-title" {
			titleY, hasTitle = tx.y, true
		}
	}
	if !hasTitle {
		t.Fatal("no block-title text")
	}
	for _, r := range doc.rects {
		if r.y < titleY {
			t.Errorf("block rect %+v above title baseline %v", r, titleY)
		}
	}
}

func TestRender_LightDarkThemes(t *testing.T) {
	src := "block\n  columns 2\n  a[\"A\"]\n  b[\"B\"]\n  block:g\n    c\n  end\n"
	light, _ := renderSrc(t, src, false)
	dark, _ := renderSrc(t, src, true)

	lightLeaves := light.leaves()
	darkLeaves := dark.leaves()
	if len(lightLeaves) == 0 || len(darkLeaves) == 0 {
		t.Fatal("no leaves")
	}
	if lightLeaves[0].fill == darkLeaves[0].fill {
		t.Errorf("leaf fill identical across themes: %q", lightLeaves[0].fill)
	}
	// 文字颜色也要随主题变化，保证深浅主题都可读。
	var lightText, darkText string
	for _, tx := range light.texts {
		if tx.class == "block-label" {
			lightText = tx.fill
		}
	}
	for _, tx := range dark.texts {
		if tx.class == "block-label" {
			darkText = tx.fill
		}
	}
	if lightText == "" || darkText == "" {
		t.Fatal("missing label text")
	}
	if lightText == darkText {
		t.Errorf("label fill identical across themes: %q", lightText)
	}
}

func TestRender_CompositePalette(t *testing.T) {
	doc, _ := renderSrc(t, "block\n  block:g\n    a\n  end\n", false)
	comps := doc.composites()
	if len(comps) != 1 {
		t.Fatalf("composites = %d, want 1", len(comps))
	}
	if comps[0].colorID != "color-0" {
		t.Errorf("data-color-id = %q, want color-0", comps[0].colorID)
	}
	th := render.DefaultTheme(false)
	if comps[0].stroke != th.Palette[0] {
		t.Errorf("composite stroke = %q, want palette[0] %q", comps[0].stroke, th.Palette[0])
	}
}

func TestRender_EdgeArrowhead(t *testing.T) {
	doc, _ := renderSrc(t, "block\n  a --> b\n", false)
	if doc.polylines == 0 {
		t.Error("no edge polyline")
	}
	if doc.polygons == 0 {
		t.Error("no arrowhead polygon")
	}
}

func TestRender_StyleOverridesFill(t *testing.T) {
	doc, _ := renderSrc(t, "block\n  a[\"A\"]\n  style a fill:#123456,stroke:#654321\n", false)
	leaves := doc.leaves()
	if len(leaves) != 1 {
		t.Fatalf("leaves = %d", len(leaves))
	}
	if leaves[0].fill != "#123456" {
		t.Errorf("fill = %q, want #123456", leaves[0].fill)
	}
	if leaves[0].stroke != "#654321" {
		t.Errorf("stroke = %q, want #654321", leaves[0].stroke)
	}
}

func TestRender_SpaceNotDrawn(t *testing.T) {
	doc, _ := renderSrc(t, "block\n  columns 3\n  space\n  mid\n  space\n", false)
	leaves := doc.leaves()
	if len(leaves) != 1 {
		t.Fatalf("leaves = %d, want 1 (space blocks must not draw)", len(leaves))
	}
}

func TestRender_WideBlockSpansColumns(t *testing.T) {
	doc, _ := renderSrc(t, "block\n  columns 3\n  a:3\n  b\n  c\n", false)
	leaves := doc.leaves()
	if len(leaves) != 3 {
		t.Fatalf("leaves = %d, want 3", len(leaves))
	}
	if leaves[0].w <= leaves[1].w*2.5 {
		t.Errorf("wide block width = %v, want > 2.5x %v", leaves[0].w, leaves[1].w)
	}
}

func TestRender_Empty(t *testing.T) {
	d, err := Parse("block\n")
	if err != nil {
		t.Fatal(err)
	}
	svg, err := Render(d, render.DefaultTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("svgtest.Parse: %v\n%s", err, svg)
	}
}

func TestRender_NilDiagram(t *testing.T) {
	if _, err := Render(nil, render.DefaultTheme(false)); err == nil {
		t.Fatal("Render(nil) = nil error, want error")
	}
}

func TestRender_ShapesProduceGeometry(t *testing.T) {
	doc, _ := renderSrc(t, "block\n  a((\"c\"))\n  b{\"d\"}\n  c[(\"cyl\")]\n  d(((\"dc\")))\n", false)
	if doc.circles < 3 {
		t.Errorf("circles = %d, want >= 3", doc.circles)
	}
	if doc.polygons < 1 {
		t.Errorf("polygons = %d, want >= 1 (diamond)", doc.polygons)
	}
	if doc.paths < 1 {
		t.Errorf("paths = %d, want >= 1 (cylinder)", doc.paths)
	}
}

func rectsOverlap(a, b svgRect) bool {
	const eps = 0.5
	return a.x+eps < b.x+b.w && b.x+eps < a.x+a.w && a.y+eps < b.y+b.h && b.y+eps < a.y+a.h
}

func TestRender_CompositeLabelAboveChildren(t *testing.T) {
	doc, _ := renderSrc(t, "block\n  block:g[\"Group\"]\n    a\n    b\n  end\n", false)
	var labelY float64
	var has bool
	for _, tx := range doc.texts {
		if tx.class == "block-composite-label" {
			labelY, has = tx.y, true
		}
	}
	if !has {
		t.Fatal("no composite label text")
	}
	for _, r := range doc.leaves() {
		if r.y < labelY {
			t.Errorf("child %+v overlaps composite label baseline %v", r, labelY)
		}
	}
}

func TestRender_EdgeLabel(t *testing.T) {
	doc, svg := renderSrc(t, "block\n  a -- \"flows\" --> b\n", false)
	if !strings.Contains(svg, "flows") {
		t.Fatalf("edge label missing:\n%s", svg)
	}
	var found bool
	for _, tx := range doc.texts {
		if tx.class == "block-edge-label" && tx.content == "flows" {
			found = true
		}
	}
	if !found {
		t.Fatal("no block-edge-label text")
	}
}

// TestRender_ExampleFile 保证随仓库发布的 examples/block.mmd 始终可解析、
// 可渲染，并通过 SVG 白名单与几何检查。
func TestRender_ExampleFile(t *testing.T) {
	src, err := os.ReadFile("../examples/block.mmd")
	if err != nil {
		t.Fatalf("read example: %v", err)
	}
	d, err := Parse(string(src))
	if err != nil {
		t.Fatalf("Parse example: %v", err)
	}
	if len(d.Root.Children) == 0 {
		t.Fatal("example has no blocks")
	}
	if len(d.Edges) == 0 {
		t.Fatal("example has no edges")
	}
	svg, err := Render(d, render.DefaultTheme(false))
	if err != nil {
		t.Fatalf("Render example: %v", err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("svgtest.Parse: %v\n%s", err, svg)
	}
	doc := inspect(t, svg)
	if len(doc.leaves()) == 0 {
		t.Fatal("example rendered no leaf blocks")
	}
	if len(doc.composites()) == 0 {
		t.Fatal("example rendered no composite blocks")
	}
}
