package block

import (
	"errors"
	"strings"
	"testing"
)

// findBlock 在树里按 ID 查找块。
func findBlock(b *Block, id string) *Block {
	if b.ID == id {
		return b
	}
	for _, c := range b.Children {
		if got := findBlock(c, id); got != nil {
			return got
		}
	}
	return nil
}

func TestParse_Header_BlockAndBlockBeta(t *testing.T) {
	for _, src := range []string{"block\n  a\n", "block-beta\n  a\n", "BLOCK\n  a\n"} {
		d, err := Parse(src)
		if err != nil {
			t.Fatalf("Parse(%q): %v", src, err)
		}
		if len(d.Root.Children) != 1 || d.Root.Children[0].ID != "a" {
			t.Fatalf("Parse(%q): children = %+v", src, d.Root.Children)
		}
	}
}

func TestParse_Header_Missing(t *testing.T) {
	_, err := Parse("a\n  b\n")
	var pe *ParseError
	if !errors.As(err, &pe) {
		t.Fatalf("err = %v, want *ParseError", err)
	}
	if pe.Line != 1 {
		t.Fatalf("line = %d, want 1", pe.Line)
	}
}

func TestParse_Block_LabelAndShape(t *testing.T) {
	d, err := Parse(`block
  id["A label"]
  plain
  round("R")
  dia{"D"}
`)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		id    string
		label string
		shape Shape
	}{
		{"id", "A label", ShapeRect},
		{"plain", "plain", ShapeRect},
		{"round", "R", ShapeRound},
		{"dia", "D", ShapeDiamond},
	}
	for _, c := range cases {
		b := findBlock(d.Root, c.id)
		if b == nil {
			t.Fatalf("block %q missing", c.id)
		}
		if b.Label != c.label {
			t.Errorf("%s label = %q, want %q", c.id, b.Label, c.label)
		}
		if b.Shape != c.shape {
			t.Errorf("%s shape = %q, want %q", c.id, b.Shape, c.shape)
		}
	}
}

func TestParse_Shapes_All(t *testing.T) {
	d, err := Parse(`block
  a1(("c"))
  a2((("dc")))
  a3(["st"])
  a4[["sub"]]
  a5[("cyl")]
  a6[/"lr"/]
  a7[\"ll"\]
  a8[/"tz"\]
  a9[\"itz"/]
  a10>"asym"]
  a11{{"hex"}}
`)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Shape{
		"a1": ShapeCircle, "a2": ShapeDoubleCircle, "a3": ShapeStadium,
		"a4": ShapeSubroutine, "a5": ShapeCylinder, "a6": ShapeLeanRight,
		"a7": ShapeLeanLeft, "a8": ShapeTrapezoid, "a9": ShapeInvTrapezoid,
		"a10": ShapeRectLeftInvArrow, "a11": ShapeHexagon,
	}
	for id, shape := range want {
		b := findBlock(d.Root, id)
		if b == nil {
			t.Fatalf("block %q missing", id)
		}
		if b.Shape != shape {
			t.Errorf("%s shape = %q, want %q", id, b.Shape, shape)
		}
	}
}

func TestParse_Columns(t *testing.T) {
	d, err := Parse("block\n  columns 3\n  a\n")
	if err != nil {
		t.Fatal(err)
	}
	if d.Root.Columns != 3 {
		t.Fatalf("columns = %d, want 3", d.Root.Columns)
	}

	d, err = Parse("block\n  columns auto\n  a\n")
	if err != nil {
		t.Fatal(err)
	}
	if d.Root.Columns != -1 {
		t.Fatalf("auto columns = %d, want -1", d.Root.Columns)
	}

	d, err = Parse("block\n  a\n")
	if err != nil {
		t.Fatal(err)
	}
	if d.Root.Columns != -1 {
		t.Fatalf("default columns = %d, want -1", d.Root.Columns)
	}
}

func TestParse_Columns_Invalid(t *testing.T) {
	_, err := Parse("block\n  columns 0\n  a\n")
	var pe *ParseError
	if !errors.As(err, &pe) || pe.Line != 2 {
		t.Fatalf("err = %v, want line 2", err)
	}
}

func TestParse_Space(t *testing.T) {
	d, err := Parse("block\n  columns 3\n  space\n  mid\n  space:2\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Root.Children) != 3 {
		t.Fatalf("children = %d, want 3", len(d.Root.Children))
	}
	if d.Root.Children[0].Shape != ShapeSpace || d.Root.Children[0].WidthInColumns != 1 {
		t.Errorf("space[0] = %+v", d.Root.Children[0])
	}
	if d.Root.Children[2].Shape != ShapeSpace || d.Root.Children[2].WidthInColumns != 2 {
		t.Errorf("space[2] = %+v", d.Root.Children[2])
	}
}

func TestParse_WidthInColumns(t *testing.T) {
	d, err := Parse("block\n  columns 3\n  one\n  two:2\n")
	if err != nil {
		t.Fatal(err)
	}
	if got := findBlock(d.Root, "two").WidthInColumns; got != 2 {
		t.Fatalf("two widthInColumns = %d, want 2", got)
	}
}

func TestParse_NestedComposite(t *testing.T) {
	d, err := Parse(`block
  block:outer["Outer"]
    columns 2
    a
    block:inner
      b
    end
  end
  c
`)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Root.Children) != 2 {
		t.Fatalf("root children = %d, want 2", len(d.Root.Children))
	}
	outer := findBlock(d.Root, "outer")
	if outer == nil || outer.Shape != ShapeComposite {
		t.Fatalf("outer = %+v", outer)
	}
	if outer.Label != "Outer" {
		t.Errorf("outer label = %q", outer.Label)
	}
	if outer.Columns != 2 {
		t.Errorf("outer columns = %d, want 2", outer.Columns)
	}
	inner := findBlock(outer, "inner")
	if inner == nil || inner.Shape != ShapeComposite {
		t.Fatalf("inner = %+v", inner)
	}
	if len(inner.Children) != 1 || inner.Children[0].ID != "b" {
		t.Errorf("inner children = %+v", inner.Children)
	}
}

func TestParse_AnonymousComposite(t *testing.T) {
	d, err := Parse("block\n  block\n    a\n    b\n  end\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Root.Children) != 1 {
		t.Fatalf("root children = %d, want 1", len(d.Root.Children))
	}
	comp := d.Root.Children[0]
	if comp.Shape != ShapeComposite || len(comp.Children) != 2 {
		t.Fatalf("composite = %+v", comp)
	}
}

func TestParse_CompositeColorIndex(t *testing.T) {
	d, err := Parse(`block
  block:first
    a
  end
  block:second
    block:inner
      b
    end
  end
`)
	if err != nil {
		t.Fatal(err)
	}
	if got := findBlock(d.Root, "first").ColorIndex; got != 0 {
		t.Errorf("first colorIndex = %d, want 0", got)
	}
	if got := findBlock(d.Root, "second").ColorIndex; got != 1 {
		t.Errorf("second colorIndex = %d, want 1", got)
	}
	if got := findBlock(d.Root, "inner").ColorIndex; got != 2 {
		t.Errorf("inner colorIndex = %d, want 2", got)
	}
	if got := findBlock(d.Root, "a").ColorIndex; got != -1 {
		t.Errorf("leaf colorIndex = %d, want -1", got)
	}
}

func TestParse_Edges(t *testing.T) {
	d, err := Parse(`block
  a["A"] --> b["B"]
  b -- "label" --> c
  c ==> d
  d -.-> e
  e --x f
  f o--o g
`)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Edges) != 6 {
		t.Fatalf("edges = %d, want 6", len(d.Edges))
	}
	byPair := map[string]*Edge{}
	for _, e := range d.Edges {
		byPair[e.From+"->"+e.To] = e
	}
	if e := byPair["a->b"]; e == nil || e.EndMarker != "arrow" {
		t.Errorf("a->b = %+v", e)
	}
	if e := byPair["b->c"]; e == nil || e.Label != "label" || e.EndMarker != "arrow" {
		t.Errorf("b->c = %+v", e)
	}
	if e := byPair["c->d"]; e == nil || e.Thickness != "thick" {
		t.Errorf("c->d = %+v", e)
	}
	if e := byPair["d->e"]; e == nil || e.Pattern != "dotted" {
		t.Errorf("d->e = %+v", e)
	}
	if e := byPair["e->f"]; e == nil || e.EndMarker != "cross" {
		t.Errorf("e->f = %+v", e)
	}
	if e := byPair["f->g"]; e == nil || e.StartMarker != "circle" || e.EndMarker != "circle" {
		t.Errorf("f->g = %+v", e)
	}
}

func TestParse_EdgeChain(t *testing.T) {
	d, err := Parse("block\n  a --> b --> c\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Edges) != 2 {
		t.Fatalf("edges = %d, want 2", len(d.Edges))
	}
	if d.Edges[0].From != "a" || d.Edges[0].To != "b" {
		t.Errorf("edge[0] = %+v", d.Edges[0])
	}
	if d.Edges[1].From != "b" || d.Edges[1].To != "c" {
		t.Errorf("edge[1] = %+v", d.Edges[1])
	}
}

func TestParse_ClassDefAndStyle(t *testing.T) {
	d, err := Parse(`block
  classDef black color:#ffffff, fill:#000000;
  mc["Memcache"]
  class mc black
  style mc stroke:#f00,stroke-width:3px
`)
	if err != nil {
		t.Fatal(err)
	}
	mc := findBlock(d.Root, "mc")
	if mc == nil {
		t.Fatal("mc missing")
	}
	if len(mc.Classes) != 1 || mc.Classes[0] != "black" {
		t.Errorf("classes = %v", mc.Classes)
	}
	if got := mc.Styles["fill"]; got != "#000000" {
		t.Errorf("fill = %q", got)
	}
	if got := mc.Styles["color"]; got != "#ffffff" {
		t.Errorf("color = %q", got)
	}
	// style 语句覆盖 classDef。
	if got := mc.Styles["stroke"]; got != "#f00" {
		t.Errorf("stroke = %q", got)
	}
	if got := mc.Styles["stroke-width"]; got != "3px" {
		t.Errorf("stroke-width = %q", got)
	}
}

func TestParse_Comments(t *testing.T) {
	d, err := Parse(`block
  %% 整行注释
  a %% 行尾注释
  b["x %% y"]
`)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Root.Children) != 2 {
		t.Fatalf("children = %d, want 2", len(d.Root.Children))
	}
	if got := findBlock(d.Root, "b").Label; got != "x %% y" {
		t.Errorf("label = %q, want %q", got, "x %% y")
	}
}

func TestParse_DirectiveBlockSkipped(t *testing.T) {
	d, err := Parse(`block
%%{init: {"theme": "dark"}}%%
  a
`)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Root.Children) != 1 {
		t.Fatalf("children = %d, want 1", len(d.Root.Children))
	}
}

func TestParse_FrontmatterTitle(t *testing.T) {
	d, err := Parse(`---
title: My Block
---
block
  a
`)
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "My Block" {
		t.Fatalf("title = %q", d.Title)
	}
}

func TestParse_TitleStatementOverrides(t *testing.T) {
	d, err := Parse(`---
title: From Frontmatter
---
block
  title From Statement
  a
`)
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "From Statement" {
		t.Fatalf("title = %q", d.Title)
	}
}

func TestParse_Accessibility(t *testing.T) {
	d, err := Parse(`block
  accTitle: Accessible title
  accDescr: One line description
  a
`)
	if err != nil {
		t.Fatal(err)
	}
	if d.AccTitle != "Accessible title" {
		t.Errorf("accTitle = %q", d.AccTitle)
	}
	if d.AccDescr != "One line description" {
		t.Errorf("accDescr = %q", d.AccDescr)
	}

	d, err = Parse(`block
  accDescr {
    Multi line
    description
  }
  a
`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(d.AccDescr, "Multi line") || !strings.Contains(d.AccDescr, "description") {
		t.Errorf("accDescr = %q", d.AccDescr)
	}
}

func TestParse_BlockArrowDirections(t *testing.T) {
	d, err := Parse(`block
  columns 3
  a
  arrow<[""]>(right)
  b
  arrow2<[""]>(up, down)
`)
	if err != nil {
		t.Fatal(err)
	}
	arrow := findBlock(d.Root, "arrow")
	if arrow == nil || arrow.Shape != ShapeBlockArrow {
		t.Fatalf("arrow = %+v", arrow)
	}
	if len(arrow.Directions) != 1 || arrow.Directions[0] != "right" {
		t.Errorf("directions = %v", arrow.Directions)
	}
	arrow2 := findBlock(d.Root, "arrow2")
	if len(arrow2.Directions) != 2 || arrow2.Directions[0] != "up" || arrow2.Directions[1] != "down" {
		t.Errorf("directions = %v", arrow2.Directions)
	}
}

func TestParse_ErrorLineNumbers(t *testing.T) {
	cases := []struct {
		name string
		src  string
		line int
	}{
		{"unexpected end", "block\n  a\n  end\n", 3},
		{"invalid columns", "block\n  columns x\n", 2},
		{"unterminated shape", "block\n  a[\"oops\n", 2},
		{"missing end", "block\n  block\n    a\n", 3},
		{"bad header", "flowchart TD\n  a\n", 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Parse(c.src)
			var pe *ParseError
			if !errors.As(err, &pe) {
				t.Fatalf("err = %v, want *ParseError", err)
			}
			if pe.Line != c.line {
				t.Fatalf("line = %d, want %d (%v)", pe.Line, c.line, err)
			}
		})
	}
}

func TestParse_ErrorLineNumbersWithFrontmatter(t *testing.T) {
	_, err := Parse(`---
title: T
---
block
  end
`)
	var pe *ParseError
	if !errors.As(err, &pe) {
		t.Fatalf("err = %v", err)
	}
	if pe.Line != 5 {
		t.Fatalf("line = %d, want 5", pe.Line)
	}
}

func TestParse_DuplicateIDMerges(t *testing.T) {
	d, err := Parse(`block
  a["First"]
  a["Second"]
`)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Root.Children) != 1 {
		t.Fatalf("children = %d, want 1", len(d.Root.Children))
	}
	if got := d.Root.Children[0].Label; got != "Second" {
		t.Errorf("label = %q, want Second", got)
	}
}

func TestParse_EntityDecoding(t *testing.T) {
	d, err := Parse("block\n  a[\"A &amp; B\"]\n  b[\"&nbsp;\"]\n")
	if err != nil {
		t.Fatal(err)
	}
	if got := findBlock(d.Root, "a").Label; got != "A & B" {
		t.Errorf("label = %q", got)
	}
	if got := findBlock(d.Root, "b").Label; got != " " {
		t.Errorf("label = %q", got)
	}
}
