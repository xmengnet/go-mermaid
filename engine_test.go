package mermaid

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xmengnet/go-mermaid/internal/svgtest"
)

// TestEngineKinds 通过公开的 Render 入口把每种受支持类型各渲染一张代表图。
// 它是移植引擎的集成门禁：每份输出都必须通过 svgtest 的保守子集校验，
// 而不只是自家 SVG 构建器认可。

func TestEngineKinds(t *testing.T) {
	cases := map[string]string{
		"flowchart": `flowchart TD
    A[开始] --> B{是否登录?}
    B -- 是 --> C[进入主页]
    B -- 否 --> D[跳转登录页]
    D --> E[输入账号密码]
    E --> F{校验通过?}
    F -- 是 --> C
    F -- 否 --> G[提示错误]
    G --> E
    C --> H([结束])
`,
		"sequence": `sequenceDiagram
    autonumber
    actor U as 用户
    participant C as 客户端
    participant S as 服务端
    U->>C: 点击提交
    C->>+S: POST /api/orders
    S-->>-C: 200 OK
    note over C,S: 完成
    C-->>U: 显示成功
`,
		"class": `classDiagram
    class Animal {
        +String name
        +makeSound() void
    }
    class Dog
    Animal <|-- Dog
`,
		"state": `stateDiagram-v2
    [*] --> 待支付
    待支付 --> 已支付 : 支付成功
    已支付 --> [*]
`,
		"er": `erDiagram
    CUSTOMER ||--o{ ORDER : places
    ORDER ||--|{ LINE_ITEM : contains
`,
		"pie": `pie showData
    title 份额
    "Chrome" : 60
    "Safari" : 25
    "Edge" : 15
`,
		"gantt": `gantt
    title 排期
    dateFormat YYYY-MM-DD
    section 阶段
    任务一 :a1, 2026-12-01, 5d
    任务二 :after a1, 3d
`,
		"gitgraph": `gitGraph
    commit id: "init"
    branch feature
    checkout feature
    commit id: "feat-1"
    checkout main
    commit id: "hotfix"
    merge feature
`,
		"mindmap": `mindmap
  root((Mindmap))
    Origins
      Long history
      Popularisation
    Research[Research]
      On effectiveness
      On features
    Tools((Tools))
`,
		"timeline": `timeline
    title History of Social Media Platform
    2002 : LinkedIn
    2004 : Facebook : Google
    2005 : YouTube
    2006 : Twitter
`,
		"info": `info showInfo
`,
		"packet": `packet
    title TCP header
    0-15: "Source port"
    16-31: "Destination port"
    32-63: "Sequence number"
`,
		"treemap": `treemap-beta
"Renderer"
    "Parse": 18
    "Layout": 26
"Support"
    "Tests": 21
`,
		"treeview": `treeView-beta
    src/
        main.go
        util.go
    README.md
`,
		"requirement": `requirementDiagram
    requirement test_req {
        id: 1
        text: the test text
        risk: high
        verifymethod: test
    }
    element test_entity {
        type: simulation
    }
    test_entity - satisfies -> test_req
`,
		"kanban": `kanban
    todo[Todo]
        task1[Write docs]@{ assigned: "alice", priority: "High" }
        task2[Add tests]
    done[Done]
        task3[Ship]
`,
		"sankey": `sankey-beta
A,B,10
B,C,5
A,C,3
`,
		"radar": `radar-beta
axis a["Speed"], b["Power"], c["Cost"]
curve one["Model A"]{80, 60, 40}
curve two["Model B"]{50, 90, 70}
`,
		"block": `block-beta
columns 3
a["Parse"] b["Layout"] c["Draw"]
a --> b
b --> c
`,
		"journey": `journey
    title My working day
    section Go to work
      Make tea: 5: Me
      Go upstairs: 3: Me
    section Work
      Do work: 1: Me, Cat
`,
		"quadrant": `quadrantChart
    title Reach and engagement
    x-axis Low Reach --> High Reach
    y-axis Low Engagement --> High Engagement
    quadrant-1 We should expand
    quadrant-2 Need to promote
    quadrant-3 Re-evaluate
    quadrant-4 May be improved
    Campaign A: [0.3, 0.6]
    Campaign B: [0.45, 0.23]
`,
		"venn": `venn-beta
    set A["Frontend"]
    set B["Backend"]
    union A,B["Full stack"]
`,
		"ishikawa": `ishikawa
    Delivery delay
        Requirements
            Unclear scope
        Testing
            Late feedback
`,
		"cynefin": `cynefin-beta:
    complex
        "Probe"
    complicated
        "Analyze"
    chaotic
        "Act"
    clear
        "Sense"
`,
		"c4": `C4Context
    title System Context
    Person(user, "User", "Uses the system")
    System(sys, "System", "Does the work")
    Rel(user, sys, "Uses")
`,
		"architecture": `architecture-beta
    group api(cloud)[API]
    service db(database)[Database] in api
    service server(server)[Server] in api
    db:L -- R:server
`,
		"railroad": `railroad-beta
title "Simple Expression"
expression = sequence(
    nonterminal("term"),
    zeroOrMore(sequence(
        choice(terminal("+"), terminal("-")),
        nonterminal("term")
    ))
) ;
term = choice(nonterminal("number"), terminal("x")) ;
`,
		"wardley": `wardley-beta
title Tea shop
anchor Business [0.95, 0.63]
component Cup of Tea [0.79, 0.61]
component Tea [0.63, 0.81]
Business -> Cup of Tea
Cup of Tea -> Tea
`,
		"eventmodeling": `eventmodeling
tf 01 ui OrderUI
tf 02 cmd Order.PlaceOrder { orderId: 42 }
tf 03 evt Order.OrderPlaced
tf 04 rmo Order.OrderList
`,
		"usecase": `usecase-beta
actor User
systemBoundary Shop["Shop"]
  Browse("Browse")
  Checkout("Checkout")
end
User --> Browse
Browse ..> : include Checkout
`,
		"xychart": `xychart-beta
    title "Sales"
    x-axis [Jan, Feb, Mar]
    y-axis "Revenue" 0 --> 100
    bar [20, 50, 80]
    line [10, 40, 70]
`,
		"agentflow": `agentflow
a["Plan"] --> b["Execute"]
b --> c{"Done?"}
c -- yes --> d["Report"]
c -- no --> b
`,
		"swimlanes": `swimlane-beta TD
    subgraph Requester
        A[Create request] --> B[Submit]
    end
    subgraph Approver
        B --> C[Review]
        C --> D[Approve]
    end
`,
	}
	dir := filepath.Join(os.TempDir(), "go-mermaid")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, src := range cases {
		svg, err := Render(src, DefaultThemeOptions(false))
		if err != nil {
			t.Errorf("%s: Render: %v", name, err)
			continue
		}
		if _, err := svgtest.Parse([]byte(svg)); err != nil {
			t.Errorf("%s: ParseSVG: %v", name, err)
			continue
		}
		if !strings.Contains(svg, "<svg") {
			t.Errorf("%s: output is not SVG", name)
		}
		if err := os.WriteFile(filepath.Join(dir, name+".svg"), []byte(svg), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestEngineDarkTheme(t *testing.T) {
	svg, err := Render("flowchart LR\n A[开始] --> B[结束]\n", DefaultThemeOptions(true))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("ParseSVG: %v", err)
	}
}

func TestEngineUnsupported(t *testing.T) {
	_, err := Render("zenuml\n  A->B\n", DefaultThemeOptions(false))
	if !errors.Is(err, ErrUnsupportedChartType) {
		t.Fatalf("err = %v, want ErrUnsupportedChartType", err)
	}
}

func TestRenderSanitizesStyleInjection(t *testing.T) {
	src := "flowchart TD\n A[节点] --> B[结束]\n" +
		"style A fill:x\"><foreignObject><body xmlns=\"http://www.w3.org/1999/xhtml\">X</body></foreignObject><rect fill=\"y\n"
	svg, err := Render(src, DefaultThemeOptions(false))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(svg, "foreignObject") {
		t.Fatalf("style value injected SVG markup:\n%s", svg)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("ParseSVG after sanitize: %v", err)
	}
}

func TestPlainText(t *testing.T) {
	svg, err := Render("flowchart TD\n A[开始] --> B{是否登录?}\n", DefaultThemeOptions(false))
	if err != nil {
		t.Fatal(err)
	}
	got := PlainText(svg)
	for _, want := range []string{"开始", "是否登录?"} {
		if !strings.Contains(got, want) {
			t.Fatalf("PlainText missing %q:\n%s", want, got)
		}
	}
}

func TestTextSpans(t *testing.T) {
	svg, err := Render("sequenceDiagram\n participant A\n A->>A: 自检\n", DefaultThemeOptions(false))
	if err != nil {
		t.Fatal(err)
	}
	lay := TextSpans(svg)
	if lay.Width <= 0 || lay.Height <= 0 || len(lay.Spans) == 0 {
		t.Fatalf("layout = %+v", lay)
	}
	found := false
	for _, sp := range lay.Spans {
		if sp.Text == "自检" {
			found = true
			if sp.W <= 0 || sp.H <= 0 {
				t.Errorf("span %+v has no size", sp)
			}
		}
	}
	if !found {
		t.Fatalf("span 自检 not found in %+v", lay.Spans)
	}
}

func TestTextSpansPieCoordinates(t *testing.T) {
	svg, err := Render("pie showData\n \"A\" : 60\n \"B\" : 40\n", DefaultThemeOptions(false))
	if err != nil {
		t.Fatal(err)
	}
	lay := TextSpans(svg)
	if lay.Width <= 0 || len(lay.Spans) == 0 {
		t.Fatalf("layout = %+v", lay)
	}
	for _, sp := range lay.Spans {
		if sp.X < -1 || sp.Y < -1 || sp.X+sp.W > lay.Width+1 || sp.Y+sp.H > lay.Height+1 {
			t.Fatalf("span outside drawing: %+v (layout %vx%v)", sp, lay.Width, lay.Height)
		}
	}
}
