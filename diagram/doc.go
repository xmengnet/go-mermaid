// Package diagram 保存每个图表解析器产出、每个渲染器消费的布局模型。
// 它刻意保持最小化，并且不含任何几何算法：渲染器在布局前填入 Width/Height，
// 在布局后填入 X/Y。
package diagram
