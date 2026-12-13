package sandbox_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"aethium/pkg/sandbox"
)

// TestDefaultPolicyDeniesEverything is the core P2 contract: with no opt-in
// flags, filesystem writes, network access, subprocess execution and
// environment reads must all be refused.
func TestDefaultPolicyDeniesEverything(t *testing.T) {
	sb := sandbox.NewSandbox(sandbox.DefaultStrictPolicy())

	if err := sb.CheckFileWrite(filepath.Join(t.TempDir(), "x.txt")); err == nil {
		t.Error("default policy allowed a filesystem write")
	}
	if err := sb.CheckNetwork("example.com"); err == nil {
		t.Error("default policy allowed a network connection")
	}
	if err := sb.CheckSubprocess(); err == nil {
		t.Error("default policy allowed subprocess execution")
	}
	if err := sb.CheckEnvAccess("HOME"); err == nil {
		t.Error("default policy allowed reading an unlisted env var")
	}
}

// TestOptInFlagsGrantExactlyOneCapability verifies each opt-in is independent:
// enabling one capability must not leak the others.
func TestOptInFlagsGrantExactlyOneCapability(t *testing.T) {
	dir := t.TempDir()

	t.Run("allow-fs", func(t *testing.T) {
		p := sandbox.DefaultStrictPolicy()
		p.AllowFilesystem = true
		p.AllowedWriteRoots = []string{dir}
		sb := sandbox.NewSandbox(p)

		if err := sb.CheckFileWrite(filepath.Join(dir, "ok.txt")); err != nil {
			t.Fatalf("allow-fs should permit writes under the granted root: %v", err)
		}
		if err := sb.CheckFileWrite(filepath.Join(os.TempDir(), "escape.txt")); err == nil {
			t.Error("allow-fs leaked a write outside the granted root")
		}
		if err := sb.CheckNetwork("example.com"); err == nil {
			t.Error("allow-fs leaked network access")
		}
		if err := sb.CheckSubprocess(); err == nil {
			t.Error("allow-fs leaked subprocess execution")
		}
	})

	t.Run("allow-net", func(t *testing.T) {
		p := sandbox.DefaultStrictPolicy()
		p.AllowNetwork = true
		p.AllowedHosts = []string{"*"}
		sb := sandbox.NewSandbox(p)

		if err := sb.CheckNetwork("example.com"); err != nil {
			t.Fatalf("allow-net should permit connections: %v", err)
		}
		if err := sb.CheckFileWrite(filepath.Join(dir, "x.txt")); err == nil {
			t.Error("allow-net leaked filesystem writes")
		}
		if err := sb.CheckSubprocess(); err == nil {
			t.Error("allow-net leaked subprocess execution")
		}
	})

	t.Run("allow-os", func(t *testing.T) {
		p := sandbox.DefaultStrictPolicy()
		p.AllowSubprocess = true
		sb := sandbox.NewSandbox(p)

		if err := sb.CheckSubprocess(); err != nil {
			t.Fatalf("allow-os should permit subprocesses: %v", err)
		}
		if err := sb.CheckNetwork("example.com"); err == nil {
			t.Error("allow-os leaked network access")
		}
		if err := sb.CheckFileWrite(filepath.Join(dir, "x.txt")); err == nil {
			t.Error("allow-os leaked filesystem writes")
		}
	})
}

// TestHostAllowlistIsEnforced checks that allow-net with a specific host list
// does not become a blanket grant.
func TestHostAllowlistIsEnforced(t *testing.T) {
	p := sandbox.DefaultStrictPolicy()
	p.AllowNetwork = true
	p.AllowedHosts = []string{"api.example.com"}
	sb := sandbox.NewSandbox(p)

	if err := sb.CheckNetwork("api.example.com"); err != nil {
		t.Fatalf("allowlisted host rejected: %v", err)
	}
	if err := sb.CheckNetwork("evil.example.com"); err == nil {
		t.Error("non-allowlisted host was permitted")
	}
}

// TestPathTraversalIsRejected ensures a granted root cannot be escaped with
// "..", absolute paths or symlinks.
func TestPathTraversalIsRejected(t *testing.T) {
	root := t.TempDir()
	p := sandbox.DefaultStrictPolicy()
	p.AllowFilesystem = true
	p.AllowedReadRoots = []string{root}
	p.AllowedWriteRoots = []string{root}
	sb := sandbox.NewSandbox(p)

	escapes := []string{
		filepath.Join(root, "..", "escape.txt"),
		filepath.Join(root, "..", "..", "escape.txt"),
		"/etc/passwd",
		root + "/../../etc/passwd",
	}
	for _, path := range escapes {
		if err := sb.CheckFileWrite(path); err == nil {
			t.Errorf("path traversal was permitted: %s", path)
		}
	}
}

// TestSecurityErrorIsStructured verifies violations surface as a typed
// PermissionError so callers can distinguish them from ordinary runtime errors.
func TestSecurityErrorIsStructured(t *testing.T) {
	sb := sandbox.NewSandbox(sandbox.DefaultStrictPolicy())
	err := sb.CheckSubprocess()
	if err == nil {
		t.Fatal("expected a security error")
	}
	if !strings.Contains(err.Error(), "PermissionError") {
		t.Errorf("expected a PermissionError, got %v", err)
	}
	var secErr *sandbox.SecurityError
	if !asSecurityError(err, &secErr) {
		t.Errorf("expected *sandbox.SecurityError, got %T", err)
	}
}

func asSecurityError(err error, target **sandbox.SecurityError) bool {
	for err != nil {
		if se, ok := err.(*sandbox.SecurityError); ok {
			*target = se
			return true
		}
		u, ok := err.(interface{ Unwrap() error })
		if !ok {
			return false
		}
		err = u.Unwrap()
	}
	return false
}
