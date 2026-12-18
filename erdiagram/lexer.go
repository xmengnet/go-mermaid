package erdiagram

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// scanner 是解析器驱动的字符级读取器。Mermaid 的 erDiagram.jison 是一对
// 词法/语法分析器，带有多种词法模式（normal、block、block_bq、style、
// 可访问标题/描述）；本 scanner 把这些模式收拢为显式的辅助方法，因为 ER
// 语法足够小，直接对字符做递归下降比维护记号流更清晰，并且能让每个错误都
// 带上行号。
type scanner struct {
	src  string
	pos  int
	line int
}

// 输入格式错误时返回 syntaxError。它总是携带出错字符的从 1 开始的行号。
type syntaxError struct {
	line int
	msg  string
}

func (e *syntaxError) Error() string {
	return fmt.Sprintf("erdiagram: line %d: %s", e.line, e.msg)
}

func (s *scanner) errorf(format string, args ...any) error {
	return &syntaxError{line: s.line, msg: fmt.Sprintf(format, args...)}
}

func (s *scanner) eof() bool { return s.pos >= len(s.src) }

// peekAt 返回偏移 n 处的字节，越界时返回 0。
func (s *scanner) peekAt(n int) byte {
	if s.pos+n >= len(s.src) || s.pos+n < 0 {
		return 0
	}
	return s.src[s.pos+n]
}

func (s *scanner) peek() byte { return s.peekAt(0) }

// advance 消费一个字节，并统计换行。
func (s *scanner) advance() byte {
	c := s.src[s.pos]
	s.pos++
	if c == '\n' {
		s.line++
	}
	return c
}

// advanceRune 消费一个 rune（size 个字节），并统计换行。
func (s *scanner) advanceRune(size int) {
	for i := 0; i < size && s.pos < len(s.src); i++ {
		s.advance()
	}
}

// skipSpaces 消费空格、制表符和回车符，jison 词法分析器在块之外正是跳过
// 这些字符。
func (s *scanner) skipSpaces() {
	for !s.eof() {
		switch s.peek() {
		case ' ', '\t', '\r':
			s.pos++
		default:
			return
		}
	}
}

// skipComment 消费一个 `%%` 注释，直到（不含）换行符。
func (s *scanner) skipComment() bool {
	if s.peek() != '%' || s.peekAt(1) != '%' {
		return false
	}
	for !s.eof() && s.peek() != '\n' {
		s.pos++
	}
	return true
}

func (s *scanner) atNewline() bool { return s.peek() == '\n' }

func (s *scanner) newline() {
	if s.atNewline() {
		s.advance()
	}
}

// skipToLineEnd 消费当前行的剩余内容。
func (s *scanner) skipToLineEnd() string {
	start := s.pos
	for !s.eof() && s.peek() != '\n' {
		s.pos++
	}
	return s.src[start:s.pos]
}

// restOfLine 返回当前行的剩余内容并消费掉它。
func (s *scanner) restOfLine() string {
	line := s.skipToLineEnd()
	return strings.TrimSpace(line)
}

// isWordByte 报告 b 是否可以出现在 entity 名称中，匹配 jison 规则
// `([^\x00-\x7F]|\w|\-|\*|\.)+` 再加数字。
func isWordByte(b byte) bool {
	switch {
	case b >= 'a' && b <= 'z', b >= 'A' && b <= 'Z', b >= '0' && b <= '9':
		return true
	case b == '_' || b == '-' || b == '*' || b == '.':
		return true
	case b >= 0x80:
		return true
	}
	return false
}

// isASCIINameByte 是 JavaScript 的 `\w` 字符类，用于 attribute 块词法规则
// 中的 `\b` 断言。
func isASCIINameByte(b byte) bool {
	return b == '_' || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

// isAttrByte 报告 b 是否可以出现在 attribute 单词中。jison 规则为
// `[\*A-Za-z_\u00C0-\uFFFF][A-Za-z0-9\-\_\[\]\(\)\.,\u00C0-\uFFFF\*]*`；
// 在此基础上还额外接受 '<' 和 '>', 好让 `List<string>` 保留下来，而这本来
// 就是波浪号转义（`type~T~`）想表达的内容。
func isAttrByte(b byte) bool {
	switch {
	case b >= 'a' && b <= 'z', b >= 'A' && b <= 'Z', b >= '0' && b <= '9':
		return true
	case b >= 0x80:
		return true
	}
	switch b {
	case '_', '-', '[', ']', '(', ')', '.', ',', '*', '<', '>', '$', '/', '#', '@', '!', '\'':
		return true
	}
	return false
}

// peekNonSpaceRun 返回光标处连续的非空白字节串，
// 遇到空白、'}'、'"' 或输入结束即停。
func (s *scanner) peekNonSpaceRun() string {
	i := s.pos
	for i < len(s.src) {
		switch s.src[i] {
		case ' ', '\t', '\r', '\n', '}', '"':
			return s.src[s.pos:i]
		}
		i++
	}
	return s.src[s.pos:i]
}

// readWord 读取一段连续的 isWordByte 字节。
func (s *scanner) readWord() string {
	start := s.pos
	for !s.eof() && isWordByte(s.peek()) {
		s.pos++
	}
	return s.src[start:s.pos]
}

// peekWord 返回下一个单词但不消费它。
func (s *scanner) peekWord() string {
	save := s.pos
	w := s.readWord()
	s.pos = save
	return w
}

// readQuoted 读取双引号字符串。当 strict 为真时适用 jison ENTITY_NAME 记号
// 的规则：至少一个字符，且不得包含 `%`、`\`、换行、垂直制表或退格，因为
// 这些会与注释处理和转义冲突。
func (s *scanner) readQuoted(strict bool) (string, error) {
	if s.peek() != '"' {
		return "", s.errorf("expected a quoted string")
	}
	open := s.line
	s.advance()
	start := s.pos
	for !s.eof() {
		c := s.peek()
		switch c {
		case '"':
			text := s.src[start:s.pos]
			s.advance()
			if strict && text == "" {
				return "", &syntaxError{line: open, msg: "entity name must not be empty"}
			}
			return text, nil
		case '\n', '\r', '\v', '\b':
			return "", &syntaxError{line: open, msg: "quoted text must not contain a line break"}
		case '%':
			if strict {
				return "", &syntaxError{line: open, msg: "entity name must not contain % (it starts a comment)"}
			}
		case '\\':
			if strict {
				return "", &syntaxError{line: open, msg: `entity name must not contain \ (it starts an escape)`}
			}
		}
		s.advance()
	}
	return "", &syntaxError{line: open, msg: "unterminated quoted string"}
}

// matchKeyword 在游标处消费给定的 ASCII 单词（忽略大小写），并要求其后是
// 单词边界。
func (s *scanner) matchKeyword(kw string) bool {
	if len(s.src)-s.pos < len(kw) {
		return false
	}
	if !strings.EqualFold(s.src[s.pos:s.pos+len(kw)], kw) {
		return false
	}
	if s.pos+len(kw) < len(s.src) && isWordByte(s.src[s.pos+len(kw)]) {
		return false
	}
	s.pos += len(kw)
	return true
}

// matchLiteral 在游标处消费字面量。
func (s *scanner) matchLiteral(literal string) bool {
	if strings.HasPrefix(s.src[s.pos:], literal) {
		s.pos += len(literal)
		return true
	}
	return false
}

// matchFold 在游标处消费字面量（忽略大小写），当 atWord 为真时要求单词在
// 此结束。
func (s *scanner) matchFold(literal string, atWord bool) bool {
	if len(s.src)-s.pos < len(literal) {
		return false
	}
	if !strings.EqualFold(s.src[s.pos:s.pos+len(literal)], literal) {
		return false
	}
	if atWord {
		end := s.pos + len(literal)
		if end < len(s.src) {
			r, _ := utf8.DecodeRuneInString(s.src[end:])
			if isNameRune(r) {
				return false
			}
		}
	}
	s.pos += len(literal)
	return true
}

// isNameRune 是 isWordByte 的 rune 版本。
func isNameRune(r rune) bool {
	if r >= 0x80 {
		return true
	}
	return isWordByte(byte(r))
}
