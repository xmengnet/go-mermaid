package xychart

import (
	"image"
	"image/png"
	"io"
	"os"
	"testing"

	"github.com/xmengnet/go-mermaid/internal/svgtest"
	"github.com/xmengnet/go-mermaid/render"
)

// pngEncode 把光栅化结果写成 PNG。
func pngEncode(w io.Writer, img image.Image) error { return png.Encode(w, img) }

// TestVisualXY 把示例图渲染成 SVG/PNG 落到 /tmp/go-mermaid，便于肉眼核对
// 布局与配色。它同时校验输出只使用保守 SVG 子集。
func TestVisualXY(t *testing.T) {
	src := `xychart-beta
    title "Quarterly revenue"
    x-axis "Quarter" [Q1, Q2, Q3, Q4]
    y-axis "Revenue (k USD)" 0 --> 120
    bar "Revenue" [42, 68, 91, 112]
    line "Target" [40, 60, 80, 100]`
	d, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll("/tmp/go-mermaid", 0o755); err != nil {
		t.Fatal(err)
	}
	for _, dark := range []bool{false, true} {
		svg, err := Render(d, render.DefaultTheme(dark))
		if err != nil {
			t.Fatal(err)
		}
		doc, err := svgtest.Parse([]byte(svg))
		if err != nil {
			t.Fatalf("svgtest.Parse: %v", err)
		}
		name := "xychart"
		if dark {
			name += "-dark"
		}
		if err := os.WriteFile("/tmp/go-mermaid/"+name+".svg", []byte(svg), 0o644); err != nil {
			t.Fatal(err)
		}
		w, h := svgtest.ImageSize(doc)
		img := doc.Image(int(w), int(h), nil)
		f, err := os.Create("/tmp/go-mermaid/" + name + ".png")
		if err != nil {
			t.Fatal(err)
		}
		if err := pngEncode(f, img); err != nil {
			f.Close()
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
