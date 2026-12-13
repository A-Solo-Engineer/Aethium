package jit

import (
	"encoding/binary"
	"runtime"
)

// CondCode represents condition codes for comparisons and conditional branching.
type CondCode int

const (
	CondEq       CondCode = iota // Equal (ZF=1)
	CondNe                       // Not Equal (ZF=0)
	CondLt                       // Less Than (signed)
	CondLe                       // Less or Equal (signed)
	CondGt                       // Greater Than (signed)
	CondGe                       // Greater or Equal (signed)
	CondOverflow                 // Overflow (OF=1)
)

// Arch represents a target CPU architecture interface.
type Arch interface {
	Name() string
	PointerSize() int
	AvailableRegisters() []PhysicalRegister
	EmitPrologue(stackSlots int) []byte
	EmitEpilogue(stackSlots int) []byte
	EmitMov(dst, src PhysicalRegister) []byte
	EmitMovImm(reg PhysicalRegister, val int64) []byte
	EmitAdd(dst, src PhysicalRegister) []byte
	EmitSub(dst, src PhysicalRegister) []byte
	EmitMul(dst, src PhysicalRegister) []byte
	EmitFloorDiv(dst, src PhysicalRegister) []byte
	EmitMod(dst, src PhysicalRegister) []byte
	EmitBitAnd(dst, src PhysicalRegister) []byte
	EmitBitOr(dst, src PhysicalRegister) []byte
	EmitBitXor(dst, src PhysicalRegister) []byte
	EmitCmp(reg1, reg2 PhysicalRegister) []byte
	EmitJmp(offset int32) []byte
	EmitJcc(cond CondCode, offset int32) []byte
	EmitCall(offset int32) []byte
	EmitRet() []byte
}

// GetHostArch returns the architecture implementation matching runtime.GOARCH.
func GetHostArch() Arch {
	switch runtime.GOARCH {
	case "amd64":
		return &AMD64Arch{}
	case "arm64":
		return &ARM64Arch{}
	default:
		return &AMD64Arch{} // Default fallback
	}
}

// AMD64RegCode returns the hardware register encoding (0..15) for x86-64.
func AMD64RegCode(r PhysicalRegister) int {
	switch r {
	case RegRAX:
		return 0
	case RegRCX:
		return 1
	case RegRDX:
		return 2
	case RegRBX:
		return 3
	case RegRSI:
		return 6
	case RegRDI:
		return 7
	case RegR8:
		return 8
	case RegR9:
		return 9
	case RegR10:
		return 10
	case RegR11:
		return 11
	case RegR12:
		return 12
	case RegR13:
		return 13
	case RegR14:
		return 14
	case RegR15:
		return 15
	default:
		return 0
	}
}

// amd64Rex constructs the 64-bit REX prefix byte: 0100 W R X B.
func amd64Rex(w bool, r, x, b int) byte {
	var prefix byte = 0x40
	if w {
		prefix |= 0x08
	}
	if r >= 8 {
		prefix |= 0x04
	}
	if x >= 8 {
		prefix |= 0x02
	}
	if b >= 8 {
		prefix |= 0x01
	}
	return prefix
}

// amd64ModRM constructs the ModR/M byte: (mod << 6) | (reg << 3) | rm.
func amd64ModRM(mod byte, reg, rm int) byte {
	return (mod << 6) | byte((reg&7)<<3) | byte(rm&7)
}

// AMD64Arch implements the Arch interface for x86-64 / AMD64.
type AMD64Arch struct{}

func (a *AMD64Arch) Name() string     { return "amd64" }
func (a *AMD64Arch) PointerSize() int { return 8 }

func (a *AMD64Arch) AvailableRegisters() []PhysicalRegister {
	return []PhysicalRegister{
		RegRAX, RegRBX, RegRCX, RegRDI, RegRSI, RegRDX,
		RegR8, RegR9, RegR10, RegR11,
	}
}

// EmitPrologue emits: push rbp; mov rbp, rsp; sub rsp, stackSlots*8
func (a *AMD64Arch) EmitPrologue(stackSlots int) []byte {
	bytes := []byte{
		0x55,             // push rbp
		0x48, 0x89, 0xE5, // mov rbp, rsp
	}
	if stackSlots > 0 {
		allocBytes := byte(stackSlots * 8)
		bytes = append(bytes, 0x48, 0x83, 0xEC, allocBytes) // sub rsp, imm8
	}
	return bytes
}

// EmitEpilogue emits: mov rsp, rbp; pop rbp; ret
func (a *AMD64Arch) EmitEpilogue(stackSlots int) []byte {
	return []byte{
		0x48, 0x89, 0xEC, // mov rsp, rbp
		0x5D, // pop rbp
		0xC3, // ret
	}
}

// EmitMov emits: mov dst, src (64-bit)
func (a *AMD64Arch) EmitMov(dst, src PhysicalRegister) []byte {
	d := AMD64RegCode(dst)
	s := AMD64RegCode(src)
	if d == s {
		return nil
	}
	return []byte{
		amd64Rex(true, s, 0, d),
		0x89,
		amd64ModRM(3, s, d),
	}
}

// EmitMovImm emits: mov reg, imm64
func (a *AMD64Arch) EmitMovImm(reg PhysicalRegister, val int64) []byte {
	r := AMD64RegCode(reg)
	b := []byte{
		amd64Rex(true, 0, 0, r),
		0xB8 + byte(r&7),
	}
	var immBytes [8]byte
	binary.LittleEndian.PutUint64(immBytes[:], uint64(val))
	return append(b, immBytes[:]...)
}

// EmitAdd emits: add dst, src
func (a *AMD64Arch) EmitAdd(dst, src PhysicalRegister) []byte {
	d := AMD64RegCode(dst)
	s := AMD64RegCode(src)
	return []byte{
		amd64Rex(true, s, 0, d),
		0x01,
		amd64ModRM(3, s, d),
	}
}

// EmitSub emits: sub dst, src
func (a *AMD64Arch) EmitSub(dst, src PhysicalRegister) []byte {
	d := AMD64RegCode(dst)
	s := AMD64RegCode(src)
	return []byte{
		amd64Rex(true, s, 0, d),
		0x29,
		amd64ModRM(3, s, d),
	}
}

// EmitMul emits: imul dst, src
func (a *AMD64Arch) EmitMul(dst, src PhysicalRegister) []byte {
	d := AMD64RegCode(dst)
	s := AMD64RegCode(src)
	return []byte{
		amd64Rex(true, d, 0, s),
		0x0F, 0xAF,
		amd64ModRM(3, d, s),
	}
}

// EmitFloorDiv emits floor division matching Python semantics for negative operands.
func (a *AMD64Arch) EmitFloorDiv(dst, src PhysicalRegister) []byte {
	d := AMD64RegCode(dst)
	s := AMD64RegCode(src)
	var code []byte
	// If dst is not RAX, mov rax, dst
	if d != 0 {
		code = append(code, a.EmitMov(RegRAX, dst)...)
	}
	// Sign check: save (dividend ^ divisor) sign in R11
	code = append(code, 0x49, 0x89, 0xC3)                                     // mov r11, rax
	code = append(code, amd64Rex(true, 11, 0, s), 0x33, amd64ModRM(3, 11, s)) // xor r11, src
	// cqo (sign-extend RAX into RDX:RAX)
	code = append(code, 0x48, 0x99)
	// idiv src
	code = append(code, amd64Rex(true, 0, 0, s), 0xF7, amd64ModRM(3, 7, s))
	// If remainder (RDX) != 0 and signs differed (r11 < 0), dec rax
	code = append(code, 0x48, 0x85, 0xD2) // test rdx, rdx (3 bytes)
	code = append(code, 0x74, 0x08)       // jz +8 (skip test r11, jns, dec rax to done)
	code = append(code, 0x4D, 0x85, 0xDB) // test r11, r11 (3 bytes)
	code = append(code, 0x79, 0x03)       // jns +3 (skip dec rax to done)
	code = append(code, 0x48, 0xFF, 0xC8) // dec rax (3 bytes)
	// If result needed back in dst
	if d != 0 {
		code = append(code, a.EmitMov(dst, RegRAX)...)
	}
	return code
}

// EmitMod emits modulo matching Python semantics.
func (a *AMD64Arch) EmitMod(dst, src PhysicalRegister) []byte {
	d := AMD64RegCode(dst)
	s := AMD64RegCode(src)
	var code []byte
	if d != 0 {
		code = append(code, a.EmitMov(RegRAX, dst)...)
	}
	// cqo
	code = append(code, 0x48, 0x99)
	// idiv src
	code = append(code, amd64Rex(true, 0, 0, s), 0xF7, amd64ModRM(3, 7, s))
	// Remainder in RDX. If remainder != 0 and (remainder ^ src) < 0, add rdx, src
	code = append(code, 0x48, 0x85, 0xD2)                                     // test rdx, rdx (3 bytes)
	code = append(code, 0x74, 0x0B)                                           // jz +11 (skip to done)
	code = append(code, 0x49, 0x89, 0xD3)                                     // mov r11, rdx (3 bytes)
	code = append(code, amd64Rex(true, 11, 0, s), 0x33, amd64ModRM(3, 11, s)) // xor r11, src (3 bytes)
	code = append(code, 0x79, 0x03)                                           // jns +3 (skip add to done)
	code = append(code, amd64Rex(true, s, 0, 2), 0x01, amd64ModRM(3, s, 2))   // add rdx, src (3 bytes)
	// Move result from RDX into dst
	code = append(code, a.EmitMov(dst, RegRDX)...)
	return code
}

// EmitBitAnd emits: and dst, src
func (a *AMD64Arch) EmitBitAnd(dst, src PhysicalRegister) []byte {
	d := AMD64RegCode(dst)
	s := AMD64RegCode(src)
	return []byte{
		amd64Rex(true, s, 0, d),
		0x21,
		amd64ModRM(3, s, d),
	}
}

// EmitBitOr emits: or dst, src
func (a *AMD64Arch) EmitBitOr(dst, src PhysicalRegister) []byte {
	d := AMD64RegCode(dst)
	s := AMD64RegCode(src)
	return []byte{
		amd64Rex(true, s, 0, d),
		0x09,
		amd64ModRM(3, s, d),
	}
}

// EmitBitXor emits: xor dst, src
func (a *AMD64Arch) EmitBitXor(dst, src PhysicalRegister) []byte {
	d := AMD64RegCode(dst)
	s := AMD64RegCode(src)
	return []byte{
		amd64Rex(true, s, 0, d),
		0x31,
		amd64ModRM(3, s, d),
	}
}

// EmitCmp emits: cmp reg1, reg2
func (a *AMD64Arch) EmitCmp(reg1, reg2 PhysicalRegister) []byte {
	r1 := AMD64RegCode(reg1)
	r2 := AMD64RegCode(reg2)
	return []byte{
		amd64Rex(true, r2, 0, r1),
		0x39,
		amd64ModRM(3, r2, r1),
	}
}

// EmitJmp emits: jmp rel32
func (a *AMD64Arch) EmitJmp(offset int32) []byte {
	b := []byte{0xE9, 0, 0, 0, 0}
	binary.LittleEndian.PutUint32(b[1:], uint32(offset))
	return b
}

// EmitJcc emits conditional jump: jcc rel32
func (a *AMD64Arch) EmitJcc(cond CondCode, offset int32) []byte {
	var op byte
	switch cond {
	case CondEq:
		op = 0x84 // JZ/JE
	case CondNe:
		op = 0x85 // JNZ/JNE
	case CondLt:
		op = 0x8C // JL
	case CondGe:
		op = 0x8D // JGE
	case CondLe:
		op = 0x8E // JLE
	case CondGt:
		op = 0x8F // JG
	case CondOverflow:
		op = 0x80 // JO
	default:
		op = 0x84
	}
	b := []byte{0x0F, op, 0, 0, 0, 0}
	binary.LittleEndian.PutUint32(b[2:], uint32(offset))
	return b
}

// EmitCall emits: call rel32
func (a *AMD64Arch) EmitCall(offset int32) []byte {
	b := []byte{0xE8, 0, 0, 0, 0}
	binary.LittleEndian.PutUint32(b[1:], uint32(offset))
	return b
}

// EmitRet emits: ret (0xC3)
func (a *AMD64Arch) EmitRet() []byte {
	return []byte{0xC3}
}

// --- ARM64 Architecture Implementation ---

// ARM64RegCode returns the register index (0..31) for ARM64.
func ARM64RegCode(r PhysicalRegister) int {
	if r >= RegX0 && r <= RegX15 {
		return int(r - RegX0)
	}
	return 0
}

func arm64Insn(w uint32) []byte {
	b := make([]byte, 4)
	binary.LittleEndian.PutUint32(b, w)
	return b
}

// ARM64Arch implements the Arch interface for AArch64 / ARM64.
type ARM64Arch struct{}

func (a *ARM64Arch) Name() string     { return "arm64" }
func (a *ARM64Arch) PointerSize() int { return 8 }

func (a *ARM64Arch) AvailableRegisters() []PhysicalRegister {
	return []PhysicalRegister{
		RegX0, RegX1, RegX2, RegX3, RegX4, RegX5, RegX6, RegX7,
		RegX8, RegX9, RegX10, RegX11, RegX12, RegX13, RegX14, RegX15,
	}
}

// EmitPrologue emits: stp x29, x30, [sp, -16]!; mov x29, sp
func (a *ARM64Arch) EmitPrologue(stackSlots int) []byte {
	var code []byte
	// stp x29, x30, [sp, -16]!
	code = append(code, arm64Insn(0xA9BF7BFD)...)
	// mov x29, sp (add x29, sp, #0)
	code = append(code, arm64Insn(0x910003FD)...)
	if stackSlots > 0 {
		imm12 := uint32(stackSlots * 8)
		// sub sp, sp, #imm12: 0xD1000000 | (imm12 << 10) | (31 << 5) | 31
		code = append(code, arm64Insn(0xD10003FF|(imm12<<10))...)
	}
	return code
}

// EmitEpilogue emits: ldp x29, x30, [sp], 16; ret
func (a *ARM64Arch) EmitEpilogue(stackSlots int) []byte {
	var code []byte
	if stackSlots > 0 {
		imm12 := uint32(stackSlots * 8)
		// add sp, sp, #imm12
		code = append(code, arm64Insn(0x910003FF|(imm12<<10))...)
	}
	// ldp x29, x30, [sp], 16
	code = append(code, arm64Insn(0xA8C17BFD)...)
	// ret
	code = append(code, arm64Insn(0xD65F03C0)...)
	return code
}

// EmitMov emits: mov dst, src (orr dst, xzr, src)
func (a *ARM64Arch) EmitMov(dst, src PhysicalRegister) []byte {
	d := uint32(ARM64RegCode(dst))
	s := uint32(ARM64RegCode(src))
	if d == s {
		return nil
	}
	// ORR Xd, XZR (31), Xm: 0xAA0003E0 | (s << 16) | d
	return arm64Insn(0xAA0003E0 | (s << 16) | d)
}

// EmitMovImm emits 64-bit immediate load using MOVZ and MOVK.
func (a *ARM64Arch) EmitMovImm(reg PhysicalRegister, val int64) []byte {
	rd := uint32(ARM64RegCode(reg))
	uval := uint64(val)
	var code []byte

	// Chunk 0 (bits 0..15): movz rd, #chunk, lsl 0
	c0 := uint32(uval & 0xFFFF)
	code = append(code, arm64Insn(0xD2800000|(c0<<5)|rd)...)

	// Chunk 1 (bits 16..31)
	if c1 := uint32((uval >> 16) & 0xFFFF); c1 != 0 {
		code = append(code, arm64Insn(0xF2A00000|(c1<<5)|rd)...)
	}
	// Chunk 2 (bits 32..47)
	if c2 := uint32((uval >> 32) & 0xFFFF); c2 != 0 {
		code = append(code, arm64Insn(0xF2C00000|(c2<<5)|rd)...)
	}
	// Chunk 3 (bits 48..63)
	if c3 := uint32((uval >> 48) & 0xFFFF); c3 != 0 {
		code = append(code, arm64Insn(0xF2E00000|(c3<<5)|rd)...)
	}
	return code
}

// EmitAdd emits: add dst, dst, src (64-bit)
func (a *ARM64Arch) EmitAdd(dst, src PhysicalRegister) []byte {
	rd := uint32(ARM64RegCode(dst))
	rm := uint32(ARM64RegCode(src))
	// ADD Xd, Xn (dst), Xm: 0x8B000000 | (rm << 16) | (rd << 5) | rd
	return arm64Insn(0x8B000000 | (rm << 16) | (rd << 5) | rd)
}

// EmitSub emits: sub dst, dst, src (64-bit)
func (a *ARM64Arch) EmitSub(dst, src PhysicalRegister) []byte {
	rd := uint32(ARM64RegCode(dst))
	rm := uint32(ARM64RegCode(src))
	// SUB Xd, Xn, Xm: 0xCB000000 | (rm << 16) | (rd << 5) | rd
	return arm64Insn(0xCB000000 | (rm << 16) | (rd << 5) | rd)
}

// EmitMul emits: mul dst, dst, src (64-bit)
func (a *ARM64Arch) EmitMul(dst, src PhysicalRegister) []byte {
	rd := uint32(ARM64RegCode(dst))
	rm := uint32(ARM64RegCode(src))
	// MUL Xd, Xn, Xm (MADD Xd, Xn, Xm, XZR): 0x9B007C00 | (rm << 16) | (rd << 5) | rd
	return arm64Insn(0x9B007C00 | (rm << 16) | (rd << 5) | rd)
}

// EmitFloorDiv emits: sdiv dst, dst, src with Python floor division semantics.
// When remainder != 0 and signs differ, decrement quotient by 1.
func (a *ARM64Arch) EmitFloorDiv(dst, src PhysicalRegister) []byte {
	rd := uint32(ARM64RegCode(dst))
	rm := uint32(ARM64RegCode(src))
	tempReg := uint32(15) // X15
	var code []byte
	// SDIV X15, Xd, Xm
	code = append(code, arm64Insn(0x9AC00C00|(rm<<16)|(rd<<5)|tempReg)...)
	// MSUB X14, X15, Xm, Xd (rem = Xd - X15*Xm)
	code = append(code, arm64Insn(0x9B008000|(rm<<16)|(rd<<10)|(tempReg<<5)|14)...)
	// CMP X14, XZR (SUBS XZR, X14, XZR): 0xEB1F01DF
	code = append(code, arm64Insn(0xEB1F01DF)...)
	// B.EQ +16 (skip 4 instructions): 0x54000080
	code = append(code, arm64Insn(0x54000080)...)
	// EOR X13, Xd, Xm: 0xCA000000 | (rm << 16) | (rd << 5) | 13
	code = append(code, arm64Insn(0xCA000000|(rm<<16)|(rd<<5)|13)...)
	// CMP X13, XZR (SUBS XZR, X13, XZR): 0xEB1F01BF
	code = append(code, arm64Insn(0xEB1F01BF)...)
	// B.GE +8 (skip 2 instructions): 0x5400004A
	code = append(code, arm64Insn(0x5400004A)...)
	// SUB X15, X15, #1: 0xD10005EF
	code = append(code, arm64Insn(0xD10005EF)...)
	// ORR Xd, XZR, X15 (mov dst, X15): 0xAA0F03E0 | rd
	code = append(code, arm64Insn(0xAA0F03E0|rd)...)
	return code
}

// EmitMod emits: remainder with Python modulo semantics (rem = dst - (dst // src) * src).
// When remainder != 0 and signs differ, add divisor (src) to remainder.
func (a *ARM64Arch) EmitMod(dst, src PhysicalRegister) []byte {
	rd := uint32(ARM64RegCode(dst))
	rm := uint32(ARM64RegCode(src))
	tempReg := uint32(15) // X15
	var code []byte
	// SDIV X15, Xd, Xm
	code = append(code, arm64Insn(0x9AC00C00|(rm<<16)|(rd<<5)|tempReg)...)
	// MSUB X14, X15, Xm, Xd (rem in X14 = Xd - X15*Xm)
	code = append(code, arm64Insn(0x9B008000|(rm<<16)|(rd<<10)|(tempReg<<5)|14)...)
	// CMP X14, XZR (SUBS XZR, X14, XZR): 0xEB1F01DF
	code = append(code, arm64Insn(0xEB1F01DF)...)
	// B.EQ +16 (skip 4 instructions): 0x54000080
	code = append(code, arm64Insn(0x54000080)...)
	// EOR X13, Xd, Xm: 0xCA000000 | (rm << 16) | (rd << 5) | 13
	code = append(code, arm64Insn(0xCA000000|(rm<<16)|(rd<<5)|13)...)
	// CMP X13, XZR (SUBS XZR, X13, XZR): 0xEB1F01BF
	code = append(code, arm64Insn(0xEB1F01BF)...)
	// B.GE +8 (skip 2 instructions): 0x5400004A
	code = append(code, arm64Insn(0x5400004A)...)
	// ADD X14, X14, Xm (add divisor to remainder): 0x8B0001CE | (rm << 16)
	code = append(code, arm64Insn(0x8B0001CE|(rm<<16))...)
	// ORR Xd, XZR, X14 (mov dst, X14): 0xAA0E03E0 | rd
	code = append(code, arm64Insn(0xAA0E03E0|rd)...)
	return code
}

// EmitBitAnd emits: and dst, dst, src
func (a *ARM64Arch) EmitBitAnd(dst, src PhysicalRegister) []byte {
	rd := uint32(ARM64RegCode(dst))
	rm := uint32(ARM64RegCode(src))
	// AND Xd, Xn, Xm: 0x8A000000 | (rm << 16) | (rd << 5) | rd
	return arm64Insn(0x8A000000 | (rm << 16) | (rd << 5) | rd)
}

// EmitBitOr emits: orr dst, dst, src
func (a *ARM64Arch) EmitBitOr(dst, src PhysicalRegister) []byte {
	rd := uint32(ARM64RegCode(dst))
	rm := uint32(ARM64RegCode(src))
	// ORR Xd, Xn, Xm: 0xAA000000 | (rm << 16) | (rd << 5) | rd
	return arm64Insn(0xAA000000 | (rm << 16) | (rd << 5) | rd)
}

// EmitBitXor emits: eor dst, dst, src
func (a *ARM64Arch) EmitBitXor(dst, src PhysicalRegister) []byte {
	rd := uint32(ARM64RegCode(dst))
	rm := uint32(ARM64RegCode(src))
	// EOR Xd, Xn, Xm: 0xCA000000 | (rm << 16) | (rd << 5) | rd
	return arm64Insn(0xCA000000 | (rm << 16) | (rd << 5) | rd)
}

// EmitCmp emits: subs xzr, reg1, reg2
func (a *ARM64Arch) EmitCmp(reg1, reg2 PhysicalRegister) []byte {
	rn := uint32(ARM64RegCode(reg1))
	rm := uint32(ARM64RegCode(reg2))
	// SUBS XZR (31), Xn, Xm: 0xEB00001F | (rm << 16) | (rn << 5)
	return arm64Insn(0xEB00001F | (rm << 16) | (rn << 5))
}

// EmitJmp emits: b rel26
func (a *ARM64Arch) EmitJmp(offset int32) []byte {
	imm26 := uint32(offset/4) & 0x03FFFFFF
	// B: 0x14000000 | imm26
	return arm64Insn(0x14000000 | imm26)
}

// EmitJcc emits conditional branch: b.cond rel19
func (a *ARM64Arch) EmitJcc(cond CondCode, offset int32) []byte {
	var c uint32
	switch cond {
	case CondEq:
		c = 0 // EQ
	case CondNe:
		c = 1 // NE
	case CondGe:
		c = 10 // GE
	case CondLt:
		c = 11 // LT
	case CondGt:
		c = 12 // GT
	case CondLe:
		c = 13 // LE
	case CondOverflow:
		c = 6 // VS (overflow)
	default:
		c = 0
	}
	imm19 := uint32(offset/4) & 0x7FFFF
	// B.cond: 0x54000000 | (imm19 << 5) | c
	return arm64Insn(0x54000000 | (imm19 << 5) | c)
}

// EmitCall emits: bl rel26
func (a *ARM64Arch) EmitCall(offset int32) []byte {
	imm26 := uint32(offset/4) & 0x03FFFFFF
	// BL: 0x94000000 | imm26
	return arm64Insn(0x94000000 | imm26)
}

// EmitRet emits: ret (0xD65F03C0)
func (a *ARM64Arch) EmitRet() []byte {
	return arm64Insn(0xD65F03C0)
}
