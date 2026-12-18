package railroad

import (
	"fmt"
	"regexp"
	"strings"
)

// tokenKind 是四种文法共用的词法单元种类。
type tokenKind int

const (
	tokEOF tokenKind = iota
	tokIdent
	tokString
	tokNumVal // ABNF 的数字值，例如 %x41、%x30-39
	tokSpecial
	tokRepeat // ABNF 的重复前缀：*、1*、2*4、3
	tokEqual  // = 或 ::=
	tokAssign // <-
	tokSemi
	tokComma
	tokLParen
	tokRParen
	tokLBracket
	tokRBracket
	tokLBrace
	tokRBrace
	tokSlash
	tokPipe
	tokQuestion
	tokStar
	tokPlus
	tokMinus
	tokAmp
	tokBang
	tokDot
)

// token 带 1 起始行号（相对 front-matter 之后的正文）。
type token struct {
	kind tokenKind
	text string
	line int
}

// abnfNumValRe 对齐上游 ABNF_NUMVAL 终结符：
// `%[xXdDbB][0-9A-Fa-f]+(?:-[0-9A-Fa-f]+|\.[0-9A-Fa-f]+)*`。
var abnfNumValRe = regexp.MustCompile(`^%[xXdDbB][0-9A-Fa-f]+(?:-[0-9A-Fa-f]+|\.[0-9A-Fa-f]+)*`)

// commentStyle 决定各语法支持哪些注释形式。
type commentStyle int

const (
	// commentsC 是 railroad-beta：`%%` 行注释与 `/* */` 块注释。
	commentsC commentStyle = iota
	// commentsABNF 是 ABNF：`%%` 行注释与 `;` 行注释。
	commentsABNF
	// commentsEBNF 是 EBNF：`%%`、`/* */` 与 ISO 的 `(* *)`。
	commentsEBNF
	// commentsPEG 是 PEG：`%%` 与 `#` 行注释。
	commentsPEG
)

// lexer 是按字节扫描的小型词法扫描器；所有语法关键字与标点都是 ASCII。
type lexer struct {
	src  string
	pos  int
	line int
}

func newLexer(src string) *lexer {
	return &lexer{src: src, line: 1}
}

func (l *lexer) eof() bool { return l.pos >= len(l.src) }

func (l *lexer) peekByte() byte {
	if l.eof() {
		return 0
	}
	return l.src[l.pos]
}

func (l *lexer) hasPrefix(p string) bool {
	return strings.HasPrefix(l.src[l.pos:], p)
}

// advance 前进 n 个字节并维护行号。
func (l *lexer) advance(n int) {
	for i := 0; i < n && l.pos < len(l.src); i++ {
		if l.src[l.pos] == '\n' {
			l.line++
		}
		l.pos++
	}
}

func (l *lexer) skipSpaces() {
	for !l.eof() {
		switch l.src[l.pos] {
		case ' ', '\t', '\r', '\n':
			l.advance(1)
		default:
			return
		}
	}
}

func (l *lexer) skipLine() {
	for !l.eof() && l.src[l.pos] != '\n' {
		l.advance(1)
	}
}

// skipUntil 跳过直到 end 之前的内容并消费 end。
func (l *lexer) skipUntil(end string, startLine int) error {
	idx := strings.Index(l.src[l.pos:], end)
	if idx < 0 {
		return &ParseError{Line: startLine, Msg: fmt.Sprintf("unterminated comment: missing %q", end)}
	}
	l.advance(idx + len(end))
	return nil
}

// skipDirective 跳过 `%%{ ... }%%` 指令块，本包不解析其中的配置。
func (l *lexer) skipDirective() error {
	start := l.line
	l.advance(3) // 消费 "%%{"
	return l.skipUntil("}%%", start)
}

// skipTrivia 跳过空白与注释。ABNF 的 `;` 注释需要与规则终止符 `;` 区分，
// 所以留给 lexABNF 在“行尾 `;` 后还有内容”时按注释跳过。
func (l *lexer) skipTrivia(style commentStyle) error {
	for {
		l.skipSpaces()
		startLine := l.line
		switch {
		case l.hasPrefix("%%{"):
			if err := l.skipDirective(); err != nil {
				return err
			}
			continue
		case l.hasPrefix("%%"):
			l.skipLine()
			continue
		}
		switch style {
		case commentsC, commentsEBNF:
			if l.hasPrefix("/*") {
				l.advance(2)
				if err := l.skipUntil("*/", startLine); err != nil {
					return err
				}
				continue
			}
		}
		if style == commentsEBNF && l.hasPrefix("(*") {
			l.advance(2)
			if err := l.skipUntil("*)", startLine); err != nil {
				return err
			}
			continue
		}
		if style == commentsPEG && l.peekByte() == '#' {
			l.skipLine()
			continue
		}
		if style == commentsABNF && l.peekByte() == ';' {
			// 上游 ABNF 把 `;` 到行尾都当作隐藏注释，同时规则又以 `;`
			// 结束。这里采用与上游一致的判定：`;` 之后到行尾还有非空
			// 内容时是注释，否则是规则终止符。
			rest := l.src[l.pos+1:]
			if nl := strings.IndexByte(rest, '\n'); nl >= 0 {
				rest = rest[:nl]
			}
			if strings.TrimSpace(rest) != "" {
				l.skipLine()
				continue
			}
		}
		return nil
	}
}

// readString 读取带引号的字面量并返回去引号、按上游 valueConverter 规则
// 反解转义后的内容。escapes 为 false 时（ABNF）不做转义处理。
func (l *lexer) readString(quote byte, escapes bool) (string, error) {
	startLine := l.line
	l.advance(1)
	var b strings.Builder
	for !l.eof() {
		c := l.src[l.pos]
		if escapes && c == '\\' {
			if l.pos+1 >= len(l.src) {
				break
			}
			l.advance(1)
			e := l.src[l.pos]
			l.advance(1)
			switch e {
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			default:
				b.WriteByte(e)
			}
			continue
		}
		if c == quote {
			l.advance(1)
			return b.String(), nil
		}
		b.WriteByte(c)
		l.advance(1)
	}
	return "", &ParseError{Line: startLine, Msg: fmt.Sprintf("unterminated string literal: missing %s", string(quote))}
}

func isIdentStart(c byte) bool {
	return c == '_' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z'
}

func isIdentPart(c byte) bool {
	return isIdentStart(c) || c >= '0' && c <= '9' || c == '-'
}

func isABNFIdentStart(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z'
}

func isABNFIdentPart(c byte) bool {
	return isABNFIdentStart(c) || c >= '0' && c <= '9' || c == '-'
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// readIdent 读取标识符；start / part 决定字符集（ABNF 规则名不含下划线）。
func (l *lexer) readIdent(start, part func(byte) bool) string {
	begin := l.pos
	if !l.eof() && start(l.src[l.pos]) {
		l.advance(1)
		for !l.eof() && part(l.src[l.pos]) {
			l.advance(1)
		}
	}
	return l.src[begin:l.pos]
}

// tryEBNFSpecial 尝试读取 EBNF 的特殊序列 `? ... ?`。
//
// 对齐上游 EBNF_SPECIAL_SEQUENCE 的前瞻：两个 `?` 之间不能有 `;` 或另一个
// `?`，且必须至少包含一个非空白字符；否则开头的 `?` 退回为后缀运算符。
func (l *lexer) tryEBNFSpecial() (string, bool) {
	startLine := l.line
	i := l.pos + 1
	hasContent := false
	for i < len(l.src) {
		c := l.src[i]
		if c == ';' {
			return "", false
		}
		if c == '?' {
			if !hasContent {
				return "", false
			}
			text := strings.TrimSpace(l.src[l.pos+1 : i])
			l.line = startLine
			l.advance(i - l.pos + 1)
			return text, true
		}
		if c != ' ' && c != '\t' && c != '\r' && c != '\n' {
			hasContent = true
		}
		i++
	}
	return "", false
}

// simpleToken 把单字符标点映射成词法单元。四种语法共用这套标点，
// 具体某一种语法是否接受由语法分析器负责报错。
func simpleToken(c byte) (token, bool) {
	var k tokenKind
	switch c {
	case '=':
		k = tokEqual
	case ';':
		k = tokSemi
	case ',':
		k = tokComma
	case '(':
		k = tokLParen
	case ')':
		k = tokRParen
	case '[':
		k = tokLBracket
	case ']':
		k = tokRBracket
	case '{':
		k = tokLBrace
	case '}':
		k = tokRBrace
	case '/':
		k = tokSlash
	case '|':
		k = tokPipe
	case '?':
		k = tokQuestion
	case '*':
		k = tokStar
	case '+':
		k = tokPlus
	case '-':
		k = tokMinus
	case '&':
		k = tokAmp
	case '!':
		k = tokBang
	case '.':
		k = tokDot
	default:
		return token{}, false
	}
	return token{kind: k, text: string(c)}, true
}

// eofLine 返回 EOF 词法单元的行号：取最后一个已发出词法单元的行，
// 这样“缺少分号”之类的错误会指向规则所在行而不是文件末尾的空行。
func eofLine(toks []token, fallback int) int {
	if len(toks) > 0 {
		return toks[len(toks)-1].line
	}
	return fallback
}

func unexpectedChar(line int, c byte) error {
	return &ParseError{Line: line, Msg: fmt.Sprintf("unexpected character %q", string(c))}
}

// lexRailroad 是 `railroad-beta` 的词法分析器。
func lexRailroad(src string) ([]token, error) {
	l := newLexer(src)
	var out []token
	for {
		if err := l.skipTrivia(commentsC); err != nil {
			return nil, err
		}
		if l.eof() {
			return append(out, token{kind: tokEOF, line: eofLine(out, l.line)}), nil
		}
		line := l.line
		c := l.peekByte()
		switch {
		case isIdentStart(c):
			out = append(out, token{kind: tokIdent, text: l.readIdent(isIdentStart, isIdentPart), line: line})
		case c == '"' || c == '\'':
			s, err := l.readString(c, true)
			if err != nil {
				return nil, err
			}
			out = append(out, token{kind: tokString, text: s, line: line})
		default:
			tk, ok := simpleToken(c)
			if !ok {
				return nil, unexpectedChar(line, c)
			}
			l.advance(1)
			tk.line = line
			out = append(out, tk)
		}
	}
}

// lexABNF 是 `railroad-abnf-beta` 的词法分析器。
func lexABNF(src string) ([]token, error) {
	l := newLexer(src)
	var out []token
	for {
		if err := l.skipTrivia(commentsABNF); err != nil {
			return nil, err
		}
		if l.eof() {
			return append(out, token{kind: tokEOF, line: eofLine(out, l.line)}), nil
		}
		line := l.line
		c := l.peekByte()
		switch {
		case isABNFIdentStart(c):
			out = append(out, token{kind: tokIdent, text: l.readIdent(isABNFIdentStart, isABNFIdentPart), line: line})
		case c == '"':
			s, err := l.readString('"', false)
			if err != nil {
				return nil, err
			}
			out = append(out, token{kind: tokString, text: s, line: line})
		case c == '%':
			m := abnfNumValRe.FindString(l.src[l.pos:])
			if m == "" {
				return nil, &ParseError{Line: line, Msg: "invalid ABNF numeric value"}
			}
			l.advance(len(m))
			out = append(out, token{kind: tokNumVal, text: m, line: line})
		case isDigit(c):
			// `[0-9]*\*[0-9]*` 或 `[0-9]+`。
			j := l.pos
			for j < len(l.src) && isDigit(l.src[j]) {
				j++
			}
			if j < len(l.src) && l.src[j] == '*' {
				j++
				for j < len(l.src) && isDigit(l.src[j]) {
					j++
				}
			}
			text := l.src[l.pos:j]
			l.advance(j - l.pos)
			out = append(out, token{kind: tokRepeat, text: text, line: line})
		case c == '*':
			// `[0-9]*\*[0-9]*` 的 `*` / `*n` 形式。
			j := l.pos + 1
			for j < len(l.src) && isDigit(l.src[j]) {
				j++
			}
			text := l.src[l.pos:j]
			l.advance(j - l.pos)
			out = append(out, token{kind: tokRepeat, text: text, line: line})
		default:
			tk, ok := simpleToken(c)
			if !ok {
				return nil, unexpectedChar(line, c)
			}
			l.advance(1)
			tk.line = line
			out = append(out, tk)
		}
	}
}

// lexEBNF 是 `railroad-ebnf-beta` 的词法分析器。
func lexEBNF(src string) ([]token, error) {
	l := newLexer(src)
	var out []token
	for {
		if err := l.skipTrivia(commentsEBNF); err != nil {
			return nil, err
		}
		if l.eof() {
			return append(out, token{kind: tokEOF, line: eofLine(out, l.line)}), nil
		}
		line := l.line
		c := l.peekByte()
		switch {
		case l.hasPrefix("::="):
			l.advance(3)
			out = append(out, token{kind: tokEqual, text: "::=", line: line})
		case isIdentStart(c):
			out = append(out, token{kind: tokIdent, text: l.readIdent(isIdentStart, isIdentPart), line: line})
		case c == '"' || c == '\'':
			s, err := l.readString(c, true)
			if err != nil {
				return nil, err
			}
			out = append(out, token{kind: tokString, text: s, line: line})
		case c == '?':
			if text, ok := l.tryEBNFSpecial(); ok {
				out = append(out, token{kind: tokSpecial, text: text, line: line})
				continue
			}
			l.advance(1)
			out = append(out, token{kind: tokQuestion, text: "?", line: line})
		default:
			tk, ok := simpleToken(c)
			if !ok {
				return nil, unexpectedChar(line, c)
			}
			l.advance(1)
			tk.line = line
			out = append(out, tk)
		}
	}
}

// lexPEG 是 `railroad-peg-beta` 的词法分析器。
func lexPEG(src string) ([]token, error) {
	l := newLexer(src)
	var out []token
	for {
		if err := l.skipTrivia(commentsPEG); err != nil {
			return nil, err
		}
		if l.eof() {
			return append(out, token{kind: tokEOF, line: eofLine(out, l.line)}), nil
		}
		line := l.line
		c := l.peekByte()
		switch {
		case l.hasPrefix("<-"):
			l.advance(2)
			out = append(out, token{kind: tokAssign, text: "<-", line: line})
		case isIdentStart(c):
			out = append(out, token{kind: tokIdent, text: l.readIdent(isIdentStart, isIdentPart), line: line})
		case c == '"' || c == '\'':
			s, err := l.readString(c, true)
			if err != nil {
				return nil, err
			}
			out = append(out, token{kind: tokString, text: s, line: line})
		default:
			tk, ok := simpleToken(c)
			if !ok {
				return nil, unexpectedChar(line, c)
			}
			l.advance(1)
			tk.line = line
			out = append(out, tk)
		}
	}
}

// lexSource 按语法名分派到对应的词法分析器。
func lexSource(src, syntax string) ([]token, error) {
	switch syntax {
	case SyntaxRailroad:
		return lexRailroad(src)
	case SyntaxABNF:
		return lexABNF(src)
	case SyntaxEBNF:
		return lexEBNF(src)
	case SyntaxPEG:
		return lexPEG(src)
	}
	return nil, &ParseError{Line: 1, Msg: fmt.Sprintf("unknown syntax %q", syntax)}
}
