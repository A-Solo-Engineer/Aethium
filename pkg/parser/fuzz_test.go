package parser

import (
    "runtime/debug"
    "testing"

    "aethium/pkg/lexer"
)

func FuzzParser(f *testing.F) {
    seeds := []string{
        "x = 10\n",
        "def fib(n):\n    if n <= 1: return n\n    return fib(n-1) + fib(n-2)\n",
        "class Point:\n    def __init__(self, x, y):\n        self.x = x\n        self.y = y\n",
        "try:\n    x = 1 / 0\nexcept Exception as e:\n    print(e)\n",
        "for i in [1, 2, 3]:\n    print(i)\n",
        "x = { 'a': 1, 'b': [2, 3, {'c': 4}] }\n",
        "(",
        "def",
        "class",
        "if : else:",
    }
    for _, s := range seeds {
        f.Add(s)
    }

    f.Fuzz(func(t *testing.T, input string) {
        defer func() {
            if r := recover(); r != nil {
                debug.PrintStack()
                t.Fatalf("panic in parser for input %q: %v", input, r)
            }
        }()
        l := lexer.New("fuzz.aeth", input)
        p := New(l)
        _ = p.ParseProgram()
    })
}
