package pkgmgr

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTransactionalCommit_Success(t *testing.T) {
	tempDir := t.TempDir()
	cacheDir := filepath.Join(tempDir, "cache")
	pkgName := "testpkg"
	version := "1.0.0"
	cachePkgDir := filepath.Join(cacheDir, pkgName, version)
	integFile := filepath.Join(cacheDir, pkgName, version+".integrity")

	stagingDir, err := os.MkdirTemp(tempDir, "staging-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(stagingDir)

	if err := os.WriteFile(filepath.Join(stagingDir, "__init__.aeth"), []byte("print('v1')\n"), 0644); err != nil {
		t.Fatal(err)
	}

	checksum := "abc123hash"
	if err := commitStagedPackage(stagingDir, cachePkgDir, integFile, checksum); err != nil {
		t.Fatalf("commit failed: %v", err)
	}

	// Verify package exists and integrity file matches
	content, err := os.ReadFile(filepath.Join(cachePkgDir, "__init__.aeth"))
	if err != nil || string(content) != "print('v1')\n" {
		t.Fatalf("unexpected cached content: %s, err: %v", string(content), err)
	}

	integContent, err := os.ReadFile(integFile)
	if err != nil || string(integContent) != "sha256-"+checksum {
		t.Fatalf("unexpected integrity content: %s, err: %v", string(integContent), err)
	}
}

func TestTransactionalCommit_PreservesExistingPackageOnIntegrityWriteFailure(t *testing.T) {
	tempDir := t.TempDir()
	cacheDir := filepath.Join(tempDir, "cache")
	pkgName := "preserve_pkg"
	version := "1.0.0"
	cachePkgDir := filepath.Join(cacheDir, pkgName, version)

	// Step 1: Install original valid package (v1)
	if err := os.MkdirAll(cachePkgDir, 0755); err != nil {
		t.Fatal(err)
	}
	originalFile := filepath.Join(cachePkgDir, "__init__.aeth")
	if err := os.WriteFile(originalFile, []byte("print('ORIGINAL_VALID_V1')\n"), 0644); err != nil {
		t.Fatal(err)
	}

	// Step 2: Prepare new staging directory (v2)
	stagingDir, err := os.MkdirTemp(tempDir, "staging-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(stagingDir)

	if err := os.WriteFile(filepath.Join(stagingDir, "__init__.aeth"), []byte("print('CORRUPTED_V2')\n"), 0644); err != nil {
		t.Fatal(err)
	}

	// Make integFile path invalid so writing it fails (e.g. pointing to a directory path that cannot be written as a file)
	invalidIntegFile := filepath.Join(tempDir, "non_existent_folder_dir", "sub", "integ.txt")

	// Commit should fail when writing integrity file, and must roll back to v1!
	err = commitStagedPackage(stagingDir, cachePkgDir, invalidIntegFile, "somehash")
	if err == nil {
		t.Fatal("expected commit to fail on invalid integrity file path, but got nil")
	}

	// Step 3: Assert the original v1 package was NOT destroyed
	content, readErr := os.ReadFile(originalFile)
	if readErr != nil {
		t.Fatalf("original package was destroyed! readErr: %v", readErr)
	}
	if string(content) != "print('ORIGINAL_VALID_V1')\n" {
		t.Fatalf("original package content was corrupted! got: %s", string(content))
	}

	// Assert no temporary backup folders leaked
	parentDir := filepath.Dir(cachePkgDir)
	entries, _ := os.ReadDir(parentDir)
	for _, entry := range entries {
		if filepath.HasPrefix(entry.Name(), ".backup-") {
			t.Errorf("found leaked backup directory: %s", entry.Name())
		}
	}
}

func TestTransactionalCommit_NoPartialStateOnCopyFailure(t *testing.T) {
	tempDir := t.TempDir()
	cacheDir := filepath.Join(tempDir, "cache")
	pkgName := "copy_fail_pkg"
	version := "2.0.0"
	cachePkgDir := filepath.Join(cacheDir, pkgName, version)
	integFile := filepath.Join(cacheDir, pkgName, version+".integrity")

	// Empty non-existent staging directory will fail
	invalidStagingDir := filepath.Join(tempDir, "non_existent_staging")

	err := commitStagedPackage(invalidStagingDir, cachePkgDir, integFile, "hash")
	if err == nil {
		t.Fatal("expected failure on invalid staging dir")
	}

	// cachePkgDir must not exist or be partially created
	if _, statErr := os.Stat(cachePkgDir); statErr == nil {
		t.Fatalf("cachePkgDir was left in partial state when staging failed")
	}
}
