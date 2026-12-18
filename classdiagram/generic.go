package classdiagram

import "strings"

// ParseGenericTypes 把 Mermaid 的 `~T~` 泛型转成 `&lt;T&gt;` 安全
// 文本，逐行移植了 diagrams/common/common.ts 的 parseGenericTypes
// （以及它的 processSet/shouldCombineSets 辅助函数）。
//
//	ParseGenericTypes("List~int~")      // 得到 "List<int>"
//	ParseGenericTypes("Map~K, V~")      // 得到 "Map<K, V>"
func ParseGenericTypes(input string) string {
	sets := splitKeepSeparator(input, ',')
	var b strings.Builder
	for i := 0; i < len(sets); i++ {
		set := sets[i]
		if set == "," && i > 0 && i+1 < len(sets) {
			prev, next := sets[i-1], sets[i+1]
			if countOccurrence(prev, "~") == 1 && countOccurrence(next, "~") == 1 {
				set = prev + "," + next
				i++
				s := b.String()
				if idx := strings.LastIndex(s, prev); idx >= 0 {
					b.Reset()
					b.WriteString(s[:idx])
				}
			}
		}
		b.WriteString(processSet(set))
	}
	return b.String()
}

func countOccurrence(s, sub string) int {
	if sub == "" {
		return 0
	}
	n := strings.Count(s, sub)
	if n < 0 {
		return 0
	}
	return n
}

func processSet(input string) string {
	if countOccurrence(input, "~") <= 1 {
		return input
	}
	hasStartingTilde := false
	if countOccurrence(input, "~")%2 != 0 && strings.HasPrefix(input, "~") {
		input = input[1:]
		hasStartingTilde = true
	}
	chars := []rune(input)
	first := indexRune(chars, '~')
	last := lastIndexRune(chars, '~')
	for first != -1 && last != -1 && first != last {
		chars[first] = '<'
		chars[last] = '>'
		first = indexRune(chars, '~')
		last = lastIndexRune(chars, '~')
	}
	out := string(chars)
	if hasStartingTilde {
		out = "~" + out
	}
	return out
}

func indexRune(rs []rune, r rune) int {
	for i, c := range rs {
		if c == r {
			return i
		}
	}
	return -1
}

func lastIndexRune(rs []rune, r rune) int {
	for i := len(rs) - 1; i >= 0; i-- {
		if rs[i] == r {
			return i
		}
	}
	return -1
}

// splitKeepSeparator 按 sep 切分 s，并把 sep 保留为独立元素，
// 等价于 String.prototype.split(/(,)/)。
func splitKeepSeparator(s string, sep rune) []string {
	var out []string
	start := 0
	for i, r := range s {
		if r == sep {
			if i > start {
				out = append(out, s[start:i])
			}
			out = append(out, string(sep))
			start = i + len(string(sep))
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

func trimSpace(s string) string { return strings.TrimSpace(s) }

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
