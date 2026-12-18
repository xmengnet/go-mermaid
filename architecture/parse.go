package architecture

import (
	"fmt"
	"strings"

	"github.com/xmengnet/go-mermaid/diagram"
)

// ParseError 是带 1 起始行号的 architecture 语法错误。
type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("architecture: line %d: %s", e.Line, e.Msg)
	}
	return "architecture: " + e.Msg
}

// Parse 读取 Mermaid architecture-beta 源码。
//
// 开头的 YAML front-matter 会被剥离，其中的 title 写进 Diagram.Title；
// 正文里的 `title` / `accTitle` / `accDescr` 语句同样生效。语法错误一律
// 返回带行号的 *ParseError，不会 panic。
func Parse(src string) (*Diagram, error) {
	body, title := diagram.StripFrontmatter(src)
	d := &Diagram{Title: title}
	p := &parser{
		d:      d,
		groups: map[string]*Group{},
		nodes:  map[string]*Node{},
	}
	if err := p.run(body); err != nil {
		return nil, err
	}
	return d, nil
}

type parser struct {
	d      *Diagram
	groups map[string]*Group
	nodes  map[string]*Node
}

func (p *parser) run(src string) error {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	header := false
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(stripComment(lines[i]))
		if line == "" {
			continue
		}
		no := i + 1
		if !header {
			if !isHeader(line) {
				return &ParseError{no, "expected architecture-beta header"}
			}
			header = true
			continue
		}
		// accDescr { ... } 是唯一跨行的语句。
		if rest, ok := accDescrBlockStart(line); ok {
			parts := make([]string, 0, 2)
			if rest != "" {
				parts = append(parts, rest)
			}
			closed := strings.Contains(rest, "}")
			for !closed {
				i++
				if i >= len(lines) {
					return &ParseError{no, "unterminated accDescr block"}
				}
				seg := strings.TrimSpace(stripComment(lines[i]))
				if k := strings.Index(seg, "}"); k >= 0 {
					if s := strings.TrimSpace(seg[:k]); s != "" {
						parts = append(parts, s)
					}
					closed = true
					break
				}
				if seg != "" {
					parts = append(parts, seg)
				}
			}
			p.d.AccDescr = strings.Join(parts, " ")
			continue
		}
		if err := p.statement(line, no); err != nil {
			return err
		}
	}
	if !header {
		return &ParseError{1, "expected architecture-beta header"}
	}
	return nil
}

func (p *parser) statement(line string, no int) error {
	word, rest := splitWord(line)
	// `accTitle:` 这类语句的冒号紧贴关键字，先去掉再比较。
	switch strings.ToLower(strings.TrimSuffix(word, ":")) {
	case "title":
		p.d.Title = strings.TrimSpace(rest)
		return nil
	case "acctitle":
		p.d.AccTitle = trimColon(rest)
		return nil
	case "accdescr":
		p.d.AccDescr = trimColon(rest)
		return nil
	case "group":
		return p.parseGroup(rest, no)
	case "service":
		return p.parseService(rest, no)
	case "junction":
		return p.parseJunction(rest, no)
	case "align":
		return p.parseAlign(rest, no)
	}
	return p.parseEdge(line, no)
}

func (p *parser) parseGroup(rest string, no int) error {
	sc := &scanner{s: rest}
	sc.skipSpace()
	id, ok := sc.readID()
	if !ok {
		return &ParseError{no, "group needs an id"}
	}
	icon := ""
	if sc.peek() == '(' {
		v, ok := sc.readParen()
		if !ok {
			return &ParseError{no, "unterminated group icon"}
		}
		icon = v
	}
	title := ""
	if sc.peek() == '[' {
		v, ok := sc.readBracket()
		if !ok {
			return &ParseError{no, "unterminated group title"}
		}
		title = v
	}
	parent, err := sc.readIn(no)
	if err != nil {
		return err
	}
	if !sc.eof() {
		return &ParseError{no, fmt.Sprintf("unexpected %q after group %q", sc.rest(), id)}
	}
	if p.groups[id] != nil || p.nodes[id] != nil {
		return &ParseError{no, fmt.Sprintf("id %q is already in use", id)}
	}
	if parent != "" && p.groups[parent] == nil {
		return &ParseError{no, fmt.Sprintf("unknown group %q", parent)}
	}
	g := &Group{ID: id, Icon: icon, Title: title, In: parent, Line: no}
	p.groups[id] = g
	p.d.Groups = append(p.d.Groups, g)
	return nil
}

func (p *parser) parseService(rest string, no int) error {
	sc := &scanner{s: rest}
	sc.skipSpace()
	id, ok := sc.readID()
	if !ok {
		return &ParseError{no, "service needs an id"}
	}
	icon, iconText := "", ""
	if sc.peek() == '(' {
		v, ok := sc.readParen()
		if !ok {
			return &ParseError{no, "unterminated service icon"}
		}
		if s, quoted := unquote(v); quoted {
			iconText = s
		} else {
			icon = v
		}
	}
	title := ""
	if sc.peek() == '[' {
		v, ok := sc.readBracket()
		if !ok {
			return &ParseError{no, "unterminated service title"}
		}
		title = v
	}
	parent, err := sc.readIn(no)
	if err != nil {
		return err
	}
	if !sc.eof() {
		return &ParseError{no, fmt.Sprintf("unexpected %q after service %q", sc.rest(), id)}
	}
	if p.groups[id] != nil || p.nodes[id] != nil {
		return &ParseError{no, fmt.Sprintf("id %q is already in use", id)}
	}
	if parent != "" && p.groups[parent] == nil {
		return &ParseError{no, fmt.Sprintf("unknown group %q", parent)}
	}
	n := &Node{ID: id, Kind: Service, Icon: icon, IconText: iconText, Title: title, In: parent, Line: no}
	p.nodes[id] = n
	p.d.Services = append(p.d.Services, n)
	return nil
}

func (p *parser) parseJunction(rest string, no int) error {
	sc := &scanner{s: rest}
	sc.skipSpace()
	id, ok := sc.readID()
	if !ok {
		return &ParseError{no, "junction needs an id"}
	}
	parent, err := sc.readIn(no)
	if err != nil {
		return err
	}
	if !sc.eof() {
		return &ParseError{no, fmt.Sprintf("unexpected %q after junction %q", sc.rest(), id)}
	}
	if p.groups[id] != nil || p.nodes[id] != nil {
		return &ParseError{no, fmt.Sprintf("id %q is already in use", id)}
	}
	if parent != "" && p.groups[parent] == nil {
		return &ParseError{no, fmt.Sprintf("unknown group %q", parent)}
	}
	n := &Node{ID: id, Kind: Junction, In: parent, Line: no}
	p.nodes[id] = n
	p.d.Junctions = append(p.d.Junctions, n)
	return nil
}

func (p *parser) parseAlign(rest string, no int) error {
	sc := &scanner{s: rest}
	sc.skipSpace()
	word, ok := sc.readWord()
	if !ok {
		return &ParseError{no, `align needs "row" or "column"`}
	}
	row := false
	switch strings.ToLower(word) {
	case "row":
		row = true
	case "column":
		row = false
	default:
		return &ParseError{no, fmt.Sprintf(`align needs "row" or "column", got %q`, word)}
	}
	var members []string
	for {
		sc.skipSpace()
		if sc.eof() {
			break
		}
		id, ok := sc.readID()
		if !ok {
			return &ParseError{no, fmt.Sprintf("unexpected %q in align", sc.rest())}
		}
		members = append(members, id)
	}
	if len(members) < 2 {
		return &ParseError{no, "align needs at least two members"}
	}
	for _, m := range members {
		if p.nodes[m] == nil {
			return &ParseError{no, fmt.Sprintf("unknown service %q in align", m)}
		}
	}
	p.d.Alignments = append(p.d.Alignments, Alignment{Row: row, Members: members, Line: no})
	return nil
}

func (p *parser) parseEdge(line string, no int) error {
	sc := &scanner{s: line}
	sc.skipSpace()
	lhs, ok := sc.readID()
	if !ok {
		return &ParseError{no, fmt.Sprintf("unrecognized statement %q", strings.TrimSpace(line))}
	}
	e := &Edge{LHS: lhs, Line: no}
	sc.skipSpace()
	if sc.peek() == '{' {
		if !sc.consumeGroupModifier() {
			return &ParseError{no, `expected "{group}"`}
		}
		e.LHSGroup = true
	}
	sc.skipSpace()
	if sc.peek() != ':' {
		return &ParseError{no, fmt.Sprintf("unrecognized statement %q", strings.TrimSpace(line))}
	}
	sc.i++
	dir, ok := sc.readDir()
	if !ok {
		return &ParseError{no, "expected a port direction (L, R, T or B)"}
	}
	e.LHSDir = dir
	sc.skipSpace()
	if c := sc.peek(); c == '<' || c == '>' {
		e.LHSArrow = c
		sc.i++
	}
	sc.skipSpace()
	if sc.peek() != '-' {
		return &ParseError{no, `expected "--" between the two ports`}
	}
	sc.i++
	if sc.peek() == '-' {
		sc.i++
	} else {
		if sc.peek() != '[' {
			return &ParseError{no, `expected "--" or "-[label]-"`}
		}
		v, ok := sc.readBracket()
		if !ok {
			return &ParseError{no, "unterminated edge label"}
		}
		e.Title = v
		if sc.peek() != '-' {
			return &ParseError{no, `expected "-" after the edge label`}
		}
		sc.i++
	}
	sc.skipSpace()
	if c := sc.peek(); c == '<' || c == '>' {
		e.RHSArrow = c
		sc.i++
	}
	sc.skipSpace()
	dir, ok = sc.readDir()
	if !ok {
		return &ParseError{no, "expected a port direction (L, R, T or B)"}
	}
	e.RHSDir = dir
	if sc.peek() != ':' {
		return &ParseError{no, `expected ":" after the port direction`}
	}
	sc.i++
	sc.skipSpace()
	rhs, ok := sc.readID()
	if !ok {
		return &ParseError{no, "expected a target id"}
	}
	e.RHS = rhs
	sc.skipSpace()
	if sc.peek() == '{' {
		if !sc.consumeGroupModifier() {
			return &ParseError{no, `expected "{group}"`}
		}
		e.RHSGroup = true
	}
	if !sc.eof() {
		return &ParseError{no, fmt.Sprintf("unexpected %q at end of edge", sc.rest())}
	}
	if p.nodes[e.LHS] == nil {
		return &ParseError{no, fmt.Sprintf("unknown service %q", e.LHS)}
	}
	if p.nodes[e.RHS] == nil {
		return &ParseError{no, fmt.Sprintf("unknown service %q", e.RHS)}
	}
	if e.LHSGroup && p.nodes[e.LHS].In == "" {
		return &ParseError{no, fmt.Sprintf("service %q is not in a group", e.LHS)}
	}
	if e.RHSGroup && p.nodes[e.RHS].In == "" {
		return &ParseError{no, fmt.Sprintf("service %q is not in a group", e.RHS)}
	}
	p.d.Edges = append(p.d.Edges, e)
	return nil
}

// isHeader 判断一行是否是 architecture 头部。
func isHeader(line string) bool {
	word, _ := splitWord(line)
	switch strings.ToLower(word) {
	case "architecture-beta", "architecture":
		return true
	}
	return false
}

// accDescrBlockStart 识别 `accDescr {` 形式的跨行块，返回 `{` 之后的内容。
func accDescrBlockStart(line string) (string, bool) {
	if len(line) < len("accDescr") || !strings.EqualFold(line[:len("accDescr")], "accDescr") {
		return "", false
	}
	rest := strings.TrimSpace(line[len("accDescr"):])
	if !strings.HasPrefix(rest, "{") {
		return "", false
	}
	return strings.TrimSpace(rest[1:]), true
}

// stripComment 去掉行内 `%%` 注释（含 `%%{init: ...}%%` 指令）。
// 方括号/圆括号/花括号里的 `%%` 不算注释，避免误伤标题文字。
func stripComment(line string) string {
	depth := 0
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '[', '(', '{':
			depth++
		case ']', ')', '}':
			if depth > 0 {
				depth--
			}
		case '%':
			if depth == 0 && i+1 < len(line) && line[i+1] == '%' {
				return line[:i]
			}
		}
	}
	return line
}

// splitWord 把一行拆成首个单词与其余部分。
func splitWord(line string) (string, string) {
	line = strings.TrimSpace(line)
	for i := 0; i < len(line); i++ {
		if line[i] == ' ' || line[i] == '\t' {
			return line[:i], line[i+1:]
		}
	}
	return line, ""
}

// trimColon 去掉 `accTitle:` 这类语句里冒号前后的空白。
func trimColon(rest string) string {
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(rest), ":"))
}

// unquote 判断括号里的内容是否是带引号的字符串图标。
func unquote(v string) (string, bool) {
	if len(v) < 2 {
		return "", false
	}
	q := v[0]
	if (q != '"' && q != '\'') || v[len(v)-1] != q {
		return "", false
	}
	inner := v[1 : len(v)-1]
	var b strings.Builder
	for i := 0; i < len(inner); i++ {
		if inner[i] == '\\' && i+1 < len(inner) {
			i++
		}
		b.WriteByte(inner[i])
	}
	return b.String(), true
}

// scanner 是单行内的游标。
type scanner struct {
	s string
	i int
}

func (sc *scanner) eof() bool { return sc.i >= len(sc.s) }

func (sc *scanner) peek() byte {
	if sc.eof() {
		return 0
	}
	return sc.s[sc.i]
}

func (sc *scanner) skipSpace() {
	for !sc.eof() && (sc.s[sc.i] == ' ' || sc.s[sc.i] == '\t') {
		sc.i++
	}
}

func (sc *scanner) rest() string { return strings.TrimSpace(sc.s[sc.i:]) }

func isIDStart(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func isIDChar(c byte) bool { return isIDStart(c) || c == '-' }

// readID 读取一个标识符。上游 ID 不能以 '-' 结尾，这里把尾部连字符退回。
func (sc *scanner) readID() (string, bool) {
	if sc.eof() || !isIDStart(sc.s[sc.i]) {
		return "", false
	}
	start := sc.i
	for !sc.eof() && isIDChar(sc.s[sc.i]) {
		sc.i++
	}
	id := sc.s[start:sc.i]
	for strings.HasSuffix(id, "-") {
		id = id[:len(id)-1]
		sc.i--
	}
	if id == "" {
		return "", false
	}
	return id, true
}

// readWord 读取一串纯字母（用于 `in` / `row` / `column` / `group`）。
func (sc *scanner) readWord() (string, bool) {
	start := sc.i
	for !sc.eof() {
		c := sc.s[sc.i]
		if c < 'a' || c > 'z' {
			if c < 'A' || c > 'Z' {
				break
			}
		}
		sc.i++
	}
	if sc.i == start {
		return "", false
	}
	return sc.s[start:sc.i], true
}

// readParen 读取 `(...)` 里的图标名。
func (sc *scanner) readParen() (string, bool) {
	if sc.peek() != '(' {
		return "", false
	}
	sc.i++
	start := sc.i
	for !sc.eof() && sc.s[sc.i] != ')' {
		sc.i++
	}
	if sc.eof() {
		return "", false
	}
	v := sc.s[start:sc.i]
	sc.i++
	return strings.TrimSpace(v), true
}

// readBracket 读取 `[...]` 里的标题。只有内容以引号开头时才按引号解析，
// 与上游 ARCH_TITLE 的交替分支一致（`[It's fine]` 仍然合法）。
func (sc *scanner) readBracket() (string, bool) {
	if sc.peek() != '[' {
		return "", false
	}
	sc.i++
	if c := sc.peek(); c == '"' || c == '\'' {
		quote := c
		sc.i++
		var b strings.Builder
		for !sc.eof() {
			c := sc.s[sc.i]
			if c == '\\' && sc.i+1 < len(sc.s) {
				b.WriteByte(sc.s[sc.i+1])
				sc.i += 2
				continue
			}
			if c == quote {
				sc.i++
				if sc.peek() != ']' {
					return "", false
				}
				sc.i++
				return strings.TrimSpace(b.String()), true
			}
			b.WriteByte(c)
			sc.i++
		}
		return "", false
	}
	start := sc.i
	for !sc.eof() && sc.s[sc.i] != ']' {
		sc.i++
	}
	if sc.eof() {
		return "", false
	}
	v := sc.s[start:sc.i]
	sc.i++
	return strings.TrimSpace(v), true
}

// readDir 读取端口方向。
func (sc *scanner) readDir() (Direction, bool) {
	switch sc.peek() {
	case 'L':
		sc.i++
		return Left, true
	case 'R':
		sc.i++
		return Right, true
	case 'T':
		sc.i++
		return Top, true
	case 'B':
		sc.i++
		return Bottom, true
	}
	return 0, false
}

// readIn 读取可选的 `in 分组` 后缀。
func (sc *scanner) readIn(no int) (string, error) {
	sc.skipSpace()
	if sc.eof() {
		return "", nil
	}
	word, ok := sc.readWord()
	if !ok || !strings.EqualFold(word, "in") {
		return "", &ParseError{no, fmt.Sprintf("expected \"in\", got %q", sc.rest())}
	}
	sc.skipSpace()
	id, ok := sc.readID()
	if !ok {
		return "", &ParseError{no, "expected a group id after \"in\""}
	}
	return id, nil
}

// consumeGroupModifier 读取 `{group}` 修饰。
func (sc *scanner) consumeGroupModifier() bool {
	if sc.peek() != '{' {
		return false
	}
	sc.i++
	sc.skipSpace()
	word, ok := sc.readWord()
	if !ok || !strings.EqualFold(word, "group") {
		return false
	}
	sc.skipSpace()
	if sc.peek() != '}' {
		return false
	}
	sc.i++
	return true
}
