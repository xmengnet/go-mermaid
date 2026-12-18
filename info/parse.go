package info

import (
	"fmt"
	"strings"

	"github.com/xmengnet/go-mermaid/diagram"
)

// DefaultVersion 是 info 图默认展示的 Mermaid 上游版本号。
// 解析器把它写进 Diagram.Version；调用方可以按需覆盖。
const DefaultVersion = "12.4.1"

// ParseError 是带 1 起始行号的 info 语法错误。
type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("info: line %d: %s", e.Line, e.Msg)
	}
	return "info: " + e.Msg
}

// Diagram 是一张已解析的 info 图。
type Diagram struct {
	Title    string
	AccTitle string
	AccDescr string

	// ShowInfo 对应 `info showInfo`：渲染器会额外展示构建信息。
	ShowInfo bool

	// Version 是卡片中央展示的版本号；Parse 默认填 DefaultVersion。
	Version string
}

// Parse 解析一份 Mermaid info 源码。
//
// 它先调用 diagram.StripFrontmatter 去掉开头的 YAML front-matter，并把
// 其中的 title 存进 Diagram.Title；正文中的 `title` 语句会覆盖它。
// 错误一律返回带 1 起始行号的 *ParseError，不会 panic。
func Parse(src string) (*Diagram, error) {
	body, frontTitle := diagram.StripFrontmatter(src)
	d := &Diagram{
		Title:   frontTitle,
		Version: DefaultVersion,
	}
	if err := d.parse(body); err != nil {
		return nil, err
	}
	return d, nil
}

// parse 逐行扫描正文。lines 里的下标始终对应正文（front-matter 之后）
// 的行号，与仓库其它图族的行号口径一致。
func (d *Diagram) parse(src string) error {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	src = strings.ReplaceAll(src, "\r", "\n")
	lines := strings.Split(src, "\n")

	headerSeen := false
	metaSeen := false
	i := 0
	for i < len(lines) {
		line := strings.TrimSpace(infoComment(lines[i]))
		lineNo := i + 1

		// 指令块 `%%{ ... }%%` 可能跨多行，整块跳过。
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "%%{") {
			for i < len(lines) && !strings.Contains(lines[i], "}%%") {
				i++
			}
			i++
			continue
		}
		if line == "" {
			i++
			continue
		}

		if !headerSeen {
			kw, rest, ok := cutWord(line)
			if !ok || !strings.EqualFold(kw, "info") {
				return &ParseError{Line: lineNo, Msg: fmt.Sprintf("expected %q header, got %q", "info", line)}
			}
			rest = strings.TrimSpace(rest)
			if rest != "" {
				word, tail, ok := cutWord(rest)
				if !ok || !strings.EqualFold(word, "showInfo") {
					return &ParseError{Line: lineNo, Msg: fmt.Sprintf("unexpected token %q", rest)}
				}
				d.ShowInfo = true
				if tail = strings.TrimSpace(tail); tail != "" {
					return &ParseError{Line: lineNo, Msg: fmt.Sprintf("unexpected token %q", tail)}
				}
			}
			headerSeen = true
			i++
			continue
		}

		// `showInfo` 也可以写在 `info` 的下一行（与 `info showInfo` 等价）。
		if kw, _, ok := cutWord(line); ok && strings.EqualFold(kw, "showInfo") {
			if metaSeen {
				return &ParseError{Line: lineNo, Msg: fmt.Sprintf("unexpected token %q", line)}
			}
			d.ShowInfo = true
			i++
			continue
		}

		lower := strings.ToLower(line)
		switch {
		case strings.HasPrefix(lower, "acctitle"):
			value, err := accessibilityValue(line, "accTitle")
			if err != nil {
				return &ParseError{Line: lineNo, Msg: err.Error()}
			}
			d.AccTitle = value
			metaSeen = true
			i++
			continue
		case strings.HasPrefix(lower, "accdescr") && strings.Contains(line, "{"):
			body, next, err := accDescrBlock(lines, i)
			if err != nil {
				return &ParseError{Line: lineNo, Msg: err.Error()}
			}
			d.AccDescr = body
			metaSeen = true
			i = next + 1
			continue
		case strings.HasPrefix(lower, "accdescr"):
			value, err := accessibilityValue(line, "accDescr")
			if err != nil {
				return &ParseError{Line: lineNo, Msg: err.Error()}
			}
			d.AccDescr = value
			metaSeen = true
			i++
			continue
		}

		if kw, rest, ok := cutWord(line); ok && strings.EqualFold(kw, "title") {
			d.Title = strings.TrimSpace(rest)
			metaSeen = true
			i++
			continue
		}
		return &ParseError{Line: lineNo, Msg: fmt.Sprintf("unexpected token %q", line)}
	}
	if !headerSeen {
		return &ParseError{Line: 1, Msg: fmt.Sprintf("expected %q header", "info")}
	}
	return nil
}

// accessibilityValue 解析 `accTitle: <text>` 或 `accDescr: <text>`。
// keyword 是大小写不敏感的关键字前缀；冒号前允许空白。
func accessibilityValue(line, keyword string) (string, error) {
	rest := string([]rune(line)[len([]rune(keyword)):])
	rest = strings.TrimLeft(rest, " \t")
	if !strings.HasPrefix(rest, ":") {
		return "", fmt.Errorf("expected ':' after %s", keyword)
	}
	return strings.TrimSpace(rest[1:]), nil
}

// accDescrBlock 读取从 start 行开始的 `accDescr { ... }` 块，返回块内
// 文本与结束行下标。块可以单行闭合，也可以跨多行。
func accDescrBlock(lines []string, start int) (string, int, error) {
	open := strings.Index(lines[start], "{")
	rest := lines[start][open+1:]
	if idx := strings.Index(rest, "}"); idx >= 0 {
		return strings.TrimSpace(rest[:idx]), start, nil
	}
	parts := []string{}
	if s := strings.TrimSpace(infoComment(rest)); s != "" {
		parts = append(parts, s)
	}
	for i := start + 1; i < len(lines); i++ {
		raw := infoComment(lines[i])
		if idx := strings.Index(raw, "}"); idx >= 0 {
			if s := strings.TrimSpace(raw[:idx]); s != "" {
				parts = append(parts, s)
			}
			return strings.TrimSpace(strings.Join(parts, "\n")), i, nil
		}
		if s := strings.TrimSpace(raw); s != "" {
			parts = append(parts, s)
		}
	}
	return "", len(lines) - 1, fmt.Errorf("unterminated accDescr block")
}

// infoComment 截掉行尾的 `%%` 注释；`%%` 出现在引号外时才生效。
// langium 的 SINGLE_LINE_COMMENT 是隐藏终结符，因此引号内的 `%%`
// 仍属于文本（`title 100%% done` 里的 `%%` 会被当作注释，这是上游行为）。
func infoComment(line string) string {
	if i := strings.Index(line, "%%"); i >= 0 {
		return strings.TrimRight(line[:i], " \t")
	}
	return line
}

// cutWord 按空白切出第一个单词，返回单词与剩余文本。
func cutWord(s string) (word, rest string, ok bool) {
	s = strings.TrimLeft(s, " \t")
	if s == "" {
		return "", "", false
	}
	i := strings.IndexAny(s, " \t")
	if i < 0 {
		return s, "", true
	}
	return s[:i], s[i:], true
}
