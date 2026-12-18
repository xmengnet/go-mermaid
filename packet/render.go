package packet

import (
	"fmt"
	"strings"

	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// 字号沿用上游 packet/styles.ts 的默认值。
const (
	labelFontSize = 12.0
	bitFontSize   = 10.0
	titleFontSize = 14.0
	// showBitsPadding 是上游 PacketDB.getConfig 在显示位号时额外加到
	// paddingY 上的留白（10px），给块上方的位号腾出空间。
	showBitsPadding = 10.0
)

// Render 把 packet 图绘制成位域网格 SVG。
//
// 输出只使用 render.Doc 的 rect / text / group，可通过 internal/svgtest
// 的白名单校验。nil 图返回错误；没有任何字段也没有标题时返回
// render.EmptySVG()。颜色取 render.Theme 的 NodeFill / NodeStroke /
// NodeText / LineText，因此深浅主题下都保持可读。
func Render(d *Diagram, th render.Theme) (string, error) {
	if d == nil {
		return "", fmt.Errorf("packet: nil diagram")
	}
	if th.FontFamily == "" {
		th.FontFamily = text.DefaultFamily
	}
	if th.FontSize <= 0 {
		th.FontSize = 13
	}
	fallback := render.DefaultTheme(th.Dark)
	if th.NodeFill == "" {
		th.NodeFill = fallback.NodeFill
	}
	if th.NodeStroke == "" {
		th.NodeStroke = fallback.NodeStroke
	}
	if th.NodeText == "" {
		th.NodeText = fallback.NodeText
	}
	if th.LineText == "" {
		th.LineText = fallback.LineText
	}

	cfg := d.Config.normalized()
	title := strings.TrimSpace(d.Title)
	if len(d.Words) == 0 && title == "" {
		return render.EmptySVG(), nil
	}

	showBits := !cfg.HideBits
	paddingY := cfg.PaddingY
	if showBits {
		paddingY += showBitsPadding
	}
	totalRowHeight := cfg.RowHeight + paddingY
	svgWidth := cfg.BitWidth*float64(cfg.BitsPerRow) + 2
	svgHeight := totalRowHeight*float64(len(d.Words)+1) - cfg.RowHeight
	if title != "" {
		svgHeight = totalRowHeight * float64(len(d.Words)+1)
	}

	titleStyle := text.Style{Family: th.FontFamily, Size: titleFontSize, Bold: true}

	doc := render.NewDoc()
	minX, minY, maxX, maxY := 0.0, 0.0, svgWidth, svgHeight

	descending := cfg.BitOrder == "descending"
	for rowIdx, word := range d.Words {
		wordY := float64(rowIdx)*totalRowHeight + paddingY
		rowIdx := rowIdx
		word := word
		doc.Group(fmt.Sprintf(`class="packetWord" data-row="%d"`, rowIdx), func() {
			for _, block := range word {
				bits := block.End - block.Start + 1
				if bits <= 0 {
					continue
				}
				firstColumn := block.Start % cfg.BitsPerRow
				column := firstColumn
				if descending {
					column = cfg.BitsPerRow - firstColumn - bits
				}
				blockX := float64(column)*cfg.BitWidth + 1
				width := float64(bits)*cfg.BitWidth - cfg.PaddingX
				if width < 2 {
					width = 2
				}
				extra := fmt.Sprintf(`class="packetBlock" data-start="%d" data-end="%d"`, block.Start, block.End)
				doc.Rect(blockX, wordY, width, cfg.RowHeight, 0, th.NodeFill, th.NodeStroke, 1, extra)

				// 标签居中在块内；放不下就折行或缩小字号，最后才截断。
				lines, size := fitLabel(block.Label, width-4, cfg.RowHeight-2, th.FontFamily, labelFontSize)
				if len(lines) > 0 {
					cx := blockX + width/2
					cy := wordY + cfg.RowHeight/2
					st := render.TextStyle{
						Family: th.FontFamily, Size: size,
						Color: th.NodeText, Anchor: "middle",
					}
					doc.TextLines(cx, cy, lines, st, `class="packetLabel"`)
				}

				if !showBits {
					continue
				}
				leading, trailing := block.Start, block.End
				if descending {
					leading, trailing = block.End, block.Start
				}
				bitNumberY := wordY - 2
				single := bits == 1
				startX := blockX
				anchor := "start"
				if single {
					startX = blockX + width/2
					anchor = "middle"
				}
				doc.Text(startX, bitNumberY, fmt.Sprintf("%d", leading), render.TextStyle{
					Family: th.FontFamily, Size: bitFontSize,
					Color: th.LineText, Anchor: anchor,
				}, `class="packetByte start"`)
				if !single {
					doc.Text(blockX+width, bitNumberY, fmt.Sprintf("%d", trailing), render.TextStyle{
						Family: th.FontFamily, Size: bitFontSize,
						Color: th.LineText, Anchor: "end",
					}, `class="packetByte end"`)
				}
			}
		})
	}

	if title != "" {
		titleY := svgHeight - totalRowHeight/2
		doc.Text(svgWidth/2, titleY+titleFontSize*0.36, title, render.TextStyle{
			Family: th.FontFamily, Size: titleFontSize, Bold: true,
			Color: th.NodeText, Anchor: "middle",
		}, `class="packetTitle"`)
		// 标题比网格宽时把 viewBox 向两侧撑开，避免文字被裁掉。
		tw := text.Measure(title, titleStyle)
		if left := svgWidth/2 - tw/2 - 2; left < minX {
			minX = left
		}
		if right := svgWidth/2 + tw/2 + 2; right > maxX {
			maxX = right
		}
	}

	doc.MinX, doc.MinY = minX, minY
	doc.SetSize(maxX-minX, maxY-minY)
	return doc.String(), nil
}

// fitLabel 把标签放进 maxW×maxH 的区域：先尝试从 baseSize 开始缩小字号
// 并折行，直到所有行宽度与整体行高都放得下；最小字号仍放不下时截断到
// 可显示的最大行数，并在末行加省略号。
func fitLabel(label string, maxW, maxH float64, family string, baseSize float64) ([]string, float64) {
	if strings.TrimSpace(label) == "" {
		return nil, baseSize
	}
	if maxW < 1 {
		maxW = 1
	}
	if maxH < 1 {
		maxH = 1
	}
	for size := baseSize; size >= 7; size -= 0.5 {
		st := text.Style{Family: family, Size: size}
		lines := text.Wrap(label, st, maxW)
		if widestLine(lines, st) <= maxW+0.01 && float64(len(lines))*text.LineHeight(st) <= maxH+0.01 {
			return lines, size
		}
	}
	const minSize = 7.0
	st := text.Style{Family: family, Size: minSize}
	lines := text.Wrap(label, st, maxW)
	lh := text.LineHeight(st)
	maxLines := int(maxH / lh)
	if maxLines < 1 {
		maxLines = 1
	}
	if len(lines) > maxLines {
		lines = lines[:maxLines]
	}
	if len(lines) > 0 {
		last := []rune(lines[len(lines)-1])
		const ellipsis = "…"
		for len(last) > 0 && text.Measure(string(last)+ellipsis, st) > maxW {
			last = last[:len(last)-1]
		}
		lines[len(lines)-1] = string(last) + ellipsis
	}
	return lines, minSize
}

// widestLine 返回折行结果里最宽一行的像素宽度。
func widestLine(lines []string, st text.Style) float64 {
	w := 0.0
	for _, line := range lines {
		if lw := text.Measure(line, st); lw > w {
			w = lw
		}
	}
	return w
}
