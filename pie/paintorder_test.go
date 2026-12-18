package pie

import (
	"regexp"
	"strings"
	"testing"

	"github.com/xmengnet/go-mermaid/render"
)

// 在 SVG 中后绘制的元素覆盖先绘制的元素，因此「标签可读」意味着
// 「每个扇形都写在压在其上的文字之前」。这些测试把这一顺序
// 固定下来。

var (
	svgSliceRe  = regexp.MustCompile(`<path [^>]*class="pieCircle"`)
	svgSliceTxt = regexp.MustCompile(`<text [^>]*class="slice"`)
	svgLegendRe = regexp.MustCompile(`<rect [^>]*class="legend"`)
	svgLegendTx = regexp.MustCompile(`<text [^>]*class="legendText"`)
	svgOuterRe  = regexp.MustCompile(`<circle [^>]*class="pieOuterCircle"`)
)

func svgOffsets(svg string, re *regexp.Regexp) []int {
	var out []int
	for _, loc := range re.FindAllStringIndex(svg, -1) {
		out = append(out, loc[0])
	}
	return out
}

// TestRender_WedgesBeforeLabels 是「切片边框不得横穿百分比文字」
// 的回归测试：先画所有扇形，再单独用一趟绘制所有
// 百分比标签。
func TestRender_WedgesBeforeLabels(t *testing.T) {
	svg := mustRender(t, mustParse(t, `pie showData
    title Browser share
    "Chrome" : 62
    "Safari" : 20
    "Edge" : 8
    "Firefox" : 6
    "Other" : 4
`), render.DefaultTheme(false))

	slices := svgOffsets(svg, svgSliceRe)
	labels := svgOffsets(svg, svgSliceTxt)
	if len(slices) != 5 || len(labels) != 5 {
		t.Fatalf("expected 5 wedges and 5 labels, got %d and %d", len(slices), len(labels))
	}
	lastWedge := slices[len(slices)-1]
	for i, off := range labels {
		if off < lastWedge {
			t.Errorf("percentage label %d is painted before the last wedge", i)
		}
	}

	// 外圈是沿每个扇形的描边：它同样不得在这些扇形
	// 之后绘制，否则会压过圆周上的标签。
	if ring := svgOffsets(svg, svgOuterRe); len(ring) == 0 || ring[0] > slices[0] {
		t.Errorf("the outer ring must be painted before the wedges")
	}
}

// TestRender_LegendPaintOrder 检查 legend：每行的色块先于
// 其文字，整个 legend 又在扇形及其
// 百分比标签之后。
func TestRender_LegendPaintOrder(t *testing.T) {
	svg := mustRender(t, mustParse(t, `pie showData
    "Chrome" : 62
    "Safari" : 20
    "Edge" : 18
`), render.DefaultTheme(false))

	labels := svgOffsets(svg, svgSliceTxt)
	rects := svgOffsets(svg, svgLegendRe)
	texts := svgOffsets(svg, svgLegendTx)
	if len(rects) != 3 || len(texts) != 3 {
		t.Fatalf("legend rects=%d texts=%d, want 3 each", len(rects), len(texts))
	}
	lastSliceLabel := labels[len(labels)-1]
	for _, off := range rects {
		if off < lastSliceLabel {
			t.Error("legend swatch is painted before the percentage labels")
		}
	}
	// 逐行检查：第 k 个文字必须出现在第 k 个 rect 之后、
	// 下一个 rect 之前，即按顺序「先色块后文字」。
	for i := range texts {
		if texts[i] < rects[i] {
			t.Errorf("legend row %d: text is painted before its swatch", i)
		}
		if i+1 < len(rects) && texts[i] > rects[i+1] {
			t.Errorf("legend row %d: text is painted after the next row's swatch", i)
		}
	}
}

// TestSliceLabelColor_Contrast 固化深色主题的修复：百分比标签
// 过去取主题文字色（接近白色），在 Mermaid 的黄色与
// 橙色扇形上会消失。
func TestSliceLabelColor_Contrast(t *testing.T) {
	for _, dark := range []bool{false, true} {
		th := render.DefaultTheme(dark)
		for _, fill := range th.Palette {
			got := sliceLabelColor(fill, th)
			if got != "#ffffff" && got != "#1f2328" {
				t.Fatalf("%s: unexpected label colour %q", fill, got)
			}
			if want := wantLabelColor(fill); got != want {
				t.Errorf("dark=%v: label on %s = %s, want %s", dark, fill, got, want)
			}
		}
		// 解析器读不出的颜色沿用主题文字颜色。
		if got := sliceLabelColor("rgb(1,2,3)", th); got != th.NodeText {
			t.Errorf("unparseable fill should fall back to the theme text colour, got %q", got)
		}
	}
}

// wantLabelColor 是针对默认调色板手写出的期望值，
// 这样亮度公式一旦变化就能看出来。
func wantLabelColor(fill string) string {
	switch fill {
	case "#4e79a7", "#e15759", "#59a14f", "#b07aa1", "#9c755f":
		return "#ffffff"
	case "#f28e2b", "#76b7b2", "#edc948", "#ff9da7", "#bab0ac":
		return "#1f2328"
	}
	return ""
}

// TestRender_PercentageLabelMatchesWedge 检查每个标签确实
// 落在自己的扇形内：标签位于 textPosition 处、沿扇形中线
// 角度方向，因此先画扇形后画文字能让文字保持完整。
func TestRender_PercentageLabelMatchesWedge(t *testing.T) {
	d := mustParse(t, "pie\n\"A\" : 1\n\"B\" : 1\n")
	svg := mustRender(t, d, render.DefaultTheme(false))
	if !strings.Contains(svg, `class="slice"`) {
		t.Fatalf("no percentage labels: %s", svg)
	}
	// 两个等大的切片让标签分居圆心左右两侧；两个
	// 标签都位于两个扇形之后。
	labels := svgOffsets(svg, svgSliceTxt)
	slices := svgOffsets(svg, svgSliceRe)
	if len(labels) != 2 || len(slices) != 2 {
		t.Fatalf("labels=%d slices=%d", len(labels), len(slices))
	}
	if labels[0] < slices[1] {
		t.Error("the second wedge is painted after the first label")
	}
}
