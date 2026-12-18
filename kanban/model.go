package kanban

// Meta 是节点上的元数据，对应 kanbanDb.ts 里 `@{ ... }` 能识别的字段。
type Meta struct {
	// Assigned 是 `assigned:` 字段（负责人）。
	Assigned string
	// Ticket 是 `ticket:` 字段（外部工单号）。
	Ticket string
	// Priority 是 `priority:` 字段（Very High/High/Medium/Low/Very Low）。
	Priority string
	// Icon 是 `icon:` 字段或 `::icon(...)` 装饰。
	Icon string
	// Descr 是 `descr:` 字段。上游解析后并不渲染它，这里保留在模型里。
	Descr string
	// Shape 是 `shape:` 字段；只有 `kanbanItem` 会被上游采纳。
	Shape string
	// Classes 是 `:::class1 class2` 装饰给出的样式类。
	Classes string
}

// Card 是一张卡片（对应 kanbanDb.ts 里 parentId 指向某一列的节点）。
type Card struct {
	ID    string
	Label string
	Meta
}

// Column 是看板的一列（对应 kanbanDb.ts 的 section）。
type Column struct {
	ID    string
	Label string
	Meta
	Cards []*Card
}

// Diagram 是一张已解析的看板图。
type Diagram struct {
	// Title 来自 YAML front-matter 的 title。
	Title string
	// Columns 按源码顺序排列。
	Columns []*Column
}

// CardCount 返回所有列里的卡片总数。
func (d *Diagram) CardCount() int {
	if d == nil {
		return 0
	}
	n := 0
	for _, c := range d.Columns {
		n += len(c.Cards)
	}
	return n
}
