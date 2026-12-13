package sandbox_test

import (
	"os"
	"path/filepath"
	"testing"

	"aethium/pkg/sandbox"
)

func TestAdversarialSandboxEdgeCases(t *testing.T) {
	tmpDir := t.TempDir()
	allowedDir := filepath.Join(tmpDir, "allowed_workspace")
	if err := os.MkdirAll(allowedDir, 0755); err != nil {
		t.Fatal(err)
	}

	// Sibling directory with shared prefix (e.g. allowed_workspace_secret)
	evilDir := filepath.Join(tmpDir, "allowed_workspace_secret")
	if err := os.MkdirAll(evilDir, 0755); err != nil {
		t.Fatal(err)
	}

	policy := &sandbox.SecurityPolicy{
		AllowFilesystem:   true,
		AllowedReadRoots:  []string{allowedDir},
		AllowedWriteRoots: []string{allowedDir},
		AllowNetwork:      true,
		AllowedHosts:      []string{"api.aethium.dev", "cdn.trusted.org"},
		AllowEnv:          true,
		AllowedEnvVars:    []string{"AETHIUM_ENV", "APP_PORT"},
		AllowSubprocess:   false,
	}
	sb := sandbox.NewSandbox(policy)

	t.Run("PrefixCollisionAttack", func(t *testing.T) {
		// Attempt to access sibling directory with common string prefix
		secretFile := filepath.Join(evilDir, "secrets.txt")
		if err := sb.CheckFileRead(secretFile); err == nil {
			t.Fatalf("Vulnerability: prefix collision allowed reading %s outside root", secretFile)
		}
		if err := sb.CheckFileWrite(secretFile); err == nil {
			t.Fatalf("Vulnerability: prefix collision allowed writing %s outside root", secretFile)
		}
	})

	t.Run("PathTraversalDotDotEscape", func(t *testing.T) {
		escapePath := filepath.Join(allowedDir, "..", "allowed_workspace_secret", "secrets.txt")
		if err := sb.CheckFileRead(escapePath); err == nil {
			t.Fatalf("Vulnerability: relative traversal escaped allowed directory: %s", escapePath)
		}
	})

	t.Run("NullByteInjection", func(t *testing.T) {
		nullByteAttack := filepath.Join(allowedDir, "valid.txt\x00/etc/passwd")
		if err := sb.CheckFileRead(nullByteAttack); err == nil {
			t.Fatalf("Vulnerability: null byte in path was not rejected")
		}
	})

	t.Run("SymlinkEscapeCheck", func(t *testing.T) {
		// Create a symlink inside allowedDir pointing to an external directory
		targetFile := filepath.Join(evilDir, "external.txt")
		_ = os.WriteFile(targetFile, []byte("sensitive"), 0644)
		linkPath := filepath.Join(allowedDir, "symlink_escape")
		if err := os.Symlink(evilDir, linkPath); err == nil {
			// Even with symlinks, target validation ensures canonical containment
			escapedTarget := filepath.Join(linkPath, "external.txt")
			// When evaluated or checked, should be verified against allowed root
			absTarget, err := filepath.EvalSymlinks(escapedTarget)
			if err == nil {
				if err := sb.CheckFileRead(absTarget); err == nil {
					t.Fatalf("Vulnerability: symlink allowed reading target outside allowed directory: %s", absTarget)
				}
			}
		}
	})

	t.Run("NetworkHostWithPortsAndSubdomains", func(t *testing.T) {
		// Valid hosts with ports
		if err := sb.CheckNetwork("api.aethium.dev:443"); err != nil {
			t.Errorf("expected api.aethium.dev:443 to be permitted: %v", err)
		}
		if err := sb.CheckNetwork("cdn.trusted.org:8080"); err != nil {
			t.Errorf("expected cdn.trusted.org:8080 to be permitted: %v", err)
		}

		// Subdomain spoofing attempts
		if err := sb.CheckNetwork("fakeapi.aethium.dev"); err == nil {
			t.Errorf("expected fakeapi.aethium.dev to be rejected")
		}
		if err := sb.CheckNetwork("evil-cdn.trusted.org"); err == nil {
			t.Errorf("expected evil-cdn.trusted.org to be rejected")
		}
		if err := sb.CheckNetwork("127.0.0.1:8080"); err == nil {
			t.Errorf("expected localhost IP to be blocked")
		}
		if err := sb.CheckNetwork("169.254.169.254"); err == nil {
			t.Errorf("expected AWS metadata IP to be blocked")
		}
		if err := sb.CheckNetwork("[::1]:8080"); err == nil {
			t.Errorf("expected IPv6 loopback to be blocked")
		}
		if err := sb.CheckNetwork("[::ffff:127.0.0.1]:80"); err == nil {
			t.Errorf("expected IPv4-mapped IPv6 loopback to be blocked")
		}
	})

	t.Run("DeepTraversalAndUrlEncodedNullBytes", func(t *testing.T) {
		deepPath := filepath.Join(allowedDir, "..", "..", "..", "..", "..", "..", "etc", "shadow")
		if err := sb.CheckFileRead(deepPath); err == nil {
			t.Errorf("expected deep traversal to be blocked")
		}
		urlNullPath := filepath.Join(allowedDir, "file.txt%00.jpg")
		if err := sb.CheckFileRead(urlNullPath); err == nil {
			t.Errorf("expected url-encoded null byte %%00 to be blocked")
		}
		hexNullPath := filepath.Join(allowedDir, "file.txt\\x00.jpg")
		if err := sb.CheckFileRead(hexNullPath); err == nil {
			t.Errorf("expected hex null byte \\x00 to be blocked")
		}
	})

	t.Run("EnvironmentVariableLeakPrevention", func(t *testing.T) {
		// Allowed env var
		if err := sb.CheckEnvAccess("AETHIUM_ENV"); err != nil {
			t.Errorf("expected AETHIUM_ENV to be allowed: %v", err)
		}
		// Sensitive env vars should be blocked
		sensitiveVars := []string{
			"AWS_SECRET_ACCESS_KEY",
			"DATABASE_URL",
			"TOKEN",
			"PASSWORD",
			"LD_PRELOAD",
			"DYLD_INSERT_LIBRARIES",
			"DYLD_LIBRARY_PATH",
			"PYTHONPATH",
		}
		for _, v := range sensitiveVars {
			if err := sb.CheckEnvAccess(v); err == nil {
				t.Errorf("expected sensitive env var %s to be blocked", v)
			}
		}
	})

	t.Run("SymlinkRecursionCycleDetection", func(t *testing.T) {
		cycleA := filepath.Join(allowedDir, "cycle_a")
		cycleB := filepath.Join(allowedDir, "cycle_b")
		_ = os.Symlink(cycleB, cycleA)
		_ = os.Symlink(cycleA, cycleB)

		if err := sb.CheckFileRead(cycleA); err == nil {
			t.Errorf("expected symlink recursion cycle to be blocked")
		}
		if err := sb.CheckFileWrite(cycleA); err == nil {
			t.Errorf("expected symlink recursion cycle write to be blocked")
		}
	})

	t.Run("PortBoundaryAndCloudMetadata", func(t *testing.T) {
		// Invalid ports
		invalidPorts := []string{
			"api.aethium.dev:0",
			"api.aethium.dev:65536",
			"api.aethium.dev:70000",
			"api.aethium.dev:-80",
			"api.aethium.dev:abc",
		}
		for _, host := range invalidPorts {
			if err := sb.CheckNetwork(host); err == nil {
				t.Errorf("expected invalid port %s to be blocked", host)
			}
		}

		// Link-local and cloud metadata addresses
		metadataAddrs := []string{
			"169.254.169.254:80",
			"169.254.1.1:443",
			"[fe80::1]:80",
			"[::1]",
			"127.0.0.1",
		}
		for _, addr := range metadataAddrs {
			if err := sb.CheckNetwork(addr); err == nil {
				t.Errorf("expected metadata / loopback address %s to be blocked", addr)
			}
		}
	})
}
