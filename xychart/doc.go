// Package xychart 解析并绘制 Mermaid 的 xychart-beta / xychart（XY 图）。
//
// 解析器对齐 mermaid@12.4.1 的 `xychart/parser/xychart.jison` 与
// `xychartDb.ts`：
//
//	xychart[-beta] [vertical|horizontal]
//	  title <text>
//	  accTitle: <text>
//	  accDescr: <text> | accDescr { <可跨多行> }
//	  x-axis <可选标题> [cat1, "cat 2", ...]
//	  x-axis <可选标题> <min> --> <max>
//	  y-axis <可选标题> <min> --> <max>
//	  bar    <可选标题> [v1, v2, ...]
//	  line   <可选标题> [v1 "标签", v2, ...]
//
// 头部关键字 `xychart` / `xychart-beta` 大小写不敏感，其后可跟方向标记
// `vertical`（默认）或 `horizontal`。语句顺序不限，`title` / `accTitle` /
// `accDescr` 可以出现在任意位置；同一行可以用分号写多条语句。`%%` 开启
// 一条到行尾的注释（引号内的 `%%` 不算），`%%{ ... }%%` 指令块会被整块
// 跳过（本包不解析其中的配置）。开头 YAML front-matter 由
// diagram.StripFrontmatter 剥离，其中的 title 存进 Diagram.Title，正文的
// `title` 语句会覆盖它。
//
// 轴与数据的推导顺序与上游 xychartDb 一致：
//   - 未声明 x 轴时，首个数据序列把 x 轴定为 linear 范围 [1, len]；
//   - band 轴会截断超出类别数的数据，避免出现没有标签的柱子/折线点；
//   - 未显式声明 y 轴范围时，y 轴范围是所有可见数据的最小/最大值，并随
//     后续序列继续扩张；显式声明后不再被数据扩张。
//
// 所有错误都返回带 1 起始行号的 *ParseError，解析器不会 panic。
//
// 与上游词法相比有两处放宽：裸文本标题允许包含空格（上游只接受单个
// token，多词标题必须加引号），band 轴里带空格的裸类别保留空格（上游会
// 把相邻 token 直接拼接）。
//
// 渲染器移植自 `chartBuilder/` 的布局口径（Orchestrator、BaseAxis、
// ChartTitle、ChartLegend、BarPlot、LinePlot）：画布默认 700×500，绘图区
// 先按 plotReservedSpacePercent（默认 50%，夹在 30..100）预留，再把剩余
// 空间依次分给标题、x 轴、y 轴与图例，最后把富余空间还给绘图区。纵向图
// 表是「标题在上、x 轴在下、y 轴在左、图例在右」，横向图表是「标题在上、
// x 轴在左、y 轴在上、图例在右」。数值轴刻度按 d3-array 的
// ticks(start, stop, 10) 规则生成（1/2/5×10^n 步长），band 轴刻度就是
// 类别列表；band 轴的位置等价于 d3 scaleBand 在 paddingInner=1、
// paddingOuter=0、align=0.5 时的取值。存在柱状序列时，类别轴两端的
// outerPadding 会撑到半个柱宽，避免首尾柱子被裁掉。
//
// 绘制顺序是「背景 → 标题 → 网格线 → 绘图区 → 图例 → 坐标轴」。柱状是
// rect，折线是 path，折线数据点是 circle，坐标轴与刻度是 path，文字是
// text；输出只使用 render 包的保守 SVG 子集，不含 filter、foreignObject、
// style、marker、clipPath 或 use。
//
// 配色全部取自 render.Theme：标题与轴标题用 th.NodeText，刻度文字与图例
// 文字用 th.LineText，轴线与刻度线用 th.LineStroke，网格线用
// th.ClusterStroke，数据序列按声明顺序取 th.Palette（与上游
// plotColorPalette 一一对应），th.Background 非空时先铺一层底色。因此
// 深浅主题下文字与数据都保持可读。
//
// 与上游的差异（都只涉及配色、文字排版与保守 SVG 子集）：
//   - 上游用 dominant-baseline 的 middle / text-before-edge 摆放文字，本库
//     的 render.Text 只有基线，因此按 0.36em / 0.8em 换算成基线偏移。
//   - 上游的轴线横跨「预留空间」，可能比绘图区短；本库把轴线夹到绘图区
//     边界，使轴线、刻度与数据严格对齐。
//   - 上游不画网格线，本库在数值轴每个刻度处补一条浅色网格线。
//   - 上游折线不画数据点，本库在每个折线数据点补一个半径 2.5 的小圆点。
//   - 上游的默认 plotColorPalette 是浅色系（#FFF4DD 等），在浅色背景上
//     几乎不可见；本库改用 render.Theme 的调色板。
//   - band 轴里带空格的裸文本（`[cat2 asdf]`）上游会拼成 `cat2asdf`，
//     本库保留空格。
//   - band 轴数据少于类别数时，上游会为缺失的类别生成 NaN 坐标，本库直接
//     跳过这些点。
//
// 未移植项：`%%{init}%%` 与 front-matter 中的 config、themeVariables.xyChart
// 的逐项颜色覆盖、useMaxWidth（只影响 HTML 尺寸）、markdown 文本的富文本
// 渲染（反引号加引号包裹的形式只去掉外层包装，按纯文本绘制）。
package xychart
