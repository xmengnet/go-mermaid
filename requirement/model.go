package requirement

import (
	"strings"

	"github.com/xmengnet/go-mermaid/diagram"
)

// RequirementType 是需求块的类型，对应 requirementDb.ts 的 RequirementType。
type RequirementType string

// requirementDb.ts 中的需求类型取值。
const (
	TypeRequirement      RequirementType = "Requirement"
	TypeFunctional       RequirementType = "Functional Requirement"
	TypeInterface        RequirementType = "Interface Requirement"
	TypePerformance      RequirementType = "Performance Requirement"
	TypePhysical         RequirementType = "Physical Requirement"
	TypeDesignConstraint RequirementType = "Design Constraint"
)

// RiskLevel 是需求的风险等级，对应 requirementDb.ts 的 RiskLevel。
type RiskLevel string

// requirementDb.ts 中的风险等级取值。
const (
	RiskLow    RiskLevel = "Low"
	RiskMedium RiskLevel = "Medium"
	RiskHigh   RiskLevel = "High"
)

// VerifyMethod 是需求的验证方式，对应 requirementDb.ts 的 VerifyType。
type VerifyMethod string

// requirementDb.ts 中的验证方式取值。
const (
	VerifyAnalysis      VerifyMethod = "Analysis"
	VerifyDemonstration VerifyMethod = "Demonstration"
	VerifyInspection    VerifyMethod = "Inspection"
	VerifyTest          VerifyMethod = "Test"
)

// RelationType 是需求图的关系类型，对应 requirementDb.ts 的 Relationships。
type RelationType string

// requirementDb.ts 中的关系类型取值。
const (
	RelContains  RelationType = "contains"
	RelCopies    RelationType = "copies"
	RelDerives   RelationType = "derives"
	RelSatisfies RelationType = "satisfies"
	RelVerifies  RelationType = "verifies"
	RelRefines   RelationType = "refines"
	RelTraces    RelationType = "traces"
)

// Requirement 是一个需求块（对应 types.ts 的 Requirement）。
type Requirement struct {
	Name string
	Type RequirementType
	// ID 是 `id:` 字段，Text 是 `text:` 字段。
	ID   string
	Text string
	// Risk 与 VerifyMethod 分别是 `risk:` 与 `verifymethod:` 字段。
	Risk         RiskLevel
	VerifyMethod VerifyMethod
	// Classes 是 `class` 语句或 `A:::cls` 赋给它的样式类名。
	Classes []string
	// Styles 是 `style` 语句直接写给它的声明。
	Styles []string
}

// Element 是一个元素块（对应 types.ts 的 Element）。
type Element struct {
	Name   string
	Type   string
	DocRef string
	// Classes 与 Styles 的含义同 Requirement。
	Classes []string
	Styles  []string
}

// Relation 是一条关系（对应 types.ts 的 Relation）。
type Relation struct {
	Type RelationType
	Src  string
	Dst  string
}

// StyleClass 是 `classDef` 定义的一组样式声明。
type StyleClass struct {
	Name   string
	Styles []string
}

// Diagram 是一张已解析的需求图。
type Diagram struct {
	// Title 来自 front-matter 的 title、`title` 语句或 `accTitle:`。
	Title string
	// Description 来自 `accDescr:` 或 `accDescr { ... }`。
	Description string
	Direction   diagram.Direction

	Requirements []*Requirement
	Elements     []*Element
	Relations    []*Relation

	// StyleClasses 是 `classDef` 定义的表。
	StyleClasses map[string]*StyleClass
	// Styles 是 `style <id> ...` 语句按节点名收集的声明。
	Styles map[string][]string
	// ClassAssign 是 `class` 语句与 `A:::cls` 按节点名收集的类名。
	ClassAssign map[string][]string

	reqIndex map[string]*Requirement
	elIndex  map[string]*Element
}

// RequirementByName 返回指定名字的需求，没有时返回 nil。
func (d *Diagram) RequirementByName(name string) *Requirement {
	if d == nil {
		return nil
	}
	return d.reqIndex[name]
}

// ElementByName 返回指定名字的元素，没有时返回 nil。
func (d *Diagram) ElementByName(name string) *Element {
	if d == nil {
		return nil
	}
	return d.elIndex[name]
}

// NodeNames 按上游 getData 的顺序返回节点名：先全部需求，再全部元素。
func (d *Diagram) NodeNames() []string {
	if d == nil {
		return nil
	}
	out := make([]string, 0, len(d.Requirements)+len(d.Elements))
	for _, r := range d.Requirements {
		out = append(out, r.Name)
	}
	for _, e := range d.Elements {
		out = append(out, e.Name)
	}
	return out
}

// StylesOf 返回节点名对应的全部样式声明（classDef 在前，`style` 语句在后，
// 因此内联声明覆盖类声明，与 CSS 的层叠顺序一致）。
func (d *Diagram) StylesOf(name string) map[string]string {
	out := map[string]string{}
	if d == nil {
		return out
	}
	classes := append([]string{}, d.ClassAssign[name]...)
	if r := d.reqIndex[name]; r != nil {
		classes = append(classes, r.Classes...)
	}
	if e := d.elIndex[name]; e != nil {
		classes = append(classes, e.Classes...)
	}
	for _, c := range classes {
		if sc := d.StyleClasses[c]; sc != nil {
			mergeStyles(out, sc.Styles)
		}
	}
	mergeStyles(out, d.Styles[name])
	if r := d.reqIndex[name]; r != nil {
		mergeStyles(out, r.Styles)
	}
	if e := d.elIndex[name]; e != nil {
		mergeStyles(out, e.Styles)
	}
	return out
}

// mergeStyles 把形如 "fill:#f9f" 的声明合并进 dst。
func mergeStyles(dst map[string]string, decls []string) {
	for _, decl := range decls {
		k, v, ok := strings.Cut(decl, ":")
		if !ok {
			continue
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		if k == "" || v == "" {
			continue
		}
		dst[k] = v
	}
}
