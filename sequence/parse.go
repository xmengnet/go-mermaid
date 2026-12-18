package sequence

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// ParseError 是一条语法错误，并带有它来自的源码行（行号从 1 开始）。
type ParseError struct {
	// Line 是出错语句所在的行号，从 1 开始。
	Line int
	// Msg 说明期望看到的内容。
	Msg string
}

func (e *ParseError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("sequence: line %d: %s", e.Line, e.Msg)
	}
	return "sequence: " + e.Msg
}

// Parse 读取 Mermaid 时序图源码并返回其模型。
//
// 支持的语法记录在包文档中。无法识别的语句不会被忽略，而是以 *ParseError
// 连同行号一起报告，因此拼写错误永远不会悄悄丢掉内容。
func Parse(src string) (*Diagram, error) {
	p := &parser{
		d: &Diagram{
			Direction:       LeftToRight,
			AutonumberStart: 1,
			AutonumberStep:  1,
		},
		byID:    map[string]*Participant{},
		depth:   map[string]int{},
		inGroup: nil,
	}
	return p.d, p.run(src)
}

type parser struct {
	d       *Diagram
	byID    map[string]*Participant
	depth   map[string]int // 每个 participant 当前打开的激活条数量
	order   int
	onum    bool
	inGroup *Group
}

// frame 是一个尚未闭合的 "loop"/"alt"/... 块，或一个 "box" 分组。
type frame struct {
	line  int
	what  string
	block *Block
	group *Group
}

func (p *parser) next() int {
	p.order++
	return p.order
}

func (p *parser) run(src string) error {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	src = strings.ReplaceAll(src, "\r", "\n")

	var stack []frame
	inDirective := false

	lines := strings.Split(src, "\n")
	// YAML front matter 归调用方处理；这里跳过它，使从 markdown 文件里
	// 复制出来的图表依然能够解析。
	frontMatterEnd := -1
	if start := firstContentLine(lines); start >= 0 && strings.TrimSpace(lines[start]) == "---" {
		for i := start + 1; i < len(lines); i++ {
			if strings.TrimSpace(lines[i]) == "---" {
				frontMatterEnd = i
				break
			}
		}
	}

	for i, raw := range lines {
		line := i + 1
		if i <= frontMatterEnd {
			continue
		}
		if inDirective {
			if strings.Contains(raw, "}%%") {
				inDirective = false
			}
			continue
		}
		if j := strings.Index(raw, "%%{"); j >= 0 {
			// 一条 init 指令：跳过到它的结束标记 "}%%"，该标记可能位于
			// 后续行。
			if !strings.Contains(raw[j:], "}%%") {
				inDirective = true
			}
			raw = raw[:j]
		}
		body := stripComment(raw)
		for _, stmt := range splitStatements(body) {
			s := strings.TrimSpace(stmt)
			if s == "" {
				continue
			}
			if err := p.statement(s, line, &stack); err != nil {
				return err
			}
		}
	}
	if inDirective {
		return &ParseError{Line: len(strings.Split(src, "\n")), Msg: "unterminated %%{ ... }%% directive"}
	}
	if n := len(stack); n > 0 {
		return &ParseError{Line: stack[n-1].line, Msg: "unclosed " + stack[n-1].what + " (missing \"end\")"}
	}
	return nil
}

// stripComment 去掉 "#" 注释；mermaid 只在使用 ':' 引入标签之前识别注释。
// "#9829;" 这类实体并不是注释。
func stripComment(s string) string {
	head, tail := s, ""
	if c := strings.IndexByte(s, ':'); c >= 0 {
		head, tail = s[:c], s[c:]
	}
	for i := 0; i < len(head); i++ {
		if head[i] != '#' {
			continue
		}
		if _, n := entityAt(head, i); n > 0 {
			i += n - 1
			continue
		}
		return head[:i] + tail
	}
	return head + tail
}

// splitStatements 按 ';' 切分一行（mermaid 的词法分析器把 ';' 当作换行），
// 但会完整保留 "#9829;" 或 "&hearts;" 这类 HTML 实体。
func splitStatements(line string) []string {
	var out []string
	start := 0
	for i := 0; i < len(line); i++ {
		if line[i] != ';' {
			continue
		}
		if isEntityTail(line[:i]) {
			continue
		}
		out = append(out, line[start:i])
		start = i + 1
	}
	return append(out, line[start:])
}

func isEntityTail(prefix string) bool {
	for i := len(prefix) - 1; i >= 0 && i >= len(prefix)-10; i-- {
		c := prefix[i]
		switch {
		case c == '#':
			return i < len(prefix)-1
		case c == '&':
			return i < len(prefix)-1
		case c == '_' || c == 'x' || c == 'X' || (c >= '0' && c <= '9'),
			(c >= 'a' && c <= 'z'), (c >= 'A' && c <= 'Z'):
			continue
		default:
			return false
		}
	}
	return false
}

func firstContentLine(lines []string) int {
	for i, line := range lines {
		if strings.TrimSpace(line) != "" {
			return i
		}
	}
	return -1
}

// splitKeyword 切出第一个以空白分隔的词。
func splitKeyword(s string) (kw, rest string) {
	for i := 0; i < len(s); i++ {
		if s[i] == ' ' || s[i] == '\t' {
			return s[:i], strings.TrimLeft(s[i:], " \t")
		}
	}
	return s, ""
}

func (p *parser) statement(s string, line int, stack *[]frame) error {
	if strings.HasPrefix(s, "%%") {
		return nil // 注释行
	}
	kw, rest := splitKeyword(s)
	key := strings.ToLower(kw)
	key = strings.TrimSuffix(key, ":")

	// "Queue -->> Auth: text" 发出一条来自名为 Queue 的 participant 的消息，
	// 而不是声明一个 queue（队列）形状的 participant（关键字名本身也是
	// 合法的 participant id）。
	if start := arrowStart(s); start >= 0 && strings.EqualFold(strings.TrimSpace(s[:start]), kw) {
		return p.message(s, line, stack)
	}

	switch key {
	case "sequencediagram":
		return nil
	case "participant":
		return p.declare(KindParticipant, rest, line)
	case "actor":
		return p.declare(KindActor, rest, line)
	case "boundary":
		return p.declare(KindBoundary, rest, line)
	case "control":
		return p.declare(KindControl, rest, line)
	case "entity":
		return p.declare(KindEntity, rest, line)
	case "database":
		return p.declare(KindDatabase, rest, line)
	case "collections":
		return p.declare(KindCollections, rest, line)
	case "queue":
		return p.declare(KindQueue, rest, line)
	case "create":
		return p.create(rest, line)
	case "destroy":
		return p.destroy(rest, line)
	case "activate":
		return p.activation(Activate, rest, line, stack)
	case "deactivate":
		return p.activation(Deactivate, rest, line, stack)
	case "note":
		return p.note(rest, line, stack)
	case "autonumber":
		return p.autonumber(rest, line, stack)
	case "loop":
		return p.openBlock(BlockLoop, rest, line, stack)
	case "alt":
		return p.openBlock(BlockAlt, rest, line, stack)
	case "opt":
		return p.openBlock(BlockOpt, rest, line, stack)
	case "par":
		return p.openBlock(BlockPar, rest, line, stack)
	case "par_over":
		return p.openBlock(BlockParOver, rest, line, stack)
	case "rect":
		return p.openBlock(BlockRect, rest, line, stack)
	case "critical":
		return p.openBlock(BlockCritical, rest, line, stack)
	case "break":
		return p.openBlock(BlockBreak, rest, line, stack)
	case "else":
		return p.section("else", rest, line, stack)
	case "and":
		return p.section("and", rest, line, stack)
	case "option":
		return p.section("option", rest, line, stack)
	case "end":
		return p.close(stack, line)
	case "box":
		return p.openGroup(rest, line, stack)
	case "title":
		p.d.Title = normalizeText(strings.TrimSpace(rest))
		return nil
	case "acctitle", "accdescr":
		// 无障碍描述文本不影响图形。
		return nil
	case "links", "link", "properties", "details":
		// actor 的元数据不参与渲染；跳过它，让合法的图表仍能加载。
		return nil
	case "%%":
		return nil
	}
	if rest == "" && !strings.ContainsAny(s, "-<>") {
		return &ParseError{Line: line, Msg: fmt.Sprintf("unrecognised statement %q", s)}
	}
	return p.message(s, line, stack)
}

// --- participants（参与者）声明 ---------------------------------------------------------

func (p *parser) declare(kind ParticipantKind, rest string, line int) error {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return &ParseError{Line: line, Msg: "expected a participant name"}
	}
	if i := strings.Index(rest, "@{"); i >= 0 {
		// mermaid 的逐 participant 配置块；它携带的 shape/alias 会被忽略，
		// 以符合“不使用 HTML 标签”的目标。
		rest = strings.TrimSpace(rest[:i])
	}
	id, label := splitAlias(rest)
	if id == "" {
		return &ParseError{Line: line, Msg: "expected a participant name"}
	}
	if strings.ContainsAny(id, " \t") {
		return &ParseError{Line: line, Msg: fmt.Sprintf("participant name %q must not contain spaces (use \"as\" for a label)", id)}
	}
	return p.addParticipant(id, label, kind, line, false)
}

func (p *parser) create(rest string, line int) error {
	kw, tail := splitKeyword(strings.TrimSpace(rest))
	kind := KindParticipant
	switch strings.ToLower(kw) {
	case "participant":
		rest = tail
	case "actor":
		kind, rest = KindActor, tail
	case "boundary", "control", "entity", "database", "collections", "queue":
		kind, rest = kindOfKeyword(kw), tail
	default:
		// 没有关键字的 "create X" 写法。
		rest = strings.TrimSpace(rest)
	}
	if strings.TrimSpace(rest) == "" {
		return &ParseError{Line: line, Msg: "expected a participant name after \"create\""}
	}
	if i := strings.Index(rest, "@{"); i >= 0 {
		rest = strings.TrimSpace(rest[:i])
	}
	id, label := splitAlias(rest)
	if id == "" || strings.ContainsAny(id, " \t") {
		return &ParseError{Line: line, Msg: fmt.Sprintf("invalid participant name %q", id)}
	}
	if err := p.addParticipant(id, label, kind, line, true); err != nil {
		return err
	}
	p.byID[id].Created = true
	p.byID[id].createOrder = p.order + 1
	return nil
}

func (p *parser) destroy(rest string, line int) error {
	id := strings.TrimSpace(rest)
	if i := strings.Index(id, "@{"); i >= 0 {
		id = strings.TrimSpace(id[:i])
	}
	id, _ = splitAlias(id)
	if id == "" {
		return &ParseError{Line: line, Msg: "expected a participant name after \"destroy\""}
	}
	if err := p.addParticipant(id, "", KindParticipant, line, false); err != nil {
		return err
	}
	p.byID[id].Destroyed = true
	p.byID[id].destroyOrder = p.order + 1
	return nil
}

func kindOfKeyword(kw string) ParticipantKind {
	switch strings.ToLower(kw) {
	case "actor":
		return KindActor
	case "boundary":
		return KindBoundary
	case "control":
		return KindControl
	case "entity":
		return KindEntity
	case "database":
		return KindDatabase
	case "collections":
		return KindCollections
	case "queue":
		return KindQueue
	}
	return KindParticipant
}

func (p *parser) addParticipant(id, label string, kind ParticipantKind, line int, created bool) error {
	if old, ok := p.byID[id]; ok && old != nil {
		if label != "" {
			old.Label = unquote(normalizeText(label))
		}
		if old.Kind == KindParticipant && kind != KindParticipant {
			old.Kind = kind
		}
		if old.Line == 0 {
			old.Line = line
		}
		old.Created = old.Created || created
		return nil
	}
	pt := &Participant{
		ID:      id,
		Label:   unquote(normalizeText(label)),
		Kind:    kind,
		Group:   p.inGroup,
		Line:    line,
		Created: created,
	}
	if pt.Label == "" {
		pt.Label = id
	}
	p.byID[id] = pt
	p.d.Participants = append(p.d.Participants, pt)
	if _, ok := p.depth[id]; !ok {
		p.depth[id] = 0
	}
	return nil
}

// splitAlias 把 "alice as Alice Smith" 拆成 id 与标签。
func splitAlias(s string) (id, label string) {
	lower := strings.ToLower(s)
	for i := 0; i+2 <= len(lower); i++ {
		if lower[i] != 'a' || lower[i+1] != 's' {
			continue
		}
		leftOK := i > 0 && isSpaceByte(lower[i-1])
		rightOK := i+2 == len(lower) || isSpaceByte(lower[i+2])
		if leftOK && rightOK {
			return strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+2:])
		}
	}
	return strings.TrimSpace(s), ""
}

func isSpaceByte(b byte) bool { return b == ' ' || b == '\t' }

// --- messages（消息） -------------------------------------------------------------

func (p *parser) message(s string, line int, stack *[]frame) error {
	start := arrowStart(s)
	if start < 0 {
		return &ParseError{Line: line, Msg: fmt.Sprintf("unrecognised statement %q", s)}
	}
	from := strings.TrimSpace(s[:start])
	if strings.HasSuffix(from, "()") {
		// "A()->>B"：中心连接。这里丢弃 "()" 标记，于是它退化为一条普通
		// 的、来自 A 的消息（见包文档）。
		from = strings.TrimSpace(strings.TrimSuffix(from, "()"))
	}
	if from == "" {
		return &ParseError{Line: line, Msg: "message is missing its sender"}
	}
	if strings.ContainsAny(from, " \t") {
		return &ParseError{Line: line, Msg: fmt.Sprintf("sender %q must not contain spaces", from)}
	}

	kind, n, ok := matchArrow(s[start:])
	if !ok {
		return &ParseError{Line: line, Msg: fmt.Sprintf("unrecognised arrow in %q", s)}
	}
	rest := s[start+n:]

	mod := byte(0)
	switch {
	case strings.HasPrefix(rest, "+"):
		mod, rest = '+', rest[1:]
	case strings.HasPrefix(rest, "-"):
		mod, rest = '-', rest[1:]
	case strings.HasPrefix(rest, "()"):
		rest = rest[2:]
	}
	if strings.HasPrefix(rest, "()") {
		// "A->>()B"：接收方一侧的同一个标记。
		rest = rest[2:]
	}

	to, text := rest, ""
	if i := strings.IndexByte(rest, ':'); i >= 0 {
		to, text = rest[:i], rest[i+1:]
	}
	to = strings.TrimSpace(to)
	if to == "" {
		return &ParseError{Line: line, Msg: "message is missing its receiver"}
	}
	if strings.ContainsAny(to, " \t<>") {
		return &ParseError{Line: line, Msg: fmt.Sprintf("invalid receiver %q", to)}
	}
	label, wrap := parseText(text)

	if err := p.addParticipant(from, "", KindParticipant, 0, false); err != nil {
		return err
	}
	if err := p.addParticipant(to, "", KindParticipant, 0, false); err != nil {
		return err
	}

	m := &Message{
		From: from, To: to, Text: label, Kind: kind,
		Activate: mod == '+', Deactivate: mod == '-',
		Wrap: wrap, Order: p.next(), Line: line,
	}
	if err := p.appendItem(m, stack, line); err != nil {
		return err
	}
	p.d.Messages = append(p.d.Messages, m)

	if m.Activate {
		if err := p.activation(Activate, to, line, stack); err != nil {
			return err
		}
	}
	if m.Deactivate {
		if err := p.activation(Deactivate, from, line, stack); err != nil {
			return err
		}
	}
	return nil
}

// arrowStart 找出第一个可以作为箭头起点的字符。Mermaid 的 actor（参与者）名
// 里不能出现 '-'、'<'、'/'、'\' 或 ':'，所以其中最先出现的那个字符必然是
// 箭头的起点（反向半箭头以 '/'、'\' 开头）。
func arrowStart(s string) int {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '-', '<', '/', '\\':
			return i
		}
	}
	return -1
}

// arrows 按最长优先排序，因此 "->>" 会优先于 "->" 匹配。
var arrows = []struct {
	tok  string
	kind ArrowKind
}{
	{"<<-->>", ArrowBidirectionalDotted},
	{"<<->>", ArrowBidirectional},
	{"-->>", ArrowDotted},
	{"->>", ArrowSolid},
	{"-->", ArrowDottedOpen},
	{"->", ArrowSolidOpen},
	{"--x", ArrowDottedCross},
	{"-x", ArrowSolidCross},
	{"--)", ArrowDottedPoint},
	{"-)", ArrowSolidPoint},
	// 半箭头：可以接受，但绘制为普通的实线/虚线消息。
	{"--|\\", ArrowDotted},
	{"--|/", ArrowDotted},
	{"--\\\\", ArrowDotted},
	{"--//", ArrowDotted},
	{"-|\\", ArrowSolid},
	{"-|/", ArrowSolid},
	{"-\\\\", ArrowSolid},
	{"-//", ArrowSolid},
	{"\\|-", ArrowSolid},
	{"/|-", ArrowSolid},
	{"\\|--", ArrowDotted},
	{"/|--", ArrowDotted},
	{"\\\\--", ArrowDotted},
	{"//--", ArrowDotted},
	{"\\\\-", ArrowSolid},
	{"//-", ArrowSolid},
}

// sortedArrows 保存按最长优先排好序的表，因此 "\|--" 会优先于 "\|-" 匹配。
var sortedArrows = func() []struct {
	tok  string
	kind ArrowKind
} {
	out := append([]struct {
		tok  string
		kind ArrowKind
	}{}, arrows...)
	sort.SliceStable(out, func(i, j int) bool { return len(out[i].tok) > len(out[j].tok) })
	return out
}()

func matchArrow(s string) (ArrowKind, int, bool) {
	for _, a := range sortedArrows {
		if strings.HasPrefix(s, a.tok) {
			return a.kind, len(a.tok), true
		}
	}
	// 其余那些看起来仍像箭头的写法（"--"、"-<" 等）一律拒绝，
	// 并返回调用方给定的错误信息。
	return 0, 0, false
}

// --- notes（Note 注释） ----------------------------------------------------------------

func (p *parser) note(rest string, line int, stack *[]frame) error {
	lower := strings.ToLower(rest)
	placement := NoteOver
	body := ""
	switch {
	case strings.HasPrefix(lower, "left of"):
		placement, body = NoteLeftOf, rest[len("left of"):]
	case strings.HasPrefix(lower, "right of"):
		placement, body = NoteRightOf, rest[len("right of"):]
	case strings.HasPrefix(lower, "over"):
		placement, body = NoteOver, rest[len("over"):]
	default:
		return &ParseError{Line: line, Msg: "note must be followed by \"left of\", \"right of\" or \"over\""}
	}
	actorsPart, text := body, ""
	if i := strings.IndexByte(body, ':'); i >= 0 {
		actorsPart, text = body[:i], body[i+1:]
	}
	var ids []string
	for _, part := range strings.Split(actorsPart, ",") {
		id := strings.TrimSpace(part)
		if id == "" {
			continue
		}
		if strings.ContainsAny(id, " \t") {
			return &ParseError{Line: line, Msg: fmt.Sprintf("participant name %q must not contain spaces", id)}
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return &ParseError{Line: line, Msg: "note is missing its participant"}
	}
	if placement != NoteOver && len(ids) > 1 {
		return &ParseError{Line: line, Msg: "a note left of/right of takes exactly one participant"}
	}
	if len(ids) > 2 {
		return &ParseError{Line: line, Msg: "a note over takes at most two participants"}
	}
	label, wrap := parseText(text)
	for _, id := range ids {
		if err := p.addParticipant(id, "", KindParticipant, 0, false); err != nil {
			return err
		}
	}
	n := &Note{Placement: placement, Actors: ids, Text: label, Wrap: wrap, Order: p.next(), Line: line}
	if err := p.appendItem(n, stack, line); err != nil {
		return err
	}
	p.d.Notes = append(p.d.Notes, n)
	return nil
}

// --- activations（激活条） ----------------------------------------------------------

func (p *parser) activation(kind ActivationKind, rest string, line int, stack *[]frame) error {
	actor := strings.TrimSpace(rest)
	if actor == "" {
		return &ParseError{Line: line, Msg: "expected a participant name"}
	}
	if strings.ContainsAny(actor, " \t") {
		return &ParseError{Line: line, Msg: fmt.Sprintf("participant name %q must not contain spaces", actor)}
	}
	if err := p.addParticipant(actor, "", KindParticipant, 0, false); err != nil {
		return err
	}
	if kind == Deactivate {
		if p.depth[actor] < 1 {
			return &ParseError{Line: line, Msg: fmt.Sprintf("trying to deactivate participant %q, which is not active", actor)}
		}
		p.depth[actor]--
	} else {
		p.depth[actor]++
	}
	a := &Activation{Kind: kind, Actor: actor, Order: p.next(), Line: line}
	if err := p.appendItem(a, stack, line); err != nil {
		return err
	}
	return nil
}

// --- autonumber（自动编号） -----------------------------------------------------------

func (p *parser) autonumber(rest string, line int, stack *[]frame) error {
	rest = strings.TrimSpace(rest)
	n := &Numbering{On: true, Start: p.d.AutonumberStart, Step: p.d.AutonumberStep, Order: p.next(), Line: line}
	if rest != "" {
		if strings.EqualFold(rest, "off") {
			n.On = false
		} else {
			fields := strings.Fields(rest)
			start, err := strconv.ParseFloat(fields[0], 64)
			if err != nil {
				return &ParseError{Line: line, Msg: fmt.Sprintf("autonumber expects a number, \"off\" or nothing, got %q", rest)}
			}
			n.Start = start
			if len(fields) > 1 {
				step, err := strconv.ParseFloat(fields[1], 64)
				if err != nil {
					return &ParseError{Line: line, Msg: fmt.Sprintf("autonumber step must be a number, got %q", fields[1])}
				}
				n.Step = step
			} else {
				n.Step = 1
			}
			if len(fields) > 2 {
				return &ParseError{Line: line, Msg: "autonumber takes at most a start and a step"}
			}
		}
	}
	if n.On {
		p.d.Autonumber = true
		p.d.AutonumberStart = n.Start
		p.d.AutonumberStep = n.Step
	}
	return p.appendItem(n, stack, line)
}

// --- blocks（块结构） ---------------------------------------------------------------

func (p *parser) openBlock(kind BlockKind, rest string, line int, stack *[]frame) error {
	label := normalizeText(strings.TrimSpace(rest))
	b := &Block{Kind: kind, Order: p.next(), Line: line}
	if kind == BlockRect {
		b.Fill = strings.TrimSpace(rest)
		if b.Fill == "" {
			b.Fill = "rgba(128,128,128,0.5)"
		}
		b.Label = ""
	} else {
		b.Label = label
	}
	if err := p.appendItem(b, stack, line); err != nil {
		return err
	}
	p.d.Blocks = append(p.d.Blocks, b)
	*stack = append(*stack, frame{line: line, what: blockKeyword(kind), block: b})
	return nil
}

func blockKeyword(k BlockKind) string {
	switch k {
	case BlockLoop:
		return "loop"
	case BlockAlt:
		return "alt"
	case BlockOpt:
		return "opt"
	case BlockPar:
		return "par"
	case BlockParOver:
		return "par_over"
	case BlockRect:
		return "rect"
	case BlockCritical:
		return "critical"
	case BlockBreak:
		return "break"
	}
	return "block"
}

func (p *parser) section(kw, rest string, line int, stack *[]frame) error {
	n := len(*stack)
	if n == 0 || (*stack)[n-1].block == nil {
		switch kw {
		case "else":
			return &ParseError{Line: line, Msg: "\"else\" is only valid inside alt"}
		case "and":
			return &ParseError{Line: line, Msg: "\"and\" is only valid inside par"}
		default:
			return &ParseError{Line: line, Msg: "\"option\" is only valid inside critical"}
		}
	}
	b := (*stack)[n-1].block
	switch kw {
	case "else":
		if b.Kind != BlockAlt && b.Kind != BlockCritical {
			return &ParseError{Line: line, Msg: "\"else\" is only valid inside alt"}
		}
	case "and":
		if b.Kind != BlockPar && b.Kind != BlockParOver {
			return &ParseError{Line: line, Msg: "\"and\" is only valid inside par"}
		}
	case "option":
		if b.Kind != BlockCritical {
			return &ParseError{Line: line, Msg: "\"option\" is only valid inside critical"}
		}
	}
	s := &Section{Label: normalizeText(strings.TrimSpace(rest)), Order: p.next(), Line: line}
	b.Items = append(b.Items, s)
	b.Sections = append(b.Sections, s)
	return nil
}

func (p *parser) close(stack *[]frame, line int) error {
	n := len(*stack)
	if n == 0 {
		return &ParseError{Line: line, Msg: "\"end\" without a matching loop/alt/opt/par/rect/box"}
	}
	f := (*stack)[n-1]
	*stack = (*stack)[:n-1]
	if f.group != nil {
		p.inGroup = f.group.parent
	}
	return nil
}

func (p *parser) openGroup(rest string, line int, stack *[]frame) error {
	color, title := parseBoxData(rest)
	g := &Group{Fill: color, Label: unquote(normalizeText(title)), Order: p.next()}
	parent := p.inGroup
	g.parent = parent
	p.d.Groups = append(p.d.Groups, g)
	p.inGroup = g
	*stack = append(*stack, frame{line: line, what: "box", group: g})
	return nil
}

// parseBoxData 把 "rgb(230,240,255) Services" 拆成颜色与标题，
// 行为对应 sequenceDb.parseBoxData。
func parseBoxData(s string) (color, title string) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", ""
	}
	lower := strings.ToLower(s)
	for _, prefix := range []string{"rgba(", "rgb(", "hsla(", "hsl("} {
		if strings.HasPrefix(lower, prefix) {
			if end := strings.IndexByte(s, ')'); end >= 0 {
				return strings.TrimSpace(s[:end+1]), strings.TrimSpace(s[end+1:])
			}
			return "", s
		}
	}
	if s[0] == '#' {
		i := 1
		for i < len(s) && isHexByte(s[i]) {
			i++
		}
		return s[:i], strings.TrimSpace(s[i:])
	}
	first, rest := splitKeyword(s)
	if isColorWord(strings.ToLower(first)) {
		return first, strings.TrimSpace(rest)
	}
	return "", s
}

func isHexByte(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'a' && b <= 'f' || b >= 'A' && b <= 'F'
}

func isColorWord(w string) bool {
	switch w {
	case "aliceblue", "aqua", "beige", "black", "blue", "brown", "coral", "crimson",
		"cyan", "fuchsia", "gold", "gray", "grey", "green", "indigo", "ivory",
		"khaki", "lavender", "lime", "linen", "magenta", "maroon", "navy",
		"olive", "orange", "orchid", "pink", "plum", "purple", "red", "salmon",
		"silver", "snow", "tan", "teal", "tomato", "turquoise", "violet",
		"wheat", "white", "yellow":
		return true
	}
	return false
}

// --- shared（公共辅助） ---------------------------------------------------------------

func (p *parser) appendItem(it Item, stack *[]frame, line int) error {
	if n := len(*stack); n > 0 {
		f := (*stack)[n-1]
		if f.group != nil {
			return &ParseError{Line: line, Msg: "only participant statements may appear inside a box"}
		}
		f.block.Items = append(f.block.Items, it)
		return nil
	}
	p.d.Items = append(p.d.Items, it)
	return nil
}

// parseText 清理标签文本，并报告它是否带有 ":wrap:"。
func parseText(s string) (string, bool) {
	s = strings.TrimSpace(s)
	lower := strings.ToLower(s)
	wrap := false
	switch {
	case strings.HasPrefix(lower, ":wrap:"):
		wrap, s = true, s[len(":wrap:"):]
	case strings.HasPrefix(lower, "wrap:"):
		wrap, s = true, s[len("wrap:"):]
	case strings.HasPrefix(lower, ":nowrap:"):
		s = s[len(":nowrap:"):]
	case strings.HasPrefix(lower, "nowrap:"):
		s = s[len("nowrap:"):]
	}
	return normalizeText(strings.TrimSpace(s)), wrap
}

var lineBreaks = []string{"<br/>", "<br />", "<br>", "<BR/>", "<BR />", "<BR>"}

// unquote 去掉最外层的一对双引号，于是
// `participant A as "Alice Smith"` 的方框标签就是 "Alice Smith"。
func unquote(s string) string {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return strings.TrimSpace(s[1 : len(s)-1])
	}
	return s
}

// normalizeText 把 mermaid 的 <br> 换行标记转成换行符，并解码 mermaid 的
// 清理器所接受的 HTML 实体。
func normalizeText(s string) string {
	if s == "" {
		return ""
	}
	for _, br := range lineBreaks {
		s = strings.ReplaceAll(s, br, "\n")
	}
	replacer := strings.NewReplacer(
		"&amp;", "&",
		"&lt;", "<",
		"&gt;", ">",
		"&quot;", `"`,
		"&#39;", "'",
		"&nbsp;", " ",
	)
	return strings.ReplaceAll(decodeEntities(replacer.Replace(s)), "\\n", "\n")
}

// decodeEntities 替换 mermaid 清理器能够识别的数字实体与命名实体，
// 因此 "#9829; you!" 会渲染成 "♥ you!"。
func decodeEntities(s string) string {
	if !strings.ContainsAny(s, "#&") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == '#' || s[i] == '&' {
			if text, n := entityAt(s, i); n > 0 {
				b.WriteString(text)
				i += n
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

var namedEntities = map[string]string{
	"amp": "&", "apos": "'", "copy": "©", "deg": "°", "divide": "÷",
	"frac12": "½", "frac14": "¼", "frac34": "¾", "gt": ">", "hearts": "♥",
	"hellip": "…", "infin": "∞", "laquo": "«", "lt": "<", "mdash": "—",
	"micro": "µ", "nbsp": " ", "ndash": "–", "plusmn": "±", "quot": `"`,
	"raquo": "»", "reg": "®", "sup2": "²", "sup3": "³", "times": "×",
	"trade": "™",
}

// entityAt 解码从 s[i] 开始的一个实体，并返回它的字节长度。
func entityAt(s string, i int) (string, int) {
	if i >= len(s) {
		return "", 0
	}
	if s[i] == '#' {
		j := i + 1
		hex := false
		if j < len(s) && (s[j] == 'x' || s[j] == 'X') {
			hex, j = true, j+1
		}
		start := j
		for j < len(s) && isHexByte(s[j]) {
			j++
		}
		if j == start || j >= len(s) || s[j] != ';' {
			return "", 0
		}
		base := 10
		if hex {
			base = 16
		}
		v, err := strconv.ParseInt(s[start:j], base, 32)
		if err != nil || v <= 0 || v > 0x10FFFF {
			return "", 0
		}
		return string(rune(v)), j + 1 - i
	}
	if s[i] == '&' {
		if end := strings.IndexByte(s[i:], ';'); end > 1 && end <= 12 {
			if v, ok := namedEntities[s[i+1:i+end]]; ok {
				return v, end + 1
			}
		}
	}
	return "", 0
}
