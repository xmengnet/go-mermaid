package ishikawa

import "fmt"

// ParseError 是带 1 起始源码行号的 ishikawa 语法错误。
type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("ishikawa: line %d: %s", e.Line, e.Msg)
	}
	return "ishikawa: " + e.Msg
}

// Node 是鱼骨图上的一个节点，对应上游 IshikawaNode。
//
// 根节点（Diagram.Root）是「结果 / 问题」，它的 Children 是顶层原因，
// 再往下是子原因。层级完全由源码行首缩进决定。
type Node struct {
	Text     string
	Children []*Node
}

// Diagram 是解析后的 ishikawa 图。
type Diagram struct {
	// Title 来自 front-matter；没有 front-matter title 时回退到鱼头文字
	// （上游 addNode 对根节点调用 setDiagramTitle）。
	Title    string
	AccTitle string
	AccDescr string

	// Root 是鱼头节点；源码没有任何正文时为 nil。
	Root *Node
}

// Causes 返回顶层原因（鱼头的一级子节点）。
func (d *Diagram) Causes() []*Node {
	if d == nil || d.Root == nil {
		return nil
	}
	return d.Root.Children
}
