package swimlanes

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/xmengnet/go-mermaid/diagram"
	"github.com/xmengnet/go-mermaid/flow"
)

// ParseError 是带 1 起始源码行号的 swimlane-beta 语法错误。
type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("swimlanes: line %d: %s", e.Line, e.Msg)
	}
	return "swimlanes: " + e.Msg
}

// Parse 解析一份 Mermaid swimlane-beta 源码。
//
// swimlane-beta 是 flowchart 的「布局变体」：上游 swimlanesDiagram.ts 直接
// 复用 flowchart 的解析器与 DB，只把布局引擎换成 swimlane。因此本包先把
// `swimlane-beta [方向]` 头改写成等价的 `flowchart [方向]`，再交给 flow.Parse，
// 行号因此与作者看到的源码一一对应。
//
// 解析完成后按上游 lanes.ts 的规则划分泳道：顶层 subgraph 是泳道，
// 嵌套 subgraph 是泳道里的普通盒子，不属于任何 subgraph 的节点进入
// 一条合成泳道。
func Parse(src string) (*Diagram, error) {
	src = strings.TrimPrefix(src, "\uFEFF")
	src = strings.ReplaceAll(src, "\r\n", "\n")

	body, title := diagram.StripFrontmatter(src)
	offset := 0
	if body != src {
		offset = strings.Count(src, "\n") - strings.Count(body, "\n")
		if offset < 0 {
			offset = 0
		}
	}

	lines := strings.Split(body, "\n")
	idx := firstContentLine(lines)
	if idx < 0 {
		return nil, &ParseError{Line: offset + 1, Msg: "缺少 swimlane-beta 头"}
	}
	dir, ok := splitHeader(lines[idx])
	if !ok {
		return nil, &ParseError{
			Line: offset + idx + 1,
			Msg:  "首行必须是 swimlane-beta（可带方向 TD/TB/LR/RL/BT）",
		}
	}
	if dir != "" && !validDirection(dir) {
		return nil, &ParseError{
			Line: offset + idx + 1,
			Msg:  fmt.Sprintf("无效的方向 %q", dir),
		}
	}

	// 只把关键字换成 flowchart，保留缩进与同一行后续语句，
	// 行数不变，错误行号因此保持对齐。
	line := lines[idx]
	if pos := strings.Index(strings.ToLower(line), "swimlane-beta"); pos >= 0 {
		lines[idx] = line[:pos] + "flowchart" + line[pos+len("swimlane-beta"):]
	}

	fd, err := flow.Parse(strings.Join(lines, "\n"))
	if err != nil {
		return nil, wrapFlowError(err, offset)
	}

	d := &Diagram{
		Title:     title,
		Direction: fd.Direction,
		Nodes:     fd.Nodes,
		Edges:     fd.Edges,
		Classes:   fd.Classes,
		subByID:   make(map[string]*diagram.Subgraph, len(fd.Subgraphs)),
	}
	if d.Title == "" {
		d.Title = fd.Title
	}
	for _, sg := range fd.Subgraphs {
		d.subByID[sg.ID] = sg
	}
	d.buildLanes(fd.Subgraphs, body)
	return d, nil
}

// wrapFlowError 把 flow 的解析错误换算回原始源码行号。
func wrapFlowError(err error, offset int) error {
	var pe *flow.ParseError
	if errors.As(err, &pe) {
		return &ParseError{Line: pe.Line + offset, Msg: pe.Msg}
	}
	return err
}

// firstContentLine 返回第一条既不是空行、也不是注释或指令的行下标。
func firstContentLine(lines []string) int {
	inDirective := false
	for i, line := range lines {
		trim := strings.TrimSpace(line)
		if inDirective {
			if strings.Contains(trim, "}%%") {
				inDirective = false
			}
			continue
		}
		if trim == "" {
			continue
		}
		if strings.HasPrefix(trim, "%%{") {
			if !strings.Contains(trim, "}%%") {
				inDirective = true
			}
			continue
		}
		if strings.HasPrefix(trim, "%%") {
			continue
		}
		return i
	}
	return -1
}

// splitHeader 判断一行是否是 swimlane-beta 头，并取出可选的方向。
func splitHeader(line string) (dir string, ok bool) {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return "", false
	}
	// 同一行可能还有后续语句（`swimlane-beta TD; A --> B`），
	// 所以关键字与方向都要去掉尾随的分号/逗号。
	if !strings.EqualFold(strings.TrimRight(fields[0], ";,"), "swimlane-beta") {
		return "", false
	}
	if len(fields) > 1 {
		return strings.TrimRight(fields[1], ";,"), true
	}
	return "", true
}

func validDirection(s string) bool {
	switch strings.ToUpper(s) {
	case "TD", "TB", "LR", "RL", "BT":
		return true
	}
	return false
}

// buildLanes 按上游 lanes.ts 的规则划分泳道。
func (d *Diagram) buildLanes(subs []*diagram.Subgraph, body string) {
	// 顶层 subgraph 是泳道，嵌套 subgraph 是普通盒子。
	for _, sg := range subs {
		if sg.Parent == "" {
			d.Lanes = append(d.Lanes, &Lane{
				ID:         sg.ID,
				Label:      sg.Label,
				ColorIndex: len(d.Lanes),
			})
			continue
		}
		d.Groups = append(d.Groups, sg)
	}

	var loose []*diagram.Node
	for _, n := range d.Nodes {
		if l := d.laneOfNode(n); l != nil {
			l.NodeIDs = append(l.NodeIDs, n.ID)
			continue
		}
		loose = append(loose, n)
	}

	// 不属于任何 subgraph 的节点进入一条合成泳道（上游 DEFAULT_SWIMLANE_ID）。
	if len(loose) > 0 {
		l := &Lane{ID: defaultLaneID, ColorIndex: len(d.Lanes)}
		for _, n := range loose {
			l.NodeIDs = append(l.NodeIDs, n.ID)
		}
		d.Lanes = append(d.Lanes, l)
		d.DefaultLaneID = defaultLaneID
	}

	d.dropLanesEmptiedBySharedNodes(body)
}

// dropLanesEmptiedBySharedNodes 删除「因节点同时出现在多条泳道而被清空」的泳道。
//
// 上游 helpers.ts 的 dropLanesEmptiedBySharedNodes 依据 flowchart DB 记录的
// droppedSubGraphMembers 做这件事：节点留在第一条声明它的泳道里，被它腾空的
// 泳道随之删除；作者显式声明为空的泳道则保留。flow 解析器同样「先到先得」，
// 但不记录节点曾在哪些 subgraph 里出现过，所以这里回扫一遍源码补齐该信息。
func (d *Diagram) dropLanesEmptiedBySharedNodes(body string) {
	nodeIDs := make(map[string]bool, len(d.Nodes))
	for _, n := range d.Nodes {
		nodeIDs[n.ID] = true
	}
	blocks := scanLaneMentions(body, nodeIDs)

	// 只与源码里声明的泳道对齐（合成泳道不在源码中）。
	declared := make([]*Lane, 0, len(d.Lanes))
	for _, l := range d.Lanes {
		if l.ID == defaultLaneID {
			continue
		}
		declared = append(declared, l)
	}
	if len(blocks) != len(declared) {
		// 源码块与解析结果对不上（例如重复 subgraph id 被合并），
		// 保守起见不做删除。
		return
	}

	drop := make(map[string]bool, len(declared))
	for i, l := range declared {
		if len(l.NodeIDs) > 0 {
			continue
		}
		for id := range blocks[i] {
			n := d.NodeByID(id)
			if n == nil {
				continue
			}
			if other := d.laneOfNode(n); other != nil && other.ID != l.ID {
				drop[l.ID] = true
				break
			}
		}
	}
	if len(drop) == 0 {
		return
	}

	kept := d.Lanes[:0]
	for _, l := range d.Lanes {
		if drop[l.ID] {
			continue
		}
		l.ColorIndex = len(kept)
		kept = append(kept, l)
	}
	d.Lanes = kept
}

// scanLaneMentions 回扫源码，返回每个顶层 subgraph 块里出现过的节点 ID。
//
// 它只做「够用」的识别：跳过注释与 subgraph 头行，去掉引号串与形状括号里的
// 标签文字，再把剩下的标识符与已知节点 ID 求交。这样 `a["step one"]` 只算
// 提到 a，而 `A --> B` 同时算提到 A 与 B。
func scanLaneMentions(body string, nodeIDs map[string]bool) []map[string]bool {
	var blocks []map[string]bool
	depth := 0
	var cur map[string]bool
	for _, line := range strings.Split(body, "\n") {
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "%%") {
			continue
		}
		lower := strings.ToLower(trim)
		if strings.HasPrefix(lower, "subgraph") {
			depth++
			if depth == 1 {
				cur = make(map[string]bool, 4)
				blocks = append(blocks, cur)
			}
			continue
		}
		if lower == "end" || strings.HasPrefix(lower, "end;") {
			if depth > 0 {
				depth--
			}
			if depth == 0 {
				cur = nil
			}
			continue
		}
		if depth != 1 || cur == nil {
			continue
		}
		for _, id := range identifiers(trim) {
			if nodeIDs[id] {
				cur[id] = true
			}
		}
	}
	return blocks
}

var identRe = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_.-]*`)

// identifiers 去掉引号串与形状括号里的标签文字，返回剩下的标识符。
func identifiers(line string) []string {
	var b strings.Builder
	inQuote := false
	depth := 0
	for _, r := range line {
		switch {
		case inQuote:
			if r == '"' {
				inQuote = false
			}
		case r == '"':
			inQuote = true
		case r == '[' || r == '(' || r == '{':
			depth++
		case r == ']' || r == ')' || r == '}':
			if depth > 0 {
				depth--
			}
		case depth > 0:
			// 标签文字，丢弃。
		default:
			b.WriteRune(r)
		}
	}
	return identRe.FindAllString(b.String(), -1)
}
