package dagre

import "github.com/xmengnet/go-mermaid/graph/data"

// 移植自 src/dagre/data/list.js。链表本身与 graph 包共用
// （dagre 只在贪心算法求反馈弧集时用它），所以本文件
// 只是把它在 dagre 命名空间下重新导出。

// List 是 dagre 使用的双向链表。
type List[T comparable] = data.List[T]

// NewList 返回一个空链表。
func NewList[T comparable]() *List[T] { return data.New[T]() }
