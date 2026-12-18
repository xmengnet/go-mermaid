package radar

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/xmengnet/go-mermaid/diagram"
)

// Parse 解析一份 Mermaid radar 源码。
//
// 它先调用 diagram.StripFrontmatter 去掉开头的 YAML front-matter，并把
// 其中的 title 存进 Diagram.Title。正文第一行必须是 `radar-beta`
// （可带一个冒号），其后是若干语句，顺序不限：
//
//	title <text>
//	accTitle: <text>
//	accDescr: <text> | accDescr { <可跨多行> }
//	axis <id>["<label>"], <id>["<label>"], ...
//	curve <id>["<label>"]{<值>, ...}, <id>{...}, ...
//	showLegend true|false
//	ticks <n>
//	max <n>
//	min <n>
//	graticule circle|polygon
//
// 曲线条目可以写成纯数值列表（按轴定义顺序），也可以写成
// `axis: value` 形式（解析器会按轴顺序重排，缺轴即报错）。`%%` 行注释
// 与 `%%{ ... }%%` 指令块会被跳过，与上游 langium 的隐藏终结符一致。
//
// 错误一律返回带 1 起始行号的 *ParseError，不会 panic。
func Parse(src string) (*Diagram, error) {
	body, frontTitle := diagram.StripFrontmatter(src)
	body = normalizeNewlines(body)
	body = blankDirectives(body)
	body = stripComments(body)
	p := &parser{
		src: body,
		d: &Diagram{
			Title:   frontTitle,
			Config:  (Config{}).normalized(),
			Options: (Options{}).normalized(),
		},
	}
	p.lineStarts = lineStarts(body)
	if err := p.run(); err != nil {
		return nil, err
	}
	if err := p.resolve(); err != nil {
		return nil, err
	}
	return p.d, nil
}

// rawCurve 是解析阶段收集的曲线，条目尚未按轴顺序重排。
type rawCurve struct {
	name    string
	label   string
	entries []rawEntry
	line    int
}

// rawEntry 是一条曲线条目；axis 为空表示按顺序的纯数值。
type rawEntry struct {
	axis  string
	value float64
	line  int
}

type parser struct {
	src        string
	pos        int
	lineStarts []int
	d          *Diagram
	rawCurves  []rawCurve
}

func (p *parser) run() error {
	p.skipSpace()
	start := p.pos
	word := p.readWord()
	if !strings.EqualFold(word, "radar-beta") {
		return &ParseError{
			Line: p.lineAt(start),
			Msg:  fmt.Sprintf("expected %q header, got %q", "radar-beta", word),
		}
	}
	p.skipInlineSpace()
	if p.peek() == ':' {
		p.pos++
	}
	for {
		p.skipSpace()
		if p.eof() {
			return nil
		}
		line := p.line()
		word := p.readWord()
		if word == "" {
			return &ParseError{Line: line, Msg: fmt.Sprintf("unexpected character %q", string(p.peek()))}
		}
		var err error
		switch strings.ToLower(word) {
		case "title":
			p.d.Title = strings.TrimSpace(p.restOfLine())
		case "acctitle":
			p.d.AccTitle, err = p.colonValue("accTitle")
		case "accdescr":
			p.d.AccDescr, err = p.accDescrValue()
		case "axis":
			err = p.parseAxes()
		case "curve":
			err = p.parseCurves()
		case "showlegend", "ticks", "max", "min", "graticule":
			err = p.parseOptions(word)
		default:
			err = &ParseError{Line: line, Msg: fmt.Sprintf("unknown statement %q", word)}
		}
		if err != nil {
			return err
		}
	}
}

// resolve 把收集到的曲线条目按轴顺序展开成 Curve。
func (p *parser) resolve() error {
	for _, rc := range p.rawCurves {
		curve := Curve{Name: rc.name, Label: rc.label}
		if len(rc.entries) > 0 {
			detailed := rc.entries[0].axis != ""
			for _, e := range rc.entries {
				if (e.axis != "") != detailed {
					return &ParseError{
						Line: e.line,
						Msg:  "curve entries must be either all numbers or all axis:value pairs",
					}
				}
			}
			if !detailed {
				for _, e := range rc.entries {
					curve.Entries = append(curve.Entries, e.value)
				}
			} else {
				if len(p.d.Axes) == 0 {
					return &ParseError{
						Line: rc.line,
						Msg:  "axes must be defined before curves that reference them",
					}
				}
				for _, ax := range p.d.Axes {
					found := false
					for _, e := range rc.entries {
						if e.axis == ax.Name {
							curve.Entries = append(curve.Entries, e.value)
							found = true
							break
						}
					}
					if !found {
						return &ParseError{
							Line: rc.line,
							Msg:  fmt.Sprintf("missing entry for axis %q", ax.Label),
						}
					}
				}
			}
		}
		p.d.Curves = append(p.d.Curves, curve)
	}
	return nil
}

// parseAxes 解析 `axis A["标签"], B, C`。
func (p *parser) parseAxes() error {
	for {
		p.skipInlineSpace()
		line := p.line()
		name := p.readID()
		if name == "" {
			return &ParseError{Line: line, Msg: "expected an axis name"}
		}
		label := name
		p.skipInlineSpace()
		if p.peek() == '[' {
			p.pos++
			s, err := p.readString()
			if err != nil {
				return err
			}
			p.skipInlineSpace()
			if p.peek() != ']' {
				return &ParseError{Line: p.line(), Msg: "expected ']' after axis label"}
			}
			p.pos++
			label = s
		}
		p.d.Axes = append(p.d.Axes, Axis{Name: name, Label: label})
		p.skipInlineSpace()
		if p.peek() == ',' {
			p.pos++
			continue
		}
		break
	}
	return p.expectLineEnd()
}

// parseCurves 解析 `curve c1["标签"]{1,2,3}, c2{...}`。
func (p *parser) parseCurves() error {
	for {
		p.skipInlineSpace()
		line := p.line()
		name := p.readID()
		if name == "" {
			return &ParseError{Line: line, Msg: "expected a curve name"}
		}
		label := name
		p.skipInlineSpace()
		if p.peek() == '[' {
			p.pos++
			s, err := p.readString()
			if err != nil {
				return err
			}
			p.skipInlineSpace()
			if p.peek() != ']' {
				return &ParseError{Line: p.line(), Msg: "expected ']' after curve label"}
			}
			p.pos++
			label = s
		}
		p.skipInlineSpace()
		if p.peek() != '{' {
			return &ParseError{Line: p.line(), Msg: fmt.Sprintf("expected '{' after curve %q", name)}
		}
		p.pos++
		entries, err := p.parseEntries()
		if err != nil {
			return err
		}
		p.rawCurves = append(p.rawCurves, rawCurve{name: name, label: label, entries: entries, line: line})
		p.skipInlineSpace()
		if p.peek() == ',' {
			p.pos++
			continue
		}
		break
	}
	return p.expectLineEnd()
}

// parseEntries 解析花括号里的条目，允许跨行。
func (p *parser) parseEntries() ([]rawEntry, error) {
	var out []rawEntry
	for {
		p.skipSpace()
		if p.eof() {
			return nil, &ParseError{Line: p.line(), Msg: "unterminated curve entries"}
		}
		if p.peek() == '}' {
			p.pos++
			return out, nil
		}
		line := p.line()
		if isNumberStart(p.peek()) {
			v, err := p.readNumber()
			if err != nil {
				return nil, err
			}
			out = append(out, rawEntry{value: v, line: line})
		} else {
			axis := p.readID()
			if axis == "" {
				return nil, &ParseError{Line: line, Msg: fmt.Sprintf("unexpected character %q in curve entries", string(p.peek()))}
			}
			p.skipInlineSpace()
			if p.peek() == ':' {
				p.pos++
				p.skipInlineSpace()
			}
			v, err := p.readNumber()
			if err != nil {
				return nil, err
			}
			out = append(out, rawEntry{axis: axis, value: v, line: line})
		}
		p.skipSpace()
		switch p.peek() {
		case ',':
			p.pos++
		case '}':
			p.pos++
			return out, nil
		default:
			return nil, &ParseError{Line: p.line(), Msg: "expected ',' or '}' in curve entries"}
		}
	}
}

// parseOptions 解析一行里逗号分隔的选项。
func (p *parser) parseOptions(first string) error {
	name := first
	for {
		if err := p.parseOption(name); err != nil {
			return err
		}
		p.skipInlineSpace()
		if p.peek() == ',' {
			p.pos++
			p.skipInlineSpace()
			name = p.readWord()
			if name == "" {
				return &ParseError{Line: p.line(), Msg: "expected an option name after ','"}
			}
			continue
		}
		break
	}
	return p.expectLineEnd()
}

// parseOption 解析单个选项。
func (p *parser) parseOption(name string) error {
	line := p.line()
	p.skipInlineSpace()
	switch strings.ToLower(name) {
	case "showlegend":
		word := p.readWord()
		switch strings.ToLower(word) {
		case "true":
			p.d.Options.HideLegend = false
		case "false":
			p.d.Options.HideLegend = true
		default:
			return &ParseError{Line: line, Msg: fmt.Sprintf("showLegend expects true or false, got %q", word)}
		}
	case "ticks":
		v, err := p.readNumber()
		if err != nil {
			return err
		}
		ticks := int(v)
		if ticks < 1 {
			ticks = 1
		}
		if ticks > maxTicks {
			ticks = maxTicks
		}
		p.d.Options.Ticks = ticks
	case "max":
		v, err := p.readNumber()
		if err != nil {
			return err
		}
		p.d.Options.Max = v
		p.d.Options.HasMax = true
	case "min":
		v, err := p.readNumber()
		if err != nil {
			return err
		}
		p.d.Options.Min = v
	case "graticule":
		word := p.readWord()
		switch strings.ToLower(word) {
		case "circle", "polygon":
			p.d.Options.Graticule = strings.ToLower(word)
		default:
			return &ParseError{Line: line, Msg: fmt.Sprintf("graticule expects circle or polygon, got %q", word)}
		}
	}
	return nil
}

// colonValue 解析 `accTitle: <text>` 这类「关键字 + 冒号 + 行尾文本」。
func (p *parser) colonValue(keyword string) (string, error) {
	p.skipInlineSpace()
	if p.peek() != ':' {
		return "", &ParseError{Line: p.line(), Msg: fmt.Sprintf("expected ':' after %s", keyword)}
	}
	p.pos++
	return strings.TrimSpace(p.restOfLine()), nil
}

// accDescrValue 解析 `accDescr: <text>` 或 `accDescr { <可跨多行> }`。
func (p *parser) accDescrValue() (string, error) {
	p.skipInlineSpace()
	if p.peek() != '{' {
		return p.colonValue("accDescr")
	}
	start := p.pos
	p.pos++
	var b strings.Builder
	for !p.eof() {
		if p.peek() == '}' {
			p.pos++
			return strings.TrimSpace(b.String()), nil
		}
		b.WriteByte(p.peek())
		p.pos++
	}
	return "", &ParseError{Line: p.lineAt(start), Msg: "unterminated accDescr block"}
}

// expectLineEnd 要求当前位置是行尾或文件末尾。
func (p *parser) expectLineEnd() error {
	p.skipInlineSpace()
	if p.eof() {
		return nil
	}
	if p.peek() == '\n' {
		p.pos++
		return nil
	}
	return &ParseError{Line: p.line(), Msg: fmt.Sprintf("unexpected %q at end of statement", string(p.peek()))}
}

func (p *parser) eof() bool { return p.pos >= len(p.src) }

func (p *parser) peek() byte {
	if p.eof() {
		return 0
	}
	return p.src[p.pos]
}

// skipSpace 跳过空白与换行。
func (p *parser) skipSpace() {
	for !p.eof() {
		switch p.src[p.pos] {
		case ' ', '\t', '\n':
			p.pos++
		default:
			return
		}
	}
}

// skipInlineSpace 只跳过空格与制表符。
func (p *parser) skipInlineSpace() {
	for !p.eof() {
		switch p.src[p.pos] {
		case ' ', '\t':
			p.pos++
		default:
			return
		}
	}
}

// restOfLine 返回当前位置到行尾的文本（不消费换行）。
func (p *parser) restOfLine() string {
	start := p.pos
	for !p.eof() && p.src[p.pos] != '\n' {
		p.pos++
	}
	return p.src[start:p.pos]
}

// readWord 读取关键字：字母、数字、下划线与连字符。
func (p *parser) readWord() string {
	start := p.pos
	for !p.eof() && isWordByte(p.src[p.pos]) {
		p.pos++
	}
	return p.src[start:p.pos]
}

// readID 读取 ID：与 readWord 同字符集，但去掉结尾的连字符
// （上游 ID 终结符不允许以 `-` 结尾）。
func (p *parser) readID() string {
	word := p.readWord()
	return strings.TrimRight(word, "-")
}

// readNumber 读取一个数值，允许前导正负号与小数部分。
func (p *parser) readNumber() (float64, error) {
	start := p.pos
	i := p.pos
	if i < len(p.src) && (p.src[i] == '+' || p.src[i] == '-') {
		i++
	}
	digits := 0
	for i < len(p.src) && p.src[i] >= '0' && p.src[i] <= '9' {
		i++
		digits++
	}
	if i < len(p.src) && p.src[i] == '.' {
		i++
		for i < len(p.src) && p.src[i] >= '0' && p.src[i] <= '9' {
			i++
			digits++
		}
	}
	if digits == 0 {
		return 0, &ParseError{Line: p.lineAt(start), Msg: "expected a number"}
	}
	v, err := strconv.ParseFloat(p.src[start:i], 64)
	if err != nil {
		return 0, &ParseError{Line: p.lineAt(start), Msg: fmt.Sprintf("invalid number %q", p.src[start:i])}
	}
	p.pos = i
	return v, nil
}

// readString 读取一对引号包裹的字符串，并解码常见转义。
func (p *parser) readString() (string, error) {
	start := p.pos
	if p.eof() || (p.peek() != '"' && p.peek() != '\'') {
		return "", &ParseError{Line: p.lineAt(start), Msg: "expected a quoted string"}
	}
	quote := p.peek()
	p.pos++
	var b strings.Builder
	for !p.eof() {
		c := p.peek()
		if c == '\\' && p.pos+1 < len(p.src) {
			p.pos++
			switch p.peek() {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case '\\':
				b.WriteByte('\\')
			case '"':
				b.WriteByte('"')
			case '\'':
				b.WriteByte('\'')
			default:
				b.WriteByte('\\')
				b.WriteByte(p.peek())
			}
			p.pos++
			continue
		}
		if c == quote {
			p.pos++
			return b.String(), nil
		}
		b.WriteByte(c)
		p.pos++
	}
	return "", &ParseError{Line: p.lineAt(start), Msg: "unterminated string"}
}

// line 返回当前位置的 1 起始行号。
func (p *parser) line() int { return p.lineAt(p.pos) }

// lineAt 返回指定偏移的 1 起始行号。
func (p *parser) lineAt(off int) int {
	lo, hi := 0, len(p.lineStarts)-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if p.lineStarts[mid] <= off {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return lo + 1
}

// lineStarts 返回每一行的起始偏移。
func lineStarts(s string) []int {
	starts := []int{0}
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			starts = append(starts, i+1)
		}
	}
	return starts
}

func isWordByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
		c == '_' || c == '-'
}

func isNumberStart(c byte) bool {
	return c >= '0' && c <= '9' || c == '-' || c == '+' || c == '.'
}

// normalizeNewlines 统一换行符。
func normalizeNewlines(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

// blankDirectives 把 `%%{ ... }%%` 指令块替换成等长空白（保留换行），
// 这样后续的行号与偏移都不受影响。
func blankDirectives(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	i := 0
	for i < len(s) {
		if s[i] == '%' && i+2 < len(s) && s[i+1] == '%' && s[i+2] == '{' {
			j := strings.Index(s[i:], "}%%")
			end := len(s)
			if j >= 0 {
				end = i + j + 3
			}
			for ; i < end; i++ {
				if s[i] == '\n' {
					b.WriteByte('\n')
				} else {
					b.WriteByte(' ')
				}
			}
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// stripComments 去掉 `%%` 行注释（引号内的 `%%` 不算注释）。
func stripComments(s string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = stripLineComment(line)
	}
	return strings.Join(lines, "\n")
}

// stripLineComment 截掉一行里引号之外的 `%%` 注释。
func stripLineComment(line string) string {
	quote := byte(0)
	for i := 0; i < len(line); i++ {
		c := line[i]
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
		switch c {
		case '"', '\'':
			// 只有同一行里存在配对的引号时才当成字符串起点，
			// 这样 `title Bob's chart` 里的撇号不会被误判。
			if strings.IndexByte(line[i+1:], c) >= 0 {
				quote = c
			}
		case '%':
			if i+1 < len(line) && line[i+1] == '%' {
				return line[:i]
			}
		}
	}
	return line
}
