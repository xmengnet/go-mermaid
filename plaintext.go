package mermaid

import (
	"encoding/xml"
	"strings"
)

// PlainText 按绘制顺序提取渲染结果里的可见文字。
// 当 SVG 被当作图片绘制时，其中的标签无法用鼠标选中；
// 「复制文字」动作应该复制的就是这里返回的内容。
func PlainText(svg string) string {
	dec := xml.NewDecoder(strings.NewReader(svg))
	var out []string
	depth := 0
	var buf strings.Builder
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "text" {
				depth++
				buf.Reset()
			}
		case xml.CharData:
			if depth > 0 {
				buf.Write(t)
			}
		case xml.EndElement:
			if t.Name.Local == "text" && depth > 0 {
				depth--
				if s := strings.TrimSpace(buf.String()); s != "" {
					out = append(out, s)
				}
			}
		}
	}
	return strings.Join(out, "\n")
}
