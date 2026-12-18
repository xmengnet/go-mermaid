package agentflow

import "strings"

// shapeAliases 是上游 shapes.ts 的 SHAPE_ALIASES：作者友好的名字映射到
// 规范形状 id。`round` 是 `rect` 的宽容别名，最终仍归一到 roundedRect。
var shapeAliases = map[string]Shape{
	"task":       ShapeRoundedRect,
	"tool":       ShapeSubroutine,
	"input":      ShapeLeanRight,
	"lean_right": ShapeLeanRight,
	"decision":   ShapeDiamond,
	"refdoc":     ShapeLinDoc,
	"action":     ShapeHexagon,
	"round":      ShapeRect,
}

// canonicalShapes 把规范形状 id 的各种写法（含上游的连字符/下划线变体）
// 收敛到本包的 Shape 常量。
var canonicalShapes = map[string]Shape{
	"roundedrect":         ShapeRoundedRect,
	"rounded-rect":        ShapeRoundedRect,
	"rect":                ShapeRect,
	"rect_left_inv_arrow": ShapeRect,
	"square":              ShapeRect,
	"squarerect":          ShapeRect,
	"subroutine":          ShapeSubroutine,
	"subprocess":          ShapeSubroutine,
	"subproc":             ShapeSubroutine,
	"framed-rectangle":    ShapeFramedRect,
	"framedrectangle":     ShapeFramedRect,
	"lean-right":          ShapeLeanRight,
	"leanright":           ShapeLeanRight,
	"diamond":             ShapeDiamond,
	"question":            ShapeDiamond,
	"lin-doc":             ShapeLinDoc,
	"lined-document":      ShapeLinDoc,
	"linedocument":        ShapeLinDoc,
	"hexagon":             ShapeHexagon,
	"hex":                 ShapeHexagon,
	"circle":              ShapeCircle,
	"doublecircle":        ShapeDoubleCircle,
	"double-circle":       ShapeDoubleCircle,
	"ellipse":             ShapeEllipse,
	"stadium":             ShapeStadium,
	"terminal":            ShapeStadium,
	"cylinder":            ShapeCylinder,
	"database":            ShapeCylinder,
	"trapezoid":           ShapeTrapezoid,
	"inv_trapezoid":       ShapeInvTrapezoid,
	"inv-trapezoid":       ShapeInvTrapezoid,
	"lean_left":           ShapeLeanLeft,
	"lean-left":           ShapeLeanLeft,
	"odd":                 ShapeOdd,
	"collapsedgroup":      ShapeCollapsedGroup,
}

// removedShapes 是上游 v0.8.1 列为 removed 的形状（§4.3.3）。上游会把它们
// 降级成 roundedRect 并报 SHAPE_REMOVED；本移植保留几何渲染，只记一条警告，
// 见 doc.go。
var removedShapes = map[string]bool{
	"doc": true, "stadium": true, "terminal": true, "circle": true,
	"trapezoid": true, "inv_trapezoid": true, "inv-trapezoid": true,
	"doublecircle": true, "double-circle": true, "lean_left": true,
	"lean-left": true, "cylinder": true, "ellipse": true, "odd": true,
}

// isRemovedShape 报告作者写的形状名是否属于上游的 removed 集合。
func isRemovedShape(name string) bool {
	return removedShapes[strings.ToLower(strings.TrimSpace(name))]
}

// resolveShapeName 把作者写的形状名（别名或规范名）解析成 Shape。
// 无法识别时返回 false，调用方负责降级并记录警告。
func resolveShapeName(name string) (Shape, bool) {
	key := strings.ToLower(strings.TrimSpace(name))
	if key == "" {
		return ShapeRoundedRect, true
	}
	if s, ok := shapeAliases[key]; ok {
		return s, true
	}
	if s, ok := canonicalShapes[key]; ok {
		return s, true
	}
	return ShapeRoundedRect, false
}

// shapeFromVertexType 把流程图内联语法给出的类型名（`square`、`circle`、
// `stadium` 等，见上游 FlowVertexTypeParam）映射成 Shape。
func shapeFromVertexType(t string) Shape {
	switch t {
	case "square":
		return ShapeRect
	case "round":
		return ShapeRoundedRect
	case "rect":
		return ShapeRect
	case "subroutine":
		return ShapeSubroutine
	case "circle":
		return ShapeCircle
	case "doublecircle":
		return ShapeDoubleCircle
	case "ellipse":
		return ShapeEllipse
	case "stadium":
		return ShapeStadium
	case "cylinder":
		return ShapeCylinder
	case "diamond":
		return ShapeDiamond
	case "hexagon":
		return ShapeHexagon
	case "odd":
		return ShapeOdd
	case "trapezoid":
		return ShapeTrapezoid
	case "inv_trapezoid":
		return ShapeInvTrapezoid
	case "lean_right":
		return ShapeLeanRight
	case "lean_left":
		return ShapeLeanLeft
	}
	return ShapeRoundedRect
}

// kindFor 推导节点的语义类别，规则与上游 deriveVertexKind 一致：
// 形状决定 input / refdoc / decision / action，其余是 task；
// 连接器与 subroutine（tool 别名）单独判定。
func kindFor(shape Shape, meta map[string]string) Kind {
	if meta != nil {
		if v, ok := meta["shape"]; ok {
			if s, known := resolveShapeName(v); known && s == ShapeSubroutine {
				return KindTool
			}
		}
	}
	switch shape {
	case ShapeSubroutine:
		return KindTool
	case ShapeHexagon:
		return KindAction
	case ShapeLeanRight:
		return KindInput
	case ShapeLinDoc:
		return KindRefdoc
	case ShapeDiamond:
		return KindDecision
	}
	return KindTask
}

// kindSlots 是上游 colorSlots.ts 的 KIND_SLOT：每个类别固定占一个调色板槽位，
// 这样 tool 在任何图里都是同一种颜色，插入节点不会让别的节点换色。
var kindSlots = map[Kind]int{
	KindTool:      0,
	KindTask:      1,
	KindDecision:  2,
	KindInput:     3,
	KindRefdoc:    4,
	KindConnector: 5,
	KindAction:    6,
}

// kindCount 是类别占用的槽位数；容器从它之上开始循环。
const kindCount = 7

func kindSlot(k Kind) int {
	if s, ok := kindSlots[k]; ok {
		return s
	}
	return kindSlots[KindTask]
}
