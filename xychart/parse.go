package xychart

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/xmengnet/go-mermaid/diagram"
)

// ParseError 是带 1 起始行号的 xychart 语法错误。
type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("xychart: line %d: %s", e.Line, e.Msg)
	}
	return "xychart: " + e.Msg
}

// Parse 读取 Mermaid xychart-beta / xychart 源码。
//
// 它先调用 diagram.StripFrontmatter 去除开头的 YAML front-matter，并把
// front-matter 里的 title 存到 Diagram.Title；正文再出现 `title` 语句时
// 会覆盖它。语法与上游 xychart.jison 对齐：
//
//	xychart[-beta] [horizontal|vertical]
//	title <text>
//	accTitle: <text>
//	accDescr: <text> | accDescr { ... }
//	x-axis [title] [cat1, cat2, ...]
//	x-axis [title] min --> max
//	y-axis [title] [min --> max]
//	bar|line [title] [v1, v2, ...]
//
// 数据序列的范围推导顺序与上游 xychartDb 一致：未声明 x 轴时由首个
// 序列自动得到 linear 范围 [1, len]；band 轴会截断超出类别数的数据；
// 未显式声明 y 轴范围时，y 轴范围是所有可见数据的最小/最大值并随
// 后续序列扩张。所有错误都带从 1 开始的行号，解析器不会 panic。
func Parse(src string) (*Diagram, error) {
	src = strings.TrimPrefix(src, "\uFEFF")
	body, title := diagram.StripFrontmatter(src)
	d := &Diagram{
		Title:  title,
		XAxis:  Axis{Type: AxisBand},
		YAxis:  Axis{Type: AxisLinear, Min: math.Inf(1), Max: math.Inf(-1)},
		Config: Config{ChartOrientation: Vertical},
	}
	p := &parser{d: d}
	if err := p.run(body); err != nil {
		return nil, err
	}
	// 没有任何数据序列时不要把 ±Inf 泄漏给调用方。
	if len(d.Plots) == 0 && !p.hasSetYAxis {
		d.YAxis.Min, d.YAxis.Max = 0, 0
	}
	return d, nil
}

type parser struct {
	d           *Diagram
	hasSetXAxis bool
	hasSetYAxis bool
}

// run 逐行解析正文。行号始终从 1 开始计数。
func (p *parser) run(src string) error {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	src = strings.ReplaceAll(src, "\r", "\n")
	lines := strings.Split(src, "\n")

	header := false
	for i := 0; i < len(lines); i++ {
		lineNo := i + 1
		rawTrim := strings.TrimSpace(lines[i])

		// `%%{ ... }%%` 指令块可能跨行：整块跳过，不应用其中的配置。
		if strings.HasPrefix(rawTrim, "%%{") {
			for i < len(lines) && !strings.Contains(lines[i], "}%%") {
				i++
			}
			continue
		}

		line := strings.TrimSpace(stripComment(lines[i]))
		if line == "" {
			continue
		}

		// `accDescr { ... }` 可以跨多行。
		if isAccDescrBlock(line) {
			content, next, err := readAccDescrBlock(line, lines, i, lineNo)
			if err != nil {
				return err
			}
			p.d.AccDescr = content
			i = next
			continue
		}

		if !header {
			kw, rest := cutKeyword(line)
			switch strings.ToLower(kw) {
			case "xychart", "xychart-beta":
			default:
				return &ParseError{Line: lineNo, Msg: `expected "xychart" or "xychart-beta" header`}
			}
			header = true
			if err := p.parseHeaderRest(rest, lineNo); err != nil {
				return err
			}
			continue
		}
		if err := p.handleLine(line, lineNo); err != nil {
			return err
		}
	}
	if !header {
		return &ParseError{Line: 1, Msg: `expected "xychart" or "xychart-beta" header`}
	}
	return nil
}

// parseHeaderRest 解析头部关键字之后的内容：可选的方向标记，
// 以及（上游文法允许的）同行首条语句，例如 `xychart title "T"`。
func (p *parser) parseHeaderRest(rest string, lineNo int) error {
	rest = strings.TrimSpace(rest)
	// 头部之后可以直接跟分号分隔的语句，例如 `xychart; title "T"`。
	if strings.HasPrefix(rest, ";") {
		rest = strings.TrimSpace(rest[1:])
		if rest == "" {
			return nil
		}
		return p.handleLine(rest, lineNo)
	}
	if rest == "" {
		return nil
	}
	kw, _ := cutKeyword(rest)
	if isStatementKeyword(strings.ToLower(kw)) {
		return p.handleLine(rest, lineNo)
	}
	var tok string
	if rest[0] == '"' {
		j := strings.IndexByte(rest[1:], '"')
		if j < 0 {
			return &ParseError{Line: lineNo, Msg: "unterminated string"}
		}
		tok = rest[1 : 1+j]
		rest = strings.TrimSpace(rest[2+j:])
	} else {
		if kw == "" {
			return &ParseError{Line: lineNo, Msg: "invalid chart orientation"}
		}
		tok = kw
		rest = strings.TrimSpace(rest[len(kw):])
	}
	switch strings.ToLower(tok) {
	case "vertical":
		p.d.Config.ChartOrientation = Vertical
	case "horizontal":
		p.d.Config.ChartOrientation = Horizontal
	default:
		return &ParseError{Line: lineNo, Msg: fmt.Sprintf("unknown chart orientation %q", tok)}
	}
	if rest != "" {
		return p.handleLine(rest, lineNo)
	}
	return nil
}

// handleLine 处理一行中一条或多条以分号分隔的语句。
func (p *parser) handleLine(line string, lineNo int) error {
	if handled, err := p.parseAccessibility(line, lineNo); handled {
		return err
	}
	for _, stmt := range splitStatements(line) {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}
		if handled, err := p.parseAccessibility(stmt, lineNo); handled {
			return err
		}
		if err := p.parseStatement(stmt, lineNo); err != nil {
			return err
		}
	}
	return nil
}

// parseAccessibility 处理 `accTitle: ...` 与 `accDescr: ...`。
func (p *parser) parseAccessibility(s string, lineNo int) (bool, error) {
	s = strings.TrimSpace(s)
	lower := strings.ToLower(s)
	for _, key := range []string{"acctitle", "accdescr"} {
		if !strings.HasPrefix(lower, key) {
			continue
		}
		rest := strings.TrimLeft(s[len(key):], " \t")
		if rest == "" || rest[0] != ':' {
			return false, nil
		}
		val := strings.TrimSpace(rest[1:])
		if key == "acctitle" {
			p.d.AccTitle = val
		} else {
			p.d.AccDescr = val
		}
		return true, nil
	}
	return false, nil
}

// parseStatement 解析一条普通语句。
func (p *parser) parseStatement(line string, lineNo int) error {
	kw, rest := cutKeyword(line)
	switch strings.ToLower(kw) {
	case "title":
		v, err := parseTextValue(rest)
		if err != nil {
			return &ParseError{Line: lineNo, Msg: err.Error()}
		}
		p.d.Title = v
	case "x-axis":
		return p.parseXAxis(rest, lineNo)
	case "y-axis":
		return p.parseYAxis(rest, lineNo)
	case "bar":
		return p.parsePlot(PlotBar, rest, lineNo)
	case "line":
		return p.parsePlot(PlotLine, rest, lineNo)
	default:
		if kw == "" {
			return &ParseError{Line: lineNo, Msg: fmt.Sprintf("unexpected statement %q", line)}
		}
		return &ParseError{Line: lineNo, Msg: fmt.Sprintf("unknown statement %q", kw)}
	}
	return nil
}

func (p *parser) parseXAxis(rest string, lineNo int) error {
	title, body, err := splitTitleAndBody(rest)
	if err != nil {
		return &ParseError{Line: lineNo, Msg: err.Error()}
	}
	if body == "" {
		// 只有标题：保留已有的轴类型与数据，仅更新标题。
		p.d.XAxis.Title = trimText(title)
		return nil
	}
	if strings.HasPrefix(body, "[") {
		cats, err := parseBandList(body)
		if err != nil {
			return &ParseError{Line: lineNo, Msg: "x-axis categories: " + err.Error()}
		}
		p.d.XAxis = Axis{Type: AxisBand, Title: trimText(title), Categories: cats}
		p.hasSetXAxis = true
		return nil
	}
	lo, hi, err := parseRange(body)
	if err != nil {
		return &ParseError{Line: lineNo, Msg: "invalid x-axis range: " + err.Error()}
	}
	p.d.XAxis = Axis{Type: AxisLinear, Title: trimText(title), Min: lo, Max: hi}
	p.hasSetXAxis = true
	return nil
}

func (p *parser) parseYAxis(rest string, lineNo int) error {
	title, body, err := splitTitleAndBody(rest)
	if err != nil {
		return &ParseError{Line: lineNo, Msg: err.Error()}
	}
	if body == "" {
		p.d.YAxis.Title = trimText(title)
		return nil
	}
	if strings.HasPrefix(body, "[") {
		return &ParseError{Line: lineNo, Msg: "y-axis does not support category brackets"}
	}
	lo, hi, err := parseRange(body)
	if err != nil {
		return &ParseError{Line: lineNo, Msg: "invalid y-axis range: " + err.Error()}
	}
	p.d.YAxis = Axis{Type: AxisLinear, Title: trimText(title), Min: lo, Max: hi}
	p.hasSetYAxis = true
	return nil
}

func (p *parser) parsePlot(kind PlotType, rest string, lineNo int) error {
	title, body, err := splitTitleAndBody(rest)
	if err != nil {
		return &ParseError{Line: lineNo, Msg: err.Error()}
	}
	if body == "" {
		return &ParseError{Line: lineNo, Msg: fmt.Sprintf("%s needs data in square brackets", kind)}
	}
	if !strings.HasPrefix(body, "[") {
		return &ParseError{Line: lineNo, Msg: fmt.Sprintf("%s expects data in square brackets, got %q", kind, body)}
	}
	values, labels, err := parseDataPoints(body)
	if err != nil {
		return &ParseError{Line: lineNo, Msg: fmt.Sprintf("%s data: %s", kind, err.Error())}
	}
	return p.addPlot(kind, title, values, labels, lineNo)
}

// addPlot 复刻 xychartDb.ts 中 setLineData / setBarData 调用的
// transformDataWithoutCategory 逻辑。
func (p *parser) addPlot(kind PlotType, title string, values []float64, labels []string, lineNo int) error {
	if len(values) == 0 {
		return &ParseError{Line: lineNo, Msg: fmt.Sprintf("%s needs at least one data point", kind)}
	}

	// 1. 未声明 x 轴时，按首条数据序列自动得到 linear 范围 [1, len]。
	if !p.hasSetXAxis {
		prevMin, prevMax := math.Inf(1), math.Inf(-1)
		if p.d.XAxis.Type == AxisLinear {
			prevMin, prevMax = p.d.XAxis.Min, p.d.XAxis.Max
		}
		p.d.XAxis = Axis{
			Type:  AxisLinear,
			Title: p.d.XAxis.Title,
			Min:   math.Min(prevMin, 1),
			Max:   math.Max(prevMax, float64(len(values))),
		}
		p.hasSetXAxis = true
	}

	// 2. band 轴下截断超出类别数的数据，避免无标签的柱子/折线点。
	if p.d.XAxis.Type == AxisBand && len(values) > len(p.d.XAxis.Categories) {
		values = values[:len(p.d.XAxis.Categories)]
		if labels != nil {
			labels = labels[:min(len(labels), len(values))]
		}
	}

	// 3. 未显式声明 y 轴范围时，按可见数据扩张 min/max（不置 hasSetYAxis，
	//    因此后续序列会继续扩张，与上游 setYAxisRangeFromPlotData 一致）。
	if !p.hasSetYAxis && len(values) > 0 {
		minV, maxV := values[0], values[0]
		for _, v := range values[1:] {
			if v < minV {
				minV = v
			}
			if v > maxV {
				maxV = v
			}
		}
		prevMin, prevMax := math.Inf(1), math.Inf(-1)
		if p.d.YAxis.Type == AxisLinear {
			prevMin, prevMax = p.d.YAxis.Min, p.d.YAxis.Max
		}
		p.d.YAxis = Axis{
			Type:  AxisLinear,
			Title: p.d.YAxis.Title,
			Min:   math.Min(prevMin, minV),
			Max:   math.Max(prevMax, maxV),
		}
	}

	// 4. 只有折线保留数据点标签；柱状图忽略它们（与上游 setBarData 一致）。
	var pointLabels []string
	if kind == PlotLine {
		hasLabel := false
		for _, l := range labels {
			if strings.TrimSpace(l) != "" {
				hasLabel = true
				break
			}
		}
		if hasLabel {
			pointLabels = make([]string, len(values))
			for i := range pointLabels {
				if i < len(labels) {
					pointLabels[i] = strings.TrimSpace(labels[i])
				}
			}
		}
	}

	p.d.Plots = append(p.d.Plots, Plot{
		Type:   kind,
		Title:  trimText(title),
		Values: append([]float64(nil), values...),
		Labels: pointLabels,
		Index:  len(p.d.Plots),
	})
	return nil
}

// splitTitleAndBody 把 `[标题] 主体` 拆开。标题可以是双引号字符串或
// 一串裸文本；主体从第一个 `[` 或 `-->` 之前的数字开始。
func splitTitleAndBody(s string) (title, body string, err error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", "", nil
	}
	if s[0] == '"' {
		j := strings.IndexByte(s[1:], '"')
		if j < 0 {
			return "", "", fmt.Errorf("unterminated string")
		}
		return s[1 : 1+j], strings.TrimSpace(s[2+j:]), nil
	}
	idx := -1
	if i := strings.IndexByte(s, '['); i >= 0 {
		idx = i
	}
	if i := strings.Index(s, "-->"); i >= 0 {
		j := i - 1
		for j >= 0 && (s[j] == ' ' || s[j] == '\t') {
			j--
		}
		k := j
		for k >= 0 && isNumberByte(s[k]) {
			k--
		}
		start := k + 1
		for start > 0 && (s[start-1] == ' ' || s[start-1] == '\t') {
			start--
		}
		if idx < 0 || start < idx {
			idx = start
		}
	}
	if idx < 0 {
		return s, "", nil
	}
	return strings.TrimSpace(s[:idx]), strings.TrimSpace(s[idx:]), nil
}

// parseRange 解析 `min --> max`。
func parseRange(s string) (float64, float64, error) {
	s = strings.TrimSpace(s)
	lo, rest, ok := scanNumber(s)
	if !ok {
		return 0, 0, fmt.Errorf("expected a number, got %q", s)
	}
	rest = strings.TrimSpace(rest)
	if !strings.HasPrefix(rest, "-->") {
		return 0, 0, fmt.Errorf("expected '-->', got %q", rest)
	}
	rest = strings.TrimSpace(rest[3:])
	hi, tail, ok := scanNumber(rest)
	if !ok || strings.TrimSpace(tail) != "" {
		return 0, 0, fmt.Errorf("expected a number after '-->', got %q", rest)
	}
	return lo, hi, nil
}

// parseBandList 解析 `[cat1, "cat 2", ...]`。
func parseBandList(s string) ([]string, error) {
	items, err := splitBracketList(s)
	if err != nil {
		return nil, err
	}
	cats := make([]string, 0, len(items))
	for _, item := range items {
		cats = append(cats, trimText(unquoteText(item)))
	}
	if len(cats) == 0 {
		return nil, fmt.Errorf("empty category list")
	}
	return cats, nil
}

// parseDataPoints 解析 `[1, 2.5 "label", -3]`，返回数值与逐点标签。
func parseDataPoints(s string) ([]float64, []string, error) {
	items, err := splitBracketList(s)
	if err != nil {
		return nil, nil, err
	}
	values := make([]float64, 0, len(items))
	labels := make([]string, 0, len(items))
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" {
			return nil, nil, fmt.Errorf("empty data point")
		}
		v, rest, ok := scanNumber(item)
		if !ok {
			return nil, nil, fmt.Errorf("expected a number, got %q", item)
		}
		rest = strings.TrimSpace(rest)
		label := ""
		if rest != "" {
			if len(rest) < 2 || rest[0] != '"' || rest[len(rest)-1] != '"' {
				return nil, nil, fmt.Errorf("unexpected %q after number", rest)
			}
			label = rest[1 : len(rest)-1]
		}
		values = append(values, v)
		labels = append(labels, label)
	}
	if len(values) == 0 {
		return nil, nil, fmt.Errorf("empty data list")
	}
	return values, labels, nil
}

// splitBracketList 把一个 `[a, b, ...]` 列表拆成原始项（保留引号）。
// 引号内的逗号、空格与方括号不会被当作分隔符。
func splitBracketList(s string) ([]string, error) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "[") {
		return nil, fmt.Errorf("expected '['")
	}
	var items []string
	var cur strings.Builder
	seen := false
	i := 1
	for i < len(s) {
		c := s[i]
		if c == '"' {
			j := strings.IndexByte(s[i+1:], '"')
			if j < 0 {
				return nil, fmt.Errorf("unterminated string")
			}
			cur.WriteString(s[i : i+j+2])
			seen = true
			i += j + 2
			continue
		}
		switch c {
		case '[':
			return nil, fmt.Errorf("unexpected '[' inside brackets")
		case ']':
			if !seen {
				return nil, fmt.Errorf("empty list")
			}
			items = append(items, strings.TrimSpace(cur.String()))
			rest := strings.TrimSpace(s[i+1:])
			if rest != "" {
				return nil, fmt.Errorf("unexpected %q after ']'", rest)
			}
			return items, nil
		case ',':
			if !seen {
				return nil, fmt.Errorf("empty item")
			}
			items = append(items, strings.TrimSpace(cur.String()))
			cur.Reset()
			seen = false
			i++
		default:
			cur.WriteByte(c)
			if c != ' ' && c != '\t' {
				seen = true
			}
			i++
		}
	}
	return nil, fmt.Errorf("unbalanced brackets, missing ']'")
}

// scanNumber 从 s 开头扫描一个十进制数，返回数值与剩余文本。
func scanNumber(s string) (float64, string, bool) {
	i := 0
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	digits := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
		digits++
	}
	if i < len(s) && s[i] == '.' {
		j := i + 1
		frac := 0
		for j < len(s) && s[j] >= '0' && s[j] <= '9' {
			j++
			frac++
		}
		if digits > 0 || frac > 0 {
			i = j
			digits += frac
		}
	}
	if digits == 0 {
		return 0, s, false
	}
	v, err := strconv.ParseFloat(s[:i], 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, s, false
	}
	return v, s[i:], true
}

// cutKeyword 把行首关键字（字母、数字与 '-'）与剩余文本分离。
func cutKeyword(s string) (kw, rest string) {
	i := 0
	for i < len(s) {
		c := s[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' {
			i++
			continue
		}
		break
	}
	return s[:i], strings.TrimSpace(s[i:])
}

func isStatementKeyword(lower string) bool {
	switch lower {
	case "title", "x-axis", "y-axis", "bar", "line", "acctitle", "accdescr":
		return true
	}
	return false
}

// splitStatements 按分号拆分一行中的多条语句，忽略引号与方括号内的分号。
func splitStatements(line string) []string {
	var out []string
	start := 0
	inQuote := false
	depth := 0
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '"':
			inQuote = !inQuote
		case '[':
			if !inQuote {
				depth++
			}
		case ']':
			if !inQuote && depth > 0 {
				depth--
			}
		case ';':
			if !inQuote && depth == 0 {
				out = append(out, line[start:i])
				start = i + 1
			}
		}
	}
	out = append(out, line[start:])
	return out
}

// stripComment 去掉 `%%` 之后的注释，引号内的 `%%` 保留。
func stripComment(line string) string {
	inQuote := false
	for i := 0; i+1 < len(line); i++ {
		if line[i] == '"' {
			inQuote = !inQuote
			continue
		}
		if !inQuote && line[i] == '%' && line[i+1] == '%' {
			return line[:i]
		}
	}
	return line
}

func isAccDescrBlock(s string) bool {
	lower := strings.ToLower(s)
	if !strings.HasPrefix(lower, "accdescr") {
		return false
	}
	rest := strings.TrimLeft(s[len("accdescr"):], " \t")
	return strings.HasPrefix(rest, "{")
}

// readAccDescrBlock 读取 `accDescr { ... }` 的内容；若同一行没有 `}`，
// 则继续向后吞并整行直到遇到 `}`。
func readAccDescrBlock(first string, lines []string, idx, lineNo int) (string, int, error) {
	open := strings.IndexByte(first, '{')
	rest := first[open+1:]
	if j := strings.IndexByte(rest, '}'); j >= 0 {
		return strings.TrimSpace(rest[:j]), idx, nil
	}
	var b strings.Builder
	b.WriteString(rest)
	for k := idx + 1; k < len(lines); k++ {
		ln := lines[k]
		if j := strings.IndexByte(ln, '}'); j >= 0 {
			b.WriteString("\n")
			b.WriteString(ln[:j])
			return strings.TrimSpace(b.String()), k, nil
		}
		b.WriteString("\n")
		b.WriteString(ln)
	}
	return "", idx, &ParseError{Line: lineNo, Msg: `unterminated accDescr block, missing "}"`}
}

// unquoteText 去掉成对的英文双引号，以及上游 markdown 文本
// （反引号加引号包裹）的外层包装。
func unquoteText(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 4 && strings.HasPrefix(s, "`\"") && strings.HasSuffix(s, "\"`") {
		return s[2 : len(s)-2]
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}
	return s
}

// trimText 去掉标题与标签两端空白，并去掉外层成对引号。
func trimText(s string) string {
	return strings.TrimSpace(unquoteText(strings.TrimSpace(s)))
}

// parseTextValue 解析一条 `title` 语句的取值：双引号字符串必须闭合，
// 裸文本原样返回（上游 `title text` 只接受单个 token）。
func parseTextValue(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	if strings.HasPrefix(s, "`\"") {
		if !strings.HasSuffix(s, "\"`") || len(s) < 4 {
			return "", fmt.Errorf("unterminated markdown string")
		}
		return s[2 : len(s)-2], nil
	}
	if s[0] != '"' {
		return s, nil
	}
	j := strings.IndexByte(s[1:], '"')
	if j < 0 {
		return "", fmt.Errorf("unterminated string")
	}
	if rest := strings.TrimSpace(s[2+j:]); rest != "" {
		return "", fmt.Errorf("unexpected %q after string", rest)
	}
	return s[1 : 1+j], nil
}

func isNumberByte(c byte) bool {
	return c >= '0' && c <= '9' || c == '.' || c == '+' || c == '-'
}
