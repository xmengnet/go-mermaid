package journey

import "sort"

// Task 是用户旅程里的一步，对应上游 journeyDb.addTask 产出的 rawTask。
type Task struct {
	// Name 是任务名（`Task: score: actors` 里冒号之前的部分）。
	Name string
	// Score 是满意度分值，取值 0..5（上游文档写 1..5，解析器本身不校验）。
	Score float64
	// Actors 是参与该任务的角色名，按声明顺序保存，已去掉空项。
	Actors []string
	// Section 是所属 section 的名字；在第一个 section 声明之前为空字符串。
	Section string
	// SectionIndex 是所属 section 在 Diagram.Sections 中的下标；
	// 在第一个 section 声明之前为 -1。
	SectionIndex int
}

// Config 承载本包实现的 mermaid JourneyDiagramConfig 子集。
// 零值表示使用 mermaid 的默认行为；其余配置项未建模。
type Config struct {
	// Padding 是图表四周的留白（像素）。0 表示使用默认的 40。
	Padding float64
}

// Diagram 是一张解析后的 journey 图。
type Diagram struct {
	Title    string
	AccTitle string
	AccDescr string

	// Sections 按声明顺序保存 section 名；重复声明会保留两次，
	// 与上游 journeyDb.addSection 一致。
	Sections []string
	// Tasks 按声明顺序保存任务。
	Tasks []*Task

	Config Config
}

// Actors 返回图中出现过的全部角色名，去重后按字典序排列，
// 与上游 journeyDb.getActors（updateActors 的 Set + sort）一致。
func (d *Diagram) Actors() []string {
	seen := map[string]bool{}
	var out []string
	for _, t := range d.Tasks {
		for _, a := range t.Actors {
			if a == "" || seen[a] {
				continue
			}
			seen[a] = true
			out = append(out, a)
		}
	}
	sort.Strings(out)
	return out
}
