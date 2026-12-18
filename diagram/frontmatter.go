package diagram

import "strings"

// StripFrontmatter 移除开头的 YAML front-matter 块，返回图表正文与标题。
// 未闭合的块会原样保留，这样即使缺少结尾的 ---，也不会把源文本
// 悄悄吞掉。
func StripFrontmatter(src string) (body, title string) {
	lines := strings.Split(src, "\n")
	i := 0
	for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
		i++
	}
	if i >= len(lines) || strings.TrimSpace(lines[i]) != "---" {
		return src, ""
	}
	j := i + 1
	for j < len(lines) && strings.TrimSpace(lines[j]) != "---" {
		k, v, ok := strings.Cut(lines[j], ":")
		if ok && strings.EqualFold(strings.TrimSpace(k), "title") {
			title = strings.Trim(strings.TrimSpace(v), `"'`)
		}
		j++
	}
	if j >= len(lines) {
		return src, title
	}
	return strings.Join(lines[j+1:], "\n"), title
}
