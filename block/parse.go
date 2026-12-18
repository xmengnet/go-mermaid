package block

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/xmengnet/go-mermaid/diagram"
)

// ParseError 是带 1 起始行号的 block 语法错误。
type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("block: line %d: %s", e.Line, e.Msg)
	}
	return "block: " + e.Msg
}

// Parse 解析一份 Mermaid block / block-beta 源码。
//
// 它先调用 diagram.StripFrontmatter 去掉开头的 YAML front-matter，并把
// 其中的 title 存进 Diagram.Title；正文的 `title` 语句会覆盖它。错误
// 一律返回带 1 起始行号的 *ParseError，不会 panic。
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

	d := &Diagram{
		Title:   title,
		Classes: map[string]map[string]string{},
		Config:  Config{}.normalized(),
	}
	d.Root = &Block{ID: "root", Shape: ShapeComposite, Columns: -1, ColorIndex: -1}
	p := &parser{
		d:      d,
		lines:  strings.Split(body, "\n"),
		offset: offset,
		byID:   map[string]*Block{"root": d.Root},
		stack:  []*Block{d.Root},
	}
	if err := p.run(); err != nil {
		return nil, err
	}
	if len(p.stack) > 1 {
		line := len(p.lines) + offset
		for i := len(p.lines) - 1; i >= 0; i-- {
			if strings.TrimSpace(p.lines[i]) != "" {
				line = i + 1 + offset
				break
			}
		}
		return nil, &ParseError{Line: line, Msg: `missing "end" for composite block`}
	}
	p.applyStyles()
	d.index()
	return d, nil
}

// parser 是逐行扫描的递归下降解析器。
type parser struct {
	d      *Diagram
	lines  []string
	offset int

	// byID 是解析期的 ID → 块索引，用于按上游 populateBlockDatabase
	// 的口径去重（同一 ID 只保留第一次声明）。
	byID map[string]*Block
	// stack 是复合块栈，stack[0] 恒为根块。
	stack []*Block

	headerSeen bool
	nextColor  int
	nextID     int

	classApps []classApp
	styleApps []styleApp
}

type classApp struct {
	ids   []string
	class string
}

type styleApp struct {
	ids    []string
	styles map[string]string
}

// run 逐行扫描源码。
func (p *parser) run() error {
	i := 0
	for i < len(p.lines) {
		raw := p.lines[i]
		lineNo := i + 1 + p.offset
		trimmed := strings.TrimSpace(raw)
		// 指令块 `%%{ ... }%%` 可能跨多行，整块跳过（保留原行号）。
		if strings.HasPrefix(trimmed, "%%{") {
			for i < len(p.lines) && !strings.Contains(p.lines[i], "}%%") {
				i++
			}
			i++
			continue
		}
		line := strings.TrimSpace(stripComment(raw))
		if line == "" {
			i++
			continue
		}
		if !p.headerSeen {
			kw, rest := cutWord(line)
			if !strings.EqualFold(kw, "block") && !strings.EqualFold(kw, "block-beta") {
				return &ParseError{Line: lineNo, Msg: fmt.Sprintf("expected %q or %q header, got %q", "block", "block-beta", line)}
			}
			p.headerSeen = true
			line = strings.TrimSpace(rest)
			if line == "" {
				i++
				continue
			}
		}
		next, err := p.statement(line, i, lineNo)
		if err != nil {
			return err
		}
		i = next
	}
	if !p.headerSeen {
		return &ParseError{Line: 1, Msg: fmt.Sprintf("expected %q or %q header", "block", "block-beta")}
	}
	return nil
}

// statement 处理一条语句，返回下一条要扫描的行下标。
func (p *parser) statement(line string, i, lineNo int) (int, error) {
	lower := strings.ToLower(line)
	switch {
	case lower == "end":
		return i + 1, p.popComposite(lineNo)
	case hasKeyword(line, "columns"):
		return i + 1, p.columns(line, lineNo)
	case hasKeyword(line, "classDef"):
		return i + 1, p.classDef(line, lineNo)
	case hasKeyword(line, "class"):
		return i + 1, p.classApply(line, lineNo)
	case hasKeyword(line, "style"):
		return i + 1, p.styleApply(line, lineNo)
	case hasKeyword(line, "title"):
		p.d.Title = strings.TrimSpace(line[len("title"):])
		return i + 1, nil
	case strings.HasPrefix(lower, "acctitle"):
		value, err := accessibilityValue(line, "accTitle")
		if err != nil {
			return i, &ParseError{Line: lineNo, Msg: err.Error()}
		}
		p.d.AccTitle = value
		return i + 1, nil
	case strings.HasPrefix(lower, "accdescr"):
		rest := strings.TrimSpace(line[len("accDescr"):])
		if strings.HasPrefix(rest, "{") {
			body, end, err := accDescrBlock(p.lines, i)
			if err != nil {
				return i, &ParseError{Line: lineNo, Msg: err.Error()}
			}
			p.d.AccDescr = body
			return end + 1, nil
		}
		value, err := accessibilityValue(line, "accDescr")
		if err != nil {
			return i, &ParseError{Line: lineNo, Msg: err.Error()}
		}
		p.d.AccDescr = value
		return i + 1, nil
	case strings.HasPrefix(lower, "block:"):
		return i + 1, p.composite(line, lineNo)
	case lower == "block" || lower == "block-beta":
		b := &Block{ID: p.genID("block"), Shape: ShapeComposite, Columns: -1, ColorIndex: -1}
		p.pushComposite(b)
		return i + 1, nil
	}
	items, err := p.scanItems(line, lineNo)
	if err != nil {
		return i, err
	}
	return i + 1, p.applyItems(items, lineNo)
}

// columns 处理 `columns N` / `columns auto`。
func (p *parser) columns(line string, lineNo int) error {
	rest := strings.TrimSpace(line[len("columns"):])
	if strings.EqualFold(rest, "auto") {
		p.current().Columns = -1
		return nil
	}
	n, err := strconv.Atoi(rest)
	if err != nil || n <= 0 {
		return &ParseError{Line: lineNo, Msg: fmt.Sprintf("invalid columns value %q", rest)}
	}
	p.current().Columns = n
	return nil
}

// classDef 处理 `classDef <id> <styles>`。
func (p *parser) classDef(line string, lineNo int) error {
	rest := strings.TrimSpace(line[len("classDef"):])
	id, styles := cutWord(rest)
	if id == "" {
		return &ParseError{Line: lineNo, Msg: "classDef requires a class name"}
	}
	p.d.Classes[id] = parseStyleProps(styles)
	return nil
}

// classApply 处理 `class <ids> <class>`。
func (p *parser) classApply(line string, lineNo int) error {
	rest := strings.TrimSpace(line[len("class"):])
	ids, class := cutWord(rest)
	if ids == "" || class == "" {
		return &ParseError{Line: lineNo, Msg: "class requires block ids and a class name"}
	}
	p.classApps = append(p.classApps, classApp{ids: splitIDs(ids), class: strings.TrimSpace(class)})
	return nil
}

// styleApply 处理 `style <ids> <styles>`。
func (p *parser) styleApply(line string, lineNo int) error {
	rest := strings.TrimSpace(line[len("style"):])
	ids, styles := cutWord(rest)
	if ids == "" || styles == "" {
		return &ParseError{Line: lineNo, Msg: "style requires block ids and style properties"}
	}
	p.styleApps = append(p.styleApps, styleApp{ids: splitIDs(ids), styles: parseStyleProps(styles)})
	return nil
}

// composite 处理 `block:id["label"]:N` 复合块声明。
func (p *parser) composite(line string, lineNo int) error {
	rest := line[len("block:"):]
	it, n, err := scanNode(rest, 0, lineNo)
	if err != nil {
		return err
	}
	if tail := strings.TrimSpace(rest[n:]); tail != "" {
		return &ParseError{Line: lineNo, Msg: fmt.Sprintf("unexpected text after composite block declaration: %q", tail)}
	}
	b := &Block{
		ID:             it.id,
		Label:          it.label,
		Shape:          ShapeComposite,
		WidthInColumns: it.widthInColumns,
		Columns:        -1,
		ColorIndex:     -1,
	}
	p.pushComposite(b)
	return nil
}

// pushComposite 把复合块挂到当前父块下并压栈。
func (p *parser) pushComposite(b *Block) {
	b.Shape = ShapeComposite
	if b.Columns == 0 {
		b.Columns = -1
	}
	actual := p.addChild(b)
	p.stack = append(p.stack, actual)
}

// popComposite 关闭当前复合块。
func (p *parser) popComposite(lineNo int) error {
	if len(p.stack) <= 1 {
		return &ParseError{Line: lineNo, Msg: `unexpected "end" without matching block`}
	}
	p.stack = p.stack[:len(p.stack)-1]
	return nil
}

// current 返回当前正在填充的复合块。
func (p *parser) current() *Block {
	return p.stack[len(p.stack)-1]
}

// genID 生成一个唯一的内部 ID。
func (p *parser) genID(prefix string) string {
	p.nextID++
	return fmt.Sprintf("%s-%d", prefix, p.nextID)
}

// addChild 按上游 populateBlockDatabase 的口径把块挂到当前父块下：
// 同一 ID 只保留第一次声明，后续声明只补充形状与标签。
func (p *parser) addChild(b *Block) *Block {
	if existing, ok := p.byID[b.ID]; ok {
		if b.Shape != "" && b.Shape != ShapeRect {
			existing.Shape = b.Shape
		}
		if b.Label != "" && b.Label != b.ID {
			existing.Label = b.Label
		}
		if b.WidthInColumns > 0 {
			existing.WidthInColumns = b.WidthInColumns
		}
		return existing
	}
	if b.ColorIndex < 0 && b.Shape == ShapeComposite {
		b.ColorIndex = p.nextColor
		p.nextColor++
	}
	p.byID[b.ID] = b
	parent := p.current()
	parent.Children = append(parent.Children, b)
	return b
}

// makeBlock 把扫描到的节点项转成块。
func (p *parser) makeBlock(it item) *Block {
	b := &Block{
		ID:             it.id,
		Label:          it.label,
		Shape:          it.shape,
		WidthInColumns: it.widthInColumns,
		Directions:     it.directions,
		ColorIndex:     -1,
	}
	if b.WidthInColumns <= 0 {
		b.WidthInColumns = 1
	}
	if b.Label == "" {
		b.Label = b.ID
	}
	return b
}

// applyItems 把一行内的节点 / 连线 / 空格 / end 序列落到树上。
func (p *parser) applyItems(items []item, lineNo int) error {
	var prev *Block
	for idx := 0; idx < len(items); idx++ {
		it := items[idx]
		switch it.kind {
		case itemEnd:
			if err := p.popComposite(lineNo); err != nil {
				return err
			}
			prev = nil
		case itemSpace:
			b := &Block{
				ID:             p.genID("space"),
				Shape:          ShapeSpace,
				WidthInColumns: it.spaceWidth,
				ColorIndex:     -1,
			}
			p.addChild(b)
			prev = nil
		case itemNode:
			prev = p.addChild(p.makeBlock(it))
		case itemLink:
			var next *Block
			if idx+1 < len(items) && items[idx+1].kind == itemNode {
				next = p.addChild(p.makeBlock(items[idx+1]))
				idx++
			}
			if prev != nil && next != nil {
				p.addEdge(prev, next, it)
			}
			prev = next
		}
	}
	return nil
}

// addEdge 记录一条连线。
func (p *parser) addEdge(from, to *Block, it item) {
	e := &Edge{
		ID:        from.ID + "-" + to.ID,
		From:      from.ID,
		To:        to.ID,
		Label:     decodeEntities(it.linkLabel),
		Thickness: "normal",
		Pattern:   "solid",
	}
	link := it.link
	if strings.Contains(link, "==") {
		e.Thickness = "thick"
	}
	if strings.Contains(link, ".-") {
		e.Pattern = "dotted"
	}
	body := link
	if len(body) > 0 {
		switch body[0] {
		case 'x':
			e.StartMarker = "cross"
		case 'o':
			e.StartMarker = "circle"
		case '<':
			e.StartMarker = "arrow"
		}
		if e.StartMarker != "" {
			body = body[1:]
		}
	}
	if len(body) > 0 {
		switch body[len(body)-1] {
		case 'x':
			e.EndMarker = "cross"
		case 'o':
			e.EndMarker = "circle"
		case '>':
			e.EndMarker = "arrow"
		}
	}
	p.d.Edges = append(p.d.Edges, e)
}

// applyStyles 在解析完成后把 classDef / class / style 落到块上。
// 顺序与上游一致：先 classDef（经 class 施加），再 style 覆盖。
func (p *parser) applyStyles() {
	for _, app := range p.classApps {
		props, ok := p.d.Classes[app.class]
		for _, id := range app.ids {
			b := p.byID[id]
			if b == nil {
				continue
			}
			b.Classes = append(b.Classes, app.class)
			if !ok {
				continue
			}
			if b.Styles == nil {
				b.Styles = map[string]string{}
			}
			for k, v := range props {
				b.Styles[k] = v
			}
		}
	}
	for _, app := range p.styleApps {
		for _, id := range app.ids {
			b := p.byID[id]
			if b == nil {
				continue
			}
			if b.Styles == nil {
				b.Styles = map[string]string{}
			}
			for k, v := range app.styles {
				b.Styles[k] = v
			}
		}
	}
}

// itemKind 是一行内扫描出的项类型。
type itemKind int

const (
	itemNode itemKind = iota
	itemLink
	itemSpace
	itemEnd
)

// item 是一行内的一个语法项。
type item struct {
	kind itemKind

	id             string
	label          string
	shape          Shape
	widthInColumns int
	directions     []string

	link      string
	linkLabel string

	spaceWidth int
}

// scanItems 把一行拆成节点 / 连线 / 空格 / end 序列。
func (p *parser) scanItems(line string, lineNo int) ([]item, error) {
	var items []item
	i := 0
	for i < len(line) {
		for i < len(line) && isSpace(line[i]) {
			i++
		}
		if i >= len(line) {
			break
		}
		rest := line[i:]
		if hasWord(rest, "end") {
			items = append(items, item{kind: itemEnd})
			i += len("end")
			continue
		}
		if hasWord(rest, "space") {
			i += len("space")
			w := 1
			if i < len(line) && line[i] == ':' {
				j := i + 1
				for j < len(line) && isDigit(line[j]) {
					j++
				}
				if j > i+1 {
					w, _ = strconv.Atoi(line[i+1 : j])
					i = j
				}
			}
			if w <= 0 {
				w = 1
			}
			items = append(items, item{kind: itemSpace, spaceWidth: w})
			continue
		}
		if link, label, n, ok := scanLink(line, i); ok {
			items = append(items, item{kind: itemLink, link: link, linkLabel: label})
			i = n
			continue
		}
		it, n, err := scanNode(line, i, lineNo)
		if err != nil {
			return nil, err
		}
		items = append(items, it)
		i = n
	}
	return items, nil
}

// shapeSpec 描述一种形状的起始 / 结束定界符。
type shapeSpec struct {
	start  string
	ends   []string
	shapes []Shape
}

// shapeSpecs 按起始定界符长度从长到短排列，保证最长匹配优先。
var shapeSpecs = []shapeSpec{
	{"(((", []string{")))"}, []Shape{ShapeDoubleCircle}},
	{"((", []string{"))"}, []Shape{ShapeCircle}},
	{"(-", []string{"-)"}, []Shape{ShapeStadium}},
	{"([", []string{"])"}, []Shape{ShapeStadium}},
	{"(", []string{")"}, []Shape{ShapeRound}},
	{"{{", []string{"}}"}, []Shape{ShapeHexagon}},
	{"{", []string{"}"}, []Shape{ShapeDiamond}},
	{"[[", []string{"]]"}, []Shape{ShapeSubroutine}},
	{"[(", []string{")]"}, []Shape{ShapeCylinder}},
	{"[/", []string{"/]", `\]`}, []Shape{ShapeLeanRight, ShapeTrapezoid}},
	{`[\`, []string{`\]`, "/]"}, []Shape{ShapeLeanLeft, ShapeInvTrapezoid}},
	{"[", []string{"]"}, []Shape{ShapeRect}},
	{"<[", []string{"]>"}, []Shape{ShapeBlockArrow}},
	{">", []string{"]"}, []Shape{ShapeRectLeftInvArrow}},
}

// scanNode 扫描一个节点：ID + 可选形状 + 可选 `:N` 列宽。
func scanNode(s string, i int, lineNo int) (item, int, error) {
	start := i
	for i < len(s) && isIDChar(s[i]) {
		i++
	}
	if i == start {
		return item{}, i, &ParseError{Line: lineNo, Msg: fmt.Sprintf("unexpected character %q", string(s[i]))}
	}
	it := item{kind: itemNode, id: s[start:i], shape: ShapeRect, widthInColumns: 1}
	if i < len(s) && isShapeStart(s[i]) {
		shape, label, dirs, n, err := scanShape(s, i, lineNo)
		if err != nil {
			return item{}, i, err
		}
		it.shape, it.label, it.directions = shape, label, dirs
		i = n
	}
	if i < len(s) && s[i] == ':' {
		j := i + 1
		for j < len(s) && isDigit(s[j]) {
			j++
		}
		if j > i+1 {
			it.widthInColumns, _ = strconv.Atoi(s[i+1 : j])
			i = j
		}
	}
	return it, i, nil
}

// scanShape 扫描形状定界符与标签，返回形状、标签、块箭头朝向与结束位置。
func scanShape(s string, i int, lineNo int) (Shape, string, []string, int, error) {
	for _, spec := range shapeSpecs {
		if !strings.HasPrefix(s[i:], spec.start) {
			continue
		}
		j := i + len(spec.start)
		bestIdx := -1
		bestEnd := ""
		bestShape := ShapeRect
		for k, end := range spec.ends {
			idx := indexOutsideQuotes(s[j:], end)
			if idx < 0 {
				continue
			}
			if bestIdx < 0 || idx < bestIdx {
				bestIdx = idx
				bestEnd = end
				bestShape = spec.shapes[k]
			}
		}
		if bestIdx < 0 {
			return "", "", nil, i, &ParseError{Line: lineNo, Msg: fmt.Sprintf("unterminated shape starting with %q", spec.start)}
		}
		label, err := parseLabel(s[j : j+bestIdx])
		if err != nil {
			return "", "", nil, i, &ParseError{Line: lineNo, Msg: err.Error()}
		}
		n := j + bestIdx + len(bestEnd)
		var dirs []string
		if bestShape == ShapeBlockArrow && n < len(s) && s[n] == '(' {
			k := n + 1
			for k < len(s) && s[k] != ')' {
				k++
			}
			if k < len(s) {
				for _, d := range strings.Split(s[n+1:k], ",") {
					if d = strings.TrimSpace(d); d != "" {
						dirs = append(dirs, d)
					}
				}
				n = k + 1
			}
		}
		return bestShape, label, dirs, n, nil
	}
	return "", "", nil, i, &ParseError{Line: lineNo, Msg: "unknown shape"}
}

// indexOutsideQuotes 在引号之外查找 end 的首次出现位置，避免把标签里的
// `]`、`}` 误当成形状结束符。
func indexOutsideQuotes(s, end string) int {
	inQuote := false
	for i := 0; i < len(s); i++ {
		if s[i] == '"' {
			inQuote = !inQuote
			continue
		}
		if !inQuote && strings.HasPrefix(s[i:], end) {
			return i
		}
	}
	return -1
}

// parseLabel 解析形状内的标签：支持 `"text"`、“ "`text`" “ 与裸文本。
func parseLabel(content string) (string, error) {
	content = strings.TrimSpace(content)
	if content == "" {
		return "", nil
	}
	if strings.HasPrefix(content, `"`) {
		if strings.HasPrefix(content, "\"`") && strings.HasSuffix(content, "`\"") && len(content) >= 4 {
			return decodeEntities(content[2 : len(content)-2]), nil
		}
		if len(content) < 2 || !strings.HasSuffix(content, `"`) {
			return "", fmt.Errorf("unterminated label string %q", content)
		}
		return decodeEntities(unescape(content[1 : len(content)-1])), nil
	}
	return decodeEntities(content), nil
}

// entityReplacer 解码标签里常见的 HTML 实体。上游把标签当 HTML 渲染，
// 本包按纯文本绘制，因此在这里把实体还原成字符，再由 render.Text 统一
// 转义输出。
var entityReplacer = strings.NewReplacer(
	"&nbsp;", " ",
	"&amp;", "&",
	"&lt;", "<",
	"&gt;", ">",
	"&quot;", `"`,
	"&#39;", "'",
	"&apos;", "'",
)

// decodeEntities 解码标签里的 HTML 实体。
func decodeEntities(s string) string {
	if !strings.Contains(s, "&") {
		return s
	}
	return entityReplacer.Replace(s)
}

// unescape 处理标签字符串里的转义序列。
func unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			switch s[i+1] {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case '"':
				b.WriteByte('"')
			case '\\':
				b.WriteByte('\\')
			default:
				b.WriteByte(s[i+1])
			}
			i++
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

var (
	// fullLinkRe 匹配一条完整的连线（带结束标记）。
	fullLinkRe = regexp.MustCompile(`^[xo<]?(?:-{2,}[-xo>]|={2,}[=xo>]|-?\.+-[xo>]|~{2,})`)
	// startLinkRe 匹配带标签连线的起始段（`--`、`==`、`-.`）。
	startLinkRe = regexp.MustCompile(`^[xo<]?(?:--|==|-\.)`)
)

// scanLink 扫描一条连线，返回连线文本、标签与结束位置。
func scanLink(s string, i int) (string, string, int, bool) {
	if m := fullLinkRe.FindString(s[i:]); m != "" {
		return m, "", i + len(m), true
	}
	m := startLinkRe.FindString(s[i:])
	if m == "" {
		return "", "", i, false
	}
	j := i + len(m)
	for j < len(s) && isSpace(s[j]) {
		j++
	}
	if j < len(s) && s[j] == '"' {
		if label, k, err := scanQuoted(s, j); err == nil {
			for k < len(s) && isSpace(s[k]) {
				k++
			}
			if m2 := fullLinkRe.FindString(s[k:]); m2 != "" {
				return m2, label, k + len(m2), true
			}
		}
	}
	return m, "", i + len(m), true
}

// scanQuoted 读取一个双引号字符串。
func scanQuoted(s string, i int) (string, int, error) {
	j := i + 1
	var b strings.Builder
	for j < len(s) {
		c := s[j]
		if c == '\\' && j+1 < len(s) {
			switch s[j+1] {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case '"':
				b.WriteByte('"')
			case '\\':
				b.WriteByte('\\')
			default:
				b.WriteByte(s[j+1])
			}
			j += 2
			continue
		}
		if c == '"' {
			return b.String(), j + 1, nil
		}
		b.WriteByte(c)
		j++
	}
	return "", i, fmt.Errorf("unterminated string")
}

// stripComment 去掉 `%%` 起的注释，引号内的 `%%` 不算注释。
func stripComment(line string) string {
	inQuote := false
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '"':
			inQuote = !inQuote
		case '%':
			if !inQuote && i+1 < len(line) && line[i+1] == '%' {
				return line[:i]
			}
		}
	}
	return line
}

// accessibilityValue 解析 `accTitle: text` / `accDescr: text`。
func accessibilityValue(line, kw string) (string, error) {
	rest := strings.TrimSpace(line[len(kw):])
	if !strings.HasPrefix(rest, ":") {
		return "", fmt.Errorf("%s requires a colon", kw)
	}
	return strings.TrimSpace(rest[1:]), nil
}

// accDescrBlock 读取 `accDescr { ... }` 多行块，返回正文与结束行下标。
func accDescrBlock(lines []string, i int) (string, int, error) {
	first := lines[i]
	idx := strings.Index(first, "{")
	rest := first[idx+1:]
	if k := strings.Index(rest, "}"); k >= 0 {
		return strings.TrimSpace(rest[:k]), i, nil
	}
	var b strings.Builder
	b.WriteString(rest)
	for j := i + 1; j < len(lines); j++ {
		if k := strings.Index(lines[j], "}"); k >= 0 {
			b.WriteString("\n")
			b.WriteString(lines[j][:k])
			return strings.TrimSpace(b.String()), j, nil
		}
		b.WriteString("\n")
		b.WriteString(lines[j])
	}
	return "", i, fmt.Errorf("unterminated accDescr block")
}

// parseStyleProps 把 `fill:#f96, stroke:#333;` 解析成属性表。
func parseStyleProps(s string) map[string]string {
	props := map[string]string{}
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(part), ";"))
		if part == "" {
			continue
		}
		k, v, ok := strings.Cut(part, ":")
		if !ok {
			continue
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		if k == "" || v == "" {
			continue
		}
		props[k] = v
	}
	return props
}

// splitIDs 拆分逗号分隔的块 ID 列表。
func splitIDs(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// cutWord 在第一个空白处切分，返回首个词与剩余文本。
func cutWord(s string) (string, string) {
	s = strings.TrimSpace(s)
	for i := 0; i < len(s); i++ {
		if isSpace(s[i]) {
			return s[:i], strings.TrimSpace(s[i:])
		}
	}
	return s, ""
}

// hasKeyword 判断行是否以关键字开头（大小写不敏感，后接空白或行尾）。
func hasKeyword(line, kw string) bool {
	if len(line) < len(kw) || !strings.EqualFold(line[:len(kw)], kw) {
		return false
	}
	if len(line) == len(kw) {
		return true
	}
	return isSpace(line[len(kw)])
}

// hasWord 判断 s 是否以词 w 开头（后接非 ID 字符或行尾）。
func hasWord(s, w string) bool {
	if !strings.HasPrefix(s, w) {
		return false
	}
	if len(s) == len(w) {
		return true
	}
	return !isIDChar(s[len(w)])
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' }

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// isShapeStart 判断字符是否可能开启一个形状定界符。
func isShapeStart(c byte) bool {
	switch c {
	case '(', '[', '{', '>', '<':
		return true
	}
	return false
}

// isIDChar 判断字符是否属于节点 ID（对齐上游 NODE_ID 词法规则）。
func isIDChar(c byte) bool {
	switch c {
	case '(', ')', '[', ']', '{', '}', '<', '>', ':', '=', '-', '"', ' ', '\t', '\n', '\r':
		return false
	}
	return true
}
