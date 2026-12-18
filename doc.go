// Package mermaid 用纯 Go 把 Mermaid 图表渲染成 SVG：不用 CGO、不需要
// JavaScript 运行时、不联网，也不用安装任何外部程序。

// 它是对 Mermaid 12.4.1 与 dagre-d3-es 7.0.14 的自研移植，而不是 JavaScript
// 渲染器的包装：每张图都在进程内完成解析、布局与绘制，所以能塞进单个
// 二进制、离线运行，也能在测试里直接调用。
//
//   - graph/ 与 dagre/ 移植 graphlib 和 dagre 的分层（Sugiyama）布局，
//   - flow/ 移植流程图解析器与渲染器（全部标准形状、subgraph、
//     classDef/linkStyle、多重边与链式写法），
//   - sequence/、classdiagram/、statediagram/、erdiagram/、pie/、gantt/ 与
//     gitgraph/ 移植其余图族，
//   - diagram/ 是共享布局模型，render/ 是 SVG 构建器，text/ 是标签度量
//     （系统字体 + 估算器回退）。
//
// 输出目标是经典 Mermaid 观感，标签用 SVG <text>（htmlLabels 关闭），并收在
// 一个保守的 SVG 子集里 —— path、rect、circle、polygon、text 与 group ——
// 所以同一份标记在浏览器、Canvas 工具链与离屏光栅器里画出来都一样。尚未
// 移植的图类型返回 ErrUnsupportedChartType，方便调用方降级成代码块。
//
// 本包不知道窗口、HTTP 或任何 UI 框架：它只接收图表源码与 ThemeOptions，
// 返回一段 SVG 字符串。

package mermaid
