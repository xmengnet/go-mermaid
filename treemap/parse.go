package treemap

import (
	"fmt"
	"strings"

	"github.com/xmengnet/go-mermaid/diagram"
)

// Parse 解析一份 Mermaid treemap 源码。
//
// 它先通过 diagram.StripFrontmatter 剥离 YAML front-matter 并把其中的
// title 存入 Diagram.Title；正文里的 `title` 语句会覆盖该标题。错误都
// 带从 1 开始的源码行号（已加回被 front-matter 占用的行数），并且不会
// panic。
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

	p := &parser{
		d: &Diagram{
			Title:   title,
			Classes: map[string]*ClassDef{},
		},
		lines:  strings.Split(body, "\n"),
		offset: offset,
	}
	if err := p.run(); err != nil {
		return nil, err
	}
	p.finish()
	return p.d, nil
}

type parser struct {
	d      *Diagram
	lines  []string
	offset int

	seenHeader bool
	stack      []stackEntry
}

type stackEntry struct {
	node  *Node
	level int
}

// errAt 返回指向 lineIdx（0 起始的正文行下标）所在源码行的 ParseError。
func (p *parser) errAt(lineIdx int, format string, args ...any) error {
	line := p.offset + lineIdx + 1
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

		// 元数据行（title / accTitle / accDescr）可以出现在任意位置，
		// 与上游 treemap.langium 的 `(TitleAndAccessibilities | TreemapRow)*`
		// 一致。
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

		// classDef 语句（允许带缩进）。
		if isClassDefLine(trimmed) {
			if err := p.classDefLine(trimmed, i); err != nil {
				return err
			}
			continue
		}

		if err := p.row(raw, line, i); err != nil {
			return err
		}
	}
	if !p.seenHeader {
		return p.errAt(0, `expected "treemap" header`)
	}
	return nil
}

func (p *parser) header(trimmed string, lineIdx int) error {
	fields := strings.Fields(trimmed)
	if len(fields) == 0 {
		return p.errAt(lineIdx, `expected "treemap" header`)
	}
	kw := strings.ToLower(fields[0])
	if kw != "treemap" && kw != "treemap-beta" {
		return p.errAt(lineIdx, `expected "treemap" header, got %q`, fields[0])
	}
	if len(fields) > 1 {
		return p.errAt(lineIdx, `unexpected text %q after the treemap keyword`, strings.TrimSpace(trimmed[len(fields[0]):]))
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

// row 解析一行节点（Section 或 Leaf）。
func (p *parser) row(raw, line string, lineIdx int) error {
	content := strings.TrimSpace(line)
	if content == "" {
		return nil
	}
	if content[0] != '"' && content[0] != '\'' {
		return p.errAt(lineIdx, "expected a quoted node name, got %q", content)
	}
	name, rest, ok := splitQuoted(content)
	if !ok {
		return p.errAt(lineIdx, "unterminated quoted node name")
	}

	node := &Node{Name: name}
	rest = strings.TrimSpace(rest)
	switch {
	case rest == "":
		// Section，没有数值。
	case strings.HasPrefix(rest, ":::"):
		cls, tail, err := parseClassSelector(rest)
		if err != nil {
			return p.errAt(lineIdx, "%v", err)
		}
		if strings.TrimSpace(tail) != "" {
			return p.errAt(lineIdx, "unexpected text %q after class selector", tail)
		}
		node.Class = cls
	case rest[0] == ':' || rest[0] == ',':
		rest = strings.TrimSpace(rest[1:])
		numStr, tail := splitNumber(rest)
		if numStr == "" {
			return p.errAt(lineIdx, "expected a number after the separator")
		}
		val, err := parseNumber(numStr)
		if err != nil {
			return p.errAt(lineIdx, "%v", err)
		}
		node.IsLeaf = true
		node.Value = val
		node.HasValue = true
		tail = strings.TrimSpace(tail)
		if strings.HasPrefix(tail, ":::") {
			cls, tail2, err := parseClassSelector(tail)
			if err != nil {
				return p.errAt(lineIdx, "%v", err)
			}
			if strings.TrimSpace(tail2) != "" {
				return p.errAt(lineIdx, "unexpected text %q after class selector", tail2)
			}
			node.Class = cls
		} else if tail != "" {
			return p.errAt(lineIdx, "unexpected text %q after the value", tail)
		}
	default:
		return p.errAt(lineIdx, "unexpected text %q after the node name", rest)
	}

	p.addNode(node, indentWidth(raw))
	return nil
}

// classDefLine 解析 `classDef name style...` 语句。
func (p *parser) classDefLine(content string, lineIdx int) error {
	rest := strings.TrimSpace(content[len("classDef"):])
	// 取出类名：上游 ID2 = [a-zA-Z_][a-zA-Z0-9_]*。
	end := 0
	for end < len(rest) && isIdentChar(rest[end], end == 0) {
		end++
	}
	if end == 0 {
		return p.errAt(lineIdx, "classDef needs a class name")
	}
	name := rest[:end]
	styleText := strings.TrimSpace(rest[end:])
	styleText = strings.TrimRight(styleText, "; \t")
	p.defineClass(name, styleText)
	return nil
}

// defineClass 把一条 classDef 合并进样式表，语义对齐上游 TreeMapDB.addClass：
// 逗号（除转义的 `\,` 以外）与分号都作为声明分隔符，同名 class 累加。
func (p *parser) defineClass(name, styleText string) {
	cd := p.d.Classes[name]
	if cd == nil {
		cd = &ClassDef{Name: name, Styles: map[string]string{}}
		p.d.Classes[name] = cd
	}
	for _, decl := range splitStyleDecls(styleText) {
		key, val, ok := strings.Cut(decl, ":")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		val = strings.TrimSpace(val)
		if key == "" || val == "" {
			continue
		}
		cd.Styles[key] = val
		switch key {
		case "fill":
			cd.Fill = val
		case "stroke":
			cd.Stroke = val
		case "color":
			cd.Color = val
		case "stroke-width":
			if f, ok := parsePixelValue(val); ok {
				cd.StrokeWidth = f
				cd.HasStrokeW = true
			}
		}
	}
}

// addNode 按缩进把节点挂到最近的、层级更小的 Section 之下，
// 对应上游 utils.ts 的 buildHierarchy。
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
	// 只有 Section 能成为后续行的父节点（Leaf 不入栈）。
	if !n.IsLeaf {
		p.stack = append(p.stack, stackEntry{node: n, level: indent})
	}
}

// finish 建立合成根、设置深度并汇总子树数值。
func (p *parser) finish() {
	root := &Node{Name: ""}
	root.Children = p.d.Roots
	for _, r := range p.d.Roots {
		r.Parent = root
	}
	p.d.Root = root
	assignDepth(root, 0)
	computeSum(root)
}

func assignDepth(n *Node, depth int) {
	n.Depth = depth
	for _, c := range n.Children {
		assignDepth(c, depth+1)
	}
}

// computeSum 按上游 d3 hierarchy.sum 的口径汇总数值：叶节点取自己的
// value（没有数值时视为 0），Section 取所有子节点之和。
func computeSum(n *Node) float64 {
	if len(n.Children) == 0 {
		if n.IsLeaf && n.HasValue {
			n.ValueSum = n.Value
		} else {
			n.ValueSum = 0
		}
		return n.ValueSum
	}
	sum := 0.0
	for _, c := range n.Children {
		sum += computeSum(c)
	}
	if n.IsLeaf && n.HasValue {
		sum += n.Value
	}
	n.ValueSum = sum
	return sum
}

// stripComment 去掉引号外第一个 `%%` 注释并裁掉行尾空白。
func stripComment(s string) string {
	var quote byte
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
		if c == '%' && i+1 < len(s) && s[i+1] == '%' {
			return strings.TrimRight(s[:i], " \t")
		}
	}
	return strings.TrimRight(s, " \t")
}

// indentWidth 返回行首缩进宽度：空格与 tab 各计 1（上游 INDENTATION
// 的长度口径）。
func indentWidth(raw string) int {
	n := 0
	for n < len(raw) && (raw[n] == ' ' || raw[n] == '\t') {
		n++
	}
	return n
}

// splitQuoted 从 s（首字符为引号）切出引号内的名字与剩余文本。
func splitQuoted(s string) (name, rest string, ok bool) {
	if len(s) == 0 {
		return "", "", false
	}
	q := s[0]
	if q != '"' && q != '\'' {
		return "", "", false
	}
	idx := strings.IndexByte(s[1:], q)
	if idx < 0 {
		return "", "", false
	}
	return s[1 : 1+idx], s[2+idx:], true
}

// parseClassSelector 解析 `:::className`，返回类名与剩余文本。
func parseClassSelector(s string) (class, tail string, err error) {
	if !strings.HasPrefix(s, ":::") {
		return "", s, fmt.Errorf("expected a class selector starting with :::")
	}
	rest := strings.TrimLeft(s[3:], " \t")
	end := 0
	for end < len(rest) && isIdentChar(rest[end], end == 0) {
		end++
	}
	if end == 0 {
		return "", rest, fmt.Errorf("invalid class selector")
	}
	return rest[:end], rest[end:], nil
}

// splitNumber 切出开头属于上游 NUMBER2 字符集 `[0-9_.,]` 的部分。
func splitNumber(s string) (num, tail string) {
	i := 0
	for i < len(s) {
		c := s[i]
		if c >= '0' && c <= '9' || c == '_' || c == '.' || c == ',' {
			i++
			continue
		}
		break
	}
	return s[:i], s[i:]
}

// splitStyleDecls 把 styleText 拆成声明列表：转义的 `\,` 先保护起来，
// 其余逗号与分号都作为分隔符（对应上游 TreeMapDB.addClass）。
func splitStyleDecls(s string) []string {
	const sentinel = "\x00"
	s = strings.ReplaceAll(s, `\,`, sentinel)
	s = strings.ReplaceAll(s, ",", ";")
	s = strings.ReplaceAll(s, sentinel, ",")
	var out []string
	for _, part := range strings.Split(s, ";") {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

// parsePixelValue 解析 `2px` 这样的长度值。
func parsePixelValue(s string) (float64, bool) {
	s = strings.TrimSpace(strings.TrimSuffix(strings.ToLower(strings.TrimSpace(s)), "px"))
	v, ok := parseFloat64(s)
	if !ok || v < 0 {
		return 0, false
	}
	return v, true
}

func isClassDefLine(s string) bool {
	const kw = "classDef"
	if len(s) < len(kw) || !strings.EqualFold(s[:len(kw)], kw) {
		return false
	}
	return len(s) == len(kw) || s[len(kw)] == ' ' || s[len(kw)] == '\t'
}

// isIdentChar 判断 c 是否可以出现在上游 ID2 标识符中。
func isIdentChar(c byte, first bool) bool {
	if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' {
		return true
	}
	return !first && c >= '0' && c <= '9'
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
