package pkgmgr

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPackageManagerLifecycle(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "aethium_pkg_test_*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	// Set up mock registry server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/packages/") {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("# Real downloaded package\n__version__ = \"2.0.0\"\ndef run(): return 42\n"))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	pm := NewPackageManager(tmpDir)
	pm.RegistryURL = server.URL
	if err := pm.Init("testpkg", "1.2.3", "main.aeth"); err != nil {
		t.Fatalf("pm.Init failed: %v", err)
	}

	manifestPath := filepath.Join(tmpDir, "aethium.toml")
	manifest, err := LoadManifest(manifestPath)
	if err != nil {
		t.Fatalf("LoadManifest failed: %v", err)
	}
	if manifest.Name != "testpkg" || manifest.Version != "1.2.3" {
		t.Fatalf("manifest data mismatch: %+v", manifest)
	}

	manifest.Dependencies["http_client"] = "^2.0.0"
	manifest.Dependencies["json_parser"] = "~1.4.0"

	if err := pm.Install(manifest); err != nil {
		t.Fatalf("pm.Install failed: %v", err)
	}

	// Verify lockfile was generated
	lockPath := filepath.Join(tmpDir, "aethium.lock")
	if _, err := os.Stat(lockPath); os.IsNotExist(err) {
		t.Fatalf("expected aethium.lock to be created")
	}

	// Verify packages installed into .aethium_packages
	installedPkg := filepath.Join(tmpDir, ".aethium_packages", "http_client", "__init__.aeth")
	if _, err := os.Stat(installedPkg); os.IsNotExist(err) {
		t.Fatalf("expected http_client to be installed in .aethium_packages")
	}

	// Test publishing zip bundle
	bundle, err := pm.Publish(manifest)
	if err != nil {
		t.Fatalf("pm.Publish failed: %v", err)
	}
	if _, err := os.Stat(bundle); os.IsNotExist(err) {
		t.Fatalf("expected package bundle to exist at %s", bundle)
	}
}

func TestPackageManagerSemverConstraints(t *testing.T) {
	tests := []struct {
		ver        string
		constraint string
		matches    bool
	}{
		{"1.2.3", "^1.0.0", true},
		{"1.9.9", "^1.2.0", true},
		{"2.0.0", "^1.2.0", false},
		{"1.2.5", "~1.2.0", true},
		{"1.3.0", "~1.2.0", false},
		{"3.5.0", ">= 3.0.0", true},
		{"2.9.0", ">= 3.0.0", false},
		{"1.0.0", "<= 1.5.0", true},
		{"2.0.0", "<= 1.5.0", false},
		{"2.1.0", "2.1.0", true},
		{"2.1.0", "2.2.0", false},
		{"any", "*", true},
	}

	for _, tc := range tests {
		res := SatisfiesConstraint(tc.ver, tc.constraint)
		if res != tc.matches {
			t.Errorf("SatisfiesConstraint(%q, %q) = %v; expected %v", tc.ver, tc.constraint, res, tc.matches)
		}
	}
}

func TestPackageManagerChecksumAndRetry(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts == 1 {
			// First attempt fails with transient 500 error
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		// Second attempt succeeds
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("package content for retry test"))
	}))
	defer server.Close()

	tmpDir, err := os.MkdirTemp("", "aethium_retry_*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	pm := NewPackageManager(tmpDir)
	pm.RegistryURL = server.URL

	// Test successful download after retry
	dir, checksum, err := pm.FetchPackageWithChecksum("retry_pkg", "1.0.0", "")
	if err != nil {
		t.Fatalf("expected FetchPackageWithChecksum to succeed after retry: %v", err)
	}
	if dir == "" || checksum == "" {
		t.Fatalf("expected non-empty dir and checksum")
	}

	// Test checksum mismatch detection
	_, _, err = pm.FetchPackageWithChecksum("retry_pkg_mismatch", "1.0.0", "sha256-wrongchecksum000000000000000000000000000000000000000000000000")
	if err == nil {
		t.Fatalf("expected error on checksum mismatch, got nil")
	}
}

func TestPackageManagerRegistryFixture(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/packages/") {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("# Remote registry package fixture\n__version__ = \"1.0.0\"\n"))
			return
		}
		if r.URL.Path == "/api/v1/publish" && r.Method == "POST" {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`{"status":"published"}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	tmpDir, err := os.MkdirTemp("", "aethium_reg_test_*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	pm := NewPackageManager(tmpDir)
	pm.RegistryURL = server.URL

	dir, err := pm.FetchPackage("mockpkg", "1.0.0")
	if err != nil {
		t.Fatalf("expected FetchPackage from test registry to succeed: %v", err)
	}
	initFile := filepath.Join(dir, "__init__.aeth")
	data, err := os.ReadFile(initFile)
	if err != nil || !strings.Contains(string(data), "Remote registry package fixture") {
		t.Fatalf("unexpected fetched package content: %s", string(data))
	}

	manifest := &PackageManifest{
		Name:    "pubpkg",
		Version: "1.0.0",
	}
	_, err = pm.PublishToRegistry(manifest, server.URL)
	if err != nil {
		t.Fatalf("expected PublishToRegistry to succeed: %v", err)
	}
}
