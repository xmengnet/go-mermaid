package c4

import (
	"strings"
	"testing"
)

func mustParse(t *testing.T, src string) *Diagram {
	t.Helper()
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return d
}

func TestParse_FiveDiagramTypes(t *testing.T) {
	cases := map[string]string{
		"C4Context":    "C4Context\nPerson(a, \"A\")\n",
		"C4Container":  "C4Container\nContainer(a, \"A\", \"Go\")\n",
		"C4Component":  "C4Component\nComponent(a, \"A\", \"Go\")\n",
		"C4Dynamic":    "C4Dynamic\nRel(a, b, \"calls\")\n",
		"C4Deployment": "C4Deployment\nNode(n, \"Node\")\n{\n}\n",
	}
	for want, src := range cases {
		d := mustParse(t, src)
		if d.Kind != want {
			t.Errorf("Kind = %q, want %q", d.Kind, want)
		}
	}
}

func TestParse_Elements(t *testing.T) {
	src := `C4Context
Person(p, "Person", "desc")
Person_Ext(pe, "External Person")
System(s, "System", "sys desc")
SystemDb(sdb, "System DB")
SystemQueue(sq, "System Queue")
System_Ext(se, "External System")
SystemDb_Ext(sdbe, "External DB")
SystemQueue_Ext(sqe, "External Queue")
Container(c, "Container", "Go", "container desc")
ContainerDb(cdb, "Container DB", "SQL")
ContainerQueue(cq, "Container Queue", "Kafka")
Container_Ext(ce, "External Container", "Node")
Component(cp, "Component", "Go", "component desc")
ComponentDb(cpdb, "Component DB", "SQL")
ComponentQueue(cpq, "Component Queue", "Kafka")
Component_Ext(cpe, "External Component", "Node")
`
	d := mustParse(t, src)
	if len(d.Elements) != 16 {
		t.Fatalf("len(Elements) = %d, want 16", len(d.Elements))
	}
	p := d.Element("p")
	if p == nil || p.Kind != KindPerson || p.Label != "Person" || p.Descr != "desc" {
		t.Fatalf("person = %+v", p)
	}
	if !d.Element("pe").External() {
		t.Errorf("pe should be external")
	}
	c := d.Element("c")
	if c.Kind != KindContainer || c.Techn != "Go" || c.Descr != "container desc" {
		t.Errorf("container = %+v", c)
	}
	if !d.Element("sdb").IsDB() {
		t.Errorf("sdb should be db")
	}
	if !d.Element("sq").IsQueue() {
		t.Errorf("sq should be queue")
	}
	if got := d.Element("s").Stereotype(); got != "Software System" {
		t.Errorf("system stereotype = %q", got)
	}
	if got := d.Element("c").Stereotype(); got != "Container" {
		t.Errorf("container stereotype = %q", got)
	}
}

func TestParse_Boundaries(t *testing.T) {
	src := `C4Container
Enterprise_Boundary(bank, "Bank") {
    System_Boundary(sys, "System") {
        Container(c, "Container", "Go")
    }
    Container_Boundary(cb, "Container Boundary") {
        Component(cp, "Component", "Go")
    }
}
Boundary(plain, "Plain", "custom")
{
}
Deployment_Node(node, "Node", "node type", "node desc") {
    Container(nc, "Node Container", "Go")
}
Node_L(nl, "Left")
{
}
Node_R(nr, "Right")
{
}
`
	d := mustParse(t, src)
	if len(d.Boundaries) != 7 {
		t.Fatalf("len(Boundaries) = %d, want 7", len(d.Boundaries))
	}
	bank := d.Boundary("bank")
	if bank == nil || bank.Type != BoundaryTypeEnterprise || bank.Parent != "" {
		t.Fatalf("bank = %+v", bank)
	}
	sys := d.Boundary("sys")
	if sys == nil || sys.Parent != "bank" || sys.Type != BoundaryTypeSystemBnd {
		t.Fatalf("sys = %+v", sys)
	}
	if c := d.Element("c"); c == nil || c.Parent != "sys" {
		t.Fatalf("container parent = %+v", c)
	}
	if cp := d.Element("cp"); cp == nil || cp.Parent != "cb" {
		t.Fatalf("component parent = %+v", cp)
	}
	if plain := d.Boundary("plain"); plain == nil || plain.Type != "custom" {
		t.Fatalf("plain = %+v", plain)
	}
	node := d.Boundary("node")
	if node == nil || !node.IsDeploymentNode() || node.NodeType != "node" || node.Descr != "node desc" {
		t.Fatalf("node = %+v", node)
	}
	if nl := d.Boundary("nl"); nl == nil || nl.NodeType != "nodeL" {
		t.Fatalf("nl = %+v", nl)
	}
	if nr := d.Boundary("nr"); nr == nil || nr.NodeType != "nodeR" {
		t.Fatalf("nr = %+v", nr)
	}
}

func TestParse_Rels(t *testing.T) {
	src := `C4Context
Person(a, "A")
System(b, "B")
Rel(a, b, "uses", "HTTPS")
BiRel(a, b, "bidirectional")
Rel_Up(a, b, "up")
Rel_Down(a, b, "down")
Rel_Left(a, b, "left")
Rel_Right(a, b, "right")
Rel_Back(a, b, "back")
RelIndex(1, a, b, "indexed")
`
	d := mustParse(t, src)
	// 同一对端点只保留一条，后写的覆盖字段。
	if len(d.Rels) != 1 {
		t.Fatalf("len(Rels) = %d, want 1", len(d.Rels))
	}
	r := d.Rel("a", "b")
	if r == nil || r.Kind != RelKind || r.Label != "indexed" {
		t.Fatalf("rel = %+v", r)
	}
}

func TestParse_RelKinds(t *testing.T) {
	cases := map[string]string{
		"Rel":       RelKind,
		"BiRel":     BiRelKind,
		"Rel_Up":    RelUpKind,
		"Rel_U":     RelUpKind,
		"Rel_Down":  RelDownKind,
		"Rel_D":     RelDownKind,
		"Rel_Left":  RelLeftKind,
		"Rel_L":     RelLeftKind,
		"Rel_Right": RelRightKind,
		"Rel_R":     RelRightKind,
		"Rel_Back":  RelBackKind,
	}
	for kw, want := range cases {
		src := "C4Context\nPerson(a, \"A\")\nSystem(b, \"B\")\n" + kw + "(a, b, \"x\")\n"
		d := mustParse(t, src)
		if len(d.Rels) != 1 || d.Rels[0].Kind != want {
			t.Errorf("%s: kind = %q, want %q", kw, d.Rels[0].Kind, want)
		}
	}
}

func TestParse_Styles(t *testing.T) {
	src := `C4Context
Person(a, "A")
System(b, "B")
Rel(a, b, "uses")
UpdateElementStyle(a, $bgColor="#ff0000", $fontColor="#00ff00", $borderColor="#0000ff", $shape="box")
UpdateRelStyle(a, b, $textColor="#111111", $lineColor="#222222", $offsetX="10", $offsetY="-5")
UpdateLayoutConfig($c4ShapeInRow="2", $c4BoundaryInRow="3")
`
	d := mustParse(t, src)
	a := d.Element("a")
	if a.BgColor != "#ff0000" || a.FontColor != "#00ff00" || a.BorderColor != "#0000ff" || a.Shape != "box" {
		t.Fatalf("element style = %+v", a)
	}
	r := d.Rel("a", "b")
	if r.TextColor != "#111111" || r.LineColor != "#222222" || r.OffsetX != 10 || r.OffsetY != -5 {
		t.Fatalf("rel style = %+v", r)
	}
	if d.Config.ShapeInRow != 2 || d.Config.BoundaryInRow != 3 {
		t.Fatalf("config = %+v", d.Config)
	}
}

func TestParse_NamedAttributes(t *testing.T) {
	src := `C4Context
Person(a, "A", $descr="named descr", $tags="person", $link="https://example.com")
`
	d := mustParse(t, src)
	a := d.Element("a")
	if a.Descr != "named descr" || a.Tags != "person" || a.Link != "https://example.com" {
		t.Fatalf("named attrs = %+v", a)
	}
}

func TestParse_Comments(t *testing.T) {
	src := `%% leading comment
C4Context
%% another comment
Person(a, "A") %% trailing comment
%%{init: {"theme": "dark"}}%%
System(b, "B")
`
	d := mustParse(t, src)
	if len(d.Elements) != 2 {
		t.Fatalf("len(Elements) = %d, want 2", len(d.Elements))
	}
}

func TestParse_MultilineDirective(t *testing.T) {
	src := `C4Context
%%{
  init: {
    "theme": "forest"
  }
}%%
Person(a, "A")
`
	d := mustParse(t, src)
	if len(d.Elements) != 1 {
		t.Fatalf("len(Elements) = %d, want 1", len(d.Elements))
	}
}

func TestParse_Frontmatter(t *testing.T) {
	src := `---
title: My C4 Diagram
---
C4Context
Person(a, "A")
`
	d := mustParse(t, src)
	if d.Title != "My C4 Diagram" {
		t.Fatalf("Title = %q", d.Title)
	}
}

func TestParse_AccTitleAndDescr(t *testing.T) {
	src := `C4Context
accTitle: Accessible Title
accDescr: Accessible description
Person(a, "A")
`
	d := mustParse(t, src)
	if d.AccTitle != "Accessible Title" || d.Title != "Accessible Title" {
		t.Fatalf("AccTitle = %q, Title = %q", d.AccTitle, d.Title)
	}
	if d.AccDescr != "Accessible description" {
		t.Fatalf("AccDescr = %q", d.AccDescr)
	}
}

func TestParse_AccDescrMultiline(t *testing.T) {
	src := `C4Context
accDescr {
  line one
  line two
}
Person(a, "A")
`
	d := mustParse(t, src)
	if !strings.Contains(d.AccDescr, "line one") || !strings.Contains(d.AccDescr, "line two") {
		t.Fatalf("AccDescr = %q", d.AccDescr)
	}
}

func TestParse_Direction(t *testing.T) {
	d := mustParse(t, "C4Context\ndirection LR\nPerson(a, \"A\")\n")
	if d.Direction != "LR" {
		t.Fatalf("Direction = %q", d.Direction)
	}
}

func TestParse_Errors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		line int
	}{
		{"missing header", "Person(a, \"A\")\n", 1},
		{"unknown keyword", "C4Context\nBogus(a, \"A\")\n", 2},
		{"unclosed boundary", "C4Context\nSystem_Boundary(b, \"B\") {\nPerson(a, \"A\")\n", 2},
		{"missing brace", "C4Context\nSystem_Boundary(b, \"B\")\nPerson(a, \"A\")\n", 3},
		{"extra brace", "C4Context\n}\n", 2},
		{"missing paren", "C4Context\nPerson\n", 2},
		{"unterminated paren", "C4Context\nPerson(a, \"A\"\n", 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(tc.src)
			if err == nil {
				t.Fatalf("expected error")
			}
			pe, ok := err.(*ParseError)
			if !ok {
				t.Fatalf("error type = %T, want *ParseError", err)
			}
			if pe.Line != tc.line {
				t.Fatalf("line = %d, want %d (%v)", pe.Line, tc.line, err)
			}
		})
	}
}

func TestParse_Empty(t *testing.T) {
	d := mustParse(t, "C4Context\n")
	if len(d.Elements) != 0 || len(d.Boundaries) != 0 {
		t.Fatalf("expected empty diagram")
	}
}
