// Package requirement 解析并渲染 Mermaid 需求图（requirementDiagram），
// 是 mermaid 12.4.1 中 packages/mermaid/src/diagrams/requirement 的纯 Go 移植。
//
// 语法覆盖（对应 parser/requirementDiagram.jison）：
//
//   - 头部 `requirementDiagram`（大小写不敏感）；
//   - 需求块 `requirement` / `functionalRequirement` / `interfaceRequirement` /
//     `performanceRequirement` / `physicalRequirement` / `designConstraint`
//     `<name> { ... }`，块体字段 `id`、`text`、`risk`（low/medium/high）、
//     `verifymethod`（analysis/demonstration/inspection/test）；
//   - 元素块 `element <name> { ... }`，块体字段 `type`、`docref`；
//   - 关系 `a - contains -> b` 与 `a <- contains - b`，关系类型
//     contains/copies/derives/satisfies/verifies/refines/traces；
//   - `direction TB|BT|RL|LR`、`title`、`accTitle:`、`accDescr:` 与
//     `accDescr { ... }`（上游词法里有 `title` 但语法没接上，这里按直觉支持）；
//   - `style <idList> <styles>`、`classDef <idList> <styles>`、
//     `class <idList> <idList>` 与 `A:::cls` 类赋值；
//   - `%%` 与 `#` 注释、YAML front-matter（title 取 front-matter 的 title）。
//
// 未覆盖：`click`/`href` 链接（上游 requirement 图同样不支持）、
// 手绘（handDrawn）与 neo 外观（本库只画经典外观）、
// 以及 `%%{...}%%` 指令块。
//
// 布局与配色：节点用 dagre 布局（rankdir 取 direction，nodesep/ranksep 50），
// 与上游 requirementRenderer 一致。方框复刻 requirementBox 形状——首行
// `<<类型>>`、次行加粗名字、一条分隔线，然后是 `ID:`/`Text:`/`Risk:`/
// `Verification:`（元素是 `Type:`/`Doc Ref:`）居中的正文行。关系线：
// contains 画实线并在起点画一个带十字的圆（requirement_contains），
// 其余关系画虚线（10,7）并在终点画开口箭头（requirement_arrow）。
// 颜色全部取自 render.Theme：方框用 NodeFill/NodeStroke/NodeText，
// 关系线与箭头用 LineStroke，关系标签用 LineText 配 LineLabelBg 底板，
// 因此浅色与深色主题都可读。
package requirement
