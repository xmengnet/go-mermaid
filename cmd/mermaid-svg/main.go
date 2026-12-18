// mermaid-svg 命令在命令行把 Mermaid 图表渲染成 SVG。
//
// 用法：
//
//	mermaid-svg [-dark] [-o out.svg] [file.mmd]
//
// 不给文件时从标准输入读取，因此也适用于管道：
//
//	echo 'flowchart LR; A --> B' | mermaid-svg -o flow.svg
//
// 它只是库的一层薄封装：不联网、不需要 JavaScript 运行时，
// 也不需要 headless 浏览器。
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	mermaid "github.com/xmengnet/go-mermaid"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "mermaid-svg: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	dark := flag.Bool("dark", false, "use the dark palette")
	out := flag.String("o", "", "write SVG to this file (default: stdout)")
	fontSize := flag.Float64("font-size", 0, "label font size in px (default: theme default)")
	fontFamily := flag.String("font", "", "SVG font-family list (default: theme default)")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "usage: mermaid-svg [-dark] [-o out.svg] [file.mmd]\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	src, err := readSource(flag.Args())
	if err != nil {
		return err
	}

	theme := mermaid.DefaultThemeOptions(*dark)
	if *fontSize > 0 {
		theme.FontSize = *fontSize
	}
	if *fontFamily != "" {
		theme.FontFamily = *fontFamily
	}

	svg, err := mermaid.Render(string(src), theme)
	if err != nil {
		return err
	}

	if *out == "" {
		_, err = os.Stdout.WriteString(svg)
		return err
	}
	return os.WriteFile(*out, []byte(svg), 0o644)
}

// readSource 从唯一的位置参数读取图表源码；
// 没有位置参数时从标准输入读取。
func readSource(args []string) ([]byte, error) {
	switch len(args) {
	case 0:
		return io.ReadAll(os.Stdin)
	case 1:
		return os.ReadFile(args[0])
	default:
		return nil, fmt.Errorf("expected at most one input file, got %d", len(args))
	}
}
