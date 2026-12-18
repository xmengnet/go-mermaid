// Package architecture 渲染 Mermaid 的 architecture-beta 架构图
// （上游 packages/mermaid/src/diagrams/architecture/ 与
// packages/parser/src/language/architecture/architecture.langium）。
//
// 架构图用「分组（group）—服务（service）—汇合点（junction）」描述云与
// CI/CD 部署：服务之间用带端口方向的边相连，服务可以放进分组里，
// 分组还可以嵌套。
//
// # 语法覆盖
//
// 已覆盖（与上游 parser 的语法一致）：
//
//	architecture-beta            // 头部；也接受 architecture
//	title 文本                    // 图表标题
//	accTitle: 文本                // 无障碍标题
//	accDescr: 文本                // 无障碍描述（单行）
//	accDescr { 多行文本 }          // 无障碍描述（跨行块）
//	group id(icon)[标题] in 父分组
//	service id(icon)[标题] in 分组
//	service id("图标文字")[标题]    // 字符串图标，画在图标框里
//	junction id in 分组
//	a:R -- L:b                   // 端口到端口
//	a:R --> L:b                  // 右端箭头
//	a:R <-- L:b                  // 左端箭头
//	a:R <--> L:b                 // 两端箭头
//	a:R -[标签]- L:b              // 边标签
//	a{group}:R -- L:b{group}     // 从分组边框出/入
//	align row|column id id ...   // 兄弟节点对齐提示
//	%% 注释                       // 行内注释与 %%{init: ...}%% 指令
//
// 未覆盖：
//
//   - 图标字体。上游用 iconify 图标包（cloud/database/disk/internet/server
//     以及任意 "包名:图标名"），本包不引入任何图标资源，改为在图标框里
//     画图标名的首字母（例如 database → D，logos:aws-s3 → S）；没有图标
//     时留白。图标框的尺寸与位置仍按上游的 iconSize 排布。
//   - 力导向布局。上游用 cytoscape + fcose 做力导向布局，本包改用仓库
//     已有的 dagre 分层布局，因此节点位置与上游不同（拓扑关系一致）。
//   - align 指令只做语法解析与记录，不强制对齐：dagre 自己决定同层顺序，
//     强行对齐会与分层结果冲突。
//   - 边标签不做 -90° 旋转（上游对竖直边旋转标签），一律水平绘制。
//   - 上游的 randomize / nodeSeparation / idealEdgeLengthMultiplier /
//     edgeElasticity / numIter / seed 等 fcose 调参项不适用。
//
// # 布局口径
//
// 服务与汇合点是 dagre 的叶子节点，分组是 compound cluster（可嵌套），
// 因此分组框天然包含它的成员。节点尺寸按上游 iconSize=80 计算：
// 图标框 80×80，标题在下方按 120px 折行。汇合点在上游是不可见的锚点，
// 这里画成 24×24 的小圆点，既省空间又能看出走线汇聚的位置。
//
// 分层方向由端口方向推断：横向边（L/R 对 L/R）多于纵向边（T/B 对 T/B）
// 时用 LR，否则用 TB。端口方向为 L 或 T 的边在布局阶段会反向，使 dagre
// 把对端排到正确的一侧；绘制时仍按原始端口取点。
//
// # 配色口径
//
// 所有颜色都取自 render.Theme：图标框用 NodeFill/NodeStroke/NodeText，
// 分组框用 ClusterFill/ClusterStroke/ClusterText，连线与箭头用
// LineStroke，边标签用 LineText 与 LineLabelBg；分组图标框的描边按声明
// 顺序循环取 th.Palette，让不同分组一眼可分。因此浅色与深色主题都保持
// 可读，不引入任何硬编码颜色（主题字段为空时才回退到中性灰）。
package architecture
