package gantt

import (
	"os"
	"testing"

	"github.com/xmengnet/go-mermaid/internal/svgtest"

	"github.com/xmengnet/go-mermaid/render"
)

func TestVisualGantt(t *testing.T) {
	src := `gantt
    title 项目排期
    dateFormat YYYY-MM-DD
    axisFormat %m-%d
    section 设计
    需求调研 :a1, 2026-12-01, 5d
    原型设计 :a2, after a1, 4d
    section 开发
    内核开发 :crit, a3, 2026-12-10, 10d
    联调测试 :a4, after a3, 3d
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
	os.WriteFile("/tmp/go-mermaid/gantt.svg", []byte(svg), 0o644)
}
