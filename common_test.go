package mermaid

import "testing"

func TestDetectKind(t *testing.T) {
	cases := map[string]Kind{
		"flowchart TD\n A-->B":         KindFlowchart,
		"graph LR\n A-->B":             KindFlowchart,
		"sequenceDiagram\n A->>B: hi":  KindSequence,
		"classDiagram\n class A":       KindClass,
		"stateDiagram-v2\n [*] --> A":  KindState,
		"erDiagram\n A ||--o{ B : has": KindER,
		"pie\n \"a\" : 1":              KindPie,
		"gantt\n title x":              KindGantt,
		"gitGraph\n commit":            KindGitGraph,
		"mindmap\n  root":              KindMindmap,
		"timeline\n 2020 : x":          KindTimeline,
		"info\n showInfo":              KindInfo,
		"packet\n 0-7: \"a\"":          KindPacket,
		"":                             KindFlowchart,
	}
	for src, want := range cases {
		if got := DetectKind(src); got != want {
			t.Errorf("DetectKind(%q) = %q, want %q", src, got, want)
		}
	}
}

func TestStripFrontmatter(t *testing.T) {
	body, title := stripFrontmatter("---\ntitle: 请求流程\n---\nflowchart TD\n A-->B\n")
	if title != "请求流程" {
		t.Errorf("title = %q", title)
	}
	if body != "flowchart TD\n A-->B\n" {
		t.Errorf("body = %q", body)
	}
}

func TestUnsupportedChartName(t *testing.T) {
	for _, src := range []string{"kanban\n todo", "journey\n title x", "quadrantChart\n x-axis a --> b"} {
		if _, ok := unsupportedChartName(src); !ok {
			t.Errorf("%q should be unsupported", src)
		}
	}
	for _, src := range []string{"flowchart TD\n A-->B", "mindmap\n root", "timeline\n 2020 : x", "info\n showInfo", "packet\n 0-7: \"a\""} {
		if _, ok := unsupportedChartName(src); ok {
			t.Errorf("%q must not be unsupported", src)
		}
	}
}

func TestDetectKindSkipsMultilineDirective(t *testing.T) {
	src := `%%{init: {
  "theme": "base"
} }%%
sequenceDiagram
 A->>B: hi
`
	if got := DetectKind(src); got != KindSequence {
		t.Fatalf("DetectKind with multi-line directive = %q, want sequence", got)
	}
}
