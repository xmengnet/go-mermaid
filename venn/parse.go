package venn

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/xmengnet/go-mermaid/diagram"
)

// Parse 解析一份 Mermaid venn 源码。
//
// 它先通过 diagram.StripFrontmatter 剥离 YAML front-matter 并把其中的
// title 存入 Diagram.Title；正文里的 `title` 语句会覆盖该标题。错误都带
// 从 1 开始的源码行号（已加回被 front-matter 占用的行数），并且不会 panic。
func Parse(src string) (*Diagram, error) {
	src = strings.TrimPrefix(src, "\uFEFF")
	src = strings.ReplaceAll(src, "\r\n", "\n")
	src = strings.ReplaceAll(src, "\r", "\n")

	body, title := diagram.StripFrontmatter(src)
	offset := 0
	if body != src {
		offset = strings.Count(src, "\n") - strings.Count(body, "\n")
		if offset < 0 {
			offset = 0
		}
	}

	p := &parser{
		d:     &Diagram{Title: title},
		known: map[string]bool{},
	}
	if err := p.run(body, offset); err != nil {
		return nil, err
	}
	return p.d, nil
}

type parser struct {
	d *Diagram
	// indentMode 对应上游 vennDB 的 indentMode：set/union 之后为真，
	// 遇到顶格语句后复位。
	indentMode bool
	// current 是最近一条 set/union 的集合组合，供缩进 text 简写使用。
	current []string
	// known 记录已声明的单元素集合，用于 union 的标识符校验。
	known map[string]bool
}

func (p *parser) run(src string, offset int) error {
	lines := strings.Split(src, "\n")
	header := false
	for i, raw := range lines {
		lineNo := i + 1 + offset
		line := stripComment(raw)
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		indented := line[0] == ' ' || line[0] == '\t'

		if !header {
			if !strings.EqualFold(trimmed, "venn-beta") {
				return &ParseError{lineNo, "expected venn-beta header"}
			}
			header = true
			continue
		}

		// 缩进 text 简写：`  text <id> [["标签"]]`，归属最近一次 set/union。
		if indented && p.indentMode {
			if rest, ok := keyword(trimmed, "text"); ok {
				if err := p.indentedText(rest, lineNo); err != nil {
					return err
				}
				continue
			}
		}
		if !indented {
			p.indentMode = false
		}

		// title 的正文可能包含词法单元之外的字符，先于分词处理。
		if rest, ok := keyword(trimmed, "title"); ok {
			p.d.Title = strings.TrimSpace(rest)
			continue
		}

		toks, err := lexLine(trimmed)
		if err != nil {
			return &ParseError{lineNo, err.Error()}
		}
		if err := p.statement(toks, lineNo); err != nil {
			return err
		}
	}
	if !header {
		return &ParseError{0, "expected venn-beta header"}
	}
	return nil
}

// statement 分派一条顶格语句。
func (p *parser) statement(toks []token, line int) error {
	if len(toks) == 0 {
		return nil
	}
	if toks[0].kind != tokIdent {
		return &ParseError{line, fmt.Sprintf("unexpected token %q", toks[0].text)}
	}
	switch strings.ToLower(toks[0].text) {
	case "set":
		return p.setStatement(toks[1:], line)
	case "union":
		return p.unionStatement(toks[1:], line)
	case "text":
		return p.textStatement(toks[1:], line)
	case "style":
		return p.styleStatement(toks[1:], line)
	}
	return &ParseError{line, fmt.Sprintf("unexpected keyword %q", toks[0].text)}
}

// setStatement 解析 `set <标识符> [["标签"]] [: 面积]`。
func (p *parser) setStatement(toks []token, line int) error {
	if len(toks) == 0 || (toks[0].kind != tokIdent && toks[0].kind != tokString) {
		return &ParseError{line, "set requires an identifier"}
	}
	name := toks[0].text
	rest := toks[1:]
	label, hasLabel, rest, err := takeLabel(rest)
	if err != nil {
		return &ParseError{line, err.Error()}
	}
	size, hasSize, rest, err := takeSize(rest)
	if err != nil {
		return &ParseError{line, err.Error()}
	}
	if len(rest) > 0 {
		return &ParseError{line, fmt.Sprintf("unexpected token %q after set", rest[0].text)}
	}
	p.addSubset([]string{name}, label, hasLabel, size, hasSize)
	return nil
}

// unionStatement 解析 `union <标识符列表> [["标签"]] [: 面积]`。
func (p *parser) unionStatement(toks []token, line int) error {
	ids, rest, err := parseIdentList(toks)
	if err != nil {
		return &ParseError{line, err.Error()}
	}
	if len(ids) < 2 {
		return &ParseError{line, "union requires multiple identifiers"}
	}
	for _, id := range ids {
		if !p.known[id] {
			return &ParseError{line, fmt.Sprintf("unknown set identifier: %s", id)}
		}
	}
	label, hasLabel, rest, err := takeLabel(rest)
	if err != nil {
		return &ParseError{line, err.Error()}
	}
	size, hasSize, rest, err := takeSize(rest)
	if err != nil {
		return &ParseError{line, err.Error()}
	}
	if len(rest) > 0 {
		return &ParseError{line, fmt.Sprintf("unexpected token %q after union", rest[0].text)}
	}
	p.addSubset(ids, label, hasLabel, size, hasSize)
	return nil
}

// textStatement 解析 `text <标识符列表> <id> [["标签"]]`。
func (p *parser) textStatement(toks []token, line int) error {
	ids, rest, err := parseIdentList(toks)
	if err != nil {
		return &ParseError{line, err.Error()}
	}
	if len(rest) == 0 {
		return &ParseError{line, "text requires a node id"}
	}
	id := rest[0]
	switch id.kind {
	case tokIdent, tokString, tokNumber:
	default:
		return &ParseError{line, fmt.Sprintf("unexpected token %q after text", id.text)}
	}
	label, hasLabel, rest, err := takeLabel(rest[1:])
	if err != nil {
		return &ParseError{line, err.Error()}
	}
	if len(rest) > 0 {
		return &ParseError{line, fmt.Sprintf("unexpected token %q after text", rest[0].text)}
	}
	p.d.Texts = append(p.d.Texts, TextNode{
		Sets:     sortedCopy(ids),
		ID:       id.text,
		Label:    label,
		HasLabel: hasLabel,
	})
	return nil
}

// indentedText 解析缩进 text 简写：`<id> [["标签"]]`，归属最近一次 set/union。
func (p *parser) indentedText(rest string, line int) error {
	toks, err := lexLine(strings.TrimSpace(rest))
	if err != nil {
		return &ParseError{line, err.Error()}
	}
	if len(toks) == 0 {
		return &ParseError{line, "text requires a node id"}
	}
	id := toks[0]
	switch id.kind {
	case tokIdent, tokString, tokNumber:
	default:
		return &ParseError{line, fmt.Sprintf("unexpected token %q after text", id.text)}
	}
	label, hasLabel, tail, err := takeLabel(toks[1:])
	if err != nil {
		return &ParseError{line, err.Error()}
	}
	if len(tail) > 0 {
		return &ParseError{line, fmt.Sprintf("unexpected token %q after text", tail[0].text)}
	}
	if len(p.current) == 0 {
		return &ParseError{line, "text requires set"}
	}
	p.d.Texts = append(p.d.Texts, TextNode{
		Sets:     sortedCopy(p.current),
		ID:       id.text,
		Label:    label,
		HasLabel: hasLabel,
	})
	return nil
}

// styleStatement 解析 `style <标识符列表> 属性: 值, 属性: 值`。
func (p *parser) styleStatement(toks []token, line int) error {
	ids, rest, err := parseIdentList(toks)
	if err != nil {
		return &ParseError{line, err.Error()}
	}
	styles := map[string]string{}
	for len(rest) > 0 {
		if rest[0].kind != tokIdent {
			return &ParseError{line, fmt.Sprintf("expected a style property, got %q", rest[0].text)}
		}
		prop := rest[0].text
		rest = rest[1:]
		if len(rest) == 0 || rest[0].kind != tokColon {
			return &ParseError{line, fmt.Sprintf("expected ':' after style property %q", prop)}
		}
		rest = rest[1:]
		value, tail, err := parseStyleValue(rest)
		if err != nil {
			return &ParseError{line, err.Error()}
		}
		styles[prop] = value
		rest = tail
		if len(rest) > 0 && rest[0].kind == tokComma {
			rest = rest[1:]
		}
	}
	p.d.Styles = append(p.d.Styles, StyleEntry{Targets: sortedCopy(ids), Styles: styles})
	return nil
}

// parseStyleValue 读取一个样式取值：字符串字面量，或若干词法单元以空格连接。
func parseStyleValue(toks []token) (string, []token, error) {
	if len(toks) == 0 {
		return "", nil, fmt.Errorf("style property requires a value")
	}
	if toks[0].kind == tokString {
		return toks[0].text, toks[1:], nil
	}
	var parts []string
	i := 0
	for i < len(toks) {
		switch toks[i].kind {
		case tokIdent, tokNumber, tokColor:
			parts = append(parts, toks[i].text)
			i++
			continue
		}
		break
	}
	if len(parts) == 0 {
		return "", nil, fmt.Errorf("style property requires a value")
	}
	return strings.Join(parts, " "), toks[i:], nil
}

// addSubset 追加一条区域数据，并按上游口径补默认面积。
func (p *parser) addSubset(ids []string, label string, hasLabel bool, size float64, hasSize bool) {
	sets := sortedCopy(ids)
	if len(sets) == 1 {
		p.known[sets[0]] = true
	}
	if !hasSize {
		size = 10 / float64(len(ids)*len(ids))
	}
	p.current = sets
	p.indentMode = true
	p.d.Subsets = append(p.d.Subsets, Subset{
		Sets:     sets,
		Size:     size,
		Label:    label,
		HasLabel: hasLabel,
	})
}

// takeLabel 读取可选的方括号标签。
func takeLabel(toks []token) (label string, has bool, rest []token, err error) {
	if len(toks) > 0 && toks[0].kind == tokBracket {
		return toks[0].text, true, toks[1:], nil
	}
	return "", false, toks, nil
}

// takeSize 读取可选的 `: 面积`。
func takeSize(toks []token) (size float64, has bool, rest []token, err error) {
	if len(toks) == 0 || toks[0].kind != tokColon {
		return 0, false, toks, nil
	}
	if len(toks) < 2 || toks[1].kind != tokNumber {
		return 0, false, nil, fmt.Errorf("expected a number after ':'")
	}
	v, convErr := strconv.ParseFloat(toks[1].text, 64)
	if convErr != nil {
		return 0, false, nil, fmt.Errorf("invalid number %q", toks[1].text)
	}
	return v, true, toks[2:], nil
}

// parseIdentList 读取逗号分隔的标识符列表。
func parseIdentList(toks []token) (ids []string, rest []token, err error) {
	i := 0
	for {
		if i >= len(toks) {
			if len(ids) == 0 {
				return nil, nil, fmt.Errorf("expected an identifier")
			}
			return ids, toks[i:], nil
		}
		t := toks[i]
		if t.kind != tokIdent && t.kind != tokString {
			if len(ids) == 0 {
				return nil, nil, fmt.Errorf("expected an identifier, got %q", t.text)
			}
			return ids, toks[i:], nil
		}
		ids = append(ids, t.text)
		i++
		if i < len(toks) && toks[i].kind == tokComma {
			i++
			continue
		}
		return ids, toks[i:], nil
	}
}

// sortedCopy 返回排序后的副本（上游 vennDB 对集合名做 sort）。
func sortedCopy(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}

// keyword 判断 s 是否以关键字 kw 开头（大小写不敏感，且后接空白或行尾）。
func keyword(s, kw string) (rest string, ok bool) {
	if len(s) < len(kw) || !strings.EqualFold(s[:len(kw)], kw) {
		return "", false
	}
	if len(s) == len(kw) {
		return "", true
	}
	if s[len(kw)] != ' ' && s[len(kw)] != '\t' {
		return "", false
	}
	return s[len(kw):], true
}

// stripComment 去掉 `%%` 行注释与 `%%{...}%%` 指令。
func stripComment(line string) string {
	var b strings.Builder
	i := 0
	for i < len(line) {
		k := strings.Index(line[i:], "%%")
		if k < 0 {
			b.WriteString(line[i:])
			return b.String()
		}
		k += i
		b.WriteString(line[i:k])
		if k+2 < len(line) && line[k+2] == '{' {
			end := strings.Index(line[k+3:], "}%%")
			if end < 0 {
				return b.String()
			}
			i = k + 3 + end + 3
			continue
		}
		return b.String()
	}
	return b.String()
}

// token 是 venn 语句的一个词法单元。
type token struct {
	kind tokKind
	text string
}

type tokKind int

const (
	tokIdent tokKind = iota
	tokString
	tokNumber
	tokBracket
	tokComma
	tokColon
	tokColor
)

// lexLine 按上游 venn.jison 的词法规则切分一行语句。
func lexLine(s string) ([]token, error) {
	var out []token
	i := 0
	for i < len(s) {
		c := s[i]
		if c == ' ' || c == '\t' {
			i++
			continue
		}
		switch {
		case c == ',':
			out = append(out, token{tokComma, ","})
			i++
		case c == ':':
			out = append(out, token{tokColon, ":"})
			i++
		case c == '[':
			end := strings.IndexByte(s[i:], ']')
			if end < 0 {
				return nil, fmt.Errorf("unterminated '[' label")
			}
			inner := strings.TrimSpace(s[i+1 : i+end])
			if len(inner) >= 2 && inner[0] == '"' && inner[len(inner)-1] == '"' {
				inner = inner[1 : len(inner)-1]
			}
			out = append(out, token{tokBracket, inner})
			i += end + 1
		case c == '"':
			end := strings.IndexByte(s[i+1:], '"')
			if end < 0 {
				return nil, fmt.Errorf("unterminated string")
			}
			out = append(out, token{tokString, s[i+1 : i+1+end]})
			i += end + 2
		case c == '#':
			j := i + 1
			for j < len(s) && isHexDigit(s[j]) {
				j++
			}
			if j == i+1 {
				return nil, fmt.Errorf("invalid hex color")
			}
			out = append(out, token{tokColor, s[i:j]})
			i = j
		case isNumberStart(s, i):
			j := i
			if s[j] == '-' || s[j] == '+' {
				j++
			}
			for j < len(s) && isDigit(s[j]) {
				j++
			}
			if j < len(s) && s[j] == '.' {
				j++
				for j < len(s) && isDigit(s[j]) {
					j++
				}
			}
			out = append(out, token{tokNumber, s[i:j]})
			i = j
		case isIdentStart(c):
			j := i
			for j < len(s) && isIdentChar(s[j]) {
				j++
			}
			word := s[i:j]
			if (strings.EqualFold(word, "rgb") || strings.EqualFold(word, "rgba")) &&
				j < len(s) && s[j] == '(' {
				end := strings.IndexByte(s[j:], ')')
				if end < 0 {
					return nil, fmt.Errorf("unterminated %s()", word)
				}
				out = append(out, token{tokColor, s[i : j+end+1]})
				i = j + end + 1
				continue
			}
			out = append(out, token{tokIdent, word})
			i = j
		default:
			return nil, fmt.Errorf("unexpected character %q", string(c))
		}
	}
	return out, nil
}

func isNumberStart(s string, i int) bool {
	c := s[i]
	if isDigit(c) {
		return true
	}
	if c == '.' {
		return i+1 < len(s) && isDigit(s[i+1])
	}
	if c == '-' || c == '+' {
		if i+1 >= len(s) {
			return false
		}
		n := s[i+1]
		return isDigit(n) || (n == '.' && i+2 < len(s) && isDigit(s[i+2]))
	}
	return false
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isHexDigit(c byte) bool {
	return isDigit(c) || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

func isIdentStart(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_'
}

func isIdentChar(c byte) bool {
	return isIdentStart(c) || isDigit(c) || c == '-'
}
