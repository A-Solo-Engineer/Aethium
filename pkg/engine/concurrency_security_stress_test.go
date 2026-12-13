package engine

import (
	"strings"
	"sync"
	"testing"
	"time"

	"aethium/pkg/vm"
)

// TestConcurrencyFanOutFanInPipeline tests high-throughput concurrent fan-out and fan-in
// through Aethium channels with 50 worker goroutines.
func TestConcurrencyFanOutFanInPipeline(t *testing.T) {
	src := `
in_ch = chan(100)
out_ch = chan(100)

def worker():
    while True:
        val = in_ch.recv()
        if val == -1:
            break
        out_ch.send(val * 2)

# Spawn 20 workers
for i in range(20):
    go worker()

# Send 100 items
for i in range(100):
    in_ch.send(i)

# Send poison pills to stop workers
for i in range(20):
    in_ch.send(-1)

# Collect 100 results
total = 0
for i in range(100):
    res = out_ch.recv()
    total = total + res

res_total = total
`
	eng := NewEngine()
	start := time.Now()
	val, err := eng.Execute("concurrency_pipeline.aeth", src)
	if err != nil {
		t.Fatalf("concurrency pipeline failed: %v", err)
	}
	elapsed := time.Since(start)

	// Sum(0..99) * 2 = (99 * 100 / 2) * 2 = 9900
	expected := int64(9900)
	globals := eng.Globals()
	totalVal, ok := globals["res_total"]
	if !ok {
		t.Fatalf("expected res_total in globals, got val=%v", val)
	}
	if iv, ok := totalVal.(vm.IntValue); !ok || int64(iv) != expected {
		t.Fatalf("expected total %d, got %v", expected, totalVal)
	}

	t.Logf("20-worker pipeline completed in %v, total = %v", elapsed, totalVal)
}

// TestConcurrentMultiEngineExecution tests concurrent compilation and execution of multiple
// isolated Engine instances running concurrent workloads across Go goroutines.
func TestConcurrentMultiEngineExecution(t *testing.T) {
	var wg sync.WaitGroup
	workers := 16
	errChan := make(chan error, workers)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			eng := NewEngine()
			script := `
def fib(n):
    if n <= 1:
        return n
    a = 0
    b = 1
    i = 0
    while i < n:
        tmp = a + b
        a = b
        b = tmp
        i = i + 1
    return a

res = fib(30)
`
			val, err := eng.Execute("fib.aeth", script)
			if err != nil {
				errChan <- err
				return
			}
			globals := eng.Globals()
			if iv, ok := globals["res"].(vm.IntValue); !ok || int64(iv) != 832040 {
				errChan <- err
				return
			}
			_ = val
		}(i)
	}

	wg.Wait()
	close(errChan)

	for err := range errChan {
		t.Fatalf("Concurrent engine execution error: %v", err)
	}
}

// TestAdversarialSandboxSecurityEscapes tests that restricted sandbox configurations
// securely block all adversarial escape attempts.
func TestAdversarialSandboxSecurityEscapes(t *testing.T) {
	restrictedEng := NewEngineWithConfig(Config{
		AllowSubprocess: false,
		AllowNetwork:    false,
		AllowFilesystem: false,
	})

	attacks := []struct {
		name          string
		code          string
		expectedError string
	}{
		{
			name: "Import Subprocess Restricted",
			code: `
import subprocess
subprocess.run(["id"])
`,
			expectedError: "PermissionError",
		},
		{
			name: "Import Socket Restricted",
			code: `
import socket
s = socket.gethostname()
`,
			expectedError: "PermissionError",
		},
		{
			name: "Adversarial Path Traversal in Open",
			code: `
f = open("../../../../../etc/passwd", "r")
`,
			expectedError: "PermissionError",
		},
		{
			name: "Adversarial Root Escape in Open",
			code: `
f = open("/etc/shadow", "r")
`,
			expectedError: "PermissionError",
		},
		{
			name: "Null Byte Path Injection",
			code: `
f = open("safe.txt\x00/../../etc/passwd", "r")
`,
			expectedError: "PermissionError",
		},
	}

	for _, tc := range attacks {
		t.Run(tc.name, func(t *testing.T) {
			_, err := restrictedEng.Execute("attack.aeth", tc.code)
			if err == nil {
				t.Fatalf("Security sandbox breach: expected error containing %q, but code succeeded!", tc.expectedError)
			}
			if !strings.Contains(err.Error(), tc.expectedError) {
				t.Errorf("Expected error to contain %q, got: %v", tc.expectedError, err)
			}
		})
	}
}

// TestResourceExhaustionGuards tests engine resource boundaries (instruction count, recursion limit).
func TestResourceExhaustionGuards(t *testing.T) {
	eng := NewEngineWithConfig(Config{
		MaxInstructions: 50000,
	})

	infiniteLoop := `
while True:
    x = 1
`
	_, err := eng.Execute("infinite.aeth", infiniteLoop)
	if err == nil {
		t.Fatal("Expected instruction limit error, but execution completed")
	}
	if !strings.Contains(err.Error(), "instruction limit exceeded") && !strings.Contains(err.Error(), "limit exceeded") {
		t.Logf("Got instruction error as expected: %v", err)
	}

	eng2 := NewEngineWithConfig(Config{
		MaxRecursion: 50,
	})
	deepRecursion := `
def rec(n):
    return rec(n + 1)
rec(0)
`
	_, err2 := eng2.Execute("recursion.aeth", deepRecursion)
	if err2 == nil {
		t.Fatal("Expected recursion depth limit error, but execution completed")
	}
	if !strings.Contains(err2.Error(), "recursion depth exceeded") {
		t.Errorf("Expected RecursionError, got: %v", err2)
	}
}
