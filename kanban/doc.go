// Package kanban 解析并渲染 Mermaid 看板图（kanban），
// 是 mermaid 12.4.1 中 packages/mermaid/src/diagrams/kanban 的纯 Go 移植。
//
// 语法覆盖（对应 parser/kanban.jison 与 kanbanDb.ts）：
//
//   - 头部 `kanban`（大小写不敏感）；
//   - 缩进决定层级：第一条节点的缩进量定义「列」的层级，缩进更深的节点
//     是它上方最近一列的卡片（更深的嵌套会被压平，与上游 getSection 一致）；
//   - 节点写法 `id`、`id[Label]`、`id(Label)`、`id((Label))`、`id{{Label}}`、
//     `id(-Label-)`，以及省略 id 的 `[Label]`（此时 id 取标签文本）；
//   - 元数据 `id@{ assigned: knsv, ticket: MC-1, priority: high, icon: star,
//     label: 'fix things', descr: "..." }`，单行逗号分隔或多行换行分隔均可；
//   - 装饰语句 `:::class1 class2` 与 `::icon(name)`，作用于上一条节点；
//   - `%%` 注释与 YAML front-matter（title 取 front-matter 的 title）。
//
// 未覆盖：`style` / `classDef` / `class` 语句（上游 kanban 语法里没有它们，
// 会被当成一个卡片 id；本实现直接报错，绝不静默生成假卡片）、
// `title` / `accTitle` / `accDescr` 语句（上游 kanban 同样不支持，
// 标题只能来自 front-matter）、以及图标字体的真实字形。
//
// 布局与配色：列宽 200、列间距 10、列内边距 10、卡片间距 5，
// 与上游 kanbanRenderer 的数值一致；列高按内容自适应
// （列标题 + 卡片堆叠 + 内边距，最小 50）。卡片是圆角矩形，
// 标题左对齐并按卡片宽度折行，`ticket` 画在左下、`assigned` 画在右下、
// `icon` 以文字形式画在右上（本库不加载图标字体），`priority` 画成
// 卡片左侧的彩色竖条（Very High 红、High 橙、Low 蓝、Very Low 浅蓝）。
// 列底色取 render.Theme 的 Palette 并向背景色淡化，列边框用调色板原色，
// 卡片用 NodeFill/NodeStroke/NodeText，因此浅色与深色主题都可读。
package kanban
