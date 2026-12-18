package mermaid

import (
	"strings"

	"github.com/xmengnet/go-mermaid/diagram"
)

// Kind 是 Mermaid 图表类型标识。
type Kind string

const (
	KindFlowchart     Kind = "flowchart"
	KindSequence      Kind = "sequenceDiagram"
	KindClass         Kind = "classDiagram"
	KindState         Kind = "stateDiagram"
	KindER            Kind = "erDiagram"
	KindPie           Kind = "pie"
	KindGantt         Kind = "gantt"
	KindGitGraph      Kind = "gitGraph"
	KindMindmap       Kind = "mindmap"
	KindTimeline      Kind = "timeline"
	KindInfo          Kind = "info"
	KindPacket        Kind = "packet"
	KindTreemap       Kind = "treemap"
	KindTreeView      Kind = "treeView"
	KindSwimlanes     Kind = "swimlane"
	KindRequirement   Kind = "requirementDiagram"
	KindKanban        Kind = "kanban"
	KindSankey        Kind = "sankey"
	KindRadar         Kind = "radar"
	KindBlock         Kind = "block"
	KindJourney       Kind = "journey"
	KindQuadrant      Kind = "quadrantChart"
	KindVenn          Kind = "venn"
	KindIshikawa      Kind = "ishikawa"
	KindCynefin       Kind = "cynefin"
	KindC4            Kind = "c4"
	KindArchitecture  Kind = "architecture"
	KindRailroad      Kind = "railroad"
	KindWardley       Kind = "wardley"
	KindEventModeling Kind = "eventmodeling"
	KindUsecase       Kind = "usecase"
	KindXYChart       Kind = "xychart"
	KindAgentflow     Kind = "agentflow"
)

// DetectKind 读取源码首个有效行判定图表类型。
// 缺省（未写 graph/flowchart 声明）时按流程图处理，保持历史行为。
func DetectKind(src string) Kind {
	for _, line := range effectiveLines(src) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		lower := strings.ToLower(line)
		switch {
		case strings.HasPrefix(lower, "sequencediagram"):
			return KindSequence
		case strings.HasPrefix(lower, "classdiagram"):
			return KindClass
		case strings.HasPrefix(lower, "statediagram"):
			return KindState
		case strings.HasPrefix(lower, "erdiagram"):
			return KindER
		case lower == "pie" || strings.HasPrefix(lower, "pie "):
			return KindPie
		case lower == "gantt" || strings.HasPrefix(lower, "gantt "):
			return KindGantt
		case strings.HasPrefix(lower, "gitgraph"):
			return KindGitGraph
		case strings.HasPrefix(lower, "mindmap"):
			return KindMindmap
		case strings.HasPrefix(lower, "timeline"):
			return KindTimeline
		case lower == "info" || strings.HasPrefix(lower, "info ") || strings.HasPrefix(lower, "info\t"):
			return KindInfo
		case lower == "packet" || strings.HasPrefix(lower, "packet ") || strings.HasPrefix(lower, "packet-beta"):
			return KindPacket
		case lower == "treemap" || strings.HasPrefix(lower, "treemap ") || strings.HasPrefix(lower, "treemap-beta"):
			return KindTreemap
		case lower == "treeview" || strings.HasPrefix(lower, "treeview ") || strings.HasPrefix(lower, "treeview-beta"):
			return KindTreeView
		case lower == "swimlane-beta" || strings.HasPrefix(lower, "swimlane-beta "):
			return KindSwimlanes
		case lower == "requirement" || strings.HasPrefix(lower, "requirement ") || strings.HasPrefix(lower, "requirementdiagram"):
			return KindRequirement
		case lower == "kanban" || strings.HasPrefix(lower, "kanban "):
			return KindKanban
		case lower == "sankey" || strings.HasPrefix(lower, "sankey ") || strings.HasPrefix(lower, "sankey-beta"):
			return KindSankey
		case lower == "radar" || strings.HasPrefix(lower, "radar ") || strings.HasPrefix(lower, "radar-beta"):
			return KindRadar
		case lower == "block" || strings.HasPrefix(lower, "block ") || strings.HasPrefix(lower, "block-beta"):
			return KindBlock
		case lower == "journey" || strings.HasPrefix(lower, "journey "):
			return KindJourney
		case lower == "quadrantchart" || strings.HasPrefix(lower, "quadrantchart "):
			return KindQuadrant
		case lower == "venn-beta" || strings.HasPrefix(lower, "venn-beta "):
			return KindVenn
		case lower == "ishikawa" || strings.HasPrefix(lower, "ishikawa ") || strings.HasPrefix(lower, "ishikawa-beta"):
			return KindIshikawa
		case lower == "cynefin-beta" || strings.HasPrefix(lower, "cynefin-beta ") || strings.HasPrefix(lower, "cynefin-beta:"):
			return KindCynefin
		case strings.HasPrefix(lower, "c4context") || strings.HasPrefix(lower, "c4container") ||
			strings.HasPrefix(lower, "c4component") || strings.HasPrefix(lower, "c4dynamic") ||
			strings.HasPrefix(lower, "c4deployment"):
			return KindC4
		case lower == "architecture" || strings.HasPrefix(lower, "architecture ") || strings.HasPrefix(lower, "architecture-beta"):
			return KindArchitecture
		case strings.HasPrefix(lower, "railroad-beta") || strings.HasPrefix(lower, "railroad-abnf-beta") ||
			strings.HasPrefix(lower, "railroad-ebnf-beta") || strings.HasPrefix(lower, "railroad-peg-beta"):
			return KindRailroad
		case lower == "wardley-beta" || strings.HasPrefix(lower, "wardley-beta "):
			return KindWardley
		case lower == "eventmodeling" || strings.HasPrefix(lower, "eventmodeling "):
			return KindEventModeling
		case lower == "usecase-beta" || strings.HasPrefix(lower, "usecase-beta "):
			return KindUsecase
		case lower == "xychart" || strings.HasPrefix(lower, "xychart ") || strings.HasPrefix(lower, "xychart-beta"):
			return KindXYChart
		case lower == "agentflow" || strings.HasPrefix(lower, "agentflow ") || strings.HasPrefix(lower, "agentflow-beta"):
			return KindAgentflow
		}
		return KindFlowchart
	}
	return KindFlowchart
}

// unsupportedChartName 识别尚未实现的图表类型，返回其声明名。
func unsupportedChartName(src string) (string, bool) {
	for _, line := range effectiveLines(src) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		lower := strings.ToLower(line)
		for _, prefix := range []string{

			"zenuml",
		} {
			if lower == prefix || strings.HasPrefix(lower, prefix+" ") || strings.HasPrefix(lower, prefix+"-") {
				return strings.Fields(line)[0], true
			}
		}
		return "", false
	}
	return "", false
}

// stripFrontmatter 去除 Mermaid YAML Frontmatter 并提取 title。
func stripFrontmatter(src string) (body, title string) {
	return diagram.StripFrontmatter(src)
}

// effectiveLines 返回图表正文：去掉 front matter、注释和 %%{…}%% 指令，
// 包括跨多行的指令。类型检测只看首个有效行，而多行的 init 块
// 不能把图表头藏起来。

func effectiveLines(src string) []string {
	body, _ := stripFrontmatter(src)
	var out []string
	inDirective := false
	for _, line := range strings.Split(body, "\n") {
		trim := strings.TrimSpace(line)
		if inDirective {
			if strings.Contains(trim, "}%%") {
				inDirective = false
			}
			continue
		}
		if strings.HasPrefix(trim, "%%{") {
			if !strings.Contains(trim, "}%%") {
				inDirective = true
			}
			continue
		}
		if strings.HasPrefix(trim, "%%") {
			continue
		}
		out = append(out, line)
	}
	return out
}
