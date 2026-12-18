package statediagram

import "strings"

// applyStyles 把逗号分隔的 `key:value` 声明合并到 dst 上。
func applyStyles(dst map[string]string, styles []string) {
	for _, decl := range styles {
		for _, part := range strings.Split(decl, ",") {
			part = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(part), ";"))
			if part == "" {
				continue
			}
			key, value, ok := strings.Cut(part, ":")
			if !ok {
				continue
			}
			key = strings.TrimSpace(key)
			value = strings.TrimSpace(strings.TrimSuffix(value, ";"))
			if key == "" {
				continue
			}
			dst[key] = value
		}
	}
}
