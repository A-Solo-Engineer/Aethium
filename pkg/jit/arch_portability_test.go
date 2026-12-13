package jit

import (
	"fmt"
	"testing"
)

// TestArchPortabilityComparison compares code generation and instruction characteristics
// between AMD64 and ARM64 architectures.
func TestArchPortabilityComparison(t *testing.T) {
	amd64 := &AMD64Arch{}
	arm64 := &ARM64Arch{}

	t.Run("ArchitectureProperties", func(t *testing.T) {
		if amd64.Name() != "amd64" {
			t.Errorf("expected amd64, got %s", amd64.Name())
		}
		if arm64.Name() != "arm64" {
			t.Errorf("expected arm64, got %s", arm64.Name())
		}
		if amd64.PointerSize() != 8 || arm64.PointerSize() != 8 {
			t.Errorf("both 64-bit architectures must have 8-byte pointer size")
		}
		if len(arm64.AvailableRegisters()) < 16 {
			t.Errorf("ARM64 expected at least 16 allocatable registers, got %d", len(arm64.AvailableRegisters()))
		}
	})

	t.Run("LoopBodyCodeGenComparison", func(t *testing.T) {
		// Emit equivalent loop body on both architectures:
		// accumulator = (accumulator + step) * scale - offset

		// AMD64
		var amdCode []byte
		amdCode = append(amdCode, amd64.EmitPrologue(2)...)
		amdCode = append(amdCode, amd64.EmitMovImm(RegRAX, 0)...)   // acc = 0
		amdCode = append(amdCode, amd64.EmitMovImm(RegRBX, 5)...)   // step = 5
		amdCode = append(amdCode, amd64.EmitMovImm(RegRCX, 3)...)   // scale = 3
		amdCode = append(amdCode, amd64.EmitMovImm(RegRDX, 1)...)   // offset = 1
		amdCode = append(amdCode, amd64.EmitAdd(RegRAX, RegRBX)...) // acc + step
		amdCode = append(amdCode, amd64.EmitMul(RegRAX, RegRCX)...) // * scale
		amdCode = append(amdCode, amd64.EmitSub(RegRAX, RegRDX)...) // - offset
		amdCode = append(amdCode, amd64.EmitCmp(RegRAX, RegRBX)...) // cmp acc, step
		amdCode = append(amdCode, amd64.EmitJcc(CondLt, 0)...)      // jl
		amdCode = append(amdCode, amd64.EmitEpilogue(2)...)

		// ARM64
		var armCode []byte
		armCode = append(armCode, arm64.EmitPrologue(2)...)
		armCode = append(armCode, arm64.EmitMovImm(RegX0, 0)...)  // acc = 0
		armCode = append(armCode, arm64.EmitMovImm(RegX1, 5)...)  // step = 5
		armCode = append(armCode, arm64.EmitMovImm(RegX2, 3)...)  // scale = 3
		armCode = append(armCode, arm64.EmitMovImm(RegX3, 1)...)  // offset = 1
		armCode = append(armCode, arm64.EmitAdd(RegX0, RegX1)...) // acc + step
		armCode = append(armCode, arm64.EmitMul(RegX0, RegX2)...) // * scale
		armCode = append(armCode, arm64.EmitSub(RegX0, RegX3)...) // - offset
		armCode = append(armCode, arm64.EmitCmp(RegX0, RegX1)...) // cmp acc, step
		armCode = append(armCode, arm64.EmitJcc(CondLt, 0)...)    // b.lt
		armCode = append(armCode, arm64.EmitEpilogue(2)...)

		t.Logf("AMD64 emitted %d bytes, ARM64 emitted %d bytes", len(amdCode), len(armCode))

		// ARM64 instructions must be strictly 4-byte aligned
		if len(armCode)%4 != 0 {
			t.Fatalf("ARM64 machine code must be multiple of 4 bytes, got %d", len(armCode))
		}
		if len(amdCode) == 0 || len(armCode) == 0 {
			t.Fatalf("Expected non-empty generated code on both architectures")
		}
	})
}

// TestArchPortabilityWorkloads executes comparative code emission and validation across diverse real-world workloads.
func TestArchPortabilityWorkloads(t *testing.T) {
	amd64 := &AMD64Arch{}
	arm64 := &ARM64Arch{}

	workloads := []struct {
		name     string
		emitAMD  func() []byte
		emitARM  func() []byte
		minInstr int
	}{
		{
			name: "PrimeTrialDivisionInnerLoop",
			emitAMD: func() []byte {
				var b []byte
				b = append(b, amd64.EmitPrologue(4)...)
				b = append(b, amd64.EmitMovImm(RegRAX, 2)...)   // i = 2
				b = append(b, amd64.EmitMul(RegRAX, RegRAX)...) // i * i
				b = append(b, amd64.EmitCmp(RegRAX, RegRBX)...) // cmp i*i, n
				b = append(b, amd64.EmitMod(RegRBX, RegRCX)...) // n % i
				b = append(b, amd64.EmitAdd(RegRAX, RegRDX)...) // i + 1
				b = append(b, amd64.EmitEpilogue(4)...)
				return b
			},
			emitARM: func() []byte {
				var b []byte
				b = append(b, arm64.EmitPrologue(4)...)
				b = append(b, arm64.EmitMovImm(RegX0, 2)...)  // i = 2
				b = append(b, arm64.EmitMul(RegX0, RegX0)...) // i * i
				b = append(b, arm64.EmitCmp(RegX0, RegX1)...) // cmp i*i, n
				b = append(b, arm64.EmitMod(RegX1, RegX2)...) // n % i
				b = append(b, arm64.EmitAdd(RegX0, RegX3)...) // i + 1
				b = append(b, arm64.EmitEpilogue(4)...)
				return b
			},
			minInstr: 6,
		},
		{
			name: "CollatzStepReduction",
			emitAMD: func() []byte {
				var b []byte
				b = append(b, amd64.EmitPrologue(2)...)
				b = append(b, amd64.EmitMovImm(RegRBX, 2)...)
				b = append(b, amd64.EmitMod(RegRAX, RegRBX)...) // n % 2
				b = append(b, amd64.EmitCmp(RegRAX, RegRBX)...)
				b = append(b, amd64.EmitJcc(CondEq, 8)...)
				b = append(b, amd64.EmitMul(RegRAX, RegRCX)...) // 3 * n
				b = append(b, amd64.EmitAdd(RegRAX, RegRDX)...) // + 1
				b = append(b, amd64.EmitEpilogue(2)...)
				return b
			},
			emitARM: func() []byte {
				var b []byte
				b = append(b, arm64.EmitPrologue(2)...)
				b = append(b, arm64.EmitMovImm(RegX1, 2)...)
				b = append(b, arm64.EmitMod(RegX0, RegX1)...) // n % 2
				b = append(b, arm64.EmitCmp(RegX0, RegX1)...)
				b = append(b, arm64.EmitJcc(CondEq, 8)...)
				b = append(b, arm64.EmitMul(RegX0, RegX2)...) // 3 * n
				b = append(b, arm64.EmitAdd(RegX0, RegX3)...) // + 1
				b = append(b, arm64.EmitEpilogue(2)...)
				return b
			},
			minInstr: 6,
		},
		{
			name: "FibonacciIterativeRegisterRotation",
			emitAMD: func() []byte {
				var b []byte
				b = append(b, amd64.EmitPrologue(3)...)
				b = append(b, amd64.EmitMovImm(RegRAX, 0)...)   // a = 0
				b = append(b, amd64.EmitMovImm(RegRBX, 1)...)   // b = 1
				b = append(b, amd64.EmitAdd(RegRAX, RegRBX)...) // a + b
				b = append(b, amd64.EmitSub(RegRCX, RegRBX)...) // n - 1
				b = append(b, amd64.EmitEpilogue(3)...)
				return b
			},
			emitARM: func() []byte {
				var b []byte
				b = append(b, arm64.EmitPrologue(3)...)
				b = append(b, arm64.EmitMovImm(RegX0, 0)...)  // a = 0
				b = append(b, arm64.EmitMovImm(RegX1, 1)...)  // b = 1
				b = append(b, arm64.EmitAdd(RegX0, RegX1)...) // a + b
				b = append(b, arm64.EmitSub(RegX2, RegX1)...) // n - 1
				b = append(b, arm64.EmitEpilogue(3)...)
				return b
			},
			minInstr: 4,
		},
	}

	for _, w := range workloads {
		t.Run(w.name, func(t *testing.T) {
			amdBytes := w.emitAMD()
			armBytes := w.emitARM()

			if len(armBytes)%4 != 0 {
				t.Fatalf("[%s] ARM64 machine code must be 4-byte aligned, got %d", w.name, len(armBytes))
			}
			t.Logf("[%s] Code density: AMD64=%d bytes, ARM64=%d bytes (ratio=%.2f)",
				w.name, len(amdBytes), len(armBytes), float64(armBytesLen(armBytes))/float64(len(amdBytes)))
		})
	}
}

func armBytesLen(b []byte) int {
	return len(b)
}

func BenchmarkArchCodegenThroughput(b *testing.B) {
	amd64 := &AMD64Arch{}
	arm64 := &ARM64Arch{}

	b.Run("AMD64_EmitArithmeticSequence", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_ = amd64.EmitAdd(RegRAX, RegRBX)
			_ = amd64.EmitSub(RegRAX, RegRCX)
			_ = amd64.EmitMul(RegRAX, RegRDX)
			_ = amd64.EmitFloorDiv(RegRAX, RegRBX)
		}
	})

	b.Run("ARM64_EmitArithmeticSequence", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_ = arm64.EmitAdd(RegX0, RegX1)
			_ = arm64.EmitSub(RegX0, RegX2)
			_ = arm64.EmitMul(RegX0, RegX3)
			_ = arm64.EmitFloorDiv(RegX0, RegX1)
		}
	})

	b.Run(fmt.Sprintf("ARM64_EmitFullLoopBody"), func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			var code []byte
			code = append(code, arm64.EmitMovImm(RegX0, 0)...)
			code = append(code, arm64.EmitAdd(RegX0, RegX1)...)
			code = append(code, arm64.EmitMul(RegX0, RegX2)...)
			code = append(code, arm64.EmitCmp(RegX0, RegX3)...)
			code = append(code, arm64.EmitJcc(CondLt, 0)...)
			_ = code
		}
	})
}
