package sankey

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/xmengnet/go-mermaid/diagram"
)

// Parse 解析一份 Mermaid sankey 源码。
//
// 它先调用 diagram.StripFrontmatter 去掉开头的 YAML front-matter，并把
// 其中的 title 存进 Diagram.Title。正文第一行必须是 `sankey` 或
// `sankey-beta`（大小写不敏感），其后是 CSV 记录：每行三个字段
// `source,target,value`，空行被忽略。字段可以用双引号包裹，引号内的
// `""` 表示一个字面双引号、逗号与换行都不再分隔字段，与上游
// `parser/sankey.jison` 的 CSV 词法一致。
//
// `%%` 整行注释与 `%%{ ... }%%` 指令块会被跳过（与上游
// cleanupComments / removeDirectives 一致）；数值按 JS parseFloat 的
// 口径取前导数值前缀，因此 `1 %% 说明` 这样的行尾注释也能解析。
//
// 错误一律返回带 1 起始行号的 *ParseError，不会 panic。
func Parse(src string) (*Diagram, error) {
	body, frontTitle := diagram.StripFrontmatter(src)
	d := &Diagram{
		Title:  frontTitle,
		Config: (Config{}).normalized(),
	}
	lines := splitLines(body)

	// 找 header：跳过空行、注释行与指令块。
	i := 0
	for i < len(lines) {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == "" || isCommentLine(trimmed) {
			i++
			continue
		}
		if strings.HasPrefix(trimmed, "%%{") {
			for i < len(lines) && !strings.Contains(lines[i], "}%%") {
				i++
			}
			i++
			continue
		}
		break
	}
	if i >= len(lines) {
		return nil, &ParseError{Line: 1, Msg: `expected "sankey" or "sankey-beta" header`}
	}
	header := strings.TrimSpace(lines[i])
	if !strings.EqualFold(header, "sankey") && !strings.EqualFold(header, "sankey-beta") {
		return nil, &ParseError{
			Line: i + 1,
			Msg:  fmt.Sprintf("expected %q or %q header, got %q", "sankey", "sankey-beta", header),
		}
	}
	i++

	byID := make(map[string]*Node, 8)
	for ; i < len(lines); i++ {
		raw := lines[i]
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || isCommentLine(trimmed) {
			continue
		}
		if strings.HasPrefix(trimmed, "%%{") {
			for i < len(lines) && !strings.Contains(lines[i], "}%%") {
				i++
			}
			continue
		}
		lineNo := i + 1
		fields, err := splitRecord(raw)
		if err != nil {
			return nil, &ParseError{Line: lineNo, Msg: err.Error()}
		}
		if len(fields) != 3 {
			return nil, &ParseError{
				Line: lineNo,
				Msg:  fmt.Sprintf("expected 3 CSV fields (source,target,value), got %d", len(fields)),
			}
		}
		source := strings.TrimSpace(fields[0])
		target := strings.TrimSpace(fields[1])
		if source == "" || target == "" {
			return nil, &ParseError{Line: lineNo, Msg: "source and target must not be empty"}
		}
		value, ok := parseFloatPrefix(strings.TrimSpace(fields[2]))
		if !ok {
			return nil, &ParseError{
				Line: lineNo,
				Msg:  fmt.Sprintf("invalid value %q", strings.TrimSpace(fields[2])),
			}
		}
		if value < 0 {
			return nil, &ParseError{
				Line: lineNo,
				Msg:  fmt.Sprintf("value must be non-negative, got %s", strconv.FormatFloat(value, 'g', -1, 64)),
			}
		}
		src := findOrCreateNode(d, byID, source)
		dst := findOrCreateNode(d, byID, target)
		d.Links = append(d.Links, &Link{Source: src, Target: dst, Value: value})
	}
	return d, nil
}

// findOrCreateNode 按 ID 复用节点，保持首次出现顺序（上游 nodes 数组）。
func findOrCreateNode(d *Diagram, byID map[string]*Node, id string) *Node {
	if n, ok := byID[id]; ok {
		return n
	}
	n := &Node{ID: id}
	byID[id] = n
	d.Nodes = append(d.Nodes, n)
	return n
}

// splitLines 统一换行符后切行。
func splitLines(src string) []string {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	src = strings.ReplaceAll(src, "\r", "\n")
	return strings.Split(src, "\n")
}

// isCommentLine 判断整行注释：可选空白后紧跟 `%%`，且不是 `%%{` 指令块。
func isCommentLine(trimmed string) bool {
	return strings.HasPrefix(trimmed, "%%") && !strings.HasPrefix(trimmed, "%%{")
}

// splitRecord 把一行 CSV 拆成字段，规则对齐上游 jison 词法：
// 字段要么是双引号包裹的 escaped 文本（内部 `""` 表示一个双引号），
// 要么是不含逗号与双引号的裸文本。
func splitRecord(line string) ([]string, error) {
	var fields []string
	i := 0
	for {
		if i < len(line) && line[i] == '"' {
			// escaped 字段
			var b strings.Builder
			i++
			closed := false
			for i < len(line) {
				if line[i] == '"' {
					if i+1 < len(line) && line[i+1] == '"' {
						b.WriteByte('"')
						i += 2
						continue
					}
					i++
					closed = true
					break
				}
				b.WriteByte(line[i])
				i++
			}
			if !closed {
				return nil, fmt.Errorf("unterminated quoted field")
			}
			fields = append(fields, b.String())
			// 闭合引号之后只允许空白，然后必须是逗号或行尾。
			for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
				i++
			}
			if i < len(line) && line[i] != ',' {
				return nil, fmt.Errorf("unexpected %q after quoted field", line[i])
			}
		} else {
			start := i
			for i < len(line) && line[i] != ',' {
				if line[i] == '"' {
					return nil, fmt.Errorf("unexpected quote in unquoted field")
				}
				i++
			}
			fields = append(fields, line[start:i])
		}
		if i >= len(line) {
			return fields, nil
		}
		// 跳过逗号
		i++
		if i == len(line) {
			// 行尾逗号：上游会把它当成空字段的开头，这里直接报错。
			return nil, fmt.Errorf("trailing comma")
		}
	}
}

// parseFloatPrefix 按 JS parseFloat 的口径解析前导数值前缀。
func parseFloatPrefix(s string) (float64, bool) {
	i := 0
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	digits := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
		digits++
	}
	if i < len(s) && s[i] == '.' {
		i++
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
			digits++
		}
	}
	if digits == 0 {
		return 0, false
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		j := i + 1
		if j < len(s) && (s[j] == '+' || s[j] == '-') {
			j++
		}
		k := j
		for k < len(s) && s[k] >= '0' && s[k] <= '9' {
			k++
		}
		if k > j {
			i = k
		}
	}
	v, err := strconv.ParseFloat(s[:i], 64)
	if err != nil {
		return 0, false
	}
	return v, true
}
