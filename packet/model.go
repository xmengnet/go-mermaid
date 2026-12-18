package packet

import "fmt"

// 上游 mermaid 的 packet 配置默认值
// （packages/mermaid/src/schemas/config.schema.yaml 的 PacketDiagramConfig）。
const (
	defaultRowHeight  = 32.0
	defaultBitWidth   = 32.0
	defaultBitsPerRow = 32
	defaultPaddingX   = 5.0
	defaultPaddingY   = 5.0
)

// Config 承载本包实现的 mermaid PacketDiagramConfig 子集。
// 零值表示使用 mermaid 的默认值；其余配置项未建模。
type Config struct {
	// RowHeight 是每行的高度（像素），默认 32。
	RowHeight float64
	// BitWidth 是每个比特占用的列宽（像素），默认 32。
	BitWidth float64
	// BitsPerRow 是每行显示的比特数，默认 32。它同时决定解析阶段
	// 如何把跨行字段切成多块，因此应在 Parse 前设置到返回的
	// Diagram.Config 上，解析后修改不会再重新拆行。
	BitsPerRow int
	// HideBits 为 true 时隐藏位号，对应上游 showBits: false
	// （上游默认显示位号，因此这里用反向布尔量表达零值默认）。
	HideBits bool
	// BitOrder 取 "ascending"（默认）或 "descending"。
	// descending 会把每一行镜像，让高位在左、低位在右。
	BitOrder string
	// PaddingX 是同一行相邻字段块之间的水平留白，默认 5。
	PaddingX float64
	// PaddingY 是相邻行之间的垂直留白，默认 5；显示位号时
	// 渲染器会再额外加 10，与上游 PacketDB.getConfig 一致。
	PaddingY float64
}

// normalized 返回补齐默认值后的配置。
func (c Config) normalized() Config {
	if c.RowHeight <= 0 {
		c.RowHeight = defaultRowHeight
	}
	if c.BitWidth <= 0 {
		c.BitWidth = defaultBitWidth
	}
	if c.BitsPerRow <= 0 {
		c.BitsPerRow = defaultBitsPerRow
	}
	if c.PaddingX <= 0 {
		c.PaddingX = defaultPaddingX
	}
	if c.PaddingY < 0 {
		c.PaddingY = defaultPaddingY
	}
	if c.BitOrder != "descending" {
		c.BitOrder = "ascending"
	}
	return c
}

// Block 是一个字段块在某一行的片段。跨行字段会在相邻行各生成一块。
type Block struct {
	// Start 与 End 是该片段覆盖的起始位与结束位（含端点）。
	Start int
	End   int
	// Bits 与上游 populate 写入的值保持一致：未拆行的字段等于
	// end-start+1；拆行后上游把第一块写成 rowEnd-start、第二块写成
	// end-rowStart（与占用比特数差一），本包原样保留。
	Bits int
	// Label 是字段标签。
	Label string
}

// Word 是一行字段块，按列的先后顺序保存。
type Word []Block

// Diagram 是一张已解析的 packet 图。
type Diagram struct {
	Title    string
	AccTitle string
	AccDescr string

	// Config 是解析时生效的配置（已补齐默认值）。
	Config Config

	// Words 按行保存字段块；空报文只有头部时为空。
	Words []Word
}

// ParseError 是带 1 起始行号的 packet 语法错误。
type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("packet: line %d: %s", e.Line, e.Msg)
	}
	return "packet: " + e.Msg
}
