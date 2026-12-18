// Package swimlanes 解析并绘制 Mermaid 的 swimlane-beta（泳道图）图表。
//
// 它是 Mermaid 12.4.1 的 diagrams/swimlanes 与
// rendering-util/layout-algorithms/swimlanes 的纯 Go 移植。
//
// # 上游语义：flowchart 的布局变体
//
// 上游 swimlanesDiagram.ts 只有一行有效代码：它调用 flowchart 的
// createFlowDiagram 工厂，把 schema 里的 `swimlane.layout` 默认值换成
// 泳道布局引擎，再追加一条泳道样式。也就是说 swimlane-beta 复用
// flowchart 的**全部**语法、DB 与渲染器，只换布局。
//
// 本包照此实现：把 `swimlane-beta` 关键字换成 `flowchart`（方向与同一行
// 后续语句原样保留），再交给 flow.Parse 解析，因此节点形状、边类型、
// classDef/class/style/linkStyle、subgraph、`&` 多重边组等语法与
// flowchart 完全一致。改写不增删行，所以错误行号与作者看到的源码一一对应。
//
// # 泳道从哪里来
//
// 上游 lanes.ts 的 buildLaneModel 规定：
//
//   - **顶层 subgraph 是泳道**（Parent 为空的 subgraph）；
//   - **嵌套 subgraph 不是泳道**，它只是泳道里的一个普通盒子；
//   - 不属于任何 subgraph 的节点进入一条**合成泳道**
//     （上游 DEFAULT_SWIMLANE_ID = `__swimlane_default__`，标题为空）；
//   - 节点同时出现在多条泳道时，留在**第一条**声明它的泳道里
//     （flow 解析器同样是「先到先得」）；被它腾空的泳道按上游
//     dropLanesEmptiedBySharedNodes 删除，而作者显式声明为空的泳道保留。
//
// 因此 `swimlane-beta TD\n A --> B` 会得到一条合成泳道，里面装着 A 与 B。
//
// # 语法覆盖
//
// 与 flow 包完全一致（见 flow 包文档），另外：
//
//   - 头关键字 `swimlane-beta`（大小写不敏感），可带方向 TD/TB/LR/RL/BT，
//     缺省 TD。头之前允许空行、`%%` 注释与 `%%{init: ...}%%` 指令块。
//   - YAML front-matter 的 `title` 存入 Diagram.Title；源码里的
//     `title ...` 语句同样生效（front-matter 优先）。
//   - `%%` 注释、`<br>` 换行、`\n` 转义、HTML 实体都由 flow 解析器处理。
//   - 错误一律返回带 1 起始行号的 *ParseError，不会 panic。
//
// # 有意没做或只做数据保留的部分
//
//   - 上游的泳道布局是一套完整的 Sugiyama 流水线（环消除、lane-aware
//     分层、交叉最小化、正交布线、标签避让、自动泳道排序）。本包实现
//     其中「够用」的子集：最长路径分层 + 泳道内居中排布 + 三段正交
//     跨泳道布线。因此：
//   - 不做交叉最小化，同层节点顺序就是源码顺序；
//   - 不做边标签避让，标签落在最长一段的中点；
//   - 不做 `swimlane.automaticLaneOrdering`（上游默认也是关闭）；
//   - 不做 `swimlane.ignoreCrossLaneEdges` 开关：本包让跨泳道边也参与
//     分层，使同一 rank 的节点在各泳道之间横向对齐（泳道图要表达的
//     「阶段同步」），这与上游默认值 true 的行为不同；
//   - 不做上游的泳道配色槽位机制（`colorIndex` / `data-color-id`，由
//     `:::` 类名驱动），也不做 handDrawn（rough.js）外观，也不解析
//     `%%{init}%%` 里的主题配置；泳道配色改为按泳道顺序轮换 Palette。
//   - 嵌套 subgraph 只画一个虚线盒子加标题，不做 compound 布局；
//   - `useMaxWidth` 未建模：render.Doc 始终输出 `style="max-width:100%;"`。
//
// # 布局
//
// 泳道垂直于流向排布，与上游 phase4.coordinates.ts + lrTransform.ts 一致：
//
//   - **TD/TB**：泳道是纵向列，沿 X 依次排开；流向沿 Y 向下，标题带在
//     每列顶部（厚 36，上游 LANE_TITLE_BAND）。
//   - **LR/RL**：泳道是横向条带，沿 Y 依次堆叠；流向沿 X，标题带在
//     每条带左侧（宽 36），标题文字旋转 -90° 竖排。
//   - **BT/RL** 把流向轴取反，泳道顺序不变。
//
// 节点按最长路径分层得到 rank，同一 rank 的节点在流向轴上对齐；泳道内
// 同一 rank 的节点沿泳道轴居中排开。泳道沿流向的跨度取全部内容的并集
// （上游同样让每条泳道覆盖整幅图的流向范围），沿泳道轴的厚度取该泳道
// 最宽的一组加两侧 20 的内边距。
//
// 同泳道的边走直线；跨泳道的边从源节点朝目标泳道的一侧出边，沿两条
// 泳道之间的空隙走一段再进入目标节点，形成三段正交折线。
//
// # 配色
//
// 泳道边框与标题带取 render.Theme.Palette 的槽位色（按泳道顺序轮换），
// 泳道底色是该色的淡化版：浅色主题混白 88%，深色主题混黑 84%。标题
// 文字按底色相对亮度自动取深色或白色，因此浅色与深色主题都可读。
// 节点、边与标签沿用 Theme 的 NodeFill/NodeStroke/NodeText 与
// LineStroke/LineText/LineLabelBg，并允许 style/classDef 覆盖。
//
// 合成泳道没有标题，因此只画色带、不画标题带色块（那 36 单位留白）。
package swimlanes
