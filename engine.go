package mermaid

import (
	"fmt"

	"github.com/xmengnet/go-mermaid/agentflow"
	"github.com/xmengnet/go-mermaid/architecture"
	"github.com/xmengnet/go-mermaid/block"
	"github.com/xmengnet/go-mermaid/c4"
	"github.com/xmengnet/go-mermaid/classdiagram"
	"github.com/xmengnet/go-mermaid/cynefin"
	"github.com/xmengnet/go-mermaid/erdiagram"
	"github.com/xmengnet/go-mermaid/eventmodeling"
	"github.com/xmengnet/go-mermaid/flow"
	"github.com/xmengnet/go-mermaid/gantt"
	"github.com/xmengnet/go-mermaid/gitgraph"
	"github.com/xmengnet/go-mermaid/info"
	"github.com/xmengnet/go-mermaid/ishikawa"
	"github.com/xmengnet/go-mermaid/journey"
	"github.com/xmengnet/go-mermaid/kanban"
	"github.com/xmengnet/go-mermaid/mindmap"
	"github.com/xmengnet/go-mermaid/packet"
	"github.com/xmengnet/go-mermaid/pie"
	"github.com/xmengnet/go-mermaid/quadrant"
	"github.com/xmengnet/go-mermaid/radar"
	"github.com/xmengnet/go-mermaid/railroad"
	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/requirement"
	"github.com/xmengnet/go-mermaid/sankey"
	"github.com/xmengnet/go-mermaid/sequence"
	"github.com/xmengnet/go-mermaid/statediagram"
	"github.com/xmengnet/go-mermaid/swimlanes"
	"github.com/xmengnet/go-mermaid/timeline"
	"github.com/xmengnet/go-mermaid/treemap"
	"github.com/xmengnet/go-mermaid/treeview"
	"github.com/xmengnet/go-mermaid/usecase"
	"github.com/xmengnet/go-mermaid/venn"
	"github.com/xmengnet/go-mermaid/wardley"
	"github.com/xmengnet/go-mermaid/xychart"
)

// renderNew 是自研移植引擎：Mermaid 12.4.1 的解析器与渲染器、
// dagre-d3-es 布局，以及自写的 SVG 构建器。
func renderNew(body, title string, opt ThemeOptions) (string, error) {
	th := themeFromOptions(opt)
	switch DetectKind(body) {
	case KindSequence:
		d, err := sequence.Parse(body)
		if err != nil {
			return "", err
		}
		if title != "" {
			d.Title = title
		}
		return sequence.Render(d, th)
	case KindClass:
		d, err := classdiagram.Parse(body)
		if err != nil {
			return "", err
		}
		if title != "" {
			d.Title = title
		}
		return classdiagram.Render(d, th)
	case KindState:
		d, err := statediagram.Parse(body)
		if err != nil {
			return "", err
		}
		if title != "" {
			d.Title = title
		}
		return statediagram.Render(d, th)
	case KindER:
		d, err := erdiagram.Parse(body)
		if err != nil {
			return "", err
		}
		if title != "" {
			d.Title = title
		}
		return erdiagram.Render(d, th)
	case KindPie:
		d, err := pie.Parse(body)
		if err != nil {
			return "", err
		}
		if title != "" {
			d.Title = title
		}
		return pie.Render(d, th)
	case KindGantt:
		d, err := gantt.Parse(body)
		if err != nil {
			return "", err
		}
		if title != "" {
			d.Title = title
		}
		return gantt.Render(d, th)
	case KindGitGraph:
		d, err := gitgraph.Parse(body)
		if err != nil {
			return "", err
		}
		if title != "" {
			d.Title = title
		}
		return gitgraph.Render(d, th)
	case KindMindmap:
		d, err := mindmap.Parse(body)
		if err != nil {
			return "", err
		}
		if title != "" {
			d.Title = title
		}
		return mindmap.Render(d, th)
	case KindTimeline:
		d, err := timeline.Parse(body)
		if err != nil {
			return "", err
		}
		if title != "" {
			d.Title = title
		}
		return timeline.Render(d, th)
	case KindInfo:
		d, err := info.Parse(body)
		if err != nil {
			return "", err
		}
		if title != "" {
			d.Title = title
		}
		return info.Render(d, th)
	case KindPacket:
		d, err := packet.Parse(body)
		if err != nil {
			return "", err
		}
		if title != "" {
			d.Title = title
		}
		return packet.Render(d, th)
	case KindTreemap:
		d, err := treemap.Parse(body)
		if err != nil {
			return "", err
		}
		if title != "" {
			d.Title = title
		}
		return treemap.Render(d, th)
	case KindTreeView:
		d, err := treeview.Parse(body)
		if err != nil {
			return "", err
		}
		if title != "" {
			d.Title = title
		}
		return treeview.Render(d, th)
	case KindSwimlanes:
		d, err := swimlanes.Parse(body)
		if err != nil {
			return "", err
		}
		if title != "" {
			d.Title = title
		}
		return swimlanes.Render(d, th)
	case KindRequirement:
		d, err := requirement.Parse(body)
		if err != nil {
			return "", err
		}
		if title != "" {
			d.Title = title
		}
		return requirement.Render(d, th)
	case KindKanban:
		d, err := kanban.Parse(body)
		if err != nil {
			return "", err
		}
		if title != "" {
			d.Title = title
		}
		return kanban.Render(d, th)
	case KindSankey:
		d, err := sankey.Parse(body)
		if err != nil {
			return "", err
		}
		if title != "" {
			d.Title = title
		}
		return sankey.Render(d, th)
	case KindRadar:
		d, err := radar.Parse(body)
		if err != nil {
			return "", err
		}
		if title != "" {
			d.Title = title
		}
		return radar.Render(d, th)
	case KindBlock:
		d, err := block.Parse(body)
		if err != nil {
			return "", err
		}
		if title != "" {
			d.Title = title
		}
		return block.Render(d, th)
	case KindJourney:
		d, err := journey.Parse(body)
		if err != nil {
			return "", err
		}
		if title != "" {
			d.Title = title
		}
		return journey.Render(d, th)
	case KindQuadrant:
		d, err := quadrant.Parse(body)
		if err != nil {
			return "", err
		}
		if title != "" {
			d.Title = title
		}
		return quadrant.Render(d, th)
	case KindVenn:
		d, err := venn.Parse(body)
		if err != nil {
			return "", err
		}
		if title != "" {
			d.Title = title
		}
		return venn.Render(d, th)
	case KindIshikawa:
		d, err := ishikawa.Parse(body)
		if err != nil {
			return "", err
		}
		if title != "" {
			d.Title = title
		}
		return ishikawa.Render(d, th)
	case KindCynefin:
		d, err := cynefin.Parse(body)
		if err != nil {
			return "", err
		}
		if title != "" {
			d.Title = title
		}
		return cynefin.Render(d, th)
	case KindC4:
		d, err := c4.Parse(body)
		if err != nil {
			return "", err
		}
		if title != "" {
			d.Title = title
		}
		return c4.Render(d, th)
	case KindArchitecture:
		d, err := architecture.Parse(body)
		if err != nil {
			return "", err
		}
		if title != "" {
			d.Title = title
		}
		return architecture.Render(d, th)
	case KindRailroad:
		d, err := railroad.Parse(body)
		if err != nil {
			return "", err
		}
		if title != "" {
			d.Title = title
		}
		return railroad.Render(d, th)
	case KindWardley:
		d, err := wardley.Parse(body)
		if err != nil {
			return "", err
		}
		if title != "" {
			d.Title = title
		}
		return wardley.Render(d, th)
	case KindEventModeling:
		d, err := eventmodeling.Parse(body)
		if err != nil {
			return "", err
		}
		if title != "" {
			d.Title = title
		}
		return eventmodeling.Render(d, th)
	case KindUsecase:
		d, err := usecase.Parse(body)
		if err != nil {
			return "", err
		}
		if title != "" {
			d.Title = title
		}
		return usecase.Render(d, th)
	case KindXYChart:
		d, err := xychart.Parse(body)
		if err != nil {
			return "", err
		}
		if title != "" {
			d.Title = title
		}
		return xychart.Render(d, th)
	case KindAgentflow:
		d, err := agentflow.Parse(body)
		if err != nil {
			return "", err
		}
		if title != "" {
			d.Title = title
		}
		return agentflow.Render(d, th)
	}
	if name, ok := unsupportedChartName(body); ok {
		return "", fmt.Errorf("%w: %s", ErrUnsupportedChartType, name)
	}
	d, err := flow.Parse(body)
	if err != nil {
		return "", err
	}
	d.Title = title
	return flow.Render(d, th)
}

// themeFromOptions 把公开的调色板映射到渲染器内部的 theme。
func themeFromOptions(opt ThemeOptions) render.Theme {
	th := render.DefaultTheme(opt.Dark)
	if opt.FontSize > 0 {
		th.FontSize = opt.FontSize
	}
	if opt.FontFamily != "" {
		th.FontFamily = opt.FontFamily
	}
	if opt.NodeFill != "" {
		th.NodeFill = opt.NodeFill
	}
	if opt.NodeStroke != "" {
		th.NodeStroke = opt.NodeStroke
	}
	if opt.TextFill != "" {
		th.NodeText = opt.TextFill
		th.LineText = opt.TextFill
	}
	if opt.LineStroke != "" {
		th.LineStroke = opt.LineStroke
	}
	if opt.LineTextFill != "" {
		th.LineText = opt.LineTextFill
	}
	if opt.LineTextBg != "" {
		th.LineLabelBg = opt.LineTextBg
	}
	if len(opt.Palette) > 0 {
		th.Palette = opt.Palette
	}
	if opt.Dark {
		th.ClusterFill = "#11161d"
		th.ClusterStroke = "#30363d"
		th.ClusterText = "#8b949e"
	} else {
		th.ClusterFill = "#f6f8fa"
		th.ClusterStroke = "#d0d7de"
		th.ClusterText = "#57606a"
	}
	return th
}
