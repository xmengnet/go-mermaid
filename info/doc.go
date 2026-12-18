// Package info 解析并绘制 Mermaid 的 info 图类型。
//
// 解析器对齐 mermaid@12.4.1 的 `info.langium`
// （packages/parser/src/language/info/info.langium）、`infoDetector.ts` 与
// `infoRenderer.ts`：
//
//	info [showInfo]
//	title <text>
//	accTitle: <text>
//	accDescr: <text>
//	accDescr { <可跨多行> }
//
// 关键字 `info` 与 `showInfo` 大小写不敏感；`info` 与可选的 `showInfo`
// 可以写在同一行，也可以分写在两行。`title`、`accTitle:`、`accDescr:`
// 与 `accDescr { ... }` 对应上游 grammars/common.langium 的
// TitleAndAccessibilities，顺序不限。`%%` 开启一条注释（整行或行尾），
// `%%{ ... }%%` 指令块会被跳过（本包不解析其中的配置）；开头的 YAML
// front-matter 由 diagram.StripFrontmatter 剥离，其中的 title 存进
// Diagram.Title，正文里的 `title` 语句会覆盖它。无法识别的语句会返回
// 带 1 起始行号的 *ParseError，而不是被静默丢弃。
//
// 渲染器输出一张版本信息卡片：圆角卡片由 render.Doc 的 rect 绘制，
// 标题 “Mermaid”、大号版本号 `v<version>` 居中排列；`showInfo` 为 true
// 时再追加两行构建信息（图类型与渲染器）。版本号来自 Diagram.Version，
// 解析时默认填上游版本常量 DefaultVersion（"12.4.1"），调用方也可以在
// Parse 之后改写它。标题（Diagram.Title）按仓库其它图族的惯例画在卡片
// 上方。卡片尺寸由 text.Measure 实测文字得到，因此系统字体与估算器模式
// 下都不会溢出 viewBox。
//
// 配色只取 render.Theme 字段：卡片填充 NodeFill、描边 NodeStroke、
// 标题与正文 NodeText、版本号 Accent、次要说明 ClusterText，深浅主题
// 下都保持可读，不使用硬编码颜色，也不使用 filter、foreignObject、
// style、marker、clipPath 或 use。
//
// 上游 `infoRenderer.ts` 只绘制版本号文本、忽略 `showInfo`；本包把
// `showInfo` 解释为“显示额外构建信息”，这是与上游唯一的刻意差异。
// 其余未移植项：`%%{init}%%` 与 front-matter 中的 config（例如 theme
// 覆盖）、上游通过 `configureSvgSize` 设置的响应式尺寸。
package info
