package ast

import (
	"aethium/pkg/token"
	"testing"
)

func TestASTNodeRepresentations(t *testing.T) {
	pos := token.Pos{Line: 1, Col: 1, File: "test.aeth"}

	ident := &Identifier{PosInfo: pos, Value: "x"}
	if ident.Pos() != pos || ident.String() != "x" {
		t.Errorf("unexpected identifier: %v", ident)
	}

	intLit := &IntegerLiteral{PosInfo: pos, Value: 42}
	if intLit.Pos() != pos || intLit.String() != "42" {
		t.Errorf("unexpected int lit: %v", intLit)
	}

	boolLit := &BoolLiteral{PosInfo: pos, Value: true}
	if boolLit.Pos() != pos || boolLit.String() != "True" {
		t.Errorf("unexpected bool lit: %v", boolLit)
	}

	binary := &BinaryExpression{
		PosInfo:  pos,
		Left:     ident,
		Operator: "+",
		Right:    intLit,
	}
	if binary.String() != "(x + 42)" {
		t.Errorf("unexpected binary: %s", binary.String())
	}

	prog := &Program{
		Statements: []Statement{
			&ExpressionStatement{PosInfo: pos, Expression: binary},
		},
	}
	if prog.Pos() != pos || prog.String() != "(x + 42)\n" {
		t.Errorf("unexpected program: %s", prog.String())
	}
}
