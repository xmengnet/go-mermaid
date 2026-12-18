package mindmap

import (
	"fmt"
	"strings"

	"github.com/xmengnet/go-mermaid/diagram"
)

// ParseError 是带 1 起始源码行号的 mindmap 语法错误。
type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("mindmap: line %d: %s", e.Line, e.Msg)
	}
	return "mindmap: " + e.Msg
}

// Parse 解析一份 Mermaid mindmap 源码。
//
// 先通过 diagram.StripFrontmatter 剥离 YAML front-matter 并把其中的
// title 存入 Diagram.Title；错误行号会加回被剥离的行数，因此始终指向
// 作者看到的原始行号。
func Parse(src string) (*Diagram, error) {
	src = strings.TrimPrefix(src, "\uFEFF")
	body, title := diagram.StripFrontmatter(src)

	// 计算被剥离掉的前置行数，让错误行号仍对应原始源码。
	offset := 0
	if body != src {
		offset = strings.Count(strings.ReplaceAll(src, "\r\n", "\n"), "\n") -
			strings.Count(body, "\n")
		if offset < 0 {
			offset = 0
		}
	}
	body = strings.ReplaceAll(body, "\r\n", "\n")
	p := &parser{
		d:      &Diagram{Title: title},
		lines:  strings.Split(body, "\n"),
		offset: offset,
	}
	if err := p.run(); err != nil {
		return nil, err
	}
	return p.d, nil
}

type parser struct {
	d      *Diagram
	lines  []string
	offset int

	seenHeader bool
	baseLevel  int
	// nodes 是已添加节点（深度优先前序），与 d.Nodes 指向同一批指针。
	nodes []*Node
}

// errAt 返回指向 lineIdx（0 起始的正文行下标）所在原始源码行的 ParseError。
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
		indent := leadingIndentWidth(raw)
		rest := raw[indent:]
		if strings.TrimSpace(rest) == "" {
			continue
		}
		// `%%{ ... }%%` 指令块（可跨多行）：只跳过，不解析其中的配置。
		if strings.HasPrefix(rest, "%%{") {
			next, err := p.skipDirective(i)
			if err != nil {
				return err
			}
			i = next - 1
			continue
		}
		// 行首（可带缩进）的 `%%` 注释。
		if strings.HasPrefix(rest, "%%") {
			continue
		}
		if !p.seenHeader {
			next, err := p.parseHeader(rest, i, indent)
			if err != nil {
				return err
			}
			i = next - 1
			continue
		}
		if handled, next, err := p.parseDirectiveLine(rest, i); handled || err != nil {
			if err != nil {
				return err
			}
			i = next - 1
			continue
		}
		next, err := p.parseStatementAt(i, indent, indent)
		if err != nil {
			return err
		}
		i = next - 1
	}
	if !p.seenHeader {
		return p.errAt(0, `expected "mindmap" header`)
	}
	return nil
}

// skipDirective 跳过从 start 行开始的 `%%{ ... }%%` 指令块（可跨多行），
// 返回下一条待处理行下标。
func (p *parser) skipDirective(start int) (int, error) {
	if strings.Contains(p.lines[start], "}%%") {
		return start + 1, nil
	}
	for i := start + 1; i < len(p.lines); i++ {
		if strings.Contains(p.lines[i], "}%%") {
			return i + 1, nil
		}
	}
	return len(p.lines), p.errAt(start, "unterminated %%%%{ ... }%%%% directive")
}

// parseHeader 处理首个有效行。返回下一个待处理行下标。
func (p *parser) parseHeader(rest string, lineIdx, indent int) (int, error) {
	const kw = "mindmap"
	if len(rest) < len(kw) || !strings.EqualFold(rest[:len(kw)], kw) {
		return lineIdx + 1, p.errAt(lineIdx, `expected "mindmap" header, got %q`, firstWord(rest))
	}
	p.seenHeader = true
	tail := rest[len(kw):]
	// 上游词法器把关键字后的空白当作 SPACELIST，即同一行节点的层级。
	ws := leadingIndentWidth(tail)
	tail = tail[ws:]
	if tail == "" || strings.HasPrefix(tail, "%%") {
		return lineIdx + 1, nil
	}
	return p.parseStatementAt(lineIdx, indent+len(kw)+ws, ws)
}

// parseDirectiveLine 处理装饰行（::icon / :::）与可访问性行。
// handled 为 false 时该行按普通节点语句解析。
func (p *parser) parseDirectiveLine(rest string, lineIdx int) (handled bool, next int, err error) {
	lower := strings.ToLower(strings.TrimSpace(rest))
	switch {
	case strings.HasPrefix(lower, "acctitle:"):
		p.d.AccTitle = strings.TrimSpace(rest[len("accTitle:"):])
		return true, lineIdx + 1, nil
	case strings.HasPrefix(lower, "accdescr:"):
		p.d.AccDescr = strings.TrimSpace(rest[len("accDescr:"):])
		return true, lineIdx + 1, nil
	case isAccDescrBlockLine(lower):
		body, end, blockErr := accDescrBlock(p.lines, lineIdx)
		if blockErr != nil {
			return true, lineIdx + 1, p.errAt(lineIdx, "%v", blockErr)
		}
		p.d.AccDescr = body
		return true, end + 1, nil
	case strings.HasPrefix(rest, ":::"):
		class := strings.TrimSpace(rest[len(":::"):])
		if class == "" {
			// 上游 `<CLASS>.+` 在空行时不产出 token，等同于忽略。
			return true, lineIdx + 1, nil
		}
		n := p.lastNode()
		if n == nil {
			return true, lineIdx + 1, p.errAt(lineIdx, "class decoration before any node")
		}
		n.Class = class
		return true, lineIdx + 1, nil
	case strings.HasPrefix(rest, "::icon("):
		body := rest[len("::icon("):]
		idx := strings.IndexByte(body, ')')
		if idx < 0 {
			return true, lineIdx + 1, p.errAt(lineIdx, "unterminated ::icon(")
		}
		icon := strings.TrimSpace(body[:idx])
		if err := p.checkTrailing(body[idx+1:], lineIdx); err != nil {
			return true, lineIdx + 1, err
		}
		if icon == "" {
			// 上游 `::icon()` 不会产出 ICON token，等同于没有装饰。
			return true, lineIdx + 1, nil
		}
		n := p.lastNode()
		if n == nil {
			return true, lineIdx + 1, p.errAt(lineIdx, "icon decoration before any node")
		}
		n.Icon = icon
		return true, lineIdx + 1, nil
	}
	return false, lineIdx + 1, nil
}

func (p *parser) lastNode() *Node {
	if len(p.nodes) == 0 {
		return nil
	}
	return p.nodes[len(p.nodes)-1]
}

// checkTrailing 校验节点或装饰结束后的行尾只允许空白与 `%%` 注释。
func (p *parser) checkTrailing(rest string, lineIdx int) error {
	rest = strings.TrimLeft(rest, " \t")
	if rest == "" || strings.HasPrefix(rest, "%%") {
		return nil
	}
	return p.errAt(lineIdx, "unexpected text after statement: %q", strings.TrimSpace(rest))
}

// parseStatementAt 从 lineIdx 的 col 列开始解析一条节点语句。
// 返回下一条待处理语句所在的行下标（描述可能跨多行）。
func (p *parser) parseStatementAt(lineIdx, col, level int) (int, error) {
	s := &scanner{lines: p.lines, li: lineIdx, col: col}
	node, err := p.parseNode(s)
	if err != nil {
		return lineIdx, err
	}
	if err := p.finishStatement(s); err != nil {
		return lineIdx, err
	}
	if err := p.addNode(level, node, lineIdx); err != nil {
		return lineIdx, err
	}
	return s.li + 1, nil
}

// addNode 把节点挂到最近一个层级更小的节点上，并实现上游的层级归一化：
// 首个节点为根（level 归零），之后 level 减去根的缩进。
func (p *parser) addNode(level int, n *Node, lineIdx int) error {
	if len(p.nodes) == 0 {
		p.baseLevel = level
		n.Level = 0
		n.IsRoot = true
		n.ID = 0
		p.nodes = append(p.nodes, n)
		p.d.Nodes = append(p.d.Nodes, n)
		p.d.Root = n
		return nil
	}
	n.Level = level - p.baseLevel
	parent := p.parentFor(n.Level)
	if parent == nil {
		return p.errAt(lineIdx,
			`There can be only one root. No parent could be found for (%q)`, n.Descr)
	}
	n.ID = len(p.nodes)
	parent.Children = append(parent.Children, n)
	p.nodes = append(p.nodes, n)
	p.d.Nodes = append(p.d.Nodes, n)
	return nil
}

// parentFor 返回最后一个 Level 小于 level 的节点（上游 getParent）。
func (p *parser) parentFor(level int) *Node {
	for i := len(p.nodes) - 1; i >= 0; i-- {
		if p.nodes[i].Level < level {
			return p.nodes[i]
		}
	}
	return nil
}

// 节点起始定界符，顺序对齐 mindmap.jison 的词法规则顺序。
var nodeStartTokens = []string{"-)", "(-", "))", ")", "((", "{{", "(", "["}

// 节点结束定界符，顺序对齐 mindmap.jison 的 <NODE> 词法规则顺序。
var nodeEndTokens = []string{"))", ")", "]", "}}", "(-", "-)", "((", "("}

func matchNodeStart(s *scanner) string {
	for _, tok := range nodeStartTokens {
		if s.hasPrefix(tok) {
			return tok
		}
	}
	return ""
}

func matchNodeEnd(s *scanner) string {
	for _, tok := range nodeEndTokens {
		if s.hasPrefix(tok) {
			return tok
		}
	}
	return ""
}

// shapeFor 复现上游 MindmapDB.getType(startStr, endStr)。
func shapeFor(start, end string) Shape {
	switch start {
	case "[":
		return ShapeRect
	case "(":
		if end == ")" {
			return ShapeRoundedRect
		}
		return ShapeCloud
	case "((":
		return ShapeCircle
	case ")":
		return ShapeCloud
	case "))":
		return ShapeBang
	case "{{":
		return ShapeHexagon
	}
	return ShapeDefault
}

// parseNode 解析一条节点语句（INITIAL 与 NODE 两个词法状态）。
func (p *parser) parseNode(s *scanner) (*Node, error) {
	startLine := s.li
	node := &Node{}
	var id string
	hasID := false
	startTok := matchNodeStart(s)
	if startTok != "" {
		s.skip(len(startTok))
	} else {
		idStr := s.readWhile(isNodeIDChar)
		if idStr == "" {
			ch := s.peek()
			if s.eof() {
				return nil, p.errAt(s.li, "unexpected end of input, expected node")
			}
			return nil, p.errAt(s.li, "unexpected character %q, expected node", string(ch))
		}
		id = strings.TrimSpace(idStr)
		hasID = true
		startTok = matchNodeStart(s)
		if startTok != "" {
			s.skip(len(startTok))
		}
	}
	if startTok == "" {
		// 纯文本节点：id 与标签相同，形状为无边框默认。
		node.NodeID = id
		node.Descr = id
		node.Shape = ShapeDefault
		return node, nil
	}
	descr, endTok, err := p.scanNodeBody(s, startLine)
	if err != nil {
		return nil, err
	}
	if !hasID {
		id = strings.TrimSpace(descr)
	}
	node.NodeID = id
	node.Descr = strings.TrimSpace(descr)
	node.Shape = shapeFor(startTok, endTok)
	return node, nil
}

// isNodeIDChar 对应上游 NODE_ID 的正则 `[^\(\[\n\)\{\}]+`。
func isNodeIDChar(c byte) bool {
	switch c {
	case '(', '[', '\n', ')', '{', '}':
		return false
	}
	return true
}

// scanNodeBody 解析 NODE 状态直到结束定界符，返回描述与结束定界符。
func (p *parser) scanNodeBody(s *scanner, startLine int) (string, string, error) {
	var b strings.Builder
	sawDescr := false
	for {
		if s.eof() {
			return "", "", p.errAt(startLine, "unterminated node description")
		}
		// 1. Markdown 字符串：["` ... `"]
		if s.hasPrefix("\"`") {
			s.skip(2)
			content, err := p.readUntil(s, "`\"", startLine, "markdown string")
			if err != nil {
				return "", "", err
			}
			b.WriteString(content)
			sawDescr = true
			continue
		}
		// 2. 普通引号字符串：["..."]
		if s.hasPrefix("\"") {
			s.skip(1)
			content, err := p.readUntil(s, "\"", startLine, "quoted description")
			if err != nil {
				return "", "", err
			}
			b.WriteString(content)
			sawDescr = true
			continue
		}
		// 3. 结束定界符
		if tok := matchNodeEnd(s); tok != "" {
			s.skip(len(tok))
			if !sawDescr {
				return "", "", p.errAt(startLine, "expected node description")
			}
			return b.String(), tok, nil
		}
		// 4. 其余描述文字（上游 NODE_DESCR 的 [^\)\]\(\}]+ 也包含换行）。
		ch := s.peek()
		switch ch {
		case ')', ']', '(', '}':
			return "", "", p.errAt(s.li, "unexpected character %q in node description", string(ch))
		case '\n':
			b.WriteByte('\n')
			sawDescr = true
			s.advance()
		default:
			b.WriteByte(ch)
			sawDescr = true
			s.advance()
		}
	}
}

// readUntil 读取直到 closer（可跨行），返回中间内容。
func (p *parser) readUntil(s *scanner, closer string, startLine int, what string) (string, error) {
	var b strings.Builder
	for {
		if s.eof() {
			return "", p.errAt(startLine, "unterminated %s", what)
		}
		if s.hasPrefix(closer) {
			s.skip(len(closer))
			return b.String(), nil
		}
		ch := s.peek()
		b.WriteByte(ch)
		if ch == '\n' {
			s.advance()
			continue
		}
		s.advance()
	}
}

// finishStatement 校验节点结束后同行只剩空白或 `%%` 注释。
func (p *parser) finishStatement(s *scanner) error {
	for !s.eof() {
		ch := s.peek()
		if ch == ' ' || ch == '\t' {
			s.advance()
			continue
		}
		break
	}
	if s.eof() || s.peek() == '\n' {
		return nil
	}
	rest := s.restOfLine()
	if strings.HasPrefix(rest, "%%") {
		return nil
	}
	return p.errAt(s.li, "unexpected text after statement: %q", strings.TrimSpace(rest))
}

// scanner 在按行切分的正文上逐字符推进；换行是普通字符（peek 返回 '\n'），
// 越过最后一行后 eof() 为真。
type scanner struct {
	lines []string
	li    int
	col   int
}

func (s *scanner) eof() bool { return s.li >= len(s.lines) }

func (s *scanner) peek() byte {
	if s.eof() {
		return 0
	}
	line := s.lines[s.li]
	if s.col >= len(line) {
		return '\n'
	}
	return line[s.col]
}

func (s *scanner) advance() {
	if s.eof() {
		return
	}
	if s.col >= len(s.lines[s.li]) {
		s.li++
		s.col = 0
		return
	}
	s.col++
}

func (s *scanner) hasPrefix(tok string) bool {
	if s.eof() {
		return false
	}
	line := s.lines[s.li]
	if s.col+len(tok) > len(line) {
		return false
	}
	return line[s.col:s.col+len(tok)] == tok
}

func (s *scanner) skip(n int) {
	for i := 0; i < n; i++ {
		s.advance()
	}
}

func (s *scanner) readWhile(ok func(byte) bool) string {
	if s.eof() {
		return ""
	}
	line := s.lines[s.li]
	start := s.col
	for s.col < len(line) && ok(line[s.col]) {
		s.col++
	}
	return line[start:s.col]
}

func (s *scanner) restOfLine() string {
	if s.eof() {
		return ""
	}
	line := s.lines[s.li]
	if s.col >= len(line) {
		return ""
	}
	return line[s.col:]
}

// leadingIndentWidth 返回行首空格/tab 的个数（每个字符计 1，对齐上游
// SPACELIST 的 `$1.length`）。
func leadingIndentWidth(s string) int {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return i
}

func firstWord(s string) string {
	if f := strings.Fields(s); len(f) > 0 {
		return f[0]
	}
	return ""
}

// isAccDescrBlockLine 报告一行（已转小写并去掉外层空白）是否开启了
// 多行 accDescr 块。关键字后必须是空白或 `{`，避免误吞以 accDescr 开头的
// 普通节点。
func isAccDescrBlockLine(lower string) bool {
	const kw = "accdescr"
	if !strings.HasPrefix(lower, kw) {
		return false
	}
	return strings.HasPrefix(strings.TrimLeft(lower[len(kw):], " \t"), "{")
}

// accDescrBlock 从 start 行读取 `accDescr { ... }` 块，返回块内文本与
// 结束行下标。
func accDescrBlock(lines []string, start int) (string, int, error) {
	line := lines[start]
	open := strings.Index(line, "{")
	if open < 0 {
		return "", start, fmt.Errorf("expected '{' after accDescr")
	}
	body := line[open+1:]
	var parts []string
	if closeIdx := strings.Index(body, "}"); closeIdx >= 0 {
		if s := strings.TrimSpace(body[:closeIdx]); s != "" {
			parts = append(parts, s)
		}
		return strings.TrimSpace(strings.Join(parts, "\n")), start, nil
	}
	if s := strings.TrimSpace(body); s != "" {
		parts = append(parts, s)
	}
	for i := start + 1; i < len(lines); i++ {
		if closeIdx := strings.Index(lines[i], "}"); closeIdx >= 0 {
			if s := strings.TrimSpace(lines[i][:closeIdx]); s != "" {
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
