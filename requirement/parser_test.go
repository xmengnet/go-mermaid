package requirement

import (
	"errors"
	"strings"
	"testing"

	"github.com/xmengnet/go-mermaid/diagram"
)

// TestParse_RequirementBlock 覆盖完整的需求块定义。
func TestParse_RequirementBlock(t *testing.T) {
	src := `requirementDiagram

requirement test_req {
id: test_id
text: the test text.
risk: high
verifymethod: analysis
}
`
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(d.Requirements) != 1 {
		t.Fatalf("requirements = %d, want 1", len(d.Requirements))
	}
	r := d.Requirements[0]
	if r.Name != "test_req" {
		t.Errorf("name = %q", r.Name)
	}
	if r.Type != TypeRequirement {
		t.Errorf("type = %q", r.Type)
	}
	if r.ID != "test_id" {
		t.Errorf("id = %q", r.ID)
	}
	if r.Text != "the test text." {
		t.Errorf("text = %q", r.Text)
	}
	if r.Risk != RiskHigh {
		t.Errorf("risk = %q", r.Risk)
	}
	if r.VerifyMethod != VerifyAnalysis {
		t.Errorf("verify = %q", r.VerifyMethod)
	}
	if len(d.Elements) != 0 || len(d.Relations) != 0 {
		t.Errorf("unexpected elements/relations: %d/%d", len(d.Elements), len(d.Relations))
	}
}

// TestParse_RequirementTypes 覆盖六种需求类型关键字。
func TestParse_RequirementTypes(t *testing.T) {
	cases := map[string]RequirementType{
		"requirement":            TypeRequirement,
		"functionalRequirement":  TypeFunctional,
		"interfaceRequirement":   TypeInterface,
		"performanceRequirement": TypePerformance,
		"physicalRequirement":    TypePhysical,
		"designConstraint":       TypeDesignConstraint,
	}
	for kw, want := range cases {
		src := "requirementDiagram\n" + kw + " r {\nid: x\n}\n"
		d, err := Parse(src)
		if err != nil {
			t.Fatalf("%s: Parse: %v", kw, err)
		}
		if len(d.Requirements) != 1 {
			t.Fatalf("%s: requirements = %d", kw, len(d.Requirements))
		}
		if got := d.Requirements[0].Type; got != want {
			t.Errorf("%s: type = %q, want %q", kw, got, want)
		}
	}
}

// TestParse_ElementBlock 覆盖元素块定义。
func TestParse_ElementBlock(t *testing.T) {
	src := `requirementDiagram
element test_el {
type: test_type
docref: test_ref
}
`
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(d.Elements) != 1 {
		t.Fatalf("elements = %d, want 1", len(d.Elements))
	}
	e := d.Elements[0]
	if e.Name != "test_el" || e.Type != "test_type" || e.DocRef != "test_ref" {
		t.Errorf("element = %+v", e)
	}
	if len(d.Requirements) != 0 {
		t.Errorf("requirements = %d, want 0", len(d.Requirements))
	}
}

// TestParse_Relationships 覆盖正向与反向两种关系写法。
func TestParse_Relationships(t *testing.T) {
	src := `requirementDiagram
a - contains -> b
c <- copies - d
e - satisfies -> f
`
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(d.Relations) != 3 {
		t.Fatalf("relations = %d, want 3", len(d.Relations))
	}
	want := []Relation{
		{Type: RelContains, Src: "a", Dst: "b"},
		{Type: RelCopies, Src: "c", Dst: "d"},
		{Type: RelSatisfies, Src: "e", Dst: "f"},
	}
	for i, w := range want {
		if got := *d.Relations[i]; got != w {
			t.Errorf("relation %d = %+v, want %+v", i, got, w)
		}
	}
}

// TestParse_AllRelationTypes 覆盖七种关系类型。
func TestParse_AllRelationTypes(t *testing.T) {
	types := []RelationType{RelContains, RelCopies, RelDerives, RelSatisfies, RelVerifies, RelRefines, RelTraces}
	for _, rt := range types {
		src := "requirementDiagram\na - " + string(rt) + " -> b\n"
		d, err := Parse(src)
		if err != nil {
			t.Fatalf("%s: Parse: %v", rt, err)
		}
		if len(d.Relations) != 1 || d.Relations[0].Type != rt {
			t.Fatalf("%s: relations = %+v", rt, d.Relations)
		}
	}
}

// TestParse_Comments 覆盖 `%%` 与 `#` 注释。
func TestParse_Comments(t *testing.T) {
	src := `%% 头部注释
requirementDiagram
# 井号注释
requirement r {
%% 块内注释
id: x
}
`
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(d.Requirements) != 1 || d.Requirements[0].ID != "x" {
		t.Fatalf("requirements = %+v", d.Requirements)
	}
}

// TestParse_FrontmatterTitle 覆盖 YAML front-matter 的 title。
func TestParse_FrontmatterTitle(t *testing.T) {
	src := `---
title: 需求示例
---
requirementDiagram
requirement r {
id: x
}
`
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if d.Title != "需求示例" {
		t.Errorf("title = %q", d.Title)
	}
}

// TestParse_AccTitleAndDescr 覆盖 accTitle / accDescr 的单行与多行写法。
func TestParse_AccTitleAndDescr(t *testing.T) {
	src := `requirementDiagram
accTitle: test title
accDescr: my chart description
element e {
type: t
}
`
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if d.Title != "test title" {
		t.Errorf("title = %q", d.Title)
	}
	if d.Description != "my chart description" {
		t.Errorf("description = %q", d.Description)
	}

	multi := `requirementDiagram
accTitle: test title
accDescr {
  my chart description
  line 2
}
element e {
type: t
}
`
	d, err = Parse(multi)
	if err != nil {
		t.Fatalf("Parse multiline: %v", err)
	}
	if want := "my chart description\nline 2"; d.Description != want {
		t.Errorf("description = %q, want %q", d.Description, want)
	}
}

// TestParse_Direction 覆盖 direction 语句。
func TestParse_Direction(t *testing.T) {
	cases := map[string]diagram.Direction{
		"TB": diagram.TB,
		"BT": diagram.BT,
		"LR": diagram.LR,
		"RL": diagram.RL,
	}
	for kw, want := range cases {
		d, err := Parse("requirementDiagram\ndirection " + kw + "\n")
		if err != nil {
			t.Fatalf("%s: Parse: %v", kw, err)
		}
		if d.Direction != want {
			t.Errorf("%s: direction = %q, want %q", kw, d.Direction, want)
		}
	}
}

// TestParse_StyleAndClass 覆盖 style / classDef / class 与 `A:::cls`。
func TestParse_StyleAndClass(t *testing.T) {
	src := `requirementDiagram
classDef important fill:#f9f,stroke:#333
requirement r:::important {
id: x
}
element e {
type: t
}
class e important
style r fill:#ff0
`
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(d.StyleClasses) != 1 || d.StyleClasses["important"] == nil {
		t.Fatalf("style classes = %+v", d.StyleClasses)
	}
	styles := d.StylesOf("r")
	if styles["fill"] != "#ff0" {
		t.Errorf("r fill = %q, want inline style to win", styles["fill"])
	}
	if styles["stroke"] != "#333" {
		t.Errorf("r stroke = %q, want classDef stroke", styles["stroke"])
	}
	if got := d.StylesOf("e")["fill"]; got != "#f9f" {
		t.Errorf("e fill = %q, want classDef fill", got)
	}
}

// TestParse_DuplicateRequirementIgnored 复刻上游 addRequirement 的行为：
// 同名需求只保留第一次定义。
func TestParse_DuplicateRequirementIgnored(t *testing.T) {
	src := `requirementDiagram
requirement r {
id: first
}
requirement r {
id: second
}
`
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(d.Requirements) != 1 {
		t.Fatalf("requirements = %d, want 1", len(d.Requirements))
	}
	if d.Requirements[0].ID != "first" {
		t.Errorf("id = %q, want first", d.Requirements[0].ID)
	}
}

// TestParse_QuotedNames 覆盖带引号的名字与字段值。
func TestParse_QuotedNames(t *testing.T) {
	src := `requirementDiagram
requirement "my req" {
id: "a b"
text: "text with: colon"
}
`
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	r := d.Requirements[0]
	if r.Name != "my req" {
		t.Errorf("name = %q", r.Name)
	}
	if r.ID != "a b" {
		t.Errorf("id = %q", r.ID)
	}
	if r.Text != "text with: colon" {
		t.Errorf("text = %q", r.Text)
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
			src:  "requirement r {\nid: x\n}\n",
			line: 1,
			want: "requirementDiagram",
		},
		{
			name: "empty source",
			src:  "",
			line: 0,
			want: "requirementDiagram",
		},
		{
			name: "unknown field",
			src:  "requirementDiagram\nrequirement r {\nid: x\nbogus: y\n}\n",
			line: 4,
			want: "unknown requirement field",
		},
		{
			name: "unterminated block",
			src:  "requirementDiagram\nrequirement r {\nid: x\n",
			line: 2,
			want: "unterminated block",
		},
		{
			name: "missing brace",
			src:  "requirementDiagram\nrequirement r\nid: x\n}\n",
			line: 2,
			want: "expected '{'",
		},
		{
			name: "bad risk",
			src:  "requirementDiagram\nrequirement r {\nrisk: extreme\n}\n",
			line: 3,
			want: "unknown risk level",
		},
		{
			name: "bad verify method",
			src:  "requirementDiagram\nrequirement r {\nverifymethod: vibes\n}\n",
			line: 3,
			want: "unknown verification method",
		},
		{
			name: "bad direction",
			src:  "requirementDiagram\ndirection sideways\n",
			line: 2,
			want: "unknown direction",
		},
		{
			name: "unknown statement",
			src:  "requirementDiagram\nhello world\n",
			line: 2,
			want: "unknown statement",
		},
		{
			name: "unterminated accDescr",
			src:  "requirementDiagram\naccDescr {\nfoo\n",
			line: 2,
			want: "unterminated accDescr",
		},
		{
			name: "unknown element field",
			src:  "requirementDiagram\nelement e {\ncolour: red\n}\n",
			line: 3,
			want: "unknown element field",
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
		"requirementDiagram\n{\n",
		"requirementDiagram\n}\n",
		"requirementDiagram\nrequirement {\n}\n",
		"requirementDiagram\na - contains ->\n",
		"requirementDiagram\nstyle\n",
		"requirementDiagram\nclassDef\n",
		"requirementDiagram\nclass\n",
		"requirementDiagram\naccDescr\n",
		"requirementDiagram\n:::x\n",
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
