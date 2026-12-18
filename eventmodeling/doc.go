// Package eventmodeling 解析并绘制 Mermaid 的事件建模图（关键字 `eventmodeling`）。
//
// 解析器对齐 mermaid@12.4.1 的 `event-modeling.langium` 与 `db.ts`：
//
//	eventmodeling
//	  title <text>                    %% 也接受 frontmatter 里的 title
//	  accTitle: <text>
//	  accDescr: <text> | accDescr { <可跨多行> }
//	  tf 01 ui UI                     %% 时间框（timeframe）
//	  rf 02 cmd AddItem               %% 重置框（resetframe）
//	  entity Inventory                %% 模型实体声明
//	  data ItemAddedData { ... }      %% 数据块（可跨行）
//	  note 02 { ... }                 %% 挂在某个框上的便签
//	  gwt 02 given ... then ...       %% 行为规格（只保留原文）
//
// 框语法（`EmTimeFrame` / `EmResetFrame`）：
//
//	('tf'|'timeframe'|'rf'|'resetframe') <1~3 位数字 ID> <类型> <限定名>
//	    ('->>' <源框 ID>)* ('[[' <数据实体名> ']]')? ('`' <数据类型> '`')? <行内数据>?
//
// 节点类型（`EmModelEntityType`）与别名：`ui`、`pcr`/`processor`、
// `rmo`/`readmodel`、`cmd`/`command`、`evt`/`event`。上游语法里没有
// `aggregate` 或 `info` 节点类型，本包也不臆造。
//
// 限定名（`QualifiedName`）是点号分隔的标识符，`Inventory.AddItem` 的
// 命名空间是 `Inventory`、实体名是 `AddItem`。行内数据可以是 `{...}`、
// `"..."` 或 `'...'`；`[[Name]]` 引用 `data` 块。
//
// 支持 `%%`、`//` 行注释、`/* ... */` 块注释与 `%%{...}%%` 指令块（指令
// 内容被忽略）。frontmatter 里的 `config` 同样被忽略。
//
// 解析阶段会拒绝：缺少 `eventmodeling` 头、未知语句、非法框 ID、未知节点
// 类型、重复框 ID、未闭合的数据块。所有错误都是带 1 起始行号的 *ParseError。
//
// 未覆盖的上游语法/特性：
//
//   - `gwt`（given/when/then）只保留原文，不参与布局与绘制。
//   - `note` 便签会被解析进模型，但渲染器不绘制（上游用 foreignObject 承载
//     富文本，本库的保守 SVG 子集不支持）。
//   - 上游用 `foreignObject` + HTML 渲染框内富文本；本包改用纯 `<text>`
//     多行文本，因此没有 `<b>` / `<code>` 的富文本样式，数据块以较小字号
//     逐行绘制。
//   - 上游 `eventmodeling` 配置（`padding`、`useMaxWidth` 等）不可调。
//
// 布局与配色（移植自 `db.ts` 的 getState 与 `renderer.ts`）：
//
//   - 三条基础泳道：UI/Automation（索引 0）、Command/Read Model（100）、
//     Events（200）。带命名空间的框（`Inventory.AddItem`）会落到同组区间
//     （0..100 / 100..200 / 200..300）内的子泳道，标签形如 `C/RM: Inventory`。
//     上游 db.ts 未把 namespace 写回 swimlane，导致同名命名空间各占一条泳道；
//     本包按意图让同命名空间共享泳道。
//   - 框按时间顺序从左到右排布：同泳道相邻框间隔 `boxPadding`，跨泳道时
//     与上一个框重叠 `boxOverlap`（90px），形成阶梯状时序。框宽高按文本
//     测量后夹在 80..450 / 80..750 之间。
//   - 关系箭头从源框上/下边缘的 2/3 处连到目标框上/下边缘的 1/3 处，方向
//     由两条泳道的上下关系决定；箭头用实心小三角（不依赖 SVG marker）。
//   - 颜色：泳道用 `th.ClusterFill` / `th.ClusterStroke` / `th.ClusterText`，
//     关系线用 `th.LineStroke`，页面底色用 `th.Background`（空时浅色
//     #ffffff、深色 #0d1117）。框填充沿用上游语义色（ui 白、processor 紫、
//     read model 绿、command 蓝、event 橙），框内文字固定深色，深浅主题下
//     都清晰。
package eventmodeling
