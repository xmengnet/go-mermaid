package eventmodeling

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
		t.Fatalf("Parse(%q) succeeded, want error", src)
	}
	var pe *ParseError
	if !errors.As(err, &pe) {
		t.Fatalf("Parse(%q) error type = %T (%v), want *ParseError", src, err, err)
	}
	if pe.Line <= 0 {
		t.Errorf("Parse(%q) error line = %d, want >= 1", src, pe.Line)
	}
	if !strings.HasPrefix(err.Error(), "eventmodeling: line ") {
		t.Errorf("Parse(%q) error text = %q, want prefix %q", src, err, "eventmodeling: line ")
	}
	return pe
}

func TestParse_Header_Missing(t *testing.T) {
	pe := mustParseError(t, "tf 01 ui UI")
	if pe.Line != 1 {
		t.Errorf("line = %d, want 1", pe.Line)
	}
}

func TestParse_Header_EmptySource(t *testing.T) {
	mustParseError(t, "")
}

func TestParse_SimpleFrames(t *testing.T) {
	d := mustParse(t, `eventmodeling
tf 01 ui UI
tf 02 cmd RunAction
tf 03 evt ActionExecuted`)
	if len(d.Frames) != 3 {
		t.Fatalf("frames = %d, want 3", len(d.Frames))
	}
	if d.Frames[0].Name != "01" || d.Frames[0].Type != EntityUI {
		t.Errorf("frame[0] = %+v", d.Frames[0])
	}
	if d.Frames[1].Type != EntityCommand {
		t.Errorf("frame[1] type = %q", d.Frames[1].Type)
	}
	if d.Frames[2].Type != EntityEvent {
		t.Errorf("frame[2] type = %q", d.Frames[2].Type)
	}
	if d.FrameByID("02") == nil {
		t.Error("FrameByID(02) = nil")
	}
}

func TestParse_AllEntityTypes(t *testing.T) {
	d := mustParse(t, `eventmodeling
tf 01 ui UI
tf 02 ui UI2
tf 03 cmd Command
tf 04 command Command2
tf 05 evt Event
tf 06 event Event2
tf 07 pcr Processor
tf 08 processor Processor2
tf 09 rmo ReadModel
tf 10 readmodel ReadModel2`)
	want := []EntityType{
		EntityUI, EntityUI, EntityCommand, EntityCommand, EntityEvent,
		EntityEvent, EntityProcessor, EntityProcessor, EntityReadModel, EntityReadModel,
	}
	if len(d.Frames) != len(want) {
		t.Fatalf("frames = %d", len(d.Frames))
	}
	for i, w := range want {
		if d.Frames[i].Type != w {
			t.Errorf("frame[%d] type = %q, want %q", i, d.Frames[i].Type, w)
		}
	}
}

func TestParse_QualifiedNames(t *testing.T) {
	d := mustParse(t, `eventmodeling
tf 01 ui CartUI
tf 02 cmd Inventory.AddItem
tf 03 evt Inventory.ItemAdded`)
	f := d.FrameByID("02")
	if f.Namespace != "Inventory" || f.EntityName != "AddItem" {
		t.Errorf("frame 02 = ns %q name %q", f.Namespace, f.EntityName)
	}
	if d.FrameByID("01").Namespace != "" {
		t.Errorf("frame 01 namespace = %q, want empty", d.FrameByID("01").Namespace)
	}
}

func TestParse_InlineData(t *testing.T) {
	d := mustParse(t, `eventmodeling
tf 01 cmd AddItem { productId: 7 }
tf 02 evt ItemAdded { productId: 7 }`)
	if d.FrameByID("01").DataInline != "{ productId: 7 }" {
		t.Errorf("inline = %q", d.FrameByID("01").DataInline)
	}
}

func TestParse_InlineQuotedData(t *testing.T) {
	d := mustParse(t, `eventmodeling
tf 01 cmd AddItem "productId: 7"`)
	if d.FrameByID("01").DataInline != `"productId: 7"` {
		t.Errorf("inline = %q", d.FrameByID("01").DataInline)
	}
}

func TestParse_DataBlockReference(t *testing.T) {
	d := mustParse(t, `eventmodeling
tf 01 cmd AddItem
tf 02 evt ItemAdded [[ItemAddedData]]

data ItemAddedData
{
  productId: 7
}`)
	if d.FrameByID("02").DataRef != "ItemAddedData" {
		t.Errorf("dataRef = %q", d.FrameByID("02").DataRef)
	}
	de := d.DataByName("ItemAddedData")
	if de == nil {
		t.Fatal("data entity missing")
	}
	if !strings.Contains(de.Value, "productId: 7") {
		t.Errorf("data value = %q", de.Value)
	}
}

func TestParse_MultipleSources(t *testing.T) {
	d := mustParse(t, `eventmodeling
tf 01 ui CartUI
tf 02 cmd AddItem
tf 03 cmd RemoveItem
tf 04 evt ItemChanged ->> 02 ->> 03`)
	f := d.FrameByID("04")
	if len(f.Sources) != 2 || f.Sources[0] != "02" || f.Sources[1] != "03" {
		t.Errorf("sources = %v", f.Sources)
	}
}

func TestParse_ResetFrames(t *testing.T) {
	d := mustParse(t, `eventmodeling
rf 01 ui CartUI
rf 02 cmd AddItem
rf 03 evt ItemAdded`)
	for _, f := range d.Frames {
		if !f.Reset {
			t.Errorf("frame %s should be reset", f.Name)
		}
	}
}

func TestParse_DuplicateFrameID(t *testing.T) {
	pe := mustParseError(t, `eventmodeling
tf 01 ui UI
tf 02 cmd Command
rf 01 evt Event`)
	if pe.Line != 4 {
		t.Errorf("line = %d, want 4", pe.Line)
	}
}

func TestParse_Comments(t *testing.T) {
	d := mustParse(t, `eventmodeling
%% a comment
// another comment
/* block
   comment */
tf 01 ui UI %% trailing
tf 02 cmd Command`)
	if len(d.Frames) != 2 {
		t.Fatalf("frames = %d, want 2", len(d.Frames))
	}
}

func TestParse_TitleAndAccessibility(t *testing.T) {
	d := mustParse(t, `eventmodeling
title My Model
accTitle: Accessible
accDescr: A description
tf 01 ui UI`)
	if d.Title != "My Model" {
		t.Errorf("Title = %q", d.Title)
	}
	if d.AccTitle != "Accessible" {
		t.Errorf("AccTitle = %q", d.AccTitle)
	}
	if d.AccDescr != "A description" {
		t.Errorf("AccDescr = %q", d.AccDescr)
	}
}

func TestParse_FrontmatterTitle(t *testing.T) {
	d := mustParse(t, `---
title: From Frontmatter
---
eventmodeling
tf 01 ui UI`)
	if d.Title != "From Frontmatter" {
		t.Errorf("Title = %q", d.Title)
	}
}

func TestParse_EntityDeclaration(t *testing.T) {
	d := mustParse(t, `eventmodeling
entity Inventory
tf 01 cmd Inventory.AddItem`)
	if len(d.Entities) != 1 || d.Entities[0] != "Inventory" {
		t.Errorf("entities = %v", d.Entities)
	}
}

func TestParse_Note(t *testing.T) {
	d := mustParse(t, `eventmodeling
tf 01 ui UI
note 01 {
  some note
}`)
	if len(d.Notes) != 1 || d.Notes[0].SourceFrame != "01" {
		t.Fatalf("notes = %+v", d.Notes)
	}
	if !strings.Contains(d.Notes[0].Value, "some note") {
		t.Errorf("note value = %q", d.Notes[0].Value)
	}
}

func TestParse_Gwt(t *testing.T) {
	d := mustParse(t, `eventmodeling
tf 01 cmd AddItem
gwt 01 given cmd AddItem then evt ItemAdded`)
	if len(d.Gwts) != 1 || d.Gwts[0].SourceFrame != "01" {
		t.Fatalf("gwts = %+v", d.Gwts)
	}
}

func TestParse_ErrorLineNumber(t *testing.T) {
	pe := mustParseError(t, `eventmodeling
tf 01 ui UI
tf 02 bogus Command`)
	if pe.Line != 3 {
		t.Errorf("line = %d, want 3", pe.Line)
	}
}

func TestParse_InvalidFrameID(t *testing.T) {
	mustParseError(t, `eventmodeling
tf 1234 ui UI`)
}

func TestParse_UnknownStatement(t *testing.T) {
	mustParseError(t, `eventmodeling
tf 01 ui UI
this is not valid`)
}

func TestParse_NoPanicOnGarbage(t *testing.T) {
	inputs := []string{
		"eventmodeling\ntf",
		"eventmodeling\ntf 01",
		"eventmodeling\ntf 01 ui",
		"eventmodeling\ndata X {",
		"eventmodeling\ntf 01 ui UI [[unclosed",
		"eventmodeling\ntf 01 ui UI `json",
	}
	for _, in := range inputs {
		if _, err := Parse(in); err == nil {
			t.Errorf("Parse(%q) succeeded, want error", in)
		}
	}
}
