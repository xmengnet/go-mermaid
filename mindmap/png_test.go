package mindmap

import (
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/xmengnet/go-mermaid/internal/svgtest"
	"github.com/xmengnet/go-mermaid/render"
)

// TestRenderPNG 用 internal/svgtest 的光栅化器把几张代表图写成 PNG 与 SVG，
// 便于肉眼检查布局与配色。只有设置了 MERMAID_PNG_DIR 时才运行。
func TestRenderPNG(t *testing.T) {
	dir := os.Getenv("MERMAID_PNG_DIR")
	if dir == "" {
		t.Skip("set MERMAID_PNG_DIR to write rendered PNGs")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	const shapes = `mindmap
  root((Shapes))
    plain text
    rect[Square]
    rounded(Rounded)
    circle((Circle))
    bang))Bang((
    cloud)Cloud(
    hex{{Hexagon}}
`
	cases := map[string]struct {
		src  string
		dark bool
	}{
		"mindmap":        {src: docSample},
		"mindmap-dark":   {src: docSample, dark: true},
		"mindmap-shapes": {src: shapes},
		"mindmap-title":  {src: "---\ntitle: Mindmap of the Year\n---\n" + docSample},
	}

	for name, c := range cases {
		d, err := Parse(c.src)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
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
		if err := os.WriteFile(filepath.Join(dir, name+".svg"), []byte(svg), 0o644); err != nil {
			t.Error(err)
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
