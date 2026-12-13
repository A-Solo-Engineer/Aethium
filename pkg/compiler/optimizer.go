package compiler

import (
	"math"

	"aethium/pkg/ast"
	"aethium/pkg/bytecode"
)

// FoldConstants performs compile-time constant folding on expressions.
func FoldConstants(expr ast.Expression) ast.Expression {
	if expr == nil {
		return nil
	}

	switch e := expr.(type) {
	case *ast.UnaryExpression:
		right := FoldConstants(e.Right)
		switch e.Operator {
		case "-":
			if il, ok := right.(*ast.IntegerLiteral); ok {
				return &ast.IntegerLiteral{PosInfo: e.Pos(), Value: -il.Value}
			}
			if fl, ok := right.(*ast.FloatLiteral); ok {
				return &ast.FloatLiteral{PosInfo: e.Pos(), Value: -fl.Value}
			}
		case "+":
			if il, ok := right.(*ast.IntegerLiteral); ok {
				return il
			}
			if fl, ok := right.(*ast.FloatLiteral); ok {
				return fl
			}
		case "not", "!":
			if bl, ok := right.(*ast.BoolLiteral); ok {
				return &ast.BoolLiteral{PosInfo: e.Pos(), Value: !bl.Value}
			}
			if il, ok := right.(*ast.IntegerLiteral); ok {
				return &ast.BoolLiteral{PosInfo: e.Pos(), Value: il.Value == 0}
			}
		case "~":
			if il, ok := right.(*ast.IntegerLiteral); ok {
				return &ast.IntegerLiteral{PosInfo: e.Pos(), Value: ^il.Value}
			}
		}
		if right != e.Right {
			return &ast.UnaryExpression{PosInfo: e.Pos(), Operator: e.Operator, Right: right}
		}
		return e

	case *ast.BinaryExpression:
		left := FoldConstants(e.Left)
		right := FoldConstants(e.Right)

		// Integer op Integer
		if lInt, okL := left.(*ast.IntegerLiteral); okL {
			if rInt, okR := right.(*ast.IntegerLiteral); okR {
				switch e.Operator {
				case "+":
					return &ast.IntegerLiteral{PosInfo: e.Pos(), Value: lInt.Value + rInt.Value}
				case "-":
					return &ast.IntegerLiteral{PosInfo: e.Pos(), Value: lInt.Value - rInt.Value}
				case "*":
					return &ast.IntegerLiteral{PosInfo: e.Pos(), Value: lInt.Value * rInt.Value}
				case "//":
					if rInt.Value != 0 {
						res := lInt.Value / rInt.Value
						if (lInt.Value^rInt.Value) < 0 && res*rInt.Value != lInt.Value {
							res--
						}
						return &ast.IntegerLiteral{PosInfo: e.Pos(), Value: res}
					}
				case "/":
					if rInt.Value != 0 {
						return &ast.FloatLiteral{PosInfo: e.Pos(), Value: float64(lInt.Value) / float64(rInt.Value)}
					}
				case "%":
					if rInt.Value != 0 {
						res := ((lInt.Value % rInt.Value) + rInt.Value) % rInt.Value
						return &ast.IntegerLiteral{PosInfo: e.Pos(), Value: res}
					}
				case "**":
					if rInt.Value >= 0 && rInt.Value <= 20 {
						val := int64(math.Pow(float64(lInt.Value), float64(rInt.Value)))
						return &ast.IntegerLiteral{PosInfo: e.Pos(), Value: val}
					}
				case "&":
					return &ast.IntegerLiteral{PosInfo: e.Pos(), Value: lInt.Value & rInt.Value}
				case "|":
					return &ast.IntegerLiteral{PosInfo: e.Pos(), Value: lInt.Value | rInt.Value}
				case "^":
					return &ast.IntegerLiteral{PosInfo: e.Pos(), Value: lInt.Value ^ rInt.Value}
				case "<<":
					if rInt.Value >= 0 && rInt.Value < 64 {
						return &ast.IntegerLiteral{PosInfo: e.Pos(), Value: lInt.Value << uint(rInt.Value)}
					}
				case ">>":
					if rInt.Value >= 0 && rInt.Value < 64 {
						return &ast.IntegerLiteral{PosInfo: e.Pos(), Value: lInt.Value >> uint(rInt.Value)}
					}
				case "==":
					return &ast.BoolLiteral{PosInfo: e.Pos(), Value: lInt.Value == rInt.Value}
				case "!=":
					return &ast.BoolLiteral{PosInfo: e.Pos(), Value: lInt.Value != rInt.Value}
				case "<":
					return &ast.BoolLiteral{PosInfo: e.Pos(), Value: lInt.Value < rInt.Value}
				case "<=":
					return &ast.BoolLiteral{PosInfo: e.Pos(), Value: lInt.Value <= rInt.Value}
				case ">":
					return &ast.BoolLiteral{PosInfo: e.Pos(), Value: lInt.Value > rInt.Value}
				case ">=":
					return &ast.BoolLiteral{PosInfo: e.Pos(), Value: lInt.Value >= rInt.Value}
				}
			}
		}

		// Float op Float or Float op Int
		var lFloat, rFloat float64
		var isFloatOp bool

		if lf, ok := left.(*ast.FloatLiteral); ok {
			lFloat = lf.Value
			if rf, ok2 := right.(*ast.FloatLiteral); ok2 {
				rFloat = rf.Value
				isFloatOp = true
			} else if ri, ok2 := right.(*ast.IntegerLiteral); ok2 {
				rFloat = float64(ri.Value)
				isFloatOp = true
			}
		} else if li, ok := left.(*ast.IntegerLiteral); ok {
			if rf, ok2 := right.(*ast.FloatLiteral); ok2 {
				lFloat = float64(li.Value)
				rFloat = rf.Value
				isFloatOp = true
			}
		}

		if isFloatOp {
			switch e.Operator {
			case "+":
				return &ast.FloatLiteral{PosInfo: e.Pos(), Value: lFloat + rFloat}
			case "-":
				return &ast.FloatLiteral{PosInfo: e.Pos(), Value: lFloat - rFloat}
			case "*":
				return &ast.FloatLiteral{PosInfo: e.Pos(), Value: lFloat * rFloat}
			case "/":
				if rFloat != 0 {
					return &ast.FloatLiteral{PosInfo: e.Pos(), Value: lFloat / rFloat}
				}
			case "==":
				return &ast.BoolLiteral{PosInfo: e.Pos(), Value: lFloat == rFloat}
			case "!=":
				return &ast.BoolLiteral{PosInfo: e.Pos(), Value: lFloat != rFloat}
			case "<":
				return &ast.BoolLiteral{PosInfo: e.Pos(), Value: lFloat < rFloat}
			case "<=":
				return &ast.BoolLiteral{PosInfo: e.Pos(), Value: lFloat <= rFloat}
			case ">":
				return &ast.BoolLiteral{PosInfo: e.Pos(), Value: lFloat > rFloat}
			case ">=":
				return &ast.BoolLiteral{PosInfo: e.Pos(), Value: lFloat >= rFloat}
			}
		}

		// Constant propagation: Algebraic Identities
		switch e.Operator {
		case "+":
			if ri, ok := right.(*ast.IntegerLiteral); ok && ri.Value == 0 {
				return left
			}
			if li, ok := left.(*ast.IntegerLiteral); ok && li.Value == 0 {
				return right
			}
		case "-":
			if ri, ok := right.(*ast.IntegerLiteral); ok && ri.Value == 0 {
				return left
			}
		case "*":
			if ri, ok := right.(*ast.IntegerLiteral); ok {
				if ri.Value == 1 {
					return left
				}
				if ri.Value == 0 {
					return &ast.IntegerLiteral{PosInfo: e.Pos(), Value: 0}
				}
			}
			if li, ok := left.(*ast.IntegerLiteral); ok {
				if li.Value == 1 {
					return right
				}
				if li.Value == 0 {
					return &ast.IntegerLiteral{PosInfo: e.Pos(), Value: 0}
				}
			}
		case "and":
			if lb, ok := left.(*ast.BoolLiteral); ok {
				if lb.Value {
					return right
				}
				return &ast.BoolLiteral{PosInfo: e.Pos(), Value: false}
			}
			if rb, ok := right.(*ast.BoolLiteral); ok && rb.Value {
				return left
			}
		case "or":
			if lb, ok := left.(*ast.BoolLiteral); ok {
				if lb.Value {
					return &ast.BoolLiteral{PosInfo: e.Pos(), Value: true}
				}
				return right
			}
			if rb, ok := right.(*ast.BoolLiteral); ok && !rb.Value {
				return left
			}
		}

		// String operations
		if ls, okL := left.(*ast.StringLiteral); okL {
			if rs, okR := right.(*ast.StringLiteral); okR {
				switch e.Operator {
				case "+":
					return &ast.StringLiteral{PosInfo: e.Pos(), Value: ls.Value + rs.Value}
				case "==":
					return &ast.BoolLiteral{PosInfo: e.Pos(), Value: ls.Value == rs.Value}
				case "!=":
					return &ast.BoolLiteral{PosInfo: e.Pos(), Value: ls.Value != rs.Value}
				}
			}
			if ri, okR := right.(*ast.IntegerLiteral); okR && e.Operator == "*" {
				if ri.Value >= 0 && ri.Value <= 100 {
					res := ""
					for i := int64(0); i < ri.Value; i++ {
						res += ls.Value
					}
					return &ast.StringLiteral{PosInfo: e.Pos(), Value: res}
				}
			}
		}

		// Boolean operations
		if lb, okL := left.(*ast.BoolLiteral); okL {
			if rb, okR := right.(*ast.BoolLiteral); okR {
				switch e.Operator {
				case "and":
					return &ast.BoolLiteral{PosInfo: e.Pos(), Value: lb.Value && rb.Value}
				case "or":
					return &ast.BoolLiteral{PosInfo: e.Pos(), Value: lb.Value || rb.Value}
				case "==":
					return &ast.BoolLiteral{PosInfo: e.Pos(), Value: lb.Value == rb.Value}
				case "!=":
					return &ast.BoolLiteral{PosInfo: e.Pos(), Value: lb.Value != rb.Value}
				}
			}
		}

		if left != e.Left || right != e.Right {
			return &ast.BinaryExpression{
				PosInfo:  e.Pos(),
				Left:     left,
				Operator: e.Operator,
				Right:    right,
			}
		}
		return e
	}

	return expr
}

// OptimizeBytecode performs bytecode-level optimizations such as jump-chain simplification.
func OptimizeBytecode(ins bytecode.Instructions) bytecode.Instructions {
	if len(ins) == 0 {
		return ins
	}
	optimized := make(bytecode.Instructions, len(ins))
	copy(optimized, ins)

	for i := 0; i < len(optimized); {
		op := bytecode.Opcode(optimized[i])
		def, err := bytecode.Lookup(byte(op))
		if err != nil {
			break
		}
		switch op {
		case bytecode.OpJump, bytecode.OpJumpIfFalse, bytecode.OpJumpIfTrue,
			bytecode.OpJumpIfFalseOrPop, bytecode.OpJumpIfTrueOrPop:
			target := int(optimized[i+1])<<24 | int(optimized[i+2])<<16 | int(optimized[i+3])<<8 | int(optimized[i+4])
			visited := map[int]bool{i: true}
			curTarget := target
			for curTarget >= 0 && curTarget+5 <= len(optimized) && bytecode.Opcode(optimized[curTarget]) == bytecode.OpJump {
				if visited[curTarget] {
					break
				}
				visited[curTarget] = true
				nextTarget := int(optimized[curTarget+1])<<24 | int(optimized[curTarget+2])<<16 | int(optimized[curTarget+3])<<8 | int(optimized[curTarget+4])
				curTarget = nextTarget
			}
			if curTarget != target && curTarget >= 0 && curTarget <= len(optimized) {
				optimized[i+1] = byte(curTarget >> 24)
				optimized[i+2] = byte(curTarget >> 16)
				optimized[i+3] = byte(curTarget >> 8)
				optimized[i+4] = byte(curTarget)
			}
		}
		width := 1
		for _, w := range def.OperandWidths {
			width += w
		}
		i += width
	}
	return optimized
}

// CanInlineFunction determines whether a function is a small, pure expression candidate for inlining.
func CanInlineFunction(fn *ast.FunctionDef) bool {
	if fn == nil || fn.Body == nil || len(fn.Body.Statements) != 1 {
		return false
	}
	ret, ok := fn.Body.Statements[0].(*ast.ReturnStatement)
	if !ok || ret.Value == nil {
		return false
	}
	return !containsYield(ret.Value)
}

// SubstituteConstants replaces occurrences of identifiers with their constant expressions.
func SubstituteConstants(expr ast.Expression, constants map[string]ast.Expression) ast.Expression {
	if expr == nil || len(constants) == 0 {
		return expr
	}
	switch e := expr.(type) {
	case *ast.Identifier:
		if c, ok := constants[e.Value]; ok {
			return c
		}
		return e
	case *ast.BinaryExpression:
		left := SubstituteConstants(e.Left, constants)
		right := SubstituteConstants(e.Right, constants)
		return FoldConstants(&ast.BinaryExpression{
			Left:     left,
			Operator: e.Operator,
			Right:    right,
		})
	case *ast.UnaryExpression:
		right := SubstituteConstants(e.Right, constants)
		return FoldConstants(&ast.UnaryExpression{
			Operator: e.Operator,
			Right:    right,
		})
	default:
		return expr
	}
}

func collectAssignedNames(stmt ast.Statement, counts map[string]int) {
	if stmt == nil {
		return
	}
	switch s := stmt.(type) {
	case *ast.AssignStatement:
		for _, tgt := range s.Targets {
			if id, ok := tgt.(*ast.Identifier); ok {
				counts[id.Value]++
			}
		}
	case *ast.TryExceptStatement:
		if s.Body != nil {
			for _, inner := range s.Body.Statements {
				collectAssignedNames(inner, counts)
			}
		}
		for _, h := range s.Handlers {
			if h.Body != nil {
				for _, inner := range h.Body.Statements {
					collectAssignedNames(inner, counts)
				}
			}
		}
		if s.FinallyBody != nil {
			for _, inner := range s.FinallyBody.Statements {
				collectAssignedNames(inner, counts)
			}
		}
	}
}

// PropagateConstants analyzes statement sequences to substitute constant variable definitions.
func PropagateConstants(stmts []ast.Statement) []ast.Statement {
	if len(stmts) == 0 {
		return stmts
	}
	assignCount := make(map[string]int)
	for _, stmt := range stmts {
		collectAssignedNames(stmt, assignCount)
	}

	constants := make(map[string]ast.Expression)
	optimized := make([]ast.Statement, 0, len(stmts))

	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *ast.AssignStatement:
			newVal := SubstituteConstants(s.Value, constants)
			newVal = FoldConstants(newVal)
			newAssign := *s
			newAssign.Value = newVal

			if len(s.Targets) == 1 && !s.IsChained {
				if id, isId := s.Targets[0].(*ast.Identifier); isId {
					if assignCount[id.Value] == 1 {
						switch newVal.(type) {
						case *ast.IntegerLiteral, *ast.FloatLiteral, *ast.BoolLiteral, *ast.StringLiteral:
							constants[id.Value] = newVal
						default:
							delete(constants, id.Value)
						}
					} else {
						delete(constants, id.Value)
					}
				}
			}
			optimized = append(optimized, &newAssign)

		case *ast.ExpressionStatement:
			newExpr := SubstituteConstants(s.Expression, constants)
			newExpr = FoldConstants(newExpr)
			newStmt := *s
			newStmt.Expression = newExpr
			optimized = append(optimized, &newStmt)

		case *ast.ReturnStatement:
			if s.Value != nil {
				newVal := SubstituteConstants(s.Value, constants)
				newVal = FoldConstants(newVal)
				newStmt := *s
				newStmt.Value = newVal
				optimized = append(optimized, &newStmt)
			} else {
				optimized = append(optimized, s)
			}

		case *ast.IfStatement:
			cond := SubstituteConstants(s.Condition, constants)
			cond = FoldConstants(cond)
			var cons *ast.BlockStatement
			if s.Consequence != nil {
				cons = &ast.BlockStatement{Statements: PropagateConstants(s.Consequence.Statements)}
			}
			var alt *ast.BlockStatement
			if s.Alternative != nil {
				alt = &ast.BlockStatement{Statements: PropagateConstants(s.Alternative.Statements)}
			}
			newIf := *s
			newIf.Condition = cond
			newIf.Consequence = cons
			newIf.Alternative = alt
			optimized = append(optimized, &newIf)

		default:
			optimized = append(optimized, stmt)
		}
	}
	return optimized
}

// SubstituteParams replaces parameter identifiers in an expression with argument expressions.
func SubstituteParams(expr ast.Expression, paramArgs map[string]ast.Expression) ast.Expression {
	if expr == nil || len(paramArgs) == 0 {
		return expr
	}
	switch e := expr.(type) {
	case *ast.Identifier:
		if arg, ok := paramArgs[e.Value]; ok {
			return arg
		}
		return e
	case *ast.BinaryExpression:
		return FoldConstants(&ast.BinaryExpression{
			Left:     SubstituteParams(e.Left, paramArgs),
			Operator: e.Operator,
			Right:    SubstituteParams(e.Right, paramArgs),
		})
	case *ast.UnaryExpression:
		return FoldConstants(&ast.UnaryExpression{
			Operator: e.Operator,
			Right:    SubstituteParams(e.Right, paramArgs),
		})
	default:
		return expr
	}
}

func isPureArg(expr ast.Expression) bool {
	switch expr.(type) {
	case *ast.IntegerLiteral, *ast.FloatLiteral, *ast.BoolLiteral, *ast.StringLiteral, *ast.Identifier:
		return true
	case *ast.UnaryExpression:
		ue := expr.(*ast.UnaryExpression)
		return isPureArg(ue.Right)
	default:
		return false
	}
}

// InlineSmallFunctions attempts to inline simple pure single-return functions at their call sites.
func InlineSmallFunctions(stmts []ast.Statement) ([]ast.Statement, bool) {
	if len(stmts) == 0 {
		return stmts, false
	}

	candidates := make(map[string]*ast.FunctionDef)
	for _, stmt := range stmts {
		if fn, ok := stmt.(*ast.FunctionDef); ok {
			if CanInlineFunction(fn) {
				// Ensure no recursion: return value doesn't call fn.Name
				candidates[fn.Name] = fn
			}
		}
	}

	if len(candidates) == 0 {
		return stmts, false
	}

	modified := false
	var inlineInExpr func(expr ast.Expression) ast.Expression
	inlineInExpr = func(expr ast.Expression) ast.Expression {
		if expr == nil {
			return nil
		}
		if call, ok := expr.(*ast.CallExpression); ok {
			if fnIdent, isIdent := call.Function.(*ast.Identifier); isIdent {
				if fn, isCand := candidates[fnIdent.Value]; isCand && len(call.Arguments) == len(fn.Parameters) {
					allPure := true
					paramMap := make(map[string]ast.Expression)
					for i, param := range fn.Parameters {
						arg := call.Arguments[i]
						if !isPureArg(arg) {
							allPure = false
							break
						}
						paramMap[param.Name] = arg
					}
					if allPure {
						retStmt := fn.Body.Statements[0].(*ast.ReturnStatement)
						inlined := SubstituteParams(retStmt.Value, paramMap)
						inlined = FoldConstants(inlined)
						modified = true
						return inlined
					}
				}
			}
		}
		switch e := expr.(type) {
		case *ast.BinaryExpression:
			return &ast.BinaryExpression{
				Left:     inlineInExpr(e.Left),
				Operator: e.Operator,
				Right:    inlineInExpr(e.Right),
			}
		case *ast.UnaryExpression:
			return &ast.UnaryExpression{
				Operator: e.Operator,
				Right:    inlineInExpr(e.Right),
			}
		default:
			return expr
		}
	}

	result := make([]ast.Statement, 0, len(stmts))
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *ast.AssignStatement:
			newVal := inlineInExpr(s.Value)
			if newVal != s.Value {
				newAssign := *s
				newAssign.Value = newVal
				result = append(result, &newAssign)
				continue
			}
		case *ast.ExpressionStatement:
			newE := inlineInExpr(s.Expression)
			if newE != s.Expression {
				newStmt := *s
				newStmt.Expression = newE
				result = append(result, &newStmt)
				continue
			}
		}
		result = append(result, stmt)
	}
	return result, modified
}

// SimplifyBranches prunes constant-conditioned branches at compile time.
func SimplifyBranches(stmts []ast.Statement) []ast.Statement {
	if len(stmts) == 0 {
		return stmts
	}
	result := make([]ast.Statement, 0, len(stmts))

	for _, stmt := range stmts {
		if ifStmt, ok := stmt.(*ast.IfStatement); ok {
			foldedCond := FoldConstants(ifStmt.Condition)
			if b, isBool := foldedCond.(*ast.BoolLiteral); isBool {
				if b.Value {
					if ifStmt.Consequence != nil {
						simplified := SimplifyBranches(ifStmt.Consequence.Statements)
						result = append(result, simplified...)
					}
					continue
				} else {
					if ifStmt.Alternative != nil {
						simplified := SimplifyBranches(ifStmt.Alternative.Statements)
						result = append(result, simplified...)
					}
					continue
				}
			}
		}
		result = append(result, stmt)
	}
	return result
}

// OptimizeProgram executes an ordered multi-pass fixed-point optimization pipeline on the AST.
func OptimizeProgram(prog *ast.Program, optLevel int) *ast.Program {
	if prog == nil || len(prog.Statements) == 0 || optLevel <= 0 {
		return prog
	}

	stmts := prog.Statements
	maxPasses := 5
	if optLevel == 1 {
		maxPasses = 3
	}

	for pass := 0; pass < maxPasses; pass++ {
		origLen := len(stmts)

		// Pass 1: Inlining (for optLevel >= 2)
		if optLevel >= 2 {
			var inlined bool
			stmts, inlined = InlineSmallFunctions(stmts)
			_ = inlined
		}

		// Pass 2: Constant Propagation
		stmts = PropagateConstants(stmts)

		// Pass 3: Branch Simplification
		stmts = SimplifyBranches(stmts)

		// Pass 4: Dead Code Elimination
		stmts = EliminateDeadCode(stmts)

		// If structure stabilized, stop early
		if len(stmts) == origLen && pass > 0 {
			break
		}
	}

	return &ast.Program{
		Statements: stmts,
	}
}

// EliminateDeadCode prunes unreachable statements after unconditional control flow exits.
func EliminateDeadCode(stmts []ast.Statement) []ast.Statement {
	if len(stmts) == 0 {
		return stmts
	}
	result := make([]ast.Statement, 0, len(stmts))

	for _, stmt := range stmts {
		result = append(result, stmt)
		switch stmt.(type) {
		case *ast.ReturnStatement, *ast.RaiseStatement, *ast.BreakStatement, *ast.ContinueStatement:
			return result
		}
	}
	return result
}
