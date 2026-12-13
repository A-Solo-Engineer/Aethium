package jit

import (
	"encoding/binary"
	"fmt"
)

// CodeGenerator translates IRFunction basic blocks into native machine code.
type CodeGenerator struct {
	Arch     Arch
	Alloc    *RegisterAllocation
	Bytecode []byte
}

// NewCodeGenerator creates a new native code generator for the target architecture.
func NewCodeGenerator(arch Arch, alloc *RegisterAllocation) *CodeGenerator {
	if arch == nil {
		arch = GetHostArch()
	}
	return &CodeGenerator{
		Arch:  arch,
		Alloc: alloc,
	}
}

// branchFixup records a jump or branch that needs its relative target offset patched.
type branchFixup struct {
	offsetPos int // Position in code where 32-bit relative offset begins
	insnEnd   int // Position immediately after the branch instruction
	targetBB  int // Destination basic block ID
}

// Generate compiles the IR function into executable machine code bytes with two-pass branch resolution.
func (cg *CodeGenerator) Generate(ir *IRFunction) ([]byte, error) {
	if ir == nil {
		return nil, fmt.Errorf("nil IR function")
	}

	var code []byte
	code = append(code, cg.Arch.EmitPrologue(cg.Alloc.TotalSpillSlots)...)

	blockOffsets := make(map[int]int)
	var fixups []branchFixup

	retReg := RegRAX
	statusReg := RegRBX
	if cg.Arch.Name() == "arm64" {
		retReg = RegX0
		statusReg = RegX1
	}

	for _, bb := range ir.Blocks {
		blockOffsets[bb.ID] = len(code)

		for _, inst := range bb.Instructions {
			dstReg := cg.Alloc.VirtualToPhysical[inst.Dst]
			src1Reg := cg.Alloc.VirtualToPhysical[inst.Src1]
			src2Reg := cg.Alloc.VirtualToPhysical[inst.Src2]

			switch inst.Op {
			case IROpConstInt:
				if dstReg != RegNone {
					code = append(code, cg.Arch.EmitMovImm(dstReg, inst.ImmInt)...)
				}

			case IROpLoadLocal:
				// Load local variable (passed in register or stack)
				if dstReg != RegNone && src1Reg != RegNone && dstReg != src1Reg {
					code = append(code, cg.Arch.EmitMov(dstReg, src1Reg)...)
				}

			case IROpStoreLocal:
				if dstReg != RegNone && src1Reg != RegNone && dstReg != src1Reg {
					code = append(code, cg.Arch.EmitMov(dstReg, src1Reg)...)
				}

			case IROpAdd:
				if dstReg != RegNone && src2Reg != RegNone {
					if dstReg != src1Reg && src1Reg != RegNone {
						code = append(code, cg.Arch.EmitMov(dstReg, src1Reg)...)
					}
					code = append(code, cg.Arch.EmitAdd(dstReg, src2Reg)...)
				}

			case IROpSub:
				if dstReg != RegNone && src2Reg != RegNone {
					if dstReg != src1Reg && src1Reg != RegNone {
						code = append(code, cg.Arch.EmitMov(dstReg, src1Reg)...)
					}
					code = append(code, cg.Arch.EmitSub(dstReg, src2Reg)...)
				}

			case IROpMul:
				if dstReg != RegNone && src2Reg != RegNone {
					if dstReg != src1Reg && src1Reg != RegNone {
						code = append(code, cg.Arch.EmitMov(dstReg, src1Reg)...)
					}
					code = append(code, cg.Arch.EmitMul(dstReg, src2Reg)...)
				}

			case IROpFloorDiv:
				if dstReg != RegNone && src2Reg != RegNone {
					if dstReg != src1Reg && src1Reg != RegNone {
						code = append(code, cg.Arch.EmitMov(dstReg, src1Reg)...)
					}
					code = append(code, cg.Arch.EmitFloorDiv(dstReg, src2Reg)...)
				}

			case IROpMod:
				if dstReg != RegNone && src2Reg != RegNone {
					if dstReg != src1Reg && src1Reg != RegNone {
						code = append(code, cg.Arch.EmitMov(dstReg, src1Reg)...)
					}
					code = append(code, cg.Arch.EmitMod(dstReg, src2Reg)...)
				}

			case IROpBitAnd:
				if dstReg != RegNone && src2Reg != RegNone {
					if dstReg != src1Reg && src1Reg != RegNone {
						code = append(code, cg.Arch.EmitMov(dstReg, src1Reg)...)
					}
					code = append(code, cg.Arch.EmitBitAnd(dstReg, src2Reg)...)
				}

			case IROpBitOr:
				if dstReg != RegNone && src2Reg != RegNone {
					if dstReg != src1Reg && src1Reg != RegNone {
						code = append(code, cg.Arch.EmitMov(dstReg, src1Reg)...)
					}
					code = append(code, cg.Arch.EmitBitOr(dstReg, src2Reg)...)
				}

			case IROpBitXor:
				if dstReg != RegNone && src2Reg != RegNone {
					if dstReg != src1Reg && src1Reg != RegNone {
						code = append(code, cg.Arch.EmitMov(dstReg, src1Reg)...)
					}
					code = append(code, cg.Arch.EmitBitXor(dstReg, src2Reg)...)
				}

			case IROpPow:
				// Fall back to interpreter for power operation
				return nil, fmt.Errorf("unsupported IR opcode for native machine code: %s", inst.Op)

			case IROpCmpEq, IROpCmpNe, IROpCmpLt, IROpCmpGt, IROpCmpLe, IROpCmpGe:
				if src1Reg != RegNone && src2Reg != RegNone {
					code = append(code, cg.Arch.EmitCmp(src1Reg, src2Reg)...)
				}

			case IROpJump:
				jmpStart := len(code)
				jmpBytes := cg.Arch.EmitJmp(0)
				code = append(code, jmpBytes...)
				fixups = append(fixups, branchFixup{
					offsetPos: jmpStart + (len(jmpBytes) - 4),
					insnEnd:   len(code),
					targetBB:  inst.Target,
				})

			case IROpBranchIf:
				branchStart := len(code)
				branchBytes := cg.Arch.EmitJcc(CondNe, 0) // Branch if condition true
				code = append(code, branchBytes...)
				fixups = append(fixups, branchFixup{
					offsetPos: branchStart + (len(branchBytes) - 4),
					insnEnd:   len(code),
					targetBB:  inst.Target,
				})

			case IROpReturn:
				if src1Reg != RegNone && src1Reg != retReg {
					code = append(code, cg.Arch.EmitMov(retReg, src1Reg)...)
				}
				// Set status register to 0 (Success)
				code = append(code, cg.Arch.EmitMovImm(statusReg, 0)...)
				code = append(code, cg.Arch.EmitEpilogue(cg.Alloc.TotalSpillSlots)...)

			default:
				// Nop
			}
		}
	}

	// If no explicit return emitted at the end, emit default epilogue with return value 0
	if len(code) == 0 || code[len(code)-1] != 0xC3 && cg.Arch.Name() == "amd64" {
		code = append(code, cg.Arch.EmitMovImm(statusReg, 0)...)
		code = append(code, cg.Arch.EmitEpilogue(cg.Alloc.TotalSpillSlots)...)
	}

	// Pass 2: Patch branch targets
	for _, f := range fixups {
		targetOffset, exists := blockOffsets[f.targetBB]
		if !exists {
			targetOffset = len(code) // Default to function exit
		}
		relOffset := int32(targetOffset - f.insnEnd)
		binary.LittleEndian.PutUint32(code[f.offsetPos:f.offsetPos+4], uint32(relOffset))
	}

	cg.Bytecode = code
	return code, nil
}
