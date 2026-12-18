package quadrant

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
	if !strings.HasPrefix(err.Error(), "quadrant: line ") {
		t.Errorf("Parse(%q) error text = %q, want prefix %q", src, err, "quadrant: line ")
	}
	return pe
}

const docsExample = `quadrantChart
    title Reach and engagement of campaigns
    x-axis Low Reach --> High Reach
    y-axis Low Engagement --> High Engagement
    quadrant-1 We should expand
    quadrant-2 Need to promote
    quadrant-3 Re-evaluate
    quadrant-4 May be improved
    Campaign A: [0.3, 0.6]
    Campaign B: [0.45, 0.23]
    Campaign C: [0.57, 0.69]
    Campaign D: [0.78, 0.34]
    Campaign E: [0.40, 0.34]
    Campaign F: [0.35, 0.78]
`

func TestParse_HeaderOnly(t *testing.T) {
	for _, src := range []string{"quadrantChart", "quadrantChart\n", "  QUADRANTCHART  \n", "%% c\nquadrantChart\n"} {
		d := mustParse(t, src)
		if len(d.Points) != 0 {
			t.Errorf("Parse(%q) points = %d, want 0", src, len(d.Points))
		}
	}
}

func TestParse_DocsExample(t *testing.T) {
	d := mustParse(t, docsExample)
	if d.Title != "Reach and engagement of campaigns" {
		t.Errorf("Title = %q", d.Title)
	}
	if d.XAxisLeft != "Low Reach" || d.XAxisRight != "High Reach" {
		t.Errorf("x-axis = %q --> %q", d.XAxisLeft, d.XAxisRight)
	}
	if d.YAxisBottom != "Low Engagement" || d.YAxisTop != "High Engagement" {
		t.Errorf("y-axis = %q --> %q", d.YAxisBottom, d.YAxisTop)
	}
	wantQ := [4]string{"We should expand", "Need to promote", "Re-evaluate", "May be improved"}
	if d.Quadrants != wantQ {
		t.Errorf("Quadrants = %v, want %v", d.Quadrants, wantQ)
	}
	if len(d.Points) != 6 {
		t.Fatalf("len(Points) = %d, want 6", len(d.Points))
	}
	want := []struct {
		label string
		x, y  float64
	}{
		{"Campaign A", 0.3, 0.6},
		{"Campaign B", 0.45, 0.23},
		{"Campaign C", 0.57, 0.69},
		{"Campaign D", 0.78, 0.34},
		{"Campaign E", 0.40, 0.34},
		{"Campaign F", 0.35, 0.78},
	}
	for i, w := range want {
		got := d.Points[i]
		if got.Label != w.label || got.X != w.x || got.Y != w.y {
			t.Errorf("point %d = %+v, want %+v", i, got, w)
		}
	}
}

func TestParse_AxisVariants(t *testing.T) {
	d := mustParse(t, "quadrantChart\nx-axis Only left\ny-axis Only bottom\n")
	if d.XAxisLeft != "Only left" || d.XAxisRight != "" {
		t.Errorf("x-axis = %q / %q", d.XAxisLeft, d.XAxisRight)
	}
	if d.YAxisBottom != "Only bottom" || d.YAxisTop != "" {
		t.Errorf("y-axis = %q / %q", d.YAxisBottom, d.YAxisTop)
	}

	// 缺少右端时上游把 ` ⟶ ` 追加到左端标签后面。
	d = mustParse(t, "quadrantChart\nx-axis Left -->\n")
	if d.XAxisLeft != "Left ⟶ " || d.XAxisRight != "" {
		t.Errorf("x-axis = %q / %q", d.XAxisLeft, d.XAxisRight)
	}

	// 大小写不敏感 + 多余空白。
	d = mustParse(t, "quadrantChart\n       x-AxIs         Urgent     -->        Not Urgent    \n")
	if d.XAxisLeft != "Urgent" || d.XAxisRight != "Not Urgent" {
		t.Errorf("x-axis = %q / %q", d.XAxisLeft, d.XAxisRight)
	}
}

func TestParse_QuotedLabels(t *testing.T) {
	d := mustParse(t, "quadrantChart\nx-axis \"Urgent(* +=[❤\" --> \"Not Urgent (* +=[❤\"\ny-axis Not Important --> \"Important ❤\"\n")
	if d.XAxisLeft != "Urgent(* +=[❤" || d.XAxisRight != "Not Urgent (* +=[❤" {
		t.Errorf("x-axis = %q / %q", d.XAxisLeft, d.XAxisRight)
	}
	if d.YAxisTop != "Important ❤" {
		t.Errorf("y-axis top = %q", d.YAxisTop)
	}

	d = mustParse(t, "quadrantChart\n\"`markdown`\": [0.5, 0.5]\n")
	if d.Points[0].Label != "markdown" {
		t.Errorf("label = %q, want markdown", d.Points[0].Label)
	}
}

func TestParse_PointStyles(t *testing.T) {
	d := mustParse(t, `quadrantChart
Point A: [0.9, 0.0] radius: 12
Point B: [0.8, 0.1] color: #ff3300, radius: 10
Point C: [0.7, 0.2] radius: 25, color: #00ff33, stroke-color: #10f0f0
Point D: [0.6, 0.3] radius: 15, stroke-color: #00ff0f, stroke-width: 5px, color: #ff33f0
`)
	if got := d.Points[0].Styles["radius"]; got != "12" {
		t.Errorf("radius = %q", got)
	}
	if got := d.Points[1].Styles["color"]; got != "#ff3300" {
		t.Errorf("color = %q", got)
	}
	if got := d.Points[2].Styles["stroke-color"]; got != "#10f0f0" {
		t.Errorf("stroke-color = %q", got)
	}
	if got := d.Points[3].Styles["stroke-width"]; got != "5px" {
		t.Errorf("stroke-width = %q", got)
	}
	// 3 位十六进制会被补全成 6 位。
	d = mustParse(t, "quadrantChart\nP: [0.5, 0.5] color: #f00\n")
	if got := d.Points[0].Styles["color"]; got != "#ff0000" {
		t.Errorf("color = %q, want #ff0000", got)
	}
}

func TestParse_ClassDef(t *testing.T) {
	d := mustParse(t, `quadrantChart
Point A:::class1: [0.9, 0.0]
Point B:::class2: [0.8, 0.1]
classDef class1 color: #109060
classDef class2 color: #908342, radius : 10, stroke-color: #310085, stroke-width: 10px
`)
	if d.Points[0].Class != "class1" || d.Points[0].Label != "Point A" {
		t.Errorf("point 0 = %+v", d.Points[0])
	}
	c1 := d.Classes["class1"]
	if c1 == nil || c1.Styles["color"] != "#109060" {
		t.Fatalf("class1 = %+v", c1)
	}
	c2 := d.Classes["class2"]
	if c2 == nil || c2.Styles["radius"] != "10" || c2.Styles["stroke-width"] != "10px" {
		t.Fatalf("class2 = %+v", c2)
	}
}

func TestParse_TitleAndAccessibility(t *testing.T) {
	d := mustParse(t, "---\ntitle: From frontmatter\n---\nquadrantChart\n")
	if d.Title != "From frontmatter" {
		t.Errorf("Title = %q", d.Title)
	}
	d = mustParse(t, "---\ntitle: From frontmatter\n---\nquadrantChart\ntitle From statement\n")
	if d.Title != "From statement" {
		t.Errorf("Title = %q", d.Title)
	}
	d = mustParse(t, `quadrantChart
accTitle: The title
accDescr: A quadrant chart
`)
	if d.AccTitle != "The title" || d.AccDescr != "A quadrant chart" {
		t.Errorf("acc = %q / %q", d.AccTitle, d.AccDescr)
	}
	d = mustParse(t, "quadrantChart\naccDescr {\n  line one\n  line two\n}\n")
	if d.AccDescr != "line one\nline two" {
		t.Errorf("AccDescr = %q", d.AccDescr)
	}
}

func TestParse_Comments(t *testing.T) {
	d := mustParse(t, `%%{init: {'theme': 'dark'}}%%
quadrantChart
%% whole line
title T %% trailing
x-axis A --> B
P: [0.5, 0.5] %% trailing comment
`)
	if d.Title != "T" {
		t.Errorf("Title = %q", d.Title)
	}
	if len(d.Points) != 1 {
		t.Fatalf("points = %d, want 1", len(d.Points))
	}
}

func TestParse_CRLF(t *testing.T) {
	d := mustParse(t, "quadrantChart\r\ntitle T\r\nP: [0.5, 0.5]\r\n")
	if d.Title != "T" || len(d.Points) != 1 {
		t.Fatalf("diagram = %+v", d)
	}
}

func TestParse_Errors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		line int
	}{
		{"missing header", "quadrant-1 do\n", 1},
		{"wrong header", "graph TD\n", 1},
		{"header with junk", "quadrantChart extra\n", 1},
		{"bad coordinate", "quadrantChart\nP: [a, 0.5]\n", 2},
		{"coordinate too high", "quadrantChart\nP: [1.5, 0.5]\n", 2},
		{"coordinate negative", "quadrantChart\nP: [-0.1, 0.5]\n", 2},
		{"missing bracket", "quadrantChart\nP: 0.5, 0.5\n", 2},
		{"unclosed bracket", "quadrantChart\nP: [0.5, 0.5\n", 2},
		{"missing colon", "quadrantChart\nP [0.5, 0.5]\n", 2},
		{"missing y", "quadrantChart\nP: [0.5]\n", 2},
		{"empty label", "quadrantChart\n: [0.5, 0.5]\n", 2},
		{"empty class", "quadrantChart\nP::: [0.5, 0.5]\n", 2},
		{"unsupported style", "quadrantChart\nP: [0.5, 0.5] test_name: value\n", 2},
		{"bad radius", "quadrantChart\nP: [0.5, 0.5] radius: f\n", 2},
		{"bad color", "quadrantChart\nP: [0.5, 0.5] color: ffaa\n", 2},
		{"bad stroke color", "quadrantChart\nP: [0.5, 0.5] stroke-color: #f677779\n", 2},
		{"bad stroke width", "quadrantChart\nP: [0.5, 0.5] stroke-width: 30\n", 2},
		{"classDef without name", "quadrantChart\nclassDef\n", 2},
		{"unterminated accDescr", "quadrantChart\naccDescr {\nfoo\n", 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			pe := mustParseError(t, c.src)
			if pe.Line != c.line {
				t.Errorf("line = %d, want %d (%v)", pe.Line, c.line, pe)
			}
		})
	}
}

func TestParse_ErrorLineAfterFrontmatter(t *testing.T) {
	pe := mustParseError(t, "---\ntitle: t\n---\nquadrantChart\nP: [2, 0.5]\n")
	if pe.Line != 2 {
		t.Errorf("line = %d, want 2", pe.Line)
	}
}
