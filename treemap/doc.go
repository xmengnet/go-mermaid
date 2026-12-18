// Package treemap 解析并绘制 Mermaid 的 treemap（矩形树图）图表。
//
// 它对应 mermaid@12.4.1 的 diagrams/treemap：parser.ts / utils.ts
// （行缩进 → 层级树）、db.ts（classDef 样式表）、renderer.ts
// （d3-hierarchy 的 treemap + squarify 矩形切片、段标题、叶子标签与数值
// 排版）。所有绘制都走 render 包的保守 SVG 子集，不使用 foreignObject、
// clipPath、filter、marker 或内联样式表。
//
// # 语法覆盖
//
// 解析器对齐 treemap.langium：
//
//	treemap-beta            %% 或 treemap，关键字大小写不敏感
//	  title <text>
//	  accTitle: <text>
//	  accDescr: <text>
//	  accDescr { <可跨多行> }
//	  "Section"             %% 只有引号名字 → 段（可带子节点）
//	  "Section":::cls       %% 段 + classDef 选择器
//	  "Leaf": 12            %% 冒号或逗号分隔的数值 → 叶子
//	  "Leaf", 12:::cls      %% 叶子 + classDef 选择器
//	  classDef cls fill:red,color:blue,stroke:#FFD600;
//
// 层级由行首缩进（空格与 tab 各计 1）决定，与上游 buildHierarchy 一致：
// 缩进更深的行挂到最近的、缩进更小的段之下；叶子节点不会成为后续行的
// 父节点。数值允许逗号、下划线、前导/尾随小数点（对齐 NUMBER2）。`%%`
// 开启一条注释（整行或行尾，引号内的 `%%` 不算注释）；`%%{ ... }%%`
// 指令块会被整块跳过。front-matter 里的 title 存入 Diagram.Title，正文
// 的 `title` 语句会覆盖它。语法错误一律返回带 1 起始行号的 *ParseError，
// 不会 panic。
//
// 未覆盖：`%%{init}%%` 指令与 front-matter 中的 config 均被忽略（本包
// 只认 Config 结构体里的字段）；上游 TreemapDiagramConfig 的
// borderWidth、labelFontSize、valueFontSize、useMaxWidth 等未移植；
// 上游用 clipPath 裁剪越界文字，本包改为按可用宽度截断（省略号）或直接
// 不画，因此不会出现被裁一半的字。
//
// # 布局
//
// 布局移植自 renderer.ts 的 d3 treemap：画布默认 960 x 500（Config.Width
// / Height），四周留 8 单位外边距，有标题时顶部再留 30 单位。每个段先按
// paddingTop = 段表头高度(25) + 段内边距(10)、左右下各留段内边距(10)
// 收缩出内容区，再用 squarify 矩形切片（Bruls 等人的贪心分行算法）把
// 子节点按子树数值之和的比例铺满内容区；相邻兄弟之间留 Config.Padding
// 的缝。全图数值总和为 0 时退回等权布局，避免出现零尺寸的整张图。
//
// # 配色
//
// 段按名字首次出现的顺序从 render.Theme.Palette 取色（等价于上游
// scaleOrdinal），叶子继承最近祖先段的颜色，没有段祖先的顶层叶子用自己
// 的名字取色。段底、段表头、叶底分别以 60% / 78% / 30% 的不透明度与画布
// 底色混合（等价于上游 fill-opacity 0.6 / 0.3），描边取同色加深。文字
// 颜色按混合后底色的 WCAG 对比度自动选深色或白色，保证深浅主题都可读；
// classDef 的 fill / stroke / color / stroke-width 会覆盖上述默认值。
package treemap
