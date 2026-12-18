// Package treeview 解析并绘制 Mermaid 的 treeView（目录树）图表。
//
// 它对应 mermaid@12.4.1 的 diagrams/treeView：parser.ts / db.ts（缩进 →
// 层级树）、boxDrawingPreprocessor.ts（盒线输入 → 缩进）、renderer.ts
// （逐行缩进、连接线、图标与描述列）。所有绘制都走 render 包的保守 SVG
// 子集，不使用 foreignObject、clipPath、filter、marker 或内联样式表。
//
// # 语法覆盖
//
// 解析器对齐 treeView.langium：
//
//	treeView-beta           %% 也接受 treeview，关键字大小写不敏感
//	  title <text>
//	  accTitle: <text>
//	  accDescr: <text>
//	  accDescr { <可跨多行> }
//	  src/                  %% 名字末尾带 / → 目录
//	  index.js              %% 裸名字（可含空格，直到注解标记）
//	  "my file.js"          %% 引号名字（单/双引号）
//	  App.tsx :::highlight icon(logos:react) ## main component
//
// 层级由行首缩进（空格与 tab 各计 1）决定，与上游 db.ts 的 addNode 一致：
// 缩进更深的行挂到最近的、缩进更小的节点之下，任何节点都可以成为后续行
// 的父节点。注解可以任意顺序出现：`:::className` 应用 CSS 类（内置
// `highlight` 会画高亮背景），`icon(name)` 指定图标，`## ...` 是行内描述
// （吞掉行尾剩余内容）。`%%` 开启一条注释（整行或行尾，引号内与 `##`
// 描述内的 `%%` 不算注释）；`%%{ ... }%%` 指令块会被整块跳过。
// front-matter 里的 title 存入 Diagram.Title，正文的 `title` 语句会覆盖它。
// 语法错误一律返回带 1 起始行号的 *ParseError，不会 panic。
//
// 盒线输入：`├──` / `└──` / `│`（以及重线变体 `┣━━` / `┗━━` / `┃`）会被
// 自动识别并转换成缩进格式，深度由分支字符所在的列位置推断（对齐上游
// boxDrawingPreprocessor.ts）。纯装饰行（只有 `│` 与空白）会被跳过，错误
// 行号会映射回原始输入。
//
// 未覆盖：`%%{init}%%` 指令与 front-matter 中的 config 均被忽略（本包只认
// Config 结构体里的字段）；上游 TreeViewDiagramConfig 的 defaultIconPack、
// filenameIcons、extensionIcons 等图标映射未移植；iconify 图标无法在纯 Go
// 的保守 SVG 子集里渲染，因此 `icon(pack:name)` 会退回为内置的文件夹/文件
// 几何图标（`icon(none)` 或 `icon()` 会抑制图标）。
//
// # 布局
//
// 布局移植自 renderer.ts 的 drawTree：每个节点占一行，行高 = 字号 × 1.2 +
// 2 × 垂直留白；缩进按深度累加（每层 RowIndent + PaddingX）。每个节点画
// 一条水平短横，有子节点的再画一条从自身底部到最后一个子节点中心的垂直
// 主干，两者在父节点左侧对齐，构成目录树的连接线。描述统一对齐到所有标签
// 右缘最大值之后的描述列。有标题时顶部留出一行高度画标题。
//
// 与上游的一处差异：上游会把合成根节点 `/` 也画成一行，本包不绘制合成根，
// 顶层节点直接作为树根，输出更接近文档示例的观感。
//
// # 配色
//
// 标签用 render.Theme.NodeText，连接线用 LineStroke，图标与描述用
// ClusterText（弱化色）。目录用粗体 + 文件夹几何图标表达，文件用普通字重 +
// 文件几何图标表达；`highlight` 类用半透明琥珀底色（rgba(255,193,7,0.15)）
// 与琥珀描边（#ffc107）画背景矩形。深浅主题都从 render.DefaultTheme 取
// 对应色值，保证可读。
package treeview
