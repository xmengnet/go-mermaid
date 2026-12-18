package kanban

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/xmengnet/go-mermaid/internal/svgtest"
	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// sample 是一张覆盖列、卡片、元数据与优先级的看板。
const sample = `kanban
  Todo
    id2[Create JISON]
    id3[Update DB function]
    id4[Create parsing tests]
  In progress
    id8[Design grammar]
  Done
    id9[Ship it]
  id2@{
    assigned: knsv
    ticket: MC-1
    priority: high
    icon: star
  }
`

// renderSample 渲染 src，并检查 SVG 能通过 svgtest 的保守子集校验。
// 把 MERMAID_DUMP 设为目录可保留 SVG 供肉眼检查。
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
	if dir := os.Getenv("MERMAID_DUMP"); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name+".svg"), []byte(svg), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return svg
}

// el 是解析回来的一个 SVG 元素，坐标已折算成绝对坐标。
type el struct {
	tag   string
	attrs map[string]string
	text  string
	dx    float64
	dy    float64
}

// inspect 按绘制顺序摊平 SVG，并累加 translate 偏移。
func inspect(t *testing.T, svg string) []el {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(svg))
	var out []el
	type frame struct {
		dx, dy float64
		tag    string
	}
	stack := []frame{{}}
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch v := tok.(type) {
		case xml.StartElement:
			cur := stack[len(stack)-1]
			e := el{tag: v.Name.Local, attrs: map[string]string{}, dx: cur.dx, dy: cur.dy}
			for _, a := range v.Attr {
				e.attrs[a.Name.Local] = a.Value
			}
			if tr := e.attrs["transform"]; tr != "" {
				if m := translateRe.FindStringSubmatch(tr); m != nil {
					dx, _ := strconv.ParseFloat(m[1], 64)
					dy, _ := strconv.ParseFloat(m[2], 64)
					e.dx += dx
					e.dy += dy
				}
			}
			out = append(out, e)
			stack = append(stack, frame{e.dx, e.dy, e.tag})
		case xml.EndElement:
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			// 只把字符数据挂到 <text> 上，元素之间的换行不算内容。
			if len(out) > 0 && stack[len(stack)-1].tag == "text" {
				out[len(out)-1].text += string(v)
			}
		}
	}
	return out
}

var translateRe = regexp.MustCompile(`translate\(\s*([-\d.]+)[ ,]+([-\d.]+)\s*\)`)

var numberRe = regexp.MustCompile(`-?\d+(?:\.\d+)?`)

func (e el) num(name string) float64 {
	v, _ := strconv.ParseFloat(e.attrs[name], 64)
	return v
}

func (e el) hasClass(name string) bool {
	for _, c := range strings.Fields(e.attrs["class"]) {
		if c == name {
			return true
		}
	}
	return false
}

// byClass 返回带指定 class 的元素。
func byClass(els []el, class string) []el {
	var out []el
	for _, e := range els {
		if e.hasClass(class) {
			out = append(out, e)
		}
	}
	return out
}

func texts(els []el) []string {
	var out []string
	for _, e := range els {
		if e.tag == "text" {
			out = append(out, e.text)
		}
	}
	return out
}

// TestRender_Sample 渲染样例并核对列顺序、卡片归属与文字。
func TestRender_Sample(t *testing.T) {
	svg := renderSample(t, "sample", sample, render.DefaultTheme(false))
	els := inspect(t, svg)

	got := strings.Join(texts(els), "\n")
	for _, want := range []string{
		"Todo", "In progress", "Done",
		"Create JISON", "Update DB function", "Create parsing tests",
		"Design grammar", "Ship it",
		"MC-1", "knsv", "star",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing text %q", want)
		}
	}

	sections := byClass(els, "kanban-section")
	if len(sections) != 3 {
		t.Fatalf("sections = %d, want 3", len(sections))
	}
	cards := byClass(els, "kanban-card")
	if len(cards) != 5 {
		t.Fatalf("cards = %d, want 5", len(cards))
	}

	// 列按源码顺序从左到右排列。
	for i := 1; i < len(sections); i++ {
		if sections[i].num("x") <= sections[i-1].num("x") {
			t.Errorf("section %d is not right of section %d", i, i-1)
		}
	}

	// 每张卡片都落在某一列里。
	for i, c := range cards {
		cx := c.num("x") + c.num("width")/2
		var host *el
		for j := range sections {
			s := sections[j]
			if cx > s.num("x") && cx < s.num("x")+s.num("width") {
				host = &sections[j]
				break
			}
		}
		if host == nil {
			t.Fatalf("card %d is not inside any section", i)
		}
		if c.num("y") < host.num("y") || c.num("y")+c.num("height") > host.num("y")+host.num("height")+0.5 {
			t.Errorf("card %d sticks out of its section", i)
		}
		if c.num("x") < host.num("x") || c.num("x")+c.num("width") > host.num("x")+host.num("width")+0.5 {
			t.Errorf("card %d is wider than its section", i)
		}
	}

	// 卡片之间不重叠。
	for i := 0; i < len(cards); i++ {
		for j := i + 1; j < len(cards); j++ {
			a, b := cards[i], cards[j]
			if a.num("x") < b.num("x")+b.num("width")-0.5 && b.num("x") < a.num("x")+a.num("width")-0.5 &&
				a.num("y") < b.num("y")+b.num("height")-0.5 && b.num("y") < a.num("y")+a.num("height")-0.5 {
				t.Errorf("cards %d and %d overlap", i, j)
			}
		}
	}
}

// TestRender_GeometryWithinViewBox 检查所有几何都落在 viewBox 内。
func TestRender_GeometryWithinViewBox(t *testing.T) {
	for _, dark := range []bool{false, true} {
		svg := renderSample(t, "bounds", sample, render.DefaultTheme(dark))
		els := inspect(t, svg)
		minX, minY, w, h := viewBox(t, svg)
		check := func(what string, x, y float64) {
			t.Helper()
			if x < minX-0.5 || x > minX+w+0.5 || y < minY-0.5 || y > minY+h+0.5 {
				t.Errorf("dark=%v: %s at (%.2f,%.2f) outside viewBox %.2f %.2f %.2f %.2f",
					dark, what, x, y, minX, minY, w, h)
			}
		}
		for _, e := range els {
			switch e.tag {
			case "rect":
				x, y := e.num("x")+e.dx, e.num("y")+e.dy
				check("rect", x, y)
				check("rect", x+e.num("width"), y+e.num("height"))
			case "text":
				check("text", e.num("x")+e.dx, e.num("y")+e.dy)
			case "path":
				nums := numberRe.FindAllString(e.attrs["d"], -1)
				for i := 0; i+1 < len(nums); i += 2 {
					x, _ := strconv.ParseFloat(nums[i], 64)
					y, _ := strconv.ParseFloat(nums[i+1], 64)
					check("path", x+e.dx, y+e.dy)
				}
			}
		}
	}
}

// TestRender_Themes 检查浅色与深色主题都能渲染，且配色随主题变化。
func TestRender_Themes(t *testing.T) {
	light := renderSample(t, "light", sample, render.DefaultTheme(false))
	dark := renderSample(t, "dark", sample, render.DefaultTheme(true))
	if light == dark {
		t.Fatal("light and dark output are identical")
	}
	lightSection := byClass(inspect(t, light), "kanban-section")[0].attrs["fill"]
	darkSection := byClass(inspect(t, dark), "kanban-section")[0].attrs["fill"]
	if lightSection == darkSection {
		t.Fatalf("section fill identical across themes: %q", lightSection)
	}
	lightText := firstTextFill(t, light)
	darkText := firstTextFill(t, dark)
	if lightText == darkText {
		t.Fatalf("text fill identical across themes: %q", lightText)
	}
}

func firstTextFill(t *testing.T, svg string) string {
	t.Helper()
	for _, e := range inspect(t, svg) {
		if e.tag == "text" {
			return e.attrs["fill"]
		}
	}
	t.Fatal("no text element")
	return ""
}

// TestRender_Empty 检查没有列时返回占位 SVG。
func TestRender_Empty(t *testing.T) {
	d, err := Parse("kanban\n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	svg, err := Render(d, render.DefaultTheme(false))
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("svgtest.Parse: %v", err)
	}
	if svg != render.EmptySVG() {
		t.Error("empty diagram should return EmptySVG")
	}
}

// TestRender_NilDiagram 检查 nil 图返回错误而不是 panic。
func TestRender_NilDiagram(t *testing.T) {
	if _, err := Render(nil, render.DefaultTheme(false)); err == nil {
		t.Fatal("Render(nil) succeeded, want error")
	}
}

// TestRender_Title 检查标题被画出来，并让画布变高。
func TestRender_Title(t *testing.T) {
	withTitle := renderSample(t, "title", "---\ntitle: 我的看板\n---\nkanban\n  Todo\n", render.DefaultTheme(false))
	without := renderSample(t, "notitle", "kanban\n  Todo\n", render.DefaultTheme(false))
	if !strings.Contains(strings.Join(texts(inspect(t, withTitle)), "\n"), "我的看板") {
		t.Error("title text missing")
	}
	_, _, _, h1 := viewBox(t, withTitle)
	_, _, _, h2 := viewBox(t, without)
	if h1 <= h2 {
		t.Errorf("title should grow the canvas: %.2f vs %.2f", h1, h2)
	}
}

// TestRender_PriorityBar 检查优先级竖条只在有优先级时出现。
func TestRender_PriorityBar(t *testing.T) {
	cases := map[string]string{
		"high":      "#f57c00",
		"very high": "#d32f2f",
		"low":       "#1976d2",
		"very low":  "#4fc3f7",
		"medium":    "",
	}
	for priority, want := range cases {
		src := "kanban\n  Todo\n    Card@{ priority: " + priority + " }\n"
		svg := renderSample(t, "priority-"+strings.ReplaceAll(priority, " ", "-"), src, render.DefaultTheme(false))
		bars := byClass(inspect(t, svg), "kanban-priority")
		if want == "" {
			if len(bars) != 0 {
				t.Errorf("%s: priority bar should be omitted", priority)
			}
			continue
		}
		if len(bars) != 1 {
			t.Fatalf("%s: priority bars = %d, want 1", priority, len(bars))
		}
		if got := bars[0].attrs["fill"]; got != want {
			t.Errorf("%s: bar fill = %q, want %q", priority, got, want)
		}
	}
}

// TestRender_CardWrapping 检查长标签会折行并把卡片撑高。
func TestRender_CardWrapping(t *testing.T) {
	short := renderSample(t, "short", "kanban\n  Todo\n    Card\n", render.DefaultTheme(false))
	long := renderSample(t, "long", "kanban\n  Todo\n    Card[Lorem ipsum dolor sit amet consectetur adipiscing elit sed do eiusmod tempor]\n", render.DefaultTheme(false))
	shortCard := byClass(inspect(t, short), "kanban-card")[0]
	longCard := byClass(inspect(t, long), "kanban-card")[0]
	if longCard.num("height") <= shortCard.num("height") {
		t.Errorf("long label should wrap: %.2f vs %.2f", longCard.num("height"), shortCard.num("height"))
	}
	if longCard.num("width") != shortCard.num("width") {
		t.Errorf("card width should stay fixed: %.2f vs %.2f", longCard.num("width"), shortCard.num("width"))
	}
}

// TestRender_ColumnOrder 检查列顺序与源码一致。
func TestRender_ColumnOrder(t *testing.T) {
	src := "kanban\n  Alpha\n  Beta\n  Gamma\n"
	svg := renderSample(t, "order", src, render.DefaultTheme(false))
	els := inspect(t, svg)
	sections := byClass(els, "kanban-section")
	if len(sections) != 3 {
		t.Fatalf("sections = %d, want 3", len(sections))
	}
	// 列标题文字按 x 排序后应与源码顺序一致。
	type label struct {
		x float64
		s string
	}
	var labels []label
	for _, e := range els {
		if e.tag == "text" && (e.text == "Alpha" || e.text == "Beta" || e.text == "Gamma") {
			labels = append(labels, label{e.num("x"), e.text})
		}
	}
	if len(labels) != 3 {
		t.Fatalf("labels = %d, want 3", len(labels))
	}
	for i := 1; i < len(labels); i++ {
		if labels[i].x <= labels[i-1].x {
			t.Errorf("label %q is not right of %q", labels[i].s, labels[i-1].s)
		}
	}
}

// TestRender_EstimatorMetrics 保证宽度估算器下也能通过子集校验
// （MERMAID_TEXT_METRICS=estimator 由外部环境变量切换）。
func TestRender_EstimatorMetrics(t *testing.T) {
	renderSample(t, "metrics", sample, render.DefaultTheme(false))
}

// TestRender_TextInsideCards 用与渲染器相同的度量重建每段文字的包围盒，
// 检查卡片文字没有溢出卡片（防止被边框裁掉）。
func TestRender_TextInsideCards(t *testing.T) {
	for _, dark := range []bool{false, true} {
		svg := renderSample(t, "fit", sample, render.DefaultTheme(dark))
		els := inspect(t, svg)
		cards := byClass(els, "kanban-card")
		for _, e := range els {
			if e.tag != "text" {
				continue
			}
			baseline := e.num("y") + e.dy
			x := e.num("x") + e.dx
			var host *el
			for i := range cards {
				c := cards[i]
				if baseline > c.num("y") && baseline < c.num("y")+c.num("height") &&
					x > c.num("x") && x < c.num("x")+c.num("width") {
					host = &cards[i]
					break
				}
			}
			if host == nil {
				continue // 列标题
			}
			size := e.num("font-size")
			w := text.Measure(e.text, text.Style{Family: render.DefaultTheme(dark).FontFamily, Size: size, Bold: e.attrs["font-weight"] != ""})
			left, right := x, x+w
			if e.attrs["text-anchor"] == "end" {
				left, right = x-w, x
			}
			if left < host.num("x")-0.5 || right > host.num("x")+host.num("width")+0.5 {
				t.Errorf("dark=%v: text %q overflows its card", dark, e.text)
			}
		}
	}
}

// viewBox 返回 SVG 的 viewBox 四个数值。
func viewBox(t *testing.T, svg string) (minX, minY, w, h float64) {
	t.Helper()
	re := regexp.MustCompile(`viewBox="([-\d.]+) ([-\d.]+) ([-\d.]+) ([-\d.]+)"`)
	m := re.FindStringSubmatch(svg)
	if m == nil {
		t.Fatalf("no viewBox in %s", svg)
	}
	v := make([]float64, 4)
	for i := range v {
		v[i], _ = strconv.ParseFloat(m[i+1], 64)
	}
	return v[0], v[1], v[2], v[3]
}

// TestRenderWithOptions_SectionWidth 检查列宽参数生效。
func TestRenderWithOptions_SectionWidth(t *testing.T) {
	d, err := Parse("kanban\n  A\n  B\n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	svg, err := RenderWithOptions(d, render.DefaultTheme(false), Options{SectionWidth: 300})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("svgtest.Parse: %v", err)
	}
	sections := byClass(inspect(t, svg), "kanban-section")
	if len(sections) != 2 {
		t.Fatalf("sections = %d, want 2", len(sections))
	}
	for i, s := range sections {
		if got := s.num("width"); got != 300 {
			t.Errorf("section %d width = %.2f, want 300", i, got)
		}
	}
}
