package jit

import (
	"math"
	"testing"

	"aethium/pkg/bytecode"
	"aethium/pkg/vm"
)

func TestJITFloorDivNegativeOperands(t *testing.T) {
	j := NewJITEngine(true)

	// Function: (a, b) -> a // b
	ins := bytecode.Instructions{
		byte(bytecode.OpGetLocal), 0,
		byte(bytecode.OpGetLocal), 1,
		byte(bytecode.OpFloorDiv),
		byte(bytecode.OpReturnValue),
	}
	cf := &bytecode.CompiledFunction{
		Instructions: ins,
		NumLocals:    2,
	}

	block := j.CompileFunction("floordiv_fn", cf)
	if block == nil {
		t.Fatalf("expected floordiv_fn to compile")
	}

	cases := []struct {
		a, b     int64
		expected int64
	}{
		{7, 3, 2},
		{-7, 3, -3}, // Python/Aethium floor div: -7 // 3 == -3
		{7, -3, -3}, // 7 // -3 == -3
		{-7, -3, 2}, // -7 // -3 == 2
		{10, 2, 5},
		{-10, 2, -5},
		{0, 5, 0},
		{-1, 2, -1},
	}

	for _, tc := range cases {
		locals := []vm.Value{vm.IntValue(tc.a), vm.IntValue(tc.b)}
		res, ok, err := block.NativeFunc(nil, locals)
		if !ok || err != nil {
			t.Fatalf("failed for (%d, %d): ok=%v, err=%v", tc.a, tc.b, ok, err)
		}
		iv, isInt := res.(vm.IntValue)
		if !isInt || int64(iv) != tc.expected {
			t.Fatalf("for (%d // %d): expected %d, got %v", tc.a, tc.b, tc.expected, res)
		}
	}

	// Test zero divisor deoptimizes
	_, ok, _ := block.NativeFunc(nil, []vm.Value{vm.IntValue(10), vm.IntValue(0)})
	if ok {
		t.Fatalf("expected division by zero to trip guard and deoptimize")
	}
}

func TestJITModuloNegativeOperands(t *testing.T) {
	j := NewJITEngine(true)

	// Function: (a, b) -> a % b
	ins := bytecode.Instructions{
		byte(bytecode.OpGetLocal), 0,
		byte(bytecode.OpGetLocal), 1,
		byte(bytecode.OpMod),
		byte(bytecode.OpReturnValue),
	}
	cf := &bytecode.CompiledFunction{
		Instructions: ins,
		NumLocals:    2,
	}

	block := j.CompileFunction("mod_fn", cf)
	if block == nil {
		t.Fatalf("expected mod_fn to compile")
	}

	cases := []struct {
		a, b     int64
		expected int64
	}{
		{7, 3, 1},
		{-7, 3, 2},   // -7 % 3 == 2 in Python/Aethium
		{7, -3, -2},  // 7 % -3 == -2
		{-7, -3, -1}, // -7 % -3 == -1
	}

	for _, tc := range cases {
		locals := []vm.Value{vm.IntValue(tc.a), vm.IntValue(tc.b)}
		res, ok, err := block.NativeFunc(nil, locals)
		if !ok || err != nil {
			t.Fatalf("failed for (%d %% %d): ok=%v, err=%v", tc.a, tc.b, ok, err)
		}
		iv, isInt := res.(vm.IntValue)
		if !isInt || int64(iv) != tc.expected {
			t.Fatalf("for (%d %% %d): expected %d, got %v", tc.a, tc.b, tc.expected, res)
		}
	}
}

func TestJITBitwiseAndPowerSemantics(t *testing.T) {
	j := NewJITEngine(true)

	// Bitwise function: (a, b) -> (a & b) ^ (a | b)
	ins := bytecode.Instructions{
		byte(bytecode.OpGetLocal), 0,
		byte(bytecode.OpGetLocal), 1,
		byte(bytecode.OpBitAnd),
		byte(bytecode.OpGetLocal), 0,
		byte(bytecode.OpGetLocal), 1,
		byte(bytecode.OpBitOr),
		byte(bytecode.OpBitXor),
		byte(bytecode.OpReturnValue),
	}
	cf := &bytecode.CompiledFunction{
		Instructions: ins,
		NumLocals:    2,
	}

	block := j.CompileFunction("bitwise_fn", cf)
	if block == nil {
		t.Fatalf("expected bitwise_fn to compile")
	}

	a, b := int64(0b1100), int64(0b1010)
	expected := (a & b) ^ (a | b)
	res, ok, err := block.NativeFunc(nil, []vm.Value{vm.IntValue(a), vm.IntValue(b)})
	if !ok || err != nil || int64(res.(vm.IntValue)) != expected {
		t.Fatalf("bitwise failed: got %v, expected %d", res, expected)
	}

	// Power test: (a, b) -> a ** b
	insPow := bytecode.Instructions{
		byte(bytecode.OpGetLocal), 0,
		byte(bytecode.OpGetLocal), 1,
		byte(bytecode.OpPow),
		byte(bytecode.OpReturnValue),
	}
	cfPow := &bytecode.CompiledFunction{Instructions: insPow, NumLocals: 2}
	blockPow := j.CompileFunction("pow_fn", cfPow)
	if blockPow == nil {
		t.Fatalf("expected pow_fn to compile")
	}

	resPow, okPow, _ := blockPow.NativeFunc(nil, []vm.Value{vm.IntValue(2), vm.IntValue(10)})
	if !okPow || int64(resPow.(vm.IntValue)) != 1024 {
		t.Fatalf("expected 2**10 == 1024, got %v", resPow)
	}
}

func TestJITIRAndMachineCodeGeneration(t *testing.T) {
	// Build an IR from a compiled function
	ins := bytecode.Instructions{
		byte(bytecode.OpGetLocal), 0,
		byte(bytecode.OpGetLocal), 1,
		byte(bytecode.OpAdd),
		byte(bytecode.OpReturnValue),
	}
	cf := &bytecode.CompiledFunction{
		Name:         "add_test",
		Instructions: ins,
		NumLocals:    2,
	}

	ir, err := BuildIR(cf)
	if err != nil || ir == nil {
		t.Fatalf("BuildIR failed: %v", err)
	}
	if len(ir.Blocks) == 0 {
		t.Fatalf("expected basic blocks in IR")
	}

	// Register allocation
	arch := GetHostArch()
	alloc := AllocateRegisters(ir, arch.AvailableRegisters())
	if alloc == nil {
		t.Fatalf("AllocateRegisters returned nil")
	}

	// Code generation
	cg := NewCodeGenerator(arch, alloc)
	code, err := cg.Generate(ir)
	if err != nil || len(code) == 0 {
		t.Fatalf("Code generation failed: %v", err)
	}

	// Test Executable Memory allocation
	execMem, err := AllocateExecutableMemory(len(code))
	if err != nil {
		t.Logf("Executable memory allocation not supported in container environment: %v (skipping raw jump)", err)
	} else {
		defer execMem.Free()
		if err := execMem.Write(code); err != nil {
			t.Fatalf("failed to write code to exec memory: %v", err)
		}
		if execMem.Pointer() == nil {
			t.Fatalf("expected valid pointer from executable memory")
		}
	}
}

func TestJITHotLoopPatternDetection(t *testing.T) {
	// Construct bytecode with a backward jump (loop)
	ins := bytecode.Instructions{
		byte(bytecode.OpConstant), 0, 0, // loop init: 0
		byte(bytecode.OpSetLocal), 0, 0, // local[0] = 0
		// loop header at offset 6
		byte(bytecode.OpGetLocal), 0, 0,
		byte(bytecode.OpConstant), 0, 1, // 100
		byte(bytecode.OpLessThan),
		byte(bytecode.OpJumpIfFalse), 0, 0, 0, 25, // exit loop
		// loop body
		byte(bytecode.OpGetLocal), 0, 0,
		byte(bytecode.OpConstant), 0, 2, // 1
		byte(bytecode.OpAdd),
		byte(bytecode.OpSetLocal), 0, 0,
		// backward jump to 6
		byte(bytecode.OpJump), 0, 0, 0, 6,
		// exit
		byte(bytecode.OpReturnNone),
	}
	cf := &bytecode.CompiledFunction{
		Name:         "hot_loop_fn",
		Instructions: ins,
		NumLocals:    1,
	}

	patterns := DetectHotLoopPatterns(cf)
	if len(patterns) == 0 {
		t.Fatalf("expected hot loop pattern to be detected")
	}
	if patterns[0].StartIP != 6 {
		t.Fatalf("expected loop start IP at 6, got %d", patterns[0].StartIP)
	}

	block, err := CompileHotLoopBody(patterns[0], cf)
	if err != nil || block == nil {
		t.Fatalf("failed to compile hot loop body: %v", err)
	}

	// Test execution of hot loop block
	res, ok, err := block.NativeFunc(nil, []vm.Value{vm.IntValue(42)})
	if !ok || err != nil {
		t.Fatalf("hot loop execution failed: ok=%v, err=%v", ok, err)
	}
	if iv, isInt := res.(vm.IntValue); !isInt || int64(iv) != 42 {
		t.Fatalf("expected 42, got %v", res)
	}

	// Guard trip: non-int deoptimizes
	_, okDeopt, _ := block.NativeFunc(nil, []vm.Value{vm.StringValue("not_an_int")})
	if okDeopt {
		t.Fatalf("expected guard trip on non-int")
	}
}

func TestJITFloatOperations(t *testing.T) {
	j := NewJITEngine(true)

	// Function: (a, b) -> a + b
	ins := bytecode.Instructions{
		byte(bytecode.OpGetLocal), 0,
		byte(bytecode.OpGetLocal), 1,
		byte(bytecode.OpAdd),
		byte(bytecode.OpReturnValue),
	}
	cf := &bytecode.CompiledFunction{Instructions: ins, NumLocals: 2}
	block := j.CompileFunction("float_add", cf)
	if block == nil {
		t.Fatalf("expected float_add to compile")
	}

	res, ok, err := block.NativeFunc(nil, []vm.Value{vm.FloatValue(3.14), vm.FloatValue(2.86)})
	if !ok || err != nil {
		t.Fatalf("float add failed: %v", err)
	}
	if fv, okF := res.(vm.FloatValue); !okF || math.Abs(float64(fv)-6.0) > 1e-6 {
		t.Fatalf("expected ~6.0, got %v", res)
	}
}
