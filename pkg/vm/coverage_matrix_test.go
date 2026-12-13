package vm

import (
	"strings"
	"testing"

	"aethium/pkg/compiler"
	"aethium/pkg/lexer"
	"aethium/pkg/parser"
)

// execSource compiles and runs src, returning the last stack value.
func execSource(t *testing.T, src string) (Value, error) {
	t.Helper()
	l := lexer.New("cov.aeth", src)
	p := parser.New(l)
	prog := p.ParseProgram()
	if errs := p.Errors(); len(errs) > 0 {
		t.Fatalf("parse error: %v", errs[0])
	}
	c := compiler.NewCompiler()
	if err := c.Compile(prog); err != nil {
		return nil, err
	}
	bc := c.Bytecode()
	machine := New(&Bytecode{
		Instructions: bc.Instructions,
		Constants:    bc.Constants,
		Names:        bc.Names,
	})
	if err := machine.Run(); err != nil {
		return nil, err
	}
	return machine.LastPoppedStackElem(), nil
}

// TestInterpreterCoverageMatrix drives the interpreter across the language
// surface so the VM's opcode handlers are exercised end to end.
func TestInterpreterCoverageMatrix(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		// Arithmetic and operators
		{"int add", "1 + 2", "3"},
		{"int sub", "10 - 4", "6"},
		{"int mul", "6 * 7", "42"},
		{"int div", "20 / 4", "5.0"},
		{"floor div", "17 // 5", "3"},
		{"modulo", "17 % 5", "2"},
		{"power", "2 ** 10", "1024"},
		{"unary minus", "-5 + 3", "-2"},
		{"unary plus", "+7", "7"},
		{"bit and", "12 & 10", "8"},
		{"bit or", "12 | 10", "14"},
		{"bit xor", "12 ^ 10", "6"},
		{"left shift", "1 << 4", "16"},
		{"right shift", "32 >> 2", "8"},
		{"bit not", "~5", "-6"},
		{"float add", "1.5 + 2.5", "4.0"},
		{"float mul", "2.5 * 4", "10.0"},

		// Comparisons and booleans
		{"lt", "1 < 2", "True"},
		{"gt", "1 > 2", "False"},
		{"le", "2 <= 2", "True"},
		{"ge", "3 >= 4", "False"},
		{"eq", "1 == 1", "True"},
		{"ne", "1 != 1", "False"},
		{"and", "True and False", "False"},
		{"or", "True or False", "True"},
		{"not", "not True", "False"},
		{"chained compare", "1 < 2 < 3", "True"},

		// Strings
		{"concat", `"ab" + "cd"`, "abcd"},
		{"repeat", `"ab" * 3`, "ababab"},
		{"index", `"hello"[1]`, "e"},
		{"negative index", `"hello"[-1]`, "o"},
		{"slice", `"hello"[1:3]`, "el"},
		{"slice open end", `"hello"[2:]`, "llo"},
		{"slice open start", `"hello"[:2]`, "he"},
		{"len", `len("hello")`, "5"},
		{"upper", `"abc".upper()`, "ABC"},
		{"lower", `"ABC".lower()`, "abc"},
		{"strip", `"  x  ".strip()`, "x"},
		{"split", `len("a,b,c".split(","))`, "3"},
		{"join", `"-".join(["a","b"])`, "a-b"},
		{"replace", `"aaa".replace("a","b")`, "bbb"},
		{"startswith", `"hello".startswith("he")`, "True"},
		{"endswith", `"hello".endswith("lo")`, "True"},
		{"find", `"hello".find("ll")`, "2"},
		{"string multiply", `"ab" * 2`, "abab"},
		{"fstring", `f"{1 + 1}"`, "2"},
		{"in string", `"ell" in "hello"`, "True"},

		// Lists
		{"list literal", `[1,2,3]`, "[1, 2, 3]"},
		{"list index", `[1,2,3][1]`, "2"},
		{"list slice", `[1,2,3,4][1:3]`, "[2, 3]"},
		{"list append", `x = [1]
x.append(2)
x`, "[1, 2]"},
		{"list pop", `x = [1,2]
x.pop()
x`, "[1]"},
		{"list insert", `x = [1,3]
x.insert(1, 2)
x`, "[1, 2, 3]"},
		{"list remove", `x = [1,2,3]
x.remove(2)
x`, "[1, 3]"},
		{"list extend", `x = [1]
x.extend([2,3])
x`, "[1, 2, 3]"},
		{"list sort", `x = [3,1,2]
x.sort()
x`, "[1, 2, 3]"},
		{"list reverse", `x = [1,2,3]
x.reverse()
x`, "[3, 2, 1]"},
		{"list index of", `[1,2,3].index(2)`, "1"},
		{"list count", `[1,1,2].count(1)`, "2"},
		{"list concat", `[1] + [2]`, "[1, 2]"},
		{"list repeat", `[0] * 3`, "[0, 0, 0]"},
		{"list membership", `2 in [1,2,3]`, "True"},
		{"list comprehension", `[x * 2 for x in range(3)]`, "[0, 2, 4]"},
		{"filtered comprehension", `[x for x in range(6) if x % 2 == 0]`, "[0, 2, 4]"},
		{"nested comprehension", `[[y for y in range(2)] for x in range(2)]`, "[[0, 1], [0, 1]]"},

		// Dicts
		{"dict literal", `{"a": 1}`, "{'a': 1}"},
		{"dict get", `{"a": 1}["a"]`, "1"},
		{"dict set", `d = {}
d["k"] = 5
d["k"]`, "5"},
		{"dict keys", `len({"a":1,"b":2}.keys())`, "2"},
		{"dict values", `len({"a":1,"b":2}.values())`, "2"},
		{"dict items", `len({"a":1}.items())`, "1"},
		{"dict get default", `{}.get("x", 9)`, "9"},
		{"dict pop", `d = {"a":1}
d.pop("a")
len(d)`, "0"},
		{"dict update", `d = {"a":1}
d.update({"b":2})
len(d)`, "2"},
		{"dict comprehension", `{k: k*2 for k in range(2)}`, "{0: 0, 1: 2}"},
		{"dict membership", `"a" in {"a":1}`, "True"},

		// Tuples and sets
		{"tuple", `(1, 2)`, "(1, 2)"},
		{"tuple index", `(1,2,3)[1]`, "2"},
		{"tuple unpack", `a, b = 1, 2
a + b`, "3"},
		{"set literal", `len({1,2,3})`, "3"},
		{"set add", `s = {1}
s.add(2)
len(s)`, "2"},

		// Control flow
		{"if true", `if True:
    r = 1
else:
    r = 2
r`, "1"},
		{"if false", `if False:
    r = 1
else:
    r = 2
r`, "2"},
		{"elif", `x = 2
if x == 1:
    r = "a"
elif x == 2:
    r = "b"
else:
    r = "c"
r`, "b"},
		{"while", `i = 0
while i < 3:
    i = i + 1
i`, "3"},
		{"while break", `i = 0
while True:
    i = i + 1
    if i == 2:
        break
i`, "2"},
		{"while continue", `i = 0
t = 0
while i < 4:
    i = i + 1
    if i % 2 == 0:
        continue
    t = t + i
t`, "4"},
		{"for range", `t = 0
for i in range(4):
    t = t + i
t`, "6"},
		{"for range start stop", `t = 0
for i in range(2, 5):
    t = t + i
t`, "9"},
		{"for range step", `t = 0
for i in range(0, 6, 2):
    t = t + i
t`, "6"},
		{"for over list", `t = 0
for x in [1,2,3]:
    t = t + x
t`, "6"},
		{"for empty", `t = 0
for x in []:
    t = t + 1
t + 1`, "1"},
		{"nested loops", `t = 0
for i in range(2):
    for j in range(2):
        t = t + 1
t`, "4"},

		// Functions
		{"def call", `def f(x):
    return x + 1
f(1)`, "2"},
		{"default arg", `def f(x, y=10):
    return x + y
f(1)`, "11"},
		{"keyword arg", `def f(a, b):
    return a - b
f(b=1, a=5)`, "4"},
		{"varargs", `def f(*args):
    return len(args)
f(1,2,3)`, "3"},
		{"kwargs", `def f(**kw):
    return len(kw)
f(a=1, b=2)`, "2"},
		{"recursion", `def fact(n):
    if n <= 1:
        return 1
    return n * fact(n - 1)
fact(5)`, "120"},
		{"closure", `def outer():
    x = 10
    def inner():
        return x
    return inner()
outer()`, "10"},
		{"lambda", `f = lambda x: x * 2
f(4)`, "8"},
		{"higher order", `def apply(f, v):
    return f(v)
apply(lambda x: x + 1, 1)`, "2"},
		{"multiple return", `def f():
    return (1, 2)
r = f()
r[0] + r[1]`, "3"},
		{"nested default", `def f(a, b=[]):
    return len(b)
f(1)`, "0"},

		// Classes
		{"class basic", `class A:
    def __init__(self, v):
        self.v = v
    def get(self):
        return self.v
A(5).get()`, "5"},
		{"class inheritance", `class A:
    def name(self):
        return "a"
class B(A):
    pass
B().name()`, "a"},
		{"class override", `class A:
    def name(self):
        return "a"
class B(A):
    def name(self):
        return "b"
B().name()`, "b"},
		{"class super", `class A:
    def name(self):
        return "a"
class B(A):
    def name(self):
        return super().name() + "b"
B().name()`, "ab"},
		{"class attribute", `class A:
    x = 1
A.x`, "1"},
		{"class staticmethod", `class A:
    @staticmethod
    def f():
        return 7
A.f()`, "7"},
		{"class property", `class A:
    def __init__(self):
        self._v = 3
    @property
    def v(self):
        return self._v
A().v`, "3"},
		{"dunder str", `class A:
    def __str__(self):
        return "A!"
str(A())`, "A!"},
		{"dunder len", `class A:
    def __len__(self):
        return 4
len(A())`, "4"},
		{"dunder eq", `class A:
    def __init__(self, v):
        self.v = v
    def __eq__(self, o):
        return self.v == o.v
A(1) == A(1)`, "True"},
		{"isinstance", `class A:
    pass
isinstance(A(), A)`, "True"},

		// Exceptions
		{"try except", `try:
    raise ValueError("x")
except ValueError:
    r = 1
r`, "1"},
		{"try finally", `r = 0
try:
    r = 1
finally:
    r = r + 1
r`, "2"},
		{"except as", `try:
    raise ValueError("boom")
except ValueError as e:
    "caught"`, "caught"},
		{"else clause", `try:
    r = 1
except ValueError:
    r = 2
else:
    r = 3
r`, "3"},
		{"custom exception", `class MyErr(Exception):
    pass
try:
    raise MyErr("m")
except MyErr:
    r = 1
r`, "1"},
		{"nested try", `r = 0
try:
    try:
        raise ValueError("x")
    except ValueError:
        r = 1
finally:
    r = r + 1
r`, "2"},

		// Generators and iteration
		{"generator", `def gen():
    yield 1
    yield 2
t = 0
for v in gen():
    t = t + v
t`, "3"},
		{"generator next", `def gen():
    yield 5
g = gen()
next(g)`, "5"},
		{"enumerate", `t = 0
for i, v in enumerate([10, 20]):
    t = t + i + v
t`, "31"},
		{"zip", `t = 0
for a, b in zip([1,2], [3,4]):
    t = t + a + b
t`, "10"},
		{"reversed", `t = 0
for v in reversed([1,2,3]):
    t = t * 10 + v
t`, "321"},
		{"sorted", `sorted([3,1,2])`, "[1, 2, 3]"},
		{"sorted key", `sorted(["bb","a"], key=len)`, "['a', 'bb']"},
		{"map", `list(map(lambda x: x + 1, [1,2]))`, "[2, 3]"},
		{"filter", `list(filter(lambda x: x > 1, [1,2,3]))`, "[2, 3]"},
		{"sum", `sum([1,2,3])`, "6"},
		{"min", `min([3,1,2])`, "1"},
		{"max", `max([3,1,2])`, "3"},
		{"abs", `abs(-4)`, "4"},
		{"any", `any([False, True])`, "True"},
		{"all", `all([True, True])`, "True"},

		// Builtins
		{"int cast", `int("42")`, "42"},
		{"float cast", `float("1.5")`, "1.5"},
		{"str cast", `str(42)`, "42"},
		{"bool cast", `bool(0)`, "False"},
		{"list cast", `list("ab")`, "['a', 'b']"},
		{"tuple cast", `tuple([1,2])`, "(1, 2)"},
		{"set cast", `len(set([1,1,2]))`, "2"},
		{"dict cast", `len(dict([("a",1)]))`, "1"},
		{"type", `type(1)`, "<class 'int'>"},
		{"repr", `repr("a")`, "\"a\""},
		{"round", `round(1.6)`, "2"},
		{"pow mod", `pow(2, 3, 5)`, "3"},
		{"pow", `pow(2, 3)`, "8"},
		{"chr", `chr(65)`, "A"},
		{"ord", `ord("A")`, "65"},
		{"hex", `hex(255)`, "0xff"},
		{"bin", `bin(5)`, "0b101"},

		// Assignment forms
		{"augmented add", `x = 1
x += 2
x`, "3"},
		{"augmented sub", `x = 5
x -= 2
x`, "3"},
		{"augmented mul", `x = 3
x *= 2
x`, "6"},
		{"augmented div", `x = 8
x /= 2
x`, "4.0"},
		{"augmented floor", `x = 9
x //= 2
x`, "4"},
		{"augmented mod", `x = 9
x %= 4
x`, "1"},
		{"augmented pow", `x = 2
x **= 3
x`, "8"},
		{"chained assign", `a = b = 5
a + b`, "10"},
		{"swap", `a, b = 1, 2
a, b = b, a
a * 10 + b`, "21"},
		{"global", `g = 0
def f():
    global g
    g = 5
f()
g`, "5"},
		{"closure mutation", `def outer():
    x = 1
    def inner():
        return x + 1
    return inner()
outer()`, "2"},

		// Misc
		{"ternary", `1 if True else 2`, "1"},
		{"pass", `x = 1
if True:
    pass
x`, "1"},
		{"del", `x = [1,2]
del x[0]
x`, "[2]"},
		{"identity", `a = [1]
a is a`, "True"},
		{"none", `None is None`, "True"},
		{"assert", `assert True
1`, "1"},
		{"docstring", `def f():
    "doc"
    return 1
f()`, "1"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := execSource(t, tc.src)
			if err != nil {
				t.Fatalf("runtime error: %v", err)
			}
			if got == nil {
				t.Fatalf("no value produced")
			}
			if s := got.Inspect(); s != tc.want {
				t.Fatalf("got %q, want %q", s, tc.want)
			}
		})
	}
}

// TestInterpreterRuntimeErrors exercises the error paths of the VM.
func TestInterpreterRuntimeErrors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"undefined name", "undefined_name", "NameError"},
		{"division by zero", "1 / 0", "ZeroDivisionError"},
		{"modulo by zero", "1 % 0", "ZeroDivisionError"},
		{"index out of range", "[1][5]", "IndexError"},
		{"key error", "{}['x']", "KeyError"},
		{"attribute error", "1.nope", "AttributeError"},
		{"type error add", `1 + "a"`, "TypeError"},
		{"type error call", "x = 1\nx()", "TypeError"},
		{"value error", `int("abc")`, "ValueError"},
		{"unbound local", `def f():
    return y
    y = 1
f()`, "NameError"},
		{"recursion limit", `def f():
    return f()
f()`, "RecursionError"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := execSource(t, tc.src)
			if err == nil {
				t.Fatalf("expected an error containing %q", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %q does not contain %q", err.Error(), tc.want)
			}
		})
	}
}
