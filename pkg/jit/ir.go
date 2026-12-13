package jit

import (
	"fmt"
	"strings"

	"aethium/pkg/bytecode"
)

// IROpcode represents the intermediate representation operation.
type IROpcode int

const (
	IROpNop IROpcode = iota
	IROpConstInt
	IROpConstFloat
	IROpConstBool
	IROpLoadLocal
	IROpStoreLocal
	IROpAdd
	IROpSub
	IROpMul
	IROpDiv
	IROpFloorDiv
	IROpMod
	IROpPow
	IROpBitAnd
	IROpBitOr
	IROpBitXor
	IROpBitNot
	IROpLShift
	IROpRShift
	IROpCmpEq
	IROpCmpNe
	IROpCmpLt
	IROpCmpGt
	IROpCmpLe
	IROpCmpGe
	IROpBranchIf
	IROpJump
	IROpReturn
	IROpGuardType
	IROpGuardOverflow
	IROpGuardDivZero
)

func (op IROpcode) String() string {
	switch op {
	case IROpNop:
		return "Nop"
	case IROpConstInt:
		return "ConstInt"
	case IROpConstFloat:
		return "ConstFloat"
	case IROpConstBool:
		return "ConstBool"
	case IROpLoadLocal:
		return "LoadLocal"
	case IROpStoreLocal:
		return "StoreLocal"
	case IROpAdd:
		return "Add"
	case IROpSub:
		return "Sub"
	case IROpMul:
		return "Mul"
	case IROpDiv:
		return "Div"
	case IROpFloorDiv:
		return "FloorDiv"
	case IROpMod:
		return "Mod"
	case IROpPow:
		return "Pow"
	case IROpBitAnd:
		return "BitAnd"
	case IROpBitOr:
		return "BitOr"
	case IROpBitXor:
		return "BitXor"
	case IROpBitNot:
		return "BitNot"
	case IROpLShift:
		return "LShift"
	case IROpRShift:
		return "RShift"
	case IROpCmpEq:
		return "CmpEq"
	case IROpCmpNe:
		return "CmpNe"
	case IROpCmpLt:
		return "CmpLt"
	case IROpCmpGt:
		return "CmpGt"
	case IROpCmpLe:
		return "CmpLe"
	case IROpCmpGe:
		return "CmpGe"
	case IROpBranchIf:
		return "BranchIf"
	case IROpJump:
		return "Jump"
	case IROpReturn:
		return "Return"
	case IROpGuardType:
		return "GuardType"
	case IROpGuardOverflow:
		return "GuardOverflow"
	case IROpGuardDivZero:
		return "GuardDivZero"
	default:
		return fmt.Sprintf("IROp(%d)", int(op))
	}
}

// IRInstruction represents a single IR instruction with operands and destinations.
type IRInstruction struct {
	Op       IROpcode
	Dst      int     // Destination virtual register or local index
	Src1     int     // Source register 1
	Src2     int     // Source register 2
	ImmInt   int64   // Immediate integer value
	ImmFloat float64 // Immediate float value
	ImmBool  bool    // Immediate bool value
	Target   int     // Target basic block ID for jumps/branches
	Comment  string  // Debug comment
}

// BasicBlock represents a linear sequence of IR instructions with a single entry and exit.
type BasicBlock struct {
	ID           int
	Instructions []IRInstruction
	Predecessors []*BasicBlock
	Successors   []*BasicBlock
}

// AddInstruction appends an instruction to the basic block.
func (bb *BasicBlock) AddInstruction(inst IRInstruction) {
	bb.Instructions = append(bb.Instructions, inst)
}

// IRFunction represents a function in intermediate representation format.
type IRFunction struct {
	Name       string
	NumParams  int
	NumLocals  int
	Blocks     []*BasicBlock
	EntryBlock *BasicBlock
	RegCount   int
}

// String returns a disassembly view of the IR function.
func (ir *IRFunction) String() string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("IRFunction %s (params: %d, locals: %d, regs: %d):\n",
		ir.Name, ir.NumParams, ir.NumLocals, ir.RegCount))
	for _, bb := range ir.Blocks {
		sb.WriteString(fmt.Sprintf("  Block %d:\n", bb.ID))
		for _, inst := range bb.Instructions {
			sb.WriteString(fmt.Sprintf("    %-16s dst=r%d src1=r%d src2=r%d immInt=%d target=B%d\n",
				inst.Op.String(), inst.Dst, inst.Src1, inst.Src2, inst.ImmInt, inst.Target))
		}
	}
	return sb.String()
}

// BuildIR compiles bytecode into intermediate representation basic blocks.
func BuildIR(fn *bytecode.CompiledFunction) (*IRFunction, error) {
	if fn == nil {
		return nil, fmt.Errorf("nil compiled function")
	}

	ir := &IRFunction{
		Name:      fn.Name,
		NumParams: fn.NumParameters,
		NumLocals: fn.NumLocals,
	}

	entryBB := &BasicBlock{ID: 0}
	ir.Blocks = append(ir.Blocks, entryBB)
	ir.EntryBlock = entryBB

	currentBB := entryBB
	ins := fn.Instructions
	constants := fn.Constants

	regCounter := fn.NumLocals + 1
	nextReg := func() int {
		r := regCounter
		regCounter++
		return r
	}

	// Simulated evaluation stack for IR generation
	evalStack := make([]int, 0, 32)
	push := func(r int) {
		evalStack = append(evalStack, r)
	}
	pop := func() int {
		if len(evalStack) == 0 {
			return 0
		}
		top := evalStack[len(evalStack)-1]
		evalStack = evalStack[:len(evalStack)-1]
		return top
	}

	if !VerifyBytecodeSafety(fn) {
		return nil, fmt.Errorf("bytecode safety verification failed for IR generation")
	}

	localsWidth := detectLocalsWidth(ins)

	for i := 0; i < len(ins); {
		op := bytecode.Opcode(ins[i])
		switch op {
		case bytecode.OpGetLocal:
			var idx int
			if localsWidth == 1 {
				if i+1 >= len(ins) {
					return nil, fmt.Errorf("truncated OpGetLocal")
				}
				idx = int(ins[i+1])
				i += 2
			} else {
				if i+2 >= len(ins) {
					return nil, fmt.Errorf("truncated OpGetLocal")
				}
				idx = int(ins[i+1])<<8 | int(ins[i+2])
				i += 3
			}
			r := nextReg()
			currentBB.AddInstruction(IRInstruction{
				Op:   IROpLoadLocal,
				Dst:  r,
				Src1: idx,
			})
			push(r)

		case bytecode.OpSetLocal:
			var idx int
			if localsWidth == 1 {
				if i+1 >= len(ins) {
					return nil, fmt.Errorf("truncated OpSetLocal")
				}
				idx = int(ins[i+1])
				i += 2
			} else {
				if i+2 >= len(ins) {
					return nil, fmt.Errorf("truncated OpSetLocal")
				}
				idx = int(ins[i+1])<<8 | int(ins[i+2])
				i += 3
			}
			src := pop()
			currentBB.AddInstruction(IRInstruction{
				Op:   IROpStoreLocal,
				Dst:  idx,
				Src1: src,
			})

		case bytecode.OpConstant:
			if i+2 >= len(ins) {
				break
			}
			cIdx := int(ins[i+1])<<8 | int(ins[i+2])
			i += 3
			r := nextReg()
			if cIdx < len(constants) {
				switch cv := constants[cIdx].(type) {
				case int:
					currentBB.AddInstruction(IRInstruction{Op: IROpConstInt, Dst: r, ImmInt: int64(cv)})
				case int64:
					currentBB.AddInstruction(IRInstruction{Op: IROpConstInt, Dst: r, ImmInt: cv})
				case float64:
					currentBB.AddInstruction(IRInstruction{Op: IROpConstFloat, Dst: r, ImmFloat: cv})
				case bool:
					currentBB.AddInstruction(IRInstruction{Op: IROpConstBool, Dst: r, ImmBool: cv})
				default:
					currentBB.AddInstruction(IRInstruction{Op: IROpConstInt, Dst: r, ImmInt: 0})
				}
			}
			push(r)

		case bytecode.OpTrue:
			i++
			r := nextReg()
			currentBB.AddInstruction(IRInstruction{Op: IROpConstBool, Dst: r, ImmBool: true})
			push(r)

		case bytecode.OpFalse:
			i++
			r := nextReg()
			currentBB.AddInstruction(IRInstruction{Op: IROpConstBool, Dst: r, ImmBool: false})
			push(r)

		case bytecode.OpAdd:
			i++
			r2, r1 := pop(), pop()
			dst := nextReg()
			currentBB.AddInstruction(IRInstruction{Op: IROpAdd, Dst: dst, Src1: r1, Src2: r2})
			push(dst)

		case bytecode.OpSub:
			i++
			r2, r1 := pop(), pop()
			dst := nextReg()
			currentBB.AddInstruction(IRInstruction{Op: IROpSub, Dst: dst, Src1: r1, Src2: r2})
			push(dst)

		case bytecode.OpMul:
			i++
			r2, r1 := pop(), pop()
			dst := nextReg()
			currentBB.AddInstruction(IRInstruction{Op: IROpMul, Dst: dst, Src1: r1, Src2: r2})
			push(dst)

		case bytecode.OpDiv:
			i++
			r2, r1 := pop(), pop()
			dst := nextReg()
			currentBB.AddInstruction(IRInstruction{Op: IROpGuardDivZero, Src1: r2})
			currentBB.AddInstruction(IRInstruction{Op: IROpDiv, Dst: dst, Src1: r1, Src2: r2})
			push(dst)

		case bytecode.OpFloorDiv:
			i++
			r2, r1 := pop(), pop()
			dst := nextReg()
			currentBB.AddInstruction(IRInstruction{Op: IROpGuardDivZero, Src1: r2})
			currentBB.AddInstruction(IRInstruction{Op: IROpFloorDiv, Dst: dst, Src1: r1, Src2: r2})
			push(dst)

		case bytecode.OpMod:
			i++
			r2, r1 := pop(), pop()
			dst := nextReg()
			currentBB.AddInstruction(IRInstruction{Op: IROpGuardDivZero, Src1: r2})
			currentBB.AddInstruction(IRInstruction{Op: IROpMod, Dst: dst, Src1: r1, Src2: r2})
			push(dst)

		case bytecode.OpPow:
			i++
			r2, r1 := pop(), pop()
			dst := nextReg()
			currentBB.AddInstruction(IRInstruction{Op: IROpPow, Dst: dst, Src1: r1, Src2: r2})
			push(dst)

		case bytecode.OpBitAnd:
			i++
			r2, r1 := pop(), pop()
			dst := nextReg()
			currentBB.AddInstruction(IRInstruction{Op: IROpBitAnd, Dst: dst, Src1: r1, Src2: r2})
			push(dst)

		case bytecode.OpBitOr:
			i++
			r2, r1 := pop(), pop()
			dst := nextReg()
			currentBB.AddInstruction(IRInstruction{Op: IROpBitOr, Dst: dst, Src1: r1, Src2: r2})
			push(dst)

		case bytecode.OpBitXor:
			i++
			r2, r1 := pop(), pop()
			dst := nextReg()
			currentBB.AddInstruction(IRInstruction{Op: IROpBitXor, Dst: dst, Src1: r1, Src2: r2})
			push(dst)

		case bytecode.OpEqual:
			i++
			r2, r1 := pop(), pop()
			dst := nextReg()
			currentBB.AddInstruction(IRInstruction{Op: IROpCmpEq, Dst: dst, Src1: r1, Src2: r2})
			push(dst)

		case bytecode.OpNotEqual:
			i++
			r2, r1 := pop(), pop()
			dst := nextReg()
			currentBB.AddInstruction(IRInstruction{Op: IROpCmpNe, Dst: dst, Src1: r1, Src2: r2})
			push(dst)

		case bytecode.OpLessThan:
			i++
			r2, r1 := pop(), pop()
			dst := nextReg()
			currentBB.AddInstruction(IRInstruction{Op: IROpCmpLt, Dst: dst, Src1: r1, Src2: r2})
			push(dst)

		case bytecode.OpGreaterThan:
			i++
			r2, r1 := pop(), pop()
			dst := nextReg()
			currentBB.AddInstruction(IRInstruction{Op: IROpCmpGt, Dst: dst, Src1: r1, Src2: r2})
			push(dst)

		case bytecode.OpLessEqual:
			i++
			r2, r1 := pop(), pop()
			dst := nextReg()
			currentBB.AddInstruction(IRInstruction{Op: IROpCmpLe, Dst: dst, Src1: r1, Src2: r2})
			push(dst)

		case bytecode.OpGreaterEqual:
			i++
			r2, r1 := pop(), pop()
			dst := nextReg()
			currentBB.AddInstruction(IRInstruction{Op: IROpCmpGe, Dst: dst, Src1: r1, Src2: r2})
			push(dst)

		case bytecode.OpReturnValue:
			i++
			retVal := pop()
			currentBB.AddInstruction(IRInstruction{Op: IROpReturn, Src1: retVal})

		case bytecode.OpReturnNone:
			i++
			currentBB.AddInstruction(IRInstruction{Op: IROpReturn, Src1: 0})

		default:
			return nil, fmt.Errorf("unsupported opcode for IR generation: %v", ins[i])
		}
	}

	ir.RegCount = regCounter
	return ir, nil
}
