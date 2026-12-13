package lexer

import (
	"testing"

	"aethium/pkg/token"
)

func FuzzLexer(f *testing.F) {
	seeds := []string{
		"x = 10\n",
		"def add(a, b):\n    return a + b\n",
		"if x < y:\n    print(f\"Result: {x}\")\n",
		"\"unterminated string",
		"# single line comment\n",
		"x = 0x1A + 0b1010 * 1e-4\n",
		"'''multi\nline\nstring'''\n",
		"invalid @ # $ characters",
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, input string) {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("panic in lexer for input %q: %v", input, r)
			}
		}()
		l := New("fuzz.aeth", input)
		count := 0
		for {
			tok := l.NextToken()
			count++
			if tok.Type == token.EOF || count > 100000 {
				break
			}
		}
	})
}
