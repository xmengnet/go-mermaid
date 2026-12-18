package usecase

// Direction 是用例图的布局方向，对应 usecase-beta 的 `direction` 语句。
type Direction string

// usecase-beta 支持的流向；默认 LR（与上游 DEFAULT_DIRECTION 一致）。
const (
	LR Direction = "LR"
	RL Direction = "RL"
	TD Direction = "TD"
	TB Direction = "TB"
	BT Direction = "BT"
)

// ActorType 是 actor 的变体，对应上游 ActorType。
type ActorType string

// actor 变体。本实现把 awesome 与 icon 降级成普通小人（见 doc.go）。
const (
	ActorNormal  ActorType = "normal"
	ActorHollow  ActorType = "hollow"
	ActorAwesome ActorType = "awesome"
	ActorIcon    ActorType = "icon"
)

// Shape 是用例节点的轮廓形状。
type Shape string

// 用例轮廓：括号是椭圆，方括号是矩形。
const (
	ShapeEllipse Shape = "ellipse"
	ShapeRect    Shape = "rect"
)

// BoundaryType 是系统边界的几何类型。
type BoundaryType string

// 系统边界类型：rect 是普通矩形，package 额外画一个标题标签页。
const (
	BoundaryRect    BoundaryType = "rect"
	BoundaryPackage BoundaryType = "package"
)

// RelationshipType 是关系的 UML 语义类型。
type RelationshipType string

// 关系类型。
const (
	RelAssociation    RelationshipType = "association"
	RelInclude        RelationshipType = "include"
	RelExtend         RelationshipType = "extend"
	RelGeneralization RelationshipType = "generalization"
)

// Marker 是关系某一端的图形标记（对应上游 ARROW_TYPE）。
type Marker int

// 关系端点标记。上游用 SVG marker 绘制；本实现用 render 的基础图元
// 直接画出来（见 render.go），避免使用 <marker> 元素。
const (
	MarkerNone Marker = iota
	MarkerPoint
	MarkerOpenArrow
	MarkerCircle
	MarkerCross
	MarkerTriangle
)

// Actor 是一个已声明的参与者。
type Actor struct {
	ID         string
	Label      string
	Type       ActorType
	Icon       string
	Business   bool
	Stereotype string
	Classes    []string
	Styles     map[string]string
	// Boundary 是所属系统边界的 id；空串表示不在任何边界内。
	Boundary string
	Line     int
}

// UseCase 是一个用例节点（椭圆或矩形）。
type UseCase struct {
	ID         string
	Label      string
	Shape      Shape
	Business   bool
	Stereotype string
	Classes    []string
	Styles     map[string]string
	Boundary   string
	Line       int
}

// SystemBoundary 是一个系统边界（包住若干 actor / 用例的矩形）。
type SystemBoundary struct {
	ID      string
	Label   string
	Type    BoundaryType
	Classes []string
	Styles  map[string]string
	// Members 是按声明顺序排列的成员 id（actor 与用例）。
	Members []string
	Line    int
}

// Relationship 是一条关系（连线）。
type Relationship struct {
	ID         string
	ExplicitID bool
	From       string
	To         string
	Type       RelationshipType
	StartMark  Marker
	EndMark    Marker
	Dashed     bool
	Label      string
	// MinLen 是希望的最小布局长度，对应上游 extra dashes 的语义。
	MinLen  int
	Classes []string
	Styles  map[string]string
	Line    int
}

// DisplayLabel 返回绘制在连线上的文本：include / extend 固定显示
// UML 的 «include» / «extend»，association 使用用户标签。
func (r *Relationship) DisplayLabel() string {
	switch r.Type {
	case RelInclude:
		return "«include»"
	case RelExtend:
		return "«extend»"
	}
	return r.Label
}

// Note 是挂在 actor 或用例上的注释。
type Note struct {
	ID     string
	Target string
	Label  string
	Line   int
}

// ClassDef 是一条 classDef 声明。
type ClassDef struct {
	Name   string
	Styles map[string]string
}

// Diagram 是一张解析后的 usecase-beta 图。
type Diagram struct {
	// Title 来自 YAML frontmatter 的 title 字段。
	Title string
	// AccTitle 与 Description 来自 accTitle / accDescr。
	AccTitle    string
	Description string
	Direction   Direction
	Actors      []*Actor
	UseCases    []*UseCase
	Boundaries  []*SystemBoundary
	Relations   []*Relationship
	Notes       []*Note
	ClassDefs   map[string]*ClassDef
}

// ActorByID 按 id 查找 actor，找不到返回 nil。
func (d *Diagram) ActorByID(id string) *Actor {
	if d == nil {
		return nil
	}
	for _, a := range d.Actors {
		if a.ID == id {
			return a
		}
	}
	return nil
}

// UseCaseByID 按 id 查找用例，找不到返回 nil。
func (d *Diagram) UseCaseByID(id string) *UseCase {
	if d == nil {
		return nil
	}
	for _, u := range d.UseCases {
		if u.ID == id {
			return u
		}
	}
	return nil
}

// BoundaryByID 按 id 查找系统边界，找不到返回 nil。
func (d *Diagram) BoundaryByID(id string) *SystemBoundary {
	if d == nil {
		return nil
	}
	for _, b := range d.Boundaries {
		if b.ID == id {
			return b
		}
	}
	return nil
}

// RelationshipByID 按显式 id 查找关系，找不到返回 nil。
func (d *Diagram) RelationshipByID(id string) *Relationship {
	if d == nil {
		return nil
	}
	for _, r := range d.Relations {
		if r.ExplicitID && r.ID == id {
			return r
		}
	}
	return nil
}

// StyleOf 按上游的优先级解析一个元素的最终样式：
// default class → 命名的 class（按赋值顺序）→ 直接 style 声明。
// 主题默认值由渲染器在得到这张表之后兜底。
func (d *Diagram) StyleOf(classes []string, direct map[string]string) map[string]string {
	out := map[string]string{}
	merge := func(styles map[string]string) {
		for k, v := range styles {
			out[k] = v
		}
	}
	if d != nil && d.ClassDefs != nil {
		if cd := d.ClassDefs["default"]; cd != nil {
			merge(cd.Styles)
		}
		for _, name := range classes {
			if cd := d.ClassDefs[name]; cd != nil {
				merge(cd.Styles)
			}
		}
	}
	merge(direct)
	if len(out) == 0 {
		return nil
	}
	return out
}
