// Package timeline 解析并绘制 Mermaid 的 timeline 图类型。
//
// 解析器对齐 mermaid@12.4.1 的 `timeline.jison` 与 `timelineDb.js`：
//
//	timeline [LR|TD]
//	  title <text>
//	  accTitle: <text>
//	  accDescr: <text>
//	  accDescr { <可跨多行> }
//	  section <name>
//	  <period> : <event> : <event> ...
//	           : <event>          %% 续行，把事件追加到上一个 period
//	  <period>                    %% 只有 period、没有事件
//
// 关键字 `timeline`、`LR`、`TD`、`title`、`section`、`accTitle`、`accDescr`
// 大小写不敏感。`%%` 开启一条注释（整行或行尾）；以 `#` 开头的行同样
// 视为注释；`%%{ ... }%%` 指令块会被跳过（本包不解析其中的配置）。
// period 与事件之间的第一个冒号之后必须是空白或行尾（对齐 jison 的
// `":"\s(?:...)+`，行尾冒号用来表达空事件）；事件文本内部的冒号只有
// 后跟空白或行尾时才拆成下一个事件，因此 `http://`、`12:30` 等文本
// 不会被拆开。一个 period 可以没有事件，事件文本也可以是空字符串
// （空事件会保留在模型里并画成一个空卡片）。`<br>` / `<br/>` 在事件与
// section 标题里作为强制换行保留给渲染器处理。
//
// 布局与渲染移植自 `timelineRenderer.ts`（横向版本）与 `svgDraw.js`：
// period 按声明顺序从左到右排成列，列宽由 text.Wrap / text.Measure 按
// 当前主题字体实测得到（单列文本折行上限约 180 像素）；section 画成
// 贯穿其全部列的一整条有色色带，标题居中写在色带里；period 标签是色带
// 下方的圆角卡片；事件卡片按最大事件数逐行堆叠，同一行在不同列之间
// 顶对齐、等高且互不重叠。列与事件之间用虚线连接，底部画一条带箭头
// 的横向时间轴，标题画在顶部。
//
// 配色取自 render.Theme.Palette 并循环使用：有 section 时每个 section
// （以及其下的 period 与 event）共享一个颜色；没有 section 时默认每列
// 各取一个颜色，Config.DisableMulticolor 为 true 时全部改用第一个颜色。
// 卡片与色带上的文字颜色按填充色亮度自动选择深色或白色，保证深色主题
// 下依然可读；标题、坐标轴与连接线的颜色取自主题的 NodeText / LineStroke。
//
// 本包支持的配置只有 Config 里的 DisableMulticolor 与 Padding；上游
// TimelineDiagramConfig 的其余字段（leftMargin、width、height、boxMargin、
// taskFontSize、taskFontFamily、textPlacement、useMaxWidth 等）与
// `%%{init}%%` 指令、frontmatter 中的 config 均被忽略。`timeline TD`
// 的方向会被解析并保存到 Diagram.Direction，但
// `timelineRendererVertical.ts` 的垂直布局尚未移植，所有方向目前都按
// 横向时间轴绘制。没有 period 也没有 section 的空图会返回
// render.EmptySVG()；语法错误一律返回带 1 起始行号的 *ParseError。
package timeline
