package cynefin

import (
	"fmt"
	"math"
	"strings"
	"unicode"
)

// 本文件提供渲染所需的颜色工具：解析 #hex、计算相对亮度与对比度、
// 混色，以及在深/浅两个候选文字色之间挑选可读性更好的一个。
// 只依赖标准库，避免为几行颜色运算引入新依赖。

// parseHexColor 解析 #rgb、#rgba、#rrggbb 与 #rrggbbaa（忽略 alpha）。
func parseHexColor(s string) (r, g, b int, ok bool) {
	if len(s) < 4 || s[0] != '#' {
		return 0, 0, 0, false
	}
	hex := s[1:]
	if len(hex) == 3 || len(hex) == 4 {
		var v [3]int
		for i := 0; i < 3; i++ {
			x, ok := hexNibble(hex[i])
			if !ok {
				return 0, 0, 0, false
			}
			v[i] = x*16 + x
		}
		return v[0], v[1], v[2], true
	}
	if len(hex) < 6 {
		return 0, 0, 0, false
	}
	var v [3]int
	for i := 0; i < 3; i++ {
		hi, ok1 := hexNibble(hex[2*i])
		lo, ok2 := hexNibble(hex[2*i+1])
		if !ok1 || !ok2 {
			return 0, 0, 0, false
		}
		v[i] = hi*16 + lo
	}
	return v[0], v[1], v[2], true
}

func hexNibble(c byte) (int, bool) {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0'), true
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10, true
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10, true
	}
	return 0, false
}

// relativeLuminance 按 WCAG 2.x 定义计算 sRGB 颜色的相对亮度。
func relativeLuminance(r, g, b int) float64 {
	return 0.2126*srgbLinear(r) + 0.7152*srgbLinear(g) + 0.0722*srgbLinear(b)
}

func srgbLinear(c int) float64 {
	v := float64(c) / 255
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

// contrastRatio 返回两个相对亮度之间的 WCAG 对比度。
func contrastRatio(l1, l2 float64) float64 {
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

// luminanceOf 返回颜色字符串的相对亮度；无法解析时返回 0.5（中性）。
func luminanceOf(s string) float64 {
	r, g, b, ok := parseHexColor(s)
	if !ok {
		return 0.5
	}
	return relativeLuminance(r, g, b)
}

// readableText 在深色与浅色两个候选之间选与背景对比度更高的一个。
func readableText(bg string) string {
	candidates := []string{"#1f2328", "#f0f6fc"}
	best := candidates[0]
	bestRatio := 0.0
	bgLum := luminanceOf(bg)
	for _, c := range candidates {
		ratio := contrastRatio(bgLum, luminanceOf(c))
		if ratio > bestRatio {
			best, bestRatio = c, ratio
		}
	}
	return best
}

// isColorValue 与 internal/svgtest 的颜色白名单保持一致：只接受 #hex、
// rgb()/rgba()、纯字母的命名颜色以及 none/transparent。
func isColorValue(s string) bool {
	if s == "" {
		return false
	}
	if s == "none" || s == "transparent" {
		return true
	}
	if strings.HasPrefix(s, "#") {
		hex := s[1:]
		switch len(hex) {
		case 3, 4, 6, 8:
		default:
			return false
		}
		for i := 0; i < len(hex); i++ {
			if _, ok := hexNibble(hex[i]); !ok {
				return false
			}
		}
		return true
	}
	if strings.HasPrefix(s, "rgb(") || strings.HasPrefix(s, "rgba(") {
		if !strings.HasSuffix(s, ")") {
			return false
		}
		open := strings.IndexByte(s, '(')
		for _, r := range s[open+1 : len(s)-1] {
			if !(r >= '0' && r <= '9' || r == ',' || r == '.' || r == '%' || r == ' ') {
				return false
			}
		}
		return true
	}
	for _, r := range s {
		if !unicode.IsLetter(r) {
			return false
		}
	}
	return true
}

// formatHex 把三个通道格式化成 #rrggbb。
func formatHex(r, g, b int) string {
	return fmt.Sprintf("#%02x%02x%02x", clampByte(r), clampByte(g), clampByte(b))
}

func clampByte(v int) int {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}

// blend 把 base 以 alpha 不透明度叠在 surface 上，返回不透明的混色。
// 任一颜色无法解析时原样返回 base。
func blend(base, surface string, alpha float64) string {
	br, bg, bb, ok := parseHexColor(base)
	if !ok {
		return base
	}
	sr, sg, sb, ok := parseHexColor(surface)
	if !ok {
		return base
	}
	return formatHex(
		mixChannel(sr, br, alpha),
		mixChannel(sg, bg, alpha),
		mixChannel(sb, bb, alpha),
	)
}

func mixChannel(from, to int, f float64) int {
	v := float64(from) + (float64(to)-float64(from))*f
	return int(math.Round(v))
}
