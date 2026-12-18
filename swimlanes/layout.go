package swimlanes

import (
	"math"

	"github.com/xmengnet/go-mermaid/diagram"
	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// 布局常量。取值对齐上游 swimlanes 布局算法：
//   - laneTitleBand 是上游 LANE_TITLE_BAND（标题带厚度）；
//   - lanePadding 是上游泳道 padding 默认值 20；
//   - nodeGap / rankGap 是上游 flowchart 的 nodeSpacing / rankSpacing 默认值；
//   - laneGap 是相邻泳道之间的净空，上游取 nodeGap * 2 的一半量级。
const (
	laneTitleBand = 36.0
	lanePadding   = 20.0
	nodeGap       = 40.0
	rankGap       = 100.0
	laneGap       = 24.0
	viewportPad   = 16.0
	nodePadding   = 15.0
	wrapWidth     = 200.0
	// minLaneExtent 是空泳道沿泳道轴的最小厚度，避免作者声明的空泳道
	// 被压成一条细线。
	minLaneExtent = 40.0
)

// flowHorizontal 报告流向是否沿 X 轴（LR/RL）。
//
// 上游 phase4.coordinates.ts 把泳道排在「垂直于流向」的轴上：
// TB/BT 时泳道是纵向列，LR/RL 时泳道是横向条带。
func flowHorizontal(dir diagram.Direction) bool {
	return dir == diagram.LR || dir == diagram.RL
}

// flowReversed 报告流向是否与 rank 递增方向相反（BT/RL）。
func flowReversed(dir diagram.Direction) bool {
	return dir == diagram.BT || dir == diagram.RL
}

// wrapLabel 按 Mermaid 默认折行宽度把标签折成多行。
func wrapLabel(label string, st text.Style) []string {
	if label == "" {
		return nil
	}
	return text.Wrap(label, st, wrapWidth)
}

// layout 完成测量、分层、泳道排布与边布线，把结果写回 d。
func (d *Diagram) layout(th render.Theme) {
	st := text.Style{Family: th.FontFamily, Size: th.FontSize}
	for _, n := range d.Nodes {
		n.Lines = wrapLabel(n.Label, st)
		n.Width, n.Height = nodeSize(n.Shape, n.Lines, st)
	}
	if len(d.Nodes) == 0 {
		d.layoutEmptyLanes()
		return
	}

	horizontal := flowHorizontal(d.Direction)
	ranks := assignRanks(d.Nodes, d.Edges)

	maxRank := 0
	for _, n := range d.Nodes {
		if r := ranks[n.ID]; r > maxRank {
			maxRank = r
		}
	}

	// 每个 rank 沿流向的厚度取该层节点的最大值。
	rankSize := make([]float64, maxRank+1)
	for _, n := range d.Nodes {
		r := ranks[n.ID]
		if e := flowExtent(n, horizontal); e > rankSize[r] {
			rankSize[r] = e
		}
	}
	rankPos := make([]float64, maxRank+1)
	for r := 1; r <= maxRank; r++ {
		rankPos[r] = rankPos[r-1] + rankSize[r-1]/2 + rankGap + rankSize[r]/2
	}
	flowMin := -rankSize[0] / 2
	flowMax := rankPos[maxRank] + rankSize[maxRank]/2
	center := (flowMin + flowMax) / 2
	for r := range rankPos {
		rankPos[r] -= center
	}
	flowMin -= center
	flowMax -= center
	if flowReversed(d.Direction) {
		for r := range rankPos {
			rankPos[r] = -rankPos[r]
		}
		flowMin, flowMax = -flowMax, -flowMin
	}

	// 按 (泳道, rank) 分组，组内保持源码顺序。
	type groupKey struct {
		lane string
		rank int
	}
	groups := make(map[groupKey][]*diagram.Node, len(d.Nodes))
	for _, n := range d.Nodes {
		l := d.laneOfNode(n)
		if l == nil {
			continue
		}
		k := groupKey{lane: l.ID, rank: ranks[n.ID]}
		groups[k] = append(groups[k], n)
	}

	// 每条泳道沿泳道轴的厚度取该泳道内最宽的一组。
	laneExtent := make(map[string]float64, len(d.Lanes))
	for k, nodes := range groups {
		total := groupExtent(nodes, horizontal)
		if total > laneExtent[k.lane] {
			laneExtent[k.lane] = total
		}
	}

	// 泳道沿泳道轴依次排开，整体居中；同时记下每条泳道的中线，
	// 供节点在泳道内居中。
	laneSize := func(id string) float64 {
		extent := laneExtent[id]
		if extent < minLaneExtent {
			extent = minLaneExtent
		}
		return extent + 2*lanePadding
	}
	totalLane := 0.0
	for i, l := range d.Lanes {
		if i > 0 {
			totalLane += laneGap
		}
		totalLane += laneSize(l.ID)
	}
	cursor := -totalLane / 2
	flowSpan := flowMax - flowMin
	laneCenter := make(map[string]float64, len(d.Lanes))
	for _, l := range d.Lanes {
		size := laneSize(l.ID)
		l.TitleHeight = laneTitleBand
		laneCenter[l.ID] = cursor + size/2
		if horizontal {
			l.Y = cursor
			l.Height = size
			l.X = flowMin - laneTitleBand
			l.Width = flowSpan + 2*laneTitleBand
		} else {
			l.X = cursor
			l.Width = size
			l.Y = flowMin - laneTitleBand
			l.Height = flowSpan + 2*laneTitleBand
		}
		cursor += size + laneGap
	}

	// 组内节点沿泳道轴居中排开，流向坐标由 rank 决定。
	for k, nodes := range groups {
		total := groupExtent(nodes, horizontal)
		cursor := laneCenter[k.lane] - total/2
		for _, n := range nodes {
			e := laneExtentOf(n, horizontal)
			pos := cursor + e/2
			cursor += e + nodeGap
			if horizontal {
				n.X = rankPos[k.rank]
				n.Y = pos
			} else {
				n.X = pos
				n.Y = rankPos[k.rank]
			}
		}
	}

	d.routeEdges()
}

// layoutEmptyLanes 给「只有泳道、没有节点」的图安排一个最小尺寸。
func (d *Diagram) layoutEmptyLanes() {
	cursor := 0.0
	for _, l := range d.Lanes {
		l.TitleHeight = laneTitleBand
		if flowHorizontal(d.Direction) {
			l.X, l.Y = 0, cursor
			l.Width, l.Height = 200, 80
			cursor += 80 + laneGap
			continue
		}
		l.X, l.Y = cursor, 0
		l.Width, l.Height = 120, 200
		cursor += 120 + laneGap
	}
}

// groupExtent 返回一组节点沿泳道轴占用的总长度。
func groupExtent(nodes []*diagram.Node, horizontal bool) float64 {
	total := 0.0
	for i, n := range nodes {
		if i > 0 {
			total += nodeGap
		}
		total += laneExtentOf(n, horizontal)
	}
	return total
}

// flowExtent 是节点沿流向的尺寸。
func flowExtent(n *diagram.Node, horizontal bool) float64 {
	if horizontal {
		return n.Width
	}
	return n.Height
}

// laneExtentOf 是节点沿泳道轴的尺寸。
func laneExtentOf(n *diagram.Node, horizontal bool) float64 {
	if horizontal {
		return n.Height
	}
	return n.Width
}

// assignRanks 用最长路径分层给每个节点分配 rank。
//
// 上游默认 ignoreCrossLaneEdges = true，但跨泳道边仍参与分层会让每条泳道
// 的节点被拉成一条长链；这里保留全部边参与分层，使同一 rank 的节点在
// 各泳道之间横向对齐，这正是泳道图要表达的「阶段同步」。环通过 DFS 找
// 回边后忽略，保证分层一定收敛。
func assignRanks(nodes []*diagram.Node, edges []*diagram.Edge) map[string]int {
	adj := make(map[string][]string, len(nodes))
	for _, n := range nodes {
		adj[n.ID] = nil
	}
	for _, e := range edges {
		if e.From == e.To {
			continue
		}
		if _, ok := adj[e.From]; !ok {
			continue
		}
		if _, ok := adj[e.To]; !ok {
			continue
		}
		adj[e.From] = append(adj[e.From], e.To)
	}

	// DFS 找回边：指向当前递归栈上节点的边。
	const (
		unvisited = 0
		onStack   = 1
		done      = 2
	)
	state := make(map[string]int, len(nodes))
	back := make(map[[2]string]bool)
	var visit func(id string)
	visit = func(id string) {
		state[id] = onStack
		for _, to := range adj[id] {
			switch state[to] {
			case onStack:
				back[[2]string{id, to}] = true
			case unvisited:
				visit(to)
			}
		}
		state[id] = done
	}
	for _, n := range nodes {
		if state[n.ID] == unvisited {
			visit(n.ID)
		}
	}

	// 在去掉回边的 DAG 上做拓扑序最长路径。
	indeg := make(map[string]int, len(nodes))
	for _, n := range nodes {
		indeg[n.ID] = 0
	}
	for from, tos := range adj {
		for _, to := range tos {
			if back[[2]string{from, to}] {
				continue
			}
			indeg[to]++
		}
	}
	rank := make(map[string]int, len(nodes))
	queue := make([]string, 0, len(nodes))
	for _, n := range nodes {
		rank[n.ID] = 0
		if indeg[n.ID] == 0 {
			queue = append(queue, n.ID)
		}
	}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		for _, to := range adj[id] {
			if back[[2]string{id, to}] {
				continue
			}
			if rank[to] < rank[id]+1 {
				rank[to] = rank[id] + 1
			}
			indeg[to]--
			if indeg[to] == 0 {
				queue = append(queue, to)
			}
		}
	}
	return rank
}

// routeEdges 为每条边生成折线：同泳道走直线，跨泳道走三段正交折线。
func (d *Diagram) routeEdges() {
	horizontal := flowHorizontal(d.Direction)
	byID := make(map[string]*diagram.Node, len(d.Nodes))
	for _, n := range d.Nodes {
		byID[n.ID] = n
	}
	for _, e := range d.Edges {
		from, to := byID[e.From], byID[e.To]
		if from == nil || to == nil {
			continue
		}
		lf, lt := d.laneOfNode(from), d.laneOfNode(to)
		if lf != nil && lt != nil && lf.ID != lt.ID {
			e.Points = crossLaneRoute(from, to, lf, lt, horizontal)
		} else {
			e.Points = straightRoute(from, to)
		}
		if e.Label != "" && len(e.Points) >= 2 {
			e.LabelX, e.LabelY = longestMidpoint(e.Points)
			e.HasLabelPos = true
		}
	}
}

// straightRoute 连接两个节点的轮廓交点。
func straightRoute(from, to *diagram.Node) []diagram.Point {
	start := intersectNode(from, diagram.Point{X: to.X, Y: to.Y})
	end := intersectNode(to, diagram.Point{X: from.X, Y: from.Y})
	return []diagram.Point{start, end}
}

// crossLaneRoute 让跨泳道的边从源节点朝目标泳道的一侧出边，
// 沿两条泳道之间的空隙走一段，再进入目标节点。
func crossLaneRoute(from, to *diagram.Node, lf, lt *Lane, horizontal bool) []diagram.Point {
	if horizontal {
		// 泳道是横向条带，沿 Y 堆叠。
		var sy, ty, midY float64
		if lt.Y > lf.Y {
			sy = from.Y + from.Height/2
			ty = to.Y - to.Height/2
			midY = (lf.Y + lf.Height + lt.Y) / 2
		} else {
			sy = from.Y - from.Height/2
			ty = to.Y + to.Height/2
			midY = (lt.Y + lt.Height + lf.Y) / 2
		}
		return []diagram.Point{
			{X: from.X, Y: sy},
			{X: from.X, Y: midY},
			{X: to.X, Y: midY},
			{X: to.X, Y: ty},
		}
	}
	// 泳道是纵向列，沿 X 排开。
	var sx, tx, midX float64
	if lt.X > lf.X {
		sx = from.X + from.Width/2
		tx = to.X - to.Width/2
		midX = (lf.X + lf.Width + lt.X) / 2
	} else {
		sx = from.X - from.Width/2
		tx = to.X + to.Width/2
		midX = (lt.X + lt.Width + lf.X) / 2
	}
	return []diagram.Point{
		{X: sx, Y: from.Y},
		{X: midX, Y: from.Y},
		{X: midX, Y: to.Y},
		{X: tx, Y: to.Y},
	}
}

// longestMidpoint 返回折线最长一段的中点，用作边标签锚点。
func longestMidpoint(pts []diagram.Point) (float64, float64) {
	best := -1.0
	at := diagram.Point{X: pts[0].X, Y: pts[0].Y}
	for i := 1; i < len(pts); i++ {
		d := math.Hypot(pts[i].X-pts[i-1].X, pts[i].Y-pts[i-1].Y)
		if d > best {
			best = d
			at = diagram.Point{
				X: (pts[i-1].X + pts[i].X) / 2,
				Y: (pts[i-1].Y + pts[i].Y) / 2,
			}
		}
	}
	return at.X, at.Y
}

// intersectNode 返回从节点中心朝 target 的射线离开节点轮廓的交点。
func intersectNode(n *diagram.Node, target diagram.Point) diagram.Point {
	dx := target.X - n.X
	dy := target.Y - n.Y
	if math.Abs(dx) < 1e-6 && math.Abs(dy) < 1e-6 {
		return diagram.Point{X: n.X, Y: n.Y}
	}
	hw, hh := n.Width/2, n.Height/2
	switch n.Shape {
	case diagram.ShapeCircle, diagram.ShapeDoubleCircle, diagram.ShapeStart:
		r := math.Min(hw, hh)
		d := math.Hypot(dx, dy)
		return diagram.Point{X: n.X + dx/d*r, Y: n.Y + dy/d*r}
	case diagram.ShapeDiamond:
		d := math.Abs(dx)/hw + math.Abs(dy)/hh
		return diagram.Point{X: n.X + dx/d, Y: n.Y + dy/d}
	default:
		tx, ty := math.Inf(1), math.Inf(1)
		if dx != 0 {
			tx = hw / math.Abs(dx)
		}
		if dy != 0 {
			ty = hh / math.Abs(dy)
		}
		t := math.Min(tx, ty)
		return diagram.Point{X: n.X + dx*t, Y: n.Y + dy*t}
	}
}
