package ishikawa

import (
	"strings"

	"github.com/xmengnet/go-mermaid/diagram"
)

// Parse 解析一份 Mermaid ishikawa 源码。
//
// 它先通过 diagram.StripFrontmatter 剥离 YAML front-matter 并把其中的
// title 存入 Diagram.Title。层级由行首空白宽度决定：第一行正文是鱼头，
// 之后第一行的缩进被当作基准（上游 baseLevel），后续行按相对缩进挂到
// 最近的更浅节点下。错误都带从 1 开始的源码行号（已加回被 front-matter
// 占用的行数），并且不会 panic。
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

	p := &parser{d: &Diagram{Title: title}}
	if err := p.run(body, offset); err != nil {
		return nil, err
	}
	if p.d.Title == "" && p.d.Root != nil {
		// 上游把鱼头文字同时设为图表标题。
		p.d.Title = p.d.Root.Text
	}
	return p.d, nil
}

type stackEntry struct {
	level int
	node  *Node
}

type parser struct {
	d *Diagram
	// stack 是当前从根到最近节点的路径（上游 IshikawaDB.stack）。
	stack []stackEntry
	// baseLevel 是首个原因行的缩进，nil 表示还没遇到原因行。
	baseLevel *int
}

func (p *parser) run(src string, offset int) error {
	lines := strings.Split(src, "\n")
	header := false
	for i, raw := range lines {
		lineNo := i + 1 + offset
		line := stripComment(raw)
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if !header {
			rest, ok := headerKeyword(trimmed)
			if !ok {
				return &ParseError{lineNo, "expected ishikawa header"}
			}
			header = true
			// 头部同一行还可以直接跟第一个节点（上游 `ISHIKAWA document`）。
			if rest != "" {
				level := len(rest) - len(strings.TrimLeft(rest, " \t"))
				p.addNode(level, strings.TrimSpace(rest))
			}
			continue
		}
		level := len(line) - len(strings.TrimLeft(line, " \t"))
		p.addNode(level, trimmed)
	}
	if !header {
		return &ParseError{0, "expected ishikawa header"}
	}
	return nil
}

// addNode 按上游 IshikawaDB.addNode 的规则把一行挂到树上。
func (p *parser) addNode(rawLevel int, text string) {
	if p.d.Root == nil {
		p.d.Root = &Node{Text: text}
		p.stack = []stackEntry{{level: 0, node: p.d.Root}}
		return
	}
	if p.baseLevel == nil {
		lv := rawLevel
		p.baseLevel = &lv
	}
	level := rawLevel - *p.baseLevel + 1
	if level <= 0 {
		level = 1
	}
	for len(p.stack) > 1 && p.stack[len(p.stack)-1].level >= level {
		p.stack = p.stack[:len(p.stack)-1]
	}
	parent := p.stack[len(p.stack)-1].node
	n := &Node{Text: text}
	parent.Children = append(parent.Children, n)
	p.stack = append(p.stack, stackEntry{level: level, node: n})
}

// headerKeyword 识别 `ishikawa` / `ishikawa-beta` 头部，返回其后的剩余文本。
func headerKeyword(s string) (rest string, ok bool) {
	for _, kw := range []string{"ishikawa-beta", "ishikawa"} {
		if len(s) < len(kw) || !strings.EqualFold(s[:len(kw)], kw) {
			continue
		}
		if len(s) == len(kw) {
			return "", true
		}
		if s[len(kw)] != ' ' && s[len(kw)] != '\t' {
			continue
		}
		return s[len(kw):], true
	}
	return "", false
}

// stripComment 去掉 `%%` 行注释与 `%%{...}%%` 指令。
func stripComment(line string) string {
	var b strings.Builder
	i := 0
	for i < len(line) {
		k := strings.Index(line[i:], "%%")
		if k < 0 {
			b.WriteString(line[i:])
			return b.String()
		}
		k += i
		b.WriteString(line[i:k])
		if k+2 < len(line) && line[k+2] == '{' {
			end := strings.Index(line[k+3:], "}%%")
			if end < 0 {
				return b.String()
			}
			i = k + 3 + end + 3
			continue
		}
		return b.String()
	}
	return b.String()
}
