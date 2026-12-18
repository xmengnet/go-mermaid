package erdiagram

import (
	"sort"
	"strings"
	"unicode/utf8"
)

// Parse 读取一张 Mermaid erDiagram 并返回其模型。
//
// 该语法是对 Mermaid 12.4.1 的 `diagrams/er/parser/erDiagram.jison` 的手工
// 移植；支持与不支持的内容见包注释。
func Parse(src string) (*Diagram, error) {
	frontTitle, body := splitFrontMatter(src)
	p := &parser{
		scanner: &scanner{src: body, line: 1},
		d:       &Diagram{Direction: TB},
	}
	if err := p.parseDocument(); err != nil {
		return nil, err
	}
	p.resolveStyles()
	if p.d.Title == "" {
		p.d.Title = frontTitle
	}
	return p.d, nil
}

// splitFrontMatter 移除开头的 YAML front matter 块并返回其中的 title。块内
// 各行会被替换为空行而不是被删除，这样每个错误仍指向作者看到的行号。
func splitFrontMatter(src string) (title, body string) {
	lines := strings.Split(src, "\n")
	i := 0
	for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
		i++
	}
	if i >= len(lines) || strings.TrimSpace(lines[i]) != "---" {
		return "", src
	}
	end := -1
	for j := i + 1; j < len(lines); j++ {
		if strings.TrimSpace(lines[j]) == "---" {
			end = j
			break
		}
	}
	if end < 0 {
		return "", src
	}
	for k := i + 1; k < end; k++ {
		line := lines[k]
		if line != strings.TrimLeft(line, " \t") {
			// 它嵌在 `config:` 下面；Mermaid 的图表标题位于顶层。
			lines[k] = ""
			continue
		}
		if name, value, ok := strings.Cut(line, ":"); ok &&
			strings.EqualFold(strings.TrimSpace(name), "title") {
			title = strings.Trim(strings.TrimSpace(value), `"'`)
		}
		lines[k] = ""
	}
	lines[i], lines[end] = "", ""
	return title, strings.Join(lines, "\n")
}

type parser struct {
	*scanner
	d *Diagram

	// classDefs 保存 `classDef name styles` 声明。
	classDefs map[string]map[string]string
	// classOf 记录每个 entity 的 `class`/`:::` 归属，统一放到后置阶段
	// 应用，这样类可以声明在使用它的 entity 之后（上游只解析此前声明的
	// 类，导致前向引用静默失效）。
	classOf map[string][]string
	// styleOf 记录 `style entity styles` 指令，同样最后应用。
	styleOf map[string]map[string]string
}

func (p *parser) parseDocument() error {
	p.skipBlank()
	if p.eof() {
		return p.errorf("expected 'erDiagram' header")
	}
	if !p.matchKeyword("erDiagram") {
		return p.errorf("expected 'erDiagram' header")
	}
	for {
		p.skipBlank()
		if p.eof() {
			return nil
		}
		if err := p.statement(); err != nil {
			return err
		}
		p.skipSpaces()
		for p.skipComment() {
			p.skipSpaces()
		}
		if p.eof() {
			return nil
		}
		switch p.peek() {
		case ';':
			p.advance()
		case '\n':
			p.newline()
		default:
			return p.errorf("unexpected %q after statement", string(p.peek()))
		}
	}
}

// skipBlank 消费空格、换行和 `%%` 注释。
func (p *parser) skipBlank() {
	for {
		p.skipSpaces()
		if p.skipComment() {
			continue
		}
		if p.atNewline() {
			p.newline()
			continue
		}
		return
	}
}

// statement 分派文档中的一行。
func (p *parser) statement() error {
	switch {
	case p.atKeyword("accTitle"):
		p.matchKeyword("accTitle")
		return p.parseAccessibility(true)
	case p.atKeyword("accDescr"):
		p.matchKeyword("accDescr")
		return p.parseAccessibility(false)
	case p.atKeyword("direction"):
		p.matchKeyword("direction")
		return p.parseDirection()
	case p.atKeyword("classDef"):
		p.matchKeyword("classDef")
		return p.parseClassDef()
	case p.atKeyword("class"):
		p.matchKeyword("class")
		return p.parseClass()
	case p.atKeyword("style"):
		p.matchKeyword("style")
		return p.parseStyle()
	case p.atKeyword("subgraph"):
		return p.errorf("subgraph is not supported by the ER renderer")
	case p.atTitleStatement():
		return p.parseTitle()
	}
	return p.parseEntityStatement()
}

// atKeyword 报告 kw（大小写不敏感）是否位于游标处，且其后为单词边界。
func (p *parser) atKeyword(kw string) bool {
	if len(p.src)-p.pos < len(kw) {
		return false
	}
	if !strings.EqualFold(p.src[p.pos:p.pos+len(kw)], kw) {
		return false
	}
	if p.pos+len(kw) < len(p.src) && isWordByte(p.src[p.pos+len(kw)]) {
		return false
	}
	return true
}

// atTitleStatement 识别 `title: x`、`title x` 和 `title {x}`。单独的 `title`
// （或 `title` 后跟关系运算符）会交给 entity 解析逻辑处理，因为上游的
// erDiagram 没有 title 记号，而某个 entity 完全可以就叫 "title"。
func (p *parser) atTitleStatement() bool {
	if !p.atKeyword("title") {
		return false
	}
	rest := strings.TrimLeft(p.src[p.pos+len("title"):], " \t")
	if rest == "" || rest[0] == '\n' {
		return false
	}
	switch rest[0] {
	case '|', 'o', '}', '{', '.', '-', '[', ':':
		return rest[0] == ':' || rest[0] == '{'
	}
	return true
}

func (p *parser) parseTitle() error {
	p.matchKeyword("title")
	p.skipSpaces()
	if p.matchLiteral(":") {
		p.skipSpaces()
	}
	if p.peek() == '{' {
		text, err := p.readBracedText()
		if err != nil {
			return err
		}
		p.d.Title = text
		return nil
	}
	p.d.Title = p.restOfLine()
	return nil
}

// readBracedText 读取 `{ ... }`，内部文本原样保留（仅去首尾空白）。
func (p *parser) readBracedText() (string, error) {
	if p.peek() != '{' {
		return "", p.errorf("expected '{'")
	}
	open := p.line
	p.advance()
	start := p.pos
	for !p.eof() {
		if p.peek() == '}' {
			text := p.src[start:p.pos]
			p.advance()
			return strings.TrimSpace(text), nil
		}
		p.advance()
	}
	return "", &syntaxError{line: open, msg: "unterminated '{' block"}
}

func (p *parser) parseAccessibility(title bool) error {
	p.skipSpaces()
	if p.matchLiteral(":") {
		text := p.restOfLine()
		if title {
			p.d.Title = text
		} else {
			p.d.Description = text
		}
		return nil
	}
	if p.peek() == '{' {
		text, err := p.readBracedText()
		if err != nil {
			return err
		}
		p.d.Description = text
		return nil
	}
	if title {
		return p.errorf("expected ':' after accTitle")
	}
	return p.errorf("expected ':' or '{' after accDescr")
}

func (p *parser) parseDirection() error {
	p.skipSpaces()
	word := strings.ToUpper(p.readWord())
	// jison 规则为 `.*direction\s+TB[^\n]*`，因此同一行中方向之后的任何
	// 内容都会被忽略。
	p.restOfLine()
	switch Direction(word) {
	case TB, BT, LR, RL:
		p.d.Direction = Direction(word)
		return nil
	case "":
		return p.errorf("expected a direction (TB, BT, LR or RL)")
	}
	return p.errorf("unknown direction %q (expected TB, BT, LR or RL)", word)
}

func (p *parser) parseClassDef() error {
	p.skipSpaces()
	ids := p.readStyleIDs()
	if len(ids) == 0 {
		return p.errorf("expected a class name after classDef")
	}
	p.skipSpaces()
	decls := parseStyleDecls(p.restOfLine())
	if p.classDefs == nil {
		p.classDefs = make(map[string]map[string]string)
	}
	for _, id := range ids {
		if p.classDefs[id] == nil {
			p.classDefs[id] = make(map[string]string)
		}
		for k, v := range decls {
			p.classDefs[id][k] = v
		}
	}
	return nil
}

func (p *parser) parseClass() error {
	p.skipSpaces()
	ids := p.readStyleIDs()
	if len(ids) == 0 {
		return p.errorf("expected an entity name after class")
	}
	p.skipSpaces()
	classes := p.readStyleIDs()
	if len(classes) == 0 {
		return p.errorf("expected a class name after class %s", strings.Join(ids, ","))
	}
	for _, id := range ids {
		p.assignClasses(id, classes)
	}
	return nil
}

func (p *parser) parseStyle() error {
	p.skipSpaces()
	ids := p.readStyleIDs()
	if len(ids) == 0 {
		return p.errorf("expected an entity name after style")
	}
	p.skipSpaces()
	decls := parseStyleDecls(p.restOfLine())
	if len(decls) == 0 {
		return p.errorf("expected style declarations such as fill:#f9f")
	}
	if p.styleOf == nil {
		p.styleOf = make(map[string]map[string]string)
	}
	for _, id := range ids {
		if p.styleOf[id] == nil {
			p.styleOf[id] = make(map[string]string)
		}
		for k, v := range decls {
			p.styleOf[id][k] = v
		}
	}
	return nil
}

// readStyleIDs 读取逗号分隔的 id 列表（`a,b`），遇到空白或行尾即停止。
func (p *parser) readStyleIDs() []string {
	var out []string
	for {
		p.skipSpaces()
		start := p.pos
		for !p.eof() {
			c := p.peek()
			if c == ',' || c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == ';' ||
				c == ':' || c == '{' || c == '}' {
				break
			}
			p.advance()
		}
		if p.pos > start {
			out = append(out, p.src[start:p.pos])
		}
		if p.peek() != ',' {
			return out
		}
		p.advance()
	}
}

// assignClasses 记录 entity id 归属于给定的样式类。
func (p *parser) assignClasses(id string, classes []string) {
	if len(classes) == 0 {
		return
	}
	if p.classOf == nil {
		p.classOf = make(map[string][]string)
	}
	p.classOf[id] = append(p.classOf[id], classes...)
}

// readEntityName 读取 entity 名称：一个裸单词（`CAR`、`LINE-ITEM`）或一个
// 带引号的字符串（`"NAMED-DRIVER"`）。
func (p *parser) readEntityName() (string, error) {
	if p.peek() == '"' {
		return p.readQuoted(true)
	}
	start := p.pos
	for !p.eof() {
		r, size := utf8.DecodeRuneInString(p.src[p.pos:])
		if !isNameRune(r) {
			break
		}
		p.advanceRune(size)
	}
	if p.pos == start {
		if p.eof() {
			return "", p.errorf("expected an entity name")
		}
		return "", p.errorf("expected an entity name, found %q", string(p.peek()))
	}
	return p.src[start:p.pos], nil
}

// readAliasBracket 读取 `[alias]` 形式，或 `as alias` 扩展写法。
func (p *parser) readAliasBracket() (string, error) {
	if p.peek() != '[' {
		return "", p.errorf("expected '['")
	}
	open := p.line
	p.advance()
	p.skipSpaces()
	var alias string
	if p.peek() == '"' {
		text, err := p.readQuoted(false)
		if err != nil {
			return "", err
		}
		alias = text
	} else {
		text, err := p.readEntityName()
		if err != nil {
			return "", err
		}
		alias = text
	}
	p.skipSpaces()
	if p.peek() != ']' {
		return "", &syntaxError{line: open, msg: "expected ']' to close the entity alias"}
	}
	p.advance()
	if strings.TrimSpace(alias) == "" {
		return "", &syntaxError{line: open, msg: "entity alias must not be empty"}
	}
	return alias, nil
}

// parseEntityStatement 解析所有以 entity 名称开头的形式：独立声明、
// attribute 块或 relationship。
func (p *parser) parseEntityStatement() error {
	name, err := p.readEntityName()
	if err != nil {
		return err
	}
	alias := ""
	var classes []string
	for {
		p.skipSpaces()
		switch {
		case p.peek() == '[':
			a, err := p.readAliasBracket()
			if err != nil {
				return err
			}
			if alias == "" {
				alias = a
			}
		case p.matchLiteral(":::"):
			classes = append(classes, p.readStyleIDs()...)
		case p.atKeyword("as"):
			p.matchKeyword("as")
			p.skipSpaces()
			a, err := p.readEntityName()
			if err != nil {
				return err
			}
			if alias == "" {
				alias = a
			}
		default:
			goto done
		}
	}
done:
	p.skipSpaces()
	if p.peek() == '{' {
		p.d.entity(name)
		p.d.setAlias(name, alias)
		p.assignClasses(name, classes)
		attrs, err := p.readAttributes()
		if err != nil {
			return err
		}
		e := p.d.entity(name)
		e.Attributes = append(e.Attributes, attrs...)
		return nil
	}
	p.d.entity(name)
	p.d.setAlias(name, alias)
	p.assignClasses(name, classes)
	spec, ok, err := p.tryRelSpec()
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	return p.parseRelationship(name, spec)
}

// parseRelationship 完成 `A <spec> B : role` 的解析。
func (p *parser) parseRelationship(a string, spec RelSpec) error {
	p.skipSpaces()
	b, err := p.readEntityName()
	if err != nil {
		return err
	}
	// 目标端的可选 alias 和类名，对应 jison 中允许
	// `A ||--o{ B:::foo : label` 的规则。
	for {
		p.skipSpaces()
		if p.peek() == '[' {
			alias, err := p.readAliasBracket()
			if err != nil {
				return err
			}
			p.d.entity(b)
			p.d.setAlias(b, alias)
			continue
		}
		if p.matchLiteral(":::") {
			classes := p.readStyleIDs()
			p.d.entity(b)
			p.assignClasses(b, classes)
			continue
		}
		break
	}
	p.skipSpaces()
	if p.peek() != ':' {
		if p.eof() || p.atNewline() {
			return p.errorf("expected ':' and a relationship label")
		}
		return p.errorf("expected ':' and a relationship label, found %q", string(p.peek()))
	}
	p.advance()
	role := parseRole(p.restOfLine())
	p.d.entity(b)
	p.d.Relations = append(p.d.Relations, &Relationship{
		EntityA: a,
		RoleA:   role,
		EntityB: b,
		Spec:    spec,
	})
	return nil
}

// parseRole 去掉 `: "insured for"` 的引号，并丢弃行尾的 `%%` 注释，与
// jison 的角色（role）规则一致。
func parseRole(raw string) string {
	raw = strings.TrimSpace(raw)
	if i := strings.Index(raw, "%%"); i >= 0 && !strings.HasPrefix(raw, `"`) {
		raw = strings.TrimSpace(raw[:i])
	}
	if len(raw) >= 2 && raw[0] == '"' && raw[len(raw)-1] == '"' {
		return raw[1 : len(raw)-1]
	}
	return raw
}

// readAttributes 读取 `{ ... }` 中的 attribute 行。
func (p *parser) readAttributes() ([]Attribute, error) {
	if p.peek() != '{' {
		return nil, p.errorf("expected '{'")
	}
	open := p.line
	p.advance()
	var attrs []Attribute
	for {
		p.skipBlockSpace()
		if p.eof() {
			return nil, &syntaxError{line: open, msg: "unterminated attribute block"}
		}
		if p.peek() == '}' {
			p.advance()
			return attrs, nil
		}
		attr, err := p.readAttribute()
		if err != nil {
			return nil, err
		}
		attrs = append(attrs, attr)
	}
}

// skipBlockSpace 跳过 attribute 块内的空白和 `%%` 注释。jison 词法分析器会
// 跳过 `<block>\s+` 和 `<block>[\n]+`，因此 attribute 行是按记号结构而非
// 按行分隔的。
func (p *parser) skipBlockSpace() {
	for {
		p.skipSpaces()
		if p.peek() == '\n' {
			p.advance()
			continue
		}
		if p.skipComment() {
			continue
		}
		return
	}
}

func (p *parser) readAttribute() (Attribute, error) {
	typ, err := p.readAttrWord("attribute type")
	if err != nil {
		return Attribute{}, err
	}
	if p.peek() == '?' {
		p.advance()
		typ += "?"
	}
	p.skipBlockSpace()
	name, err := p.readAttrWord("attribute name")
	if err != nil {
		return Attribute{}, err
	}
	attr := Attribute{Type: parseGenericType(typ), Name: name}
	for {
		p.skipBlockSpace()
		if key, ok := p.matchAttrKey(); ok {
			attr.Keys = append(attr.Keys, key)
			continue
		}
		if len(attr.Keys) > 0 && p.peek() == ',' {
			p.advance()
			continue
		}
		break
	}
	p.skipBlockSpace()
	if p.peek() == '"' {
		comment, err := p.readQuoted(false)
		if err != nil {
			return Attribute{}, err
		}
		attr.Comment = comment
	}
	return attr, nil
}

// matchAttrKey 在 PK、FK 或 UK 独立出现时消费它，使用与 jison 词法分析器
// 相同的 JavaScript `\b...\b` 边界。
func (p *parser) matchAttrKey() (string, bool) {
	for _, key := range []string{"PK", "FK", "UK"} {
		if !strings.HasPrefix(p.src[p.pos:], key) {
			continue
		}
		end := p.pos + len(key)
		if end < len(p.src) && isASCIINameByte(p.src[end]) {
			continue
		}
		p.pos = end
		return key, true
	}
	return "", false
}

// readAttrWord 读取一个 attribute 单词：一段反引号转义文本
// （`geo.accuracy`）、一个波浪号泛型（`type~T~`），或一段裸的 attribute
// 字符类字符。
func (p *parser) readAttrWord(what string) (string, error) {
	if p.peek() == '`' {
		open := p.line
		p.advance()
		start := p.pos
		for !p.eof() && p.peek() != '`' {
			p.advance()
		}
		if p.eof() {
			return "", &syntaxError{line: open, msg: "unterminated backtick escaped " + what}
		}
		text := p.src[start:p.pos]
		p.advance()
		if text == "" {
			return "", &syntaxError{line: open, msg: "empty backtick escaped " + what}
		}
		return text, nil
	}
	start := p.pos
	// 波浪号形式允许两个波浪号之间出现除空白以外的任何字符。
	if run := p.peekNonSpaceRun(); strings.Count(run, "~") >= 2 {
		p.pos += len(run)
		return run, nil
	}
	if p.eof() || !isAttrStartByte(p.peek()) {
		if p.eof() {
			return "", p.errorf("expected an %s", what)
		}
		return "", p.errorf("unexpected %q where an %s was expected", string(p.peek()), what)
	}
	for !p.eof() && isAttrByte(p.peek()) {
		p.pos++
	}
	return p.src[start:p.pos], nil
}

// isAttrStartByte 是 jison attribute 单词的首字符类
// `[\*A-Za-z_\u00C0-\uFFFF]`，放宽以包含 '<' 从而能解析 `List<string>`，
// 而 '`' 则单独处理。
func isAttrStartByte(b byte) bool {
	switch {
	case b >= 'a' && b <= 'z', b >= 'A' && b <= 'Z', b >= 0x80:
		return true
	}
	return b == '_' || b == '*' || b == '<'
}

// parseGenericType 把 Mermaid 的 `type~T~` 转义转换为 `type<T>`。
func parseGenericType(t string) string {
	if !strings.Contains(t, "~") {
		return t
	}
	var b strings.Builder
	open := true
	for _, r := range t {
		if r == '~' {
			if open {
				b.WriteByte('<')
			} else {
				b.WriteByte('>')
			}
			open = !open
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// --- 关系运算符 ---------------------------------------------

// 若游标处开始一段 `card line card`，tryRelSpec 就解析它。
func (p *parser) tryRelSpec() (RelSpec, bool, error) {
	save, saveLine := p.pos, p.line
	left, ok := p.parseCardinality()
	if !ok {
		p.pos, p.line = save, saveLine
		return RelSpec{}, false, nil
	}
	rel, ok := p.parseRelType()
	if !ok {
		p.pos, p.line = save, saveLine
		return RelSpec{}, false, p.errorf("expected a relationship line type ('--', '..', '-.' or '.-')")
	}
	right, ok := p.parseCardinality()
	if !ok {
		p.pos, p.line = save, saveLine
		return RelSpec{}, false, p.errorf("expected a cardinality after the relationship line type")
	}
	return RelSpec{CardA: right, CardB: left, RelType: rel}, true, nil
}

var cardSymbols = []struct {
	text string
	card Cardinality
}{
	{"||", OnlyOne},
	{"|o", ZeroOrOne},
	{"o|", ZeroOrOne},
	{"}o", ZeroOrMore},
	{"o{", ZeroOrMore},
	{"}|", OneOrMore},
	{"|{", OneOrMore},
}

// cardTexts 列出 cardinality 的单词写法，按长度从长到短排列，好让
// "one or more" 优先于 "one"。
var cardTexts = []struct {
	text string
	card Cardinality
}{
	{"zero or more", ZeroOrMore},
	{"zero or many", ZeroOrMore},
	{"one or zero", ZeroOrOne},
	{"zero or one", ZeroOrOne},
	{"one or more", OneOrMore},
	{"one or many", OneOrMore},
	{"only one", OnlyOne},
	{"many(1)", OneOrMore},
	{"many(0)", ZeroOrMore},
	{"many", ZeroOrMore},
	{"one", OnlyOne},
	{"1+", OneOrMore},
	{"0+", ZeroOrMore},
	{"1", OnlyOne},
}

// relSymbols 是 relationship 线型的标点写法。
var relSymbols = []struct {
	text string
	rel  Identification
}{
	{"--", Identifying},
	{"..", NonIdentifying},
	{"-.", NonIdentifying},
	{".-", NonIdentifying},
}

// relWords 是单词写法，按长度从长到短排列。
var relWords = []struct {
	text string
	rel  Identification
}{
	{"optionally to", NonIdentifying},
	{"to", Identifying},
}

func init() {
	sort.SliceStable(cardTexts, func(i, j int) bool {
		return len(cardTexts[i].text) > len(cardTexts[j].text)
	})
}

func (p *parser) parseCardinality() (Cardinality, bool) {
	// jison 词法分析器会在每个记号之间跳过空白，因此 `|| -- o{` 与
	// `one or zero to zero or many` 的分词结果与紧凑写法完全相同。
	p.skipSpaces()
	// MD_PARENT 是 `u`，其后紧跟一条 relationship 连线。
	if c := p.peek(); c == 'u' || c == 'U' {
		switch p.peekAt(1) {
		case '.', '-', '|':
			p.advance()
			return MDParent, true
		}
	}
	for _, sym := range cardSymbols {
		if p.matchLiteral(sym.text) {
			return sym.card, true
		}
	}
	lower := strings.ToLower(p.src[p.pos:])
	for _, w := range cardTexts {
		if !strings.HasPrefix(lower, w.text) {
			continue
		}
		end := p.pos + len(w.text)
		if end < len(p.src) {
			r, _ := utf8.DecodeRuneInString(p.src[end:])
			if isNameRune(r) {
				continue
			}
		}
		p.pos = end
		return w.card, true
	}
	return "", false
}

func (p *parser) parseRelType() (Identification, bool) {
	p.skipSpaces()
	for _, t := range relSymbols {
		if p.matchLiteral(t.text) {
			return t.rel, true
		}
	}
	for _, t := range relWords {
		if p.matchFold(t.text, true) {
			return t.rel, true
		}
	}
	return "", false
}

// resolveStyles 把 classDef 与 style 声明合并进每个 entity，顺序与 Mermaid
// 应用它们时一致：先应用类样式，再应用内联 `style`。
func (p *parser) resolveStyles() {
	for _, e := range p.d.Entities {
		if classes, ok := p.classOf[e.ID]; ok {
			e.Classes = append([]string(nil), classes...)
			for _, class := range classes {
				e.addStyles(p.classDefs[class])
			}
		}
		if decls, ok := p.styleOf[e.ID]; ok {
			e.addStyles(decls)
		}
	}
}
