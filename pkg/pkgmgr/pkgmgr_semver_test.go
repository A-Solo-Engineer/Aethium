package pkgmgr

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestSemverConstraintSolving(t *testing.T) {
	cases := []struct {
		ver        string
		constraint string
		expected   bool
	}{
		// Exact & equals
		{"1.2.3", "1.2.3", true},
		{"1.2.3", "=1.2.3", true},
		{"1.2.3", "==1.2.3", true},
		{"1.2.4", "1.2.3", false},

		// Caret (^)
		{"1.2.3", "^1.2.0", true},
		{"1.9.9", "^1.2.0", true},
		{"2.0.0", "^1.2.0", false},
		{"1.1.0", "^1.2.0", false},
		{"0.2.5", "^0.2.0", true},
		{"0.3.0", "^0.2.0", false},
		{"0.0.3", "^0.0.3", true},
		{"0.0.4", "^0.0.3", false},

		// Tilde (~)
		{"1.2.5", "~1.2.0", true},
		{"1.2.0", "~1.2.0", true},
		{"1.3.0", "~1.2.0", false},
		{"1.1.9", "~1.2.0", false},

		// Greater than / less than
		{"2.0.0", ">=1.0.0", true},
		{"1.0.0", ">=1.0.0", true},
		{"0.9.9", ">=1.0.0", false},
		{"1.5.0", "<=1.5.0", true},
		{"1.5.1", "<=1.5.0", false},
		{"1.5.1", ">1.5.0", true},
		{"1.5.0", ">1.5.0", false},
		{"1.4.9", "<1.5.0", true},
		{"1.5.0", "<1.5.0", false},

		// Combined constraints
		{"1.5.0", ">=1.0.0, <2.0.0", true},
		{"2.0.0", ">=1.0.0, <2.0.0", false},
		{"0.9.0", ">=1.0.0, <2.0.0", false},

		// Wildcard / latest
		{"3.4.5", "*", true},
		{"3.4.5", "latest", true},
		{"3.4.5", "", true},
	}

	for _, tc := range cases {
		actual := SatisfiesConstraint(tc.ver, tc.constraint)
		if actual != tc.expected {
			t.Errorf("SatisfiesConstraint(%q, %q) = %v; expected %v", tc.ver, tc.constraint, actual, tc.expected)
		}
	}
}

func TestTransitiveDependencyResolution(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "aethium-transitive-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	pm := NewPackageManager(tmpDir)

	// Mock metadata provider:
	// App -> A (>=1.0.0) -> B (>=2.0.0) -> C (>=1.0.0)
	provider := func(pkg, version string) (map[string]string, error) {
		switch pkg {
		case "pkg-a":
			return map[string]string{"pkg-b": "^2.0.0"}, nil
		case "pkg-b":
			return map[string]string{"pkg-c": ">=1.0.0"}, nil
		default:
			return nil, nil
		}
	}

	deps := map[string]string{
		"pkg-a": "^1.0.0",
	}

	resolved, err := pm.ResolveDependenciesWithProvider(deps, provider)
	if err != nil {
		t.Fatalf("expected successful transitive resolution, got: %v", err)
	}

	if resolved["pkg-a"] == "" || resolved["pkg-b"] == "" || resolved["pkg-c"] == "" {
		t.Fatalf("expected transitive packages a, b, c to be resolved, got %v", resolved)
	}
	if resolved["pkg-b"] != "2.0.0" {
		t.Errorf("expected pkg-b to resolve to 2.0.0, got %s", resolved["pkg-b"])
	}
}

func TestDependencyCycleDetection(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "aethium-cycle-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	pm := NewPackageManager(tmpDir)

	// Cycle: A -> B -> C -> A
	provider := func(pkg, version string) (map[string]string, error) {
		switch pkg {
		case "pkg-a":
			return map[string]string{"pkg-b": "1.0.0"}, nil
		case "pkg-b":
			return map[string]string{"pkg-c": "1.0.0"}, nil
		case "pkg-c":
			return map[string]string{"pkg-a": "1.0.0"}, nil
		default:
			return nil, nil
		}
	}

	deps := map[string]string{
		"pkg-a": "1.0.0",
	}

	_, err = pm.ResolveDependenciesWithProvider(deps, provider)
	if err == nil {
		t.Fatalf("expected dependency cycle error, got nil")
	}
	t.Logf("Successfully caught cycle: %v", err)
}

func TestDependencyConflictDetection(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "aethium-conflict-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	pm := NewPackageManager(tmpDir)

	// Conflict: A requires C >= 2.0.0, B requires C < 1.0.0
	provider := func(pkg, version string) (map[string]string, error) {
		switch pkg {
		case "pkg-a":
			return map[string]string{"pkg-c": ">=2.0.0"}, nil
		case "pkg-b":
			return map[string]string{"pkg-c": "<1.0.0"}, nil
		default:
			return nil, nil
		}
	}

	deps := map[string]string{
		"pkg-a": "1.0.0",
		"pkg-b": "1.0.0",
	}

	_, err = pm.ResolveDependenciesWithProvider(deps, provider)
	if err == nil {
		t.Fatalf("expected dependency conflict error, got nil")
	}
	t.Logf("Successfully caught conflict: %v", err)
}

func TestDeterministicResolution(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "aethium-det-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	pm := NewPackageManager(tmpDir)

	deps1 := map[string]string{"z-pkg": "1.0.0", "a-pkg": "2.0.0", "m-pkg": "3.0.0"}
	deps2 := map[string]string{"a-pkg": "2.0.0", "m-pkg": "3.0.0", "z-pkg": "1.0.0"}

	res1, err1 := pm.ResolveDependencies(deps1)
	res2, err2 := pm.ResolveDependencies(deps2)
	if err1 != nil || err2 != nil {
		t.Fatalf("resolution error: %v, %v", err1, err2)
	}

	for k, v := range res1 {
		if res2[k] != v {
			t.Errorf("mismatch for key %s: %s vs %s", k, v, res2[k])
		}
	}
}

func TestRegistryIntegrationAndStrictIntegrity(t *testing.T) {
	pkgContent := []byte("print('Hello from verified package!')\n")
	hasher := sha256.Sum256(pkgContent)
	realChecksum := hex.EncodeToString(hasher[:])

	// Mock HTTP Registry
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/packages/verified-pkg/1.0.0" || r.URL.Path == "/packages/verified-pkg/1.0.0.zip" {
			w.WriteHeader(http.StatusOK)
			w.Write(pkgContent)
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	tmpDir, err := os.MkdirTemp("", "aethium-reg-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	pm := NewPackageManager(tmpDir)
	pm.RegistryURL = server.URL

	// 1. Download and verify integrity
	dir, actualChecksum, err := pm.FetchPackageWithChecksum("verified-pkg", "1.0.0", "sha256-"+realChecksum)
	if err != nil {
		t.Fatalf("failed fetching package with valid checksum: %v", err)
	}
	if dir == "" || actualChecksum != "sha256-"+realChecksum {
		t.Fatalf("unexpected dir or checksum: %s, %s", dir, actualChecksum)
	}

	// 2. Mismatched checksum must be rejected
	_, _, err = pm.FetchPackageWithChecksum("verified-pkg", "1.0.0", "sha256-badchecksum12345")
	if err == nil {
		t.Fatalf("expected error on mismatched checksum, got nil")
	}

	// 3. Lockfile generation and installation
	lockPath := filepath.Join(tmpDir, "aethium.lock")
	lockContent := fmt.Sprintf(`version = 1

[[packages]]
name = "verified-pkg"
version = "1.0.0"
resolved = "%s/packages/verified-pkg/1.0.0"
integrity = "sha256-%s"
`, server.URL, realChecksum)
	if err := os.WriteFile(lockPath, []byte(lockContent), 0644); err != nil {
		t.Fatal(err)
	}

	if err := pm.InstallFromLockfile(lockPath); err != nil {
		t.Fatalf("InstallFromLockfile failed: %v", err)
	}

	installedInit := filepath.Join(pm.PackagesDir, "verified-pkg", "__init__.aeth")
	data, err := os.ReadFile(installedInit)
	if err != nil || string(data) != string(pkgContent) {
		t.Fatalf("installed content does not match: %v, %s", err, string(data))
	}
}

// blockingTransport counts network requests and fails if any request is unexpectedly made.
type countingTransport struct {
	reqCount int64
}

func (ct *countingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	atomic.AddInt64(&ct.reqCount, 1)
	return nil, fmt.Errorf("network access forbidden: %s", req.URL.String())
}

func TestNoNetworkResolver(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "aethium-nonet-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	pm := NewPackageManager(tmpDir)
	transport := &countingTransport{}
	pm.Client = &http.Client{Transport: transport, Timeout: 100 * time.Millisecond}
	// Set an invalid remote URL that would fail if accessed
	pm.RegistryURL = "http://192.0.2.1:1" // Non-routable TEST-NET-1 IP

	// 1. Resolve with mock metadata provider and no version provider
	provider := func(pkg, version string) (map[string]string, error) {
		switch pkg {
		case "lib-core":
			return map[string]string{"lib-math": "^1.5.0"}, nil
		case "lib-math":
			return map[string]string{"lib-util": ">=2.0.0"}, nil
		default:
			return nil, nil
		}
	}

	deps := map[string]string{
		"lib-core": "^1.0.0",
	}

	resolved, err := pm.ResolveDependenciesWithProvider(deps, provider)
	if err != nil {
		t.Fatalf("expected successful offline resolution, got error: %v", err)
	}

	if resolved["lib-core"] == "" || resolved["lib-math"] != "1.5.0" || resolved["lib-util"] != "2.0.0" {
		t.Fatalf("unexpected resolution results: %v", resolved)
	}

	// Verify zero network requests were made during resolution
	if count := atomic.LoadInt64(&transport.reqCount); count != 0 {
		t.Fatalf("expected 0 network requests during resolver execution, got %d", count)
	}

	// 2. Resolve using local cached/registered versions
	pm.SetAvailableVersions("pkg-cached", []string{"1.0.0", "1.1.0", "2.0.0"})
	resolvedCache, err := pm.ResolveDependencies(map[string]string{
		"pkg-cached": "^1.0.0",
	})
	if err != nil {
		t.Fatalf("expected successful resolution from local cache, got error: %v", err)
	}
	if resolvedCache["pkg-cached"] != "1.1.0" {
		t.Fatalf("expected cached pkg to resolve to highest compatible 1.1.0, got %s", resolvedCache["pkg-cached"])
	}

	if count := atomic.LoadInt64(&transport.reqCount); count != 0 {
		t.Fatalf("expected 0 network requests after cached resolution, got %d", count)
	}
}

func TestResolverTimeoutHandling(t *testing.T) {
	// A mock server that sleeps longer than client timeout
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`["1.0.0", "1.1.0"]`))
	}))
	defer server.Close()

	tmpDir, err := os.MkdirTemp("", "aethium-timeout-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	pm := NewPackageManager(tmpDir)
	pm.RegistryURL = server.URL
	pm.EnableNetwork(true) // Explicitly enable network
	pm.Client = &http.Client{Timeout: 30 * time.Millisecond}

	start := time.Now()
	versions, err := pm.QueryAvailableVersions("slow-pkg")
	duration := time.Since(start)

	// Should return gracefully within ~100ms instead of hanging
	if duration > 500*time.Millisecond {
		t.Fatalf("timeout handling took too long: %v", duration)
	}

	// With timeout and no local versions, should cleanly return nil/empty versions without crashing
	if len(versions) != 0 {
		t.Fatalf("expected empty versions on timeout, got %v", versions)
	}
	t.Logf("Resolver handled remote timeout in %v safely (err=%v)", duration, err)
}
