package treemap

import (
	"errors"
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

func mustParseError(t *testing.T, src string) *ParseError {
	t.Helper()
	_, err := Parse(src)
	if err == nil {
		t.Fatalf("Parse(%q) succeeded, want error", src)
	}
	var pe *ParseError
	if !errors.As(err, &pe) {
		t.Fatalf("Parse(%q) error type = %T (%v), want *ParseError", src, err, err)
	}
	if pe.Line <= 0 {
		t.Errorf("Parse(%q) error line = %d, want >= 1", src, pe.Line)
	}
	if !strings.HasPrefix(err.Error(), "treemap: line ") {
		t.Errorf("Parse(%q) error text = %q, want prefix %q", src, err, "treemap: line ")
	}
	return pe
}

func TestParse_Header(t *testing.T) {
	cases := []struct {
		name string
		src  string
	}{
		{"treemap", "treemap\n"},
		{"treemap-beta", "treemap-beta\n"},
		{"uppercase", "TREEMAP-BETA\n"},
		{"leading spaces", "   treemap   \n"},
		{"leading comments", "%% comment\n\n  treemap-beta\n"},
		{"single line directive", "%%{init: {'theme': 'dark'}}%%\ntreemap\n"},
		{"multiline directive", "%%{init: {\n  'theme': 'dark'\n}}%%\ntreemap\n"},
		{"crlf", "treemap\r\n\"A\": 1\r\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := mustParse(t, c.src)
			if d.Root == nil {
				t.Fatal("Root is nil")
			}
		})
	}
}

func TestParse_DocsBasic(t *testing.T) {
	d := mustParse(t, `treemap-beta
"Category A"
    "Item A1": 10
    "Item A2": 20
"Category B"
    "Item B1": 15
    "Item B2": 25
`)
	if len(d.Roots) != 2 {
		t.Fatalf("Roots = %d, want 2", len(d.Roots))
	}
	a, b := d.Roots[0], d.Roots[1]
	if a.Name != "Category A" || b.Name != "Category B" {
		t.Fatalf("root names = %q, %q", a.Name, b.Name)
	}
	if a.IsLeaf || b.IsLeaf {
		t.Fatalf("sections marked as leaf")
	}
	if len(a.Children) != 2 || len(b.Children) != 2 {
		t.Fatalf("children = %d, %d, want 2, 2", len(a.Children), len(b.Children))
	}
	if a.Children[0].Name != "Item A1" || !a.Children[0].IsLeaf {
		t.Fatalf("first child = %+v", a.Children[0])
	}
	if a.Children[0].Value != 10 || !a.Children[0].HasValue {
		t.Fatalf("Item A1 value = %v (has=%v)", a.Children[0].Value, a.Children[0].HasValue)
	}
	if a.ValueSum != 30 {
		t.Errorf("Category A ValueSum = %v, want 30", a.ValueSum)
	}
	if b.ValueSum != 40 {
		t.Errorf("Category B ValueSum = %v, want 40", b.ValueSum)
	}
	if d.Root.ValueSum != 70 {
		t.Errorf("root ValueSum = %v, want 70", d.Root.ValueSum)
	}
	if a.Depth != 1 || a.Children[0].Depth != 2 {
		t.Errorf("depths = %d, %d, want 1, 2", a.Depth, a.Children[0].Depth)
	}
	if a.Children[0].Parent != a {
		t.Errorf("parent link broken")
	}
}

func TestParse_NestedHierarchy(t *testing.T) {
	d := mustParse(t, `treemap
"Products"
    "Electronics"
        "Phones": 50
        "Computers": 30
    "Clothing"
        "Men": 40
        "Women": 40
`)
	if len(d.Roots) != 1 {
		t.Fatalf("Roots = %d, want 1", len(d.Roots))
	}
	p := d.Roots[0]
	if len(p.Children) != 2 {
		t.Fatalf("Products children = %d, want 2", len(p.Children))
	}
	elec := p.Children[0]
	if elec.Name != "Electronics" || len(elec.Children) != 2 {
		t.Fatalf("Electronics = %+v", elec)
	}
	if elec.ValueSum != 80 {
		t.Errorf("Electronics ValueSum = %v, want 80", elec.ValueSum)
	}
	if p.ValueSum != 160 {
		t.Errorf("Products ValueSum = %v, want 160", p.ValueSum)
	}
}

func TestParse_TabIndentation(t *testing.T) {
	d := mustParse(t, "treemap\n\"A\"\n\t\"B\": 1\n\t\t\"C\": 2\n")
	if len(d.Roots) != 1 || len(d.Roots[0].Children) != 2 {
		t.Fatalf("tab hierarchy wrong: %+v", d.Roots)
	}
	// C 的缩进比 B 深，但 B 是叶子，不能成为父节点，因此 C 与 B 同级。
	if d.Roots[0].Children[1].Name != "C" {
		t.Errorf("C should be sibling of B, got %q", d.Roots[0].Children[1].Name)
	}
}

func TestParse_NumberFormats(t *testing.T) {
	cases := []struct {
		src  string
		want float64
	}{
		{`treemap` + "\n" + `"A": 1,234`, 1234},
		{`treemap` + "\n" + `"A": 1_000`, 1000},
		{`treemap` + "\n" + `"A": .5`, 0.5},
		{`treemap` + "\n" + `"A": 2.`, 2},
		{`treemap` + "\n" + `"A", 42`, 42},
	}
	for _, c := range cases {
		d := mustParse(t, c.src)
		if len(d.Roots) != 1 || !d.Roots[0].IsLeaf {
			t.Fatalf("Parse(%q): not a leaf", c.src)
		}
		if d.Roots[0].Value != c.want {
			t.Errorf("Parse(%q) value = %v, want %v", c.src, d.Roots[0].Value, c.want)
		}
	}
}

func TestParse_ClassDef(t *testing.T) {
	d := mustParse(t, `treemap
"Main"
    "A": 20
    "B":::important
        "B1": 10
    "C": 5

classDef important fill:#f96,stroke:#333,stroke-width:2px;
`)
	cd := d.ClassByName("important")
	if cd == nil {
		t.Fatal("classDef important not found")
	}
	if cd.Fill != "#f96" || cd.Stroke != "#333" {
		t.Errorf("classDef = %+v", cd)
	}
	if !cd.HasStrokeW || cd.StrokeWidth != 2 {
		t.Errorf("stroke-width = %v (has=%v), want 2", cd.StrokeWidth, cd.HasStrokeW)
	}
	b := d.Roots[0].Children[1]
	if b.Name != "B" || b.Class != "important" {
		t.Errorf("B = %+v", b)
	}
	if len(b.Children) != 1 || b.Children[0].Name != "B1" {
		t.Errorf("B children = %+v", b.Children)
	}
}

func TestParse_LeafClassSelector(t *testing.T) {
	d := mustParse(t, "treemap\n\"A\": 5:::hot\n")
	if d.Roots[0].Class != "hot" {
		t.Errorf("leaf class = %q, want hot", d.Roots[0].Class)
	}
}

func TestParse_TitleAndAccessibility(t *testing.T) {
	d := mustParse(t, `treemap
title My Treemap
accTitle: Accessible Title
accDescr: A short description
"A": 1
`)
	if d.Title != "My Treemap" {
		t.Errorf("Title = %q", d.Title)
	}
	if d.AccTitle != "Accessible Title" {
		t.Errorf("AccTitle = %q", d.AccTitle)
	}
	if d.AccDescr != "A short description" {
		t.Errorf("AccDescr = %q", d.AccDescr)
	}
}

func TestParse_AccDescrBlock(t *testing.T) {
	d := mustParse(t, `treemap
accDescr {
  multi line
  description
}
"A": 1
`)
	if !strings.Contains(d.AccDescr, "multi line") || !strings.Contains(d.AccDescr, "description") {
		t.Errorf("AccDescr = %q", d.AccDescr)
	}
}

func TestParse_FrontmatterTitle(t *testing.T) {
	d := mustParse(t, `---
title: From Frontmatter
---
treemap
"A": 1
`)
	if d.Title != "From Frontmatter" {
		t.Errorf("Title = %q, want From Frontmatter", d.Title)
	}
}

func TestParse_BodyTitleOverridesFrontmatter(t *testing.T) {
	d := mustParse(t, `---
title: From Frontmatter
---
treemap
title Body Title
"A": 1
`)
	if d.Title != "Body Title" {
		t.Errorf("Title = %q, want Body Title", d.Title)
	}
}

func TestParse_Comments(t *testing.T) {
	d := mustParse(t, `treemap
%% a full line comment
"A": 1 %% trailing comment
"B": 2
`)
	if len(d.Roots) != 2 {
		t.Fatalf("Roots = %d, want 2", len(d.Roots))
	}
	if d.Roots[0].Name != "A" || d.Roots[0].Value != 1 {
		t.Errorf("A = %+v", d.Roots[0])
	}
}

func TestParse_CommentInsideQuotes(t *testing.T) {
	d := mustParse(t, "treemap\n\"100%% done\": 1\n")
	if d.Roots[0].Name != "100%% done" {
		t.Errorf("name = %q, want %q", d.Roots[0].Name, "100%% done")
	}
}

func TestParse_EmptyDiagram(t *testing.T) {
	d := mustParse(t, "treemap\n")
	if len(d.Roots) != 0 {
		t.Errorf("Roots = %d, want 0", len(d.Roots))
	}
	if d.Root == nil {
		t.Fatal("Root should be a synthetic root")
	}
	if len(d.Root.Children) != 0 {
		t.Errorf("synthetic root children = %d, want 0", len(d.Root.Children))
	}
}

func TestParse_Errors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		line int
	}{
		{"missing header", `"A": 1`, 1},
		{"bad header", "flowchart\n", 1},
		{"text after keyword", "treemap extra\n", 1},
		{"unquoted name", "treemap\nA: 1\n", 2},
		{"unterminated quote", "treemap\n\"A: 1\n", 2},
		{"missing number", "treemap\n\"A\": abc\n", 2},
		{"text after name", "treemap\n\"A\" foo\n", 2},
		{"text after value", "treemap\n\"A\": 1 foo\n", 2},
		{"frontmatter offset", "---\ntitle: T\n---\ntreemap\nA: 1\n", 5},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			pe := mustParseError(t, c.src)
			if pe.Line != c.line {
				t.Errorf("error line = %d, want %d (%v)", pe.Line, c.line, pe)
			}
		})
	}
}

func TestParse_NoPanicOnGarbage(t *testing.T) {
	inputs := []string{
		"", "\n\n", "treemap\n\"\"", "treemap\n\"A\":", "treemap\n\"A\": ,",
		"treemap\n\"A\":::", "treemap\nclassDef\n", "treemap\naccDescr {\n",
	}
	for _, src := range inputs {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("Parse(%q) panicked: %v", src, r)
				}
			}()
			_, _ = Parse(src)
		}()
	}
}
