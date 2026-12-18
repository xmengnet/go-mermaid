package mindmap

import (
	"strings"
	"testing"
)

func mustParse(t *testing.T, src string) *Diagram {
	t.Helper()
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse(%q): %v", src, err)
	}
	return d
}

// requireParseError 断言解析失败，并返回错误文本。
func requireParseError(t *testing.T, src string) string {
	t.Helper()
	d, err := Parse(src)
	if err == nil {
		t.Fatalf("Parse(%q) succeeded unexpectedly: %+v", src, d)
	}
	return err.Error()
}

func TestParse_Hierarchy(t *testing.T) {
	src := `mindmap
    root
      child1
        leaf1
      child2
`
	d := mustParse(t, src)
	if d.Root == nil {
		t.Fatal("root is nil")
	}
	if d.Root.NodeID != "root" || d.Root.Descr != "root" {
		t.Fatalf("root = %+v", d.Root)
	}
	if len(d.Root.Children) != 2 {
		t.Fatalf("root children = %d, want 2", len(d.Root.Children))
	}
	c1, c2 := d.Root.Children[0], d.Root.Children[1]
	if c1.Descr != "child1" || c2.Descr != "child2" {
		t.Fatalf("children = %q, %q", c1.Descr, c2.Descr)
	}
	if len(c1.Children) != 1 || c1.Children[0].Descr != "leaf1" {
		t.Fatalf("child1 children = %+v", c1.Children)
	}
	if len(c2.Children) != 0 {
		t.Fatalf("child2 should be a leaf, got %d children", len(c2.Children))
	}

	// Nodes 是深度优先前序，ID 连续。
	if len(d.Nodes) != 4 {
		t.Fatalf("nodes = %d, want 4", len(d.Nodes))
	}
	wantOrder := []string{"root", "child1", "leaf1", "child2"}
	for i, n := range d.Nodes {
		if n.NodeID != wantOrder[i] {
			t.Errorf("nodes[%d] = %q, want %q", i, n.NodeID, wantOrder[i])
		}
		if n.ID != i {
			t.Errorf("nodes[%d].ID = %d, want %d", i, n.ID, i)
		}
	}
	if !d.Root.IsRoot {
		t.Error("root must have IsRoot")
	}
	for _, n := range d.Nodes[1:] {
		if n.IsRoot {
			t.Errorf("node %q must not be marked root", n.NodeID)
		}
	}
	// Level 是相对根缩进（4）的缩进宽度差，不是树深度。
	levels := []int{0, 2, 4, 2}
	for i, n := range d.Nodes {
		if n.Level != levels[i] {
			t.Errorf("nodes[%d].Level = %d, want %d", i, n.Level, levels[i])
		}
	}
}

func TestParse_Shapes(t *testing.T) {
	cases := []struct {
		name   string
		line   string
		wantID string
		want   string
		shape  Shape
	}{
		{"plain", "root", "root", "root", ShapeDefault},
		{"plain text", "root text here", "root text here", "root text here", ShapeDefault},
		{"rect", "theId[The root]", "theId", "The root", ShapeRect},
		{"rounded", "theId(Rounded)", "theId", "Rounded", ShapeRoundedRect},
		{"circle", "root((the root))", "root", "the root", ShapeCircle},
		{"bang", "root))the root((", "root", "the root", ShapeBang},
		{"cloud", "root)the root(", "root", "the root", ShapeCloud},
		{"hexagon", "root{{the root}}", "root", "the root", ShapeHexagon},
		{"no id rounded", "(Rounded)", "Rounded", "Rounded", ShapeRoundedRect},
		{"no id circle", "((Circle))", "Circle", "Circle", ShapeCircle},
		{"no id bang", "))Bang((", "Bang", "Bang", ShapeBang},
		{"no id cloud", ")Cloud(", "Cloud", "Cloud", ShapeCloud},
		{"no id hexagon", "{{Hexagon}}", "Hexagon", "Hexagon", ShapeHexagon},
		{"no id rect", "[Square]", "Square", "Square", ShapeRect},
		// 上游词法里的 (-text-) 与 -)text(- 会被 getType 归为默认形状。
		{"legacy dash open", "(-text-)", "text", "text", ShapeDefault},
		{"space before delimiter", "id [Square]", "id", "Square", ShapeRect},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := mustParse(t, "mindmap\n  "+tc.line+"\n")
			if d.Root == nil {
				t.Fatal("no root")
			}
			if d.Root.Shape != tc.shape {
				t.Errorf("shape = %v, want %v", d.Root.Shape, tc.shape)
			}
			if d.Root.NodeID != tc.wantID {
				t.Errorf("NodeID = %q, want %q", d.Root.NodeID, tc.wantID)
			}
			if d.Root.Descr != tc.want {
				t.Errorf("Descr = %q, want %q", d.Root.Descr, tc.want)
			}
		})
	}
}

func TestParse_LegacyDashShapes(t *testing.T) {
	// `-)text(-`：NODE_ID 遇到 `)` 停住（`)` 不属于 NODE_ID），所以它是
	// 纯文本节点 `-` 后跟一个无 id 的 cloud？上游词法在 `-)` 位置会先匹配
	// `-)` 这个 NODE_DSTART，因此整行被当作无 id 节点。
	d := mustParse(t, "mindmap\n  -)text(-\n")
	if d.Root.Shape != ShapeDefault {
		t.Errorf("shape = %v, want default", d.Root.Shape)
	}
	if d.Root.Descr != "text" {
		t.Errorf("Descr = %q, want text", d.Root.Descr)
	}
}

func TestParse_ShapesWithChildren(t *testing.T) {
	src := `mindmap
    root((Mindmap))
      square[Square]
        rounded(Rounded)
      circle((Circle))
      bang))Bang((
      cloud)Cloud(
      hex{{Hexagon}}
        plain child
`
	d := mustParse(t, src)
	want := []struct {
		name  string
		shape Shape
	}{
		{"square", ShapeRect},
		{"circle", ShapeCircle},
		{"bang", ShapeBang},
		{"cloud", ShapeCloud},
		{"hex", ShapeHexagon},
	}
	if d.Root.Shape != ShapeCircle || d.Root.Descr != "Mindmap" {
		t.Fatalf("root = %+v", d.Root)
	}
	if len(d.Root.Children) != len(want) {
		t.Fatalf("root children = %d, want %d", len(d.Root.Children), len(want))
	}
	for i, w := range want {
		c := d.Root.Children[i]
		if c.NodeID != w.name || c.Shape != w.shape {
			t.Errorf("child %d = (%q, %v), want (%q, %v)", i, c.NodeID, c.Shape, w.name, w.shape)
		}
	}
	if rounded := d.Root.Children[0].Children; len(rounded) != 1 || rounded[0].Descr != "Rounded" {
		t.Errorf("square children = %+v", rounded)
	}
	if plain := d.Root.Children[4].Children; len(plain) != 1 || plain[0].NodeID != "plain child" {
		t.Errorf("hex children = %+v", plain)
	}
}

func TestParse_QuotedDescriptions(t *testing.T) {
	// 上游 mindmap.spec.ts MMP-17 / MMP-18。
	src := `mindmap
    root["String containing []"]
      child1["String containing ()"]
`
	d := mustParse(t, src)
	if d.Root.NodeID != "root" || d.Root.Descr != "String containing []" {
		t.Fatalf("root = %+v", d.Root)
	}
	if d.Root.Shape != ShapeRect {
		t.Errorf("root shape = %v, want rect", d.Root.Shape)
	}
	if len(d.Root.Children) != 1 {
		t.Fatalf("children = %d, want 1", len(d.Root.Children))
	}
	c := d.Root.Children[0]
	if c.NodeID != "child1" || c.Descr != "String containing ()" {
		t.Errorf("child = %+v", c)
	}
}

func TestParse_MultilineDescriptions(t *testing.T) {
	// 普通引号可以跨行。
	d := mustParse(t, "mindmap\n  root[\"first line\nsecond line\"]\n")
	if d.Root.Descr != "first line\nsecond line" {
		t.Errorf("Descr = %q", d.Root.Descr)
	}
	if d.Root.Shape != ShapeRect {
		t.Errorf("shape = %v", d.Root.Shape)
	}

	// Markdown 字符串形式：["` ... `"]，可跨行。
	src := "mindmap\n  id1[\"`**Root** with\na second line\nUnicode works too: 🤓`\"]\n    child[ok]\n"
	d = mustParse(t, src)
	if d.Root.NodeID != "id1" || d.Root.Shape != ShapeRect {
		t.Fatalf("root = %+v", d.Root)
	}
	if d.Root.Descr != "**Root** with\na second line\nUnicode works too: 🤓" {
		t.Errorf("markdown string descr = %q", d.Root.Descr)
	}
	if len(d.Root.Children) != 1 || d.Root.Children[0].Descr != "ok" {
		t.Errorf("children after multiline markdown string = %+v", d.Root.Children)
	}
}

func TestParse_IndentationRules(t *testing.T) {
	// docs/syntax/mindmap.md「Unclear indentation」：C 缩进介于 A 与 B 之间，
	// 父节点是最后一个层级更小的节点 A，于是 B 与 C 成为兄弟。
	t.Run("unclear indentation", func(t *testing.T) {
		src := "mindmap\nRoot\n    A\n        B\n      C\n"
		d := mustParse(t, src)
		a := d.Root.Children[0]
		if a.Descr != "A" {
			t.Fatalf("first child = %q", a.Descr)
		}
		if len(a.Children) != 2 {
			t.Fatalf("A children = %d, want 2", len(a.Children))
		}
		if a.Children[0].Descr != "B" || a.Children[1].Descr != "C" {
			t.Errorf("A children = %q, %q", a.Children[0].Descr, a.Children[1].Descr)
		}
		if got := a.Children[0].Level; got != 8 {
			t.Errorf("B level = %d, want 8", got)
		}
		if got := a.Children[1].Level; got != 6 {
			t.Errorf("C level = %d, want 6", got)
		}
	})

	t.Run("tabs count one each", func(t *testing.T) {
		src := "mindmap\n\troot\n\t\tchild\n\t\t\tleaf\n"
		d := mustParse(t, src)
		if d.Root.Descr != "root" {
			t.Fatalf("root = %q", d.Root.Descr)
		}
		if len(d.Root.Children) != 1 || len(d.Root.Children[0].Children) != 1 {
			t.Fatalf("tree = %+v", d.Nodes)
		}
		// tab 各计 1：root 缩进 1，child 2，leaf 3。
		if got := d.Root.Children[0].Children[0].Level; got != 2 {
			t.Errorf("leaf level = %d, want 2", got)
		}
	})

	t.Run("root indented deeper than children", func(t *testing.T) {
		src := "mindmap\n        root\n          childA\n            leaf\n          childB\n"
		d := mustParse(t, src)
		if d.Root.Descr != "root" || d.Root.Level != 0 {
			t.Fatalf("root = %+v", d.Root)
		}
		if len(d.Root.Children) != 2 {
			t.Fatalf("root children = %d, want 2", len(d.Root.Children))
		}
		if len(d.Root.Children[0].Children) != 1 {
			t.Fatalf("childA children = %d, want 1", len(d.Root.Children[0].Children))
		}
	})

	t.Run("level jump upward attaches to previous node", func(t *testing.T) {
		// 根 0 → a 1 → b 3：b 仍挂在 a 上（只需比 a 深）。
		src := "mindmap\nroot\n a\n    b\n"
		d := mustParse(t, src)
		if len(d.Root.Children) != 1 || d.Root.Children[0].Descr != "a" {
			t.Fatalf("root children = %+v", d.Root.Children)
		}
		a := d.Root.Children[0]
		if len(a.Children) != 1 || a.Children[0].Descr != "b" {
			t.Fatalf("a children = %+v", a.Children)
		}
		if a.Children[0].Level != 4 {
			t.Errorf("b level = %d, want 4", a.Children[0].Level)
		}
	})
}

func TestParse_BlankLinesAndHeaderPosition(t *testing.T) {
	// 上游 MMP-23：只有空格的空行不打断层级。
	d := mustParse(t, "mindmap\nroot\n A\n \n\n B")
	if d.Root.NodeID != "root" || len(d.Root.Children) != 2 {
		t.Fatalf("tree = %+v", d.Nodes)
	}
	if d.Root.Children[0].NodeID != "A" || d.Root.Children[1].NodeID != "B" {
		t.Errorf("children = %q, %q", d.Root.Children[0].NodeID, d.Root.Children[1].NodeID)
	}

	// 上游 MMP-24 / MMP-25：mindmap 之前的空行与缩进。
	d = mustParse(t, "\n \nmindmap\nroot\n A\n \n\n B")
	if d.Root == nil || len(d.Root.Children) != 2 {
		t.Fatalf("leading blank lines tree = %+v", d.Nodes)
	}

	// 注释也可以在头之前。
	d = mustParse(t, "%% leading comment\n\nmindmap\nroot\n  child\n")
	if d.Root == nil || len(d.Root.Children) != 1 {
		t.Fatalf("leading comment tree = %+v", d.Nodes)
	}
}

func TestParse_HeaderSameLineNode(t *testing.T) {
	// 上游词法里 `mindmap root` 的 root 是一条 level=1 的语句。
	d := mustParse(t, "mindmap root\n  child\n")
	if d.Root == nil || d.Root.Descr != "root" {
		t.Fatalf("root = %+v", d.Root)
	}
	if len(d.Root.Children) != 1 || d.Root.Children[0].Descr != "child" {
		t.Fatalf("children = %+v", d.Root.Children)
	}

	// 关键字与内容之间没有空白时，上游把多出的字符当作 NODE_ID。
	d = mustParse(t, "mindmaproot\n  child\n")
	if d.Root == nil || d.Root.Descr != "root" {
		t.Fatalf("compact header root = %+v", d.Root)
	}
	if len(d.Root.Children) != 1 {
		t.Errorf("children = %d, want 1", len(d.Root.Children))
	}

	// 关键字后的注释被忽略。
	d = mustParse(t, "mindmap %% comment\nroot\n")
	if d.Root == nil || d.Root.Descr != "root" {
		t.Fatalf("header comment root = %+v", d.Root)
	}
}

func TestParse_Comments(t *testing.T) {
	// 上游 MMP-21 / MMP-22：行首注释与带形状节点后的行尾注释。
	src := `mindmap
  root(Root)
    Child(Child)
      a(a)

      %% This is a comment
      b[New Stuff]
    c(c) %% trailing comment
`
	d := mustParse(t, src)
	if d.Root.Descr != "Root" || len(d.Root.Children) != 2 {
		t.Fatalf("root = %+v", d.Root)
	}
	child := d.Root.Children[0]
	if child.NodeID != "Child" || len(child.Children) != 2 {
		t.Fatalf("child = %+v", child)
	}
	if child.Children[0].NodeID != "a" || child.Children[1].NodeID != "b" {
		t.Errorf("grandchildren = %q, %q", child.Children[0].NodeID, child.Children[1].NodeID)
	}

	// 上游词法怪癖：纯文本节点没有定界符，`%%` 属于 NODE_ID。
	d = mustParse(t, "mindmap\nroot %% not a comment\n")
	if d.Root.Descr != "root %% not a comment" {
		t.Errorf("plain node with %% = %q", d.Root.Descr)
	}
}

func TestParse_Decorations(t *testing.T) {
	// 上游 MMP-13 .. MMP-16。
	src := `mindmap
    root[The root]
    :::m-4 p-8
    ::icon(bomb)
`
	d := mustParse(t, src)
	if d.Root.Class != "m-4 p-8" {
		t.Errorf("class = %q", d.Root.Class)
	}
	if d.Root.Icon != "bomb" {
		t.Errorf("icon = %q", d.Root.Icon)
	}
	if d.Root.Shape != ShapeRect || d.Root.Descr != "The root" {
		t.Errorf("root = %+v", d.Root)
	}
	if d.Root.NodeID != "root" {
		t.Errorf("NodeID = %q", d.Root.NodeID)
	}

	// 装饰带缩进，且作用于最近添加的节点；装饰后的子节点仍正确挂载（MMP-19）。
	src = `mindmap
  root(Root)
    Child(Child)
    :::hot
    ::icon(fa fa-book)
      a(a)
      b[New Stuff]
      :::leaf
`
	d = mustParse(t, src)
	child := d.Root.Children[0]
	if child.Class != "hot" || child.Icon != "fa fa-book" {
		t.Errorf("child decorations = class %q icon %q", child.Class, child.Icon)
	}
	if len(child.Children) != 2 {
		t.Fatalf("child children = %d, want 2", len(child.Children))
	}
	if child.Children[1].Class != "leaf" {
		t.Errorf("b class = %q", child.Children[1].Class)
	}

	// 空的 ::: 与 ::icon() 不产生装饰（与上游一致，也不报错）。
	d = mustParse(t, "mindmap\nroot\n:::\n::icon()\n child\n")
	if d.Root.Class != "" || d.Root.Icon != "" {
		t.Errorf("empty decorations = class %q icon %q", d.Root.Class, d.Root.Icon)
	}
	if len(d.Root.Children) != 1 {
		t.Errorf("children = %d, want 1", len(d.Root.Children))
	}
}

func TestParse_Accessibility(t *testing.T) {
	src := `mindmap
accTitle: a neat acc title
accDescr: a neat description
root
  child
`
	d := mustParse(t, src)
	if d.AccTitle != "a neat acc title" || d.AccDescr != "a neat description" {
		t.Fatalf("acc = %q / %q", d.AccTitle, d.AccDescr)
	}
	if d.Root == nil || len(d.Root.Children) != 1 {
		t.Fatalf("tree = %+v", d.Nodes)
	}

	src = `mindmap
root
accDescr {
  a neat description
  on multiple lines
}
  child
`
	d = mustParse(t, src)
	if d.AccDescr != "a neat description\non multiple lines" {
		t.Errorf("multiline accDescr = %q", d.AccDescr)
	}
	if len(d.Root.Children) != 1 {
		t.Errorf("children after accDescr block = %d, want 1", len(d.Root.Children))
	}

	// 单行闭合的块。
	d = mustParse(t, "mindmap\nseed\naccDescr { one line }\n  child\n")
	if d.AccDescr != "one line" {
		t.Errorf("inline accDescr = %q", d.AccDescr)
	}
	if len(d.Root.Children) != 1 {
		t.Errorf("children = %d, want 1", len(d.Root.Children))
	}

	// 未闭合的块报错并带行号。
	msg := requireParseError(t, "mindmap\nroot\naccDescr {\n  never closed\n")
	if !strings.Contains(msg, "line 3") {
		t.Errorf("error should carry the opening line: %s", msg)
	}
}

func TestParse_FrontmatterTitle(t *testing.T) {
	src := "---\ntitle: 请求流程\n---\nmindmap\n  root\n    child\n"
	d := mustParse(t, src)
	if d.Title != "请求流程" {
		t.Errorf("Title = %q", d.Title)
	}
	if d.Root == nil || d.Root.Descr != "root" || len(d.Root.Children) != 1 {
		t.Fatalf("tree = %+v", d.Nodes)
	}

	// front-matter 之后的错误行号对应原始源码。
	msg := requireParseError(t, "---\ntitle: X\n---\nmindmap\nroot\n  child\notherRoot\n")
	if !strings.Contains(msg, "line 7") {
		t.Errorf("error should point at original line 7: %s", msg)
	}
	if !strings.Contains(msg, "There can be only one root") {
		t.Errorf("error should match mermaid wording: %s", msg)
	}

	// 没有 front-matter 时 Title 为空。
	d = mustParse(t, "mindmap\nroot\n")
	if d.Title != "" {
		t.Errorf("Title = %q, want empty", d.Title)
	}
}

func TestParse_EmptyDiagram(t *testing.T) {
	for _, src := range []string{"mindmap", "mindmap\n", "mindmap\n\n", "mindmap\n%% only a comment\n\n"} {
		d, err := Parse(src)
		if err != nil {
			t.Errorf("Parse(%q): %v", src, err)
			continue
		}
		if d.Root != nil || len(d.Nodes) != 0 {
			t.Errorf("Parse(%q) should have no nodes, got root=%v nodes=%d", src, d.Root, len(d.Nodes))
		}
	}
}

func TestParse_Errors(t *testing.T) {
	cases := []struct {
		name     string
		src      string
		wantLine string
		wantMsg  string
	}{
		{
			name:     "missing header",
			src:      "",
			wantLine: "line 1",
			wantMsg:  `expected "mindmap" header`,
		},
		{
			name:     "wrong header",
			src:      "flowchart TD\n  A --> B\n",
			wantLine: "line 1",
			wantMsg:  `expected "mindmap" header`,
		},
		{
			name:     "multiple roots",
			src:      "mindmap\n    root\n    fakeRoot\n",
			wantLine: "line 3",
			wantMsg:  `There can be only one root. No parent could be found for ("fakeRoot")`,
		},
		{
			name:     "root in wrong place",
			src:      "mindmap\n          root\n        fakeRoot\n    realRootWrongPlace\n",
			wantLine: "line 3",
			wantMsg:  "There can be only one root",
		},
		{
			name:     "dedent to root level",
			src:      "mindmap\nroot\n  a\n  b\nc\n",
			wantLine: "line 5",
			wantMsg:  "There can be only one root",
		},
		{
			name:     "unexpected single brace",
			src:      "mindmap\n  {broken\n",
			wantLine: "line 2",
			wantMsg:  "unexpected character",
		},
		{
			name:     "unterminated node description",
			src:      "mindmap\n  root[unclosed\n    child\n",
			wantLine: "line 2",
			wantMsg:  "unterminated node description",
		},
		{
			name:     "unterminated quoted description",
			src:      "mindmap\n  root[\"unclosed\n",
			wantLine: "line 2",
			wantMsg:  "unterminated quoted description",
		},
		{
			name:     "unterminated markdown string",
			src:      "mindmap\n  root[\"`unclosed\n",
			wantLine: "line 2",
			wantMsg:  "unterminated markdown string",
		},
		{
			name:     "empty node description",
			src:      "mindmap\n  root[]\n",
			wantLine: "line 2",
			wantMsg:  "expected node description",
		},
		{
			name:     "trailing text after node",
			src:      "mindmap\n  a[x] b[y]\n",
			wantLine: "line 2",
			wantMsg:  "unexpected text after statement",
		},
		{
			name:     "class decoration before node",
			src:      "mindmap\n:::hot\nroot\n",
			wantLine: "line 2",
			wantMsg:  "class decoration before any node",
		},
		{
			name:     "icon decoration before node",
			src:      "mindmap\n::icon(bomb)\nroot\n",
			wantLine: "line 2",
			wantMsg:  "icon decoration before any node",
		},
		{
			name:     "unterminated icon",
			src:      "mindmap\nroot\n::icon(bomb\n",
			wantLine: "line 3",
			wantMsg:  "unterminated ::icon(",
		},
		{
			name:     "trailing text after icon",
			src:      "mindmap\nroot\n::icon(bomb) extra\n",
			wantLine: "line 3",
			wantMsg:  "unexpected text after statement",
		},
		{
			name:     "unclosed paren in unquoted description",
			src:      "mindmap\n  a(x(y))\n",
			wantLine: "line 2",
			wantMsg:  "unexpected text after statement",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			msg := requireParseError(t, tc.src)
			if !strings.Contains(msg, tc.wantLine) {
				t.Errorf("error %q should contain %q", msg, tc.wantLine)
			}
			if !strings.Contains(msg, tc.wantMsg) {
				t.Errorf("error %q should contain %q", msg, tc.wantMsg)
			}
			if !strings.HasPrefix(msg, "mindmap: ") {
				t.Errorf("error %q should carry package prefix", msg)
			}
		})
	}
}

func TestParse_ErrorLineOffsets(t *testing.T) {
	// 错误行号指向源码（含 front-matter、注释与空行）。
	src := "---\ntitle: T\n---\n\n%% comment\nmindmap\n\nroot\n  a\n    b\n  c\n"
	d := mustParse(t, src)
	if len(d.Nodes) != 4 {
		t.Fatalf("nodes = %d, want 4", len(d.Nodes))
	}

	// 制造一个位于 front-matter 之后（原始第 7 行）的错误：第二个根节点。
	msg := requireParseError(t, "---\ntitle: T\n---\nmindmap\nroot\n  a\nb\n")
	if !strings.Contains(msg, "line 7") {
		t.Errorf("error = %q, want line 7", msg)
	}
}

func TestParse_CRLFAndBOM(t *testing.T) {
	d := mustParse(t, "\uFEFF---\r\ntitle: Windows\r\n---\r\nmindmap\r\nroot\r\n  child\r\n")
	if d.Title != "Windows" {
		t.Errorf("Title = %q", d.Title)
	}
	if d.Root == nil || len(d.Root.Children) != 1 {
		t.Fatalf("tree = %+v", d.Nodes)
	}
}

func TestParse_NodeByNodeID(t *testing.T) {
	d := mustParse(t, "mindmap\nroot\n  a[Alpha]\n  b[Beta]\n")
	if n := d.NodeByNodeID("a"); n == nil || n.Descr != "Alpha" {
		t.Errorf("NodeByNodeID(a) = %+v", n)
	}
	if n := d.NodeByNodeID("missing"); n != nil {
		t.Errorf("NodeByNodeID(missing) = %+v, want nil", n)
	}
	var nilDiagram *Diagram
	if got := nilDiagram.NodeByNodeID("a"); got != nil {
		t.Errorf("nil diagram NodeByNodeID = %+v", got)
	}
}

func TestParse_DirectivesAreSkipped(t *testing.T) {
	src := `%%{init: {
  "theme": "base",
  "mindmap": {"padding": 20}
} }%%
mindmap
  root
    child
`
	d := mustParse(t, src)
	if d.Root == nil || d.Root.Descr != "root" || len(d.Root.Children) != 1 {
		t.Fatalf("tree after directive = %+v", d.Nodes)
	}

	// 图中间出现的单行指令同样被跳过。
	d = mustParse(t, "mindmap\nroot\n    %%{init: {\"theme\":\"dark\"}}%%\n  child\n")
	if len(d.Root.Children) != 1 || d.Root.Children[0].Descr != "child" {
		t.Fatalf("tree with inline directive = %+v", d.Root.Children)
	}

	// 未闭合的指令报错并指向起始行。
	msg := requireParseError(t, "mindmap\nroot\n%%{init: {\n  never closed\n")
	if !strings.Contains(msg, "line 3") || !strings.Contains(msg, "unterminated %%{ ... }%% directive") {
		t.Errorf("unterminated directive error = %q", msg)
	}
}
