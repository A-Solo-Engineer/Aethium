package pkgmgr

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func createZipWithEntry(name string, content []byte) ([]byte, error) {
	buf := new(bytes.Buffer)
	zw := zip.NewWriter(buf)
	w, err := zw.Create(name)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(content); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func TestZipSlipAndPathTraversalDefenses(t *testing.T) {
	targetDir, err := os.MkdirTemp("", "aeth_zipslip_target_*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(targetDir)

	testCases := []struct {
		name      string
		entryPath string
	}{
		{"ParentDirectoryTraversal", "../evil.txt"},
		{"DeepTraversal", "foo/../../evil.txt"},
		{"AbsoluteUnixPath", "/tmp/evil.txt"},
		{"NullByteInjection", "foo\x00bar.txt"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			zipData, err := createZipWithEntry(tc.entryPath, []byte("pwned"))
			if err != nil {
				t.Fatalf("failed to create test zip: %v", err)
			}

			err = ExtractZip(zipData, targetDir)
			if err == nil {
				t.Fatalf("expected ExtractZip to reject entry %q, but extraction succeeded", tc.entryPath)
			}
			if !strings.Contains(err.Error(), "unsafe") && !strings.Contains(err.Error(), "rejected") {
				t.Errorf("expected rejection error for %q, got: %v", tc.entryPath, err)
			}
		})
	}
}

func TestChecksumVerificationAndLockfilePinning(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "aeth_pkgmgr_sec_*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	pkgContent := []byte("# Safe package\n__version__ = \"1.0.0\"\n")
	hash := sha256.Sum256(pkgContent)
	validChecksum := "sha256-" + hex.EncodeToString(hash[:])

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/packages/") {
			w.WriteHeader(http.StatusOK)
			w.Write(pkgContent)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	pm := NewPackageManager(tmpDir)
	pm.RegistryURL = server.URL

	// 1. Valid checksum matches
	cachedDir, actualInteg, err := pm.FetchPackageWithChecksum("goodpkg", "1.0.0", validChecksum)
	if err != nil {
		t.Fatalf("expected valid checksum fetch to succeed: %v", err)
	}
	if cachedDir == "" || actualInteg == "" {
		t.Fatalf("expected cached directory and integrity hash")
	}

	// 2. Tampered / wrong checksum fails
	wrongChecksum := "sha256-0000000000000000000000000000000000000000000000000000000000000000"
	_, _, err = pm.FetchPackageWithChecksum("tamperedpkg", "1.0.0", wrongChecksum)
	if err == nil {
		t.Fatalf("expected fetch with mismatched checksum to fail, but it succeeded")
	}
	if !strings.Contains(err.Error(), "mismatch") {
		t.Errorf("expected checksum mismatch error, got: %v", err)
	}

	// 3. Lockfile tamper detection
	manifest := &PackageManifest{
		Name:         "app",
		Version:      "1.0.0",
		Dependencies: map[string]string{"goodpkg": "1.0.0"},
	}
	pm.AvailableVersions = map[string][]string{"goodpkg": {"1.0.0"}}
	lockfile, err := pm.GenerateLockfile(manifest)
	if err != nil {
		t.Fatalf("failed to generate lockfile: %v", err)
	}
	if lockfile.Packages["goodpkg"].Version != "1.0.0" {
		t.Errorf("expected pinned version 1.0.0, got: %s", lockfile.Packages["goodpkg"].Version)
	}

	// Tamper lockfile checksum
	lockPath := filepath.Join(tmpDir, "aethium.lock")
	tamperedLock := strings.Replace(
		string(pkgContent),
		validChecksum,
		wrongChecksum,
		-1,
	)
	tamperedContent := fmt.Sprintf("# Tampered\nversion = 1\n\n[[packages]]\nname = \"goodpkg\"\nversion = \"1.0.0\"\nresolved = \"local\"\nintegrity = \"%s\"\n\n", wrongChecksum)
	_ = tamperedLock
	if err := os.WriteFile(lockPath, []byte(tamperedContent), 0644); err != nil {
		t.Fatalf("failed to write tampered lockfile: %v", err)
	}

	// Install should fail when lockfile integrity does not match package payload
	err = pm.Install(manifest)
	if err == nil {
		t.Fatalf("expected Install with tampered lockfile checksum to fail")
	}
}
