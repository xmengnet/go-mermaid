// Package packet 解析并绘制 Mermaid 的 packet 图类型（报文位域图）。
//
// 解析器对齐 mermaid@12.4.1 的 `packet.langium`
// （packages/parser/src/language/packet/packet.langium）、
// `packet/db.ts` 与 `packet/parser.ts`：
//
//	packet | packet-beta
//	  title <text>
//	  accTitle: <text>
//	  accDescr: <text>
//	  accDescr { <可跨多行> }
//	  <start>[-<end>]: "<label>"   %% 起止位
//	  <start>: "<label>"           %% 单比特
//	  +<bits>: "<label>"           %% 从上一个字段结尾续写的位宽
//
// `packet` 与 `packet-beta` 等价，关键字大小写不敏感。字段标签必须用
// 双引号或单引号包裹（上游 STRING 终结符），引号内支持 `\"`、`\'`、
// `\\`、`\n`、`\t` 转义。`%%` 开启一条注释（整行或行尾；引号内的 `%%`
// 不算注释），`%%{ ... }%%` 指令块会被跳过；开头 YAML front-matter 由
// diagram.StripFrontmatter 剥离，其中的 title 存进 Diagram.Title，正文
// 的 `title` 语句会覆盖它。
//
// 位域校验与拆行完全复刻上游 `populate`：
//   - 显式写出的 end 小于 start 时报错；
//   - start 必须紧接上一个字段的 end（第一个字段从 0 开始，`+bits`
//     自动接续），否则报不连续错误；
//   - `+0` 报零比特字段错误；
//   - 超出 `bitsPerRow`（默认 32）的字段按行切成多块，并保留上游
//     写入每块的 Bits 值（拆行后的第一块是 rowEnd-start，与占用比特数
//     差一；渲染器按 end-start+1 计算宽度，与上游 renderer.ts 一致）。
//
// 所有错误都返回带 1 起始行号的 *ParseError，不会 panic。
//
// 渲染器移植自 `packet/renderer.ts` 的几何口径：默认 rowHeight=32、
// bitWidth=32、bitsPerRow=32、paddingX=5、paddingY=5，显示位号时上游
// 把 paddingY 额外加 10；每行从上往下排列，字段块是描边矩形，标签居中
// 在块内，位号写在块上方（单比特块只写一个居中位号，多比特块在左右
// 两端写起始位与结束位）。`Config.BitOrder = "descending"` 会把每一行
// 镜像，使高比特在左、低比特在右（硬件寄存器画法），字段宽度不变。
//
// 与上游的差异只在文字排版与配色：上游字号固定为 10/12/14px、颜色
// 固定为黑色与 #efefef；本包把标签按 text.Wrap 折行或缩小字号以塞进
// 自己的字段块，避免溢出不带 clipPath 的 viewBox；颜色取 render.Theme
// 字段——字段块填充 NodeFill、描边 NodeStroke、标签 NodeText、位号
// LineText、标题 NodeText，深浅主题下都保持可读。标题过长时 viewBox
// 会向外扩展以容纳它。未移植项：`packet:` 配置里的 themeVariables、
// `useMaxWidth` 与 `%%{init}%%`/front-matter 中的 config。
package packet
