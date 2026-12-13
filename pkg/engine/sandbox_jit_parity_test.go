package engine_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"aethium/pkg/engine"
	"aethium/pkg/sandbox"
)

// TestJITInterpreterSandboxParity verifies that security policies are strictly enforced
// with identical behavior whether JIT is enabled or disabled.
func TestJITInterpreterSandboxParity(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "parity.txt")
	if err := os.WriteFile(testFile, []byte("data"), 0644); err != nil {
		t.Fatalf("failed to write test file: %v", err)
	}

	testCases := []struct {
		name   string
		script string
	}{
		{
			name: "subprocess in function",
			script: `
def run_action():
    import subprocess
    return subprocess.run(["echo", "hello"])

res = run_action()
`,
		},
		{
			name: "open in loop",
			script: fmt.Sprintf(`
def do_io():
    for i in range(10):
        content = open("%s", "r")
    return 0

res = do_io()
`, testFile),
		},
		{
			name: "socket in hot function",
			script: `
def net_call():
    import socket
    return socket.gethostname()

for i in range(60):
    val = net_call()
`,
		},
		{
			name: "env in loop",
			script: `
def read_env():
    import os
    return os.getenv("PATH")

for i in range(50):
    read_env()
`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// 1. Run in Interpreter mode (JIT = false)
			engInterp := engine.NewEngineWithConfig(engine.Config{
				JITEnabled:      false,
				AllowSubprocess: false,
				AllowNetwork:    false,
				AllowFilesystem: false,
				AllowEnv:        false,
				SecurityPolicy: &sandbox.SecurityPolicy{
					AllowSubprocess: false,
					AllowNetwork:    false,
					AllowFilesystem: false,
					AllowEnv:        false,
				},
			})
			defer engInterp.Close()
			_, errInterp := engInterp.Execute("interp.aeth", tc.script)

			// 2. Run in JIT mode (JIT = true)
			engJIT := engine.NewEngineWithConfig(engine.Config{
				JITEnabled:      true,
				AllowSubprocess: false,
				AllowNetwork:    false,
				AllowFilesystem: false,
				AllowEnv:        false,
				SecurityPolicy: &sandbox.SecurityPolicy{
					AllowSubprocess: false,
					AllowNetwork:    false,
					AllowFilesystem: false,
					AllowEnv:        false,
				},
			})
			defer engJIT.Close()
			_, errJIT := engJIT.Execute("jit.aeth", tc.script)

			// Both must be rejected with PermissionError
			if errInterp == nil || !strings.Contains(errInterp.Error(), "PermissionError") {
				t.Fatalf("Interpreter expected PermissionError, got: %v", errInterp)
			}
			if errJIT == nil || !strings.Contains(errJIT.Error(), "PermissionError") {
				t.Fatalf("JIT expected PermissionError, got: %v", errJIT)
			}
		})
	}
}

// TestJITCrossEngineIsolation verifies that JIT compiled blocks and caches
// do not leak permissions across different engines.
func TestJITCrossEngineIsolation(t *testing.T) {
	// Engine A: JIT enabled, restricted
	engA := engine.NewEngineWithConfig(engine.Config{
		JITEnabled:      true,
		AllowSubprocess: false,
		SecurityPolicy: &sandbox.SecurityPolicy{
			AllowSubprocess: false,
		},
	})
	defer engA.Close()

	// Engine B: JIT enabled, permitted
	engB := engine.NewEngineWithConfig(engine.Config{
		JITEnabled:      true,
		AllowSubprocess: true,
		SecurityPolicy:  sandbox.DefaultPermissivePolicy(),
	})
	defer engB.Close()

	script := `
def execute_proc():
    import subprocess
    return subprocess.run(["echo", "isolation"])

ret = execute_proc()
`
	// Engine B should succeed
	_, errB := engB.Execute("b.aeth", script)
	if errB != nil {
		t.Fatalf("Engine B with JIT failed: %v", errB)
	}

	// Engine A must be blocked with PermissionError
	_, errA := engA.Execute("a.aeth", script)
	if errA == nil || !strings.Contains(errA.Error(), "PermissionError") {
		t.Fatalf("Engine A with JIT expected PermissionError, got: %v", errA)
	}
}
