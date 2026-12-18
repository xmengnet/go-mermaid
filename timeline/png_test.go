package timeline

import (
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/xmengnet/go-mermaid/internal/svgtest"
	"github.com/xmengnet/go-mermaid/render"
)

// TestRenderPNG 用 internal/svgtest 的光栅化器把示例时间轴栅格化，
// 便于肉眼检查布局与配色。只有设置了 MERMAID_PNG_DIR 时才运行。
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
		cfg  Config
	}{
		"timeline-basic":          {src: docsBasic},
		"timeline-sections":       {src: docsSections},
		"timeline-br":             {src: docsBrEvents},
		"timeline-dark":           {src: docsBrEvents, dark: true},
		"timeline-multicolor-off": {src: docsBasic, cfg: Config{DisableMulticolor: true}},
		"timeline-padding":        {src: docsSections, cfg: Config{Padding: 24}},
	}
	for name, c := range cases {
		d, err := Parse(c.src)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		d.Config = c.cfg
		th := render.DefaultTheme(c.dark)
		th.Background = "#ffffff"
		bg := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
		if c.dark {
			th.Background = "#161b22"
			bg = color.NRGBA{R: 0x16, G: 0x1b, B: 0x22, A: 255}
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
