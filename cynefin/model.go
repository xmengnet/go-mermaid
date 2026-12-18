package cynefin

import "fmt"

// ParseError 是带 1 起始源码行号的 cynefin 语法错误。
type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("cynefin: line %d: %s", e.Line, e.Msg)
	}
	return "cynefin: " + e.Msg
}

// DomainName 是 Cynefin 的五个域，取值与上游 DOMAIN_NAME 一致。
type DomainName string

const (
	// Complex 是左上象限（复杂域）。
	Complex DomainName = "complex"
	// Complicated 是右上象限（繁杂域）。
	Complicated DomainName = "complicated"
	// Clear 是右下象限（清晰域）。
	Clear DomainName = "clear"
	// Chaotic 是左下象限（混乱域）。
	Chaotic DomainName = "chaotic"
	// Confusion 是中心的「无序」域。
	Confusion DomainName = "confusion"
)

// DomainNames 按上游渲染顺序返回五个域。
func DomainNames() []DomainName {
	return []DomainName{Complex, Complicated, Chaotic, Clear, Confusion}
}

// IsDomainName 报告 s 是否是合法的域名（大小写不敏感）。
func IsDomainName(s string) bool {
	_, ok := parseDomainName(s)
	return ok
}

// parseDomainName 把字符串解析成域名。
func parseDomainName(s string) (DomainName, bool) {
	switch DomainName(lower(s)) {
	case Complex:
		return Complex, true
	case Complicated:
		return Complicated, true
	case Clear:
		return Clear, true
	case Chaotic:
		return Chaotic, true
	case Confusion:
		return Confusion, true
	}
	return "", false
}

// Item 是域里的一个条目，对应上游 CynefinItem。
type Item struct {
	Label string
}

// Domain 是一个域及其条目，对应上游 CynefinDomain。
type Domain struct {
	Name  DomainName
	Items []Item
}

// Transition 是两个域之间的一条迁移，对应上游 CynefinTransition。
type Transition struct {
	From     DomainName
	To       DomainName
	Label    string
	HasLabel bool
}

// Config 是 cynefin 的可选渲染配置，零值字段回退到上游默认值。
type Config struct {
	// Width/Height 是四象限区域的尺寸（上游 cynefin.width / height，默认 800 x 600）。
	Width  float64
	Height float64
	// Padding 是画布四周留白（上游 cynefin.padding，默认 40）。
	Padding float64
	// HideDomainDescriptions 对应上游 showDomainDescriptions 的取反
	// （上游默认显示决策模型与实践类型副标题）。
	HideDomainDescriptions bool
	// BoundaryAmplitude 是边界波幅（上游默认 8）；零值表示使用默认值。
	BoundaryAmplitude float64
	// StraightBoundaries 为真时边界画成直线（等价于上游 boundaryAmplitude: 0）。
	StraightBoundaries bool
	// Seed 是边界波形的确定性种子；零值表示使用固定种子 1，
	// 保证同一份输入每次渲染完全一致。
	Seed int64
}

// normalized 补齐 Config 的零值字段。
func (c Config) normalized() Config {
	if c.Width <= 0 {
		c.Width = 800
	}
	if c.Height <= 0 {
		c.Height = 600
	}
	if c.Padding <= 0 {
		c.Padding = 40
	}
	if c.BoundaryAmplitude <= 0 {
		c.BoundaryAmplitude = 8
	}
	if c.StraightBoundaries {
		c.BoundaryAmplitude = 0
	}
	if c.Seed == 0 {
		c.Seed = 1
	}
	return c
}

// Diagram 是解析后的 cynefin 图。
type Diagram struct {
	Title    string
	AccTitle string
	AccDescr string

	// Domains 按源码顺序保存出现过的域（同名域会合并条目）。
	Domains []*Domain
	// Transitions 按源码顺序保存迁移（自环已丢弃）。
	Transitions []Transition

	Config Config
}

// Domain 按名字查找域，找不到返回 nil。
func (d *Diagram) Domain(name DomainName) *Domain {
	if d == nil {
		return nil
	}
	for _, dom := range d.Domains {
		if dom.Name == name {
			return dom
		}
	}
	return nil
}

// lower 是 ASCII 小写化，避免为几个关键字引入 strings 依赖之外的逻辑。
func lower(s string) string {
	b := []byte(s)
	for i := range b {
		if b[i] >= 'A' && b[i] <= 'Z' {
			b[i] += 'a' - 'A'
		}
	}
	return string(b)
}
