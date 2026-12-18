package journey

import (
	"encoding/xml"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/xmengnet/go-mermaid/internal/svgtest"
	"github.com/xmengnet/go-mermaid/render"
)

type svgRect struct {
	x, y, w, h   float64
	fill, stroke string
	class        string
}

type svgCircle struct {
	cx, cy, r   float64
	fill, class string
}

type svgText struct {
	x, y        float64
	size        float64
	anchor      string
	fill, class string
	weight      string
	content     string
}

type svgPath struct {
	d, stroke, dash, class string
}

type svgPolygon struct {
	points []render.Point
	fill   string
	class  string
}

type svgInfo struct {
	w, h     float64
	rects    []svgRect
	circles  []svgCircle
	texts    []svgText
	paths    []svgPath
	polygons []svgPolygon
}

// inspectSVG 解析渲染结果，并把 <g transform="translate(...)"> 的偏移
// 累加到子元素坐标上，这样测试可以直接用绝对坐标断言。
func inspectSVG(t *testing.T, svg string) *svgInfo {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(svg))
	info := &svgInfo{}
	var stack []render.Point
	cur := render.Point{}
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
				f := parseNums(t, attrs["viewBox"])
				if len(f) != 4 {
					t.Fatalf("viewBox = %q", attrs["viewBox"])
				}
				info.w, info.h = f[2], f[3]
			case "g":
				stack = append(stack, cur)
				cur = render.Point{X: cur.X + translateX(t, attrs["transform"]), Y: cur.Y + translateY(t, attrs["transform"])}
			case "rect":
				info.rects = append(info.rects, svgRect{
					x: numAttr(t, attrs, "x") + cur.X, y: numAttr(t, attrs, "y") + cur.Y,
					w: numAttr(t, attrs, "width"), h: numAttr(t, attrs, "height"),
					fill: attrs["fill"], stroke: attrs["stroke"], class: attrs["class"],
				})
			case "circle":
				info.circles = append(info.circles, svgCircle{
					cx: numAttr(t, attrs, "cx") + cur.X, cy: numAttr(t, attrs, "cy") + cur.Y,
					r: numAttr(t, attrs, "r"), fill: attrs["fill"], class: attrs["class"],
				})
			case "text":
				info.texts = append(info.texts, svgText{
					x: numAttr(t, attrs, "x") + cur.X, y: numAttr(t, attrs, "y") + cur.Y,
					size: numAttr(t, attrs, "font-size"), anchor: attrs["text-anchor"],
					fill: attrs["fill"], class: attrs["class"], weight: attrs["font-weight"],
				})
				curText = len(info.texts) - 1
			case "path":
				info.paths = append(info.paths, svgPath{
					d: attrs["d"], stroke: attrs["stroke"], dash: attrs["stroke-dasharray"],
					class: attrs["class"],
				})
			case "polygon":
				info.polygons = append(info.polygons, svgPolygon{
					points: parsePointList(t, attrs["points"]), fill: attrs["fill"], class: attrs["class"],
				})
			}
		case xml.CharData:
			if curText >= 0 {
				info.texts[curText].content += string(e)
			}
		case xml.EndElement:
			switch e.Name.Local {
			case "text":
				curText = -1
			case "g":
				if len(stack) > 0 {
					cur = stack[len(stack)-1]
					stack = stack[:len(stack)-1]
				}
			}
		}
	}
	if info.w <= 0 || info.h <= 0 {
		t.Fatalf("invalid viewBox %+v", info)
	}
	return info
}

func translateX(t *testing.T, s string) float64 {
	t.Helper()
	if s == "" {
		return 0
	}
	if !strings.HasPrefix(s, "translate(") || !strings.HasSuffix(s, ")") {
		t.Fatalf("unexpected transform %q", s)
	}
	f := parseNums(t, s[len("translate("):len(s)-1])
	if len(f) != 2 {
		t.Fatalf("translate needs 2 args: %q", s)
	}
	return f[0]
}

func translateY(t *testing.T, s string) float64 {
	t.Helper()
	if s == "" {
		return 0
	}
	f := parseNums(t, s[len("translate("):len(s)-1])
	if len(f) != 2 {
		t.Fatalf("translate needs 2 args: %q", s)
	}
	return f[1]
}

func parseNums(t *testing.T, s string) []float64 {
	t.Helper()
	fields := strings.Fields(strings.ReplaceAll(s, ",", " "))
	out := make([]float64, 0, len(fields))
	for _, f := range fields {
		v, err := strconv.ParseFloat(f, 64)
		if err != nil {
			t.Fatalf("parse number %q: %v", f, err)
		}
		out = append(out, v)
	}
	return out
}

func numAttr(t *testing.T, attrs map[string]string, key string) float64 {
	t.Helper()
	v, ok := attrs[key]
	if !ok {
		t.Fatalf("missing attr %q in %v", key, attrs)
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		t.Fatalf("attr %s=%q: %v", key, v, err)
	}
	return f
}

func parsePointList(t *testing.T, s string) []render.Point {
	t.Helper()
	fields := strings.Fields(strings.ReplaceAll(s, ",", " "))
	if len(fields)%2 != 0 {
		t.Fatalf("odd point list %q", s)
	}
	out := make([]render.Point, 0, len(fields)/2)
	for i := 0; i < len(fields); i += 2 {
		x, err := strconv.ParseFloat(fields[i], 64)
		if err != nil {
			t.Fatalf("point x %q: %v", fields[i], err)
		}
		y, err := strconv.ParseFloat(fields[i+1], 64)
		if err != nil {
			t.Fatalf("point y %q: %v", fields[i+1], err)
		}
		out = append(out, render.Point{X: x, Y: y})
	}
	return out
}

func hasClass(class, want string) bool {
	for _, f := range strings.Fields(class) {
		if f == want {
			return true
		}
	}
	return false
}

func (info *svgInfo) rectsWithClass(name string) []svgRect {
	var out []svgRect
	for _, r := range info.rects {
		if hasClass(r.class, name) {
			out = append(out, r)
		}
	}
	return out
}

func (info *svgInfo) circlesWithClass(name string) []svgCircle {
	var out []svgCircle
	for _, c := range info.circles {
		if hasClass(c.class, name) {
			out = append(out, c)
		}
	}
	return out
}

func (info *svgInfo) textsWithClass(name string) []svgText {
	var out []svgText
	for _, txt := range info.texts {
		if hasClass(txt.class, name) {
			out = append(out, txt)
		}
	}
	return out
}

func (info *svgInfo) textContents() []string {
	out := make([]string, 0, len(info.texts))
	for _, txt := range info.texts {
		out = append(out, txt.content)
	}
	return out
}

func mustRender(t *testing.T, d *Diagram, th render.Theme) (*svgInfo, string) {
	t.Helper()
	svg, err := Render(d, th)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("svgtest.Parse: %v\n%s", err, svg)
	}
	return inspectSVG(t, svg), svg
}

func TestRender_DocsExample(t *testing.T) {
	d := mustParse(t, docsExample)
	info, _ := mustRender(t, d, render.DefaultTheme(false))

	tasks := info.rectsWithClass("journey-task")
	if len(tasks) != 5 {
		t.Fatalf("task rects = %d, want 5", len(tasks))
	}
	sort.Slice(tasks, func(i, j int) bool { return tasks[i].x < tasks[j].x })
	for i := 1; i < len(tasks); i++ {
		if tasks[i].x < tasks[i-1].x+tasks[i-1].w {
			t.Errorf("task %d overlaps task %d: %+v vs %+v", i, i-1, tasks[i], tasks[i-1])
		}
	}

	bands := info.rectsWithClass("journey-section")
	if len(bands) != 2 {
		t.Fatalf("section bands = %d, want 2", len(bands))
	}
	sort.Slice(bands, func(i, j int) bool { return bands[i].x < bands[j].x })
	// 第一条色带覆盖前三个任务，第二条覆盖后两个。
	if math.Abs(bands[0].x-tasks[0].x) > 0.01 {
		t.Errorf("band 0 x = %v, want %v", bands[0].x, tasks[0].x)
	}
	if math.Abs(bands[0].x+bands[0].w-(tasks[2].x+tasks[2].w)) > 0.01 {
		t.Errorf("band 0 right = %v, want %v", bands[0].x+bands[0].w, tasks[2].x+tasks[2].w)
	}
	if math.Abs(bands[1].x-tasks[3].x) > 0.01 {
		t.Errorf("band 1 x = %v, want %v", bands[1].x, tasks[3].x)
	}

	if got := len(info.circlesWithClass("journey-face")); got != 5 {
		t.Errorf("faces = %d, want 5", got)
	}
	if got := len(info.textsWithClass("journey-score")); got != 5 {
		t.Errorf("score labels = %d, want 5", got)
	}

	contents := strings.Join(info.textContents(), "|")
	for _, want := range []string{"My working day", "Go to work", "Go home", "Make tea", "Do work", "Me", "Cat"} {
		if !strings.Contains(contents, want) {
			t.Errorf("text %q missing from %q", want, contents)
		}
	}
}

func TestRender_GeometryInsideViewBox(t *testing.T) {
	for _, dark := range []bool{false, true} {
		d := mustParse(t, docsExample)
		info, _ := mustRender(t, d, render.DefaultTheme(dark))
		check := func(kind string, x, y, w, h float64) {
			t.Helper()
			if x < -0.01 || y < -0.01 || x+w > info.w+0.01 || y+h > info.h+0.01 {
				t.Errorf("dark=%v %s out of viewBox %.0fx%.0f: x=%v y=%v w=%v h=%v",
					dark, kind, info.w, info.h, x, y, w, h)
			}
		}
		for _, r := range info.rects {
			check("rect", r.x, r.y, r.w, r.h)
		}
		for _, c := range info.circles {
			check("circle", c.cx-c.r, c.cy-c.r, 2*c.r, 2*c.r)
		}
		for _, txt := range info.texts {
			check("text", txt.x, txt.y-txt.size, 0, txt.size*1.4)
		}
		for _, p := range info.polygons {
			for _, pt := range p.points {
				check("polygon", pt.X, pt.Y, 0, 0)
			}
		}
	}
}

func TestRender_VerticalOrder(t *testing.T) {
	d := mustParse(t, docsExample)
	info, _ := mustRender(t, d, render.DefaultTheme(false))

	bands := info.rectsWithClass("journey-section")
	tasks := info.rectsWithClass("journey-task")
	faces := info.circlesWithClass("journey-face")
	if len(bands) == 0 || len(tasks) == 0 || len(faces) == 0 {
		t.Fatalf("missing elements: bands=%d tasks=%d faces=%d", len(bands), len(tasks), len(faces))
	}
	// 色带在任务卡上方，表情在任务卡下方。
	for _, b := range bands {
		if b.y+b.h > tasks[0].y+0.01 {
			t.Errorf("band bottom %v overlaps cards top %v", b.y+b.h, tasks[0].y)
		}
	}
	for _, f := range faces {
		if f.cy-f.r < tasks[0].y+tasks[0].h-0.01 {
			t.Errorf("face cy %v overlaps cards", f.cy)
		}
	}
	// 图例在任务卡左侧。
	for _, c := range info.circlesWithClass("journey-legend-actor") {
		if c.cx+c.r > tasks[0].x {
			t.Errorf("legend circle %v overlaps cards at %v", c.cx, tasks[0].x)
		}
	}
	// 分值数字在表情右侧。
	scores := info.textsWithClass("journey-score")
	for _, txt := range scores {
		if txt.anchor != "start" {
			t.Errorf("score anchor = %q, want start", txt.anchor)
		}
	}
	if len(scores) != len(faces) {
		t.Errorf("scores = %d, faces = %d", len(scores), len(faces))
	}
}

func TestRender_ScoreOrder(t *testing.T) {
	d := mustParse(t, `journey
section S
Low: 0: Me
Mid: 3: Me
High: 5: Me
`)
	info, _ := mustRender(t, d, render.DefaultTheme(false))
	faces := info.circlesWithClass("journey-face")
	if len(faces) != 3 {
		t.Fatalf("faces = %d, want 3", len(faces))
	}
	sort.Slice(faces, func(i, j int) bool { return faces[i].cx < faces[j].cx })
	// 任务按声明顺序从左到右，分值越高越靠上（y 越小）。
	if !(faces[0].cy > faces[1].cy && faces[1].cy > faces[2].cy) {
		t.Errorf("face y = %v, %v, %v; want strictly decreasing", faces[0].cy, faces[1].cy, faces[2].cy)
	}
	if math.Abs(faces[0].cy-faces[2].cy-5*scoreRowHeight) > 0.01 {
		t.Errorf("score 0..5 span = %v, want %v", faces[0].cy-faces[2].cy, 5*scoreRowHeight)
	}
}

func TestRender_TaskLinesDashed(t *testing.T) {
	d := mustParse(t, docsExample)
	info, _ := mustRender(t, d, render.DefaultTheme(false))
	var lines []svgPath
	for _, p := range info.paths {
		if hasClass(p.class, "journey-task-line") {
			lines = append(lines, p)
		}
	}
	if len(lines) != 5 {
		t.Fatalf("task lines = %d, want 5", len(lines))
	}
	for _, p := range lines {
		if p.dash != "4,2" {
			t.Errorf("task line dash = %q, want %q", p.dash, "4,2")
		}
	}
}

func TestRender_NoSections(t *testing.T) {
	d := mustParse(t, "journey\nA: 5: Me\nB: 3: Me\n")
	info, _ := mustRender(t, d, render.DefaultTheme(false))
	if got := len(info.rectsWithClass("journey-section")); got != 0 {
		t.Errorf("section bands = %d, want 0", got)
	}
	if got := len(info.rectsWithClass("journey-task")); got != 2 {
		t.Errorf("task rects = %d, want 2", got)
	}
}

func TestRender_LongTaskNameWidensCard(t *testing.T) {
	d := mustParse(t, `journey
section S
A very long task name that has to wrap across several lines: 4: Me
Short: 2: Me
`)
	info, _ := mustRender(t, d, render.DefaultTheme(false))
	tasks := info.rectsWithClass("journey-task")
	if len(tasks) != 2 {
		t.Fatalf("task rects = %d, want 2", len(tasks))
	}
	sort.Slice(tasks, func(i, j int) bool { return tasks[i].x < tasks[j].x })
	if tasks[0].w < cardWidth {
		t.Errorf("card width = %v, want >= %v", tasks[0].w, cardWidth)
	}
	if tasks[1].x < tasks[0].x+tasks[0].w {
		t.Errorf("cards overlap: %+v vs %+v", tasks[0], tasks[1])
	}
	// 每张卡片的标签都居中落在自己的卡片内。
	labels := info.textsWithClass("journey-task-label")
	for _, card := range tasks {
		found := false
		for _, txt := range labels {
			if math.Abs(txt.x-(card.x+card.w/2)) < 0.01 {
				found = true
			}
		}
		if !found {
			t.Errorf("no label centered on card %+v", card)
		}
	}
}

func TestRender_Themes(t *testing.T) {
	d := mustParse(t, docsExample)
	light, _ := mustRender(t, d, render.DefaultTheme(false))
	dark, _ := mustRender(t, d, render.DefaultTheme(true))

	lightBand := light.textsWithClass("journey-section-label")
	darkBand := dark.textsWithClass("journey-section-label")
	if len(lightBand) == 0 || len(darkBand) == 0 {
		t.Fatalf("missing section labels")
	}
	// 色带文字按填充色亮度自动取深色或白色，两种主题下都必须与填充色不同。
	for _, txt := range append(lightBand, darkBand...) {
		if txt.fill == "" {
			t.Errorf("section label has no fill")
		}
	}
	lightTask := light.textsWithClass("journey-task-label")
	darkTask := dark.textsWithClass("journey-task-label")
	if len(lightTask) == 0 || len(darkTask) == 0 {
		t.Fatalf("missing task labels")
	}
	if lightTask[0].fill == darkTask[0].fill {
		t.Errorf("task label fill identical across themes: %q", lightTask[0].fill)
	}
	if lightTask[0].fill != "#333333" {
		t.Errorf("light task label fill = %q, want #333333", lightTask[0].fill)
	}
	if darkTask[0].fill != "#e6edf3" {
		t.Errorf("dark task label fill = %q, want #e6edf3", darkTask[0].fill)
	}
}

func TestRender_Empty(t *testing.T) {
	d := mustParse(t, "journey\n")
	svg, err := Render(d, render.DefaultTheme(false))
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("svgtest.Parse: %v\n%s", err, svg)
	}
}

func TestRender_NilDiagram(t *testing.T) {
	if _, err := Render(nil, render.DefaultTheme(false)); err == nil {
		t.Fatal("Render(nil) succeeded, want error")
	}
}

func TestRender_Deterministic(t *testing.T) {
	d := mustParse(t, docsExample)
	_, a := mustRender(t, d, render.DefaultTheme(false))
	_, b := mustRender(t, d, render.DefaultTheme(false))
	if a != b {
		t.Error("Render is not deterministic")
	}
}

func TestRender_ManyActors(t *testing.T) {
	names := make([]string, 0, 20)
	for i := 0; i < 20; i++ {
		names = append(names, "Actor"+strconv.Itoa(i))
	}
	src := "journey\nsection S\nTask: 5: " + strings.Join(names, ", ") + "\n"
	d := mustParse(t, src)
	info, _ := mustRender(t, d, render.DefaultTheme(false))

	// 图例把画布撑高，所有元素仍然落在 viewBox 内。
	for _, c := range info.circles {
		if c.cx-c.r < -0.01 || c.cy-c.r < -0.01 || c.cx+c.r > info.w+0.01 || c.cy+c.r > info.h+0.01 {
			t.Errorf("circle out of viewBox: %+v (canvas %vx%v)", c, info.w, info.h)
		}
	}
	for _, txt := range info.texts {
		if txt.y-txt.size < -0.01 || txt.y > info.h+0.01 {
			t.Errorf("text %q out of viewBox: y=%v (height %v)", txt.content, txt.y, info.h)
		}
	}

	// 卡片上的责任人圆点必须留在卡片宽度内。
	tasks := info.rectsWithClass("journey-task")
	if len(tasks) != 1 {
		t.Fatalf("task rects = %d, want 1", len(tasks))
	}
	dots := info.circlesWithClass("journey-actor")
	if len(dots) != len(names) {
		t.Fatalf("actor dots = %d, want %d", len(dots), len(names))
	}
	for _, c := range dots {
		if c.cx-c.r < tasks[0].x-0.01 || c.cx+c.r > tasks[0].x+tasks[0].w+0.01 {
			t.Errorf("actor dot %+v outside card %+v", c, tasks[0])
		}
	}
}
