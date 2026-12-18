package gitgraph

import (
	"math"

	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/text"
)

const (
	leftMargin  = 110.0
	topMargin   = 46.0
	commitStepX = 92.0
	laneStepY   = 72.0
	maxTextW    = 150.0
)

// Render 布局并绘制一张 git 图。
func Render(d *Diagram, th render.Theme) (string, error) {
	if d == nil || len(d.Commits) == 0 {
		return render.EmptySVG(), nil
	}
	laneOf := map[string]int{}
	for _, b := range d.Branches {
		laneOf[b.Name] = b.Lane
	}
	for _, c := range d.Commits {
		if lane, ok := laneOf[c.Branch]; ok {
			right := 0
			for _, b := range d.Branches {
				if b.Lane > right {
					right = b.Lane
				}
			}
			_ = right
			c.Lane = lane
		}
	}
	titleExtra := 0.0
	if d.Title != "" {
		titleExtra = 26
	}

	// 时间轴：LR 为从左到右，TB 为从上到下。
	for _, c := range d.Commits {
		if d.Direction == TB {
			c.X = leftMargin + float64(c.Lane)*laneStepY
			c.Y = topMargin + titleExtra + float64(c.Order)*commitStepX
		} else {
			c.X = leftMargin + float64(c.Order)*commitStepX
			c.Y = topMargin + titleExtra + float64(c.Lane)*laneStepY
		}
	}
	byID := map[string]*Commit{}
	for _, c := range d.Commits {
		byID[c.ID] = c
	}

	// 边界计算把分支标签和提交/tag 文字也算进去。
	maxX, maxY := 0.0, 0.0
	for _, c := range d.Commits {
		maxX = math.Max(maxX, c.X+80)
		maxY = math.Max(maxY, c.Y+52)
	}
	if d.Direction == TB {
		maxY = math.Max(maxY, topMargin+titleExtra+float64(len(d.Commits))*commitStepX+20)
		maxX = math.Max(maxX, leftMargin+float64(len(d.Branches))*laneStepY)
	}

	doc := render.NewDoc()
	doc.SetSize(maxX+40, maxY+20)

	labelStyle := render.TextStyle{Family: th.FontFamily, Size: 11, Color: th.LineText}
	small := render.TextStyle{Family: th.FontFamily, Size: 10, Color: th.LineText}

	// 分支标签放在留白里，因此永远不会和提交重叠。
	for _, b := range d.Branches {
		color := branchColor(b.Lane, th)
		if d.Direction == TB {
			x := leftMargin + float64(b.Lane)*laneStepY
			doc.Text(x, topMargin+titleExtra-16, b.Name, render.TextStyle{
				Family: th.FontFamily, Size: 11, Color: color, Anchor: "middle",
			}, "")
		} else {
			y := topMargin + titleExtra + float64(b.Lane)*laneStepY
			doc.Text(14, y+4, b.Name, render.TextStyle{
				Family: th.FontFamily, Size: 11, Color: color, Anchor: "start",
			}, "")
		}
	}

	// 先画分支/合并连线，再画提交图形，最后画所有文字。
	for _, c := range d.Commits {
		for _, pid := range c.Parents {
			parent := byID[pid]
			if parent == nil {
				continue
			}
			color := branchColor(c.Lane, th)
			// 分叉出去的提交沿用新泳道的颜色；合并的提交在被并回目标泳道之前
			// 沿用被合并泳道的颜色。
			if parent.Lane > c.Lane {
				color = branchColor(parent.Lane, th)
			}
			if parent.Lane == c.Lane {
				doc.Path(linePath(parent, c), "none", color, 1.6, "")
			} else {
				doc.Path(curvePath(parent, c, d.Direction), "none", color, 1.6, "")
			}
		}
	}

	for _, c := range d.Commits {
		color := branchColor(c.Lane, th)
		fill := color
		stroke := color
		switch c.Type {
		case "REVERSE":
			fill = th.LineLabelBg
		case "HIGHLIGHT":
			fill = color
		}
		doc.Circle(c.X, c.Y, 6, fill, stroke, 1.5, "")
		if c.Type == "HIGHLIGHT" {
			doc.Circle(c.X, c.Y, 9.5, "none", color, 1.2, "")
		}
		if len(c.Parents) > 1 {
			// 合并点画成一个略大的节点。
			doc.Circle(c.X, c.Y, 8.5, "none", color, 1.2, "")
		}
	}

	// 提交 id、message 与 tag 文字，其中 tag 后面垫一块底板。
	for _, c := range d.Commits {
		if d.Direction == TB {
			doc.Text(c.X+13, c.Y+4, c.ID, labelStyle, "")
			if c.Message != "" {
				doc.Text(c.X+13, c.Y+17, truncate(c.Message, 26), small, "")
			}
		} else {
			doc.Text(c.X, c.Y+19, c.ID, render.TextStyle{
				Family: th.FontFamily, Size: 10, Color: th.LineText, Anchor: "middle",
			}, "")
			if c.Message != "" {
				doc.Text(c.X, c.Y+32, truncate(c.Message, 22), render.TextStyle{
					Family: th.FontFamily, Size: 10, Color: th.LineText, Anchor: "middle",
				}, "")
			}
		}
		if c.Tag != "" {
			w := text.Measure(c.Tag, text.Style{Family: th.FontFamily, Size: 10}) + 10
			x, y := c.X, c.Y-20
			if d.Direction == TB {
				x, y = c.X+13, c.Y+30
			}
			doc.Rect(x-w/2, y-9, w, 16, 4, th.LineLabelBg, branchColor(c.Lane, th), 1, "")
			doc.Text(x, y+3, c.Tag, render.TextStyle{
				Family: th.FontFamily, Size: 10, Color: branchColor(c.Lane, th), Anchor: "middle",
			}, "")
		}
	}

	if d.Title != "" {
		doc.Text((leftMargin+maxX)/2, 22, d.Title, render.TextStyle{
			Family: th.FontFamily, Size: 16, Bold: true, Color: th.NodeText, Anchor: "middle",
		}, "")
	}
	return doc.String(), nil
}

func branchColor(lane int, th render.Theme) string {
	if len(th.Palette) == 0 {
		return th.Accent
	}
	return th.Palette[lane%len(th.Palette)]
}

func linePath(a, b *Commit) string {
	return "M " + render.Number(a.X) + " " + render.Number(a.Y) +
		" L " + render.Number(b.X) + " " + render.Number(b.Y)
}

func curvePath(a, b *Commit, dir Direction) string {
	if dir == TB {
		midY := (a.Y + b.Y) / 2
		return "M " + render.Number(a.X) + " " + render.Number(a.Y) +
			" C " + render.Number(a.X) + " " + render.Number(midY) + ", " +
			render.Number(b.X) + " " + render.Number(midY) + ", " +
			render.Number(b.X) + " " + render.Number(b.Y)
	}
	midX := (a.X + b.X) / 2
	return "M " + render.Number(a.X) + " " + render.Number(a.Y) +
		" C " + render.Number(midX) + " " + render.Number(a.Y) + ", " +
		render.Number(midX) + " " + render.Number(b.Y) + ", " +
		render.Number(b.X) + " " + render.Number(b.Y)
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
