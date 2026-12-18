// Package pie 解析并绘制 Mermaid 饼图（pie chart）。
//
// 解析器对齐 mermaid@12.4.1 的 `pie.langium` 语法
// （packages/parser/src/language/pie/pie.langium）与 `pieDb.ts`：
//
//	pie [showData] [title <text>]
//	  "label" : value
//
// 支持 `title`、`accTitle:`、`accDescr:` 与 `accDescr { ... }`，`%%` 开启
// 一条注释，切片（slice）的数值必须 >= 0（mermaid 拒绝负值，本包同样
// 拒绝，并在错误里带上行号）。
//
// 渲染器移植自 `pieRenderer.ts`：450 单位见方的图表、40 单位的外边距、
// 按输入顺序从十二点方向顺时针排列的切片（d3 的 `pie().sort(null)`）、
// 与 mermaid 一样丢弃小于 1% 的切片、12 色的主题调色板由*所有* section
// 依次消费，因此被丢弃的切片不会让后面切片的颜色发生偏移；百分比标签
// 位于半径方向的 `textPosition`（0.75）处，legend 位于右侧（或
// top/bottom/left/center）。
//
// mermaid 通过 `pie:` 暴露的配置 —— textPosition、donutHole 与
// legendPosition —— 落在 Diagram.Config 上；其余项（highlightSlice、
// useMaxWidth）有意不建模。切片以 70% 不透明度绘制，在 450px 见方的
// 画布上带 2px 黑色描边，与主题完全一致。
package pie

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Section 是饼图中的一个带标签的数值。
type Section struct {
	Label string
	Value float64
}

// Config 承载本包实现的 mermaid PieDiagramConfig 子集。
// 零值表示「使用 mermaid 的默认值」。
type Config struct {
	// TextPosition 是切片标签在半径方向上的位置，0 在圆心、
	// 1 在圆周。Mermaid 的默认值是 0.75；传 0 也表示 0.75。
	TextPosition float64
	// DonutHole 是内孔半径比例（0..0.9）。0 表示画成实心饼图。
	DonutHole float64
	// LegendPosition 取 "right"、"left"、"top"、"bottom"、"center" 之一。
	// 空字符串表示 "right"，与 mermaid 一致。
	LegendPosition string
}

// Diagram 是一张已解析的饼图。
type Diagram struct {
	Title    string
	ShowData bool
	AccTitle string
	AccDescr string

	Sections []Section

	// Config 对应 mermaid 的 pie 图配置。
	Config Config
}

// index 返回 label 在 Sections 中的下标，找不到时返回 -1。
func (d *Diagram) index(label string) int {
	for i, s := range d.Sections {
		if s.Label == label {
			return i
		}
	}
	return -1
}

// sum 返回所有切片数值的总和。
func (d *Diagram) sum() float64 {
	total := 0.0
	for _, s := range d.Sections {
		total += s.Value
	}
	return total
}

// Parse 解析一份 Mermaid 饼图源码。错误里带有从 1 开始计数的源行号。
func Parse(src string) (*Diagram, error) {
	d := &Diagram{}
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")

	// 跳过 `pie` 关键字之前的 YAML front-matter 与空行。
	i := 0
	i = skipFrontMatter(lines, i)
	for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
		i++
	}
	if i >= len(lines) {
		return nil, fmt.Errorf("pie: line 1: expected %q keyword", "pie")
	}
	head := strings.TrimSpace(lines[i])
	kw, rest, ok := cutWord(head)
	if !ok || !strings.EqualFold(kw, "pie") {
		return nil, fmt.Errorf("pie: line %d: expected %q keyword, got %q", i+1, "pie", head)
	}
	if rest != "" {
		if err := d.parseHeader(rest, i+1); err != nil {
			return nil, err
		}
	}

	for i++; i < len(lines); i++ {
		line := strings.TrimSpace(stripComment(lines[i]))
		if line == "" {
			continue
		}
		if isAccDescrBlock(line) {
			body, next, err := accDescrBlock(lines, i)
			if err != nil {
				return nil, fmt.Errorf("pie: line %d: %w", i+1, err)
			}
			d.AccDescr = body
			i = next
			continue
		}
		if err := d.parseLine(line, i+1); err != nil {
			return nil, err
		}
	}
	return d, nil
}

// isAccDescrBlock 报告 line 是否开启了一个多行的 `accDescr { ... }` 块。
func isAccDescrBlock(line string) bool {
	lower := strings.ToLower(strings.TrimSpace(line))
	return strings.HasPrefix(lower, "accdescr") && strings.Contains(lower, "{")
}

// accDescrBlock 从下标 start 开始读取一个 `accDescr { ... }` 块，
// 返回块内文本以及结束行的下标。
func accDescrBlock(lines []string, start int) (string, int, error) {
	line := lines[start]
	body := line[strings.Index(line, "{")+1:]
	var parts []string
	if idx := strings.Index(body, "}"); idx >= 0 {
		parts = append(parts, body[:idx])
		return strings.TrimSpace(strings.Join(parts, "\n")), start, nil
	}
	if s := strings.TrimSpace(body); s != "" {
		parts = append(parts, s)
	}
	for i := start + 1; i < len(lines); i++ {
		if idx := strings.Index(lines[i], "}"); idx >= 0 {
			if s := strings.TrimSpace(lines[i][:idx]); s != "" {
				parts = append(parts, s)
			}
			return strings.TrimSpace(strings.Join(parts, "\n")), i, nil
		}
		if s := strings.TrimSpace(lines[i]); s != "" {
			parts = append(parts, s)
		}
	}
	return "", len(lines) - 1, fmt.Errorf("unterminated accDescr block")
}

// parseHeader 处理首行 `pie` 之后可能出现的任何内容：
// `showData`、`title ...`、`accTitle: ...` 或一个 section。
func (d *Diagram) parseHeader(rest string, line int) error {
	rest = strings.TrimSpace(rest)
	for rest != "" {
		kw, tail, ok := cutWord(rest)
		switch {
		case ok && strings.EqualFold(kw, "showData"):
			d.ShowData = true
			rest = strings.TrimSpace(tail)
		case ok && strings.EqualFold(kw, "title"):
			d.Title = strings.TrimSpace(tail)
			return nil
		case ok && strings.EqualFold(kw, "accTitle:"):
			d.AccTitle = strings.TrimSpace(tail)
			return nil
		case ok && strings.EqualFold(kw, "accDescr:"):
			d.AccDescr = strings.TrimSpace(tail)
			return nil
		default:
			return d.addSection(rest, line)
		}
	}
	return nil
}

// parseLine 处理 `pie` 关键字之后的一行非空内容。
func (d *Diagram) parseLine(line string, n int) error {
	kw, rest, _ := cutWord(line)
	switch {
	case strings.EqualFold(kw, "title"):
		d.Title = strings.TrimSpace(rest)
		return nil
	case strings.HasPrefix(strings.ToLower(line), "acctitle:"):
		d.AccTitle = strings.TrimSpace(line[len("accTitle:"):])
		return nil
	case strings.HasPrefix(strings.ToLower(line), "accdescr:"):
		d.AccDescr = strings.TrimSpace(line[len("accDescr:"):])
		return nil
	case strings.HasPrefix(strings.ToLower(line), "accdescr{"):
		// 单行块形式：accDescr { text }
		body := strings.TrimSpace(line[len("accDescr{"):])
		body = strings.TrimSuffix(strings.TrimSpace(body), "}")
		d.AccDescr = strings.TrimSpace(body)
		return nil
	}
	return d.addSection(line, n)
}

// addSection 解析 `"label" : value`。
func (d *Diagram) addSection(line string, n int) error {
	label, rest, err := parseLabel(line)
	if err != nil {
		return fmt.Errorf("pie: line %d: %w", n, err)
	}
	rest, ok := cutColon(rest)
	if !ok {
		return fmt.Errorf("pie: line %d: expected ':' after label %q", n, label)
	}
	valueText := strings.TrimSpace(rest)
	if valueText == "" {
		return fmt.Errorf("pie: line %d: missing value for %q", n, label)
	}
	value, err := strconv.ParseFloat(valueText, 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return fmt.Errorf("pie: line %d: %q is not a number", n, valueText)
	}
	if value < 0 {
		// 措辞与 pieDb.ts 的 addSection 相同。
		return fmt.Errorf("pie: line %d: %q has invalid value: %s. Negative values are not allowed in pie charts. All slice values must be >= 0.",
			n, label, formatNumber(value))
	}
	if d.index(label) >= 0 {
		// mermaid 的 `sections` 是 Map：先出现的值生效。
		return nil
	}
	d.Sections = append(d.Sections, Section{Label: label, Value: value})
	return nil
}

// parseLabel 读取带引号（`"x"` 或 `'x'`）或裸写的标签，
// 并连同该行的剩余部分一起返回。
func parseLabel(s string) (label, rest string, err error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", "", fmt.Errorf("empty line, expected a section")
	}
	if q := s[0]; q == '"' || q == '\'' {
		var b strings.Builder
		escaped := false
		for i := 1; i < len(s); i++ {
			c := s[i]
			switch {
			case escaped:
				b.WriteByte(c)
				escaped = false
			case c == '\\':
				escaped = true
			case c == q:
				return b.String(), s[i+1:], nil
			default:
				b.WriteByte(c)
			}
		}
		return "", "", fmt.Errorf("unterminated quoted label")
	}
	// 裸标签（mermaid 只接受带引号的标签，但这里的宽松处理
	// 不会改变一份合法图表的含义）。
	if idx := strings.IndexByte(s, ':'); idx >= 0 {
		return strings.TrimSpace(s[:idx]), s[idx:], nil
	}
	return "", "", fmt.Errorf("expected a quoted label followed by ':', got %q", s)
}

// cutWord 从 s 开头切出一个单词（字母、数字、':'）。
func cutWord(s string) (word, rest string, ok bool) {
	s = strings.TrimSpace(s)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == ' ' || c == '\t' {
			return s[:i], s[i:], true
		}
		if c == ':' && i > 0 {
			return s[:i+1], s[i+1:], true
		}
	}
	if s == "" {
		return "", "", false
	}
	return s, "", true
}

// cutColon 消费一个可选的起始 ':'。
func cutColon(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" || s[0] != ':' {
		return s, false
	}
	return s[1:], true
}

// stripComment 去掉 `%%` 注释（mermaid 的 SINGLE_LINE_COMMENT）。
func stripComment(line string) string {
	t := strings.TrimSpace(line)
	if strings.HasPrefix(t, "%%") && !strings.HasPrefix(t, "%%{") {
		return ""
	}
	if idx := strings.Index(line, "%%"); idx >= 0 {
		// 在带引号的标签内部 "%%" 只是普通文本；仅当其前面的引号
		// 数量为偶数时才判定为注释。
		if strings.Count(line[:idx], `"`)%2 == 0 && strings.Count(line[:idx], "'")%2 == 0 {
			return line[:idx]
		}
	}
	return line
}

func skipFrontMatter(lines []string, i int) int {
	for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
		i++
	}
	if i < len(lines) && strings.TrimSpace(lines[i]) == "---" {
		for i++; i < len(lines); i++ {
			if strings.TrimSpace(lines[i]) == "---" {
				return i + 1
			}
		}
	}
	return i
}

// formatNumber 按 JavaScript 的 Number#toString 在饼图所用
// 数量级上打印浮点数。
func formatNumber(v float64) string {
	if v == math.Trunc(v) && math.Abs(v) < 1e15 {
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return strconv.FormatFloat(v, 'g', -1, 64)
}
