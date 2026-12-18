// Package c4 解析并绘制 Mermaid 的 C4 图族。
//
// 它对齐 mermaid@12.4.1 的 `diagrams/c4/`：`c4Diagram.jison`（语法）、
// `c4Db.ts`（解析期数据）与 `c4Renderer.ts` / `svgDraw.ts` / `c4ShapeAdapter.ts`
// （网格布局、文字、配色）。五种图（C4Context、C4Container、C4Component、
// C4Dynamic、C4Deployment）共用同一套元素/边界/关系语法，只是默认边界类型与
// 渲染侧重不同，本包把它们解析到同一份 Diagram 模型里。
//
// # 五种图
//
//   - C4Context：人、软件系统与外部系统，通常配 `Enterprise_Boundary` /
//     `System_Boundary` 划分企业与系统边界。
//   - C4Container：在系统边界内展开容器（`Container` / `ContainerDb` /
//     `ContainerQueue`），常配 `Container_Boundary`。
//   - C4Component：在容器边界内展开组件（`Component` / `ComponentDb` /
//     `ComponentQueue`）。
//   - C4Dynamic：与 C4Component 同构，但关系标签在渲染时按声明顺序加
//     `序号: ` 前缀（对齐 `drawRels` 里的 `i + ': ' + label`）。
//   - C4Deployment：用 `Deployment_Node` / `Node` / `Node_L` / `Node_R` 表达
//     部署节点，节点内再放容器或系统。
//
// 语法覆盖（关键字保留上游拼写，大小写敏感）：
//
//	C4Context | C4Container | C4Component | C4Dynamic | C4Deployment
//	title <text>
//	accTitle: <text>            %% 与上游一致，同时写入 Title（当作图表标题）
//	accDescr: <text>
//	accDescr { <可跨多行> }
//	accDescription <text>
//	direction TB|BT|RL|LR       %% 对应 jison 的 `.*direction\s+X` 规则
//	%% 注释                     %% 整行或行尾；`%%{ ... }%%` 指令块整块跳过
//
//	%% 元素（20 个关键字，字段位置对齐上游）
//	Person(alias, label, ?descr, ?sprite, ?tags, $link)
//	Person_Ext(...)
//	System(alias, label, ?descr, ?sprite, ?tags, $link)
//	SystemDb | SystemQueue | System_Ext | SystemDb_Ext | SystemQueue_Ext(...)
//	Container(alias, label, ?techn, ?descr, ?sprite, ?tags, $link)
//	ContainerDb | ContainerQueue | Container_Ext | ContainerDb_Ext | ContainerQueue_Ext(...)
//	Component(alias, label, ?techn, ?descr, ?sprite, ?tags, $link)
//	ComponentDb | ComponentQueue | Component_Ext | ComponentDb_Ext | ComponentQueue_Ext(...)
//
//	%% 边界（块体必须用 { ... } 包住，`{` 可在同一行或下一行）
//	Boundary(alias, label, ?type, ?tags, $link)
//	Enterprise_Boundary(alias, label, ?tags, $link)      %% type 固定为 ENTERPRISE
//	System_Boundary(alias, label, ?tags, $link)          %% type 固定为 SYSTEM
//	Container_Boundary(alias, label, ?tags, $link)       %% type 固定为 CONTAINER
//	Deployment_Node | Node | Node_L | Node_R(alias, label, ?type, ?descr, ?sprite, ?tags, $link)
//
//	%% 关系（同一对端点只保留一条，后写的覆盖字段，对齐 addRel）
//	Rel(from, to, label, ?techn, ?descr, ?sprite, ?tags, $link)
//	BiRel | Rel_Up | Rel_U | Rel_Down | Rel_D | Rel_Left | Rel_L | Rel_Right | Rel_R | Rel_Back(...)
//	RelIndex(index, from, to, label, ?tags, $link)      %% 去掉 index 后按 Rel 的位置槽位映射
//
//	%% 样式与布局
//	UpdateElementStyle(elementName, ?bgColor, ?fontColor, ?borderColor, ?shadowing,
//	                  ?shape, ?sprite, ?techn, ?legendText, ?legendSprite)
//	UpdateRelStyle(from, to, ?textColor, ?lineColor, ?offsetX, ?offsetY)
//	UpdateLayoutConfig(?c4ShapeInRow, ?c4BoundaryInRow)
//
// 参数既可按位置书写，也可用具名的 `$key="value"` 形式；具名参数无论落在哪个位置槽位，
// 都按名字写进对应字段（对齐上游 assignAttributes 的语义）。`Boundary` 系列里
// `System_Boundary` / `Container_Boundary` / `Enterprise_Boundary` 与上游一样把
// 自身类型插在第 3 个参数位（`splice(2, 0, kind)`），因此显式给出的 `$type` 会
// 落到其后的槽位——具名参数仍然按 `type` 生效，位置参数则会变成 `tags`。
// 文字中的 `<br>` / `<br/>` 按换行处理。
//
// # 布局口径
//
// 布局移植自 `c4Renderer.ts` 的网格（非 dagre）：每个容器（根或边界）先按
// `c4ShapeInRow`（默认 4）把直属元素排成行，再按 `c4BoundaryInRow`（默认 2）
// 把子边界排成行，子边界在自己的盒子里完整递归排布；边界盒子的标题区（label、
// `[type]`、descr）留在顶部，其余空间装内容并留内边距。行内元素顶对齐、列间距固定，
// 因此同一容器的子元素互不重叠，子边界要么互相分离、要么被父边界完整包住。
// 关系不参与布局：它从端点盒子中心连向另一端点，按矩形边界裁出端点，画一条直线并
// 带实心箭头（`BiRel` 与 `Rel_Back` 按上游规则在一端或两端加箭头）；标签（含
// `[techn]` 第二行）画在两盒中点，带圆角底板避免压线，`$offsetX/$offsetY` 只平移标签。
// `C4Dynamic` 的关系标签按上游加 `序号: ` 前缀。
//
// # 配色口径
//
// 元素底色取自 `render.Theme.Palette`（person 取 [0]、system 取 [1]、
// container 取 [2]、component 取 [3]，按长度取模）；`external_*` 元素再与
// `Theme.ClusterFill` 混合 55% 做「外部」弱化。边框由底色压暗 25% 得到，
// 文字色在 `#ffffff` 与 `#1a1f24` 之间按 WCAG 相对亮度选对比度更高的那个，
// 所以深浅主题都保持可读。边界用 `ClusterFill` / `ClusterStroke` / `ClusterText`，
// 关系线用 `LineStroke`、关系标签用 `LineText` 配 `LineLabelBg` 底板；`Background`
// 非空时铺满整张画布。`UpdateElementStyle` 的 `$bgColor` / `$fontColor` /
// `$borderColor` 与 `UpdateRelStyle` 的 `$textColor` / `$lineColor` 覆盖上述默认值。
// 这些主题字段为空时回落到 `render.DefaultTheme(th.Dark)` 的取值。
//
// # 图标
//
// 不依赖图标字体、sprite 或外链图片：每个元素左侧画一个简单几何占位图标——
// person 是头+肩，`*_db` 是圆柱，`*_queue` 是带横线的管子，component 是带两个
// 凸耳的方框，其余是双线圆角方框；`$shape` / `$sprite` / `$tags` 里的
// `person` / `box` / `rounded` / `cylinder` / `database` / `db` / `queue` /
// `pipe` / `component` 可以覆盖默认图标。元素文字依次是 label（加粗）、
// `[Stereotype]` 或 `[Stereotype: techn]`（如 `[Software System: Java]`）、descr。
//
// # 未移植项与已知差异
//
//   - 图标集、Sprite（`$sprite` 只影响图标形状）、图片、`$link` 可点击链接、
//     `$tags` 样式类与图例（legend）都不绘制，只解析进模型；上游的
//     `AddElementTag` / `AddRelTag` 与自定义标签/皮肤参数同样未实现。
//   - `$shadowing` 只解析不绘制（不生成 filter，保持保守 SVG 子集）。
//   - `UpdateElementStyle` 的 `$legendText` / `$legendSprite` 只解析不绘制。
//   - 自动折行固定开启（按约 200 像素宽），不读取 `%%{init}%%` 或 front-matter
//     里的 `c4.wrap` / 字号 / 配色等 `C4DiagramConfig` 配置；只认
//     `UpdateLayoutConfig` 设置的行数。
//   - 上游模型里的虚拟根边界 alias `global` 在本包里由「`Parent == ""`」表示，
//     `Diagram.Boundaries` 不包含这个虚拟边界，因此 `len(Boundaries)` 比上游少 1。
//   - 上游在渲染期遇到未定义的关系端点会抛异常，这里 `Render` 返回 error；
//     解析期不做引用校验。
//   - 布局是自研的确定性网格：上游 `Bounds.insert` 的 `margin*2` 行距与
//     `nextLinePaddingX` 近似值未逐像素复刻，`Rel_Up/Rel_Down/Rel_Left/Rel_Right`
//     的方向提示不影响连线（上游也只按网格位置画线）。
//   - 布局不修改 `Diagram`（没有 X/Y/Width/Height 回写），尺寸只在渲染内部计算。
package c4
