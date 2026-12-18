package wardley

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/xmengnet/go-mermaid/diagram"
)

// ParseError 是带 1 起始行号的 wardley-beta 语法错误。
type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("wardley: line %d: %s", e.Line, e.Msg)
	}
	return "wardley: " + e.Msg
}

// Parse 解析一份 Mermaid wardley-beta 源码。
//
// 它先调用 diagram.StripFrontmatter 去除开头的 YAML front-matter，并把
// front-matter 里的 title 存到 Diagram.Title；随后若正文出现 `title`
// 语句，会覆盖该标题。错误都带从 1 开始的正文行号，并且不会 panic。
func Parse(src string) (*Diagram, error) {
	body, title := diagram.StripFrontmatter(src)
	d := &Diagram{
		Title:  title,
		Width:  DefaultWidth,
		Height: DefaultHeight,
		ByID:   map[string]*Node{},
	}
	p := &parser{d: d}
	if err := p.run(body); err != nil {
		return nil, err
	}
	p.finalize()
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
		trim = strings.TrimSpace(stripComment(trim))
		if trim == "" {
			continue
		}

		if !header {
			if trim != "wardley-beta" {
				return &ParseError{Line: no, Msg: "缺少 `wardley-beta` 头"}
			}
			header = true
			continue
		}

		if err := p.statement(trim, no, lines, &i); err != nil {
			return err
		}
	}
	if !header {
		return &ParseError{Line: 1, Msg: "缺少 `wardley-beta` 头"}
	}
	return nil
}

// statement 分派一条语句。lines 与 i 用于消费跨行的 pipeline / accDescr 块。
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
	case "size":
		return p.parseSize(rest, no)
	case "evolution":
		return p.parseEvolution(rest, no)
	case "anchor":
		return p.parseAnchor(rest, no)
	case "component":
		return p.parseComponent(rest, no)
	case "pipeline":
		return p.parsePipeline(rest, no, lines, i)
	case "note":
		return p.parseNote(rest, no)
	case "annotations":
		return p.parseAnnotations(rest, no)
	case "annotation":
		return p.parseAnnotation(rest, no)
	case "accelerator":
		return p.parseMarker(rest, no, true)
	case "deaccelerator":
		return p.parseMarker(rest, no, false)
	case "evolve":
		return p.parseEvolve(rest, no)
	}
	// 其余一律按链接处理（链接没有关键字，以名称开头）。
	return p.parseLink(trim, no)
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

func (p *parser) parseSize(rest string, no int) error {
	rest = strings.TrimSpace(rest)
	if !strings.HasPrefix(rest, "[") {
		return &ParseError{Line: no, Msg: "size 需要 `[width, height]`"}
	}
	end := strings.IndexByte(rest, ']')
	if end < 0 {
		return &ParseError{Line: no, Msg: "size 缺少 `]`"}
	}
	parts := strings.SplitN(rest[1:end], ",", 2)
	if len(parts) != 2 {
		return &ParseError{Line: no, Msg: "size 需要两个整数"}
	}
	w, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	if err != nil {
		return &ParseError{Line: no, Msg: fmt.Sprintf("size 宽度 %q 不是数值", strings.TrimSpace(parts[0]))}
	}
	h, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if err != nil {
		return &ParseError{Line: no, Msg: fmt.Sprintf("size 高度 %q 不是数值", strings.TrimSpace(parts[1]))}
	}
	if w <= 0 || h <= 0 {
		return &ParseError{Line: no, Msg: "size 宽高必须为正"}
	}
	p.d.Width = w
	p.d.Height = h
	p.d.HasSize = true
	return nil
}

func (p *parser) parseEvolution(rest string, no int) error {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return &ParseError{Line: no, Msg: "evolution 缺少阶段"}
	}
	parts := strings.Split(rest, "->")
	var stages []string
	var boundaries []float64
	for _, part := range parts {
		name, boundary, second, err := parseStage(part)
		if err != nil {
			return &ParseError{Line: no, Msg: err.Error()}
		}
		if second != "" {
			stages = append(stages, name+" / "+second)
		} else {
			stages = append(stages, name)
		}
		if boundary != nil {
			boundaries = append(boundaries, *boundary)
		}
	}
	p.d.Axes.Stages = stages
	p.d.Axes.StageBoundaries = boundaries
	return nil
}

func parseStage(s string) (name string, boundary *float64, second string, err error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil, "", fmt.Errorf("空的演化阶段")
	}
	if i := strings.IndexByte(s, '/'); i >= 0 {
		second = strings.TrimSpace(s[i+1:])
		s = strings.TrimSpace(s[:i])
	}
	if i := strings.IndexByte(s, '@'); i >= 0 {
		bstr := strings.TrimSpace(s[i+1:])
		s = strings.TrimSpace(s[:i])
		b, e := strconv.ParseFloat(bstr, 64)
		if e != nil {
			return "", nil, "", fmt.Errorf("演化阶段边界 %q 不是数值", bstr)
		}
		boundary = &b
	}
	name = unquote(s)
	if name == "" {
		return "", nil, "", fmt.Errorf("空的演化阶段名")
	}
	return name, boundary, second, nil
}

func (p *parser) parseAnchor(rest string, no int) error {
	name, tail := readNameUntil(rest, '[')
	name = unquote(name)
	if name == "" {
		return &ParseError{Line: no, Msg: "anchor 缺少名称"}
	}
	vis, evo, _, err := parseCoordPair(tail)
	if err != nil {
		return &ParseError{Line: no, Msg: fmt.Sprintf("anchor %q: %v", name, err)}
	}
	x, err := toPercent(evo, fmt.Sprintf("anchor %q 的 evolution", name))
	if err != nil {
		return &ParseError{Line: no, Msg: err.Error()}
	}
	y, err := toPercent(vis, fmt.Sprintf("anchor %q 的 visibility", name))
	if err != nil {
		return &ParseError{Line: no, Msg: err.Error()}
	}
	p.addNode(&Node{ID: name, Label: name, X: x, Y: y, Class: ClassAnchor})
	return nil
}

func (p *parser) parseComponent(rest string, no int) error {
	name, tail := readNameUntil(rest, '[')
	name = unquote(name)
	if name == "" {
		return &ParseError{Line: no, Msg: "component 缺少名称"}
	}
	vis, evo, tail, err := parseCoordPair(tail)
	if err != nil {
		return &ParseError{Line: no, Msg: fmt.Sprintf("component %q: %v", name, err)}
	}
	x, err := toPercent(evo, fmt.Sprintf("component %q 的 evolution", name))
	if err != nil {
		return &ParseError{Line: no, Msg: err.Error()}
	}
	y, err := toPercent(vis, fmt.Sprintf("component %q 的 visibility", name))
	if err != nil {
		return &ParseError{Line: no, Msg: err.Error()}
	}
	n := &Node{ID: name, Label: name, X: x, Y: y, Class: ClassComponent}
	if err := p.parseComponentModifiers(n, tail, no); err != nil {
		return err
	}
	p.addNode(n)
	return nil
}

// parseComponentModifiers 解析 component 行尾可选的 label / decorator / inertia。
func (p *parser) parseComponentModifiers(n *Node, tail string, no int) error {
	for {
		tail = strings.TrimSpace(tail)
		if tail == "" {
			return nil
		}
		switch {
		case strings.HasPrefix(tail, "label"):
			dx, dy, rest, err := parseLabel(strings.TrimSpace(tail[len("label"):]))
			if err != nil {
				return &ParseError{Line: no, Msg: fmt.Sprintf("component %q 的 label: %v", n.Label, err)}
			}
			n.LabelOffsetX = dx
			n.LabelOffsetY = dy
			n.HasLabelOffset = true
			tail = rest
		case strings.HasPrefix(tail, "("):
			end := strings.IndexByte(tail, ')')
			if end < 0 {
				return &ParseError{Line: no, Msg: fmt.Sprintf("component %q 的装饰器缺少 `)`", n.Label)}
			}
			word := strings.TrimSpace(tail[1:end])
			tail = tail[end+1:]
			switch word {
			case "inertia":
				n.Inertia = true
			case StrategyBuild, StrategyBuy, StrategyOutsource, StrategyMarket:
				n.Strategy = word
			default:
				return &ParseError{Line: no, Msg: fmt.Sprintf("component %q 的未知装饰器 (%s)", n.Label, word)}
			}
		case strings.HasPrefix(tail, "inertia"):
			n.Inertia = true
			tail = tail[len("inertia"):]
		default:
			return &ParseError{Line: no, Msg: fmt.Sprintf("component %q 行尾有多余内容 %q", n.Label, tail)}
		}
	}
}

func (p *parser) parseNote(rest string, no int) error {
	text, tail, ok := readQuoted(rest)
	if !ok {
		return &ParseError{Line: no, Msg: "note 的文本必须是带引号的字符串"}
	}
	vis, evo, _, err := parseCoordPair(tail)
	if err != nil {
		return &ParseError{Line: no, Msg: fmt.Sprintf("note %q: %v", text, err)}
	}
	x, err := toPercent(evo, fmt.Sprintf("note %q 的 evolution", text))
	if err != nil {
		return &ParseError{Line: no, Msg: err.Error()}
	}
	y, err := toPercent(vis, fmt.Sprintf("note %q 的 visibility", text))
	if err != nil {
		return &ParseError{Line: no, Msg: err.Error()}
	}
	p.d.Notes = append(p.d.Notes, &Note{Text: text, X: x, Y: y})
	return nil
}

func (p *parser) parseAnnotations(rest string, no int) error {
	vis, evo, _, err := parseCoordPair(rest)
	if err != nil {
		return &ParseError{Line: no, Msg: fmt.Sprintf("annotations: %v", err)}
	}
	x, err := toPercent(evo, "annotations 框的 evolution")
	if err != nil {
		return &ParseError{Line: no, Msg: err.Error()}
	}
	y, err := toPercent(vis, "annotations 框的 visibility")
	if err != nil {
		return &ParseError{Line: no, Msg: err.Error()}
	}
	p.d.AnnotationsBox = &Point{X: x, Y: y}
	return nil
}

func (p *parser) parseAnnotation(rest string, no int) error {
	rest = strings.TrimSpace(rest)
	comma := strings.IndexByte(rest, ',')
	if comma < 0 {
		return &ParseError{Line: no, Msg: "annotation 需要 `编号,[x, y] \"文本\"`"}
	}
	numStr := strings.TrimSpace(rest[:comma])
	num, err := strconv.Atoi(numStr)
	if err != nil {
		return &ParseError{Line: no, Msg: fmt.Sprintf("annotation 编号 %q 不是整数", numStr)}
	}
	vis, evo, tail, err := parseCoordPair(rest[comma+1:])
	if err != nil {
		return &ParseError{Line: no, Msg: fmt.Sprintf("annotation %d: %v", num, err)}
	}
	x, err := toPercent(evo, fmt.Sprintf("annotation %d 的 evolution", num))
	if err != nil {
		return &ParseError{Line: no, Msg: err.Error()}
	}
	y, err := toPercent(vis, fmt.Sprintf("annotation %d 的 visibility", num))
	if err != nil {
		return &ParseError{Line: no, Msg: err.Error()}
	}
	text, _, ok := readQuoted(tail)
	if !ok {
		return &ParseError{Line: no, Msg: fmt.Sprintf("annotation %d 的文本必须是带引号的字符串", num)}
	}
	p.d.Annotations = append(p.d.Annotations, &Annotation{
		Number:      num,
		Coordinates: []Point{{X: x, Y: y}},
		Text:        text,
	})
	return nil
}

func (p *parser) parseMarker(rest string, no int, accelerator bool) error {
	kind := "deaccelerator"
	if accelerator {
		kind = "accelerator"
	}
	name, tail := readNameUntil(rest, '[')
	name = unquote(name)
	if name == "" {
		return &ParseError{Line: no, Msg: kind + " 缺少名称"}
	}
	vis, evo, _, err := parseCoordPair(tail)
	if err != nil {
		return &ParseError{Line: no, Msg: fmt.Sprintf("%s %q: %v", kind, name, err)}
	}
	x, err := toPercent(evo, fmt.Sprintf("%s %q 的 evolution", kind, name))
	if err != nil {
		return &ParseError{Line: no, Msg: err.Error()}
	}
	y, err := toPercent(vis, fmt.Sprintf("%s %q 的 visibility", kind, name))
	if err != nil {
		return &ParseError{Line: no, Msg: err.Error()}
	}
	m := &Marker{Name: name, X: x, Y: y}
	if accelerator {
		p.d.Accelerators = append(p.d.Accelerators, m)
	} else {
		p.d.Deaccelerators = append(p.d.Deaccelerators, m)
	}
	return nil
}

func (p *parser) parseEvolve(rest string, no int) error {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return &ParseError{Line: no, Msg: "evolve 缺少组件与目标"}
	}
	// 名称可以带空格，目标演化值是行尾最后一个数值。
	sp := strings.LastIndexAny(rest, " \t")
	if sp < 0 {
		return &ParseError{Line: no, Msg: "evolve 需要 `组件 目标演化值`"}
	}
	name := unquote(strings.TrimSpace(rest[:sp]))
	targetStr := strings.TrimSpace(rest[sp+1:])
	target, err := strconv.ParseFloat(targetStr, 64)
	if err != nil {
		return &ParseError{Line: no, Msg: fmt.Sprintf("evolve 目标 %q 不是数值", targetStr)}
	}
	tx, err := toPercent(target, fmt.Sprintf("evolve %q 的目标", name))
	if err != nil {
		return &ParseError{Line: no, Msg: err.Error()}
	}
	id := p.d.ResolveNodeID(name)
	node := p.d.ByID[id]
	if node == nil {
		// 同上游：找不到组件时静默跳过。
		return nil
	}
	p.d.Trends = append(p.d.Trends, &Trend{NodeID: id, TargetX: tx, TargetY: node.Y})
	return nil
}

func (p *parser) parsePipeline(rest string, no int, lines []string, i *int) error {
	name, tail := readNameUntil(rest, '{')
	name = unquote(name)
	if name == "" {
		return &ParseError{Line: no, Msg: "pipeline 缺少父组件名"}
	}
	if !strings.HasPrefix(strings.TrimSpace(tail), "{") {
		return &ParseError{Line: no, Msg: fmt.Sprintf("pipeline %q 缺少 `{`", name)}
	}
	parent := p.d.ByID[name]
	if parent == nil {
		return &ParseError{Line: no, Msg: fmt.Sprintf("pipeline %q 引用了不存在的组件", name)}
	}
	parent.IsPipelineParent = true
	pl := &Pipeline{NodeID: name}

	closed := false
	for *i+1 < len(lines) {
		*i++
		ln := *i + 1
		t := strings.TrimSpace(lines[*i])
		if t == "" || strings.HasPrefix(t, "%%") {
			continue
		}
		t = strings.TrimSpace(stripComment(t))
		if t == "" {
			continue
		}
		if t == "}" {
			closed = true
			break
		}
		if !strings.HasPrefix(t, "component") {
			return &ParseError{Line: ln, Msg: fmt.Sprintf("pipeline %q 内只允许 component 语句，得到 %q", name, t)}
		}
		crest := strings.TrimSpace(t[len("component"):])
		cname, ctail := readNameUntil(crest, '[')
		cname = unquote(cname)
		if cname == "" {
			return &ParseError{Line: ln, Msg: fmt.Sprintf("pipeline %q 内的 component 缺少名称", name)}
		}
		evo, ctail, err := parseSingleCoord(ctail)
		if err != nil {
			return &ParseError{Line: ln, Msg: fmt.Sprintf("pipeline 组件 %q: %v", cname, err)}
		}
		x, err := toPercent(evo, fmt.Sprintf("pipeline 组件 %q 的 evolution", cname))
		if err != nil {
			return &ParseError{Line: ln, Msg: err.Error()}
		}
		id := name + "_" + cname
		node := &Node{ID: id, Label: cname, X: x, Y: parent.Y, Class: ClassPipelineComponent, InPipeline: true}
		if err := p.parseComponentModifiers(node, ctail, ln); err != nil {
			return err
		}
		p.addNode(node)
		pl.Components = append(pl.Components, id)
	}
	if !closed {
		return &ParseError{Line: no, Msg: fmt.Sprintf("pipeline %q 未闭合", name)}
	}
	p.d.Pipelines = append(p.d.Pipelines, pl)
	return nil
}

func (p *parser) parseLink(line string, no int) error {
	main, semiLabel := splitSemicolon(line)
	before, op, after, ok := findOperator(main)
	if !ok {
		return &ParseError{Line: no, Msg: fmt.Sprintf("无法识别的语句 %q", strings.TrimSpace(line))}
	}
	from := unquote(strings.TrimSpace(before))
	if from == "" {
		return &ParseError{Line: no, Msg: "链接缺少源节点"}
	}

	flow := ""
	arrowLabel := ""
	dashed := false

	if isPort(op) {
		flow = portFlow(op)
		// 端口之后可能还跟着一个箭头记号。
		if _, op2, after2, ok2 := findOperator(after); ok2 && isArrow(op2) {
			op = op2
			after = after2
		}
	}
	if isArrow(op) {
		if strings.Contains(op, "-.->") || strings.Contains(op, ".-.") {
			dashed = true
		}
		af, al := arrowFlow(op)
		if flow == "" {
			flow = af
		}
		if al != "" {
			arrowLabel = al
		}
	}

	to := strings.TrimSpace(after)
	toPort := ""
	for _, port := range []string{"+<>", "+>", "+<"} {
		if strings.HasSuffix(to, port) {
			toPort = port
			to = strings.TrimSpace(to[:len(to)-len(port)])
			break
		}
	}
	to = unquote(to)
	if to == "" {
		return &ParseError{Line: no, Msg: "链接缺少目标节点"}
	}
	if flow == "" {
		flow = portFlow(toPort)
	}

	label := arrowLabel
	if label == "" {
		label = strings.TrimSpace(semiLabel)
	}

	p.d.Links = append(p.d.Links, &Link{
		Source: from,
		Target: to,
		Dashed: dashed,
		Label:  label,
		Flow:   flow,
	})
	return nil
}

// finalize 在所有节点就位后把链接端点解析成节点 ID（同上游 populateDb
// 最后一步才 resolveNodeId）。
func (p *parser) finalize() {
	for _, l := range p.d.Links {
		l.Source = p.d.ResolveNodeID(l.Source)
		l.Target = p.d.ResolveNodeID(l.Target)
	}
}

// addNode 合并语义对齐上游 WardleyBuilder.addNode：同 ID 的节点会就地更新。
func (p *parser) addNode(n *Node) {
	if old, ok := p.d.ByID[n.ID]; ok {
		old.Label = n.Label
		old.X = n.X
		old.Y = n.Y
		if n.Class != "" {
			old.Class = n.Class
		}
		if n.HasLabelOffset {
			old.LabelOffsetX = n.LabelOffsetX
			old.LabelOffsetY = n.LabelOffsetY
			old.HasLabelOffset = true
		}
		if n.Inertia {
			old.Inertia = true
		}
		if n.Strategy != "" {
			old.Strategy = n.Strategy
		}
		if n.InPipeline {
			old.InPipeline = true
		}
		if n.IsPipelineParent {
			old.IsPipelineParent = true
		}
		return
	}
	p.d.ByID[n.ID] = n
	p.d.Nodes = append(p.d.Nodes, n)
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

// stripComment 去掉引号外的 `%%` 行内注释。
func stripComment(s string) string {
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
	}
	return s
}

// readNameUntil 读取一个名称（带引号或不带引号），直到 delim 或行尾。
// 返回名称原文（未去引号）与剩余部分（从 delim 开始）。
func readNameUntil(s string, delim byte) (string, string) {
	s = strings.TrimLeft(s, " \t")
	if s == "" {
		return "", ""
	}
	if s[0] == '"' || s[0] == '\'' {
		q := s[0]
		for i := 1; i < len(s); i++ {
			if s[i] == '\\' {
				i++
				continue
			}
			if s[i] == q {
				return s[:i+1], s[i+1:]
			}
		}
		return s, ""
	}
	if i := strings.IndexByte(s, delim); i >= 0 {
		return strings.TrimSpace(s[:i]), s[i:]
	}
	return strings.TrimSpace(s), ""
}

// readQuoted 读取一个带引号的字符串，返回去引号后的内容与剩余部分。
func readQuoted(s string) (string, string, bool) {
	s = strings.TrimLeft(s, " \t")
	if s == "" || (s[0] != '"' && s[0] != '\'') {
		return "", s, false
	}
	q := s[0]
	for i := 1; i < len(s); i++ {
		if s[i] == '\\' {
			i++
			continue
		}
		if s[i] == q {
			return unescape(s[1:i]), s[i+1:], true
		}
	}
	return "", s, false
}

func unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return unescape(s[1 : len(s)-1])
	}
	return s
}

func unescape(s string) string {
	if !strings.ContainsRune(s, '\\') {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			b.WriteByte(s[i])
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// parseCoordPair 解析 `[visibility, evolution]`，返回两个数值与剩余部分。
func parseCoordPair(s string) (vis, evo float64, rest string, err error) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "[") {
		return 0, 0, s, fmt.Errorf("缺少 `[`")
	}
	end := strings.IndexByte(s, ']')
	if end < 0 {
		return 0, 0, s, fmt.Errorf("缺少 `]`")
	}
	inner := s[1:end]
	rest = s[end+1:]
	parts := strings.SplitN(inner, ",", 2)
	if len(parts) != 2 {
		return 0, 0, rest, fmt.Errorf("坐标需要两个数值")
	}
	vis, err = parseNum(parts[0])
	if err != nil {
		return 0, 0, rest, fmt.Errorf("第一个坐标 %q 不是数值", strings.TrimSpace(parts[0]))
	}
	evo, err = parseNum(parts[1])
	if err != nil {
		return 0, 0, rest, fmt.Errorf("第二个坐标 %q 不是数值", strings.TrimSpace(parts[1]))
	}
	return vis, evo, rest, nil
}

// parseSingleCoord 解析 `[evolution]`，返回数值与剩余部分。
func parseSingleCoord(s string) (evo float64, rest string, err error) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "[") {
		return 0, s, fmt.Errorf("缺少 `[`")
	}
	end := strings.IndexByte(s, ']')
	if end < 0 {
		return 0, s, fmt.Errorf("缺少 `]`")
	}
	evo, err = parseNum(s[1:end])
	if err != nil {
		return 0, s[end+1:], fmt.Errorf("坐标 %q 不是数值", strings.TrimSpace(s[1:end]))
	}
	return evo, s[end+1:], nil
}

// parseLabel 解析 `[dx, dy]`，dx/dy 可为负整数。
func parseLabel(s string) (dx, dy float64, rest string, err error) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "[") {
		return 0, 0, s, fmt.Errorf("缺少 `[`")
	}
	end := strings.IndexByte(s, ']')
	if end < 0 {
		return 0, 0, s, fmt.Errorf("缺少 `]`")
	}
	inner := s[1:end]
	rest = s[end+1:]
	parts := strings.SplitN(inner, ",", 2)
	if len(parts) != 2 {
		return 0, 0, rest, fmt.Errorf("label 需要两个数值")
	}
	dx, err = parseNum(parts[0])
	if err != nil {
		return 0, 0, rest, fmt.Errorf("label 的 dx %q 不是数值", strings.TrimSpace(parts[0]))
	}
	dy, err = parseNum(parts[1])
	if err != nil {
		return 0, 0, rest, fmt.Errorf("label 的 dy %q 不是数值", strings.TrimSpace(parts[1]))
	}
	return dx, dy, rest, nil
}

func parseNum(s string) (float64, error) {
	return strconv.ParseFloat(strings.TrimSpace(s), 64)
}

// toPercent 把 0..1 的比例或 0..100 的百分比统一成 0..100，越界报错。
func toPercent(v float64, ctx string) (float64, error) {
	n := v
	if v <= 1 {
		n = v * 100
	}
	if n < 0 || n > 100 {
		return 0, fmt.Errorf("%s 必须在 0-1（小数）或 0-100（百分比）之间，得到 %v", ctx, v)
	}
	return n, nil
}

// ---- 链接记号 ----

func isPort(op string) bool {
	return op == "+>" || op == "+<" || op == "+<>"
}

func portFlow(op string) string {
	switch op {
	case "+<>":
		return FlowBidirectional
	case "+<":
		return FlowBackward
	case "+>":
		return FlowForward
	}
	return FlowNone
}

func isArrow(op string) bool {
	return op == "->" || op == "-->" || op == "-.->" || op == ">" || strings.HasPrefix(op, "+'")
}

// arrowFlow 从箭头记号里提取流动方向与内嵌标签（对齐 extractFlowFromArrow）。
func arrowFlow(op string) (flow, label string) {
	if !strings.HasPrefix(op, "+") {
		return FlowNone, ""
	}
	if strings.HasPrefix(op, "+'") {
		if j := strings.IndexByte(op[2:], '\''); j >= 0 {
			label = op[2 : 2+j]
		}
	}
	switch {
	case strings.Contains(op, "<>"):
		flow = FlowBidirectional
	case strings.Contains(op, "<"):
		flow = FlowBackward
	case strings.Contains(op, ">"):
		flow = FlowForward
	}
	return flow, label
}

// splitSemicolon 在引号外找到第一个 `;`，把行尾标签切出来。
func splitSemicolon(s string) (main, label string) {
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
		if c == ';' {
			return s[:i], s[i+1:]
		}
	}
	return s, ""
}

// findOperator 在引号外找到第一个链接记号，返回其前后文本与记号本身。
func findOperator(s string) (before, op, after string, ok bool) {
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
		if tok, n := matchOperator(s[i:]); n > 0 {
			return s[:i], tok, s[i+n:], true
		}
	}
	return "", "", "", false
}

// matchOperator 返回 s 开头最长的链接记号及其长度。
func matchOperator(s string) (string, int) {
	if strings.HasPrefix(s, "+'") {
		if j := strings.IndexByte(s[2:], '\''); j >= 0 {
			after := s[2+j+1:]
			switch {
			case strings.HasPrefix(after, "<>"):
				return s[:2+j+1+2], 2 + j + 1 + 2
			case strings.HasPrefix(after, ">"):
				return s[:2+j+1+1], 2 + j + 1 + 1
			case strings.HasPrefix(after, "<"):
				return s[:2+j+1+1], 2 + j + 1 + 1
			}
		}
	}
	switch {
	case strings.HasPrefix(s, "+<>"):
		return "+<>", 3
	case strings.HasPrefix(s, "-.->"):
		return "-.->", 4
	case strings.HasPrefix(s, "-->"):
		return "-->", 3
	case strings.HasPrefix(s, "+>"):
		return "+>", 2
	case strings.HasPrefix(s, "+<"):
		return "+<", 2
	case strings.HasPrefix(s, "->"):
		return "->", 2
	case strings.HasPrefix(s, ">"):
		return ">", 1
	}
	return "", 0
}
