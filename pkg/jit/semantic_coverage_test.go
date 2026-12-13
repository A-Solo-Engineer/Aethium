package jit_test

import (
	"testing"

	"aethium/pkg/engine"
	"aethium/pkg/vm"
)

// TestJITSemanticCoverageSuite thoroughly verifies all 11 core JIT semantics:
// Integer arithmetic, negative numbers, division/modulo, comparisons, branches,
// unsupported opcodes, guard failures, deoptimization, runtime errors, function calls, and closures.
func TestJITSemanticCoverageSuite(t *testing.T) {
	run := func(src string) (vm.Value, error) {
		eng := engine.NewEngineWithConfig(engine.Config{
			JITEnabled: true,
			NoExit:     true,
		})
		return eng.Execute("coverage.aeth", src)
	}

	// 1. Integer Arithmetic
	t.Run("IntegerArithmetic", func(t *testing.T) {
		src := `
a = 15
b = 4
res = (a + b) * 2 - (a - b)
`
		val, err := run(src)
		if err != nil {
			t.Fatalf("run failed: %v", err)
		}
		// (19)*2 - 11 = 38 - 11 = 27
		if iv, ok := val.(vm.IntValue); !ok || int64(iv) != 27 {
			t.Fatalf("expected 27, got %v", val)
		}
	})

	// 2. Negative Arithmetic
	t.Run("NegativeArithmetic", func(t *testing.T) {
		src := `
x = -25
y = 10
res = x + y * -3
`
		val, err := run(src)
		if err != nil {
			t.Fatalf("run failed: %v", err)
		}
		// -25 + 10 * -3 = -25 - 30 = -55
		if iv, ok := val.(vm.IntValue); !ok || int64(iv) != -55 {
			t.Fatalf("expected -55, got %v", val)
		}
	})

	// 3. Division and Modulo Edge Cases
	t.Run("DivisionAndModuloEdgeCases", func(t *testing.T) {
		src := `
d1 = -7 // 3    # -3
m1 = -7 % 3     # 2
d2 = 7 // -3    # -3
m2 = 7 % -3     # -2
res = [d1, m1, d2, m2]
`
		val, err := run(src)
		if err != nil {
			t.Fatalf("run failed: %v", err)
		}
		list, ok := val.(*vm.ListObject)
		if !ok || len(list.Elements) != 4 {
			t.Fatalf("expected list of 4 items, got %v", val)
		}
		expected := []int64{-3, 2, -3, -2}
		for i, exp := range expected {
			if iv, ok := list.Elements[i].(vm.IntValue); !ok || int64(iv) != exp {
				t.Fatalf("item %d: expected %d, got %v", i, exp, list.Elements[i])
			}
		}
	})

	// 4. Comparisons
	t.Run("Comparisons", func(t *testing.T) {
		src := `
r1 = 5 > 3
r2 = 5 >= 5
r3 = 4 < 10
r4 = 4 <= 4
r5 = 10 == 10
r6 = 10 != 20
res = [r1, r2, r3, r4, r5, r6]
`
		val, err := run(src)
		if err != nil {
			t.Fatalf("run failed: %v", err)
		}
		list, ok := val.(*vm.ListObject)
		if !ok || len(list.Elements) != 6 {
			t.Fatalf("expected list of 6 items, got %v", val)
		}
		for i := 0; i < 6; i++ {
			if bv, ok := list.Elements[i].(vm.BoolValue); !ok || !bool(bv) {
				t.Fatalf("comparison %d: expected True, got %v", i, list.Elements[i])
			}
		}
	})

	// 5. Branches (if/elif/else, while with break/continue)
	t.Run("BranchesAndLoops", func(t *testing.T) {
		src := `
evens_sum = 0
for i in range(20):
    if i % 2 != 0:
        continue
    if i >= 10:
        break
    evens_sum = evens_sum + i
res = evens_sum
`
		val, err := run(src)
		if err != nil {
			t.Fatalf("run failed: %v", err)
		}
		// 0 + 2 + 4 + 6 + 8 = 20
		if iv, ok := val.(vm.IntValue); !ok || int64(iv) != 20 {
			t.Fatalf("expected 20, got %v", val)
		}
	})

	// 6. Unsupported Opcodes Fallback
	t.Run("UnsupportedOpcodesFallback", func(t *testing.T) {
		src := `
# Strings and string concatenation are executed via interpreter fallback
s = "aethium"
s2 = s + "-jit"
res = len(s2)
`
		val, err := run(src)
		if err != nil {
			t.Fatalf("run failed: %v", err)
		}
		if iv, ok := val.(vm.IntValue); !ok || int64(iv) != 11 {
			t.Fatalf("expected 11, got %v", val)
		}
	})

	// 7. Guard Failures
	t.Run("GuardFailures", func(t *testing.T) {
		src := `
def compute(x):
    return x * 10

# Warm up with ints
for i in range(5):
    compute(i)

# Pass float: type guard triggers deopt to interpreter
res = compute(2.5)
`
		val, err := run(src)
		if err != nil {
			t.Fatalf("run failed: %v", err)
		}
		if fv, ok := val.(vm.FloatValue); !ok || float64(fv) != 25.0 {
			t.Fatalf("expected 25.0, got %v", val)
		}
	})

	// 8. Deoptimization State Preservation
	t.Run("DeoptimizationStatePreservation", func(t *testing.T) {
		src := `
def run_loop(limit):
    accum = 100
    for i in range(limit):
        accum = accum + i
        if i == 7:
            # deoptimize mid-loop
            accum = accum + sum([1, 2, 3])
    return accum

for _ in range(3):
    run_loop(5)

res = run_loop(10)
`
		val, err := run(src)
		if err != nil {
			t.Fatalf("run failed: %v", err)
		}
		// 100 + sum(0..9) + 6 = 100 + 45 + 6 = 151
		if iv, ok := val.(vm.IntValue); !ok || int64(iv) != 151 {
			t.Fatalf("expected 151, got %v", val)
		}
	})

	// 9. Runtime Errors
	t.Run("RuntimeErrors", func(t *testing.T) {
		src := `
err_caught = False
try:
    x = 10 // 0
except ZeroDivisionError:
    err_caught = True
res = err_caught
`
		val, err := run(src)
		if err != nil {
			t.Fatalf("run failed: %v", err)
		}
		if bv, ok := val.(vm.BoolValue); !ok || !bool(bv) {
			t.Fatalf("expected True catching ZeroDivisionError, got %v", val)
		}
	})

	// 10. Function Calls (Nested, Higher Order)
	t.Run("FunctionCalls", func(t *testing.T) {
		src := `
def square(n):
    return n * n

def apply_twice(f, x):
    return f(f(x))

res = apply_twice(square, 3)
`
		val, err := run(src)
		if err != nil {
			t.Fatalf("run failed: %v", err)
		}
		// 3^2 = 9, 9^2 = 81
		if iv, ok := val.(vm.IntValue); !ok || int64(iv) != 81 {
			t.Fatalf("expected 81, got %v", val)
		}
	})

	// 11. Closures and Lexical Scope
	t.Run("ClosuresAndLexicalScope", func(t *testing.T) {
		src := `
def make_adder(x):
    def adder(y):
        return x + y
    return adder

add10 = make_adder(10)
add20 = make_adder(20)

res = add10(5) + add20(5)
`
		val, err := run(src)
		if err != nil {
			t.Fatalf("run failed: %v", err)
		}
		// 15 + 25 = 40
		if iv, ok := val.(vm.IntValue); !ok || int64(iv) != 40 {
			t.Fatalf("expected 40, got %v", val)
		}
	})
}
