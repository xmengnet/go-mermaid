// Package usecase 解析并绘制 Mermaid 的 usecase-beta 用例图。
//
// 上游实现位于 mermaid 仓库的 packages/mermaid/src/diagrams/usecase/，
// 由 Chevrotain 词法/语法分析器、模型构建器与基于 ELK 的渲染器组成。
// 本包只移植「常用语法 + 清晰可读的渲染」这一层：解析器按物理行切分
// 语句，渲染器用仓库自带的 dagre 做布局，用 render 包的保守 SVG 子集
// 绘制，因此不依赖任何 CGO、GUI 或浏览器。
//
// # 已覆盖的语法
//
// 头部与全局语句：
//
//	usecase-beta                       // 必需的第一条语句
//	direction LR|RL|TD|TB|BT           // 默认 LR
//	accTitle: <text>
//	accDescr: <text>
//	accDescr { <可跨行的描述> }
//	%% 整行注释（缩进后以 %% 开头）
//
// 实体声明：
//
//	actor Customer                     // 裸 id，标签即 id
//	actor Admin("Main administrator")  // id + 显示标签
//	actor A, B, C                      // 逗号分隔的批量声明
//	Login("Sign in")                   // 椭圆用例
//	Report[Generate report]            // 矩形用例
//	"Reset password"                  // 带引号声明，id 由标签派生为 Reset_password
//	actor X@{ type: hollow }           // 元数据：type / icon / business
//	Quote("Prepare quote")@{ business: true } <<Core>>   // 刻板印象
//	Checkout("Checkout"):::critical    // 类后缀
//
// 系统边界（一层，不可嵌套）：
//
//	systemBoundary Storefront["Storefront"]@{ type: package }:::system
//	  Browse("Browse catalogue")
//	  actor Clerk
//	end
//
// 关系：
//
//	A --> B        A ---> B        A ----> B      // 实线箭头，连字符越多 minlen 越大
//	A <-- B        A --o B         A o-- B        // 反向箭头 / 圆点
//	A --x B        A x-- B                        // 叉号
//	A -- B                                        // 无标记实线
//	A -- "label" --> B                            // 带标签的实线
//	A ..> : include B                             // 虚线 + 空心箭头，标签固定为 «include»
//	A ..> : extend B                              // 虚线 + 空心箭头，标签固定为 «extend»
//	A --|> B                                      // 空心三角，泛化
//	edgeId@-- "label" ---> B                      // 显式边 id，可被 class / style 引用
//
// 注释与样式：
//
//	note for Login "Requires an active session"
//	classDef emphasized stroke:#d33,stroke-width:3px
//	class opens,payment emphasized
//	style opens stroke:#06c
//	Payment_service@{ type: package }             // 对已声明元素补元数据
//
// 标签形式与上游一致：括号/方括号内的裸文本、单行普通字符串
// （"..." 或 '...'）、以及 Mermaid Markdown 字符串（"`...`"，可跨行）。
// 实体码 #quot; #39; #40; 等会被解码；Markdown 字符串里的粗体/斜体/
// 行内代码标记会被剥掉，只保留纯文本。
//
// # 未覆盖的语法
//
// 下列上游特性本实现不支持，遇到时会返回带行号的错误或静默降级：
//
//   - json 表格（`json Payload@{ ... }`）：直接报错，不静默丢弃内容。
//   - 动画元数据 `animate` / `animation`：解析后忽略，不影响布局。
//   - icon actor（`@{ icon: "fa:user" }`）与 awesome actor：都降级成
//     普通小人，图标注册表不在本库范围内。
//   - 富文本标签：Markdown 字符串只保留纯文本，不渲染粗体、链接或列表。
//   - 嵌套系统边界：上游本身也只允许一层，这里同样报错。
//   - 注释的方位关键字（`note left of` 等）：上游 usecase-beta 只支持
//     `note for <id> <label>`，注释位置由布局决定。
//   - `title` 语句：上游没有这条语句，标题只来自 YAML frontmatter 的
//     `title` 字段（写入 Diagram.Title）。
//   - 上游对元数据键的严格校验（例如 actor 只接受 type/icon/business）：
//     本实现忽略无法识别的键，而不是报错。
//
// # 布局口径
//
// 布局用仓库自带的 dagre（与 classdiagram / statediagram 一致）：
//
//   - 节点：actor 是固定 40x52 的小人加下方标签；椭圆用例按标签尺寸
//     加内边距（rx = 标签宽/2 + 20，ry = 标签高/2 + 14，最小 90x46）；
//     矩形用例与注释按标签尺寸加固定内边距。
//   - 系统边界：dagre 的子图盒子是子节点包围盒的紧贴结果，而且跨多个
//     rank 的子图之间会互相压住，所以边界矩形改用成员节点的实际包围盒
//     重算：四周留 12px，顶部再让出标题高度。标题画在顶部留白里，
//     `type: package` 的边界额外画一个左上角标签页。
//   - 关系：dagre 布线后把首尾两点裁剪到节点轮廓上（椭圆按椭圆方程，
//     其余按包围盒），端点标记用 polygon / path 直接画出来，不使用
//     <marker> 元素。include / extend 画成虚线，标签固定为
//     «include» / «extend» 并配一块底板。
//   - 方向：默认 LR，与上游 DEFAULT_DIRECTION 一致。
//
// # 配色口径
//
// 颜色全部取自 render.Theme，深浅主题都可读：
//
//   - actor 与用例：填充 NodeFill、描边 NodeStroke、文字 NodeText；
//     hollow actor 的头部不填充，business 元素加一条斜杠。
//   - 系统边界：填充 ClusterFill，描边按声明顺序取 Palette 的第 i 个
//     颜色（与 Mermaid 给子图编号的做法一致），标题用 ClusterText。
//   - 关系线：普通关系用 LineStroke，include 用 Accent，extend 用
//     Palette 的第二个颜色；标签文字用 LineText，底板用 LineLabelBg。
//   - 注释：浅色主题用 #fff5ad / #aaaa33，深色主题用 #2d333b / #6b7280。
//
// classDef / class / style 的优先级与上游一致：主题默认值 → default 类
// → 按赋值顺序的命名类 → 直接 style 声明，后者逐属性覆盖前者。
package usecase
