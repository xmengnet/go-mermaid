// Package radar 解析并绘制 Mermaid 的 radar 图（雷达图 / 蜘蛛图）。
//
// 解析器对齐 mermaid@12.4.1 的 `radar/parser.ts`、`radar/db.ts` 与
// `packages/parser/src/language/radar/radar.langium`：
//
//	radar-beta[:]
//	  title <text>
//	  accTitle: <text>
//	  accDescr: <text> | accDescr { <可跨多行> }
//	  axis <id>["<label>"], <id>["<label>"], ...
//	  curve <id>["<label>"]{<值>, ...}, <id>{...}, ...
//	  showLegend true|false
//	  ticks <n>
//	  max <n>
//	  min <n>
//	  graticule circle|polygon
//
// 头部关键字是 `radar-beta`（可带一个冒号），大小写不敏感。语句顺序
// 不限，`title`/`accTitle`/`accDescr` 可以出现在任意位置。轴与曲线都
// 支持一行写多个（逗号分隔），曲线条目可以跨行。
//
// 曲线条目有两种写法：纯数值列表（按轴定义顺序）与 `axis: value`
// 形式（冒号可省略）。后者在解析结束后按轴顺序重排，缺任何一条轴都会
// 报错；引用轴但一条轴都没定义时同样报错。两种写法不能混用。
//
// `%%` 行注释与 `%%{ ... }%%` 指令块会被跳过（上游 langium 的隐藏
// 终结符），引号内的 `%%` 不算注释。开头 YAML front-matter 由
// diagram.StripFrontmatter 剥离，其中的 title 存进 Diagram.Title，
// 正文的 `title` 语句会覆盖它。
//
// 所有错误都返回带 1 起始行号的 *ParseError，不会 panic。
//
// 渲染器移植自 `radar/renderer.ts` 的几何口径：画布尺寸是
// width/height 加上四周留白（默认 600×600 + 50），圆心在
// (marginLeft + width/2, marginTop + height/2)，半径是
// min(width, height)/2。绘制顺序是同心圆环（或同心多边形环）→ 轴线与
// 轴标签 → 数据曲线 → 右上角图例 → 顶部标题。数值到半径的映射用
// relativeRadius：先按 [min, max] 裁剪再线性映射，`max` 缺省时取所有
// 曲线里的最大值。circle 模式的曲线是 Catmull-Rom 样条转成的三次
// 贝塞尔闭合路径（张力默认 0.17），polygon 模式直接画折线多边形。
//
// 与上游的差异（都只涉及配色、文字排版与保守 SVG 子集）：
//   - 上游给根 <svg> 加了 overflow:visible，本库不允许该属性，改为把
//     viewBox 撑到能装下所有标签（轴标签、图例、标题都可能超出画布）。
//   - 上游用 dominant-baseline 的 hanging/auto/central 摆放文字，本库
//     的 render.Text 只有基线，因此按 0.8em / 0em / 0.36em 换算成基线
//     偏移。
//   - 配色取 render.Theme：圆环用 ClusterStroke（上游是固定的
//     #DEDEDE，在深色主题下会刺眼），轴线用 LineStroke，轴标签与图例
//     文字用 LineText，标题用 NodeText，曲线与图例方块按顺序取
//     Palette（与上游的 cScale0..N 一一对应），因此深浅主题下都保持
//     可读。
//   - 条目数与轴数不一致的曲线会被跳过（与上游 drawCurves 一致），
//     不会报错。
//   - `ticks` 会被夹到 [1, 32]（上游只夹上界 32）。
//
// 未移植项：`radar:` 配置里的 useMaxWidth（只影响 HTML 尺寸）、
// `%%{init}%%` 与 front-matter 中的 config、themeVariables.radar 里的
// 逐项样式覆盖（axisColor、curveOpacity 等）。
package radar
