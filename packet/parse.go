package packet

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/xmengnet/go-mermaid/diagram"
)

// maxPacketSize 是上游 parser.ts 的行数上限，防止畸形输入撑爆内存。
const maxPacketSize = 10_000

// blockRe 匹配 `start[-end]: "label"`、`start: "label"` 或 `+bits: "label"`。
// 标签必须整体被一对引号包住，与上游 STRING 终结符一致。
var blockRe = regexp.MustCompile(`^(?:(?:\+)\s*(\d+)|(\d+)(?:\s*-\s*(\d+))?)\s*:\s*(?:"((?:[^"\\]|\\.)*)"|'((?:[^'\\]|\\.)*)')$`)

// Parse 解析一份 Mermaid packet 源码。
//
// 它先调用 diagram.StripFrontmatter 去掉开头的 YAML front-matter，并把
// 其中的 title 存进 Diagram.Title；正文的 `title` 语句会覆盖它。错误
// 一律返回带 1 起始行号的 *ParseError，不会 panic。
func Parse(src string) (*Diagram, error) {
	body, frontTitle := diagram.StripFrontmatter(src)
	d := &Diagram{
		Title:  frontTitle,
		Config: (Config{}).normalized(),
	}
	p := &parser{d: d, lastBit: -1, row: 1}
	if err := p.run(body); err != nil {
		return nil, err
	}
	// 最后一行可能只填了一部分；pushWord 只在非空时追加，与上游一致。
	if len(p.word) > 0 {
		d.Words = append(d.Words, p.word)
	}
	return d, nil
}

type parser struct {
	d *Diagram

	lastBit int
	row     int
	word    Word
}

func (p *parser) run(src string) error {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	src = strings.ReplaceAll(src, "\r", "\n")
	lines := strings.Split(src, "\n")

	headerSeen := false
	i := 0
	for i < len(lines) {
		raw := lines[i]
		trimmed := strings.TrimSpace(raw)
		// 指令块 `%%{ ... }%%` 可能跨多行，整块跳过（保留原行号）。
		if strings.HasPrefix(trimmed, "%%{") {
			for i < len(lines) && !strings.Contains(lines[i], "}%%") {
				i++
			}
			i++
			continue
		}
		line := strings.TrimSpace(stripComment(raw))
		lineNo := i + 1
		if line == "" {
			i++
			continue
		}

		if !headerSeen {
			kw, rest, ok := cutWord(line)
			if !ok || (!strings.EqualFold(kw, "packet") && !strings.EqualFold(kw, "packet-beta")) {
				return &ParseError{Line: lineNo, Msg: fmt.Sprintf("expected %q or %q header, got %q", "packet", "packet-beta", line)}
			}
			headerSeen = true
			// 关键字后面的内容（无论同一行还是后续行）都按普通语句处理。
			line = strings.TrimSpace(rest)
			if line == "" {
				i++
				continue
			}
		}

		if next, err := p.statement(line, lines, i, lineNo); err != nil {
			return err
		} else {
			i = next
		}
	}
	if !headerSeen {
		return &ParseError{Line: 1, Msg: fmt.Sprintf("expected %q or %q header", "packet", "packet-beta")}
	}
	return nil
}

// statement 处理一条语句，返回下一条要扫描的行下标。
func (p *parser) statement(line string, lines []string, i, lineNo int) (int, error) {
	lower := strings.ToLower(line)
	switch {
	case strings.HasPrefix(lower, "acctitle"):
		value, err := accessibilityValue(line, "accTitle")
		if err != nil {
			return i, &ParseError{Line: lineNo, Msg: err.Error()}
		}
		p.d.AccTitle = value
		return i + 1, nil
	case strings.HasPrefix(lower, "accdescr") && strings.Contains(line, "{"):
		body, end, err := accDescrBlock(lines, i)
		if err != nil {
			return i, &ParseError{Line: lineNo, Msg: err.Error()}
		}
		p.d.AccDescr = body
		return end + 1, nil
	case strings.HasPrefix(lower, "accdescr"):
		value, err := accessibilityValue(line, "accDescr")
		if err != nil {
			return i, &ParseError{Line: lineNo, Msg: err.Error()}
		}
		p.d.AccDescr = value
		return i + 1, nil
	}
	if kw, rest, ok := cutWord(line); ok && strings.EqualFold(kw, "title") {
		p.d.Title = strings.TrimSpace(rest)
		return i + 1, nil
	}
	if err := p.block(line, lineNo); err != nil {
		return i, err
	}
	return i + 1, nil
}

// block 解析一条字段语句，并按上游 populate 的规则校验与拆行。
func (p *parser) block(line string, lineNo int) error {
	m := blockRe.FindStringSubmatch(line)
	if m == nil {
		return &ParseError{Line: lineNo, Msg: fmt.Sprintf("invalid packet block %q", line)}
	}
	hasBits := m[1] != ""
	var start, end, bits *int
	label := m[4]
	if label == "" && m[5] != "" {
		label = m[5]
	}
	if hasBits {
		v, err := strconv.Atoi(m[1])
		if err != nil {
			return &ParseError{Line: lineNo, Msg: fmt.Sprintf("invalid bit count %q", m[1])}
		}
		bits = &v
	} else {
		v, err := strconv.Atoi(m[2])
		if err != nil {
			return &ParseError{Line: lineNo, Msg: fmt.Sprintf("invalid start bit %q", m[2])}
		}
		start = &v
		if m[3] != "" {
			e, err := strconv.Atoi(m[3])
			if err != nil {
				return &ParseError{Line: lineNo, Msg: fmt.Sprintf("invalid end bit %q", m[3])}
			}
			end = &e
		}
	}
	if m[4] != "" {
		label = unescapeLabel(m[4], '"')
	} else {
		label = unescapeLabel(m[5], '\'')
	}
	return p.addBlock(rawBlock{start: start, end: end, bits: bits, label: label}, lineNo)
}

type rawBlock struct {
	start, end, bits *int
	label            string
}

// addBlock 复刻上游 parser.ts 的 populate 循环。
func (p *parser) addBlock(rb rawBlock, lineNo int) error {
	if rb.start != nil && rb.end != nil && *rb.end < *rb.start {
		return &ParseError{Line: lineNo, Msg: fmt.Sprintf(
			"Packet block %d - %d is invalid. End must be greater than start.", *rb.start, *rb.end)}
	}
	start := p.lastBit + 1
	if rb.start != nil {
		start = *rb.start
	}
	endForMsg := start
	if rb.end != nil {
		endForMsg = *rb.end
	}
	if start != p.lastBit+1 {
		return &ParseError{Line: lineNo, Msg: fmt.Sprintf(
			"Packet block %d - %d is not contiguous. It should start from %d.", start, endForMsg, p.lastBit+1)}
	}
	if rb.bits != nil && *rb.bits == 0 {
		return &ParseError{Line: lineNo, Msg: fmt.Sprintf(
			"Packet block %d is invalid. Cannot have a zero bit field.", start)}
	}
	end := 0
	if rb.end != nil {
		end = *rb.end
	} else {
		n := 1
		if rb.bits != nil {
			n = *rb.bits
		}
		end = start + n - 1
	}
	bits := end - start + 1
	if rb.bits != nil {
		bits = *rb.bits
	}
	p.lastBit = end

	block := Block{Start: start, End: end, Bits: bits, Label: rb.label}
	for len(p.word) <= p.d.Config.BitsPerRow+1 && len(p.d.Words) < maxPacketSize {
		cur, next := nextFittingBlock(block, p.row, p.d.Config.BitsPerRow)
		p.word = append(p.word, cur)
		if cur.End+1 == p.row*p.d.Config.BitsPerRow {
			p.d.Words = append(p.d.Words, p.word)
			p.word = nil
			p.row++
		}
		if next == nil {
			break
		}
		block = *next
	}
	return nil
}

// nextFittingBlock 把一个（可能超出当前行的）字段切成“当前行放得下的
// 部分”和“留给下一行的部分”。返回的 Bits 值与上游 getNextFittingBlock
// 完全相同（注意它与占用比特数差一）。
func nextFittingBlock(block Block, row, bitsPerRow int) (Block, *Block) {
	if block.Start > block.End {
		// 上游在这里抛错；解析阶段已经拦截了 end < start，这里只是防线。
		return block, nil
	}
	if block.End+1 <= row*bitsPerRow {
		return block, nil
	}
	rowEnd := row*bitsPerRow - 1
	rowStart := row * bitsPerRow
	first := Block{
		Start: block.Start,
		End:   rowEnd,
		Label: block.Label,
		Bits:  rowEnd - block.Start,
	}
	second := Block{
		Start: rowStart,
		End:   block.End,
		Label: block.Label,
		Bits:  block.End - rowStart,
	}
	return first, &second
}

// accessibilityValue 解析 `accTitle: <text>` 或 `accDescr: <text>`。
func accessibilityValue(line, keyword string) (string, error) {
	rest := strings.TrimLeft(line[len(keyword):], " \t")
	if !strings.HasPrefix(rest, ":") {
		return "", fmt.Errorf("expected ':' after %s", keyword)
	}
	return strings.TrimSpace(rest[1:]), nil
}

// accDescrBlock 读取从 start 行开始的 `accDescr { ... }` 块。
func accDescrBlock(lines []string, start int) (string, int, error) {
	raw := stripComment(lines[start])
	open := strings.Index(raw, "{")
	rest := raw[open+1:]
	if idx := strings.Index(rest, "}"); idx >= 0 {
		return strings.TrimSpace(rest[:idx]), start, nil
	}
	parts := []string{}
	if s := strings.TrimSpace(rest); s != "" {
		parts = append(parts, s)
	}
	for i := start + 1; i < len(lines); i++ {
		raw := stripComment(lines[i])
		if idx := strings.Index(raw, "}"); idx >= 0 {
			if s := strings.TrimSpace(raw[:idx]); s != "" {
				parts = append(parts, s)
			}
			return strings.TrimSpace(strings.Join(parts, "\n")), i, nil
		}
		if s := strings.TrimSpace(raw); s != "" {
			parts = append(parts, s)
		}
	}
	return "", len(lines) - 1, fmt.Errorf("unterminated accDescr block")
}

// stripComment 截掉引号之外的 `%%` 注释。
func stripComment(line string) string {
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
			quote = c
		case '%':
			if i+1 < len(line) && line[i+1] == '%' {
				return strings.TrimRight(line[:i], " \t")
			}
		}
	}
	return line
}

// unescapeLabel 解码 STRING 标签里的转义序列。
func unescapeLabel(s string, quote byte) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c != '\\' || i+1 >= len(s) {
			b.WriteByte(c)
			continue
		}
		i++
		switch s[i] {
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case '\\', '"', '\'':
			b.WriteByte(s[i])
		default:
			// 未知转义保留反斜杠，与 langium 把原文交给调用方更接近。
			b.WriteByte('\\')
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// cutWord 按空白切出第一个单词，返回单词与剩余文本。
func cutWord(s string) (word, rest string, ok bool) {
	s = strings.TrimLeft(s, " \t")
	if s == "" {
		return "", "", false
	}
	i := strings.IndexAny(s, " \t")
	if i < 0 {
		return s, "", true
	}
	return s[:i], s[i:], true
}
