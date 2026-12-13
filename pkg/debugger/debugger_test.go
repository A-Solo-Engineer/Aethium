package debugger

import (
	"bytes"
	"strings"
	"testing"

	"aethium/pkg/bytecode"
	"aethium/pkg/engine"
	"aethium/pkg/vm"
)

// run executes src with the debugger installed and returns the debugger plus
// the engine error.
func run(t *testing.T, src string, d *Debugger) error {
	t.Helper()
	eng := engine.NewEngineWithConfig(engine.Config{
		Stdout:    &bytes.Buffer{},
		Stderr:    &bytes.Buffer{},
		DebugHook: d,
	})
	defer eng.Close()
	_, err := eng.Execute("test.aeth", src)
	return err
}

func TestBreakpointStopsAtLine(t *testing.T) {
	var stops []int
	d := New(&bytes.Buffer{})
	d.AddBreakpoint(3)
	d.OnStop = func(line int, _ map[string]vm.Value, _ []vm.Value) {
		stops = append(stops, line)
	}

	src := "a = 1\nb = 2\nc = 3\nd = 4\n"
	if err := run(t, src, d); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(stops) != 1 || stops[0] != 3 {
		t.Fatalf("expected exactly one stop at line 3, got %v", stops)
	}
}

func TestNoBreakpointRunsToCompletion(t *testing.T) {
	d := New(&bytes.Buffer{})
	stops := 0
	d.OnStop = func(int, map[string]vm.Value, []vm.Value) { stops++ }

	if err := run(t, "x = 1\ny = 2\n", d); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if stops != 0 {
		t.Fatalf("expected no stops, got %d", stops)
	}
}

func TestBreakpointInsideLoopStopsEachIteration(t *testing.T) {
	var stops []int
	d := New(&bytes.Buffer{})
	d.AddBreakpoint(3)
	d.OnStop = func(line int, _ map[string]vm.Value, _ []vm.Value) {
		stops = append(stops, line)
	}

	src := "total = 0\nfor i in range(3):\n    total = total + i\n"
	if err := run(t, src, d); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(stops) != 3 {
		t.Fatalf("expected 3 stops (one per iteration), got %d: %v", len(stops), stops)
	}
}

func TestInspectGlobalsAtBreakpoint(t *testing.T) {
	var seen map[string]vm.Value
	d := New(&bytes.Buffer{})
	d.AddBreakpoint(2)
	d.OnStop = func(_ int, globals map[string]vm.Value, _ []vm.Value) {
		seen = globals
	}

	if err := run(t, "answer = 42\nprint(answer)\n", d); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if seen == nil {
		t.Fatal("OnStop was never called")
	}
	v, ok := seen["answer"]
	if !ok {
		t.Fatalf("global 'answer' missing from snapshot: %v", seen)
	}
	if v.Inspect() != "42" {
		t.Fatalf("answer = %s, want 42", v.Inspect())
	}
}

func TestMaxStopsBoundsHotLoop(t *testing.T) {
	d := New(&bytes.Buffer{})
	d.AddBreakpoint(2)
	d.MaxStops = 5
	stops := 0
	d.OnStop = func(int, map[string]vm.Value, []vm.Value) { stops++ }

	src := "for i in range(100):\n    x = i\n"
	err := run(t, src, d)
	if err == nil {
		t.Fatal("expected execution to stop once MaxStops is exceeded")
	}
	if stops > 5 {
		t.Fatalf("stopped %d times, want at most 5", stops)
	}
}

func TestInteractiveStepAndContinue(t *testing.T) {
	var out bytes.Buffer
	d := New(&out)
	d.AddBreakpoint(2)
	// "n" steps once, then "c" continues to the end.
	d.In = strings.NewReader("n\nc\n")

	src := "a = 1\nb = 2\nc = 3\n"
	if err := run(t, src, d); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !strings.Contains(out.String(), "(aethium)") {
		t.Fatalf("expected an interactive prompt:\n%s", out.String())
	}
}

func TestInteractiveInspectCommands(t *testing.T) {
	var out bytes.Buffer
	d := New(&out)
	d.AddBreakpoint(2)
	d.In = strings.NewReader("g\nl\np answer\nbt\nc\n")

	src := "answer = 7\nprint(answer)\n"
	if err := run(t, src, d); err != nil {
		t.Fatalf("execute: %v", err)
	}
	text := out.String()
	if !strings.Contains(text, "answer = 7") {
		t.Errorf("globals command did not print the value:\n%s", text)
	}
	if !strings.Contains(text, "#0") {
		t.Errorf("bt command did not print a frame:\n%s", text)
	}
}

func TestInteractiveQuitStopsExecution(t *testing.T) {
	d := New(&bytes.Buffer{})
	d.AddBreakpoint(2)
	d.In = strings.NewReader("q\n")

	err := run(t, "a = 1\nb = 2\n", d)
	if err == nil {
		t.Fatal("expected quit to stop execution")
	}
	if !strings.Contains(err.Error(), "DebuggerStop") {
		t.Fatalf("expected a DebuggerStop error, got %v", err)
	}
}

func TestLineForFallsBackToNearestPreceding(t *testing.T) {
	fn := &bytecode.CompiledFunction{LineTable: map[int]int{0: 1, 4: 2}}
	if got := lineFor(fn, 5); got != 2 {
		t.Fatalf("lineFor(5) = %d, want 2", got)
	}
	if got := lineFor(fn, 0); got != 1 {
		t.Fatalf("lineFor(0) = %d, want 1", got)
	}
	if got := lineFor(nil, 0); got != 0 {
		t.Fatalf("lineFor(nil) = %d, want 0", got)
	}
}
