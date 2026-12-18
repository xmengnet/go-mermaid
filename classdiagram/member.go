package classdiagram

import (
	"regexp"
	"strings"
)

// methodRe 是 ClassMember.parseMember 用的方法正则表达式，
// 即 /([#+~-])?(.+)\((.*)\)([\s$*])?(.*)([$*])?/。Go 的 regexp 包采用
// 与 JavaScript 相同的 leftmost-first、贪婪语义，因此各个捕获分组
// 与上游一一对应。
var methodRe = regexp.MustCompile(`^([#+~-])?(.+)\((.*)\)([\s$*])?(.*)([$*])?$`)

// parseMember 从一行成员文本构造 Member。当该行含 `(...)` 时
// memberType 取 "method"，否则取 "attribute"；classDb.ts 的 addMember
// 也是靠查找 `)` 做出同样的判断。
func parseMember(input string, method bool) Member {
	m := Member{Method: method}
	if method {
		match := methodRe.FindStringSubmatch(input)
		if match != nil {
			detected := strings.TrimSpace(match[1])
			m.Visibility = normalizeVisibility(detected)
			m.Name = match[2]
			m.Parameters = strings.TrimSpace(match[3])
			classifier := strings.TrimSpace(match[4])
			m.ReturnType = strings.TrimSpace(match[5])
			if classifier == "" {
				if rt := m.ReturnType; rt != "" {
					last := rt[len(rt)-1]
					if last == '$' || last == '*' {
						classifier = string(last)
						m.ReturnType = rt[:len(rt)-1]
					}
				}
			}
			m.Classifier = classifier
		} else {
			// 格式不正确的方法行会保留原始文本，保证信息不丢失。
			m.Name = strings.TrimSpace(input)
		}
	} else {
		length := len(input)
		if length > 0 {
			first := input[:1]
			last := input[length-1:]
			if visibilityValues[Visibility(first)] {
				m.Visibility = Visibility(first)
			}
			classifier := ""
			if last == "$" || last == "*" {
				classifier = last
			}
			start := 0
			if m.Visibility != "" {
				start = 1
			}
			end := length
			if classifier != "" {
				end = length - 1
			}
			if start > end {
				start = end
			}
			m.Name = input[start:end]
			m.Classifier = classifier
		}
	}
	// 只保留一个前导空格，与 ClassMember.parseMember 一致。
	m.Name = strings.TrimSpace(m.Name)
	m.Classifier = strings.TrimSpace(m.Classifier)
	m.Parameters = strings.TrimSpace(m.Parameters)
	m.ReturnType = strings.TrimSpace(m.ReturnType)
	return m
}

// visibilityValues 与 classTypes.ts 中的 visibilityValues 保持一致。
var visibilityValues = map[Visibility]bool{
	VisibilityProtected: true,
	VisibilityPublic:    true,
	VisibilityPackage:   true,
	VisibilityPrivate:   true,
	VisibilityNone:      true,
}

func normalizeVisibility(s string) Visibility {
	v := Visibility(s)
	if visibilityValues[v] {
		return v
	}
	return VisibilityNone
}

// memberFromLine 把 class 体内的一行转换成 Member 或 annotation。
// 空行时返回 ok=false。
func memberFromLine(line string) (member Member, annotation string, ok bool) {
	s := strings.TrimSpace(line)
	if s == "" {
		return Member{}, "", false
	}
	if strings.HasPrefix(s, "<<") && strings.HasSuffix(s, ">>") && len(s) > 4 {
		return Member{}, strings.TrimSpace(s[2 : len(s)-2]), true
	}
	if strings.Contains(s, "(") {
		return parseMember(s, true), "", true
	}
	return parseMember(s, false), "", true
}
