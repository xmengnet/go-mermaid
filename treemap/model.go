package treemap

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// ParseError 是带 1 起始源码行号的 treemap 语法错误。
type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("treemap: line %d: %s", e.Line, e.Msg)
	}
	return "treemap: " + e.Msg
}

// Node 是 treemap 的一个节点，对应上游 TreemapNode。
//
// Section 节点（源码里只有引号名字、没有数值）可以有子节点；Leaf 节点
// （带 `: value` 或 `, value` 的节点）不会成为父节点，与上游
// buildHierarchy 一致。合成根（Name 为空）不在源码中出现，它的 Children
// 是全部顶层节点。
type Node struct {
	Name     string
	Class    string
	IsLeaf   bool
	Value    float64
	HasValue bool

	Children []*Node
	Parent   *Node

	// Depth 是树深度：合成根为 0，源码顶层节点为 1。
	Depth int
	// Level 是源码行的缩进宽度（空格与 tab 各计 1），保留下来供调试。
	Level int
	// ValueSum 是子树数值之和（上游 d3 hierarchy.sum 的口径）。
	ValueSum float64

	// X0/Y0/X1/Y1 是布局后的矩形（左上角与右下角），每次 Render 重算。
	X0, Y0, X1, Y1 float64
}

// Width 返回布局后矩形的宽度。
func (n *Node) Width() float64 { return n.X1 - n.X0 }

// Height 返回布局后矩形的高度。
func (n *Node) Height() float64 { return n.Y1 - n.Y0 }

// IsBranch 报告节点是否是会绘制段标题的 section（有子节点）。
func (n *Node) IsBranch() bool { return len(n.Children) > 0 }

// ClassDef 是一条 classDef 样式声明。
type ClassDef struct {
	Name        string
	Fill        string
	Stroke      string
	Color       string
	StrokeWidth float64
	HasStrokeW  bool
	// Styles 保留全部声明（包括本包不解释的属性）。
	Styles map[string]string
}

// Config 是 treemap 的可选渲染配置，零值字段回退到上游默认值。
type Config struct {
	// Width/Height 是树图区域的宽高（上游 nodeWidth*10 / nodeHeight*10，
	// 默认 960 x 500）。
	Width  float64
	Height float64
	// Padding 是节点之间的内部留白（上游 padding，默认 10）。
	Padding float64
	// HideValues 对应上游 showValues 的取反（上游默认显示数值）。
	HideValues bool
	// ValueFormat 是数值格式（上游 valueFormat，默认 ","）。
	ValueFormat string
}

// normalized 补齐 Config 的零值字段。
func (c Config) normalized() Config {
	if c.Width <= 0 {
		c.Width = 960
	}
	if c.Height <= 0 {
		c.Height = 500
	}
	if c.Padding <= 0 {
		c.Padding = 10
	}
	if c.ValueFormat == "" {
		c.ValueFormat = ","
	}
	return c
}

// Diagram 是解析后的 treemap 图。
type Diagram struct {
	Title    string
	AccTitle string
	AccDescr string
	Roots    []*Node
	Root     *Node
	Classes  map[string]*ClassDef
	Config   Config
}

// ClassByName 按名字查找 classDef，找不到返回 nil。
func (d *Diagram) ClassByName(name string) *ClassDef {
	if d == nil || d.Classes == nil {
		return nil
	}
	return d.Classes[name]
}

// parseNumber 把上游 NUMBER2（允许逗号、下划线、前导/尾随小数点）转成数值。
func parseNumber(s string) (float64, error) {
	if s == "" {
		return 0, fmt.Errorf("empty number")
	}
	clean := strings.ReplaceAll(s, ",", "")
	clean = strings.ReplaceAll(clean, "_", "")
	if clean == "" || clean == "." {
		return 0, fmt.Errorf("invalid number %q", s)
	}
	if clean[0] == '.' {
		clean = "0" + clean
	}
	if clean[len(clean)-1] == '.' {
		clean += "0"
	}
	v, ok := parseFloat64(clean)
	if !ok || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("invalid number %q", s)
	}
	return v, nil
}

// parseFloat64 是 strconv.ParseFloat 的薄封装，把错误折叠成 ok 布尔值。
func parseFloat64(s string) (float64, bool) {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}
