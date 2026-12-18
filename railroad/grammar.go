package railroad

import (
	"strconv"
	"strings"
)

// 本文件实现四种入口语法各自的递归下降分析器，把词法单元流
// （lex.go）转换成 model.go 里的 AST。四种语法的文法定义分别对齐
// 上游 packages/parser/src/language/railroad*/railroad-*.langium。

// expect 消费一个指定种类的词法单元，否则返回带行号的错误。
func (p *tokenParser) expect(kind tokenKind, what string) error {
	t := p.next()
	if t.kind != kind {
		return p.errorf(t, "expected %s, got %s", what, describeToken(t))
	}
	return nil
}

// ---- railroad-beta：显式 IR 构造器语法 ----

// parseRailroad 解析 `railroad-beta` 的规则列表：
//
//	name = <expression> ;
//
// 其中 expression 只能是 terminal/nonterminal/special/sequence/choice/
// optional/oneOrMore/zeroOrMore 这些构造器调用。
func (p *tokenParser) parseRailroad(d *Diagram) error {
	for p.peek().kind != tokEOF {
		nameTok := p.next()
		if nameTok.kind != tokIdent {
			return p.errorf(nameTok, "expected rule name, got %s", describeToken(nameTok))
		}
		if eq := p.next(); eq.kind != tokEqual {
			return p.errorf(eq, "expected '=' after rule name %q, got %s", nameTok.text, describeToken(eq))
		}
		def, err := p.parseRailroadExpr()
		if err != nil {
			return err
		}
		if semi := p.next(); semi.kind != tokSemi {
			return p.errorf(semi, "expected ';' after rule %q, got %s", nameTok.text, describeToken(semi))
		}
		d.Rules = append(d.Rules, &Rule{Name: nameTok.text, Def: def})
	}
	return nil
}

// parseRailroadExpr 解析一个 railroad-beta 表达式。
func (p *tokenParser) parseRailroadExpr() (*Node, error) {
	t := p.peek()
	if t.kind != tokIdent {
		return nil, p.errorf(t, "expected railroad expression, got %s", describeToken(t))
	}
	switch t.text {
	case "sequence", "choice":
		p.next()
		if err := p.expect(tokLParen, "'('"); err != nil {
			return nil, err
		}
		var elems []*Node
		for {
			e, err := p.parseRailroadExpr()
			if err != nil {
				return nil, err
			}
			elems = append(elems, e)
			if p.peek().kind == tokComma {
				p.next()
				continue
			}
			break
		}
		if err := p.expect(tokRParen, "')'"); err != nil {
			return nil, err
		}
		if t.text == "sequence" {
			return sequenceNode(elems), nil
		}
		return choiceNode(elems), nil
	case "optional", "oneOrMore", "zeroOrMore":
		p.next()
		if err := p.expect(tokLParen, "'('"); err != nil {
			return nil, err
		}
		e, err := p.parseRailroadExpr()
		if err != nil {
			return nil, err
		}
		if err := p.expect(tokRParen, "')'"); err != nil {
			return nil, err
		}
		switch t.text {
		case "optional":
			return optionalNode(e), nil
		case "oneOrMore":
			return repetitionNode(e, 1, Unbounded), nil
		default: // zeroOrMore
			return repetitionNode(e, 0, Unbounded), nil
		}
	case "terminal", "nonterminal", "special":
		p.next()
		if err := p.expect(tokLParen, "'('"); err != nil {
			return nil, err
		}
		s := p.next()
		if s.kind != tokString {
			return nil, p.errorf(s, "expected string literal in %s(...), got %s", t.text, describeToken(s))
		}
		if err := p.expect(tokRParen, "')'"); err != nil {
			return nil, err
		}
		switch t.text {
		case "terminal":
			return terminalNode(s.text), nil
		case "nonterminal":
			return nonTerminalNode(s.text), nil
		default: // special
			return specialNode(s.text), nil
		}
	}
	return nil, p.errorf(t, "unknown railroad constructor %q", t.text)
}

// ---- railroad-abnf-beta：RFC 5234 ABNF ----

// parseABNF 解析 ABNF 规则列表：`name = alternation ;`。
func (p *tokenParser) parseABNF(d *Diagram) error {
	for p.peek().kind != tokEOF {
		nameTok := p.next()
		if nameTok.kind != tokIdent {
			return p.errorf(nameTok, "expected ABNF rule name, got %s", describeToken(nameTok))
		}
		if eq := p.next(); eq.kind != tokEqual {
			return p.errorf(eq, "expected '=' after rule name %q, got %s", nameTok.text, describeToken(eq))
		}
		def, err := p.parseABNFAlternation()
		if err != nil {
			return err
		}
		if semi := p.next(); semi.kind != tokSemi {
			return p.errorf(semi, "expected ';' after rule %q, got %s", nameTok.text, describeToken(semi))
		}
		d.Rules = append(d.Rules, &Rule{Name: nameTok.text, Def: def})
	}
	return nil
}

// parseABNFAlternation 解析 `concatenation ('/' concatenation)*`。
func (p *tokenParser) parseABNFAlternation() (*Node, error) {
	var alts []*Node
	for {
		c, err := p.parseABNFConcatenation()
		if err != nil {
			return nil, err
		}
		alts = append(alts, c)
		if p.peek().kind == tokSlash {
			p.next()
			continue
		}
		break
	}
	return choiceNode(alts), nil
}

// parseABNFConcatenation 解析 `element+`。
func (p *tokenParser) parseABNFConcatenation() (*Node, error) {
	var elems []*Node
	for p.startsABNFElement() {
		e, err := p.parseABNFElement()
		if err != nil {
			return nil, err
		}
		elems = append(elems, e)
	}
	if len(elems) == 0 {
		t := p.peek()
		return nil, p.errorf(t, "expected ABNF element, got %s", describeToken(t))
	}
	return sequenceNode(elems), nil
}

// startsABNFElement 判断当前词法单元能否开启一个 ABNF 元素。
func (p *tokenParser) startsABNFElement() bool {
	switch p.peek().kind {
	case tokRepeat, tokString, tokNumVal, tokIdent, tokLParen, tokLBracket:
		return true
	}
	return false
}

// parseABNFElement 解析 `repeat? primary`，并把重复前缀折叠成
// optional / repetition 节点。
func (p *tokenParser) parseABNFElement() (*Node, error) {
	repeat := ""
	if t := p.peek(); t.kind == tokRepeat {
		repeat = t.text
		p.next()
	}
	inner, err := p.parseABNFPrimary()
	if err != nil {
		return nil, err
	}
	if repeat == "" {
		return inner, nil
	}
	min, max, ok := parseABNFRepeat(repeat)
	if !ok {
		return nil, p.errorf(p.peek(), "invalid ABNF repeat %q", repeat)
	}
	if min == 0 && max == 1 {
		return optionalNode(inner), nil
	}
	return repetitionNode(inner, min, max), nil
}

// parseABNFRepeat 把 ABNF 重复前缀解析成次数区间。
// `*` -> 0..∞，`1*` -> 1..∞，`*3` -> 0..3，`2*4` -> 2..4，`3` -> 3..3。
func parseABNFRepeat(repeat string) (min, max int, ok bool) {
	if strings.Contains(repeat, "*") {
		parts := strings.SplitN(repeat, "*", 2)
		min = 0
		if parts[0] != "" {
			v, err := strconv.Atoi(parts[0])
			if err != nil {
				return 0, 0, false
			}
			min = v
		}
		max = Unbounded
		if parts[1] != "" {
			v, err := strconv.Atoi(parts[1])
			if err != nil {
				return 0, 0, false
			}
			max = v
		}
		return min, max, true
	}
	v, err := strconv.Atoi(repeat)
	if err != nil {
		return 0, 0, false
	}
	return v, v, true
}

// parseABNFPrimary 解析 ABNF 的原子：字符串、数字值、规则名、
// 分组 `( ... )` 与可选分组 `[ ... ]`。
func (p *tokenParser) parseABNFPrimary() (*Node, error) {
	t := p.next()
	switch t.kind {
	case tokString, tokNumVal:
		return terminalNode(t.text), nil
	case tokIdent:
		return nonTerminalNode(t.text), nil
	case tokLParen:
		alt, err := p.parseABNFAlternation()
		if err != nil {
			return nil, err
		}
		if err := p.expect(tokRParen, "')'"); err != nil {
			return nil, err
		}
		return alt, nil
	case tokLBracket:
		alt, err := p.parseABNFAlternation()
		if err != nil {
			return nil, err
		}
		if err := p.expect(tokRBracket, "']'"); err != nil {
			return nil, err
		}
		return optionalNode(alt), nil
	}
	return nil, p.errorf(t, "expected ABNF primary, got %s", describeToken(t))
}

// ---- railroad-ebnf-beta：W3C / ISO 14977 EBNF ----

// parseEBNF 解析 EBNF 规则列表：`name ('=' | '::=') choice ;`。
func (p *tokenParser) parseEBNF(d *Diagram) error {
	for p.peek().kind != tokEOF {
		nameTok := p.next()
		if nameTok.kind != tokIdent {
			return p.errorf(nameTok, "expected EBNF rule name, got %s", describeToken(nameTok))
		}
		if eq := p.next(); eq.kind != tokEqual {
			return p.errorf(eq, "expected '=' or '::=' after rule name %q, got %s", nameTok.text, describeToken(eq))
		}
		def, err := p.parseEBNFChoice()
		if err != nil {
			return err
		}
		if semi := p.next(); semi.kind != tokSemi {
			return p.errorf(semi, "expected ';' after rule %q, got %s", nameTok.text, describeToken(semi))
		}
		d.Rules = append(d.Rules, &Rule{Name: nameTok.text, Def: def})
	}
	return nil
}

// parseEBNFChoice 解析 `sequence ('|' sequence)*`。
func (p *tokenParser) parseEBNFChoice() (*Node, error) {
	var alts []*Node
	for {
		s, err := p.parseEBNFSequence()
		if err != nil {
			return nil, err
		}
		alts = append(alts, s)
		if p.peek().kind == tokPipe {
			p.next()
			continue
		}
		break
	}
	return choiceNode(alts), nil
}

// parseEBNFSequence 解析 `term (','? term)*`。
func (p *tokenParser) parseEBNFSequence() (*Node, error) {
	first, err := p.parseEBNFTerm()
	if err != nil {
		return nil, err
	}
	elems := []*Node{first}
	for {
		if p.peek().kind == tokComma {
			p.next()
		}
		if !p.startsEBNFTerm() {
			break
		}
		term, err := p.parseEBNFTerm()
		if err != nil {
			return nil, err
		}
		elems = append(elems, term)
	}
	return sequenceNode(elems), nil
}

// startsEBNFTerm 判断当前词法单元能否开启一个 EBNF 项。
func (p *tokenParser) startsEBNFTerm() bool {
	switch p.peek().kind {
	case tokString, tokSpecial, tokIdent, tokLParen, tokLBracket, tokLBrace:
		return true
	}
	return false
}

// parseEBNFTerm 解析 `primary postfix*`，把后缀运算符折叠成
// optional / repetition / 例外序列。
func (p *tokenParser) parseEBNFTerm() (*Node, error) {
	node, err := p.parseEBNFPrimary()
	if err != nil {
		return nil, err
	}
	for {
		switch p.peek().kind {
		case tokQuestion:
			p.next()
			node = optionalNode(node)
		case tokStar:
			p.next()
			node = repetitionNode(node, 0, Unbounded)
		case tokPlus:
			p.next()
			node = repetitionNode(node, 1, Unbounded)
		case tokMinus:
			p.next()
			except, err := p.parseEBNFPrimary()
			if err != nil {
				return nil, err
			}
			node = sequenceNode([]*Node{node, terminalNode("-"), except})
		default:
			return node, nil
		}
	}
}

// parseEBNFPrimary 解析 EBNF 的原子：终结符、特殊序列、非终结符、
// 分组 `( )`、可选 `[ ]` 与重复 `{ }`。
func (p *tokenParser) parseEBNFPrimary() (*Node, error) {
	t := p.next()
	switch t.kind {
	case tokString:
		return terminalNode(t.text), nil
	case tokSpecial:
		return specialNode(t.text), nil
	case tokIdent:
		return nonTerminalNode(t.text), nil
	case tokLParen:
		ch, err := p.parseEBNFChoice()
		if err != nil {
			return nil, err
		}
		if err := p.expect(tokRParen, "')'"); err != nil {
			return nil, err
		}
		return ch, nil
	case tokLBracket:
		ch, err := p.parseEBNFChoice()
		if err != nil {
			return nil, err
		}
		if err := p.expect(tokRBracket, "']'"); err != nil {
			return nil, err
		}
		return optionalNode(ch), nil
	case tokLBrace:
		ch, err := p.parseEBNFChoice()
		if err != nil {
			return nil, err
		}
		if err := p.expect(tokRBrace, "'}'"); err != nil {
			return nil, err
		}
		return repetitionNode(ch, 0, Unbounded), nil
	}
	return nil, p.errorf(t, "expected EBNF primary, got %s", describeToken(t))
}

// ---- railroad-peg-beta：解析表达式文法（PEG） ----

// parsePEG 解析 PEG 规则列表：`name <- orderedChoice ;`。
func (p *tokenParser) parsePEG(d *Diagram) error {
	for p.peek().kind != tokEOF {
		nameTok := p.next()
		if nameTok.kind != tokIdent {
			return p.errorf(nameTok, "expected PEG rule name, got %s", describeToken(nameTok))
		}
		if a := p.next(); a.kind != tokAssign {
			return p.errorf(a, "expected '<-' after rule name %q, got %s", nameTok.text, describeToken(a))
		}
		def, err := p.parsePEGOrderedChoice()
		if err != nil {
			return err
		}
		if semi := p.next(); semi.kind != tokSemi {
			return p.errorf(semi, "expected ';' after rule %q, got %s", nameTok.text, describeToken(semi))
		}
		d.Rules = append(d.Rules, &Rule{Name: nameTok.text, Def: def})
	}
	return nil
}

// parsePEGOrderedChoice 解析 `sequence ('/' sequence)*`。
func (p *tokenParser) parsePEGOrderedChoice() (*Node, error) {
	var alts []*Node
	for {
		s, err := p.parsePEGSequence()
		if err != nil {
			return nil, err
		}
		alts = append(alts, s)
		if p.peek().kind == tokSlash {
			p.next()
			continue
		}
		break
	}
	return choiceNode(alts), nil
}

// parsePEGSequence 解析 `prefix+`。
func (p *tokenParser) parsePEGSequence() (*Node, error) {
	var elems []*Node
	for p.startsPEGPrefix() {
		e, err := p.parsePEGPrefix()
		if err != nil {
			return nil, err
		}
		elems = append(elems, e)
	}
	if len(elems) == 0 {
		t := p.peek()
		return nil, p.errorf(t, "expected PEG expression, got %s", describeToken(t))
	}
	return sequenceNode(elems), nil
}

// startsPEGPrefix 判断当前词法单元能否开启一个 PEG 前缀表达式。
func (p *tokenParser) startsPEGPrefix() bool {
	switch p.peek().kind {
	case tokAmp, tokBang, tokString, tokIdent, tokLParen, tokDot:
		return true
	}
	return false
}

// parsePEGPrefix 解析 `('&' | '!')? suffix`；前瞻谓词折叠成 special 节点。
func (p *tokenParser) parsePEGPrefix() (*Node, error) {
	op := ""
	if t := p.peek(); t.kind == tokAmp || t.kind == tokBang {
		op = t.text
		p.next()
	}
	inner, err := p.parsePEGSuffix()
	if err != nil {
		return nil, err
	}
	if op == "" {
		return inner, nil
	}
	return specialNode(op + pegNodeLabel(inner)), nil
}

// parsePEGSuffix 解析 `primary ('?' | '*' | '+')?`。
func (p *tokenParser) parsePEGSuffix() (*Node, error) {
	inner, err := p.parsePEGPrimary()
	if err != nil {
		return nil, err
	}
	switch p.peek().kind {
	case tokQuestion:
		p.next()
		return optionalNode(inner), nil
	case tokStar:
		p.next()
		return repetitionNode(inner, 0, Unbounded), nil
	case tokPlus:
		p.next()
		return repetitionNode(inner, 1, Unbounded), nil
	}
	return inner, nil
}

// parsePEGPrimary 解析 PEG 的原子：字面量、标识符、分组与任意字符 `.`。
func (p *tokenParser) parsePEGPrimary() (*Node, error) {
	t := p.next()
	switch t.kind {
	case tokString:
		return terminalNode(t.text), nil
	case tokIdent:
		return nonTerminalNode(t.text), nil
	case tokDot:
		return specialNode("."), nil
	case tokLParen:
		ch, err := p.parsePEGOrderedChoice()
		if err != nil {
			return nil, err
		}
		if err := p.expect(tokRParen, "')'"); err != nil {
			return nil, err
		}
		return ch, nil
	}
	return nil, p.errorf(t, "expected PEG primary, got %s", describeToken(t))
}

// pegNodeLabel 把节点渲染成前瞻谓词标签里的简短文本，对齐上游
// pegParser.ts 的 nodeToLabel。
func pegNodeLabel(n *Node) string {
	switch n.Kind {
	case KindTerminal:
		return `"` + n.Text + `"`
	case KindNonTerminal:
		return n.Text
	case KindSpecial:
		return n.Text
	}
	return "(...)"
}
