package kanban

import (
	"fmt"
	"strings"

	"github.com/xmengnet/go-mermaid/diagram"
)

// ParseError 是带 1 起始行号的解析错误。
type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("kanban: line %d: %s", e.Line, e.Msg)
	}
	return "kanban: " + e.Msg
}

// Parse 解析一张 Mermaid 看板图（kanban）。
//
// 每个错误都会带上它所在的源码行号（从 1 开始）。
func Parse(src string) (*Diagram, error) {
	body, title := diagram.StripFrontmatter(src)
	p := &parser{d: &Diagram{Title: title}, lines: strings.Split(body, "\n")}
	if err := p.header(); err != nil {
		return nil, err
	}
	if err := p.nodes(); err != nil {
		return nil, err
	}
	return p.d, nil
}

// parser 逐行消费源码。行号一律由 p.line() 给出（1 起始）。
type parser struct {
	d     *Diagram
	lines []string
	i     int
	gen   int
}

func (p *parser) line() int { return p.i + 1 }

// header 跳过空行与注释，要求第一条有效语句是 `kanban`。
func (p *parser) header() error {
	for ; p.i < len(p.lines); p.i++ {
		s := strings.TrimSpace(p.lines[p.i])
		if s == "" || isComment(s) {
			continue
		}
		if !strings.EqualFold(s, "kanban") {
			return &ParseError{p.line(), `expected "kanban" header`}
		}
		p.i++
		return nil
	}
	return &ParseError{0, `missing "kanban" header`}
}

// rawNode 是尚未归入某一列的节点。
type rawNode struct {
	line  int
	level int
	id    string
	label string
	meta  Meta
}

// nodes 收集全部节点，然后按缩进把它们分到各列。
func (p *parser) nodes() error {
	var raws []*rawNode
	for ; p.i < len(p.lines); p.i++ {
		line := p.lines[p.i]
		s := strings.TrimSpace(line)
		if s == "" || isComment(s) {
			continue
		}
		// 装饰语句作用于上一条节点。
		if strings.HasPrefix(s, ":::") {
			if len(raws) == 0 {
				return &ParseError{p.line(), "class decoration without a node"}
			}
			raws[len(raws)-1].meta.Classes = strings.TrimSpace(s[3:])
			continue
		}
		if strings.HasPrefix(s, "::icon(") {
			if len(raws) == 0 {
				return &ParseError{p.line(), "icon decoration without a node"}
			}
			icon, err := iconName(s)
			if err != nil {
				return &ParseError{p.line(), err.Error()}
			}
			raws[len(raws)-1].meta.Icon = icon
			continue
		}
		if isStyleStatement(s) {
			return &ParseError{p.line(), "style/class statements are not supported in kanban diagrams"}
		}

		start := p.line()
		nodeText, metaText, err := p.splitMetadata(s, start)
		if err != nil {
			return err
		}
		classes, icon := parseDecorations(&nodeText)
		id, label := parseNodeText(nodeText)
		if id == "" {
			id = fmt.Sprintf("kbn%d", p.gen)
			p.gen++
		}
		meta, labelOverride, err := parseMeta(metaText)
		if err != nil {
			return &ParseError{start, err.Error()}
		}
		if labelOverride != "" {
			label = labelOverride
		}
		if classes != "" {
			meta.Classes = classes
		}
		if icon != "" {
			meta.Icon = icon
		}
		// 同名节点只保留一条：`id@{...}` 常常写在列层级上，
		// 上游会因此多出一列同名空列，这里改为把元数据合并到
		// 已有节点上。
		if prev := findRaw(raws, id); prev != nil {
			prev.meta = mergeMeta(prev.meta, meta)
			if label != id {
				prev.label = label
			}
			continue
		}
		raws = append(raws, &rawNode{
			line:  start,
			level: indentWidth(line),
			id:    id,
			label: label,
			meta:  meta,
		})
	}
	return p.assign(raws)
}

// findRaw 返回 id 相同的已收集节点。
func findRaw(raws []*rawNode, id string) *rawNode {
	for _, r := range raws {
		if r.id == id {
			return r
		}
	}
	return nil
}

// mergeMeta 把 src 里非空的字段覆盖到 dst 上。
func mergeMeta(dst, src Meta) Meta {
	if src.Assigned != "" {
		dst.Assigned = src.Assigned
	}
	if src.Ticket != "" {
		dst.Ticket = src.Ticket
	}
	if src.Priority != "" {
		dst.Priority = src.Priority
	}
	if src.Icon != "" {
		dst.Icon = src.Icon
	}
	if src.Descr != "" {
		dst.Descr = src.Descr
	}
	if src.Shape != "" {
		dst.Shape = src.Shape
	}
	if src.Classes != "" {
		dst.Classes = src.Classes
	}
	return dst
}

// splitMetadata 把 `id@{ ... }` 拆成节点文本与元数据文本，
// 元数据可以跨行（直到出现 `}`）。
func (p *parser) splitMetadata(s string, start int) (nodeText, metaText string, err error) {
	j := strings.Index(s, "@{")
	if j < 0 {
		return s, "", nil
	}
	nodeText = strings.TrimSpace(s[:j])
	metaText = s[j+2:]
	for !strings.Contains(metaText, "}") {
		p.i++
		if p.i >= len(p.lines) {
			return "", "", &ParseError{start, "unterminated metadata block: missing '}'"}
		}
		metaText += "\n" + p.lines[p.i]
	}
	return nodeText, metaText[:strings.Index(metaText, "}")], nil
}

// assign 按上游 getSection 的规则把节点分到各列：
// 第一条节点的缩进量定义列的层级，更深的节点是它上方最近一列的卡片。
func (p *parser) assign(raws []*rawNode) error {
	if len(raws) == 0 {
		return nil
	}
	sectionLevel := raws[0].level
	var last *Column
	for _, r := range raws {
		if r.level < sectionLevel {
			// 与上游一致：缩进比第一列还浅的节点无法归属任何列。
			return &ParseError{r.line, fmt.Sprintf("items without section detected, found section (%q)", r.label)}
		}
		if r.level == sectionLevel {
			last = &Column{ID: r.id, Label: r.label, Meta: r.meta}
			p.d.Columns = append(p.d.Columns, last)
			continue
		}
		if last == nil {
			return &ParseError{r.line, "item without a section"}
		}
		last.Cards = append(last.Cards, &Card{ID: r.id, Label: r.label, Meta: r.meta})
	}
	return nil
}

// parseNodeText 从 `id[Label]` 一类的写法里取出 id 与标签。
func parseNodeText(s string) (id, label string) {
	s = strings.TrimSpace(s)
	idx := strings.IndexAny(s, "[({")
	if idx < 0 {
		return s, s
	}
	id = strings.TrimSpace(s[:idx])
	label = shapeLabel(s[idx:])
	if id == "" {
		id = label
	}
	return id, label
}

// shapeLabel 去掉形状包裹符号，取出标签文本。
func shapeLabel(body string) string {
	body = strings.TrimSpace(body)
	for _, pair := range [][2]string{
		{"((", "))"},
		{"{{", "}}"},
		{"(-", "-)"},
		{"[", "]"},
		{"(", ")"},
	} {
		if strings.HasPrefix(body, pair[0]) && strings.HasSuffix(body, pair[1]) &&
			len(body) >= len(pair[0])+len(pair[1]) {
			return unquote(body[len(pair[0]) : len(body)-len(pair[1])])
		}
	}
	return unquote(strings.Trim(body, "[](){}"))
}

// parseDecorations 从节点文本里摘出内联的 `:::class` 与 `::icon(name)`。
func parseDecorations(s *string) (classes, icon string) {
	text := *s
	k := strings.Index(text, "::")
	if k < 0 {
		return "", ""
	}
	rest := text[k:]
	*s = strings.TrimSpace(text[:k])
	for rest != "" {
		switch {
		case strings.HasPrefix(rest, ":::"):
			rest = strings.TrimPrefix(rest, ":::")
			end := strings.Index(rest, "::")
			if end < 0 {
				classes = strings.TrimSpace(rest)
				rest = ""
			} else {
				classes = strings.TrimSpace(rest[:end])
				rest = rest[end:]
			}
		case strings.HasPrefix(rest, "::icon("):
			end := strings.Index(rest, ")")
			if end < 0 {
				icon = strings.TrimSpace(rest[len("::icon("):])
				rest = ""
			} else {
				icon = strings.TrimSpace(rest[len("::icon("):end])
				rest = rest[end+1:]
			}
		default:
			rest = ""
		}
	}
	return classes, icon
}

// iconName 从 `::icon(name)` 里取出图标名。
func iconName(s string) (string, error) {
	rest := strings.TrimPrefix(s, "::icon(")
	end := strings.Index(rest, ")")
	if end < 0 {
		return "", fmt.Errorf("unterminated ::icon( decoration")
	}
	return strings.TrimSpace(rest[:end]), nil
}

// parseMeta 解析 `@{ ... }` 里的键值对。单行用逗号分隔，
// 多行用换行分隔；取值可以用引号包住以容纳逗号与冒号。
func parseMeta(s string) (Meta, string, error) {
	var m Meta
	var label string
	s = strings.TrimSpace(s)
	if s == "" {
		return m, "", nil
	}
	var parts []string
	if strings.Contains(s, "\n") {
		parts = strings.Split(s, "\n")
	} else {
		parts = splitTopLevel(s, ',')
	}
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		key, val, ok := strings.Cut(part, ":")
		if !ok {
			return m, "", fmt.Errorf("expected \"key: value\" in metadata, got %q", part)
		}
		key = strings.ToLower(strings.TrimSpace(key))
		val = unquote(strings.TrimSpace(val))
		switch key {
		case "assigned":
			m.Assigned = val
		case "ticket":
			m.Ticket = val
		case "priority":
			m.Priority = val
		case "icon":
			m.Icon = val
		case "descr":
			m.Descr = val
		case "label":
			label = val
		case "shape":
			m.Shape = val
		default:
			return m, "", fmt.Errorf("unknown metadata field %q", key)
		}
	}
	if m.Shape != "" && (m.Shape != strings.ToLower(m.Shape) || strings.Contains(m.Shape, "_")) {
		return m, "", fmt.Errorf("no such shape: %s. Shape names should be lowercase", m.Shape)
	}
	return m, label, nil
}

// splitTopLevel 按 sep 切分，但跳过引号内的分隔符。
func splitTopLevel(s string, sep rune) []string {
	var out []string
	var quote rune
	start := 0
	for i, r := range s {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case r == '"' || r == '\'':
			quote = r
		case r == sep:
			out = append(out, s[start:i])
			start = i + len(string(r))
		}
	}
	return append(out, s[start:])
}

// indentWidth 返回行首的缩进宽度（制表符按一个字符计，与上游
// `[\s]+` 的长度一致）。
func indentWidth(line string) int {
	n := 0
	for _, r := range line {
		if r != ' ' && r != '\t' {
			break
		}
		n++
	}
	return n
}

// isStyleStatement 报告该行是否是上游 kanban 语法不支持的样式语句。
func isStyleStatement(s string) bool {
	low := strings.ToLower(s)
	for _, kw := range []string{"style", "classdef", "class", "linkstyle"} {
		if low == kw || strings.HasPrefix(low, kw+" ") || strings.HasPrefix(low, kw+"\t") {
			return true
		}
	}
	return false
}

func isComment(s string) bool { return strings.HasPrefix(s, "%%") }

// unquote 去掉成对的双引号或单引号。
func unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return s[1 : len(s)-1]
		}
	}
	return s
}
