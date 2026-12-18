// Package svgtest 是供渲染测试使用的 SVG 校验与光栅化工具。
//
// 它只用到标准库与 golang.org/x/image（字体与矢量栅格化），因此库本身不必
// 引入任何 GUI 框架也能验证自己的输出：
//
//   - Parse 严格解析 SVG，只接受渲染器承诺的保守子集：元素、属性、数值、
//     颜色与路径语法都有白名单，越界的元素（filter、foreignObject、style、
//     image、script 等）一律报错；
//   - ImageSize 返回 viewBox 尺寸；
//   - Doc.Image 把文档光栅化成 RGBA 图，供测试导出 PNG 目测。
//
// 光栅化是有意简化的：只覆盖本库实际输出的绘制模型（path、rect、circle、
// ellipse、polygon、polyline、line、text 以及 translate/rotate/scale/matrix），
// 不实现 CSS、渐变、滤镜或 clipPath。它不追求像素级复刻浏览器，只保证布局、
// 绘制顺序与颜色能被肉眼核对。
package svgtest
