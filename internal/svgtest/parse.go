package svgtest

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

const svgNS = "http://www.w3.org/2000/svg"

// Doc 是解析并校验过的 SVG 文档。
type Doc struct {
	minX, minY, width, height float64
	root                      *node
}

// ImageSize 返回文档 viewBox 的宽高，单位与 Render 的图表单位一致。
func ImageSize(d *Doc) (w, h float32) {
	if d == nil {
		return 0, 0
	}
	return float32(d.width), float32(d.height)
}

// node 是文档树上的一个元素。
type node struct {
	tag   string
	attrs map[string]string
	kids  []*node
	text  string
}

// allowedElements 是保守 SVG 子集的元素白名单。filter、foreignObject、
// style、image、script、use、animate、marker 等一律拒绝。
var allowedElements = map[string]bool{
	"svg": true, "defs": true, "g": true,
	"rect": true, "circle": true, "ellipse": true, "line": true,
	"polygon": true, "polyline": true, "path": true,
	"text": true, "tspan": true, "title": true, "desc": true,
}

// allowedAttrs 是属性白名单；事件处理器（on*=）与 href 类属性都不在其中。
var allowedAttrs = map[string]bool{
	"xmlns": true, "viewBox": true, "style": true,
	"class": true, "transform": true,

	"fill": true, "stroke": true, "opacity": true,
	"fill-opacity": true, "stroke-opacity": true,
	"stroke-width": true, "stroke-dasharray": true, "stroke-dashoffset": true,
	"stroke-linecap": true, "stroke-linejoin": true,
	"fill-rule": true, "clip-rule": true, "paint-order": true,

	"x": true, "y": true, "x1": true, "y1": true, "x2": true, "y2": true,
	"dx": true, "dy": true,
	"width": true, "height": true, "rx": true, "ry": true,
	"cx": true, "cy": true, "r": true,
	"points": true, "d": true,

	"text-anchor": true, "dominant-baseline": true, "alignment-baseline": true,
	"font-family": true, "font-size": true, "font-weight": true, "font-style": true,
}

var numericAttrs = map[string]bool{
	"x": true, "y": true, "x1": true, "y1": true, "x2": true, "y2": true,
	"dx": true, "dy": true,
	"width": true, "height": true, "rx": true, "ry": true,
	"cx": true, "cy": true, "r": true,
	"stroke-width": true, "stroke-dashoffset": true,
	"opacity": true, "fill-opacity": true, "stroke-opacity": true,
	"font-size": true,
}

var colorAttrs = map[string]bool{"fill": true, "stroke": true}

// Parse 严格解析 SVG，并校验它只使用渲染器承诺的保守子集。
func Parse(data []byte) (*Doc, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true

	var stack []*node
	var root *node
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("svgtest: %w", err)
		}
		switch t := tok.(type) {
		case xml.CharData:
			if len(stack) == 0 {
				if s := strings.TrimSpace(string(t)); s != "" {
					return nil, fmt.Errorf("svgtest: <svg> 之外出现文本 %q", s)
				}
				continue
			}
			top := stack[len(stack)-1]
			top.text += string(t)
		case xml.StartElement:
			if t.Name.Space != "" && t.Name.Space != svgNS {
				return nil, fmt.Errorf("svgtest: 不支持的命名空间 %q", t.Name.Space)
			}
			tag := t.Name.Local
			if !allowedElements[tag] {
				return nil, fmt.Errorf("svgtest: 不支持的元素 <%s>", tag)
			}
			isRoot := len(stack) == 0
			n := &node{tag: tag, attrs: make(map[string]string, len(t.Attr))}
			for _, a := range t.Attr {
				if a.Name.Space == "xmlns" {
					if a.Value != svgNS {
						return nil, fmt.Errorf("svgtest: 不支持的命名空间声明 %q", a.Value)
					}
					continue
				}
				if a.Name.Space != "" {
					return nil, fmt.Errorf("svgtest: 不支持的属性 %s:%s", a.Name.Space, a.Name.Local)
				}
				if err := checkAttr(tag, a.Name.Local, a.Value, isRoot); err != nil {
					return nil, err
				}
				n.attrs[a.Name.Local] = a.Value
			}
			if isRoot {
				if root != nil {
					return nil, errors.New("svgtest: 文档有多个根元素")
				}
				if tag != "svg" {
					return nil, fmt.Errorf("svgtest: 根元素必须是 <svg>，得到 <%s>", tag)
				}
				root = n
			} else {
				parent := stack[len(stack)-1]
				parent.kids = append(parent.kids, n)
			}
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) == 0 {
				return nil, fmt.Errorf("svgtest: 多余的结束标签 </%s>", t.Name.Local)
			}
			stack = stack[:len(stack)-1]
		}
	}
	if root == nil {
		return nil, errors.New("svgtest: 文档缺少 <svg> 根元素")
	}
	return newDoc(root)
}

func newDoc(root *node) (*Doc, error) {
	vb, ok := root.attrs["viewBox"]
	if !ok {
		return nil, errors.New("svgtest: <svg> 缺少 viewBox")
	}
	f, err := parseNumbers(vb)
	if err != nil {
		return nil, fmt.Errorf("svgtest: viewBox %q: %w", vb, err)
	}
	if len(f) != 4 {
		return nil, fmt.Errorf("svgtest: viewBox %q 需要 4 个数值，得到 %d 个", vb, len(f))
	}
	if f[2] <= 0 || f[3] <= 0 {
		return nil, fmt.Errorf("svgtest: viewBox %q 的宽高必须为正", vb)
	}
	if _, ok := root.attrs["width"]; !ok {
		return nil, errors.New("svgtest: <svg> 缺少 width")
	}
	if _, ok := root.attrs["height"]; !ok {
		return nil, errors.New("svgtest: <svg> 缺少 height")
	}
	return &Doc{minX: f[0], minY: f[1], width: f[2], height: f[3], root: root}, nil
}

func checkAttr(tag, name, value string, isRoot bool) error {
	if !allowedAttrs[name] && !strings.HasPrefix(name, "data-") && !strings.HasPrefix(name, "aria-") {
		return fmt.Errorf("svgtest: <%s> 上不支持的属性 %q", tag, name)
	}
	fail := func(err error) error {
		return fmt.Errorf("svgtest: <%s %s=%q>: %w", tag, name, value, err)
	}
	switch {
	case numericAttrs[name]:
		v, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return fail(errors.New("不是数值"))
		}
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return fail(errors.New("不是有限数"))
		}
	case colorAttrs[name]:
		if !validColor(value) {
			return fail(errors.New("颜色语法非法"))
		}
	case name == "transform":
		if _, err := parseTransform(value); err != nil {
			return fail(err)
		}
	case name == "d":
		if _, err := parsePath(value, identity(), pathTolerance); err != nil {
			return fail(err)
		}
	case name == "points":
		if _, err := parsePoints(value); err != nil {
			return fail(err)
		}
	case name == "stroke-dasharray":
		if _, err := parseDashArray(value); err != nil {
			return fail(err)
		}
	case name == "viewBox":
		if tag != "svg" {
			return fail(errors.New("只允许出现在 <svg> 上"))
		}
		f, err := parseNumbers(value)
		if err != nil {
			return fail(err)
		}
		if len(f) != 4 {
			return fail(errors.New("需要 4 个数值"))
		}
	case name == "style":
		if !isRoot || tag != "svg" {
			return fail(errors.New("只允许出现在根 <svg> 上"))
		}
		if err := checkRootStyle(value); err != nil {
			return fail(err)
		}
	case name == "text-anchor":
		if value != "start" && value != "middle" && value != "end" {
			return fail(errors.New("只能是 start、middle 或 end"))
		}
	case name == "font-weight":
		if value != "normal" && value != "bold" {
			n, err := strconv.Atoi(value)
			if err != nil || n < 100 || n > 900 {
				return fail(errors.New("只能是 100~900 或 normal/bold"))
			}
		}
	case name == "font-style":
		if value != "normal" && value != "italic" && value != "oblique" {
			return fail(errors.New("只能是 normal、italic 或 oblique"))
		}
	case name == "stroke-linecap":
		if value != "butt" && value != "round" && value != "square" {
			return fail(errors.New("只能是 butt、round 或 square"))
		}
	case name == "stroke-linejoin":
		if value != "miter" && value != "round" && value != "bevel" {
			return fail(errors.New("只能是 miter、round 或 bevel"))
		}
	case name == "fill-rule" || name == "clip-rule":
		if value != "nonzero" && value != "evenodd" {
			return fail(errors.New("只能是 nonzero 或 evenodd"))
		}
	case name == "paint-order":
		for _, r := range value {
			if !(r == ' ' || r == '-' || r >= 'a' && r <= 'z') {
				return fail(errors.New("包含非法字符"))
			}
		}
	case name == "dominant-baseline" || name == "alignment-baseline":
		switch value {
		case "auto", "middle", "central", "hanging", "mathematical",
			"text-before-edge", "text-after-edge", "alphabetic", "ideographic", "before-edge", "after-edge":
		default:
			return fail(errors.New("不支持的基线取值"))
		}
	case name == "font-family":
		// 引号是 CSS 字体名列表的合法组成（"Segoe UI"）；只禁止能打破
		// 声明边界的字符。
		if strings.ContainsAny(value, `<>{};`) {
			return fail(errors.New("包含非法字符"))
		}
	}
	return nil
}

func validColor(s string) bool {
	if s == "" {
		return false
	}
	if s[0] == '#' {
		switch len(s) {
		case 4, 5, 7, 9:
		default:
			return false
		}
		for i := 1; i < len(s); i++ {
			c := s[i]
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
				return false
			}
		}
		return true
	}
	if strings.HasPrefix(s, "rgb(") || strings.HasPrefix(s, "rgba(") {
		if !strings.HasSuffix(s, ")") {
			return false
		}
		open := strings.IndexByte(s, '(')
		for _, c := range s[open+1 : len(s)-1] {
			if !(c >= '0' && c <= '9' || c == ',' || c == '.' || c == '%' || c == ' ') {
				return false
			}
		}
		return true
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
			return false
		}
	}
	return true
}

// checkRootStyle 校验根 <svg> 的 style 属性：只允许 max-width 这类
// 纯几何声明，不允许 url()、import、字体或选择器。
func checkRootStyle(s string) error {
	for _, decl := range strings.Split(s, ";") {
		decl = strings.TrimSpace(decl)
		if decl == "" {
			continue
		}
		key, val, ok := strings.Cut(decl, ":")
		if !ok {
			return fmt.Errorf("style 声明缺少冒号: %q", decl)
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		switch key {
		case "max-width", "width", "height", "display":
		default:
			return fmt.Errorf("style 声明不允许的属性 %q", key)
		}
		if val == "" {
			return fmt.Errorf("style 声明 %q 缺少取值", key)
		}
		for _, r := range val {
			if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r == '.' || r == '%' || r == '-') {
				return fmt.Errorf("style 声明 %q 的取值含非法字符", key)
			}
		}
	}
	return nil
}

func parseDashArray(s string) ([]float64, error) {
	nums, err := parseNumbers(s)
	if err != nil {
		return nil, err
	}
	if len(nums) == 0 {
		return nil, errors.New("dash 数组为空")
	}
	for _, n := range nums {
		if n < 0 {
			return nil, errors.New("dash 长度不能为负")
		}
	}
	return nums, nil
}
