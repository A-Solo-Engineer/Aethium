package pkgmgr

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestLargeDependencyGraphStress tests resolution of a synthetic 100+ package dependency graph.
func TestLargeDependencyGraphStress(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "aethium_large_graph_*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	pm := NewPackageManager(tmpDir)

	// Create a graph of 120 packages:
	// pkg-0 is root depending on pkg-1..pkg-5
	// each pkg-i depends on pkg-(2*i) and pkg-(2*i+1) if < 120
	// diamond dependencies converge on shared leaf packages
	numPackages := 120
	versionsDB := make(map[string][]string)
	metadataDB := make(map[string]map[string]string)

	for i := 0; i < numPackages; i++ {
		name := fmt.Sprintf("stress-pkg-%03d", i)
		versionsDB[name] = []string{"1.0.0", "1.1.0", "1.2.0", "2.0.0"}

		deps := make(map[string]string)
		child1 := 2*i + 1
		child2 := 2*i + 2
		if child1 < numPackages {
			deps[fmt.Sprintf("stress-pkg-%03d", child1)] = "^1.0.0"
		}
		if child2 < numPackages {
			deps[fmt.Sprintf("stress-pkg-%03d", child2)] = ">=1.0.0, <2.0.0"
		}
		metadataDB[name] = deps
	}

	metaProvider := func(pkg, version string) (map[string]string, error) {
		if deps, ok := metadataDB[pkg]; ok {
			return deps, nil
		}
		return nil, fmt.Errorf("package %s not found in metadataDB", pkg)
	}

	verProvider := func(pkg string) ([]string, error) {
		if vers, ok := versionsDB[pkg]; ok {
			return vers, nil
		}
		return nil, fmt.Errorf("package %s not found in versionsDB", pkg)
	}

	rootDeps := map[string]string{
		"stress-pkg-000": "^1.0.0",
	}

	start := time.Now()
	graph, err := pm.ResolveDependencyGraph(rootDeps, metaProvider, verProvider)
	if err != nil {
		t.Fatalf("Large graph resolution failed: %v", err)
	}
	elapsed := time.Since(start)

	if len(graph.Versions) != numPackages {
		t.Fatalf("Expected all %d packages to be resolved, got %d", numPackages, len(graph.Versions))
	}

	// Verify all resolved versions fall within constraint [1.0.0, 2.0.0)
	for pkg, ver := range graph.Versions {
		if ver != "1.2.0" {
			t.Errorf("Package %s resolved to %s, expected highest compatible 1.2.0", pkg, ver)
		}
	}

	t.Logf("Successfully resolved %d-package dependency graph in %v", len(graph.Versions), elapsed)
}

// TestConcurrentPackageResolution tests thread-safety by resolving multiple
// graphs concurrently across many goroutines.
func TestConcurrentPackageResolution(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "aethium_concurrent_res_*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	pm := NewPackageManager(tmpDir)

	// Mock registry data
	versionsDB := map[string][]string{
		"auth-lib":    {"1.0.0", "1.1.0", "1.2.0", "2.0.0"},
		"crypto-core": {"0.8.0", "0.9.0", "1.0.0"},
		"http-client": {"2.0.0", "2.1.0", "2.2.0"},
		"json-codec":  {"1.0.0", "1.0.1", "1.0.2"},
		"logger":      {"1.0.0", "1.1.0", "1.5.0"},
		"metrics":     {"0.1.0", "0.2.0", "0.3.0"},
	}

	metadataDB := map[string]map[string]string{
		"auth-lib":    {"crypto-core": ">=0.9.0", "json-codec": "^1.0.0"},
		"http-client": {"crypto-core": "^1.0.0", "logger": "^1.0.0"},
		"metrics":     {"logger": "^1.0.0"},
	}

	metaProvider := func(pkg, version string) (map[string]string, error) {
		if deps, ok := metadataDB[pkg]; ok {
			return deps, nil
		}
		return nil, nil
	}

	verProvider := func(pkg string) ([]string, error) {
		if vers, ok := versionsDB[pkg]; ok {
			return vers, nil
		}
		return nil, fmt.Errorf("unknown package: %s", pkg)
	}

	var wg sync.WaitGroup
	workers := 20
	errChan := make(chan error, workers)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			var deps map[string]string
			if workerID%3 == 0 {
				deps = map[string]string{"auth-lib": "^1.0.0", "metrics": "^0.2.0"}
			} else if workerID%3 == 1 {
				deps = map[string]string{"http-client": "^2.0.0"}
			} else {
				deps = map[string]string{"auth-lib": "^1.1.0", "http-client": "^2.0.0", "metrics": "^0.1.0"}
			}

			graph, err := pm.ResolveDependencyGraph(deps, metaProvider, verProvider)
			if err != nil {
				errChan <- fmt.Errorf("worker %d failed: %w", workerID, err)
				return
			}
			if len(graph.Versions) == 0 {
				errChan <- fmt.Errorf("worker %d got empty graph", workerID)
				return
			}
		}(i)
	}

	wg.Wait()
	close(errChan)

	for err := range errChan {
		t.Fatal(err)
	}
}

// TestRemoteRegistryResolutionAndDownload tests end-to-end resolution and downloading
// from a mock HTTP registry serving valid zip archives.
func TestRemoteRegistryResolutionAndDownload(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "aethium_remote_reg_*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	// Helper to create a test zip bundle
	createBundle := func(name, version string, code string) ([]byte, string) {
		buf := new(bytes.Buffer)
		zw := zip.NewWriter(buf)

		manifest := map[string]interface{}{
			"package": map[string]string{
				"name":    name,
				"version": version,
			},
		}
		manBytes, _ := json.Marshal(manifest)
		f1, _ := zw.Create("aethium.json")
		f1.Write(manBytes)

		f2, _ := zw.Create(name + ".aeth")
		f2.Write([]byte(code))

		zw.Close()
		bundleBytes := buf.Bytes()
		h := sha256.Sum256(bundleBytes)
		return bundleBytes, "sha256-" + hex.EncodeToString(h[:])
	}

	pkg1Bytes, pkg1Integ := createBundle("remotepkg", "1.0.0", "def hello(): return 'world'\n")
	pkg2Bytes, pkg2Integ := createBundle("remotepkg", "1.1.0", "def hello(): return 'aethium'\n")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/packages/remotepkg/versions":
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode([]string{"1.0.0", "1.1.0"})
		case "/packages/remotepkg/1.0.0":
			w.Header().Set("X-Checksum-SHA256", strings.TrimPrefix(pkg1Integ, "sha256-"))
			w.Write(pkg1Bytes)
		case "/packages/remotepkg/1.1.0":
			w.Header().Set("X-Checksum-SHA256", strings.TrimPrefix(pkg2Integ, "sha256-"))
			w.Write(pkg2Bytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	pm := NewPackageManager(tmpDir)
	pm.RegistryURL = server.URL
	pm.AllowNetwork = true

	// Query remote versions
	vers, err := pm.QueryAvailableVersions("remotepkg")
	if err != nil {
		t.Fatalf("QueryAvailableVersions failed: %v", err)
	}
	if len(vers) != 2 || vers[0] != "1.0.0" || vers[1] != "1.1.0" {
		t.Fatalf("Unexpected remote versions: %v", vers)
	}

	// Fetch package directly
	cachedDir, actualInteg, err := pm.FetchPackageWithChecksum("remotepkg", "1.1.0", pkg2Integ)
	if err != nil {
		t.Fatalf("FetchPackageWithChecksum failed: %v", err)
	}
	if actualInteg != pkg2Integ {
		t.Fatalf("Integrity mismatch: expected %s, got %s", pkg2Integ, actualInteg)
	}

	codePath := filepath.Join(cachedDir, "remotepkg.aeth")
	content, err := os.ReadFile(codePath)
	if err != nil {
		t.Fatalf("Failed reading extracted file: %v", err)
	}
	if !strings.Contains(string(content), "aethium") {
		t.Fatalf("Unexpected file content: %s", string(content))
	}

	t.Logf("Successfully fetched and verified remote package at %s", cachedDir)
}

// TestMassiveRealWorldDependencyGraphWithDiamondDeps tests resolution of a complex 250+ package dependency graph.
func TestMassiveRealWorldDependencyGraphWithDiamondDeps(t *testing.T) {
	tmpDir := t.TempDir()
	pm := NewPackageManager(tmpDir)

	totalPackages := 260
	metadataDB := make(map[string]map[string]string)
	versionsDB := make(map[string][]string)

	// Create a tiered dependency architecture:
	// Tier 0: 5 root frameworks (web, orm, auth, analytics, worker)
	// Tier 1: 25 subsystem services (router, json, db, redis, jwt, oauth, logger, etc.)
	// Tier 2: 75 utility components (pool, buffer, timer, validator, etc.)
	// Tier 3: 155 foundational modules (crypto, bytes, encoding, sys, math, etc.)
	for i := 0; i < totalPackages; i++ {
		pkgName := fmt.Sprintf("pkg-mod-%03d", i)
		deps := make(map[string]string)

		// Connect in strictly forward diamond graph patterns (DAG): each package depends on higher index packages
		child1 := i + 1
		child2 := i + 2
		child3 := i + 3
		if child1 < totalPackages {
			deps[fmt.Sprintf("pkg-mod-%03d", child1)] = "^2.0.0"
		}
		if child2 < totalPackages {
			deps[fmt.Sprintf("pkg-mod-%03d", child2)] = ">= 2.1.0"
		}
		if child3 < totalPackages {
			deps[fmt.Sprintf("pkg-mod-%03d", child3)] = "~2.4.0"
		}

		metadataDB[pkgName] = deps
		versionsDB[pkgName] = []string{"1.0.0", "2.0.0", "2.2.0", "2.4.1"}
		pm.SetAvailableVersions(pkgName, versionsDB[pkgName])
	}

	metadataProvider := func(pkg, version string) (map[string]string, error) {
		if deps, ok := metadataDB[pkg]; ok {
			return deps, nil
		}
		return nil, fmt.Errorf("package not found: %s", pkg)
	}

	verProvider := func(pkg string) ([]string, error) {
		if vers, ok := versionsDB[pkg]; ok {
			return vers, nil
		}
		return nil, fmt.Errorf("package not found in versionsDB: %s", pkg)
	}

	rootDeps := map[string]string{
		"pkg-mod-000": "^2.0.0",
		"pkg-mod-001": ">= 2.2.0",
		"pkg-mod-002": "~2.4.0",
		"pkg-mod-003": "^2.1.0",
		"pkg-mod-004": "^2.0.0",
	}

	start := time.Now()
	resolved, err := pm.ResolveDependencyGraph(rootDeps, metadataProvider, verProvider)
	elapsed := time.Since(start)

	if err != nil {
		t.Fatalf("Failed to resolve 250+ package graph: %v", err)
	}

	if len(resolved.Versions) < 200 {
		t.Fatalf("Expected at least 200 packages resolved in diamond graph, got %d", len(resolved.Versions))
	}

	t.Logf("Successfully resolved %d packages across complex diamond dependency graph in %v", len(resolved.Versions), elapsed)
}

// TestMassiveRealWorldDependencyGraph500Nodes tests resolution of an enterprise-scale 500+ package dependency graph.
func TestMassiveRealWorldDependencyGraph500Nodes(t *testing.T) {
	tmpDir := t.TempDir()
	pm := NewPackageManager(tmpDir)

	totalPackages := 520
	metadataDB := make(map[string]map[string]string)
	versionsDB := make(map[string][]string)

	// Architectural tiers:
	// Tier 0: 10 Root Services (web, rpc, orm, auth, queue, cache, search, metrics, telemetry, gateway)
	// Tier 1: 50 Mid-level domain services
	// Tier 2: 160 Utility and infrastructure components
	// Tier 3: 300 Foundational leaf modules
	for i := 0; i < totalPackages; i++ {
		pkgName := fmt.Sprintf("core-pkg-%04d", i)
		deps := make(map[string]string)

		// Diamond DAG: forward connections to higher index packages
		child1 := i + 1
		child2 := i + 2
		child3 := i + 5
		child4 := i + 10
		if child1 < totalPackages {
			deps[fmt.Sprintf("core-pkg-%04d", child1)] = "^1.0.0"
		}
		if child2 < totalPackages {
			deps[fmt.Sprintf("core-pkg-%04d", child2)] = ">= 1.2.0, < 2.0.0"
		}
		if child3 < totalPackages {
			deps[fmt.Sprintf("core-pkg-%04d", child3)] = "~1.4.0"
		}
		if child4 < totalPackages {
			deps[fmt.Sprintf("core-pkg-%04d", child4)] = "^1.0.0"
		}

		metadataDB[pkgName] = deps
		versionsDB[pkgName] = []string{"1.0.0", "1.1.0", "1.2.5", "1.4.2", "2.0.0"}
		pm.SetAvailableVersions(pkgName, versionsDB[pkgName])
	}

	metadataProvider := func(pkg, version string) (map[string]string, error) {
		if deps, ok := metadataDB[pkg]; ok {
			return deps, nil
		}
		return nil, fmt.Errorf("package not found: %s", pkg)
	}

	verProvider := func(pkg string) ([]string, error) {
		if vers, ok := versionsDB[pkg]; ok {
			return vers, nil
		}
		return nil, fmt.Errorf("package not found in versionsDB: %s", pkg)
	}

	// Root dependency manifest targeting the 10 top-level frameworks
	rootDeps := map[string]string{
		"core-pkg-0000": "^1.0.0",
		"core-pkg-0001": ">= 1.2.0",
		"core-pkg-0002": "~1.4.0",
		"core-pkg-0003": "^1.2.5",
		"core-pkg-0004": "^1.0.0",
		"core-pkg-0005": ">= 1.0.0, < 2.0.0",
		"core-pkg-0006": "^1.0.0",
		"core-pkg-0007": "~1.4.0",
		"core-pkg-0008": "^1.2.0",
		"core-pkg-0009": "^1.0.0",
	}

	start := time.Now()
	resolved, err := pm.ResolveDependencyGraph(rootDeps, metadataProvider, verProvider)
	elapsed := time.Since(start)

	if err != nil {
		t.Fatalf("Failed to resolve 500+ package graph: %v", err)
	}

	if len(resolved.Versions) < 450 {
		t.Fatalf("Expected at least 450 packages resolved in 520-node graph, got %d", len(resolved.Versions))
	}

	// Verify all resolved versions satisfy constraints
	for pkg, ver := range resolved.Versions {
		if ver != "1.4.2" && ver != "1.2.5" {
			t.Fatalf("Unexpected resolved version for %s: %s", pkg, ver)
		}
	}

	// Verify lockfile representation and serialization
	lockfile := &Lockfile{
		Version:  1,
		Packages: make(map[string]LockfileEntry),
	}
	for pkg, ver := range resolved.Versions {
		lockfile.Packages[pkg] = LockfileEntry{
			Name:      pkg,
			Version:   ver,
			Resolved:  fmt.Sprintf("https://pkg.aethium.dev/%s/%s", pkg, ver),
			Integrity: fmt.Sprintf("sha256-mock-%s-%s", pkg, ver),
		}
	}
	lockData, err := json.MarshalIndent(lockfile, "", "  ")
	if err != nil {
		t.Fatalf("Failed to serialize lockfile: %v", err)
	}
	lockfilePath := filepath.Join(tmpDir, "aethium.lock.json")
	if err := os.WriteFile(lockfilePath, lockData, 0644); err != nil {
		t.Fatalf("Failed to save lockfile: %v", err)
	}

	var loadedLock Lockfile
	if err := json.Unmarshal(lockData, &loadedLock); err != nil {
		t.Fatalf("Failed to reload lockfile: %v", err)
	}
	if len(loadedLock.Packages) != len(resolved.Versions) {
		t.Fatalf("Lockfile package count mismatch: expected %d, got %d", len(resolved.Versions), len(loadedLock.Packages))
	}

	t.Logf("Enterprise Graph (520 packages): Resolved %d nodes in %v (lockfile synchronized with %d entries)",
		len(resolved.Versions), elapsed, len(loadedLock.Packages))
}
