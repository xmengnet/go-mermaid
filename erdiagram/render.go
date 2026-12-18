package erdiagram

import (
	"fmt"
	"math"

	"github.com/xmengnet/go-mermaid/dagre"
	"github.com/xmengnet/go-mermaid/graph"
	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

// Render 把 d 绘制成一份 SVG 文档。
//
// 管线与 erRenderer-unified.ts 一致：先量出每个实体表
// （erBox.ts），把每个实体作为一个节点、每条关系作为一条边放进
// dagre 图，用图表方向作为 rankdir，并用 Mermaid 的 ER 间距
// （nodeSpacing 140、rankSpacing 80、8px 边距）跑布局，然后
// 依次画关系线、实体表、关系标签。
// 关系线画在节点下面，所以实体盒正好盖住标记的尖端，与
// Mermaid 的绘制顺序（cluster、edge、node）一致；标签是最后
// 一遍，各自带不透明底板，因此任何东西都切不到角色
// 文字上。
//
// 关系标签居中在已绘制路线的中点，背后垫一块底板，因此它们
// 总落在两个实体盒正中间（Mermaid 把它们锚在 dagre 的标签虚拟节点上；
// 而 ER 图通常只有一个 rank 间隔，两者位置相同）。
func Render(d *Diagram, th render.Theme) (string, error) {
	if d == nil {
		return "", fmt.Errorf("erdiagram: nil diagram")
	}
	if th.NodeFill == "" && th.LineStroke == "" && th.NodeText == "" {
		th = render.DefaultTheme(th.Dark)
	}
	if th.FontFamily == "" {
		th.FontFamily = text.DefaultFamily
	}
	if th.FontSize <= 0 {
		th.FontSize = 13
	}

	boxes := make(map[string]*box, len(d.Entities))
	for _, e := range d.Entities {
		boxes[e.ID] = measureBox(e, th)
	}

	g := graph.NewWithOptions(graph.Options{Directed: true, Multigraph: true})
	for _, e := range d.Entities {
		b := boxes[e.ID]
		g.SetNode(e.ID, &dagre.NodeLabel{Width: b.width, Height: b.height})
	}
	names := make([]string, len(d.Relations))
	for i, r := range d.Relations {
		if d.EntityByID(r.EntityA) == nil || d.EntityByID(r.EntityB) == nil {
			return "", fmt.Errorf("erdiagram: relationship %q - %q references an unknown entity",
				r.EntityA, r.EntityB)
		}
		names[i] = fmt.Sprintf("rel%d", i)
		// Mermaid 在 ER 边上设 labelpos 'c'，并把角色文字量出来的
		// 尺寸交给 dagre，于是标签拥有自己的虚拟位置，
		// 落在层与层之间，而不是压在实体盒上。
		label := &dagre.EdgeLabel{Minlen: 1, Weight: 1, Labelpos: "c"}
		if r.RoleA != "" {
			label.Width, label.Height = labelSize(r.RoleA, th)
		}
		g.SetEdge(r.EntityA, r.EntityB, label, names[i])
	}

	rankdir := string(d.Direction)
	if rankdir == "" {
		rankdir = string(TB)
	}
	opts := dagre.Options{
		Rankdir: rankdir,
		Nodesep: cfgNodeSpacing,
		Ranksep: cfgRankSpacing,
		MarginX: cfgViewportPad,
		MarginY: cfgViewportPad,
	}
	if err := dagre.Layout(g, opts); err != nil {
		return "", fmt.Errorf("erdiagram: layout: %w", err)
	}

	placed := make(map[string]*placedEntity, len(d.Entities))
	for _, e := range d.Entities {
		nl, ok := g.Node(e.ID).(*dagre.NodeLabel)
		if !ok || nl == nil {
			return "", fmt.Errorf("erdiagram: entity %q was not laid out", e.ID)
		}
		placed[e.ID] = &placedEntity{box: boxes[e.ID], x: nl.X, y: nl.Y}
	}

	routes := make([]route, 0, len(d.Relations))
	for i, r := range d.Relations {
		el, ok := g.Edge(r.EntityA, r.EntityB, names[i]).(*dagre.EdgeLabel)
		if !ok || el == nil || len(el.Points) < 2 {
			// 降级而不是报错：没有路线的关系
			// （被布局塌缩掉的自环）干脆不画，
			// 它的标签也一并丢弃。
			continue
		}
		routes = append(routes, route{r: r, pts: el.Points})
	}

	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	add := func(x, y float64) {
		minX = math.Min(minX, x)
		minY = math.Min(minY, y)
		maxX = math.Max(maxX, x)
		maxY = math.Max(maxY, y)
	}
	for _, pe := range placed {
		add(pe.x-pe.box.width/2, pe.y-pe.box.height/2)
		add(pe.x+pe.box.width/2, pe.y+pe.box.height/2)
	}
	for _, rt := range routes {
		for _, p := range rt.pts {
			add(p.X, p.Y)
		}
		if rt.r.RoleA != "" {
			if w, h := labelSize(rt.r.RoleA, th); w > 0 {
				x, y := rt.labelPoint(placed)
				add(x-w/2, y-h/2)
				add(x+w/2, y+h/2)
			}
		}
	}

	doc := render.NewDoc()
	if math.IsInf(minX, 1) {
		// 没有东西可画：一份空但合法的文档。
		doc.SetSize(1, 1)
		return doc.String(), nil
	}
	// 分三遍画，确保任何描边都不会落到字形上：先画关系线和
	// 它们的基数标记（标记伸进实体盒的那一半会被盒子盖住，
	// 这正是 Mermaid 鸦爪标记的样子），再画实体表，
	// 最后画带各自不透明底板的关系标签，
	// 这样路线或相邻盒子都切不到
	// 角色文字。
	for _, rt := range routes {
		drawRelationshipRoute(doc, rt, placed, th)
	}
	for _, e := range d.Entities {
		pe := placed[e.ID]
		pe.box.draw(doc, pe.x, pe.y, th)
	}
	for _, rt := range routes {
		drawRelationshipLabel(doc, rt, placed, th)
	}
	if d.Title != "" {
		const titleSize = 18.0
		baseline := minY - cfgTitleTopMargin
		doc.Text((minX+maxX)/2, baseline, d.Title, render.TextStyle{
			Family: th.FontFamily, Size: titleSize,
			Color:  orDefault(th.NodeText, "#333333"),
			Anchor: "middle",
		}, "")
		minY -= cfgTitleTopMargin + titleSize*text.LineHeightFactor
	}

	doc.MinX = minX - cfgViewportPad
	doc.MinY = minY - cfgViewportPad
	doc.SetSize(maxX-minX+2*cfgViewportPad, maxY-minY+2*cfgViewportPad)
	return doc.String(), nil
}
