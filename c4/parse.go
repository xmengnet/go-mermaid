package c4

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/xmengnet/go-mermaid/diagram"
)

// ParseError 是带 1 起始行号的 C4 语法错误。
type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("c4: line %d: %s", e.Line, e.Msg)
	}
	return "c4: " + e.Msg
}

// Parse 读取 Mermaid C4 图源码（C4Context / C4Container / C4Component /
// C4Dynamic / C4Deployment 共用同一套语法）。
func Parse(src string) (*Diagram, error) {
	body, title := diagram.StripFrontmatter(src)
	d := &Diagram{
		Direction: "TB",
		Config:    LayoutConfig{ShapeInRow: 4, BoundaryInRow: 2},
	}
	d.Title = title
	p := &parser{d: d}
	if err := p.run(body); err != nil {
		return nil, err
	}
	return d, nil
}

type parser struct {
	d *Diagram
	// stack 是当前打开的边界栈；栈顶即当前父边界。
	stack []boundaryFrame
	// pending 是已声明、正在等待 `{` 的边界 alias。
	pending string
}

// boundaryFrame 记录一个已打开的边界及其声明行号。
type boundaryFrame struct {
	alias string
	line  int
}

func (p *parser) current() string {
	if len(p.stack) == 0 {
		return ""
	}
	return p.stack[len(p.stack)-1].alias
}

func (p *parser) push(alias string, line int) {
	p.stack = append(p.stack, boundaryFrame{alias: alias, line: line})
}

func (p *parser) pop() { p.stack = p.stack[:len(p.stack)-1] }

func (p *parser) run(src string) error {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	headerSeen := false
	inDirective := false
	for i := 0; i < len(lines); i++ {
		lineNo := i + 1
		line := lines[i]
		if inDirective {
			if strings.Contains(line, "}%%") {
				inDirective = false
			}
			continue
		}
		line = stripComment(line, &inDirective)
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		if p.pending != "" {
			if line == "{" {
				p.push(p.pending, lineNo)
				p.pending = ""
				continue
			}
			return &ParseError{lineNo, fmt.Sprintf("边界 %q 后缺少 '{'", p.pending)}
		}

		if line == "}" {
			if len(p.stack) == 0 {
				return &ParseError{lineNo, "多余的 '}'"}
			}
			p.pop()
			continue
		}

		kw, rest := cutKeyword(line)
		if kw == "direction" {
			dir := strings.TrimSpace(rest)
			switch dir {
			case "TB", "BT", "RL", "LR":
				p.d.Direction = dir
			default:
				return &ParseError{lineNo, fmt.Sprintf("未知方向 %q", dir)}
			}
			continue
		}

		if !headerSeen {
			if isC4Header(kw) {
				p.d.Kind = kw
				headerSeen = true
				continue
			}
			return &ParseError{lineNo, "缺少 C4 图头（C4Context/C4Container/C4Component/C4Dynamic/C4Deployment）"}
		}

		// 行指令：title / accTitle / accDescr / accDescription。
		if kw == "title" {
			p.d.Title = strings.TrimSpace(rest)
			continue
		}
		if kw == "accDescription" {
			p.d.AccDescr = strings.TrimSpace(rest)
			continue
		}
		if kw == "accTitle" {
			if v, ok := afterColon(rest); ok {
				p.d.AccTitle = v
				p.d.Title = v
				continue
			}
		}
		if kw == "accDescr" {
			rest = strings.TrimSpace(rest)
			if strings.HasPrefix(rest, "{") {
				text, next, err := readMultilineDescr(lines, i, rest)
				if err != nil {
					return &ParseError{lineNo, err.Error()}
				}
				p.d.AccDescr = text
				i = next
				continue
			}
			if v, ok := afterColon(rest); ok {
				p.d.AccDescr = v
				continue
			}
		}

		if err := p.statement(kw, rest, lineNo); err != nil {
			return err
		}
	}
	if p.pending != "" {
		return &ParseError{len(lines), fmt.Sprintf("边界 %q 后缺少 '{'", p.pending)}
	}
	if len(p.stack) > 0 {
		top := p.stack[len(p.stack)-1]
		return &ParseError{top.line, fmt.Sprintf("边界 %q 未闭合", top.alias)}
	}
	return nil
}

// readMultilineDescr 读取 `accDescr { ... }` 的多行正文，返回正文与最后消费的行号。
func readMultilineDescr(lines []string, start int, rest string) (string, int, error) {
	var b strings.Builder
	after := strings.TrimSpace(strings.TrimPrefix(rest, "{"))
	if k := strings.Index(after, "}"); k >= 0 {
		b.WriteString(after[:k])
		return strings.TrimSpace(b.String()), start, nil
	}
	if after != "" {
		b.WriteString(after)
		b.WriteByte('\n')
	}
	for i := start + 1; i < len(lines); i++ {
		l := lines[i]
		if k := strings.Index(l, "}"); k >= 0 {
			b.WriteString(l[:k])
			return strings.TrimSpace(b.String()), i, nil
		}
		b.WriteString(l)
		b.WriteByte('\n')
	}
	return "", start, fmt.Errorf("accDescr 的 '{' 未闭合")
}

func (p *parser) statement(kw, rest string, lineNo int) error {
	rest = strings.TrimSpace(rest)
	if !strings.HasPrefix(rest, "(") {
		return &ParseError{lineNo, fmt.Sprintf("%s 后缺少 '('", kw)}
	}
	args, trailing, err := parseCall(rest)
	if err != nil {
		return &ParseError{lineNo, err.Error()}
	}
	trailing = strings.TrimSpace(trailing)

	switch {
	case isElementKeyword(kw):
		p.addElement(kw, args)
		if trailing != "" {
			return &ParseError{lineNo, fmt.Sprintf("%s 后出现多余内容 %q", kw, trailing)}
		}
	case isBoundaryKeyword(kw):
		b := p.addBoundary(kw, args)
		switch trailing {
		case "{":
			p.push(b.Alias, lineNo)
		case "":
			p.pending = b.Alias
		default:
			return &ParseError{lineNo, fmt.Sprintf("%s 后出现多余内容 %q", kw, trailing)}
		}
	case isRelKeyword(kw):
		p.addRel(kw, args)
		if trailing != "" {
			return &ParseError{lineNo, fmt.Sprintf("%s 后出现多余内容 %q", kw, trailing)}
		}
	case kw == "UpdateElementStyle":
		p.updateElementStyle(args)
	case kw == "UpdateRelStyle":
		p.updateRelStyle(args)
	case kw == "UpdateLayoutConfig":
		p.updateLayoutConfig(args)
	default:
		return &ParseError{lineNo, fmt.Sprintf("未知关键字 %q", kw)}
	}
	return nil
}

// ---- 元素 ----

func (p *parser) addElement(kw string, args []attr) *Element {
	kind, hasTechn := elementKind(kw)
	slots := elementSlots(hasTechn)
	alias := firstPositional(args)
	var e *Element
	if alias != "" {
		e = p.d.Element(alias)
	}
	if e == nil {
		e = &Element{Kind: kind, Alias: alias, Parent: p.current()}
		p.d.Elements = append(p.d.Elements, e)
	} else {
		e.Kind = kind
		e.Parent = p.current()
	}
	for i, a := range args {
		if a.Named {
			setElementNamed(e, a.Key, a.Value)
			continue
		}
		if i < len(slots) {
			setElementSlot(e, slots[i], a.Value)
		}
	}
	return e
}

func elementSlots(hasTechn bool) []string {
	if hasTechn {
		return []string{"alias", "label", "techn", "descr", "sprite", "tags", "link"}
	}
	return []string{"alias", "label", "descr", "sprite", "tags", "link"}
}

func setElementSlot(e *Element, slot, val string) {
	switch slot {
	case "alias":
		e.Alias = val
	case "label":
		e.Label = val
	case "techn":
		e.Techn = val
	case "descr":
		e.Descr = val
	case "sprite":
		e.Sprite = val
	case "tags":
		e.Tags = val
	case "link":
		e.Link = val
	}
}

func setElementNamed(e *Element, key, val string) {
	if e.Named == nil {
		e.Named = map[string]string{}
	}
	e.Named[key] = val
	switch key {
	case "label":
		e.Label = val
	case "techn":
		e.Techn = val
	case "descr":
		e.Descr = val
	case "sprite":
		e.Sprite = val
	case "tags":
		e.Tags = val
	case "link":
		e.Link = val
	case "bgColor":
		e.BgColor = val
	case "fontColor":
		e.FontColor = val
	case "borderColor":
		e.BorderColor = val
	case "shadowing":
		e.Shadowing = val
	case "shape":
		e.Shape = val
	case "legendText":
		e.LegendText = val
	case "legendSprite":
		e.LegendSprite = val
	}
}

// ---- 边界 ----

func (p *parser) addBoundary(kw string, args []attr) *Boundary {
	b := &Boundary{Kind: kw, Parent: p.current()}
	var slots []string
	switch kw {
	case "Boundary":
		b.Type = BoundaryTypeSystem
		slots = []string{"alias", "label", "type", "tags", "link"}
	case "Enterprise_Boundary":
		b.Type = BoundaryTypeEnterprise
		slots = []string{"alias", "label", "tags", "link"}
	case "System_Boundary":
		b.Type = BoundaryTypeSystemBnd
		slots = []string{"alias", "label", "tags", "link"}
	case "Container_Boundary":
		b.Type = BoundaryTypeContainer
		slots = []string{"alias", "label", "tags", "link"}
	case "Deployment_Node", "Node":
		b.Type = BoundaryTypeNode
		b.NodeType = "node"
		slots = []string{"alias", "label", "type", "descr", "sprite", "tags", "link"}
	case "Node_L":
		b.Type = BoundaryTypeNode
		b.NodeType = "nodeL"
		slots = []string{"alias", "label", "type", "descr", "sprite", "tags", "link"}
	case "Node_R":
		b.Type = BoundaryTypeNode
		b.NodeType = "nodeR"
		slots = []string{"alias", "label", "type", "descr", "sprite", "tags", "link"}
	}
	alias := firstPositional(args)
	b.Alias = alias
	if alias != "" {
		if old := p.d.Boundary(alias); old != nil {
			b = old
			b.Kind = kw
			b.Parent = p.current()
		} else {
			p.d.Boundaries = append(p.d.Boundaries, b)
		}
	} else {
		p.d.Boundaries = append(p.d.Boundaries, b)
	}
	for i, a := range args {
		if a.Named {
			setBoundaryNamed(b, a.Key, a.Value)
			continue
		}
		if i < len(slots) {
			setBoundarySlot(b, slots[i], a.Value)
		}
	}
	return b
}

func setBoundarySlot(b *Boundary, slot, val string) {
	switch slot {
	case "alias":
		b.Alias = val
	case "label":
		b.Label = val
	case "type":
		b.Type = val
	case "descr":
		b.Descr = val
	case "sprite":
		b.Sprite = val
	case "tags":
		b.Tags = val
	case "link":
		b.Link = val
	}
}

func setBoundaryNamed(b *Boundary, key, val string) {
	if b.Named == nil {
		b.Named = map[string]string{}
	}
	b.Named[key] = val
	switch key {
	case "label":
		b.Label = val
	case "type":
		b.Type = val
	case "descr":
		b.Descr = val
	case "sprite":
		b.Sprite = val
	case "tags":
		b.Tags = val
	case "link":
		b.Link = val
	case "bgColor":
		b.BgColor = val
	case "fontColor":
		b.FontColor = val
	case "borderColor":
		b.BorderColor = val
	case "shadowing":
		b.Shadowing = val
	case "shape":
		b.Shape = val
	case "legendText":
		b.LegendText = val
	case "legendSprite":
		b.LegendSprite = val
	}
}

// ---- 关系 ----

func (p *parser) addRel(kw string, args []attr) {
	kind := relKind(kw)
	if kw == "RelIndex" && len(args) > 0 {
		args = args[1:]
	}
	// 上游 addRel 在 label 缺失时直接忽略这条关系。
	if len(args) < 3 {
		return
	}
	slots := []string{"from", "to", "label", "techn", "descr", "sprite", "tags", "link"}
	from := positionalAt(args, 0)
	to := positionalAt(args, 1)
	r := p.d.Rel(from, to)
	if r == nil {
		r = &Rel{From: from, To: to}
		p.d.Rels = append(p.d.Rels, r)
	}
	r.Kind = kind
	r.From = from
	r.To = to
	for i, a := range args {
		if a.Named {
			setRelNamed(r, a.Key, a.Value)
			continue
		}
		if i < len(slots) {
			setRelSlot(r, slots[i], a.Value)
		}
	}
}

func setRelSlot(r *Rel, slot, val string) {
	switch slot {
	case "from":
		r.From = val
	case "to":
		r.To = val
	case "label":
		r.Label = val
	case "techn":
		r.Techn = val
	case "descr":
		r.Descr = val
	case "sprite":
		r.Sprite = val
	case "tags":
		r.Tags = val
	case "link":
		r.Link = val
	}
}

func setRelNamed(r *Rel, key, val string) {
	if r.Named == nil {
		r.Named = map[string]string{}
	}
	r.Named[key] = val
	switch key {
	case "label":
		r.Label = val
	case "techn":
		r.Techn = val
	case "descr":
		r.Descr = val
	case "sprite":
		r.Sprite = val
	case "tags":
		r.Tags = val
	case "link":
		r.Link = val
	case "textColor":
		r.TextColor = val
	case "lineColor":
		r.LineColor = val
	case "offsetX":
		if n, err := strconv.ParseFloat(strings.TrimSpace(val), 64); err == nil {
			r.OffsetX = n
		}
	case "offsetY":
		if n, err := strconv.ParseFloat(strings.TrimSpace(val), 64); err == nil {
			r.OffsetY = n
		}
	}
}

// ---- 样式与布局 ----

func (p *parser) updateElementStyle(args []attr) {
	name := firstPositional(args)
	e := p.d.Element(name)
	b := p.d.Boundary(name)
	if e == nil && b == nil {
		return
	}
	slots := []string{"elementName", "bgColor", "fontColor", "borderColor", "shadowing",
		"shape", "sprite", "techn", "legendText", "legendSprite"}
	for i, a := range args {
		if i == 0 {
			continue
		}
		key := ""
		if a.Named {
			key = a.Key
		} else if i < len(slots) {
			key = slots[i]
		}
		if key == "" {
			continue
		}
		if e != nil {
			setElementNamed(e, key, a.Value)
		} else {
			setBoundaryNamed(b, key, a.Value)
		}
	}
}

func (p *parser) updateRelStyle(args []attr) {
	from := positionalAt(args, 0)
	to := positionalAt(args, 1)
	r := p.d.Rel(from, to)
	if r == nil {
		return
	}
	slots := []string{"from", "to", "textColor", "lineColor", "offsetX", "offsetY"}
	for i, a := range args {
		if i < 2 {
			continue
		}
		key := ""
		if a.Named {
			key = a.Key
		} else if i < len(slots) {
			key = slots[i]
		}
		if key == "" {
			continue
		}
		setRelNamed(r, key, a.Value)
	}
}

func (p *parser) updateLayoutConfig(args []attr) {
	slots := []string{"c4ShapeInRow", "c4BoundaryInRow"}
	for i, a := range args {
		key := ""
		if a.Named {
			key = a.Key
		} else if i < len(slots) {
			key = slots[i]
		}
		n, err := strconv.Atoi(strings.TrimSpace(a.Value))
		if err != nil {
			continue
		}
		switch key {
		case "c4ShapeInRow":
			if n >= 1 {
				p.d.Config.ShapeInRow = n
			}
		case "c4BoundaryInRow":
			if n >= 1 {
				p.d.Config.BoundaryInRow = n
			}
		}
	}
}

// ---- 词法辅助 ----

// attr 是一个调用参数：位置参数或具名 `$key="value"`。
type attr struct {
	Value string
	Named bool
	Key   string
}

func firstPositional(args []attr) string {
	if len(args) > 0 && !args[0].Named {
		return args[0].Value
	}
	return ""
}

func positionalAt(args []attr, i int) string {
	if i < len(args) && !args[i].Named {
		return args[i].Value
	}
	return ""
}

func isWordByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}

// cutKeyword 切出开头的关键字（字母/数字/下划线），返回关键字与剩余部分。
func cutKeyword(s string) (kw, rest string) {
	i := 0
	for i < len(s) && isWordByte(s[i]) {
		i++
	}
	return s[:i], s[i:]
}

// stripComment 去掉行内 `%%` 注释；`%%{ ... }%%` 指令块若跨行则置位 inDirective。
func stripComment(line string, inDirective *bool) string {
	inQuote := false
	for i := 0; i+1 < len(line); i++ {
		c := line[i]
		if inQuote {
			if c == '\\' {
				i++
				continue
			}
			if c == '"' {
				inQuote = false
			}
			continue
		}
		if c == '"' {
			inQuote = true
			continue
		}
		if c == '%' && line[i+1] == '%' {
			rest := line[i:]
			if strings.HasPrefix(rest, "%%{") && !strings.Contains(rest, "}%%") {
				*inDirective = true
			}
			return line[:i]
		}
	}
	return line
}

// afterColon 取 `: value` 形式指令的取值。
func afterColon(s string) (string, bool) {
	if k := strings.Index(s, ":"); k >= 0 {
		return strings.TrimSpace(s[k+1:]), true
	}
	return "", false
}

// parseCall 解析 `( ... )` 参数列表，返回参数与右括号之后的剩余文本。
func parseCall(s string) ([]attr, string, error) {
	s = strings.TrimLeft(s, " \t")
	if !strings.HasPrefix(s, "(") {
		return nil, "", fmt.Errorf("缺少 '('")
	}
	depth := 0
	inQuote := false
	end := -1
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inQuote {
			if c == '\\' {
				i++
				continue
			}
			if c == '"' {
				inQuote = false
			}
			continue
		}
		switch c {
		case '"':
			inQuote = true
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				end = i
			}
		}
		if end >= 0 {
			break
		}
	}
	if end < 0 {
		return nil, "", fmt.Errorf("括号未闭合")
	}
	return splitArgs(s[1:end]), s[end+1:], nil
}

// splitArgs 按顶层逗号切分参数，保留引号内的逗号与括号。
func splitArgs(s string) []attr {
	var out []attr
	var cur strings.Builder
	depth := 0
	inQuote := false
	flush := func() {
		out = append(out, parseAttr(cur.String()))
		cur.Reset()
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inQuote {
			cur.WriteByte(c)
			if c == '\\' && i+1 < len(s) {
				i++
				cur.WriteByte(s[i])
				continue
			}
			if c == '"' {
				inQuote = false
			}
			continue
		}
		switch c {
		case '"':
			inQuote = true
			cur.WriteByte(c)
		case '(':
			depth++
			cur.WriteByte(c)
		case ')':
			depth--
			cur.WriteByte(c)
		case ',':
			if depth == 0 {
				flush()
			} else {
				cur.WriteByte(c)
			}
		default:
			cur.WriteByte(c)
		}
	}
	flush()
	return out
}

func parseAttr(raw string) attr {
	s := strings.TrimSpace(raw)
	if s == "" {
		return attr{}
	}
	if strings.HasPrefix(s, "$") {
		body := s[1:]
		if k := strings.Index(body, "="); k >= 0 {
			key := strings.TrimSpace(body[:k])
			val := unquote(strings.TrimSpace(body[k+1:]))
			return attr{Named: true, Key: key, Value: val}
		}
		return attr{Named: true, Key: strings.TrimSpace(body)}
	}
	return attr{Value: unquote(s)}
}

func unquote(s string) string {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}
	return s
}

// ---- 关键字表 ----

func isC4Header(kw string) bool {
	switch kw {
	case "C4Context", "C4Container", "C4Component", "C4Dynamic", "C4Deployment":
		return true
	}
	return false
}

var elementKinds = map[string]struct {
	kind  string
	techn bool
}{
	"Person":             {KindPerson, false},
	"Person_Ext":         {KindExternalPerson, false},
	"System":             {KindSystem, false},
	"SystemDb":           {KindSystemDB, false},
	"SystemQueue":        {KindSystemQueue, false},
	"System_Ext":         {KindExternalSystem, false},
	"SystemDb_Ext":       {KindExternalSystemDB, false},
	"SystemQueue_Ext":    {KindExternalSystemQueue, false},
	"Container":          {KindContainer, true},
	"ContainerDb":        {KindContainerDB, true},
	"ContainerQueue":     {KindContainerQueue, true},
	"Container_Ext":      {KindExternalContainer, true},
	"ContainerDb_Ext":    {KindExternalContainerDB, true},
	"ContainerQueue_Ext": {KindExternalContainerQueue, true},
	"Component":          {KindComponent, true},
	"ComponentDb":        {KindComponentDB, true},
	"ComponentQueue":     {KindComponentQueue, true},
	"Component_Ext":      {KindExternalComponent, true},
	"ComponentDb_Ext":    {KindExternalComponentDB, true},
	"ComponentQueue_Ext": {KindExternalComponentQueue, true},
}

func isElementKeyword(kw string) bool {
	_, ok := elementKinds[kw]
	return ok
}

func elementKind(kw string) (string, bool) {
	e := elementKinds[kw]
	return e.kind, e.techn
}

func isBoundaryKeyword(kw string) bool {
	switch kw {
	case "Boundary", "Enterprise_Boundary", "System_Boundary", "Container_Boundary",
		"Deployment_Node", "Node", "Node_L", "Node_R":
		return true
	}
	return false
}

var relKinds = map[string]string{
	"Rel":       RelKind,
	"BiRel":     BiRelKind,
	"Rel_Up":    RelUpKind,
	"Rel_U":     RelUpKind,
	"Rel_Down":  RelDownKind,
	"Rel_D":     RelDownKind,
	"Rel_Left":  RelLeftKind,
	"Rel_L":     RelLeftKind,
	"Rel_Right": RelRightKind,
	"Rel_R":     RelRightKind,
	"Rel_Back":  RelBackKind,
	"RelIndex":  RelKind,
}

func isRelKeyword(kw string) bool {
	_, ok := relKinds[kw]
	return ok
}

func relKind(kw string) string {
	if k, ok := relKinds[kw]; ok {
		return k
	}
	return RelKind
}
