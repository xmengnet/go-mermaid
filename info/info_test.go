package info

import (
	"encoding/xml"
	"errors"
	"io"
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/xmengnet/go-mermaid/internal/svgtest"
	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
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
	if !strings.HasPrefix(err.Error(), "info: line ") {
		t.Errorf("Parse(%q) error = %q, want prefix %q", src, err.Error(), "info: line ")
	}
	return pe
}

func TestParse_HeaderAndShowInfo(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want bool
	}{
		{"bare", "info\n", false},
		{"leading blank lines", "\n\n  info  \n", false},
		{"inline showInfo", "info showInfo\n", true},
		{"showInfo next line", "info\nshowInfo\n", true},
		{"showInfo after blank", "info\n\n  showInfo  \n", true},
		{"case insensitive", "INFO\nSHOWINFO\n", true},
		{"trailing comment", "info showInfo %% a comment\n", true},
		{"crlf", "info showInfo\r\n", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := mustParse(t, c.src)
			if d.ShowInfo != c.want {
				t.Errorf("ShowInfo = %v, want %v", d.ShowInfo, c.want)
			}
			if d.Version != DefaultVersion {
				t.Errorf("Version = %q, want %q", d.Version, DefaultVersion)
			}
		})
	}
}

func TestParse_TitleAndAccessibility(t *testing.T) {
	d := mustParse(t, "info\n title Version card\n accTitle: Mermaid version\n accDescr: Shows the Mermaid version\n")
	if d.Title != "Version card" || d.AccTitle != "Mermaid version" || d.AccDescr != "Shows the Mermaid version" {
		t.Fatalf("got %+v", d)
	}

	d = mustParse(t, "info showInfo\ntitle Front title\naccDescr {\n  first line\n  second line\n}\n")
	if d.Title != "Front title" {
		t.Errorf("Title = %q", d.Title)
	}
	if d.AccDescr != "first line\nsecond line" {
		t.Errorf("AccDescr = %q", d.AccDescr)
	}
}

func TestParse_Frontmatter(t *testing.T) {
	src := "---\ntitle: From frontmatter\n---\ninfo showInfo\n"
	d := mustParse(t, src)
	if d.Title != "From frontmatter" {
		t.Errorf("Title = %q, want frontmatter title", d.Title)
	}
	if !d.ShowInfo {
		t.Error("ShowInfo not set after frontmatter")
	}

	src = "---\ntitle: From frontmatter\n---\ninfo\ntitle Body title\n"
	d = mustParse(t, src)
	if d.Title != "Body title" {
		t.Errorf("Title = %q, want body title to win", d.Title)
	}
}

func TestParse_CommentsAndDirectives(t *testing.T) {
	src := "%%{init: {'theme': 'dark'}}%%\n%% leading comment\n\ninfo showInfo %% trailing\n%% another comment\ntitle Demo %% trailing comment\n"
	d := mustParse(t, src)
	if !d.ShowInfo {
		t.Error("ShowInfo not set")
	}
	if d.Title != "Demo" {
		t.Errorf("Title = %q, want %q", d.Title, "Demo")
	}
}

func TestParse_ErrorsWithLineNumbers(t *testing.T) {
	cases := []struct {
		name string
		src  string
		line int
	}{
		{"empty", "", 1},
		{"only comments", "%% nothing here\n", 1},
		{"wrong header", "pie\n", 1},
		{"unsupported token", "info unsupported\n", 1},
		{"trailing after showInfo", "info showInfo extra\n", 1},
		{"unknown statement on line 3", "info\n\nbogus line\n", 3},
		{"showInfo after metadata", "info\ntitle T\nshowInfo\n", 3},
		{"missing colon", "info\naccTitle nope\n", 2},
		{"unterminated accDescr", "info\naccDescr {\n  text without end\n", 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			pe := mustParseError(t, c.src)
			if pe.Line != c.line {
				t.Errorf("line = %d, want %d (err: %v)", pe.Line, c.line, pe)
			}
		})
	}
}

func TestParse_DoesNotPanic(t *testing.T) {
	for _, src := range []string{"", "\x00", "info\naccDescr {\r\n", "info\naccTitle", "info\x00showInfo"} {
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

// --- 测试用 SVG 解析与几何检查 ---

type svgTextEl struct {
	x, y, size      float64
	anchor, content string
	family          string
	bold            bool
}

type svgRectEl struct {
	x, y, w, h float64
	fill       string
}

type svgInfo struct {
	minX, minY, w, h float64
	texts            []svgTextEl
	rects            []svgRectEl
}

func num(t *testing.T, s string) float64 {
	t.Helper()
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		t.Fatalf("parse number %q: %v", s, err)
	}
	return v
}

func inspectSVG(t *testing.T, svg string) *svgInfo {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(svg))
	info := &svgInfo{}
	cur := -1
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("decode SVG: %v\n%s", err, svg)
		}
		switch e := tok.(type) {
		case xml.StartElement:
			attrs := make(map[string]string, len(e.Attr))
			for _, a := range e.Attr {
				attrs[a.Name.Local] = a.Value
			}
			switch e.Name.Local {
			case "svg":
				f := strings.Fields(attrs["viewBox"])
				if len(f) != 4 {
					t.Fatalf("viewBox = %q", attrs["viewBox"])
				}
				info.minX, info.minY = num(t, f[0]), num(t, f[1])
				info.w, info.h = num(t, f[2]), num(t, f[3])
			case "rect":
				info.rects = append(info.rects, svgRectEl{
					x: num(t, attrs["x"]), y: num(t, attrs["y"]),
					w: num(t, attrs["width"]), h: num(t, attrs["height"]),
					fill: attrs["fill"],
				})
			case "text":
				info.texts = append(info.texts, svgTextEl{
					x: num(t, attrs["x"]), y: num(t, attrs["y"]),
					size: num(t, attrs["font-size"]), anchor: attrs["text-anchor"],
					family: attrs["font-family"], bold: attrs["font-weight"] != "" && attrs["font-weight"] != "normal",
				})
				cur = len(info.texts) - 1
			}
		case xml.CharData:
			if cur >= 0 {
				info.texts[cur].content += string(e)
			}
		case xml.EndElement:
			if e.Name.Local == "text" {
				cur = -1
			}
		}
	}
	return info
}

func checkInside(t *testing.T, info *svgInfo) {
	t.Helper()
	const tol = 1.0
	right, bottom := info.minX+info.w, info.minY+info.h
	for _, r := range info.rects {
		if r.x < info.minX-tol || r.x+r.w > right+tol || r.y < info.minY-tol || r.y+r.h > bottom+tol {
			t.Errorf("rect (%.1f,%.1f %.1fx%.1f) outside viewBox [%.1f..%.1f]x[%.1f..%.1f]",
				r.x, r.y, r.w, r.h, info.minX, right, info.minY, bottom)
		}
	}
	for _, tx := range info.texts {
		st := text.Style{Family: tx.family, Size: tx.size, Bold: tx.bold}
		w := text.Measure(tx.content, st)
		left, r := tx.x-w/2, tx.x+w/2
		switch tx.anchor {
		case "start":
			left, r = tx.x, tx.x+w
		case "end":
			left, r = tx.x-w, tx.x
		}
		top, bot := tx.y-tx.size*0.8, tx.y+tx.size*0.3
		if left < info.minX-tol || r > right+tol || top < info.minY-tol || bot > bottom+tol {
			t.Errorf("text %q at (%.1f,%.1f) bounds [%.1f..%.1f]x[%.1f..%.1f] outside viewBox [%.1f..%.1f]x[%.1f..%.1f]",
				tx.content, tx.x, tx.y, left, r, top, bot, info.minX, right, info.minY, bottom)
		}
	}
}

func mustRender(t *testing.T, d *Diagram, th render.Theme) (string, *svgInfo) {
	t.Helper()
	svg, err := Render(d, th)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("svgtest.Parse: %v\n%s", err, svg)
	}
	info := inspectSVG(t, svg)
	checkInside(t, info)
	return svg, info
}

func hasText(info *svgInfo, want string) bool {
	for _, tx := range info.texts {
		if strings.Contains(tx.content, want) {
			return true
		}
	}
	return false
}

func TestRender_Card(t *testing.T) {
	for _, dark := range []bool{false, true} {
		d := mustParse(t, "info\n")
		svg, info := mustRender(t, d, render.DefaultTheme(dark))
		if !hasText(info, "Mermaid") {
			t.Errorf("dark=%v: heading missing in %s", dark, svg)
		}
		if !hasText(info, "v"+DefaultVersion) {
			t.Errorf("dark=%v: version missing in %s", dark, svg)
		}
		if len(info.rects) == 0 {
			t.Errorf("dark=%v: expected card rect", dark)
		}
	}
}

func TestRender_TitleAndShowInfo(t *testing.T) {
	d := mustParse(t, "info showInfo\ntitle Mermaid build info\n")
	svg, info := mustRender(t, d, render.DefaultTheme(false))
	for _, want := range []string{"Mermaid build info", "Mermaid", "v" + DefaultVersion, "Diagram: info", "Renderer: go-mermaid"} {
		if !hasText(info, want) {
			t.Errorf("SVG is missing %q:\n%s", want, svg)
		}
	}
}

func TestRender_VersionOverride(t *testing.T) {
	d := mustParse(t, "info\n")
	d.Version = "99.1.0-custom"
	_, info := mustRender(t, d, render.DefaultTheme(true))
	if !hasText(info, "v99.1.0-custom") {
		t.Errorf("custom version missing")
	}
	if hasText(info, "v"+DefaultVersion) {
		t.Errorf("default version should be replaced")
	}
}

func TestRender_UsesThemeColors(t *testing.T) {
	d := mustParse(t, "info\n")
	th := render.DefaultTheme(true)
	th.Accent = "#123456"
	th.NodeFill = "#abcdef"
	th.NodeStroke = "#654321"
	th.NodeText = "#fedcba"
	svg, _ := mustRender(t, d, th)
	for _, want := range []string{`fill="#123456"`, `fill="#abcdef"`, `stroke="#654321"`, `fill="#fedcba"`} {
		if !strings.Contains(svg, want) {
			t.Errorf("SVG is missing theme color %s:\n%s", want, svg)
		}
	}
}

func TestRender_NilDiagram(t *testing.T) {
	if _, err := Render(nil, render.DefaultTheme(false)); err == nil {
		t.Fatal("expected an error for nil diagram")
	}
}

func TestRender_NoUnsafeMarkup(t *testing.T) {
	d := mustParse(t, "info showInfo\ntitle a <script>alert(1)</script> title\n")
	svg, _ := mustRender(t, d, render.DefaultTheme(false))
	lower := strings.ToLower(svg)
	for _, bad := range []string{"<script", "foreignobject", "<style", "<filter", "<marker", "<clippath", "<use"} {
		if strings.Contains(lower, bad) {
			t.Errorf("SVG contains forbidden markup %q", bad)
		}
	}
	// 标签文本必须被转义。
	if !strings.Contains(svg, "&lt;script&gt;") {
		t.Errorf("title text should be XML-escaped:\n%s", svg)
	}
}

func TestRender_TextGeometrySane(t *testing.T) {
	// 大号版本号应该比标题字号大，且两者都在卡片内部。
	d := mustParse(t, "info\n")
	_, info := mustRender(t, d, render.DefaultTheme(false))
	var versionSize, headingSize float64
	for _, tx := range info.texts {
		if strings.HasPrefix(tx.content, "v") {
			versionSize = math.Max(versionSize, tx.size)
		}
		if tx.content == "Mermaid" {
			headingSize = tx.size
		}
	}
	if versionSize <= headingSize || versionSize <= 0 {
		t.Errorf("version size = %v, heading size = %v; want version larger", versionSize, headingSize)
	}
}
