package compiler

import (
	"fmt"
	"strings"

	"aethium/pkg/ast"
	"aethium/pkg/bytecode"
)

type EmittedInstruction struct {
	Opcode   bytecode.Opcode
	Position int
}

type CompilationScope struct {
	instructions        bytecode.Instructions
	lastInstruction     EmittedInstruction
	previousInstruction EmittedInstruction
	breakJumps          []int
	continueJumps       []int
	lineTable           map[int]int
}

type Compiler struct {
	constants         []interface{}
	names             []string
	nameIndex         map[string]int
	symbolTable       *SymbolTable
	scopes            []CompilationScope
	scopeIndex        int
	filename          string
	OptimizationLevel int
	// KeepLineInfo disables peephole optimization and preserves the line table
	// so a debugger can map instruction offsets back to source lines.
	KeepLineInfo bool
	// currentLine is the source line of the statement being compiled. It is
	// recorded into the function's LineTable on every emit so the debugger can
	// map an instruction offset back to a source line.
	currentLine int
}

type compLoopInfo struct {
	loopStart     int
	forIterPos    int
	jumpCondFalse int
}

func (c *Compiler) compileComprehensionClauses(clauses []ast.ComprehensionClause, emitInner func() error) error {
	loops := make([]compLoopInfo, len(clauses))

	for i, cl := range clauses {
		if err := c.Compile(cl.Iterable); err != nil {
			return err
		}
		c.emit(bytecode.OpGetIter)
		loops[i].loopStart = len(c.currentInstructions())
		loops[i].forIterPos = c.emit(bytecode.OpForIter, 9999)

		c.compileAssignTarget(cl.Target)

		loops[i].jumpCondFalse = -1
		if cl.Condition != nil {
			if err := c.Compile(cl.Condition); err != nil {
				return err
			}
			loops[i].jumpCondFalse = c.emit(bytecode.OpJumpIfFalse, 9999)
		}
	}

	if err := emitInner(); err != nil {
		return err
	}

	for i := len(clauses) - 1; i >= 0; i-- {
		if loops[i].jumpCondFalse >= 0 {
			c.changeOperand(loops[i].jumpCondFalse, len(c.currentInstructions()))
		}
		c.emit(bytecode.OpJump, loops[i].loopStart)
		c.changeOperand(loops[i].forIterPos, len(c.currentInstructions()))
	}
	return nil
}

func NewCompiler() *Compiler {
	return NewCompilerWithFilename("<module>")
}

func NewCompilerWithFilename(filename string) *Compiler {
	mainScope := CompilationScope{
		instructions:        bytecode.Instructions{},
		lastInstruction:     EmittedInstruction{},
		previousInstruction: EmittedInstruction{},
	}

	symbolTable := NewSymbolTable()
	for i, v := range BuiltinNames {
		symbolTable.DefineBuiltin(i, v)
	}

	return &Compiler{
		constants:   []interface{}{},
		names:       []string{},
		nameIndex:   make(map[string]int),
		symbolTable: symbolTable,
		scopes:      []CompilationScope{mainScope},
		scopeIndex:  0,
		filename:    filename,
	}
}

var BuiltinNames = []string{
	"print", "len", "range", "type", "str", "int", "float", "bool",
	"list", "dict", "set", "tuple", "sum", "min", "max", "abs",
	"round", "map", "filter", "zip", "enumerate", "sorted", "reversed",
	"any", "all", "isinstance", "issubclass", "repr", "ord", "chr", "hex", "bin",
	"oct", "pow", "id", "hash", "input", "exit", "open", "chan", "spawn", "time", "sleep",
	"super", "next", "complex", "bytes", "bytearray", "frozenset", "memoryview",
	"help", "breakpoint", "classmethod", "staticmethod", "property",
}

func (c *Compiler) currentInstructions() bytecode.Instructions {
	return c.scopes[c.scopeIndex].instructions
}

func (c *Compiler) addConstant(obj interface{}) int {
	c.constants = append(c.constants, obj)
	return len(c.constants) - 1
}

func (c *Compiler) addName(name string) int {
	if idx, ok := c.nameIndex[name]; ok {
		return idx
	}
	c.names = append(c.names, name)
	idx := len(c.names) - 1
	c.nameIndex[name] = idx
	return idx
}

func (c *Compiler) emit(op bytecode.Opcode, operands ...int) int {
	ins := bytecode.Make(op, operands...)
	pos := c.addInstruction(ins)

	if c.currentLine > 0 {
		scope := &c.scopes[c.scopeIndex]
		if scope.lineTable == nil {
			scope.lineTable = make(map[int]int)
		}
		scope.lineTable[pos] = c.currentLine
	}

	c.setLastInstruction(op, pos)
	return pos
}

// SetLine records the source line of the statement about to be compiled.
func (c *Compiler) SetLine(line int) {
	if line > 0 {
		c.currentLine = line
	}
}

func (c *Compiler) addInstruction(ins []byte) int {
	posNewInstruction := len(c.currentInstructions())
	c.scopes[c.scopeIndex].instructions = append(c.currentInstructions(), ins...)
	return posNewInstruction
}

func (c *Compiler) setLastInstruction(op bytecode.Opcode, pos int) {
	previous := c.scopes[c.scopeIndex].lastInstruction
	last := EmittedInstruction{Opcode: op, Position: pos}

	c.scopes[c.scopeIndex].previousInstruction = previous
	c.scopes[c.scopeIndex].lastInstruction = last
}

func (c *Compiler) changeOperand(opPos int, operand int) {
	op := bytecode.Opcode(c.currentInstructions()[opPos])
	newInstruction := bytecode.Make(op, operand)
	c.replaceInstruction(opPos, newInstruction)
}

func (c *Compiler) replaceInstruction(pos int, newInstruction []byte) {
	ins := c.currentInstructions()
	for i := 0; i < len(newInstruction); i++ {
		ins[pos+i] = newInstruction[i]
	}
}

func (c *Compiler) enterScope() {
	scope := CompilationScope{
		instructions:        bytecode.Instructions{},
		lastInstruction:     EmittedInstruction{},
		previousInstruction: EmittedInstruction{},
	}
	c.scopes = append(c.scopes, scope)
	c.scopeIndex++
	c.symbolTable = NewEnclosedSymbolTable(c.symbolTable)
}

func (c *Compiler) leaveScope() bytecode.Instructions {
	instructions := c.currentInstructions()
	c.scopes = c.scopes[:len(c.scopes)-1]
	c.scopeIndex--
	c.symbolTable = c.symbolTable.Outer
	return instructions
}

type Bytecode struct {
	Instructions bytecode.Instructions
	Constants    []interface{}
	Names        []string
	// LineTable maps a top-level instruction offset to its source line. It is
	// only populated when KeepLineInfo is set, because peephole optimization
	// rewrites offsets.
	LineTable map[int]int
}

func (c *Compiler) Bytecode() *Bytecode {
	ins := c.currentInstructions()
	if c.KeepLineInfo {
		// Optimization rewrites instruction offsets, which would invalidate the
		// line table the debugger relies on. Debug builds keep the raw stream.
		return &Bytecode{
			Instructions: ins,
			Constants:    c.constants,
			Names:        c.names,
			LineTable:    c.scopes[0].lineTable,
		}
	}
	return &Bytecode{
		Instructions: OptimizeBytecode(ins),
		Constants:    c.constants,
		Names:        c.names,
	}
}

func (c *Compiler) SetOptimizationLevel(level int) {
	c.OptimizationLevel = level
}

func (c *Compiler) Compile(node ast.Node) error {
	// Record the source line of every statement so the emitted instructions can
	// be mapped back to source for the debugger.
	switch n := node.(type) {
	case *ast.ExpressionStatement:
		c.SetLine(n.PosInfo.Line)
	case *ast.AssignStatement:
		c.SetLine(n.PosInfo.Line)
	case *ast.AnnAssignStatement:
		c.SetLine(n.PosInfo.Line)
	case *ast.ReturnStatement:
		c.SetLine(n.PosInfo.Line)
	case *ast.IfStatement:
		c.SetLine(n.PosInfo.Line)
	case *ast.WhileStatement:
		c.SetLine(n.PosInfo.Line)
	case *ast.ForInStatement:
		c.SetLine(n.PosInfo.Line)
	case *ast.ImportStatement:
		c.SetLine(n.PosInfo.Line)
	}

	switch node := node.(type) {
	case *ast.Program:
		if c.OptimizationLevel > 0 {
			node = OptimizeProgram(node, c.OptimizationLevel)
		}
		for _, s := range node.Statements {
			err := c.Compile(s)
			if err != nil {
				return err
			}
		}

	case *ast.BlockStatement:
		for _, s := range node.Statements {
			err := c.Compile(s)
			if err != nil {
				return err
			}
			if isTerminatingStatement(s) {
				// Dead code elimination: eliminate subsequent unreachable statements in this block
				break
			}
		}

	case *ast.ExpressionStatement:
		err := c.Compile(node.Expression)
		if err != nil {
			return err
		}
		c.emit(bytecode.OpPop)

	case *ast.IntegerLiteral:
		idx := c.addConstant(node.Value)
		c.emit(bytecode.OpConstant, idx)

	case *ast.FloatLiteral:
		idx := c.addConstant(node.Value)
		c.emit(bytecode.OpConstant, idx)

	case *ast.ComplexLiteral:
		idx := c.addConstant(complex(node.Real, node.Imag))
		c.emit(bytecode.OpConstant, idx)

	case *ast.StringLiteral:
		idx := c.addConstant(node.Value)
		c.emit(bytecode.OpConstant, idx)

	case *ast.BytesLiteral:
		idx := c.addConstant(node.Value)
		c.emit(bytecode.OpConstant, idx)

	case *ast.EllipsisLiteral:
		c.emit(bytecode.OpEllipsis)

	case *ast.BoolLiteral:
		if node.Value {
			c.emit(bytecode.OpTrue)
		} else {
			c.emit(bytecode.OpFalse)
		}

	case *ast.NoneLiteral:
		c.emit(bytecode.OpNone)

	case *ast.WalrusExpression:
		err := c.Compile(node.Value)
		if err != nil {
			return err
		}
		c.emit(bytecode.OpDup)
		if ident, ok := node.Target.(*ast.Identifier); ok {
			symbol := c.resolveOrDefine(ident.Value)
			c.storeSymbol(symbol, ident.Value)
		}

	case *ast.YieldExpression:
		if node.Value != nil {
			err := c.Compile(node.Value)
			if err != nil {
				return err
			}
		} else {
			c.emit(bytecode.OpNone)
		}
		c.emit(bytecode.OpYield)

	case *ast.AwaitExpression:
		err := c.Compile(node.Value)
		if err != nil {
			return err
		}
		c.emit(bytecode.OpAwait)

	case *ast.FStringLiteral:
		count := 0
		for _, part := range node.Parts {
			if part.IsExpr {
				err := c.Compile(part.Expr)
				if err != nil {
					return err
				}
				count++
			} else {
				idx := c.addConstant(part.Text)
				c.emit(bytecode.OpConstant, idx)
				count++
			}
		}
		c.emit(bytecode.OpBuildString, count)

	case *ast.Identifier:
		symbol, ok := c.symbolTable.Resolve(node.Value)
		if !ok {

			nameIdx := c.addName(node.Value)
			c.emit(bytecode.OpGetGlobal, nameIdx)
		} else {
			c.loadSymbol(symbol)
		}

	case *ast.UnaryExpression:
		folded := FoldConstants(node)
		if _, ok := folded.(*ast.UnaryExpression); !ok {
			return c.Compile(folded)
		}
		err := c.Compile(node.Right)
		if err != nil {
			return err
		}
		switch node.Operator {
		case "-":
			c.emit(bytecode.OpMinus)
		case "+":
			c.emit(bytecode.OpPlus)
		case "not", "!":
			c.emit(bytecode.OpNot)
		case "~":
			c.emit(bytecode.OpBitNot)
		default:
			return fmt.Errorf("unknown unary operator %s", node.Operator)
		}

	case *ast.BinaryExpression:
		folded := FoldConstants(node)
		if _, ok := folded.(*ast.BinaryExpression); !ok {
			return c.Compile(folded)
		}
		if node.Operator == "and" {
			err := c.Compile(node.Left)
			if err != nil {
				return err
			}
			jumpPos := c.emit(bytecode.OpJumpIfFalseOrPop, 9999)
			err = c.Compile(node.Right)
			if err != nil {
				return err
			}
			afterRightPos := len(c.currentInstructions())
			c.changeOperand(jumpPos, afterRightPos)
			return nil
		}

		if node.Operator == "or" {
			err := c.Compile(node.Left)
			if err != nil {
				return err
			}
			jumpPos := c.emit(bytecode.OpJumpIfTrueOrPop, 9999)
			err = c.Compile(node.Right)
			if err != nil {
				return err
			}
			afterRightPos := len(c.currentInstructions())
			c.changeOperand(jumpPos, afterRightPos)
			return nil
		}

		err := c.Compile(node.Left)
		if err != nil {
			return err
		}
		err = c.Compile(node.Right)
		if err != nil {
			return err
		}

		switch node.Operator {
		case "+":
			c.emit(bytecode.OpAdd)
		case "-":
			c.emit(bytecode.OpSub)
		case "*":
			c.emit(bytecode.OpMul)
		case "/":
			c.emit(bytecode.OpDiv)
		case "//":
			c.emit(bytecode.OpFloorDiv)
		case "%":
			c.emit(bytecode.OpMod)
		case "**":
			c.emit(bytecode.OpPow)
		case "&":
			c.emit(bytecode.OpBitAnd)
		case "|":
			c.emit(bytecode.OpBitOr)
		case "^":
			c.emit(bytecode.OpBitXor)
		case "<<":
			c.emit(bytecode.OpLShift)
		case ">>":
			c.emit(bytecode.OpRShift)
		case "==":
			c.emit(bytecode.OpEqual)
		case "!=":
			c.emit(bytecode.OpNotEqual)
		case "<":
			c.emit(bytecode.OpLessThan)
		case ">":
			c.emit(bytecode.OpGreaterThan)
		case "<=":
			c.emit(bytecode.OpLessEqual)
		case ">=":
			c.emit(bytecode.OpGreaterEqual)
		case "in":
			c.emit(bytecode.OpIn)
		case "not in":
			c.emit(bytecode.OpNotIn)
		case "is":
			c.emit(bytecode.OpIs)
		case "is not":
			c.emit(bytecode.OpIsNot)
		default:
			return fmt.Errorf("unknown binary operator %s", node.Operator)
		}

	case *ast.TernaryExpression:
		err := c.Compile(node.Condition)
		if err != nil {
			return err
		}
		jumpFalsePos := c.emit(bytecode.OpJumpIfFalse, 9999)
		err = c.Compile(node.Consequence)
		if err != nil {
			return err
		}
		jumpEndPos := c.emit(bytecode.OpJump, 9999)
		afterConseqPos := len(c.currentInstructions())
		c.changeOperand(jumpFalsePos, afterConseqPos)

		err = c.Compile(node.Alternative)
		if err != nil {
			return err
		}
		afterAltPos := len(c.currentInstructions())
		c.changeOperand(jumpEndPos, afterAltPos)

	case *ast.ListLiteral:
		for _, el := range node.Elements {
			err := c.Compile(el)
			if err != nil {
				return err
			}
		}
		c.emit(bytecode.OpBuildList, len(node.Elements))

	case *ast.TupleLiteral:
		for _, el := range node.Elements {
			err := c.Compile(el)
			if err != nil {
				return err
			}
		}
		c.emit(bytecode.OpBuildTuple, len(node.Elements))

	case *ast.DictLiteral:
		for _, entry := range node.Entries {
			err := c.Compile(entry.Key)
			if err != nil {
				return err
			}
			err = c.Compile(entry.Value)
			if err != nil {
				return err
			}
		}
		c.emit(bytecode.OpBuildDict, len(node.Entries))

	case *ast.SetLiteral:
		for _, el := range node.Elements {
			err := c.Compile(el)
			if err != nil {
				return err
			}
		}
		c.emit(bytecode.OpBuildSet, len(node.Elements))

	case *ast.IndexExpression:
		err := c.Compile(node.Left)
		if err != nil {
			return err
		}
		err = c.Compile(node.Index)
		if err != nil {
			return err
		}
		c.emit(bytecode.OpGetIndex)

	case *ast.SliceExpression:
		err := c.Compile(node.Left)
		if err != nil {
			return err
		}
		if node.Start != nil {
			err = c.Compile(node.Start)
			if err != nil {
				return err
			}
		} else {
			c.emit(bytecode.OpNone)
		}
		if node.End != nil {
			err = c.Compile(node.End)
			if err != nil {
				return err
			}
		} else {
			c.emit(bytecode.OpNone)
		}
		if node.Step != nil {
			err = c.Compile(node.Step)
			if err != nil {
				return err
			}
		} else {
			c.emit(bytecode.OpNone)
		}
		c.emit(bytecode.OpGetSlice)

	case *ast.AttributeExpression:
		err := c.Compile(node.Object)
		if err != nil {
			return err
		}
		nameIdx := c.addName(node.Attribute)
		c.emit(bytecode.OpGetAttr, nameIdx)

	case *ast.AnnAssignStatement:
		if node.Value != nil {
			if err := c.Compile(node.Value); err != nil {
				return err
			}
			c.compileAssignTarget(node.Target)
		}
		if ident, ok := node.Target.(*ast.Identifier); ok && node.Annotation != nil {
			annSym, okSym := c.symbolTable.Resolve("__annotations__")
			if !okSym {
				annSym = c.symbolTable.Define("__annotations__")
				c.emit(bytecode.OpBuildDict, 0)
				c.storeSymbol(annSym, "__annotations__")
			}
			c.loadSymbol(annSym)
			c.emit(bytecode.OpConstant, c.addConstant(ident.Value))
			c.emit(bytecode.OpConstant, c.addConstant(node.Annotation.String()))
			c.emit(bytecode.OpSetIndex)
		}

	case *ast.AssignStatement:
		if node.IsChained {
			// Evaluate value ONCE to preserve single-evaluation and identical object reference
			if err := c.Compile(node.Value); err != nil {
				return err
			}
			tmpName := fmt.Sprintf("__chain_tmp_%d", len(c.currentInstructions()))
			tmpSym := c.symbolTable.Define(tmpName)
			c.storeSymbol(tmpSym, tmpName)

			for _, tgt := range node.Targets {
				switch t := tgt.(type) {
				case *ast.Identifier:
					c.loadSymbol(tmpSym)
					sym := c.resolveOrDefine(t.Value)
					c.storeSymbol(sym, t.Value)
				case *ast.AttributeExpression:
					if err := c.Compile(t.Object); err != nil {
						return err
					}
					c.loadSymbol(tmpSym)
					nameIdx := c.addName(t.Attribute)
					c.emit(bytecode.OpSetAttr, nameIdx)
				case *ast.IndexExpression:
					if err := c.Compile(t.Left); err != nil {
						return err
					}
					if err := c.Compile(t.Index); err != nil {
						return err
					}
					c.loadSymbol(tmpSym)
					c.emit(bytecode.OpSetIndex)
				case *ast.SliceExpression:
					if err := c.Compile(t.Left); err != nil {
						return err
					}
					if t.Start != nil {
						if err := c.Compile(t.Start); err != nil {
							return err
						}
					} else {
						c.emit(bytecode.OpNone)
					}
					if t.End != nil {
						if err := c.Compile(t.End); err != nil {
							return err
						}
					} else {
						c.emit(bytecode.OpNone)
					}
					if t.Step != nil {
						if err := c.Compile(t.Step); err != nil {
							return err
						}
					} else {
						c.emit(bytecode.OpNone)
					}
					c.loadSymbol(tmpSym)
					c.emit(bytecode.OpSetSlice)
				case *ast.TupleLiteral:
					c.loadSymbol(tmpSym)
					c.emit(bytecode.OpUnpackSequence, len(t.Elements))
					for _, el := range t.Elements {
						c.compileAssignTarget(el)
					}
				case *ast.ListLiteral:
					c.loadSymbol(tmpSym)
					c.emit(bytecode.OpUnpackSequence, len(t.Elements))
					for _, el := range t.Elements {
						c.compileAssignTarget(el)
					}
				default:
					if err := c.compileAssignToTarget(tgt, node.Value); err != nil {
						return err
					}
				}
			}
			return nil
		}

		if len(node.Targets) == 1 {
			target := node.Targets[0]
			switch tgt := target.(type) {
			case *ast.Identifier:
				if node.Operator == "=" {
					err := c.Compile(node.Value)
					if err != nil {
						return err
					}
				} else {

					symbol, ok := c.symbolTable.Resolve(tgt.Value)
					if !ok {
						nameIdx := c.addName(tgt.Value)
						c.emit(bytecode.OpGetGlobal, nameIdx)
					} else {
						c.loadSymbol(symbol)
					}
					err := c.Compile(node.Value)
					if err != nil {
						return err
					}
					baseOp := strings.TrimSuffix(node.Operator, "=")
					c.emitAugmentedOp(baseOp)
				}
				symbol := c.resolveOrDefine(tgt.Value)
				c.storeSymbol(symbol, tgt.Value)

			case *ast.AttributeExpression:
				err := c.Compile(tgt.Object)
				if err != nil {
					return err
				}
				if node.Operator == "=" {
					err = c.Compile(node.Value)
					if err != nil {
						return err
					}
				} else {
					c.emit(bytecode.OpDup)
					nameIdx := c.addName(tgt.Attribute)
					c.emit(bytecode.OpGetAttr, nameIdx)
					err = c.Compile(node.Value)
					if err != nil {
						return err
					}
					baseOp := strings.TrimSuffix(node.Operator, "=")
					c.emitAugmentedOp(baseOp)
				}
				nameIdx := c.addName(tgt.Attribute)
				c.emit(bytecode.OpSetAttr, nameIdx)

			case *ast.SliceExpression:
				err := c.Compile(tgt.Left)
				if err != nil {
					return err
				}
				if tgt.Start != nil {
					err = c.Compile(tgt.Start)
					if err != nil {
						return err
					}
				} else {
					c.emit(bytecode.OpNone)
				}
				if tgt.End != nil {
					err = c.Compile(tgt.End)
					if err != nil {
						return err
					}
				} else {
					c.emit(bytecode.OpNone)
				}
				if tgt.Step != nil {
					err = c.Compile(tgt.Step)
					if err != nil {
						return err
					}
				} else {
					c.emit(bytecode.OpNone)
				}
				err = c.Compile(node.Value)
				if err != nil {
					return err
				}
				c.emit(bytecode.OpSetSlice)
			case *ast.TupleLiteral:
				if err := c.Compile(node.Value); err != nil {
					return err
				}
				c.emit(bytecode.OpUnpackSequence, len(tgt.Elements))
				for _, el := range tgt.Elements {
					c.compileAssignTarget(el)
				}
			case *ast.ListLiteral:
				if err := c.Compile(node.Value); err != nil {
					return err
				}
				c.emit(bytecode.OpUnpackSequence, len(tgt.Elements))
				for _, el := range tgt.Elements {
					c.compileAssignTarget(el)
				}
			case *ast.IndexExpression:
				if node.Operator == "=" {
					if err := c.Compile(tgt.Left); err != nil {
						return err
					}
					if err := c.Compile(tgt.Index); err != nil {
						return err
					}
					if err := c.Compile(node.Value); err != nil {
						return err
					}
				} else {
					if err := c.Compile(tgt.Left); err != nil {
						return err
					}
					targetTmp := fmt.Sprintf("__idx_tgt_%d", len(c.currentInstructions()))
					targetSym := c.symbolTable.Define(targetTmp)
					c.storeSymbol(targetSym, targetTmp)

					if err := c.Compile(tgt.Index); err != nil {
						return err
					}
					indexTmp := fmt.Sprintf("__idx_idx_%d", len(c.currentInstructions()))
					indexSym := c.symbolTable.Define(indexTmp)
					c.storeSymbol(indexSym, indexTmp)

					c.loadSymbol(targetSym)
					c.loadSymbol(indexSym)
					c.emit(bytecode.OpGetIndex)

					if err := c.Compile(node.Value); err != nil {
						return err
					}
					baseOp := strings.TrimSuffix(node.Operator, "=")
					c.emitAugmentedOp(baseOp)

					resTmp := fmt.Sprintf("__idx_res_%d", len(c.currentInstructions()))
					resSym := c.symbolTable.Define(resTmp)
					c.storeSymbol(resSym, resTmp)

					c.loadSymbol(targetSym)
					c.loadSymbol(indexSym)
					c.loadSymbol(resSym)
				}
				c.emit(bytecode.OpSetIndex)
			}
		} else {

			starredIdx := -1
			for i, tgt := range node.Targets {
				if _, ok := tgt.(*ast.StarredExpression); ok {
					starredIdx = i
					break
				}
			}
			err := c.Compile(node.Value)
			if err != nil {
				return err
			}
			if starredIdx >= 0 {
				beforeCount := starredIdx
				afterCount := len(node.Targets) - 1 - starredIdx
				c.emit(bytecode.OpUnpackRest, beforeCount, afterCount)
				for _, tgt := range node.Targets {
					if star, ok := tgt.(*ast.StarredExpression); ok {
						c.compileAssignTarget(star.Value)
					} else {
						c.compileAssignTarget(tgt)
					}
				}
			} else {
				c.emit(bytecode.OpUnpackSequence, len(node.Targets))
				for _, tgt := range node.Targets {
					c.compileAssignTarget(tgt)
				}
			}
		}

	case *ast.IfStatement:
		foldedCond := FoldConstants(node.Condition)
		if b, ok := foldedCond.(*ast.BoolLiteral); ok {
			if b.Value {
				// Condition is provably true: compile consequence, eliminate alternative and elifs
				return c.Compile(node.Consequence)
			} else if len(node.Elifs) == 0 {
				// Condition is provably false with no elifs: compile alternative if present
				if node.Alternative != nil {
					return c.Compile(node.Alternative)
				}
				return nil
			}
		}

		err := c.Compile(node.Condition)
		if err != nil {
			return err
		}
		jumpFalsePos := c.emit(bytecode.OpJumpIfFalse, 9999)

		err = c.Compile(node.Consequence)
		if err != nil {
			return err
		}

		var jumpEndPositions []int
		jumpEndPos := c.emit(bytecode.OpJump, 9999)
		jumpEndPositions = append(jumpEndPositions, jumpEndPos)

		afterConseqPos := len(c.currentInstructions())
		c.changeOperand(jumpFalsePos, afterConseqPos)

		for _, elif := range node.Elifs {
			err = c.Compile(elif.Condition)
			if err != nil {
				return err
			}
			elifFalsePos := c.emit(bytecode.OpJumpIfFalse, 9999)
			err = c.Compile(elif.Consequence)
			if err != nil {
				return err
			}
			jEnd := c.emit(bytecode.OpJump, 9999)
			jumpEndPositions = append(jumpEndPositions, jEnd)
			c.changeOperand(elifFalsePos, len(c.currentInstructions()))
		}

		if node.Alternative != nil {
			err = c.Compile(node.Alternative)
			if err != nil {
				return err
			}
		}

		endPos := len(c.currentInstructions())
		for _, pos := range jumpEndPositions {
			c.changeOperand(pos, endPos)
		}

	case *ast.WhileStatement:
		loopStart := len(c.currentInstructions())
		savedBreaks := c.scopes[c.scopeIndex].breakJumps
		savedContinues := c.scopes[c.scopeIndex].continueJumps
		c.scopes[c.scopeIndex].breakJumps = []int{}
		c.scopes[c.scopeIndex].continueJumps = []int{}

		err := c.Compile(node.Condition)
		if err != nil {
			return err
		}
		jumpFalsePos := c.emit(bytecode.OpJumpIfFalse, 9999)

		err = c.Compile(node.Body)
		if err != nil {
			return err
		}

		c.emit(bytecode.OpJump, loopStart)
		loopEnd := len(c.currentInstructions())
		c.changeOperand(jumpFalsePos, loopEnd)

		for _, pos := range c.scopes[c.scopeIndex].breakJumps {
			c.changeOperand(pos, loopEnd)
		}
		for _, pos := range c.scopes[c.scopeIndex].continueJumps {
			c.changeOperand(pos, loopStart)
		}

		c.scopes[c.scopeIndex].breakJumps = savedBreaks
		c.scopes[c.scopeIndex].continueJumps = savedContinues

	case *ast.ForInStatement:
		savedBreaks := c.scopes[c.scopeIndex].breakJumps
		savedContinues := c.scopes[c.scopeIndex].continueJumps
		c.scopes[c.scopeIndex].breakJumps = []int{}
		c.scopes[c.scopeIndex].continueJumps = []int{}

		err := c.Compile(node.Iterable)
		if err != nil {
			return err
		}
		c.emit(bytecode.OpGetIter)

		loopStart := len(c.currentInstructions())
		forIterPos := c.emit(bytecode.OpForIter, 9999)

		c.compileAssignTarget(node.Target)

		err = c.Compile(node.Body)
		if err != nil {
			return err
		}

		c.emit(bytecode.OpJump, loopStart)
		loopEnd := len(c.currentInstructions())
		c.changeOperand(forIterPos, loopEnd)

		for _, pos := range c.scopes[c.scopeIndex].breakJumps {
			c.changeOperand(pos, loopEnd)
		}
		for _, pos := range c.scopes[c.scopeIndex].continueJumps {
			c.changeOperand(pos, loopStart)
		}

		c.scopes[c.scopeIndex].breakJumps = savedBreaks
		c.scopes[c.scopeIndex].continueJumps = savedContinues

	case *ast.BreakStatement:
		pos := c.emit(bytecode.OpJump, 9999)
		c.scopes[c.scopeIndex].breakJumps = append(c.scopes[c.scopeIndex].breakJumps, pos)

	case *ast.ContinueStatement:
		pos := c.emit(bytecode.OpJump, 9999)
		c.scopes[c.scopeIndex].continueJumps = append(c.scopes[c.scopeIndex].continueJumps, pos)

	case *ast.PassStatement:

	case *ast.GlobalStatement:
		for _, name := range node.Names {
			c.symbolTable.DefineGlobal(name)
		}

	case *ast.AssertStatement:
		err := c.Compile(node.Condition)
		if err != nil {
			return err
		}
		if node.Message != nil {
			err = c.Compile(node.Message)
			if err != nil {
				return err
			}
		} else {
			c.emit(bytecode.OpNone)
		}
		c.emit(bytecode.OpAssert)

	case *ast.DeleteStatement:
		for _, tgt := range node.Targets {
			switch t := tgt.(type) {
			case *ast.Identifier:
				nameIdx := c.addName(t.Value)
				c.emit(bytecode.OpDeleteName, nameIdx)
			case *ast.IndexExpression:
				if err := c.Compile(t.Left); err != nil {
					return err
				}
				if err := c.Compile(t.Index); err != nil {
					return err
				}
				c.emit(bytecode.OpDeleteIndex)
			case *ast.AttributeExpression:
				if err := c.Compile(t.Object); err != nil {
					return err
				}
				nameIdx := c.addName(t.Attribute)
				c.emit(bytecode.OpDeleteAttr, nameIdx)
			}
		}

	case *ast.MatchStatement:
		err := c.Compile(node.Subject)
		if err != nil {
			return err
		}
		var endJumps []int
		for _, caseClause := range node.Cases {
			var failJumps []int
			if ident, ok := caseClause.Pattern.(*ast.Identifier); ok && (ident.Value == "_" || ident.Value == "case") {
				if caseClause.Guard != nil {
					if err := c.Compile(caseClause.Guard); err != nil {
						return err
					}
					failJumps = append(failJumps, c.emit(bytecode.OpJumpIfFalse, 9999))
				}
			} else if seqElements, hasWildcard := isSequenceWithWildcard(caseClause.Pattern); hasWildcard {
				c.emit(bytecode.OpDup)
				if sym, ok := c.symbolTable.Resolve("len"); ok {
					c.loadSymbol(sym)
				}
				c.emit(bytecode.OpRot2)
				c.emit(bytecode.OpCall, 1, 0)
				c.emit(bytecode.OpConstant, c.addConstant(int64(len(seqElements))))
				c.emit(bytecode.OpEqual)
				failJumps = append(failJumps, c.emit(bytecode.OpJumpIfFalse, 9999))

				for idx, el := range seqElements {
					if id, ok := el.(*ast.Identifier); ok && (id.Value == "_" || id.Value == "case") {
						continue
					}
					c.emit(bytecode.OpDup)
					c.emit(bytecode.OpConstant, c.addConstant(int64(idx)))
					c.emit(bytecode.OpGetIndex)
					if err := c.Compile(el); err != nil {
						return err
					}
					c.emit(bytecode.OpEqual)
					failJumps = append(failJumps, c.emit(bytecode.OpJumpIfFalse, 9999))
				}
				if caseClause.Guard != nil {
					if err := c.Compile(caseClause.Guard); err != nil {
						return err
					}
					failJumps = append(failJumps, c.emit(bytecode.OpJumpIfFalse, 9999))
				}
			} else {
				c.emit(bytecode.OpDup)
				if err := c.Compile(caseClause.Pattern); err != nil {
					return err
				}
				c.emit(bytecode.OpEqual)
				failJumps = append(failJumps, c.emit(bytecode.OpJumpIfFalse, 9999))
				if caseClause.Guard != nil {
					if err := c.Compile(caseClause.Guard); err != nil {
						return err
					}
					failJumps = append(failJumps, c.emit(bytecode.OpJumpIfFalse, 9999))
				}
			}
			if err := c.Compile(caseClause.Body); err != nil {
				return err
			}
			endJumps = append(endJumps, c.emit(bytecode.OpJump, 9999))
			for _, fj := range failJumps {
				c.changeOperand(fj, len(c.currentInstructions()))
			}
		}
		c.emit(bytecode.OpPop)
		endPos := len(c.currentInstructions())
		for _, pos := range endJumps {
			c.changeOperand(pos, endPos)
		}

	case *ast.FunctionDef:

		defaultCount := 0
		for _, p := range node.Parameters {
			if p.DefaultValue != nil && !p.IsVarArg && !p.IsKwArg {
				if err := c.Compile(p.DefaultValue); err != nil {
					return err
				}
				defaultCount++
			}
		}

		c.enterScope()
		c.symbolTable.DefineFunctionName(node.Name)

		var paramNames []string
		varArgName := ""
		kwArgName := ""
		positionalCount := 0
		sawVarArg := false

		for _, p := range node.Parameters {
			c.symbolTable.Define(p.Name)
			paramNames = append(paramNames, p.Name)
			switch {
			case p.IsVarArg:
				varArgName = p.Name
				sawVarArg = true
			case p.IsKwArg:
				kwArgName = p.Name
			default:
				if !sawVarArg {
					positionalCount++
				}
			}
		}

		if err := c.Compile(node.Body); err != nil {
			return err
		}
		if !c.lastInstructionIs(bytecode.OpReturnValue) && !c.lastInstructionIs(bytecode.OpReturnNone) {
			c.emit(bytecode.OpReturnNone)
		}

		freeSymbols := c.symbolTable.FreeSymbols
		numLocals := c.symbolTable.numDefinitions
		instructions := c.leaveScope()

		for _, s := range freeSymbols {
			c.loadSymbol(s)
		}

		hasYield := containsYield(node.Body)
		annotations := make(map[string]string)
		for _, param := range node.Parameters {
			if param.TypeHint != nil {
				annotations[param.Name] = param.TypeHint.String()
			}
		}
		if node.Returns != nil {
			annotations["return"] = node.Returns.String()
		}
		compiledFn := &bytecode.CompiledFunction{
			Instructions:  OptimizeBytecode(instructions),
			NumLocals:     numLocals,
			NumParameters: positionalCount,
			ParamNames:    paramNames,
			DefaultCount:  defaultCount,
			VarArg:        varArgName,
			KwArg:         kwArgName,
			IsGenerator:   hasYield,
			IsAsync:       node.IsAsync,
			Name:          node.Name,
			Doc:           node.Doc,
			Filename:      c.filename,
			Constants:     c.constants,
			Names:         c.names,
			Annotations:   annotations,
			LineTable:     c.scopes[c.scopeIndex].lineTable,
		}

		fnIndex := c.addConstant(compiledFn)
		c.emit(bytecode.OpClosure, fnIndex, len(freeSymbols))

		for i := len(node.Decorators) - 1; i >= 0; i-- {
			if err := c.Compile(node.Decorators[i]); err != nil {
				return err
			}
			c.emit(bytecode.OpRot2)
			c.emit(bytecode.OpCall, 1, 0)
		}

		symbol := c.resolveOrDefine(node.Name)
		c.storeSymbol(symbol, node.Name)

	case *ast.LambdaExpression:
		defaultCount := 0
		for _, p := range node.Parameters {
			if p.DefaultValue != nil && !p.IsVarArg && !p.IsKwArg {
				if err := c.Compile(p.DefaultValue); err != nil {
					return err
				}
				defaultCount++
			}
		}

		c.enterScope()
		var paramNames []string
		varArgName := ""
		kwArgName := ""
		positionalCount := 0
		sawVarArg := false
		for _, p := range node.Parameters {
			c.symbolTable.Define(p.Name)
			paramNames = append(paramNames, p.Name)
			switch {
			case p.IsVarArg:
				varArgName = p.Name
				sawVarArg = true
			case p.IsKwArg:
				kwArgName = p.Name
			default:
				if !sawVarArg {
					positionalCount++
				}
			}
		}
		if err := c.Compile(node.Body); err != nil {
			return err
		}
		c.emit(bytecode.OpReturnValue)

		freeSymbols := c.symbolTable.FreeSymbols
		numLocals := c.symbolTable.numDefinitions
		instructions := c.leaveScope()

		for _, s := range freeSymbols {
			c.loadSymbol(s)
		}

		compiledFn := &bytecode.CompiledFunction{
			Instructions:  OptimizeBytecode(instructions),
			NumLocals:     numLocals,
			NumParameters: positionalCount,
			ParamNames:    paramNames,
			DefaultCount:  defaultCount,
			VarArg:        varArgName,
			KwArg:         kwArgName,
			Name:          "<lambda>",
			Filename:      c.filename,
			Constants:     c.constants,
			Names:         c.names,
		}
		fnIndex := c.addConstant(compiledFn)
		c.emit(bytecode.OpClosure, fnIndex, len(freeSymbols))

	case *ast.ClassDef:
		for _, base := range node.Bases {
			if err := c.Compile(base); err != nil {
				return err
			}
		}

		methodCount := 0
		for _, s := range node.Body.Statements {
			if as, isAssign := s.(*ast.AssignStatement); isAssign {
				if len(as.Targets) > 0 {
					if ident, isIdent := as.Targets[0].(*ast.Identifier); isIdent {
						idx := c.addConstant(ident.Value)
						c.emit(bytecode.OpConstant, idx)
						if err := c.Compile(as.Value); err != nil {
							return err
						}
						methodCount++
						continue
					}
				}
			}
			fn, ok := s.(*ast.FunctionDef)
			if !ok {
				continue
			}
			idx := c.addConstant(fn.Name)
			c.emit(bytecode.OpConstant, idx)

			defaultCount := 0
			for _, p := range fn.Parameters {
				if p.DefaultValue != nil && !p.IsVarArg && !p.IsKwArg {
					if err := c.Compile(p.DefaultValue); err != nil {
						return err
					}
					defaultCount++
				}
			}

			c.enterScope()
			c.symbolTable.DefineFunctionName(fn.Name)
			var paramNames []string
			varArgName := ""
			kwArgName := ""
			positionalCount := 0
			sawVarArg := false
			for _, p := range fn.Parameters {
				c.symbolTable.Define(p.Name)
				paramNames = append(paramNames, p.Name)
				switch {
				case p.IsVarArg:
					varArgName = p.Name
					sawVarArg = true
				case p.IsKwArg:
					kwArgName = p.Name
				default:
					if !sawVarArg {
						positionalCount++
					}
				}
			}
			if err := c.Compile(fn.Body); err != nil {
				return err
			}
			if !c.lastInstructionIs(bytecode.OpReturnValue) && !c.lastInstructionIs(bytecode.OpReturnNone) {
				c.emit(bytecode.OpReturnNone)
			}
			freeSymbols := c.symbolTable.FreeSymbols
			numLocals := c.symbolTable.numDefinitions
			instructions := c.leaveScope()

			for _, s2 := range freeSymbols {
				c.loadSymbol(s2)
			}
			fnAnnotations := make(map[string]string)
			for _, param := range fn.Parameters {
				if param.TypeHint != nil {
					fnAnnotations[param.Name] = param.TypeHint.String()
				}
			}
			if fn.Returns != nil {
				fnAnnotations["return"] = fn.Returns.String()
			}
			compiledFn := &bytecode.CompiledFunction{
				Instructions:  OptimizeBytecode(instructions),
				NumLocals:     numLocals,
				NumParameters: positionalCount,
				ParamNames:    paramNames,
				DefaultCount:  defaultCount,
				VarArg:        varArgName,
				KwArg:         kwArgName,
				Name:          fn.Name,
				Doc:           fn.Doc,
				Filename:      c.filename,
				Constants:     c.constants,
				Names:         c.names,
				Annotations:   fnAnnotations,
				LineTable:     c.scopes[c.scopeIndex].lineTable,
			}
			fnIndex := c.addConstant(compiledFn)
			c.emit(bytecode.OpClosure, fnIndex, len(freeSymbols))

			for i := len(fn.Decorators) - 1; i >= 0; i-- {
				if err := c.Compile(fn.Decorators[i]); err != nil {
					return err
				}
				c.emit(bytecode.OpRot2)
				c.emit(bytecode.OpCall, 1, 0)
			}

			methodCount++
		}

		nameIdx := c.addName(node.Name)
		c.emit(bytecode.OpMakeClass, nameIdx, len(node.Bases), methodCount)

		for i := len(node.Decorators) - 1; i >= 0; i-- {
			if err := c.Compile(node.Decorators[i]); err != nil {
				return err
			}
			c.emit(bytecode.OpRot2)
			c.emit(bytecode.OpCall, 1, 0)
		}

		symbolClass := c.resolveOrDefine(node.Name)
		c.storeSymbol(symbolClass, node.Name)

	case *ast.CallExpression:
		hasStarred := false
		for _, a := range node.Arguments {
			if _, ok := a.(*ast.StarredExpression); ok {
				hasStarred = true
				break
			}
		}

		if err := c.Compile(node.Function); err != nil {
			return err
		}

		if !hasStarred {
			for _, a := range node.Arguments {
				if err := c.Compile(a); err != nil {
					return err
				}
			}
			if len(node.Keywords) > 0 {
				for _, kw := range node.Keywords {
					if kw.IsDictUnpack {
						c.emit(bytecode.OpNone)
						if err := c.Compile(kw.Value); err != nil {
							return err
						}
					} else {
						keyIdx := c.addConstant(kw.Key)
						c.emit(bytecode.OpConstant, keyIdx)
						if err := c.Compile(kw.Value); err != nil {
							return err
						}
					}
				}
				c.emit(bytecode.OpMakeKwargs, len(node.Keywords))
				c.emit(bytecode.OpCallKw, len(node.Arguments), len(node.Keywords))
			} else {
				c.emit(bytecode.OpCall, len(node.Arguments), 0)
			}
		} else {
			c.emit(bytecode.OpBuildList, 0)
			for _, a := range node.Arguments {
				if star, ok := a.(*ast.StarredExpression); ok {
					if err := c.Compile(star.Value); err != nil {
						return err
					}
					c.emit(bytecode.OpGetIter)
					loopStart := len(c.currentInstructions())
					forIterPos := c.emit(bytecode.OpForIter, 9999)
					c.emit(bytecode.OpListAppend)
					c.emit(bytecode.OpJump, loopStart)
					c.changeOperand(forIterPos, len(c.currentInstructions()))
				} else {
					if err := c.Compile(a); err != nil {
						return err
					}
					c.emit(bytecode.OpListAppend)
				}
			}
			if len(node.Keywords) > 0 {
				for _, kw := range node.Keywords {
					if kw.IsDictUnpack {
						c.emit(bytecode.OpNone)
						if err := c.Compile(kw.Value); err != nil {
							return err
						}
					} else {
						keyIdx := c.addConstant(kw.Key)
						c.emit(bytecode.OpConstant, keyIdx)
						if err := c.Compile(kw.Value); err != nil {
							return err
						}
					}
				}
				c.emit(bytecode.OpMakeKwargs, len(node.Keywords))
				c.emit(bytecode.OpCallStar, 1)
			} else {
				c.emit(bytecode.OpCallStar, 0)
			}
		}

	case *ast.ReturnStatement:
		if node.Value != nil {
			if err := c.Compile(node.Value); err != nil {
				return err
			}
			c.emit(bytecode.OpReturnValue)
		} else {
			c.emit(bytecode.OpReturnNone)
		}

	case *ast.GeneratorExp:
		clauses := node.Clauses
		if len(clauses) == 0 {
			clauses = []ast.ComprehensionClause{{Target: node.Target, Iterable: node.Iterable, Condition: node.Condition}}
		}
		if err := c.Compile(clauses[0].Iterable); err != nil {
			return err
		}
		c.enterScope()
		c.symbolTable.Define(".0")
		s, _ := c.symbolTable.Resolve(".0")
		c.emit(bytecode.OpGetLocal, s.Index)
		c.emit(bytecode.OpGetIter)

		loops := make([]compLoopInfo, len(clauses))
		loops[0].loopStart = len(c.currentInstructions())
		loops[0].forIterPos = c.emit(bytecode.OpForIter, 9999)
		c.compileAssignTarget(clauses[0].Target)
		loops[0].jumpCondFalse = -1
		if clauses[0].Condition != nil {
			if err := c.Compile(clauses[0].Condition); err != nil {
				return err
			}
			loops[0].jumpCondFalse = c.emit(bytecode.OpJumpIfFalse, 9999)
		}

		for i := 1; i < len(clauses); i++ {
			if err := c.Compile(clauses[i].Iterable); err != nil {
				return err
			}
			c.emit(bytecode.OpGetIter)
			loops[i].loopStart = len(c.currentInstructions())
			loops[i].forIterPos = c.emit(bytecode.OpForIter, 9999)
			c.compileAssignTarget(clauses[i].Target)
			loops[i].jumpCondFalse = -1
			if clauses[i].Condition != nil {
				if err := c.Compile(clauses[i].Condition); err != nil {
					return err
				}
				loops[i].jumpCondFalse = c.emit(bytecode.OpJumpIfFalse, 9999)
			}
		}

		if err := c.Compile(node.Element); err != nil {
			return err
		}
		c.emit(bytecode.OpYield)
		c.emit(bytecode.OpPop)

		for i := len(clauses) - 1; i >= 0; i-- {
			if loops[i].jumpCondFalse >= 0 {
				c.changeOperand(loops[i].jumpCondFalse, len(c.currentInstructions()))
			}
			c.emit(bytecode.OpJump, loops[i].loopStart)
			c.changeOperand(loops[i].forIterPos, len(c.currentInstructions()))
		}
		c.emit(bytecode.OpReturnNone)

		freeSymbols := c.symbolTable.FreeSymbols
		numLocals := c.symbolTable.numDefinitions
		instructions := c.leaveScope()

		for _, s := range freeSymbols {
			c.loadSymbol(s)
		}

		compiledFn := &bytecode.CompiledFunction{
			Instructions:  OptimizeBytecode(instructions),
			NumLocals:     numLocals,
			NumParameters: 1,
			ParamNames:    []string{".0"},
			DefaultCount:  0,
			IsGenerator:   true,
			Name:          "<genexpr>",
			Doc:           "",
			Filename:      c.filename,
			Constants:     c.constants,
			Names:         c.names,
		}

		fnIndex := c.addConstant(compiledFn)
		c.emit(bytecode.OpClosure, fnIndex, len(freeSymbols))
		c.emit(bytecode.OpRot2)
		c.emit(bytecode.OpCall, 1, 0)

	case *ast.ListComp:
		clauses := node.Clauses
		if len(clauses) == 0 {
			clauses = []ast.ComprehensionClause{{Target: node.Target, Iterable: node.Iterable, Condition: node.Condition}}
		}
		c.emit(bytecode.OpBuildList, 0)
		if err := c.compileComprehensionClauses(clauses, func() error {
			if err := c.Compile(node.Element); err != nil {
				return err
			}
			c.emit(bytecode.OpListAppend)
			return nil
		}); err != nil {
			return err
		}

	case *ast.DictComp:
		clauses := node.Clauses
		if len(clauses) == 0 {
			clauses = []ast.ComprehensionClause{{Target: node.Target, Iterable: node.Iterable, Condition: node.Condition}}
		}
		c.emit(bytecode.OpBuildDict, 0)
		if err := c.compileComprehensionClauses(clauses, func() error {
			if err := c.Compile(node.Key); err != nil {
				return err
			}
			if err := c.Compile(node.Value); err != nil {
				return err
			}
			c.emit(bytecode.OpDictAdd)
			return nil
		}); err != nil {
			return err
		}

	case *ast.SetComp:
		clauses := node.Clauses
		if len(clauses) == 0 {
			clauses = []ast.ComprehensionClause{{Target: node.Target, Iterable: node.Iterable, Condition: node.Condition}}
		}
		c.emit(bytecode.OpBuildSet, 0)
		if err := c.compileComprehensionClauses(clauses, func() error {
			if err := c.Compile(node.Element); err != nil {
				return err
			}
			c.emit(bytecode.OpListAppend)
			return nil
		}); err != nil {
			return err
		}

	case *ast.TryExceptStatement:

		exceptJumpPos := c.emit(bytecode.OpSetupExcept, 9999)
		if err := c.Compile(node.Body); err != nil {
			return err
		}
		c.emit(bytecode.OpPopExcept)

		if node.ElseBody != nil {
			if err := c.Compile(node.ElseBody); err != nil {
				return err
			}
		}

		var jumpToFinallyPositions []int
		jumpToFinallyPositions = append(jumpToFinallyPositions, c.emit(bytecode.OpJump, 9999))

		handlerStartPos := len(c.currentInstructions())
		c.changeOperand(exceptJumpPos, handlerStartPos)

		for i, handler := range node.Handlers {

			var skipHandlerJump int = -1
			if handler.Exception != nil && i < len(node.Handlers)-1 {

				c.emit(bytecode.OpDup)
				if err := c.Compile(handler.Exception); err != nil {
					return err
				}

				c.emit(bytecode.OpIs)
				skipHandlerJump = c.emit(bytecode.OpJumpIfFalse, 9999)
			}

			if handler.Alias != "" {
				symbol := c.resolveOrDefine(handler.Alias)
				c.storeSymbol(symbol, handler.Alias)
			} else {
				c.emit(bytecode.OpPop)
			}

			if err := c.Compile(handler.Body); err != nil {
				return err
			}

			jumpToFinallyPositions = append(jumpToFinallyPositions, c.emit(bytecode.OpJump, 9999))

			if skipHandlerJump >= 0 {
				c.changeOperand(skipHandlerJump, len(c.currentInstructions()))
			}
		}

		finallyStartPos := len(c.currentInstructions())
		for _, pos := range jumpToFinallyPositions {
			c.changeOperand(pos, finallyStartPos)
		}

		if node.FinallyBody != nil {
			if err := c.Compile(node.FinallyBody); err != nil {
				return err
			}
		}

	case *ast.RaiseStatement:
		if node.Value != nil {
			if err := c.Compile(node.Value); err != nil {
				return err
			}
		} else {
			c.emit(bytecode.OpNone)
		}
		if node.Cause != nil {
			if err := c.Compile(node.Cause); err != nil {
				return err
			}
			c.emit(bytecode.OpRaiseFrom)
		} else {
			c.emit(bytecode.OpRaise)
		}

	case *ast.ImportStatement:
		for _, item := range node.Names {
			modIdx := c.addName(item.Name)
			c.emit(bytecode.OpImport, modIdx)
			targetName := item.Name
			if item.Alias != "" {
				targetName = item.Alias
				symbol := c.resolveOrDefine(targetName)
				c.storeSymbol(symbol, targetName)
			} else if strings.Contains(item.Name, ".") {
				symbol := c.resolveOrDefine(item.Name)
				c.storeSymbol(symbol, item.Name)

				rootName := strings.Split(item.Name, ".")[0]
				rootIdx := c.addName(rootName)
				c.emit(bytecode.OpImport, rootIdx)
				rootSymbol := c.resolveOrDefine(rootName)
				c.storeSymbol(rootSymbol, rootName)
			} else {
				symbol := c.resolveOrDefine(targetName)
				c.storeSymbol(symbol, targetName)
			}
		}

	case *ast.FromImportStatement:
		modIdx := c.addName(node.Module)
		c.emit(bytecode.OpImport, modIdx)
		for _, item := range node.Names {
			c.emit(bytecode.OpDup)
			attrIdx := c.addName(item.Name)
			c.emit(bytecode.OpGetAttr, attrIdx)
			targetName := item.Name
			if item.Alias != "" {
				targetName = item.Alias
			}
			symbol := c.resolveOrDefine(targetName)
			c.storeSymbol(symbol, targetName)
		}
		c.emit(bytecode.OpPop)

	case *ast.GoSpawnStatement:
		if err := c.Compile(node.Call.Function); err != nil {
			return err
		}
		for _, a := range node.Call.Arguments {
			if err := c.Compile(a); err != nil {
				return err
			}
		}
		c.emit(bytecode.OpGoSpawn, len(node.Call.Arguments))

	default:

		return fmt.Errorf("compiler: unsupported AST node type %T at %v",
			node, posOf(node))
	}

	return nil
}

func posOf(n ast.Node) string {
	if n == nil {
		return "<nil>"
	}
	p := n.Pos()
	return fmt.Sprintf("line %d col %d", p.Line, p.Col)
}

func (c *Compiler) compileAssignTarget(target ast.Expression) {
	switch t := target.(type) {
	case *ast.Identifier:
		symbol := c.resolveOrDefine(t.Value)
		c.storeSymbol(symbol, t.Value)
	case *ast.TupleLiteral:
		c.emit(bytecode.OpUnpackSequence, len(t.Elements))
		for _, el := range t.Elements {
			c.compileAssignTarget(el)
		}
	case *ast.ListLiteral:
		c.emit(bytecode.OpUnpackSequence, len(t.Elements))
		for _, el := range t.Elements {
			c.compileAssignTarget(el)
		}
	case *ast.IndexExpression:
		tmpName := fmt.Sprintf("__unpack_tmp_%d", len(c.currentInstructions()))
		tmpSym := c.symbolTable.Define(tmpName)
		c.storeSymbol(tmpSym, tmpName)
		_ = c.Compile(t.Left)
		_ = c.Compile(t.Index)
		c.loadSymbol(tmpSym)
		c.emit(bytecode.OpSetIndex)
	case *ast.AttributeExpression:
		tmpName := fmt.Sprintf("__unpack_tmp_%d", len(c.currentInstructions()))
		tmpSym := c.symbolTable.Define(tmpName)
		c.storeSymbol(tmpSym, tmpName)
		_ = c.Compile(t.Object)
		c.loadSymbol(tmpSym)
		nameIdx := c.addName(t.Attribute)
		c.emit(bytecode.OpSetAttr, nameIdx)
	case *ast.SliceExpression:
		tmpName := fmt.Sprintf("__unpack_tmp_%d", len(c.currentInstructions()))
		tmpSym := c.symbolTable.Define(tmpName)
		c.storeSymbol(tmpSym, tmpName)
		_ = c.Compile(t.Left)
		if t.Start != nil {
			_ = c.Compile(t.Start)
		} else {
			c.emit(bytecode.OpNone)
		}
		if t.End != nil {
			_ = c.Compile(t.End)
		} else {
			c.emit(bytecode.OpNone)
		}
		if t.Step != nil {
			_ = c.Compile(t.Step)
		} else {
			c.emit(bytecode.OpNone)
		}
		c.loadSymbol(tmpSym)
		c.emit(bytecode.OpSetSlice)
	default:
		if ident, ok := target.(*ast.Identifier); ok {
			symbol := c.resolveOrDefine(ident.Value)
			c.storeSymbol(symbol, ident.Value)
		}
	}
}

func (c *Compiler) compileAssignToTarget(tgt ast.Expression, val ast.Expression) error {
	switch t := tgt.(type) {
	case *ast.Identifier:
		if err := c.Compile(val); err != nil {
			return err
		}
		symbol := c.resolveOrDefine(t.Value)
		c.storeSymbol(symbol, t.Value)
	case *ast.AttributeExpression:
		if err := c.Compile(t.Object); err != nil {
			return err
		}
		if err := c.Compile(val); err != nil {
			return err
		}
		nameIdx := c.addName(t.Attribute)
		c.emit(bytecode.OpSetAttr, nameIdx)
	case *ast.IndexExpression:
		if err := c.Compile(t.Left); err != nil {
			return err
		}
		if err := c.Compile(t.Index); err != nil {
			return err
		}
		if err := c.Compile(val); err != nil {
			return err
		}
		c.emit(bytecode.OpSetIndex)
	case *ast.SliceExpression:
		if err := c.Compile(t.Left); err != nil {
			return err
		}
		if t.Start != nil {
			if err := c.Compile(t.Start); err != nil {
				return err
			}
		} else {
			c.emit(bytecode.OpNone)
		}
		if t.End != nil {
			if err := c.Compile(t.End); err != nil {
				return err
			}
		} else {
			c.emit(bytecode.OpNone)
		}
		if t.Step != nil {
			if err := c.Compile(t.Step); err != nil {
				return err
			}
		} else {
			c.emit(bytecode.OpNone)
		}
		if err := c.Compile(val); err != nil {
			return err
		}
		c.emit(bytecode.OpSetSlice)
	default:
		if err := c.Compile(val); err != nil {
			return err
		}
		c.compileAssignTarget(tgt)
	}
	return nil
}

func (c *Compiler) emitAugmentedOp(op string) {
	switch op {
	case "+":
		c.emit(bytecode.OpAdd)
	case "-":
		c.emit(bytecode.OpSub)
	case "*":
		c.emit(bytecode.OpMul)
	case "/":
		c.emit(bytecode.OpDiv)
	case "//":
		c.emit(bytecode.OpFloorDiv)
	case "%":
		c.emit(bytecode.OpMod)
	case "**":
		c.emit(bytecode.OpPow)
	case "&":
		c.emit(bytecode.OpBitAnd)
	case "|":
		c.emit(bytecode.OpBitOr)
	case "^":
		c.emit(bytecode.OpBitXor)
	case "<<":
		c.emit(bytecode.OpLShift)
	case ">>":
		c.emit(bytecode.OpRShift)
	}
}

func (c *Compiler) resolveOrDefine(name string) Symbol {
	if c.symbolTable.globalForced[name] {
		return c.symbolTable.Define(name)
	}
	if sym, ok := c.symbolTable.store[name]; ok && sym.Scope != BuiltinScope {
		return sym
	}
	return c.symbolTable.Define(name)
}

func (c *Compiler) loadSymbol(s Symbol) {
	switch s.Scope {
	case GlobalScope:
		nameIdx := c.addName(s.Name)
		c.emit(bytecode.OpGetGlobal, nameIdx)
	case LocalScope:
		c.emit(bytecode.OpGetLocal, s.Index)
	case BuiltinScope:
		c.emit(bytecode.OpGetBuiltin, s.Index)
	case FreeScope:
		c.emit(bytecode.OpGetFree, s.Index)
	case FunctionScope:
		c.emit(bytecode.OpGetGlobal, c.addName(s.Name))
	}
}

func (c *Compiler) storeSymbol(s Symbol, name string) {
	switch s.Scope {
	case GlobalScope:
		nameIdx := c.addName(name)
		c.emit(bytecode.OpSetGlobal, nameIdx)
	case LocalScope:
		c.emit(bytecode.OpSetLocal, s.Index)
	case FreeScope:
		c.emit(bytecode.OpSetFree, s.Index)
	default:
		nameIdx := c.addName(name)
		c.emit(bytecode.OpSetGlobal, nameIdx)
	}
}

func isTerminatingStatement(stmt ast.Statement) bool {
	if stmt == nil {
		return false
	}
	switch stmt.(type) {
	case *ast.ReturnStatement, *ast.BreakStatement, *ast.ContinueStatement, *ast.RaiseStatement:
		return true
	default:
		return false
	}
}

func containsYield(node ast.Node) bool {
	if node == nil {
		return false
	}
	switch n := node.(type) {
	case *ast.YieldExpression:
		return true
	case *ast.BlockStatement:
		if n == nil {
			return false
		}
		for _, s := range n.Statements {
			if containsYield(s) {
				return true
			}
		}
	case *ast.ExpressionStatement:
		if n == nil {
			return false
		}
		return containsYield(n.Expression)
	case *ast.IfStatement:
		if n == nil {
			return false
		}
		if containsYield(n.Condition) || containsYield(n.Consequence) || containsYield(n.Alternative) {
			return true
		}
		for _, elif := range n.Elifs {
			if containsYield(elif.Condition) || containsYield(elif.Consequence) {
				return true
			}
		}
	case *ast.WhileStatement:
		if n == nil {
			return false
		}
		return containsYield(n.Condition) || containsYield(n.Body) || containsYield(n.ElseBody)
	case *ast.ForInStatement:
		if n == nil {
			return false
		}
		return containsYield(n.Iterable) || containsYield(n.Body) || containsYield(n.ElseBody)
	case *ast.TryExceptStatement:
		if n == nil {
			return false
		}
		if containsYield(n.Body) || containsYield(n.ElseBody) || containsYield(n.FinallyBody) {
			return true
		}
		for _, h := range n.Handlers {
			if containsYield(h.Body) {
				return true
			}
		}
	case *ast.BinaryExpression:
		if n == nil {
			return false
		}
		return containsYield(n.Left) || containsYield(n.Right)
	case *ast.UnaryExpression:
		if n == nil {
			return false
		}
		return containsYield(n.Right)
	case *ast.CallExpression:
		if n == nil {
			return false
		}
		if containsYield(n.Function) {
			return true
		}
		for _, a := range n.Arguments {
			if containsYield(a) {
				return true
			}
		}
	case *ast.AssignStatement:
		if n == nil {
			return false
		}
		return containsYield(n.Value)
	case *ast.ReturnStatement:
		if n == nil {
			return false
		}
		return containsYield(n.Value)
	}
	return false
}

func (c *Compiler) lastInstructionIs(op bytecode.Opcode) bool {
	if len(c.currentInstructions()) == 0 {
		return false
	}
	return c.scopes[c.scopeIndex].lastInstruction.Opcode == op
}

func isSequenceWithWildcard(pattern ast.Expression) ([]ast.Expression, bool) {
	var elements []ast.Expression
	switch p := pattern.(type) {
	case *ast.TupleLiteral:
		elements = p.Elements
	case *ast.ListLiteral:
		elements = p.Elements
	default:
		return nil, false
	}
	hasWildcard := false
	for _, el := range elements {
		if id, ok := el.(*ast.Identifier); ok && (id.Value == "_" || id.Value == "case") {
			hasWildcard = true
			break
		}
	}
	if hasWildcard {
		return elements, true
	}
	return nil, false
}
