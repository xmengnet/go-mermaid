package packet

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
		t.Fatalf("Parse(%q) error = %T (%v), want *ParseError", src, err, err)
	}
	if pe.Line <= 0 {
		t.Errorf("Parse(%q) error line = %d, want >= 1", src, pe.Line)
	}
	if !strings.HasPrefix(err.Error(), "packet: line ") {
		t.Errorf("Parse(%q) error = %q, want prefix %q", src, err.Error(), "packet: line ")
	}
	return pe
}

func TestParse_Header(t *testing.T) {
	for _, src := range []string{
		"packet",
		"packet-beta",
		"  packet  ",
		"\tpacket-beta\t",
		"\n\tpacket\n",
		"%% comment\npacket-beta\n",
		"%%{init: {'theme': 'dark'}}%%\npacket\n",
	} {
		d := mustParse(t, src)
		if len(d.Words) != 0 {
			t.Errorf("Parse(%q) words = %v, want none", src, d.Words)
		}
	}
}

func TestParse_TitleAndAccessibility(t *testing.T) {
	d := mustParse(t, `packet
    title Packet diagram
    accTitle: Packet accTitle
    accDescr: Packet accDescription
    0-10: "test"
    `)
	if d.Title != "Packet diagram" || d.AccTitle != "Packet accTitle" || d.AccDescr != "Packet accDescription" {
		t.Fatalf("got %+v", d)
	}
	if len(d.Words) != 1 || len(d.Words[0]) != 1 {
		t.Fatalf("words = %+v", d.Words)
	}
	b := d.Words[0][0]
	if b.Start != 0 || b.End != 10 || b.Bits != 11 || b.Label != "test" {
		t.Errorf("block = %+v", b)
	}

	d = mustParse(t, "packet\ntitle Front\naccDescr {\n  multi\n  line\n}\n")
	if d.Title != "Front" || d.AccDescr != "multi\nline" {
		t.Errorf("got title=%q accDescr=%q", d.Title, d.AccDescr)
	}

	d = mustParse(t, "---\ntitle: From frontmatter\n---\npacket-beta\n0-7: \"a\"\n")
	if d.Title != "From frontmatter" {
		t.Errorf("frontmatter title = %q", d.Title)
	}
}

func TestParse_SingleBitsAndCounts(t *testing.T) {
	d := mustParse(t, "packet\n0-10: \"test\"\n11: \"single\"\n")
	row := d.Words[0]
	if len(row) != 2 {
		t.Fatalf("row = %+v", row)
	}
	if row[1] != (Block{Start: 11, End: 11, Bits: 1, Label: "single"}) {
		t.Errorf("single block = %+v", row[1])
	}

	d = mustParse(t, "packet\n+8: \"byte\"\n+16: \"word\"\n")
	row = d.Words[0]
	if len(row) != 2 {
		t.Fatalf("row = %+v", row)
	}
	want := []Block{
		{Start: 0, End: 7, Bits: 8, Label: "byte"},
		{Start: 8, End: 23, Bits: 16, Label: "word"},
	}
	for i := range want {
		if row[i] != want[i] {
			t.Errorf("row[%d] = %+v, want %+v", i, row[i], want[i])
		}
	}
}

func TestParse_SplitsIntoRows(t *testing.T) {
	d := mustParse(t, "packet\n0-10: \"test\"\n11-90: \"multiple\"\n")
	if len(d.Words) != 3 {
		t.Fatalf("rows = %d, want 3: %+v", len(d.Words), d.Words)
	}
	want := []Word{
		{
			{Start: 0, End: 10, Bits: 11, Label: "test"},
			{Start: 11, End: 31, Bits: 20, Label: "multiple"},
		},
		{
			{Start: 32, End: 63, Bits: 31, Label: "multiple"},
		},
		{
			{Start: 64, End: 90, Bits: 26, Label: "multiple"},
		},
	}
	for r := range want {
		if len(d.Words[r]) != len(want[r]) {
			t.Fatalf("row %d = %+v, want %+v", r, d.Words[r], want[r])
		}
		for i := range want[r] {
			if d.Words[r][i] != want[r][i] {
				t.Errorf("row %d block %d = %+v, want %+v", r, i, d.Words[r][i], want[r][i])
			}
		}
	}
}

func TestParse_SplitsAtExactRowLength(t *testing.T) {
	d := mustParse(t, "packet\n0-16: \"test\"\n17-63: \"multiple\"\n")
	if len(d.Words) != 2 {
		t.Fatalf("rows = %d, want 2: %+v", len(d.Words), d.Words)
	}
	if got := d.Words[0][1]; got != (Block{Start: 17, End: 31, Bits: 14, Label: "multiple"}) {
		t.Errorf("row0 last = %+v", got)
	}
	if got := d.Words[1][0]; got != (Block{Start: 32, End: 63, Bits: 31, Label: "multiple"}) {
		t.Errorf("row1 = %+v", got)
	}
}

func TestParse_CustomBitsPerRow(t *testing.T) {
	d := &Diagram{Config: Config{BitsPerRow: 8}}
	// Parse 会自己创建 Diagram，配置只能通过正文设置；这里直接测
	// parser 在 bitsPerRow=8 时的拆行逻辑，与上游 getNextFittingBlock 对齐。
	p := &parser{d: d, lastBit: -1, row: 1}
	if err := p.block(`0-15: "word"`, 1); err != nil {
		t.Fatal(err)
	}
	if len(p.word) > 0 {
		d.Words = append(d.Words, p.word)
	}
	if len(d.Words) != 2 {
		t.Fatalf("rows = %d, want 2: %+v", len(d.Words), d.Words)
	}
	if d.Words[0][0] != (Block{Start: 0, End: 7, Bits: 7, Label: "word"}) {
		t.Errorf("row0 = %+v", d.Words[0])
	}
	if d.Words[1][0] != (Block{Start: 8, End: 15, Bits: 7, Label: "word"}) {
		t.Errorf("row1 = %+v", d.Words[1])
	}
}

func TestParse_LabelsAndComments(t *testing.T) {
	d := mustParse(t, `packet
%% leading comment
0-7: "double \"quoted\"" %% trailing
8-11: 'single \'quoted\''
12-15: "with %% inside" %% real comment here
`)
	if len(d.Words) != 1 || len(d.Words[0]) != 3 {
		t.Fatalf("words = %+v", d.Words)
	}
	if got := d.Words[0][0].Label; got != `double "quoted"` {
		t.Errorf("label = %q", got)
	}
	if got := d.Words[0][1].Label; got != "single 'quoted'" {
		t.Errorf("label = %q", got)
	}
	if got := d.Words[0][2].Label; got != "with %% inside" {
		t.Errorf("label = %q", got)
	}
}

func TestParse_Errors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		line int
		msg  string
	}{
		{
			"not contiguous",
			"packet\n0-16: \"test\"\n18-20: \"error\"\n",
			3,
			"Packet block 18 - 20 is not contiguous. It should start from 17.",
		},
		{
			"not contiguous with bit counts",
			"packet\n+16: \"test\"\n18-20: \"error\"\n",
			3,
			"Packet block 18 - 20 is not contiguous. It should start from 16.",
		},
		{
			"not contiguous single",
			"packet\n0-16: \"test\"\n18: \"error\"\n",
			3,
			"Packet block 18 - 18 is not contiguous. It should start from 17.",
		},
		{
			"not contiguous single with bit counts",
			"packet\n+16: \"test\"\n18: \"error\"\n",
			3,
			"Packet block 18 - 18 is not contiguous. It should start from 16.",
		},
		{
			"end less than start",
			"packet\n0-16: \"test\"\n25-20: \"error\"\n",
			3,
			"Packet block 25 - 20 is invalid. End must be greater than start.",
		},
		{
			"zero bit field",
			"packet\n+0: \"test\"\n",
			2,
			"Packet block 0 is invalid. Cannot have a zero bit field.",
		},
		{"missing label quotes", "packet\n0-7: foo\n", 2, "invalid packet block"},
		{"missing colon", "packet\n0-7 \"foo\"\n", 2, "invalid packet block"},
		{"junk statement", "packet\nhello world\n", 2, "invalid packet block"},
		{"wrong header", "info\n0-7: \"foo\"\n", 1, "expected"},
		{"empty input", "", 1, "expected"},
		{"only comments", "%% nothing\n", 1, "expected"},
		{"missing colon accTitle", "packet\naccTitle nope\n", 2, "expected ':'"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			pe := mustParseError(t, c.src)
			if pe.Line != c.line {
				t.Errorf("line = %d, want %d (err: %v)", pe.Line, c.line, pe)
			}
			if !strings.Contains(pe.Msg, c.msg) {
				t.Errorf("msg = %q, want to contain %q", pe.Msg, c.msg)
			}
		})
	}
}

func TestParse_DoesNotPanic(t *testing.T) {
	for _, src := range []string{
		"", "\x00", "packet\n0-7: \"", "packet\n+999999999999999999999: \"x\"\n",
		"packet\naccDescr {\r\n", "packet\n0-7: \"unterminated\n",
	} {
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
