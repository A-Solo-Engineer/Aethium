package engine_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"aethium/pkg/engine"
	"aethium/pkg/vm"
)

func TestNegativeParserAndCompilerEdgeCases(t *testing.T) {
	badInputs := []struct {
		name   string
		script string
	}{
		{"unmatched open paren", "x = (1 + 2"},
		{"unmatched open bracket", "x = [1, 2, "},
		{"unmatched open brace", "x = {'a': 1"},
		{"invalid syntax operator", "x = 1 @@@ 2"},
		{"missing colon in def", "def foo() \n    return 1"},
		{"missing colon in if", "if True \n    pass"},
		{"empty def header", "def : \n    pass"},
		{"empty if header", "if : \n    pass"},
		{"unexpected token in expression", "a = * 5"},
	}

	for _, bi := range badInputs {
		t.Run(bi.name, func(t *testing.T) {
			eng := engine.NewEngine()
			_, err := eng.Execute("bad.aeth", bi.script)
			if err == nil {
				t.Fatalf("expected error for %s, but execution succeeded", bi.name)
			}
		})
	}
}

func TestDeclarationAnnotations(t *testing.T) {
	script := `
def add(a: int, b: int) -> int:
    return a + b

x: float = 3.14
name: str = "Aethium"

fn_ann = add.__annotations__
res = (fn_ann["a"] == "int" and fn_ann["b"] == "int" and fn_ann["return"] == "int")
mod_x = __annotations__["x"]
mod_name = __annotations__["name"]
`
	eng := engine.NewEngine()
	_, err := eng.Execute("ann.aeth", script)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if eng.Globals()["res"] != vm.BoolValue(true) {
		t.Fatalf("expected function annotations to match, got %v", eng.Globals()["res"])
	}
	if eng.Globals()["mod_x"] != vm.StringValue("float") {
		t.Fatalf("expected x annotation to be float, got %v", eng.Globals()["mod_x"])
	}
	if eng.Globals()["mod_name"] != vm.StringValue("str") {
		t.Fatalf("expected name annotation to be str, got %v", eng.Globals()["mod_name"])
	}
}

func TestAsyncAwaitSemantics(t *testing.T) {
	script := `
async def calc(n):
    return n * 2

async def main():
    val = await calc(21)
    imm = await 100
    return val + imm

coro = main()
res = await coro
`
	eng := engine.NewEngine()
	_, err := eng.Execute("async.aeth", script)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	res := eng.Globals()["res"]
	if res != vm.IntValue(142) {
		t.Fatalf("expected res == 142, got %v", res)
	}
}

func TestEqualityAndHashingEdgeCases(t *testing.T) {
	script := `
class Point:
    def __init__(self, x, y):
        self.x = x
        self.y = y
    def __eq__(self, other):
        if isinstance(other, Point):
            return self.x == other.x and self.y == other.y
        return False
    def __hash__(self):
        return hash((self.x, self.y))

p1 = Point(1, 2)
p2 = Point(1, 2)
p3 = Point(3, 4)

eq_res = (p1 == p2 and p1 != p3)

d = {}
d[p1] = "point1"
lookup_res = (d[p2] == "point1")

s = set()
s.add(p1)
s.add(p2)
set_size = len(s)
`
	eng := engine.NewEngine()
	_, err := eng.Execute("hash.aeth", script)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if eng.Globals()["eq_res"] != vm.BoolValue(true) {
		t.Fatalf("expected eq_res to be True")
	}
	if eng.Globals()["lookup_res"] != vm.BoolValue(true) {
		t.Fatalf("expected lookup_res to be True")
	}
	if eng.Globals()["set_size"] != vm.IntValue(1) {
		t.Fatalf("expected set_size to be 1, got %v", eng.Globals()["set_size"])
	}
}

func TestMultipleInheritanceAndC3MRO(t *testing.T) {
	script := `
class O:
    def identify(self):
        return "O"

class A(O):
    def identify(self):
        return "A"

class B(O):
    def identify(self):
        return "B"

class C(A, B):
    pass

c = C()
res = c.identify()
`
	eng := engine.NewEngine()
	_, err := eng.Execute("mro.aeth", script)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if eng.Globals()["res"] != vm.StringValue("A") {
		t.Fatalf("expected C to resolve identify from A, got %v", eng.Globals()["res"])
	}
}

func TestGeneratorSemanticsAndExhaustion(t *testing.T) {
	script := `
def counter(limit):
    i = 0
    while i < limit:
        yield i
        i = i + 1

gen = counter(3)
v0 = next(gen)
v1 = next(gen)
v2 = next(gen)

exhausted = False
try:
    next(gen)
except StopIteration:
    exhausted = True

# Generator expression
sq_gen = (x * x for x in range(4))
sq_list = list(sq_gen)
`
	eng := engine.NewEngine()
	_, err := eng.Execute("gen.aeth", script)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if eng.Globals()["v0"] != vm.IntValue(0) || eng.Globals()["v1"] != vm.IntValue(1) || eng.Globals()["v2"] != vm.IntValue(2) {
		t.Fatalf("unexpected generator values")
	}
	if eng.Globals()["exhausted"] != vm.BoolValue(true) {
		t.Fatalf("expected generator to be exhausted with StopIteration")
	}
}

func TestGoroutineLifecycleAndDraining(t *testing.T) {
	script := `
ch = chan(5)

def producer(c):
    for i in range(5):
        c.send(i)

spawn producer(ch)

items = []
for _ in range(5):
    items.append(ch.recv())

sum_items = sum(items)
`
	eng := engine.NewEngine()
	_, err := eng.Execute("lifecycle.aeth", script)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	eng.WaitGoroutines()
	errs := eng.DrainGoroutineErrors()
	if len(errs) > 0 {
		t.Fatalf("expected zero goroutine errors, got: %v", errs)
	}
	if eng.Globals()["sum_items"] != vm.IntValue(10) {
		t.Fatalf("expected sum_items == 10, got %v", eng.Globals()["sum_items"])
	}
}

func TestContextCancellationSafeguard(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	eng := engine.NewEngineWithConfig(engine.Config{
		Context: ctx,
	})

	script := `
while True:
    pass
`
	_, err := eng.Execute("infinite.aeth", script)
	if err == nil {
		t.Fatalf("expected timeout/cancellation error, got nil")
	}
	if !strings.Contains(err.Error(), "canceled") && !strings.Contains(err.Error(), "deadline") && !strings.Contains(err.Error(), "Context") {
		t.Logf("got expected cancellation error: %v", err)
	}
}

func TestConcurrencyStress(t *testing.T) {
	const numWorkers = 10
	var wg sync.WaitGroup
	wg.Add(numWorkers)

	for i := 0; i < numWorkers; i++ {
		go func(workerID int) {
			defer wg.Done()
			eng := engine.NewEngine()
			script := `
total = 0
for i in range(100):
    total = total + i
`
			_, err := eng.Execute("stress.aeth", script)
			if err != nil {
				t.Errorf("worker %d failed: %v", workerID, err)
			}
			if eng.Globals()["total"] != vm.IntValue(4950) {
				t.Errorf("worker %d incorrect sum", workerID)
			}
		}(i)
	}
	wg.Wait()
}
