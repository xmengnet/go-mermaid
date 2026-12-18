package timeline

import (
	"fmt"
	"strings"

	"github.com/xmengnet/go-mermaid/diagram"
)

// ParseError 是带 1 起始行号的 timeline 语法错误。
type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("timeline: line %d: %s", e.Line, e.Msg)
	}
	return "timeline: " + e.Msg
}

// Parse 解析一份 Mermaid timeline 源码。
//
// 它先调用 diagram.StripFrontmatter 去除开头的 YAML front-matter，并把
// front-matter 里的 title 存到 Diagram.Title；随后若正文出现 `title`
// 语句，会覆盖该标题。错误都带从 1 开始的正文行号，并且不会 panic。
func Parse(src string) (*Diagram, error) {
	body, title := diagram.StripFrontmatter(src)
	d := &Diagram{
		Title:     title,
		Direction: LR,
	}
	p := &parser{
		d:          d,
		sectionIdx: -1,
	}
	if err := p.run(body); err != nil {
		return nil, err
	}
	return d, nil
}

type parser struct {
	d *Diagram

	sectionIdx  int
	sectionName string
}

func (p *parser) run(src string) error {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	src = strings.ReplaceAll(src, "\r", "\n")
	lines := strings.Split(src, "\n")

	i := 0
	for i < len(lines) {
		trim := strings.TrimSpace(lines[i])
		switch {
		case trim == "":
			i++
		case strings.HasPrefix(trim, "%%{"):
			// `%%{ ... }%%` 指令块：本包不解析配置，整块跳过（可跨多行）。
			for i < len(lines) && !strings.Contains(lines[i], "}%%") {
				i++
			}
			i++
		case strings.HasPrefix(trim, "%%"):
			// `%%` 整行注释。
			i++
		case strings.HasPrefix(trim, "#"):
			// `#` 整行注释（jison 的 `\#[^\n]*`）。
			i++
		default:
			goto header
		}
	}

header:
	if i >= len(lines) {
		return &ParseError{Line: 1, Msg: `expected "timeline" header`}
	}
	headLine := strings.TrimSpace(stripTimelineComment(lines[i]))
	fields := strings.Fields(headLine)
	if len(fields) == 0 || !strings.EqualFold(fields[0], "timeline") {
		return &ParseError{Line: i + 1, Msg: fmt.Sprintf("expected %q header, got %q", "timeline", headLine)}
	}
	switch {
	case len(fields) == 1:
		p.d.Direction = LR
	case len(fields) == 2 && strings.EqualFold(fields[1], "LR"):
		p.d.Direction = LR
	case len(fields) == 2 && strings.EqualFold(fields[1], "TD"):
		p.d.Direction = TD
	default:
		return &ParseError{Line: i + 1, Msg: fmt.Sprintf("unexpected timeline header %q", headLine)}
	}
	i++

	for i < len(lines) {
		raw := lines[i]
		trim := strings.TrimSpace(raw)
		no := i + 1

		if trim == "" {
			i++
			continue
		}
		if strings.HasPrefix(trim, "%%{") {
			for i < len(lines) && !strings.Contains(lines[i], "}%%") {
				i++
			}
			i++
			continue
		}
		if strings.HasPrefix(trim, "%%") || strings.HasPrefix(trim, "#") {
			i++
			continue
		}

		// 多行 `accDescr { ... }` 块在剥注释前处理，块内文本原样保留到 `}`。
		if _, ok := accDescrOpenIndex(trim); ok {
			body, next, err := readAccDescrBlock(lines, i)
			if err != nil {
				return &ParseError{Line: no, Msg: err.Error()}
			}
			p.d.AccDescr = body
			i = next + 1
			continue
		}

		line := strings.TrimSpace(stripTimelineComment(raw))
		if line == "" {
			i++
			continue
		}
		if err := p.statement(line, no); err != nil {
			return err
		}
		i++
	}
	return nil
}

// statement 解析 `timeline` 头之后的一条语句。
func (p *parser) statement(line string, no int) error {
	if val, ok := parseAccColon(line, "acctitle"); ok {
		p.d.AccTitle = val
		return nil
	}
	if val, ok := parseAccColon(line, "accdescr"); ok {
		p.d.AccDescr = val
		return nil
	}

	word, rest := splitWord(line)
	switch {
	case strings.EqualFold(word, "title"):
		title := strings.TrimSpace(rest)
		if title == "" {
			return &ParseError{Line: no, Msg: "title needs text"}
		}
		p.d.Title = title
		return nil

	case strings.EqualFold(word, "section"):
		name := strings.TrimSpace(rest)
		if name == "" {
			return &ParseError{Line: no, Msg: "section needs a name"}
		}
		p.d.Sections = append(p.d.Sections, name)
		p.sectionIdx = len(p.d.Sections) - 1
		p.sectionName = name
		return nil

	case strings.EqualFold(word, "timeline"):
		return &ParseError{Line: no, Msg: `unexpected "timeline" header`}
	}
	return p.periodLine(line, no)
}

// periodLine 解析 `period : event : event ...` 以及以 `:` 开头的续行。
func (p *parser) periodLine(line string, no int) error {
	if strings.HasPrefix(line, ":") {
		if len(p.d.Tasks) == 0 {
			return &ParseError{Line: no, Msg: "event without a preceding period"}
		}
		events := splitEvents(line)
		last := p.d.Tasks[len(p.d.Tasks)-1]
		last.Events = append(last.Events, events...)
		return nil
	}

	// jison 的 period token 是 `[^#:\n]+`，遇到第一个 `:` 就结束；
	// 事件规则 `":"\s(?:...)+` 要求这个冒号后面是空白。行尾的冒号
	// 额外允许，用来表达空事件。
	sep := strings.IndexByte(line, ':')
	periodPart := line
	var events []string
	if sep >= 0 {
		if sep+1 < len(line) && !isBlank(line[sep+1]) {
			return &ParseError{Line: no, Msg: "expected whitespace after ':'"}
		}
		periodPart = line[:sep]
		events = splitEvents(line[sep:])
	}
	// jison 的 period token 是 `[^#:\n]+`，遇到 `#` 即止。
	if k := strings.IndexByte(periodPart, '#'); k >= 0 {
		periodPart = periodPart[:k]
	}
	period := strings.TrimSpace(periodPart)
	if period == "" {
		return &ParseError{Line: no, Msg: "missing period before ':'"}
	}

	p.d.Tasks = append(p.d.Tasks, &Task{
		Period:       period,
		Section:      p.sectionName,
		SectionIndex: p.sectionIdx,
		Events:       events,
	})
	return nil
}

// splitEvents 把以 `:` 开头的事件段拆成事件文本列表。
// 冒号后跟空白或位于行尾时才是新事件的起点；否则冒号留在事件正文里
// （例如 Markdown 链接 `http://...` 与时间 `12:30`）。
// 事件文本可以为空字符串（行尾的 `:` 或两个连续的分隔冒号）。
func splitEvents(rest string) []string {
	var events []string
	start := 0
	for i := 1; i < len(rest); i++ {
		if rest[i] != ':' || i == start {
			continue
		}
		if i+1 == len(rest) || isBlank(rest[i+1]) {
			events = append(events, cleanEvent(rest[start:i]))
			start = i
		}
	}
	events = append(events, cleanEvent(rest[start:]))
	return events
}

func cleanEvent(seg string) string {
	seg = strings.TrimPrefix(seg, ":")
	return strings.TrimSpace(seg)
}

func isBlank(b byte) bool { return b == ' ' || b == '\t' }

// splitWord 把行首的单个单词（到空白为止）与其余文本分开。
func splitWord(s string) (word, rest string) {
	i := 0
	for i < len(s) && !isBlank(s[i]) {
		i++
	}
	return s[:i], s[i:]
}

// parseAccColon 解析 `accTitle: value` / `accDescr: value` 形式的单行声明。
// 关键字与冒号之间允许有空白（对应 jison 的 `accTitle\s*":"\s*`）。
func parseAccColon(line, key string) (string, bool) {
	if len(line) < len(key) || !strings.EqualFold(line[:len(key)], key) {
		return "", false
	}
	rest := line[len(key):]
	j := 0
	for j < len(rest) && isBlank(rest[j]) {
		j++
	}
	if j >= len(rest) || rest[j] != ':' {
		return "", false
	}
	return strings.TrimSpace(rest[j+1:]), true
}

// accDescrOpenIndex 报告 trim 是否以 `accDescr {` 开始，并返回 `{` 之后
// 在 trim 里的下标。
func accDescrOpenIndex(trim string) (int, bool) {
	const key = "accdescr"
	if len(trim) < len(key) || !strings.EqualFold(trim[:len(key)], key) {
		return 0, false
	}
	j := len(key)
	for j < len(trim) && isBlank(trim[j]) {
		j++
	}
	if j < len(trim) && trim[j] == '{' {
		return j + 1, true
	}
	return 0, false
}

// readAccDescrBlock 从 lines[start] 开始读取一个多行 `accDescr { ... }`
// 块，返回块内容（每行去首尾空白后以换行连接）与结束行的下标。
func readAccDescrBlock(lines []string, start int) (string, int, error) {
	open, ok := accDescrOpenIndex(strings.TrimSpace(lines[start]))
	if !ok {
		return "", start, fmt.Errorf("not an accDescr block")
	}
	// 在原始行里定位 `{` 之后的起点：把 trim 偏移换算回原始行。
	trimStart := len(lines[start]) - len(strings.TrimLeft(lines[start], " \t"))
	from := trimStart + open
	first := ""
	if from < len(lines[start]) {
		first = lines[start][from:]
	}

	var parts []string
	add := func(s string) {
		if t := strings.TrimSpace(s); t != "" {
			parts = append(parts, t)
		}
	}
	if k := strings.IndexByte(first, '}'); k >= 0 {
		add(first[:k])
		return strings.Join(parts, "\n"), start, nil
	}
	add(first)
	for i := start + 1; i < len(lines); i++ {
		if k := strings.IndexByte(lines[i], '}'); k >= 0 {
			add(lines[i][:k])
			return strings.Join(parts, "\n"), i, nil
		}
		add(lines[i])
	}
	return "", len(lines) - 1, fmt.Errorf("unterminated accDescr block")
}

// stripTimelineComment 去掉行的 `%%` 注释部分。
// 位于行首或空白之后、且不是 `%%{` 指令起始的 `%%` 才开启注释。
func stripTimelineComment(line string) string {
	for i := 0; i+1 < len(line); i++ {
		if line[i] != '%' || line[i+1] != '%' {
			continue
		}
		if i+2 < len(line) && line[i+2] == '{' {
			continue
		}
		if i == 0 || isBlank(line[i-1]) {
			return line[:i]
		}
	}
	return line
}
