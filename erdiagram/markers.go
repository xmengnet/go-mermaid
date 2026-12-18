package erdiagram

import (
	"fmt"
	"math"

	"github.com/xmengnet/go-mermaid/dagre"
	"github.com/xmengnet/go-mermaid/render"
)

// 鸦爪（crow's foot）标记，移植自
// packages/mermaid/src/rendering-util/rendering-elements/markers.js
// （`only_one`、`zero_or_one`、`one_or_more`、`zero_or_more`）。
//
// 下面的数字是该文件中的标记坐标减去标记自身的 refX/refY 后的结果，因此
// 可以在标记自己的坐标系中绘制：该坐标系的原点是路径顶点，x 轴正方向沿
// 路径延伸（即行进方向），1 单位等于 1 像素，因为 ER relationship 连线
// 的 stroke-width 为 1（markerUnits 默认取 strokeWidth）。
//
// 把标记当作普通几何图形而非 <marker> 元素来绘制，可让结果在任何渲染器中
// 都保持一致。这套坐标系已对照浏览器验证：maker-end refX=39 时，
// zeroOrMore 的圆（cx=9）落在沿路径*向后* 30px 处；marker-start refX=0 时，
// onlyOne 的刻度线落在*向前* 9px 和 15px 处，这正是 Chromium 为 Mermaid
// 自带的 <marker> 定义绘制出的位置，因此这里的鸦爪与 Mermaid 放置的位置
// 一致：以顶点为中心，落在 entity 框内的那一半被覆盖，因为节点的绘制顺序
// 在边之上。
const (
	markerTick       = 9.0  // 单条刻度线到顶点的距离
	markerDoubleTick = 15.0 // "one and only one" 的第二条刻度线
	markerCircleR    = 6.0
	markerCircleGap  = 21.0 // 圆心位置，与刻度线相隔一格
	markerFanTip     = 18.0 // 鸦爪的半跨度
	markerFanTick    = 24.0 // 鸦爪之外的刻度线
	markerFanCircle  = 30.0 // 鸦爪之外的圆（zero or more）
)

// drawCardinality 在顶点 at 处为 card 绘制标记，其路径的行进方向为 dir
// （一个向量，不要求已归一化）。atStart 选择起点/终点形式，二者互为镜像。
func drawCardinality(doc *render.Doc, at, dir dagre.Point, card Cardinality, atStart bool, stroke, bg string) {
	if card == "" || card == MDParent {
		// erDb.ts 会为 u 记号输出 "md_parent"，而 edgeMarker.ts 并不认识
		// 它，所以 Mermaid 在那里同样什么也不画。
		return
	}
	len := math.Hypot(dir.X, dir.Y)
	if len == 0 {
		dir = dagre.Point{X: 1}
		len = 1
	}
	angle := math.Atan2(dir.Y/len, dir.X/len) * 180 / math.Pi
	sign := 1.0
	if !atStart {
		sign = -1
	}

	doc.Transform(fmt.Sprintf("translate(%.2f %.2f) rotate(%.2f)", at.X, at.Y, angle), func() {
		line := func(x1, y1, x2, y2 float64) {
			doc.Path("M"+render.Number(x1)+","+render.Number(y1)+
				"L"+render.Number(x2)+","+render.Number(y2),
				"none", stroke, 1, "")
		}
		fan := func() {
			// 标记坐标系中的 "M0,18 Q 18,0 36,18 Q 18,36 0,18"。
			doc.Path(fmt.Sprintf("M%.2f,0 Q0,%.2f %.2f,0 Q0,%.2f %.2f,0",
				-markerFanTip, -markerFanTip, markerFanTip, markerFanTip, -markerFanTip),
				"none", stroke, 1, "")
		}
		circle := func(cx float64) {
			doc.Circle(cx, 0, markerCircleR, bg, stroke, 1, "")
		}

		switch card {
		case OnlyOne:
			line(sign*markerTick, -markerTick, sign*markerTick, markerTick)
			line(sign*markerDoubleTick, -markerTick, sign*markerDoubleTick, markerTick)
		case ZeroOrOne:
			line(sign*markerTick, -markerTick, sign*markerTick, markerTick)
			circle(sign * markerCircleGap)
		case OneOrMore:
			fan()
			line(sign*markerFanTick, -markerTick, sign*markerFanTick, markerTick)
		case ZeroOrMore:
			fan()
			circle(sign * markerFanCircle)
		}
	})
}
