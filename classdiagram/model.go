// Package classdiagram 解析并渲染 Mermaid class 图
// （classDiagram / classDiagram-v2），是 mermaid 12.4.1 中
// packages/mermaid/src/diagrams/class 的纯 Go 移植。
//
// 解析器遵循 parser/classDiagram.jison：类用
// `class A` 声明，成员可以写在 `{ ... }` 块体里，也可以通过
// `A : member` 语句添加；关系使用 Aggregation / Extension /
// Composition / Dependency / Lollipop 标记，配实线或虚线绘制；
// annotations、namespaces、notes、classDef/style/cssClass 与 direction
// 语句也都能识别。
//
// 渲染器复刻 svgDraw.js：class 方框有一个居中的标题区
// （先画 annotations，再画 `Name<Type>`），每个成员区之间各有一条水平分隔线
// （先 attributes，再 methods），成员行左对齐。
// 关系用 Mermaid 的 marker 形状绘制（空心三角形、实心
// 与空心菱形、开放箭头、lollipop 棒棒糖），边标签带背景
// 方框，两端旁边标注基数（cardinality）。布局使用 dagre，与上游一致。
//
// 不支持的特性（会以明确错误拒掉，绝不静默忽略）：
// `{ }` 块体内部嵌套的类定义（对应 jison 的 OPEN_IN_STRUCT token），
// 以及除跳过之外的 `%%{...}%%` 指令。`click`/`href` 链接
// 会被解析并保留在模型里，但 SVG 依然只是一张普通图片。
//
// 渲染过程永不 panic：如果布局引擎在图上报错（或者返回
// 方框互相重叠的退化布局），渲染器会退回到
// 简单的分层网格布局，保证图仍能画出来（见 fallback.go）。
package classdiagram

import "github.com/xmengnet/go-mermaid/diagram"

// Visibility 是成员在 UML 中的可见性标记。
type Visibility string

// classTypes.ts 中的可见性取值（visibilityValues）。
const (
	VisibilityNone      Visibility = ""
	VisibilityPublic    Visibility = "+"
	VisibilityPrivate   Visibility = "-"
	VisibilityProtected Visibility = "#"
	VisibilityPackage   Visibility = "~"
)

// Member 是类的一个属性或方法，即 ClassMember 的 Go 形式。
type Member struct {
	Visibility Visibility
	// Name 是成员 id，其中的泛型类型仍保持 `~T~` 形式。
	Name string
	// Parameters 是方法的原始参数串（仅对方法有效）。
	Parameters string
	// ReturnType 是方法的返回类型（仅对方法有效）。
	ReturnType string
	// Classifier 取 "*"（抽象 / 斜体）或 "$"（静态 / 下划线）。
	Classifier string
	// Method 表示该成员是不是方法（带 `()`）。
	Method bool
}

// Display 返回绘制在 class 方框内的文本，与
// ClassMember.getDisplayDetails 一致：可见性、名称、参数与返回类型，
// 并把 `~T~` 转成 `<T>`。
func (m Member) Display() string {
	s := string(m.Visibility) + ParseGenericTypes(m.Name)
	if m.Method {
		s += "(" + ParseGenericTypes(trimSpace(m.Parameters)) + ")"
		if rt := trimSpace(m.ReturnType); rt != "" {
			s += " : " + ParseGenericTypes(rt)
		}
	}
	return trimSpace(s)
}

// Class 是一个已解析的 class 方框（对应 classTypes.ts 中的 ClassNode）。
type Class struct {
	// ID 是（做过 sanitise 处理的）类名，不含其泛型类型。
	ID string
	// Label 是显示用标签，可被 `class A["Label"]` 覆盖。
	Label string
	// Type 是 `class Stack~T~` 的泛型类型，不含波浪线。
	Type string
	// Annotations 是 `<<interface>>` 这类标记，不含尖括号。
	Annotations []string
	// Members 是属性行，Methods 是方法行。
	Members []Member
	Methods []Member
	// CssClasses 是应用到这个类上的 classDef / cssClass 名称。
	CssClasses []string
	// Styles 是原始的 `style A fill:...` 声明。
	Styles []string
	// Namespace 是该类所属 namespace 的限定 id。
	Namespace string

	// Link、LinkTarget 与 Tooltip 均来自 click/href 语句。
	Link       string
	LinkTarget string
	Tooltip    string
}

// Title 是被绘制为类标题的文本：标签加上它的泛型
// 类型，与 svgDraw.getClassTitleString 完全一致。
func (c *Class) Title() string {
	if c.Type == "" {
		return c.Label
	}
	return c.Label + "<" + ParseGenericTypes(c.Type) + ">"
}

// TitleLines 返回若干 annotation 行，最后接标题行。
func (c *Class) TitleLines() []string {
	lines := make([]string, 0, len(c.Annotations)+1)
	for _, a := range c.Annotations {
		lines = append(lines, "«"+a+"»")
	}
	return append(lines, c.Title())
}

// RelationType 是画在关系某一端的 marker
// （对应 ClassDB.relationType）。
type RelationType int

// classDb.ts 中的关系 marker 取值。RelNone 是零值，
// 这样从未赋值的一端永远不会画出 marker。
const (
	RelNone RelationType = iota
	RelAggregation
	RelExtension
	RelComposition
	RelDependency
	RelLollipop
)

// LineType 是关系的线型（对应 ClassDB.lineType）。
type LineType int

// classDb.ts 中的线型取值。
const (
	LineSolid LineType = iota
	LineDotted
)

// Relation 是两条类之间的一条已解析关系。
type Relation struct {
	ID1 string
	ID2 string
	// Cardinality1 是写在 ID1 旁边的基数（如 "1"、"0..*"）。
	Cardinality1 string
	// Cardinality2 是写在 ID2 旁边的基数。
	Cardinality2 string
	// Type1 是 ID1 端的 marker，Type2 是 ID2 端的 marker。
	Type1 RelationType
	Type2 RelationType
	Line  LineType
	// Title 是 `: label` 文本。
	Title string
	// Class1/Class2 是两端各自的 `:::css` 样式类。
	Class1 string
	Class2 string
}

// Note 是 `note "..."` / `note for A "..."` 形式的注释。
type Note struct {
	ID    string
	Class string
	Text  string
}

// Namespace 是一个 `namespace A.B { ... }` 块。
type Namespace struct {
	ID     string
	Label  string
	Parent string
	// Explicit 为 false 表示该祖先类是由点号名称自动创建的。
	Explicit bool
}

// StyleClass 是一条 `classDef name fill:#f00,stroke:#333` 定义。
type StyleClass struct {
	ID     string
	Styles []string
}

// Diagram 是一张已解析的 class 图。
type Diagram struct {
	// Title 是可访问性标题（accTitle）。
	Title string
	// Description 是可访问性描述（accDescr）。
	Description string

	Direction diagram.Direction

	Classes    []*Class
	Relations  []*Relation
	Notes      []*Note
	Namespaces []*Namespace

	// StyleClasses 把 classDef 的 id 映射到它的声明。
	StyleClasses map[string]*StyleClass

	index map[string]*Class
}

// Class 返回指定 id 的类，找不到时返回 nil。
func (d *Diagram) Class(id string) *Class {
	if d == nil {
		return nil
	}
	if c, ok := d.index[id]; ok {
		return c
	}
	return nil
}

// StyleOf 解析出作用于某个类的内联样式声明：
// 先应用它的 `classDef` 类（按声明顺序），再应用 `style`
// 语句。后声明的覆盖先声明的，
// 与 Mermaid 中内联 style 属性的行为一致。
func (d *Diagram) StyleOf(c *Class) map[string]string {
	if d == nil || c == nil {
		return nil
	}
	out := map[string]string{}
	for _, name := range c.CssClasses {
		sc := d.StyleClasses[name]
		if sc == nil {
			continue
		}
		applyStyles(out, sc.Styles)
	}
	applyStyles(out, c.Styles)
	if len(out) == 0 {
		return nil
	}
	return out
}

func (d *Diagram) classOrCreate(id string) *Class {
	if c, ok := d.index[id]; ok {
		return c
	}
	c := &Class{ID: id, Label: id}
	d.index[id] = c
	d.Classes = append(d.Classes, c)
	return c
}
