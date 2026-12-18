package gantt

import (
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/xmengnet/go-mermaid/internal/svgtest"

	"github.com/xmengnet/go-mermaid/render"
)

// TestRenderPNG 用 internal/svgtest 的光栅化器把示例图栅格化，
// 以便肉眼查看结果。它仅在设置了 MERMAID_PNG_DIR 时运行。
func TestRenderPNG(t *testing.T) {
	dir := os.Getenv("MERMAID_PNG_DIR")
	if dir == "" {
		t.Skip("set MERMAID_PNG_DIR to write rendered PNGs")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct {
		src  string
		dark bool
	}{
		"gantt": {sample, false},
		"gantt-states": {`gantt
    dateFormat YYYY-MM-DD
    axisFormat %b %d
    excludes weekends
    section Design
    Research      :done, r1, 2014-01-06, 5d
    Spec          :active, s1, after r1, 4d
    section Build
    Implementation:crit, i1, after s1, 10d
    Tests         :t1, after i1, 5d
    section Ship
    Release       :milestone, m1, after t1, 0d
`, false},
		"gantt-dark": {sample, true},
	}
	for name, c := range cases {
		d, err := Parse(c.src)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		th := render.DefaultTheme(c.dark)
		th.Background = "#ffffff"
		if c.dark {
			th.Background = "#161b22"
		}
		svg, err := Render(d, th)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		parsed, err := svgtest.Parse([]byte(svg))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		w, h := svgtest.ImageSize(parsed)
		bg := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
		if c.dark {
			bg = color.NRGBA{R: 0x16, G: 0x1b, B: 0x22, A: 255}
		}
		img := parsed.Image(int(w), int(h), bg)
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		f.Close()
	}
}
