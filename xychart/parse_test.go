package xychart

import (
	"math"
	"strings"
	"testing"
)

// approx 比较两个浮点数。
func approx(a, b float64) bool {
	return math.Abs(a-b) < 1e-9
}

func TestParse_Header_Keywords(t *testing.T) {
	for _, src := range []string{
		"xychart",
		"xychart-beta",
		"XYCHART",
		"xychart-beta\n",
		"  xychart  \n  bar [1]",
	} {
		if _, err := Parse(src); err != nil {
			t.Errorf("Parse(%q) = %v, want nil", src, err)
		}
	}
}

func TestParse_Header_Missing(t *testing.T) {
	for _, src := range []string{
		"",
		"title \"x\"",
		"xychart-1",
		"pie\nbar [1]",
	} {
		_, err := Parse(src)
		if err == nil {
			t.Fatalf("Parse(%q) = nil error, want error", src)
		}
		pe, ok := err.(*ParseError)
		if !ok {
			t.Fatalf("Parse(%q) error type = %T, want *ParseError", src, err)
		}
		if pe.Line != 1 {
			t.Errorf("Parse(%q) line = %d, want 1", src, pe.Line)
		}
	}
}

func TestParse_Orientation(t *testing.T) {
	cases := map[string]Orientation{
		"xychart vertical":      Vertical,
		"xychart horizontal":    Horizontal,
		"xychart  HORIZONTAL  ": Horizontal,
		"xychart":               Vertical,
	}
	for src, want := range cases {
		d, err := Parse(src)
		if err != nil {
			t.Fatalf("Parse(%q) = %v", src, err)
		}
		if got := d.Config.ChartOrientation; got != want {
			t.Errorf("Parse(%q) orientation = %q, want %q", src, got, want)
		}
	}
	if _, err := Parse("xychart abc"); err == nil {
		t.Error("Parse(xychart abc) = nil error, want error")
	}
}

func TestParse_Title(t *testing.T) {
	cases := map[string]string{
		"xychart\n title \"This is a title\"": "This is a title",
		"xychart\n title oneLinertitle":       "oneLinertitle",
		"xychart\n title   spaced   ":         "spaced",
		"xychart title \"same line\"":         "same line",
	}
	for src, want := range cases {
		d, err := Parse(src)
		if err != nil {
			t.Fatalf("Parse(%q) = %v", src, err)
		}
		if d.Title != want {
			t.Errorf("Parse(%q) title = %q, want %q", src, d.Title, want)
		}
	}
}

func TestParse_Frontmatter_Title(t *testing.T) {
	src := "---\ntitle: From Frontmatter\n---\nxychart\nbar [1, 2]"
	d, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "From Frontmatter" {
		t.Errorf("title = %q, want %q", d.Title, "From Frontmatter")
	}

	// 正文的 title 语句覆盖 front-matter。
	src = "---\ntitle: A\n---\nxychart\ntitle \"B\"\nbar [1]"
	d, err = Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "B" {
		t.Errorf("title = %q, want %q", d.Title, "B")
	}
}

func TestParse_Comments(t *testing.T) {
	src := `%% leading comment
xychart
%% another
title "T" %% trailing
x-axis [a, b] %% cats
bar [1, 2]
%%{init: {"theme": "dark"}}%%
line [3, 4]`
	d, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "T" {
		t.Errorf("title = %q", d.Title)
	}
	if len(d.XAxis.Categories) != 2 {
		t.Errorf("categories = %v", d.XAxis.Categories)
	}
	if len(d.Plots) != 2 {
		t.Errorf("plots = %d, want 2", len(d.Plots))
	}
}

func TestParse_Accessibility(t *testing.T) {
	src := `xychart
accTitle: Accessible Title
accDescr: This is a description
x-axis [Q1, Q2]
line [1, 2]`
	d, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	if d.AccTitle != "Accessible Title" {
		t.Errorf("accTitle = %q", d.AccTitle)
	}
	if d.AccDescr != "This is a description" {
		t.Errorf("accDescr = %q", d.AccDescr)
	}

	src = `xychart
accDescr {
  This is a multiline
  description
}
x-axis [Q1, Q2]
line [1, 2]`
	d, err = Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	if want := "This is a multiline\n  description"; d.AccDescr != want {
		t.Errorf("accDescr = %q, want %q", d.AccDescr, want)
	}

	if _, err := Parse("xychart\naccDescr {\nunterminated"); err == nil {
		t.Error("unterminated accDescr = nil error, want error")
	}
}

func TestParse_XAxis_Band(t *testing.T) {
	cases := []struct {
		src   string
		title string
		cats  []string
	}{
		{"xychart\nx-axis [jan, feb]", "", []string{"jan", "feb"}},
		{"xychart\nx-axis xAxisName [cat1, cat2]", "xAxisName", []string{"cat1", "cat2"}},
		{`xychart
x-axis "this is x axis" [category1, "category 2", category3]`,
			"this is x axis", []string{"category1", "category 2", "category3"}},
		{`xychart
x-axis xAxisName [ "cat1  with space" , cat2 , cat3]`,
			"xAxisName", []string{"cat1  with space", "cat2", "cat3"}},
	}
	for _, c := range cases {
		d, err := Parse(c.src)
		if err != nil {
			t.Fatalf("Parse(%q) = %v", c.src, err)
		}
		if d.XAxis.Type != AxisBand {
			t.Errorf("type = %q, want band", d.XAxis.Type)
		}
		if d.XAxis.Title != c.title {
			t.Errorf("title = %q, want %q", d.XAxis.Title, c.title)
		}
		if len(d.XAxis.Categories) != len(c.cats) {
			t.Fatalf("categories = %v, want %v", d.XAxis.Categories, c.cats)
		}
		for i := range c.cats {
			if d.XAxis.Categories[i] != c.cats[i] {
				t.Errorf("category[%d] = %q, want %q", i, d.XAxis.Categories[i], c.cats[i])
			}
		}
	}
}

func TestParse_XAxis_Linear(t *testing.T) {
	cases := []struct {
		src    string
		title  string
		lo, hi float64
	}{
		{"xychart\nx-axis 45.5 --> 33", "", 45.5, 33},
		{"xychart\nx-axis xAxisName 45.5 --> 33", "xAxisName", 45.5, 33},
		{"xychart\nx-axis xAxisName 45.5 --> .34", "xAxisName", 45.5, 0.34},
		{"xychart\nx-axis 0-->10", "", 0, 10},
	}
	for _, c := range cases {
		d, err := Parse(c.src)
		if err != nil {
			t.Fatalf("Parse(%q) = %v", c.src, err)
		}
		if d.XAxis.Type != AxisLinear {
			t.Errorf("type = %q, want linear", d.XAxis.Type)
		}
		if d.XAxis.Title != c.title {
			t.Errorf("title = %q, want %q", d.XAxis.Title, c.title)
		}
		if !approx(d.XAxis.Min, c.lo) || !approx(d.XAxis.Max, c.hi) {
			t.Errorf("range = %v..%v, want %v..%v", d.XAxis.Min, d.XAxis.Max, c.lo, c.hi)
		}
	}
}

func TestParse_XAxis_TitleOnly(t *testing.T) {
	d, err := Parse("xychart\nx-axis xAxisName\nbar [1, 2]")
	if err != nil {
		t.Fatal(err)
	}
	if d.XAxis.Title != "xAxisName" {
		t.Errorf("title = %q", d.XAxis.Title)
	}
	// 只给标题时 x 轴仍由数据推导成 linear [1, len]。
	if d.XAxis.Type != AxisLinear {
		t.Errorf("type = %q, want linear", d.XAxis.Type)
	}
	if !approx(d.XAxis.Min, 1) || !approx(d.XAxis.Max, 2) {
		t.Errorf("range = %v..%v, want 1..2", d.XAxis.Min, d.XAxis.Max)
	}
}

func TestParse_YAxis(t *testing.T) {
	d, err := Parse("xychart\ny-axis yAxisName 45.5 --> 33\nbar [1]")
	if err != nil {
		t.Fatal(err)
	}
	if d.YAxis.Title != "yAxisName" {
		t.Errorf("title = %q", d.YAxis.Title)
	}
	if !approx(d.YAxis.Min, 45.5) || !approx(d.YAxis.Max, 33) {
		t.Errorf("range = %v..%v", d.YAxis.Min, d.YAxis.Max)
	}

	// 只给标题时 y 轴范围由数据推导。
	d, err = Parse("xychart\ny-axis yAxisName\nbar [3, 9]")
	if err != nil {
		t.Fatal(err)
	}
	if d.YAxis.Title != "yAxisName" {
		t.Errorf("title = %q", d.YAxis.Title)
	}
	if !approx(d.YAxis.Min, 3) || !approx(d.YAxis.Max, 9) {
		t.Errorf("range = %v..%v, want 3..9", d.YAxis.Min, d.YAxis.Max)
	}

	// y 轴不接受类别列表。
	if _, err := Parse("xychart\ny-axis yAxisName [45.3, 33]"); err == nil {
		t.Error("y-axis with brackets = nil error, want error")
	}
}

func TestParse_YAxis_AutoRange(t *testing.T) {
	// 多条序列共同扩张 y 轴范围。
	d, err := Parse("xychart\nbar [10, 20]\nline [-5, 40]")
	if err != nil {
		t.Fatal(err)
	}
	if !approx(d.YAxis.Min, -5) || !approx(d.YAxis.Max, 40) {
		t.Errorf("range = %v..%v, want -5..40", d.YAxis.Min, d.YAxis.Max)
	}

	// 显式声明 y 轴后不再被数据扩张。
	d, err = Parse("xychart\ny-axis 0 --> 100\nbar [10, 200]")
	if err != nil {
		t.Fatal(err)
	}
	if !approx(d.YAxis.Min, 0) || !approx(d.YAxis.Max, 100) {
		t.Errorf("range = %v..%v, want 0..100", d.YAxis.Min, d.YAxis.Max)
	}
}

func TestParse_Plots(t *testing.T) {
	src := `xychart
x-axis xAxisName
y-axis yAxisName
bar barTitle1 [23, 45, 56.6]
line lineTitle1 [11, 45.5, 67, 23]
bar [13, 42, 56.89]
line "lineTitle2 with space" [45, 99, 012]`
	d, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Plots) != 4 {
		t.Fatalf("plots = %d, want 4", len(d.Plots))
	}
	want := []struct {
		typ    PlotType
		title  string
		values []float64
	}{
		{PlotBar, "barTitle1", []float64{23, 45, 56.6}},
		{PlotLine, "lineTitle1", []float64{11, 45.5, 67, 23}},
		{PlotBar, "", []float64{13, 42, 56.89}},
		{PlotLine, "lineTitle2 with space", []float64{45, 99, 12}},
	}
	for i, w := range want {
		p := d.Plots[i]
		if p.Type != w.typ || p.Title != w.title {
			t.Errorf("plot[%d] = %q/%q, want %q/%q", i, p.Type, p.Title, w.typ, w.title)
		}
		if len(p.Values) != len(w.values) {
			t.Fatalf("plot[%d] values = %v, want %v", i, p.Values, w.values)
		}
		for j := range w.values {
			if !approx(p.Values[j], w.values[j]) {
				t.Errorf("plot[%d] value[%d] = %v, want %v", i, j, p.Values[j], w.values[j])
			}
		}
		if p.Index != i {
			t.Errorf("plot[%d] index = %d", i, p.Index)
		}
	}
}

func TestParse_Plot_SignsAndDecimals(t *testing.T) {
	d, err := Parse("xychart\nline [ +23 , -45 , 56.6 , .33 ]")
	if err != nil {
		t.Fatal(err)
	}
	want := []float64{23, -45, 56.6, 0.33}
	for i, w := range want {
		if !approx(d.Plots[0].Values[i], w) {
			t.Errorf("value[%d] = %v, want %v", i, d.Plots[0].Values[i], w)
		}
	}
}

func TestParse_PointLabels(t *testing.T) {
	d, err := Parse("xychart\nline [10 \"First\", 20, 30 \"Third\"]")
	if err != nil {
		t.Fatal(err)
	}
	labels := d.Plots[0].Labels
	if len(labels) != 3 {
		t.Fatalf("labels = %v", labels)
	}
	if labels[0] != "First" || labels[1] != "" || labels[2] != "Third" {
		t.Errorf("labels = %v", labels)
	}

	// 柱状图忽略逐点标签。
	d, err = Parse("xychart\nbar [10 \"A\", 20 \"B\"]")
	if err != nil {
		t.Fatal(err)
	}
	if d.Plots[0].Labels != nil {
		t.Errorf("bar labels = %v, want nil", d.Plots[0].Labels)
	}

	// 没有任何标签时 Labels 为 nil。
	d, err = Parse("xychart\nline [1, 2]")
	if err != nil {
		t.Fatal(err)
	}
	if d.Plots[0].Labels != nil {
		t.Errorf("labels = %v, want nil", d.Plots[0].Labels)
	}
}

func TestParse_BandTruncatesData(t *testing.T) {
	d, err := Parse("xychart\nx-axis [a, b]\nbar [1, 2, 3, 4]")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Plots[0].Values) != 2 {
		t.Errorf("values = %v, want 2 items", d.Plots[0].Values)
	}
	// 截断后的数据也决定 y 轴范围。
	if !approx(d.YAxis.Max, 2) {
		t.Errorf("y max = %v, want 2", d.YAxis.Max)
	}
}

func TestParse_SemicolonStatements(t *testing.T) {
	d, err := Parse("xychart; title \"T\"; x-axis [a, b]; bar [1, 2]")
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "T" || len(d.XAxis.Categories) != 2 || len(d.Plots) != 1 {
		t.Errorf("unexpected diagram: %+v", d)
	}
}

func TestParse_Errors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		line int
	}{
		{"unknown statement", "xychart\nfoo bar", 2},
		{"bar without data", "xychart\nbar", 2},
		{"bar without brackets", "xychart\nbar 1, 2", 2},
		{"empty data list", "xychart\nbar [ ]", 2},
		{"empty item", "xychart\nbar [1, , 2]", 2},
		{"not a number", "xychart\nbar [1, -4aa5, 2]", 2},
		{"unbalanced brackets", "xychart\nbar [1, 2", 2},
		{"nested brackets", "xychart\nbar [1 [2], 3]", 2},
		{"trailing after bracket", "xychart\nbar [1, 2] 3", 2},
		{"bad x range", "xychart\nx-axis aaa --> 33", 2},
		{"bad y range", "xychart\ny-axis 45.5 --> abc", 2},
		{"unterminated string", "xychart\ntitle \"abc", 2},
		{"empty categories", "xychart\nx-axis []", 2},
		{"third line error", "xychart\nbar [1]\nline [x]", 3},
	}
	for _, c := range cases {
		_, err := Parse(c.src)
		if err == nil {
			t.Errorf("%s: Parse = nil error, want error", c.name)
			continue
		}
		pe, ok := err.(*ParseError)
		if !ok {
			t.Errorf("%s: error type = %T, want *ParseError", c.name, err)
			continue
		}
		if pe.Line != c.line {
			t.Errorf("%s: line = %d, want %d (%v)", c.name, pe.Line, c.line, err)
		}
		if !strings.HasPrefix(err.Error(), "xychart: line ") {
			t.Errorf("%s: message = %q", c.name, err.Error())
		}
	}
}

func TestParse_NoPanic(t *testing.T) {
	inputs := []string{
		"xychart\nbar [",
		"xychart\nbar [1,",
		"xychart\nx-axis [",
		"xychart\nx-axis \"",
		"xychart\nline [1 \"",
		"xychart\naccDescr {",
		"xychart\n%%{",
		"xychart\nbar [1e5]",
		"xychart\nbar [NaN]",
		"xychart\nbar [Inf]",
		"xychart\nbar [--1]",
		"xychart\nbar [1.2.3]",
		"xychart\nx-axis 1 --> ",
		"xychart\nbar [1];;line [2]",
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

func TestParse_EmptyDiagram(t *testing.T) {
	d, err := Parse("xychart")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Plots) != 0 {
		t.Errorf("plots = %d", len(d.Plots))
	}
	// 没有数据时不要把 ±Inf 泄漏出去。
	if math.IsInf(d.YAxis.Min, 0) || math.IsInf(d.YAxis.Max, 0) {
		t.Errorf("y range = %v..%v", d.YAxis.Min, d.YAxis.Max)
	}
}

func TestConfig_Normalized(t *testing.T) {
	c := Config{}.normalized()
	if c.Width != defaultWidth || c.Height != defaultHeight {
		t.Errorf("size = %vx%v", c.Width, c.Height)
	}
	if c.PlotReservedSpacePercent != defaultPlotReservedSpacePercent {
		t.Errorf("reserved = %v", c.PlotReservedSpacePercent)
	}
	if c.ChartOrientation != Vertical {
		t.Errorf("orientation = %q", c.ChartOrientation)
	}
	if c.XAxis.LabelFontSize != defaultLabelFontSize || c.YAxis.TickLength != defaultTickLength {
		t.Errorf("axis defaults = %+v / %+v", c.XAxis, c.YAxis)
	}

	c = Config{PlotReservedSpacePercent: 10, ChartOrientation: Horizontal}.normalized()
	if c.PlotReservedSpacePercent != minPlotReservedSpacePercent {
		t.Errorf("reserved = %v, want %v", c.PlotReservedSpacePercent, minPlotReservedSpacePercent)
	}
	if c.ChartOrientation != Horizontal {
		t.Errorf("orientation = %q", c.ChartOrientation)
	}

	a := AxisConfig{LabelRotation: 120}.normalized()
	if a.LabelRotation != 0 {
		t.Errorf("rotation = %v, want 0", a.LabelRotation)
	}
	a = AxisConfig{LabelRotation: -45}.normalized()
	if a.LabelRotation != -45 {
		t.Errorf("rotation = %v, want -45", a.LabelRotation)
	}
}

func TestParse_MarkdownText(t *testing.T) {
	// 上游的 MD_STR 形式 `` `"..."` `` 只去掉外层包装。
	d, err := Parse("xychart\ntitle `\"Bold **title**\"`\nbar [1]")
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "Bold **title**" {
		t.Errorf("title = %q", d.Title)
	}

	d, err = Parse("xychart\nx-axis [a, b]\nbar `\"Bars\"` [1, 2]")
	if err != nil {
		t.Fatal(err)
	}
	if d.Plots[0].Title != "Bars" {
		t.Errorf("plot title = %q", d.Plots[0].Title)
	}

	if _, err := Parse("xychart\ntitle `\"unterminated"); err == nil {
		t.Error("unterminated markdown string = nil error, want error")
	}
}
