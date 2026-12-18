package journey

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
	if !strings.HasPrefix(err.Error(), "journey: line ") {
		t.Errorf("Parse(%q) error text = %q, want prefix %q", src, err, "journey: line ")
	}
	return pe
}

const docsExample = `journey
    title My working day
    section Go to work
      Make tea: 5: Me
      Go upstairs: 3: Me
      Do work: 1: Me, Cat
    section Go home
      Go downstairs: 5: Me
      Sit down: 5: Me
`

func TestParse_HeaderOnly(t *testing.T) {
	for _, src := range []string{"journey", "journey\n", "  JOURNEY  \n", "%% c\njourney\n# x\n"} {
		d := mustParse(t, src)
		if len(d.Tasks) != 0 || len(d.Sections) != 0 {
			t.Errorf("Parse(%q) = %+v, want empty diagram", src, d)
		}
	}
}

func TestParse_DocsExample(t *testing.T) {
	d := mustParse(t, docsExample)
	if d.Title != "My working day" {
		t.Errorf("Title = %q", d.Title)
	}
	if len(d.Sections) != 2 || d.Sections[0] != "Go to work" || d.Sections[1] != "Go home" {
		t.Fatalf("Sections = %v", d.Sections)
	}
	if len(d.Tasks) != 5 {
		t.Fatalf("len(Tasks) = %d, want 5", len(d.Tasks))
	}
	want := []struct {
		name    string
		score   float64
		actors  []string
		section string
		idx     int
	}{
		{"Make tea", 5, []string{"Me"}, "Go to work", 0},
		{"Go upstairs", 3, []string{"Me"}, "Go to work", 0},
		{"Do work", 1, []string{"Me", "Cat"}, "Go to work", 0},
		{"Go downstairs", 5, []string{"Me"}, "Go home", 1},
		{"Sit down", 5, []string{"Me"}, "Go home", 1},
	}
	for i, w := range want {
		got := d.Tasks[i]
		if got.Name != w.name || got.Score != w.score || got.Section != w.section || got.SectionIndex != w.idx {
			t.Errorf("task %d = %+v, want %+v", i, got, w)
		}
		if strings.Join(got.Actors, ",") != strings.Join(w.actors, ",") {
			t.Errorf("task %d actors = %v, want %v", i, got.Actors, w.actors)
		}
	}
}

func TestParse_TaskVariants(t *testing.T) {
	src := `journey
A task: 5: Alice, Bob, Charlie
B task: 3:Bob, Charlie
C task: 5
D task: 5: Charlie, Alice
E task: 5:
F task: 2.5: Alice
`
	d := mustParse(t, src)
	if len(d.Tasks) != 6 {
		t.Fatalf("len(Tasks) = %d, want 6", len(d.Tasks))
	}
	if got := d.Tasks[0].Actors; len(got) != 3 || got[0] != "Alice" || got[2] != "Charlie" {
		t.Errorf("actors = %v", got)
	}
	if got := d.Tasks[1].Actors; len(got) != 2 || got[0] != "Bob" {
		t.Errorf("actors = %v", got)
	}
	if got := d.Tasks[2].Actors; len(got) != 0 {
		t.Errorf("actors = %v, want none", got)
	}
	if got := d.Tasks[4].Actors; len(got) != 0 {
		t.Errorf("empty actor list = %v, want none", got)
	}
	if d.Tasks[5].Score != 2.5 {
		t.Errorf("score = %v, want 2.5", d.Tasks[5].Score)
	}
	if d.Tasks[0].Section != "" || d.Tasks[0].SectionIndex != -1 {
		t.Errorf("task before any section = %+v", d.Tasks[0])
	}
}

func TestParse_ActorsSortedUnique(t *testing.T) {
	d := mustParse(t, `journey
A: 5: Bob, Alice
B: 3: Alice, Cat
`)
	got := d.Actors()
	want := []string{"Alice", "Bob", "Cat"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("Actors() = %v, want %v", got, want)
	}
}

func TestParse_TitleSources(t *testing.T) {
	d := mustParse(t, "---\ntitle: From frontmatter\n---\njourney\nA: 5\n")
	if d.Title != "From frontmatter" {
		t.Errorf("Title = %q, want frontmatter title", d.Title)
	}
	d = mustParse(t, "---\ntitle: From frontmatter\n---\njourney\ntitle From statement\nA: 5\n")
	if d.Title != "From statement" {
		t.Errorf("Title = %q, want statement title", d.Title)
	}
	d = mustParse(t, "journey\nTITLE   Spaced   title  \nA: 5\n")
	if d.Title != "Spaced   title" {
		t.Errorf("Title = %q", d.Title)
	}
}

func TestParse_Accessibility(t *testing.T) {
	d := mustParse(t, `journey
accTitle: The title
accDescr: A user journey for family shopping
A: 5
`)
	if d.AccTitle != "The title" {
		t.Errorf("AccTitle = %q", d.AccTitle)
	}
	if d.AccDescr != "A user journey for family shopping" {
		t.Errorf("AccDescr = %q", d.AccDescr)
	}

	d = mustParse(t, `journey
accDescr {
  A user journey for
  family shopping
}
A: 5
`)
	if d.AccDescr != "A user journey for\nfamily shopping" {
		t.Errorf("AccDescr = %q", d.AccDescr)
	}
}

func TestParse_Comments(t *testing.T) {
	d := mustParse(t, `%%{init: {'theme': 'dark'}}%%
journey
%% whole line comment
# hash comment
section Go to work %% trailing comment
Make tea: 5: Me # trailing hash
Go upstairs: 3: Me
`)
	if len(d.Sections) != 1 || d.Sections[0] != "Go to work" {
		t.Fatalf("Sections = %v", d.Sections)
	}
	if len(d.Tasks) != 2 {
		t.Fatalf("len(Tasks) = %d, want 2", len(d.Tasks))
	}
	if d.Tasks[0].Name != "Make tea" || d.Tasks[0].Score != 5 {
		t.Errorf("task 0 = %+v", d.Tasks[0])
	}
}

func TestParse_SemicolonSeparator(t *testing.T) {
	d := mustParse(t, "journey; A: 5: Me; B: 3: Me\n")
	if len(d.Tasks) != 2 {
		t.Fatalf("len(Tasks) = %d, want 2", len(d.Tasks))
	}
}

func TestParse_CRLF(t *testing.T) {
	d := mustParse(t, "journey\r\nsection S\r\nA: 5: Me\r\n")
	if len(d.Tasks) != 1 || d.Tasks[0].Section != "S" {
		t.Fatalf("diagram = %+v", d)
	}
}

func TestParse_Errors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		line int
	}{
		{"missing header", "A: 5\n", 1},
		{"wrong header", "graph TD\nA: 5\n", 1},
		{"header with junk", "journey extra\n", 1},
		{"bad score", "journey\nA: x\n", 2},
		{"score too high", "journey\nA: 6\n", 2},
		{"score negative", "journey\nA: -1\n", 2},
		{"task without colon", "journey\nA task\n", 2},
		{"empty task name", "journey\n: 5\n", 2},
		{"section without name", "journey\nsection\n", 2},
		{"title without text", "journey\ntitle\n", 2},
		{"unterminated accDescr", "journey\naccDescr {\nfoo\n", 2},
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
	// 行号以去掉 front-matter 之后的正文为准。
	pe := mustParseError(t, "---\ntitle: t\n---\njourney\nA: 9\n")
	if pe.Line != 2 {
		t.Errorf("line = %d, want 2", pe.Line)
	}
}
