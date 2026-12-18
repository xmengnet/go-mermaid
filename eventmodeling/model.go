package eventmodeling

// EntityType 是事件建模节点的规范化类型。上游语法用别名书写
// （`rmo`/`readmodel`、`cmd`/`command`、`evt`/`event`、`pcr`/`processor`），
// 这里统一成规范名。
type EntityType string

const (
	EntityUI        EntityType = "ui"
	EntityProcessor EntityType = "processor"
	EntityReadModel EntityType = "readmodel"
	EntityCommand   EntityType = "command"
	EntityEvent     EntityType = "event"
)

// Frame 是一个时间框（`tf`）或重置框（`rf`）。
type Frame struct {
	// Name 是 1~3 位数字的框 ID（`EM_FID`）。
	Name string
	// Reset 表示这是 `rf`（重置框）而不是 `tf`（时间框）。
	Reset bool
	// Type 是规范化后的节点类型。
	Type EntityType
	// RawType 是源码里书写的原始类型关键字。
	RawType string
	// Entity 是限定名（可能带 `命名空间.` 前缀）。
	Entity string
	// Namespace 是限定名里点号前的部分，没有则为空。
	Namespace string
	// EntityName 是限定名里点号后的部分（没有命名空间时等于 Entity）。
	EntityName string
	// Sources 是 `->> NN` 给出的源框 ID 列表。
	Sources []string
	// DataRef 是 `[[Name]]` 引用的数据实体名。
	DataRef string
	// DataType 是反引号包裹的数据类型（`json`、`text` 等），可为空。
	DataType string
	// DataInline 是行内数据（`{...}`、`"..."` 或 `'...'`），可为空。
	DataInline string
	// Line 是源码行号（1 起始）。
	Line int
}

// DataEntity 是 `data Name { ... }` 声明的数据块。
type DataEntity struct {
	Name     string
	DataType string
	Value    string
	Line     int
}

// Note 是 `note NN { ... }` 声明的便签，挂在某个框上。
type Note struct {
	SourceFrame string
	DataType    string
	Value       string
	Line        int
}

// Gwt 是 `gwt NN given ... when ... then ...` 声明的行为规格。
// 本包只保留原文，不参与布局。
type Gwt struct {
	SourceFrame string
	Raw         string
	Line        int
}

// Diagram 是解析后的事件建模图。
type Diagram struct {
	Title    string
	AccTitle string
	AccDescr string

	Frames   []*Frame
	Data     []*DataEntity
	Notes    []*Note
	Gwts     []*Gwt
	Entities []string

	// ByFrame 按框 ID 索引，ByData 按数据实体名索引。
	ByFrame map[string]*Frame
	ByData  map[string]*DataEntity
}

// FrameByID 按 ID 查找框，找不到返回 nil。
func (d *Diagram) FrameByID(id string) *Frame {
	if d == nil {
		return nil
	}
	return d.ByFrame[id]
}

// DataByName 按名字查找数据实体，找不到返回 nil。
func (d *Diagram) DataByName(name string) *DataEntity {
	if d == nil {
		return nil
	}
	return d.ByData[name]
}
