package kanban

import (
	"errors"
	"strings"
	"testing"
)

// TestParse_SimpleRoot 覆盖只有一个节点的看板。
func TestParse_SimpleRoot(t *testing.T) {
	d, err := Parse("kanban\n    root\n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(d.Columns) != 1 {
		t.Fatalf("columns = %d, want 1", len(d.Columns))
	}
	if d.Columns[0].Label != "root" || d.Columns[0].ID != "root" {
		t.Errorf("column = %+v", d.Columns[0])
	}
	if len(d.Columns[0].Cards) != 0 {
		t.Errorf("cards = %d, want 0", len(d.Columns[0].Cards))
	}
}

// TestParse_Hierarchy 覆盖一列两卡片的层级。
func TestParse_Hierarchy(t *testing.T) {
	d, err := Parse("kanban\n    root\n      child1\n      child2\n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(d.Columns) != 1 {
		t.Fatalf("columns = %d, want 1", len(d.Columns))
	}
	cards := d.Columns[0].Cards
	if len(cards) != 2 {
		t.Fatalf("cards = %d, want 2", len(cards))
	}
	if cards[0].Label != "child1" || cards[1].Label != "child2" {
		t.Errorf("cards = %+v", cards)
	}
}

// TestParse_FlattenedNesting 复刻上游「不区分更深层级」的行为：
// 三层嵌套的叶子节点仍然属于第一列。
func TestParse_FlattenedNesting(t *testing.T) {
	d, err := Parse("kanban\n    root\n      child1\n        leaf1\n      child2\n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(d.Columns) != 1 {
		t.Fatalf("columns = %d, want 1", len(d.Columns))
	}
	if n := len(d.Columns[0].Cards); n != 3 {
		t.Errorf("cards = %d, want 3", n)
	}
}

// TestParse_MultipleSections 覆盖多列。
func TestParse_MultipleSections(t *testing.T) {
	d, err := Parse("kanban\n    section1\n    section2\n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(d.Columns) != 2 {
		t.Fatalf("columns = %d, want 2", len(d.Columns))
	}
	if d.Columns[0].Label != "section1" || d.Columns[1].Label != "section2" {
		t.Errorf("columns = %+v", d.Columns)
	}
}

// TestParse_NodeShapes 覆盖各种节点写法。
func TestParse_NodeShapes(t *testing.T) {
	cases := []struct {
		src       string
		wantID    string
		wantLabel string
	}{
		{"kanban\n  root\n", "root", "root"},
		{"kanban\n  (root)\n", "root", "root"},
		{"kanban\n  id1[Todo]\n", "id1", "Todo"},
		{"kanban\n  [Todo]\n", "Todo", "Todo"},
		{"kanban\n  id1((Todo))\n", "id1", "Todo"},
		{"kanban\n  id1{{Todo}}\n", "id1", "Todo"},
		{"kanban\n  id1(-Todo-)\n", "id1", "Todo"},
		{"kanban\n  id1[\"Quoted label\"]\n", "id1", "Quoted label"},
	}
	for _, c := range cases {
		d, err := Parse(c.src)
		if err != nil {
			t.Fatalf("%q: Parse: %v", c.src, err)
		}
		if len(d.Columns) != 1 {
			t.Fatalf("%q: columns = %d", c.src, len(d.Columns))
		}
		col := d.Columns[0]
		if col.ID != c.wantID || col.Label != c.wantLabel {
			t.Errorf("%q: column = %+v, want id=%q label=%q", c.src, col, c.wantID, c.wantLabel)
		}
	}
}

// TestParse_Metadata 覆盖单行与多行元数据。
func TestParse_Metadata(t *testing.T) {
	src := `kanban
  root@{ priority: high }
    id1[Card]@{
      assigned: knsv
      ticket: MC-1234
      icon: star
      descr: "long text"
    }
`
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if d.Columns[0].Priority != "high" {
		t.Errorf("column priority = %q", d.Columns[0].Priority)
	}
	card := d.Columns[0].Cards[0]
	if card.Assigned != "knsv" || card.Ticket != "MC-1234" || card.Icon != "star" || card.Descr != "long text" {
		t.Errorf("card meta = %+v", card.Meta)
	}
}

// TestParse_MetadataLabelOverride 覆盖 `label:` 覆盖显示文本。
func TestParse_MetadataLabelOverride(t *testing.T) {
	d, err := Parse("kanban\n  root@{ icon: star, label: 'fix things' }\n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := d.Columns[0].Label; got != "fix things" {
		t.Errorf("label = %q, want fix things", got)
	}
	if got := d.Columns[0].ID; got != "root" {
		t.Errorf("id = %q, want root", got)
	}
}

// TestParse_MetadataMergedIntoExistingNode 覆盖 `id@{...}` 写在列层级时
// 合并到已有卡片（上游会因此多出一列同名空列）。
func TestParse_MetadataMergedIntoExistingNode(t *testing.T) {
	src := `kanban
  Todo
    id2[Create JISON]
  id2@{
    assigned: knsv
  }
`
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(d.Columns) != 1 {
		t.Fatalf("columns = %d, want 1", len(d.Columns))
	}
	cards := d.Columns[0].Cards
	if len(cards) != 1 {
		t.Fatalf("cards = %d, want 1", len(cards))
	}
	if cards[0].Assigned != "knsv" {
		t.Errorf("assigned = %q", cards[0].Assigned)
	}
	if cards[0].Label != "Create JISON" {
		t.Errorf("label = %q", cards[0].Label)
	}
}

// TestParse_Decorations 覆盖 `:::class` 与 `::icon(...)` 两种装饰。
func TestParse_Decorations(t *testing.T) {
	src := `kanban
  root[The root]
  :::m-4 p-8
  ::icon(bomb)
`
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	col := d.Columns[0]
	if col.Classes != "m-4 p-8" {
		t.Errorf("classes = %q", col.Classes)
	}
	if col.Icon != "bomb" {
		t.Errorf("icon = %q", col.Icon)
	}
}

// TestParse_InlineDecorations 覆盖写在同一行上的装饰。
func TestParse_InlineDecorations(t *testing.T) {
	src := "kanban\n  root[The root]:::hot::icon(bomb)\n"
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	col := d.Columns[0]
	if col.Label != "The root" {
		t.Errorf("label = %q", col.Label)
	}
	if col.Classes != "hot" {
		t.Errorf("classes = %q", col.Classes)
	}
	if col.Icon != "bomb" {
		t.Errorf("icon = %q", col.Icon)
	}
}

// TestParse_Comments 覆盖 `%%` 注释。
func TestParse_Comments(t *testing.T) {
	src := `%% 头部注释
kanban
  %% 列注释
  Todo
    %% 卡片注释
    Card
`
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(d.Columns) != 1 || len(d.Columns[0].Cards) != 1 {
		t.Fatalf("columns = %+v", d.Columns)
	}
}

// TestParse_FrontmatterTitle 覆盖 front-matter 的 title。
func TestParse_FrontmatterTitle(t *testing.T) {
	src := "---\ntitle: 我的看板\n---\nkanban\n  Todo\n"
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if d.Title != "我的看板" {
		t.Errorf("title = %q", d.Title)
	}
}

// TestParse_Errors 覆盖各类错误与它们的行号。
func TestParse_Errors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		line int
		want string
	}{
		{
			name: "missing header",
			src:  "  root\n",
			line: 1,
			want: "kanban",
		},
		{
			name: "empty source",
			src:  "",
			line: 0,
			want: "kanban",
		},
		{
			name: "items without section",
			src:  "kanban\n          root\n        fakeRoot\n    realRootWrongPlace\n",
			line: 3,
			want: "items without section",
		},
		{
			name: "unknown metadata field",
			src:  "kanban\n  root@{ colour: red }\n",
			line: 2,
			want: "unknown metadata field",
		},
		{
			name: "bad shape",
			src:  "kanban\n  root@{ shape: kanban_Item }\n",
			line: 2,
			want: "no such shape",
		},
		{
			name: "unterminated metadata",
			src:  "kanban\n  root@{\n    icon: star\n",
			line: 2,
			want: "unterminated metadata",
		},
		{
			name: "style statement",
			src:  "kanban\n  root\n  style root fill:#f9f\n",
			line: 3,
			want: "not supported",
		},
		{
			name: "decoration without node",
			src:  "kanban\n  :::hot\n",
			line: 2,
			want: "without a node",
		},
		{
			name: "unterminated icon",
			src:  "kanban\n  root\n  ::icon(bomb\n",
			line: 3,
			want: "unterminated ::icon",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Parse(c.src)
			if err == nil {
				t.Fatalf("Parse succeeded, want error")
			}
			var pe *ParseError
			if !errors.As(err, &pe) {
				t.Fatalf("error type = %T, want *ParseError", err)
			}
			if pe.Line != c.line {
				t.Errorf("line = %d, want %d (%v)", pe.Line, c.line, err)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("error = %q, want it to contain %q", err, c.want)
			}
		})
	}
}

// TestParse_NoPanicOnGarbage 保证任意输入都只返回错误，不会 panic。
func TestParse_NoPanicOnGarbage(t *testing.T) {
	inputs := []string{
		"kanban\n@{\n",
		"kanban\n  @{}\n",
		"kanban\n  []\n",
		"kanban\n  ((\n",
		"kanban\n  root@{\n",
		"kanban\n  :::\n",
		"kanban\n  ::icon(\n",
		"kanban\n  root@{ : }\n",
		"kanban\n  root@{ label: }\n",
	}
	for _, src := range inputs {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("Parse(%q) panicked: %v", src, r)
				}
			}()
			_, _ = Parse(src)
		}()
	}
}
