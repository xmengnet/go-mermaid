package classdiagram

import (
	"os"
	"testing"

	"github.com/xmengnet/go-mermaid/internal/svgtest"

	"github.com/xmengnet/go-mermaid/render"
)

func TestVisualClass(t *testing.T) {
	src := `classDiagram
    class Animal {
        +String name
        +int age
        +makeSound() void
    }
    class Dog {
        +String breed
        +bark() void
    }
    class Owner {
        +String name
    }
    Animal <|-- Dog
    Owner "1" --> "0..*" Dog : owns
`
	d, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	svg, err := Render(d, render.DefaultTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svgtest.Parse([]byte(svg)); err != nil {
		t.Fatalf("ParseSVG: %v", err)
	}
	os.MkdirAll("/tmp/go-mermaid", 0o755)
	os.WriteFile("/tmp/go-mermaid/class.svg", []byte(svg), 0o644)
}
