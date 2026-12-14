package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// numericLoopProgram is a pure integer loop: the shape the JIT is designed to
// accelerate. It is deliberately small enough to run in a test but large enough
// that interpreter overhead dominates process startup.
const numericLoopProgram = `s = 0
i = 0
while i < 2000000:
    s = s + i * 2
    i = i + 1
print(s)
`

// buildCLI compiles the aethium binary once per test run.
func buildCLI(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "aethium")
	if os.PathSeparator == '\\' {
		bin += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", bin, ".")
	cmd.Dir = "."
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build failed: %v\n%s", err, out)
	}
	return bin
}

// runTimed executes the CLI and returns wall-clock duration and stdout.
func runTimed(t *testing.T, bin string, args ...string) (time.Duration, string) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	start := time.Now()
	out, err := cmd.CombinedOutput()
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("run %v failed: %v\n%s", args, err, out)
	}
	return elapsed, string(out)
}

// TestCLIJITNumericLoopSpeedup asserts the CLI-level contract that the JIT
// delivers at least a 3x speedup on numeric loops. This is the regression gate
// for the headline performance claim; it measures the real binary end to end
// rather than an in-process benchmark.
func TestCLIJITNumericLoopSpeedup(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("native JIT is unavailable on Windows")
	}
	if testing.Short() {
		t.Skip("skipping CLI speedup test in -short mode")
	}
	if os.Getenv("AETHIUM_SKIP_PERF") != "" {
		t.Skip("AETHIUM_SKIP_PERF set")
	}

	bin := buildCLI(t)
	src := filepath.Join(t.TempDir(), "loop.aeth")
	if err := os.WriteFile(src, []byte(numericLoopProgram), 0o644); err != nil {
		t.Fatalf("write program: %v", err)
	}

	// Warm the page cache and let the OS settle before timing.
	runTimed(t, bin, "run", "--no-jit", src)

	interp, outInterp := runTimed(t, bin, "run", "--no-jit", src)
	jit, outJIT := runTimed(t, bin, "run", "--jit", src)

	if outInterp != outJIT {
		t.Fatalf("interpreter and JIT disagree:\n interp=%q\n jit=%q", outInterp, outJIT)
	}

	speedup := float64(interp) / float64(jit)
	t.Logf("numeric loop: interpreter=%v jit=%v speedup=%.2fx", interp, jit, speedup)

	const minSpeedup = 3.0
	if speedup < minSpeedup {
		t.Errorf("JIT speedup on numeric loop is %.2fx, want >= %.1fx (interp=%v jit=%v)",
			speedup, minSpeedup, interp, jit)
	}
}

// TestCLIJITTraceReportsDecisions asserts that AETHIUM_JIT_TRACE=1 explains
// every compilation decision: hotness, compilation, and bailout reasons.
func TestCLIJITTraceReportsDecisions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("native JIT is unavailable on Windows")
	}
	if testing.Short() {
		t.Skip("skipping CLI trace test in -short mode")
	}

	bin := buildCLI(t)
	dir := t.TempDir()

	loopSrc := filepath.Join(dir, "loop.aeth")
	if err := os.WriteFile(loopSrc, []byte(numericLoopProgram), 0o644); err != nil {
		t.Fatalf("write loop program: %v", err)
	}

	cmd := exec.Command(bin, "run", "--jit", loopSrc)
	cmd.Env = append(os.Environ(), "AETHIUM_JIT_TRACE=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("run failed: %v\n%s", err, out)
	}
	trace := string(out)
	for _, want := range []string{"[JIT-TRACE]", "is hot", "Compiling hot loop", "compiled"} {
		if !contains(trace, want) {
			t.Errorf("trace missing %q\n%s", want, trace)
		}
	}

	// A recursive function must report why it was not compiled rather than
	// failing silently.
	fibSrc := filepath.Join(dir, "fib.aeth")
	fibProgram := "def fib(n):\n    if n < 2:\n        return n\n    return fib(n - 1) + fib(n - 2)\n\nprint(fib(20))\n"
	if err := os.WriteFile(fibSrc, []byte(fibProgram), 0o644); err != nil {
		t.Fatalf("write fib program: %v", err)
	}
	cmd = exec.Command(bin, "run", "--jit", fibSrc)
	cmd.Env = append(os.Environ(), "AETHIUM_JIT_TRACE=1")
	out, err = cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("fib run failed: %v\n%s", err, out)
	}
	if !contains(string(out), "bailout") {
		t.Errorf("recursive function should report a bailout reason\n%s", out)
	}
}

func contains(haystack, needle string) bool {
	return len(haystack) >= len(needle) && (func() bool {
		for i := 0; i+len(needle) <= len(haystack); i++ {
			if haystack[i:i+len(needle)] == needle {
				return true
			}
		}
		return false
	})()
}
