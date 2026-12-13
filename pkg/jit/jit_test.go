package jit

import (
	"testing"

	"aethium/pkg/bytecode"
	"aethium/pkg/vm"
)

func TestJITEngineHotspotDetection(t *testing.T) {
	j := NewJITEngine(true)
	j.Threshold = 5

	fn := "fibonacci"
	for i := 0; i < 4; i++ {
		if j.RecordCall(fn) {
			t.Fatalf("expected call %d to not trigger compilation threshold", i+1)
		}
	}

	if !j.RecordCall(fn) {
		t.Fatalf("expected call 5 to trigger JIT compilation threshold")
	}
}

func TestJITEngineNativeBlockExecution(t *testing.T) {
	j := NewJITEngine(true)
	j.RegisterSpecializedBlock("add_numbers", func(vmState *vm.VM, locals []vm.Value) (vm.Value, bool, error) {
		if len(locals) < 2 {
			return nil, false, nil // Guard failure
		}
		a, ok1 := locals[0].(vm.IntValue)
		b, ok2 := locals[1].(vm.IntValue)
		if !ok1 || !ok2 {
			return nil, false, nil // Type guard trip
		}
		return vm.IntValue(int64(a) + int64(b)), true, nil
	})

	// Successful execution
	res, ok, err := j.TryExecute("add_numbers", nil, []vm.Value{vm.IntValue(10), vm.IntValue(32)})
	if err != nil || !ok {
		t.Fatalf("expected successful JIT execution, got ok=%v, err=%v", ok, err)
	}
	if intVal, ok := res.(vm.IntValue); !ok || int64(intVal) != 42 {
		t.Fatalf("expected 42, got %v", res)
	}

	// Type guard trip & deoptimization
	_, ok, _ = j.TryExecute("add_numbers", nil, []vm.Value{vm.IntValue(10), vm.StringValue("fail")})
	if ok {
		t.Fatalf("expected guard failure on invalid type")
	}
}

func TestJITEngineCompileFunction(t *testing.T) {
	j := NewJITEngine(true)

	// Build verified compiled function: (a, b) -> (a + b)
	// OpGetLocal 0, OpGetLocal 1, OpAdd, OpReturnValue
	ins := bytecode.Instructions{
		byte(bytecode.OpGetLocal), 0,
		byte(bytecode.OpGetLocal), 1,
		byte(bytecode.OpAdd),
		byte(bytecode.OpReturnValue),
	}
	cf := &bytecode.CompiledFunction{
		Instructions: ins,
		NumLocals:    2,
	}

	block := j.CompileFunction("add_fn", cf)
	if block == nil || block.NativeFunc == nil {
		t.Fatalf("expected CompileFunction to produce valid block with NativeFunc")
	}

	res, ok, err := block.NativeFunc(nil, []vm.Value{vm.IntValue(100), vm.IntValue(42)})
	if err != nil || !ok {
		t.Fatalf("expected native execution to succeed, got ok=%v, err=%v", ok, err)
	}
	if iv, ok := res.(vm.IntValue); !ok || int64(iv) != 142 {
		t.Fatalf("expected 142, got %v", res)
	}

	// Guard test: non-numeric type triggers deoptimization
	_, ok, _ = block.NativeFunc(nil, []vm.Value{vm.StringValue("not_an_int")})
	if ok {
		t.Fatalf("expected deoptimization on non-numeric value")
	}

	// Nil/unverified function must return nil (never compile arbitrarily)
	unverifiedBlock := j.CompileFunction("nil_fn", nil)
	if unverifiedBlock != nil {
		t.Fatalf("expected nil for unverified function")
	}
}

func TestJITInterpreterEquivalence(t *testing.T) {
	j := NewJITEngine(true)

	// Multiply: (a, b) -> a * b
	insMul := bytecode.Instructions{
		byte(bytecode.OpGetLocal), 0,
		byte(bytecode.OpGetLocal), 1,
		byte(bytecode.OpMul),
		byte(bytecode.OpReturnValue),
	}
	cfMul := &bytecode.CompiledFunction{
		Instructions: insMul,
		NumLocals:    2,
	}

	block := j.CompileFunction("mul_fn", cfMul)
	if block == nil {
		t.Fatalf("expected mul_fn to compile")
	}

	testCases := [][2]int64{
		{10, 20},
		{-5, 8},
		{123, 456},
		{0, 9999},
	}

	for _, tc := range testCases {
		locals := []vm.Value{vm.IntValue(tc[0]), vm.IntValue(tc[1])}
		res, ok, err := j.TryExecute("mul_fn", nil, locals)
		if !ok || err != nil {
			t.Fatalf("TryExecute failed for %v: ok=%v, err=%v", tc, ok, err)
		}
		expected := vm.IntValue(tc[0] * tc[1])
		if res != expected {
			t.Fatalf("JIT vs interpreter equivalence failed for %v: got %v, expected %v", tc, res, expected)
		}
	}
}

func TestJITDeoptimizationGuards(t *testing.T) {
	j := NewJITEngine(true)

	// Divide: (a, b) -> a // b
	insDiv := bytecode.Instructions{
		byte(bytecode.OpGetLocal), 0,
		byte(bytecode.OpGetLocal), 1,
		byte(bytecode.OpFloorDiv),
		byte(bytecode.OpReturnValue),
	}
	cfDiv := &bytecode.CompiledFunction{
		Instructions: insDiv,
		NumLocals:    2,
	}

	block := j.CompileFunction("floor_div", cfDiv)
	if block == nil {
		t.Fatalf("expected floor_div to compile")
	}

	// Normal division succeeds
	res, ok, err := j.TryExecute("floor_div", nil, []vm.Value{vm.IntValue(42), vm.IntValue(6)})
	if !ok || err != nil || res != vm.IntValue(7) {
		t.Fatalf("expected 7, got %v (ok=%v, err=%v)", res, ok, err)
	}

	initialDeopts := j.Stats().Deoptimizations

	// Division by zero triggers guard trip and deoptimization
	_, ok, _ = j.TryExecute("floor_div", nil, []vm.Value{vm.IntValue(42), vm.IntValue(0)})
	if ok {
		t.Fatalf("expected division by zero to trip guard and return ok=false")
	}

	if j.Stats().Deoptimizations <= initialDeopts {
		t.Fatalf("expected deoptimization counter to increase after zero div guard trip")
	}

	// Type mismatch triggers guard trip
	_, ok, _ = j.TryExecute("floor_div", nil, []vm.Value{vm.StringValue("hello"), vm.IntValue(2)})
	if ok {
		t.Fatalf("expected string operand to trip guard and return ok=false")
	}
}

func TestJITRefusesUnverifiedFunctions(t *testing.T) {
	j := NewJITEngine(true)

	// Function with OpJump (unverified control flow)
	insJump := bytecode.Instructions{
		byte(bytecode.OpGetLocal), 0,
		byte(bytecode.OpJump), 0, 5,
		byte(bytecode.OpReturnValue),
	}
	cfJump := &bytecode.CompiledFunction{
		Instructions: insJump,
		NumLocals:    1,
	}

	if block := j.CompileFunction("jump_fn", cfJump); block != nil {
		t.Fatalf("expected CompileFunction to reject function with jump instruction")
	}
}
