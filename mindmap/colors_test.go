package mindmap

import (
	"math"
	"strings"
	"testing"

	"github.com/xmengnet/go-mermaid/render"
)

// contrastOf 返回两个十六进制颜色之间的 WCAG 对比度。
func contrastOf(t *testing.T, a, b string) float64 {
	t.Helper()
	ar, ag, ab, ok := parseHexColor(a)
	if !ok {
		t.Fatalf("parseHexColor(%q) failed", a)
	}
	br, bg, bb, ok := parseHexColor(b)
	if !ok {
		t.Fatalf("parseHexColor(%q) failed", b)
	}
	return contrastRatio(relativeLuminance(ar, ag, ab), relativeLuminance(br, bg, bb))
}

// TestContrastText_AllPaletteColors 固化「深浅主题下文字都可读」：
// 调色板里每种分支色选出的标签色与填充色的对比度都不低于 4.5:1。
func TestContrastText_AllPaletteColors(t *testing.T) {
	for _, dark := range []bool{false, true} {
		th := render.DefaultTheme(dark)
		for _, fill := range th.Palette {
			got := contrastText(fill, th)
			if got != "#1f2328" && got != "#ffffff" && got != "#000000" {
				t.Errorf("dark=%v: contrastText(%s) = %q, want one of the contrast colors", dark, fill, got)
				continue
			}
			if ratio := contrastOf(t, fill, got); ratio < 4.5 {
				t.Errorf("dark=%v: label %s on %s has contrast %.2f, want >= 4.5", dark, got, fill, ratio)
			}
		}
	}
}

func TestContrastText_ExtremesAndFallback(t *testing.T) {
	th := render.DefaultTheme(false)
	if got := contrastText("#ffffff", th); got != "#1f2328" {
		t.Errorf("contrastText(#ffffff) = %q, want dark text", got)
	}
	if got := contrastText("#000000", th); got != "#ffffff" {
		t.Errorf("contrastText(#000000) = %q, want light text", got)
	}
	// 非十六进制颜色回退到主题文字色。
	th.NodeText = "#123456"
	if got := contrastText("tomato", th); got != "#123456" {
		t.Errorf("contrastText(named color) = %q, want theme NodeText", got)
	}
}

func TestShadeColor_DarkensLightThemeAndLightensDarkTheme(t *testing.T) {
	th := render.DefaultTheme(false)
	for _, fill := range th.Palette {
		fr, fg, fb, _ := parseHexColor(fill)
		baseLum := relativeLuminance(fr, fg, fb)

		got := shadeColor(fill, false)
		if got == fill {
			t.Errorf("shadeColor(%s, light) did not change color", fill)
		} else if r, g, b, ok := parseHexColor(got); !ok || relativeLuminance(r, g, b) >= baseLum {
			t.Errorf("light theme should darken %s, got %s", fill, got)
		}

		got = shadeColor(fill, true)
		if got == fill {
			t.Errorf("shadeColor(%s, dark) did not change color", fill)
		} else if r, g, b, ok := parseHexColor(got); !ok || relativeLuminance(r, g, b) <= baseLum {
			t.Errorf("dark theme should lighten %s, got %s", fill, got)
		}
	}
	// 非十六进制颜色原样返回。
	if got := shadeColor("none", false); got != "none" {
		t.Errorf("shadeColor(none) = %q", got)
	}
}

func TestSectionColor(t *testing.T) {
	th := render.DefaultTheme(false)
	if got := sectionColor(RootSection, th); got != "" {
		t.Errorf("root section color = %q, want empty", got)
	}
	for i, c := range th.Palette {
		if got := sectionColor(i, th); got != c {
			t.Errorf("sectionColor(%d) = %q, want %q", i, got, c)
		}
		// 超出调色板长度后取模。
		if got := sectionColor(i+len(th.Palette), th); got != c {
			t.Errorf("sectionColor(%d) = %q, want %q", i+len(th.Palette), got, c)
		}
	}
	if got := sectionColor(3, render.Theme{}); got != "" {
		t.Errorf("empty palette sectionColor = %q, want empty", got)
	}
}

func TestEdgeStrokeAndWidth(t *testing.T) {
	th := render.DefaultTheme(false)
	child := &Node{Section: 1}
	if got, want := edgeStroke(child, th), shadeColor(th.Palette[1], false); got != want {
		t.Errorf("edgeStroke = %q, want %q", got, want)
	}
	if got := edgeStroke(&Node{Section: RootSection}, th); got != th.LineStroke {
		t.Errorf("root edge stroke = %q, want theme LineStroke", got)
	}
	if w1, w5, w9 := edgeWidth(1), edgeWidth(5), edgeWidth(9); !(w1 > w5 && w5 >= 1.5 && w9 == 1.5) {
		t.Errorf("edge widths taper wrong: %v, %v, %v", w1, w5, w9)
	}
}

func TestParseHexColor(t *testing.T) {
	cases := []struct {
		in      string
		r, g, b int
		ok      bool
	}{
		{"#fff", 255, 255, 255, true},
		{"#4e79a7", 0x4e, 0x79, 0xa7, true},
		{"#a1B2c3", 0xa1, 0xb2, 0xc3, true},
		{"#12345678", 0x12, 0x34, 0x56, true},
		{"#ggg", 0, 0, 0, false},
		{"red", 0, 0, 0, false},
		{"#12", 0, 0, 0, false},
		{"", 0, 0, 0, false},
	}
	for _, tc := range cases {
		r, g, b, ok := parseHexColor(tc.in)
		if ok != tc.ok || (ok && (r != tc.r || g != tc.g || b != tc.b)) {
			t.Errorf("parseHexColor(%q) = (%d,%d,%d,%v), want (%d,%d,%d,%v)",
				tc.in, r, g, b, ok, tc.r, tc.g, tc.b, tc.ok)
		}
	}
}

func TestRelativeLuminanceKnownValues(t *testing.T) {
	if got := relativeLuminance(0, 0, 0); got != 0 {
		t.Errorf("black luminance = %v, want 0", got)
	}
	if got := relativeLuminance(255, 255, 255); math.Abs(got-1) > 1e-9 {
		t.Errorf("white luminance = %v, want 1", got)
	}
}

// TestRender_LabelFillsAreContrasting 检查渲染结果里的标签颜色都来自
// 主题文字色或两个对比色之一。
func TestRender_LabelFillsAreContrasting(t *testing.T) {
	src := `mindmap
root
  a[A]
  b[B]
  c[C]
  d(D)
  e((E))
  f{{F}}
  g)G(
  h))H((
`
	for _, dark := range []bool{false, true} {
		th := render.DefaultTheme(dark)
		d := mustParse(t, src)
		svg := mustRender(t, d, th)
		// 节点标签都在 <text ... class="mindmap-label"> 中。
		parts := strings.Split(svg, `class="mindmap-label"`)
		if len(parts) < len(d.Nodes)+1 {
			t.Fatalf("dark=%v: expected a label text per node, got %d splits", dark, len(parts)-1)
		}
		for _, part := range parts[:len(parts)-1] {
			idx := strings.LastIndex(part, `fill="`)
			if idx < 0 {
				t.Fatalf("dark=%v: label text without fill: %q", dark, part)
			}
			rest := part[idx+len(`fill="`):]
			end := strings.IndexByte(rest, '"')
			fill := rest[:end]
			if fill != "#ffffff" && fill != "#1f2328" && fill != "#000000" && fill != th.NodeText {
				t.Errorf("dark=%v: unexpected label fill %q", dark, fill)
			}
		}
	}
}
