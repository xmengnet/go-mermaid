package requirement

import (
	"fmt"
	"regexp"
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
		return fmt.Sprintf("requirement: line %d: %s", e.Line, e.Msg)
	}
	return "requirement: " + e.Msg
}

// Parse 解析一张 Mermaid 需求图（requirementDiagram）。
//
// 每个错误都会带上它所在的源码行号（从 1 开始）。
func Parse(src string) (*Diagram, error) {
	body, title := diagram.StripFrontmatter(src)
	d := &Diagram{
		Title:        title,
		Direction:    diagram.TB,
		StyleClasses: map[string]*StyleClass{},
		Styles:       map[string][]string{},
		ClassAssign:  map[string][]string{},
		reqIndex:     map[string]*Requirement{},
		elIndex:      map[string]*Element{},
	}
	p := &parser{d: d, lines: strings.Split(body, "\n")}
	if err := p.header(); err != nil {
		return nil, err
	}
	if err := p.run(); err != nil {
		return nil, err
	}
	return d, nil
}

// parser 逐行消费源码。行号一律由 p.line() 给出（1 起始）。
type parser struct {
	d     *Diagram
	lines []string
	i     int
}

func (p *parser) line() int { return p.i + 1 }

// header 跳过空行与注释，要求第一条有效语句是 `requirementDiagram`。
func (p *parser) header() error {
	for ; p.i < len(p.lines); p.i++ {
		s := strings.TrimSpace(p.lines[p.i])
		if s == "" || isComment(s) {
			continue
		}
		if !strings.EqualFold(s, "requirementDiagram") {
			return &ParseError{p.line(), `expected "requirementDiagram" header`}
		}
		p.i++
		return nil
	}
	return &ParseError{0, `missing "requirementDiagram" header`}
}

// run 处理头部之后的所有语句。
func (p *parser) run() error {
	for ; p.i < len(p.lines); p.i++ {
		s := strings.TrimSpace(p.lines[p.i])
		if s == "" || isComment(s) {
			continue
		}
		if err := p.statement(s); err != nil {
			return err
		}
	}
	return nil
}

func (p *parser) statement(s string) error {
	low := strings.ToLower(s)
	switch {
	case low == "requirementdiagram":
		// 重复的头部：上游会报语法错误，这里直接忽略。
		return nil
	case hasKeyword(low, "acctitle"):
		p.d.Title = trimValue(s[len("accTitle"):])
		return nil
	case hasKeyword(low, "accdescr"):
		return p.accDescr(s)
	case hasKeyword(low, "title"):
		p.d.Title = strings.TrimSpace(s[len("title"):])
		return nil
	case hasKeyword(low, "direction"):
		return p.direction(s)
	case hasKeyword(low, "style"):
		return p.styleStatement(s)
	case hasKeyword(low, "classdef"):
		return p.classDef(s)
	case hasKeyword(low, "class"):
		return p.classStatement(s)
	}
	if kind, rest, ok := requirementKeyword(s); ok {
		return p.requirementBlock(kind, rest)
	}
	if rest, ok := keyword(s, "element"); ok {
		return p.elementBlock(rest)
	}
	if i := strings.Index(s, ":::"); i >= 0 && !strings.Contains(s, " - ") && !strings.Contains(s, "<-") {
		// `A:::cls1,cls2` 形式的类赋值。
		name := unquote(strings.TrimSpace(s[:i]))
		if name == "" {
			return &ParseError{p.line(), "missing name before ':::'"}
		}
		p.d.ClassAssign[name] = append(p.d.ClassAssign[name], splitList(s[i+3:])...)
		return nil
	}
	return p.relationship(s)
}

// accDescr 处理 `accDescr: text` 与 `accDescr { ... }` 两种写法。
func (p *parser) accDescr(s string) error {
	rest := strings.TrimSpace(s[len("accDescr"):])
	if !strings.HasPrefix(rest, "{") {
		p.d.Description = trimValue(rest)
		return nil
	}
	start := p.line()
	var body []string
	for p.i++; p.i < len(p.lines); p.i++ {
		t := strings.TrimSpace(p.lines[p.i])
		if t == "}" {
			p.d.Description = strings.TrimSpace(strings.Join(body, "\n"))
			return nil
		}
		body = append(body, t)
	}
	return &ParseError{start, "unterminated accDescr block"}
}

func (p *parser) direction(s string) error {
	switch strings.ToUpper(strings.TrimSpace(s[len("direction"):])) {
	case "TB", "TD":
		p.d.Direction = diagram.TB
	case "BT":
		p.d.Direction = diagram.BT
	case "LR":
		p.d.Direction = diagram.LR
	case "RL":
		p.d.Direction = diagram.RL
	default:
		return &ParseError{p.line(), fmt.Sprintf("unknown direction %q", strings.TrimSpace(s[len("direction"):]))}
	}
	return nil
}

// requirementBlock 解析 `requirement <name> { ... }` 一类的需求块。
func (p *parser) requirementBlock(kind RequirementType, rest string) error {
	name, classes, err := p.blockHeader(rest)
	if err != nil {
		return err
	}
	req := &Requirement{Name: name, Type: kind, Classes: classes}
	body, err := p.readBody()
	if err != nil {
		return err
	}
	for _, ln := range body {
		key, val, ok := strings.Cut(ln.text, ":")
		if !ok {
			return &ParseError{ln.no, fmt.Sprintf("expected \"key: value\" in requirement body, got %q", ln.text)}
		}
		val = unquote(strings.TrimSpace(val))
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "id":
			req.ID = val
		case "text":
			req.Text = val
		case "risk":
			risk, ok := parseRisk(val)
			if !ok {
				return &ParseError{ln.no, fmt.Sprintf("unknown risk level %q (want low, medium or high)", val)}
			}
			req.Risk = risk
		case "verifymethod":
			method, ok := parseVerify(val)
			if !ok {
				return &ParseError{ln.no, fmt.Sprintf("unknown verification method %q (want analysis, demonstration, inspection or test)", val)}
			}
			req.VerifyMethod = method
		default:
			return &ParseError{ln.no, fmt.Sprintf("unknown requirement field %q", strings.TrimSpace(key))}
		}
	}
	// 上游 addRequirement 只在名字尚未出现时插入，重复定义被忽略。
	if _, ok := p.d.reqIndex[name]; !ok {
		p.d.reqIndex[name] = req
		p.d.Requirements = append(p.d.Requirements, req)
	}
	return nil
}

// elementBlock 解析 `element <name> { ... }` 元素块。
func (p *parser) elementBlock(rest string) error {
	name, classes, err := p.blockHeader(rest)
	if err != nil {
		return err
	}
	el := &Element{Name: name, Classes: classes}
	body, err := p.readBody()
	if err != nil {
		return err
	}
	for _, ln := range body {
		key, val, ok := strings.Cut(ln.text, ":")
		if !ok {
			return &ParseError{ln.no, fmt.Sprintf("expected \"key: value\" in element body, got %q", ln.text)}
		}
		val = unquote(strings.TrimSpace(val))
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "type":
			el.Type = val
		case "docref":
			el.DocRef = val
		default:
			return &ParseError{ln.no, fmt.Sprintf("unknown element field %q", strings.TrimSpace(key))}
		}
	}
	if _, ok := p.d.elIndex[name]; !ok {
		p.d.elIndex[name] = el
		p.d.Elements = append(p.d.Elements, el)
	}
	return nil
}

// blockHeader 从 `name {` 或 `name:::cls1,cls2 {` 里取出名字与类名。
func (p *parser) blockHeader(rest string) (string, []string, error) {
	s := strings.TrimSpace(rest)
	if !strings.HasSuffix(s, "{") {
		return "", nil, &ParseError{p.line(), "expected '{' after the name"}
	}
	s = strings.TrimSpace(strings.TrimSuffix(s, "{"))
	var classes []string
	if i := strings.Index(s, ":::"); i >= 0 {
		classes = splitList(s[i+3:])
		s = strings.TrimSpace(s[:i])
	}
	name := unquote(s)
	if name == "" {
		return "", nil, &ParseError{p.line(), "missing name before '{'"}
	}
	return name, classes, nil
}

// bodyLine 是块体里的一条 `key: value` 语句。
type bodyLine struct {
	no   int
	text string
}

// readBody 收集块体行，直到单独的 `}`。
func (p *parser) readBody() ([]bodyLine, error) {
	start := p.line()
	var out []bodyLine
	for p.i++; p.i < len(p.lines); p.i++ {
		t := strings.TrimSpace(p.lines[p.i])
		if t == "}" {
			return out, nil
		}
		if t == "" || isComment(t) {
			continue
		}
		out = append(out, bodyLine{no: p.line(), text: t})
	}
	return nil, &ParseError{start, "unterminated block: missing '}'"}
}

// styleStatement 解析 `style <idList> <styles>`。
func (p *parser) styleStatement(s string) error {
	rest := strings.TrimSpace(s[len("style"):])
	fields := strings.Fields(rest)
	if len(fields) < 2 {
		return &ParseError{p.line(), "style needs a target and at least one declaration"}
	}
	decls := splitStyles(strings.TrimSpace(rest[len(fields[0]):]))
	if len(decls) == 0 {
		return &ParseError{p.line(), "style needs at least one declaration"}
	}
	for _, id := range splitList(fields[0]) {
		p.d.Styles[id] = append(p.d.Styles[id], decls...)
	}
	return nil
}

// classDef 解析 `classDef <idList> <styles>`。
func (p *parser) classDef(s string) error {
	rest := strings.TrimSpace(s[len("classDef"):])
	fields := strings.Fields(rest)
	if len(fields) < 2 {
		return &ParseError{p.line(), "classDef needs a name and at least one declaration"}
	}
	decls := splitStyles(strings.TrimSpace(rest[len(fields[0]):]))
	if len(decls) == 0 {
		return &ParseError{p.line(), "classDef needs at least one declaration"}
	}
	for _, name := range splitList(fields[0]) {
		sc := p.d.StyleClasses[name]
		if sc == nil {
			sc = &StyleClass{Name: name}
			p.d.StyleClasses[name] = sc
		}
		sc.Styles = append(sc.Styles, decls...)
	}
	return nil
}

// classStatement 解析 `class <idList> <idList>`。
func (p *parser) classStatement(s string) error {
	rest := strings.TrimSpace(s[len("class"):])
	fields := strings.Fields(rest)
	if len(fields) < 2 {
		return &ParseError{p.line(), "class needs a target and at least one class name"}
	}
	classes := splitList(strings.TrimSpace(rest[len(fields[0]):]))
	for _, id := range splitList(fields[0]) {
		p.d.ClassAssign[id] = append(p.d.ClassAssign[id], classes...)
	}
	return nil
}

// relForwardRe 匹配 `a - contains -> b`。
var relForwardRe = regexp.MustCompile(`(?i)^(.+?)\s*-\s*(contains|copies|derives|satisfies|verifies|refines|traces)\s*->\s*(.+)$`)

// relReverseRe 匹配 `a <- contains - b`。
var relReverseRe = regexp.MustCompile(`(?i)^(.+?)\s*<-\s*(contains|copies|derives|satisfies|verifies|refines|traces)\s*-\s*(.+)$`)

// relationship 解析一条关系语句。
func (p *parser) relationship(s string) error {
	if m := relForwardRe.FindStringSubmatch(s); m != nil {
		src, dst := unquote(strings.TrimSpace(m[1])), unquote(strings.TrimSpace(m[3]))
		if src == "" || dst == "" {
			return &ParseError{p.line(), "relationship needs both endpoints"}
		}
		p.d.Relations = append(p.d.Relations, &Relation{
			Type: RelationType(strings.ToLower(m[2])), Src: src, Dst: dst,
		})
		return nil
	}
	if m := relReverseRe.FindStringSubmatch(s); m != nil {
		src, dst := unquote(strings.TrimSpace(m[1])), unquote(strings.TrimSpace(m[3]))
		if src == "" || dst == "" {
			return &ParseError{p.line(), "relationship needs both endpoints"}
		}
		p.d.Relations = append(p.d.Relations, &Relation{
			Type: RelationType(strings.ToLower(m[2])), Src: src, Dst: dst,
		})
		return nil
	}
	return &ParseError{p.line(), fmt.Sprintf("unknown statement %q", s)}
}

// requirementKeyword 识别需求块的关键字并返回它的类型。
func requirementKeyword(s string) (RequirementType, string, bool) {
	for _, kw := range []struct {
		word string
		kind RequirementType
	}{
		{"requirement", TypeRequirement},
		{"functionalRequirement", TypeFunctional},
		{"interfaceRequirement", TypeInterface},
		{"performanceRequirement", TypePerformance},
		{"physicalRequirement", TypePhysical},
		{"designConstraint", TypeDesignConstraint},
	} {
		if rest, ok := keyword(s, kw.word); ok {
			return kw.kind, rest, true
		}
	}
	return "", "", false
}

func parseRisk(s string) (RiskLevel, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "low":
		return RiskLow, true
	case "medium":
		return RiskMedium, true
	case "high":
		return RiskHigh, true
	}
	return "", false
}

func parseVerify(s string) (VerifyMethod, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "analysis":
		return VerifyAnalysis, true
	case "demonstration":
		return VerifyDemonstration, true
	case "inspection":
		return VerifyInspection, true
	case "test":
		return VerifyTest, true
	}
	return "", false
}

// keyword 判断 s 是否以 kw 开头（大小写不敏感），且 kw 之后是分隔符。
func keyword(s, kw string) (string, bool) {
	if len(s) < len(kw) || !strings.EqualFold(s[:len(kw)], kw) {
		return "", false
	}
	if len(s) == len(kw) {
		return "", true
	}
	switch s[len(kw)] {
	case ' ', '\t', ':', '{':
		return s[len(kw):], true
	}
	return "", false
}

func hasKeyword(s, kw string) bool {
	_, ok := keyword(s, kw)
	return ok
}

// isComment 报告该行是否是 `%%` 或 `#` 注释。
func isComment(s string) bool {
	return strings.HasPrefix(s, "%%") || strings.HasPrefix(s, "#")
}

// trimValue 去掉 `accTitle:` 这类语句里冒号之后的值。
func trimValue(s string) string {
	return unquote(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), ":")))
}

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

// splitList 按逗号切分 id 列表。
func splitList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if v := unquote(part); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// splitStyles 按逗号切分样式声明，并丢掉空项。
func splitStyles(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if v := strings.TrimSpace(part); v != "" {
			out = append(out, v)
		}
	}
	return out
}
