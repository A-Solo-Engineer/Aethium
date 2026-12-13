package sandbox

import (
	"testing"
)

func TestSandboxSecurityPolicyStrict(t *testing.T) {
	p := DefaultStrictPolicy()
	sb := NewSandbox(p)

	// Subprocess should be blocked
	if err := sb.CheckSubprocess(); err == nil {
		t.Fatalf("expected subprocess check to fail under strict policy")
	} else {
		if secErr, ok := err.(*SecurityError); !ok || secErr.Category != "subprocess" {
			t.Fatalf("expected structured SecurityError with category 'subprocess', got %v", err)
		}
	}

	// Network should be blocked
	if err := sb.CheckNetwork("google.com"); err == nil {
		t.Fatalf("expected network check to fail under strict policy")
	} else {
		if secErr, ok := err.(*SecurityError); !ok || secErr.Category != "network" {
			t.Fatalf("expected structured SecurityError with category 'network', got %v", err)
		}
	}

	// Read allowed in cwd, write blocked
	if err := sb.CheckPathAccess(p.AllowedReadRoots[0], false); err != nil {
		t.Fatalf("expected read in cwd to be permitted, got %v", err)
	}
	if err := sb.CheckPathAccess(p.AllowedReadRoots[0], true); err == nil {
		t.Fatalf("expected write to be rejected under strict policy")
	} else {
		if secErr, ok := err.(*SecurityError); !ok || secErr.Category != "filesystem" {
			t.Fatalf("expected structured SecurityError with category 'filesystem', got %v", err)
		}
	}
}

func TestSandboxSecurityPolicyPermissive(t *testing.T) {
	p := DefaultPermissivePolicy()
	sb := NewSandbox(p)

	if err := sb.CheckSubprocess(); err != nil {
		t.Fatalf("expected subprocess to be allowed in permissive policy")
	}
	if err := sb.CheckNetwork("api.example.com"); err != nil {
		t.Fatalf("expected network to be allowed in permissive policy")
	}
	if err := sb.CheckEnvAccess("SECRET_KEY"); err != nil {
		t.Fatalf("expected env access to be allowed in permissive policy")
	}
}
