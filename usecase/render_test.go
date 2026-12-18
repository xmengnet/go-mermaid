package usecase

import (
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/xmengnet/go-mermaid/internal/svgtest"
	"github.com/xmengnet/go-mermaid/render"
)

func renderSample(t *testing.T, name, src string, th render.Theme) string {
	t.Helper()
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("%s: Parse: %v", name, err)
	}
	svg, err := Render(d, th)
	if err != nil {
		t.Fatalf("%s: Render: %v", name, err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("%s: svgtest.Parse: %v\n%s", name, err, svg)
	}
	return svg
}

func layoutSample(t *testing.T, src string, th render.Theme) *ucLayout {
	t.Helper()
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	lay, err := layoutDiagram(d, th, Options{})
	if err != nil {
		t.Fatalf("layoutDiagram: %v", err)
	}
	if lay == nil {
		t.Fatal("layoutDiagram returned no layout")
	}
	return lay
}

const sampleSource = `usecase-beta
direction LR
actor Customer("Customer")
actor Support("Support agent")
systemBoundary Storefront["Storefront"]@{ type: package }
  Browse("Browse catalogue")
  Checkout("Checkout")
end
systemBoundary Fulfilment
  Track("Track delivery")
end
Customer --> Browse
Customer --> Checkout
Customer --> Track
Support --> Track
Checkout ..> : include Browse
Checkout ..> : extend Track
Support --|> Customer
note for Checkout "Needs a signed-in session"
`

// TestRender_Example 渲染仓库自带的示例，并校验 SVG 落在保守子集内。
func TestRender_Example(t *testing.T) {
	src, err := os.ReadFile("../examples/usecase.mmd")
	if err != nil {
		t.Fatalf("read example: %v", err)
	}
	for _, dark := range []bool{false, true} {
		th := render.DefaultTheme(dark)
		svg := renderSample(t, "example", string(src), th)
		for _, want := range []string{"Customer", "Browse catalogue", "Track delivery", "«include»", "«extend»", "Storefront", "Fulfilment"} {
			if !strings.Contains(svg, want) {
				t.Errorf("dark=%v: SVG is missing %q", dark, want)
			}
		}
		// 布局尺寸与最终 viewBox 必须一致，否则说明绘制阶段又改了坐标。
		lay := layoutSample(t, string(src), th)
		doc, err := svgtest.Parse([]byte(svg))
		if err != nil {
			t.Fatalf("svgtest.Parse: %v", err)
		}
		w, h := svgtest.ImageSize(doc)
		if math.Abs(float64(w)-lay.width) > 0.5 || math.Abs(float64(h)-lay.height) > 0.5 {
			t.Errorf("dark=%v: viewBox = %.1fx%.1f, layout = %.1fx%.1f", dark, w, h, lay.width, lay.height)
		}
	}
}

// TestRender_NoNodeOverlap 保证任何两个节点盒都不互相压住。
func TestRender_NoNodeOverlap(t *testing.T) {
	lay := layoutSample(t, sampleSource, render.DefaultTheme(false))
	for i := 0; i < len(lay.nodes); i++ {
		for j := i + 1; j < len(lay.nodes); j++ {
			a, b := lay.nodes[i], lay.nodes[j]
			if math.Abs(a.x-b.x) < (a.w+b.w)/2-0.5 && math.Abs(a.y-b.y) < (a.h+b.h)/2-0.5 {
				t.Errorf("nodes %s and %s overlap", a.id, b.id)
			}
		}
	}
}

// TestRender_BoundaryContainsMembers 保证系统边界完整包住它的成员。
func TestRender_BoundaryContainsMembers(t *testing.T) {
	lay := layoutSample(t, sampleSource, render.DefaultTheme(false))
	if len(lay.boundaries) != 2 {
		t.Fatalf("boundaries = %d", len(lay.boundaries))
	}
	for _, b := range lay.boundaries {
		if len(b.members) == 0 {
			t.Errorf("boundary %s has no members", b.id)
		}
		for _, m := range b.members {
			n := lay.byID[m]
			if n == nil {
				t.Errorf("boundary %s references unknown member %s", b.id, m)
				continue
			}
			if n.x-n.w/2 < b.x-b.w/2-0.01 || n.x+n.w/2 > b.x+b.w/2+0.01 ||
				n.y-n.h/2 < b.y-b.h/2-0.01 || n.y+n.h/2 > b.y+b.h/2+0.01 {
				t.Errorf("boundary %s does not contain %s", b.id, m)
			}
		}
	}
}

// TestRender_EdgesPresent 保证每条关系与注释连线都拿到了路由。
func TestRender_EdgesPresent(t *testing.T) {
	lay := layoutSample(t, sampleSource, render.DefaultTheme(false))
	if len(lay.edges) != 8 { // 7 条关系 + 1 条注释连线
		t.Fatalf("edges = %d", len(lay.edges))
	}
	for i, e := range lay.edges {
		if len(lay.routes[i]) < 2 {
			t.Errorf("edge %s (%s -> %s) has %d points", e.name, e.from, e.to, len(lay.routes[i]))
		}
	}
}

// TestRender_ViewBoxContainsEverything 保证 viewBox 覆盖所有节点与边界。
func TestRender_ViewBoxContainsEverything(t *testing.T) {
	lay := layoutSample(t, sampleSource, render.DefaultTheme(false))
	for _, n := range lay.nodes {
		if n.x-n.w/2 < -0.01 || n.y-n.h/2 < -0.01 ||
			n.x+n.w/2 > lay.width+0.01 || n.y+n.h/2 > lay.height+0.01 {
			t.Errorf("node %s (%.1f,%.1f %.1fx%.1f) falls outside the %.1fx%.1f viewBox",
				n.id, n.x, n.y, n.w, n.h, lay.width, lay.height)
		}
	}
	for _, b := range lay.boundaries {
		if b.x-b.w/2 < -0.01 || b.y-b.h/2 < -0.01 ||
			b.x+b.w/2 > lay.width+0.01 || b.y+b.h/2 > lay.height+0.01 {
			t.Errorf("boundary %s falls outside the viewBox", b.id)
		}
	}
}

// TestRender_EmptyDiagram 保证空图返回占位 SVG 而不是报错。
func TestRender_EmptyDiagram(t *testing.T) {
	d := mustParse(t, "usecase-beta\n")
	svg, err := Render(d, render.DefaultTheme(false))
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("svgtest.Parse: %v\n%s", err, svg)
	}
	if !strings.Contains(svg, "<svg") {
		t.Errorf("SVG = %q", svg)
	}
}

// TestRender_NilDiagram 保证 nil 图返回错误而不是 panic。
func TestRender_NilDiagram(t *testing.T) {
	if _, err := Render(nil, render.DefaultTheme(false)); err == nil {
		t.Fatal("expected an error for a nil diagram")
	}
}

// TestRender_Directions 保证五个方向都能布局并绘制。
func TestRender_Directions(t *testing.T) {
	for _, dir := range []Direction{LR, RL, TD, TB, BT} {
		src := "usecase-beta\ndirection " + string(dir) + "\nactor A\nB\nC\nA --> B\nB --> C\n"
		svg := renderSample(t, string(dir), src, render.DefaultTheme(false))
		if !strings.Contains(svg, ">A<") {
			t.Errorf("%s: SVG is missing the actor label", dir)
		}
	}
}

// TestRender_TextContent 保证标签、刻板印象与关系标签都出现在 SVG 里。
func TestRender_TextContent(t *testing.T) {
	src := `usecase-beta
actor SalesAgent("Sales agent")@{ business: true } <<Employee>>
Quote("Prepare quote")
Archive[Archive quote] <<Record>>
SalesAgent --> Quote
Quote ..> : include Archive
`
	svg := renderSample(t, "text", src, render.DefaultTheme(false))
	for _, want := range []string{"Sales agent", "Prepare quote", "Archive quote", "«Employee»", "«Record»", "«include»"} {
		if !strings.Contains(svg, want) {
			t.Errorf("SVG is missing %q", want)
		}
	}
}

// TestRender_NoteLink 保证注释与它的目标之间有一条虚线连接。
func TestRender_NoteLink(t *testing.T) {
	src := `usecase-beta
note for Login "Requires an active session"
actor User
Login("Sign in")
User --> Login
`
	svg := renderSample(t, "note", src, render.DefaultTheme(false))
	if !strings.Contains(svg, "Requires an active session") {
		t.Error("SVG is missing the note text")
	}
	if !strings.Contains(svg, `stroke-dasharray="3 3"`) {
		t.Error("SVG is missing the dotted note link")
	}
}

// TestRender_DashedRelations 保证 include / extend 画成虚线。
func TestRender_DashedRelations(t *testing.T) {
	src := `usecase-beta
A
B
C
A ..> : include B
A ..> : extend C
`
	svg := renderSample(t, "dashed", src, render.DefaultTheme(false))
	if !strings.Contains(svg, `stroke-dasharray="6 4"`) {
		t.Error("SVG is missing the dashed include/extend line")
	}
}

// TestRender_Styles 保证 classDef / class / style 会改变绘制颜色。
func TestRender_Styles(t *testing.T) {
	src := `usecase-beta
actor Customer:::external
Checkout("Checkout")
Customer --> Checkout
classDef external stroke:#123456
style Checkout fill:#abcdef
`
	svg := renderSample(t, "styles", src, render.DefaultTheme(false))
	if !strings.Contains(svg, "#123456") {
		t.Error("SVG is missing the classDef stroke colour")
	}
	if !strings.Contains(svg, "#abcdef") {
		t.Error("SVG is missing the direct style fill colour")
	}
}

// TestRender_Themes 保证浅色与深色主题都能通过白名单校验，
// 并且两者的节点文字颜色不同。
func TestRender_Themes(t *testing.T) {
	light := renderSample(t, "light", sampleSource, render.DefaultTheme(false))
	dark := renderSample(t, "dark", sampleSource, render.DefaultTheme(true))
	if light == dark {
		t.Error("light and dark themes produced identical SVG")
	}
	if !strings.Contains(light, render.DefaultTheme(false).NodeText) {
		t.Error("light SVG is missing the light node text colour")
	}
	if !strings.Contains(dark, render.DefaultTheme(true).NodeText) {
		t.Error("dark SVG is missing the dark node text colour")
	}
}

// TestRender_EmptyBoundary 保证空边界也能画出来。
func TestRender_EmptyBoundary(t *testing.T) {
	src := `usecase-beta
systemBoundary Empty
end
actor A
`
	lay := layoutSample(t, src, render.DefaultTheme(false))
	if len(lay.boundaries) != 1 {
		t.Fatalf("boundaries = %d", len(lay.boundaries))
	}
	if b := lay.boundaries[0]; b.w <= 0 || b.h <= 0 {
		t.Errorf("empty boundary has size %.1fx%.1f", b.w, b.h)
	}
	renderSample(t, "empty-boundary", src, render.DefaultTheme(false))
}

// TestRender_ActorVariants 保证 hollow / business 变体都能绘制。
func TestRender_ActorVariants(t *testing.T) {
	src := `usecase-beta
actor Normal("Normal actor")
actor Hollow("Hollow actor")@{ type: hollow }
actor Business("Business actor")@{ business: true }
Normal --> Manage
Hollow --> Manage
Business --> Manage
`
	svg := renderSample(t, "variants", src, render.DefaultTheme(false))
	for _, want := range []string{"Normal actor", "Hollow actor", "Business actor"} {
		if !strings.Contains(svg, want) {
			t.Errorf("SVG is missing %q", want)
		}
	}
}

// TestRender_Deterministic 保证同一份源码两次渲染结果一致。
func TestRender_Deterministic(t *testing.T) {
	th := render.DefaultTheme(false)
	first := renderSample(t, "first", sampleSource, th)
	second := renderSample(t, "second", sampleSource, th)
	if first != second {
		t.Error("rendering the same source twice produced different SVG")
	}
}

var textPosRe = regexp.MustCompile(`<text x="(-?[0-9.]+)" y="(-?[0-9.]+)"`)

// TestRender_TextInsideViewBox 保证所有文字锚点都落在 viewBox 内，
// 否则标签会被裁掉。
func TestRender_TextInsideViewBox(t *testing.T) {
	for _, dark := range []bool{false, true} {
		th := render.DefaultTheme(dark)
		svg := renderSample(t, "text-bounds", sampleSource, th)
		lay := layoutSample(t, sampleSource, th)
		matches := textPosRe.FindAllStringSubmatch(svg, -1)
		if len(matches) == 0 {
			t.Fatal("no <text> elements found")
		}
		for _, m := range matches {
			x, err := strconv.ParseFloat(m[1], 64)
			if err != nil {
				t.Fatalf("parse x: %v", err)
			}
			y, err := strconv.ParseFloat(m[2], 64)
			if err != nil {
				t.Fatalf("parse y: %v", err)
			}
			if x < 0 || y < 0 || x > lay.width || y > lay.height {
				t.Errorf("dark=%v: text anchor (%.1f,%.1f) falls outside the %.1fx%.1f viewBox",
					dark, x, y, lay.width, lay.height)
			}
		}
	}
}
