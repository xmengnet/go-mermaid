// Package block 解析并绘制 Mermaid 的 block 图类型（块图 / block-beta）。
//
// 解析器对齐 mermaid@12.4.1 的 `block/parser/block.jison`、`block/blockDB.ts`
// 与 `block/blockTypes.ts`：
//
//	block | block-beta
//	  title <text>
//	  accTitle: <text>
//	  accDescr: <text>
//	  accDescr { <可跨多行> }
//	  columns <N> | columns auto
//	  <id>                          %% 裸块，标签默认等于 id
//	  <id>["<label>"]               %% 带标签与形状的块
//	  <id>:<N>                      %% 横跨 N 列
//	  space | space:<N>             %% 占位空格
//	  block:<id>["<label>"]:<N>     %% 具名复合块
//	  block                         %% 匿名复合块
//	  end                           %% 关闭最近的复合块
//	  <a> --> <b>                   %% 连线（可带标签与端点标记）
//	  classDef <id> <styles>
//	  class <ids> <class>
//	  style <ids> <styles>
//
// 关键字 `block` 与 `block-beta` 等价，大小写不敏感。`%%` 开启一条注释
// （整行或行尾；引号内的 `%%` 不算注释），`%%{ ... }%%` 指令块会被跳过；
// 开头 YAML front-matter 由 diagram.StripFrontmatter 剥离，其中的 title
// 存进 Diagram.Title，正文的 `title` 语句会覆盖它。
//
// # 语法覆盖
//
// 已覆盖：
//   - 块声明：裸 id、`id["label"]`、`id:2` 列宽；
//   - 形状：`[]` 矩形、`()` 圆角、`(())` 圆、`((()))` 双圆、`{}` 菱形、
//     `{{}}` 六边形、`(["..."])` / `(-"..."-)` 胶囊、`[[]]` 双竖线、
//     `[()]` 圆柱、`[//]` / `[\\]` 平行四边形、`[/\]` / `[\/]` 梯形、
//     `>"..." ]` 左箭头矩形、`<["..."](right)` 块箭头；
//   - `columns N` / `columns auto`；
//   - `space` / `space:N` 占位；
//   - `block:id ... end` 具名复合块与匿名 `block ... end` 嵌套；
//   - 连线：`-->`、`---`、`--x`、`--o`、`==>`、`-.->`、`~~~`，可带
//     `-- "label" -->` 标签，端点标记映射为 arrow / circle / cross；
//   - `classDef` / `class` / `style`（fill、stroke、stroke-width、color、
//     stroke-dasharray 生效，其余属性忽略）；
//   - `title` / `accTitle` / `accDescr`。
//
// 未覆盖（与上游的已知差距）：
//   - `linkStyle`、`interpolate` 与 `%%{init}%%` 里的 config 不生效；
//   - 标签里的 HTML 不做净化（上游走 DOMPurify），标签按纯文本绘制，
//     只解码 `&nbsp;`、`&amp;`、`&lt;`、`&gt;`、`&quot;` 等常见实体；
//   - 连线不做避让路由，与上游一样是两端中心之间的直线；
//   - `useMaxWidth`、`themeVariables` 等渲染配置未建模。
//
// 与上游的一处有意扩展：上游 block 词法里没有 `title` 终结符，本包按
// 其它图类型的惯例支持 `title <text>` 语句（会覆盖 front-matter 标题）。
//
// # 布局口径
//
// 布局移植自 `block/layout.ts` 的网格算法：
//   - 叶子块的初始尺寸由 text 包测量标签得到（最大标签宽 160px，超出折行），
//     圆 / 双圆取正方形，菱形与六边形按比例放大；
//   - `setBlockSizes` 自底向上计算复合块尺寸：同一复合块内的子块被拉伸到
//     同一宽度（按 widthInColumns 倍数）与同一高度，容器尺寸为
//     `列数 × (最大块宽 + padding) + padding`；
//   - `layoutBlocks` 自顶向下把子块摆进网格，行高取该行子块的最大高度，
//     行与行、列与列之间留 padding（默认 8）；
//   - `columns auto`（默认）把所有子块排成一行，`columns 1` 纵向堆叠；
//   - 带标签的复合块在顶部预留一条标题带（约 1.6 行高），标签画在左上角，
//     子块整体下移，避免与标签重叠（上游把标签画在容器正中，会压住子块）；
//   - 最终 viewBox 取所有块的包围盒外扩 8px，标题在内容上方单独占一行。
//
// # 配色口径
//
// 颜色全部取自 render.Theme：叶子块用 NodeFill / NodeStroke / NodeText，
// 连线用 LineStroke / LineText / LineLabelBg，复合块按声明顺序取
// th.Palette 的槽位（描边用调色板色，填充同色加 0.10 不透明度），
// 没有调色板时退回 ClusterFill / ClusterStroke / ClusterText。`style`
// 与 `classDef` 里的 fill / stroke / color 会覆盖主题色，深浅主题下
// 都保持可读。
package block
