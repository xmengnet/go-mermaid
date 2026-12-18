package cynefin

import (
	"fmt"
	"strings"

	"github.com/xmengnet/go-mermaid/diagram"
)

// Parse 解析一份 Mermaid cynefin 源码。
//
// 它先通过 diagram.StripFrontmatter 剥离 YAML front-matter 并把其中的
// title 存入 Diagram.Title；正文里的 `title` 语句会覆盖该标题。错误都带
// 从 1 开始的源码行号（已加回被 front-matter 占用的行数），并且不会 panic。
func Parse(src string) (*Diagram, error) {
	src = strings.TrimPrefix(src, "\uFEFF")
	src = strings.ReplaceAll(src, "\r\n", "\n")
	src = strings.ReplaceAll(src, "\r", "\n")

	body, title := diagram.StripFrontmatter(src)
	offset := 0
	if body != src {
		offset = strings.Count(src, "\n") - strings.Count(body, "\n")
		if offset < 0 {
			offset = 0
		}
	}

	p := &parser{d: &Diagram{Title: title}}
	if err := p.run(body, offset); err != nil {
		return nil, err
	}
	return p.d, nil
}

type parser struct {
	d *Diagram
	// current 是最近一个域块，条目行归属它。
	current *Domain
}

func (p *parser) run(src string, offset int) error {
	lines := strings.Split(src, "\n")
	header := false
	for i, raw := range lines {
		lineNo := i + 1 + offset
		line := strings.TrimSpace(stripComment(raw))
		if line == "" {
			continue
		}
		if !header {
			if !isHeader(line) {
				return &ParseError{lineNo, "expected cynefin-beta header"}
			}
			header = true
			continue
		}
		if err := p.statement(line, lineNo); err != nil {
			return err
		}
	}
	if !header {
		return &ParseError{0, "expected cynefin-beta header"}
	}
	return nil
}

// statement 分派一条正文语句。
func (p *parser) statement(line string, lineNo int) error {
	// 1. 无障碍与标题元数据。
	if rest, ok := keyword(line, "title"); ok {
		p.d.Title = strings.TrimSpace(rest)
		return nil
	}
	if rest, ok := accColon(line, "accTitle"); ok {
		p.d.AccTitle = rest
		return nil
	}
	if rest, ok := accColon(line, "accDescr"); ok {
		p.d.AccDescr = rest
		return nil
	}
	if rest, ok := accBrace(line, "accDescr"); ok {
		p.d.AccDescr = rest
		return nil
	}

	// 2. 迁移：`<域> --> <域> (: "标签")?`。
	if idx := strings.Index(line, "-->"); idx >= 0 {
		return p.transition(line, idx, lineNo)
	}

	// 3. 域块。
	if name, ok := parseDomainName(line); ok {
		p.current = p.ensureDomain(name)
		return nil
	}

	// 4. 条目：必须是引号字符串。
	if strings.HasPrefix(line, `"`) || strings.HasPrefix(line, `'`) {
		if p.current == nil {
			return &ParseError{lineNo, "item requires a domain block"}
		}
		label, rest, err := unquote(line)
		if err != nil {
			return &ParseError{lineNo, err.Error()}
		}
		if strings.TrimSpace(rest) != "" {
			return &ParseError{lineNo, fmt.Sprintf("unexpected text %q after item", strings.TrimSpace(rest))}
		}
		p.current.Items = append(p.current.Items, Item{Label: label})
		return nil
	}

	return &ParseError{lineNo, fmt.Sprintf("unexpected statement %q", line)}
}

// transition 解析一条迁移语句。
func (p *parser) transition(line string, idx, lineNo int) error {
	from, ok := parseDomainName(strings.TrimSpace(line[:idx]))
	if !ok {
		return &ParseError{lineNo, fmt.Sprintf("invalid transition source %q", strings.TrimSpace(line[:idx]))}
	}
	rest := strings.TrimSpace(line[idx+3:])
	toText := rest
	label := ""
	hasLabel := false
	if k := strings.Index(rest, ":"); k >= 0 {
		toText = strings.TrimSpace(rest[:k])
		raw := strings.TrimSpace(rest[k+1:])
		if raw != "" {
			lab, tail, err := unquote(raw)
			if err != nil {
				return &ParseError{lineNo, err.Error()}
			}
			if strings.TrimSpace(tail) != "" {
				return &ParseError{lineNo, fmt.Sprintf("unexpected text %q after transition label", strings.TrimSpace(tail))}
			}
			label = lab
			hasLabel = true
		}
	}
	to, ok := parseDomainName(toText)
	if !ok {
		return &ParseError{lineNo, fmt.Sprintf("invalid transition target %q", toText)}
	}
	if from == to {
		// 上游在 DB 层丢弃自环并告警；这里静默丢弃。
		return nil
	}
	p.d.Transitions = append(p.d.Transitions, Transition{
		From:     from,
		To:       to,
		Label:    label,
		HasLabel: hasLabel,
	})
	return nil
}

// ensureDomain 返回同名域（不存在则新建并追加）。
func (p *parser) ensureDomain(name DomainName) *Domain {
	if dom := p.d.Domain(name); dom != nil {
		return dom
	}
	dom := &Domain{Name: name}
	p.d.Domains = append(p.d.Domains, dom)
	return dom
}

// isHeader 识别 `cynefin-beta` 与 `cynefin-beta:`。
func isHeader(s string) bool {
	const kw = "cynefin-beta"
	if len(s) < len(kw) || !strings.EqualFold(s[:len(kw)], kw) {
		return false
	}
	rest := strings.TrimSpace(s[len(kw):])
	return rest == "" || rest == ":"
}

// keyword 判断 s 是否以关键字 kw 开头（大小写不敏感，且后接空白或行尾）。
func keyword(s, kw string) (rest string, ok bool) {
	if len(s) < len(kw) || !strings.EqualFold(s[:len(kw)], kw) {
		return "", false
	}
	if len(s) == len(kw) {
		return "", true
	}
	if s[len(kw)] != ' ' && s[len(kw)] != '\t' {
		return "", false
	}
	return s[len(kw):], true
}

// accColon 识别 `accTitle: <文本>` / `accDescr: <文本>`。
func accColon(s, key string) (string, bool) {
	if len(s) < len(key) || !strings.EqualFold(s[:len(key)], key) {
		return "", false
	}
	rest := strings.TrimLeft(s[len(key):], " \t")
	if !strings.HasPrefix(rest, ":") {
		return "", false
	}
	return strings.TrimSpace(rest[1:]), true
}

// accBrace 识别 `accDescr { ... }`。
func accBrace(s, key string) (string, bool) {
	if len(s) < len(key) || !strings.EqualFold(s[:len(key)], key) {
		return "", false
	}
	rest := strings.TrimLeft(s[len(key):], " \t")
	if !strings.HasPrefix(rest, "{") {
		return "", false
	}
	body := rest[1:]
	if k := strings.LastIndex(body, "}"); k >= 0 {
		body = body[:k]
	}
	return strings.TrimSpace(body), true
}

// unquote 读取一个引号字符串，返回内容与剩余文本。
func unquote(s string) (value, rest string, err error) {
	if s == "" {
		return "", "", fmt.Errorf("expected a quoted string")
	}
	q := s[0]
	if q != '"' && q != '\'' {
		return "", "", fmt.Errorf("expected a quoted string, got %q", s)
	}
	var b strings.Builder
	for i := 1; i < len(s); i++ {
		c := s[i]
		if c == '\\' && i+1 < len(s) {
			b.WriteByte(s[i+1])
			i++
			continue
		}
		if c == q {
			return b.String(), s[i+1:], nil
		}
		b.WriteByte(c)
	}
	return "", "", fmt.Errorf("unterminated string")
}

// stripComment 去掉 `%%` 行注释与 `%%{...}%%` 指令。
func stripComment(line string) string {
	var b strings.Builder
	i := 0
	for i < len(line) {
		k := strings.Index(line[i:], "%%")
		if k < 0 {
			b.WriteString(line[i:])
			return b.String()
		}
		k += i
		b.WriteString(line[i:k])
		if k+2 < len(line) && line[k+2] == '{' {
			end := strings.Index(line[k+3:], "}%%")
			if end < 0 {
				return b.String()
			}
			i = k + 3 + end + 3
			continue
		}
		return b.String()
	}
	return b.String()
}
