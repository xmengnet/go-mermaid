package usecase

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// entityDecl 是解析器从一条实体声明（actor / 用例 / 边界标题）里收集到的
// 原始信息；最终归并到 entity 上由 parse.go 完成。
type entityDecl struct {
	id         string
	label      string
	labelSet   bool
	shape      Shape
	shapeSet   bool
	meta       map[string]string
	stereotype string
	classes    []string
}

// operatorInfo 是关系操作符解析后的结果。
type operatorInfo struct {
	typ       RelationshipType
	startMark Marker
	endMark   Marker
	dashed    bool
	minLen    int
	label     string
}

// contMode 决定带标签的关系后面允许跟哪些延续操作符。
type contMode int

const (
	// contMarkerless 只允许 `--+`（反向关系：`<-- "label" --`）。
	contMarkerless contMode = iota
	// contForwardAny 允许向前箭头、无标记实线、圆点与叉号
	// （`-- "label" -->` / `-- "label" --` / `-- "label" --o` ……）。
	contForwardAny
)

func parseErr(line int, format string, args ...any) error {
	return &ParseError{Line: line, Msg: fmt.Sprintf(format, args...)}
}

func isWordByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}

func scanWord(s string) (string, string) {
	i := 0
	for i < len(s) && isWordByte(s[i]) {
		i++
	}
	return s[:i], s[i:]
}

func skipSpaceIndex(s string) int {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return i
}

// deriveID 把一条带引号的标签变成确定性 id：非单词字符逐个替换成 `_`。
func deriveID(label string) (string, error) {
	var b strings.Builder
	for _, r := range label {
		if r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	id := b.String()
	if id == "" || strings.Trim(id, "_") == "" {
		return "", fmt.Errorf("label %q has no usable identifier characters", label)
	}
	return id, nil
}

// scanQuoted 读取一个带引号的字符串（普通引号或 Mermaid Markdown 字符串
// `"`...`"`）。它返回解码后的文本与消费的字节数。
func scanQuoted(s string) (text string, n int, err error) {
	if len(s) == 0 || (s[0] != '"' && s[0] != '\'') {
		return "", 0, errors.New("expected a quoted string")
	}
	if s[0] == '"' && len(s) > 1 && s[1] == '`' {
		end := strings.Index(s[2:], "`\"")
		if end < 0 {
			return "", 0, errors.New("unterminated Markdown string")
		}
		inner := s[2 : 2+end]
		return markdownText(inner), 2 + end + 2, nil
	}
	q := s[0]
	end := strings.IndexByte(s[1:], q)
	if end < 0 {
		return "", 0, errors.New("unterminated quoted string")
	}
	return decodeEntities(s[1 : 1+end]), 1 + end + 1, nil
}

// markdownText 把 Markdown 字符串降级成可绘制的纯文本：
// 去掉粗体、斜体与行内代码标记。链接、列表等更复杂的语法不在支持范围内。
func markdownText(s string) string {
	s = strings.ReplaceAll(s, "`", "")
	s = strings.ReplaceAll(s, "**", "")
	s = strings.ReplaceAll(s, "*", "")
	return decodeEntities(s)
}

var namedEntities = map[string]string{
	"quot": "\"",
	"apos": "'",
	"amp":  "&",
	"lt":   "<",
	"gt":   ">",
}

// decodeEntities 解码 Mermaid 的实体码，例如 `#quot;` 与 `#40;`。
func decodeEntities(s string) string {
	if !strings.ContainsRune(s, '#') {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] != '#' {
			b.WriteByte(s[i])
			i++
			continue
		}
		semi := strings.IndexByte(s[i+1:], ';')
		if semi < 0 {
			b.WriteByte(s[i])
			i++
			continue
		}
		body := s[i+1 : i+1+semi]
		if body == "" {
			b.WriteByte(s[i])
			i++
			continue
		}
		if v, ok := namedEntities[body]; ok {
			b.WriteString(v)
			i += semi + 2
			continue
		}
		num := 0
		digits := true
		for _, r := range body {
			if r < '0' || r > '9' {
				digits = false
				break
			}
			num = num*10 + int(r-'0')
		}
		if digits && num > 0 && num <= unicode.MaxRune {
			b.WriteRune(rune(num))
			i += semi + 2
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// scanDelimitedLabel 读取 `(`...`)` 或 `[`...`]` 里的标签。
// 标签可以是普通字符串、Markdown 字符串或者不带引号的文本。
func scanDelimitedLabel(s string, open, close byte, line int) (string, int, error) {
	i := skipSpaceIndex(s[1:]) + 1
	if i < len(s) && (s[i] == '"' || s[i] == '\'') {
		text, n, err := scanQuoted(s[i:])
		if err != nil {
			return "", 0, parseErr(line, "%v", err)
		}
		i += n
		i += skipSpaceIndex(s[i:])
		if i >= len(s) || s[i] != close {
			return "", 0, parseErr(line, "expected %q to close the label", string(close))
		}
		return text, i + 1, nil
	}
	end := strings.IndexByte(s[i:], close)
	if end < 0 {
		return "", 0, parseErr(line, "expected %q to close the label", string(close))
	}
	raw := strings.TrimSpace(s[i : i+end])
	if raw == "" {
		return "", 0, parseErr(line, "empty label")
	}
	return decodeEntities(raw), i + end + 1, nil
}

// scanBraceBlock 从 `@{` 开始读取到配对的 `}`（忽略引号内的花括号）。
func scanBraceBlock(s string) (content string, n int, err error) {
	if !strings.HasPrefix(s, "@{") {
		return "", 0, errors.New("expected `@{`")
	}
	quote := byte(0)
	for i := 2; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			quote = c
		case '}':
			return s[2:i], i + 1, nil
		}
	}
	return "", 0, errors.New("unterminated metadata block")
}

// parseMetadataBlock 解析 `@{ key: value, ... }` 的内容。
func parseMetadataBlock(content string) (map[string]string, error) {
	out := map[string]string{}
	i := 0
	for {
		for i < len(content) && (content[i] == ' ' || content[i] == '\t' || content[i] == ',') {
			i++
		}
		if i >= len(content) {
			break
		}
		var key string
		if content[i] == '"' || content[i] == '\'' {
			text, n, err := scanQuoted(content[i:])
			if err != nil {
				return nil, err
			}
			key = text
			i += n
		} else {
			word, after := scanWord(content[i:])
			if word == "" {
				return nil, fmt.Errorf("expected a metadata key near %q", content[i:])
			}
			key = word
			i = len(content) - len(after)
		}
		i += skipSpaceIndex(content[i:])
		if i >= len(content) || content[i] != ':' {
			return nil, fmt.Errorf("expected `:` after metadata key %q", key)
		}
		i++
		i += skipSpaceIndex(content[i:])
		if i >= len(content) {
			return nil, fmt.Errorf("metadata key %q has no value", key)
		}
		var value string
		if content[i] == '"' || content[i] == '\'' {
			text, n, err := scanQuoted(content[i:])
			if err != nil {
				return nil, err
			}
			value = text
			i += n
		} else {
			start := i
			for i < len(content) && content[i] != ',' && content[i] != ' ' && content[i] != '\t' {
				i++
			}
			value = content[start:i]
		}
		out[strings.ToLower(key)] = value
	}
	return out, nil
}

// scanClassList 读取 `:::` 后面的逗号分隔类名列表。
func scanClassList(s string) ([]string, int, error) {
	i := skipSpaceIndex(s)
	var names []string
	for {
		word, after := scanWord(s[i:])
		if word == "" {
			return nil, 0, errors.New("class suffix needs a class name")
		}
		names = append(names, word)
		i = len(s) - len(after)
		j := i + skipSpaceIndex(s[i:])
		if j < len(s) && s[j] == ',' {
			i = j + 1 + skipSpaceIndex(s[j+1:])
			continue
		}
		i = j
		break
	}
	return names, i, nil
}

// parseEntitySuffixes 解析实体后面的 `@{...}`、`<<...>>` 与 `:::class` 后缀。
func parseEntitySuffixes(s string, decl *entityDecl, line int, allowStereotype bool) (string, error) {
	i := 0
	for {
		j := i + skipSpaceIndex(s[i:])
		switch {
		case strings.HasPrefix(s[j:], "@{"):
			content, n, err := scanBraceBlock(s[j:])
			if err != nil {
				return "", parseErr(line, "%v", err)
			}
			meta, err := parseMetadataBlock(content)
			if err != nil {
				return "", parseErr(line, "%v", err)
			}
			if decl.meta == nil {
				decl.meta = map[string]string{}
			}
			for k, v := range meta {
				decl.meta[k] = v
			}
			i = j + n
		case strings.HasPrefix(s[j:], "<<"):
			if !allowStereotype {
				return "", parseErr(line, "a stereotype is not accepted here")
			}
			end := strings.Index(s[j+2:], ">>")
			if end < 0 {
				return "", parseErr(line, "unterminated stereotype (expected `>>`)")
			}
			inner := strings.TrimSpace(s[j+2 : j+2+end])
			if inner == "" {
				return "", parseErr(line, "empty stereotype")
			}
			decl.stereotype = inner
			i = j + 2 + end + 2
		case strings.HasPrefix(s[j:], ":::"):
			classes, n, err := scanClassList(s[j+3:])
			if err != nil {
				return "", parseErr(line, "%v", err)
			}
			decl.classes = append(decl.classes, classes...)
			i = j + 3 + n
		default:
			return s[i:], nil
		}
	}
}

// parseEntityDecl 解析一条实体的声明头：id、可选标签、可选的元数据 /
// 刻板印象 / 类后缀。rest 是还没有消费的文本。
func parseEntityDecl(s string, line int) (entityDecl, string, error) {
	var decl entityDecl
	s = strings.TrimLeft(s, " \t")
	if s == "" {
		return decl, "", parseErr(line, "expected an actor or use case")
	}
	var rest string
	switch s[0] {
	case '"', '\'':
		text, n, err := scanQuoted(s)
		if err != nil {
			return decl, "", parseErr(line, "%v", err)
		}
		id, err := deriveID(text)
		if err != nil {
			return decl, "", parseErr(line, "%v", err)
		}
		decl.id = id
		decl.label = text
		decl.labelSet = true
		rest = s[n:]
	default:
		word, after := scanWord(s)
		if word == "" {
			return decl, "", parseErr(line, "expected an actor or use case identifier")
		}
		decl.id = word
		rest = after
		j := skipSpaceIndex(rest)
		if j < len(rest) && (rest[j] == '(' || rest[j] == '[') {
			open := rest[j]
			closing := byte(')')
			shape := ShapeEllipse
			if open == '[' {
				closing = ']'
				shape = ShapeRect
			}
			label, n, err := scanDelimitedLabel(rest[j:], open, closing, line)
			if err != nil {
				return decl, "", err
			}
			decl.label = label
			decl.labelSet = true
			decl.shape = shape
			decl.shapeSet = true
			rest = rest[j+n:]
		}
	}
	rest, err := parseEntitySuffixes(rest, &decl, line, true)
	if err != nil {
		return decl, "", err
	}
	return decl, rest, nil
}

// countLeading 返回 s 开头连续出现的 c 的个数。
func countLeading(s string, c byte) int {
	n := 0
	for n < len(s) && s[n] == c {
		n++
	}
	return n
}

// findDashes 返回 s 中第一个不在引号内的 `--` 的下标，找不到返回 -1。
func findDashes(s string) int {
	quote := byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			quote = c
		case '-':
			if i+1 < len(s) && s[i+1] == '-' {
				return i
			}
		}
	}
	return -1
}

// parseLabelText 解析一段完整的标签文本（带引号、Markdown 字符串或原始文本）。
func parseLabelText(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", errors.New("empty label")
	}
	if s[0] == '"' || s[0] == '\'' {
		text, n, err := scanQuoted(s)
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(s[n:]) != "" {
			return "", errors.New("unexpected text after label")
		}
		return text, nil
	}
	return decodeEntities(s), nil
}

// parseContinuation 解析标签后面的延续操作符。
func parseContinuation(s string, mode contMode) (operatorInfo, string, error) {
	var op operatorInfo
	if !strings.HasPrefix(s, "--") {
		return op, "", errors.New("not a continuation operator")
	}
	n := countLeading(s, '-')
	var next byte
	if n < len(s) {
		next = s[n]
	}
	switch next {
	case '>':
		if mode != contForwardAny {
			return op, "", errors.New("a label cannot be followed by an arrow here")
		}
		return operatorInfo{endMark: MarkerPoint, minLen: n - 1}, s[n+1:], nil
	case 'o':
		if mode != contForwardAny {
			return op, "", errors.New("a label cannot be followed by a circle here")
		}
		return operatorInfo{endMark: MarkerCircle, minLen: 1}, s[n+1:], nil
	case 'x':
		if mode != contForwardAny {
			return op, "", errors.New("a label cannot be followed by a cross here")
		}
		return operatorInfo{endMark: MarkerCross, minLen: 1}, s[n+1:], nil
	case '|', '<':
		return op, "", errors.New("unsupported continuation operator")
	}
	return operatorInfo{endMark: MarkerNone, minLen: n - 1}, s[n:], nil
}

// parseLabeledTail 尝试把 rest 解析成 `"label" <continuation>`。
// 如果 rest 不符合带标签操作符的形状，ok 为 false 且 rest 原样返回，
// 这样调用方可以把它当作目标实体继续解析。
func parseLabeledTail(rest string, mode contMode) (after string, label string, ok bool, err error) {
	idx := findDashes(rest)
	if idx < 0 {
		return rest, "", false, nil
	}
	labelPart := strings.TrimSpace(rest[:idx])
	if labelPart == "" {
		return rest, "", false, nil
	}
	text, lerr := parseLabelText(labelPart)
	if lerr != nil {
		return rest, "", false, nil
	}
	_, tail, cerr := parseContinuation(rest[idx:], mode)
	if cerr != nil {
		return rest, "", false, nil
	}
	return tail, text, true, nil
}

// parseOperator 解析关系操作符本身（不含显式边 id）。
func parseOperator(s string) (operatorInfo, string, error) {
	var op operatorInfo
	op.typ = RelAssociation
	op.minLen = 1
	s = strings.TrimLeft(s, " \t")
	switch {
	case strings.HasPrefix(s, "--|>"):
		op.typ = RelGeneralization
		op.endMark = MarkerTriangle
		return op, s[4:], nil
	case strings.HasPrefix(s, "<|--"):
		op.typ = RelGeneralization
		op.startMark = MarkerTriangle
		return op, s[4:], nil
	case strings.HasPrefix(s, "..>"):
		rest := strings.TrimLeft(s[3:], " \t")
		if !strings.HasPrefix(rest, ":") {
			return op, "", errors.New("expected `: include` or `: extend` after `..>`")
		}
		rest = strings.TrimLeft(rest[1:], " \t")
		kw, after := scanWord(rest)
		switch strings.ToLower(kw) {
		case "include":
			op.typ = RelInclude
		case "extend":
			op.typ = RelExtend
		default:
			return op, "", fmt.Errorf("expected `include` or `extend` after `..> :`, got %q", kw)
		}
		op.endMark = MarkerOpenArrow
		op.dashed = true
		return op, after, nil
	case strings.HasPrefix(s, "<--"):
		n := countLeading(s[1:], '-')
		op.startMark = MarkerPoint
		op.minLen = n - 1
		tail, label, ok, err := parseLabeledTail(s[1+n:], contMarkerless)
		if err != nil {
			return op, "", err
		}
		if ok {
			op.label = label
		}
		return op, tail, nil
	case strings.HasPrefix(s, "o--"):
		op.startMark = MarkerCircle
		tail, label, ok, err := parseLabeledTail(s[3:], contMarkerless)
		if err != nil {
			return op, "", err
		}
		if ok {
			op.label = label
		}
		return op, tail, nil
	case strings.HasPrefix(s, "x--"):
		op.startMark = MarkerCross
		tail, label, ok, err := parseLabeledTail(s[3:], contMarkerless)
		if err != nil {
			return op, "", err
		}
		if ok {
			op.label = label
		}
		return op, tail, nil
	case strings.HasPrefix(s, "--"):
		// `--`、`---`、`-->`、`--o`、`--x` 与带标签的
		// `-- "label" -->` 都归这一支：先数连字符，再看紧跟的
		// 标记字符，最后尝试把 `"label" <operator>` 当作延续。
		n := countLeading(s, '-')
		if n < len(s) {
			switch s[n] {
			case '>':
				op.endMark = MarkerPoint
				op.minLen = n - 1
				return op, s[n+1:], nil
			case 'o':
				op.endMark = MarkerCircle
				op.minLen = 1
				return op, s[n+1:], nil
			case 'x':
				op.endMark = MarkerCross
				op.minLen = 1
				return op, s[n+1:], nil
			}
		}
		op.minLen = n - 1
		cont, after, label, ok, err := parseContinuationTail(s[n:])
		if err != nil {
			return op, "", err
		}
		if ok {
			op.label = label
			op.endMark = cont.endMark
			op.minLen = cont.minLen
		}
		return op, after, nil
	default:
		return op, "", fmt.Errorf("expected a relationship operator near %q", firstToken(s))
	}
}

// parseContinuationTail 用于以 `--` 开头的无标记实线：如果后面跟着
// `"label" <operator>`，返回标签与最后的操作符结果。
func parseContinuationTail(rest string) (operatorInfo, string, string, bool, error) {
	var op operatorInfo
	idx := findDashes(rest)
	if idx < 0 {
		return op, rest, "", false, nil
	}
	labelPart := strings.TrimSpace(rest[:idx])
	if labelPart == "" {
		return op, rest, "", false, nil
	}
	text, lerr := parseLabelText(labelPart)
	if lerr != nil {
		return op, rest, "", false, nil
	}
	cont, after, cerr := parseContinuation(rest[idx:], contForwardAny)
	if cerr != nil {
		return op, rest, "", false, nil
	}
	return cont, after, text, true, nil
}

// parseRelationOperator 解析一条关系尾部的可选显式边 id、操作符与标签。
func parseRelationOperator(s string) (edgeID string, op operatorInfo, rest string, err error) {
	s = strings.TrimLeft(s, " \t")
	if s == "" {
		return "", op, "", errors.New("expected a relationship operator")
	}
	if id, after, ok := scanEdgeID(s); ok {
		edgeID = id
		s = strings.TrimLeft(after, " \t")
	}
	op, rest, err = parseOperator(s)
	if err != nil {
		return "", op, "", err
	}
	return edgeID, op, rest, nil
}

// scanEdgeID 识别贴在操作符前面的 `id@`。
func scanEdgeID(s string) (string, string, bool) {
	word, after := scanWord(s)
	if word == "" || len(after) == 0 || after[0] != '@' {
		return "", s, false
	}
	if len(after) > 1 && after[1] == '{' {
		return "", s, false
	}
	return word, after[1:], true
}

func firstToken(s string) string {
	if i := strings.IndexAny(s, " \t"); i >= 0 {
		return s[:i]
	}
	return s
}

// parseStyleMap 解析逗号分隔的 `property:value` 样式声明。
func parseStyleMap(raw string) (map[string]string, error) {
	out := map[string]string{}
	var parts []string
	var cur strings.Builder
	for i := 0; i < len(raw); i++ {
		if raw[i] == '\\' && i+1 < len(raw) && raw[i+1] == ',' {
			cur.WriteByte(',')
			i++
			continue
		}
		if raw[i] == ',' {
			parts = append(parts, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteByte(raw[i])
	}
	parts = append(parts, cur.String())
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.Contains(part, ";") {
			return nil, fmt.Errorf("invalid style declaration %q: semicolons are not allowed", part)
		}
		key, value, ok := strings.Cut(part, ":")
		if !ok {
			return nil, fmt.Errorf("invalid style declaration %q: expected property:value", part)
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		if key == "" {
			return nil, fmt.Errorf("invalid style declaration %q: empty property", part)
		}
		out[key] = value
	}
	if len(out) == 0 {
		return nil, errors.New("style declaration is empty")
	}
	return out, nil
}
