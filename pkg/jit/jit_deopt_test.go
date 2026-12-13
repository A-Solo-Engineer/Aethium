package jit_test

import (
	"testing"

	"aethium/pkg/engine"
	"aethium/pkg/vm"
)

// TestJITDeoptimizationSuite tests deoptimization exits from native JIT to VM interpreter.
func TestJITDeoptimizationSuite(t *testing.T) {
	runEngine := func(src string) (vm.Value, error) {
		eng := engine.NewEngineWithConfig(engine.Config{
			JITEnabled: true,
			NoExit:     true,
		})
		return eng.Execute("test.aeth", src)
	}

	t.Run("DeoptOnTypeChange", func(t *testing.T) {
		// Function compiled for integers receives a string midway, triggering deopt
		src := `
def add_flexible(a, b):
    return a + b

# Warm up with ints
for i in range(10):
    add_flexible(i, i + 1)

# Now pass string: triggers deoptimization back to interpreter
res = add_flexible("hello ", "world")
`
		res, err := runEngine(src)
		if err != nil {
			t.Fatalf("DeoptOnTypeChange failed with error: %v", err)
		}
		sv, ok := res.(vm.StringValue)
		if !ok || string(sv) != "hello world" {
			t.Fatalf("expected 'hello world' after deoptimization, got %v", res)
		}
	})

	t.Run("DeoptOnZeroDivisionGuard", func(t *testing.T) {
		src := `
def safe_div(a, b):
    if b == 0:
        return -999
    return a // b

for i in range(10):
    safe_div(100, i + 1)

res = safe_div(100, 0)
`
		res, err := runEngine(src)
		if err != nil {
			t.Fatalf("DeoptOnZeroDivisionGuard failed with error: %v", err)
		}
		iv, ok := res.(vm.IntValue)
		if !ok || int64(iv) != -999 {
			t.Fatalf("expected -999 on zero division guard exit, got %v", res)
		}
	})

	t.Run("DeoptPreservesLocalVariableMutations", func(t *testing.T) {
		src := `
def mutate_and_deopt(n):
    total = 0
    for i in range(n):
        total = total + i
        if i == 5:
            # Unsupported operation triggers deopt
            total = total + len([1, 2, 3])
    return total

for _ in range(5):
    mutate_and_deopt(4)

res = mutate_and_deopt(10)
`
		res, err := runEngine(src)
		if err != nil {
			t.Fatalf("DeoptPreservesLocalVariableMutations failed: %v", err)
		}
		iv, ok := res.(vm.IntValue)
		// sum(0..9) = 45, plus len([1,2,3]) = 3 => 48
		if !ok || int64(iv) != 48 {
			t.Fatalf("expected 48 preserving local variable mutations, got %v", res)
		}
	})

	t.Run("DeoptOnRuntimeExceptionCatch", func(t *testing.T) {
		src := `
def throw_or_compute(x):
    if x < 0:
        raise ValueError("negative")
    return x * 2

for i in range(10):
    throw_or_compute(i)

caught = False
try:
    throw_or_compute(-5)
except ValueError:
    caught = True
res = caught
`
		res, err := runEngine(src)
		if err != nil {
			t.Fatalf("DeoptOnRuntimeExceptionCatch failed: %v", err)
		}
		bv, ok := res.(vm.BoolValue)
		if !ok || !bool(bv) {
			t.Fatalf("expected caught = True on runtime exception in JIT, got %v", res)
		}
	})
}
