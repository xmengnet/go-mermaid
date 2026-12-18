// Package data 存放 dagre 需要的小数据结构（来自 dagre
// src/dagre/data/list.js 的双向链表）。
package data

import (
	"fmt"
	"strings"
)

// Element 是 List 里的一项。链接指针挂在元素自身（类似 JavaScript 对象上的 `_next`/
// `_prev` 属性），所以元素可以在链表间移动：把它入队到别处时
// 会先从原来那条链表摘除，
// 与上游完全一致。
type Element[T any] struct {
	Value T
	prev  *Element[T]
	next  *Element[T]
}

// NewElement 把 v 包装成尚未属于任何链表的元素。
func NewElement[T any](v T) *Element[T] { return &Element[T]{Value: v} }

// Linked 报告元素当前是否属于某条链表。
func (e *Element[T]) Linked() bool { return e != nil && e.prev != nil && e.next != nil }

// List 是支持 O(1) 入队/出队的双向链表，遵循
// src/dagre/data/list.js：Enqueue 加在头部，Dequeue 从尾部取出，
// 因此元素按入队顺序（FIFO）出队。
type List[T any] struct {
	// 不维护长度：元素可以在链表之间移动，
	// 共享的计数器就得反向访问它正在离开的链表（JS
	// 实现本身也没有 size）。需要长度时用 Len 遍历。
	sentinel *Element[T]
}

// New 返回一条空链表。
func New[T any]() *List[T] {
	sentinel := &Element[T]{}
	sentinel.prev = sentinel
	sentinel.next = sentinel
	return &List[T]{sentinel: sentinel}
}

// Len 返回元素个数。
func (l *List[T]) Len() int {
	n := 0
	for curr := l.sentinel.next; curr != l.sentinel; curr = curr.next {
		n++
	}
	return n
}

// Empty 报告链表是否没有元素。
func (l *List[T]) Empty() bool { return l.sentinel.next == l.sentinel }

// Enqueue 把 e 加到链表头部；若它已在某条链表中，
// 先把它摘除。
func (l *List[T]) Enqueue(e *Element[T]) {
	if e.Linked() {
		unlink(e)
	}
	sentinel := l.sentinel
	e.next = sentinel.next
	sentinel.next.prev = e
	sentinel.next = e
	e.prev = sentinel
}

// Dequeue 移除并返回链表最后一个元素。
func (l *List[T]) Dequeue() (*Element[T], bool) {
	sentinel := l.sentinel
	entry := sentinel.prev
	if entry == sentinel {
		return nil, false
	}
	unlink(entry)
	return entry, true
}

// Remove 在 e 属于某条链表时把它摘除。
func (l *List[T]) Remove(e *Element[T]) {
	if !e.Linked() {
		return
	}
	unlink(e)
}

func unlink[T any](e *Element[T]) {
	e.prev.next = e.next
	e.next.prev = e.prev
	e.prev = nil
	e.next = nil
}

// Values 从尾到头返回元素，也就是出队顺序；这正是
// dagre 的 List#toString 打印它们的顺序。
func (l *List[T]) Values() []T {
	var out []T
	for curr := l.sentinel.prev; curr != l.sentinel; curr = curr.prev {
		out = append(out, curr.Value)
	}
	return out
}

// String 按 dagre 里 `List#toString` 的格式渲染链表。
func (l *List[T]) String() string {
	parts := make([]string, 0, l.Len())
	for _, v := range l.Values() {
		parts = append(parts, fmt.Sprintf("%v", v))
	}
	return "[" + strings.Join(parts, ", ") + "]"
}
