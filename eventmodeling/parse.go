package eventmodeling

import (
	"fmt"
	"strings"

	"github.com/xmengnet/go-mermaid/diagram"
)

// ParseError 是带 1 起始行号的 eventmodeling 语法错误。
type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("eventmodeling: line %d: %s", e.Line, e.Msg)
	}
	return "eventmodeling: " + e.Msg
}

// Parse 解析一份 Mermaid eventmodeling 源码。
//
// 它先调用 diagram.StripFrontmatter 去除开头的 YAML front-matter，并把
// front-matter 里的 title 存到 Diagram.Title；随后若正文出现 `title`
// 语句，会覆盖该标题。错误都带从 1 开始的正文行号，并且不会 panic。
func Parse(src string) (*Diagram, error) {
	body, title := diagram.StripFrontmatter(src)
	d := &Diagram{
		Title:   title,
		ByFrame: map[string]*Frame{},
		ByData:  map[string]*DataEntity{},
	}
	p := &parser{d: d}
	if err := p.run(body); err != nil {
		return nil, err
	}
	return d, nil
}

type parser struct {
	d *Diagram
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
		// 块注释 `/* ... */`（可跨多行）。
		if strings.HasPrefix(trim, "/*") {
			for i < len(lines) && !strings.Contains(lines[i], "*/") {
				i++
			}
			continue
		}
		if strings.HasPrefix(trim, "%%{") {
			for i < len(lines) && !strings.Contains(lines[i], "}%%") {
				i++
			}
			continue
		}
		if strings.HasPrefix(trim, "%%") || strings.HasPrefix(trim, "//") {
			continue
		}
		trim = strings.TrimSpace(stripLineComment(trim))
		if trim == "" {
			continue
		}

		if !header {
			if trim != "eventmodeling" {
				return &ParseError{Line: no, Msg: "缺少 `eventmodeling` 头"}
			}
			header = true
			continue
		}

		if err := p.statement(trim, no, lines, &i); err != nil {
			return err
		}
	}
	if !header {
		return &ParseError{Line: 1, Msg: "缺少 `eventmodeling` 头"}
	}
	return nil
}

func (p *parser) statement(trim string, no int, lines []string, i *int) error {
	switch {
	case trim == "title" || strings.HasPrefix(trim, "title ") || strings.HasPrefix(trim, "title\t"):
		p.d.Title = strings.TrimSpace(trim[len("title"):])
		return nil
	case strings.HasPrefix(trim, "accTitle"):
		rest := strings.TrimSpace(trim[len("accTitle"):])
		rest = strings.TrimPrefix(rest, ":")
		p.d.AccTitle = strings.TrimSpace(rest)
		return nil
	case strings.HasPrefix(trim, "accDescr"):
		p.parseAccDescr(strings.TrimSpace(trim[len("accDescr"):]), lines, i)
		return nil
	}

	kw := firstWord(trim)
	rest := strings.TrimSpace(trim[len(kw):])
	switch kw {
	case "tf", "timeframe", "rf", "resetframe":
		return p.parseFrame(kw, rest, no)
	case "entity":
		name := strings.TrimSpace(rest)
		if name == "" {
			return &ParseError{Line: no, Msg: "entity 缺少名称"}
		}
		p.d.Entities = append(p.d.Entities, name)
		return nil
	case "data":
		return p.parseData(rest, no, lines, i)
	case "note":
		return p.parseNote(rest, no, lines, i)
	case "gwt":
		return p.parseGwt(rest, no)
	}
	return &ParseError{Line: no, Msg: fmt.Sprintf("无法识别的语句 %q", trim)}
}

func (p *parser) parseAccDescr(rest string, lines []string, i *int) {
	if strings.HasPrefix(rest, "{") {
		var b strings.Builder
		cur := rest[1:]
		for {
			if j := strings.IndexByte(cur, '}'); j >= 0 {
				b.WriteString(cur[:j])
				break
			}
			b.WriteString(cur)
			b.WriteByte('\n')
			if *i+1 >= len(lines) {
				break
			}
			*i++
			cur = lines[*i]
		}
		p.d.AccDescr = strings.TrimSpace(b.String())
		return
	}
	rest = strings.TrimPrefix(rest, ":")
	p.d.AccDescr = strings.TrimSpace(rest)
}

func (p *parser) parseFrame(kw, rest string, no int) error {
	reset := kw == "rf" || kw == "resetframe"

	name, rest := nextWord(rest)
	if name == "" {
		return &ParseError{Line: no, Msg: "框缺少 ID"}
	}
	if !isFrameID(name) {
		return &ParseError{Line: no, Msg: fmt.Sprintf("框 ID %q 必须是 1~3 位数字", name)}
	}
	typeStr, rest := nextWord(rest)
	typ, ok := normalizeType(typeStr)
	if !ok {
		return &ParseError{Line: no, Msg: fmt.Sprintf("未知的节点类型 %q", typeStr)}
	}
	entity, rest := nextWord(rest)
	if entity == "" {
		return &ParseError{Line: no, Msg: "框缺少实体名"}
	}

	f := &Frame{
		Name:       name,
		Reset:      reset,
		Type:       typ,
		RawType:    typeStr,
		Entity:     entity,
		Namespace:  extractNamespace(entity),
		EntityName: extractName(entity),
		Line:       no,
	}

	for {
		rest = strings.TrimSpace(rest)
		if rest == "" {
			break
		}
		switch {
		case strings.HasPrefix(rest, "->>"):
			rest = rest[3:]
			src, r2 := nextWord(rest)
			rest = r2
			if src == "" {
				return &ParseError{Line: no, Msg: "`->>` 缺少源框 ID"}
			}
			f.Sources = append(f.Sources, src)
		case strings.HasPrefix(rest, "[["):
			end := strings.Index(rest, "]]")
			if end < 0 {
				return &ParseError{Line: no, Msg: "`[[` 缺少 `]]`"}
			}
			f.DataRef = strings.TrimSpace(rest[2:end])
			rest = rest[end+2:]
		case strings.HasPrefix(rest, "`"):
			end := strings.IndexByte(rest[1:], '`')
			if end < 0 {
				return &ParseError{Line: no, Msg: "数据类型缺少结尾反引号"}
			}
			f.DataType = rest[1 : 1+end]
			rest = rest[1+end+1:]
		case strings.HasPrefix(rest, "{"):
			f.DataInline = rest
			rest = ""
		case strings.HasPrefix(rest, "\"") || strings.HasPrefix(rest, "'"):
			q := rest[0]
			end := strings.IndexByte(rest[1:], q)
			if end < 0 {
				return &ParseError{Line: no, Msg: "行内数据缺少结尾引号"}
			}
			f.DataInline = rest[:1+end+1]
			rest = rest[1+end+1:]
		default:
			return &ParseError{Line: no, Msg: fmt.Sprintf("框 %q 行尾有多余内容 %q", name, rest)}
		}
	}

	if _, dup := p.d.ByFrame[f.Name]; dup {
		return &ParseError{Line: no, Msg: fmt.Sprintf("重复的框 ID %q", f.Name)}
	}
	p.d.ByFrame[f.Name] = f
	p.d.Frames = append(p.d.Frames, f)
	return nil
}

func (p *parser) parseData(rest string, no int, lines []string, i *int) error {
	name, rest := nextWord(rest)
	if name == "" {
		return &ParseError{Line: no, Msg: "data 缺少名称"}
	}
	dataType := ""
	rest = strings.TrimSpace(rest)
	if strings.HasPrefix(rest, "`") {
		end := strings.IndexByte(rest[1:], '`')
		if end < 0 {
			return &ParseError{Line: no, Msg: "数据类型缺少结尾反引号"}
		}
		dataType = rest[1 : 1+end]
		rest = rest[1+end+1:]
	}
	value, err := p.readBlock(lines, i, rest)
	if err != nil {
		return &ParseError{Line: no, Msg: fmt.Sprintf("data %q: %v", name, err)}
	}
	de := &DataEntity{Name: name, DataType: dataType, Value: value, Line: no}
	p.d.Data = append(p.d.Data, de)
	p.d.ByData[name] = de
	return nil
}

func (p *parser) parseNote(rest string, no int, lines []string, i *int) error {
	src, rest := nextWord(rest)
	if src == "" {
		return &ParseError{Line: no, Msg: "note 缺少源框 ID"}
	}
	dataType := ""
	rest = strings.TrimSpace(rest)
	if strings.HasPrefix(rest, "`") {
		end := strings.IndexByte(rest[1:], '`')
		if end < 0 {
			return &ParseError{Line: no, Msg: "数据类型缺少结尾反引号"}
		}
		dataType = rest[1 : 1+end]
		rest = rest[1+end+1:]
	}
	value, err := p.readBlock(lines, i, rest)
	if err != nil {
		return &ParseError{Line: no, Msg: fmt.Sprintf("note %q: %v", src, err)}
	}
	p.d.Notes = append(p.d.Notes, &Note{SourceFrame: src, DataType: dataType, Value: value, Line: no})
	return nil
}

func (p *parser) parseGwt(rest string, no int) error {
	src, _ := nextWord(rest)
	if src == "" {
		return &ParseError{Line: no, Msg: "gwt 缺少源框 ID"}
	}
	p.d.Gwts = append(p.d.Gwts, &Gwt{SourceFrame: src, Raw: strings.TrimSpace(rest), Line: no})
	return nil
}

// readBlock 读取 `{ ... }` 数据块（可跨行），返回花括号内的原文。
func (p *parser) readBlock(lines []string, i *int, rest string) (string, error) {
	rest = strings.TrimSpace(rest)
	if !strings.HasPrefix(rest, "{") {
		for *i+1 < len(lines) {
			*i++
			t := strings.TrimSpace(lines[*i])
			if t == "" {
				continue
			}
			rest = t
			break
		}
	}
	if !strings.HasPrefix(rest, "{") {
		return "", fmt.Errorf("缺少 `{`")
	}
	if j := strings.IndexByte(rest, '}'); j >= 0 {
		return rest[1:j], nil
	}
	var b strings.Builder
	b.WriteString(rest[1:])
	b.WriteByte('\n')
	for *i+1 < len(lines) {
		*i++
		line := lines[*i]
		if strings.TrimSpace(line) == "}" {
			return b.String(), nil
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return "", fmt.Errorf("数据块未闭合")
}

// ---- 词法辅助 ----

func firstWord(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] == ' ' || s[i] == '\t' {
			return s[:i]
		}
	}
	return s
}

func nextWord(s string) (string, string) {
	s = strings.TrimLeft(s, " \t")
	i := 0
	for i < len(s) && s[i] != ' ' && s[i] != '\t' {
		i++
	}
	return s[:i], s[i:]
}

// stripLineComment 去掉引号外的 `%%` 或 `//` 行内注释。
func stripLineComment(s string) string {
	inQuote := byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inQuote != 0 {
			if c == '\\' {
				i++
				continue
			}
			if c == inQuote {
				inQuote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			inQuote = c
			continue
		}
		if c == '%' && i+1 < len(s) && s[i+1] == '%' {
			return s[:i]
		}
		if c == '/' && i+1 < len(s) && s[i+1] == '/' {
			return s[:i]
		}
	}
	return s
}

func isFrameID(s string) bool {
	if len(s) < 1 || len(s) > 3 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func normalizeType(s string) (EntityType, bool) {
	switch s {
	case "ui":
		return EntityUI, true
	case "pcr", "processor":
		return EntityProcessor, true
	case "rmo", "readmodel":
		return EntityReadModel, true
	case "cmd", "command":
		return EntityCommand, true
	case "evt", "event":
		return EntityEvent, true
	}
	return "", false
}

func extractNamespace(entity string) string {
	parts := strings.Split(entity, ".")
	if len(parts) == 2 {
		return parts[0]
	}
	return ""
}

func extractName(entity string) string {
	parts := strings.Split(entity, ".")
	if len(parts) == 2 {
		return parts[1]
	}
	return entity
}
