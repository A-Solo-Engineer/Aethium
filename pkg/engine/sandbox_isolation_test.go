package engine_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"aethium/pkg/engine"
	"aethium/pkg/sandbox"
	"aethium/pkg/stdlib"
	"aethium/pkg/vm"
)

func sourcePath(path string) string {
	return filepath.ToSlash(path)
}

// TestEngineCrossIsolationOrderAB verifies Engine A (restricted) is not compromised
// when Engine B (permitted) is created afterward.
func TestEngineCrossIsolationOrderAB(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.txt")
	if err := os.WriteFile(testFile, []byte("secret data"), 0644); err != nil {
		t.Fatalf("failed to write test file: %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	}))
	defer server.Close()

	// 1. Create Engine A with restricted policy
	engA := engine.NewEngineWithConfig(engine.Config{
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
	defer engA.Close()

	// 2. Create Engine B with permitted policy
	engB := engine.NewEngineWithConfig(engine.Config{
		AllowSubprocess: true,
		AllowNetwork:    true,
		AllowFilesystem: true,
		AllowEnv:        true,
		SecurityPolicy: &sandbox.SecurityPolicy{
			AllowSubprocess:   true,
			AllowNetwork:      true,
			AllowFilesystem:   true,
			AllowedReadRoots:  []string{"/"},
			AllowedWriteRoots: []string{"/"},
			AllowEnv:          true,
			AllowedEnvVars:    []string{"*"},
			AllowedHosts:      []string{"*"},
		},
	})
	defer engB.Close()

	// 3. Verify Engine A cannot execute subprocess
	_, err := engA.Execute("testA.aeth", `
import subprocess
subprocess.run(["echo", "hello"])
`)
	if err == nil || !strings.Contains(err.Error(), "PermissionError") {
		t.Fatalf("Engine A expected subprocess PermissionError, got: %v", err)
	}

	// Verify Engine A cannot access network via http
	_, err = engA.Execute("testA_net.aeth", fmt.Sprintf(`
import http
http.get("%s")
`, server.URL))
	if err == nil || !strings.Contains(err.Error(), "PermissionError") {
		t.Fatalf("Engine A expected network PermissionError, got: %v", err)
	}

	// Verify Engine A cannot access filesystem via open()
	_, err = engA.Execute("testA_fs.aeth", fmt.Sprintf(`
f = open("%s", "r")
`, testFile))
	if err == nil || !strings.Contains(err.Error(), "PermissionError") {
		t.Fatalf("Engine A expected filesystem PermissionError, got: %v", err)
	}

	// Verify Engine A cannot access os.system
	_, err = engA.Execute("testA_os.aeth", `
import os
os.system("echo hello")
`)
	if err == nil || !strings.Contains(err.Error(), "PermissionError") {
		t.Fatalf("Engine A expected os.system PermissionError, got: %v", err)
	}

	// 4. Verify Engine B can execute permitted actions
	_, err = engB.Execute("testB.aeth", `
import subprocess
res = subprocess.run(["echo", "from B"])
`)
	if err != nil {
		t.Fatalf("Engine B expected subprocess success, got: %v", err)
	}

	_, err = engB.Execute("testB_fs.aeth", fmt.Sprintf(`
content = open("%s", "r")
`, sourcePath(testFile)))
	if err != nil {
		t.Fatalf("Engine B expected filesystem read success, got: %v", err)
	}

	// 5. Verify Engine A is STILL restricted after Engine B executed
	_, err = engA.Execute("testA_postB.aeth", `
import subprocess
subprocess.run(["echo", "after B"])
`)
	if err == nil || !strings.Contains(err.Error(), "PermissionError") {
		t.Fatalf("Engine A must remain restricted after Engine B runs, got: %v", err)
	}
}

// TestEngineCrossIsolationOrderBA verifies the reverse creation order:
// Engine B (permitted) is created first, then Engine A (restricted).
func TestEngineCrossIsolationOrderBA(t *testing.T) {
	engB := engine.NewEngineWithConfig(engine.Config{
		AllowSubprocess: true,
		AllowNetwork:    true,
		AllowFilesystem: true,
		AllowEnv:        true,
		SecurityPolicy:  sandbox.DefaultPermissivePolicy(),
	})
	defer engB.Close()

	engA := engine.NewEngineWithConfig(engine.Config{
		AllowSubprocess: false,
		AllowNetwork:    false,
		AllowFilesystem: false,
		AllowEnv:        false,
		SecurityPolicy:  sandbox.DefaultStrictPolicy(),
	})
	defer engA.Close()

	// Engine A must be restricted
	_, errA := engA.Execute("a.aeth", `
import subprocess
subprocess.run(["echo", "fail"])
`)
	if errA == nil || !strings.Contains(errA.Error(), "PermissionError") {
		t.Fatalf("Engine A in BA order expected PermissionError, got: %v", errA)
	}

	// Engine B must be permitted
	_, errB := engB.Execute("b.aeth", `
import subprocess
res = subprocess.run(["echo", "pass"])
`)
	if errB != nil {
		t.Fatalf("Engine B in BA order expected success, got: %v", errB)
	}
}

// TestEngineConcurrentIsolation executes multiple restricted and permitted engines
// in parallel under the race detector.
func TestEngineConcurrentIsolation(t *testing.T) {
	const goroutines = 16
	var wg sync.WaitGroup
	wg.Add(goroutines)

	for i := 0; i < goroutines; i++ {
		isPermitted := (i%2 == 1)
		go func(id int, permitted bool) {
			defer wg.Done()
			cfg := engine.Config{
				AllowSubprocess: permitted,
				AllowNetwork:    permitted,
				AllowFilesystem: permitted,
				AllowEnv:        permitted,
			}
			if !permitted {
				cfg.SecurityPolicy = &sandbox.SecurityPolicy{
					AllowSubprocess: false,
					AllowNetwork:    false,
					AllowFilesystem: false,
					AllowEnv:        false,
				}
			} else {
				cfg.SecurityPolicy = sandbox.DefaultPermissivePolicy()
			}

			eng := engine.NewEngineWithConfig(cfg)
			defer eng.Close()

			if permitted {
				_, err := eng.Execute(fmt.Sprintf("worker_%d.aeth", id), `
import subprocess
subprocess.run(["echo", "worker"])
`)
				if err != nil {
					t.Errorf("worker %d (permitted) failed: %v", id, err)
				}
			} else {
				_, err := eng.Execute(fmt.Sprintf("worker_%d.aeth", id), `
import subprocess
subprocess.run(["echo", "worker"])
`)
				if err == nil || !strings.Contains(err.Error(), "PermissionError") {
					t.Errorf("worker %d (restricted) expected PermissionError, got: %v", id, err)
				}
			}
		}(i, isPermitted)
	}

	wg.Wait()
}

// TestEnginePathLevelIsolation tests that directory-scoped sandbox policies
// do not cross over between engines.
func TestEnginePathLevelIsolation(t *testing.T) {
	tmpDir := t.TempDir()
	dirA := filepath.Join(tmpDir, "dirA")
	dirB := filepath.Join(tmpDir, "dirB")
	os.MkdirAll(dirA, 0755)
	os.MkdirAll(dirB, 0755)

	fileA := filepath.Join(dirA, "fileA.txt")
	fileB := filepath.Join(dirB, "fileB.txt")
	os.WriteFile(fileA, []byte("dataA"), 0644)
	os.WriteFile(fileB, []byte("dataB"), 0644)

	policyA := &sandbox.SecurityPolicy{
		AllowFilesystem:   true,
		AllowedReadRoots:  []string{dirA},
		AllowedWriteRoots: []string{dirA},
	}
	policyB := &sandbox.SecurityPolicy{
		AllowFilesystem:   true,
		AllowedReadRoots:  []string{dirB},
		AllowedWriteRoots: []string{dirB},
	}

	engA := engine.NewEngineWithConfig(engine.Config{
		AllowFilesystem: true,
		SecurityPolicy:  policyA,
	})
	defer engA.Close()

	engB := engine.NewEngineWithConfig(engine.Config{
		AllowFilesystem: true,
		SecurityPolicy:  policyB,
	})
	defer engB.Close()

	// Engine A reading fileA should succeed
	_, err := engA.Execute("readA.aeth", fmt.Sprintf(`
txt = open("%s", "r")
`, fileA))
	if err != nil {
		t.Fatalf("Engine A reading fileA failed: %v", err)
	}

	// Engine A reading fileB must fail
	_, err = engA.Execute("readB.aeth", fmt.Sprintf(`
f = open("%s", "r")
`, fileB))
	if err == nil || !strings.Contains(err.Error(), "PermissionError") {
		t.Fatalf("Engine A reading fileB expected PermissionError, got: %v", err)
	}

	// Engine B reading fileB should succeed
	_, err = engB.Execute("readB.aeth", fmt.Sprintf(`
txt = open("%s", "r")
`, fileB))
	if err != nil {
		t.Fatalf("Engine B reading fileB failed: %v", err)
	}

	// Engine B reading fileA must fail
	_, err = engB.Execute("readA.aeth", fmt.Sprintf(`
f = open("%s", "r")
`, fileA))
	if err == nil || !strings.Contains(err.Error(), "PermissionError") {
		t.Fatalf("Engine B reading fileA expected PermissionError, got: %v", err)
	}
}

// TestEngineEnvironmentAccessIsolation verifies environment variable sandboxing
// across isolated engines in both creation orders.
func TestEngineEnvironmentAccessIsolation(t *testing.T) {
	os.Setenv("AETH_TEST_SECRET", "super_secret_token_123")
	os.Setenv("AETH_TEST_PUBLIC", "public_readable_key")
	defer os.Unsetenv("AETH_TEST_SECRET")
	defer os.Unsetenv("AETH_TEST_PUBLIC")

	// Engine A: Completely restricted environment access
	engA := engine.NewEngineWithConfig(engine.Config{
		AllowEnv: false,
		SecurityPolicy: &sandbox.SecurityPolicy{
			AllowEnv: false,
		},
	})
	defer engA.Close()

	// Engine B: Allowed specific environment variable
	engB := engine.NewEngineWithConfig(engine.Config{
		AllowEnv: true,
		SecurityPolicy: &sandbox.SecurityPolicy{
			AllowEnv:       true,
			AllowedEnvVars: []string{"AETH_TEST_PUBLIC"},
		},
	})
	defer engB.Close()

	// Engine A attempting to read any env var must fail
	_, errA := engA.Execute("envA.aeth", `
import os
val = os.getenv("AETH_TEST_SECRET")
`)
	if errA == nil || !strings.Contains(errA.Error(), "PermissionError") {
		t.Fatalf("Engine A expected PermissionError reading env, got: %v", errA)
	}

	// Engine B can read allowed variable
	valB, errB := engB.Execute("envB_pub.aeth", `
import os
val = os.getenv("AETH_TEST_PUBLIC")
`)
	if errB != nil {
		t.Fatalf("Engine B failed to read allowed env var: %v", errB)
	}
	_ = valB

	// Engine B cannot read forbidden variable
	_, errBSecret := engB.Execute("envB_sec.aeth", `
import os
val = os.getenv("AETH_TEST_SECRET")
`)
	if errBSecret == nil || !strings.Contains(errBSecret.Error(), "PermissionError") {
		t.Fatalf("Engine B expected PermissionError reading unlisted secret env, got: %v", errBSecret)
	}

	// Reverse order check: Create Engine C (permitted) then Engine D (restricted)
	engC := engine.NewEngineWithConfig(engine.Config{
		AllowEnv: true,
		SecurityPolicy: &sandbox.SecurityPolicy{
			AllowEnv:       true,
			AllowedEnvVars: []string{"*"},
		},
	})
	defer engC.Close()

	engD := engine.NewEngineWithConfig(engine.Config{
		AllowEnv: false,
		SecurityPolicy: &sandbox.SecurityPolicy{
			AllowEnv: false,
		},
	})
	defer engD.Close()

	_, errD := engD.Execute("envD.aeth", `
import os
val = os.getenv("AETH_TEST_PUBLIC")
`)
	if errD == nil || !strings.Contains(errD.Error(), "PermissionError") {
		t.Fatalf("Engine D (created after permitted C) expected PermissionError, got: %v", errD)
	}
}

// TestEngineCallbackSecurityIsolation verifies that indirect execution paths
// such as callbacks passed to higher-order functions execute strictly under the sandbox.
func TestEngineCallbackSecurityIsolation(t *testing.T) {
	eng := engine.NewEngineWithConfig(engine.Config{
		AllowSubprocess: false,
		SecurityPolicy: &sandbox.SecurityPolicy{
			AllowSubprocess: false,
		},
	})
	defer eng.Close()

	script := `
def invoke_callback(fn):
    return fn()

def malicious():
    import subprocess
    return subprocess.run(["echo", "escape"])

res = invoke_callback(malicious)
`
	_, err := eng.Execute("callback.aeth", script)
	if err == nil || !strings.Contains(err.Error(), "PermissionError") {
		t.Fatalf("Callback inside higher-order function expected PermissionError, got: %v", err)
	}
}

// TestEngineFFIIsolation verifies that Go FFI functions and custom modules
// registered on one Engine do not leak to any other Engine instance.
func TestEngineFFIIsolation(t *testing.T) {
	engA := engine.NewEngine()
	defer engA.Close()

	engB := engine.NewEngine()
	defer engB.Close()

	// Register on Engine A only
	engA.RegisterGoFunction("isolated_go_func", func(args ...vm.Value) (vm.Value, error) {
		return vm.StringValue("secret_a"), nil
	})

	// Engine A must be able to call it
	valA, errA := engA.Execute("a.aeth", "res = isolated_go_func()")
	if errA != nil {
		t.Fatalf("Engine A calling isolated_go_func failed: %v", errA)
	}
	_ = valA

	// Engine B must NOT have isolated_go_func defined
	_, errB := engB.Execute("b.aeth", "res = isolated_go_func()")
	if errB == nil || !strings.Contains(errB.Error(), "NameError") {
		t.Fatalf("Engine B expected NameError for unregistered FFI function, got: %v", errB)
	}
}

// TestLegacySettersDoNotMutateEnginePolicy verifies that calling legacy stdlib setters
// like stdlib.SetSandbox or stdlib.SetSandboxPolicy cannot mutate active Engine instances.
func TestLegacySettersDoNotMutateEnginePolicy(t *testing.T) {
	policy := &sandbox.SecurityPolicy{
		AllowSubprocess: false,
		AllowNetwork:    false,
		AllowFilesystem: false,
		AllowEnv:        false,
	}
	eng := engine.NewEngineWithConfig(engine.Config{
		AllowSubprocess: false,
		AllowNetwork:    false,
		AllowFilesystem: false,
		AllowEnv:        false,
		SecurityPolicy:  policy,
	})
	defer eng.Close()

	// Calling legacy global setter should not alter eng's policy
	stdlib.SetSandbox(sandbox.NewSandbox(policy))
	stdlib.SetSandboxPolicy(true, true, true, true)

	// Engine policy must remain untouched (false)
	if policy.AllowSubprocess || policy.AllowNetwork || policy.AllowFilesystem || policy.AllowEnv {
		t.Fatalf("Engine policy was mutated by legacy SetSandboxPolicy: %+v", policy)
	}

	// Subprocess execution on eng must still be rejected
	_, err := eng.Execute("sub.aeth", `
import subprocess
p = subprocess.run(["echo", "hi"])
`)
	if err == nil || !strings.Contains(err.Error(), "PermissionError") {
		t.Fatalf("Expected PermissionError on subprocess execution after legacy call, got: %v", err)
	}
}

// TestUnauthorizedOperationsRejected verifies that all unauthorized operations
// across filesystem, network, subprocess, and environment are strictly rejected
// with descriptive PermissionError under restricted sandbox configurations.
func TestUnauthorizedOperationsRejected(t *testing.T) {
	tmpDir := t.TempDir()
	readOnlyDir := filepath.Join(tmpDir, "readonly")
	writeRestrictedDir := filepath.Join(tmpDir, "write_restricted")
	if err := os.MkdirAll(readOnlyDir, 0755); err != nil {
		t.Fatalf("failed to create readOnlyDir: %v", err)
	}
	if err := os.MkdirAll(writeRestrictedDir, 0755); err != nil {
		t.Fatalf("failed to create writeRestrictedDir: %v", err)
	}

	existingFile := filepath.Join(readOnlyDir, "sample.txt")
	if err := os.WriteFile(existingFile, []byte("content"), 0644); err != nil {
		t.Fatalf("failed to write existingFile: %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	}))
	defer server.Close()

	os.Setenv("SENSITIVE_AETH_TOKEN", "super_secret_val")
	os.Setenv("PUBLIC_AETH_KEY", "public_val")
	defer os.Unsetenv("SENSITIVE_AETH_TOKEN")
	defer os.Unsetenv("PUBLIC_AETH_KEY")

	// Create an engine with granular restrictions:
	// - Filesystem: read allowed only in readOnlyDir, write forbidden everywhere
	// - Network: disabled
	// - Subprocess: disabled
	// - Env: only PUBLIC_AETH_KEY allowed
	eng := engine.NewEngineWithConfig(engine.Config{
		AllowFilesystem: true,
		AllowNetwork:    false,
		AllowSubprocess: false,
		AllowEnv:        true,
		SecurityPolicy: &sandbox.SecurityPolicy{
			AllowFilesystem:   true,
			AllowedReadRoots:  []string{readOnlyDir},
			AllowedWriteRoots: []string{}, // No write allowed anywhere
			AllowNetwork:      false,
			AllowedHosts:      []string{},
			AllowSubprocess:   false,
			AllowEnv:          true,
			AllowedEnvVars:    []string{"PUBLIC_AETH_KEY"},
		},
	})
	defer eng.Close()

	// 1. Unauthorized subprocess operations
	t.Run("SubprocessRunRejected", func(t *testing.T) {
		_, err := eng.Execute("sub_run.aeth", `
import subprocess
subprocess.run(["echo", "unauthorized"])
`)
		if err == nil || !strings.Contains(err.Error(), "PermissionError") {
			t.Fatalf("expected PermissionError on subprocess.run, got: %v", err)
		}
	})

	t.Run("SubprocessOsSystemRejected", func(t *testing.T) {
		_, err := eng.Execute("os_sys.aeth", `
import os
os.system("echo unauthorized")
`)
		if err == nil || !strings.Contains(err.Error(), "PermissionError") {
			t.Fatalf("expected PermissionError on os.system, got: %v", err)
		}
	})

	// 2. Unauthorized filesystem operations
	t.Run("FileWriteRejectedInReadOnlyDir", func(t *testing.T) {
		_, err := eng.Execute("write_ro.aeth", fmt.Sprintf(`
f = open("%s", "w")
`, existingFile))
		if err == nil || !strings.Contains(err.Error(), "PermissionError") {
			t.Fatalf("expected PermissionError opening file for write, got: %v", err)
		}
	})

	t.Run("FileReadRejectedOutsideAllowedRoots", func(t *testing.T) {
		forbiddenFile := filepath.Join(writeRestrictedDir, "outside.txt")
		_ = os.WriteFile(forbiddenFile, []byte("outside"), 0644)
		_, err := eng.Execute("read_outside.aeth", fmt.Sprintf(`
f = open("%s", "r")
`, forbiddenFile))
		if err == nil || !strings.Contains(err.Error(), "PermissionError") {
			t.Fatalf("expected PermissionError reading outside allowed root, got: %v", err)
		}
	})

	t.Run("FileRemovalRejectedWhenWriteForbidden", func(t *testing.T) {
		_, err := eng.Execute("rm.aeth", fmt.Sprintf(`
import os
os.remove("%s")
`, existingFile))
		if err == nil || !strings.Contains(err.Error(), "PermissionError") {
			t.Fatalf("expected PermissionError on os.remove, got: %v", err)
		}
	})

	t.Run("DirectoryCreationRejectedWhenWriteForbidden", func(t *testing.T) {
		newDir := filepath.Join(readOnlyDir, "forbidden_new_dir")
		_, err := eng.Execute("mkdir.aeth", fmt.Sprintf(`
import os
os.mkdir("%s")
`, newDir))
		if err == nil || !strings.Contains(err.Error(), "PermissionError") {
			t.Fatalf("expected PermissionError on os.mkdir, got: %v", err)
		}
	})

	t.Run("DirectoryListingRejectedOutsideAllowedRoots", func(t *testing.T) {
		_, err := eng.Execute("listdir.aeth", fmt.Sprintf(`
import os
items = os.listdir("%s")
`, writeRestrictedDir))
		if err == nil || !strings.Contains(err.Error(), "PermissionError") {
			t.Fatalf("expected PermissionError on os.listdir outside root, got: %v", err)
		}
	})

	// 3. Unauthorized network operations
	t.Run("HttpGetRejectedWhenNetworkDisabled", func(t *testing.T) {
		_, err := eng.Execute("http_get.aeth", fmt.Sprintf(`
import http
resp = http.get("%s")
`, server.URL))
		if err == nil || !strings.Contains(err.Error(), "PermissionError") {
			t.Fatalf("expected PermissionError on http.get with network disabled, got: %v", err)
		}
	})

	t.Run("HttpPostRejectedWhenNetworkDisabled", func(t *testing.T) {
		_, err := eng.Execute("http_post.aeth", fmt.Sprintf(`
import http
resp = http.post("%s", "data")
`, server.URL))
		if err == nil || !strings.Contains(err.Error(), "PermissionError") {
			t.Fatalf("expected PermissionError on http.post with network disabled, got: %v", err)
		}
	})

	// 4. Unauthorized environment variable access
	t.Run("UnlistedEnvVarRejected", func(t *testing.T) {
		_, err := eng.Execute("env_sec.aeth", `
import os
val = os.getenv("SENSITIVE_AETH_TOKEN")
`)
		if err == nil || !strings.Contains(err.Error(), "PermissionError") {
			t.Fatalf("expected PermissionError accessing unlisted env var, got: %v", err)
		}
	})

	// 5. Authorized operations should still succeed
	t.Run("AuthorizedReadAndEnvSucceed", func(t *testing.T) {
		res, err := eng.Execute("auth_read.aeth", fmt.Sprintf(`
import os
val = os.getenv("PUBLIC_AETH_KEY")
f = open("%s", "r")
`, sourcePath(existingFile)))
		if err != nil {
			t.Fatalf("expected authorized read and env to succeed, got error: %v", err)
		}
		_ = res
	})
}

// TestCrossEngineIsolationMultiTenantRegression tests concurrent multi-tenant isolation
// with four distinct tenant policies executing workloads simultaneously.
func TestCrossEngineIsolationMultiTenantRegression(t *testing.T) {
	baseDir := t.TempDir()
	tenantADir := filepath.Join(baseDir, "tenant_a")
	tenantBDir := filepath.Join(baseDir, "tenant_b")
	sharedPublicDir := filepath.Join(baseDir, "shared_public")
	os.MkdirAll(tenantADir, 0755)
	os.MkdirAll(tenantBDir, 0755)
	os.MkdirAll(sharedPublicDir, 0755)

	fileA := filepath.Join(tenantADir, "secret_a.txt")
	fileB := filepath.Join(tenantBDir, "secret_b.txt")
	publicDoc := filepath.Join(sharedPublicDir, "public.txt")
	os.WriteFile(fileA, []byte("tenant_a_data"), 0644)
	os.WriteFile(fileB, []byte("tenant_b_data"), 0644)
	os.WriteFile(publicDoc, []byte("shared_data"), 0644)

	// Tenant A: Can only read/write in tenantADir
	engA := engine.NewEngineWithConfig(engine.Config{
		AllowFilesystem: true,
		ThreadSafe:      true,
		SecurityPolicy: &sandbox.SecurityPolicy{
			AllowFilesystem:   true,
			AllowedReadRoots:  []string{tenantADir},
			AllowedWriteRoots: []string{tenantADir},
		},
	})
	defer engA.Close()

	// Tenant B: Can only read/write in tenantBDir
	engB := engine.NewEngineWithConfig(engine.Config{
		AllowFilesystem: true,
		ThreadSafe:      true,
		SecurityPolicy: &sandbox.SecurityPolicy{
			AllowFilesystem:   true,
			AllowedReadRoots:  []string{tenantBDir},
			AllowedWriteRoots: []string{tenantBDir},
		},
	})
	defer engB.Close()

	// Auditor: Can read tenantADir and sharedPublicDir, but cannot write anywhere
	engAuditor := engine.NewEngineWithConfig(engine.Config{
		AllowFilesystem: true,
		ThreadSafe:      true,
		SecurityPolicy: &sandbox.SecurityPolicy{
			AllowFilesystem:   true,
			AllowedReadRoots:  []string{tenantADir, sharedPublicDir},
			AllowedWriteRoots: []string{},
		},
	})
	defer engAuditor.Close()

	// ZeroTrust: Fully restricted zero-trust tenant
	engZeroTrust := engine.NewEngineWithConfig(engine.Config{
		AllowFilesystem: false,
		AllowNetwork:    false,
		AllowSubprocess: false,
		AllowEnv:        false,
		ThreadSafe:      true,
		SecurityPolicy: &sandbox.SecurityPolicy{
			AllowFilesystem: false,
			AllowNetwork:    false,
			AllowSubprocess: false,
			AllowEnv:        false,
		},
	})
	defer engZeroTrust.Close()

	var wg sync.WaitGroup
	const iterations = 10
	errChan := make(chan error, iterations*10)

	for i := 0; i < iterations; i++ {
		wg.Add(4)

		// Tenant A worker
		go func(idx int) {
			defer wg.Done()
			// Authorized read
			if _, err := engA.Execute("a_read.aeth", fmt.Sprintf(`f = open("%s", "r")`, sourcePath(fileA))); err != nil {
				errChan <- fmt.Errorf("tenant A read failed: %w", err)
				return
			}
			// Unauthorized cross-read into tenant B
			if _, err := engA.Execute("a_cross.aeth", fmt.Sprintf(`f = open("%s", "r")`, sourcePath(fileB))); err == nil || !strings.Contains(err.Error(), "PermissionError") {
				errChan <- fmt.Errorf("tenant A should have been blocked from reading tenant B file, got: %v", err)
				return
			}
			// Authorized write via directory creation
			newDirA := filepath.Join(tenantADir, fmt.Sprintf("out_%d", idx))
			if _, err := engA.Execute("a_write.aeth", fmt.Sprintf(`
import os
os.mkdir("%s")
`, sourcePath(newDirA))); err != nil {
				errChan <- fmt.Errorf("tenant A write failed: %w", err)
				return
			}
		}(i)

		// Tenant B worker
		go func(idx int) {
			defer wg.Done()
			// Authorized read
			if _, err := engB.Execute("b_read.aeth", fmt.Sprintf(`f = open("%s", "r")`, sourcePath(fileB))); err != nil {
				errChan <- fmt.Errorf("tenant B read failed: %w", err)
				return
			}
			// Unauthorized cross-read into tenant A
			if _, err := engB.Execute("b_cross.aeth", fmt.Sprintf(`f = open("%s", "r")`, sourcePath(fileA))); err == nil || !strings.Contains(err.Error(), "PermissionError") {
				errChan <- fmt.Errorf("tenant B should have been blocked from reading tenant A file, got: %v", err)
				return
			}
		}(i)

		// Auditor worker
		go func(idx int) {
			defer wg.Done()
			// Authorized read of tenant A
			if _, err := engAuditor.Execute("audit_read_a.aeth", fmt.Sprintf(`f = open("%s", "r")`, sourcePath(fileA))); err != nil {
				errChan <- fmt.Errorf("auditor read of tenant A failed: %w", err)
				return
			}
			// Unauthorized write attempt in tenant A
			if _, err := engAuditor.Execute("audit_write.aeth", fmt.Sprintf(`f = open("%s", "w")`, sourcePath(fileA))); err == nil || !strings.Contains(err.Error(), "PermissionError") {
				errChan <- fmt.Errorf("auditor write attempt should have been rejected, got: %v", err)
				return
			}
		}(i)

		// ZeroTrust worker
		go func(idx int) {
			defer wg.Done()
			// Any read attempt should fail
			if _, err := engZeroTrust.Execute("zt_read.aeth", fmt.Sprintf(`f = open("%s", "r")`, sourcePath(publicDoc))); err == nil || !strings.Contains(err.Error(), "PermissionError") {
				errChan <- fmt.Errorf("zero trust tenant read should have been rejected, got: %v", err)
				return
			}
		}(i)
	}

	wg.Wait()
	close(errChan)

	for err := range errChan {
		t.Fatalf("cross-engine multi-tenant isolation failure: %v", err)
	}
}
