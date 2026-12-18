// Package ishikawa 解析并绘制 Mermaid 的 ishikawa（鱼骨图 / 因果图）图表。
//
// 它对应 Mermaid 12.4.1 的 diagrams/ishikawa：
// parser/ishikawa.jison（按行首缩进建立层级）、ishikawaDb.ts（栈式父子关系、
// baseLevel 归一化）、ishikawaRenderer.ts（主骨、鱼头、上下交替的因果分支、
// 水平/斜向子骨与标签框）。
//
// # 语法覆盖
//
// 已覆盖：
//   - 头部 `ishikawa` 或 `ishikawa-beta`（大小写不敏感）；
//   - 第一行正文是「结果 / 问题」（鱼头），其余行按行首空白宽度建立层级；
//   - 缩进宽度以字符数计（空格与 tab 各计 1），与上游 `SPACELIST` 一致；
//   - 首个原因行的缩进被当作基准（上游 baseLevel），因此「结果行缩进比原因深」
//     的写法也能正确建树；
//   - `%%` 行注释与空行；
//   - 标签里的 `<br>` / `<br/>` 与 `\n` 会拆成多行。
//
// 未覆盖：
//   - 上游 parser 没有 `title` / `accTitle` / `accDescr` 语句，本包同样不接受；
//     上游把鱼头文字同时设为图表标题，本包在 front-matter 没有 title 时照做；
//   - `look: handDrawn` 的 rough.js 手绘描边（本库只输出保守 SVG 子集）。
//
// # 布局与配色
//
// 主骨是一条水平线，右端是鱼头（透镜形 path + 结果文字），左端是箭头。
// 顶层原因按源码顺序上下交替挂在主骨上，分支与主骨成 82°；分支长度按该侧
// 后代数量分配，并保证至少 2 倍字号的行距。子骨沿用上游的「偶数层水平、
// 奇数层斜向」规则，Y 位置按前序/后序混排后均匀分布。所有绘制元素都会
// 计入包围盒，viewBox 由包围盒加 20 单位留白算出，因此不会裁切。
// 线条用 th.LineStroke，鱼头填充用 th.NodeFill / th.NodeStroke，文字用
// th.NodeText，深浅主题都可读。
package ishikawa
