package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func buildBinary(t *testing.T) string {
	t.Helper()
	tmpDir := t.TempDir()
	binPath := filepath.Join(tmpDir, "aethium")
	if runtime.GOOS == "windows" {
		binPath += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", binPath, ".")
	cmd.Dir = "."
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("failed to build aethium CLI binary: %v, output: %s", err, string(out))
	}
	return binPath
}

func TestCLIRunAndConfigShow(t *testing.T) {
	bin := buildBinary(t)
	tmpDir := t.TempDir()

	testScript := filepath.Join(tmpDir, "hello.aeth")
	if err := os.WriteFile(testScript, []byte("print('CLI execution ok')\n"), 0644); err != nil {
		t.Fatalf("failed to write test script: %v", err)
	}

	// 1. Test `aethium run <file>`
	cmd := exec.Command(bin, "run", testScript)
	cmd.Dir = tmpDir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("aethium run failed: %v, out: %s", err, string(out))
	}
	if !strings.Contains(string(out), "CLI execution ok") {
		t.Fatalf("unexpected output from aethium run: %s", string(out))
	}

	// Native JIT is not available on Windows yet.
	if runtime.GOOS != "windows" {
		cmd = exec.Command(bin, "run", "--jit", testScript)
		cmd.Dir = tmpDir
		out, err = cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("aethium run --jit failed: %v, out: %s", err, string(out))
		}
		if !strings.Contains(string(out), "CLI execution ok") {
			t.Fatalf("unexpected output from aethium run --jit: %s", string(out))
		}
	}

	// 3. Test `aethium run --no-jit <file>`
	cmd = exec.Command(bin, "run", "--no-jit", testScript)
	cmd.Dir = tmpDir
	out, err = cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("aethium run --no-jit failed: %v, out: %s", err, string(out))
	}
	if !strings.Contains(string(out), "CLI execution ok") {
		t.Fatalf("unexpected output from aethium run --no-jit: %s", string(out))
	}

	// 4. Test conflicting flags `aethium run --jit --no-jit <file>`
	cmd = exec.Command(bin, "run", "--jit", "--no-jit", testScript)
	cmd.Dir = tmpDir
	out, err = cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected error on conflicting --jit and --no-jit flags, got success: %s", string(out))
	}
	if !strings.Contains(string(out), "conflicting runtime flags") {
		t.Fatalf("expected conflicting flags error message, got: %s", string(out))
	}

	// 5. Test `aethium config show` (default)
	cmd = exec.Command(bin, "config", "show")
	cmd.Dir = tmpDir
	out, err = cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("aethium config show failed: %v, out: %s", err, string(out))
	}
	// The CLI defaults to JIT when the platform supports it.
	if !strings.Contains(string(out), "Runtime Mode:") {
		t.Fatalf("expected a runtime mode in config show, got: %s", string(out))
	}

	if runtime.GOOS != "windows" {
		tomlPath := filepath.Join(tmpDir, "aethium.toml")
		if err := os.WriteFile(tomlPath, []byte("[runtime]\njit = true\n"), 0644); err != nil {
			t.Fatalf("failed to write toml: %v", err)
		}

		cmd = exec.Command(bin, "config", "show")
		cmd.Dir = tmpDir
		out, err = cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("aethium config show failed: %v, out: %s", err, string(out))
		}
		if !strings.Contains(string(out), "Runtime Mode:   jit") || !strings.Contains(string(out), "project file") {
			t.Fatalf("expected jit from project file in config show, got: %s", string(out))
		}
	}

	// 7. Test `aethium config show --no-jit` (CLI override precedence)
	cmd = exec.Command(bin, "config", "show", "--no-jit")
	cmd.Dir = tmpDir
	out, err = cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("aethium config show --no-jit failed: %v, out: %s", err, string(out))
	}
	if !strings.Contains(string(out), "Runtime Mode:   interpreter") || !strings.Contains(string(out), "cli flag (--no-jit)") {
		t.Fatalf("expected CLI flag override in config show, got: %s", string(out))
	}

	// 8. Test direct file execution `aethium <file>`
	cmd = exec.Command(bin, testScript)
	cmd.Dir = tmpDir
	out, err = cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("direct aethium <file> failed: %v, out: %s", err, string(out))
	}
	if !strings.Contains(string(out), "CLI execution ok") {
		t.Fatalf("unexpected output from direct execution: %s", string(out))
	}
}

func TestCLIDefaultSandboxAndOptInFlags(t *testing.T) {
	bin := buildBinary(t)
	tmpDir := t.TempDir()

	// 1. Subprocess / os.system blocked by default
	subpScript := filepath.Join(tmpDir, "subp.aeth")
	if err := os.WriteFile(subpScript, []byte("import os\nos.system('echo dangerous')\n"), 0644); err != nil {
		t.Fatalf("failed to write subp script: %v", err)
	}

	// Default: blocked
	cmd := exec.Command(bin, "run", subpScript)
	cmd.Dir = tmpDir
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected os.system to fail under default sandbox, but it succeeded: %s", string(out))
	}
	if !strings.Contains(string(out), "PermissionError") && !strings.Contains(string(out), "subprocess") {
		t.Fatalf("expected PermissionError for subprocess in output, got: %s", string(out))
	}

	// Direct execution: also blocked by default
	cmd = exec.Command(bin, subpScript)
	cmd.Dir = tmpDir
	out, err = cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected direct os.system to fail under default sandbox, but it succeeded: %s", string(out))
	}
	if !strings.Contains(string(out), "PermissionError") && !strings.Contains(string(out), "subprocess") {
		t.Fatalf("expected PermissionError for subprocess in output, got: %s", string(out))
	}

	// With --allow-os: permitted
	cmd = exec.Command(bin, "run", "--allow-os", subpScript)
	cmd.Dir = tmpDir
	out, err = cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("expected --allow-os to permit subprocess, failed: %v, out: %s", err, string(out))
	}

	// With --allow-subprocess: permitted
	cmd = exec.Command(bin, "--allow-subprocess", subpScript)
	cmd.Dir = tmpDir
	out, err = cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("expected --allow-subprocess to permit subprocess, failed: %v, out: %s", err, string(out))
	}

	// 2. Filesystem write blocked by default
	fsScript := filepath.Join(tmpDir, "fswrite.aeth")
	writeTarget := filepath.Join(tmpDir, "blocked_output.txt")
	if err := os.WriteFile(writeTarget, []byte("initial"), 0644); err != nil {
		t.Fatalf("failed to create write target: %v", err)
	}
	if err := os.WriteFile(fsScript, []byte(fmt.Sprintf("import os\nos.remove('%s')\n", writeTarget)), 0644); err != nil {
		t.Fatalf("failed to write fs script: %v", err)
	}

	// Default: write / remove blocked
	cmd = exec.Command(bin, "run", fsScript)
	cmd.Dir = tmpDir
	out, err = cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected file remove to fail under default sandbox, but it succeeded: %s", string(out))
	}
	if !strings.Contains(string(out), "PermissionError") && !strings.Contains(string(out), "filesystem") {
		t.Fatalf("expected PermissionError for filesystem in output, got: %s", string(out))
	}

	// With --allow-fs: permitted
	cmd = exec.Command(bin, "run", "--allow-fs", fsScript)
	cmd.Dir = tmpDir
	out, err = cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("expected --allow-fs to permit file remove, failed: %v, out: %s", err, string(out))
	}
	if _, err := os.Stat(writeTarget); !os.IsNotExist(err) {
		t.Fatalf("expected writeTarget to be deleted after --allow-fs execution")
	}

	// 3. Network blocked by default
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("pong"))
	}))
	defer srv.Close()

	netScript := filepath.Join(tmpDir, "net.aeth")
	if err := os.WriteFile(netScript, []byte(fmt.Sprintf("import http\nres = http.get('%s')\nprint(res['text'])\n", srv.URL)), 0644); err != nil {
		t.Fatalf("failed to write net script: %v", err)
	}

	// Default: network blocked
	cmd = exec.Command(bin, "run", netScript)
	cmd.Dir = tmpDir
	out, err = cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected network to fail under default sandbox, but it succeeded: %s", string(out))
	}
	if !strings.Contains(string(out), "PermissionError") && !strings.Contains(string(out), "network") {
		t.Fatalf("expected PermissionError for network in output, got: %s", string(out))
	}

	// --allow-net permits hostname lookups but does not permit connections to
	// loopback addresses under the wildcard public-host policy.
	dnsScript := filepath.Join(tmpDir, "dns.aeth")
	if err := os.WriteFile(dnsScript, []byte("import socket\nprint(socket.gethostbyname('localhost'))\n"), 0644); err != nil {
		t.Fatalf("failed to write DNS script: %v", err)
	}
	cmd = exec.Command(bin, "run", "--allow-net", dnsScript)
	cmd.Dir = tmpDir
	out, err = cmd.CombinedOutput()
	if err != nil || (!strings.Contains(string(out), "127.0.0.1") && !strings.Contains(string(out), "::1")) {
		t.Fatalf("--allow-net did not permit localhost resolution: %v, out: %s", err, string(out))
	}

	// Loopback HTTP access remains blocked even when public network access is enabled.
	cmd = exec.Command(bin, "run", "--allow-net", netScript)
	cmd.Dir = tmpDir
	out, err = cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "restricted IP") {
		t.Fatalf("--allow-net did not block loopback HTTP access: %v, out: %s", err, string(out))
	}
}
