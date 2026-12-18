package journey

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/xmengnet/go-mermaid/diagram"
)

// ParseError 是带 1 起始行号的 journey 语法错误。
type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("journey: line %d: %s", e.Line, e.Msg)
	}
	return "journey: " + e.Msg
}

// Parse 解析一份 Mermaid journey 源码。
//
// 它先调用 diagram.StripFrontmatter 去除开头的 YAML front-matter，并把
// front-matter 里的 title 存到 Diagram.Title；随后若正文出现 `title`
// 语句，会覆盖该标题。错误都带从 1 开始的正文行号，并且不会 panic。
func Parse(src string) (*Diagram, error) {
	body, title := diagram.StripFrontmatter(src)
	d := &Diagram{Title: title}
	p := &parser{d: d, sectionIdx: -1}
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

	header := false
	for i := 0; i < len(lines); i++ {
		no := i + 1
		trim := strings.TrimSpace(lines[i])

		if trim == "" {
			continue
		}
		if strings.HasPrefix(trim, "%%{") {
			// `%%{ ... }%%` 指令块：本包不解析配置，整块跳过（可跨多行）。
			for i < len(lines) && !strings.Contains(lines[i], "}%%") {
				i++
			}
			continue
		}
		if strings.HasPrefix(trim, "%%") || strings.HasPrefix(trim, "#") {
			continue
		}

		// 多行 `accDescr { ... }` 块在剥注释与拆语句之前处理。
		if _, ok := accDescrOpen(trim); ok {
			text, end, err := readAccDescrBlock(lines, i)
			if err != nil {
				return &ParseError{Line: no, Msg: err.Error()}
			}
			p.d.AccDescr = text
			i = end
			continue
		}

		for _, seg := range splitStatements(lines[i]) {
			seg = strings.TrimSpace(seg)
			if seg == "" {
				continue
			}
			if !header {
				if !strings.EqualFold(seg, "journey") {
					return &ParseError{Line: no, Msg: fmt.Sprintf("expected %q header, got %q", "journey", seg)}
				}
				header = true
				continue
			}
			if err := p.statement(seg, no); err != nil {
				return err
			}
		}
	}
	if !header {
		return &ParseError{Line: 1, Msg: `expected "journey" header`}
	}
	return nil
}

// statement 处理一条已经去掉注释、拆好语句的正文。
func (p *parser) statement(line string, no int) error {
	if rest, ok := keywordRest(line, "title"); ok {
		if rest == "" {
			return &ParseError{Line: no, Msg: "title needs text"}
		}
		p.d.Title = rest
		return nil
	}
	if v, ok := parseAccColon(line, "accTitle"); ok {
		p.d.AccTitle = v
		return nil
	}
	if v, ok := parseAccColon(line, "accDescr"); ok {
		p.d.AccDescr = v
		return nil
	}
	if rest, ok := keywordRest(line, "section"); ok {
		if rest == "" {
			return &ParseError{Line: no, Msg: "section needs a name"}
		}
		p.sectionName = rest
		p.sectionIdx = len(p.d.Sections)
		p.d.Sections = append(p.d.Sections, rest)
		return nil
	}
	return p.addTask(line, no)
}

// addTask 解析 `Task: score: actor1, actor2` 形式的一行。
func (p *parser) addTask(line string, no int) error {
	name, data, ok := strings.Cut(line, ":")
	if !ok {
		return &ParseError{Line: no, Msg: fmt.Sprintf("expected a task %q, got %q", "Task: score: actors", line)}
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return &ParseError{Line: no, Msg: "task needs a name"}
	}
	pieces := strings.Split(data, ":")
	score := 0.0
	if s := strings.TrimSpace(pieces[0]); s != "" {
		v, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return &ParseError{Line: no, Msg: fmt.Sprintf("invalid score %q", s)}
		}
		score = v
	}
	if score < 0 || score > 5 {
		return &ParseError{Line: no, Msg: fmt.Sprintf("score %g out of range 0..5", score)}
	}
	var actors []string
	if len(pieces) > 1 {
		for _, a := range strings.Split(pieces[1], ",") {
			if a = strings.TrimSpace(a); a != "" {
				actors = append(actors, a)
			}
		}
	}
	p.d.Tasks = append(p.d.Tasks, &Task{
		Name:         name,
		Score:        score,
		Actors:       actors,
		Section:      p.sectionName,
		SectionIndex: p.sectionIdx,
	})
	return nil
}

// keywordRest 判断 line 是否以关键字 key 开头（大小写不敏感）且关键字
// 之后紧跟空白，返回去掉首尾空白的剩余文本。上游 jison 的
// `"title"\s[^#\n;]+` / `"section"\s[^#:\n;]+` 同样要求关键字后必须有空白。
func keywordRest(line, key string) (string, bool) {
	if len(line) < len(key) || !strings.EqualFold(line[:len(key)], key) {
		return "", false
	}
	rest := line[len(key):]
	if rest == "" || !isBlank(rest[0]) {
		return "", false
	}
	return strings.TrimSpace(rest), true
}

// parseAccColon 解析 `accTitle: value` / `accDescr: value` 形式的单行声明。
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

// splitStatements 去掉行内注释，并按 `;` 拆成多条语句。
// 上游 jison 里 `%%`（非 `%%{`）与 `#` 都开启到行尾的注释，`;` 则像
// 换行一样终止一条语句。
func splitStatements(line string) []string {
	line = stripComment(line)
	return strings.Split(line, ";")
}

func stripComment(line string) string {
	for i := 0; i < len(line); i++ {
		if line[i] == '#' {
			return line[:i]
		}
		if line[i] != '%' || i+1 >= len(line) || line[i+1] != '%' {
			continue
		}
		if i+2 < len(line) && line[i+2] == '{' {
			i += 2
			continue
		}
		return line[:i]
	}
	return line
}

func isBlank(b byte) bool { return b == ' ' || b == '\t' }

// accDescrOpen 报告 trim 是否以 `accDescr {` 开始，并返回 `{` 之后
// 在 trim 里的下标。
func accDescrOpen(trim string) (int, bool) {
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
	open, ok := accDescrOpen(strings.TrimSpace(lines[start]))
	if !ok {
		return "", start, fmt.Errorf("not an accDescr block")
	}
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
