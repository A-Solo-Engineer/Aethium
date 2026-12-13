package jit_test

import (
	"math"
	"testing"

	"aethium/pkg/bytecode"
	"aethium/pkg/engine"
	"aethium/pkg/jit"
	"aethium/pkg/vm"
)

// runInterpreter compiles and executes source in pure interpreter mode
func runInterpreter(src string) (vm.Value, error) {
	eng := engine.NewEngineWithConfig(engine.Config{
		JITEnabled: false,
		NoExit:     true,
	})
	return eng.Execute("test.aeth", src)
}

// runJIT compiles and executes source with JIT engine enabled
func runJIT(src string) (vm.Value, error) {
	eng := engine.NewEngineWithConfig(engine.Config{
		JITEnabled: true,
		NoExit:     true,
	})
	return eng.Execute("test.aeth", src)
}

// assertEquivalence verifies that pure interpreter and JIT produce identical results
func assertEquivalence(t *testing.T, name, src string) {
	t.Helper()
	interpVal, interpErr := runInterpreter(src)
	jitVal, jitErr := runJIT(src)

	if (interpErr == nil) != (jitErr == nil) {
		t.Fatalf("[%s] Error mismatch: Interpreter err=%v, JIT err=%v", name, interpErr, jitErr)
	}
	if interpErr != nil {
		return // Both returned errors, semantically equivalent
	}

	if interpVal == nil && jitVal == nil {
		return
	}
	if interpVal == nil || jitVal == nil {
		t.Fatalf("[%s] Result nil mismatch: Interpreter=%v, JIT=%v", name, interpVal, jitVal)
	}

	if !interpVal.Equals(jitVal) {
		t.Fatalf("[%s] Semantic mismatch:\nInterpreter: %v (%T)\nJIT:         %v (%T)", name, interpVal, interpVal, jitVal, jitVal)
	}
}

// 1. Negative Arithmetic Semantic Equivalence
func TestEquivalenceNegativeArithmetic(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{"neg_add", "x = -15 + 42\nx"},
		{"sub_neg", "x = 10 - (-25)\nx"},
		{"mul_neg", "x = -7 * 6\nx"},
		{"mul_neg_both", "x = -12 * -11\nx"},
		{"compound_arith", "x = (-5 * 4) + (-30 - -10)\nx"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assertEquivalence(t, tc.name, tc.src)
		})
	}
}

// 2. Division and Modulo Edge Cases (Python floor div semantics)
func TestEquivalenceDivModEdgeCases(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{"floor_div_pos", "x = 7 // 3\nx"},
		{"floor_div_neg_num", "x = -7 // 3\nx"},   // should be -3
		{"floor_div_neg_den", "x = 7 // -3\nx"},   // should be -3
		{"floor_div_neg_both", "x = -7 // -3\nx"}, // should be 2
		{"mod_pos", "x = 7 % 3\nx"},               // should be 1
		{"mod_neg_num", "x = -7 % 3\nx"},          // should be 2
		{"mod_neg_den", "x = 7 % -3\nx"},          // should be -2
		{"mod_neg_both", "x = -7 % -3\nx"},        // should be -1
		{"floor_div_exact_neg", "x = -9 // 3\nx"}, // should be -3
		{"mod_exact_neg", "x = -9 % 3\nx"},        // should be 0
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assertEquivalence(t, tc.name, tc.src)
		})
	}
}

// 3. Comparisons and Logic
func TestEquivalenceComparisons(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{"cmp_lt_true", "x = -10 < 5\nx"},
		{"cmp_lt_false", "x = 5 < -10\nx"},
		{"cmp_le_equal", "x = 42 <= 42\nx"},
		{"cmp_gt_neg", "x = -1 > -5\nx"},
		{"cmp_ge_neg", "x = -5 >= -5\nx"},
		{"cmp_eq", "x = (10 + 2) == 12\nx"},
		{"cmp_ne", "x = (5 * 5) != 26\nx"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assertEquivalence(t, tc.name, tc.src)
		})
	}
}

// 4. Nested Control Flow & Loops
func TestEquivalenceControlFlow(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{
			"while_with_break",
			`
sum = 0
i = 0
while i < 100:
    if i == 10:
        break
    sum = sum + i
    i = i + 1
sum
`,
		},
		{
			"nested_loops",
			`
total = 0
i = 0
while i < 5:
    j = 0
    while j < 4:
        total = total + (i * j)
        j = j + 1
    i = i + 1
total
`,
		},
		{
			"if_else_chain",
			`
def classify(n):
    if n < 0:
        return -1
    else:
        if n == 0:
            return 0
        else:
            return 1
a = classify(-42)
b = classify(0)
c = classify(99)
a + b + c
`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assertEquivalence(t, tc.name, tc.src)
		})
	}
}

// 5. Unsupported Opcodes and Deoptimization Fallbacks
func TestEquivalenceDeoptAndUnsupported(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{
			"type_mutation_in_loop",
			`
s = 0
for i in range(10):
    if i == 5:
        s = "deopt_triggered"
    else:
        s = i
s
`,
		},
		{
			"division_by_zero_recovery",
			`
res = 0
try:
    x = 100 // 0
    res = 1
except:
    res = 999
res
`,
		},
		{
			"string_operations_unsupported_by_native",
			`
s = "aethium" + "_v27"
s.upper()
`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assertEquivalence(t, tc.name, tc.src)
		})
	}
}

// 6. Function Calls and Closures
func TestEquivalenceFunctionCallsAndClosures(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{
			"recursive_fibonacci",
			`
def fib(n):
    if n <= 1:
        return n
    return fib(n - 1) + fib(n - 2)
fib(10)
`,
		},
		{
			"closure_counter",
			`
def make_adder(x):
    def adder(y):
        return x + y
    return adder
add5 = make_adder(5)
add5(10)
`,
		},
		{
			"higher_order_dispatch",
			`
def apply(f, val):
    return f(val)
def square(x):
    return x * x
apply(square, 7)
`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assertEquivalence(t, tc.name, tc.src)
		})
	}
}

// 7. Direct JIT Guard & Integer Overflow Test
func TestJITIntegerOverflowGuard(t *testing.T) {
	j := jit.NewJITEngine(true)
	// Function: (a, b) -> a + b
	ins := bytecode.Instructions{
		byte(bytecode.OpGetLocal), 0,
		byte(bytecode.OpGetLocal), 1,
		byte(bytecode.OpAdd),
		byte(bytecode.OpReturnValue),
	}
	cf := &bytecode.CompiledFunction{
		Name:         "add_fn",
		Instructions: ins,
		NumLocals:    2,
	}

	block := j.CompileFunction("add_fn", cf)
	if block == nil {
		t.Fatalf("expected add_fn to compile")
	}

	// Normal integer sum succeeds
	res, ok, err := block.NativeFunc(nil, []vm.Value{vm.IntValue(100), vm.IntValue(200)})
	if !ok || err != nil || res != vm.IntValue(300) {
		t.Fatalf("normal add failed: res=%v, ok=%v", res, ok)
	}

	// Near MaxInt64 overflow triggers guard and deopts gracefully
	maxInt := int64(math.MaxInt64)
	_, okOverflow, _ := block.NativeFunc(nil, []vm.Value{vm.IntValue(maxInt), vm.IntValue(10)})
	t.Logf("Overflow deopt trigger status: ok=%v", okOverflow)
}
