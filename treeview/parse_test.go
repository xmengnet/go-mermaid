package treeview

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
	if !strings.HasPrefix(err.Error(), "treeview: line ") {
		t.Errorf("Parse(%q) error text = %q, want prefix %q", src, err, "treeview: line ")
	}
	return pe
}

func TestParse_Header(t *testing.T) {
	cases := []struct {
		name string
		src  string
	}{
		{"treeView-beta", "treeView-beta\n"},
		{"treeview alias", "treeview\n"},
		{"uppercase", "TREEVIEW-BETA\n"},
		{"leading spaces", "   treeView-beta   \n"},
		{"leading comments", "%% comment\n\n  treeView-beta\n"},
		{"single line directive", "%%{init: {'theme': 'dark'}}%%\ntreeView-beta\n"},
		{"multiline directive", "%%{init: {\n  'theme': 'dark'\n}}%%\ntreeView-beta\n"},
		{"crlf", "treeView-beta\r\n  file.ts\r\n"},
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

func TestParse_IndentHierarchy(t *testing.T) {
	d := mustParse(t, `treeView-beta
    my-project/
        src/
            index.js
        package.json
        README.md
`)
	if len(d.Roots) != 1 {
		t.Fatalf("Roots = %d, want 1", len(d.Roots))
	}
	proj := d.Roots[0]
	if proj.Name != "my-project" || !proj.IsDir {
		t.Fatalf("root = %+v", proj)
	}
	if len(proj.Children) != 3 {
		t.Fatalf("children = %d, want 3", len(proj.Children))
	}
	src := proj.Children[0]
	if src.Name != "src" || !src.IsDir || len(src.Children) != 1 {
		t.Fatalf("src = %+v", src)
	}
	if src.Children[0].Name != "index.js" || src.Children[0].IsDir {
		t.Fatalf("index.js = %+v", src.Children[0])
	}
	if proj.Children[1].Name != "package.json" || proj.Children[1].IsDir {
		t.Fatalf("package.json = %+v", proj.Children[1])
	}
	if proj.Depth != 1 || src.Depth != 2 || src.Children[0].Depth != 3 {
		t.Errorf("depths = %d, %d, %d", proj.Depth, src.Depth, src.Children[0].Depth)
	}
}

func TestParse_QuotedLabels(t *testing.T) {
	d := mustParse(t, `treeView-beta
    "my project"
        "folder with spaces"
            "file.js"
`)
	if d.Roots[0].Name != "my project" {
		t.Errorf("root = %q", d.Roots[0].Name)
	}
	if d.Roots[0].Children[0].Name != "folder with spaces" {
		t.Errorf("child = %q", d.Roots[0].Children[0].Name)
	}
	if d.Roots[0].Children[0].Children[0].Name != "file.js" {
		t.Errorf("grandchild = %q", d.Roots[0].Children[0].Children[0].Name)
	}
}

func TestParse_BareNames(t *testing.T) {
	cases := []struct {
		src  string
		name string
		dir  bool
	}{
		{"treeView-beta\n  index.js\n", "index.js", false},
		{"treeView-beta\n  src/\n", "src", true},
		{"treeView-beta\n  .gitignore\n", ".gitignore", false},
		{"treeView-beta\n  docker-compose.yml\n", "docker-compose.yml", false},
		{"treeView-beta\n  my file.txt\n", "my file.txt", false},
	}
	for _, c := range cases {
		d := mustParse(t, c.src)
		if d.Roots[0].Name != c.name || d.Roots[0].IsDir != c.dir {
			t.Errorf("Parse(%q) = %q dir=%v, want %q dir=%v", c.src, d.Roots[0].Name, d.Roots[0].IsDir, c.name, c.dir)
		}
	}
}

func TestParse_Annotations(t *testing.T) {
	d := mustParse(t, `treeView-beta
    src/
        App.tsx :::highlight icon(logos:react) ## main component
        index.ts ## entry point
    .env ## environment variables
`)
	app := d.Roots[0].Children[0]
	if app.Name != "App.tsx" {
		t.Errorf("name = %q", app.Name)
	}
	if app.Class != "highlight" {
		t.Errorf("class = %q", app.Class)
	}
	if !app.HasIcon || app.Icon != "logos:react" {
		t.Errorf("icon = %q has=%v", app.Icon, app.HasIcon)
	}
	if app.Description != "main component" {
		t.Errorf("desc = %q", app.Description)
	}
	idx := d.Roots[0].Children[1]
	if idx.Description != "entry point" || idx.Class != "" {
		t.Errorf("index.ts = %+v", idx)
	}
	if d.Roots[1].Description != "environment variables" {
		t.Errorf(".env desc = %q", d.Roots[1].Description)
	}
}

func TestParse_IconNone(t *testing.T) {
	d := mustParse(t, "treeView-beta\n  file.ts icon(none)\n")
	if !d.Roots[0].HasIcon || d.Roots[0].Icon != "none" {
		t.Errorf("icon = %q has=%v", d.Roots[0].Icon, d.Roots[0].HasIcon)
	}
}

func TestParse_BoxDrawing(t *testing.T) {
	d := mustParse(t, `treeView-beta
├── src/
│   ├── index.ts
│   └── utils.ts
├── package.json
└── README.md
`)
	if len(d.Roots) != 3 {
		t.Fatalf("Roots = %d, want 3", len(d.Roots))
	}
	if d.Roots[0].Name != "src" || !d.Roots[0].IsDir {
		t.Fatalf("first root = %+v", d.Roots[0])
	}
	if len(d.Roots[0].Children) != 2 {
		t.Fatalf("src children = %d, want 2", len(d.Roots[0].Children))
	}
	if d.Roots[0].Children[0].Name != "index.ts" || d.Roots[0].Children[1].Name != "utils.ts" {
		t.Errorf("children = %q, %q", d.Roots[0].Children[0].Name, d.Roots[0].Children[1].Name)
	}
	if d.Roots[1].Name != "package.json" || d.Roots[2].Name != "README.md" {
		t.Errorf("roots = %q, %q", d.Roots[1].Name, d.Roots[2].Name)
	}
}

func TestParse_BoxDrawingHeavy(t *testing.T) {
	d := mustParse(t, `treeView-beta
┣━━ src/
┃   ┣━━ a.ts
┃   ┗━━ b.ts
┗━━ README.md
`)
	if len(d.Roots) != 2 {
		t.Fatalf("Roots = %d, want 2", len(d.Roots))
	}
	if len(d.Roots[0].Children) != 2 {
		t.Fatalf("src children = %d, want 2", len(d.Roots[0].Children))
	}
}

func TestParse_BoxDrawingDeep(t *testing.T) {
	d := mustParse(t, `treeView-beta
├── packages/
│   ├── mermaid/
│   │   ├── src/
│   │   │   ├── parser.ts
│   │   │   └── renderer.ts
│   │   └── package.json
│   └── parser/
│       └── src/
└── README.md
`)
	if len(d.Roots) != 2 {
		t.Fatalf("Roots = %d, want 2", len(d.Roots))
	}
	packages := d.Roots[0]
	if packages.Name != "packages" || len(packages.Children) != 2 {
		t.Fatalf("packages = %+v", packages)
	}
	mermaid := packages.Children[0]
	if mermaid.Name != "mermaid" || len(mermaid.Children) != 2 {
		t.Fatalf("mermaid = %+v", mermaid)
	}
	src := mermaid.Children[0]
	if src.Name != "src" || len(src.Children) != 2 {
		t.Fatalf("src = %+v", src)
	}
}

func TestParse_BoxDrawingAnnotations(t *testing.T) {
	d := mustParse(t, `treeView-beta
├── src/
│   ├── App.tsx :::highlight icon(logos:react) ## main component
│   └── index.ts ## entry point
└── package.json
`)
	app := d.Roots[0].Children[0]
	if app.Name != "App.tsx" || app.Class != "highlight" || app.Description != "main component" {
		t.Errorf("App.tsx = %+v", app)
	}
}

func TestParse_TitleAndAccessibility(t *testing.T) {
	d := mustParse(t, `treeView-beta
title My Tree
accTitle: Accessible Title
accDescr: A short description
  file.ts
`)
	if d.Title != "My Tree" {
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
	d := mustParse(t, `treeView-beta
accDescr {
  multi line
  description
}
  file.ts
`)
	if !strings.Contains(d.AccDescr, "multi line") || !strings.Contains(d.AccDescr, "description") {
		t.Errorf("AccDescr = %q", d.AccDescr)
	}
}

func TestParse_FrontmatterTitle(t *testing.T) {
	d := mustParse(t, `---
title: From Frontmatter
---
treeView-beta
  file.ts
`)
	if d.Title != "From Frontmatter" {
		t.Errorf("Title = %q", d.Title)
	}
}

func TestParse_TitleAfterNodeIsNode(t *testing.T) {
	d := mustParse(t, "treeView-beta\n  file1\n  title\n")
	if len(d.Roots) != 2 {
		t.Fatalf("Roots = %d, want 2", len(d.Roots))
	}
	if d.Roots[1].Name != "title" {
		t.Errorf("second root = %q, want title", d.Roots[1].Name)
	}
}

func TestParse_Comments(t *testing.T) {
	d := mustParse(t, `treeView-beta
%% a full line comment
  file1 %% trailing comment
  file2
`)
	if len(d.Roots) != 2 {
		t.Fatalf("Roots = %d, want 2", len(d.Roots))
	}
	if d.Roots[0].Name != "file1" {
		t.Errorf("file1 = %q", d.Roots[0].Name)
	}
}

func TestParse_DescriptionKeepsPercent(t *testing.T) {
	d := mustParse(t, "treeView-beta\n  file.ts ## 50%% off\n")
	if d.Roots[0].Description != "50%% off" {
		t.Errorf("desc = %q, want %q", d.Roots[0].Description, "50%% off")
	}
}

func TestParse_EmptyDiagram(t *testing.T) {
	d := mustParse(t, "treeView-beta\n")
	if len(d.Roots) != 0 {
		t.Errorf("Roots = %d, want 0", len(d.Roots))
	}
	if d.Root == nil {
		t.Fatal("Root should be a synthetic root")
	}
}

func TestParse_Errors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		line int
	}{
		{"missing header", "  file.ts\n", 1},
		{"bad header", "flowchart\n", 1},
		{"text after keyword", "treeView-beta extra\n", 1},
		{"unterminated quote", "treeView-beta\n  \"file.ts\n", 2},
		{"empty node after box prefix", "treeView-beta\n├── src/\n│   ├── \n", 3},
		{"indent without box chars", "treeView-beta\n├── src/\n    index.ts\n", 3},
		{"frontmatter offset", "---\ntitle: T\n---\nflowchart\n", 4},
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
		"", "\n\n", "treeView-beta\n\"\"", "treeView-beta\n:::x",
		"treeView-beta\nicon(x)", "treeView-beta\n## desc", "treeView-beta\n  a icon(",
		"treeView-beta\n  a :::", "treeView-beta\naccDescr {\n",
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
