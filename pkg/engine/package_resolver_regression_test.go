package engine_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"aethium/pkg/engine"
	"aethium/pkg/pkgmgr"
	"aethium/pkg/sandbox"
	"aethium/pkg/vm"
)

func TestPackageInstallAndImportFromProject(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "aeth_pkg_test_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// 1. Create a temporary project and package manifest
	pm := pkgmgr.NewPackageManager(tmpDir)
	if err := pm.Init("my_project", "1.0.0", "main.aeth"); err != nil {
		t.Fatalf("pm.Init failed: %v", err)
	}

	manifestPath := filepath.Join(tmpDir, "aethium.toml")
	manifest, err := pkgmgr.LoadManifest(manifestPath)
	if err != nil {
		t.Fatalf("LoadManifest failed: %v", err)
	}
	manifest.Dependencies["textlib"] = "^1.0.0"

	// 2. Install a package using a local/mock registry
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/packages/textlib/") {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("def hello():\n    return \"hello from textlib\"\n"))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	pm.RegistryURL = server.URL
	if err := pm.Install(manifest); err != nil {
		t.Fatalf("pm.Install failed: %v", err)
	}

	// 3. Start an engine against the project
	eng := engine.NewEngineWithConfig(engine.Config{
		AllowFilesystem: true,
	})
	defer eng.Close()

	// 4. Import and execute the installed package
	scriptFile := filepath.Join(tmpDir, "main.aeth")
	scriptSrc := `
import textlib
msg = textlib.hello()
`
	if err := os.WriteFile(scriptFile, []byte(scriptSrc), 0644); err != nil {
		t.Fatalf("failed to write main.aeth: %v", err)
	}

	val, err := eng.Execute(scriptFile, scriptSrc)
	if err != nil {
		t.Fatalf("failed to execute script importing from .aethium_packages: %v", err)
	}
	_ = val

	// 5. Verify the result and lockfile
	msgVal, ok := eng.Globals()["msg"]
	if !ok {
		t.Fatalf("expected global 'msg' to be defined")
	}
	sv, ok := msgVal.(vm.StringValue)
	if !ok || string(sv) != "hello from textlib" {
		t.Fatalf("unexpected value for msg: %v", msgVal)
	}

	lockPath := filepath.Join(tmpDir, "aethium.lock")
	lockContent, err := os.ReadFile(lockPath)
	if err != nil {
		t.Fatalf("expected aethium.lock to be created: %v", err)
	}
	if !strings.Contains(string(lockContent), "textlib") {
		t.Fatalf("expected lockfile to contain textlib, got: %s", string(lockContent))
	}
}

func TestPackageSubmoduleImport(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "aeth_pkg_submod_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	pkgDir := filepath.Join(tmpDir, ".aethium_packages", "textlib")
	if err := os.MkdirAll(pkgDir, 0755); err != nil {
		t.Fatalf("failed to create package dir: %v", err)
	}
	initFile := filepath.Join(pkgDir, "__init__.aeth")
	initSrc := `
name = "textlib"
`
	if err := os.WriteFile(initFile, []byte(initSrc), 0644); err != nil {
		t.Fatalf("failed to write __init__.aeth: %v", err)
	}

	subFile := filepath.Join(pkgDir, "sub.aeth")
	subSrc := `
def sub_hello():
    return "submodule ok"
`
	if err := os.WriteFile(subFile, []byte(subSrc), 0644); err != nil {
		t.Fatalf("failed to write sub.aeth: %v", err)
	}

	scriptFile := filepath.Join(tmpDir, "main.aeth")
	scriptSrc := `
import textlib.sub
msg = textlib.sub.sub_hello()
from textlib import sub
msg2 = sub.sub_hello()
`
	eng := engine.NewEngineWithConfig(engine.Config{
		AllowFilesystem: true,
	})
	defer eng.Close()

	_, err = eng.Execute(scriptFile, scriptSrc)
	if err != nil {
		t.Fatalf("failed to execute submodule import script: %v", err)
	}

	m1, ok1 := eng.Globals()["msg"]
	m2, ok2 := eng.Globals()["msg2"]
	if !ok1 || m1.Inspect() != "submodule ok" {
		t.Fatalf("unexpected msg: %v", m1)
	}
	if !ok2 || m2.Inspect() != "submodule ok" {
		t.Fatalf("unexpected msg2: %v", m2)
	}
}

func TestPackageNestedProjectImport(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "aeth_pkg_nested_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	pkgDir := filepath.Join(tmpDir, ".aethium_packages", "common")
	if err := os.MkdirAll(pkgDir, 0755); err != nil {
		t.Fatalf("failed to create common pkg dir: %v", err)
	}
	initFile := filepath.Join(pkgDir, "__init__.aeth")
	if err := os.WriteFile(initFile, []byte("def get_version(): return 'v1.0'"), 0644); err != nil {
		t.Fatalf("failed to write common __init__: %v", err)
	}

	nestedDir := filepath.Join(tmpDir, "nested", "sub")
	if err := os.MkdirAll(nestedDir, 0755); err != nil {
		t.Fatalf("failed to create nested dir: %v", err)
	}
	nestedScript := filepath.Join(nestedDir, "runner.aeth")
	nestedSrc := `
import common
v = common.get_version()
`

	eng := engine.NewEngineWithConfig(engine.Config{
		AllowFilesystem: true,
	})
	defer eng.Close()

	_, err = eng.Execute(nestedScript, nestedSrc)
	if err != nil {
		t.Fatalf("nested script failed to resolve package from parent .aethium_packages: %v", err)
	}

	vVal, ok := eng.Globals()["v"]
	if !ok || vVal.Inspect() != "v1.0" {
		t.Fatalf("unexpected nested result: %v", vVal)
	}
}

func TestMissingPackageImportError(t *testing.T) {
	eng := engine.NewEngineWithConfig(engine.Config{
		AllowFilesystem: true,
	})
	defer eng.Close()

	_, err := eng.Execute("test.aeth", "import nonexistent_pkg_xyz_999")
	if err == nil {
		t.Fatalf("expected error importing nonexistent package, got nil")
	}
	if !strings.Contains(err.Error(), "ImportError") && !strings.Contains(err.Error(), "No module named") {
		t.Fatalf("expected ImportError for nonexistent package, got: %v", err)
	}
}

func TestPackageImportSandboxPolicy(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "aeth_pkg_sandbox_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	sandboxDir := filepath.Join(tmpDir, "sandbox_root")
	os.MkdirAll(sandboxDir, 0755)

	outsideDir := filepath.Join(tmpDir, "outside", ".aethium_packages", "secretpkg")
	os.MkdirAll(outsideDir, 0755)
	os.WriteFile(filepath.Join(outsideDir, "__init__.aeth"), []byte("val = 42"), 0644)

	policy := &sandbox.SecurityPolicy{
		AllowFilesystem:  true,
		AllowedReadRoots: []string{sandboxDir},
	}

	eng := engine.NewEngineWithConfig(engine.Config{
		AllowFilesystem: true,
		SecurityPolicy:  policy,
	})
	defer eng.Close()

	_, err = eng.Execute(filepath.Join(sandboxDir, "main.aeth"), "import secretpkg")
	if err == nil {
		t.Fatalf("expected import of outside package to fail sandbox check")
	}

	engNoFS := engine.NewEngineWithConfig(engine.Config{
		AllowFilesystem: false,
	})
	defer engNoFS.Close()

	_, errNoFS := engNoFS.Execute(filepath.Join(sandboxDir, "main.aeth"), "import secretpkg")
	if errNoFS == nil {
		t.Fatalf("expected import to fail when AllowFilesystem is false")
	}
}
