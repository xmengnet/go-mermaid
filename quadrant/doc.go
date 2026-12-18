// Package quadrant 解析并绘制 Mermaid 的 quadrantChart（象限图）类型。
//
// 解析器对齐 mermaid@12.4.1 的 `quadrant-chart/parser/quadrant.jison` 与
// `quadrantDb.ts`：
//
//	quadrantChart
//	  title <text>
//	  accTitle: <text>
//	  accDescr: <text>
//	  accDescr { <可跨多行> }
//	  x-axis <left> --> <right>
//	  y-axis <bottom> --> <top>
//	  quadrant-1 <text>          %% 右上
//	  quadrant-2 <text>          %% 左上
//	  quadrant-3 <text>          %% 左下
//	  quadrant-4 <text>          %% 右下
//	  classDef <name> <key: value, ...>
//	  <label>[:[::<class>]]: [x, y] [key: value, ...]
//
// 关键字 `quadrantChart`、`title`、`x-axis`、`y-axis`、`quadrant-1..4`、
// `classDef`、`accTitle`、`accDescr` 大小写不敏感，且关键字之后必须紧跟
// 空白（与 jison 的 `" "*"x-axis"" "*` 等规则一致）。`%%`（非 `%%{`）
// 开启一条到行尾的注释，`%%{ ... }%%` 指令块会被整块跳过（本包不解析其中
// 的配置）。标签可以用双引号包起来，“ "`...`" “ 形式还会去掉反引号。
// `x-axis` / `y-axis` 缺少右端时，上游会把 ` ⟶ ` 追加到左端标签后面，
// 本包保持一致。
//
// 数据点的坐标必须是 0..1 之间的数字（上游词法只接受 `0`、`0.xxx` 与
// `1`，本包放宽为任意 0..1 的浮点数）。点样式支持 radius、color、
// stroke-color、stroke-width 四个键，取值校验与上游
// `quadrantDb.parseStyles` 一致（radius 为数字、颜色为 3/6 位十六进制、
// 线宽为 `10px` 形式），其余键与非法取值都返回带 1 起始行号的
// *ParseError，绝不 panic。样式优先级为「点上的直接样式 > classDef 类
// 样式 > 主题」。
//
// 布局与渲染移植自 `quadrantBuilder.ts` 与 `quadrantRenderer.ts`：画布默认
// 500×500 的正方形，标题占顶部一条带，x 轴标签占一条横带（图中有数据点
// 时强制放在方框下方，否则按 Config.XAxisPosition 放在上方），y 轴标签
// 占一条竖带并逆时针旋转 90 度；象限方框按 2×2 等分，外框 2 像素、内部
// 十字分割线 1 像素。没有数据点时象限标题居中，有点时贴在象限顶边。
// 数据点按 x 映射到方框左→右、y 映射到方框下→上（y=1 在最上方），点标签
// 默认画在点下方，靠近画布底边时翻到点上方，并夹在画布左右边界内。
//
// 配色取自 render.Theme：四个象限的填充色由 th.Palette 首色向背景色
// （th.Background，未设置时按深浅主题取白/深灰）逐级混合出四档浅色，
// 保证 th.NodeText 在两种主题下都清晰可读；数据点用 th.Accent，外框用
// th.NodeStroke、内部分割线用 th.LineStroke，标题与标签用 th.NodeText。
//
// 本包支持的配置是 Config 里的字段（对应上游 QuadrantChartConfig 的
// 同名项）；`%%{init}%%` 指令与 frontmatter 中的 config 均被忽略。
// 画布过小时象限方框会被夹到最小 20 像素并保证不越出画布。
package quadrant
