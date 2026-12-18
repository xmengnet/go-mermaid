package sankey

import "fmt"

// 上游 mermaid 的 sankey 配置默认值
// （packages/mermaid/src/schemas/config.schema.yaml 的 SankeyDiagramConfig）。
const (
	defaultWidth       = 600.0
	defaultHeight      = 400.0
	defaultNodeWidth   = 10.0
	defaultNodePadding = 12.0
	// showValuesPadding 是上游在显示数值时额外加到 nodePadding 上的留白，
	// 给节点标签的第二行（数值）腾出空间。
	showValuesPadding = 15.0
	// labelFontSize 是上游 `.node-labels` 的 font-size。
	labelFontSize = 14.0
	// titleFontSize 是本包绘制标题时使用的字号（上游 sankey 渲染器
	// 不绘制标题，见 doc.go）。
	titleFontSize = 16.0
	// labelOffset 是标签与节点条之间的水平间距（上游的 6px）。
	labelOffset = 6.0
	// layoutIterations 是 d3-sankey 的默认迭代次数。
	layoutIterations = 6
)

// Config 承载本包实现的 mermaid SankeyDiagramConfig 子集。
// 零值表示使用 mermaid 的默认值；其余配置项未建模。
type Config struct {
	// Width 与 Height 是布局范围（像素），默认 600×400。
	Width  float64
	Height float64

	// LinkColor 取 "gradient"（默认）、"source"、"target" 或任意
	// CSS 颜色字符串。gradient 需要 linearGradient，超出本库的保守
	// SVG 子集，因此按 source 节点颜色绘制（见 doc.go）。
	LinkColor string

	// NodeAlignment 取 "justify"（默认）、"center"、"left" 或 "right"，
	// 对应 d3-sankey 的四种 nodeAlign。
	NodeAlignment string

	// HideValues 为 true 时隐藏节点数值，对应上游 showValues: false
	// （上游默认显示数值，因此这里用反向布尔量表达零值默认）。
	HideValues bool

	// Prefix 与 Suffix 包裹节点数值，例如 "$" 与 " kWh"。
	Prefix string
	Suffix string

	// NodeWidth 是节点条的宽度，默认 10。
	NodeWidth float64
	// NodePadding 是同一列相邻节点之间的垂直留白，默认 12；
	// 显示数值时渲染器会再额外加 15，与上游一致。
	NodePadding float64

	// LabelStyle 取 "legacy"（默认）或 "outlined"。legacy 按节点条的
	// 横坐标决定标签在左还是在右；outlined 按节点所在列相对中心列的
	// 位置决定，并在文字后面垫一块底色矩形（上游用 paint-order 描边，
	// 本库的保守子集不支持给 text 加 stroke）。
	LabelStyle string

	// NodeColors 把节点 ID 映射到自定义颜色；未列出的节点按出现顺序
	// 取 render.Theme.Palette。
	NodeColors map[string]string
}

// normalized 返回补齐默认值后的配置。
func (c Config) normalized() Config {
	if c.Width <= 0 {
		c.Width = defaultWidth
	}
	if c.Height <= 0 {
		c.Height = defaultHeight
	}
	if c.NodeWidth <= 0 {
		c.NodeWidth = defaultNodeWidth
	}
	if c.NodePadding <= 0 {
		c.NodePadding = defaultNodePadding
	}
	switch c.LinkColor {
	case "gradient", "source", "target":
	default:
		if c.LinkColor == "" {
			c.LinkColor = "gradient"
		}
	}
	switch c.NodeAlignment {
	case "center", "left", "right":
	default:
		c.NodeAlignment = "justify"
	}
	if c.LabelStyle != "outlined" {
		c.LabelStyle = "legacy"
	}
	return c
}

// Node 是桑基图里的一个节点（CSV 三元组里出现过的 source 或 target）。
type Node struct {
	// ID 是节点名，即 CSV 第一列或第二列去掉首尾空白后的原文。
	ID string
	// Value 是流入与流出总量中的较大者，由布局阶段填入。
	Value float64
}

// Link 是一条流量，对应 CSV 的一行 `source,target,value`。
type Link struct {
	Source *Node
	Target *Node
	Value  float64
}

// Diagram 是一张已解析的 sankey 图。
type Diagram struct {
	// Title 来自 YAML front-matter 的 title（上游 sankey 语法本身
	// 没有 title 语句）。
	Title string

	// Config 是解析时生效的配置（已补齐默认值）。
	Config Config

	// Nodes 按首次出现顺序保存，Links 按 CSV 行序保存。
	Nodes []*Node
	Links []*Link
}

// ParseError 是带 1 起始行号的 sankey 语法错误。
type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("sankey: line %d: %s", e.Line, e.Msg)
	}
	return "sankey: " + e.Msg
}
