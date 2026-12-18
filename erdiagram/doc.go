// Package erdiagram 负责解析 Mermaid 实体关系图（`erDiagram`），并以纯 Go
// 方式渲染为 SVG。
//
// 解析器是对 Mermaid 12.4.1 的
// `packages/mermaid/src/diagrams/er/parser/erDiagram.jison` 与 `erDb.ts` 的
// 手工移植；渲染器遵循 `erBox.ts`（实体表格 entity table）以及
// `rendering-util/rendering-elements/markers.js` 中的鸦爪（crow's foot）
// 标记（marker）。布局使用 dagre，起始图与 `erRenderer-unified.ts` 构建的
// 图一致：每个 entity 一个节点，每条 relationship 一条边，rankdir 取自图的
// 绘制方向。
//
// # 支持的语法
//
//   - `erDiagram` 头部（大小写不敏感）、`%%` 注释、`;` 分隔符。
//   - entity 声明：`CAR`、`LINE-ITEM`、`"Quoted Name"`，可带一个可选的
//     attribute 块和一个可选的别名（`p[Person]`、`a["Customer Account"]`）。
//     `Entity as E` 这种写法作为语法的扩展被接受。
//   - attribute：`type name`、`type? name`、`type[] name`、`type(10) name`、
//     `type~T~ name`（绘制为 `type<T>`）、反引号转义单词
//     （`string \`geo.accuracy\“）、若干键（`PK`、`FK`、`UK`，任意组合，
//     逗号分隔）以及一个 `"comment"`。
//   - 覆盖所有 cardinality 组合的 relationship：`||`、`|o`、`o|`、`}o`、
//     `o{`、`}|`、`|{`，单词写法（`one or zero`、`zero or many`、
//     `many(0)`、`many(1)`、`only one`、`1+`、`0+`、`many`、`one`、`1`）、
//     `u`（MD_PARENT）记号，以及 identifying（`--`、`to`）与
//     non-identifying（`..`、`-.`、`.-`、`optionally to`）两种线型，可带一个
//     可选的 `: label`。
//   - `direction TB|BT|LR|RL`、`title`、`accTitle`、`accDescr`（单行或
//     `{ ... }`）。
//   - `style`、`classDef` 与 `class` 声明，包括前向引用（上游只会解析在
//     使用之前声明的类）。
//
// # 不支持
//
// 未实现 `subgraph ... end` 分组：Parse 会返回一个指明行号的错误，
// 而不是静默丢弃该分组。12.4.1 ER 语法中的其他内容均已支持。
//
// # 渲染
//
// entity 框（entity box）按 erBox.ts 的布局绘制：一条带 entity 标签的表头
// 带，每个 attribute 一行且行填充交替，type、name、keys、comment 之间有列
// 分隔线，type/name/keys/comment 文本在各自列内左对齐，PK/FK/UK 位于 keys
// 列。框宽取四个带内边距的列宽之和（或实际存在的那几列之和）与 entity
// 名称加内边距两者中的较大值，对没有 attribute 的 entity 则限制到
// minEntityWidth；表头的多余宽度完全按 erBox.ts 的做法分摊到各列。
//
// relationship 绘制为沿 dagre 路由的圆角折线，并配以 Mermaid 的鸦爪标记
// （两条刻度线、刻度线加圆、鸦爪加刻度线、鸦爪加圆），non-identifying
// relationship 则使用虚线。边的绘制早于节点，因此落在 entity 框内部的
// 那一半标记会被覆盖，Mermaid 自身的绘制顺序正是借此让鸦爪呈现出这种
// 外观。relationship 标签位于路由中点，并带一个不透明背景框，也就是处在
// 两个 entity 的正中间；标签是最后一遍绘制：先画路由，再画 entity 表格及其
// 文本，最后画标签，所以任何线条都不会盖住字形。
//
// entity 框与标签都用 text 包度量，因此同一张图在每个平台上布局完全一致；
// 输出只使用保守 SVG 子集（元素与属性都在 svgtest 的白名单里）。
package erdiagram
