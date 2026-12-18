package info

import (
	"fmt"
	"strings"

	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// 卡片版式常量。上游 infoRenderer.ts 只在一个 100×400 的视口里画版本号
// 文本；本包把它画成居中的圆角卡片，尺寸按实测文字自动撑开。
const (
	cardPadX     = 34.0
	cardPadY     = 26.0
	cardMinW     = 240.0
	cardRadius   = 12.0
	headGap      = 10.0
	detailGap    = 14.0
	titleGap     = 16.0
	headingSize  = 16.0
	versionSize  = 32.0
	detailSize   = 12.0
	accentBarH   = 4.0
	accentBarInX = 22.0
	accentBarGap = 8.0
)

// Render 把 info 图绘制成版本信息卡片。
//
// 输出只使用保守 SVG 子集（render.Doc 的 rect 与 text），可通过
// internal/svgtest 的白名单校验。nil 图返回错误；没有任何可绘制内容时
// 仍会画出卡片，版本号取 DefaultVersion。
func Render(d *Diagram, th render.Theme) (string, error) {
	if d == nil {
		return "", fmt.Errorf("info: nil diagram")
	}
	if th.FontFamily == "" {
		th.FontFamily = text.DefaultFamily
	}
	if th.FontSize <= 0 {
		th.FontSize = 13
	}
	if strings.TrimSpace(th.NodeText) == "" {
		th.NodeText = render.DefaultTheme(th.Dark).NodeText
	}
	fallback := render.DefaultTheme(th.Dark)
	if th.NodeFill == "" {
		th.NodeFill = fallback.NodeFill
	}
	if th.NodeStroke == "" {
		th.NodeStroke = fallback.NodeStroke
	}
	if th.ClusterText == "" {
		th.ClusterText = fallback.ClusterText
	}
	if th.Accent == "" {
		th.Accent = fallback.Accent
	}

	version := strings.TrimSpace(d.Version)
	if version == "" {
		version = DefaultVersion
	}

	heading := "Mermaid"
	versionText := "v" + version
	details := []string(nil)
	if d.ShowInfo {
		details = []string{"Diagram: info", "Renderer: go-mermaid"}
	}

	headingStyle := text.Style{Family: th.FontFamily, Size: headingSize, Bold: true}
	versionStyle := text.Style{Family: th.FontFamily, Size: versionSize, Bold: true}
	detailStyle := text.Style{Family: th.FontFamily, Size: detailSize}
	titleStyle := text.Style{Family: th.FontFamily, Size: th.FontSize * 1.25, Bold: true}

	// 先量出卡片需要的最小宽度与高度。
	contentW := cardMinW - cardPadX*2
	if w := text.Measure(heading, headingStyle); w > contentW {
		contentW = w
	}
	if w := text.Measure(versionText, versionStyle); w > contentW {
		contentW = w
	}
	for _, line := range details {
		if w := text.Measure(line, detailStyle); w > contentW {
			contentW = w
		}
	}
	cardW := contentW + cardPadX*2

	headingH := text.LineHeight(headingStyle)
	versionH := text.LineHeight(versionStyle)
	detailH := 0.0
	if len(details) > 0 {
		detailH = detailGap + text.LineHeight(detailStyle)*float64(len(details))
	}
	cardH := cardPadY*2 + accentBarH + accentBarGap + headingH + headGap + versionH + detailH

	titleText := strings.TrimSpace(d.Title)
	titleH := 0.0
	if titleText != "" {
		titleH = text.LineHeight(titleStyle) + titleGap
	}

	margin := 24.0
	doc := render.NewDoc()
	doc.SetSize(cardW+margin*2, cardH+titleH+margin*2)

	// 标题画在卡片上方（仓库其它图族的惯例）。
	if titleText != "" {
		doc.Text((cardW+margin*2)/2, margin+text.LineHeight(titleStyle)*0.8, titleText, render.TextStyle{
			Family: th.FontFamily, Size: titleStyle.Size, Bold: true,
			Color: th.NodeText, Anchor: "middle",
		}, "")
	}

	cardX := margin
	cardY := margin + titleH
	doc.Rect(cardX, cardY, cardW, cardH, cardRadius, th.NodeFill, th.NodeStroke, 1.5, "")

	// 顶部强调条：用主题 Accent 标出卡片，颜色随深浅主题自动切换。
	accentX := cardX + accentBarInX
	accentW := cardW - accentBarInX*2
	if accentW < 0 {
		accentW = 0
	}
	doc.Rect(accentX, cardY+cardPadY, accentW, accentBarH, accentBarH/2, th.Accent, "", 0, "")

	cx := cardX + cardW/2
	y := cardY + cardPadY + accentBarH + accentBarGap + headingH/2
	doc.Text(cx, baseline(y, headingSize), heading, render.TextStyle{
		Family: th.FontFamily, Size: headingSize, Bold: true,
		Color: th.NodeText, Anchor: "middle",
	}, "")

	y += headingH/2 + headGap + versionH/2
	doc.Text(cx, baseline(y, versionSize), versionText, render.TextStyle{
		Family: th.FontFamily, Size: versionSize, Bold: true,
		Color: th.Accent, Anchor: "middle",
	}, "")

	if len(details) > 0 {
		y += versionH/2 + detailGap + text.LineHeight(detailStyle)/2
		for _, line := range details {
			doc.Text(cx, baseline(y, detailSize), line, render.TextStyle{
				Family: th.FontFamily, Size: detailSize,
				Color: th.ClusterText, Anchor: "middle",
			}, "")
			y += text.LineHeight(detailStyle)
		}
	}

	return doc.String(), nil
}

// baseline 把“文字行中心”换算成 SVG 的基线 y 坐标。
func baseline(centerY, size float64) float64 {
	return centerY + size*0.36
}
