// Package cynefin 解析并绘制 Mermaid 的 cynefin（Cynefin 框架）图表。
//
// 它对应 Mermaid 12.4.1 的 diagrams/cynefin：
// @mermaid-js/parser 的 cynefin.langium（域块、条目、迁移）、
// cynefinDb.ts（域与迁移数据、自环过滤）、cynefinRenderer.ts 与
// cynefinBoundaries.ts（四象限、波浪边界、中心混乱域、条目徽标、迁移箭头）。
//
// # 语法覆盖
//
// 已覆盖：
//   - 头部 `cynefin-beta` 或 `cynefin-beta:`（大小写不敏感）；
//   - `title <文本>`、`accTitle: <文本>`、`accDescr: <文本>` 与 `accDescr { ... }`；
//   - 域块：`complex` / `complicated` / `clear` / `chaotic` / `confusion`，
//     其后的引号字符串行是该域的条目；
//   - 迁移：`<域> --> <域>`，可带 `: "标签"`；
//   - `%%` 行注释与 `%%{...}%%` 指令。
//
// 未覆盖：
//   - 上游 grammar 要求条目必须是引号字符串，本包同样要求（未加引号会报错）；
//   - 自环迁移（`complex --> complex`）在上游被丢弃并告警，本包静默丢弃；
//   - 上游用 `<title>` / `<desc>` 承载无障碍信息，本包照做（这两个元素在
//     保守 SVG 子集白名单内）。
//
// # 布局与配色
//
// 画布是 width x height 的四象限（默认 800 x 600）：左上 complex、右上
// complicated、左下 chaotic、右下 clear，中心叠一个混乱域椭圆。象限之间
// 画三条波浪边界（竖向 fold、横向 boundary、下方 cliff），波形由
// mulberry32 伪随机数按固定种子生成，因此同一份输入每次渲染完全一致。
// 域名、决策模型与实践类型副标题、条目徽标都按上游坐标摆放；混乱域椭圆
// 只有 height*0.15 的半高，所以它的徽标更矮更紧，并把「条目 + 溢出徽标」
// 的总数压到 3 个以内（多出的折叠成 “+N”）。迁移用二次贝塞尔曲线连接两个
// 域的中心，末端画实心箭头。
//
// 配色取 th.Palette 的前五个颜色，按 40%（象限）/ 62%（徽标）的比例与
// 页面底色混成不透明填充，文字颜色按混色亮度在深/浅两个候选之间取对比度
// 更高者，因此深浅主题都可读。
//
// `title` 语句只存进 Diagram.Title（上游同样不把它画进 SVG），
// `accTitle` / `accDescr` 则输出为 <title> / <desc>。
package cynefin
