package mermaid

import (
	"fmt"

	"github.com/xmengnet/go-mermaid/classdiagram"
	"github.com/xmengnet/go-mermaid/erdiagram"
	"github.com/xmengnet/go-mermaid/flow"
	"github.com/xmengnet/go-mermaid/gantt"
	"github.com/xmengnet/go-mermaid/gitgraph"
	"github.com/xmengnet/go-mermaid/info"
	"github.com/xmengnet/go-mermaid/mindmap"
	"github.com/xmengnet/go-mermaid/packet"
	"github.com/xmengnet/go-mermaid/pie"
	"github.com/xmengnet/go-mermaid/render"
	"github.com/xmengnet/go-mermaid/sequence"
	"github.com/xmengnet/go-mermaid/statediagram"
	"github.com/xmengnet/go-mermaid/timeline"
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
