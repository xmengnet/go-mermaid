// Package sankey 解析并绘制 Mermaid 的 sankey 图（桑基图）。
//
// 解析器对齐 mermaid@12.4.1 的 `sankey/parser/sankey.jison`、
// `sankey/sankeyDB.ts` 与 `sankey/sankeyUtils.ts`：
//
//	sankey | sankey-beta
//	  <source>,<target>,<value>      %% 每行一条流量
//
// 头部关键字 `sankey` 与 `sankey-beta` 等价，大小写不敏感，且必须独占
// 一行（上游语法是 `SANKEY NEWLINE csv`）。其后是 RFC 4180 风格的 CSV，
// 但只取三列：source、target、value。空行被忽略；字段可以用双引号包裹，
// 引号内的逗号不再分隔字段，`""` 表示一个字面双引号；裸字段里不能出现
// 逗号与双引号。字段首尾空白会被去掉（上游 `$field.trim()`）。
//
// 注释与指令：`%%` 整行注释与 `%%{ ... }%%` 指令块会被跳过，与上游
// `cleanupComments` / `removeDirectives` 一致。数值按 JS `parseFloat`
// 的口径取前导数值前缀，因此 `A,B,1 %% 说明` 也能解析成 1。开头 YAML
// front-matter 由 diagram.StripFrontmatter 剥离，其中的 title 存进
// Diagram.Title（上游 sankey 语法本身没有 title/accTitle/accDescr 语句）。
//
// 所有错误都返回带 1 起始行号的 *ParseError，不会 panic。
//
// 渲染器移植自 `sankey/sankeyRenderer.ts` 的几何口径，布局则完整复刻
// 它依赖的 d3-sankey 0.12.3：BFS 求 depth/height → 按 nodeAlignment
// 分列 → 用统一的 ky 把每列节点铺满高度 → 6 轮 relax + resolveCollisions
// 迭代 → 计算每条流量在两端节点条上的中心线与厚度。节点条是矩形，
// 流量是一条三次贝塞尔中心线按厚度描边（d3 的 linkHorizontal），
// 标签写在节点条外侧，显示数值时是「ID + 数值」两行。
//
// 与上游的差异（都只涉及配色、文字排版与保守 SVG 子集）：
//   - `linkColor: gradient` 需要 linearGradient/stop，不在本库的保守
//     SVG 子集里，因此退化为 source 节点颜色；`source`、`target` 与
//     字面颜色照常生效。
//   - `labelStyle: outlined` 上游用 `paint-order: stroke` 给文字描一圈
//     底色，本库不允许给 text 加 stroke，改为在文字后面垫一块底色矩形。
//   - 上游把「ID + 数值」写进同一个 <text> 并用换行分隔，浏览器会把它
//     折成一行；本包按文档截图的本意画成两行。
//   - 上游 sankey 渲染器不绘制标题；本包把 front-matter 的 title 画在
//     图上方，并把 viewBox 向上撑开。
//   - 节点颜色取 render.Theme.Palette（顺序与 d3 的 schemeTableau10
//     完全一致），可用 Config.NodeColors 覆盖；文字颜色取 NodeText，
//     因此深浅主题下都保持可读。
//   - 数值为负时报错（上游会把它交给 d3-sankey 算出负高度）。
//
// 未移植项：`sankey:` 配置里的 useMaxWidth（只影响 HTML 尺寸）、
// `%%{init}%%` 与 front-matter 中的 config、节点文本的 sanitizeText。
package sankey
