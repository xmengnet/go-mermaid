package timeline_test

import (
	"strings"
	"testing"

	mermaid "github.com/xmengnet/go-mermaid"
	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/timeline"
)

// TestPlainTextContainsTimelineLabels 通过根包的 PlainText 验证渲染结果里
// 的可见文字：标题、section、period 与（<br/> 拆分后的）event 文本都能
// 被「复制文字」拿到。
func TestPlainTextContainsTimelineLabels(t *testing.T) {
	src := `timeline
        title Release Plan
        section Build Phase
            Jan : Kickoff : Design<br/>Review
            Feb : Prototype
        section Ship Phase
            Mar : Launch : Metrics : Retro
`
	d, err := timeline.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	svg, err := timeline.Render(d, render.DefaultTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	got := mermaid.PlainText(svg)

	for _, want := range []string{
		"Release Plan",
		"Build Phase", "Ship Phase",
		"Jan", "Feb", "Mar",
		"Kickoff", "Design", "Review", "Prototype",
		"Launch", "Metrics", "Retro",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("PlainText missing %q:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{"<br", "data-", "timeline-"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("PlainText should not contain markup %q:\n%s", unwanted, got)
		}
	}

	// 绘制顺序：section 色带先画，然后 period 卡片，再事件卡片。
	if a, b := strings.Index(got, "Build Phase"), strings.Index(got, "Ship Phase"); a < 0 || b < 0 || a > b {
		t.Errorf("section texts not in declaration order:\n%s", got)
	}
	if a, b := strings.Index(got, "Jan"), strings.Index(got, "Mar"); a < 0 || b < 0 || a > b {
		t.Errorf("period texts not in declaration order:\n%s", got)
	}

	// 深色主题包含相同文字。
	svgDark, err := timeline.Render(d, render.DefaultTheme(true))
	if err != nil {
		t.Fatal(err)
	}
	gotDark := mermaid.PlainText(svgDark)
	if gotDark != got {
		t.Errorf("dark theme PlainText differs from light:\n--- light ---\n%s\n--- dark ---\n%s", got, gotDark)
	}
}
