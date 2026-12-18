package railroad

import (
	"strings"
	"testing"
)

// mustParse 解析源码，失败即终止测试。
func mustParse(t *testing.T, src string) *Diagram {
	t.Helper()
	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse(%q): %v", src, err)
	}
	return d
}

// dump 把 AST 压成便于断言的紧凑字符串。
func dump(n *Node) string {
	if n == nil {
		return "<nil>"
	}
	switch n.Kind {
	case KindTerminal:
		return "T(" + n.Text + ")"
	case KindNonTerminal:
		return "N(" + n.Text + ")"
	case KindSpecial:
		return "S(" + n.Text + ")"
	case KindSequence:
		parts := make([]string, len(n.Elements))
		for i, e := range n.Elements {
			parts[i] = dump(e)
		}
		return "seq[" + strings.Join(parts, ",") + "]"
	case KindChoice:
		parts := make([]string, len(n.Elements))
		for i, e := range n.Elements {
			parts[i] = dump(e)
		}
		return "choice[" + strings.Join(parts, ",") + "]"
	case KindOptional:
		return "opt(" + dump(n.Element) + ")"
	case KindRepetition:
		return "rep(" + dump(n.Element) + ")"
	}
	return "?"
}

func TestParse_RailroadBasic(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"terminal", `railroad-beta
rule = terminal("hello") ;`, "T(hello)"},
		{"nonterminal", `railroad-beta
rule = nonterminal("expression") ;`, "N(expression)"},
		{"special", `railroad-beta
rule = special("any character") ;`, "S(any character)"},
		{"sequence", `railroad-beta
rule = sequence(terminal("a"), terminal("b"), terminal("c")) ;`, "seq[T(a),T(b),T(c)]"},
		{"choice", `railroad-beta
rule = choice(terminal("a"), terminal("b")) ;`, "choice[T(a),T(b)]"},
		{"optional", `railroad-beta
rule = optional(terminal("a")) ;`, "opt(T(a))"},
		{"zeroOrMore", `railroad-beta
rule = zeroOrMore(terminal("a")) ;`, "rep(T(a))"},
		{"oneOrMore", `railroad-beta
rule = oneOrMore(terminal("a")) ;`, "rep(T(a))"},
		{"collapse sequence", `railroad-beta
rule = sequence(terminal("a")) ;`, "T(a)"},
		{"collapse choice", `railroad-beta
rule = choice(terminal("a")) ;`, "T(a)"},
		{"nested", `railroad-beta
rule = sequence(choice(terminal("a"), terminal("b")), oneOrMore(terminal("c"))) ;`,
			"seq[choice[T(a),T(b)],rep(T(c))]"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := mustParse(t, tc.src)
			if d.Syntax != SyntaxRailroad {
				t.Fatalf("syntax = %q", d.Syntax)
			}
			if len(d.Rules) != 1 {
				t.Fatalf("rules = %d", len(d.Rules))
			}
			if got := dump(d.Rules[0].Def); got != tc.want {
				t.Errorf("AST = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestParse_RailroadRepetitionBounds(t *testing.T) {
	d := mustParse(t, `railroad-beta
zero = zeroOrMore(terminal("a")) ;
one = oneOrMore(terminal("a")) ;`)
	if d.Rules[0].Def.Min != 0 || d.Rules[0].Def.Max != Unbounded {
		t.Errorf("zeroOrMore bounds = %d..%d", d.Rules[0].Def.Min, d.Rules[0].Def.Max)
	}
	if d.Rules[1].Def.Min != 1 || d.Rules[1].Def.Max != Unbounded {
		t.Errorf("oneOrMore bounds = %d..%d", d.Rules[1].Def.Min, d.Rules[1].Def.Max)
	}
}

func TestParse_ABNF(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"string", `railroad-abnf-beta
rule = "hello" ;`, "T(hello)"},
		{"numval", `railroad-abnf-beta
rule = %x41 ;`, "T(%x41)"},
		{"rulename", `railroad-abnf-beta
rule = other-rule ;`, "N(other-rule)"},
		{"concatenation", `railroad-abnf-beta
rule = "a" "b" "c" ;`, "seq[T(a),T(b),T(c)]"},
		{"alternation", `railroad-abnf-beta
rule = "a" / "b" / "c" ;`, "choice[T(a),T(b),T(c)]"},
		{"optional group", `railroad-abnf-beta
rule = [ "a" ] ;`, "opt(T(a))"},
		{"group", `railroad-abnf-beta
rule = ( "a" / "b" ) "c" ;`, "seq[choice[T(a),T(b)],T(c)]"},
		{"zero-or-more", `railroad-abnf-beta
rule = *"a" ;`, "rep(T(a))"},
		{"one-or-more", `railroad-abnf-beta
rule = 1*"a" ;`, "rep(T(a))"},
		{"exact repeat", `railroad-abnf-beta
rule = 3"a" ;`, "rep(T(a))"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := mustParse(t, tc.src)
			if d.Syntax != SyntaxABNF {
				t.Fatalf("syntax = %q", d.Syntax)
			}
			if got := dump(d.Rules[0].Def); got != tc.want {
				t.Errorf("AST = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestParse_ABNFRepeatBounds(t *testing.T) {
	d := mustParse(t, `railroad-abnf-beta
a = *"x" ;
b = 1*"x" ;
c = 2*4"x" ;
d = 3"x" ;`)
	want := [][2]int{{0, Unbounded}, {1, Unbounded}, {2, 4}, {3, 3}}
	for i, w := range want {
		def := d.Rules[i].Def
		if def.Kind != KindRepetition {
			t.Fatalf("rule %d kind = %v", i, def.Kind)
		}
		if def.Min != w[0] || def.Max != w[1] {
			t.Errorf("rule %d bounds = %d..%d, want %d..%d", i, def.Min, def.Max, w[0], w[1])
		}
	}
}

func TestParse_EBNF(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"terminal", `railroad-ebnf-beta
rule = "terminal" ;`, "T(terminal)"},
		{"nonterminal", `railroad-ebnf-beta
rule = other_rule ;`, "N(other_rule)"},
		{"sequence", `railroad-ebnf-beta
rule = "a" "b" "c" ;`, "seq[T(a),T(b),T(c)]"},
		{"choice", `railroad-ebnf-beta
rule = "a" | "b" | "c" ;`, "choice[T(a),T(b),T(c)]"},
		{"optional postfix", `railroad-ebnf-beta
rule = "a"? ;`, "opt(T(a))"},
		{"iso optional", `railroad-ebnf-beta
rule = [ "a" ] ;`, "opt(T(a))"},
		{"zero-or-more", `railroad-ebnf-beta
rule = "a"* ;`, "rep(T(a))"},
		{"one-or-more", `railroad-ebnf-beta
rule = "a"+ ;`, "rep(T(a))"},
		{"iso repetition", `railroad-ebnf-beta
rule = { "a" } ;`, "rep(T(a))"},
		{"special", `railroad-ebnf-beta
rule = ? special ? ;`, "S(special)"},
		{"group", `railroad-ebnf-beta
rule = ( "a" | "b" ) "c" ;`, "seq[choice[T(a),T(b)],T(c)]"},
		{"exception", `railroad-ebnf-beta
rule = "a" - "b" ;`, "seq[T(a),T(-),T(b)]"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := mustParse(t, tc.src)
			if d.Syntax != SyntaxEBNF {
				t.Fatalf("syntax = %q", d.Syntax)
			}
			if got := dump(d.Rules[0].Def); got != tc.want {
				t.Errorf("AST = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestParse_PEG(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"literal", `railroad-peg-beta
rule <- "hello" ;`, "T(hello)"},
		{"identifier", `railroad-peg-beta
rule <- other_rule ;`, "N(other_rule)"},
		{"sequence", `railroad-peg-beta
rule <- "a" "b" "c" ;`, "seq[T(a),T(b),T(c)]"},
		{"ordered choice", `railroad-peg-beta
rule <- "a" / "b" / "c" ;`, "choice[T(a),T(b),T(c)]"},
		{"optional", `railroad-peg-beta
rule <- "a"? ;`, "opt(T(a))"},
		{"zero-or-more", `railroad-peg-beta
rule <- "a"* ;`, "rep(T(a))"},
		{"one-or-more", `railroad-peg-beta
rule <- "a"+ ;`, "rep(T(a))"},
		{"any", `railroad-peg-beta
rule <- . ;`, "S(.)"},
		{"lookahead", `railroad-peg-beta
rule <- &"a" ;`, `S(&"a")`},
		{"not-predicate", `railroad-peg-beta
rule <- !"a" ;`, `S(!"a")`},
		{"group", `railroad-peg-beta
rule <- ("a" / "b") "c" ;`, "seq[choice[T(a),T(b)],T(c)]"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := mustParse(t, tc.src)
			if d.Syntax != SyntaxPEG {
				t.Fatalf("syntax = %q", d.Syntax)
			}
			if got := dump(d.Rules[0].Def); got != tc.want {
				t.Errorf("AST = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestParse_Comments(t *testing.T) {
	cases := []struct {
		name string
		src  string
	}{
		{"railroad line comment", `railroad-beta
%% a comment
rule = terminal("a") ; %% trailing`},
		{"railroad block comment", `railroad-beta
/* block
   comment */
rule = terminal("a") ;`},
		{"abnf semicolon comment", `railroad-abnf-beta
; leading comment
rule = "a" ;`},
		{"ebnf iso comment", `railroad-ebnf-beta
(* iso comment *)
rule = "a" ;`},
		{"peg hash comment", `railroad-peg-beta
# hash comment
rule <- "a" ;`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := mustParse(t, tc.src)
			if len(d.Rules) != 1 {
				t.Fatalf("rules = %d", len(d.Rules))
			}
		})
	}
}

func TestParse_FrontmatterTitle(t *testing.T) {
	src := `---
title: My Grammar
---
railroad-beta
rule = terminal("a") ;`
	d := mustParse(t, src)
	if d.Title != "My Grammar" {
		t.Errorf("title = %q", d.Title)
	}
}

func TestParse_TitleStatementOverridesFrontmatter(t *testing.T) {
	src := `---
title: From Frontmatter
---
railroad-beta
title "From Statement"
rule = terminal("a") ;`
	d := mustParse(t, src)
	if d.Title != "From Statement" {
		t.Errorf("title = %q", d.Title)
	}
}

func TestParse_AccTitleAccDescr(t *testing.T) {
	src := `railroad-beta
accTitle: Accessible Title
accDescr: A short description
rule = terminal("a") ;`
	d := mustParse(t, src)
	if d.AccTitle != "Accessible Title" {
		t.Errorf("accTitle = %q", d.AccTitle)
	}
	if d.AccDescr != "A short description" {
		t.Errorf("accDescr = %q", d.AccDescr)
	}
}

func TestParse_EmptyRules(t *testing.T) {
	d := mustParse(t, "railroad-beta\ntitle \"Empty\"\n")
	if len(d.Rules) != 0 {
		t.Errorf("rules = %d", len(d.Rules))
	}
	if d.Title != "Empty" {
		t.Errorf("title = %q", d.Title)
	}
}

func TestParse_ErrorLineNumbers(t *testing.T) {
	cases := []struct {
		name string
		src  string
		line int
	}{
		{"missing keyword", `rule = terminal("a") ;`, 1},
		{"missing semicolon", "railroad-beta\nrule = terminal(\"a\")", 2},
		{"unterminated string", "railroad-beta\nrule = terminal(\"unclosed) ;", 2},
		{"unknown constructor", "railroad-beta\nrule = bogus(\"a\") ;", 2},
		{"abnf missing semicolon", "railroad-abnf-beta\nrule = \"a\"", 2},
		{"peg missing arrow", "railroad-peg-beta\nrule = \"a\" ;", 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(tc.src)
			if err == nil {
				t.Fatalf("expected error")
			}
			pe, ok := err.(*ParseError)
			if !ok {
				t.Fatalf("error type = %T, want *ParseError", err)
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
		"railroad-beta",
		"railroad-beta\nrule =",
		"railroad-beta\nrule = terminal(",
		"railroad-abnf-beta\nrule = %x",
		"railroad-ebnf-beta\nrule = ?",
		"railroad-peg-beta\nrule <-",
	}
	for _, src := range inputs {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("Parse(%q) panicked: %v", src, r)
				}
			}()
			_, _ = Parse(src)
		}()
	}
}

func TestParse_RuleLookup(t *testing.T) {
	d := mustParse(t, `railroad-beta
a = terminal("x") ;
b = terminal("y") ;`)
	if r := d.Rule("a"); r == nil || r.Name != "a" {
		t.Errorf("Rule(a) = %+v", r)
	}
	if r := d.Rule("missing"); r != nil {
		t.Errorf("Rule(missing) = %+v", r)
	}
}

func TestParse_AccDescrBlock(t *testing.T) {
	src := `railroad-beta
accDescr {
  line one
  line two
}
rule = terminal("a") ;`
	d := mustParse(t, src)
	if d.AccDescr != "line one\nline two" {
		t.Errorf("accDescr = %q", d.AccDescr)
	}
	if len(d.Rules) != 1 {
		t.Errorf("rules = %d", len(d.Rules))
	}
}

func TestParse_AccDescrInlineBrace(t *testing.T) {
	src := `railroad-beta
accDescr { hello world }
rule = terminal("a") ;`
	d := mustParse(t, src)
	if d.AccDescr != "hello world" {
		t.Errorf("accDescr = %q", d.AccDescr)
	}
}

func TestParse_BlockCommentBeforeKeyword(t *testing.T) {
	src := `/* leading block comment */
railroad-beta
rule = terminal("a") ;`
	d := mustParse(t, src)
	if len(d.Rules) != 1 {
		t.Fatalf("rules = %d", len(d.Rules))
	}
}
