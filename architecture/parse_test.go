package architecture

import (
	"errors"
	"strings"
	"testing"
)

func mustParse(t *testing.T, src string) *Diagram {
	t.Helper()
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v\n%s", err, src)
	}
	return d
}

func TestParse_Header_AcceptsBothKeywords(t *testing.T) {
	for _, header := range []string{"architecture-beta", "architecture", "Architecture-Beta"} {
		d := mustParse(t, header+"\n  service a(server)[A]\n")
		if len(d.Services) != 1 || d.Services[0].ID != "a" {
			t.Fatalf("%s: services = %+v", header, d.Services)
		}
	}
}

func TestParse_Header_Missing(t *testing.T) {
	_, err := Parse("service a(server)[A]\n")
	var pe *ParseError
	if !errors.As(err, &pe) {
		t.Fatalf("err = %v, want *ParseError", err)
	}
	if pe.Line != 1 {
		t.Fatalf("line = %d, want 1", pe.Line)
	}
}

func TestParse_GroupServiceJunction(t *testing.T) {
	d := mustParse(t, `architecture-beta
    group api(cloud)[API]
    group inner(cloud)[Inner] in api
    service db(database)[Database] in api
    service disk1(disk)[Storage] in inner
    junction j1 in api
`)
	if len(d.Groups) != 2 {
		t.Fatalf("groups = %d, want 2", len(d.Groups))
	}
	if g := d.GroupByID("api"); g == nil || g.Icon != "cloud" || g.Title != "API" || g.In != "" {
		t.Fatalf("api = %+v", g)
	}
	if g := d.GroupByID("inner"); g == nil || g.In != "api" {
		t.Fatalf("inner = %+v", g)
	}
	if len(d.Services) != 2 {
		t.Fatalf("services = %d, want 2", len(d.Services))
	}
	if s := d.NodeByID("db"); s == nil || s.Kind != Service || s.Icon != "database" || s.Title != "Database" || s.In != "api" {
		t.Fatalf("db = %+v", s)
	}
	if s := d.NodeByID("disk1"); s == nil || s.In != "inner" {
		t.Fatalf("disk1 = %+v", s)
	}
	if len(d.Junctions) != 1 {
		t.Fatalf("junctions = %d, want 1", len(d.Junctions))
	}
	if j := d.NodeByID("j1"); j == nil || j.Kind != Junction || j.In != "api" {
		t.Fatalf("j1 = %+v", j)
	}
}

func TestParse_Service_IconText(t *testing.T) {
	d := mustParse(t, `architecture-beta
    service a("hello world")[A]
    service b[No Icon]
`)
	a := d.NodeByID("a")
	if a == nil || a.IconText != "hello world" || a.Icon != "" {
		t.Fatalf("a = %+v", a)
	}
	b := d.NodeByID("b")
	if b == nil || b.Icon != "" || b.IconText != "" || b.Title != "No Icon" {
		t.Fatalf("b = %+v", b)
	}
}

func TestParse_Edges_PortsAndArrows(t *testing.T) {
	d := mustParse(t, `architecture-beta
    service a(server)[A]
    service b(server)[B]
    a:R -- L:b
    a:B --> T:b
    a:L <-- R:b
    a:T <--> B:b
    a:R -[uses]- L:b
`)
	if len(d.Edges) != 5 {
		t.Fatalf("edges = %d, want 5", len(d.Edges))
	}
	cases := []struct {
		lhs, rhs           string
		lhsDir, rhsDir     Direction
		lhsArrow, rhsArrow byte
		title              string
	}{
		{"a", "b", Right, Left, 0, 0, ""},
		{"a", "b", Bottom, Top, 0, '>', ""},
		{"a", "b", Left, Right, '<', 0, ""},
		{"a", "b", Top, Bottom, '<', '>', ""},
		{"a", "b", Right, Left, 0, 0, "uses"},
	}
	for i, want := range cases {
		got := d.Edges[i]
		if got.LHS != want.lhs || got.RHS != want.rhs ||
			got.LHSDir != want.lhsDir || got.RHSDir != want.rhsDir ||
			got.LHSArrow != want.lhsArrow || got.RHSArrow != want.rhsArrow ||
			got.Title != want.title {
			t.Fatalf("edge %d = %+v, want %+v", i, got, want)
		}
	}
}

func TestParse_Edge_GroupModifier(t *testing.T) {
	d := mustParse(t, `architecture-beta
    group g1(cloud)[G1]
    group g2(cloud)[G2]
    service a(server)[A] in g1
    service b(server)[B] in g2
    a{group}:B --> T:b{group}
`)
	e := d.Edges[0]
	if !e.LHSGroup || !e.RHSGroup {
		t.Fatalf("edge = %+v, want both group modifiers", e)
	}
	if e.LHSDir != Bottom || e.RHSDir != Top || e.RHSArrow != '>' {
		t.Fatalf("edge = %+v", e)
	}
}

func TestParse_Comments(t *testing.T) {
	d := mustParse(t, `%%{init: {"theme": "dark"}}%%
architecture-beta
    %% 整行注释
    service a(server)[A] %% 行尾注释
    service b(server)[B]
    a:R -- L:b
`)
	if len(d.Services) != 2 || len(d.Edges) != 1 {
		t.Fatalf("services=%d edges=%d", len(d.Services), len(d.Edges))
	}
	if d.Services[0].Title != "A" {
		t.Fatalf("title = %q, want A", d.Services[0].Title)
	}
}

func TestParse_TitleAndAccessibility(t *testing.T) {
	d := mustParse(t, `architecture-beta
    title Simple Architecture Diagram
    accTitle: Accessibility Title
    accDescr: Accessibility Description
    service a(server)[A]
`)
	if d.Title != "Simple Architecture Diagram" {
		t.Fatalf("title = %q", d.Title)
	}
	if d.AccTitle != "Accessibility Title" {
		t.Fatalf("accTitle = %q", d.AccTitle)
	}
	if d.AccDescr != "Accessibility Description" {
		t.Fatalf("accDescr = %q", d.AccDescr)
	}
}

func TestParse_AccDescrBlock(t *testing.T) {
	d := mustParse(t, `architecture-beta
    accDescr {
        A diagram that spans
        several lines.
    }
    service a(server)[A]
`)
	if !strings.Contains(d.AccDescr, "several lines") {
		t.Fatalf("accDescr = %q", d.AccDescr)
	}
}

func TestParse_FrontmatterTitle(t *testing.T) {
	d := mustParse(t, `---
title: From Frontmatter
---
architecture-beta
    service a(server)[A]
`)
	if d.Title != "From Frontmatter" {
		t.Fatalf("title = %q", d.Title)
	}
}

func TestParse_Align(t *testing.T) {
	d := mustParse(t, `architecture-beta
    service a(server)[A]
    service b(server)[B]
    service c(server)[C]
    align row a b c
    align column a b
`)
	if len(d.Alignments) != 2 {
		t.Fatalf("alignments = %d, want 2", len(d.Alignments))
	}
	if !d.Alignments[0].Row || len(d.Alignments[0].Members) != 3 {
		t.Fatalf("align 0 = %+v", d.Alignments[0])
	}
	if d.Alignments[1].Row || len(d.Alignments[1].Members) != 2 {
		t.Fatalf("align 1 = %+v", d.Alignments[1])
	}
}

func TestParse_Errors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		line int
		want string
	}{
		{
			name: "unknown service in edge",
			src:  "architecture-beta\n  service a(server)[A]\n  a:R -- L:missing\n",
			line: 3,
			want: "unknown service",
		},
		{
			name: "duplicate id",
			src:  "architecture-beta\n  service a(server)[A]\n  service a(server)[B]\n",
			line: 3,
			want: "already in use",
		},
		{
			name: "bad port direction",
			src:  "architecture-beta\n  service a(server)[A]\n  service b(server)[B]\n  a:X -- L:b\n",
			line: 4,
			want: "port direction",
		},
		{
			name: "unterminated title",
			src:  "architecture-beta\n  service a(server)[A\n",
			line: 2,
			want: "unterminated",
		},
		{
			name: "unknown group",
			src:  "architecture-beta\n  service a(server)[A] in nope\n",
			line: 2,
			want: "unknown group",
		},
		{
			name: "group modifier without group",
			src:  "architecture-beta\n  service a(server)[A]\n  service b(server)[B]\n  a{group}:R -- L:b\n",
			line: 4,
			want: "not in a group",
		},
		{
			name: "align needs two members",
			src:  "architecture-beta\n  service a(server)[A]\n  align row a\n",
			line: 3,
			want: "at least two",
		},
		{
			name: "unrecognized statement",
			src:  "architecture-beta\n  bogus statement\n",
			line: 2,
			want: "unrecognized",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(tc.src)
			if err == nil {
				t.Fatalf("Parse(%q) = nil error", tc.src)
			}
			var pe *ParseError
			if !errors.As(err, &pe) {
				t.Fatalf("err = %v, want *ParseError", err)
			}
			if pe.Line != tc.line {
				t.Fatalf("line = %d, want %d (%v)", pe.Line, tc.line, err)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestParse_NoPanicOnGarbage(t *testing.T) {
	inputs := []string{
		"",
		"architecture-beta\n  group\n",
		"architecture-beta\n  service\n",
		"architecture-beta\n  junction\n",
		"architecture-beta\n  a\n",
		"architecture-beta\n  a:\n",
		"architecture-beta\n  a:R\n",
		"architecture-beta\n  a:R -\n",
		"architecture-beta\n  a:R -[x\n",
		"architecture-beta\n  align\n",
		"architecture-beta\n  accDescr {\n",
		"architecture-beta\n  service a(\n",
	}
	for _, src := range inputs {
		if _, err := Parse(src); err == nil {
			t.Fatalf("Parse(%q) = nil error, want error", src)
		}
	}
}
