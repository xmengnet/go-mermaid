package mindmap

import (
	"encoding/xml"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/xmengnet/go-mermaid/internal/svgtest"
	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

func mustRender(t *testing.T, d *Diagram, th render.Theme) string {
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

// plainText 是 mermaid.PlainText 的本地实现，避免测试包与根包形成循环依赖。
func plainText(svg string) string {
	dec := xml.NewDecoder(strings.NewReader(svg))
	var out []string
	var buf strings.Builder
	inText := false
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "text" {
				inText = true
				buf.Reset()
			}
		case xml.CharData:
			if inText {
				buf.Write(t)
			}
		case xml.EndElement:
			if t.Name.Local == "text" && inText {
				inText = false
				if s := strings.TrimSpace(buf.String()); s != "" {
					out = append(out, s)
				}
			}
		}
	}
	return strings.Join(out, "\n")
}

var (
	viewBoxRe = regexp.MustCompile(`viewBox="(-?[0-9.]+) (-?[0-9.]+) ([0-9.]+) ([0-9.]+)"`)
	textXYRe  = regexp.MustCompile(`<text x="(-?[0-9.]+)" y="(-?[0-9.]+)"`)
	edgeDRe   = regexp.MustCompile(`<path d="([^"]+)" fill="none"`)
	numRe     = regexp.MustCompile(`-?[0-9]+(?:\.[0-9]+)?`)
)

func parseViewBox(t *testing.T, svg string) (minX, minY, w, h float64) {
	t.Helper()
	m := viewBoxRe.FindStringSubmatch(svg)
	if m == nil {
		t.Fatalf("no viewBox in svg:\n%s", svg)
	}
	vals := make([]float64, 4)
	for i := 0; i < 4; i++ {
		v, err := strconv.ParseFloat(m[i+1], 64)
		if err != nil {
			t.Fatalf("viewBox %v: %v", m[0], err)
		}
		vals[i] = v
	}
	if vals[2] <= 0 || vals[3] <= 0 {
		t.Fatalf("viewBox must have positive size: %v", vals)
	}
	return vals[0], vals[1], vals[2], vals[3]
}

// assertGeometry 检查所有节点、文字与连线都落在 viewBox 内，节点互不重叠，
// 且每个子节点位于父节点的左/右侧。
func assertGeometry(t *testing.T, d *Diagram, svg string) {
	t.Helper()
	minX, minY, w, h := parseViewBox(t, svg)
	maxX, maxY := minX+w, minY+h
	const eps = 0.25

	for _, n := range d.Nodes {
		l, r := n.X-n.Width/2, n.X+n.Width/2
		top, bot := n.Y-n.Height/2, n.Y+n.Height/2
		if l < minX-eps || r > maxX+eps || top < minY-eps || bot > maxY+eps {
			t.Errorf("node %q box (%v,%v)-(%v,%v) escapes viewBox (%v,%v)-(%v,%v)",
				n.NodeID, l, top, r, bot, minX, minY, maxX, maxY)
		}
		if n.Width <= 0 || n.Height <= 0 {
			t.Errorf("node %q has non-positive size %vx%v", n.NodeID, n.Width, n.Height)
		}
	}

	// 所有 <text> 的锚点（中心/基线）在 viewBox 内。
	texts := textXYRe.FindAllStringSubmatch(svg, -1)
	if len(texts) == 0 {
		t.Fatal("svg has no <text> elements")
	}
	for _, m := range texts {
		x, _ := strconv.ParseFloat(m[1], 64)
		y, _ := strconv.ParseFloat(m[2], 64)
		if x < minX-eps || x > maxX+eps || y < minY-eps || y > maxY+eps {
			t.Errorf("text at (%v,%v) escapes viewBox (%v,%v)-(%v,%v)", x, y, minX, minY, maxX, maxY)
		}
	}

	// 所有连线路径的每个坐标点（M/C 的控制点与端点）都在 viewBox 内。
	edges := edgeDRe.FindAllStringSubmatch(svg, -1)
	if want := len(d.Nodes) - 1; len(edges) != want {
		t.Errorf("edge paths = %d, want %d", len(edges), want)
	}
	for _, m := range edges {
		nums := numRe.FindAllString(m[1], -1)
		if len(nums)%2 != 0 || len(nums) < 4 {
			t.Errorf("edge path %q has unexpected coordinates", m[1])
			continue
		}
		for i := 0; i+1 < len(nums); i += 2 {
			x, _ := strconv.ParseFloat(nums[i], 64)
			y, _ := strconv.ParseFloat(nums[i+1], 64)
			if x < minX-eps || x > maxX+eps || y < minY-eps || y > maxY+eps {
				t.Errorf("edge point (%v,%v) escapes viewBox (%v,%v)-(%v,%v)", x, y, minX, minY, maxX, maxY)
			}
		}
	}

	// 节点两两不重叠。
	for i := 0; i < len(d.Nodes); i++ {
		a := d.Nodes[i]
		for j := i + 1; j < len(d.Nodes); j++ {
			b := d.Nodes[j]
			ox := math.Min(a.X+a.Width/2, b.X+b.Width/2) - math.Max(a.X-a.Width/2, b.X-b.Width/2)
			oy := math.Min(a.Y+a.Height/2, b.Y+b.Height/2) - math.Max(a.Y-a.Height/2, b.Y-b.Height/2)
			if ox > 0.01 && oy > 0.01 {
				t.Errorf("nodes %q and %q overlap (%.2fx%.2f)", a.NodeID, b.NodeID, ox, oy)
			}
		}
	}

	// 每个子节点都在其父节点的一侧（左右分离），且同一侧的子树保持同侧。
	var walk func(parent, n *Node)
	walk = func(parent, n *Node) {
		for _, c := range n.Children {
			if c.X > n.X {
				if c.X-c.Width/2 <= n.X+n.Width/2 {
					t.Errorf("child %q is not strictly right of parent %q", c.NodeID, n.NodeID)
				}
			} else if c.X < n.X {
				if c.X+c.Width/2 >= n.X-n.Width/2 {
					t.Errorf("child %q is not strictly left of parent %q", c.NodeID, n.NodeID)
				}
			} else {
				t.Errorf("child %q is aligned with parent %q", c.NodeID, n.NodeID)
			}
			_ = parent
			walk(n, c)
		}
	}
	walk(nil, d.Root)
}

// assertLabelsDrawn 检查每个节点的每行折行文本都出现在 SVG 可见文字中。
func assertLabelsDrawn(t *testing.T, d *Diagram, svg string) {
	t.Helper()
	text := plainText(svg)
	for _, n := range d.Nodes {
		if len(n.Lines) == 0 {
			continue
		}
		for _, line := range n.Lines {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			if !strings.Contains(text, line) {
				t.Errorf("label line %q of node %q missing from SVG text:\n%s", line, n.NodeID, text)
			}
		}
	}
}

const docSample = `mindmap
  root((mindmap))
    Origins
      Long history
      Popularisation
        British popular psychology author Tony Buzan
    Research
      On effectiveness<br/>and features
      On Automatic creation
        Uses
            Creative techniques
            Strategic planning
            Argument mapping
    Tools
      Pen and paper
      Mermaid
`

func TestRender_DocSample(t *testing.T) {
	for _, dark := range []bool{false, true} {
		d := mustParse(t, docSample)
		svg := mustRender(t, d, render.DefaultTheme(dark))
		assertGeometry(t, d, svg)
		assertLabelsDrawn(t, d, svg)
		if !strings.Contains(plainText(svg), "Mermaid") {
			t.Errorf("dark=%v: terminal label missing", dark)
		}
		// 根是 circle，示例里还有 no-border 与 rect（<br/> 的那行是纯文本节点）。
		if !strings.Contains(svg, `shape-circle`) {
			t.Errorf("dark=%v: circle shape class missing", dark)
		}
	}
}

func TestRender_AllShapes(t *testing.T) {
	src := `mindmap
    root((Central))
      noBorder
      rectNode[Square]
      roundNode(Rounded)
      circleNode((Circle))
      bangNode))Bang((
      cloudNode)Cloud(
      hexNode{{Hexagon}}
`
	for _, dark := range []bool{false, true} {
		d := mustParse(t, src)
		svg := mustRender(t, d, render.DefaultTheme(dark))
		assertGeometry(t, d, svg)
		assertLabelsDrawn(t, d, svg)
		wantShapes := map[string]int{
			"shape-circle":       2, // 根与 circleNode
			"shape-no-border":    1,
			"shape-rect":         1,
			"shape-rounded-rect": 1,
			"shape-bang":         1,
			"shape-cloud":        1,
			"shape-hexagon":      1,
		}
		for cls, want := range wantShapes {
			got := strings.Count(svg, cls+`"`)
			if got != want {
				t.Errorf("dark=%v: %s count = %d, want %d", dark, cls, got, want)
			}
		}
		// 圆用 <circle>，六边形用 <polygon>，云朵用 <path>。
		if strings.Count(svg, "<circle ") != 2 {
			t.Errorf("dark=%v: circle elements = %d, want 2", dark, strings.Count(svg, "<circle "))
		}
		if strings.Count(svg, "<polygon ") != 1 {
			t.Errorf("dark=%v: polygon elements = %d, want 1", dark, strings.Count(svg, "<polygon "))
		}
		// 云朵 1 条路径 + 7 条边（根有 7 个子节点）。
		if got := strings.Count(svg, "<path "); got != 8 {
			t.Errorf("dark=%v: path elements = %d, want 8", dark, got)
		}
	}
}

func TestRender_Title(t *testing.T) {
	src := "---\ntitle: Mindmap of the Year\n---\n" + docSample
	for _, dark := range []bool{false, true} {
		d := mustParse(t, src)
		svg := mustRender(t, d, render.DefaultTheme(dark))
		assertGeometry(t, d, svg)
		if !strings.Contains(svg, `class="mindmap-title"`) {
			t.Fatalf("dark=%v: title element missing", dark)
		}
		if !strings.Contains(plainText(svg), "Mindmap of the Year") {
			t.Errorf("dark=%v: title text missing", dark)
		}
		// 标题必须位于所有节点之上。
		m := regexp.MustCompile(`<text x="(-?[0-9.]+)" y="(-?[0-9.]+)"[^>]*class="mindmap-title"`).FindStringSubmatch(svg)
		if m == nil {
			t.Fatalf("dark=%v: cannot locate title text element", dark)
		}
		ty, _ := strconv.ParseFloat(m[2], 64)
		for _, n := range d.Nodes {
			if ty >= n.Y-n.Height/2 {
				t.Errorf("dark=%v: title baseline %.2f is not above node %q top %.2f",
					dark, ty, n.NodeID, n.Y-n.Height/2)
			}
		}
	}
}

func TestRender_TitleWideTextExpandsViewBox(t *testing.T) {
	src := "---\ntitle: A very long title that is much wider than the tiny mindmap below\n---\nmindmap\nroot\n"
	d := mustParse(t, src)
	svg := mustRender(t, d, render.DefaultTheme(false))
	minX, _, w, _ := parseViewBox(t, svg)
	if w < 300 {
		t.Errorf("viewBox width = %v, expected room for the long title", w)
	}
	if !strings.Contains(plainText(svg), "A very long title") {
		t.Errorf("title text missing")
	}
	m := regexp.MustCompile(`<text x="(-?[0-9.]+)" y="([0-9.-]+)"[^>]*class="mindmap-title"`).FindStringSubmatch(svg)
	if m == nil {
		t.Fatal("title text element missing")
	}
	tx, _ := strconv.ParseFloat(m[1], 64)
	if tx < minX || tx > minX+w {
		t.Errorf("title x = %v outside viewBox [%v,%v]", tx, minX, minX+w)
	}
}

func TestRender_LongLabelWraps(t *testing.T) {
	long := "This is a deliberately long label that should wrap onto several lines inside the node box"
	src := "mindmap\n  root\n    child[" + long + "]\n"
	d := mustParse(t, src)
	svg := mustRender(t, d, render.DefaultTheme(false))
	assertGeometry(t, d, svg)
	assertLabelsDrawn(t, d, svg)

	child := d.NodeByNodeID("child")
	if child == nil {
		t.Fatal("child node missing")
	}
	if len(child.Lines) < 2 {
		t.Fatalf("label did not wrap: %q", child.Lines)
	}
	// 行宽不超过配置的折行宽度（默认 200）。
	theme := render.DefaultTheme(false)
	st := text.Style{Family: theme.FontFamily, Size: theme.FontSize}
	for _, line := range child.Lines {
		if w := text.Measure(line, st); w > defaultMaxNodeWidth+0.01 {
			t.Errorf("wrapped line %q is %.1f wide, over %.1f", line, w, defaultMaxNodeWidth)
		}
	}
	// rect 节点宽度受 maxNodeWidth 约束，不会无限变宽。
	if child.Width > defaultMaxNodeWidth+4*defaultPadding+0.01 {
		t.Errorf("node width = %.2f, exceeds wrap width + padding", child.Width)
	}
}

func TestRender_BRBecomesLineBreak(t *testing.T) {
	src := "mindmap\n  root\n    multi[First line<br/>Second line<br>Third line]\n"
	d := mustParse(t, src)
	svg := mustRender(t, d, render.DefaultTheme(false))
	assertGeometry(t, d, svg)
	multi := d.NodeByNodeID("multi")
	if multi == nil {
		t.Fatal("multi node missing")
	}
	want := []string{"First line", "Second line", "Third line"}
	if len(multi.Lines) != len(want) {
		t.Fatalf("lines = %q, want %q", multi.Lines, want)
	}
	for i, w := range want {
		if multi.Lines[i] != w {
			t.Errorf("lines[%d] = %q, want %q", i, multi.Lines[i], w)
		}
	}
	text := plainText(svg)
	for _, w := range want {
		if !strings.Contains(text, w) {
			t.Errorf("line %q missing from SVG text", w)
		}
	}
}

func TestRender_ChildSidesAndOrder(t *testing.T) {
	src := `mindmap
  root
    c0
    c1
    c2
    c3
`
	d := mustParse(t, src)
	svg := mustRender(t, d, render.DefaultTheme(false))
	assertGeometry(t, d, svg)
	if d.Root.X != 0 || d.Root.Y != 0 {
		t.Errorf("root should sit at origin, got (%.2f,%.2f)", d.Root.X, d.Root.Y)
	}
	var right, left []*Node
	for _, c := range d.Root.Children {
		if c.X > d.Root.X {
			right = append(right, c)
		} else {
			left = append(left, c)
		}
	}
	// 贪心均衡：4 个等高分支 → 每侧 2 个，且各自保持源码顺序（自下而上按 Y 递增）。
	if len(right) != 2 || len(left) != 2 {
		t.Fatalf("right=%d left=%d, want 2 and 2", len(right), len(left))
	}
	for i := 1; i < len(right); i++ {
		if right[i].Y <= right[i-1].Y {
			t.Errorf("right side order inverted: %v then %v", right[i-1].NodeID, right[i].NodeID)
		}
	}
	for i := 1; i < len(left); i++ {
		if left[i].Y <= left[i-1].Y {
			t.Errorf("left side order inverted: %v then %v", left[i-1].NodeID, left[i].NodeID)
		}
	}
	// 左侧列在根左边、右侧列在根右边。
	for _, n := range left {
		if n.X+n.Width/2 >= d.Root.X-d.Root.Width/2 {
			t.Errorf("left child %q overlaps root", n.NodeID)
		}
	}
	for _, n := range right {
		if n.X-n.Width/2 <= d.Root.X+d.Root.Width/2 {
			t.Errorf("right child %q overlaps root", n.NodeID)
		}
	}
}

func TestRender_BalancedSidesBySubtreeHeight(t *testing.T) {
	// 一个大分支 + 三个小分支：大分支在一侧，三个小分支尽量在另一侧。
	src := `mindmap
  root
    big
      b1
        b1a
        b1b
      b2
        b2a
    s1
    s2
    s3
`
	d := mustParse(t, src)
	svg := mustRender(t, d, render.DefaultTheme(false))
	assertGeometry(t, d, svg)

	var big *Node
	for _, c := range d.Root.Children {
		if c.NodeID == "big" {
			big = c
		}
	}
	if big == nil {
		t.Fatal("big branch missing")
	}
	bigSide := 1
	if big.X < d.Root.X {
		bigSide = -1
	}
	smallOnOther := 0
	smallOnSame := 0
	for _, c := range d.Root.Children {
		if c.NodeID == "big" {
			continue
		}
		side := 1
		if c.X < d.Root.X {
			side = -1
		}
		if side == bigSide {
			smallOnSame++
		} else {
			smallOnOther++
		}
	}
	if smallOnOther != 3 {
		t.Errorf("small branches on the other side = %d (same side %d), want all 3 opposite the big branch",
			smallOnOther, smallOnSame)
	}

	// 子树全部分支在同一侧（大分支的后代与它同侧）。
	if b1 := big.Children[0]; (b1.X > d.Root.X) != (big.X > d.Root.X) {
		t.Errorf("subtree child %q crossed to the other side of root", b1.NodeID)
	}
}

func TestRender_ColorSectionsBranchAndDepth(t *testing.T) {
	src := `mindmap
    root((Root))
          ownerA{{Owner A}}
            repoA[Repo A]
                leafA[Leaf A]
              leafB[Leaf B]
          ownerB{{Owner B}}
              repoB[Repo B]
                leafC[Leaf C]
`
	order := []string{"root", "ownerA", "repoA", "leafA", "leafB", "ownerB", "repoB", "leafC"}

	t.Run("branch mode", func(t *testing.T) {
		d := mustParse(t, src)
		svg := mustRender(t, d, render.DefaultTheme(false))
		assertGeometry(t, d, svg)
		want := []int{RootSection, 0, 0, 0, 0, 1, 1, 1}
		if len(d.Nodes) != len(order) {
			t.Fatalf("nodes = %d, want %d", len(d.Nodes), len(order))
		}
		for i, n := range d.Nodes {
			if n.NodeID != order[i] {
				t.Errorf("nodes[%d] = %q, want %q", i, n.NodeID, order[i])
			}
			if n.Section != want[i] {
				t.Errorf("%s section = %d, want %d", n.NodeID, n.Section, want[i])
			}
		}
		// 分支 0 使用 Palette[0]，分支 1 使用 Palette[1]。
		pal := render.DefaultTheme(false).Palette
		if !strings.Contains(svg, `fill="`+pal[0]+`"`) {
			t.Errorf("branch 0 color %s not used", pal[0])
		}
		if !strings.Contains(svg, `fill="`+pal[1]+`"`) {
			t.Errorf("branch 1 color %s not used", pal[1])
		}
	})

	t.Run("depth mode", func(t *testing.T) {
		d := mustParse(t, src)
		d.Config.ColorBy = "depth"
		svg := mustRender(t, d, render.DefaultTheme(false))
		assertGeometry(t, d, svg)
		want := []int{RootSection, 0, 1, 2, 2, 0, 1, 2}
		for i, n := range d.Nodes {
			if n.Section != want[i] {
				t.Errorf("%s section = %d, want %d", n.NodeID, n.Section, want[i])
			}
		}
		// 同一深度的 ownerA / ownerB 共享同一个颜色。
		if d.NodeByNodeID("ownerA").Section != d.NodeByNodeID("ownerB").Section {
			t.Errorf("same-depth branches should share a section in depth mode")
		}
	})

	t.Run("depth mode cycles through eleven colors", func(t *testing.T) {
		var b strings.Builder
		b.WriteString("mindmap\nRoot\n")
		for depth := 1; depth <= 13; depth++ {
			b.WriteString(strings.Repeat("  ", depth))
			b.WriteString("Node ")
			b.WriteString(strconv.Itoa(depth))
			b.WriteByte('\n')
		}
		d := mustParse(t, b.String())
		mustRender(t, d, render.DefaultTheme(false))
		d.Config.ColorBy = "depth"
		mustRender(t, d, render.DefaultTheme(false))
		want := []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 0, 1}
		for i, n := range d.Nodes[1:] {
			if n.Section != want[i] {
				t.Errorf("depth %d section = %d, want %d", i+1, n.Section, want[i])
			}
		}
	})

	t.Run("unknown colorBy falls back to branch", func(t *testing.T) {
		d := mustParse(t, src)
		d.Config.ColorBy = "bogus"
		mustRender(t, d, render.DefaultTheme(false))
		if got := d.Nodes[1].Section; got != 0 {
			t.Errorf("section = %d, want branch section 0", got)
		}
	})
}

func TestRender_PaletteCyclesForManyBranches(t *testing.T) {
	var b strings.Builder
	b.WriteString("mindmap\nroot\n")
	for i := 0; i < 14; i++ {
		b.WriteString("  branch")
		b.WriteString(strconv.Itoa(i))
		b.WriteByte('\n')
	}
	d := mustParse(t, b.String())
	svg := mustRender(t, d, render.DefaultTheme(false))
	assertGeometry(t, d, svg)
	pal := render.DefaultTheme(false).Palette
	// 分支编号 mod 11，颜色再 mod len(Palette)；第 11 个分支回到分支色 0。
	for i, c := range d.Root.Children {
		wantSection := i % branchSectionCount
		if c.Section != wantSection {
			t.Errorf("branch %d section = %d, want %d", i, c.Section, wantSection)
		}
		wantFill := pal[wantSection%len(pal)]
		if got := sectionColor(c.Section, render.DefaultTheme(false)); got != wantFill {
			t.Errorf("branch %d color = %s, want %s", i, got, wantFill)
		}
	}
}

func TestRender_DarkThemeAndBackground(t *testing.T) {
	d := mustParse(t, docSample)
	th := render.DefaultTheme(true)
	th.Background = "#161b22"
	svg := mustRender(t, d, th)
	assertGeometry(t, d, svg)
	assertLabelsDrawn(t, d, svg)
	if !strings.Contains(svg, `class="mindmap-background"`) {
		t.Error("background rect missing")
	}
	if !strings.Contains(svg, `fill="#161b22"`) {
		t.Error("background fill missing")
	}

	// 深色主题下所有标签文字颜色都是可读的前景/对比色。
	labelFillRe := regexp.MustCompile(`<text [^>]*fill="([^"]+)"[^>]*class="mindmap-label"`)
	allowed := map[string]bool{
		"#ffffff": true, "#1f2328": true, "#000000": true, th.NodeText: true,
	}
	for _, m := range labelFillRe.FindAllStringSubmatch(svg, -1) {
		if !allowed[m[1]] {
			t.Errorf("unexpected label fill %q in dark theme", m[1])
		}
	}
}

func TestRender_ZeroThemeUsesDefaults(t *testing.T) {
	d := mustParse(t, "mindmap\nroot\n  child[Child]\n")
	svg := mustRender(t, d, render.Theme{})
	assertGeometry(t, d, svg)
	assertLabelsDrawn(t, d, svg)
	if !strings.Contains(svg, `fill="`+render.DefaultTheme(false).NodeFill+`"`) {
		t.Error("root should fall back to the default light theme NodeFill")
	}
}

func TestRender_ConfigPaddingAndMaxNodeWidth(t *testing.T) {
	long := "alpha beta gamma delta epsilon zeta eta theta iota kappa lambda mu"
	src := "mindmap\nroot\n  child[" + long + "]\n"

	base := mustParse(t, src)
	mustRender(t, base, render.DefaultTheme(false))
	baseNode := base.NodeByNodeID("child")
	baseWidth := baseNode.Width
	baseLines := len(baseNode.Lines)

	// Padding 翻倍（rect 按上游规则再乘 2）。
	wide := mustParse(t, src)
	wide.Config.Padding = 20
	mustRender(t, wide, render.DefaultTheme(false))
	wideNode := wide.NodeByNodeID("child")
	if diff := wideNode.Width - baseWidth; math.Abs(diff-40) > 1e-6 {
		t.Errorf("padding 10→20 changed rect width by %.3f, want 40", diff)
	}

	// 更小的 MaxNodeWidth 产生更多折行与更窄的节点。
	narrow := mustParse(t, src)
	narrow.Config.MaxNodeWidth = 90
	svg := mustRender(t, narrow, render.DefaultTheme(false))
	assertGeometry(t, narrow, svg)
	narrowNode := narrow.NodeByNodeID("child")
	if len(narrowNode.Lines) <= baseLines {
		t.Errorf("MaxNodeWidth=90 lines = %d, want more than %d", len(narrowNode.Lines), baseLines)
	}
	if narrowNode.Width >= baseWidth {
		t.Errorf("MaxNodeWidth=90 width = %.2f, want narrower than %.2f", narrowNode.Width, baseWidth)
	}
}

func TestRender_DeterministicAndWritesBackGeometry(t *testing.T) {
	d1 := mustParse(t, docSample)
	s1 := mustRender(t, d1, render.DefaultTheme(false))
	d2 := mustParse(t, docSample)
	s2 := mustRender(t, d2, render.DefaultTheme(false))
	if s1 != s2 {
		t.Error("Render is not deterministic for identical input")
	}
	// 重画同一张图也应得到相同结果（布局重新计算）。
	s3, err := Render(d1, render.DefaultTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	if s3 != s1 {
		t.Error("second Render on the same Diagram differs")
	}
	for _, n := range d1.Nodes {
		if n.Width == 0 || n.Height == 0 || len(n.Lines) == 0 {
			t.Errorf("node %q geometry not written back: %+v", n.NodeID, n)
		}
	}
}

func TestRender_EmptyAndNil(t *testing.T) {
	d := mustParse(t, "mindmap\n")
	svg, err := Render(d, render.DefaultTheme(false))
	if err != nil {
		t.Fatalf("Render empty: %v", err)
	}
	if svg != render.EmptySVG() {
		t.Errorf("empty diagram should return render.EmptySVG(), got:\n%s", svg)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("EmptySVG must parse: %v", err)
	}

	// 带标题但没有节点也返回空图占位。
	d = mustParse(t, "---\ntitle: Nothing\n---\nmindmap\n")
	svg, err = Render(d, render.DefaultTheme(false))
	if err != nil {
		t.Fatalf("Render empty with title: %v", err)
	}
	if svg != render.EmptySVG() {
		t.Errorf("empty titled diagram should return render.EmptySVG()")
	}

	if _, err := Render(nil, render.DefaultTheme(false)); err == nil {
		t.Error("Render(nil) should return an error")
	}
}

func TestRender_SingleNode(t *testing.T) {
	for _, line := range []string{
		"root",
		"root((Root))",
		"root[Rect]",
		"root)Cloud(",
		"root{{Hex}}",
		"root))Bang((",
	} {
		d := mustParse(t, "mindmap\n  "+line+"\n")
		svg := mustRender(t, d, render.DefaultTheme(false))
		assertGeometry(t, d, svg)
		if !strings.Contains(plainText(svg), strings.TrimSpace(d.Root.Lines[0])) {
			t.Errorf("%s: root label missing from svg", line)
		}
	}
}

func TestRender_LabelsWithPunctuationAndUnicode(t *testing.T) {
	src := `mindmap
  root((中心))
    a["A & B < C > D"]
    b[用户登录（已认证）]
`
	d := mustParse(t, src)
	svg := mustRender(t, d, render.DefaultTheme(false))
	assertGeometry(t, d, svg)
	assertLabelsDrawn(t, d, svg)
	// XML 转义后仍能从可见文字里还原。
	text := plainText(svg)
	if !strings.Contains(text, "A & B < C > D") {
		t.Errorf("escaped punctuation label missing:\n%s", text)
	}
	if !strings.Contains(text, "用户登录（已认证）") {
		t.Errorf("CJK label missing:\n%s", text)
	}
}

func TestParse_DecorationFieldsSurviveRender(t *testing.T) {
	src := `mindmap
root[Root]
::icon(bomb)
:::urgent large
  child(Child)
  ::icon(mdi:fire)
`
	d := mustParse(t, src)
	svg := mustRender(t, d, render.DefaultTheme(false))
	assertGeometry(t, d, svg)
	assertLabelsDrawn(t, d, svg)
	if d.Root.Icon != "bomb" || d.Root.Class != "urgent large" {
		t.Errorf("root decorations lost: icon=%q class=%q", d.Root.Icon, d.Root.Class)
	}
	if c := d.Root.Children[0]; c.Icon != "mdi:fire" {
		t.Errorf("child icon = %q", c.Icon)
	}
	// 图标与 class 不影响几何：相同结构去掉装饰后尺寸一致。
	plain := mustParse(t, "mindmap\nroot[Root]\n  child(Child)\n")
	mustRender(t, plain, render.DefaultTheme(false))
	if d.Root.Width != plain.Root.Width || d.Root.Height != plain.Root.Height {
		t.Errorf("decorations changed node size: %vx%v vs %vx%v",
			d.Root.Width, d.Root.Height, plain.Root.Width, plain.Root.Height)
	}
}

// TestRender_ExampleFile 确保 examples/mindmap.mmd 能解析、渲染并通过几何检查。
func TestRender_ExampleFile(t *testing.T) {
	data, err := os.ReadFile("../examples/mindmap.mmd")
	if err != nil {
		t.Fatalf("read example: %v", err)
	}
	d := mustParse(t, string(data))
	if d.Title != "Product Planning Mindmap" {
		t.Errorf("example title = %q", d.Title)
	}
	if len(d.Root.Children) != 5 {
		t.Errorf("example root branches = %d, want 5", len(d.Root.Children))
	}
	for _, dark := range []bool{false, true} {
		d := mustParse(t, string(data))
		svg := mustRender(t, d, render.DefaultTheme(dark))
		assertGeometry(t, d, svg)
		assertLabelsDrawn(t, d, svg)
	}
}
