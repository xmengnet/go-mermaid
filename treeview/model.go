package treeview

import "fmt"

// ParseError 是带 1 起始源码行号的 treeView 语法错误。
type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("treeview: line %d: %s", e.Line, e.Msg)
	}
	return "treeview: " + e.Msg
}

// Node 是 treeView 的一个节点，对应上游 types.ts 的 Node。
//
// 目录（IsDir）由名字末尾的 `/` 判定，渲染时用粗体与文件夹图标表达；
// 文件用普通字重与文件图标表达。Children 按源码出现顺序保存。
type Node struct {
	Name string
	// IsDir 表示这是一个目录（源码名字以 `/` 结尾）。
	IsDir bool
	// Class 是 `:::className` 注解里的类名（可能为空）。
	Class string
	// Icon 是 `icon(...)` 注解里的图标引用；HasIcon 为 true 时有效。
	// 空字符串表示 `icon()`（抑制图标），"none" 表示显式隐藏。
	Icon    string
	HasIcon bool
	// Description 是 `## ...` 注解里的行内描述（可能为空）。
	Description string

	// Level 是源码行的缩进宽度（空格与 tab 各计 1）。
	Level int
	// Depth 是树深度：顶层节点为 0。
	Depth int

	Children []*Node
	Parent   *Node

	// X/Y/W/H 是布局后的行矩形（左上角与宽高），每次 Render 重算。
	X, Y, W, H float64
}

// CenterY 返回行矩形的垂直中心。
func (n *Node) CenterY() float64 { return n.Y + n.H/2 }

// Config 是 treeView 的可选渲染配置，零值字段回退到上游默认值。
type Config struct {
	// RowIndent 是每层缩进的额外步进（上游 rowIndent，默认 10）。
	RowIndent float64
	// PaddingX 是行内水平留白（上游 paddingX，默认 5）。
	PaddingX float64
	// PaddingY 是行内垂直留白（上游 paddingY，默认 5）。
	PaddingY float64
	// LineThickness 是连接线粗细（上游 lineThickness，默认 1）。
	LineThickness float64
	// FontSize 是标签字号（上游 labelFontSize，默认 16）。
	FontSize float64
	// HideIcons 关闭内置的文件夹/文件几何图标。上游 showIcons 默认
	// 关闭；本包默认绘制内置几何图标以表达文件夹语义，置 true 可关闭。
	HideIcons bool
}

// normalized 补齐 Config 的零值字段。
func (c Config) normalized() Config {
	if c.RowIndent <= 0 {
		c.RowIndent = 10
	}
	if c.PaddingX <= 0 {
		c.PaddingX = 5
	}
	if c.PaddingY <= 0 {
		c.PaddingY = 5
	}
	if c.LineThickness <= 0 {
		c.LineThickness = 1
	}
	if c.FontSize <= 0 {
		c.FontSize = 16
	}
	return c
}

// Diagram 是解析后的 treeView 图。
type Diagram struct {
	Title    string
	AccTitle string
	AccDescr string
	// Roots 是顶层节点（源码里缩进最小的那些行）。
	Roots []*Node
	// Root 是合成根，Children 即 Roots；它本身不绘制。
	Root   *Node
	Config Config
}
