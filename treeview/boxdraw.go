package treeview

import (
	"math"
	"strings"
)

// 盒线字符集合，对齐上游 boxDrawingPreprocessor.ts。
const (
	boxBranchChars = "└┗├┣"
	boxDashChars   = "─━"
	boxAllChars    = "─━│┃└┗├┣"
	boxDecorChars  = "│┃"
)

// indentUnit 是盒线格式转换后每层缩进使用的空格数（上游 INDENT_UNIT）。
const indentUnit = 4

// preprocessBoxDrawing 把盒线（├── / └── / │）格式的 treeView 输入转换成
// 缩进格式，对齐上游 boxDrawingPreprocessor.ts。
//
// 返回转换后的正文、输出行号（1 起始）→ 原始行号（1 起始）的映射，以及
// 可能的错误（行号相对传入的 body）。若输入不含盒线字符则原样返回，
// lineMap 为空。
func preprocessBoxDrawing(body string) (string, map[int]int, error) {
	lines := strings.Split(body, "\n")
	lineMap := map[int]int{}

	keywordIdx := -1
	for i, line := range lines {
		if isTreeViewKeyword(strings.TrimSpace(line)) {
			keywordIdx = i
			break
		}
	}
	if keywordIdx < 0 {
		return body, lineMap, nil
	}

	// 收集内容行用于格式探测（跳过空行、注释、元数据与纯装饰行）。
	var contentLines []string
	for i := keywordIdx + 1; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || isCommentLine(line) || isMetadataLine(line) {
			continue
		}
		if isDecorationOnly(line) {
			continue
		}
		contentLines = append(contentLines, strings.ReplaceAll(line, "\t", "    "))
	}
	if !hasBoxDrawing(contentLines) {
		return body, lineMap, nil
	}

	segWidth := inferSegmentWidth(contentLines)

	var out []string
	outLineNo := 0
	emit := func(s string, origLine int) {
		out = append(out, s)
		outLineNo++
		lineMap[outLineNo] = origLine
	}

	// 关键字及其之前的行原样透传。
	for i := 0; i <= keywordIdx; i++ {
		emit(lines[i], i+1)
	}

	for i := keywordIdx + 1; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		origLine := i + 1

		switch {
		case trimmed == "":
			emit(line, origLine)
			continue
		case isCommentLine(line):
			emit(line, origLine)
			continue
		case isMetadataLine(line):
			emit(line, origLine)
			continue
		case isDecorationOnly(line):
			continue
		}

		normalized := strings.ReplaceAll(line, "\t", "    ")
		runes := []rune(normalized)
		branchCol := -1
		for idx, r := range runes {
			if strings.ContainsRune(boxBranchChars, r) {
				branchCol = idx
				break
			}
		}

		switch {
		case branchCol >= 0:
			depth := int(math.Round(float64(branchCol)/float64(segWidth))) + 1
			pos := branchCol + 1
			for pos < len(runes) && strings.ContainsRune(boxDashChars, runes[pos]) {
				pos++
			}
			for pos < len(runes) && runes[pos] == ' ' {
				pos++
			}
			content := strings.TrimRight(string(runes[pos:]), " \t")
			if content == "" {
				return "", nil, &ParseError{Line: origLine, Msg: "empty node after the box-drawing prefix"}
			}
			emit(strings.Repeat(" ", indentUnit*depth)+content, origLine)
		case containsBoxChar(normalized):
			// 含盒线字符但没有分支字符（例如名字里带 ─），按顶层节点处理。
			emit(line, origLine)
		case len(runes) > 0 && (runes[0] == ' ' || runes[0] == '\t'):
			return "", nil, &ParseError{Line: origLine, Msg: "unexpected indentation without box-drawing characters"}
		default:
			emit(line, origLine)
		}
	}

	return strings.Join(out, "\n"), lineMap, nil
}

// isTreeViewKeyword 判断一行是否是 treeView 关键字行。
func isTreeViewKeyword(s string) bool {
	lower := strings.ToLower(s)
	return lower == "treeview-beta" || lower == "treeview"
}

func isCommentLine(line string) bool {
	return strings.HasPrefix(strings.TrimSpace(line), "%%")
}

// isMetadataLine 判断一行是否是 title / accTitle / accDescr 元数据。
func isMetadataLine(line string) bool {
	s := strings.TrimSpace(line)
	if _, ok := metadataTitle(s); ok {
		return true
	}
	if _, ok := metadataAccColon(s, "accTitle"); ok {
		return true
	}
	if _, ok := metadataAccColon(s, "accDescr"); ok {
		return true
	}
	if _, ok := metadataAccDescrBrace(s); ok {
		return true
	}
	return false
}

// isDecorationOnly 判断一行是否只由盒线装饰字符与空白组成。
func isDecorationOnly(line string) bool {
	for _, r := range line {
		if r == ' ' || r == '\t' {
			continue
		}
		if !strings.ContainsRune(boxDecorChars, r) {
			return false
		}
	}
	return true
}

func hasBoxDrawing(lines []string) bool {
	for _, line := range lines {
		if containsBoxChar(line) {
			return true
		}
	}
	return false
}

func containsBoxChar(s string) bool {
	for _, r := range s {
		if strings.ContainsRune(boxAllChars, r) {
			return true
		}
	}
	return false
}

// inferSegmentWidth 用第一个出现在列 > 0 的分支字符推断每层宽度，找不到
// 时回退为 4（上游 inferSegmentWidth）。
func inferSegmentWidth(lines []string) int {
	for _, line := range lines {
		for idx, r := range []rune(line) {
			if strings.ContainsRune(boxBranchChars, r) {
				if idx > 0 {
					return idx
				}
				break
			}
		}
	}
	return 4
}
