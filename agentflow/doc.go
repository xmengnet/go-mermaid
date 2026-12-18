// Package agentflow 是 Mermaid 12.4.1 `agentflow` / `agentflow-beta` 图类型的
// 纯 Go 移植：解析器在 parse.go（对应上游 parser/agentflow.jison 与
// agentflowDb.ts），形状表在 shapes.go（对应 shapes.ts），渲染器在 render.go
// （对应 renderer.ts 与 rendering-util 的节点/边绘制）。
//
// 管线是：
//
//	Parse → 量标签（text）→ 折叠容器归一 → dagre 复合布局 →
//	绘制容器、边、边标签、容器标题、节点（render.Doc）
//
// 输出只使用保守 SVG 子集：rect、circle、ellipse、path、polygon、polyline
// 与 text，没有 filter、foreignObject、style、marker、clipPath 或 use，
// 因此同一份标记在浏览器、canvas 工具包与离屏光栅化器里画出来一致。
//
// # 已覆盖的语法
//
// 头部与全局：
//
//   - `agentflow` / `agentflow-beta`，可带方向 TB、TD、BT、LR、RL；
//   - `direction TB` 这类独立语句；
//   - frontmatter 的 `title`（存进 Diagram.Title）；
//   - `%%` 注释（引号内与 `@{ ... }` 块内的 `%%` 是正文）；
//   - `accTitle:`、`accDescr:` 与多行 `accDescr { ... }`，渲染成 SVG 的
//     `<title>` / `<desc>`。
//
// 节点：
//
//   - 裸 id、`id["label"]`、`id(label)`、`id((label))`、`id(((label)))`、
//     `id([label])`、`id[[label]]`、`id[(label)]`、`id{label}`、`id{{label}}`、
//     `id>label]`、`id[/label/]`、`id[\label\]`、`id[/label\]`、`id[\label/]`、
//     `id(-label-)`、`id[|field:value|label]`；
//   - `id@{ ... }` 元数据块，单行逗号分隔与多行块两种写法都支持，
//     行尾逗号会被忽略；
//   - 形状别名 `task`、`tool`、`input`、`decision`、`refdoc`、`action`、
//     `round`，以及全部规范形状名；
//   - `label` 元数据覆盖标签，`<br/>` 换成换行，引号或反引号包裹的标签
//     会被剥掉外壳。
//
// 边：
//
//   - `-->`（sequence）、`-.-`（reference）、`--x`（failure）；
//   - `a -- label --> b`、`a -- label --x b`、`a -->|label| b`；
//   - 链式 `a --> b --> c`；
//   - 边 id `a e1@--> b`，随后 `e1@{ instruction: "..." }` 把元数据挂到边上；
//   - `a & b --> c` 的多源分组。
//
// 容器与连接器：
//
//   - `flow id["title"] ... end`，可任意嵌套，也可匿名（`flow ... end`）；
//   - `global ... end`：块内节点留在顶层，不被外层 flow 收编；
//   - `connector id["title"]`，随后 `id@{ ... }` 配置它；
//   - `@{ view: collapsed }` 把容器折叠成单个节点，跨边界的边改接到它上面。
//
// 样式：
//
//   - `style id fill:#f9f,stroke:#333`；
//   - `classDef name ...` 与 `class id1,id2 name`；
//   - `linkStyle 0,1 ...` 与 `linkStyle default ...`。
//
// # 未覆盖的语法
//
//   - `click` / `call` / `href` 交互语句：解析时记一条警告后忽略，
//     不生成事件处理器（渲染器本来也不输出 href 类属性）。
//   - 元数据的嵌套结构：只保留扁平键值，嵌套块会被拆成同级键；
//     YAML 列表、锚点与多文档同样不支持。
//   - 上游的 ELK 布局与容器级 `algorithm` 元数据：本移植固定用 dagre。
//   - 边元数据 `curve`、`animate`、`animation`：会保存进 Edge.Metadata，
//     但不参与绘制（曲线固定为圆角折线）。
//   - 图标与图片形状（`icon`、`img`）以及 `w`、`h` 尺寸元数据。
//   - 上游 v0.8.1 的语义校验：`vertexKind` 只按形状推导，不做 metadata
//     适用性、containment 违规与 capability 评估；`getSemanticModel()` /
//     `getDiagnostics()` 的投影由 Diagram 结构体直接暴露，没有单独的
//     语义视图。
//   - 上游 v0.8.1 把 circle、ellipse、stadium、cylinder、trapezoid、
//     doublecircle、odd、lean_left 等形状列为 removed，解析后降级成
//     roundedRect 并报 SHAPE_REMOVED。本移植保留这些形状的几何渲染，
//     只在 Diagram.Warnings 里记一条提示——旧图能照原样读出来。
//
// # 布局
//
// 布局用仓库内的 dagre 包，容器是真正的 compound 节点，所以布局会为
// 容器边框与标题预留空间。默认间距对齐上游 agentflow 配置：节点间距 50、
// 层间距 50、四周留白 8；边间距取 dagre 默认的 20（它同时决定同级容器之间
// 的间隙），标签折行宽度 200px。
//
// 折叠容器会变成单个节点参与布局，其成员不单独摆放，跨边界的边改接到
// 折叠节点上——与上游 collapsedGroup 的行为一致。
//
// 容器也可以当边端点（`flowA --> flowB`）。dagre 的 cluster 不是可连线的
// 顶点，所以这类边不参与布局，而是在布局完成后按两个盒子的边框直接连一条
// 直线；箭头在短线段上会自动缩小，避免盖满整条线。
//
// # 配色
//
// 节点按语义类别取调色板槽位（tool 0、task 1、decision 2、input 3、
// refdoc 4、connector 5、action 6，对应上游 colorSlots.ts 的 KIND_SLOT），
// 槽位颜色与主题底色按 22% 混合成实色填充，描边用槽位原色。这样 tool 在
// 任何图里都是同一种颜色，插入节点不会让别的节点换色。
//
// 容器从第 7 个槽位起循环取色，与主题 ClusterFill 按 12% 混合，保证容器
// 边框不会和它内部的节点撞色。
//
// 边按语义区分：sequence 是实线加箭头，reference 是虚线无端点标记，
// failure 是实线加叉号。所有颜色都来自 render.Theme 的字段与 Palette，
// 深浅主题下文字都保持可读。
//
// 作者显式写的 `style` / `classDef` 会覆盖上面的配色（与 Mermaid 一致），
// 那种情况下对比度由作者自己负责。
package agentflow
