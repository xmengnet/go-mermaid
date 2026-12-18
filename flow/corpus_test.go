package flow

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xmengnet/go-mermaid/internal/svgtest"

	"github.com/xmengnet/go-mermaid/render"
)

// TestCorpus 解析并渲染 Mermaid 自己的 flowchart 语料。它是可选项，
// 因为语料不在本仓库里：
//
//	MERMAID_FLOW_CORPUS=~/VSCode/mermaid/e2e/diagrams/flowchart go test ./flow/ -run TestCorpus
func TestCorpus(t *testing.T) {
	dir := os.Getenv("MERMAID_FLOW_CORPUS")
	if dir == "" {
		t.Skip("set MERMAID_FLOW_CORPUS to the mermaid flowchart corpus directory")
	}
	var files []string
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if strings.HasSuffix(path, ".mmd") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatalf("no .mmd files under %s", dir)
	}
	th := render.DefaultTheme(false)
	failures := 0
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		d, err := Parse(string(data))
		if err != nil {
			failures++
			t.Logf("parse %s: %v", filepath.Base(file), err)
			continue
		}
		svg, err := Render(d, th)
		if err != nil {
			failures++
			t.Logf("render %s: %v", filepath.Base(file), err)
			continue
		}
		if _, err := svgtest.Parse([]byte(svg)); err != nil {
			failures++
			t.Logf("svg %s: %v", filepath.Base(file), err)
		}
	}
	if failures > 0 {
		t.Fatalf("%d of %d corpus diagrams failed", failures, len(files))
	}
	t.Logf("rendered %d corpus diagrams", len(files))
}
