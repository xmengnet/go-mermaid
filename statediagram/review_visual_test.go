package statediagram

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/xmengnet/go-mermaid/render"
)

// reviewCases 是视觉审查要渲染、同时审计要检查的那些图。
var reviewCases = []struct {
	name string
	src  string
}{
	{
		name: "basic",
		src: `stateDiagram-v2
    [*] --> Idle
    Idle --> Running : 启动
    Running --> Idle : 停止
    Running --> [*]
`,
	},
	{
		name: "composite-note",
		src: `stateDiagram-v2
    [*] --> Active
    state Active {
        [*] --> Waiting
        Waiting --> Processing : 收到任务
        Processing --> Waiting : 完成
    }
    Active --> Closed : 关闭流程
    note right of Active : 这是一个复合状态的说明文字
    Closed --> [*]
`,
	},
	{
		name: "choice-long-labels",
		src: `stateDiagram-v2
    state 是否已经完成校验 <<choice>>
    [*] --> 是否已经完成校验
    是否已经完成校验 --> 已经通过 : 校验成功并且所有字段都合法
    是否已经完成校验 --> 未通过 : 校验失败需要提示用户重新填写
    已经通过 --> [*]
    未通过 --> [*]
`,
	},
	{
		name: "fork-join",
		src: `stateDiagram-v2
    state fork_state <<fork>>
    [*] --> fork_state
    fork_state --> 处理中
    fork_state --> 等待中
    处理中 --> 合并
    等待中 --> 合并
    state 合并 <<join>>
    合并 --> [*]
`,
	},
}

// TestReviewVisual 把审查语料（浅色 + 深色）渲染到
// /tmp/go-mermaid 供 PNG 目测。
func TestReviewVisual(t *testing.T) {
	dir := "/tmp/go-mermaid"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range reviewCases {
		for _, dark := range []bool{false, true} {
			suffix := "light"
			if dark {
				suffix = "dark"
			}
			d, err := Parse(tc.src)
			if err != nil {
				t.Fatalf("%s: parse: %v", tc.name, err)
			}
			svg, err := Render(d, render.DefaultTheme(dark))
			if err != nil {
				t.Fatalf("%s: render: %v", tc.name, err)
			}
			path := filepath.Join(dir, fmt.Sprintf("review-state-%s-%s.svg", tc.name, suffix))
			if err := os.WriteFile(path, []byte(svg), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
}
