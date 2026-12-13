package vm

import (
	"testing"

	"aethium/pkg/compiler"
	"aethium/pkg/lexer"
	"aethium/pkg/parser"
)

func runProgramWithOpt(input string, optLevel int) (interface{}, error) {
	l := lexer.New("test.aeth", input)
	p := parser.New(l)
	prog := p.ParseProgram()

	c := compiler.NewCompiler()
	c.SetOptimizationLevel(optLevel)
	if err := c.Compile(prog); err != nil {
		return nil, err
	}

	bc := c.Bytecode()
	vm := New(&Bytecode{
		Instructions: bc.Instructions,
		Constants:    bc.Constants,
		Names:        bc.Names,
	})
	if err := vm.Run(); err != nil {
		return nil, err
	}
	return vm.LastPoppedStackElem(), nil
}

func TestOptimizedVsUnoptimizedEquivalence(t *testing.T) {
	snippets := []string{
		"10 + 20 * 30 - 45 // 5",
		`
x = 100
if x > 50:
    res = 123
else:
    res = 456
res
`,
		`
def triple(n):
    return n * 3

val = triple(7)
val + 10
`,
		`
total = 0
for i in range(10):
    total = total + i
total
`,
	}

	for idx, snippet := range snippets {
		valUnopt, err1 := runProgramWithOpt(snippet, 0)
		if err1 != nil {
			t.Fatalf("[%d] unoptimized run failed: %v", idx, err1)
		}
		valOpt, err2 := runProgramWithOpt(snippet, 2)
		if err2 != nil {
			t.Fatalf("[%d] optimized run failed: %v", idx, err2)
		}

		if valUnopt != valOpt {
			t.Errorf("[%d] mismatch: unoptimized=%v (%T), optimized=%v (%T)", idx, valUnopt, valUnopt, valOpt, valOpt)
		}
	}
}
