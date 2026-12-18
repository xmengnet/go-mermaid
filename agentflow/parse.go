package agentflow

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/xmengnet/go-mermaid/diagram"
)

// ParseError 是带 1 起始行号的 agentflow 语法错误。
type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("agentflow: line %d: %s", e.Line, e.Msg)
	}
	return "agentflow: " + e.Msg
}

// Parse 读取 Mermaid agentflow / agentflow-beta 源码。
//
// 解析是逐语句的：多行 `@{ ... }` 块会先合并成一条逻辑语句，
// 然后按关键字分派。frontmatter 的 title 存进 Diagram.Title，
// 行号始终是源文件里的绝对行号（含 frontmatter 偏移）。
func Parse(src string) (*Diagram, error) {
	body, title := diagram.StripFrontmatter(src)
	offset := strings.Count(src, "\n") - strings.Count(body, "\n")
	d := &Diagram{
		Title:      title,
		Direction:  diagram.TB,
		ClassDefs:  map[string]map[string]string{},
		LinkStyles: map[int]map[string]string{},
	}
	p := &parser{d: d}
	if err := p.run(body, offset); err != nil {
		return nil, err
	}
	p.finish()
	return d, nil
}

type parser struct {
	d     *Diagram
	stack []string // 容器 id 栈；空串表示 global 作用域
	lines []int    // 与 stack 对齐的起始行号，用于报告未闭合的容器
	anon  int
}

// run 逐条处理逻辑语句。base 是 frontmatter 占用的行数，
// 用来把行号还原成源文件里的绝对行号。
func (p *parser) run(src string, base int) error {
	lines := splitLogical(src, base)
	header := false
	for i := 0; i < len(lines); i++ {
		ln := lines[i]
		text := strings.TrimSpace(stripComments(ln.text))
		if text == "" {
			continue
		}
		if !header {
			word, rest := splitWord(text)
			if word != "agentflow" && word != "agentflow-beta" {
				return &ParseError{Line: ln.line, Msg: "expected agentflow or agentflow-beta header"}
			}
			header = true
			if rest != "" {
				dir, ok := parseDirection(rest)
				if !ok {
					return &ParseError{Line: ln.line, Msg: "unknown direction " + strconv.Quote(rest)}
				}
				p.d.Direction = dir
			}
			continue
		}
		// `accDescr {` 的多行形式：一直吃到 `}` 为止。
		if strings.HasPrefix(text, "accDescr") && strings.Contains(text, "{") && !strings.Contains(text, "}") {
			var b strings.Builder
			b.WriteString(text[strings.Index(text, "{")+1:])
			for i+1 < len(lines) {
				i++
				next := stripComments(lines[i].text)
				if k := strings.Index(next, "}"); k >= 0 {
					b.WriteString("\n")
					b.WriteString(next[:k])
					break
				}
				b.WriteString("\n")
				b.WriteString(next)
			}
			p.d.AccDescr = strings.TrimSpace(b.String())
			continue
		}
		if err := p.statement(text, ln.line); err != nil {
			return err
		}
	}
	if !header {
		return &ParseError{Line: base + 1, Msg: "expected agentflow or agentflow-beta header"}
	}
	if len(p.stack) > 0 {
		return &ParseError{Line: p.lines[len(p.lines)-1], Msg: "unterminated flow block, expected end"}
	}
	return nil
}

func (p *parser) statement(text string, line int) error {
	word, rest := splitWord(text)
	switch word {
	case "end":
		return p.closeContainer(line)
	case "flow":
		return p.openContainer(rest, line)
	case "global":
		p.stack = append(p.stack, "")
		p.lines = append(p.lines, line)
		return nil
	case "connector":
		return p.addConnector(rest, line)
	case "direction":
		dir, ok := parseDirection(rest)
		if !ok {
			return &ParseError{Line: line, Msg: "unknown direction " + strconv.Quote(rest)}
		}
		p.d.Direction = dir
		return nil
	case "style":
		return p.styleStatement(rest, line)
	case "classDef":
		return p.classDefStatement(rest, line)
	case "class":
		return p.classStatement(rest, line)
	case "linkStyle":
		return p.linkStyleStatement(rest, line)
	case "click":
		p.d.warn(fmt.Sprintf("line %d: click 语句未支持，已忽略", line))
		return nil
	}
	if v, ok := cutAcc(text, "accTitle"); ok {
		p.d.AccTitle = v
		return nil
	}
	if v, ok := cutAcc(text, "accDescr"); ok {
		p.d.AccDescr = v
		return nil
	}
	if strings.HasPrefix(text, "accDescr") {
		rest := strings.TrimSpace(text[len("accDescr"):])
		if strings.HasPrefix(rest, "{") {
			p.d.AccDescr = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(rest, "{"), "}"))
			return nil
		}
	}
	return p.parseChain(text, line)
}

// cutAcc 解析 `accTitle: xxx` 这类语句，返回冒号后的内容。
func cutAcc(text, kw string) (string, bool) {
	if !strings.HasPrefix(text, kw) {
		return "", false
	}
	rest := strings.TrimSpace(text[len(kw):])
	if !strings.HasPrefix(rest, ":") {
		return "", false
	}
	return strings.TrimSpace(rest[1:]), true
}

func (p *parser) currentContainer() string {
	if len(p.stack) == 0 {
		return ""
	}
	return p.stack[len(p.stack)-1]
}

func (p *parser) openContainer(rest string, line int) error {
	c := &Container{Depth: len(p.stack)}
	if rest == "" {
		p.anon++
		c.ID = fmt.Sprintf("flow-%d", p.anon)
	} else {
		sc := &scanner{s: rest, line: line}
		ref, err := p.parseNodeRef(sc)
		if err != nil {
			return err
		}
		sc.skipSpace()
		if !sc.eof() {
			return &ParseError{Line: line, Msg: "unexpected " + strconv.Quote(sc.s[sc.i:]) + " after flow header"}
		}
		c.ID = ref.id
		if ref.hasLabel {
			c.Title = ref.label
		}
		c.Metadata = ref.meta
	}
	if c.Title == "" {
		c.Title = c.ID
	}
	if v, ok := c.Metadata["view"]; ok && strings.EqualFold(v, "collapsed") {
		c.Collapsed = true
	}
	c.Parent = p.currentContainer()
	if p.d.containerByID(c.ID) != nil {
		return &ParseError{Line: line, Msg: "duplicate container id " + strconv.Quote(c.ID)}
	}
	p.d.Containers = append(p.d.Containers, c)
	p.stack = append(p.stack, c.ID)
	p.lines = append(p.lines, line)
	return nil
}

func (p *parser) closeContainer(line int) error {
	if len(p.stack) == 0 {
		return &ParseError{Line: line, Msg: "unexpected end"}
	}
	p.stack = p.stack[:len(p.stack)-1]
	p.lines = p.lines[:len(p.lines)-1]
	return nil
}

func (p *parser) addConnector(rest string, line int) error {
	if rest == "" {
		return &ParseError{Line: line, Msg: "connector 缺少 id"}
	}
	sc := &scanner{s: rest, line: line}
	ref, err := p.parseNodeRef(sc)
	if err != nil {
		return err
	}
	sc.skipSpace()
	if !sc.eof() {
		return &ParseError{Line: line, Msg: "unexpected " + strconv.Quote(sc.s[sc.i:]) + " after connector"}
	}
	c := p.d.connectorByID(ref.id)
	if c == nil {
		c = &Connector{ID: ref.id, Title: ref.id}
		p.d.Connectors = append(p.d.Connectors, c)
	}
	if ref.hasLabel {
		c.Title = ref.label
	}
	mergeMeta(&c.Metadata, ref.meta)
	// 连接器同时作为节点参与布局（上游把它放进 vertices）。
	n := p.d.nodeByID(ref.id)
	if n == nil {
		n = &Node{ID: ref.id, Container: p.currentContainer()}
		p.d.Nodes = append(p.d.Nodes, n)
	}
	n.Label = c.Title
	n.Shape = ShapeRoundedRect
	n.Kind = KindConnector
	return nil
}

func (p *parser) styleStatement(rest string, line int) error {
	id, styles := splitWord(rest)
	if id == "" {
		return &ParseError{Line: line, Msg: "style 缺少节点 id"}
	}
	props := parseStyles(styles)
	if n := p.d.nodeByID(id); n != nil {
		mergeMeta(&n.Styles, props)
		return nil
	}
	if c := p.d.containerByID(id); c != nil {
		mergeMeta(&c.Styles, props)
		return nil
	}
	p.d.warn(fmt.Sprintf("line %d: style 指向未知 id %q", line, id))
	return nil
}

func (p *parser) classDefStatement(rest string, line int) error {
	name, styles := splitWord(rest)
	if name == "" {
		return &ParseError{Line: line, Msg: "classDef 缺少类名"}
	}
	p.d.ClassDefs[name] = parseStyles(styles)
	return nil
}

func (p *parser) classStatement(rest string, line int) error {
	ids, name := splitWord(rest)
	if ids == "" || name == "" {
		return &ParseError{Line: line, Msg: "class 语句格式应为 `class id1,id2 name`"}
	}
	for _, id := range strings.Split(ids, ",") {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if n := p.d.nodeByID(id); n != nil {
			n.Class = name
			continue
		}
		p.d.warn(fmt.Sprintf("line %d: class 指向未知 id %q", line, id))
	}
	return nil
}

func (p *parser) linkStyleStatement(rest string, line int) error {
	idx, styles := splitWord(rest)
	if idx == "" {
		return &ParseError{Line: line, Msg: "linkStyle 缺少边序号"}
	}
	props := parseStyles(styles)
	if strings.EqualFold(idx, "default") {
		p.d.LinkStyles[-1] = props
		return nil
	}
	for _, part := range strings.Split(idx, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		n, err := strconv.Atoi(part)
		if err != nil {
			return &ParseError{Line: line, Msg: "linkStyle 序号不是整数: " + strconv.Quote(part)}
		}
		p.d.LinkStyles[n] = props
	}
	return nil
}

// finish 把 classDef 与 linkStyle 落到节点和边上。
func (p *parser) finish() {
	for _, n := range p.d.Nodes {
		if n.Class == "" {
			continue
		}
		def, ok := p.d.ClassDefs[n.Class]
		if !ok {
			continue
		}
		if n.Styles == nil {
			n.Styles = map[string]string{}
		}
		for k, v := range def {
			n.Styles[k] = v
		}
	}
	for i, e := range p.d.Edges {
		if s, ok := p.d.LinkStyles[i]; ok {
			if e.Styles == nil {
				e.Styles = map[string]string{}
			}
			for k, v := range s {
				e.Styles[k] = v
			}
		}
		if s, ok := p.d.LinkStyles[-1]; ok {
			if e.Styles == nil {
				e.Styles = map[string]string{}
			}
			for k, v := range s {
				if _, exists := e.Styles[k]; !exists {
					e.Styles[k] = v
				}
			}
		}
	}
}

// ── 节点与边 ────────────────────────────────────────────────────────────

type nodeRef struct {
	id       string
	label    string
	hasLabel bool
	shape    Shape
	hasShape bool
	class    string
	meta     map[string]string
	line     int
}

type linkRef struct {
	id       string
	semantic EdgeSemantic
	stroke   string
	marker   string
	label    string
	line     int
}

func (p *parser) parseChain(text string, line int) error {
	sc := &scanner{s: text, line: line}
	group, err := p.parseNodeGroup(sc)
	if err != nil {
		return err
	}
	// 没有连线的裸节点声明也要落到模型里（`id["label"]`、`id@{...}`）。
	for _, ref := range group {
		p.addNode(ref)
	}
	for {
		sc.skipSpace()
		if sc.eof() {
			break
		}
		link, ok, err := p.parseLink(sc)
		if err != nil {
			return err
		}
		if !ok {
			return &ParseError{Line: line, Msg: "unexpected " + strconv.Quote(sc.s[sc.i:])}
		}
		sc.skipSpace()
		next, err := p.parseNodeGroup(sc)
		if err != nil {
			return err
		}
		for _, from := range group {
			for _, to := range next {
				p.addEdge(from, to, link)
			}
		}
		group = next
	}
	return nil
}

func (p *parser) parseNodeGroup(sc *scanner) ([]*nodeRef, error) {
	var out []*nodeRef
	for {
		ref, err := p.parseNodeRef(sc)
		if err != nil {
			return nil, err
		}
		out = append(out, ref)
		sc.skipSpace()
		if sc.i < len(sc.s) && sc.s[sc.i] == '&' {
			sc.i++
			continue
		}
		break
	}
	return out, nil
}

func (p *parser) parseNodeRef(sc *scanner) (*nodeRef, error) {
	sc.skipSpace()
	id := sc.readID()
	if id == "" {
		return nil, &ParseError{Line: sc.line, Msg: "expected node id"}
	}
	ref := &nodeRef{id: id, line: sc.line}
loop:
	for {
		sc.skipSpace()
		if sc.eof() {
			break
		}
		switch sc.s[sc.i] {
		case '[':
			label, typ, err := sc.readSquareShape()
			if err != nil {
				return nil, err
			}
			ref.label, ref.hasLabel, ref.shape, ref.hasShape = label, true, shapeFromVertexType(typ), true
		case '(':
			label, typ, err := sc.readParenShape()
			if err != nil {
				return nil, err
			}
			ref.label, ref.hasLabel, ref.shape, ref.hasShape = label, true, shapeFromVertexType(typ), true
		case '{':
			label, typ, err := sc.readBraceShape()
			if err != nil {
				return nil, err
			}
			ref.label, ref.hasLabel, ref.shape, ref.hasShape = label, true, shapeFromVertexType(typ), true
		case '>':
			sc.i++
			raw, err := sc.readUntilClose("]")
			if err != nil {
				return nil, err
			}
			ref.label, ref.hasLabel, ref.shape, ref.hasShape = cleanLabel(raw), true, shapeFromVertexType("odd"), true
		case '@':
			if !sc.hasPrefix("@{") {
				break loop
			}
			meta, err := sc.readMetadata()
			if err != nil {
				return nil, err
			}
			ref.meta = meta
		case ':':
			if !sc.hasPrefix(":::") {
				break loop
			}
			sc.i += 3
			ref.class = sc.readID()
		default:
			break loop
		}
	}
	return ref, nil
}

func (p *parser) parseLink(sc *scanner) (*linkRef, bool, error) {
	sc.skipSpace()
	save := sc.i
	id := sc.readID()
	if id != "" && sc.i+1 < len(sc.s) && sc.s[sc.i] == '@' && sc.s[sc.i+1] == '-' {
		sc.i++ // 吃掉 `@`，留下 `-->` 之类的算子
	} else {
		sc.i = save
		id = ""
	}
	sc.skipSpace()
	l := &linkRef{id: id, line: sc.line}
	switch {
	case sc.hasPrefix("-->"):
		sc.i += 3
		l.semantic, l.stroke, l.marker = EdgeSequence, "normal", "arrow"
	case sc.hasPrefix("--x"):
		sc.i += 3
		l.semantic, l.stroke, l.marker = EdgeFailure, "normal", "cross"
	case sc.hasPrefix("-.-"):
		sc.i += 3
		if sc.hasPrefix(">") {
			sc.i++
		}
		l.semantic, l.stroke, l.marker = EdgeReference, "dotted", ""
	case sc.hasPrefix("--"):
		sc.i += 2
		label, term, err := sc.readEdgeLabel()
		if err != nil {
			return nil, false, err
		}
		l.label = label
		switch term {
		case "-->":
			l.semantic, l.stroke, l.marker = EdgeSequence, "normal", "arrow"
		case "--x":
			l.semantic, l.stroke, l.marker = EdgeFailure, "normal", "cross"
		default:
			return nil, false, &ParseError{Line: sc.line, Msg: "unterminated edge label"}
		}
	default:
		return nil, false, nil
	}
	// `-->|label|` 形式。
	save = sc.i
	sc.skipSpace()
	if sc.i < len(sc.s) && sc.s[sc.i] == '|' {
		sc.i++
		raw, err := sc.readUntilClose("|")
		if err != nil {
			return nil, false, err
		}
		l.label = cleanLabel(raw)
	} else {
		sc.i = save
	}
	return l, true, nil
}

func (p *parser) addEdge(from, to *nodeRef, l *linkRef) {
	fn := p.addNode(from)
	tn := p.addNode(to)
	fromID, toID := from.id, to.id
	if fn != nil {
		fromID = fn.ID
	}
	if tn != nil {
		toID = tn.ID
	}
	// 端点既不是节点也不是容器时无法连线（例如把元数据挂到边 id 上）。
	if fn == nil && p.d.containerByID(fromID) == nil {
		return
	}
	if tn == nil && p.d.containerByID(toID) == nil {
		return
	}
	p.d.Edges = append(p.d.Edges, &Edge{
		ID:       l.id,
		From:     fromID,
		To:       toID,
		Label:    l.label,
		Semantic: l.semantic,
		Stroke:   l.stroke,
		Marker:   l.marker,
	})
}

func (p *parser) addNode(ref *nodeRef) *Node {
	// 容器：`researcher@{ model: ... }` 这类语句把元数据挂到容器上。
	if c := p.d.containerByID(ref.id); c != nil {
		if ref.hasLabel {
			c.Title = ref.label
		}
		mergeMeta(&c.Metadata, ref.meta)
		if v, ok := c.Metadata["view"]; ok && strings.EqualFold(v, "collapsed") {
			c.Collapsed = true
		}
		return nil
	}
	// 连接器：元数据挂到连接器记录上。
	if c := p.d.connectorByID(ref.id); c != nil {
		if ref.hasLabel {
			c.Title = ref.label
		}
		mergeMeta(&c.Metadata, ref.meta)
		if n := p.d.nodeByID(ref.id); n != nil {
			n.Label = c.Title
			return n
		}
		return nil
	}
	// 边 id：`e1@{ instruction: ... }` 把元数据挂到边上。
	if e := p.d.EdgeByID(ref.id); e != nil && !ref.hasLabel && !ref.hasShape {
		mergeMeta(&e.Metadata, ref.meta)
		return nil
	}
	n := p.d.nodeByID(ref.id)
	if n == nil {
		n = &Node{ID: ref.id, Label: ref.id, Shape: ShapeRoundedRect, Container: p.currentContainer()}
		p.d.Nodes = append(p.d.Nodes, n)
	}
	if ref.hasLabel {
		n.Label = ref.label
	}
	if ref.hasShape {
		n.Shape = ref.shape
	}
	if ref.class != "" {
		n.Class = ref.class
	}
	mergeMeta(&n.Metadata, ref.meta)
	if v, ok := n.Metadata["shape"]; ok {
		if s, known := resolveShapeName(v); known {
			n.Shape = s
			if isRemovedShape(v) {
				p.d.warn(fmt.Sprintf("line %d: 形状 %q 在上游 v0.8.1 已移除，本移植仍按几何渲染", ref.line, v))
			}
		} else {
			p.d.warn(fmt.Sprintf("line %d: 未知形状 %q，已降级为 roundedRect", ref.line, v))
			n.Shape = ShapeRoundedRect
		}
	}
	if v, ok := n.Metadata["label"]; ok && v != "" {
		n.Label = v
	}
	n.Kind = kindFor(n.Shape, n.Metadata)
	return n
}

func mergeMeta(dst *map[string]string, src map[string]string) {
	if len(src) == 0 {
		return
	}
	if *dst == nil {
		*dst = make(map[string]string, len(src))
	}
	for k, v := range src {
		(*dst)[k] = v
	}
}

// ── 扫描器 ──────────────────────────────────────────────────────────────

type scanner struct {
	s    string
	i    int
	line int
}

func (sc *scanner) eof() bool { return sc.i >= len(sc.s) }

func (sc *scanner) skipSpace() {
	for sc.i < len(sc.s) && (sc.s[sc.i] == ' ' || sc.s[sc.i] == '\t') {
		sc.i++
	}
}

func (sc *scanner) hasPrefix(p string) bool { return strings.HasPrefix(sc.s[sc.i:], p) }

// readID 读一个节点 id。`-` 只在后面不是 `-`、`>`、`.` 时算 id 字符，
// 这样 `a-->b` 与 `a-.-b` 都能在 `a` 处断开（与上游 NODE_STRING 一致）。
func (sc *scanner) readID() string {
	start := sc.i
	for sc.i < len(sc.s) {
		c := sc.s[sc.i]
		if c == '-' {
			if sc.i+1 < len(sc.s) {
				switch sc.s[sc.i+1] {
				case '-', '>', '.':
					return sc.s[start:sc.i]
				}
			}
			sc.i++
			continue
		}
		if c == '&' {
			if sc.i+1 >= len(sc.s) || sc.s[sc.i+1] == ' ' || sc.s[sc.i+1] == '\t' {
				return sc.s[start:sc.i]
			}
			sc.i++
			continue
		}
		if c < utf8.RuneSelf {
			if !isASCIIIDChar(c) {
				return sc.s[start:sc.i]
			}
			sc.i++
			continue
		}
		r, size := utf8.DecodeRuneInString(sc.s[sc.i:])
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return sc.s[start:sc.i]
		}
		sc.i += size
	}
	return sc.s[start:sc.i]
}

func isASCIIIDChar(c byte) bool {
	switch {
	case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		return true
	}
	switch c {
	case '_', '.', '/', '+', '*', '?', '!', '#', '$', '%', '\'', '`', '\\', '=', '~':
		return true
	}
	return false
}

// readUntilClose 读到 close 为止（引号内的 close 不算），返回中间内容。
func (sc *scanner) readUntilClose(close string) (string, error) {
	start := sc.i
	var quote byte
	for sc.i < len(sc.s) {
		c := sc.s[sc.i]
		if quote != 0 {
			if c == '\\' && sc.i+1 < len(sc.s) {
				sc.i += 2
				continue
			}
			if c == quote {
				quote = 0
			}
			sc.i++
			continue
		}
		if c == '"' {
			quote = c
			sc.i++
			continue
		}
		if strings.HasPrefix(sc.s[sc.i:], close) {
			text := sc.s[start:sc.i]
			sc.i += len(close)
			return text, nil
		}
		sc.i++
	}
	return "", &ParseError{Line: sc.line, Msg: "unterminated " + strconv.Quote(close)}
}

// readSquareShape 读 `[...]` 家族，返回标签与上游的顶点类型名
// （`square`、`subroutine`、`cylinder`、`trapezoid` 等）。
func (sc *scanner) readSquareShape() (string, string, error) {
	sc.i++ // '['
	switch {
	case sc.hasPrefix("["):
		sc.i++
		raw, err := sc.readUntilClose("]]")
		if err != nil {
			return "", "", err
		}
		return cleanLabel(raw), "subroutine", nil
	case sc.hasPrefix("("):
		sc.i++
		raw, err := sc.readUntilClose(")]")
		if err != nil {
			return "", "", err
		}
		return cleanLabel(raw), "cylinder", nil
	case sc.hasPrefix("|"):
		sc.i++
		if _, err := sc.readUntilClose("|"); err != nil {
			return "", "", err
		}
		raw, err := sc.readUntilClose("]")
		if err != nil {
			return "", "", err
		}
		return cleanLabel(raw), "rect", nil
	case sc.hasPrefix("/"):
		sc.i++
		raw, err := sc.readUntilClose("]")
		if err != nil {
			return "", "", err
		}
		raw = strings.TrimSpace(raw)
		if strings.HasSuffix(raw, `\`) {
			return cleanLabel(strings.TrimSuffix(raw, `\`)), "lean_right", nil
		}
		return cleanLabel(strings.TrimSuffix(raw, "/")), "trapezoid", nil
	case sc.hasPrefix(`\`):
		sc.i++
		raw, err := sc.readUntilClose("]")
		if err != nil {
			return "", "", err
		}
		raw = strings.TrimSpace(raw)
		if strings.HasSuffix(raw, "/") {
			return cleanLabel(strings.TrimSuffix(raw, "/")), "lean_left", nil
		}
		return cleanLabel(strings.TrimSuffix(raw, `\`)), "inv_trapezoid", nil
	}
	raw, err := sc.readUntilClose("]")
	if err != nil {
		return "", "", err
	}
	return cleanLabel(raw), "square", nil
}

// readParenShape 读 `(...)` 家族，返回标签与上游的顶点类型名。
func (sc *scanner) readParenShape() (string, string, error) {
	sc.i++ // '('
	switch {
	case sc.hasPrefix("(("):
		sc.i += 2
		raw, err := sc.readUntilClose(")))")
		if err != nil {
			return "", "", err
		}
		return cleanLabel(raw), "doublecircle", nil
	case sc.hasPrefix("("):
		sc.i++
		raw, err := sc.readUntilClose("))")
		if err != nil {
			return "", "", err
		}
		return cleanLabel(raw), "circle", nil
	case sc.hasPrefix("["):
		sc.i++
		raw, err := sc.readUntilClose("])")
		if err != nil {
			return "", "", err
		}
		return cleanLabel(raw), "stadium", nil
	case sc.hasPrefix("-"):
		sc.i++
		raw, err := sc.readUntilClose("-)")
		if err != nil {
			return "", "", err
		}
		return cleanLabel(raw), "ellipse", nil
	}
	raw, err := sc.readUntilClose(")")
	if err != nil {
		return "", "", err
	}
	return cleanLabel(raw), "round", nil
}

// readBraceShape 读 `{...}` 家族，返回标签与上游的顶点类型名。
func (sc *scanner) readBraceShape() (string, string, error) {
	sc.i++ // '{'
	if sc.hasPrefix("{") {
		sc.i++
		raw, err := sc.readUntilClose("}}")
		if err != nil {
			return "", "", err
		}
		return cleanLabel(raw), "hexagon", nil
	}
	raw, err := sc.readUntilClose("}")
	if err != nil {
		return "", "", err
	}
	return cleanLabel(raw), "diamond", nil
}

func (sc *scanner) readMetadata() (map[string]string, error) {
	sc.i += 2 // '@{'
	raw, err := sc.readUntilClose("}")
	if err != nil {
		return nil, err
	}
	return parseMetadata(raw), nil
}

// readEdgeLabel 读到 `-->` 或 `--x` 为止，返回标签与终止算子。
func (sc *scanner) readEdgeLabel() (string, string, error) {
	start := sc.i
	var quote byte
	for sc.i < len(sc.s) {
		c := sc.s[sc.i]
		if quote != 0 {
			if c == '\\' && sc.i+1 < len(sc.s) {
				sc.i += 2
				continue
			}
			if c == quote {
				quote = 0
			}
			sc.i++
			continue
		}
		if c == '"' {
			quote = c
			sc.i++
			continue
		}
		if sc.hasPrefix("-->") {
			label := cleanLabel(sc.s[start:sc.i])
			sc.i += 3
			return label, "-->", nil
		}
		if sc.hasPrefix("--x") {
			label := cleanLabel(sc.s[start:sc.i])
			sc.i += 3
			return label, "--x", nil
		}
		sc.i++
	}
	return "", "", &ParseError{Line: sc.line, Msg: "unterminated edge label"}
}

// ── 文本工具 ────────────────────────────────────────────────────────────

var brRe = regexp.MustCompile(`(?i)<br\s*/?>`)

// cleanLabel 去掉包裹的引号或反引号，并把 `<br/>` 换成换行。
func cleanLabel(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 {
		q := s[0]
		if (q == '"' || q == '\'' || q == '`') && s[len(s)-1] == q {
			s = s[1 : len(s)-1]
		}
	}
	s = strings.ReplaceAll(s, `\"`, `"`)
	s = brRe.ReplaceAllString(s, "\n")
	return strings.TrimSpace(s)
}

func splitWord(s string) (string, string) {
	s = strings.TrimSpace(s)
	i := 0
	for i < len(s) && s[i] != ' ' && s[i] != '\t' {
		i++
	}
	return s[:i], strings.TrimSpace(s[i:])
}

func parseDirection(s string) (diagram.Direction, bool) {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "TB":
		return diagram.TB, true
	case "TD":
		return diagram.TD, true
	case "BT":
		return diagram.BT, true
	case "LR":
		return diagram.LR, true
	case "RL":
		return diagram.RL, true
	}
	return "", false
}

// ── 元数据与样式 ────────────────────────────────────────────────────────

// parseMetadata 把 `@{ ... }` 的内容解析成扁平的键值对。
// 单行逗号分隔与多行块两种写法都支持，行尾逗号会被忽略。
func parseMetadata(body string) map[string]string {
	out := map[string]string{}
	for _, entry := range splitTopLevel(body, ',', '\n') {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		k, v, ok := cutKeyValue(entry)
		if !ok {
			continue
		}
		out[k] = v
	}
	return out
}

func parseStyles(s string) map[string]string {
	out := map[string]string{}
	for _, part := range splitTopLevel(s, ',') {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		k, v, ok := cutKeyValue(part)
		if !ok {
			continue
		}
		out[strings.ToLower(k)] = v
	}
	return out
}

// splitTopLevel 按给定分隔符切分，引号内与括号内的分隔符不算。
func splitTopLevel(s string, seps ...byte) []string {
	isSep := func(c byte) bool {
		for _, sep := range seps {
			if c == sep {
				return true
			}
		}
		return false
	}
	var out []string
	var b strings.Builder
	depth := 0
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			b.WriteByte(c)
			if c == '\\' && i+1 < len(s) {
				i++
				b.WriteByte(s[i])
				continue
			}
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			quote = c
			b.WriteByte(c)
		case '{', '[', '(':
			depth++
			b.WriteByte(c)
		case '}', ']', ')':
			if depth > 0 {
				depth--
			}
			b.WriteByte(c)
		default:
			if depth == 0 && isSep(c) {
				out = append(out, b.String())
				b.Reset()
				continue
			}
			b.WriteByte(c)
		}
	}
	if strings.TrimSpace(b.String()) != "" {
		out = append(out, b.String())
	}
	return out
}

// cutKeyValue 在第一个引号外的冒号处切开 `key: value`。
func cutKeyValue(s string) (string, string, bool) {
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == '\\' {
				i++
				continue
			}
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			continue
		}
		if c == ':' {
			k := strings.TrimSpace(s[:i])
			v := strings.TrimSpace(s[i+1:])
			v = strings.Trim(v, `"'`)
			return k, v, k != ""
		}
	}
	return "", "", false
}

// ── 逻辑行切分与注释剥离 ────────────────────────────────────────────────

type logicalLine struct {
	text string
	line int
}

// splitLogical 把源码切成逻辑语句：`@{ ... }` 块内的换行会被保留，
// 使多行元数据成为同一条语句。base 是 frontmatter 占用的行数。
func splitLogical(src string, base int) []logicalLine {
	var out []logicalLine
	var buf strings.Builder
	start := base + 1
	line := base + 1
	depth := 0
	var quote byte
	for i := 0; i < len(src); i++ {
		c := src[i]
		if quote != 0 {
			buf.WriteByte(c)
			if c == '\\' && i+1 < len(src) {
				i++
				buf.WriteByte(src[i])
				continue
			}
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '\n':
			if depth > 0 {
				buf.WriteByte('\n')
				line++
				continue
			}
			out = append(out, logicalLine{text: buf.String(), line: start})
			buf.Reset()
			line++
			start = line
			continue
		case '"':
			quote = c
		case '\'':
			// 单引号只在元数据块里当引号用，避免把 `it's` 这类标签吞掉。
			if depth > 0 {
				quote = c
			}
		case '{':
			if depth > 0 {
				depth++
			} else if i > 0 && src[i-1] == '@' {
				depth = 1
			}
		case '}':
			if depth > 0 {
				depth--
			}
		}
		buf.WriteByte(c)
	}
	if strings.TrimSpace(buf.String()) != "" {
		out = append(out, logicalLine{text: buf.String(), line: start})
	}
	return out
}

// stripComments 去掉 `%%` 到行尾的注释；引号内与 `@{ ... }` 块内的 `%%`
// 是正文，保留。
func stripComments(s string) string {
	var b strings.Builder
	depth := 0
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			b.WriteByte(c)
			if c == '\\' && i+1 < len(s) {
				i++
				b.WriteByte(s[i])
				continue
			}
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '"':
			quote = c
			b.WriteByte(c)
			continue
		case '\'':
			if depth > 0 {
				quote = c
			}
			b.WriteByte(c)
			continue
		case '{':
			if depth > 0 {
				depth++
			} else if i > 0 && s[i-1] == '@' {
				depth = 1
			}
			b.WriteByte(c)
			continue
		case '}':
			if depth > 0 {
				depth--
			}
			b.WriteByte(c)
			continue
		case '%':
			if depth == 0 && i+1 < len(s) && s[i+1] == '%' {
				for i < len(s) && s[i] != '\n' {
					i++
				}
				if i < len(s) {
					b.WriteByte('\n')
				}
				continue
			}
		}
		b.WriteByte(c)
	}
	return b.String()
}
