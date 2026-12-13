// Package difftest generates random Aethium programs and asserts that every
// execution tier produces byte-identical output.
//
// The point is to catch semantic divergence between the interpreter and the
// JIT: a program that prints one thing with the JIT on and another with it off
// is a compiler bug, and this package finds those automatically.
package difftest

import (
	"fmt"
	"math/rand"
	"strings"
)

// Generator produces deterministic random programs from a seed.
type Generator struct {
	rng *rand.Rand
}

// NewGenerator returns a generator seeded with seed. The same seed always
// produces the same program, so a failing case is reproducible.
func NewGenerator(seed int64) *Generator {
	return &Generator{rng: rand.New(rand.NewSource(seed))}
}

// Program returns one generated program.
func (g *Generator) Program() string {
	var b strings.Builder
	b.WriteString("# generated differential test program\n")

	// A handful of integer globals with known initial values.
	nVars := 2 + g.rng.Intn(3)
	for i := 0; i < nVars; i++ {
		fmt.Fprintf(&b, "v%d = %d\n", i, g.rng.Intn(20)-10)
	}

	// A pure function over two integers.
	fmt.Fprintf(&b, "\ndef f(a, b):\n")
	b.WriteString(g.exprBlock("    ", 2))
	fmt.Fprintf(&b, "    return a %s b\n\n", g.arithOp())

	// A bounded loop that mutates the globals.
	iterations := 5 + g.rng.Intn(20)
	fmt.Fprintf(&b, "i = 0\nwhile i < %d:\n", iterations)
	fmt.Fprintf(&b, "    v0 = v0 + i * %d\n", g.rng.Intn(5)+1)
	if g.rng.Intn(2) == 0 {
		fmt.Fprintf(&b, "    if v0 %s %d:\n", g.cmpOp(), g.rng.Intn(10))
		fmt.Fprintf(&b, "        v1 = v1 - %d\n", g.rng.Intn(3)+1)
		b.WriteString("    else:\n")
		fmt.Fprintf(&b, "        v1 = v1 + %d\n", g.rng.Intn(3)+1)
	}
	b.WriteString("    i = i + 1\n\n")

	// A list accumulation loop.
	fmt.Fprintf(&b, "acc = []\nj = 0\nwhile j < %d:\n", 3+g.rng.Intn(8))
	fmt.Fprintf(&b, "    acc.append(f(j, %d))\n", g.rng.Intn(7)+1)
	b.WriteString("    j = j + 1\n\n")

	// A dict built from the list.
	b.WriteString("d = {}\nk = 0\nwhile k < len(acc):\n")
	b.WriteString("    d[k] = acc[k]\n    k = k + 1\n\n")

	// Deterministic summary output.
	b.WriteString("total = 0\nfor key in d:\n    total = total + d[key]\n")
	b.WriteString("print(v0)\nprint(v1)\nprint(total)\nprint(len(acc))\n")
	return b.String()
}

// exprBlock emits a small chain of local arithmetic statements.
func (g *Generator) exprBlock(indent string, n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "%st%d = a %s %d\n", indent, i, g.arithOp(), g.rng.Intn(9)+1)
	}
	return b.String()
}

func (g *Generator) arithOp() string {
	ops := []string{"+", "-", "*"}
	return ops[g.rng.Intn(len(ops))]
}

func (g *Generator) cmpOp() string {
	ops := []string{"<", ">", "<=", ">=", "==", "!="}
	return ops[g.rng.Intn(len(ops))]
}
