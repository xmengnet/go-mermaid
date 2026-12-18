// Package railroad 解析并绘制 Mermaid 的铁路图族（railroad diagram）。
//
// 铁路图把文法规则画成轨道：一条从左到右的主线，串接（sequence）沿主线
// 排列，备选（choice）上下分叉再汇合，可选（optional）与重复（repetition）
// 用绕过或回环的支线表示，终结符是圆角框、非终结符是直角框、特殊序列是
// 虚线框。解析器与渲染器对齐 mermaid@12.4.1 的
// packages/mermaid/src/diagrams/railroad/ 与
// packages/parser/src/language/railroad*/railroad-*.langium。
//
// # 四种入口语法
//
// 入口关键字决定文法，大小写不敏感，必须出现在第一条有效内容行：
//
//	railroad-beta        Mermaid 自有 IR 构造器语法
//	railroad-abnf-beta   RFC 5234 ABNF
//	railroad-ebnf-beta   W3C / ISO 14977 EBNF
//	railroad-peg-beta    解析表达式文法（PEG）
//
// 四种语法都支持 `title`、`accTitle:`、`accDescr:`（含 `accDescr { ... }`
// 多行块）元信息，以及 `%%` 行注释与 `%%{ ... }%%` 指令块（指令块内容
// 被跳过、不解析）。开头 YAML front-matter 由 diagram.StripFrontmatter
// 剥离，其中的 title 存进 Diagram.Title，正文的 `title` 语句会覆盖它。
//
// # railroad-beta（完整支持）
//
// 规则形如 `name = <expression> ;`，expression 只能是下列构造器调用：
//
//	terminal("text")        终结符（圆角框）
//	nonterminal("name")     非终结符（直角框）
//	special("text")         特殊序列（虚线框，渲染为 `? text ?`）
//	sequence(e1, e2, ...)   横向串接
//	choice(e1, e2, ...)     上下备选
//	optional(e)             可跳过
//	oneOrMore(e)            一次或多次（回环，无旁路）
//	zeroOrMore(e)           零次或多次（回环 + 旁路）
//
// 单元素的 sequence / choice 按上游行为折叠成该元素本身。注释支持
// `%%` 行注释与 `/* ... */` 块注释。
//
// # railroad-abnf-beta（基础支持）
//
// 规则形如 `name = alternation ;`，支持：
//
//	"literal"               字符串终结符
//	%x41 / %d65 / %b...     数字值终结符（原样作为标签）
//	rule-name               规则名引用（非终结符）
//	( alternation )         分组
//	[ alternation ]         可选分组
//	/                       备选
//	重复前缀 *、1*、*3、2*4、3（`0..1` 折叠成 optional，其余为 repetition）
//
// 注释支持 `%%` 行注释与 `;` 行注释（`;` 后到行尾还有内容时按注释处理，
// 否则作为规则终止符）。
//
// # railroad-ebnf-beta（基础支持）
//
// 规则形如 `name = choice ;` 或 `name ::= choice ;`，支持：
//
//	"literal"               终结符
//	? special ?             特殊序列
//	rule-name               非终结符
//	( choice )              分组
//	[ choice ]              可选（ISO）
//	{ choice }              重复（ISO，零次或多次）
//	|                       备选
//	后缀 ? * +              可选 / 零次或多次 / 一次或多次（W3C）
//	- primary               例外（渲染为 `A - B` 串接）
//
// 注释支持 `%%`、`/* ... */` 与 ISO 的 `(* ... *)`。
//
// # railroad-peg-beta（基础支持）
//
// 规则形如 `name <- orderedChoice ;`，支持：
//
//	"literal"               字面量终结符
//	rule-name               标识符引用（非终结符）
//	( orderedChoice )       分组
//	.                       任意字符（特殊序列）
//	/                       有序选择
//	后缀 ? * +              可选 / 零次或多次 / 一次或多次
//	前缀 & !                前瞻 / 否定谓词（折叠成特殊序列 `&label` / `!label`）
//
// 注释支持 `%%` 与 `#` 行注释。
//
// # 未覆盖项
//
//   - `%%{init}%%` 与 front-matter 里的 config / themeVariables 不解析，
//     配色只取 render.Theme。
//   - 上游 `railroad` 配置项（compactMode、padding、arcRadius、fontSize、
//     showMarkers、各 *Fill / *Stroke 等）不读取，布局常量固定为上游默认值。
//   - ABNF 的 `%s` / `%i` 大小写敏感标记、增量备选 `=/`、`prose-val` 的
//     多段拼接未单独建模，`%x..` 数字值原样作为标签。
//   - EBNF 的 `-` 例外只按上游 transformPostfix 的方式渲染成串接，不做
//     真正的集合差语义。
//   - PEG 的 `&` / `!` 谓词只作为标签展示，不参与匹配语义。
//
// # 布局与配色
//
// 布局移植自 railroadRenderer.ts：padding=10、verticalSeparation=8、
// horizontalSeparation=10、arcRadius=10、strokeWidth=2、markerRadius=5，
// 字号取 render.Theme.FontSize。每条规则左侧是 `name =` 文本，随后一个
// 起点圆点、定义、终点圆点，三者由中心线相连；多条规则自上而下排列。
// 文字测量走 text 包（系统字体或估算器），因此同一份源码在两种度量下
// 都能稳定落在 viewBox 内。
//
// 配色取 render.Theme：非终结符填充 NodeFill、描边 NodeStroke、文字
// NodeText；终结符与特殊序列的填充按深浅主题取浅黄 / 深橄榄与浅紫 / 深紫，
// 保证与 NodeText 有足够对比度；轨道线与端点圆点取 LineStroke；规则名与
// 标题取 Accent；特殊序列描边取 Palette[6]。输出只使用 rect / circle /
// path / text，可通过 internal/svgtest 的白名单校验。
package railroad
