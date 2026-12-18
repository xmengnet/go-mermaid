package sankey

import (
	"errors"
	"strings"
	"testing"
)

func mustParse(t *testing.T, src string) *Diagram {
	t.Helper()
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse(%q): %v", src, err)
	}
	return d
}

func mustParseError(t *testing.T, src string) *ParseError {
	t.Helper()
	_, err := Parse(src)
	if err == nil {
		t.Fatalf("Parse(%q) 成功了，但应当报错", src)
	}
	var pe *ParseError
	if !errors.As(err, &pe) {
		t.Fatalf("Parse(%q) error = %T (%v), want *ParseError", src, err, err)
	}
	if pe.Line <= 0 {
		t.Errorf("Parse(%q) error line = %d, want >= 1", src, pe.Line)
	}
	if !strings.HasPrefix(err.Error(), "sankey: line ") {
		t.Errorf("Parse(%q) error = %q, want prefix %q", src, err.Error(), "sankey: line ")
	}
	return pe
}

func TestParse_Header(t *testing.T) {
	for _, src := range []string{
		"sankey",
		"sankey-beta",
		"  sankey  ",
		"\tsankey-beta\t",
		"\n\nsankey\n",
		"%% 注释\nsankey-beta\n",
		"%%{init: {'theme': 'dark'}}%%\nsankey\n",
		"---\ntitle: 能源\n---\nsankey\n",
	} {
		d := mustParse(t, src)
		if len(d.Nodes) != 0 || len(d.Links) != 0 {
			t.Errorf("Parse(%q) nodes=%d links=%d, want 0/0", src, len(d.Nodes), len(d.Links))
		}
	}
}

func TestParse_FrontmatterTitle(t *testing.T) {
	d := mustParse(t, "---\ntitle: 能源流向\n---\nsankey\nA,B,1\n")
	if d.Title != "能源流向" {
		t.Errorf("Title = %q, want %q", d.Title, "能源流向")
	}
}

func TestParse_Records(t *testing.T) {
	d := mustParse(t, `sankey-beta

Agricultural 'waste',Bio-conversion,124.729
Bio-conversion,Liquid,0.597

Bio-conversion,Losses,26.862
`)
	if len(d.Nodes) != 4 {
		t.Fatalf("nodes = %d, want 4", len(d.Nodes))
	}
	wantOrder := []string{"Agricultural 'waste'", "Bio-conversion", "Liquid", "Losses"}
	for i, want := range wantOrder {
		if d.Nodes[i].ID != want {
			t.Errorf("nodes[%d].ID = %q, want %q", i, d.Nodes[i].ID, want)
		}
	}
	if len(d.Links) != 3 {
		t.Fatalf("links = %d, want 3", len(d.Links))
	}
	if d.Links[0].Source.ID != "Agricultural 'waste'" || d.Links[0].Target.ID != "Bio-conversion" {
		t.Errorf("links[0] = %s -> %s", d.Links[0].Source.ID, d.Links[0].Target.ID)
	}
	if d.Links[0].Value != 124.729 {
		t.Errorf("links[0].Value = %v, want 124.729", d.Links[0].Value)
	}
	// 节点复用：Bio-conversion 出现三次，只应有一个节点对象。
	if d.Links[1].Source != d.Links[0].Target {
		t.Errorf("Bio-conversion 没有被复用为同一个节点")
	}
}

func TestParse_QuotedFields(t *testing.T) {
	d := mustParse(t, `sankey
Pumped heat,"Heating and cooling, homes",193.026
Pumped heat,"Heating and cooling, ""homes""",70.672
`)
	if len(d.Nodes) != 3 {
		t.Fatalf("nodes = %d, want 3", len(d.Nodes))
	}
	if got := d.Nodes[1].ID; got != "Heating and cooling, homes" {
		t.Errorf("nodes[1].ID = %q", got)
	}
	if got := d.Nodes[2].ID; got != `Heating and cooling, "homes"` {
		t.Errorf("nodes[2].ID = %q", got)
	}
}

func TestParse_TrimsFields(t *testing.T) {
	d := mustParse(t, "sankey\n  A , B , 3 \n")
	if d.Nodes[0].ID != "A" || d.Nodes[1].ID != "B" {
		t.Errorf("IDs = %q, %q, want A, B", d.Nodes[0].ID, d.Nodes[1].ID)
	}
	if d.Links[0].Value != 3 {
		t.Errorf("value = %v, want 3", d.Links[0].Value)
	}
}

func TestParse_ValuePrefix(t *testing.T) {
	// 上游用 parseFloat，行尾多余文本会被忽略。
	d := mustParse(t, "sankey\nA,B,1.5 %% 说明\n")
	if d.Links[0].Value != 1.5 {
		t.Errorf("value = %v, want 1.5", d.Links[0].Value)
	}
}

func TestParse_Comments(t *testing.T) {
	d := mustParse(t, `sankey
%% source,target,value
A,B,1
  %% 缩进注释
B,C,2
`)
	if len(d.Links) != 2 {
		t.Fatalf("links = %d, want 2", len(d.Links))
	}
}

func TestParse_ConfigDefaults(t *testing.T) {
	d := mustParse(t, "sankey\nA,B,1\n")
	cfg := d.Config
	if cfg.Width != 600 || cfg.Height != 400 {
		t.Errorf("size = %v×%v, want 600×400", cfg.Width, cfg.Height)
	}
	if cfg.NodeWidth != 10 || cfg.NodePadding != 12 {
		t.Errorf("nodeWidth/nodePadding = %v/%v, want 10/12", cfg.NodeWidth, cfg.NodePadding)
	}
	if cfg.LinkColor != "gradient" || cfg.NodeAlignment != "justify" || cfg.LabelStyle != "legacy" {
		t.Errorf("linkColor/nodeAlignment/labelStyle = %q/%q/%q", cfg.LinkColor, cfg.NodeAlignment, cfg.LabelStyle)
	}
	if cfg.HideValues {
		t.Errorf("HideValues = true, want false（上游默认显示数值）")
	}
}

func TestParse_Errors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		line int
	}{
		{"空输入", "", 1},
		{"只有注释", "%% 注释\n", 1},
		{"错误 header", "flowchart TD\nA-->B\n", 1},
		{"header 带多余内容", "sankey A,B,1\n", 1},
		{"字段不足", "sankey\nA,B\n", 2},
		{"字段过多", "sankey\nA,B,1,2\n", 2},
		{"数值非法", "sankey\nA,B,abc\n", 2},
		{"数值为负", "sankey\nA,B,-1\n", 2},
		{"空 source", "sankey\n,B,1\n", 2},
		{"引号未闭合", "sankey\n\"A,B,1\n", 2},
		{"引号后有多余字符", "sankey\n\"A\"x,B,1\n", 2},
		{"行尾逗号", "sankey\nA,B,\n", 2},
		{"裸字段里有引号", "sankey\nA\"x,B,1\n", 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pe := mustParseError(t, tc.src)
			if pe.Line != tc.line {
				t.Errorf("line = %d, want %d (msg %q)", pe.Line, tc.line, pe.Msg)
			}
		})
	}
}

func TestParse_ErrorLineAfterComments(t *testing.T) {
	pe := mustParseError(t, "sankey\n%% 注释\n\nA,B,1\nC,D,oops\n")
	if pe.Line != 5 {
		t.Errorf("line = %d, want 5", pe.Line)
	}
}
