// Package gitgraph 解析并绘制 Mermaid 的 gitGraph 图。
//
// 它是这套 DSL 的自包含实现（commit / branch / checkout / merge /
// cherry-pick，方向 LR 与 TB）加一个小型泳道渲染器：提交沿时间轴推进，
// 分支各占一条泳道，合并则用一条曲线从被合并分支连过来。输出走 render.Doc，
// 能被保守 SVG 渲染器安全解析。
package gitgraph

// Direction 是 git 图的时间轴方向。
type Direction string

const (
	LR Direction = "LR"
	TB Direction = "TB"
)

// Branch 是一条分支泳道。
type Branch struct {
	Name  string
	Lane  int
	Order int
	Head  string // 提交 id；首次提交之前为 ""
}

// Commit 是一个提交节点。
type Commit struct {
	ID      string
	Message string
	Tag     string
	Type    string // ""、"NORMAL"、"HIGHLIGHT" 或 "REVERSE"
	Branch  string
	Parents []string
	Order   int
	Lane    int
	X, Y    float64
}

// Diagram 是解析后的 git 图。
type Diagram struct {
	Title     string
	Direction Direction
	Branches  []*Branch
	ByName    map[string]*Branch
	Commits   []*Commit
	Current   string
}

// BranchByName 按名字查找分支，找不到返回 nil。
func (d *Diagram) BranchByName(name string) *Branch {
	if d == nil {
		return nil
	}
	return d.ByName[name]
}

// CommitByID 按 id 查找提交，找不到返回 nil。
func (d *Diagram) CommitByID(id string) *Commit {
	for _, c := range d.Commits {
		if c.ID == id {
			return c
		}
	}
	return nil
}
