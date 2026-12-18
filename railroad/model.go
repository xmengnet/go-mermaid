package railroad

// Kind 是铁路图表达式 AST 的节点种类，对应上游 railroadTypes.ts 的
// ASTNode 联合类型。
type Kind int

const (
	// KindTerminal 是终结符：带圆角框的字面量文本（terminal）。
	KindTerminal Kind = iota
	// KindNonTerminal 是非终结符：引用其它规则的方框（nonterminal）。
	KindNonTerminal
	// KindSequence 是横向串接（sequence）。
	KindSequence
	// KindChoice 是上下分支的备选（choice）。
	KindChoice
	// KindOptional 是可跳过的路径（optional）。
	KindOptional
	// KindRepetition 是回环重复（zeroOrMore / oneOrMore 以及 ABNF 的重复前缀）。
	KindRepetition
	// KindSpecial 是特殊序列：虚线框（special，EBNF 的 `? ... ?`、
	// PEG 的 `.`、`&`/`!` 前瞻谓词）。
	KindSpecial
)

// Unbounded 是重复次数上限“无穷”的标记值，对应上游 TS 里的 Infinity。
const Unbounded = -1

// Node 是铁路图表达式 AST 的节点。
//
// 字段按 Kind 取用：
//   - KindTerminal / KindNonTerminal / KindSpecial：Text 分别是字面量、
//     规则名与特殊序列文本；
//   - KindSequence：Elements 是横向排列的子表达式；
//   - KindChoice：Elements 是自上而下的备选；
//   - KindOptional：Element 是被包裹的表达式；
//   - KindRepetition：Element 是被重复的表达式，Min / Max 是次数区间
//     （Max 为 Unbounded 表示无上限）。
type Node struct {
	Kind Kind
	Text string

	Min int
	Max int

	Elements []*Node
	Element  *Node
}

// Rule 是一条文法规则：`name = definition ;`。
type Rule struct {
	Name string
	Def  *Node
}

// 四种入口关键字对应的语法名，写入 Diagram.Syntax。
const (
	// SyntaxRailroad 是 `railroad-beta`：显式 IR 构造器语法。
	SyntaxRailroad = "railroad"
	// SyntaxABNF 是 `railroad-abnf-beta`：RFC 5234 ABNF。
	SyntaxABNF = "abnf"
	// SyntaxEBNF 是 `railroad-ebnf-beta`：W3C / ISO 14977 EBNF。
	SyntaxEBNF = "ebnf"
	// SyntaxPEG 是 `railroad-peg-beta`：解析表达式文法（PEG）。
	SyntaxPEG = "peg"
)

// Diagram 是一张解析后的铁路图。
type Diagram struct {
	// Title 来自 YAML front-matter 的 title，随后被源码中的 `title` 语句覆盖。
	Title string
	// AccTitle / AccDescr 来自 `accTitle:` / `accDescr:` 语句。
	AccTitle string
	AccDescr string
	// Syntax 是识别出的入口语法（SyntaxRailroad 等）。
	Syntax string
	// Rules 按声明顺序保存全部规则。
	Rules []*Rule
}

// Rule 按名称查找规则；找不到时返回 nil。
func (d *Diagram) Rule(name string) *Rule {
	if d == nil {
		return nil
	}
	for _, r := range d.Rules {
		if r.Name == name {
			return r
		}
	}
	return nil
}

// terminalNode 构造终结符节点。
func terminalNode(value string) *Node {
	return &Node{Kind: KindTerminal, Text: value}
}

// nonTerminalNode 构造非终结符节点。
func nonTerminalNode(name string) *Node {
	return &Node{Kind: KindNonTerminal, Text: name}
}

// specialNode 构造特殊序列节点。
func specialNode(text string) *Node {
	return &Node{Kind: KindSpecial, Text: text}
}

// sequenceNode 构造串接节点；只有一个元素时按上游行为折叠成该元素本身。
func sequenceNode(elems []*Node) *Node {
	if len(elems) == 1 {
		return elems[0]
	}
	return &Node{Kind: KindSequence, Elements: elems}
}

// choiceNode 构造备选节点；只有一个备选时按上游行为折叠成该备选本身。
func choiceNode(alts []*Node) *Node {
	if len(alts) == 1 {
		return alts[0]
	}
	return &Node{Kind: KindChoice, Elements: alts}
}

// optionalNode 构造可选节点。
func optionalNode(n *Node) *Node {
	return &Node{Kind: KindOptional, Element: n}
}

// repetitionNode 构造重复节点，min / max 为次数区间。
func repetitionNode(n *Node, min, max int) *Node {
	return &Node{Kind: KindRepetition, Element: n, Min: min, Max: max}
}
