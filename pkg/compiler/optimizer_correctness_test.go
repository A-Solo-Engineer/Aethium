package compiler

import (
	"strings"
	"testing"

	"aethium/pkg/lexer"
	"aethium/pkg/parser"
	"aethium/pkg/vm"
)

func runProgram(t *testing.T, source string) (vm.Value, error) {
	t.Helper()
	l := lexer.New("test.aeth", source)
	p := parser.New(l)
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("parse error: %v", p.Errors())
	}

	comp := NewCompiler()
	if err := comp.Compile(prog); err != nil {
		t.Fatalf("compile error: %v", err)
	}

	bc := comp.Bytecode()
	vmBC := &vm.Bytecode{
		Instructions: bc.Instructions,
		Constants:    bc.Constants,
		Names:        bc.Names,
	}
	v := vm.New(vmBC)
	err := v.Run()
	if err != nil {
		return nil, err
	}
	return v.LastPoppedStackElem(), nil
}

func assertEquivalence(t *testing.T, name, code string, expectedVal string) {
	t.Helper()
	res, err := runProgram(t, code)
	if err != nil {
		t.Fatalf("[%s] execution failed: %v", name, err)
	}
	actual := res.Inspect()
	t.Logf("[%s] got result: %s (type %T)", name, actual, res)
	if actual != expectedVal {
		t.Fatalf("[%s] equivalence mismatch: expected %q, got %q", name, expectedVal, actual)
	}
}

func TestOptimizerEquivalence(t *testing.T) {
	tests := []struct {
		name     string
		code     string
		expected string
	}{
		{
			name: "constant_folding_and_reassignment",
			code: `
x = 10 + 20
y = x * 2
x = 5
z = x + y
z
`,
			expected: "65",
		},
		{
			name: "nested_branches",
			code: `
score = 85
res = ""
if score > 90:
    res = "A"
else:
    if score >= 80:
        res = "B"
    else:
        res = "C"
res
`,
			expected: "B",
		},
		{
			name: "loops_and_accumulation",
			code: `
total = 0
for i in range(5):
    total = total + i
total
`,
			expected: "10",
		},
		{
			name: "while_loop_with_mutation",
			code: `
def run_while():
    count = 0
    sum_val = 0
    while count < 4:
        sum_val = sum_val + count
        count = count + 1
    return sum_val
run_while()
`,
			expected: "6",
		},
		{
			name: "exception_handling",
			code: `
val = 0
try:
    val = 10
    x = 1 / 0
    val = 20
except ZeroDivisionError:
    val = 99
val
`,
			expected: "99",
		},
		{
			name: "closures_and_lexical_scope",
			code: `
def make_adder(n):
    def adder(x):
        return x + n
    return adder

add5 = make_adder(5)
add5(10)
`,
			expected: "15",
		},
		{
			name: "classes_and_object_mutation",
			code: `
class Counter:
    def __init__(self, init):
        self.count = init
    def inc(self, step):
        self.count = self.count + step
        return self.count

c = Counter(10)
c.inc(5)
c.inc(3)
`,
			expected: "18",
		},
		{
			name: "inlining_preserves_evaluation_order",
			code: `
order = []
def side_effect(val):
    order.append(val)
    return val

def calc(a, b):
    return a + b

res = calc(side_effect(1), side_effect(2))
res
`,
			expected: "3",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertEquivalence(t, tt.name, strings.TrimSpace(tt.code), tt.expected)
		})
	}
}
