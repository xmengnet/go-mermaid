// Package journey 解析并绘制 Mermaid 的 user journey（用户旅程）图类型。
//
// 解析器对齐 mermaid@12.4.1 的 `user-journey/parser/journey.jison` 与
// `journeyDb.js`：
//
//	journey
//	  title <text>
//	  accTitle: <text>
//	  accDescr: <text>
//	  accDescr { <可跨多行> }
//	  section <name>
//	  <task>: <score>: <actor1>, <actor2> ...
//	  <task>: <score>
//
// 关键字 `journey`、`title`、`section`、`accTitle`、`accDescr` 大小写不敏感，
// 且 `title` / `section` 之后必须紧跟空白（与 jison 的 `"title"\s...`、
// `"section"\s...` 一致）。`%%`（非 `%%{`）与 `#` 都开启一条到行尾的注释，
// `;` 像换行一样终止一条语句，`%%{ ... }%%` 指令块会被整块跳过（本包不
// 解析其中的配置）。任务行以第一个冒号切分任务名与数据，数据再按冒号
// 切成「分值」与「责任人列表」，责任人以逗号分隔；多余的分段被忽略，
// 与上游 `taskData.substr(1).split(':')` 的行为一致。任务名、section 名
// 里不能出现冒号（上游词法同样禁止）。
//
// 与上游的两处有意收紧：分值必须是 0..5 之间的数字（上游用 `Number()`
// 静默接受任意值甚至 NaN），空的责任人名会被丢弃（上游会保留空串）。
// 两者都返回带 1 起始行号的 *ParseError，绝不 panic。
//
// 布局与渲染移植自 `journeyRenderer.ts` 与 `svgDraw.js` 的横向口径：
// 左侧是角色图例（去重后按字典序排列，与上游 `getActors` 一致），右侧
// 任务按声明顺序从左到右排成一行卡片；连续属于同一 section 的任务上方
// 画一条贯穿它们的色带，标题居中写在色带里（第一个 section 声明之前的
// 任务没有色带）；每张卡片的上边缘画一排责任人圆点（责任人很多时自动
// 缩小间距与半径，保证留在卡片内），卡片下方用 4-2 虚线连到分值区，
// 分值区按 0..5 六档、每档 30 像素排布，每档画一张表情（>3 微笑、
// <3 沮丧、=3 平嘴）并在右侧标出分值数字；卡片下方还有一条带箭头的
// 横向活动轴。卡片宽度由 text.Wrap / text.Measure 按当前主题字体实测
// 得到（默认 150，任务名过长时撑开），因此同一份源码在系统字体与估算器
// 下都不会重叠；角色很多时图例列会把画布高度撑高，不会溢出 viewBox。
//
// 配色取自 render.Theme：section 色带按声明顺序循环使用 th.Palette，
// 角色圆点从调色板第 4 个颜色起循环（避免与色带撞色），卡片与表情用
// th.NodeFill / th.NodeStroke / th.NodeText，连线与分值数字用 th.LineStroke。
// 色带上的文字按填充色亮度自动选择深色或白色，深色主题下依然可读。
//
// 本包支持的配置只有 Config.Padding；上游 JourneyDiagramConfig 的其余
// 字段（diagramMarginX/Y、leftMargin、width、height、taskMargin、
// taskFontSize、actorColours、sectionFills、sectionColours、textPlacement
// 等）与 `%%{init}%%` 指令、frontmatter 中的 config 均被忽略。没有任务的
// 空图返回 render.EmptySVG()。
package journey
