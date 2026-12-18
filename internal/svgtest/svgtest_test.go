package svgtest

import (
	"image/color"
	"strings"
	"testing"
)

const validSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 10" width="20.00" height="10.00" style="max-width:100%;">
<rect x="0.00" y="0.00" width="20.00" height="10.00" fill="#ff0000" stroke="#000000" stroke-width="2.00"/>
<text x="5.00" y="5.00" fill="#ffffff" text-anchor="start" font-family="Verdana, sans-serif" font-size="10.00">hi</text>
</svg>
`

func TestParse_ValidSubset(t *testing.T) {
	doc, err := Parse([]byte(validSVG))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	w, h := ImageSize(doc)
	if w != 20 || h != 10 {
		t.Fatalf("ImageSize = %v×%v, want 20×10", w, h)
	}
}

func TestParse_RejectsUnsupportedMarkup(t *testing.T) {
	cases := map[string]string{
		"foreignObject":    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1" width="1" height="1"><foreignObject/></svg>`,
		"style element":    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1" width="1" height="1"><style>rect{fill:red}</style></svg>`,
		"image":            `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1" width="1" height="1"><image href="x.png"/></svg>`,
		"filter":           `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1" width="1" height="1"><filter id="f"/></svg>`,
		"script":           `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1" width="1" height="1"><script>alert(1)</script></svg>`,
		"event handler":    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1" width="1" height="1"><rect onclick="x()"/></svg>`,
		"href attr":        `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1" width="1" height="1"><path href="#a"/></svg>`,
		"url style":        `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1" width="1" height="1" style="background:url(x)"/>`,
		"missing viewBox":  `<svg xmlns="http://www.w3.org/2000/svg" width="1" height="1"/>`,
		"bad viewBox":      `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 0 1" width="1" height="1"/>`,
		"non-numeric attr": `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1" width="1" height="1"><rect x="abc"/></svg>`,
		"bad color":        `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1" width="1" height="1"><rect fill="url(#x)"/></svg>`,
		"bad transform":    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1" width="1" height="1"><g transform="warp(1)"/></svg>`,
		"bad path":         `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1" width="1" height="1"><path d="M 0 0 X 1 1"/></svg>`,
		"bad points":       `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1" width="1" height="1"><polygon points="1,2 3"/></svg>`,
		"wrong root":       `<div/>`,
		"malformed xml":    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1" width="1" height="1"><g></svg>`,
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse([]byte(src)); err == nil {
				t.Fatalf("Parse(%s) 成功了，但应当被拒绝", name)
			}
		})
	}
}

func TestImage_FillsAndScalesViewBox(t *testing.T) {
	doc, err := Parse([]byte(validSVG))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	img := doc.Image(20, 10, nil)
	c := img.RGBAAt(15, 8)
	if c.R != 255 || c.G != 0 || c.B != 0 || c.A != 255 {
		t.Fatalf("像素 (15,8) = %v，期望不透明红色", c)
	}

	// 2 倍尺寸：viewBox 等比放大，红色矩形应覆盖整个画面。
	big := doc.Image(40, 20, nil)
	bc := big.RGBAAt(35, 16)
	if bc.R != 255 || bc.G != 0 || bc.B != 0 || bc.A != 255 {
		t.Fatalf("放大后像素 (35,16) = %v，期望不透明红色", bc)
	}
}

func TestImage_TransparentBackgroundAndOverlap(t *testing.T) {
	doc, err := Parse([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 4 4" width="4.00" height="4.00">
<rect x="0.00" y="0.00" width="4.00" height="4.00" fill="#0000ff"/>
<rect x="0.00" y="0.00" width="2.00" height="4.00" fill="#ff0000"/>
</svg>`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	img := doc.Image(4, 4, nil)
	if c := img.RGBAAt(0, 0); c.R != 255 || c.B != 0 {
		t.Fatalf("后画的红矩形应盖住蓝矩形: %v", c)
	}
	if c := img.RGBAAt(3, 0); c.R != 0 || c.B != 255 {
		t.Fatalf("右半应保持蓝色: %v", c)
	}

	bg := doc.Image(4, 4, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	if c := bg.RGBAAt(3, 0); c.R != 0 || c.B != 255 || c.A != 255 {
		t.Fatalf("背景填充不应覆盖已绘制像素: %v", c)
	}
}

func TestImage_TextAndTransform(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 60 20" width="60.00" height="20.00">
<g transform="translate(10.00 10.00) rotate(0.00)">
<text x="0.00" y="0.00" fill="#000000" text-anchor="start" font-family="Verdana" font-size="12.00">Hello</text>
</g>
</svg>`
	doc, err := Parse([]byte(svg))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	img := doc.Image(60, 20, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	ink := 0
	for y := 0; y < 20; y++ {
		for x := 10; x < 60; x++ {
			if c := img.RGBAAt(x, y); c.R < 128 {
				ink++
			}
		}
	}
	if ink < 10 {
		t.Fatalf("文字平移后没有画出可见字形（深色像素 %d 个）", ink)
	}
}

func TestImage_StrokeAndDash(t *testing.T) {
	solid := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 2" width="20.00" height="2.00"><line x1="0" y1="1" x2="20" y2="1" stroke="#000000" stroke-width="2.00"/></svg>`
	dashed := strings.Replace(solid, `<line `, `<line stroke-dasharray="4 4" `, 1)
	ink := func(src string) int {
		doc, err := Parse([]byte(src))
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		img := doc.Image(20, 2, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		n := 0
		for x := 0; x < 20; x++ {
			if img.RGBAAt(x, 1).R < 128 {
				n++
			}
		}
		return n
	}
	if n := ink(solid); n < 18 {
		t.Fatalf("实线应覆盖整条线，只画了 %d/20 列", n)
	}
	if n := ink(dashed); n == 0 || n >= 20 {
		t.Fatalf("虚线应留下空隙，实际画了 %d/20 列", n)
	}
	// 空隙里至少有一列应是纯背景色。
	docD, err := Parse([]byte(dashed))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	imgD := docD.Image(20, 2, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	white := 0
	for x := 0; x < 20; x++ {
		if imgD.RGBAAt(x, 1).R == 255 && imgD.RGBAAt(x, 1).G == 255 {
			white++
		}
	}
	if white == 0 {
		t.Fatal("虚线模式下没有任何空白像素")
	}
}

func TestImage_BackgroundFill(t *testing.T) {
	doc, err := Parse([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10" width="10.00" height="10.00">
<rect x="5.00" y="5.00" width="5.00" height="5.00" fill="#ff0000"/>
</svg>`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	img := doc.Image(10, 10, color.NRGBA{R: 0, G: 255, B: 0, A: 255})
	if c := img.RGBAAt(1, 1); c.R != 0 || c.G != 255 || c.B != 0 {
		t.Fatalf("空白处的背景色没有生效: %v", c)
	}
	if c := img.RGBAAt(7, 7); c.R != 255 || c.G != 0 {
		t.Fatalf("矩形没有盖住背景: %v", c)
	}
}
