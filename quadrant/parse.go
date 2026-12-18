package quadrant

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/xmengnet/go-mermaid/diagram"
)

// ParseError 是带 1 起始行号的 quadrantChart 语法错误。
type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("quadrant: line %d: %s", e.Line, e.Msg)
	}
	return "quadrant: " + e.Msg
}

// Parse 解析一份 Mermaid quadrantChart 源码。
//
// 它先调用 diagram.StripFrontmatter 去除开头的 YAML front-matter，并把
// front-matter 里的 title 存到 Diagram.Title；随后若正文出现 `title`
// 语句，会覆盖该标题。错误都带从 1 开始的正文行号，并且不会 panic。
func Parse(src string) (*Diagram, error) {
	body, title := diagram.StripFrontmatter(src)
	d := &Diagram{
		Title:   title,
		Classes: map[string]*ClassDef{},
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
		if strings.HasPrefix(trim, "%%{") {
			// `%%{ ... }%%` 指令块：本包不解析配置，整块跳过（可跨多行）。
			for i < len(lines) && !strings.Contains(lines[i], "}%%") {
				i++
			}
			continue
		}
		if strings.HasPrefix(trim, "%%") {
			continue
		}

		// 多行 `accDescr { ... }` 块在剥注释之前处理。
		if _, ok := accDescrOpen(trim); ok {
			text, end, err := readAccDescrBlock(lines, i)
			if err != nil {
				return &ParseError{Line: no, Msg: err.Error()}
			}
			p.d.AccDescr = text
			i = end
			continue
		}

		line := strings.TrimSpace(stripComment(lines[i]))
		if line == "" {
			continue
		}
		if !header {
			if !strings.EqualFold(line, "quadrantChart") {
				return &ParseError{Line: no, Msg: fmt.Sprintf("expected %q header, got %q", "quadrantChart", line)}
			}
			header = true
			continue
		}
		if err := p.statement(line, no); err != nil {
			return err
		}
	}
	if !header {
		return &ParseError{Line: 1, Msg: `expected "quadrantChart" header`}
	}
	return nil
}

// statement 处理一条已经去掉注释的正文。
func (p *parser) statement(line string, no int) error {
	if rest, ok := keywordRest(line, "title"); ok {
		p.d.Title = unquote(rest)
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
	if rest, ok := keywordRest(line, "x-axis"); ok {
		left, right := splitAxis(rest)
		p.d.XAxisLeft, p.d.XAxisRight = left, right
		return nil
	}
	if rest, ok := keywordRest(line, "y-axis"); ok {
		bottom, top := splitAxis(rest)
		p.d.YAxisBottom, p.d.YAxisTop = bottom, top
		return nil
	}
	for i := 1; i <= 4; i++ {
		if rest, ok := keywordRest(line, fmt.Sprintf("quadrant-%d", i)); ok {
			p.d.Quadrants[i-1] = unquote(rest)
			return nil
		}
	}
	if rest, ok := keywordRest(line, "classDef"); ok {
		return p.addClass(rest, no)
	}
	return p.addPoint(line, no)
}

// splitAxis 把 `left --> right` 拆成两端标签。缺少右端时，上游会把
// ` ⟶ ` 追加到左端标签后面，本包保持一致。
func splitAxis(rest string) (left, right string) {
	l, r, ok := strings.Cut(rest, "-->")
	if !ok {
		return unquote(rest), ""
	}
	left = unquote(l)
	right = unquote(r)
	if right == "" {
		left += " ⟶ "
	}
	return left, right
}

// addClass 解析 `classDef <name> <styles>`。
func (p *parser) addClass(rest string, no int) error {
	name, stylesStr := splitWord(rest)
	name = strings.TrimSpace(name)
	if name == "" {
		return &ParseError{Line: no, Msg: "classDef needs a name"}
	}
	styles, err := parseStyles(stylesStr, no)
	if err != nil {
		return err
	}
	p.d.Classes[name] = &ClassDef{Styles: styles}
	return nil
}

// addPoint 解析 `<label>[:[::class]]: [x, y] [styles]`。
func (p *parser) addPoint(line string, no int) error {
	open := strings.IndexByte(line, '[')
	if open < 0 {
		return &ParseError{Line: no, Msg: fmt.Sprintf("unexpected statement %q", line)}
	}
	rel := strings.IndexByte(line[open:], ']')
	if rel < 0 {
		return &ParseError{Line: no, Msg: "point needs a closing ]"}
	}
	closeIdx := open + rel

	head := strings.TrimSpace(line[:open])
	tail := strings.TrimSpace(line[closeIdx+1:])
	if !strings.HasSuffix(head, ":") {
		return &ParseError{Line: no, Msg: "point needs ':' before [x, y]"}
	}
	head = strings.TrimSpace(strings.TrimSuffix(head, ":"))
	if strings.HasSuffix(head, "::") {
		// `P::: [x, y]`：`:::` 之后没有类名。
		return &ParseError{Line: no, Msg: "point class name is empty"}
	}

	class := ""
	if i := strings.Index(head, ":::"); i >= 0 {
		class = strings.TrimSpace(head[i+3:])
		head = strings.TrimSpace(head[:i])
		if class == "" {
			return &ParseError{Line: no, Msg: "point class name is empty"}
		}
	}
	label := unquote(head)
	if label == "" {
		return &ParseError{Line: no, Msg: "point needs a label"}
	}

	coords := strings.Split(line[open+1:closeIdx], ",")
	if len(coords) != 2 {
		return &ParseError{Line: no, Msg: "point needs [x, y]"}
	}
	x, err := parseCoord(coords[0], no)
	if err != nil {
		return err
	}
	y, err := parseCoord(coords[1], no)
	if err != nil {
		return err
	}
	styles, err := parseStyles(tail, no)
	if err != nil {
		return err
	}
	p.d.Points = append(p.d.Points, &Point{
		Label:  label,
		X:      x,
		Y:      y,
		Class:  class,
		Styles: styles,
	})
	return nil
}

// parseCoord 解析一个 0..1 的坐标值。
func parseCoord(s string, no int) (float64, error) {
	s = strings.TrimSpace(s)
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, &ParseError{Line: no, Msg: fmt.Sprintf("invalid coordinate %q", s)}
	}
	if v < 0 || v > 1 {
		return 0, &ParseError{Line: no, Msg: fmt.Sprintf("coordinate %g out of range 0..1", v)}
	}
	return v, nil
}

// parseStyles 解析逗号分隔的 `key: value` 样式表，并校验取值。
// 支持的键与上游 quadrantDb.parseStyles 一致：radius、color、
// stroke-color、stroke-width。
func parseStyles(s string, no int) (map[string]string, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}
	out := map[string]string{}
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		k, v, ok := strings.Cut(part, ":")
		if !ok {
			return nil, &ParseError{Line: no, Msg: fmt.Sprintf("invalid style %q", part)}
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		switch k {
		case "radius":
			if _, err := strconv.ParseFloat(v, 64); err != nil {
				return nil, &ParseError{Line: no, Msg: fmt.Sprintf("value for radius %s is invalid, please use a valid number", v)}
			}
		case "color", "stroke-color":
			hex, ok := normalizeHex(v)
			if !ok {
				return nil, &ParseError{Line: no, Msg: fmt.Sprintf("value for %s %s is invalid, please use a valid hex code", k, v)}
			}
			v = hex
		case "stroke-width":
			if !validPixels(v) {
				return nil, &ParseError{Line: no, Msg: fmt.Sprintf("value for stroke-width %s is invalid, please use a valid number of pixels (eg. 10px)", v)}
			}
		default:
			return nil, &ParseError{Line: no, Msg: fmt.Sprintf("style named %s is not supported", k)}
		}
		out[k] = v
	}
	return out, nil
}

// normalizeHex 把 `#rgb` / `rgb` / `#rrggbb` / `rrggbb` 统一成 `#rrggbb`。
func normalizeHex(s string) (string, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) != 3 && len(s) != 6 {
		return "", false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return "", false
		}
	}
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	return "#" + strings.ToLower(s), true
}

// validPixels 校验 `10px` 形式的线宽。
func validPixels(s string) bool {
	if !strings.HasSuffix(s, "px") {
		return false
	}
	_, err := strconv.ParseFloat(strings.TrimSuffix(s, "px"), 64)
	return err == nil
}

// unquote 去掉标签两侧的引号；“ "`markdown`" “ 形式还会去掉反引号。
func unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		s = strings.TrimSpace(s[1 : len(s)-1])
	}
	if len(s) >= 2 && s[0] == '`' && s[len(s)-1] == '`' {
		s = strings.TrimSpace(s[1 : len(s)-1])
	}
	return s
}

// keywordRest 判断 line 是否以关键字 key 开头（大小写不敏感）且关键字
// 之后紧跟空白，返回去掉首尾空白的剩余文本。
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

// splitWord 把行首的单个单词（到空白为止）与其余文本分开。
func splitWord(s string) (word, rest string) {
	i := 0
	for i < len(s) && !isBlank(s[i]) {
		i++
	}
	return s[:i], strings.TrimSpace(s[i:])
}

func isBlank(b byte) bool { return b == ' ' || b == '\t' }

// stripComment 去掉行内 `%%` 注释（`%%{` 指令起始除外）。
func stripComment(line string) string {
	for i := 0; i < len(line); i++ {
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
