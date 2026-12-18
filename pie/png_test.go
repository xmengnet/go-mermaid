package pie

import (
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/xmengnet/go-mermaid/internal/svgtest"

	"github.com/xmengnet/go-mermaid/render"
)

// TestRenderPNG 用 internal/svgtest 的光栅化器把示例图表
// 栅格化，便于肉眼检查。只有设置了 MERMAID_PNG_DIR 时
// 才运行。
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
		"pie":          {src: "pie title Pets adopted by volunteers\n\"Dogs\" : 386\n\"Cats\" : 85\n\"Rats\" : 15\n"},
		"pie-showdata": {src: "pie showData title Traffic sources\n\"Direct\" : 45\n\"Search\" : 30\n\"Social\" : 20\n\"Other\" : 5\n"},
		"pie-donut": {
			src: "pie title Budget\n\"Rent\" : 40\n\"Food\" : 25\n\"Fun\" : 35\n",
			cfg: Config{DonutHole: 0.5, LegendPosition: "right"},
		},
		"pie-dark": {
			src:  "pie showData title Traffic sources\n\"Direct\" : 45\n\"Search\" : 30\n\"Social\" : 20\n\"Other\" : 5\n",
			dark: true,
		},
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
