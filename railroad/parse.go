package railroad

import (
	"fmt"
	"strings"

	"github.com/xmengnet/go-mermaid/diagram"
)

// ParseError 是带 1 起始行号的铁路图语法错误。行号相对 YAML front-matter
// 之后的正文；解析失败时不会 panic。
type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("railroad: line %d: %s", e.Line, e.Msg)
	}
	return "railroad: " + e.Msg
}

// Parse 解析一份铁路图文法源码。
//
// 入口关键字决定文法：
//   - `railroad-beta`：Mermaid 的铁路图 IR 构造器语法
//     （terminal/nonterminal/sequence/choice/optional/zeroOrMore/
//     oneOrMore/special）；
//   - `railroad-abnf-beta`：RFC 5234 ABNF；
//   - `railroad-ebnf-beta`：W3C 与 ISO 14977 两种写法的 EBNF；
//   - `railroad-peg-beta`：解析表达式文法（PEG）。
//
// 它先调用 diagram.StripFrontmatter 去除开头的 YAML front-matter，并把
// front-matter 里的 title 存到 Diagram.Title；源码中的 `title` 语句会覆盖
// 该标题。`%%` 注释、`%%{ ... }%%` 指令块与各语法自己的注释都会被跳过。
// 错误统一返回 *ParseError，带从 1 开始的正文行号。
func Parse(src string) (*Diagram, error) {
	body, title := diagram.StripFrontmatter(src)
	d := &Diagram{Title: title}
	lines := splitSourceLines(body)

	syntax, kwLine, kwCol, kwLen, ok := detectSyntax(lines)
	if !ok {
		return nil, &ParseError{
			Line: kwLine + 1,
			Msg:  "expected railroad-beta, railroad-abnf-beta, railroad-ebnf-beta or railroad-peg-beta header",
		}
	}
	d.Syntax = syntax
	// 只抹掉关键字本身，保留同一行里关键字之后的内容（例如把第一条规则
	// 写在关键字同一行）。
	lines[kwLine] = strings.Repeat(" ", kwCol+kwLen) + lines[kwLine][kwCol+kwLen:]

	if err := extractMeta(d, lines, syntax); err != nil {
		return nil, err
	}

	toks, err := lexSource(strings.Join(lines, "\n"), syntax)
	if err != nil {
		return nil, err
	}
	p := &tokenParser{toks: toks}
	switch syntax {
	case SyntaxRailroad:
		err = p.parseRailroad(d)
	case SyntaxABNF:
		err = p.parseABNF(d)
	case SyntaxEBNF:
		err = p.parseEBNF(d)
	case SyntaxPEG:
		err = p.parsePEG(d)
	}
	if err != nil {
		return nil, err
	}
	return d, nil
}

// splitSourceLines 统一换行符并按行切分，保持行号与原文一致。
func splitSourceLines(src string) []string {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	src = strings.ReplaceAll(src, "\r", "\n")
	return strings.Split(src, "\n")
}

// syntaxKeywords 按长度从长到短排列，避免 `railroad-beta` 抢先匹配。
var syntaxKeywords = []struct {
	keyword string
	syntax  string
}{
	{"railroad-abnf-beta", SyntaxABNF},
	{"railroad-ebnf-beta", SyntaxEBNF},
	{"railroad-peg-beta", SyntaxPEG},
	{"railroad-beta", SyntaxRailroad},
}

// detectSyntax 找到第一条有效内容行并识别入口关键字。返回关键字所在的
// 行下标、行内字节偏移、关键字长度与是否识别成功；失败时行下标指向
// 第一条有效内容行（空输入为 0），便于报错。
func detectSyntax(lines []string) (syntax string, lineIdx, col, kwLen int, ok bool) {
	for i := 0; i < len(lines); i++ {
		trim := strings.TrimSpace(lines[i])
		switch {
		case trim == "":
			continue
		case strings.HasPrefix(trim, "%%{"):
			// 跨行指令块整块跳过。
			j := i
			for j < len(lines) && !strings.Contains(lines[j], "}%%") {
				j++
			}
			if j >= len(lines) {
				return "", i, 0, 0, false
			}
			i = j
			continue
		case strings.HasPrefix(trim, "%%"), strings.HasPrefix(trim, "#"):
			continue
		case strings.HasPrefix(trim, "/*"):
			// 关键字之前的块注释整块跳过。
			j := i
			for j < len(lines) && !strings.Contains(lines[j], "*/") {
				j++
			}
			if j >= len(lines) {
				return "", i, 0, 0, false
			}
			i = j
			continue
		case strings.HasPrefix(trim, "(*"):
			j := i
			for j < len(lines) && !strings.Contains(lines[j], "*)") {
				j++
			}
			if j >= len(lines) {
				return "", i, 0, 0, false
			}
			i = j
			continue
		}
		lower := strings.ToLower(trim)
		for _, cand := range syntaxKeywords {
			if !strings.HasPrefix(lower, cand.keyword) {
				continue
			}
			rest := trim[len(cand.keyword):]
			// 关键字后面只能是行尾、空白或 `%%` 注释；上游 token builder
			// 用 `(?:(?=%%)|(?!\S))` 做同样的边界限制。
			if rest == "" || rest[0] == ' ' || rest[0] == '\t' || strings.HasPrefix(rest, "%%") {
				return cand.syntax, i, len(lines[i]) - len(trim), len(cand.keyword), true
			}
		}
		return "", i, 0, 0, false
	}
	return "", 0, 0, 0, false
}

// cutKeyword 判断 s 是否以关键字 kw 开头并紧跟行尾或空白。
func cutKeyword(s, kw string) (string, bool) {
	if !strings.HasPrefix(s, kw) {
		return "", false
	}
	if len(s) == len(kw) {
		return "", true
	}
	switch s[len(kw)] {
	case ' ', '\t':
		return s[len(kw):], true
	}
	return "", false
}

// cutMetaPrefix 匹配 `kw` 后跟可选空白再跟 `:` 或 `{`，返回分隔符之后的
// 文本以及分隔符是否为 `{`。它对齐上游 ACC_TITLE / ACC_DESCR 终结符
// 允许 `accTitle:`（冒号前无空格）的写法。
func cutMetaPrefix(s, kw string) (rest string, brace, ok bool) {
	if !strings.HasPrefix(s, kw) {
		return "", false, false
	}
	i := len(kw)
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	if i >= len(s) {
		return "", false, false
	}
	switch s[i] {
	case ':':
		return s[i+1:], false, true
	case '{':
		return s[i+1:], true, true
	}
	return "", false, false
}

// extractMeta 在词法分析前逐行剥离 title / accTitle / accDescr 语句并写回
// d，同时把对应行清空以保持行号不变。
func extractMeta(d *Diagram, lines []string, syntax string) error {
	decode := syntax != SyntaxABNF
	blockEnd := ""
	for i := 0; i < len(lines); i++ {
		raw := lines[i]
		trim := strings.TrimSpace(raw)
		if trim == "" {
			continue
		}
		if blockEnd != "" {
			if strings.Contains(raw, blockEnd) {
				blockEnd = ""
			}
			continue
		}
		if strings.HasPrefix(trim, "%%{") {
			if !strings.Contains(raw, "}%%") {
				blockEnd = "}%%"
			}
			continue
		}
		if strings.HasPrefix(trim, "%%") || strings.HasPrefix(trim, "#") {
			continue
		}
		if strings.HasPrefix(trim, "/*") {
			if !strings.Contains(trim, "*/") {
				blockEnd = "*/"
			}
			continue
		}
		if strings.HasPrefix(trim, "(*") {
			if !strings.Contains(trim, "*)") {
				blockEnd = "*)"
			}
			continue
		}

		if rest, ok := cutKeyword(trim, "title"); ok {
			after := strings.TrimLeft(rest, " \t")
			// `title = ...` / `title <- ...` / `title ::= ...` 是名为 title 的规则。
			if after == "" || (after[0] != '=' && after[0] != ':' && after[0] != '<') {
				d.Title = cleanTitle(rest, decode)
				lines[i] = ""
				continue
			}
		}
		if rest, brace, ok := cutMetaPrefix(trim, "accTitle"); ok && !brace {
			d.AccTitle = cleanMetaLine(rest)
			lines[i] = ""
			continue
		}
		if rest, brace, ok := cutMetaPrefix(trim, "accDescr"); ok {
			if brace {
				content, last, err := collectBraceText(lines, i, rest)
				if err != nil {
					return err
				}
				d.AccDescr = normalizeAccDescr(content)
				for k := i; k <= last; k++ {
					lines[k] = ""
				}
				i = last
				continue
			}
			d.AccDescr = cleanMetaLine(rest)
			lines[i] = ""
			continue
		}
	}
	return nil
}

// cleanTitle 按上游 TITLE 终结符与 valueConverter 的规则清洗标题：
// 在 `%%` 之前截断、折叠连续空白，并在解码语法下去掉成对引号并反解转义。
func cleanTitle(rest string, decode bool) string {
	s := cleanMetaLine(rest)
	if isQuoted(s) {
		if decode {
			return decodeString(s)
		}
		return s[1 : len(s)-1]
	}
	return s
}

// cleanMetaLine 在 `%%` 之前截断、去掉首尾空白并把连续的空白折叠成一个空格。
func cleanMetaLine(s string) string {
	if i := strings.Index(s, "%%"); i >= 0 {
		s = s[:i]
	}
	return collapseSpaces(strings.TrimSpace(s))
}

func isQuoted(s string) bool {
	if len(s) < 2 {
		return false
	}
	return s[0] == '"' && s[len(s)-1] == '"' || s[0] == '\'' && s[len(s)-1] == '\''
}

// decodeString 去掉成对引号并按上游 decodeEscapedString 反解 `\n`、`\r`、
// `\t` 与其它 `\x`（还原为 x）。
func decodeString(s string) string {
	if len(s) < 2 {
		return s
	}
	content := s[1 : len(s)-1]
	var b strings.Builder
	for i := 0; i < len(content); i++ {
		c := content[i]
		if c == '\\' && i+1 < len(content) {
			i++
			switch content[i] {
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			default:
				b.WriteByte(content[i])
			}
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

// collapseSpaces 把连续的空格与制表符折叠成一个空格（对齐上游
// `replace(/[\t ]{2,}/gm, ' ')`）。
func collapseSpaces(s string) string {
	var b strings.Builder
	prevSpace := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == ' ' || c == '\t' {
			if prevSpace {
				continue
			}
			prevSpace = true
			b.WriteByte(' ')
			continue
		}
		prevSpace = false
		b.WriteByte(c)
	}
	return b.String()
}

// collectBraceText 从第 start 行的 `{` 之后（rest）开始收集到配对的 `}`，
// 返回花括号之间的原始文本与 `}` 所在行下标。
func collectBraceText(lines []string, start int, rest string) (string, int, error) {
	var parts []string
	cur := rest
	for i := start; i < len(lines); i++ {
		if i > start {
			cur = lines[i]
		}
		if k := strings.IndexByte(cur, '}'); k >= 0 {
			parts = append(parts, cur[:k])
			return strings.Join(parts, "\n"), i, nil
		}
		parts = append(parts, cur)
	}
	return "", start, &ParseError{Line: start + 1, Msg: `unterminated accDescr block: missing "}"`}
}

// normalizeAccDescr 对齐上游多行 accDescr 的清洗：每行去掉首尾空白并折叠
// 连续空白，连续空行折叠成一个，并去掉首尾空行。
func normalizeAccDescr(s string) string {
	raw := strings.Split(s, "\n")
	var out []string
	for _, line := range raw {
		line = collapseSpaces(strings.TrimSpace(line))
		if line == "" && (len(out) == 0 || out[len(out)-1] == "") {
			continue
		}
		out = append(out, line)
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return strings.Join(out, "\n")
}

// tokenParser 是四种递归下降语法分析器共用的小游标。
type tokenParser struct {
	toks []token
	pos  int
}

func (p *tokenParser) peek() token {
	if p.pos >= len(p.toks) {
		return token{kind: tokEOF, line: 1}
	}
	return p.toks[p.pos]
}

func (p *tokenParser) next() token {
	t := p.peek()
	if p.pos < len(p.toks) {
		p.pos++
	}
	return t
}

func (p *tokenParser) errorf(t token, format string, args ...any) error {
	return &ParseError{Line: t.line, Msg: fmt.Sprintf(format, args...)}
}

func describeToken(t token) string {
	if t.kind == tokEOF {
		return "end of input"
	}
	if t.text != "" {
		return fmt.Sprintf("%q", t.text)
	}
	return "token"
}
