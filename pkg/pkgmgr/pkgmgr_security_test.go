package pkgmgr

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestPackageSecuritySuite tests security verifications including Zip-slip, checksum verification, and atomic extraction.
func TestPackageSecuritySuite(t *testing.T) {
	tmpDir := t.TempDir()

	t.Run("RejectZipSlipTraversal", func(t *testing.T) {
		// Construct zip containing path traversal
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		f, err := zw.Create("../../evil.txt")
		if err != nil {
			t.Fatalf("failed to create zip entry: %v", err)
		}
		_, _ = f.Write([]byte("malicious content"))
		_ = zw.Close()

		extractTarget := filepath.Join(tmpDir, "extract-slip")
		_ = os.MkdirAll(extractTarget, 0755)
		err = ExtractZip(buf.Bytes(), extractTarget)
		if err == nil {
			t.Fatalf("expected Zip-slip traversal to be rejected, but it succeeded")
		}
		if !strings.Contains(err.Error(), "zip-slip") && !strings.Contains(err.Error(), "unsafe path") {
			t.Errorf("expected zip-slip error message, got: %v", err)
		}
	})

	t.Run("RejectAbsolutePathInArchive", func(t *testing.T) {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		f, err := zw.Create("/etc/passwd")
		if err != nil {
			t.Fatalf("failed to create zip entry: %v", err)
		}
		_, _ = f.Write([]byte("malicious content"))
		_ = zw.Close()

		extractTarget := filepath.Join(tmpDir, "extract-abs")
		_ = os.MkdirAll(extractTarget, 0755)
		err = ExtractZip(buf.Bytes(), extractTarget)
		if err == nil {
			t.Fatalf("expected absolute path in zip archive to be rejected")
		}
	})

	t.Run("PreExtractionChecksumMismatch", func(t *testing.T) {
		data := []byte("# Real package\n__version__ = \"1.0.0\"\n")
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(data)
		}))
		defer srv.Close()

		pm := NewPackageManager(tmpDir)
		pm.RegistryURL = srv.URL
		fakeChecksum := "sha256-0000000000000000000000000000000000000000000000000000000000000000"

		_, _, err := pm.FetchPackageWithChecksum("testpkg", "1.0.0", fakeChecksum)
		if err == nil {
			t.Fatalf("expected checksum verification failure, but passed")
		}
		if !strings.Contains(err.Error(), "integrity checksum mismatch") {
			t.Errorf("expected checksum mismatch error, got: %v", err)
		}
	})

	t.Run("AtomicExtractionNoPartialCache", func(t *testing.T) {
		// A corrupted zip where second file is invalid or slips
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		f1, _ := zw.Create("file1.aeth")
		_, _ = f1.Write([]byte("valid"))
		f2, _ := zw.Create("../escaped.aeth")
		_, _ = f2.Write([]byte("bad"))
		_ = zw.Close()

		zipData := buf.Bytes()
		h := sha256.Sum256(zipData)
		sum := hex.EncodeToString(h[:])

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(zipData)
		}))
		defer srv.Close()

		pm := NewPackageManager(tmpDir)
		pm.RegistryURL = srv.URL

		cacheDir, _, err := pm.FetchPackageWithChecksum("brokenpkg", "1.0.0", "sha256-"+sum)
		if err == nil {
			t.Fatalf("expected failure on malicious archive")
		}

		// Ensure cacheDir was NOT partially created
		if _, statErr := os.Stat(cacheDir); statErr == nil {
			initPath := filepath.Join(cacheDir, "__init__.aeth")
			if _, initErr := os.Stat(initPath); initErr == nil {
				t.Fatalf("partial cache entry left behind on failure: %s", cacheDir)
			}
		}
	})
}
