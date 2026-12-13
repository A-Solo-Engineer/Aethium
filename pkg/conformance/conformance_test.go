// Package conformance maps each section of SPECIFICATION.md to executable
// tests, so a spec change without a matching test is visible in review.
package conformance

import (
	"bytes"
	"strings"
	"testing"

	"aethium/pkg/engine"
)

// Case is one specification clause and the program that exercises it.
type Case struct {
	// Section is the SPECIFICATION.md heading this case covers.
	Section string
	// Name is a short identifier for the clause.
	Name string
	// Source is the Aethium program.
	Source string
	// Want is the exact expected stdout.
	Want string
}

// run executes src and returns stdout.
func run(t *testing.T, src string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	eng := engine.NewEngineWithConfig(engine.Config{Stdout: &out})
	_, err := eng.Execute("conformance.aeth", src)
	return out.String(), err
}

// Cases is the conformance matrix. Every top-level section of SPECIFICATION.md
// must appear here at least once.
var Cases = []Case{
	// §2 Lexical Structure
	{Section: "2.2 Comments", Name: "line_and_block_comments",
		Source: "# a comment\nx = 1  # trailing\nprint(x)\n", Want: "1\n"},
	{Section: "2.3 Identifiers & Keywords", Name: "underscore_identifiers",
		Source: "_a1 = 7\nprint(_a1)\n", Want: "7\n"},
	{Section: "2.4 Literals", Name: "int_float_string_bool_none",
		Source: "print(42)\nprint(1.5)\nprint('s')\nprint(True)\nprint(None)\n",
		Want:   "42\n1.5\ns\nTrue\nNone\n"},

	// §3 Types and Values
	{Section: "3.2 Truthiness", Name: "falsy_values",
		Source: "print(bool(0))\nprint(bool(''))\nprint(bool([]))\nprint(bool(None))\nprint(bool(1))\n",
		Want:   "False\nFalse\nFalse\nFalse\nTrue\n"},
	{Section: "3.3 Equality and Hashing", Name: "equality",
		Source: "print(1 == 1)\nprint('a' == 'a')\nprint([1,2] == [1,2])\nprint(1 != 2)\n",
		Want:   "True\nTrue\nTrue\nTrue\n"},

	// §4 Expressions and Operators
	{Section: "4.1 Operator Precedence", Name: "precedence",
		Source: "print(2 + 3 * 4)\nprint((2 + 3) * 4)\nprint(2 ** 3 ** 2)\n",
		Want:   "14\n20\n512\n"},
	{Section: "4.2 Comprehensions", Name: "list_comprehension",
		Source: "print([i * 2 for i in range(4)])\n", Want: "[0, 2, 4, 6]\n"},

	// §5 Statements and Control Flow
	{Section: "5.1 Assignment", Name: "chained_assignment",
		Source: "a = b = 5\nprint(a)\nprint(b)\n", Want: "5\n5\n"},
	{Section: "5.2 Control Structures", Name: "if_elif_else",
		Source: "x = 2\nif x == 1:\n    print('one')\nelif x == 2:\n    print('two')\nelse:\n    print('other')\n",
		Want:   "two\n"},
	{Section: "5.2 Control Structures", Name: "while_break_continue",
		Source: "i = 0\nwhile i < 5:\n    i = i + 1\n    if i == 2:\n        continue\n    if i == 4:\n        break\n    print(i)\n",
		Want:   "1\n3\n"},
	{Section: "5.3 Exception Handling", Name: "try_except_finally",
		Source: "try:\n    raise ValueError('boom')\nexcept ValueError as e:\n    print('caught')\nfinally:\n    print('done')\n",
		Want:   "caught\ndone\n"},

	// §6 Functions, Closures, and Async
	{Section: "6.1 Function Definition", Name: "default_and_keyword_args",
		Source: "def f(a, b=10):\n    return a + b\nprint(f(1))\nprint(f(1, 2))\n",
		Want:   "11\n3\n"},
	{Section: "6.1 Function Definition", Name: "closures",
		Source: "def outer():\n    x = 5\n    def inner():\n        return x\n    return inner()\nprint(outer())\n",
		Want:   "5\n"},
	{Section: "6.2 Async / Await", Name: "coroutine_await",
		Source: "async def f():\n    return 42\nprint(await f())\n", Want: "42\n"},

	// §7 Concurrency Model
	{Section: "7.1 Goroutine Spawning", Name: "spawn_and_join",
		Source: "def work(c):\n    c.send('worker')\n\nc = chan(1)\ngo work(c)\nprint(c.recv())\nprint('main')\n",
		Want:   "worker\nmain\n"},

	// §8 Object-Oriented Programming
	{Section: "8.1 Classes and Inheritance", Name: "inheritance",
		Source: "class A:\n    def name(self):\n        return 'A'\n\nclass B(A):\n    def name(self):\n        return 'B'\n\nprint(A().name())\nprint(B().name())\n",
		Want:   "A\nB\n"},
	{Section: "8.2 Special Methods", Name: "dunder_str",
		Source: "class P:\n    def __init__(self, x):\n        self.x = x\n    def __str__(self):\n        return 'P'\n\nprint(str(P(1)))\n",
		Want:   "P\n"},

	// §9 Modules and Packages
	{Section: "9.1 Module Loading", Name: "import_math",
		Source: "import math\nprint(math.floor(2.9))\n", Want: "2\n"},

	// §10 Bytecode and VM Architecture
	{Section: "10.1 Stack-Based VM", Name: "arithmetic_stack",
		Source: "print((1 + 2) * (3 - 1))\n", Want: "6\n"},
	{Section: "10.2 Compiler Optimizations", Name: "constant_folding",
		Source: "print(2 * 3 + 4)\n", Want: "10\n"},

	// §11 Security and Sandboxing
	{Section: "11. Security and Sandboxing", Name: "subprocess_denied_by_default",
		Source: "import os\nos.system('echo nope')\n", Want: ""},

	// §12 Concurrency Mechanics
	{Section: "12.2 Channel Semantics", Name: "channel_send_recv",
		Source: "c = chan(1)\nc.send(7)\nprint(c.recv())\n", Want: "7\n"},

	// §15 CLI Tooling Reference
	{Section: "15. CLI Tooling Reference", Name: "print_builtin",
		Source: "print('cli')\n", Want: "cli\n"},
}

// TestSpecificationConformance runs every case.
func TestSpecificationConformance(t *testing.T) {
	for _, tc := range Cases {
		tc := tc
		t.Run(tc.Section+"/"+tc.Name, func(t *testing.T) {
			out, err := run(t, tc.Source)

			// §11 is a negative case: the program must be refused.
			if tc.Section == "11. Security and Sandboxing" {
				if err == nil {
					t.Fatalf("expected a sandbox violation, program succeeded with output %q", out)
				}
				if !strings.Contains(err.Error(), "PermissionError") {
					t.Fatalf("expected a PermissionError, got %v", err)
				}
				return
			}

			if err != nil {
				t.Fatalf("execution failed: %v", err)
			}
			if out != tc.Want {
				t.Fatalf("output mismatch:\n got: %q\nwant: %q", out, tc.Want)
			}
		})
	}
}

// TestEverySpecSectionIsCovered fails when a top-level SPECIFICATION.md section
// has no conformance case, so the suite cannot silently fall behind the spec.
func TestEverySpecSectionIsCovered(t *testing.T) {
	required := []string{
		"2.", "3.", "4.", "5.", "6.", "7.", "8.", "9.", "10.", "11.", "12.", "15.",
	}
	covered := map[string]bool{}
	for _, c := range Cases {
		for _, r := range required {
			if strings.HasPrefix(c.Section, r) {
				covered[r] = true
			}
		}
	}
	for _, r := range required {
		if !covered[r] {
			t.Errorf("SPECIFICATION.md section %s has no conformance case", r)
		}
	}
}
