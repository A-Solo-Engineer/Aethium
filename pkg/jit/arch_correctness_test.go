package jit

import (
	"testing"
)

func TestArchAMD64AndARM64Encodings(t *testing.T) {
	amd64 := &AMD64Arch{}
	arm64 := &ARM64Arch{}

	// Test 1: Arithmetic encoding
	t.Run("Arithmetic", func(t *testing.T) {
		// AMD64
		addX86 := amd64.EmitAdd(RegRAX, RegRBX)
		if len(addX86) == 0 {
			t.Errorf("AMD64 Add should emit bytes")
		}
		subX86 := amd64.EmitSub(RegRAX, RegRCX)
		if len(subX86) == 0 {
			t.Errorf("AMD64 Sub should emit bytes")
		}
		mulX86 := amd64.EmitMul(RegRAX, RegRDX)
		if len(mulX86) == 0 {
			t.Errorf("AMD64 Mul should emit bytes")
		}

		// ARM64
		addArm := arm64.EmitAdd(RegX0, RegX1)
		if len(addArm) != 4 {
			t.Errorf("ARM64 Add should be 4 bytes, got %d", len(addArm))
		}
		subArm := arm64.EmitSub(RegX0, RegX1)
		if len(subArm) != 4 {
			t.Errorf("ARM64 Sub should be 4 bytes, got %d", len(subArm))
		}
		mulArm := arm64.EmitMul(RegX0, RegX1)
		if len(mulArm) != 4 {
			t.Errorf("ARM64 Mul should be 4 bytes, got %d", len(mulArm))
		}
	})

	// Test 2: Floor Division & Modulo (Python semantics)
	t.Run("DivisionAndModulo", func(t *testing.T) {
		divX86 := amd64.EmitFloorDiv(RegRAX, RegRBX)
		if len(divX86) == 0 {
			t.Errorf("AMD64 FloorDiv should emit bytes")
		}
		modX86 := amd64.EmitMod(RegRAX, RegRBX)
		if len(modX86) == 0 {
			t.Errorf("AMD64 Mod should emit bytes")
		}

		divArm := arm64.EmitFloorDiv(RegX0, RegX1)
		if len(divArm) == 0 || len(divArm)%4 != 0 {
			t.Errorf("ARM64 FloorDiv must emit aligned 4-byte instructions, got %d bytes", len(divArm))
		}
		modArm := arm64.EmitMod(RegX0, RegX1)
		if len(modArm) == 0 || len(modArm)%4 != 0 {
			t.Errorf("ARM64 Mod must emit aligned 4-byte instructions, got %d bytes", len(modArm))
		}
	})

	// Test 3: Comparisons & Branches
	t.Run("ComparisonsAndBranches", func(t *testing.T) {
		cmpX86 := amd64.EmitCmp(RegRAX, RegRBX)
		if len(cmpX86) == 0 {
			t.Errorf("AMD64 Cmp should emit bytes")
		}
		jmpX86 := amd64.EmitJmp(16)
		if len(jmpX86) != 5 {
			t.Errorf("AMD64 Jmp should be 5 bytes (E9 + int32)")
		}

		conds := []CondCode{CondEq, CondNe, CondLt, CondLe, CondGt, CondGe, CondOverflow}
		for _, c := range conds {
			jccX86 := amd64.EmitJcc(c, 32)
			if len(jccX86) != 6 {
				t.Errorf("AMD64 Jcc should be 6 bytes (0F xx + int32), got %d", len(jccX86))
			}
			jccArm := arm64.EmitJcc(c, 32)
			if len(jccArm) != 4 {
				t.Errorf("ARM64 B.cond should be 4 bytes, got %d", len(jccArm))
			}
		}

		cmpArm := arm64.EmitCmp(RegX0, RegX1)
		if len(cmpArm) != 4 {
			t.Errorf("ARM64 Cmp should be 4 bytes, got %d", len(cmpArm))
		}
		jmpArm := arm64.EmitJmp(16)
		if len(jmpArm) != 4 {
			t.Errorf("ARM64 Jmp should be 4 bytes, got %d", len(jmpArm))
		}
	})

	// Test 4: Register allocation and extended registers R8..R15 with REX prefix
	t.Run("ExtendedRegistersREX", func(t *testing.T) {
		extRegs := []PhysicalRegister{RegR8, RegR9, RegR10, RegR11}
		for _, r := range extRegs {
			mov := amd64.EmitMov(r, RegRAX)
			// REX prefix should have B bit set for r >= 8: prefix byte > 0x40
			if len(mov) < 3 || (mov[0]&0x01) == 0 {
				t.Errorf("Expected REX prefix with B bit for register %v, got %x", r, mov)
			}
		}
	})

	// Test 5: Immediate Moves (positive, negative, large 64-bit)
	t.Run("ImmediateMoves", func(t *testing.T) {
		values := []int64{0, 42, -1, -7, 1000000, 0x123456789ABCDEF}
		for _, val := range values {
			m86 := amd64.EmitMovImm(RegRAX, val)
			if len(m86) == 0 {
				t.Errorf("AMD64 MovImm failed for %d", val)
			}
			mArm := arm64.EmitMovImm(RegX0, val)
			if len(mArm) == 0 || len(mArm)%4 != 0 {
				t.Errorf("ARM64 MovImm failed for %d", val)
			}
		}
	})
}
