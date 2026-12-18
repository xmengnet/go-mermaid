package venn

import (
	"fmt"
	"sort"
	"strings"
)

// ParseError 是带 1 起始源码行号的 venn 语法错误。
type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("venn: line %d: %s", e.Line, e.Msg)
	}
	return "venn: " + e.Msg
}

// Subset 是源码里的一条 set / union 语句，对应上游 VennData。
type Subset struct {
	// Sets 是参与该区域的集合标识符，已按字典序排序（上游 vennDB 的 sort）。
	Sets []string
	// Size 是区域面积权重；未显式给出时按上游口径 10/len(Sets)^2 推导。
	Size float64
	// Label 是方括号标签；HasLabel 区分「没有标签」与「空标签」。
	Label    string
	HasLabel bool
}

// Key 返回该区域的稳定键：排序后的集合名以 "|" 连接。
func (s Subset) Key() string { return joinKey(s.Sets) }

// TextNode 是源码里的一条 text 语句，对应上游 VennTextData。
type TextNode struct {
	// Sets 是该文字节点所属区域的集合组合（已排序）。
	Sets []string
	// ID 是文字内容（上游的 id 字段）。
	ID string
	// Label 是方括号标签；HasLabel 区分「没有标签」与「空标签」。
	Label    string
	HasLabel bool
}

// Key 返回该文字节点所属区域的稳定键。
func (t TextNode) Key() string { return joinKey(t.Sets) }

// StyleEntry 是一条 style 语句，对应上游 VennStyleData。
type StyleEntry struct {
	// Targets 是样式作用的集合组合（已排序）。
	Targets []string
	// Styles 是属性到取值的映射，例如 fill / color / stroke。
	Styles map[string]string
}

// Config 是 venn 的可选渲染配置，零值字段回退到上游默认值。
type Config struct {
	// Width/Height 是画布尺寸（上游 venn.width / venn.height，默认 800 x 450）。
	Width  float64
	Height float64
	// Padding 是画布四周留白（上游 venn.padding，默认 8）。
	Padding float64
}

// normalized 补齐 Config 的零值字段。
func (c Config) normalized() Config {
	if c.Width <= 0 {
		c.Width = 800
	}
	if c.Height <= 0 {
		c.Height = 450
	}
	if c.Padding <= 0 {
		c.Padding = 8
	}
	return c
}

// Diagram 是解析后的 venn 图。
type Diagram struct {
	Title    string
	AccTitle string
	AccDescr string

	// Subsets 按源码顺序保存全部 set / union 区域。
	Subsets []Subset
	// Texts 按源码顺序保存全部 text 节点。
	Texts []TextNode
	// Styles 按源码顺序保存全部 style 语句。
	Styles []StyleEntry

	Config Config
}

// Sets 按首次出现顺序返回全部单元素集合（也就是要画的圆）。
func (d *Diagram) Sets() []string {
	if d == nil {
		return nil
	}
	seen := make(map[string]bool, len(d.Subsets))
	var out []string
	for _, s := range d.Subsets {
		if len(s.Sets) != 1 {
			continue
		}
		name := s.Sets[0]
		if seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out
}

// StyleFor 返回作用于给定集合组合的合并样式：后出现的语句覆盖先出现的。
func (d *Diagram) StyleFor(sets []string) map[string]string {
	if d == nil || len(d.Styles) == 0 {
		return nil
	}
	key := joinKey(sets)
	var out map[string]string
	for _, e := range d.Styles {
		if joinKey(e.Targets) != key {
			continue
		}
		if out == nil {
			out = make(map[string]string, len(e.Styles))
		}
		for k, v := range e.Styles {
			out[k] = v
		}
	}
	return out
}

// joinKey 把集合名排序后以 "|" 连接，作为区域查找键。
func joinKey(sets []string) string {
	cp := append([]string(nil), sets...)
	sort.Strings(cp)
	return strings.Join(cp, "|")
}
