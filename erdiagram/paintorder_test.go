package erdiagram

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/xmengnet/go-mermaid/render"
)

// 渲染器分三遍绘制：先画 relationship 路由与标记，再画 entity 表格（背景、
// 分隔线、文本），最后画 relationship 标签。这些测试固定了该顺序，因为在
// SVG 中正是顺序决定哪个元素压在哪个元素之上。

// svgIndexes 返回 re 每次匹配的字节偏移，同时解析出各元素的属性。
func svgIndexes(svg string, re *regexp.Regexp) []int {
	var out []int
	for _, loc := range re.FindAllStringSubmatchIndex(svg, -1) {
		out = append(out, loc[0])
	}
	return out
}

func svgLastIndex(svg string, re *regexp.Regexp) int {
	idx := svgIndexes(svg, re)
	if len(idx) == 0 {
		return -1
	}
	return idx[len(idx)-1]
}

func svgFirstIndex(svg string, re *regexp.Regexp) int {
	idx := svgIndexes(svg, re)
	if len(idx) == 0 {
		return -1
	}
	return idx[0]
}

// TestRender_PaintOrderRoutesBoxesLabels 是「线条绝不能盖住文本」的回归
// 测试：每条 relationship 的路由、其鸦爪及其两条刻度线都在 entity 表格之前
// 绘制，entity 文本与其表格一同绘制，而 relationship 标签（位于其不透明
// 背景之上）是最后绘制的元素。
func TestRender_PaintOrderRoutesBoxesLabels(t *testing.T) {
	src := `erDiagram
    direction TB
    CUSTOMER ||--o{ ORDER : places
    ORDER ||--|{ LINE_ITEM : contains
    CUSTOMER {
        string id PK
        string name
    }
    ORDER {
        string id PK
        string customer_id FK
    }
    LINE_ITEM {
        string order_id FK
        int qty
    }
`
	th := render.DefaultTheme(false)
	svg := renderOne(t, src)

	// 每条 relationship 路由和标记都用主题的线条颜色描边。
	routeRe := regexp.MustCompile(`<path [^>]*stroke="` + regexp.QuoteMeta(th.LineStroke) + `"`)
	routes := svgIndexes(svg, routeRe)
	if len(routes) == 0 {
		t.Fatalf("no relationship geometry found: %s", svg)
	}
	lastRoute := routes[len(routes)-1]

	// entity 表格：外层矩形加上各行矩形。
	firstRect := svgFirstIndex(svg, regexp.MustCompile(`<rect `))
	if firstRect < 0 {
		t.Fatal("no entity boxes")
	}
	if lastRoute > firstRect {
		t.Errorf("a relationship route is painted after the first entity box (route=%d, box=%d)", lastRoute, firstRect)
	}

	// 标签背景必须是纯色：alpha 混合会让路由透过字形显示出来。
	labelBg := regexp.MustCompile(`<rect [^>]*fill="` + regexp.QuoteMeta(th.LineLabelBg) + `"[^>]*/>`)
	if strings.Contains(svg, `fill-opacity`) {
		for _, loc := range regexp.MustCompile(`<rect ([^>]*)/>`).FindAllStringSubmatch(svg, -1) {
			if strings.Contains(loc[1], "fill-opacity") && strings.Contains(loc[1], th.LineLabelBg) {
				t.Errorf("relationship label background is translucent: %s", loc[0])
			}
		}
	}
	if svgFirstIndex(svg, labelBg) < 0 {
		t.Fatal("no relationship label background")
	}

	// 每段标签文本（角色词）都在所有 entity 文本和所有 entity 矩形之后，
	// 其背景也随之一起。
	entityText := func(content string) int {
		i := strings.Index(svg, ">"+content+"</text>")
		if i < 0 {
			t.Fatalf("entity text %q missing", content)
		}
		return i
	}
	lastEntityText := 0
	for _, s := range []string{"CUSTOMER", "string", "customer_id", "FK", "qty"} {
		if i := entityText(s); i > lastEntityText {
			lastEntityText = i
		}
	}
	// 只统计 entity 表格的矩形：标签背景是最后的矩形，它们本就应当在表格
	// 之后。
	lastRect := -1
	rectRe := regexp.MustCompile(`<rect [^>]*/>`)
	for _, loc := range rectRe.FindAllStringIndex(svg, -1) {
		el := svg[loc[0]:loc[1]]
		if strings.Contains(el, `fill="`+th.LineLabelBg+`"`) {
			continue
		}
		lastRect = loc[0]
	}
	if lastRect < 0 {
		t.Fatal("no entity rects")
	}
	for _, role := range []string{"places", "contains"} {
		labelIdx := strings.Index(svg, ">"+role+"</text>")
		if labelIdx < 0 {
			t.Fatalf("label %q missing: %s", role, svg)
		}
		if labelIdx < lastEntityText {
			t.Errorf("label %q is painted before the last entity text", role)
		}
		if labelIdx < lastRect {
			t.Errorf("label %q is painted before an entity box", role)
		}
	}
}

// TestRender_EntityTextOverRouteGeometry 检查同一约定的另一半：relationship
// 那一遍绘制的任何内容都不会出现在 entity 表格开始之后，因此路由或鸦爪
// 绝不会压在表格的标题或 attribute 文本上。
func TestRender_EntityTextOverRouteGeometry(t *testing.T) {
	th := render.DefaultTheme(false)
	svg := renderOne(t, `erDiagram
    direction LR
    CUSTOMER ||--o{ ORDER : places
    CUSTOMER {
        string id PK
        string name
    }
    ORDER {
        string id PK
    }
`)
	routeRe := regexp.MustCompile(`<path [^>]*stroke="` + regexp.QuoteMeta(th.LineStroke) + `"`)
	lastRoute := svgLastIndex(svg, routeRe)
	boxRe := regexp.MustCompile(`<rect [^>]*fill="` + regexp.QuoteMeta(orDefault(th.NodeFill, "#eeeeee")) + `"`)
	firstBox := svgFirstIndex(svg, boxRe)
	if lastRoute < 0 || firstBox < 0 {
		t.Fatalf("missing geometry (route=%d box=%d)", lastRoute, firstBox)
	}
	if lastRoute > firstBox {
		t.Fatal("relationship geometry must be painted before the entity tables")
	}
	// 已知正确的文档顺序：路由、框、标签。
	labelIdx := strings.Index(svg, ">places</text>")
	if labelIdx < firstBox {
		t.Fatal("the label must be painted after the entity tables")
	}
}

// TestRender_LabelBackgroundCoversRoute 对标签背景做宽度检查：它必须至少和
// 它背后衬着的文本一样宽，否则路由就会在字形旁边露出来。
func TestRender_LabelBackgroundCoversRoute(t *testing.T) {
	th := render.DefaultTheme(false)
	svg := renderOne(t, "erDiagram\n A ||--o{ B : places\n")
	if !strings.Contains(svg, `<rect `) {
		t.Fatalf("no label background: %s", svg)
	}
	re := regexp.MustCompile(`<rect x="([-\d.]+)" y="([-\d.]+)" width="([-\d.]+)" height="([-\d.]+)"`)
	m := re.FindStringSubmatch(svg)
	if m == nil {
		t.Fatalf("label rect missing: %s", svg)
	}
	w, _ := strconv.ParseFloat(m[3], 64)
	textW, _ := labelSize("places", th)
	if w+0.01 < textW {
		t.Errorf("label background width %.2f < text width %.2f", w, textW)
	}
}
