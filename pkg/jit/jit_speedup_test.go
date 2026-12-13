package jit_test

import (
	"os"
	"testing"
	"time"

	"aethium/pkg/engine"
)

// numericLoopSource is a pure integer loop: the shape the unboxed JIT loop
// executor is designed for. It must never be changed to include calls,
// attribute access or container operations, or the fast path will deopt.
const numericLoopSource = `
s = 0
i = 0
while i < 2000000:
    s = s + i * 2
    i = i + 1
print(s)
`

func runTimed(t *testing.T, jitEnabled bool) time.Duration {
	t.Helper()
	eng := engine.NewEngineWithConfig(engine.Config{JITEnabled: jitEnabled})
	start := time.Now()
	if _, err := eng.Execute("speedup.aeth", numericLoopSource); err != nil {
		t.Fatalf("execution failed (jit=%v): %v", jitEnabled, err)
	}
	return time.Since(start)
}

// TestJITNumericLoopSpeedup asserts the headline P1 performance contract:
// a numeric loop must run at least 3x faster with the JIT enabled than with
// the plain interpreter.
func TestJITNumericLoopSpeedup(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping timing-sensitive JIT speedup test in -short mode")
	}
	if os.Getenv("AETHIUM_SKIP_PERF") != "" {
		t.Skip("AETHIUM_SKIP_PERF set")
	}

	// Warm up so neither measurement pays for first-run page faults.
	runTimed(t, false)
	runTimed(t, true)

	interp := runTimed(t, false)
	jitted := runTimed(t, true)

	if jitted <= 0 {
		t.Fatalf("invalid JIT duration %v", jitted)
	}
	speedup := float64(interp) / float64(jitted)
	t.Logf("numeric loop: interpreter=%v jit=%v speedup=%.2fx", interp, jitted, speedup)

	if speedup < 3.0 {
		t.Fatalf("JIT numeric loop speedup %.2fx is below the required 3x (interpreter=%v, jit=%v)", speedup, interp, jitted)
	}
}

// TestJITLoopActuallyEngages verifies the JIT reports a compiled loop and at
// least one native execution, so a speedup can never come from a no-op path.
func TestJITLoopActuallyEngages(t *testing.T) {
	eng := engine.NewEngineWithConfig(engine.Config{JITEnabled: true})
	if _, err := eng.Execute("engage.aeth", numericLoopSource); err != nil {
		t.Fatalf("execution failed: %v", err)
	}
	stats := eng.JIT().Stats()
	if stats.CompiledLoops == 0 {
		t.Fatalf("expected at least one compiled loop, got %+v", stats)
	}
	if stats.TotalJITExecs == 0 {
		t.Fatalf("expected at least one native loop execution, got %+v", stats)
	}
}

// TestJITDisabledMatchesInterpreter guards against the JIT changing semantics.
func TestJITDisabledMatchesInterpreter(t *testing.T) {
	off := engine.NewEngineWithConfig(engine.Config{JITEnabled: false})
	on := engine.NewEngineWithConfig(engine.Config{JITEnabled: true})

	offRes, err := off.Execute("eq.aeth", numericLoopSource)
	if err != nil {
		t.Fatalf("interpreter failed: %v", err)
	}
	onRes, err := on.Execute("eq.aeth", numericLoopSource)
	if err != nil {
		t.Fatalf("jit failed: %v", err)
	}
	if offRes.Inspect() != onRes.Inspect() {
		t.Fatalf("JIT diverged from interpreter: %v vs %v", offRes, onRes)
	}
}
