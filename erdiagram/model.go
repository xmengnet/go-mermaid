package erdiagram

import "strings"

// Cardinality 是绘制在 relationship 连线一端的符号。其名称与拼写
// 与 Mermaid 的 erDiagram.jison cardinality 记号（token）一致。
type Cardinality string

// Mermaid 已知的五种 cardinality。MDParent（"u"）会被语法接受，
// 但与上游完全一样没有标记：erDb.ts 会把字符串 "md_parent" 当作
// 箭头类型输出，而 edgeMarker.ts 并不认识它，因此那里什么也不绘制。
const (
	ZeroOrOne  Cardinality = "ZERO_OR_ONE"
	ZeroOrMore Cardinality = "ZERO_OR_MORE"
	OneOrMore  Cardinality = "ONE_OR_MORE"
	OnlyOne    Cardinality = "ONLY_ONE"
	MDParent   Cardinality = "MD_PARENT"
)

// Identification 是 relationship 的线型。
type Identification string

// Identification 的取值。
const (
	// Identifying 表示实线（对应 Mermaid 的 "--"、"to"）。
	Identifying Identification = "IDENTIFYING"
	// NonIdentifying 表示虚线（对应 Mermaid 的 ".."、"-."、".-",
	// "optionally to"）。
	NonIdentifying Identification = "NON_IDENTIFYING"
)

// Attribute 是 entity 块中的一行：`string name PK, FK "comment"`。
type Attribute struct {
	Type    string
	Name    string
	Comment string
	Keys    []string // PK、FK、UK，按作者书写顺序
}

// Entity 表示一个 entity 框（entity box）。
type Entity struct {
	// ID 是作者书写的 entity 名称；relationship 通过它来引用。
	ID string
	// Alias 是方括号内的文本（`p[Person]` -> "Person"）。一旦设置，
	// 它就会像 erBox.ts 那样被绘制为 entity 名称。
	Alias string
	// Attributes 是 entity 块中的各行，按作者书写顺序排列。
	Attributes []Attribute
	// Classes 是通过 ":::name" 附加的类名。
	Classes []string
	// Styles 是作用于该 entity 的 CSS 声明，由 `style`、`classDef` 与
	// `class` 语句汇总而成。
	Styles map[string]string
}

// Label 是绘制在 entity 表头中的文本。
func (e *Entity) Label() string {
	if e.Alias != "" {
		return e.Alias
	}
	return e.ID
}

// RelSpec 是两个 entity 之间的 cardinality 三元组。
//
// 字段命名遵循 erDb.ts，其 relSpec 规则为
// `cardinality relType cardinality`，语义是 `{ cardA: $3, cardB: $1 }`：CardA
// 是写在*第二个*（目标）entity 旁边的 cardinality 记号，CardB 则是写在
// 第一个（源）entity 旁边的那个。随后 getData() 会设置
// `arrowTypeStart = cardB` 与 `arrowTypeEnd = cardA`，因此图形绘制出的端点
// 符号与 Mermaid 完全一致。
type RelSpec struct {
	CardA   Cardinality
	CardB   Cardinality
	RelType Identification
}

// Relationship 是两个 entity 之间的一条连线。
type Relationship struct {
	EntityA string
	// RoleA 是连线上的标签（"places"、"contains" 等）。Mermaid 称其为
	// roleA，是因为语法允许任意一侧带角色（role）；每条线只绘制一个
	// 标签。
	RoleA   string
	EntityB string
	Spec    RelSpec
}

// Dashed 报告该线是否为 non-identifying（即绘制为虚线）。
func (r *Relationship) Dashed() bool { return r.Spec.RelType == NonIdentifying }

// Direction 是图形的布局方向。
type Direction string

// erDiagram 下 Mermaid 接受的方向。
const (
	TB Direction = "TB"
	BT Direction = "BT"
	LR Direction = "LR"
	RL Direction = "RL"
)

// Diagram 表示一张解析完成的 erDiagram。
type Diagram struct {
	Title       string
	Description string
	Direction   Direction
	Entities    []*Entity
	Relations   []*Relationship
}

// EntityByID 返回作者命名 id 对应的 entity，找不到时返回 nil。
func (d *Diagram) EntityByID(id string) *Entity {
	for _, e := range d.Entities {
		if e.ID == id {
			return e
		}
	}
	return nil
}

// entity 返回指定名称的 entity，不存在时创建它。它对应
// ErDB.addEntity，包括「别名只填充空别名」这条规则，因此
// `p ||--o{ q : has` 之后的 `p[Person]` 仍会把框命名为 Person，
// 而此后的 `p[Other]` 不会重命名它。
func (d *Diagram) entity(name string) *Entity {
	for _, e := range d.Entities {
		if e.ID == name {
			return e
		}
	}
	e := &Entity{ID: name, Attributes: nil, Styles: nil}
	d.Entities = append(d.Entities, e)
	return e
}

// setAlias 在 entity 上记录 alias，并保留最先给出的那个别名，
// 与 ErDB.addEntity 一致。
func (d *Diagram) setAlias(name, alias string) {
	if alias == "" {
		return
	}
	e := d.entity(name)
	if e.Alias == "" {
		e.Alias = alias
	}
}

// addStyles 把 CSS 声明合并到某个 entity 上。
func (e *Entity) addStyles(decls map[string]string) {
	if len(decls) == 0 {
		return
	}
	if e.Styles == nil {
		e.Styles = make(map[string]string, len(decls))
	}
	for k, v := range decls {
		e.Styles[k] = v
	}
}

// splitIDList 拆分逗号分隔的 `:::a,b` 类名列表。
func splitIDList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// parseStyleDecls 解析 Mermaid 的 `fill:#f9f,stroke:#333,color:red` 列表。
// 无法识别的片段会原样保留，以便后续渲染器仍能看到它们。
func parseStyleDecls(raw string) map[string]string {
	out := make(map[string]string)
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		k, v, ok := strings.Cut(part, ":")
		if !ok {
			continue
		}
		k = strings.ToLower(strings.TrimSpace(k))
		if k == "" {
			continue
		}
		out[k] = strings.TrimSpace(v)
	}
	return out
}
