package usecase

import (
	"errors"
	"strings"
	"testing"
)

func mustParse(t *testing.T, src string) *Diagram {
	t.Helper()
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v\n%s", err, src)
	}
	return d
}

func TestParse_HeaderAndDirection(t *testing.T) {
	d := mustParse(t, "usecase-beta\n")
	if d.Direction != LR {
		t.Errorf("default direction = %q, want LR", d.Direction)
	}
	d = mustParse(t, "usecase-beta\ndirection TD\n")
	if d.Direction != TD {
		t.Errorf("direction = %q, want TD", d.Direction)
	}
	for _, dir := range []Direction{LR, RL, TD, TB, BT} {
		d := mustParse(t, "usecase-beta\ndirection "+string(dir)+"\n")
		if d.Direction != dir {
			t.Errorf("direction = %q, want %q", d.Direction, dir)
		}
	}
}

func TestParse_MissingHeader(t *testing.T) {
	_, err := Parse("actor Customer\n")
	if err == nil {
		t.Fatal("expected an error for a missing header")
	}
	var pe *ParseError
	if !errors.As(err, &pe) {
		t.Fatalf("error type = %T, want *ParseError", err)
	}
	if pe.Line != 1 {
		t.Errorf("line = %d, want 1", pe.Line)
	}
}

func TestParse_ActorsAndUseCases(t *testing.T) {
	d := mustParse(t, `usecase-beta
actor Customer
actor Admin("Main administrator")
Login("Sign in")
Report[Generate report]
`)
	if len(d.Actors) != 2 {
		t.Fatalf("actors = %d: %+v", len(d.Actors), d.Actors)
	}
	if a := d.ActorByID("Customer"); a == nil || a.Label != "Customer" {
		t.Errorf("Customer = %+v", a)
	}
	if a := d.ActorByID("Admin"); a == nil || a.Label != "Main administrator" {
		t.Errorf("Admin = %+v", a)
	}
	if u := d.UseCaseByID("Login"); u == nil || u.Label != "Sign in" || u.Shape != ShapeEllipse {
		t.Errorf("Login = %+v", u)
	}
	if u := d.UseCaseByID("Report"); u == nil || u.Label != "Generate report" || u.Shape != ShapeRect {
		t.Errorf("Report = %+v", u)
	}
}

func TestParse_QuotedEntityGetsDerivedID(t *testing.T) {
	d := mustParse(t, `usecase-beta
"Reset password"
`)
	if u := d.UseCaseByID("Reset_password"); u == nil {
		t.Fatalf("use cases = %+v", d.UseCases)
	} else if u.Label != "Reset password" {
		t.Errorf("label = %q", u.Label)
	}
}

func TestParse_SystemBoundary(t *testing.T) {
	d := mustParse(t, `usecase-beta
systemBoundary Storefront["Storefront"]@{ type: package }
  Browse("Browse catalogue")
  actor Clerk
end
systemBoundary Fulfilment
  Track("Track delivery")
end
`)
	if len(d.Boundaries) != 2 {
		t.Fatalf("boundaries = %d", len(d.Boundaries))
	}
	sb := d.BoundaryByID("Storefront")
	if sb == nil {
		t.Fatal("Storefront boundary missing")
	}
	if sb.Label != "Storefront" || sb.Type != BoundaryPackage {
		t.Errorf("Storefront = %+v", sb)
	}
	if len(sb.Members) != 2 || sb.Members[0] != "Browse" || sb.Members[1] != "Clerk" {
		t.Errorf("members = %v", sb.Members)
	}
	if u := d.UseCaseByID("Browse"); u == nil || u.Boundary != "Storefront" {
		t.Errorf("Browse = %+v", u)
	}
	if a := d.ActorByID("Clerk"); a == nil || a.Boundary != "Storefront" {
		t.Errorf("Clerk = %+v", a)
	}
	if fb := d.BoundaryByID("Fulfilment"); fb == nil || fb.Type != BoundaryRect {
		t.Errorf("Fulfilment = %+v", fb)
	}
}

func TestParse_BoundaryQuotedTitleDerivesID(t *testing.T) {
	d := mustParse(t, `usecase-beta
systemBoundary "Payment service"
  Authorize("Authorize payment")
end
Payment_service@{ type: package }
`)
	b := d.BoundaryByID("Payment_service")
	if b == nil {
		t.Fatalf("boundaries = %+v", d.Boundaries)
	}
	if b.Label != "Payment service" {
		t.Errorf("label = %q", b.Label)
	}
	if b.Type != BoundaryPackage {
		t.Errorf("type = %q, want package", b.Type)
	}
	if len(d.UseCases) != 1 {
		t.Errorf("use cases = %+v", d.UseCases)
	}
}

func TestParse_Relationships(t *testing.T) {
	d := mustParse(t, `usecase-beta
actor User
actor Support
Start
Finish
User --> Start
Start <-- Support
Start -- Finish
User --o Start
Start o-- Support
User --x Finish
Finish x-- Support
`)
	if len(d.Relations) != 7 {
		t.Fatalf("relations = %d", len(d.Relations))
	}
	cases := []struct {
		from, to string
		start    Marker
		end      Marker
	}{
		{"User", "Start", MarkerNone, MarkerPoint},
		{"Start", "Support", MarkerPoint, MarkerNone},
		{"Start", "Finish", MarkerNone, MarkerNone},
		{"User", "Start", MarkerNone, MarkerCircle},
		{"Start", "Support", MarkerCircle, MarkerNone},
		{"User", "Finish", MarkerNone, MarkerCross},
		{"Finish", "Support", MarkerCross, MarkerNone},
	}
	for i, want := range cases {
		rel := d.Relations[i]
		if rel.From != want.from || rel.To != want.to {
			t.Errorf("relation %d = %s -> %s, want %s -> %s", i, rel.From, rel.To, want.from, want.to)
		}
		if rel.StartMark != want.start || rel.EndMark != want.end {
			t.Errorf("relation %d markers = %v/%v, want %v/%v", i, rel.StartMark, rel.EndMark, want.start, want.end)
		}
		if rel.Type != RelAssociation {
			t.Errorf("relation %d type = %q", i, rel.Type)
		}
	}
}

func TestParse_IncludeExtendGeneralization(t *testing.T) {
	d := mustParse(t, `usecase-beta
actor Admin
actor Person
Checkout
Payment
ApplyCoupon
Admin --|> Person
Checkout ..> : include Payment
ApplyCoupon ..> : extend Checkout
ApplyCoupon --|> Checkout
`)
	if len(d.Relations) != 4 {
		t.Fatalf("relations = %d", len(d.Relations))
	}
	if rel := d.Relations[0]; rel.Type != RelGeneralization || rel.EndMark != MarkerTriangle {
		t.Errorf("generalization = %+v", rel)
	}
	inc := d.Relations[1]
	if inc.Type != RelInclude || !inc.Dashed || inc.EndMark != MarkerOpenArrow {
		t.Errorf("include = %+v", inc)
	}
	if got := inc.DisplayLabel(); got != "«include»" {
		t.Errorf("include label = %q", got)
	}
	ext := d.Relations[2]
	if ext.Type != RelExtend || !ext.Dashed {
		t.Errorf("extend = %+v", ext)
	}
	if got := ext.DisplayLabel(); got != "«extend»" {
		t.Errorf("extend label = %q", got)
	}
}

func TestParse_LabeledAssociation(t *testing.T) {
	d := mustParse(t, `usecase-beta
actor User
Login
User -- "include account details" --> Login
`)
	rel := d.Relations[0]
	if rel.Label != "include account details" {
		t.Errorf("label = %q", rel.Label)
	}
	if rel.Type != RelAssociation {
		t.Errorf("type = %q, want association", rel.Type)
	}
	if rel.EndMark != MarkerPoint {
		t.Errorf("end marker = %v", rel.EndMark)
	}
}

func TestParse_ExtraDashesSetMinLen(t *testing.T) {
	d := mustParse(t, `usecase-beta
A --> B
A ---> C
A ----> D
`)
	want := []int{1, 2, 3}
	for i, w := range want {
		if got := d.Relations[i].MinLen; got != w {
			t.Errorf("relation %d minlen = %d, want %d", i, got, w)
		}
	}
}

func TestParse_ExplicitEdgeID(t *testing.T) {
	d := mustParse(t, `usecase-beta
actor Customer
Checkout
Payment
Customer opens@-- "starts checkout" ---> Checkout
Checkout payment@..> : include Payment
classDef emphasized stroke:#d33
class opens,payment emphasized
style opens stroke:#06c
`)
	if rel := d.Relations[0]; rel.ID != "opens" || !rel.ExplicitID {
		t.Errorf("relation 0 = %+v", rel)
	}
	if rel := d.Relations[1]; rel.ID != "payment" || !rel.ExplicitID {
		t.Errorf("relation 1 = %+v", rel)
	}
	if got := d.Relations[0].Classes; len(got) != 1 || got[0] != "emphasized" {
		t.Errorf("classes = %v", got)
	}
	if got := d.Relations[0].Styles["stroke"]; got != "#06c" {
		t.Errorf("style stroke = %q", got)
	}
	if cd := d.ClassDefs["emphasized"]; cd == nil || cd.Styles["stroke"] != "#d33" {
		t.Errorf("classDef = %+v", cd)
	}
}

func TestParse_Notes(t *testing.T) {
	d := mustParse(t, `usecase-beta
note for Login "`+"`Requires an **active session**`"+`"
note for User "Starts the workflow"
actor User
Login("Sign in")
User --> Login
`)
	if len(d.Notes) != 2 {
		t.Fatalf("notes = %d", len(d.Notes))
	}
	if d.Notes[0].Target != "Login" || d.Notes[0].Label != "Requires an active session" {
		t.Errorf("note 0 = %+v", d.Notes[0])
	}
	if d.Notes[1].Target != "User" || d.Notes[1].Label != "Starts the workflow" {
		t.Errorf("note 1 = %+v", d.Notes[1])
	}
}

func TestParse_Comments(t *testing.T) {
	d := mustParse(t, `usecase-beta
%% Actors are declared explicitly.
actor User

%% Each relationship is a separate statement.
User --> Login
Login --> Dashboard
`)
	if len(d.Actors) != 1 || len(d.UseCases) != 2 || len(d.Relations) != 2 {
		t.Fatalf("actors=%d usecases=%d relations=%d", len(d.Actors), len(d.UseCases), len(d.Relations))
	}
}

func TestParse_FrontmatterTitle(t *testing.T) {
	d := mustParse(t, `---
title: Order system
---
usecase-beta
actor Customer
`)
	if d.Title != "Order system" {
		t.Errorf("title = %q", d.Title)
	}
}

func TestParse_Accessibility(t *testing.T) {
	d := mustParse(t, `usecase-beta
accTitle: Checkout flow
accDescr: How a customer places an order
actor Customer
`)
	if d.AccTitle != "Checkout flow" {
		t.Errorf("accTitle = %q", d.AccTitle)
	}
	if d.Description != "How a customer places an order" {
		t.Errorf("description = %q", d.Description)
	}

	d = mustParse(t, `usecase-beta
accDescr {
  A longer description
  spanning two lines
}
actor Customer
`)
	if !strings.Contains(d.Description, "spanning two lines") {
		t.Errorf("description = %q", d.Description)
	}
}

func TestParse_StereotypesAndMetadata(t *testing.T) {
	d := mustParse(t, `usecase-beta
actor SalesAgent("Sales agent")@{ business: true } <<Employee>>
actor Broker@{ type: hollow, business: true }
Quote("Prepare quote")@{ business: true } <<Core>>
Archive[Archive quote] <<Record>>
SalesAgent --> Quote
Broker --> Quote
Quote --> Archive
`)
	sa := d.ActorByID("SalesAgent")
	if sa == nil || !sa.Business || sa.Stereotype != "Employee" {
		t.Errorf("SalesAgent = %+v", sa)
	}
	br := d.ActorByID("Broker")
	if br == nil || br.Type != ActorHollow || !br.Business {
		t.Errorf("Broker = %+v", br)
	}
	q := d.UseCaseByID("Quote")
	if q == nil || !q.Business || q.Stereotype != "Core" {
		t.Errorf("Quote = %+v", q)
	}
	a := d.UseCaseByID("Archive")
	if a == nil || a.Shape != ShapeRect || a.Stereotype != "Record" {
		t.Errorf("Archive = %+v", a)
	}
}

func TestParse_ClassSuffix(t *testing.T) {
	d := mustParse(t, `usecase-beta
actor Customer:::external
Checkout("Checkout"):::critical
classDef external stroke-width:3px
`)
	if got := d.ActorByID("Customer").Classes; len(got) != 1 || got[0] != "external" {
		t.Errorf("actor classes = %v", got)
	}
	if got := d.UseCaseByID("Checkout").Classes; len(got) != 1 || got[0] != "critical" {
		t.Errorf("usecase classes = %v", got)
	}
}

func TestParse_RelationshipBeforeDeclaration(t *testing.T) {
	d := mustParse(t, `usecase-beta
Customer --> Checkout
actor Customer
Checkout("Place order")
`)
	if a := d.ActorByID("Customer"); a == nil {
		t.Fatalf("Customer should be an actor: %+v", d.Actors)
	}
	if u := d.UseCaseByID("Checkout"); u == nil || u.Label != "Place order" {
		t.Errorf("Checkout = %+v", u)
	}
	if len(d.Relations) != 1 {
		t.Errorf("relations = %d", len(d.Relations))
	}
}

func TestParse_EmptyBoundary(t *testing.T) {
	d := mustParse(t, `usecase-beta
systemBoundary Empty
end
`)
	if b := d.BoundaryByID("Empty"); b == nil || len(b.Members) != 0 {
		t.Errorf("boundary = %+v", b)
	}
}

func TestParse_Errors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		line int
	}{
		{"missing header", "actor A\n", 1},
		{"unknown direction", "usecase-beta\ndirection XY\n", 2},
		{"unclosed boundary", "usecase-beta\nsystemBoundary S\n  A\n", 2},
		{"stray end", "usecase-beta\nend\n", 2},
		{"bad include", "usecase-beta\nA ..> : nope B\n", 2},
		{"trailing text", "usecase-beta\nA --> B extra\n", 2},
		{"json unsupported", "usecase-beta\njson Payload@{ \"a\": 1 }\n", 2},
		{"plantuml", "usecase-beta\nskinparam monochrome true\n", 2},
		{"nested boundary", "usecase-beta\nsystemBoundary A\nsystemBoundary B\nend\n", 3},
		{"relation in boundary", "usecase-beta\nsystemBoundary A\n  X --> Y\nend\n", 3},
		{"unknown class target", "usecase-beta\nclass Nope foo\n", 2},
		{"unterminated string", "usecase-beta\nactor \"oops\n", 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(tc.src)
			if err == nil {
				t.Fatalf("expected an error for %q", tc.src)
			}
			var pe *ParseError
			if !errors.As(err, &pe) {
				t.Fatalf("error type = %T (%v), want *ParseError", err, err)
			}
			if pe.Line != tc.line {
				t.Errorf("line = %d, want %d (%v)", pe.Line, tc.line, err)
			}
		})
	}
}

func TestParse_NoPanicOnGarbage(t *testing.T) {
	inputs := []string{
		"",
		"usecase-beta\n@@@\n",
		"usecase-beta\nactor\n",
		"usecase-beta\nsystemBoundary\n",
		"usecase-beta\nnote\n",
		"usecase-beta\nA --\n",
		"usecase-beta\nA -->\n",
		"usecase-beta\nclassDef\n",
		"usecase-beta\nstyle\n",
		"usecase-beta\nA@{ type: }\n",
	}
	for _, src := range inputs {
		if _, err := Parse(src); err == nil {
			t.Errorf("expected an error for %q", src)
		}
	}
}

func TestParse_EntityKindConflict(t *testing.T) {
	_, err := Parse("usecase-beta\nactor A\nsystemBoundary A\nend\n")
	if err == nil {
		t.Fatal("expected a conflict error")
	}
	if !strings.Contains(err.Error(), "declared as both") {
		t.Errorf("error = %v", err)
	}
}

func TestParse_MarkdownStringLabel(t *testing.T) {
	d := mustParse(t, "usecase-beta\nactor Reviewer(\"`*Reviewer*`\")\nFormatted(\"`**Formatted label**\nwith a physical line break`\")\n")
	if a := d.ActorByID("Reviewer"); a == nil || a.Label != "Reviewer" {
		t.Errorf("Reviewer = %+v", a)
	}
	u := d.UseCaseByID("Formatted")
	if u == nil {
		t.Fatalf("use cases = %+v", d.UseCases)
	}
	if !strings.Contains(u.Label, "\n") {
		t.Errorf("label = %q, want a physical line break", u.Label)
	}
}

func TestParse_EntityCodes(t *testing.T) {
	d := mustParse(t, `usecase-beta
Quoted("Show #quot;quoted#quot; text")
`)
	if u := d.UseCaseByID("Quoted"); u == nil || u.Label != `Show "quoted" text` {
		t.Errorf("Quoted = %+v", u)
	}
}

// TestParse_TruncatedSourcesDoNotPanic 把示例源码逐字节截断后解析，
// 保证任何前缀都只会返回 error，不会 panic。
func TestParse_TruncatedSourcesDoNotPanic(t *testing.T) {
	src := `usecase-beta
direction LR
actor Customer("Customer")@{ business: true } <<Employee>>
systemBoundary Storefront["Storefront"]@{ type: package }
  Browse("Browse catalogue")
  Checkout[Checkout]
end
Customer -- "opens" --> Checkout
Checkout ..> : include Browse
note for Checkout "` + "`Needs a **session**`" + `"
classDef system stroke:#4b4b7a
class Storefront system
style Checkout fill:#abcdef
`
	for i := 0; i <= len(src); i++ {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("Parse panicked on prefix %d: %v", i, r)
				}
			}()
			_, _ = Parse(src[:i])
		}()
	}
}
