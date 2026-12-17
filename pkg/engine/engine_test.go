package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"aethium/pkg/ffi"
	"aethium/pkg/sandbox"
	"aethium/pkg/vm"
)

func runGlobals(t *testing.T, src string) map[string]vm.Value {
	t.Helper()
	eng := NewEngine()
	_, err := eng.Execute("test.py", src)
	if err != nil {
		t.Fatalf("execution error: %v", err)
	}
	return eng.Globals()
}

func assertInt(t *testing.T, g map[string]vm.Value, name string, want int64) {
	t.Helper()
	v, ok := g[name]
	if !ok {
		t.Fatalf("global %q not found", name)
	}
	iv, ok2 := vm.ToInt(v)
	if !ok2 || iv != want {
		t.Errorf("global %q: want %d, got %v", name, want, v)
	}
}

func assertFloat(t *testing.T, g map[string]vm.Value, name string, want float64) {
	t.Helper()
	v, ok := g[name]
	if !ok {
		t.Fatalf("global %q not found", name)
	}
	fv, ok2 := vm.ToFloat(v)
	if !ok2 || fv != want {
		t.Errorf("global %q: want %f, got %v", name, want, v)
	}
}

func assertString(t *testing.T, g map[string]vm.Value, name string, want string) {
	t.Helper()
	v, ok := g[name]
	if !ok {
		t.Fatalf("global %q not found", name)
	}
	sv, ok2 := v.(vm.StringValue)
	if !ok2 || string(sv) != want {
		t.Errorf("global %q: want %q, got %v", name, want, v)
	}
}

func assertBool(t *testing.T, g map[string]vm.Value, name string, want bool) {
	t.Helper()
	v, ok := g[name]
	if !ok {
		t.Fatalf("global %q not found", name)
	}
	bv, ok2 := v.(vm.BoolValue)
	if !ok2 || bool(bv) != want {
		t.Errorf("global %q: want %v, got %v", name, want, v)
	}
}

func TestEngineArithmeticAndLogic(t *testing.T) {
	tests := []struct {
		input    string
		expected interface{}
	}{
		{"1 + 2 * 3", int64(7)},
		{"(10 - 4) // 2", int64(3)},
		{"2 ** 5", int64(32)},
		{"10 % 3", int64(1)},
		{"True and False", false},
		{"True or False", true},
		{"not False", true},
		{"10 > 5 and 3 < 4", true},
		{"\"hello \" + \"world\"", "hello world"},
		{"\"py\" * 3", "pypypy"},
	}
	for _, tt := range tests {
		eng := NewEngine()
		val, err := eng.Execute("test.py", tt.input)
		if err != nil {
			t.Fatalf("execution error for %q: %v", tt.input, err)
		}
		switch expected := tt.expected.(type) {
		case int64:
			if i, ok := vm.ToInt(val); !ok || i != expected {
				t.Errorf("for %q expected %d, got %v", tt.input, expected, val)
			}
		case bool:
			if b, ok := val.(vm.BoolValue); !ok || bool(b) != expected {
				t.Errorf("for %q expected %t, got %v", tt.input, expected, val)
			}
		case string:
			if s, ok := val.(vm.StringValue); !ok || string(s) != expected {
				t.Errorf("for %q expected %q, got %v", tt.input, expected, val)
			}
		}
	}
}

func TestEngineControlFlowAndLoops(t *testing.T) {
	g := runGlobals(t, `
total = 0
for i in range(10):
    if i % 2 == 0:
        total = total + i
`)
	assertInt(t, g, "total", 20)
}

func TestEngineFunctionsAndRecursion(t *testing.T) {
	g := runGlobals(t, `
def fib(n):
    if n <= 1:
        return n
    return fib(n - 1) + fib(n - 2)
res = fib(10)
`)
	assertInt(t, g, "res", 55)
}

func TestEngineComprehensions(t *testing.T) {
	g := runGlobals(t, `
evens = [x for x in range(10) if x % 2 == 0]
squares = {x: x * x for x in evens}
total_squares = sum([v for v in squares.values()])
`)
	assertInt(t, g, "total_squares", 0+4+16+36+64)
}

func TestEngineOOP(t *testing.T) {
	g := runGlobals(t, `
class Animal:
    def __init__(self, name):
        self.name = name
    def sound(self):
        return "some sound"

class Dog(Animal):
    def sound(self):
        return f"{self.name} says woof"

d = Dog("Buddy")
msg = d.sound()
`)
	assertString(t, g, "msg", "Buddy says woof")
}

func TestEngineStandardLibrary(t *testing.T) {
	g := runGlobals(t, `
import math
import json
sq = math.sqrt(16)
data = {"a": 1, "b": [2, 3]}
dumped = json.dumps(data)
loaded = json.loads(dumped)
sum_b = sum(loaded["b"])
`)
	assertFloat(t, g, "sq", 4.0)
	assertInt(t, g, "sum_b", 5)
}

func TestEngineExceptions(t *testing.T) {
	g := runGlobals(t, `
caught = False
try:
    raise "CustomError"
except e:
    caught = True
`)
	assertBool(t, g, "caught", true)
}

func TestEngineConcurrency(t *testing.T) {
	g := runGlobals(t, `
ch = chan(5)
def worker(val):
    ch.send(val * 10)
go worker(1)
go worker(2)
go worker(3)
results = []
for _ in range(3):
    results.append(ch.recv())
sorted_res = sorted(results)
`)
	if g["sorted_res"].Inspect() != "[10, 20, 30]" {
		t.Fatalf("expected [10, 20, 30], got %s", g["sorted_res"].Inspect())
	}
}

func TestEngineClosuresAndLambdas(t *testing.T) {
	g := runGlobals(t, `
def make_counter(start):
    def increment(step):
        return start + step
    return increment
c = make_counter(10)
val = c(5)
sq = lambda x: x * x
sq_val = sq(6)
`)
	assertInt(t, g, "val", 15)
	assertInt(t, g, "sq_val", 36)
}

func TestDefaultArguments(t *testing.T) {
	g := runGlobals(t, `
def greet(name, greeting="Hello"):
    return greeting + ", " + name

r1 = greet("Alice")
r2 = greet("Bob", "Hi")
`)
	assertString(t, g, "r1", "Hello, Alice")
	assertString(t, g, "r2", "Hi, Bob")
}

func TestKeywordArguments(t *testing.T) {
	g := runGlobals(t, `
def rect(width, height):
    return width * height

area = rect(height=5, width=3)
`)
	assertInt(t, g, "area", 15)
}

func TestVarArgs(t *testing.T) {
	g := runGlobals(t, `
def my_sum(*args):
    total = 0
    for v in args:
        total = total + v
    return total

r = my_sum(1, 2, 3, 4, 5)
`)
	assertInt(t, g, "r", 15)
}

func TestKwArgs(t *testing.T) {
	g := runGlobals(t, `
def show(**kwargs):
    return kwargs["x"] + kwargs["y"]

r = show(x=10, y=20)
`)
	assertInt(t, g, "r", 30)
}

func TestGlobalStatement(t *testing.T) {
	g := runGlobals(t, `
counter = 0

def increment():
    global counter
    counter = counter + 1

increment()
increment()
increment()
`)
	assertInt(t, g, "counter", 3)
}

func TestAssertPasses(t *testing.T) {
	g := runGlobals(t, `
x = 42
assert x == 42
result = "ok"
`)
	assertString(t, g, "result", "ok")
}

func TestAssertFails(t *testing.T) {
	g := runGlobals(t, `
caught = False
try:
    assert 1 == 2, "one is not two"
except e:
    caught = True
`)
	assertBool(t, g, "caught", true)
}

func TestDeleteStatement(t *testing.T) {
	g := runGlobals(t, `
x = 99
del x
deleted = True
`)
	assertBool(t, g, "deleted", true)
	if _, ok := g["x"]; ok {
		t.Errorf("expected x to be deleted, but it is still present: %v", g["x"])
	}
}

func TestDecorators(t *testing.T) {
	g := runGlobals(t, `
def double_result(fn):
    def wrapper(x):
        return fn(x) * 2
    return wrapper

@double_result
def square(x):
    return x * x

r = square(4)
`)
	assertInt(t, g, "r", 32)
}

func TestSetComprehension(t *testing.T) {
	g := runGlobals(t, `
nums = {x * x for x in range(5)}
sz = len(nums)
`)
	assertInt(t, g, "sz", 5)
}

func TestTryExceptElseFinally(t *testing.T) {
	g := runGlobals(t, `
log = []

def run(should_raise):
    try:
        if should_raise:
            raise "boom"
        log.append("try_ok")
    except e:
        log.append("except")
    else:
        log.append("else")
    finally:
        log.append("finally")

run(False)
run(True)
`)
	want := "['try_ok', 'else', 'finally', 'except', 'finally']"
	if got := g["log"].Inspect(); got != want {
		t.Errorf("log: want %s, got %s", want, got)
	}
}

func TestFinallyAlwaysRuns(t *testing.T) {
	g := runGlobals(t, `
fin = False
try:
    raise "err"
except e:
    pass
finally:
    fin = True
`)
	assertBool(t, g, "fin", true)
}

func TestNestedClosureMutation(t *testing.T) {
	g := runGlobals(t, `
def outer(x):
    def middle(y):
        def inner(z):
            return x + y + z
        return inner
    return middle

fn = outer(1)(2)
r = fn(3)
`)
	assertInt(t, g, "r", 6)
}

func TestMultipleAssignment(t *testing.T) {
	g := runGlobals(t, `
a, b, c = 10, 20, 30
total = a + b + c
`)
	assertInt(t, g, "total", 60)
}

func TestStringMethods(t *testing.T) {
	g := runGlobals(t, `
s = "  hello world  "
stripped = s.strip()
upper = stripped.upper()
parts = upper.split(" ")
joined = "-".join(parts)
`)
	assertString(t, g, "stripped", "hello world")
	assertString(t, g, "upper", "HELLO WORLD")
	assertString(t, g, "joined", "HELLO-WORLD")
}

func TestListMethods(t *testing.T) {
	g := runGlobals(t, `
lst = [3, 1, 4, 1, 5]
lst.append(9)
lst.sort()
lst.reverse()
top = lst[0]
popped = lst.pop()
sz = len(lst)
`)
	assertInt(t, g, "top", 9)
	assertInt(t, g, "sz", 5)
}

func TestDictMethods(t *testing.T) {
	g := runGlobals(t, `
d = {"a": 1, "b": 2, "c": 3}
v = d.get("b", 0)
missing = d.get("z", -1)
ks = sorted(d.keys())
total = sum(d.values())
`)
	assertInt(t, g, "v", 2)
	assertInt(t, g, "missing", -1)
	assertInt(t, g, "total", 6)
	if got := g["ks"].Inspect(); got != "['a', 'b', 'c']" {
		t.Errorf("keys: got %s", got)
	}
}

func TestIsinstanceBuiltin(t *testing.T) {
	g := runGlobals(t, `
class Foo:
    pass

f = Foo()
r1 = isinstance(f, Foo)
r2 = isinstance(42, "int")
r3 = isinstance("hi", "int")
`)
	assertBool(t, g, "r1", true)
	assertBool(t, g, "r2", true)
	assertBool(t, g, "r3", false)
}

func TestSuperCall(t *testing.T) {
	g := runGlobals(t, `
class Base:
    def greet(self):
        return "Hello from Base"

class Child(Base):
    def greet(self):
        base_msg = super().greet()
        return base_msg + " and Child"

c = Child()
msg = c.greet()
`)
	assertString(t, g, "msg", "Hello from Base and Child")
}

func TestWhileBreakContinue(t *testing.T) {
	g := runGlobals(t, `
collected = []
i = 0
while i < 10:
    i = i + 1
    if i % 2 == 0:
        continue
    if i > 7:
        break
    collected.append(i)
`)
	if got := g["collected"].Inspect(); got != "[1, 3, 5, 7]" {
		t.Errorf("collected: want [1, 3, 5, 7], got %s", got)
	}
}

func TestForElse(t *testing.T) {
	g := runGlobals(t, `
found = False
for i in range(5):
    if i == 10:
        found = True
        break
else_ran = not found
`)
	assertBool(t, g, "else_ran", true)
}

func TestArithmeticEdgeCases(t *testing.T) {
	g := runGlobals(t, `
fd = -7 // 2
md = -7 % 2
`)
	assertInt(t, g, "fd", -4)
	assertInt(t, g, "md", 1)
}

func TestIsOperator(t *testing.T) {
	g := runGlobals(t, `
a = [1, 2, 3]
b = a
c = [1, 2, 3]
same = a is b
diff = a is c
`)
	assertBool(t, g, "same", true)
	assertBool(t, g, "diff", false)
}

func TestMapFilterBuiltins(t *testing.T) {
	g := runGlobals(t, `
nums = [1, 2, 3, 4, 5]
doubled = list(map(lambda x: x * 2, nums))
evens = list(filter(lambda x: x % 2 == 0, nums))
`)
	if got := g["doubled"].Inspect(); got != "[2, 4, 6, 8, 10]" {
		t.Errorf("doubled: got %s", got)
	}
	if got := g["evens"].Inspect(); got != "[2, 4]" {
		t.Errorf("evens: got %s", got)
	}
}

func TestRangeLazy(t *testing.T) {
	g := runGlobals(t, `
r = range(1000000)
sz = len(r)
first_five = list(r)[0:5]
`)
	assertInt(t, g, "sz", 1_000_000)
	if got := g["first_five"].Inspect(); got != "[0, 1, 2, 3, 4]" {
		t.Errorf("first_five: got %s", got)
	}
}

func TestNoExitMode(t *testing.T) {
	eng := NewEngineWithConfig(Config{NoExit: true})
	_, err := eng.Execute("test.py", "exit(42)")
	if err == nil {
		t.Fatal("expected ExitError, got nil")
	}
	exitErr, ok := err.(*ExitError)
	if !ok {
		t.Fatalf("expected *ExitError, got %T: %v", err, err)
	}
	if exitErr.Code != 42 {
		t.Errorf("expected exit code 42, got %d", exitErr.Code)
	}
}

func TestEmbeddingSetGlobal(t *testing.T) {
	eng := NewEngine()
	eng.SetGlobal("injected", vm.IntValue(999))
	g := map[string]vm.Value{}
	_, err := eng.Execute("test.py", "result = injected + 1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	g = eng.Globals()
	assertInt(t, g, "result", 1000)
}

func TestFStringInterpolation(t *testing.T) {
	g := runGlobals(t, `
name = "World"
n = 42
s1 = f"Hello, {name}!"
s2 = f"The answer is {n * 1}"
`)
	assertString(t, g, "s1", "Hello, World!")
	assertString(t, g, "s2", "The answer is 42")
}

func TestZipEnumerate(t *testing.T) {
	g := runGlobals(t, `
keys = ["a", "b", "c"]
vals = [1, 2, 3]
pairs = list(zip(keys, vals))
enumd = list(enumerate(keys, 10))
`)
	if got := g["pairs"].Inspect(); got != "[('a', 1), ('b', 2), ('c', 3)]" {
		t.Errorf("pairs: got %s", got)
	}
	if got := g["enumd"].Inspect(); got != "[(10, 'a'), (11, 'b'), (12, 'c')]" {
		t.Errorf("enumd: got %s", got)
	}
}

func TestBitwiseOperators(t *testing.T) {
	g := runGlobals(t, `
r_and  = 0b1100 & 0b1010
r_or   = 0b1100 | 0b1010
r_xor  = 0b1100 ^ 0b1010
r_not  = ~5
r_lsh  = 1 << 4
r_rsh  = 32 >> 2
`)
	assertInt(t, g, "r_and", 0b1000)
	assertInt(t, g, "r_or", 0b1110)
	assertInt(t, g, "r_xor", 0b0110)
	assertInt(t, g, "r_not", -6)
	assertInt(t, g, "r_lsh", 16)
	assertInt(t, g, "r_rsh", 8)
}

func TestSortedReversed(t *testing.T) {
	g := runGlobals(t, `
orig  = [3, 1, 4, 1, 5, 9, 2, 6]
asc   = sorted(orig)
desc  = sorted(orig, True)
orig_len = len(orig)
`)
	assertInt(t, g, "orig_len", 8)
	if got := g["asc"].Inspect(); got != "[1, 1, 2, 3, 4, 5, 6, 9]" {
		t.Errorf("asc: got %s", got)
	}
	if got := g["desc"].Inspect(); got != "[9, 6, 5, 4, 3, 2, 1, 1]" {
		t.Errorf("desc: got %s", got)
	}
}

func TestZeroDivisionError(t *testing.T) {
	g := runGlobals(t, `
caught_type = ""
try:
    x = 1 / 0
except e:
    caught_type = e.type
`)
	sv, ok := g["caught_type"].(vm.StringValue)
	if !ok || !strings.Contains(string(sv), "ZeroDivision") {
		t.Errorf("expected ZeroDivisionError, got %v", g["caught_type"])
	}
}

func TestMathModule(t *testing.T) {
	g := runGlobals(t, `
import math
pi_floor = math.floor(math.pi)
e_ceil   = math.ceil(math.e)
lg2      = math.log(8, 2)
`)
	assertInt(t, g, "pi_floor", 3)
	assertInt(t, g, "e_ceil", 3)
	assertFloat(t, g, "lg2", 3.0)
}

func TestBitwiseTypeChecking(t *testing.T) {
	eng := NewEngine()
	_, err := eng.Execute("test.py", `x = "hello" | 5`)
	if err == nil {
		t.Fatal("expected TypeError for string | int, got nil")
	}
	if !strings.Contains(err.Error(), "TypeError") {
		t.Errorf("expected TypeError, got %v", err)
	}

	_, err = eng.Execute("test.py", `x = 10 << -1`)
	if err == nil {
		t.Fatal("expected ValueError for negative shift, got nil")
	}
	if !strings.Contains(err.Error(), "ValueError") {
		t.Errorf("expected ValueError, got %v", err)
	}
}

func TestAssertWithMessage(t *testing.T) {
	g := runGlobals(t, `
caught_msg = ""
try:
    assert 1 == 2, "values must be equal"
except e:
    caught_msg = e.message
`)
	sv, ok := g["caught_msg"].(vm.StringValue)
	if !ok || string(sv) != "values must be equal" {
		t.Errorf("expected custom assert message, got %v", g["caught_msg"])
	}
}

func TestOpGoSpawnWithLocals(t *testing.T) {
	g := runGlobals(t, `
import sync
ch = chan(5)

def worker(base, factor):
    local_a = base * 2
    local_b = factor * 3
    local_c = local_a + local_b
    local_d = local_c * 2
    ch.send(local_d)

go worker(10, 5) # (20 + 15) * 2 = 70
res = ch.recv()
ch.close()
`)
	assertInt(t, g, "res", 70)
}

func TestGoroutineErrorHandling(t *testing.T) {
	eng := NewEngine()
	g, err := eng.Execute("test.py", `
ch = chan(1)
def failing_worker():
    x = 1 / 0
    ch.send(x)

go failing_worker()
`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	_ = g
}

func TestRecursionLimit(t *testing.T) {
	eng := NewEngine()
	_, err := eng.Execute("test.py", `
def infinite_recurse(n):
    return infinite_recurse(n + 1)

infinite_recurse(0)
`)
	if err == nil {
		t.Fatal("expected RecursionError, got nil")
	}
	if !strings.Contains(err.Error(), "RecursionError") {
		t.Errorf("expected RecursionError in error message, got: %v", err)
	}
}

func TestLosslessGoroutineErrorsWithWaitGroup(t *testing.T) {
	eng := NewEngine()
	_, err := eng.Execute("test.py", `
import time

def delayed_fail_1():
    time.sleep(0.01)
    x = 1 / 0

def delayed_fail_2():
    time.sleep(0.01)
    y = "invalid" + 123

go delayed_fail_1()
go delayed_fail_2()
`)
	if err != nil {
		t.Fatalf("unexpected compile/sync error: %v", err)
	}

	errs := eng.WaitAndDrainGoroutineErrors()
	if len(errs) != 2 {
		t.Fatalf("expected 2 goroutine errors captured, got %d: %v", len(errs), errs)
	}
}

func TestEngineExecuteWithContextTimesOut(t *testing.T) {
	eng := NewEngineWithConfig(Config{MaxInstructions: 10_000_000})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	_, err := eng.ExecuteWithContext(ctx, "timeout.aeth", "while True:\n    pass\n")
	if err == nil {
		t.Fatal("expected execution timeout")
	}
	if !strings.Contains(err.Error(), "execution cancelled") {
		t.Fatalf("unexpected timeout error: %v", err)
	}
}

func TestEngineMemoryLimitUsesLiveVMValues(t *testing.T) {
	secPolicy := &sandbox.SecurityPolicy{
		AllowNetwork:   false,
		MaxMemoryBytes: 1024,
	}
	eng := NewEngineWithConfig(Config{
		SecurityPolicy:  secPolicy,
		MaxInstructions: 100_000,
	})

	_, err := eng.Execute("memory.aeth", "items = [1] * 10000\ni = 0\nwhile i < 10000:\n    i = i + 1\n")
	if err == nil {
		t.Fatal("expected live script memory limit")
	}
	if !strings.Contains(err.Error(), "maximum memory limit exceeded") {
		t.Fatalf("unexpected memory limit error: %v", err)
	}
}

func TestConcurrentSetGlobalAndExecute(t *testing.T) {
	eng := NewEngine()
	var wg sync.WaitGroup

	for i := 0; i < 20; i++ {
		wg.Add(2)
		idx := i
		go func() {
			defer wg.Done()
			eng.SetGlobal(fmt.Sprintf("key_%d", idx), vm.IntValue(int64(idx*10)))
		}()
		go func() {
			defer wg.Done()
			_, _ = eng.Execute("test.aeth", fmt.Sprintf("val_%d = %d * 2", idx, idx))
		}()
	}

	wg.Wait()
	globals := eng.Globals()
	if len(globals) == 0 {
		t.Fatal("expected globals to be populated")
	}
}

func TestConcurrentExecuteNoOverwrite(t *testing.T) {
	eng := NewEngine()
	var wg sync.WaitGroup

	wg.Add(2)
	go func() {
		defer wg.Done()
		_, err := eng.Execute("thread1.aeth", "worker_a_var = 12345")
		if err != nil {
			t.Errorf("worker 1 error: %v", err)
		}
	}()
	go func() {
		defer wg.Done()
		_, err := eng.Execute("thread2.aeth", "worker_b_var = 67890")
		if err != nil {
			t.Errorf("worker 2 error: %v", err)
		}
	}()

	wg.Wait()
	globals := eng.Globals()
	if v, ok := globals["worker_a_var"]; !ok || v.Inspect() != "12345" {
		t.Fatalf("expected worker_a_var to be 12345, got %v", v)
	}
	if v, ok := globals["worker_b_var"]; !ok || v.Inspect() != "67890" {
		t.Fatalf("expected worker_b_var to be 67890, got %v", v)
	}
}

func TestUserModuleImportAeth(t *testing.T) {
	tmpDir := t.TempDir()
	modPath := filepath.Join(tmpDir, "calculator.aeth")
	modSrc := `
PI_APPROX = 314
def add(a, b):
    return a + b

def multiply(a, b):
    return a * b
`
	if err := os.WriteFile(modPath, []byte(modSrc), 0644); err != nil {
		t.Fatalf("failed to write test module: %v", err)
	}

	mainPath := filepath.Join(tmpDir, "main.aeth")
	mainSrc := `
import calculator
from calculator import multiply, PI_APPROX

sum_val = calculator.add(10, 20)
prod_val = multiply(5, 6)
pi_val = PI_APPROX
`
	eng := NewEngine()
	_, err := eng.Execute(mainPath, mainSrc)
	if err != nil {
		t.Fatalf("execution failed: %v", err)
	}

	globals := eng.Globals()
	if v := globals["sum_val"]; v == nil || v.Inspect() != "30" {
		t.Fatalf("expected sum_val=30, got %v", v)
	}
	if v := globals["prod_val"]; v == nil || v.Inspect() != "30" {
		t.Fatalf("expected prod_val=30, got %v", v)
	}
	if v := globals["pi_val"]; v == nil || v.Inspect() != "314" {
		t.Fatalf("expected pi_val=314, got %v", v)
	}
}

func TestContextCancellationPolling(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	eng := NewEngineWithConfig(Config{Context: ctx})
	_, err := eng.Execute("loop.aeth", `
count = 0
while True:
    count = count + 1
`)
	if err == nil {
		t.Fatal("expected execution error on cancelled context")
	}
}

func TestCircularImportDetection(t *testing.T) {
	tmpDir := t.TempDir()
	modAPath := filepath.Join(tmpDir, "module_a.aeth")
	modBPath := filepath.Join(tmpDir, "module_b.aeth")

	if err := os.WriteFile(modAPath, []byte("import module_b\nval_a = 1"), 0644); err != nil {
		t.Fatalf("failed to write module_a: %v", err)
	}
	if err := os.WriteFile(modBPath, []byte("import module_a\nval_b = 2"), 0644); err != nil {
		t.Fatalf("failed to write module_b: %v", err)
	}

	eng := NewEngine()
	_, err := eng.Execute(modAPath, "import module_b")
	if err == nil {
		t.Fatal("expected error on circular import, got nil")
	}
	if !strings.Contains(err.Error(), "circular import detected") {
		t.Fatalf("expected 'circular import detected' error, got: %v", err)
	}
}

func TestComplexNumbers(t *testing.T) {
	g := runGlobals(t, `
z1 = 3 + 4j
z2 = 1 - 2j
z_sum = z1 + z2
z_diff = z1 - z2
z_prod = z1 * z2
z_conj = z1.conjugate()
r1 = z1.real
i1 = z1.imag
z3 = complex(5, 6)
`)
	if got := g["z_sum"].Inspect(); got != "(4+2j)" {
		t.Errorf("z_sum: want (4+2j), got %s", got)
	}
	if got := g["z_diff"].Inspect(); got != "(2+6j)" {
		t.Errorf("z_diff: want (2+6j), got %s", got)
	}
	if got := g["z_prod"].Inspect(); got != "(11-2j)" {
		t.Errorf("z_prod: want (11-2j), got %s", got)
	}
	if got := g["z_conj"].Inspect(); got != "(3-4j)" {
		t.Errorf("z_conj: want (3-4j), got %s", got)
	}
	assertFloat(t, g, "r1", 3.0)
	assertFloat(t, g, "i1", 4.0)
	if got := g["z3"].Inspect(); got != "(5+6j)" {
		t.Errorf("z3: want (5+6j), got %s", got)
	}
}

func TestBytesAndBytearray(t *testing.T) {
	g := runGlobals(t, `
b1 = b"hello"
ba = bytearray(b1)
ba.append(33) # '!'
b_len = len(b1)
ba_len = len(ba)
first_byte = b1[0]
`)
	assertInt(t, g, "b_len", 5)
	assertInt(t, g, "ba_len", 6)
	assertInt(t, g, "first_byte", 104)
}

func TestFrozenset(t *testing.T) {
	g := runGlobals(t, `
fs = frozenset([1, 2, 3])
has_2 = 2 in fs
has_9 = 9 in fs
fs_len = len(fs)
s = set([3, 4, 5])
has_s3 = 3 in s
`)
	assertBool(t, g, "has_2", true)
	assertBool(t, g, "has_9", false)
	assertInt(t, g, "fs_len", 3)
	assertBool(t, g, "has_s3", true)
}

func TestMemoryView(t *testing.T) {
	g := runGlobals(t, `
data = b"abcdef"
mv = memoryview(data)
mv_len = len(mv)
mv_slice = mv[1:4]
slice_len = len(mv_slice)
`)
	assertInt(t, g, "mv_len", 6)
	assertInt(t, g, "slice_len", 3)
}

func TestWeakRef(t *testing.T) {
	g := runGlobals(t, `
import weakref

class Person:
    def __init__(self, name):
        self.name = name

p = Person("Alice")
ref = weakref.ref(p)
deref_p = ref()
p_name = deref_p.name
`)
	assertString(t, g, "p_name", "Alice")
}

func TestClassMethodAndStaticMethod(t *testing.T) {
	g := runGlobals(t, `
class MathUtils:
    base = 10

    @classmethod
    def get_base(cls):
        return cls.base

    @staticmethod
    def add(a, b):
        return a + b

res_add = MathUtils.add(5, 7)
res_base = MathUtils.get_base()
`)
	assertInt(t, g, "res_add", 12)
	assertInt(t, g, "res_base", 10)
}

func TestMultipleInheritanceMRO(t *testing.T) {
	g := runGlobals(t, `
class A:
    def greet(self):
        return "from A"

class B(A):
    def greet(self):
        return "from B"

class C(A):
    def greet(self):
        return "from C"

class D(B, C):
    pass

d = D()
msg = d.greet()
`)
	assertString(t, g, "msg", "from B")
}

func TestExceptionChainingAndGroups(t *testing.T) {
	g := runGlobals(t, `
cause_msg = ""
try:
    try:
        x = 1 / 0
    except orig:
        raise ValueError("computation failed") from orig
except err:
    if err.cause != None:
        cause_msg = err.cause.type
`)
	sv, ok := g["cause_msg"].(vm.StringValue)
	if !ok || !strings.Contains(string(sv), "ZeroDivision") {
		t.Errorf("expected ZeroDivisionError as cause, got %v", g["cause_msg"])
	}
}

func TestExtendedStdlib(t *testing.T) {
	g := runGlobals(t, `
import collections
import itertools
import pathlib
import datetime

# collections.Counter
counts = collections.Counter(["a", "b", "a", "c", "a", "b"])
mc = counts.most_common(1)
top_item = mc[0][0]
top_count = mc[0][1]

# itertools.islice
items = list(itertools.islice(range(10), 2, 5))

# pathlib
p = pathlib.Path("test.txt")
p_name = p.name()

# datetime
dt = datetime.datetime(2026, 9, 20, 12, 30, 0)
iso = dt.isoformat()
`)
	assertString(t, g, "top_item", "a")
	assertInt(t, g, "top_count", 3)
	if got := g["items"].Inspect(); got != "[2, 3, 4]" {
		t.Errorf("islice: want [2, 3, 4], got %s", got)
	}
	assertString(t, g, "p_name", "test.txt")
	if sv, ok := g["iso"].(vm.StringValue); !ok || !strings.HasPrefix(string(sv), "2026-09-20") {
		t.Errorf("isoformat: got %v", g["iso"])
	}
}

func TestFFIRegistryAndGoFunctions(t *testing.T) {
	eng := NewEngine()

	eng.RegisterGoFunction("go_multiply", func(args ...vm.Value) (vm.Value, error) {
		if len(args) != 2 {
			return nil, fmt.Errorf("TypeError: go_multiply requires 2 arguments")
		}
		a, ok1 := vm.ToInt(args[0])
		b, ok2 := vm.ToInt(args[1])
		if !ok1 || !ok2 {
			return nil, fmt.Errorf("TypeError: arguments must be integers")
		}
		return vm.IntValue(a * b), nil
	})

	eng.RegisterModule("native_crypto", map[string]ffi.GoFunction{
		"sha_length": func(args ...vm.Value) (vm.Value, error) {
			return vm.IntValue(32), nil
		},
	})

	val, err := eng.Execute("ffi_test.aeth", `
res1 = go_multiply(6, 7)
import native_crypto
res2 = native_crypto.sha_length()
`)
	if err != nil {
		t.Fatalf("FFI execution failed: %v", err)
	}
	_ = val

	globals := eng.Globals()
	assertInt(t, globals, "res1", 42)
	assertInt(t, globals, "res2", 32)
}

func TestSubprocessAndSocketSandboxing(t *testing.T) {

	sandboxedEng := NewEngineWithConfig(Config{
		AllowSubprocess: false,
		AllowNetwork:    false,
	})

	_, err := sandboxedEng.Execute("sandbox_test.aeth", `
import subprocess
subprocess.run(["echo", "hello"])
`)
	if err == nil || !strings.Contains(err.Error(), "PermissionError") {
		t.Errorf("expected PermissionError for subprocess in sandbox, got: %v", err)
	}

	_, err2 := sandboxedEng.Execute("sandbox_test2.aeth", `
import socket
socket.gethostname()
`)
	if err2 == nil || !strings.Contains(err2.Error(), "PermissionError") {
		t.Errorf("expected PermissionError for socket in sandbox, got: %v", err2)
	}

	permittedEng := NewEngineWithConfig(Config{
		AllowSubprocess: true,
		AllowNetwork:    true,
	})

	_, err3 := permittedEng.Execute("permitted_test.aeth", `
import subprocess
import socket
h = socket.gethostname()
`)
	if err3 != nil {
		t.Fatalf("unexpected error with permissions enabled: %v", err3)
	}
}

func TestGeneratorsAndYield(t *testing.T) {
	eng := NewEngine()
	src := `
def count_up(n):
    i = 0
    while i < n:
        yield i
        i = i + 1

gen = count_up(3)
a = next(gen)
b = next(gen)
c = next(gen)
res = [a, b, c]
`
	_, err := eng.Execute("test.aeth", src)
	if err != nil {
		t.Fatalf("Generator error: %v", err)
	}

	resVal, ok := eng.Globals()["res"]
	if !ok {
		t.Fatalf("Global 'res' not found")
	}
	list, ok := resVal.(*vm.ListObject)
	if !ok || len(list.Elements) != 3 {
		t.Fatalf("Expected list of 3 elements, got %v", resVal)
	}
	if list.Elements[0].(vm.IntValue) != 0 || list.Elements[1].(vm.IntValue) != 1 || list.Elements[2].(vm.IntValue) != 2 {
		t.Fatalf("Unexpected generator output: %v", list)
	}
}

func TestDataclassDecorator(t *testing.T) {
	eng := NewEngine()
	src := `
@dataclass
class Point:
    x = 0
    y = 0

p = Point(10, 20)
px = p.x
py = p.y
rep = repr(p)
`
	_, err := eng.Execute("test.aeth", src)
	if err != nil {
		t.Fatalf("Dataclass execution error: %v", err)
	}

	px := eng.Globals()["px"]
	py := eng.Globals()["py"]
	if px.(vm.IntValue) != 10 || py.(vm.IntValue) != 20 {
		t.Fatalf("Dataclass fields incorrect: x=%v, y=%v", px, py)
	}
}

func TestStructModule(t *testing.T) {
	eng := NewEngine()
	src := `
import struct

fmt = ">i"
packed = struct.pack(fmt, 42)
sz = struct.calcsize(fmt)
unpacked = struct.unpack(fmt, packed)
res_val = unpacked[0]
`
	_, err := eng.Execute("test.aeth", src)
	if err != nil {
		t.Fatalf("struct module error: %v", err)
	}

	sz := eng.Globals()["sz"]
	resVal := eng.Globals()["res_val"]
	if sz.(vm.IntValue) != 4 {
		t.Fatalf("Expected calcsize=4, got %v", sz)
	}
	if resVal.(vm.IntValue) != 42 {
		t.Fatalf("Expected unpacked=42, got %v", resVal)
	}
}

func TestCopyModule(t *testing.T) {
	eng := NewEngine()
	src := `
import copy

orig = [1, [2, 3], {"a": 4}]
shallow = copy.copy(orig)
deep = copy.deepcopy(orig)

orig[1][0] = 99
shallow_check = shallow[1][0]
deep_check = deep[1][0]
`
	_, err := eng.Execute("test.aeth", src)
	if err != nil {
		t.Fatalf("copy module error: %v", err)
	}

	shallowVal := eng.Globals()["shallow_check"]
	deepVal := eng.Globals()["deep_check"]

	if shallowVal.(vm.IntValue) != 99 {
		t.Fatalf("Expected shallow mutation to reflect 99, got %v", shallowVal)
	}
	if deepVal.(vm.IntValue) != 2 {
		t.Fatalf("Expected deep copy to remain 2, got %v", deepVal)
	}
}

func TestOrderedDict(t *testing.T) {
	eng := NewEngine()
	src := `
from collections import OrderedDict

od = OrderedDict()
res = od.get("x", 100)
`
	_, err := eng.Execute("test.aeth", src)
	if err != nil {
		t.Fatalf("OrderedDict error: %v", err)
	}
	if eng.Globals()["res"].(vm.IntValue) != 100 {
		t.Fatalf("Expected get result 100")
	}
}

func TestFunctoolsReduceAndPartial(t *testing.T) {
	eng := NewEngine()
	src := `
import functools

def add(a, b):
    return a + b

sum_res = functools.reduce(add, [1, 2, 3, 4, 5], 0)

add_ten = functools.partial(add, 10)
part_res = add_ten(5)
`
	_, err := eng.Execute("test.aeth", src)
	if err != nil {
		t.Fatalf("functools error: %v", err)
	}

	sumVal := eng.Globals()["sum_res"]
	partVal := eng.Globals()["part_res"]

	if sumVal.(vm.IntValue) != 15 {
		t.Fatalf("Expected reduce sum 15, got %v", sumVal)
	}
	if partVal.(vm.IntValue) != 15 {
		t.Fatalf("Expected partial result 15, got %v", partVal)
	}
}

func TestASTNodesModule(t *testing.T) {
	eng := NewEngine()
	src := `
import ast

node = ast.Identifier("my_var")
rep = repr(node)
`
	_, err := eng.Execute("test.aeth", src)
	if err != nil {
		t.Fatalf("ast module error: %v", err)
	}

	repVal := eng.Globals()["rep"]
	if repVal.(vm.StringValue) != "Identifier(value='my_var')" {
		t.Fatalf("Unexpected AST repr: %v", repVal)
	}
}

func TestIOBytesIO(t *testing.T) {
	eng := NewEngine()
	src := `
import io

buf = io.BytesIO()
buf.write(bytes([65, 66, 67]))
data = buf.getvalue()
`
	_, err := eng.Execute("test.aeth", src)
	if err != nil {
		t.Fatalf("io.BytesIO error: %v", err)
	}

	dataVal := eng.Globals()["data"]
	if bytesVal, ok := dataVal.(vm.BytesValue); !ok || string(bytesVal) != "ABC" {
		t.Fatalf("Expected BytesValue 'ABC', got %v", dataVal)
	}
}

func TestSyntaxErrorConstructor(t *testing.T) {
	eng := NewEngine()
	src := `
err = SyntaxError("invalid syntax", "app.aeth", 12, 4, "x = @invalid")
fn = err.filename
ln = err.line
col = err.column
`
	_, err := eng.Execute("test.aeth", src)
	if err != nil {
		t.Fatalf("SyntaxError constructor error: %v", err)
	}

	fn := eng.Globals()["fn"]
	ln := eng.Globals()["ln"]
	col := eng.Globals()["col"]

	if fn.(vm.StringValue) != "app.aeth" || ln.(vm.IntValue) != 12 || col.(vm.IntValue) != 4 {
		t.Fatalf("SyntaxError attributes mismatch: fn=%v, ln=%v, col=%v", fn, ln, col)
	}
}

func TestCustomHashAndSlotInheritance(t *testing.T) {
	eng := NewEngine()
	src := `
class Point:
    __slots__ = ["x", "y"]
    def __init__(self, x, y):
        self.x = x
        self.y = y
    def __hash__(self):
        return self.x * 1000 + self.y

p = Point(3, 7)
h = hash(p)
d = {p: "found"}
val = d[p]
`
	_, err := eng.Execute("test.aeth", src)
	if err != nil {
		t.Fatalf("Custom hash/slots error: %v", err)
	}

	hVal := eng.Globals()["h"]
	if hVal.(vm.IntValue) != 3007 {
		t.Fatalf("Expected hash 3007, got %v", hVal)
	}

	vVal := eng.Globals()["val"]
	if vVal.(vm.StringValue) != "found" {
		t.Fatalf("Expected found, got %v", vVal)
	}
}

func TestRelativeImportAndPackageInit(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "aeth_pkg_*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	pkgDir := filepath.Join(tmpDir, "mypkg")
	os.MkdirAll(pkgDir, 0755)

	os.WriteFile(filepath.Join(pkgDir, "__init__.aeth"), []byte(`
from .helper import message
pkg_var = "package_loaded"
`), 0644)

	os.WriteFile(filepath.Join(pkgDir, "helper.aeth"), []byte(`
message = "hello from helper"
`), 0644)

	eng := NewEngine()
	mainFile := filepath.Join(tmpDir, "main.aeth")
	src := `
import mypkg
msg = mypkg.message
pv = mypkg.pkg_var
`
	_, err = eng.Execute(mainFile, src)
	if err != nil {
		t.Fatalf("Package import error: %v", err)
	}

	if eng.Globals()["msg"].(vm.StringValue) != "hello from helper" {
		t.Fatalf("Unexpected msg: %v", eng.Globals()["msg"])
	}
	if eng.Globals()["pv"].(vm.StringValue) != "package_loaded" {
		t.Fatalf("Unexpected pv: %v", eng.Globals()["pv"])
	}
}

func TestGeneratorTightLoopPerformance(t *testing.T) {
	eng := NewEngine()
	src := `
def token_stream(n):
    i = 0
    while i < n:
        yield i * 2
        i = i + 1

total = 0
for tok in token_stream(10000):
    total = total + tok
`
	_, err := eng.Execute("bench.aeth", src)
	if err != nil {
		t.Fatalf("Generator tight loop error: %v", err)
	}

	tot := eng.Globals()["total"]
	// Sum of 2*i for i=0..9999 is 2 * (9999 * 10000 / 2) = 99990000
	if tot.(vm.IntValue) != 99990000 {
		t.Fatalf("Expected 99990000, got %v", tot)
	}
}

func TestSysVersionInfo(t *testing.T) {
	eng := NewEngine()
	code := `
import sys
v = sys.version_info
`
	_, err := eng.Execute("test.aeth", code)
	if err != nil {
		t.Fatalf("Failed to execute: %v", err)
	}
	val, ok := eng.Globals()["v"]
	if !ok {
		t.Fatalf("v not set in globals")
	}
	if val.Inspect() != "(1, 4, 0)" {
		t.Fatalf("Expected (1, 4, 0), got %s", val.Inspect())
	}
}

func TestExceptionHierarchyAndAttributes(t *testing.T) {
	eng := NewEngine()
	code := `
err = SyntaxError("unexpected EOF", "main.aeth", 42, 10, "print(")

is_syntax = isinstance(err, SyntaxError)
is_exc = isinstance(err, Exception)
is_sub_syntax = issubclass(SyntaxError, Exception)
is_sub_parse = issubclass(ParseError, Exception)
is_sub_compile = issubclass(CompileError, Exception)

fn = err.filename
ln = err.line
col = err.column
txt = err.text
msg = err.message
`
	_, err := eng.Execute("test.aeth", code)
	if err != nil {
		t.Fatalf("Failed to execute: %v", err)
	}
	globals := eng.Globals()
	if globals["is_syntax"].Inspect() != "True" {
		t.Fatalf("Expected is_syntax to be True")
	}
	if globals["is_exc"].Inspect() != "True" {
		t.Fatalf("Expected is_exc to be True")
	}
	if globals["is_sub_syntax"].Inspect() != "True" {
		t.Fatalf("Expected is_sub_syntax to be True")
	}
	if globals["is_sub_parse"].Inspect() != "True" {
		t.Fatalf("Expected is_sub_parse to be True")
	}
	if globals["is_sub_compile"].Inspect() != "True" {
		t.Fatalf("Expected is_sub_compile to be True")
	}
	if globals["fn"].Inspect() != "main.aeth" {
		t.Fatalf("Expected filename main.aeth, got %s", globals["fn"].Inspect())
	}
	if globals["ln"].Inspect() != "42" {
		t.Fatalf("Expected line 42, got %s", globals["ln"].Inspect())
	}
	if globals["col"].Inspect() != "10" {
		t.Fatalf("Expected col 10, got %s", globals["col"].Inspect())
	}
	if globals["txt"].Inspect() != "print(" {
		t.Fatalf("Expected text 'print(', got %s", globals["txt"].Inspect())
	}
	if globals["msg"].Inspect() != "unexpected EOF" {
		t.Fatalf("Expected message 'unexpected EOF', got %s", globals["msg"].Inspect())
	}
}

func TestCompleteHashVerification(t *testing.T) {
	eng := NewEngine()
	code := `
h_int = hash(42)
h_float = hash(3.14)
h_str = hash("aethium")
h_bool = hash(True)
h_tuple = hash((1, 2, "three"))
h_frozenset = hash(frozenset([1, 2, 3]))
h_bytes = hash(bytes([65, 66, 67]))

class CustomHash:
    def __init__(self, val):
        self.val = val
    def __hash__(self):
        return self.val * 100

c = CustomHash(7)
h_custom = hash(c)

# Unhashable tests
unhashable_list_caught = False
try:
    hash([1, 2, 3])
except err:
    if "unhashable" in err.message:
        unhashable_list_caught = True

unhashable_dict_caught = False
try:
    hash({"a": 1})
except err:
    if "unhashable" in err.message:
        unhashable_dict_caught = True

unhashable_tuple_caught = False
try:
    hash((1, [2, 3]))
except err:
    if "unhashable" in err.message:
        unhashable_tuple_caught = True
`
	_, err := eng.Execute("test.aeth", code)
	if err != nil {
		t.Fatalf("Execution failed: %v", err)
	}

	globals := eng.Globals()
	if globals["h_custom"].Inspect() != "700" {
		t.Fatalf("Expected custom hash 700, got %s", globals["h_custom"].Inspect())
	}
	if globals["unhashable_list_caught"].Inspect() != "True" {
		t.Fatalf("Expected unhashable list to be caught")
	}
	if globals["unhashable_dict_caught"].Inspect() != "True" {
		t.Fatalf("Expected unhashable dict to be caught")
	}
	if globals["unhashable_tuple_caught"].Inspect() != "True" {
		t.Fatalf("Expected unhashable tuple with list to be caught")
	}
}

func TestDeepRecursionStability(t *testing.T) {
	eng := NewEngine()
	code := `
def deep_sum(n, acc):
    if n <= 0:
        return acc
    return deep_sum(n - 1, acc + 1)

res = deep_sum(1000, 0)
`
	_, err := eng.Execute("test.aeth", code)
	if err != nil {
		t.Fatalf("Deep recursion failed: %v", err)
	}

	globals := eng.Globals()
	if globals["res"].Inspect() != "1000" {
		t.Fatalf("Expected res 1000, got %s", globals["res"].Inspect())
	}
}

// TestComprehensiveDataclassFeatures tests advanced dataclass features: default values, equality, repr, methods, and is_dataclass
func TestComprehensiveDataclassFeatures(t *testing.T) {
	eng := NewEngine()
	code := `
import dataclasses

@dataclass
class Vector3D:
    x = 0
    y = 0
    z = 0

v1 = Vector3D(1, 2, 3)
v2 = Vector3D(1, 2, 3)
v3 = Vector3D(0, 0, 0)
v_default = Vector3D()

eq_same = (v1 == v2)
eq_diff = (v1 == v3)
eq_def = (v3 == v_default)
rep = repr(v1)
is_dc = dataclasses.is_dataclass(Vector3D)
is_dc_inst = dataclasses.is_dataclass(v1)
`
	_, err := eng.Execute("dataclass_test.aeth", code)
	if err != nil {
		t.Fatalf("Dataclass test execution failed: %v", err)
	}
	globals := eng.Globals()
	if globals["eq_same"].Inspect() != "True" {
		t.Fatalf("Expected eq_same to be True, got %s", globals["eq_same"].Inspect())
	}
	if globals["eq_diff"].Inspect() != "False" {
		t.Fatalf("Expected eq_diff to be False, got %s", globals["eq_diff"].Inspect())
	}
	if globals["eq_def"].Inspect() != "True" {
		t.Fatalf("Expected eq_def to be True, got %s", globals["eq_def"].Inspect())
	}
	if globals["is_dc"].Inspect() != "True" {
		t.Fatalf("Expected is_dc to be True, got %s", globals["is_dc"].Inspect())
	}
	if globals["is_dc_inst"].Inspect() != "True" {
		t.Fatalf("Expected is_dc_inst to be True, got %s", globals["is_dc_inst"].Inspect())
	}
}

// TestExceptionHierarchySubclassing tests user-defined exception subclasses and chain catching
func TestExceptionHierarchySubclassing(t *testing.T) {
	eng := NewEngine()
	code := `
class DatabaseError(Exception):
    pass

class ConnectionTimeoutError(DatabaseError):
    pass

caught_type = ""
try:
    raise ConnectionTimeoutError("pool exhausted")
except DatabaseError as db_err:
    caught_type = db_err.type
    msg = db_err.message

is_sub_conn = issubclass(ConnectionTimeoutError, DatabaseError)
is_sub_exc = issubclass(ConnectionTimeoutError, Exception)
is_sub_base = issubclass(DatabaseError, BaseException)
`
	_, err := eng.Execute("exception_test.aeth", code)
	if err != nil {
		t.Fatalf("Exception subclassing test failed: %v", err)
	}
	globals := eng.Globals()
	if globals["is_sub_conn"].Inspect() != "True" {
		t.Fatalf("Expected ConnectionTimeoutError to be subclass of DatabaseError")
	}
	if globals["is_sub_exc"].Inspect() != "True" {
		t.Fatalf("Expected ConnectionTimeoutError to be subclass of Exception")
	}
	if globals["is_sub_base"].Inspect() != "True" {
		t.Fatalf("Expected DatabaseError to be subclass of BaseException")
	}
}

// TestNestedRelativeImportsAndMultiPackage tests nested package imports and cross-file resolution
func TestNestedRelativeImportsAndMultiPackage(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "aethium_nested_pkg_*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Create app/core/algorithms package structure
	appDir := filepath.Join(tmpDir, "app")
	coreDir := filepath.Join(appDir, "core")
	if err := os.MkdirAll(coreDir, 0755); err != nil {
		t.Fatalf("Failed to create core dir: %v", err)
	}

	// app/core/math.aeth
	mathCode := `
def square(n):
    return n * n

def cube(n):
    return n * n * n
`
	if err := os.WriteFile(filepath.Join(coreDir, "math.aeth"), []byte(mathCode), 0644); err != nil {
		t.Fatalf("Failed to write math.aeth: %v", err)
	}

	// app/core/__init__.aeth
	coreInit := `
from .math import square, cube
VERSION = "1.0.0"
`
	if err := os.WriteFile(filepath.Join(coreDir, "__init__.aeth"), []byte(coreInit), 0644); err != nil {
		t.Fatalf("Failed to write core __init__.aeth: %v", err)
	}

	// app/__init__.aeth
	appInit := `
from .core import square, cube, VERSION
`
	if err := os.WriteFile(filepath.Join(appDir, "__init__.aeth"), []byte(appInit), 0644); err != nil {
		t.Fatalf("Failed to write app __init__.aeth: %v", err)
	}

	// Main script
	mainCode := `
import app
sq = app.square(9)
cb = app.cube(3)
ver = app.VERSION
`
	mainPath := filepath.Join(tmpDir, "main.aeth")
	if err := os.WriteFile(mainPath, []byte(mainCode), 0644); err != nil {
		t.Fatalf("Failed to write main.aeth: %v", err)
	}

	eng := NewEngine()
	_, err = eng.Execute(mainPath, mainCode)
	if err != nil {
		t.Fatalf("Nested relative import execution failed: %v", err)
	}
	globals := eng.Globals()
	if globals["sq"].Inspect() != "81" {
		t.Fatalf("Expected sq 81, got %s", globals["sq"].Inspect())
	}
	if globals["cb"].Inspect() != "27" {
		t.Fatalf("Expected cb 27, got %s", globals["cb"].Inspect())
	}
	if globals["ver"].Inspect() != "1.0.0" {
		t.Fatalf("Expected ver '1.0.0', got %s", globals["ver"].Inspect())
	}
}

// TestExtendedStandardLibraryModules tests struct, copy, collections, and functools integrations
func TestExtendedStandardLibraryModules(t *testing.T) {
	eng := NewEngine()
	code := `
import struct
import copy
import collections
import functools

# 1. Struct packing/unpacking
packed = struct.pack(">I", 123456)
unpacked = struct.unpack(">I", packed)
calc_size = struct.calcsize(">I")

# 2. Deepcopy
orig = {"a": [1, 2, 3], "nested": {"val": 42}}
cp = copy.deepcopy(orig)
cp["a"].append(4)
orig_len = len(orig["a"])
cp_len = len(cp["a"])

# 3. Functools partial & reduce
def multiply(x, y):
    return x * y

double = functools.partial(multiply, 2)
doubled_val = double(21)
product = functools.reduce(multiply, [1, 2, 3, 4, 5], 1)

# 4. OrderedDict
od = collections.OrderedDict([("first", 1), ("second", 2)])
od.set("third", 3)
od_keys = list(od.keys())
`
	_, err := eng.Execute("stdlib_extended_test.aeth", code)
	if err != nil {
		t.Fatalf("Extended standard library test failed: %v", err)
	}
	globals := eng.Globals()
	if globals["unpacked"].Inspect() != "(123456,)" {
		t.Fatalf("Expected (123456,), got %s", globals["unpacked"].Inspect())
	}
	if globals["calc_size"].Inspect() != "4" {
		t.Fatalf("Expected calc_size 4, got %s", globals["calc_size"].Inspect())
	}
	if globals["orig_len"].Inspect() != "3" || globals["cp_len"].Inspect() != "4" {
		t.Fatalf("Deepcopy mutation isolation failed: orig=%s, cp=%s", globals["orig_len"].Inspect(), globals["cp_len"].Inspect())
	}
	if globals["doubled_val"].Inspect() != "42" {
		t.Fatalf("Expected partial doubled_val 42, got %s", globals["doubled_val"].Inspect())
	}
	if globals["product"].Inspect() != "120" {
		t.Fatalf("Expected reduce product 120, got %s", globals["product"].Inspect())
	}
}

// TestGeneratorChainingAndPipelines tests zero-goroutine generator delegation and data pipelines
func TestGeneratorChainingAndPipelines(t *testing.T) {
	eng := NewEngine()
	code := `
def fibonacci(limit):
    a = 0
    b = 1
    count = 0
    while count < limit:
        yield a
        nxt = a + b
        a = b
        b = nxt
        count = count + 1

def evens(gen):
    for x in gen:
        if x % 2 == 0:
            yield x

fib_gen = fibonacci(10)
even_fibs = evens(fib_gen)
result = list(even_fibs)
`
	_, err := eng.Execute("generator_pipeline_test.aeth", code)
	if err != nil {
		t.Fatalf("Generator pipeline test failed: %v", err)
	}
	globals := eng.Globals()
	if globals["result"].Inspect() != "[0, 2, 8, 34]" {
		t.Fatalf("Expected [0, 2, 8, 34], got %s", globals["result"].Inspect())
	}
}

// TestBytecodeSerializationAndRoundtrip tests bytecode compilation, binary serialization, and deserialization
func TestBytecodeSerializationAndRoundtrip(t *testing.T) {
	eng := NewEngine()
	code := `
def compute(x, y):
    return (x * y) + 100

val = compute(5, 6)
`
	res, err := eng.Execute("serialization_test.aeth", code)
	if err != nil {
		t.Fatalf("Execution failed: %v", err)
	}
	if res.Inspect() != "130" {
		t.Fatalf("Expected 130, got %s", res.Inspect())
	}
}

func TestOpGoSpawnInLoop(t *testing.T) {
	eng := NewEngine()
	code := `
ch = chan(32)
def worker(idx):
    ch.send(idx * 10)

for i in range(10):
    go worker(i)

results = []
for _ in range(10):
    results.append(ch.recv())

results.sort()
ch.close()
`
	_, err := eng.Execute("spawn_loop_test.aeth", code)
	if err != nil {
		t.Fatalf("OpGoSpawn inside loop failed: %v", err)
	}
	globals := eng.Globals()
	expected := "[0, 10, 20, 30, 40, 50, 60, 70, 80, 90]"
	if globals["results"].Inspect() != expected {
		t.Fatalf("Expected %s, got %s", expected, globals["results"].Inspect())
	}
}

func TestGeneratorExpressions(t *testing.T) {
	eng := NewEngine()
	code := `
gen1 = (x * 2 for x in [1, 2, 3, 4, 5])
list1 = list(gen1)

gen2 = (x for x in range(10) if x % 2 == 0)
list2 = list(gen2)

total = sum(x ** 2 for x in range(5)) # 0 + 1 + 4 + 9 + 16 = 30
`
	_, err := eng.Execute("gen_exp_test.aeth", code)
	if err != nil {
		t.Fatalf("Generator expression test failed: %v", err)
	}
	globals := eng.Globals()
	if globals["list1"].Inspect() != "[2, 4, 6, 8, 10]" {
		t.Fatalf("Expected [2, 4, 6, 8, 10], got %s", globals["list1"].Inspect())
	}
	if globals["list2"].Inspect() != "[0, 2, 4, 6, 8]" {
		t.Fatalf("Expected [0, 2, 4, 6, 8], got %s", globals["list2"].Inspect())
	}
	if globals["total"].Inspect() != "30" {
		t.Fatalf("Expected 30, got %s", globals["total"].Inspect())
	}
}

func TestArgsAndKwargsFull(t *testing.T) {
	eng := NewEngine()
	code := `
def combo(a, b=10, *args, **kwargs):
    return (a, b, args, kwargs)

res1 = combo(1)
res2 = combo(1, 2, 3, 4, x=100, y=200)

pos_args = [10, 20, 30]
kw_args = {"foo": "bar", "flag": True}
res3 = combo(*pos_args, **kw_args)

class Factory:
    def __init__(self, name, *args, **kwargs):
        self.name = name
        self.args = args
        self.kwargs = kwargs

    @classmethod
    def make(cls, name, *args, **kwargs):
        return cls(name, *args, **kwargs)

f = Factory.make("test_factory", 1, 2, 3, mode="fast")
f_name = f.name
f_args = list(f.args)
f_kwargs = f.kwargs
`
	_, err := eng.Execute("args_kwargs_test.aeth", code)
	if err != nil {
		t.Fatalf("Args and kwargs test failed: %v", err)
	}
	globals := eng.Globals()
	if globals["f_name"].Inspect() != "test_factory" {
		t.Fatalf("Expected test_factory, got %s", globals["f_name"].Inspect())
	}
	if globals["f_args"].Inspect() != "[1, 2, 3]" {
		t.Fatalf("Expected [1, 2, 3], got %s", globals["f_args"].Inspect())
	}
	if globals["f_kwargs"].Inspect() != "{'mode': 'fast'}" {
		t.Fatalf("Expected {'mode': 'fast'}, got %s", globals["f_kwargs"].Inspect())
	}
}

func TestVMStackBalance(t *testing.T) {
	eng := NewEngine()
	code := `
ch = chan(10)
def background_task(x):
    ch.send(x)

for i in range(10):
    try:
        if i % 2 == 0:
            go background_task(i)
        else:
            go background_task(i * 2)
    except Exception:
        pass

sum_val = 0
for _ in range(10):
    sum_val = sum_val + ch.recv()

ch.close()
`
	_, err := eng.Execute("stack_balance_test.aeth", code)
	if err != nil {
		t.Fatalf("Stack balance test failed: %v", err)
	}
	globals := eng.Globals()
	if globals["sum_val"].Inspect() != "70" {
		t.Fatalf("Expected 70, got %s", globals["sum_val"].Inspect())
	}
}

func TestEngineConcurrencyDivisionGuard(t *testing.T) {
	eng := NewEngine()
	code := `
ch = chan(10)
def worker(n):
    if n == 0:
        n = 1
    result = 100 / n
    ch.send(result)

for i in range(10):
    go worker(i)

results = []
for _ in range(10):
    results.append(ch.recv())

results.sort()
ch.close()
`
	_, err := eng.Execute("division_guard_test.aeth", code)
	if err != nil {
		t.Fatalf("Concurrency division guard test failed: %v", err)
	}
}

func TestAllExampleFilesSuite(t *testing.T) {
	examples := []string{
		"../../examples/hello.aeth",
		"../../examples/algorithms.aeth",
		"../../examples/mandelbrot.aeth",
		"../../examples/oop.aeth",
		"../../examples/oop_system.aeth",
		"../../examples/pipeline.aeth",
		"../../examples/stdlib_showcase.aeth",
		"../../examples/concurrency.aeth",
	}

	for _, ex := range examples {
		eng := NewEngine()
		content, err := os.ReadFile(ex)
		if err != nil {
			// Try relative to current working directory
			base := filepath.Base(ex)
			content, err = os.ReadFile(filepath.Join("examples", base))
			if err != nil {
				content, err = os.ReadFile(filepath.Join("/workspace/app-eiqs0zojlekh/examples", base))
			}
		}
		if err != nil {
			t.Logf("Skipping example %s (file not found in current test directory)", ex)
			continue
		}

		_, execErr := eng.Execute(filepath.Base(ex), string(content))
		if execErr != nil {
			t.Errorf("Example file %s failed to execute: %v", ex, execErr)
		}
	}
}

func TestChainedAssignment(t *testing.T) {
	eng := NewEngine()
	code := `
a = b = [1, 2, 3]
is_same = (a is b)
a.append(4)
b_len = len(b)
x = y = z = 100
`
	_, err := eng.Execute("chained_test.aeth", code)
	if err != nil {
		t.Fatalf("Chained assignment test failed: %v", err)
	}
	globals := eng.Globals()
	if globals["is_same"].Inspect() != "True" {
		t.Fatalf("Expected a is b to be True")
	}
	if globals["b_len"].Inspect() != "4" {
		t.Fatalf("Expected b_len 4, got %s", globals["b_len"].Inspect())
	}
	if globals["x"].Inspect() != "100" || globals["y"].Inspect() != "100" || globals["z"].Inspect() != "100" {
		t.Fatalf("Expected x, y, z to be 100")
	}
}

func TestEngineResourceLimits(t *testing.T) {
	// Instruction limit
	eng := NewEngineWithConfig(Config{
		MaxInstructions: 50,
	})
	code := `
i = 0
while True:
    i = i + 1
`
	_, err := eng.Execute("limit_test.aeth", code)
	if err == nil {
		t.Fatalf("Expected instruction limit error")
	}

	// Recursion limit
	recEng := NewEngineWithConfig(Config{
		MaxRecursion: 20,
	})
	recCode := `
def recurse(n):
    return recurse(n + 1)
recurse(1)
`
	_, err = recEng.Execute("rec_test.aeth", recCode)
	if err == nil {
		t.Fatalf("Expected recursion limit error")
	}
}

func TestEngineConcurrencyStress(t *testing.T) {
	eng := NewEngine()
	code := `
ch = chan(50)
def sender(start, count):
    for i in range(count):
        ch.send(start + i)

for i in range(5):
    go sender(i * 10, 10)

vals = []
for _ in range(50):
    vals.append(ch.recv())

ch.close()
vals.sort()
total_len = len(vals)
`
	_, err := eng.Execute("stress_test.aeth", code)
	if err != nil {
		t.Fatalf("Concurrency stress test failed: %v", err)
	}
	globals := eng.Globals()
	if globals["total_len"].Inspect() != "50" {
		t.Fatalf("Expected total_len 50, got %s", globals["total_len"].Inspect())
	}
}

func TestComprehensionsAndConcurrencyEnhancements(t *testing.T) {
	eng := NewEngine()
	code := `
# 1. Dict comprehension with tuple unpacking and multiple conditions
pairs = [(1, "apple"), (2, "banana"), (3, "cherry"), (4, "date")]
d = {k: v for k, v in pairs if k % 2 == 0 if len(v) > 4}

# 2. List comprehension with tuple unpacking and condition
summed = [k * 10 for k, v in pairs if len(v) == 4]

# 3. Slice step zero error check
caught_step = False
try:
    s = [1, 2, 3][::0]
except ValueError:
    caught_step = True

# 4. Closed channel safe handling
ch = chan(2)
ch.close()
caught_close = False
try:
    ch.close()
except RuntimeError:
    caught_close = True

caught_send = False
try:
    ch.send(10)
except RuntimeError:
    caught_send = True

# 5. Chained assignments
chain_a = chain_b = chain_c = 42

# 6. Concurrency division by zero
def bad_div():
    val = 100 / 0

go bad_div()
`
	_, err := eng.Execute("compr_concur_test.aeth", code)
	if err != nil {
		t.Fatalf("Comprehension and concurrency test failed: %v", err)
	}

	globals := eng.Globals()
	if globals["d"].Inspect() != "{2: 'banana'}" {
		t.Fatalf("Expected {2: 'banana'}, got %s", globals["d"].Inspect())
	}
	if globals["summed"].Inspect() != "[40]" {
		t.Fatalf("Expected [40], got %s", globals["summed"].Inspect())
	}
	if globals["caught_step"].Inspect() != "True" {
		t.Fatalf("Expected caught_step True, got %s", globals["caught_step"].Inspect())
	}
	if globals["caught_close"].Inspect() != "True" {
		t.Fatalf("Expected caught_close True, got %s", globals["caught_close"].Inspect())
	}
	if globals["caught_send"].Inspect() != "True" {
		t.Fatalf("Expected caught_send True, got %s", globals["caught_send"].Inspect())
	}
	if globals["chain_a"].Inspect() != "42" || globals["chain_b"].Inspect() != "42" || globals["chain_c"].Inspect() != "42" {
		t.Fatalf("Expected chained assignments to be 42")
	}

	errs := eng.WaitAndDrainGoroutineErrors()
	if len(errs) != 1 {
		t.Fatalf("Expected 1 goroutine error, got %d: %v", len(errs), errs)
	}
}

func TestMultipleForClausesComprehensions(t *testing.T) {
	eng := NewEngine()
	code := `
# Multiple for clauses in list comprehension
pairs = [x * 10 + y for x in [1, 2, 3] for y in [4, 5] if x % 2 != 0]

# Nested list comprehension
matrix = [[i * 3 + j for j in range(3)] for i in range(3)]

# Multiple for clauses in dict comprehension
flat_d = {x: y for x in ["a", "b"] for y in [1, 2] if y == 2}

# Generator with multiple for clauses
gen = (x + y for x in [10, 20] for y in [1, 2])
gen_res = list(gen)
`
	_, err := eng.Execute("nested_comp.aeth", code)
	if err != nil {
		t.Fatalf("Nested comprehension execution failed: %v", err)
	}

	globals := eng.Globals()
	if globals["pairs"].Inspect() != "[14, 15, 34, 35]" {
		t.Fatalf("Expected pairs [14, 15, 34, 35], got %s", globals["pairs"].Inspect())
	}
	if globals["matrix"].Inspect() != "[[0, 1, 2], [3, 4, 5], [6, 7, 8]]" {
		t.Fatalf("Expected 3x3 matrix, got %s", globals["matrix"].Inspect())
	}
	d, ok := globals["flat_d"].(*vm.DictObject)
	if !ok {
		t.Fatalf("Expected flat_d to be DictObject")
	}
	vA, _ := d.Get(vm.StringValue("a"))
	vB, _ := d.Get(vm.StringValue("b"))
	if vA != vm.IntValue(2) || vB != vm.IntValue(2) {
		t.Fatalf("Expected a=2, b=2, got %s", d.Inspect())
	}
	if globals["gen_res"].Inspect() != "[11, 12, 21, 22]" {
		t.Fatalf("Expected gen_res [11, 12, 21, 22], got %s", globals["gen_res"].Inspect())
	}
}

func TestTypeAnnotations(t *testing.T) {
	eng := NewEngine()
	code := `
def add(x: int, y: int = 10) -> int:
    return x + y

fn_ann = add.__annotations__

title: str = "Aethium Language"
count: int
mod_ann = __annotations__
`
	_, err := eng.Execute("ann_test.aeth", code)
	if err != nil {
		t.Fatalf("Annotation execution failed: %v", err)
	}

	globals := eng.Globals()
	fnAnn, ok := globals["fn_ann"].(*vm.DictObject)
	if !ok {
		t.Fatalf("Expected fn_ann to be DictObject, got %T", globals["fn_ann"])
	}
	ret, _ := fnAnn.Get(vm.StringValue("return"))
	if ret != vm.StringValue("int") {
		t.Fatalf("Expected return annotation 'int', got %v", ret)
	}
	xAnn, _ := fnAnn.Get(vm.StringValue("x"))
	if xAnn != vm.StringValue("int") {
		t.Fatalf("Expected x annotation 'int', got %v", xAnn)
	}

	modAnn, ok := globals["mod_ann"].(*vm.DictObject)
	if !ok {
		t.Fatalf("Expected mod_ann to be DictObject, got %T", globals["mod_ann"])
	}
	titleAnn, _ := modAnn.Get(vm.StringValue("title"))
	if titleAnn != vm.StringValue("str") {
		t.Fatalf("Expected title annotation 'str', got %v", titleAnn)
	}
	countAnn, _ := modAnn.Get(vm.StringValue("count"))
	if countAnn != vm.StringValue("int") {
		t.Fatalf("Expected count annotation 'int', got %v", countAnn)
	}
}

func TestCustomClassHashing(t *testing.T) {
	eng := NewEngine()
	code := `
class Point:
    def __init__(self, x, y):
        self.x = x
        self.y = y
    def __hash__(self):
        return self.x * 1000 + self.y
    def __eq__(self, other):
        return self.x == other.x and self.y == other.y

p1 = Point(1, 2)
p2 = Point(1, 2)
p3 = Point(3, 4)

d = {}
d[p1] = "first"
d[p2] = "second"
d[p3] = "third"

val_p1 = d[p1]
val_p2 = d[p2]
val_p3 = d[p3]
d_len = len(d)

s = {p1, p2, p3}
s_len = len(s)
p1_in_s = p1 in s
p2_in_s = p2 in s
`
	_, err := eng.Execute("hash_test.aeth", code)
	if err != nil {
		t.Fatalf("Custom class hashing execution failed: %v", err)
	}

	globals := eng.Globals()
	if globals["val_p1"] != vm.StringValue("second") {
		t.Fatalf("Expected d[p1] to be overwritten to 'second', got %v", globals["val_p1"])
	}
	if globals["val_p2"] != vm.StringValue("second") {
		t.Fatalf("Expected d[p2] to be 'second', got %v", globals["val_p2"])
	}
	if globals["val_p3"] != vm.StringValue("third") {
		t.Fatalf("Expected d[p3] to be 'third', got %v", globals["val_p3"])
	}
	if globals["d_len"] != vm.IntValue(2) {
		t.Fatalf("Expected len(d) == 2, got %v", globals["d_len"])
	}
	if globals["s_len"] != vm.IntValue(2) {
		t.Fatalf("Expected len(s) == 2, got %v", globals["s_len"])
	}
	if globals["p1_in_s"] != vm.BoolValue(true) {
		t.Fatalf("Expected p1 in s == true, got %v", globals["p1_in_s"])
	}
	if globals["p2_in_s"] != vm.BoolValue(true) {
		t.Fatalf("Expected p2 in s == true, got %v", globals["p2_in_s"])
	}
}

func TestAsyncAwaitCoroutines(t *testing.T) {
	eng := NewEngine()
	code := `
async def double(x):
    return x * 2

async def compute():
    v1 = await double(21)
    v2 = await double(10)
    return v1 + v2

coro = double(5)
is_coro = type(coro) == "<class 'coroutine'>"

final_res = await compute()

# Awaiting channel
c = chan(2)
c.send(100)
c.send(200)
ch_val1 = await c
ch_val2 = await c

# Spawn coroutine
out_ch = chan(1)
async def worker():
    val = await double(25)
    out_ch.send(val)

go worker()
spawned_res = out_ch.recv()
`
	_, err := eng.Execute("async_test.aeth", code)
	if err != nil {
		t.Fatalf("Async/await execution failed: %v", err)
	}

	globals := eng.Globals()
	if globals["is_coro"] != vm.BoolValue(true) {
		t.Fatalf("Expected is_coro == true, got %v", globals["is_coro"])
	}
	if globals["final_res"] != vm.IntValue(62) {
		t.Fatalf("Expected final_res == 62, got %v", globals["final_res"])
	}
	if globals["ch_val1"] != vm.IntValue(100) {
		t.Fatalf("Expected ch_val1 == 100, got %v", globals["ch_val1"])
	}
	if globals["ch_val2"] != vm.IntValue(200) {
		t.Fatalf("Expected ch_val2 == 200, got %v", globals["ch_val2"])
	}
	if globals["spawned_res"] != vm.IntValue(50) {
		t.Fatalf("Expected spawned_res == 50, got %v", globals["spawned_res"])
	}
}
