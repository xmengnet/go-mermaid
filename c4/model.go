package c4

import "strings"

// 元素类型（上游 `typeC4Shape`），与 c4Db 里
// addPersonOrSystem / addContainer / addComponent 的取值一一对应。
const (
	KindPerson                 = "person"
	KindExternalPerson         = "external_person"
	KindSystem                 = "system"
	KindSystemDB               = "system_db"
	KindSystemQueue            = "system_queue"
	KindExternalSystem         = "external_system"
	KindExternalSystemDB       = "external_system_db"
	KindExternalSystemQueue    = "external_system_queue"
	KindContainer              = "container"
	KindContainerDB            = "container_db"
	KindContainerQueue         = "container_queue"
	KindExternalContainer      = "external_container"
	KindExternalContainerDB    = "external_container_db"
	KindExternalContainerQueue = "external_container_queue"
	KindComponent              = "component"
	KindComponentDB            = "component_db"
	KindComponentQueue         = "component_queue"
	KindExternalComponent      = "external_component"
	KindExternalComponentDB    = "external_component_db"
	KindExternalComponentQueue = "external_component_queue"
)

// 边界的默认 type 文本（上游 boundary.type.text）。
const (
	BoundaryTypeSystem     = "system"     // Boundary
	BoundaryTypeEnterprise = "ENTERPRISE" // Enterprise_Boundary
	BoundaryTypeSystemBnd  = "SYSTEM"     // System_Boundary
	BoundaryTypeContainer  = "CONTAINER"  // Container_Boundary
	BoundaryTypeNode       = "node"       // Deployment_Node / Node / Node_L / Node_R
)

// 关系类型（上游 addRel 的 type 参数）。
const (
	RelKind      = "rel"
	BiRelKind    = "birel"
	RelUpKind    = "rel_u"
	RelDownKind  = "rel_d"
	RelLeftKind  = "rel_l"
	RelRightKind = "rel_r"
	RelBackKind  = "rel_b"
)

// LayoutConfig 是 UpdateLayoutConfig 可设置的两个网格行数。
type LayoutConfig struct {
	// ShapeInRow 是每行最多排放多少个直属元素（上游 c4ShapeInRow，默认 4）。
	ShapeInRow int
	// BoundaryInRow 是每行最多排放多少个子边界（上游 c4BoundaryInRow，默认 2）。
	BoundaryInRow int
}

// Diagram 是一张解析后的 C4 图。元素、边界与关系保持声明顺序。
type Diagram struct {
	// Kind 是图头关键字：C4Context / C4Container / C4Component / C4Dynamic /
	// C4Deployment；只有 `direction` 的文档（对应 jison 的 `start : direction`）为空。
	Kind  string
	Title string
	// AccTitle 是 `accTitle:` 的取值；按上游语义它同时写入 Title。
	AccTitle string
	// AccDescr 是 `accDescr:` / `accDescr { }` / `accDescription` 的取值。
	AccDescr string
	// Direction 来自 `direction XX` 语句，默认 TB。
	Direction string

	Elements   []*Element
	Boundaries []*Boundary
	Rels       []*Rel
	Config     LayoutConfig
}

// Element 是一个 C4 元素（人、系统、容器或组件）。
type Element struct {
	// Kind 是元素类型，取值见 Kind* 常量。
	Kind  string
	Alias string
	// Label 是显示名，Techn 是技术栈，Descr 是描述，三者都可能为空。
	Label string
	Techn string
	Descr string
	// Sprite / Tags / Link 只解析不绘制（上游也只在支持 sprite 的渲染器里使用）。
	Sprite string
	Tags   string
	Link   string
	// Parent 是所属边的 alias；根级元素为空字符串。
	Parent string

	// 以下字段由 UpdateElementStyle 或具名属性设置。
	Shape        string
	BgColor      string
	FontColor    string
	BorderColor  string
	Shadowing    string
	LegendText   string
	LegendSprite string

	// Named 保存未映射到上面字段的具名属性（`$key="value"`）。
	Named map[string]string
}

// Boundary 是一个 C4 边界（Enterprise/System/Boundary/Container 或部署节点）。
type Boundary struct {
	// Kind 是声明用的关键字：Boundary / Enterprise_Boundary / System_Boundary /
	// Container_Boundary / Deployment_Node / Node / Node_L / Node_R。
	Kind  string
	Alias string
	Label string
	// Type 是边界类型文本（画成 `[Type]`），默认值见 BoundaryType* 常量。
	Type  string
	Descr string
	// Sprite / Tags / Link 只解析不绘制。
	Sprite string
	Tags   string
	Link   string
	// Parent 是父边界的 alias；根级边界为空字符串。
	Parent string
	// NodeType 是部署节点的对齐方式：node / nodeL / nodeR；非部署节点为空。
	NodeType string

	// 以下字段由 UpdateElementStyle 或具名属性设置。
	Shape        string
	BgColor      string
	FontColor    string
	BorderColor  string
	Shadowing    string
	LegendText   string
	LegendSprite string

	// Named 保存未映射到上面字段的具名属性。
	Named map[string]string
}

// Rel 是两个元素（或边界）之间的一条关系。
type Rel struct {
	// Kind 是关系类型，取值见 RelKind / BiRelKind 等常量。
	Kind   string
	From   string
	To     string
	Label  string
	Techn  string
	Descr  string
	Sprite string
	Tags   string
	Link   string

	// 以下字段由 UpdateRelStyle 或具名属性设置。
	TextColor string
	LineColor string
	OffsetX   float64
	OffsetY   float64

	// Named 保存未映射到上面字段的具名属性。
	Named map[string]string
}

// Element 按 alias 查找元素，找不到返回 nil。
func (d *Diagram) Element(alias string) *Element {
	if d == nil {
		return nil
	}
	for _, e := range d.Elements {
		if e.Alias == alias {
			return e
		}
	}
	return nil
}

// Boundary 按 alias 查找边界，找不到返回 nil。
func (d *Diagram) Boundary(alias string) *Boundary {
	if d == nil {
		return nil
	}
	for _, b := range d.Boundaries {
		if b.Alias == alias {
			return b
		}
	}
	return nil
}

// Rel 按端点查找关系，找不到返回 nil。
func (d *Diagram) Rel(from, to string) *Rel {
	if d == nil {
		return nil
	}
	for _, r := range d.Rels {
		if r.From == from && r.To == to {
			return r
		}
	}
	return nil
}

// External 报告元素是否是外部元素（external_* 类型）。
func (e *Element) External() bool {
	return e != nil && strings.HasPrefix(e.Kind, "external_")
}

// Family 返回元素所属家族：person、system、container 或 component。
func (e *Element) Family() string {
	if e == nil {
		return ""
	}
	k := strings.TrimPrefix(e.Kind, "external_")
	switch {
	case k == "person":
		return "person"
	case strings.HasPrefix(k, "system"):
		return "system"
	case strings.HasPrefix(k, "container"):
		return "container"
	case strings.HasPrefix(k, "component"):
		return "component"
	}
	return "system"
}

// IsDB 报告元素是否是数据库形态（`*_db`）。
func (e *Element) IsDB() bool {
	k := strings.TrimPrefix(e.Kind, "external_")
	return strings.HasSuffix(k, "_db")
}

// IsQueue 报告元素是否是队列形态（`*_queue`）。
func (e *Element) IsQueue() bool {
	k := strings.TrimPrefix(e.Kind, "external_")
	return strings.HasSuffix(k, "_queue")
}

// Stereotype 返回元素在 `[Stereotype]` 行里显示的名字，
// 对齐 c4ShapeAdapter.ts 的 STEREOTYPE_NAMES。
func (e *Element) Stereotype() string {
	switch e.Family() {
	case "person":
		return "Person"
	case "system":
		return "Software System"
	case "container":
		return "Container"
	case "component":
		return "Component"
	}
	return ""
}

// IsDeploymentNode 报告边界是否是部署节点（Deployment_Node / Node / Node_L / Node_R）。
func (b *Boundary) IsDeploymentNode() bool {
	return b != nil && b.NodeType != ""
}

// Boundary 按 alias 查找子边界，返回按声明顺序排列的结果。
func (d *Diagram) ChildBoundaries(parent string) []*Boundary {
	if d == nil {
		return nil
	}
	var out []*Boundary
	for _, b := range d.Boundaries {
		if b.Parent == parent {
			out = append(out, b)
		}
	}
	return out
}

// ChildElements 返回属于 parent 边界的直属元素（parent 为空表示根级）。
func (d *Diagram) ChildElements(parent string) []*Element {
	if d == nil {
		return nil
	}
	var out []*Element
	for _, e := range d.Elements {
		if e.Parent == parent {
			out = append(out, e)
		}
	}
	return out
}
