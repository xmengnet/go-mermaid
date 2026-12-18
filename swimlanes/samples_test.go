package swimlanes

import (
	"os"
	"testing"

	"github.com/xmengnet/go-mermaid/render"
)

// TestExampleFile 保证随仓库发布的 examples/swimlanes.mmd 始终可解析、可渲染。
func TestExampleFile(t *testing.T) {
	src, err := os.ReadFile("../examples/swimlanes.mmd")
	if err != nil {
		t.Fatalf("读取示例：%v", err)
	}
	d, err := Parse(string(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(d.Lanes) < 2 {
		t.Fatalf("示例应有至少两条泳道，得到 %d", len(d.Lanes))
	}
	if d.Title == "" {
		t.Fatal("示例的 front-matter 标题没有解析出来")
	}
	svg := mustRender(t, d, render.DefaultTheme(false))
	assertLanesHoldNodes(t, d)
	assertInsideViewBox(t, svg, d)
}
