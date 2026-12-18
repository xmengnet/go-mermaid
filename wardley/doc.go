// Package wardley 解析并绘制 Mermaid 的 Wardley 地图（关键字 `wardley-beta`）。
//
// 解析器对齐 mermaid@12.4.1 的 `wardley.langium` 与 `wardleyParser.ts`：
//
//	wardley-beta
//	  title <text>                    %% 也接受 frontmatter 里的 title
//	  accTitle: <text>
//	  accDescr: <text> | accDescr { <可跨多行> }
//	  size [width, height]            %% 画布像素尺寸，默认 900x600
//	  evolution Stage1 -> Stage2 -> ...   %% 支持 Name@boundary 与 "A / B" 双标签
//	  anchor Name [visibility, evolution]
//	  component Name [visibility, evolution] [label [dx, dy]] [(decorator)] [inertia|(inertia)]
//	  pipeline Parent { component Name [evolution] [label [dx, dy]] ... }
//	  note "text" [visibility, evolution]
//	  annotations [x, y]              %% 注解文本框的左上角位置
//	  annotation 1,[x, y] "text"
//	  accelerator Name [x, y]
//	  deaccelerator Name [x, y]
//	  源 -> 目标 [; 标签]              %% 见下
//	  evolve Name targetEvolution
//
// 坐标一律是 `${visibility}, ${evolution}`：可见度（Y 轴，0 表示基础设施、
// 1 表示用户可见）在前，演化程度（X 轴，0 表示起源、1 表示商品化）在后。
// 与上游一致，值落在 0..1 时按比例换算成 0..100，大于 1 时直接当作 0..100
// 的百分比；超过 100 会报错（带 1 起始行号）。名称可以是带引号的字符串，
// 也可以是不带引号的名称（允许空格、括号与连字符，如 `real-time processing`）。
// 上游语法里 `anchor` / `component` / `note` / `accelerator` / `deaccelerator`
// 的坐标只接受小数（`WARDLEY_NUMBER`），本包额外接受整数写法（`[1, 0]`），
// 属于对上游的宽松超集。
//
// 支持的上游装饰器：`(inertia)` / 裸 `inertia`、`(build)`、`(buy)`、
// `(outsource)`、`(market)`；`label [dx, dy]` 给出标签相对节点的偏移。
//
// 链接语法（对齐 `Link` 规则）：
//
//	A -> B            A --> B            A -.-> B（虚线）
//	A +> B            前向流动             A +< B（反向流动）
//	A +<> B           双向流动             A +'text'> B（带标签的流动）
//	A -> B; 标签      行尾分号后是标签
//
// 流动方向优先取自端口记号，其次取自箭头记号；箭头内嵌标签优先于 `;`
// 标签。链接端点先按 ID 精确匹配，再按标签匹配（因此可以用标签指向
// pipeline 里的合成节点）。
//
// 解析阶段会拒绝：缺少 `wardley-beta` 头、未知语句、畸形语句、
// 坐标越界、`pipeline` 引用不存在的组件、以及未闭合的 `pipeline` 块。
// 所有错误都是带 1 起始行号的 *ParseError。
//
// 未覆盖的上游语法/特性：
//
//   - `trend`（`Component -.- (x, y)`）只存在于文档，上游语法里没有对应规则；
//     这里只支持 `evolve`。
//   - `%%{init: ...}%%` 指令块会被跳过，其中的配置不生效；frontmatter 里的
//     `config` 同样被忽略。
//   - 上游 `WardleyDiagramConfig` 的 `showGrid`（默认 false）、`useMaxWidth`、
//     `nodeRadius`、`nodeLabelOffset`、`axisFontSize`、`labelFontSize` 等配置
//     不可调，渲染器固定使用上游默认值；`size` 只能改画布宽高。
//   - 上游 `WardleyAxesConfig` 的 `xLabel` / `yLabel` 语法里没有入口，
//     渲染器固定画 "Evolution" 与 "Visibility"。
//   - `evolve` 指向不存在的组件时静默跳过（同上游 `node?.y !== undefined`
//     的判断），不报错。
//
// 布局与配色（移植自 `wardleyRenderer.ts`）：
//
//   - 画布默认 900x600，四周留白 48；横轴是演化（左 0 右 1），纵轴是
//     可见度（下 0 上 1）。演化阶段默认 Genesis / Custom Built / Product /
//     Commodity，等宽四列，每个阶段画一条竖向虚线分隔线；`evolution`
//     里用 `@` 给出边界时按边界分列。
//   - 节点半径 6，pipeline 父节点画成 9.6 见方的方块并被移到 pipeline
//     包围盒中心上方；pipeline 子节点与父节点同高，按 X 排序后用虚线相连，
//     外面套一个圆角细框。
//   - 链接是直线，箭头用实心小三角（不依赖 SVG marker）；`evolve` 画成
//     指向目标演化位置的虚线箭头；双向/反向流动在起点也画箭头。
//   - 策略装饰器画在节点后面：build 浅色圆、buy 中灰圆、outsource 深灰圆、
//     market 则是外圆加三个小圆组成的三角；`inertia` 是节点右侧的粗竖线。
//   - 注解是半径 10 的圆加编号，`annotations [x, y]` 给出文本框位置（会
//     被夹在图内），文本按编号排序；便签是粗体小字；加速/减速剂是
//     60x30 的粗箭头加下方文字。
//   - 颜色全部来自 render.Theme：背景用 `th.Background`（空时浅色用
//     #ffffff、深色用 #0d1117），节点填充/描边/文字用 `th.NodeFill` /
//     `th.NodeStroke` / `th.NodeText`，坐标轴与连线用 `th.LineStroke`，
//     标签用 `th.LineText` / `th.NodeText`，演化箭头用 `th.Palette` 的
//     红色位（回退到 `th.Accent`），策略覆盖圆由 `th.NodeFill` 与
//     `th.NodeStroke` 混色得到。深浅主题都保证文字与底色有足够对比。
package wardley
