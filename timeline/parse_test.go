package timeline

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
	if !strings.HasPrefix(err.Error(), "timeline: line ") {
		t.Errorf("Parse(%q) error text = %q, want prefix %q", src, err, "timeline: line ")
	}
	return pe
}

func TestParse_HeaderAndDirection(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want Direction
	}{
		{"default", "timeline\n", LR},
		{"lr", "timeline LR\n", LR},
		{"td", "timeline TD\n", TD},
		{"lowercase", "TIMELINE td\n", TD},
		{"tab separated", "timeline\tLR\n", LR},
		{"leading spaces", "   timeline   \n", LR},
		{"leading comments", "%% comment\n# hash comment\n\n  timeline  TD\n", TD},
		{"single line directive", "%%{init: {'theme': 'dark'}}%%\ntimeline LR\n", LR},
		{"multiline directive", "%%{init: {\n  'theme': 'dark'\n}}%%\ntimeline\n  2002 : LinkedIn\n", LR},
		{"crlf", "timeline\r\n  2002 : event\r\n", LR},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := mustParse(t, c.src)
			if d.Direction != c.want {
				t.Errorf("Direction = %q, want %q", d.Direction, c.want)
			}
		})
	}
}

func TestParse_DocsExamples(t *testing.T) {
	d := mustParse(t, `timeline
    title History of Social Media Platform
    2002 : LinkedIn
    2004 : Facebook : Google
    2005 : YouTube
    2006 : Twitter
`)
	if d.Title != "History of Social Media Platform" {
		t.Errorf("Title = %q", d.Title)
	}
	if len(d.Sections) != 0 {
		t.Errorf("Sections = %v, want none", d.Sections)
	}
	if len(d.Tasks) != 4 {
		t.Fatalf("Tasks = %d, want 4", len(d.Tasks))
	}
	wantPeriods := []string{"2002", "2004", "2005", "2006"}
	wantEvents := [][]string{{"LinkedIn"}, {"Facebook", "Google"}, {"YouTube"}, {"Twitter"}}
	for i, task := range d.Tasks {
		if task.Period != wantPeriods[i] {
			t.Errorf("task[%d].Period = %q, want %q", i, task.Period, wantPeriods[i])
		}
		if !equalStrings(task.Events, wantEvents[i]) {
			t.Errorf("task[%d].Events = %v, want %v", i, task.Events, wantEvents[i])
		}
		if task.Section != "" || task.SectionIndex != -1 {
			t.Errorf("task[%d] section = (%q,%d), want (\"\",-1)", i, task.Section, task.SectionIndex)
		}
	}
}

func TestParse_Sections(t *testing.T) {
	d := mustParse(t, `timeline
    title Timeline of Industrial Revolution
    section 17th-20th century
        Industry 1.0 : Machinery, Water power, Steam <br>power
        Industry 2.0 : Electricity, Internal combustion engine, Mass production
    section 21st century
        Industry 4.0 : Internet, Robotics, Internet of Things
        Industry 5.0 : Artificial intelligence, Big data, 3D printing
`)
	wantSections := []string{"17th-20th century", "21st century"}
	if !equalStrings(d.Sections, wantSections) {
		t.Fatalf("Sections = %v, want %v", d.Sections, wantSections)
	}
	if len(d.Tasks) != 4 {
		t.Fatalf("Tasks = %d, want 4", len(d.Tasks))
	}
	wantSecIdx := []int{0, 0, 1, 1}
	for i, task := range d.Tasks {
		if task.SectionIndex != wantSecIdx[i] {
			t.Errorf("task[%d].SectionIndex = %d, want %d", i, task.SectionIndex, wantSecIdx[i])
		}
		if task.Section != wantSections[wantSecIdx[i]] {
			t.Errorf("task[%d].Section = %q, want %q", i, task.Section, wantSections[wantSecIdx[i]])
		}
	}
	if got := d.Tasks[0].Events; len(got) != 1 || !strings.Contains(got[0], "<br>power") {
		t.Errorf("task[0].Events = %v, want <br> preserved", got)
	}
}

func TestParse_TaskBeforeFirstSection(t *testing.T) {
	d := mustParse(t, `timeline
    intro : welcome
    section A
        a1 : event
`)
	if len(d.Tasks) != 2 {
		t.Fatalf("Tasks = %d", len(d.Tasks))
	}
	if d.Tasks[0].Section != "" || d.Tasks[0].SectionIndex != -1 {
		t.Errorf("leading task section = (%q,%d), want (\"\",-1)", d.Tasks[0].Section, d.Tasks[0].SectionIndex)
	}
	if d.Tasks[1].Section != "A" || d.Tasks[1].SectionIndex != 0 {
		t.Errorf("section task section = (%q,%d), want (\"A\",0)", d.Tasks[1].Section, d.Tasks[1].SectionIndex)
	}
}

func TestParse_DuplicateSectionNames(t *testing.T) {
	d := mustParse(t, "timeline\n section S\n  a : x\n section S\n  b : y\n")
	if !equalStrings(d.Sections, []string{"S", "S"}) {
		t.Fatalf("Sections = %v", d.Sections)
	}
	if len(d.Tasks) != 2 || d.Tasks[0].SectionIndex != 0 || d.Tasks[1].SectionIndex != 1 {
		t.Fatalf("tasks = %+v", d.Tasks)
	}
}

func TestParse_Events(t *testing.T) {
	d := mustParse(t, `timeline
    section abc-123
      task1: event1
      task2: event2: event3
`)
	if len(d.Tasks) != 2 {
		t.Fatalf("Tasks = %d", len(d.Tasks))
	}
	if !equalStrings(d.Tasks[0].Events, []string{"event1"}) {
		t.Errorf("task1 events = %v", d.Tasks[0].Events)
	}
	if !equalStrings(d.Tasks[1].Events, []string{"event2", "event3"}) {
		t.Errorf("task2 events = %v", d.Tasks[1].Events)
	}
}

func TestParse_MultiLineEvents(t *testing.T) {
	d := mustParse(t, `timeline
    section abc-123
      task1: event1
      task2: event2: event3
           : event4: event5
`)
	if !equalStrings(d.Tasks[0].Events, []string{"event1"}) {
		t.Errorf("task1 events = %v", d.Tasks[0].Events)
	}
	if want := []string{"event2", "event3", "event4", "event5"}; !equalStrings(d.Tasks[1].Events, want) {
		t.Errorf("task2 events = %v, want %v", d.Tasks[1].Events, want)
	}
}

func TestParse_EventColons(t *testing.T) {
	d := mustParse(t, `timeline
    Task1: [event1](http://example.com)
    Task2: 12:30 standup : next
    Task3: a:b
`)
	if got := d.Tasks[0].Events; !equalStrings(got, []string{"[event1](http://example.com)"}) {
		t.Errorf("markdown link events = %v", got)
	}
	if got := d.Tasks[1].Events; !equalStrings(got, []string{"12:30 standup", "next"}) {
		t.Errorf("time events = %v", got)
	}
	if got := d.Tasks[2].Events; !equalStrings(got, []string{"a:b"}) {
		t.Errorf("colon-in-event = %v", got)
	}
}

func TestParse_EventListsWithSemicolonsAndHashtags(t *testing.T) {
	d := mustParse(t, `timeline
      title ;my;title;
      section ;a;bc-123;
      ;ta;sk1;: ;ev;ent1; : ;ev;ent2; : ;ev;ent3;
`)
	if d.Title != ";my;title;" {
		t.Errorf("Title = %q", d.Title)
	}
	if !equalStrings(d.Sections, []string{";a;bc-123;"}) {
		t.Errorf("Sections = %v", d.Sections)
	}
	if d.Tasks[0].Period != ";ta;sk1;" {
		t.Errorf("Period = %q", d.Tasks[0].Period)
	}
	want := []string{";ev;ent1;", ";ev;ent2;", ";ev;ent3;"}
	if !equalStrings(d.Tasks[0].Events, want) {
		t.Errorf("Events = %v, want %v", d.Tasks[0].Events, want)
	}

	d = mustParse(t, `timeline
      title #my#title#
      section #a#bc-123#
      task1: #ev#ent1# : #ev#ent2# : #ev#ent3#
`)
	if d.Title != "#my#title#" {
		t.Errorf("Title = %q", d.Title)
	}
	if !equalStrings(d.Sections, []string{"#a#bc-123#"}) {
		t.Errorf("Sections = %v", d.Sections)
	}
	if d.Tasks[0].Period != "task1" {
		t.Errorf("Period = %q", d.Tasks[0].Period)
	}
	if want := []string{"#ev#ent1#", "#ev#ent2#", "#ev#ent3#"}; !equalStrings(d.Tasks[0].Events, want) {
		t.Errorf("Events = %v, want %v", d.Tasks[0].Events, want)
	}
}

func TestParse_EmptyEvents(t *testing.T) {
	// period 行只有 period，没有冒号：事件列表为空。
	d := mustParse(t, "timeline\n  2002\n")
	if len(d.Tasks) != 1 || d.Tasks[0].Period != "2002" || len(d.Tasks[0].Events) != 0 {
		t.Fatalf("period-only task = %+v", d.Tasks)
	}

	// 冒号结尾：产生一个空事件。
	d = mustParse(t, "timeline\n  2002 :\n")
	if len(d.Tasks) != 1 || !equalStrings(d.Tasks[0].Events, []string{""}) {
		t.Fatalf("trailing colon events = %v", d.Tasks[0].Events)
	}

	// 冒号后只有空白（行被裁剪成同一个形式）。
	d = mustParse(t, "timeline\n  2002 :   \n")
	if !equalStrings(d.Tasks[0].Events, []string{""}) {
		t.Fatalf("blank event = %v", d.Tasks[0].Events)
	}

	// 中间的空事件与末尾的空事件。
	d = mustParse(t, "timeline\n  2002 : event :\n")
	if got := d.Tasks[0].Events; !equalStrings(got, []string{"event", ""}) {
		t.Fatalf("trailing empty event = %v", got)
	}
	d = mustParse(t, "timeline\n  2002 :  : later\n")
	if got := d.Tasks[0].Events; !equalStrings(got, []string{"", "later"}) {
		t.Fatalf("leading empty event = %v", got)
	}

	// 续行也可以追加空事件。
	d = mustParse(t, "timeline\n  2002 : a\n      :\n")
	if got := d.Tasks[0].Events; !equalStrings(got, []string{"a", ""}) {
		t.Fatalf("continuation empty event = %v", got)
	}
}

func TestParse_TitleAndAccessibility(t *testing.T) {
	d := mustParse(t, "timeline\n  title\t  Spaced Title  \n  2002 : x\n")
	if d.Title != "Spaced Title" {
		t.Errorf("Title = %q", d.Title)
	}

	d = mustParse(t, `timeline
  accTitle : Accessible Timeline
  accDescr: A short description
  2002 : x
`)
	if d.AccTitle != "Accessible Timeline" || d.AccDescr != "A short description" {
		t.Errorf("acc fields = (%q,%q)", d.AccTitle, d.AccDescr)
	}

	d = mustParse(t, `timeline
  accDescr {
    first line
    second line
  }
  2002 : x
`)
	if d.AccDescr != "first line\nsecond line" {
		t.Errorf("multiline AccDescr = %q", d.AccDescr)
	}

	d = mustParse(t, "timeline\n  accDescr { inline description }\n  2002 : x\n")
	if d.AccDescr != "inline description" {
		t.Errorf("inline AccDescr = %q", d.AccDescr)
	}

	// accDescr 块里的 `%%` 与 `#` 是描述正文，不是注释。
	d = mustParse(t, "timeline\n  accDescr {\n    has %% and # text\n  }\n  2002 : x\n")
	if d.AccDescr != "has %% and # text" {
		t.Errorf("block text = %q", d.AccDescr)
	}
}

func TestParse_FrontmatterTitle(t *testing.T) {
	d := mustParse(t, "---\ntitle: FM Title\nconfig:\n  theme: dark\n---\ntimeline\n  2002 : a\n")
	if d.Title != "FM Title" {
		t.Errorf("frontmatter title = %q", d.Title)
	}
	if len(d.Tasks) != 1 || d.Tasks[0].Period != "2002" {
		t.Errorf("tasks = %+v", d.Tasks)
	}

	// 正文里的 title 覆盖 front-matter 标题。
	d = mustParse(t, "---\ntitle: FM Title\n---\ntimeline\n  title Real Title\n  2002 : a\n")
	if d.Title != "Real Title" {
		t.Errorf("title statement should override frontmatter, got %q", d.Title)
	}
}

func TestParse_CommentsAndDirectives(t *testing.T) {
	d := mustParse(t, `%%{init: {'theme': 'dark'}}%%
timeline
  %% a comment line
  # another comment line

  title Demo %% trailing comment
  2002 : event %% trailing comment
  2003 : #tag# : second
`)
	if d.Title != "Demo" {
		t.Errorf("Title = %q", d.Title)
	}
	if len(d.Tasks) != 2 {
		t.Fatalf("Tasks = %d", len(d.Tasks))
	}
	if d.Tasks[0].Period != "2002" || !equalStrings(d.Tasks[0].Events, []string{"event"}) {
		t.Errorf("task0 = %+v", d.Tasks[0])
	}
	if !equalStrings(d.Tasks[1].Events, []string{"#tag#", "second"}) {
		t.Errorf("task1 events = %v", d.Tasks[1].Events)
	}
}

func TestParse_InvalidInputsCarryLineNumbers(t *testing.T) {
	cases := []struct {
		name string
		src  string
		line int
		msg  string
	}{
		{"empty", "", 1, "timeline"},
		{"wrong diagram", "pie\n  \"a\" : 1\n", 1, "timeline"},
		{"missing header", "  %% comment\n\n  section A\n", 3, "timeline"},
		{"bad direction", "timeline XY\n", 1, "timeline"},
		{"extra header words", "timeline LR TD\n", 1, "timeline"},
		{"second header", "timeline\n  2002 : a\n  timeline\n", 3, "timeline"},
		{"colon without space", "timeline\n  2002:LinkedIn\n", 2, "expected whitespace after ':'"},
		{"continuation without period", "timeline\n   : event\n", 2, "event without a preceding period"},
		{"empty continuation without period", "timeline\n   :\n", 2, "event without a preceding period"},
		{"section without name", "timeline\n  section\n", 2, "section needs a name"},
		{"title without text", "timeline\n  title\n", 2, "title needs text"},
		{"unterminated accDescr", "timeline\n  accDescr {\n    body\n", 2, "unterminated accDescr block"},
		{"frontmatter only", "---\ntitle: x\n---\n", 1, "timeline"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			pe := mustParseError(t, c.src)
			if pe.Line != c.line {
				t.Errorf("error line = %d, want %d (%v)", pe.Line, c.line, pe)
			}
			if !strings.Contains(pe.Msg, c.msg) {
				t.Errorf("error msg = %q, want substring %q", pe.Msg, c.msg)
			}
		})
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
