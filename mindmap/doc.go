// Package mindmap 解析并绘制 Mermaid 的 mindmap（思维导图）图表。
//
// 它是 Mermaid 12.4.1 的 diagrams/mindmap 的纯 Go 移植：
// parser/mindmap.jison（语法）、mindmapDb.ts（节点树与分支着色）、
// svgDraw.ts / styles.ts（形状、尺寸、颜色）与 mindmapRenderer.ts
// （视口设置与标题）。布局不使用 dagre，而是实现经典的左右展开树。
//
// # 语法覆盖
//
// 对齐 mindmap.jison 与官方 mindmap 文档：
//
//   - `mindmap` 头（大小写不敏感）；首个有效行必须是它。`mindmap` 之后
//     同一行若还有内容，按上游词法器当作一条 level 为空白宽度的节点语句。
//   - 缩进决定层级：每行开头的空格与 tab 各自计 1，节点层级 = 该行缩进
//     宽度相对首个节点缩进（baseLevel）的差值。层级不要求对齐或逐级
//     递增，只要求「当前层级大于某个已出现节点」——父节点是最后一个
//     层级更小的节点（上游 getParent）。缩进小于或等于根节点、找不到
//     父节点时，按上游报 `There can be only one root`。
//   - `%%` 开启注释。与上游词法一致，注释必须位于行首（可带缩进）或
//     跟在一个带形状/装饰的节点或装饰行之后；纯文本节点（没有形状
//     定界符）后面的 `%%` 会被并入节点 id，这是上游词法器的固有行为。
//   - 空行、仅含空白的行被忽略，不会打断层级。
//   - 节点形态：纯文本 `id`（或含空格的 `id text`）、`id[Square]`（rect）、
//     `id(Rounded)`（rounded-rect）、`id((Circle))`（circle）、
//     `id))Bang((`（bang）、`id)Cloud(`（cloud）、`id{{Hexagon}}`（hexagon）。
//     也接受无 id 的 `(text)` / `((text))` / `))text((` / `)text(` /
//     `{{text}}` 写法（nodeWithoutId，id 与标签相同），以及上游词法里
//     存在但 getType 归为默认形状的 `(-text-)` / `-)text(-` 写法。
//   - 描述文字可用 `"..."` 普通引号或 Markdown 字符串（上游 NSTR2：引号后
//     紧跟一个反引号开始、以反引号加引号结束）。引号内可以包含括号、
//     方括号与换行；未加引号时
//     `(` `)` `[` `]` `{` `}` 会结束或打断描述（与上游一致）。
//     描述中的 `<br>` / `<br/>` 在排版时转换为换行。
//   - `::icon(...)` 与 `:::class` 装饰行作用于最近添加的（上一个）节点，
//     可带缩进、可出现多条。与上游不同，缺少前序节点时返回带行号的
//     错误而不是空指针崩溃。
//   - 可访问性：`accTitle: ...`、`accDescr: ...` 与多行
//     `accDescr { ... }`。上游 mindmap 的 jison 尚未支持它们；本包沿用
//     pie/gantt/er 等图族的统一写法，把它们存进 Diagram 的 AccTitle /
//     AccDescr 字段。
//   - 节点 id 与描述两端的空白会被去掉；描述可以由多个相邻片段拼成
//     （例如引号串后面再跟普通文字），这一点比上游「单个 NODE_DESCR
//     token」的语法略宽松。
//   - YAML front-matter 中的 `title` 经 diagram.StripFrontmatter 取出并
//     存入 Diagram.Title（同时修正后续错误的行号，使其指向原始源码）。
//     上游 mindmap 语法本身没有 `title` 关键字，一句 `title x` 会被当成
//     普通节点，本包保持该行为。
//
// # 有意没做或只做数据保留的部分
//
//   - `::icon(...)` 的图标名保存在 Node.Icon，但不渲染、也不因图标撑大
//     节点（上游会因 foreignObject 图标给节点额外加 50 单位；本库没有
//     图标字体，也不使用 foreignObject）。
//   - `:::class` 的类名保存在 Node.Class，仅作为不影响几何的样式名保留，
//     不解释任何 CSS 类（与上游「由站点管理员提供样式」的约定一致）。
//   - Markdown 字符串的 `**粗体**` / `*斜体*` 强调标记不做行内富文本，
//     按字面文字显示（换行保留；保守 SVG 子集里也没有富文本标签）。
//   - Mermaid 的 `%%{init: ...}%%` 指令（可跨多行）会被整块跳过但不解析；
//     front-matter 里的 `config` / `theme` 与 `mindmap.colorBy` 的 YAML
//     配置也没有解析，配色模式与尺寸通过 Diagram.Config 由调用方设置。
//   - 配置项 `useMaxWidth` 未建模：render.Doc 始终输出
//     `style="max-width:100%;"`，与上游默认值 true 的行为一致。
//
// # 布局
//
// 测量沿用上游 mindmapDb.ts + svgDraw.ts 的口径：标签按
// Config.MaxNodeWidth（默认 200，上游 maxNodeWidth）折行，节点尺寸为
// 文字包围盒 + 内边距；内边距默认 10（上游 padding），rect /
// rounded-rect / hexagon 按上游翻倍为 20。圆形的直径会放大到能容纳
// 整个文字包围盒（对角线外接），hexagon 额外留出斜边宽度。
//
// 布局是经典的左右展开树（不是上游 12.x 的 cose-bilkent 力导向）：
//
//   - 根节点位于原点；根的子分支按「子树总高度」贪心分配到更空的一侧
//     （相同时先放右侧），每个分支及其所有后代固定在同一侧，且各自保持
//     源码顺序，因此两侧高度尽量均衡。
//   - 同一侧、同一深度的节点对齐到同一列中心；列宽取该层最大节点宽度，
//     相邻列之间的净空为 rankGap（56），同层相邻子树的净空为
//     siblingGap（24）。父节点在自己的子树带内垂直居中，子分支按子树
//     高度依次向下堆叠。
//   - 连线用三次贝塞尔曲线（C），从父节点朝向子分支一侧的边缘中心连到
//     子节点的对应边缘；线宽随深度从 3.5 递减到 1.5。
//   - 布局结果写回 Diagram.Nodes（X/Y 为中心，Width/Height/Lines/Padding/
//     Section 同步填好），重画时会重新计算，便于测试断言几何。
//
// # 颜色口径
//
// 与上游「按顶级分支上色」一致：
//
//   - 每个非根节点带一个 section 编号。默认 ColorBy == "branch"：根的第 i
//     个分支（含全部后代）的 section = i mod 11（上游 MAX_SECTIONS-1）；
//     ColorBy == "depth"：树深度 d>=1 的节点 section = (d-1) mod 11（上游
//     12.2 引入的按深度着色）。
//   - 分支填充色取 th.Palette[section % len(Palette)]，连线与描边取同一
//     颜色在浅色主题压暗、深色主题提亮的版本（对应上游 styles.ts 对
//     lineColor 的 darken/lighten）。节点文字在深色文字 #1f2328 与白色
//     之间取与填充色对比度更高的一个；若两者都低于 AA 正文要求的
//     4.5:1（Mermaid 调色板里 #e15759、#9c755f 这类中间亮度），退到纯黑。
//   - 根节点不参与分支配色，沿用主题的 NodeFill / NodeStroke / NodeText。
//   - 默认形状（no-border）只有填充没有描边（上游 defaultBkg 只有填充）；
//     其余形状带 1.5 单位描边。标题画在图表内容上方居中，用 NodeText
//     颜色、18 号粗体。
//   - th.Background 非空时先铺一层覆盖 viewBox 的底色矩形。
//
// # 视口
//
// viewBox 包围所有节点矩形（含形状外接框）、标题与 24 单位外边距，
// 通过 render.Doc.SetSize 设置尺寸；没有节点的空图返回 render.EmptySVG()。
// 渲染只使用保守 SVG 子集（rect / circle / path / polygon / text / g），
// 输出可被 internal/svgtest 白名单解析。
package mindmap
