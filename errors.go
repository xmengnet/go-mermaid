package mermaid

import "errors"

// ErrUnsupportedChartType 标记引擎尚未绘制的图表类型。
// 调用方遇到这个错误时可以降级为显示源码代码块。
var ErrUnsupportedChartType = errors.New("mermaid: unsupported chart type")
