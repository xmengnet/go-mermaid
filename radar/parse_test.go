package radar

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
		t.Fatalf("Parse(%q) 成功了，但应当报错", src)
	}
	var pe *ParseError
	if !errors.As(err, &pe) {
		t.Fatalf("Parse(%q) error = %T (%v), want *ParseError", src, err, err)
	}
	if pe.Line <= 0 {
		t.Errorf("Parse(%q) error line = %d, want >= 1", src, pe.Line)
	}
	if !strings.HasPrefix(err.Error(), "radar: line ") {
		t.Errorf("Parse(%q) error = %q, want prefix %q", src, err.Error(), "radar: line ")
	}
	return pe
}

func TestParse_Header(t *testing.T) {
	for _, src := range []string{
		"radar-beta",
		"radar-beta:",
		"  radar-beta  ",
		"\n\nradar-beta\n",
		"%% 注释\nradar-beta\n",
		"%%{init: {'radar': {'marginTop': 80}}}%%\nradar-beta\n",
		"---\ntitle: 成绩\n---\nradar-beta\n",
	} {
		d := mustParse(t, src)
		if len(d.Axes) != 0 || len(d.Curves) != 0 {
			t.Errorf("Parse(%q) axes=%d curves=%d, want 0/0", src, len(d.Axes), len(d.Curves))
		}
	}
}

func TestParse_TitleAndAccessibility(t *testing.T) {
	d := mustParse(t, `radar-beta
    title Radar diagram
    accTitle: Radar accTitle
    accDescr: Radar accDescription
    axis A,B,C
    curve mycurve{1,2,3}
    `)
	if d.Title != "Radar diagram" {
		t.Errorf("Title = %q", d.Title)
	}
	if d.AccTitle != "Radar accTitle" {
		t.Errorf("AccTitle = %q", d.AccTitle)
	}
	if d.AccDescr != "Radar accDescription" {
		t.Errorf("AccDescr = %q", d.AccDescr)
	}
}

func TestParse_AccDescrBlock(t *testing.T) {
	d := mustParse(t, `radar-beta
accDescr {
  多行
  描述
}
axis A,B,C
`)
	if !strings.Contains(d.AccDescr, "多行") || !strings.Contains(d.AccDescr, "描述") {
		t.Errorf("AccDescr = %q", d.AccDescr)
	}
}

func TestParse_FrontmatterTitle(t *testing.T) {
	d := mustParse(t, "---\ntitle: 成绩单\n---\nradar-beta\naxis A,B,C\n")
	if d.Title != "成绩单" {
		t.Errorf("Title = %q, want 成绩单", d.Title)
	}
}

func TestParse_Axes(t *testing.T) {
	d := mustParse(t, `radar-beta
    axis A["Axis A"], B["Axis B"] ,C["Axis C"]
    axis D
    `)
	want := []Axis{
		{Name: "A", Label: "Axis A"},
		{Name: "B", Label: "Axis B"},
		{Name: "C", Label: "Axis C"},
		{Name: "D", Label: "D"},
	}
	if len(d.Axes) != len(want) {
		t.Fatalf("axes = %d, want %d", len(d.Axes), len(want))
	}
	for i, w := range want {
		if d.Axes[i] != w {
			t.Errorf("axes[%d] = %+v, want %+v", i, d.Axes[i], w)
		}
	}
}

func TestParse_CurvesNumeric(t *testing.T) {
	d := mustParse(t, `radar-beta
    axis A,B,C
    curve mycurve["My Curve"]{1,2,3}
    curve c2{4,5,6}, c3{7,8,9}
    `)
	if len(d.Curves) != 3 {
		t.Fatalf("curves = %d, want 3", len(d.Curves))
	}
	if d.Curves[0].Name != "mycurve" || d.Curves[0].Label != "My Curve" {
		t.Errorf("curves[0] = %+v", d.Curves[0])
	}
	if got := d.Curves[0].Entries; len(got) != 3 || got[0] != 1 || got[2] != 3 {
		t.Errorf("curves[0].Entries = %v", got)
	}
	if d.Curves[1].Label != "c2" {
		t.Errorf("缺省标签应等于 ID: %q", d.Curves[1].Label)
	}
	if got := d.Curves[2].Entries; len(got) != 3 || got[2] != 9 {
		t.Errorf("curves[2].Entries = %v", got)
	}
}

func TestParse_CurvesDetailed(t *testing.T) {
	d := mustParse(t, `radar-beta
    axis A,B,C
    curve mycurve{ C: 3, A: 1, B: 2 }
    `)
	got := d.Curves[0].Entries
	want := []float64{1, 2, 3}
	if len(got) != len(want) {
		t.Fatalf("entries = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("entries[%d] = %v, want %v（应按轴顺序重排）", i, got[i], want[i])
		}
	}
}

func TestParse_CurvesMultiLine(t *testing.T) {
	d := mustParse(t, `radar-beta
    axis A,B,C
    curve c1{
      1,
      2,
      3
    }
    `)
	if got := d.Curves[0].Entries; len(got) != 3 || got[1] != 2 {
		t.Errorf("entries = %v", got)
	}
}

func TestParse_Options(t *testing.T) {
	d := mustParse(t, `radar-beta
    ticks 10
    showLegend false
    graticule polygon
    min 1
    max 10
    `)
	o := d.Options
	if o.Ticks != 10 || !o.HideLegend || o.Graticule != "polygon" || o.Min != 1 || !o.HasMax || o.Max != 10 {
		t.Errorf("options = %+v", o)
	}
}

func TestParse_OptionsCommaSeparated(t *testing.T) {
	d := mustParse(t, "radar-beta\nticks 3, showLegend true, graticule circle\n")
	o := d.Options
	if o.Ticks != 3 || o.HideLegend || o.Graticule != "circle" {
		t.Errorf("options = %+v", o)
	}
}

func TestParse_OptionsDefaults(t *testing.T) {
	d := mustParse(t, "radar-beta\naxis A,B,C\n")
	o := d.Options
	if o.Ticks != 5 || o.HideLegend || o.Graticule != "circle" || o.Min != 0 || o.HasMax {
		t.Errorf("options = %+v", o)
	}
}

func TestParse_TicksClamped(t *testing.T) {
	for _, tc := range []struct{ in, want int }{{12, 12}, {32, 32}, {33, 32}, {1000, 32}} {
		d := mustParse(t, "radar-beta\nticks "+itoa(tc.in)+"\n")
		if d.Options.Ticks != tc.want {
			t.Errorf("ticks %d -> %d, want %d", tc.in, d.Options.Ticks, tc.want)
		}
	}
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	var b []byte
	for v > 0 {
		b = append([]byte{byte('0' + v%10)}, b...)
		v /= 10
	}
	return string(b)
}

func TestParse_Comments(t *testing.T) {
	d := mustParse(t, `radar-beta
    %% 这是注释
    axis A,B,C
    %% 又一条注释
    curve mycurve{1,2,3} %% 行尾注释
    `)
	if len(d.Axes) != 3 || len(d.Curves) != 1 {
		t.Errorf("axes=%d curves=%d", len(d.Axes), len(d.Curves))
	}
}

func TestParse_CommentInsideString(t *testing.T) {
	d := mustParse(t, `radar-beta
    axis A["100%% 完成"], B, C
    `)
	if d.Axes[0].Label != "100%% 完成" {
		t.Errorf("label = %q", d.Axes[0].Label)
	}
}

func TestParse_StringEscapes(t *testing.T) {
	d := mustParse(t, "radar-beta\naxis A[\"a\\\"b\"], B, C\n")
	if d.Axes[0].Label != `a"b` {
		t.Errorf("label = %q", d.Axes[0].Label)
	}
}

func TestParse_Errors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		line int
	}{
		{"空输入", "", 1},
		{"错误 header", "pie\n", 1},
		{"未知语句", "radar-beta\nfoo bar\n", 2},
		{"轴缺名字", "radar-beta\naxis\n", 2},
		{"轴标签缺右括号", "radar-beta\naxis A[\"x\"\n", 2},
		{"曲线缺花括号", "radar-beta\naxis A,B,C\ncurve c1 1,2,3\n", 3},
		{"曲线条目未闭合", "radar-beta\naxis A,B,C\ncurve c1{1,2,3\n", 4},
		{"曲线条目缺分隔符", "radar-beta\naxis A,B,C\ncurve c1{1 2}\n", 3},
		{"缺轴条目", "radar-beta\naxis A,B,C\ncurve c1{A: 1, B: 2}\n", 3},
		{"引用轴但没定义轴", "radar-beta\ncurve c1{A: 1}\n", 2},
		{"混用两种条目", "radar-beta\naxis A,B,C\ncurve c1{1, B: 2, 3}\n", 3},
		{"showLegend 取值非法", "radar-beta\nshowLegend maybe\n", 2},
		{"graticule 取值非法", "radar-beta\ngraticule square\n", 2},
		{"ticks 缺数值", "radar-beta\nticks\n", 2},
		{"accTitle 缺冒号", "radar-beta\naccTitle x\n", 2},
		{"accDescr 未闭合", "radar-beta\naccDescr { 未闭合\n", 2},
		{"语句后有多余字符", "radar-beta\naxis A,B,C x\n", 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pe := mustParseError(t, tc.src)
			if pe.Line != tc.line {
				t.Errorf("line = %d, want %d (msg %q)", pe.Line, tc.line, pe.Msg)
			}
		})
	}
}

func TestParse_ErrorLineAfterComments(t *testing.T) {
	pe := mustParseError(t, "radar-beta\n%% 注释\n\naxis A,B,C\nfoo\n")
	if pe.Line != 5 {
		t.Errorf("line = %d, want 5", pe.Line)
	}
}
