package treeview

import (
	"fmt"
	"strings"

	"github.com/xmengnet/go-mermaid/diagram"
)

// Parse 解析一份 Mermaid treeView 源码。
//
// 它先通过 diagram.StripFrontmatter 剥离 YAML front-matter 并把其中的
// title 存入 Diagram.Title；正文里的 `title` 语句会覆盖该标题。盒线
// （├── / └── / │）格式会先被转换成缩进格式再解析。错误都带从 1 开始的
// 源码行号（已加回被 front-matter 占用的行数），并且不会 panic。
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

	text, lineMap, err := preprocessBoxDrawing(body)
	if err != nil {
		if pe, ok := err.(*ParseError); ok {
			pe.Line += offset
		}
		return nil, err
	}

	p := &parser{
		d:       &Diagram{Title: title},
		lines:   strings.Split(text, "\n"),
		lineMap: lineMap,
		offset:  offset,
	}
	if err := p.run(); err != nil {
		return nil, err
	}
	p.finish()
	return p.d, nil
}

type parser struct {
	d       *Diagram
	lines   []string
	lineMap map[int]int
	offset  int

	seenHeader bool
	nodeCount  int
	stack      []stackEntry
}

type stackEntry struct {
	node  *Node
	level int
}

// errAt 返回指向 lineIdx（0 起始的正文行下标）所在源码行的 ParseError。
// 行号先经盒线转换的 lineMap 还原，再加上 front-matter 的偏移。
func (p *parser) errAt(lineIdx int, format string, args ...any) error {
	bodyLine := lineIdx + 1
	if mapped, ok := p.lineMap[bodyLine]; ok {
		bodyLine = mapped
	}
	line := p.offset + bodyLine
	if line < 1 {
		line = 1
	}
	return &ParseError{Line: line, Msg: fmt.Sprintf(format, args...)}
}

func (p *parser) run() error {
	for i := 0; i < len(p.lines); i++ {
		raw := p.lines[i]

		// `%%{ ... }%%` 指令块（可跨多行）：本包不解析配置，整块跳过。
		if trimmed := strings.TrimSpace(raw); strings.HasPrefix(trimmed, "%%{") {
			for i < len(p.lines) && !strings.Contains(p.lines[i], "}%%") {
				i++
			}
			continue
		}

		line := stripComment(raw)
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}

		if !p.seenHeader {
			if err := p.header(trimmed, i); err != nil {
				return err
			}
			continue
		}

		// 元数据行只允许出现在第一个节点之前（对齐上游
		// `"treeView-beta" TitleAndAccessibilities? nodes+=TreeNode*`）。
		if p.nodeCount == 0 {
			if val, ok := metadataAccColon(trimmed, "accTitle"); ok {
				p.d.AccTitle = val
				continue
			}
			if val, ok := metadataAccColon(trimmed, "accDescr"); ok {
				p.d.AccDescr = val
				continue
			}
			if tail, ok := metadataAccDescrBrace(trimmed); ok {
				next, err := p.readAccDescrBlock(tail, i)
				if err != nil {
					return err
				}
				i = next
				continue
			}
			if val, ok := metadataTitle(trimmed); ok {
				p.d.Title = val
				continue
			}
		}

		if err := p.row(raw, line, i); err != nil {
			return err
		}
	}
	if !p.seenHeader {
		return p.errAt(0, `expected "treeView-beta" header`)
	}
	return nil
}

func (p *parser) header(trimmed string, lineIdx int) error {
	fields := strings.Fields(trimmed)
	if len(fields) == 0 {
		return p.errAt(lineIdx, `expected "treeView-beta" header`)
	}
	if !isTreeViewKeyword(fields[0]) {
		return p.errAt(lineIdx, `expected "treeView-beta" header, got %q`, fields[0])
	}
	if len(fields) > 1 {
		return p.errAt(lineIdx, `unexpected text %q after the treeView keyword`, strings.TrimSpace(trimmed[len(fields[0]):]))
	}
	p.seenHeader = true
	return nil
}

// readAccDescrBlock 读取从 tail（`accDescr {` 之后的内容）开始的多行块，
// 返回块结束所在的正文行下标。
func (p *parser) readAccDescrBlock(tail string, start int) (int, error) {
	if idx := strings.IndexByte(tail, '}'); idx >= 0 {
		p.d.AccDescr = strings.TrimSpace(tail[:idx])
		return start, nil
	}
	var b strings.Builder
	b.WriteString(tail)
	for j := start + 1; j < len(p.lines); j++ {
		l := stripComment(p.lines[j])
		if idx := strings.IndexByte(l, '}'); idx >= 0 {
			b.WriteByte('\n')
			b.WriteString(l[:idx])
			p.d.AccDescr = strings.TrimSpace(b.String())
			return j, nil
		}
		b.WriteByte('\n')
		b.WriteString(l)
	}
	return start, p.errAt(start, "unterminated accDescr block")
}

// row 解析一行节点。
func (p *parser) row(raw, line string, lineIdx int) error {
	content := strings.TrimSpace(line)
	if content == "" {
		return nil
	}
	name, class, icon, hasIcon, desc, err := parseNodeContent(content)
	if err != nil {
		return p.errAt(lineIdx, "%v", err)
	}
	node := &Node{Name: name, Class: class, Icon: icon, HasIcon: hasIcon, Description: desc}
	if strings.HasSuffix(name, "/") {
		node.IsDir = true
		node.Name = strings.TrimSuffix(name, "/")
	}
	p.addNode(node, indentWidth(raw))
	return nil
}

// addNode 按缩进把节点挂到最近的、层级更小的节点之下，对应上游 db.ts 的
// addNode：任何节点都可以成为后续行的父节点。
func (p *parser) addNode(n *Node, indent int) {
	n.Level = indent
	for len(p.stack) > 0 && p.stack[len(p.stack)-1].level >= indent {
		p.stack = p.stack[:len(p.stack)-1]
	}
	if len(p.stack) == 0 {
		p.d.Roots = append(p.d.Roots, n)
	} else {
		parent := p.stack[len(p.stack)-1].node
		n.Parent = parent
		parent.Children = append(parent.Children, n)
	}
	p.stack = append(p.stack, stackEntry{node: n, level: indent})
	p.nodeCount++
}

// finish 建立合成根并设置深度。
func (p *parser) finish() {
	root := &Node{Name: "/", IsDir: true}
	root.Children = p.d.Roots
	for _, r := range p.d.Roots {
		r.Parent = root
	}
	p.d.Root = root
	assignDepth(root, 0)
}

func assignDepth(n *Node, depth int) {
	n.Depth = depth
	for _, c := range n.Children {
		assignDepth(c, depth+1)
	}
}

// parseNodeContent 解析一行节点内容，返回名字、类名、图标、描述。
//
// 名字可以是引号包裹的（`"my file"` / `'my file'`）或不带引号的裸名字；
// 裸名字一直延伸到第一个「空白 + 注解标记」（`:::` / `icon(` / `##`）。
// 注解可以任意顺序出现，`##` 描述会吞掉行尾剩余内容。
func parseNodeContent(content string) (name, class, icon string, hasIcon bool, desc string, err error) {
	var rest string
	if content[0] == '"' || content[0] == '\'' {
		q := content[0]
		idx := strings.IndexByte(content[1:], q)
		if idx < 0 {
			return "", "", "", false, "", fmt.Errorf("unterminated quoted node name")
		}
		name = content[1 : 1+idx]
		rest = content[2+idx:]
	} else {
		if strings.HasPrefix(content, ":::") || strings.HasPrefix(content, "icon(") || strings.HasPrefix(content, "##") {
			return "", "", "", false, "", fmt.Errorf("expected a node name, got %q", content)
		}
		idx := bareNameEnd(content)
		name = strings.TrimRight(content[:idx], " \t")
		rest = content[idx:]
	}
	if name == "" {
		return "", "", "", false, "", fmt.Errorf("empty node name")
	}

	rest = strings.TrimLeft(rest, " \t")
	for rest != "" {
		switch {
		case strings.HasPrefix(rest, ":::"):
			cls, tail, e := parseClassSelector(rest)
			if e != nil {
				return "", "", "", false, "", e
			}
			class = cls
			rest = strings.TrimLeft(tail, " \t")
		case strings.HasPrefix(rest, "icon("):
			val, tail, e := parseIconSelector(rest)
			if e != nil {
				return "", "", "", false, "", e
			}
			icon = val
			hasIcon = true
			rest = strings.TrimLeft(tail, " \t")
		case strings.HasPrefix(rest, "##"):
			desc = strings.TrimSpace(rest[2:])
			rest = ""
		default:
			return "", "", "", false, "", fmt.Errorf("unexpected text %q after the node name", rest)
		}
	}
	return name, class, icon, hasIcon, desc, nil
}

// bareNameEnd 返回裸名字的结束下标：第一个「空白 + 注解标记」的位置。
func bareNameEnd(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] != ' ' && s[i] != '\t' {
			continue
		}
		j := i
		for j < len(s) && (s[j] == ' ' || s[j] == '\t') {
			j++
		}
		if strings.HasPrefix(s[j:], ":::") || strings.HasPrefix(s[j:], "icon(") || strings.HasPrefix(s[j:], "##") {
			return i
		}
	}
	return len(s)
}

// parseClassSelector 解析 `:::className`，返回类名与剩余文本。
func parseClassSelector(s string) (class, tail string, err error) {
	rest := strings.TrimLeft(s[3:], " \t")
	end := 0
	for end < len(rest) && isClassChar(rest[end], end == 0) {
		end++
	}
	if end == 0 {
		return "", rest, fmt.Errorf("invalid class selector")
	}
	return rest[:end], rest[end:], nil
}

// parseIconSelector 解析 `icon(name)`，返回括号内的图标引用与剩余文本。
func parseIconSelector(s string) (icon, tail string, err error) {
	open := strings.IndexByte(s, '(')
	if open < 0 {
		return "", s, fmt.Errorf("invalid icon selector")
	}
	closeIdx := strings.IndexByte(s[open+1:], ')')
	if closeIdx < 0 {
		return "", s, fmt.Errorf("unterminated icon selector")
	}
	inner := s[open+1 : open+1+closeIdx]
	for _, r := range inner {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' || r == ':') {
			return "", s, fmt.Errorf("invalid icon reference %q", inner)
		}
	}
	return inner, s[open+1+closeIdx+1:], nil
}

func isClassChar(c byte, first bool) bool {
	if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' {
		return true
	}
	if first {
		return false
	}
	return c >= '0' && c <= '9' || c == '-'
}

// stripComment 去掉引号外第一个 `%%` 注释并裁掉行尾空白。若 `##` 描述标记
// 出现在 `%%` 之前，则 `%%` 属于描述正文，不当作注释。
func stripComment(s string) string {
	var quote byte
	commentAt, descAt := -1, -1
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			continue
		}
		if c == '#' && i+1 < len(s) && s[i+1] == '#' && descAt < 0 {
			descAt = i
			continue
		}
		if c == '%' && i+1 < len(s) && s[i+1] == '%' {
			commentAt = i
			break
		}
	}
	if commentAt >= 0 && (descAt < 0 || commentAt < descAt) {
		return strings.TrimRight(s[:commentAt], " \t")
	}
	return strings.TrimRight(s, " \t")
}

// indentWidth 返回行首缩进宽度：空格与 tab 各计 1。
func indentWidth(raw string) int {
	n := 0
	for n < len(raw) && (raw[n] == ' ' || raw[n] == '\t') {
		n++
	}
	return n
}

// metadataTitle 识别 `title <text>` 行，返回标题文本。
func metadataTitle(s string) (string, bool) {
	const kw = "title"
	if len(s) < len(kw) || !strings.EqualFold(s[:len(kw)], kw) {
		return "", false
	}
	if len(s) == len(kw) {
		return "", true
	}
	if s[len(kw)] != ' ' && s[len(kw)] != '\t' {
		return "", false
	}
	return strings.TrimSpace(s[len(kw):]), true
}

// metadataAccColon 识别 `accTitle: <text>` / `accDescr: <text>`。
func metadataAccColon(s, key string) (string, bool) {
	if len(s) < len(key) || !strings.EqualFold(s[:len(key)], key) {
		return "", false
	}
	rest := strings.TrimLeft(s[len(key):], " \t")
	if !strings.HasPrefix(rest, ":") {
		return "", false
	}
	return strings.TrimSpace(rest[1:]), true
}

// metadataAccDescrBrace 识别 `accDescr { ... }` 的开头，返回 `{` 之后的内容。
func metadataAccDescrBrace(s string) (string, bool) {
	const key = "accDescr"
	if len(s) < len(key) || !strings.EqualFold(s[:len(key)], key) {
		return "", false
	}
	rest := strings.TrimLeft(s[len(key):], " \t")
	if !strings.HasPrefix(rest, "{") {
		return "", false
	}
	return rest[1:], true
}
