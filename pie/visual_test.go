package pie

import (
	"os"
	"testing"

	"github.com/xmengnet/go-mermaid/internal/svgtest"

	"github.com/xmengnet/go-mermaid/render"
)

func TestVisualPie(t *testing.T) {
	src := `pie showData
    title 浏览器份额
    "Chrome" : 62
    "Safari" : 20
    "Edge" : 8
    "Firefox" : 5
    "其他" : 5
`
	d, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	svg, err := Render(d, render.DefaultTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("ParseSVG: %v", err)
	}
	os.MkdirAll("/tmp/go-mermaid", 0o755)
	os.WriteFile("/tmp/go-mermaid/pie.svg", []byte(svg), 0o644)
}
