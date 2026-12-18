// Package flow 是 Mermaid 12.4.1 流程图族的纯 Go 移植：
// 解析器在 parse.go（移植自 flowDb.ts 与 flow.jison），
// 渲染器在 render.go（移植自 rendering-util 的
// nodes/edges/shapes 与 dagre 布局引擎）。
//
// 管线是：
//
//	Parse → 量标签（text）→ dagre 布局（dagre 包）→
//	绘制 cluster、边与节点（render.Doc）
//
// 目标是经典 Mermaid 观感，标签用 SVG 文本（htmlLabels 关闭），
// 所以只输出保守 SVG 子集：path、rect、circle、
// polygon 与 text，没有 filter 或 foreignObject。
package flow
