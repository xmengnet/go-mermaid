package mermaid

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// BenchmarkRender 每次迭代都完整渲染 examples/ 下的一个文件，
// 所以测到的是「解析 + 布局 + 构建 SVG」的完整路径，而不是缓存命中。
func BenchmarkRender(b *testing.B) {
	files, err := filepath.Glob("examples/*.mmd")
	if err != nil || len(files) == 0 {
		b.Fatalf("no examples found: %v", err)
	}
	theme := DefaultThemeOptions(false)
	for _, file := range files {
		src, err := os.ReadFile(file)
		if err != nil {
			b.Fatalf("read %s: %v", file, err)
		}
		source := string(src)
		name := strings.TrimSuffix(filepath.Base(file), ".mmd")
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if _, err := Render(source, theme); err != nil {
					b.Fatalf("render %s: %v", name, err)
				}
			}
		})
	}
}
