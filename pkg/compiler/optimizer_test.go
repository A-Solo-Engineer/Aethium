package compiler

import (
	"testing"

	"aethium/pkg/ast"
	"aethium/pkg/lexer"
	"aethium/pkg/parser"
)

func TestConstantFolding(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"1 + 2 * 3", "7"},
		{"10 - 4 // 2", "8"},
		{"2 ** 3", "8"},
		{"'hello ' + 'world'", "\"hello world\""},
		{"'abc' * 3", "\"abcabcabc\""},
		{"True and False", "False"},
		{"True or False", "True"},
		{"10 > 5", "True"},
		{"- -5", "5"},
		{"not True", "False"},
		{"~0", "-1"},
	}

	for _, tt := range tests {
		l := lexer.New("test.aeth", tt.input)
		p := parser.New(l)
		prog := p.ParseProgram()
		if len(p.Errors()) > 0 {
			t.Fatalf("parser error on %q: %v", tt.input, p.Errors())
		}

		exprStmt, ok := prog.Statements[0].(*ast.ExpressionStatement)
		if !ok {
			t.Fatalf("expected ExpressionStatement for %q", tt.input)
		}

		folded := FoldConstants(exprStmt.Expression)
		if folded.String() != tt.expected {
			t.Errorf("FoldConstants(%q) = %s; want %s", tt.input, folded.String(), tt.expected)
		}
	}
}

func TestCanInlineFunction(t *testing.T) {
	fn := &ast.FunctionDef{
		Name: "tiny",
		Body: &ast.BlockStatement{
			Statements: []ast.Statement{
				&ast.ReturnStatement{
					Value: &ast.IntegerLiteral{Value: 42},
				},
			},
		},
	}
	if !CanInlineFunction(fn) {
		t.Errorf("expected CanInlineFunction to return true for pure return statement")
	}

	// Function with multiple statements cannot be inlined
	fnMulti := &ast.FunctionDef{
		Name: "multi",
		Body: &ast.BlockStatement{
			Statements: []ast.Statement{
				&ast.AssignStatement{
					Targets: []ast.Expression{&ast.Identifier{Value: "x"}},
					Value:   &ast.IntegerLiteral{Value: 1},
				},
				&ast.ReturnStatement{
					Value: &ast.Identifier{Value: "x"},
				},
			},
		},
	}
	if CanInlineFunction(fnMulti) {
		t.Errorf("expected CanInlineFunction to return false for multi-statement function")
	}
}

func TestOptimizerBranchSimplificationAndDCE(t *testing.T) {
	stmts := []ast.Statement{
		&ast.IfStatement{
			Condition: &ast.BoolLiteral{Value: true},
			Consequence: &ast.BlockStatement{
				Statements: []ast.Statement{
					&ast.ReturnStatement{Value: &ast.IntegerLiteral{Value: 100}},
					&ast.ExpressionStatement{Expression: &ast.IntegerLiteral{Value: 999}},
				},
			},
			Alternative: &ast.BlockStatement{
				Statements: []ast.Statement{
					&ast.ReturnStatement{Value: &ast.IntegerLiteral{Value: 200}},
				},
			},
		},
	}

	simplified := SimplifyBranches(stmts)
	if len(simplified) != 2 {
		t.Fatalf("expected 2 statements after branch simplification, got %d", len(simplified))
	}

	dce := EliminateDeadCode(simplified)
	if len(dce) != 1 {
		t.Fatalf("expected 1 statement after dead-code elimination, got %d", len(dce))
	}
	ret, ok := dce[0].(*ast.ReturnStatement)
	if !ok {
		t.Fatalf("expected ReturnStatement, got %T", dce[0])
	}
	intLit, ok := ret.Value.(*ast.IntegerLiteral)
	if !ok || intLit.Value != 100 {
		t.Fatalf("expected return value 100, got %v", ret.Value)
	}
}

func TestOptimizerConstantPropagation(t *testing.T) {
	stmts := []ast.Statement{
		&ast.AssignStatement{
			Targets: []ast.Expression{&ast.Identifier{Value: "x"}},
			Value:   &ast.IntegerLiteral{Value: 10},
		},
		&ast.AssignStatement{
			Targets: []ast.Expression{&ast.Identifier{Value: "y"}},
			Value: &ast.BinaryExpression{
				Left:     &ast.Identifier{Value: "x"},
				Operator: "+",
				Right:    &ast.IntegerLiteral{Value: 5},
			},
		},
	}

	propagated := PropagateConstants(stmts)
	if len(propagated) != 2 {
		t.Fatalf("expected 2 statements, got %d", len(propagated))
	}
	assign2 := propagated[1].(*ast.AssignStatement)
	intLit, ok := assign2.Value.(*ast.IntegerLiteral)
	if !ok || intLit.Value != 15 {
		t.Fatalf("expected propagated constant 15 for y, got %v", assign2.Value)
	}
}

func TestOptimizerFixedPointPipeline(t *testing.T) {
	// x = 10
	// y = x + 5
	// if y > 12:
	//     return y * 2
	//     z = 999
	// else:
	//     return 0
	input := `
x = 10
y = x + 5
if y > 12:
    return y * 2
    z = 999
else:
    return 0
`
	l := lexer.New("test_opt.aeth", input)
	p := parser.New(l)
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("parser errors: %v", p.Errors())
	}

	optProg := OptimizeProgram(prog, 2)
	// The if branch folds to True because y is propagated as 15 and 15 > 12 is True.
	// Consequence return y * 2 folds to 30.
	// The dead code (z = 999) is eliminated.
	// The alternative is eliminated.
	hasReturn30 := false
	hasDeadCode := false
	for _, s := range optProg.Statements {
		if ret, ok := s.(*ast.ReturnStatement); ok {
			if il, isInt := ret.Value.(*ast.IntegerLiteral); isInt && il.Value == 30 {
				hasReturn30 = true
			}
		}
		if assign, ok := s.(*ast.AssignStatement); ok {
			if id, isId := assign.Targets[0].(*ast.Identifier); isId && id.Value == "z" {
				hasDeadCode = true
			}
		}
	}

	if !hasReturn30 {
		t.Fatalf("expected return 30 in optimized program")
	}
	if hasDeadCode {
		t.Fatalf("expected dead code z = 999 to be eliminated")
	}
}

func TestOptimizerFunctionInlining(t *testing.T) {
	input := `
def square(n):
    return n * n

ans = square(6)
`
	l := lexer.New("test_inline.aeth", input)
	p := parser.New(l)
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("parser errors: %v", p.Errors())
	}

	optProg := OptimizeProgram(prog, 2)
	inlinedAndFolded := false
	for _, s := range optProg.Statements {
		if assign, ok := s.(*ast.AssignStatement); ok {
			if id, isId := assign.Targets[0].(*ast.Identifier); isId && id.Value == "ans" {
				if il, isInt := assign.Value.(*ast.IntegerLiteral); isInt && il.Value == 36 {
					inlinedAndFolded = true
				}
			}
		}
	}

	if !inlinedAndFolded {
		t.Fatalf("expected square(6) to be inlined and folded to 36")
	}
}

func TestOptimizationRegressionReassignments(t *testing.T) {
	// If a variable is reassigned, it MUST NOT be erroneously constant-propagated!
	input := `
a = 1
a = 2
b = a + 3
`
	l := lexer.New("test_reassign.aeth", input)
	p := parser.New(l)
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatalf("parser errors: %v", p.Errors())
	}

	optProg := OptimizeProgram(prog, 1)
	// a is assigned twice, so assignCount[a] == 2. It must not be replaced with a = 1.
	assignB := optProg.Statements[2].(*ast.AssignStatement)
	bin, isBin := assignB.Value.(*ast.BinaryExpression)
	if !isBin {
		t.Fatalf("expected binary expression for b = a + 3, got %T", assignB.Value)
	}
	if id, ok := bin.Left.(*ast.Identifier); !ok || id.Value != "a" {
		t.Fatalf("expected left operand to remain identifier 'a', got %v", bin.Left)
	}
}
