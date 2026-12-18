package usecase

import (
	"fmt"
	"strings"

	"github.com/xmengnet/go-mermaid/diagram"
)

// ParseError 是带 1 起始行号的 usecase-beta 语法错误。
type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("usecase: line %d: %s", e.Line, e.Msg)
	}
	return "usecase: " + e.Msg
}

// entityKind 是一个 id 在图中被显式声明成的种类。
type entityKind int

const (
	kindUseCase entityKind = iota
	kindActor
	kindBoundary
)

func (k entityKind) String() string {
	switch k {
	case kindActor:
		return "an actor"
	case kindBoundary:
		return "a system boundary"
	}
	return "a use case"
}

// stmt 是一条逻辑语句：text 可能跨多个物理行（Markdown 字符串、
// `@{...}` 元数据块、`accDescr { ... }` 块），line 是它的起始行号。
type stmt struct {
	text string
	line int
}

// declRecord 是一条实体声明在解析阶段留下的原始记录。
type declRecord struct {
	kind     entityKind
	decl     entityDecl
	boundary string
	line     int
}

// classAssign 是一条 `class <ids> <classes>` 赋值。
type classAssign struct {
	id      string
	classes []string
	line    int
}

// styleAssign 是一条 `style <id> <styles>` 赋值。
type styleAssign struct {
	id     string
	styles map[string]string
	line   int
}

// Parse 解析一张 Mermaid usecase-beta 图。
//
// 每个错误都带 1 起始的源码行号，并且以 error 返回，绝不 panic。
func Parse(src string) (*Diagram, error) {
	body, title := diagram.StripFrontmatter(src)
	stmts, err := scanStatements(body)
	if err != nil {
		return nil, err
	}
	p := &parser{d: &Diagram{
		Direction: LR,
		ClassDefs: map[string]*ClassDef{},
	}}
	p.d.Title = title
	if len(stmts) == 0 {
		return nil, parseErr(1, "expected the `usecase-beta` header")
	}
	header := strings.TrimSpace(stmts[0].text)
	if !hasKeyword(header, "usecase-beta") {
		return nil, parseErr(stmts[0].line, "expected the `usecase-beta` header")
	}
	if rest := strings.TrimSpace(header[len("usecase-beta"):]); rest != "" {
		return nil, parseErr(stmts[0].line, "unexpected text %q after `usecase-beta`", rest)
	}
	for _, s := range stmts[1:] {
		if err := p.statement(s); err != nil {
			return nil, err
		}
	}
	if p.inBoundary {
		return nil, parseErr(p.boundaryLine, "system boundary %q is missing its `end`", p.boundary)
	}
	if err := p.build(); err != nil {
		return nil, err
	}
	return p.d, nil
}

// parser 累积解析阶段的原始记录，最后在 build 里一次性归并成实体。
type parser struct {
	d *Diagram

	decls       []declRecord
	rels        []*Relationship
	notes       []*Note
	classAssign []classAssign
	styleAssign []styleAssign

	inBoundary   bool
	boundary     string
	boundaryLine int
}

// scanStatements 把源码切成逻辑语句，跳过空行与 `%%` 整行注释。
func scanStatements(src string) ([]stmt, error) {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	var out []stmt
	for i := 0; i < len(lines); {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == "" || strings.HasPrefix(trimmed, "%%") {
			i++
			continue
		}
		start := i
		buf := lines[i]
		for !statementComplete(buf) {
			i++
			if i >= len(lines) {
				return nil, parseErr(start+1, "unterminated statement")
			}
			buf += "\n" + lines[i]
		}
		out = append(out, stmt{text: buf, line: start + 1})
		i++
	}
	return out, nil
}

// statementComplete 报告一条语句是否已经闭合：Markdown 字符串、
// 普通引号字符串、`@{...}` 元数据块与 `accDescr { ... }` 块都可能
// 跨行，其余语句必须在一行内结束。
func statementComplete(s string) bool {
	depth := 0
	accDescr := strings.HasPrefix(strings.TrimSpace(s), "accDescr")
	for i := 0; i < len(s); {
		c := s[i]
		if c == '"' && i+1 < len(s) && s[i+1] == '`' {
			end := strings.Index(s[i+2:], "`\"")
			if end < 0 {
				return false
			}
			i += 2 + end + 2
			continue
		}
		if (c == '"' || c == '\'') && quoteCanStart(s, i) {
			end := strings.IndexByte(s[i+1:], c)
			if end < 0 {
				return false
			}
			i += 1 + end + 1
			continue
		}
		if c == '@' && i+1 < len(s) && s[i+1] == '{' {
			depth++
			i += 2
			continue
		}
		if c == '{' && (depth > 0 || accDescr) {
			depth++
			i++
			continue
		}
		if c == '}' && depth > 0 {
			depth--
			i++
			continue
		}
		i++
	}
	return depth == 0
}

// quoteCanStart 判断 s[i] 处的引号是否可能开启一个字符串。
// 只有出现在语句开头或分隔符之后的引号才算，这样
// `Note[Don't panic]` 里的撇号不会被误当成字符串起点。
func quoteCanStart(s string, i int) bool {
	if i == 0 {
		return true
	}
	switch s[i-1] {
	case ' ', '\t', '\n', '(', '[', ',', ':':
		return true
	}
	return false
}

// hasKeyword 判断 s 是否以关键字 kw 开头，且 kw 后面不是标识符字符。
func hasKeyword(s, kw string) bool {
	if !strings.HasPrefix(s, kw) {
		return false
	}
	if len(s) == len(kw) {
		return true
	}
	return !isWordByte(s[len(kw)])
}

// forbiddenPlantUml 是上游明确拒绝的 PlantUML 语句。
var forbiddenPlantUml = map[string]bool{
	"allowmixing": true,
	"newpage":     true,
	"package":     true,
	"rectangle":   true,
	"skinparam":   true,
}

// statement 分派一条顶层语句。
func (p *parser) statement(s stmt) error {
	text := strings.TrimSpace(s.text)
	line := s.line
	switch {
	case hasKeyword(text, "accTitle"):
		return p.accTitle(text, line)
	case hasKeyword(text, "accDescr"):
		return p.accDescr(text, line)
	case hasKeyword(text, "direction"):
		return p.direction(text, line)
	case hasKeyword(text, "actor"):
		return p.actorStatement(text, line)
	case hasKeyword(text, "systemBoundary"):
		return p.boundaryStatement(text, line)
	case hasKeyword(text, "note"):
		return p.noteStatement(text, line)
	case hasKeyword(text, "json"):
		return parseErr(line, "json tables are not supported")
	case hasKeyword(text, "classDef"):
		return p.classDefStatement(text, line)
	case hasKeyword(text, "class"):
		return p.classStatement(text, line)
	case hasKeyword(text, "style"):
		return p.styleStatement(text, line)
	case hasKeyword(text, "end"):
		return p.endStatement(text, line)
	}
	if word, _ := scanWord(text); forbiddenPlantUml[strings.ToLower(word)] {
		return parseErr(line, "PlantUML statement %q is not supported", word)
	}
	return p.entityStatement(text, line)
}

// topLevelOnly 拒绝只允许出现在顶层的语句。
func (p *parser) topLevelOnly(line int, what string) error {
	if p.inBoundary {
		return parseErr(line, "%s must be declared at the top level, not inside a system boundary", what)
	}
	return nil
}

func (p *parser) accTitle(text string, line int) error {
	if err := p.topLevelOnly(line, "accTitle"); err != nil {
		return err
	}
	rest := strings.TrimSpace(text[len("accTitle"):])
	if !strings.HasPrefix(rest, ":") {
		return parseErr(line, "expected `accTitle: <text>`")
	}
	p.d.AccTitle = strings.TrimSpace(rest[1:])
	return nil
}

func (p *parser) accDescr(text string, line int) error {
	if err := p.topLevelOnly(line, "accDescr"); err != nil {
		return err
	}
	rest := strings.TrimSpace(text[len("accDescr"):])
	if strings.HasPrefix(rest, "{") {
		end := strings.LastIndex(rest, "}")
		if end < 0 {
			return parseErr(line, "unterminated `accDescr { ... }` block")
		}
		p.d.Description = strings.TrimSpace(rest[1:end])
		return nil
	}
	if !strings.HasPrefix(rest, ":") {
		return parseErr(line, "expected `accDescr: <text>` or `accDescr { ... }`")
	}
	p.d.Description = strings.TrimSpace(rest[1:])
	return nil
}

func (p *parser) direction(text string, line int) error {
	if err := p.topLevelOnly(line, "direction"); err != nil {
		return err
	}
	rest := strings.ToUpper(strings.TrimSpace(text[len("direction"):]))
	switch Direction(rest) {
	case LR, RL, TD, TB, BT:
		p.d.Direction = Direction(rest)
		return nil
	}
	return parseErr(line, "unknown direction %q (expected TD, TB, BT, LR or RL)", rest)
}

func (p *parser) actorStatement(text string, line int) error {
	rest := strings.TrimSpace(text[len("actor"):])
	if rest == "" {
		return parseErr(line, "expected an actor name")
	}
	decl, rest, err := parseEntityDecl(rest, line)
	if err != nil {
		return err
	}
	p.addDecl(declRecord{kind: kindActor, decl: decl, boundary: p.boundary, line: line})
	rest = strings.TrimSpace(rest)
	for strings.HasPrefix(rest, ",") {
		rest = strings.TrimSpace(rest[1:])
		var next entityDecl
		next, rest, err = parseEntityDecl(rest, line)
		if err != nil {
			return err
		}
		p.addDecl(declRecord{kind: kindActor, decl: next, boundary: p.boundary, line: line})
		rest = strings.TrimSpace(rest)
	}
	if rest == "" {
		return nil
	}
	return p.relationTail(decl.id, rest, line)
}

func (p *parser) boundaryStatement(text string, line int) error {
	if p.inBoundary {
		return parseErr(line, "system boundaries cannot be nested")
	}
	rest := strings.TrimSpace(text[len("systemBoundary"):])
	if rest == "" {
		return parseErr(line, "expected a system boundary name")
	}
	decl, rest, err := parseEntityDecl(rest, line)
	if err != nil {
		return err
	}
	if rest = strings.TrimSpace(rest); rest != "" {
		return parseErr(line, "unexpected text %q after the system boundary name", rest)
	}
	p.addDecl(declRecord{kind: kindBoundary, decl: decl, line: line})
	p.inBoundary = true
	p.boundary = decl.id
	p.boundaryLine = line
	return nil
}

func (p *parser) endStatement(text string, line int) error {
	if !p.inBoundary {
		return parseErr(line, "unexpected `end`")
	}
	if rest := strings.TrimSpace(text[len("end"):]); rest != "" {
		return parseErr(line, "unexpected text %q after `end`", rest)
	}
	p.inBoundary = false
	p.boundary = ""
	return nil
}

func (p *parser) noteStatement(text string, line int) error {
	if err := p.topLevelOnly(line, "note"); err != nil {
		return err
	}
	rest := strings.TrimSpace(text[len("note"):])
	if !hasKeyword(rest, "for") {
		return parseErr(line, "expected `note for <id> <label>`")
	}
	rest = strings.TrimSpace(rest[len("for"):])
	id, after := scanWord(rest)
	if id == "" {
		return parseErr(line, "expected an actor or use case id after `note for`")
	}
	label, err := parseLabelText(after)
	if err != nil {
		return parseErr(line, "%v", err)
	}
	p.notes = append(p.notes, &Note{
		ID:     fmt.Sprintf("note-%d", len(p.notes)),
		Target: id,
		Label:  label,
		Line:   line,
	})
	return nil
}

func (p *parser) classDefStatement(text string, line int) error {
	if err := p.topLevelOnly(line, "classDef"); err != nil {
		return err
	}
	rest := strings.TrimSpace(text[len("classDef"):])
	ids, rest := scanIDList(rest)
	if len(ids) == 0 {
		return parseErr(line, "classDef needs at least one class name")
	}
	styles, err := parseStyleMap(rest)
	if err != nil {
		return parseErr(line, "%v", err)
	}
	for _, id := range ids {
		p.d.ClassDefs[id] = &ClassDef{Name: id, Styles: styles}
	}
	return nil
}

func (p *parser) classStatement(text string, line int) error {
	if err := p.topLevelOnly(line, "class"); err != nil {
		return err
	}
	rest := strings.TrimSpace(text[len("class"):])
	ids, rest := scanIDList(rest)
	if len(ids) == 0 {
		return parseErr(line, "class needs at least one element id")
	}
	classes, rest := scanIDList(rest)
	if len(classes) == 0 {
		return parseErr(line, "class needs at least one class name")
	}
	if rest = strings.TrimSpace(rest); rest != "" {
		return parseErr(line, "unexpected text %q after the class assignment", rest)
	}
	for _, id := range ids {
		p.classAssign = append(p.classAssign, classAssign{id: id, classes: classes, line: line})
	}
	return nil
}

func (p *parser) styleStatement(text string, line int) error {
	if err := p.topLevelOnly(line, "style"); err != nil {
		return err
	}
	rest := strings.TrimSpace(text[len("style"):])
	id, rest := scanWord(rest)
	if id == "" {
		return parseErr(line, "style needs an element id")
	}
	styles, err := parseStyleMap(rest)
	if err != nil {
		return parseErr(line, "%v", err)
	}
	p.styleAssign = append(p.styleAssign, styleAssign{id: id, styles: styles, line: line})
	return nil
}

func (p *parser) entityStatement(text string, line int) error {
	decl, rest, err := parseEntityDecl(text, line)
	if err != nil {
		return err
	}
	p.addDecl(declRecord{kind: kindUseCase, decl: decl, boundary: p.boundary, line: line})
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return nil
	}
	return p.relationTail(decl.id, rest, line)
}

// relationTail 解析 `<from> <operator> <target>` 的尾部。
func (p *parser) relationTail(from, rest string, line int) error {
	if p.inBoundary {
		return parseErr(line, "relationships must be declared at the top level, not inside a system boundary")
	}
	edgeID, op, rest, err := parseRelationOperator(rest)
	if err != nil {
		return parseErr(line, "%v", err)
	}
	target, rest, err := parseEntityDecl(rest, line)
	if err != nil {
		return err
	}
	if rest = strings.TrimSpace(rest); rest != "" {
		return parseErr(line, "unexpected text %q after the relationship target", rest)
	}
	rel := &Relationship{
		ID:         edgeID,
		ExplicitID: edgeID != "",
		From:       from,
		To:         target.id,
		Type:       op.typ,
		StartMark:  op.startMark,
		EndMark:    op.endMark,
		Dashed:     op.dashed,
		Label:      op.label,
		MinLen:     op.minLen,
		Line:       line,
	}
	if rel.ID == "" {
		rel.ID = fmt.Sprintf("edge-%d", len(p.rels))
	}
	p.rels = append(p.rels, rel)
	p.addDecl(declRecord{kind: kindUseCase, decl: target, boundary: p.boundary, line: line})
	return nil
}

func (p *parser) addDecl(rec declRecord) {
	p.decls = append(p.decls, rec)
}

// scanIDList 读取逗号分隔的标识符列表，返回列表与剩余文本。
func scanIDList(s string) ([]string, string) {
	var ids []string
	s = strings.TrimLeft(s, " \t")
	for {
		word, after := scanWord(s)
		if word == "" {
			break
		}
		ids = append(ids, word)
		s = strings.TrimLeft(after, " \t")
		if strings.HasPrefix(s, ",") {
			s = strings.TrimLeft(s[1:], " \t")
			continue
		}
		break
	}
	return ids, s
}

// build 把解析阶段的原始记录归并成最终的实体表。
func (p *parser) build() error {
	kind := map[string]entityKind{}
	for _, rec := range p.decls {
		if rec.kind == kindUseCase {
			continue
		}
		if prev, ok := kind[rec.decl.id]; ok && prev != rec.kind {
			return parseErr(rec.line, "id %q is declared as both %s and %s",
				rec.decl.id, prev, rec.kind)
		}
		kind[rec.decl.id] = rec.kind
	}
	for _, rec := range p.decls {
		switch rec.kind {
		case kindActor:
			p.ensureActor(rec)
		case kindBoundary:
			p.ensureBoundary(rec)
		default:
			switch kind[rec.decl.id] {
			case kindActor:
				p.ensureActor(rec)
			case kindBoundary:
				p.ensureBoundary(rec)
			default:
				if rel := p.explicitEdge(rec.decl.id); rel != nil {
					// `edge@{ animate: false }` 这类元数据赋值：
					// 动画不在本实现范围内，忽略即可。
					continue
				}
				p.ensureUseCase(rec)
			}
		}
	}
	for _, rel := range p.rels {
		if err := p.ensureEndpoint(rel.From, rel.Line); err != nil {
			return err
		}
		if err := p.ensureEndpoint(rel.To, rel.Line); err != nil {
			return err
		}
	}
	for _, n := range p.notes {
		if err := p.ensureEndpoint(n.Target, n.Line); err != nil {
			return err
		}
	}
	// 边界成员按源码声明顺序记录。
	seenMember := map[string]bool{}
	for _, rec := range p.decls {
		if rec.boundary == "" || rec.kind == kindBoundary {
			continue
		}
		b := p.d.BoundaryByID(rec.boundary)
		if b == nil || seenMember[rec.decl.id] {
			continue
		}
		seenMember[rec.decl.id] = true
		b.Members = append(b.Members, rec.decl.id)
	}
	for _, ca := range p.classAssign {
		if err := p.assignClasses(ca); err != nil {
			return err
		}
	}
	for _, sa := range p.styleAssign {
		if err := p.assignStyles(sa); err != nil {
			return err
		}
	}
	p.d.Relations = p.rels
	p.d.Notes = p.notes
	return nil
}

// explicitEdge 按显式边 id 查找关系。
func (p *parser) explicitEdge(id string) *Relationship {
	for _, rel := range p.rels {
		if rel.ExplicitID && rel.ID == id {
			return rel
		}
	}
	return nil
}

// ensureEndpoint 保证关系端点与注释目标存在；未声明的端点
// 按上游规则补成一个椭圆用例。
func (p *parser) ensureEndpoint(id string, line int) error {
	if p.d.ActorByID(id) != nil || p.d.UseCaseByID(id) != nil {
		return nil
	}
	if p.d.BoundaryByID(id) != nil {
		return parseErr(line, "system boundary %q cannot be a relationship endpoint or note target", id)
	}
	p.d.UseCases = append(p.d.UseCases, &UseCase{
		ID:    id,
		Label: id,
		Shape: ShapeEllipse,
		Line:  line,
	})
	return nil
}

func (p *parser) ensureActor(rec declRecord) {
	a := p.d.ActorByID(rec.decl.id)
	if a == nil {
		a = &Actor{ID: rec.decl.id, Type: ActorNormal, Line: rec.line}
		p.d.Actors = append(p.d.Actors, a)
	}
	if rec.decl.labelSet {
		a.Label = rec.decl.label
	}
	if a.Label == "" {
		a.Label = a.ID
	}
	if rec.decl.stereotype != "" {
		a.Stereotype = rec.decl.stereotype
	}
	a.Classes = append(a.Classes, rec.decl.classes...)
	if rec.boundary != "" {
		a.Boundary = rec.boundary
	}
	p.applyActorMeta(a, rec.decl.meta)
}

func (p *parser) applyActorMeta(a *Actor, meta map[string]string) {
	for key, value := range meta {
		switch strings.ToLower(key) {
		case "type":
			switch strings.ToLower(value) {
			case "normal":
				a.Type = ActorNormal
			case "hollow":
				a.Type = ActorHollow
			case "awesome":
				a.Type = ActorAwesome
			}
		case "icon":
			a.Icon = value
			a.Type = ActorIcon
		case "business":
			a.Business = strings.EqualFold(value, "true")
		}
	}
}

func (p *parser) ensureUseCase(rec declRecord) {
	u := p.d.UseCaseByID(rec.decl.id)
	if u == nil {
		u = &UseCase{ID: rec.decl.id, Shape: ShapeEllipse, Line: rec.line}
		p.d.UseCases = append(p.d.UseCases, u)
	}
	if rec.decl.labelSet {
		u.Label = rec.decl.label
	}
	if u.Label == "" {
		u.Label = u.ID
	}
	if rec.decl.shapeSet {
		u.Shape = rec.decl.shape
	}
	if rec.decl.stereotype != "" {
		u.Stereotype = rec.decl.stereotype
	}
	u.Classes = append(u.Classes, rec.decl.classes...)
	if rec.boundary != "" {
		u.Boundary = rec.boundary
	}
	if v, ok := rec.decl.meta["business"]; ok {
		u.Business = strings.EqualFold(v, "true")
	}
}

func (p *parser) ensureBoundary(rec declRecord) {
	b := p.d.BoundaryByID(rec.decl.id)
	if b == nil {
		b = &SystemBoundary{ID: rec.decl.id, Type: BoundaryRect, Line: rec.line}
		p.d.Boundaries = append(p.d.Boundaries, b)
	}
	if rec.decl.labelSet {
		b.Label = rec.decl.label
	}
	if b.Label == "" {
		b.Label = b.ID
	}
	b.Classes = append(b.Classes, rec.decl.classes...)
	if v, ok := rec.decl.meta["type"]; ok && strings.EqualFold(v, "package") {
		b.Type = BoundaryPackage
	}
}

func (p *parser) assignClasses(ca classAssign) error {
	if a := p.d.ActorByID(ca.id); a != nil {
		a.Classes = append(a.Classes, ca.classes...)
		return nil
	}
	if u := p.d.UseCaseByID(ca.id); u != nil {
		u.Classes = append(u.Classes, ca.classes...)
		return nil
	}
	if b := p.d.BoundaryByID(ca.id); b != nil {
		b.Classes = append(b.Classes, ca.classes...)
		return nil
	}
	if rel := p.explicitEdge(ca.id); rel != nil {
		rel.Classes = append(rel.Classes, ca.classes...)
		return nil
	}
	return parseErr(ca.line, "class assignment targets unknown id %q", ca.id)
}

func (p *parser) assignStyles(sa styleAssign) error {
	if a := p.d.ActorByID(sa.id); a != nil {
		a.Styles = mergeStyles(a.Styles, sa.styles)
		return nil
	}
	if u := p.d.UseCaseByID(sa.id); u != nil {
		u.Styles = mergeStyles(u.Styles, sa.styles)
		return nil
	}
	if b := p.d.BoundaryByID(sa.id); b != nil {
		b.Styles = mergeStyles(b.Styles, sa.styles)
		return nil
	}
	if rel := p.explicitEdge(sa.id); rel != nil {
		rel.Styles = mergeStyles(rel.Styles, sa.styles)
		return nil
	}
	return parseErr(sa.line, "style targets unknown id %q", sa.id)
}

func mergeStyles(dst, src map[string]string) map[string]string {
	if len(src) == 0 {
		return dst
	}
	if dst == nil {
		dst = map[string]string{}
	}
	for k, v := range src {
		dst[k] = v
	}
	return dst
}
