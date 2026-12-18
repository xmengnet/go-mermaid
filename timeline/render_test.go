package timeline

import (
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/xmengnet/go-mermaid/internal/svgtest"
	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

const docsBasic = `timeline
    title History of Social Media Platform
    2002 : LinkedIn
    2004 : Facebook : Google
    2005 : YouTube
    2006 : Twitter
`

const docsSections = `timeline
    title Timeline of Industrial Revolution
    section 17th-20th century
        Industry 1.0 : Machinery, Water power, Steam <br>power
        Industry 2.0 : Electricity, Internal combustion engine, Mass production
        Industry 3.0 : Electronics, Computers, Automation
    section 21st century
        Industry 4.0 : Internet, Robotics, Internet of Things
        Industry 5.0 : Artificial intelligence, Big data, 3D printing
`

const docsBrEvents = `timeline
    title England's History Timeline
    section Stone Age
      7600 BC : Britain's oldest known house was built in Orkney, Scotland
      6000 BC : Sea levels rise and Britain becomes an island.<br> The people who live here are hunter-gatherers.
    section Bronze Age
      2300 BC : People arrive from Europe and settle in Britain. <br>They bring farming and metalworking.
              : New styles of pottery and ways of burying the dead appear.
      2200 BC : The last major building works are completed at Stonehenge.<br> People now bury their dead in stone circles.
              : The first metal objects are made in Britain.<br>Some other nice things happen.
`

func mustRenderTimeline(t *testing.T, d *Diagram, th render.Theme) string {
	t.Helper()
	svg, err := Render(d, th)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("svgtest.Parse: %v\n%s", err, svg)
	}
	return svg
}

// --- 测试用的 SVG 解析（测试里渲染器不使用 transform，坐标都是绝对值） ---

type svgRect struct {
	x, y, w, h   float64
	fill, stroke string
	class        string
	data         map[string]string
}

type svgText struct {
	x, y, size    float64
	anchor        string
	fill, family  string
	weight, class string
	content       string
	data          map[string]string
}

type svgPath struct {
	d, stroke, dash, class string
}

type svgPolygon struct {
	points      []render.Point
	fill, class string
}

type svgCircle struct {
	cx, cy, r   float64
	fill, class string
}

type svgInfo struct {
	minX, minY, w, h float64
	rects            []svgRect
	texts            []svgText
	paths            []svgPath
	polygons         []svgPolygon
	circles          []svgCircle
}

func inspectSVG(t *testing.T, svg string) *svgInfo {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(svg))
	info := &svgInfo{}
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
				info.minX, info.minY, info.w, info.h = f[0], f[1], f[2], f[3]
			case "rect":
				info.rects = append(info.rects, svgRect{
					x: numAttr(t, attrs, "x"), y: numAttr(t, attrs, "y"),
					w: numAttr(t, attrs, "width"), h: numAttr(t, attrs, "height"),
					fill: attrs["fill"], stroke: attrs["stroke"],
					class: attrs["class"], data: dataAttrs(attrs),
				})
			case "text":
				info.texts = append(info.texts, svgText{
					x: numAttr(t, attrs, "x"), y: numAttr(t, attrs, "y"),
					size:   numAttr(t, attrs, "font-size"),
					anchor: attrs["text-anchor"], fill: attrs["fill"],
					family: attrs["font-family"], weight: attrs["font-weight"],
					class: attrs["class"], data: dataAttrs(attrs),
				})
				curText = len(info.texts) - 1
			case "path":
				info.paths = append(info.paths, svgPath{
					d: attrs["d"], stroke: attrs["stroke"],
					dash: attrs["stroke-dasharray"], class: attrs["class"],
				})
			case "polygon":
				info.polygons = append(info.polygons, svgPolygon{
					points: parsePointList(t, attrs["points"]),
					fill:   attrs["fill"], class: attrs["class"],
				})
			case "circle":
				info.circles = append(info.circles, svgCircle{
					cx: numAttr(t, attrs, "cx"), cy: numAttr(t, attrs, "cy"),
					r: numAttr(t, attrs, "r"), fill: attrs["fill"], class: attrs["class"],
				})
			}
		case xml.CharData:
			if curText >= 0 {
				info.texts[curText].content += string(e)
			}
		case xml.EndElement:
			if e.Name.Local == "text" {
				curText = -1
			}
		}
	}
	if info.w <= 0 || info.h <= 0 {
		t.Fatalf("invalid viewBox %+v", info)
	}
	return info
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

func dataAttrs(attrs map[string]string) map[string]string {
	if len(attrs) == 0 {
		return nil
	}
	out := map[string]string{}
	for k, v := range attrs {
		if strings.HasPrefix(k, "data-") {
			out[strings.TrimPrefix(k, "data-")] = v
		}
	}
	return out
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

func (info *svgInfo) textsWithClass(name string) []svgText {
	var out []svgText
	for _, txt := range info.texts {
		if hasClass(txt.class, name) {
			out = append(out, txt)
		}
	}
	return out
}

func (info *svgInfo) pathsWithClass(name string) []svgPath {
	var out []svgPath
	for _, p := range info.paths {
		if hasClass(p.class, name) {
			out = append(out, p)
		}
	}
	return out
}

func dataInt(t *testing.T, m map[string]string, key string) int {
	t.Helper()
	v, ok := m[key]
	if !ok {
		t.Fatalf("missing data-%s in %v", key, m)
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		t.Fatalf("data-%s=%q: %v", key, v, err)
	}
	return n
}

func sortRectsByX(rs []svgRect) {
	sort.Slice(rs, func(i, j int) bool { return rs[i].x < rs[j].x })
}

func sortTextsByY(ts []svgText) {
	sort.Slice(ts, func(i, j int) bool { return ts[i].y < ts[j].y })
}

// textBounds 用与渲染器相同的 text.Measure 估算文本的包围盒；
// 行高上下界取字号的近似值，用来判断文字是否落在 viewBox 内。
func textBounds(txt svgText) (left, right, top, bottom float64) {
	st := text.Style{
		Family: txt.family,
		Size:   txt.size,
		Bold:   txt.weight != "" && txt.weight != "normal",
	}
	w := text.Measure(txt.content, st)
	switch txt.anchor {
	case "start":
		left, right = txt.x, txt.x+w
	case "end":
		left, right = txt.x-w, txt.x
	default:
		left, right = txt.x-w/2, txt.x+w/2
	}
	top = txt.y - txt.size*0.8
	bottom = txt.y + txt.size*0.3
	return left, right, top, bottom
}

func checkTextsInsideViewBox(t *testing.T, info *svgInfo) {
	t.Helper()
	const tol = 1.0
	right := info.minX + info.w
	bottom := info.minY + info.h
	for _, txt := range info.texts {
		left, r, top, b := textBounds(txt)
		if left < info.minX-tol || r > right+tol || top < info.minY-tol || b > bottom+tol {
			t.Errorf("text %q at (%.1f,%.1f) size %.1f bounds [%.1f..%.1f]x[%.1f..%.1f] outside viewBox [%.1f..%.1f]x[%.1f..%.1f]",
				txt.content, txt.x, txt.y, txt.size, left, r, top, b,
				info.minX, right, info.minY, bottom)
		}
	}
}

func rectsOverlap(a, b svgRect) bool {
	const eps = 1e-6
	return a.x < b.x+b.w-eps && b.x < a.x+a.w-eps &&
		a.y < b.y+b.h-eps && b.y < a.y+a.h-eps
}

func unequal(a, b float64) bool { return math.Abs(a-b) > 1e-6 }

// --- 渲染测试 ---

func TestRender_SVGSubsetAndThemes(t *testing.T) {
	cases := []struct {
		name string
		src  string
		dark bool
		cfg  Config
	}{
		{"basic", docsBasic, false, Config{}},
		{"basic-dark", docsBasic, true, Config{}},
		{"sections", docsSections, false, Config{}},
		{"sections-dark", docsSections, true, Config{}},
		{"br-events", docsBrEvents, false, Config{}},
		{"br-events-dark", docsBrEvents, true, Config{}},
		{"disable-multicolor", docsBasic, false, Config{DisableMulticolor: true}},
		{"padding", docsBrEvents, false, Config{Padding: 24}},
		{"td-direction", "timeline TD\n  A : x\n  B : y\n", false, Config{}},
		{"empty-events", "timeline\n  2002 :\n  2003 : a :\n  2004 : x\n", false, Config{}},
		{"semicolons", "timeline\n  title ;my;title;\n  ;ta;sk1;: ;ev;ent1; : ;ev;ent2;\n", false, Config{}},
		{"sections-only", "timeline\n  section A\n  section B\n", false, Config{}},
		{"empty", "timeline\n", false, Config{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d, err := Parse(c.src)
			if err != nil {
				t.Fatal(err)
			}
			d.Config = c.cfg
			th := render.DefaultTheme(c.dark)
			svg := mustRenderTimeline(t, d, th)
			for _, banned := range []string{"<filter", "<foreignObject", "<style", "<marker", "<clipPath", "<use", "<image"} {
				if strings.Contains(svg, banned) {
					t.Errorf("SVG contains banned markup %q", banned)
				}
			}
			info := inspectSVG(t, svg)
			if info.w <= 0 || info.h <= 0 {
				t.Errorf("viewBox = %v x %v", info.w, info.h)
			}
		})
	}
}

func TestRender_ExampleFile(t *testing.T) {
	src, err := os.ReadFile("../examples/timeline.mmd")
	if err != nil {
		t.Fatal(err)
	}
	d, err := Parse(string(src))
	if err != nil {
		t.Fatalf("Parse example: %v", err)
	}
	if len(d.Sections) != 3 {
		t.Errorf("example sections = %d, want 3", len(d.Sections))
	}
	if len(d.Tasks) != 5 {
		t.Errorf("example periods = %d, want 5", len(d.Tasks))
	}
	for i, task := range d.Tasks {
		if n := len(task.Events); n < 1 || n > 3 {
			t.Errorf("period %d has %d events, want 1..3", i, n)
		}
	}
	for _, dark := range []bool{false, true} {
		svg := mustRenderTimeline(t, d, render.DefaultTheme(dark))
		info := inspectSVG(t, svg)
		checkTextsInsideViewBox(t, info)
		if got := len(info.rectsWithClass("timeline-section")); got != 3 {
			t.Errorf("dark=%v: section bands = %d, want 3", dark, got)
		}
		if got := len(info.rectsWithClass("timeline-period")); got != 5 {
			t.Errorf("dark=%v: period cards = %d, want 5", dark, got)
		}
	}
}

func TestRender_TextInsideViewBox(t *testing.T) {
	sources := []string{
		docsBasic,
		docsSections,
		docsBrEvents,
		`timeline
  title A Rather Long Timeline Title That Should Still Fit Inside The View Box
  section Long Section Name <br> With Two Lines
    A very long period label that needs wrapping across several lines
      : a very long event text that also wraps and needs <br/> a forced break : short
  section Another Section
    Second Period : only event
`,
		"timeline\n  2002 : a : b : c\n  2003 : x<br>y<br/>z\n  2004 :\n",
	}
	for i, src := range sources {
		for _, dark := range []bool{false, true} {
			d, err := Parse(src)
			if err != nil {
				t.Fatalf("source %d: %v", i, err)
			}
			svg := mustRenderTimeline(t, d, render.DefaultTheme(dark))
			info := inspectSVG(t, svg)
			if len(info.texts) == 0 {
				t.Fatalf("source %d: no text elements", i)
			}
			for _, txt := range info.texts {
				if strings.TrimSpace(txt.content) == "" {
					t.Errorf("source %d: empty text element", i)
				}
			}
			checkTextsInsideViewBox(t, info)
		}
	}
}

func TestRender_SectionBandsSpanColumnsContiguously(t *testing.T) {
	src := `timeline
    title Band Test
    section Foundations
        Jan : Kickoff : Plan
        Feb : Build
    section Growth
        Mar : Launch : Users : Metrics
    section Scale
        Apr : Expand
`
	d := mustParse(t, src)
	info := inspectSVG(t, mustRenderTimeline(t, d, render.DefaultTheme(false)))

	bands := info.rectsWithClass("timeline-section")
	if len(bands) != 3 {
		t.Fatalf("section bands = %d, want 3", len(bands))
	}
	sortRectsByX(bands)
	periods := info.rectsWithClass("timeline-period")
	events := info.rectsWithClass("timeline-event")

	for si, band := range bands {
		if got := dataInt(t, band.data, "section"); got != si {
			t.Errorf("band[%d] data-section = %d, want %d", si, got, si)
		}
		if band.h <= 0 || band.w <= 0 {
			t.Errorf("band[%d] has non-positive size: %+v", si, band)
		}
		if band.y != bands[0].y || unequal(band.h, bands[0].h) {
			t.Errorf("band[%d] not aligned with band[0]: y=%.2f h=%.2f vs y=%.2f h=%.2f",
				si, band.y, band.h, bands[0].y, bands[0].h)
		}

		// 色带必须恰好覆盖本 section 的全部列（包括列之间的空隙）：
		// 左边缘等于第一列左边缘，右边缘等于最后一列右边缘。
		minX, maxRight := math.Inf(1), math.Inf(-1)
		count := 0
		for _, r := range periods {
			if dataInt(t, r.data, "section") != si {
				continue
			}
			count++
			minX = math.Min(minX, r.x)
			maxRight = math.Max(maxRight, r.x+r.w)
		}
		if count == 0 {
			t.Fatalf("section %d has no period cards", si)
		}
		for _, r := range events {
			if dataInt(t, r.data, "section") != si {
				continue
			}
			if r.x < minX-1e-6 || r.x+r.w > maxRight+1e-6 {
				t.Errorf("section %d event card [%.2f..%.2f] outside its columns [%.2f..%.2f]",
					si, r.x, r.x+r.w, minX, maxRight)
			}
		}
		if math.Abs(band.x-minX) > 0.01 || math.Abs((band.x+band.w)-maxRight) > 0.01 {
			t.Errorf("band[%d] = [%.2f..%.2f], want exactly its columns [%.2f..%.2f]",
				si, band.x, band.x+band.w, minX, maxRight)
		}
		if count < 2 && band.w <= 0 {
			t.Errorf("band[%d] width not positive", si)
		}

		// 相邻色带不能重叠。
		if si+1 < len(bands) && band.x+band.w > bands[si+1].x+1e-6 {
			t.Errorf("band[%d] right %.2f overlaps band[%d] left %.2f",
				si, band.x+band.w, si+1, bands[si+1].x)
		}
	}

	// 每个 section 的标题文字都在对应色带里。
	texts := info.textsWithClass("timeline-section-text")
	if len(texts) != 3 {
		t.Fatalf("section texts = %d, want 3", len(texts))
	}
	wantTitles := []string{"Foundations", "Growth", "Scale"}
	for _, txt := range texts {
		sec := dataInt(t, txt.data, "section")
		if sec < 0 || sec >= len(wantTitles) {
			t.Errorf("section text data-section = %d", sec)
			continue
		}
		if txt.content != wantTitles[sec] {
			t.Errorf("section %d text = %q, want %q", sec, txt.content, wantTitles[sec])
		}
	}
}

func TestRender_EventCardsRowAlignedAndNonOverlapping(t *testing.T) {
	src := `timeline
    section Alpha
        P1 : short : two<br/>lines : three<br/>line<br/>event
        P2 : only-one
        P3 : one : second event with <br/> break
    section Beta
        P4 : a : b : c
`
	d := mustParse(t, src)
	info := inspectSVG(t, mustRenderTimeline(t, d, render.DefaultTheme(false)))
	events := info.rectsWithClass("timeline-event")
	if len(events) != 9 {
		t.Fatalf("event cards = %d, want 9", len(events))
	}

	byRow := map[int][]svgRect{}
	byCol := map[int][]svgRect{}
	for _, r := range events {
		row := dataInt(t, r.data, "row")
		col := dataInt(t, r.data, "col")
		byRow[row] = append(byRow[row], r)
		byCol[col] = append(byCol[col], r)
	}
	if len(byRow) != 3 {
		t.Fatalf("event rows = %d, want 3", len(byRow))
	}
	rowHeights := map[int]float64{}
	rowY := map[int]float64{}

	// 同一行的卡片顶对齐、等高，按列从左到右且互不重叠。
	for row, rs := range byRow {
		sortRectsByX(rs)
		rowHeights[row] = rs[0].h
		rowY[row] = rs[0].y
		prevCol := -1
		for i, r := range rs {
			if unequal(r.y, rs[0].y) || unequal(r.h, rs[0].h) {
				t.Errorf("row %d card %d not aligned: y=%.2f h=%.2f (first y=%.2f h=%.2f)",
					row, i, r.y, r.h, rs[0].y, rs[0].h)
			}
			col := dataInt(t, r.data, "col")
			if col <= prevCol {
				t.Errorf("row %d cards not ordered by column: %d after %d", row, col, prevCol)
			}
			prevCol = col
			if i > 0 && rs[i-1].x+rs[i-1].w > r.x+1e-6 {
				t.Errorf("row %d cards overlap: [%.2f..%.2f] and [%.2f..%.2f]",
					row, rs[i-1].x, rs[i-1].x+rs[i-1].w, r.x, r.x+r.w)
			}
		}
	}

	// 行自上而下排列且不同高度的行不重叠；含 3 行文本的行更高。
	if !(rowY[0] < rowY[1] && rowY[1] < rowY[2]) {
		t.Errorf("row y positions not increasing: %v", rowY)
	}
	if !(rowHeights[0] < rowHeights[1] && rowHeights[1] < rowHeights[2]) {
		t.Errorf("row heights should grow with wrapped line count: %v", rowHeights)
	}
	for row := 0; row < 2; row++ {
		if rowY[row]+rowHeights[row] > rowY[row+1]+1e-6 {
			t.Errorf("row %d bottom %.2f overlaps row %d top %.2f",
				row, rowY[row]+rowHeights[row], row+1, rowY[row+1])
		}
	}

	// 同一列的卡片按行排列且互不重叠。
	for col, rs := range byCol {
		sort.Slice(rs, func(i, j int) bool { return rs[i].y < rs[j].y })
		for i := 1; i < len(rs); i++ {
			if rs[i-1].y+rs[i-1].h > rs[i].y+1e-6 {
				t.Errorf("col %d events overlap vertically: [%.2f..%.2f] and [%.2f..%.2f]",
					col, rs[i-1].y, rs[i-1].y+rs[i-1].h, rs[i].y, rs[i].y+rs[i].h)
			}
		}
	}

	// 任意两张事件卡片都不应在二维上重叠（含跨行列比对）。
	for i := 0; i < len(events); i++ {
		for j := i + 1; j < len(events); j++ {
			if rectsOverlap(events[i], events[j]) {
				t.Errorf("event cards overlap: %+v and %+v", events[i], events[j])
			}
		}
	}

	// 事件卡片与同一列的 period 卡片同宽同 x。
	for _, p := range info.rectsWithClass("timeline-period") {
		col := dataInt(t, p.data, "col")
		for _, e := range byCol[col] {
			if unequal(e.x, p.x) || unequal(e.w, p.w) {
				t.Errorf("col %d event card x/w = (%.2f,%.2f), period card = (%.2f,%.2f)",
					col, e.x, e.w, p.x, p.w)
			}
		}
	}
}

func TestRender_PeriodOrderLeftToRight(t *testing.T) {
	check := func(t *testing.T, src string, wantCols int) {
		d := mustParse(t, src)
		info := inspectSVG(t, mustRenderTimeline(t, d, render.DefaultTheme(false)))
		periods := info.rectsWithClass("timeline-period")
		if len(periods) != wantCols || wantCols != len(d.Tasks) {
			t.Fatalf("period cards = %d, tasks = %d, want %d", len(periods), len(d.Tasks), wantCols)
		}
		// 按 x 从左到右排序后，data-col 必须严格递增 0..n-1，且卡片不重叠。
		sortRectsByX(periods)
		for i, r := range periods {
			if col := dataInt(t, r.data, "col"); col != i {
				t.Errorf("period card %d (x=%.2f) has data-col=%d, want %d", i, r.x, col, i)
			}
			if i > 0 && periods[i-1].x+periods[i-1].w > r.x+1e-6 {
				t.Errorf("period cards %d and %d overlap", i-1, i)
			}
			if i > 0 && !(r.x > periods[i-1].x) {
				t.Errorf("period x not strictly increasing: %.2f then %.2f", periods[i-1].x, r.x)
			}
		}
	}
	check(t, docsBasic, 4)
	check(t, docsSections, 5)
	check(t, "timeline\n  2001 : a\n  2002 : b\n  2003 : c\n  2004 : d\n  2005 : e\n", 5)
}

func TestRender_ConfigColorsAndPadding(t *testing.T) {
	palette := render.DefaultTheme(false).Palette

	t.Run("multicolor", func(t *testing.T) {
		d := mustParse(t, "timeline\n  2001 : a\n  2002 : b\n  2003 : c\n")
		info := inspectSVG(t, mustRenderTimeline(t, d, render.DefaultTheme(false)))
		events := info.rectsWithClass("timeline-event")
		sort.Slice(events, func(i, j int) bool {
			return dataInt(t, events[i].data, "col") < dataInt(t, events[j].data, "col")
		})
		if len(events) != 3 {
			t.Fatalf("events = %d", len(events))
		}
		for i, r := range events {
			if r.fill != palette[i%len(palette)] {
				t.Errorf("col %d fill = %q, want palette[%d] = %q", i, r.fill, i, palette[i%len(palette)])
			}
		}
		// period 卡片与同列事件同色。
		for _, p := range info.rectsWithClass("timeline-period") {
			col := dataInt(t, p.data, "col")
			if p.fill != events[col].fill {
				t.Errorf("col %d period fill %q != event fill %q", col, p.fill, events[col].fill)
			}
		}

		// DisableMulticolor：全部使用第一个颜色。
		d.Config.DisableMulticolor = true
		info = inspectSVG(t, mustRenderTimeline(t, d, render.DefaultTheme(false)))
		events = info.rectsWithClass("timeline-event")
		for i, r := range events {
			if r.fill != palette[0] {
				t.Errorf("disableMulticolor col %d fill = %q, want %q", i, r.fill, palette[0])
			}
		}
	})

	t.Run("sections-keep-section-colors", func(t *testing.T) {
		d := mustParse(t, `timeline
  section First
    P1 : a
    P2 : b
  section Second
    P3 : c
`)
		d.Config.DisableMulticolor = true
		info := inspectSVG(t, mustRenderTimeline(t, d, render.DefaultTheme(false)))
		for _, r := range info.rectsWithClass("timeline-event") {
			sec := dataInt(t, r.data, "section")
			if want := palette[sec%len(palette)]; r.fill != want {
				t.Errorf("section %d event fill = %q, want %q", sec, r.fill, want)
			}
		}
	})

	t.Run("custom-palette-cycles", func(t *testing.T) {
		d := mustParse(t, "timeline\n  2001 : a\n  2002 : b\n  2003 : c\n  2004 : d\n")
		th := render.DefaultTheme(false)
		th.Palette = []string{"#112233", "#445566"}
		info := inspectSVG(t, mustRenderTimeline(t, d, th))
		events := info.rectsWithClass("timeline-event")
		sort.Slice(events, func(i, j int) bool {
			return dataInt(t, events[i].data, "col") < dataInt(t, events[j].data, "col")
		})
		want := []string{"#112233", "#445566", "#112233", "#445566"}
		for i, r := range events {
			if r.fill != want[i] {
				t.Errorf("col %d fill = %q, want %q", i, r.fill, want[i])
			}
		}
	})

	t.Run("padding", func(t *testing.T) {
		src := "timeline\n  A : one\n  B : two\n  C : three\n"
		renderWith := func(p float64) *svgInfo {
			d := mustParse(t, src)
			d.Config.Padding = p
			return inspectSVG(t, mustRenderTimeline(t, d, render.DefaultTheme(false)))
		}
		info20 := renderWith(20)
		info60 := renderWith(60)
		if got := info60.w - info20.w; math.Abs(got-80) > 0.01 {
			t.Errorf("padding +40 should widen viewBox by 80, got %.2f", got)
		}
		if got := info60.h - info20.h; math.Abs(got-80) > 0.01 {
			t.Errorf("padding +40 should heighten viewBox by 80, got %.2f", got)
		}
		info0 := renderWith(0)
		info50 := renderWith(50)
		if unequal(info0.w, info50.w) || unequal(info0.h, info50.h) {
			t.Errorf("zero Padding should equal default 50: (%.2f,%.2f) vs (%.2f,%.2f)",
				info0.w, info0.h, info50.w, info50.h)
		}
	})
}

func contrastRatio(a, b string) float64 {
	la, oka := relativeLuminance(a)
	lb, okb := relativeLuminance(b)
	if !oka || !okb {
		return 0
	}
	hi, lo := math.Max(la, lb), math.Min(la, lb)
	return (hi + 0.05) / (lo + 0.05)
}

func TestRender_DarkThemeReadability(t *testing.T) {
	// 所有默认调色板颜色上的自动文字颜色都要有足够对比度。
	for _, dark := range []bool{false, true} {
		th := render.DefaultTheme(dark)
		for _, c := range th.Palette {
			txt := contrastText(c)
			if ratio := contrastRatio(c, txt); ratio < 3.0 {
				t.Errorf("dark=%v: contrast(%s, %s) = %.2f < 3.0", dark, c, txt, ratio)
			}
		}
	}

	for _, dark := range []bool{false, true} {
		for _, src := range []string{docsBasic, docsSections, docsBrEvents} {
			d := mustParse(t, src)
			th := render.DefaultTheme(dark)
			info := inspectSVG(t, mustRenderTimeline(t, d, th))
			checkTextsInsideViewBox(t, info)

			cardFill := map[[2]int]string{}
			for _, r := range info.rectsWithClass("timeline-event") {
				key := [2]int{dataInt(t, r.data, "col"), dataInt(t, r.data, "row")}
				cardFill[key] = r.fill
			}
			textCount := 0
			for _, txt := range info.textsWithClass("timeline-event-text") {
				key := [2]int{dataInt(t, txt.data, "col"), dataInt(t, txt.data, "row")}
				fill, ok := cardFill[key]
				if !ok {
					t.Errorf("dark=%v: event text without card for col/row %v", dark, key)
					continue
				}
				if ratio := contrastRatio(fill, txt.fill); ratio < 3.0 {
					t.Errorf("dark=%v: event text fill %q on card %q has contrast %.2f < 3.0",
						dark, txt.fill, fill, ratio)
				}
				textCount++
			}
			if textCount == 0 {
				t.Errorf("dark=%v: no event texts found", dark)
			}

			// 坐标轴与连接线取主题描边色，卡片里的文字不会用背景色。
			axis := info.pathsWithClass("timeline-axis")
			if len(axis) != 1 {
				t.Errorf("dark=%v: axis paths = %d, want 1", dark, len(axis))
			} else if axis[0].stroke != th.LineStroke {
				t.Errorf("dark=%v: axis stroke = %q, want %q", dark, axis[0].stroke, th.LineStroke)
			}
			if len(info.polygons) == 0 {
				t.Errorf("dark=%v: axis arrow polygon missing", dark)
			}
		}
	}
}

func TestRender_StructureAndDecorations(t *testing.T) {
	d := mustParse(t, docsBasic)
	info := inspectSVG(t, mustRenderTimeline(t, d, render.DefaultTheme(false)))

	if got := len(info.rectsWithClass("timeline-section")); got != 0 {
		t.Errorf("no-section diagram has %d section bands", got)
	}
	if got := len(info.rectsWithClass("timeline-period")); got != 4 {
		t.Errorf("period cards = %d, want 4", got)
	}
	if got := len(info.rectsWithClass("timeline-event")); got != 5 {
		t.Errorf("event cards = %d, want 5", got)
	}
	if got := len(info.textsWithClass("timeline-title")); got != 1 {
		t.Errorf("title texts = %d, want 1", got)
	}
	title := info.textsWithClass("timeline-title")[0]
	if title.content != "History of Social Media Platform" {
		t.Errorf("title = %q", title.content)
	}
	if !(title.y < info.rectsWithClass("timeline-period")[0].y) {
		t.Errorf("title y %.2f should be above period cards", title.y)
	}
	connectors := info.pathsWithClass("timeline-connector")
	if len(connectors) != 4 {
		t.Errorf("connectors = %d, want one per task with events (4)", len(connectors))
	}
	for _, p := range connectors {
		if p.dash == "" {
			t.Errorf("connector path missing stroke-dasharray: %+v", p)
		}
	}
	if got := len(info.circles); got != 4 {
		t.Errorf("axis markers = %d, want 4", got)
	}
	axis := info.pathsWithClass("timeline-axis")
	if len(axis) != 1 {
		t.Fatalf("axis paths = %d, want 1", len(axis))
	}
	// 时间轴在所有卡片下方。
	axisY := 0.0
	if len(info.polygons) > 0 && len(info.polygons[0].points) > 0 {
		axisY = info.polygons[0].points[0].Y
	}
	for _, r := range info.rectsWithClass("timeline-event") {
		if axisY <= r.y+r.h {
			t.Errorf("axis y %.2f should be below event card bottom %.2f", axisY, r.y+r.h)
		}
	}
}

func TestRender_EmptyEventsAndEmptySections(t *testing.T) {
	t.Run("nil-diagram", func(t *testing.T) {
		if _, err := Render(nil, render.DefaultTheme(false)); err == nil {
			t.Fatal("Render(nil) should return error")
		}
	})

	t.Run("empty-diagram", func(t *testing.T) {
		d := mustParse(t, "timeline\n")
		svg, err := Render(d, render.DefaultTheme(false))
		if err != nil {
			t.Fatal(err)
		}
		if svg != render.EmptySVG() {
			t.Errorf("empty timeline should render EmptySVG, got %q", svg)
		}
		if _, err := svgtest.Parse([]byte(svg)); err != nil {
			t.Fatalf("EmptySVG: %v", err)
		}
	})

	t.Run("sections-without-tasks", func(t *testing.T) {
		d := mustParse(t, "timeline\n  section First\n  section Second\n")
		info := inspectSVG(t, mustRenderTimeline(t, d, render.DefaultTheme(false)))
		bands := info.rectsWithClass("timeline-section")
		if len(bands) != 2 {
			t.Fatalf("bands = %d, want 2", len(bands))
		}
		sortRectsByX(bands)
		if bands[0].x+bands[0].w > bands[1].x+1e-6 {
			t.Errorf("empty section bands overlap")
		}
		if len(info.rectsWithClass("timeline-period")) != 0 || len(info.rectsWithClass("timeline-event")) != 0 {
			t.Errorf("empty sections should not draw period/event cards")
		}
		checkTextsInsideViewBox(t, info)
	})

	t.Run("periods-without-events", func(t *testing.T) {
		d := mustParse(t, "timeline\n  2001\n  2002\n")
		info := inspectSVG(t, mustRenderTimeline(t, d, render.DefaultTheme(false)))
		if got := len(info.rectsWithClass("timeline-period")); got != 2 {
			t.Errorf("period cards = %d, want 2", got)
		}
		if got := len(info.rectsWithClass("timeline-event")); got != 0 {
			t.Errorf("event cards = %d, want 0", got)
		}
		if got := len(info.pathsWithClass("timeline-connector")); got != 0 {
			t.Errorf("connectors = %d, want 0", got)
		}
		checkTextsInsideViewBox(t, info)
	})

	t.Run("empty-event-cards", func(t *testing.T) {
		d := mustParse(t, "timeline\n  2001 : ok :\n  2002 :  : later\n")
		info := inspectSVG(t, mustRenderTimeline(t, d, render.DefaultTheme(false)))
		events := info.rectsWithClass("timeline-event")
		if len(events) != 4 {
			t.Fatalf("event cards = %d, want 4 (including empty events)", len(events))
		}
		for _, r := range events {
			if r.w <= 0 || r.h <= 0 {
				t.Errorf("empty event card has non-positive size: %+v", r)
			}
		}
		// 空事件不产生文字节点，但其余事件文字仍存在。
		var joined []string
		for _, txt := range info.textsWithClass("timeline-event-text") {
			joined = append(joined, txt.content)
		}
		if got := strings.Join(joined, "|"); got != "ok|later" {
			t.Errorf("event texts = %q, want %q", got, "ok|later")
		}
		checkTextsInsideViewBox(t, info)
	})
}

func TestRender_BrLineBreaksAndLongTextWrapping(t *testing.T) {
	src := `timeline
    section Section <br> Second Line
        P <br> Two : one line : first<br/>second : one<br>two<br />three
        Long Period Label That Keeps Going And Going : This is a deliberately long event description that is definitely longer than the column text wrap width so it must wrap onto multiple lines
`
	d := mustParse(t, src)
	info := inspectSVG(t, mustRenderTimeline(t, d, render.DefaultTheme(false)))

	// section 标题被 <br> 拆成两行。
	secTexts := info.textsWithClass("timeline-section-text")
	sortTextsByY(secTexts)
	if len(secTexts) != 2 || secTexts[0].content != "Section" || secTexts[1].content != "Second Line" {
		t.Errorf("section title lines = %+v, want [Section, Second Line]", secTexts)
	}

	// col0 的 period 标签被 <br> 拆成两行，col1 的长标签自动折行。
	periodTexts := map[int][]svgText{}
	for _, txt := range info.textsWithClass("timeline-period-text") {
		col := dataInt(t, txt.data, "col")
		periodTexts[col] = append(periodTexts[col], txt)
	}
	sortTextsByY(periodTexts[0])
	if len(periodTexts[0]) != 2 || periodTexts[0][0].content != "P" || periodTexts[0][1].content != "Two" {
		t.Errorf("col0 period lines = %+v, want [P, Two]", periodTexts[0])
	}
	if len(periodTexts[1]) < 2 {
		t.Errorf("long period label lines = %d, want >= 2", len(periodTexts[1]))
	}

	// 事件文本按 (col,row) 分组后统计行数。
	type key struct{ col, row int }
	eventLineCount := map[key]int{}
	eventLineContent := map[key][]string{}
	for _, txt := range info.textsWithClass("timeline-event-text") {
		k := key{dataInt(t, txt.data, "col"), dataInt(t, txt.data, "row")}
		eventLineCount[k]++
		eventLineContent[k] = append(eventLineContent[k], txt.content)
	}
	// col0 row0 单行；row1 两行；row2 三行（同时覆盖 <br>、<br/> 与 <br />）。
	if got := eventLineCount[key{0, 0}]; got != 1 {
		t.Errorf("col0 row0 lines = %d, want 1", got)
	}
	if got := eventLineCount[key{0, 1}]; got != 2 {
		t.Errorf("col0 row1 lines = %d, want 2 (%v)", got, eventLineContent[key{0, 1}])
	}
	if got := eventLineCount[key{0, 2}]; got != 3 {
		t.Errorf("col0 row2 lines = %d, want 3 (%v)", got, eventLineContent[key{0, 2}])
	}
	if got := eventLineContent[key{0, 2}]; len(got) != 3 || got[0] != "one" || got[1] != "two" || got[2] != "three" {
		t.Errorf("col0 row2 contents = %v, want [one two three]", got)
	}
	// col1 的长事件自动折成多行。
	if got := eventLineCount[key{1, 0}]; got < 2 {
		t.Errorf("long event wrapped lines = %d, want >= 2", got)
	}

	// 事件行高度按该行最多行的文本确定，因此随文本行数增长：
	// 2 行的 row1 < 3 行的 row2；含长事件的 row0 比 2 行的 row1 更高。
	rowH := map[int]float64{}
	for _, r := range info.rectsWithClass("timeline-event") {
		rowH[dataInt(t, r.data, "row")] = r.h
	}
	if !(rowH[2] > rowH[1] && rowH[1] > minCardH) {
		t.Errorf("row heights should grow with line count: row1=%.2f row2=%.2f min=%.2f",
			rowH[1], rowH[2], minCardH)
	}
	if !(rowH[0] > rowH[1]) {
		t.Errorf("row0 with long wrapped event (%.2f) should exceed two-line row1 (%.2f)",
			rowH[0], rowH[1])
	}
	checkTextsInsideViewBox(t, info)
}

func TestRender_LongTitleExpandsViewBox(t *testing.T) {
	src := "timeline\n  title This Title Is Extremely Long And Wider Than The Diagram Columns Themselves\n  A : x\n"
	d := mustParse(t, src)
	info := inspectSVG(t, mustRenderTimeline(t, d, render.DefaultTheme(false)))
	checkTextsInsideViewBox(t, info)
	titles := info.textsWithClass("timeline-title")
	if len(titles) != 1 {
		t.Fatalf("titles = %d", len(titles))
	}
	left, right, _, _ := textBounds(titles[0])
	if left < info.minX || right > info.minX+info.w {
		t.Errorf("long title [%.2f..%.2f] outside viewBox width %.2f", left, right, info.w)
	}
}

func TestRender_NoSectionsPseudoBandHidden(t *testing.T) {
	d := mustParse(t, docsBasic)
	svg := mustRenderTimeline(t, d, render.DefaultTheme(false))
	if strings.Contains(svg, "timeline-section") {
		t.Errorf("no-section diagram should not emit section bands")
	}
	if !strings.Contains(svg, `class="timeline-axis"`) {
		t.Errorf("axis missing from output")
	}
}

func TestRender_CustomThemeColors(t *testing.T) {
	d := mustParse(t, docsBasic)
	th := render.DefaultTheme(true)
	th.NodeText = "#ffcc00"
	th.LineStroke = "#00ffaa"
	svg := mustRenderTimeline(t, d, th)
	info := inspectSVG(t, svg)
	if axis := info.pathsWithClass("timeline-axis"); len(axis) != 1 || axis[0].stroke != "#00ffaa" {
		t.Errorf("custom LineStroke not applied to axis: %+v", axis)
	}
	titles := info.textsWithClass("timeline-title")
	if len(titles) != 1 || titles[0].fill != "#ffcc00" {
		t.Errorf("custom NodeText not applied to title: %+v", titles)
	}
	if !strings.Contains(svg, fmt.Sprintf(`fill="%s"`, "#ffcc00")) {
		t.Errorf("title color missing from svg")
	}
}
