package wardley

import (
	"errors"
	"math"
	"strings"
	"testing"
)

func approx(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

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
		t.Fatalf("Parse(%q) succeeded, want error", src)
	}
	var pe *ParseError
	if !errors.As(err, &pe) {
		t.Fatalf("Parse(%q) error type = %T (%v), want *ParseError", src, err, err)
	}
	if pe.Line <= 0 {
		t.Errorf("Parse(%q) error line = %d, want >= 1", src, pe.Line)
	}
	if !strings.HasPrefix(err.Error(), "wardley: line ") {
		t.Errorf("Parse(%q) error text = %q, want prefix %q", src, err, "wardley: line ")
	}
	return pe
}

func TestParse_Header_Missing(t *testing.T) {
	pe := mustParseError(t, "component A [0.5, 0.5]")
	if pe.Line != 1 {
		t.Errorf("line = %d, want 1", pe.Line)
	}
}

func TestParse_Header_EmptySource(t *testing.T) {
	mustParseError(t, "")
}

func TestParse_ComponentsAndLinks(t *testing.T) {
	d := mustParse(t, `wardley-beta
title Example
component Alpha [0.2, 0.1]
component Beta [0.4, 0.3]
Alpha -> Beta`)
	if d.Title != "Example" {
		t.Errorf("Title = %q, want Example", d.Title)
	}
	if len(d.Nodes) != 2 {
		t.Fatalf("nodes = %d, want 2", len(d.Nodes))
	}
	alpha := d.NodeByID("Alpha")
	if alpha == nil {
		t.Fatal("Alpha missing")
	}
	if !approx(alpha.X, 10) || !approx(alpha.Y, 20) {
		t.Errorf("Alpha = (%v,%v), want (10,20)", alpha.X, alpha.Y)
	}
	if len(d.Links) != 1 {
		t.Fatalf("links = %d, want 1", len(d.Links))
	}
	if d.Links[0].Source != "Alpha" || d.Links[0].Target != "Beta" {
		t.Errorf("link = %s->%s", d.Links[0].Source, d.Links[0].Target)
	}
}

func TestParse_FrontmatterTitle(t *testing.T) {
	d := mustParse(t, `---
title: From Frontmatter
---
wardley-beta
component A [0.5, 0.5]`)
	if d.Title != "From Frontmatter" {
		t.Errorf("Title = %q", d.Title)
	}
}

func TestParse_TitleOverridesFrontmatter(t *testing.T) {
	d := mustParse(t, `---
title: Front
---
wardley-beta
title Body
component A [0.5, 0.5]`)
	if d.Title != "Body" {
		t.Errorf("Title = %q, want Body", d.Title)
	}
}

func TestParse_Comments(t *testing.T) {
	d := mustParse(t, `wardley-beta
%% a full-line comment
%%{init: {"theme":"dark"}}%%
component A [0.5, 0.5] %% trailing comment
component B [0.6, 0.6]`)
	if len(d.Nodes) != 2 {
		t.Fatalf("nodes = %d, want 2", len(d.Nodes))
	}
	if d.NodeByID("A") == nil || d.NodeByID("B") == nil {
		t.Errorf("nodes = %v", d.Nodes)
	}
}

func TestParse_AccTitleAccDescr(t *testing.T) {
	d := mustParse(t, `wardley-beta
accTitle: My Map
accDescr: A short description
component A [0.5, 0.5]`)
	if d.AccTitle != "My Map" {
		t.Errorf("AccTitle = %q", d.AccTitle)
	}
	if d.AccDescr != "A short description" {
		t.Errorf("AccDescr = %q", d.AccDescr)
	}
}

func TestParse_AccDescrBlock(t *testing.T) {
	d := mustParse(t, `wardley-beta
accDescr {
  line one
  line two
}
component A [0.5, 0.5]`)
	if !strings.Contains(d.AccDescr, "line one") || !strings.Contains(d.AccDescr, "line two") {
		t.Errorf("AccDescr = %q", d.AccDescr)
	}
}

func TestParse_EvolutionStages(t *testing.T) {
	d := mustParse(t, `wardley-beta
evolution Genesis -> Custom -> Product -> Commodity
component A [0.5, 0.5]`)
	want := []string{"Genesis", "Custom", "Product", "Commodity"}
	if len(d.Axes.Stages) != len(want) {
		t.Fatalf("stages = %v", d.Axes.Stages)
	}
	for i := range want {
		if d.Axes.Stages[i] != want[i] {
			t.Errorf("stage[%d] = %q, want %q", i, d.Axes.Stages[i], want[i])
		}
	}
}

func TestParse_EvolutionDualLabelAndBoundaries(t *testing.T) {
	d := mustParse(t, `wardley-beta
evolution Genesis@0.3 / Concept -> Custom@0.6 / Emerging -> Product@0.85 / Converging -> Commodity@1.0 / Accepted
component A [0.5, 0.5]`)
	want := []string{
		"Genesis / Concept",
		"Custom / Emerging",
		"Product / Converging",
		"Commodity / Accepted",
	}
	for i := range want {
		if d.Axes.Stages[i] != want[i] {
			t.Errorf("stage[%d] = %q, want %q", i, d.Axes.Stages[i], want[i])
		}
	}
	wantB := []float64{0.3, 0.6, 0.85, 1.0}
	if len(d.Axes.StageBoundaries) != len(wantB) {
		t.Fatalf("boundaries = %v", d.Axes.StageBoundaries)
	}
	for i := range wantB {
		if d.Axes.StageBoundaries[i] != wantB[i] {
			t.Errorf("boundary[%d] = %v, want %v", i, d.Axes.StageBoundaries[i], wantB[i])
		}
	}
}

func TestParse_Size(t *testing.T) {
	d := mustParse(t, `wardley-beta
size [1200, 900]
component A [0.5, 0.5]`)
	if !d.HasSize || d.Width != 1200 || d.Height != 900 {
		t.Errorf("size = %vx%v has=%v", d.Width, d.Height, d.HasSize)
	}
}

func TestParse_DefaultSize(t *testing.T) {
	d := mustParse(t, "wardley-beta\ncomponent A [0.5, 0.5]")
	if d.HasSize {
		t.Error("HasSize should be false")
	}
	if d.Width != DefaultWidth || d.Height != DefaultHeight {
		t.Errorf("size = %vx%v", d.Width, d.Height)
	}
}

func TestParse_Coordinates(t *testing.T) {
	d := mustParse(t, `wardley-beta
component A [0.5, 0.25]
component B [50, 75]`)
	a := d.NodeByID("A")
	if !approx(a.X, 25) || !approx(a.Y, 50) {
		t.Errorf("A = (%v,%v), want (25,50)", a.X, a.Y)
	}
	b := d.NodeByID("B")
	if !approx(b.X, 75) || !approx(b.Y, 50) {
		t.Errorf("B = (%v,%v), want (75,50)", b.X, b.Y)
	}
}

func TestParse_CoordinateOutOfRange(t *testing.T) {
	pe := mustParseError(t, `wardley-beta
component A [101, 0.5]`)
	if pe.Line != 2 {
		t.Errorf("line = %d, want 2", pe.Line)
	}
}

func TestParse_Anchors(t *testing.T) {
	d := mustParse(t, `wardley-beta
anchor Business [0.95, 0.63]
anchor Public [0.95, 0.78]
component Tea [0.63, 0.81]`)
	var anchors int
	for _, n := range d.Nodes {
		if n.Class == ClassAnchor {
			anchors++
		}
	}
	if anchors != 2 {
		t.Errorf("anchors = %d, want 2", anchors)
	}
	b := d.NodeByID("Business")
	if b == nil || !approx(b.X, 63) || !approx(b.Y, 95) {
		t.Errorf("Business = %+v", b)
	}
}

func TestParse_ComponentDecorators(t *testing.T) {
	d := mustParse(t, `wardley-beta
component API [0.6, 0.7] (build)
component Database [0.4, 0.5] (buy)
component Cache [0.5, 0.6] (outsource)
component Cloud [0.7, 0.8] (market)
component Legacy [0.3, 0.4] (inertia)
component Bare [0.2, 0.2] inertia`)
	cases := map[string]string{
		"API":      StrategyBuild,
		"Database": StrategyBuy,
		"Cache":    StrategyOutsource,
		"Cloud":    StrategyMarket,
	}
	for id, want := range cases {
		if got := d.NodeByID(id).Strategy; got != want {
			t.Errorf("%s strategy = %q, want %q", id, got, want)
		}
	}
	if !d.NodeByID("Legacy").Inertia {
		t.Error("Legacy should have inertia")
	}
	if !d.NodeByID("Bare").Inertia {
		t.Error("Bare should have inertia")
	}
}

func TestParse_ComponentLabelOffset(t *testing.T) {
	d := mustParse(t, `wardley-beta
component A [0.5, 0.5] label [-60, 35]`)
	a := d.NodeByID("A")
	if !a.HasLabelOffset || a.LabelOffsetX != -60 || a.LabelOffsetY != 35 {
		t.Errorf("label offset = (%v,%v) has=%v", a.LabelOffsetX, a.LabelOffsetY, a.HasLabelOffset)
	}
}

func TestParse_QuotedAndHyphenNames(t *testing.T) {
	d := mustParse(t, `wardley-beta
component "Mobile App" [0.2, 0.4]
component real-time processing [0.5, 0.5]
component end-user [0.8, 0.9]`)
	if d.NodeByID("Mobile App") == nil {
		t.Error("Mobile App missing")
	}
	if d.NodeByID("real-time processing") == nil {
		t.Error("real-time processing missing")
	}
	if d.NodeByID("end-user") == nil {
		t.Error("end-user missing")
	}
}

func TestParse_LinkFlows(t *testing.T) {
	d := mustParse(t, `wardley-beta
component A [0.1, 0.1]
component B [0.2, 0.2]
component C [0.3, 0.3]
component D [0.4, 0.4]
component E [0.5, 0.5]
A -> B
B --> C
C -.-> D
D +> E`)
	if len(d.Links) != 4 {
		t.Fatalf("links = %d, want 4", len(d.Links))
	}
	if d.Links[0].Flow != FlowNone {
		t.Errorf("A->B flow = %q", d.Links[0].Flow)
	}
	if d.Links[1].Dashed {
		t.Error("B-->C should not be dashed")
	}
	if !d.Links[2].Dashed {
		t.Error("C-.->D should be dashed")
	}
	if d.Links[3].Flow != FlowForward {
		t.Errorf("D+>E flow = %q, want forward", d.Links[3].Flow)
	}
}

func TestParse_LinkPortsAndLabels(t *testing.T) {
	d := mustParse(t, `wardley-beta
component A [0.1, 0.1]
component B [0.2, 0.2]
component C [0.3, 0.3]
A +<> B; constraint
B +'flow label'> C`)
	if len(d.Links) != 2 {
		t.Fatalf("links = %d", len(d.Links))
	}
	if d.Links[0].Flow != FlowBidirectional {
		t.Errorf("flow = %q, want bidirectional", d.Links[0].Flow)
	}
	if d.Links[0].Label != "constraint" {
		t.Errorf("label = %q, want constraint", d.Links[0].Label)
	}
	if d.Links[1].Flow != FlowForward {
		t.Errorf("flow = %q, want forward", d.Links[1].Flow)
	}
	if d.Links[1].Label != "flow label" {
		t.Errorf("label = %q, want 'flow label'", d.Links[1].Label)
	}
}

func TestParse_LinkNoSpaceArrow(t *testing.T) {
	d := mustParse(t, `wardley-beta
component A [0.1, 0.1]
component B [0.2, 0.2]
A->B`)
	if len(d.Links) != 1 || d.Links[0].Source != "A" || d.Links[0].Target != "B" {
		t.Errorf("links = %+v", d.Links)
	}
}

func TestParse_LinkResolvesLabel(t *testing.T) {
	d := mustParse(t, `wardley-beta
component Kettle [0.45, 0.57]
pipeline Kettle {
  component Campfire Kettle [0.35]
}
Kettle -> Campfire Kettle`)
	if len(d.Links) != 1 {
		t.Fatalf("links = %d", len(d.Links))
	}
	if d.Links[0].Target != "Kettle_Campfire Kettle" {
		t.Errorf("target = %q, want synthetic pipeline id", d.Links[0].Target)
	}
}

func TestParse_Pipeline(t *testing.T) {
	d := mustParse(t, `wardley-beta
component Kettle [0.45, 0.57]
pipeline Kettle {
  component Campfire Kettle [0.35] label [-60, 35]
  component Electric Kettle [0.53]
}`)
	if len(d.Pipelines) != 1 {
		t.Fatalf("pipelines = %d", len(d.Pipelines))
	}
	parent := d.NodeByID("Kettle")
	if !parent.IsPipelineParent {
		t.Error("Kettle should be pipeline parent")
	}
	campfire := d.NodeByID("Kettle_Campfire Kettle")
	if campfire == nil {
		t.Fatal("Campfire Kettle missing")
	}
	if campfire.Class != ClassPipelineComponent || !campfire.InPipeline {
		t.Errorf("campfire = %+v", campfire)
	}
	if !approx(campfire.Y, parent.Y) {
		t.Errorf("campfire.Y = %v, want %v", campfire.Y, parent.Y)
	}
	if !approx(campfire.X, 35) {
		t.Errorf("campfire.X = %v, want 35", campfire.X)
	}
	if !campfire.HasLabelOffset || campfire.LabelOffsetX != -60 {
		t.Errorf("campfire label offset = %+v", campfire)
	}
}

func TestParse_PipelineUnknownParent(t *testing.T) {
	pe := mustParseError(t, `wardley-beta
pipeline Ghost {
  component A [0.3]
}`)
	if pe.Line != 2 {
		t.Errorf("line = %d, want 2", pe.Line)
	}
}

func TestParse_PipelineUnclosed(t *testing.T) {
	mustParseError(t, `wardley-beta
component Kettle [0.45, 0.57]
pipeline Kettle {
  component A [0.3]`)
}

func TestParse_Notes(t *testing.T) {
	d := mustParse(t, `wardley-beta
component API [0.6, 0.7]
note "Critical decision point" [0.65, 0.55]`)
	if len(d.Notes) != 1 {
		t.Fatalf("notes = %d", len(d.Notes))
	}
	if d.Notes[0].Text != "Critical decision point" {
		t.Errorf("note text = %q", d.Notes[0].Text)
	}
	if !approx(d.Notes[0].X, 55) || !approx(d.Notes[0].Y, 65) {
		t.Errorf("note pos = (%v,%v), want (55,65)", d.Notes[0].X, d.Notes[0].Y)
	}
}

func TestParse_Annotations(t *testing.T) {
	d := mustParse(t, `wardley-beta
component API [0.6, 0.7]
annotations [0.10, 0.90]
annotation 1,[0.60, 0.65] "Critical component"
annotation 2,[0.50, 0.50] "Performance layer"`)
	if d.AnnotationsBox == nil {
		t.Fatal("annotations box missing")
	}
	if !approx(d.AnnotationsBox.X, 90) || !approx(d.AnnotationsBox.Y, 10) {
		t.Errorf("box = (%v,%v), want (90,10)", d.AnnotationsBox.X, d.AnnotationsBox.Y)
	}
	if len(d.Annotations) != 2 {
		t.Fatalf("annotations = %d", len(d.Annotations))
	}
	if d.Annotations[0].Number != 1 || d.Annotations[0].Text != "Critical component" {
		t.Errorf("annotation[0] = %+v", d.Annotations[0])
	}
	if !approx(d.Annotations[0].Coordinates[0].X, 65) || !approx(d.Annotations[0].Coordinates[0].Y, 60) {
		t.Errorf("annotation[0] coord = %+v", d.Annotations[0].Coordinates[0])
	}
}

func TestParse_Markers(t *testing.T) {
	d := mustParse(t, `wardley-beta
accelerator "Cloud Native" [0.20, 0.85]
deaccelerator "Legacy Data" [0.40, 0.35]`)
	if len(d.Accelerators) != 1 || d.Accelerators[0].Name != "Cloud Native" {
		t.Errorf("accelerators = %+v", d.Accelerators)
	}
	if !approx(d.Accelerators[0].X, 85) || !approx(d.Accelerators[0].Y, 20) {
		t.Errorf("accelerator pos = (%v,%v)", d.Accelerators[0].X, d.Accelerators[0].Y)
	}
	if len(d.Deaccelerators) != 1 || d.Deaccelerators[0].Name != "Legacy Data" {
		t.Errorf("deaccelerators = %+v", d.Deaccelerators)
	}
}

func TestParse_Evolve(t *testing.T) {
	d := mustParse(t, `wardley-beta
component Kettle [0.35, 0.43]
evolve Kettle 0.62`)
	if len(d.Trends) != 1 {
		t.Fatalf("trends = %d", len(d.Trends))
	}
	if d.Trends[0].NodeID != "Kettle" {
		t.Errorf("trend node = %q", d.Trends[0].NodeID)
	}
	if !approx(d.Trends[0].TargetX, 62) {
		t.Errorf("trend targetX = %v, want 62", d.Trends[0].TargetX)
	}
	if !approx(d.Trends[0].TargetY, 35) {
		t.Errorf("trend targetY = %v, want 35", d.Trends[0].TargetY)
	}
}

func TestParse_EvolveUnknownNodeSkipped(t *testing.T) {
	d := mustParse(t, `wardley-beta
component Kettle [0.35, 0.43]
evolve Ghost 0.62`)
	if len(d.Trends) != 0 {
		t.Errorf("trends = %d, want 0", len(d.Trends))
	}
}

func TestParse_ErrorLineNumber(t *testing.T) {
	pe := mustParseError(t, `wardley-beta
component A [0.5, 0.5]
component B [oops, 0.5]`)
	if pe.Line != 3 {
		t.Errorf("line = %d, want 3", pe.Line)
	}
}

func TestParse_UnknownStatement(t *testing.T) {
	mustParseError(t, `wardley-beta
component A [0.5, 0.5]
this is not valid`)
}

func TestParse_NoPanicOnGarbage(t *testing.T) {
	inputs := []string{
		"wardley-beta\ncomponent",
		"wardley-beta\ncomponent A [",
		"wardley-beta\nnote unquoted [0.5, 0.5]",
		"wardley-beta\nannotation x,[0.5,0.5] \"t\"",
		"wardley-beta\nsize [0, 0]",
		"wardley-beta\npipeline A {",
	}
	for _, in := range inputs {
		if _, err := Parse(in); err == nil {
			t.Errorf("Parse(%q) succeeded, want error", in)
		}
	}
}
