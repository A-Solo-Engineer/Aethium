package token

import (
	"testing"
)

func TestTokenStringAndPos(t *testing.T) {
	p := Pos{Line: 10, Col: 5, File: "main.aeth"}
	if p.String() != "main.aeth:10:5" {
		t.Errorf("unexpected pos string: %s", p.String())
	}

	pNoFile := Pos{Line: 10, Col: 5}
	if pNoFile.String() != "10:5" {
		t.Errorf("unexpected pos string: %s", pNoFile.String())
	}

	tok := Token{Type: IDENT, Literal: "foo", Pos: p}
	expected := `Token(IDENT, "foo", main.aeth:10:5)`
	if tok.String() != expected {
		t.Errorf("expected %s, got %s", expected, tok.String())
	}
}

func TestLookupIdent(t *testing.T) {
	tests := []struct {
		ident    string
		expected TokenType
	}{
		{"def", DEF},
		{"class", CLASS},
		{"return", RETURN},
		{"async", ASYNC},
		{"await", AWAIT},
		{"go", GO},
		{"spawn", SPAWN},
		{"chan", CHAN},
		{"True", BOOL},
		{"False", BOOL},
		{"None", NONE},
		{"myVar", IDENT},
	}

	for _, tt := range tests {
		got := LookupIdent(tt.ident)
		if got != tt.expected {
			t.Errorf("LookupIdent(%q) = %s; want %s", tt.ident, got, tt.expected)
		}
	}
}
