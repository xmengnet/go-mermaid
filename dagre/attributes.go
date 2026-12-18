package dagre

import (
	"fmt"
	"math"
	"strings"
)

// Attributes 是动态类型的标签，是 dagre 内部标签所用的普通 JavaScript 对象的
// Go 对应物。用 map 实现可以让这份移植保持忠实："属性存在" 与 "属性缺失"
// 依然可以区分（上游有几处依赖 `hasOwnProperty('x')`），并且每个内部
// 属性名都与 JS 版本一致。
type Attributes map[string]any

// NewAttributes 用交替出现的键/值对构造一个 Attributes。
func NewAttributes(kv ...any) Attributes {
	a := make(Attributes, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		key, ok := kv[i].(string)
		if !ok {
			continue
		}
		a[key] = kv[i+1]
	}
	return a
}

// Has 报告 key 是否存在（对应上游的 hasOwnProperty 检查）。
func (a Attributes) Has(key string) bool {
	_, ok := a[key]
	return ok
}

// Get 返回 key 的原始值。
func (a Attributes) Get(key string) (any, bool) {
	v, ok := a[key]
	return v, ok
}

// Set 存入 key，并返回该 map 以便链式调用。
func (a Attributes) Set(key string, v any) Attributes {
	a[key] = v
	return a
}

// Delete 删除 key（对应上游的 `delete attrs.x`）。
func (a Attributes) Delete(key string) { delete(a, key) }

// Float 把 key 读作数字，缺失或非数值时返回 0。
func (a Attributes) Float(key string) float64 { return number(a[key]) }

// Int 把 key 读作数字并截断为 int。
func (a Attributes) Int(key string) int { return int(a.Float(key)) }

// Bool 把 key 读作 bool（对非 bool 值，只要不为零就视为 "truthy"）。
func (a Attributes) Bool(key string) bool {
	switch v := a[key].(type) {
	case nil:
		return false
	case bool:
		return v
	case string:
		return v != ""
	default:
		return number(v) != 0
	}
}

// Str 把 key 读作字符串。
func (a Attributes) Str(key string) string {
	switch v := a[key].(type) {
	case nil:
		return ""
	case string:
		return v
	case fmt.Stringer:
		return v.String()
	default:
		return fmt.Sprint(v)
	}
}

// Clone 返回浅拷贝。
func (a Attributes) Clone() Attributes {
	out := make(Attributes, len(a))
	for k, v := range a {
		out[k] = v
	}
	return out
}

// Points 把 key 读作点列表，接受 []Point、[]*Point 和
// []map[string]any，因此手工构造的标签也能用。
func (a Attributes) Points(key string) []Point {
	switch v := a[key].(type) {
	case nil:
		return nil
	case []Point:
		out := make([]Point, len(v))
		copy(out, v)
		return out
	case Point:
		return []Point{v}
	}
	return nil
}

// SetPoints 把 pts 存到 key 下。
func (a Attributes) SetPoints(key string, pts []Point) Attributes {
	a[key] = pts
	return a
}

// Strings 把 key 读作字符串切片，接受 []string 与 []any。
func (a Attributes) Strings(key string) []string {
	switch v := a[key].(type) {
	case nil:
		return nil
	case []string:
		out := make([]string, len(v))
		copy(out, v)
		return out
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// AppendPoint 把 p 追加到 key 下存放的点列表末尾。
func (a Attributes) AppendPoint(key string, p Point) {
	a[key] = append(a.Points(key), p)
}

// number 转换标签实际可能携带的各类数值类型。
func number(v any) float64 {
	switch n := v.(type) {
	case nil:
		return 0
	case float64:
		return n
	case float32:
		return float64(n)
	case int:
		return float64(n)
	case int8:
		return float64(n)
	case int16:
		return float64(n)
	case int32:
		return float64(n)
	case int64:
		return float64(n)
	case uint:
		return float64(n)
	case uint8:
		return float64(n)
	case uint16:
		return float64(n)
	case uint32:
		return float64(n)
	case uint64:
		return float64(n)
	case bool:
		if n {
			return 1
		}
		return 0
	case string:
		var f float64
		if _, err := fmt.Sscan(n, &f); err == nil {
			return f
		}
		return 0
	default:
		return 0
	}
}

// Attributer 可由自定义标签类型实现，以便参与布局计算。
type Attributer interface {
	// LayoutAttributes 返回该标签的布局输入。返回的 map 归标签所有，
	// Layout 只读取它（不会修改）。
	LayoutAttributes() Attributes
}

// canonicalize 对应 src/dagre/layout.js#canonicalize：它把任一受支持的标签值
// 转换成键为小写的 Attributes map，这样大小写不敏感的属性名（如 "nodeSep"）
// 依然能正常工作。
func canonicalize(label any) (Attributes, error) {
	out := Attributes{}
	switch l := label.(type) {
	case nil:
		return out, nil
	case Attributes:
		for k, v := range l {
			out[strings.ToLower(k)] = v
		}
		return out, nil
	case map[string]any:
		for k, v := range l {
			out[strings.ToLower(k)] = v
		}
		return out, nil
	case *NodeLabel:
		if l == nil {
			return out, nil
		}
		out["width"] = l.Width
		out["height"] = l.Height
		return out, nil
	case NodeLabel:
		out["width"] = l.Width
		out["height"] = l.Height
		return out, nil
	case *EdgeLabel:
		if l == nil {
			return out, nil
		}
		edgeLabelAttributes(out, l.Width, l.Height, l.Minlen, l.Weight, l.Labelpos, l.Labeloffset)
		return out, nil
	case EdgeLabel:
		edgeLabelAttributes(out, l.Width, l.Height, l.Minlen, l.Weight, l.Labelpos, l.Labeloffset)
		return out, nil
	case *GraphLabel:
		if l == nil {
			return out, nil
		}
		graphLabelAttributes(out, l.Rankdir, l.Nodesep, l.Ranksep, l.Edgesep, l.MarginX, l.MarginY, l.Ranker, l.Acyclicer, l.Align)
		return out, nil
	case GraphLabel:
		graphLabelAttributes(out, l.Rankdir, l.Nodesep, l.Ranksep, l.Edgesep, l.MarginX, l.MarginY, l.Ranker, l.Acyclicer, l.Align)
		return out, nil
	case Attributer:
		for k, v := range CanonicalizeAttributes(l.LayoutAttributes()) {
			out[k] = v
		}
		return out, nil
	default:
		return nil, fmt.Errorf("dagre: unsupported label type %T (use *dagre.NodeLabel, *dagre.EdgeLabel, *dagre.GraphLabel, dagre.Attributes or map[string]any)", label)
	}
}

// CanonicalizeAttributes 把 attrs 快照中的键转为小写。
func CanonicalizeAttributes(attrs Attributes) Attributes {
	out := make(Attributes, len(attrs))
	for k, v := range attrs {
		out[strings.ToLower(k)] = v
	}
	return out
}

func edgeLabelAttributes(out Attributes, width, height, minlen, weight float64, labelpos string, labeloffset float64) {
	out["width"] = width
	out["height"] = height
	// 对可选数值而言，零值表示 "未设置"，因此会套用 dagre 的默认值
	// （minlen 1、weight 1、labeloffset 10）。如果确实需要显式的零，
	// 请改用 Attributes。
	if minlen != 0 {
		out["minlen"] = minlen
	}
	if weight != 0 {
		out["weight"] = weight
	}
	if labelpos != "" {
		out["labelpos"] = labelpos
	}
	if labeloffset != 0 {
		out["labeloffset"] = labeloffset
	}
}

func graphLabelAttributes(out Attributes, rankdir string, nodesep, ranksep, edgesep, marginx, marginy float64, ranker, acyclicer, align string) {
	if rankdir != "" {
		out["rankdir"] = rankdir
	}
	if nodesep != 0 {
		out["nodesep"] = nodesep
	}
	if ranksep != 0 {
		out["ranksep"] = ranksep
	}
	if edgesep != 0 {
		out["edgesep"] = edgesep
	}
	if marginx != 0 {
		out["marginx"] = marginx
	}
	if marginy != 0 {
		out["marginy"] = marginy
	}
	if ranker != "" {
		out["ranker"] = ranker
	}
	if acyclicer != "" {
		out["acyclicer"] = acyclicer
	}
	if align != "" {
		out["align"] = align
	}
}

// applyNodeResult 把布局结果回写到调用方的节点标签里。
// withSize 控制是否写入 width/height，上游只对 compound node（复合节点）写这两个值。
func applyNodeResult(label any, attrs Attributes, withSize bool) {
	switch l := label.(type) {
	case nil:
		return
	case Attributes:
		if l == nil {
			return
		}
		l["x"] = attrs.Float("x")
		l["y"] = attrs.Float("y")
		l["rank"] = attrs.Float("rank")
		l["order"] = attrs.Float("order")
		if withSize {
			l["width"] = attrs.Float("width")
			l["height"] = attrs.Float("height")
		}
	case map[string]any:
		l["x"] = attrs.Float("x")
		l["y"] = attrs.Float("y")
		l["rank"] = attrs.Float("rank")
		l["order"] = attrs.Float("order")
		if withSize {
			l["width"] = attrs.Float("width")
			l["height"] = attrs.Float("height")
		}
	case *NodeLabel:
		l.X = attrs.Float("x")
		l.Y = attrs.Float("y")
		l.Rank = int(math.Round(attrs.Float("rank")))
		l.Order = attrs.Int("order")
		if withSize {
			l.Width = attrs.Float("width")
			l.Height = attrs.Float("height")
		}
	case NodeLabel:
		// 值类型标签：结果只能通过 graph.Node 取到。
	}
}

// applyEdgeResult 把布局结果回写到调用方的边标签里。
func applyEdgeResult(label any, attrs Attributes) {
	switch l := label.(type) {
	case nil:
		return
	case Attributes:
		if l == nil {
			return
		}
		l["points"] = attrs.Points("points")
		if attrs.Has("x") {
			l["x"] = attrs.Float("x")
			l["y"] = attrs.Float("y")
		} else {
			delete(l, "x")
			delete(l, "y")
		}
	case map[string]any:
		pts := attrs.Points("points")
		raw := make([]map[string]float64, len(pts))
		for i, p := range pts {
			raw[i] = map[string]float64{"x": p.X, "y": p.Y}
		}
		l["points"] = raw
		if attrs.Has("x") {
			l["x"] = attrs.Float("x")
			l["y"] = attrs.Float("y")
		} else {
			delete(l, "x")
			delete(l, "y")
		}
	case *EdgeLabel:
		l.Points = attrs.Points("points")
		if attrs.Has("x") {
			l.X = attrs.Float("x")
			l.Y = attrs.Float("y")
			l.HasXY = true
		} else {
			l.HasXY = false
		}
	case EdgeLabel:
		// 值类型标签：结果只能通过 graph.Edge 取到。
	}
}

// writeGraphResult 把布局尺寸写到一个可写的图标签上。
func writeGraphResult(label any, width, height float64) {
	switch l := label.(type) {
	case nil:
		return
	case Attributes:
		if l == nil {
			return
		}
		l["width"] = width
		l["height"] = height
	case map[string]any:
		l["width"] = width
		l["height"] = height
	case *GraphLabel:
		l.Width = width
		l.Height = height
	case GraphLabel:
	}
}
