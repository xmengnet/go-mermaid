# go-mermaid

**纯 Go 的 Mermaid 渲染器**：输入 Mermaid 文本，输出 SVG 字符串。零 CGO、无 JavaScript 运行时、无 headless 浏览器、不联网。

A pure-Go renderer for [Mermaid](https://mermaid.js.org/) diagrams: it parses the
source, lays it out and emits SVG in-process, with no CGO, no JavaScript runtime
and no network access. It is a from-scratch port of Mermaid 12.4.1 and
dagre-d3-es 7.0.14 — see [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

[![ci](https://github.com/xmengnet/go-mermaid/actions/workflows/ci.yml/badge.svg)](https://github.com/xmengnet/go-mermaid/actions/workflows/ci.yml)

> 非官方项目，与 mermaid-js 团队无关。上游是 MIT 许可，本仓库同为 MIT。
> This is not an official Mermaid project.

## 预览

下面十二张图都是本库直接渲染 [`examples/`](examples/) 里的图源得到的（未经过任何 CSS 或人工修图）。全部 33 种示例（覆盖所有支持的图类型）见 [`examples/`](examples/) 与 [`docs/images/`](docs/images/)：

| 流程图 | 时序图 |
| :---: | :---: |
| <img src="docs/images/flowchart.png" width="300" alt="flowchart"> | <img src="docs/images/sequence.png" width="330" alt="sequence diagram"> |
| **类图** | **状态图** |
| <img src="docs/images/class.png" width="240" alt="class diagram"> | <img src="docs/images/state.png" width="215" alt="state diagram"> |
| **ER 图** | **饼图** |
| <img src="docs/images/er.png" width="270" alt="ER diagram"> | <img src="docs/images/pie.png" width="330" alt="pie chart"> |
| **甘特图** | **Git 图** |
| <img src="docs/images/gantt.png" width="470" alt="gantt chart"> | <img src="docs/images/gitgraph.png" width="430" alt="git graph"> |
| **思维导图** | **时间线** |
| <img src="docs/images/mindmap.png" width="470" alt="mindmap"> | <img src="docs/images/timeline.png" width="440" alt="timeline"> |
| **信息图** | **数据包图** |
| <img src="docs/images/info.png" width="250" alt="info"> | <img src="docs/images/packet.png" width="470" alt="packet"> |

## 为什么需要它

mermaid-cli 的常规做法是「起一个 headless Chromium 跑 mermaid.js 再截图」。这在桌面 GUI、终端、单文件二进制、离线环境和 CI 里都不合适。这个库把同一套语法和视觉规则落到 Go 里：

- **可以塞进单个二进制**：没有 node、没有浏览器、没有运行时依赖目录。
- **可以在没有网络和字体缓存的机器上跑**：文字度量用系统字体，找不到就回退到内嵌的 Go 字体，再不行用估算器。
- **可以在 UI 帧循环里同步调用**：中等规模流程图约 0.5 ms 量级（见[基准](#测试与基准)）。
- **输出是保守 SVG**：只用到 `path`/`rect`/`circle`/`ellipse`/`polygon`/`text`/`g` 与内联属性，浏览器、Canvas 工具链、离屏光栅器都能画。

它不追求 100% 覆盖 mermaid.js：没移植的图类型会返回 `ErrUnsupportedChartType`，调用方可以平滑降级成代码块。

## 快速开始

```bash
go get github.com/xmengnet/go-mermaid
```

```go
package main

import (
	"errors"
	"fmt"

	mermaid "github.com/xmengnet/go-mermaid"
)

func main() {
	svg, err := mermaid.Render("flowchart LR\n  A[Source] --> B[SVG]", mermaid.DefaultThemeOptions(false))
	if err != nil {
		if errors.Is(err, mermaid.ErrUnsupportedChartType) {
			// 例如 kanban：退回显示源码
			return
		}
		panic(err)
	}
	fmt.Println(svg) // <svg xmlns="http://www.w3.org/2000/svg" viewBox="0.00 0.00 242.27 63.55" …
}
```

命令行（`cmd/mermaid-svg`）：

```bash
go run ./cmd/mermaid-svg -o flow.svg examples/flowchart.mmd
echo 'pie title Pets
  "Dogs" : 3
  "Cats" : 2' | go run ./cmd/mermaid-svg -dark > pets.svg
```

示例图源都在 [`examples/`](examples/)：flowchart、sequence、class、state、ER、pie、gantt、gitGraph、mindmap、timeline、info、packet 各一份。

## 工作原理

```text
Mermaid 文本
   │  ① DetectKind：读首个有效行（跳过 %% 注释、%%{…}%% 指令、YAML frontmatter）
   ▼
   │  ② Parse：每族一个手写递归下降解析器（对齐 mermaid 的 jison 语法覆盖面）
   ▼   AST / Diagram 模型
   │  ③ Layout
   │     · flowchart / class / state / ER → dagre 分层布局（Sugiyama）：
   │       去环(GreedyFAS) → 分层(rank, network-simplex) → 层内排序(重心/中位数 + 冲突消解)
   │       → 坐标定位(Brandes-Köpf) → 子图与 dummy 节点还原
   │     · sequence → 时间轴列宽 / 消息间距 / 激活块与 Note 覆盖区
   │     · pie → 扇区角度；gantt → 行 × 时间刻度；gitGraph → 泳道与提交列
   ▼  几何（节点矩形、边折线/曲线、标签锚点）
   │  ④ Measure：用真实字体量标签宽度（x/image/sfnt 读系统字体），
   │     缺字体时用内嵌 Go 字体，最后回退到无字体估算器；决定换行与节点尺寸
   ▼
   │  ⑤ Emit：自带 SVG 构建器，只输出保守子集 + 内联属性
   ▼
SVG 字符串
```

关键点：

- **布局不是「随便摆」**：dagre 的移植带有参考回归 —— `dagre/testdata/reference/` 里存着 dagre-d3-es 7.0.14 对同一批图的节点中心、边折点与图纸尺寸，测试对坐标做 delta 断言。换布局算法必须先过这道门。
- **文本度量决定版面**：同一个图在有 Trebuchet/Verdana/Noto 的机器和裸容器里，节点宽度会不同（这正是浏览器的行为）。想要逐像素可复现，请固定字体或用估算器（见下）。
- **不产生半成品**：解析或排版失败（包括极端输入触发的 panic）都返回 error，绝不把残缺 SVG 交给调用方。

## 支持矩阵

| 图类型 | 声明 | 状态 | 备注 |
| --- | --- | --- | --- |
| 流程图 | `flowchart` / `graph` | ✅ | 全部标准形状、subgraph、`classDef`/`class`/`linkStyle`、链式与多重边、TB/BT/LR/RL |
| 时序图 | `sequenceDiagram` | ✅ | participant/actor、`activate`、Note、loop/alt/opt 等片段、autonumber |
| 类图 | `classDiagram` | ✅ | 成员/可见性、关系与基数、泛型、namespace、note |
| 状态图 | `stateDiagram` / `stateDiagram-v2` | ✅ | 复合状态、并发区域、choice/fork/join |
| ER 图 | `erDiagram` | ✅ | 实体属性块、基数与识别/非识别关系 |
| 饼图 | `pie` | ✅ | `showData`、标题 |
| 甘特图 | `gantt` | ✅ | `dateFormat`、section、`after` 依赖、milestone、today 线 |
| Git 图 | `gitGraph` | ✅ | branch/checkout/merge/cherry-pick、tag |
| 思维导图 | `mindmap` | ✅ | 缩进层级、plain/rect/rounded/circle/bang/cloud/hexagon 七种形状、左右均衡展开的树布局；`::icon`、`:::class` 解析但不渲染样式 |
| 时间线 | `timeline` | ✅ | `section`、`period : event : event`、空事件与续行、`<br>` 换行、`DisableMulticolor` |
| 信息图 | `info` | ✅ | `info` / `info showInfo`，版本信息卡片 |
| 数据包图 | `packet` / `packet-beta` | ✅ | 位域字段与位号、`title`、`hideBits`、`bitOrder`、`bitsPerRow` 等配置 |
| 矩形树图 | `treemap` | ✅ | 层级数据 + 数值的 squarify 切片、`classDef` |
| 目录树 | `treeView-beta` | ✅ | 缩进或盒线输入、目录/文件几何图标、`## 描述` |
| 泳道图 | `swimlane-beta` | ✅ | 复用 flowchart 语法，顶层 subgraph 作泳道、跨泳道正交连线 |
| 需求图 | `requirementDiagram` | ✅ | 六种需求块、element、七种关系、`direction`、样式 |
| 看板 | `kanban` | ✅ | 列/卡片、`@{…}` 元数据（assigned/ticket/priority/icon…） |
| 桑基图 | `sankey` / `sankey-beta` | ✅ | CSV 三元组、d3-sankey 布局、`showValues`、节点对齐 |
| 雷达图 | `radar-beta` | ✅ | 轴/曲线、`min`/`max`/`ticks`/`graticule`/`showLegend` |
| 块图 | `block` / `block-beta` | ✅ | `columns`、嵌套 block、14 种形状、边与 `classDef` |
| 用户旅程 | `journey` | ✅ | `section`、任务/分值/责任人、分区色带 |
| 象限图 | `quadrantChart` | ✅ | 轴标签、四象限、`point [x, y]`、`classDef` |
| 韦恩图 | `venn-beta` | ✅ | set/union/text、交集标签、面积缩放 |
| 鱼骨图 | `ishikawa` / `ishikawa-beta` | ✅ | 主骨/分支/原因分类、多行标签 |
| Cynefin | `cynefin-beta` | ✅ | 四象限 + 混乱域、域间迁移 |
| C4 | `C4Context` / `C4Container` / `C4Component` / `C4Dynamic` / `C4Deployment` | ✅ | 元素/边界/关系、`UpdateLayoutConfig`、样式覆盖 |
| 架构图 | `architecture` / `architecture-beta` | ✅ | group/service/junction、端口箭头、`{group}` 边 |
| 铁路图 | `railroad-beta` / `railroad-abnf-beta` / `railroad-ebnf-beta` / `railroad-peg-beta` | ✅ | sequence/choice/optional/repeat 等轨道图 |
| Wardley 图 | `wardley-beta` | ✅ | anchor/component/evolve/link/pipeline/note |
| 事件建模 | `eventmodeling` | ✅ | tf/rf 框、entity/data/note、泳道与关系 |
| 用例图 | `usecase-beta` | ✅ | actor、用例、system boundary、include/extend/泛化 |
| XY 图 | `xychart` / `xychart-beta` | ✅ | bar/line、数值与分类轴、水平/垂直、图例 |
| Agent 流程图 | `agentflow` / `agentflow-beta` | ✅ | 15 种形状、容器/connector、三种边语义、样式 |
| zenuml | — | ❌ | 不在上游 Mermaid 12.4.1 注册表（外部插件），返回 `ErrUnsupportedChartType` |

## API

```go
// 渲染入口。theme 传零值等价于浅色默认主题。
func Render(src string, theme ThemeOptions) (svg string, err error)

// 只看类型，不渲染。
func DetectKind(src string) Kind

// 浅色 / 深色默认配色。
func DefaultThemeOptions(dark bool) ThemeOptions

// 从渲染结果里取出可见文字（绘制顺序），给「复制文字」用。
func PlainText(svg string) string

// 取出每个 <text> 的坐标与尺寸（已跟随 group 变换），
// 给「在图片上叠一层可选中的文字」用。
func TextSpans(svg string) TextLayout
```

`PlainText` 和 `TextSpans` 解决的是同一个现实问题：图画出来就是一张位图，鼠标选不中文字。前者给出可复制的纯文本，后者给出与图形对齐的文本框。

## 主题

```go
type ThemeOptions struct {
	Dark         bool     // 深色调色板
	FontSize     float64  // 标签字号（px），0 = 默认 13
	FontFamily   string   // SVG font-family 列表
	NodeFill     string   // 节点底色
	NodeStroke   string   // 节点描边
	TextFill     string   // 节点文字
	LineStroke   string   // 连线
	LineTextFill string   // 连线标签文字
	LineTextBg   string   // 连线标签底板（边线穿过时用）
	Palette      []string // pie / gantt / sequence 的分类配色
}
```

字段留空即用默认值，缺省调色板取自 Mermaid 自带主题，所以迁移过来的图看起来和网页版一致。

## 输出契约

- 根元素：`<svg xmlns viewBox width height style="max-width:100%">`，尺寸单位是 px，`viewBox` 左上角为 `0 0`。
- 只用：`path`、`rect`、`circle`、`ellipse`、`polygon`、`polyline`、`text`、`g`、`transform`、内联 paint 属性。
- 不用：`<style>`、`<filter>`、`foreignObject`、`<image>`、外部字体或任何 URL —— 断网也能画，且不依赖调用方注入 CSS。
- 标签是真 `<text>`（`htmlLabels` 关闭），所以能被 `PlainText`/`TextSpans` 读出；代价是不支持标签内 HTML 标签与内联样式。

**确定性**：同样的源码 + 同样的字体 → 同样的字节。唯二的例外是甘特图的 today 线（取当前日期）与「日期无法解析的 `after`」，两者都以「今天」为参照，跨天渲染会有差异。

## 与 mermaid.js 的差异

| 方面 | 行为 |
| --- | --- |
| `%%{init}%%` 配置/主题指令 | 跳过，不生效（颜色走 `ThemeOptions`） |
| 点击交互、`click`、链接跳转 | 不支持（输出是静态图） |
| 标签 HTML / markdown 字符串 | 不支持，按纯文本绘制 |
| 数学公式标签（`$$…$$`） | 不支持 |
| 图标节点、图片节点 | 不支持 |
| 思维导图的 `::icon` / `:::class` | 解析进模型但不渲染（无图标字体、无 CSS 类语义） |
| 时间线垂直布局（`timeline TD`） | 尚未移植，仍按横向时间轴绘制 |
| 布局数值 | 对齐 dagre-d3-es 7.0.14 的坐标，和浏览器里跑的 mermaid.js 会有细微差别 |
| 主题系统 | 只有一套中性调色板（浅/深），不实现 Mermaid 的 themeVariables 全集 |

## 测试与基准

```bash
CGO_ENABLED=0 go test ./...                              # 常规
MERMAID_TEXT_METRICS=estimator CGO_ENABLED=0 go test ./...  # 强制走无字体估算器
CGO_ENABLED=0 go test -bench . -benchmem ./              # 基准（渲染 examples/）
```

布局与渲染必须在**真实字体**和**估算器**两种度量下都通过 —— 前者是普通桌面，后者是裸容器/CI，两者都是真实存在的运行环境。

渲染结果的校验与目测都由 `internal/svgtest` 完成，不依赖任何 GUI 框架：它用白名单严格解析 SVG（只接受本库承诺的保守子集，`filter`、`foreignObject`、`<style>`、`<image>`、`onclick` 之类一律拒绝），并只用 `golang.org/x/image` 的矢量栅格化与内置字体把 SVG 画成 PNG。测试里每个渲染用例都要求输出通过子集解析，按需导出 PNG 目测走的也是它：

```bash
MERMAID_PNG_DIR=/tmp/out CGO_ENABLED=0 go test ./gantt/ ./pie/
MERMAID_SEQUENCE_PNG_DIR=/tmp/out CGO_ENABLED=0 go test ./sequence/
```

`examples/` 里 33 个文件的完整渲染耗时（AMD Ryzen 7 8745HS，linux/amd64，Go 1.27）。下表取十二个代表；最重的三个是 agentflow 3.3 ms、usecase 2.6 ms、architecture 2.0 ms（都是 dagre 复合布局 + 大量节点）：

| 示例 | 时间 | 内存/次 | 分配/次 |
| --- | --- | --- | --- |
| info | 9.6 µs | 9.7 KB | 103 |
| gitgraph | 26 µs | 24 KB | 316 |
| pie | 40 µs | 43 KB | 521 |
| sequence | 47 µs | 41 KB | 489 |
| gantt | 60 µs | 53 KB | 688 |
| packet | 88 µs | 84 KB | 899 |
| class | 143 µs | 142 KB | 2283 |
| timeline | 169 µs | 129 KB | 1575 |
| mindmap | 230 µs | 171 KB | 2415 |
| er | 325 µs | 310 KB | 4686 |
| flowchart | 466 µs | 427 KB | 6335 |
| state | 547 µs | 512 KB | 7625 |

（dagre 是最贵的部分：流程图与状态图要跑完整的去环/分层/排序/定位。）

## 目录结构

```text
.
├── mermaid.go / engine.go / common.go   # 入口：Render、DetectKind、类型分发
├── theme.go / errors.go                 # 主题选项与 ErrUnsupportedChartType
├── plaintext.go / textspans.go          # 渲染结果的可读文字与文本框
├── dagre/                               # 分层布局移植（含参考坐标回归）
├── graph/                               # graphlib 移植（多层图容器）
├── diagram/                             # 各族共享的模型与 frontmatter
├── flow/ sequence/ classdiagram/ statediagram/ erdiagram/ pie/ gantt/ gitgraph/
├── mindmap/ timeline/ info/ packet/     # 思维导图、时间线、信息图、数据包图
├── treemap/ treeview/ swimlanes/        # 矩形树图、目录树、泳道图
├── requirement/ kanban/ sankey/ radar/  # 需求图、看板、桑基图、雷达图
├── block/ journey/ quadrant/            # 块图、用户旅程、象限图
├── venn/ ishikawa/ cynefin/             # 韦恩图、鱼骨图、Cynefin
├── c4/ architecture/ railroad/          # C4、架构图、铁路图
├── wardley/ eventmodeling/ usecase/     # Wardley、事件建模、用例图
├── xychart/ agentflow/                  # XY 图、Agent 流程图
├── render/                              # SVG 构建器
├── text/                                # 字体加载、标签度量与估算器
├── internal/svgtest/                    # 测试专用：保守子集校验 + 光栅化出图
├── cmd/mermaid-svg/                     # 命令行：mmd → svg
├── examples/                            # 每种图类型一个示例
└── docs/images/                         # README 预览图（2× 分辨率 PNG）
```

## 已知限制与后续

- 上游 Mermaid 12.4.1 注册的图类型已全部支持；`zenuml` 是外部插件，仍返回 `ErrUnsupportedChartType`。各图族的语法子集与未移植项（图标字体、垂直时间线、富文本等）见各自包的 `doc.go`。
- 目前只出 SVG；PNG 需要调用方自己光栅化（浏览器、`rsvg-convert` 或任意 SVG 光栅器）。
- 模块 `go` 指令是 1.26，下游需要 Go ≥ 1.26；依赖只有 `golang.org/x/image`（间接 `x/text`、`x/sys`）。
- API 尚未冻结：计划在主题与度量接口稳定后发 v1.0.0。

## 许可

MIT，见 [LICENSE](LICENSE)。上游 Mermaid（MIT, Knut Sveidqvist）与 dagre-d3-es（MIT, Chris Pettitt 等）的声明见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
