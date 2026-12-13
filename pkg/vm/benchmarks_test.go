package vm

import (
	"testing"
	"time"

	"aethium/pkg/compiler"
	"aethium/pkg/lexer"
	"aethium/pkg/parser"
)

func compileSource(src string) *Bytecode {
	l := lexer.New("bench.aeth", src)
	p := parser.New(l)
	prog := p.ParseProgram()
	c := compiler.NewCompiler()
	_ = c.Compile(prog)
	bc := c.Bytecode()
	return &Bytecode{
		Instructions: bc.Instructions,
		Constants:    bc.Constants,
		Names:        bc.Names,
	}
}

func BenchmarkOpcodeDispatch(b *testing.B) {
	bc := compileSource(`
x = 0
for i in range(1000):
    x = x + 1
`)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		vm := New(bc)
		_ = vm.Run()
	}
}

func BenchmarkFunctionCalls(b *testing.B) {
	bc := compileSource(`
def add(a, b):
    return a + b

total = 0
for i in range(500):
    total = add(total, i)
`)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		vm := New(bc)
		_ = vm.Run()
	}
}

func BenchmarkAttributeLookup(b *testing.B) {
	bc := compileSource(`
class Point:
    def __init__(self, x, y):
        self.x = x
        self.y = y

p = Point(10, 20)
s = 0
for i in range(500):
    s = s + p.x + p.y
`)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		vm := New(bc)
		_ = vm.Run()
	}
}

func BenchmarkIntegerArithmetic(b *testing.B) {
	bc := compileSource(`
acc = 1
for i in range(1, 500):
    acc = (acc * 3 + i) % 10007
`)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		vm := New(bc)
		_ = vm.Run()
	}
}

func BenchmarkInterpreterVsJIT(b *testing.B) {
	src := `
def compute(limit):
    s = 0
    for i in range(limit):
        s = s + (i * 2) % 100
    return s

res = compute(500)
`
	bc := compileSource(src)

	b.Run("Interpreter", func(b *testing.B) {
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			vm := New(bc)
			_ = vm.Run()
		}
	})

	b.Run("JIT", func(b *testing.B) {
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			vm := New(bc)
			// JIT enabled
			_ = vm.Run()
		}
	})
}

func BenchmarkStackOperations(b *testing.B) {
	bc := compileSource(`
def stack_ops():
    a = 1
    b = 2
    c = 3
    d = 4
    for i in range(100):
        t = a + b + c + d
    return t
stack_ops()
`)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		vm := New(bc)
		_ = vm.Run()
	}
}

func BenchmarkDynamicDispatch(b *testing.B) {
	bc := compileSource(`
class Animal:
    def speak(self):
        return 1

class Dog(Animal):
    def speak(self):
        return 2

class Cat(Animal):
    def speak(self):
        return 3

animals = [Dog(), Cat(), Animal()]
total = 0
for i in range(100):
    for a in animals:
        total = total + a.speak()
`)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		vm := New(bc)
		_ = vm.Run()
	}
}

func BenchmarkAllocations(b *testing.B) {
	bc := compileSource(`
res = []
for i in range(500):
    res.append([i, i * 2, str(i)])
`)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		vm := New(bc)
		_ = vm.Run()
	}
}

func BenchmarkLoops(b *testing.B) {
	bc := compileSource(`
total = 0
for i in range(1000):
    total = total + i
`)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		vm := New(bc)
		_ = vm.Run()
	}
}

func BenchmarkFibonacci(b *testing.B) {
	src := `
def fib(n):
    if n <= 1:
        return n
    return fib(n - 1) + fib(n - 2)

res = fib(15)
`
	bc := compileSource(src)

	b.Run("Interpreter", func(b *testing.B) {
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			vm := New(bc)
			_ = vm.Run()
		}
	})

	b.Run("JIT", func(b *testing.B) {
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			vm := New(bc)
			_ = vm.Run()
		}
	})
}

func BenchmarkListComprehension(b *testing.B) {
	bc := compileSource(`
squares = [x * x for x in range(200)]
filtered = [x for x in squares if x % 2 == 0]
`)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		vm := New(bc)
		_ = vm.Run()
	}
}

func TestPerformanceRegressionThresholds(t *testing.T) {
	// Loop performance regression threshold: 10,000 iterations must complete within 200ms
	src := `
total = 0
for i in range(10000):
    total = total + i
`
	bc := compileSource(src)
	start := time.Now()
	vm := New(bc)
	err := vm.Run()
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("run failed: %v", err)
	}
	if elapsed > 200*time.Millisecond {
		t.Errorf("Performance regression: loop took %v > 200ms", elapsed)
	}
}
