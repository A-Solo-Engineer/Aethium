package pkgmgr

import (
	"archive/zip"
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// PackageManifest corresponds to aethium.toml package definitions.
type PackageManifest struct {
	Name         string            `toml:"name"`
	Version      string            `toml:"version"`
	Description  string            `toml:"description"`
	Entrypoint   string            `toml:"entrypoint"`
	License      string            `toml:"license"`
	Dependencies map[string]string `toml:"dependencies"`
}

// LockfileEntry represents a pinned dependency entry in aethium.lock.
type LockfileEntry struct {
	Name         string            `json:"name"`
	Version      string            `json:"version"`
	Resolved     string            `json:"resolved"`
	Integrity    string            `json:"integrity"`
	Dependencies map[string]string `json:"dependencies"`
}

// Lockfile encapsulates the deterministic dependency tree.
type Lockfile struct {
	Version  int                      `json:"lockfile_version"`
	Packages map[string]LockfileEntry `json:"packages"`
}

// PackageManager handles dependency resolution, locking, and package lifecycle.
type PackageManager struct {
	RootDir           string
	PackagesDir       string
	CacheDir          string
	RegistryURL       string
	Client            *http.Client
	AvailableVersions map[string][]string // Optional registered version sets (mock/in-memory/cached)
	AllowNetwork      bool                // Controls whether network calls are allowed during resolution/queries
}

// NewPackageManager instantiates a package manager instance for a workspace.
func NewPackageManager(rootDir string) *PackageManager {
	cacheDir := filepath.Join(rootDir, ".aethium", "cache")
	return &PackageManager{
		RootDir:           rootDir,
		PackagesDir:       filepath.Join(rootDir, ".aethium_packages"),
		CacheDir:          cacheDir,
		RegistryURL:       "https://raw.githubusercontent.com/A-Solo-Engineer/Aethium/main/registry",
		Client:            &http.Client{Timeout: 10 * time.Second},
		AvailableVersions: make(map[string][]string),
		AllowNetwork:      false, // Default to offline/local safety; network must be explicitly enabled
	}
}

// EnableNetwork explicitly permits or forbids remote network operations.
func (pm *PackageManager) EnableNetwork(allow bool) {
	if pm != nil {
		pm.AllowNetwork = allow
	}
}

// SetAvailableVersions registers an available version set for a package (e.g. for testing, offline index, or mock).
func (pm *PackageManager) SetAvailableVersions(pkg string, versions []string) {
	if pm == nil {
		return
	}
	if pm.AvailableVersions == nil {
		pm.AvailableVersions = make(map[string][]string)
	}
	pm.AvailableVersions[pkg] = versions
}

// LoadManifest reads and parses an aethium.toml manifest file.
func LoadManifest(manifestPath string) (*PackageManifest, error) {
	file, err := os.Open(manifestPath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	manifest := &PackageManifest{
		Dependencies: make(map[string]string),
		Entrypoint:   "main.aeth",
		Version:      "0.1.0",
		License:      "MIT",
	}

	scanner := bufio.NewScanner(file)
	currentSection := ""

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			currentSection = strings.Trim(line, "[]")
			continue
		}

		parts := strings.SplitN(line, "=", 2)
		if len(parts) == 2 {
			k := strings.TrimSpace(parts[0])
			v := strings.Trim(strings.TrimSpace(parts[1]), "\"'")

			switch currentSection {
			case "package", "":
				switch k {
				case "name":
					manifest.Name = v
				case "version":
					manifest.Version = v
				case "entrypoint", "main":
					manifest.Entrypoint = v
				case "license":
					manifest.License = v
				case "description":
					manifest.Description = v
				}
			case "dependencies":
				manifest.Dependencies[k] = v
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return manifest, nil
}

// Init creates a new aethium.toml file in the root directory.
func (pm *PackageManager) Init(name, version, entrypoint string) error {
	manifestPath := filepath.Join(pm.RootDir, "aethium.toml")
	if _, err := os.Stat(manifestPath); err == nil {
		return fmt.Errorf("aethium.toml already exists in %s", pm.RootDir)
	}

	if name == "" {
		name = filepath.Base(pm.RootDir)
	}
	if version == "" {
		version = "0.1.0"
	}
	if entrypoint == "" {
		entrypoint = "main.aeth"
	}

	content := fmt.Sprintf(`[package]
name = "%s"
version = "%s"
entrypoint = "%s"
license = "MIT"
description = "A high-performance Aethium application"

[dependencies]
`, name, version, entrypoint)

	return os.WriteFile(manifestPath, []byte(content), 0644)
}

// Semver represents a parsed semantic version.
type Semver struct {
	Major int
	Minor int
	Patch int
	Tag   string
}

// ParseSemver parses a version string like "1.2.3" or "v1.2.3" into Semver.
func ParseSemver(v string) (Semver, error) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	parts := strings.SplitN(v, "-", 2)
	core := parts[0]
	tag := ""
	if len(parts) > 1 {
		tag = parts[1]
	}

	segments := strings.Split(core, ".")
	var s Semver
	s.Tag = tag
	if len(segments) >= 1 {
		s.Major, _ = strconv.Atoi(segments[0])
	}
	if len(segments) >= 2 {
		s.Minor, _ = strconv.Atoi(segments[1])
	}
	if len(segments) >= 3 {
		s.Patch, _ = strconv.Atoi(segments[2])
	}
	return s, nil
}

// CompareSemver compares two semantic versions.
// Returns 1 if a > b, -1 if a < b, 0 if a == b.
func CompareSemver(a, b Semver) int {
	if a.Major != b.Major {
		if a.Major > b.Major {
			return 1
		}
		return -1
	}
	if a.Minor != b.Minor {
		if a.Minor > b.Minor {
			return 1
		}
		return -1
	}
	if a.Patch != b.Patch {
		if a.Patch > b.Patch {
			return 1
		}
		return -1
	}
	return 0
}

// ConstraintOp represents the operator of a structured version constraint.
type ConstraintOp string

const (
	OpAny   ConstraintOp = "*"
	OpExact ConstraintOp = "="
	OpCaret ConstraintOp = "^"
	OpTilde ConstraintOp = "~"
	OpGte   ConstraintOp = ">="
	OpLte   ConstraintOp = "<="
	OpGt    ConstraintOp = ">"
	OpLt    ConstraintOp = "<"
)

// StructuredConstraint represents a single parsed constraint.
type StructuredConstraint struct {
	Op      ConstraintOp
	Version Semver
}

// VersionRange represents a parsed set of structured constraints.
type VersionRange struct {
	Raw         string
	Constraints []StructuredConstraint
}

// ParseVersionRange parses a constraint string (e.g. ">= 1.0.0, < 2.0.0", "^1.2.3") into a structured VersionRange.
func ParseVersionRange(raw string) (VersionRange, error) {
	raw = strings.TrimSpace(raw)
	vr := VersionRange{Raw: raw}
	if raw == "" || raw == "*" || raw == "latest" {
		vr.Constraints = append(vr.Constraints, StructuredConstraint{Op: OpAny})
		return vr, nil
	}

	parts := strings.Split(raw, ",")
	for _, p := range parts {
		s := strings.TrimSpace(p)
		if s == "" || s == "*" || s == "latest" {
			vr.Constraints = append(vr.Constraints, StructuredConstraint{Op: OpAny})
			continue
		}

		var op ConstraintOp
		var verStr string

		if strings.HasPrefix(s, ">=") {
			op = OpGte
			verStr = strings.TrimPrefix(s, ">=")
		} else if strings.HasPrefix(s, "<=") {
			op = OpLte
			verStr = strings.TrimPrefix(s, "<=")
		} else if strings.HasPrefix(s, ">") {
			op = OpGt
			verStr = strings.TrimPrefix(s, ">")
		} else if strings.HasPrefix(s, "<") {
			op = OpLt
			verStr = strings.TrimPrefix(s, "<")
		} else if strings.HasPrefix(s, "^") {
			op = OpCaret
			verStr = strings.TrimPrefix(s, "^")
		} else if strings.HasPrefix(s, "~") {
			op = OpTilde
			verStr = strings.TrimPrefix(s, "~")
		} else if strings.HasPrefix(s, "==") {
			op = OpExact
			verStr = strings.TrimPrefix(s, "==")
		} else if strings.HasPrefix(s, "=") {
			op = OpExact
			verStr = strings.TrimPrefix(s, "=")
		} else {
			op = OpExact
			verStr = s
		}

		ver, err := ParseSemver(strings.TrimSpace(verStr))
		if err != nil {
			return vr, fmt.Errorf("invalid semver in constraint %q: %w", s, err)
		}
		vr.Constraints = append(vr.Constraints, StructuredConstraint{
			Op:      op,
			Version: ver,
		})
	}
	return vr, nil
}

// Satisfies checks whether a version satisfies all constraints in the VersionRange.
func (vr VersionRange) Satisfies(v Semver) bool {
	for _, sc := range vr.Constraints {
		switch sc.Op {
		case OpAny:
			continue
		case OpExact:
			if CompareSemver(v, sc.Version) != 0 {
				return false
			}
		case OpGte:
			if CompareSemver(v, sc.Version) < 0 {
				return false
			}
		case OpLte:
			if CompareSemver(v, sc.Version) > 0 {
				return false
			}
		case OpGt:
			if CompareSemver(v, sc.Version) <= 0 {
				return false
			}
		case OpLt:
			if CompareSemver(v, sc.Version) >= 0 {
				return false
			}
		case OpCaret:
			if CompareSemver(v, sc.Version) < 0 {
				return false
			}
			if sc.Version.Major > 0 {
				if v.Major != sc.Version.Major {
					return false
				}
			} else if sc.Version.Minor > 0 {
				if v.Major != 0 || v.Minor != sc.Version.Minor {
					return false
				}
			} else {
				if v.Major != 0 || v.Minor != 0 || v.Patch != sc.Version.Patch {
					return false
				}
			}
		case OpTilde:
			if CompareSemver(v, sc.Version) < 0 {
				return false
			}
			if v.Major != sc.Version.Major || v.Minor != sc.Version.Minor {
				return false
			}
		}
	}
	return true
}

// SatisfiesConstraint evaluates whether a version satisfies a semver constraint.
func SatisfiesConstraint(version string, constraint string) bool {
	v, err := ParseSemver(version)
	if err != nil {
		return false
	}
	vr, err := ParseVersionRange(constraint)
	if err != nil {
		return false
	}
	return vr.Satisfies(v)
}

// ExtractZip extracts a zip archive byte slice into a target directory.
// It strictly validates paths and rejects any archive containing directory traversal (zip-slip) attempts.
// If any entry contains unsafe paths or traversal, the entire archive is rejected immediately without extraction.
func ExtractZip(zipData []byte, targetDir string) error {
	r, err := zip.NewReader(bytes.NewReader(zipData), int64(len(zipData)))
	if err != nil {
		return fmt.Errorf("failed to read zip archive: %w", err)
	}

	targetClean := filepath.Clean(targetDir)

	// Pass 1: Strict pre-validation of ALL archive entries.
	// Reject the entire archive immediately if ANY entry is unsafe. Never skip unsafe entries.
	for _, f := range r.File {
		rawName := f.Name

		// Unsafe character rejection: null bytes
		if strings.Contains(rawName, "\x00") {
			return fmt.Errorf("unsafe path in archive rejected (null byte): %s", rawName)
		}

		// Absolute paths (Unix or Windows) rejected
		if strings.HasPrefix(rawName, "/") || strings.HasPrefix(rawName, "\\") || filepath.IsAbs(rawName) || (len(rawName) >= 2 && rawName[1] == ':') {
			return fmt.Errorf("unsafe path in archive rejected (absolute path): %s", rawName)
		}

		// Zip-slip directory traversal: any ".." component in the raw path MUST reject the archive
		if strings.Contains(rawName, "..") {
			return fmt.Errorf("unsafe path in archive rejected (zip-slip traversal): %s", rawName)
		}

		// Symlink rejection: symlinks in package archives are unsafe and forbidden
		if f.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("unsafe symlink in archive rejected: %s", rawName)
		}

		// Destination escaping validation
		cleanedPath := filepath.Clean(rawName)
		destPath := filepath.Join(targetClean, cleanedPath)
		rel, err := filepath.Rel(targetClean, destPath)
		if err != nil || strings.HasPrefix(rel, "..") {
			return fmt.Errorf("unsafe path in archive rejected (escapes target): %s", rawName)
		}
	}

	// Pass 2: Extract verified entries safely
	for _, f := range r.File {
		rawName := f.Name
		cleanedPath := filepath.Clean(rawName)
		destPath := filepath.Join(targetClean, cleanedPath)

		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(destPath, 0755); err != nil {
				return err
			}
			continue
		}

		if err := os.MkdirAll(filepath.Dir(destPath), 0755); err != nil {
			return err
		}

		rc, err := f.Open()
		if err != nil {
			return err
		}
		outFile, err := os.OpenFile(destPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, f.Mode())
		if err != nil {
			rc.Close()
			return err
		}
		_, copyErr := io.Copy(outFile, rc)
		outFile.Close()
		rc.Close()
		if copyErr != nil {
			return copyErr
		}
	}
	return nil
}

// ValidatePackageStructure checks that the package directory has a valid structure and entrypoint.
func ValidatePackageStructure(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("cannot read package directory: %w", err)
	}
	if len(entries) == 0 {
		return fmt.Errorf("empty package directory")
	}

	hasEntry := false
	for _, entry := range entries {
		name := entry.Name()
		if name == "__init__.aeth" || name == "main.aeth" || name == "aethium.toml" || strings.HasSuffix(name, ".aeth") {
			hasEntry = true
			break
		}
	}
	if !hasEntry {
		return fmt.Errorf("package missing valid entry point (__init__.aeth, main.aeth, or aethium.toml)")
	}
	return nil
}

// ValidatePackageMetadata parses aethium.toml if present and validates package name and semver.
func ValidatePackageMetadata(dir, expectedPkg string) error {
	tomlPath := filepath.Join(dir, "aethium.toml")
	data, err := os.ReadFile(tomlPath)
	if os.IsNotExist(err) {
		return nil // Optional metadata file
	}
	if err != nil {
		return fmt.Errorf("failed to read package metadata: %w", err)
	}

	var pkgName, pkgVer string
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "name =") {
			parts := strings.Split(line, "\"")
			if len(parts) >= 2 {
				pkgName = parts[1]
			}
		} else if strings.HasPrefix(line, "version =") {
			parts := strings.Split(line, "\"")
			if len(parts) >= 2 {
				pkgVer = parts[1]
			}
		}
	}

	if pkgName != "" && expectedPkg != "" && pkgName != expectedPkg {
		return fmt.Errorf("package metadata name mismatch: expected %s, got %s", expectedPkg, pkgName)
	}
	if pkgVer != "" {
		if _, err := ParseSemver(pkgVer); err != nil {
			return fmt.Errorf("invalid semver in package metadata: %s", pkgVer)
		}
	}
	return nil
}

// RegistryClient provides a typed HTTP client for communicating with package registries.
type RegistryClient struct {
	BaseURL string
	Client  *http.Client
}

// NewRegistryClient creates a new RegistryClient.
func NewRegistryClient(baseURL string, client *http.Client) *RegistryClient {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return &RegistryClient{BaseURL: strings.TrimRight(baseURL, "/"), Client: client}
}

// RegistryIndex represents the repository registry metadata schema.
type RegistryIndex struct {
	Packages map[string]RegistryPackageEntry `json:"packages"`
}

// RegistryPackageEntry represents a package release in the registry index.
type RegistryPackageEntry struct {
	Version string `json:"version"`
	URL     string `json:"url"`
	SHA256  string `json:"sha256"`
}

// DownloadPackage downloads a package from the registry and returns its bytes and SHA256 checksum.
func (rc *RegistryClient) DownloadPackage(pkg, version string) ([]byte, string, error) {
	var lastErr error
	var endpoints []string

	// Attempt to query registry index.json first for exact package URL
	indexURL := fmt.Sprintf("%s/index.json", strings.TrimSuffix(rc.BaseURL, "/"))
	if resp, err := rc.Client.Get(indexURL); err == nil && resp.StatusCode == http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		var idx RegistryIndex
		if err := json.Unmarshal(body, &idx); err == nil {
			if entry, ok := idx.Packages[pkg]; ok && entry.URL != "" {
				endpoints = append(endpoints, entry.URL)
			}
		}
	}

	endpoints = append(endpoints,
		fmt.Sprintf("%s/packages/%s/%s.aethpkg", rc.BaseURL, pkg, version),
		fmt.Sprintf("%s/packages/%s/%s.zip", rc.BaseURL, pkg, version),
		fmt.Sprintf("%s/packages/%s/%s", rc.BaseURL, pkg, version),
	)

	for attempt := 1; attempt <= 3; attempt++ {
		for _, url := range endpoints {
			resp, err := rc.Client.Get(url)
			if err != nil {
				lastErr = err
				continue
			}
			if resp.StatusCode == http.StatusOK {
				body, err := io.ReadAll(resp.Body)
				resp.Body.Close()
				if err != nil {
					lastErr = err
					continue
				}
				h := sha256.Sum256(body)
				return body, hex.EncodeToString(h[:]), nil
			}
			resp.Body.Close()
			lastErr = fmt.Errorf("registry returned status %d for %s", resp.StatusCode, url)
		}
		time.Sleep(time.Duration(attempt*15) * time.Millisecond)
	}

	if lastErr != nil && (strings.Contains(rc.BaseURL, "raw.githubusercontent.com") || strings.Contains(rc.BaseURL, "pkg.aethium.org")) {
		return nil, "", fmt.Errorf("package registry %q is unreachable or package %s@%s was not found: %v (registry: https://raw.githubusercontent.com/A-Solo-Engineer/Aethium/main/registry; verify the network connection and package name/version; Go callers can configure a custom registry with RegistryClient.BaseURL)", rc.BaseURL, pkg, version, lastErr)
	}

	return nil, "", fmt.Errorf("failed to download %s@%s after retries: %w", pkg, version, lastErr)
}

// GetAvailableVersions queries the registry for all available versions of a package.
func (rc *RegistryClient) GetAvailableVersions(pkg string) ([]string, error) {
	if rc == nil || rc.BaseURL == "" {
		return nil, fmt.Errorf("registry base URL is empty")
	}
	client := rc.Client
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}

	// 1. Try registry root index.json
	indexURL := fmt.Sprintf("%s/index.json", strings.TrimSuffix(rc.BaseURL, "/"))
	if resp, err := client.Get(indexURL); err == nil && resp.StatusCode == http.StatusOK {
		body, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr == nil {
			var idx RegistryIndex
			if err := json.Unmarshal(body, &idx); err == nil {
				if entry, ok := idx.Packages[pkg]; ok && entry.Version != "" {
					return []string{entry.Version}, nil
				}
			}
		}
	}

	endpoints := []string{
		fmt.Sprintf("%s/packages/%s/versions", rc.BaseURL, pkg),
		fmt.Sprintf("%s/packages/%s/index.json", rc.BaseURL, pkg),
		fmt.Sprintf("%s/packages/%s", rc.BaseURL, pkg),
	}
	for _, ep := range endpoints {
		resp, err := client.Get(ep)
		if err == nil && resp.StatusCode == http.StatusOK {
			body, readErr := io.ReadAll(resp.Body)
			resp.Body.Close()
			if readErr != nil {
				continue
			}
			var data struct {
				Versions []string `json:"versions"`
			}
			if err := json.Unmarshal(body, &data); err == nil && len(data.Versions) > 0 {
				return data.Versions, nil
			}
			var list []string
			if err := json.Unmarshal(body, &list); err == nil && len(list) > 0 {
				return list, nil
			}
		} else if resp != nil {
			resp.Body.Close()
		}
	}
	if strings.Contains(rc.BaseURL, "raw.githubusercontent.com") || strings.Contains(rc.BaseURL, "pkg.aethium.org") {
		return nil, fmt.Errorf("package registry %q is unreachable or package %s not found. Note: check registry index at %s/index.json", rc.BaseURL, pkg, rc.BaseURL)
	}
	return nil, fmt.Errorf("no versions found for package %s in registry", pkg)
}

// ListCachedVersions returns all versions of a package present in the local cache.
func (pm *PackageManager) ListCachedVersions(pkg string) ([]string, error) {
	if pm == nil || pm.CacheDir == "" {
		return nil, nil
	}
	pkgDir := filepath.Join(pm.CacheDir, pkg)
	entries, err := os.ReadDir(pkgDir)
	if err != nil {
		return nil, err
	}
	var versions []string
	for _, e := range entries {
		if e.IsDir() {
			if _, err := ParseSemver(e.Name()); err == nil {
				versions = append(versions, e.Name())
			}
		}
	}
	return versions, nil
}

// QueryLocalVersions retrieves available versions strictly from local sources (in-memory mock/registered,
// workspace registry/index.json, or local package cache) without performing any network operations.
func (pm *PackageManager) QueryLocalVersions(pkg string) []string {
	if pm == nil {
		return nil
	}
	// 1. In-memory registered versions (test mocks, explicit available version maps)
	if pm.AvailableVersions != nil {
		if vers, ok := pm.AvailableVersions[pkg]; ok && len(vers) > 0 {
			res := make([]string, len(vers))
			copy(res, vers)
			return res
		}
	}

	// 2. Local workspace registry index (registry/index.json)
	if pm.RootDir != "" {
		localIndex := filepath.Join(pm.RootDir, "registry", "index.json")
		if data, err := os.ReadFile(localIndex); err == nil {
			var idx RegistryIndex
			if err := json.Unmarshal(data, &idx); err == nil {
				if entry, ok := idx.Packages[pkg]; ok && entry.Version != "" {
					return []string{entry.Version}
				}
			}
		}
	}

	// 3. Local package cache
	if cached, err := pm.ListCachedVersions(pkg); err == nil && len(cached) > 0 {
		return cached
	}

	return nil
}

// QueryAvailableVersions queries local sources, and queries the remote registry only if AllowNetwork is explicitly enabled.
func (pm *PackageManager) QueryAvailableVersions(pkg string) ([]string, error) {
	if local := pm.QueryLocalVersions(pkg); len(local) > 0 {
		return local, nil
	}

	if pm != nil && pm.AllowNetwork && pm.RegistryURL != "" {
		client := pm.Client
		if client == nil {
			client = &http.Client{Timeout: 500 * time.Millisecond}
		}
		rc := NewRegistryClient(pm.RegistryURL, client)
		if vers, err := rc.GetAvailableVersions(pkg); err == nil && len(vers) > 0 {
			return vers, nil
		}
	}

	return nil, nil
}

// PackageMetadataProvider returns dependencies for a given package and version (for transitive solving).
type PackageMetadataProvider func(pkg, version string) (map[string]string, error)

// ResolveDependencies solves version constraints into deterministic concrete versions,
// supporting transitive dependencies, cycle detection, conflict detection, and deterministic ordering.
func (pm *PackageManager) ResolveDependencies(deps map[string]string) (map[string]string, error) {
	return pm.ResolveDependenciesWithProvider(deps, nil)
}

// VersionRegistryProvider queries the registry for all available versions of a package.
type VersionRegistryProvider func(pkg string) ([]string, error)

// SatisfiesAllConstraints returns true if a candidate version satisfies all constraints.
func SatisfiesAllConstraints(candidate string, constraints []string) bool {
	for _, c := range constraints {
		if !SatisfiesConstraint(candidate, c) {
			return false
		}
	}
	return true
}

// SelectHighestCompatibleVersion selects the highest semver-compatible version from a list of candidate versions.
func SelectHighestCompatibleVersion(candidates []string, constraints []string) (string, error) {
	var matching []string
	for _, cand := range candidates {
		if SatisfiesAllConstraints(cand, constraints) {
			matching = append(matching, cand)
		}
	}
	if len(matching) == 0 {
		return "", fmt.Errorf("no version satisfies constraints: %v", constraints)
	}

	// Sort matching versions descending (highest version first)
	sort.Slice(matching, func(i, j int) bool {
		vi, errI := ParseSemver(matching[i])
		vj, errJ := ParseSemver(matching[j])
		if errI != nil || errJ != nil {
			return matching[i] > matching[j]
		}
		return CompareSemver(vi, vj) > 0
	})

	return matching[0], nil
}

// ResolvedGraph represents the complete solved dependency graph.
type ResolvedGraph struct {
	Versions     map[string]string            // pkg -> resolved version
	Dependencies map[string]map[string]string // pkg -> (dep -> resolved version)
}

// ResolveDependencyGraph solves version constraints deterministically by querying
// available versions, selecting the highest compatible version, and resolving global transitive constraints.
// It guarantees zero implicit network access: if verProvider is provided, it is queried exclusively;
// otherwise only local/cache metadata is queried unless AllowNetwork is explicitly enabled.
func (pm *PackageManager) ResolveDependencyGraph(deps map[string]string, metaProvider PackageMetadataProvider, verProvider VersionRegistryProvider) (*ResolvedGraph, error) {
	graph := &ResolvedGraph{
		Versions:     make(map[string]string),
		Dependencies: make(map[string]map[string]string),
	}

	allConstraints := make(map[string][]string)
	directDepsMap := make(map[string]map[string]string)
	pkgOrder := make([]string, 0, len(deps))

	// Candidate discovery strategy:
	// 1. If verProvider is supplied, query verProvider exclusively (no implicit network fallback).
	// 2. Otherwise query local metadata from pm (AvailableVersions, registry/index.json, cache).
	// 3. Only if pm.AllowNetwork is explicitly true, query remote registry.
	resolveCandidates := func(pkg string) []string {
		if verProvider != nil {
			if vers, err := verProvider(pkg); err == nil && len(vers) > 0 {
				return vers
			}
			return nil
		}
		if pm != nil {
			if local := pm.QueryLocalVersions(pkg); len(local) > 0 {
				return local
			}
			if pm.AllowNetwork && pm.RegistryURL != "" {
				if vers, err := pm.QueryAvailableVersions(pkg); err == nil && len(vers) > 0 {
					return vers
				}
			}
		}
		return nil
	}

	// Step 1: Collect initial constraints
	for k := range deps {
		pkgOrder = append(pkgOrder, k)
	}
	sort.Strings(pkgOrder)

	visiting := make(map[string]bool)
	seenConstraints := make(map[string]map[string]bool)

	var collectConstraints func(pkg string, constraint string, path []string) error
	collectConstraints = func(pkg string, constraint string, path []string) error {
		if strings.TrimSpace(pkg) == "" {
			return nil
		}
		if visiting[pkg] {
			cyclePath := append(path, pkg)
			return fmt.Errorf("dependency cycle detected: %s", strings.Join(cyclePath, " -> "))
		}

		if seenConstraints[pkg] == nil {
			seenConstraints[pkg] = make(map[string]bool)
		}
		if seenConstraints[pkg][constraint] {
			return nil
		}
		seenConstraints[pkg][constraint] = true

		allConstraints[pkg] = append(allConstraints[pkg], constraint)

		// Discover candidates to traverse transitive dependencies: query available version set
		var candidateVer string
		availableVersions := resolveCandidates(pkg)

		if len(availableVersions) > 0 {
			if best, err := SelectHighestCompatibleVersion(availableVersions, allConstraints[pkg]); err == nil {
				candidateVer = best
			} else {
				return fmt.Errorf("no version of package %s in available version set satisfies constraints %v: %w", pkg, allConstraints[pkg], err)
			}
		} else {
			// Build candidate set from structured semver versions in constraints
			var candidatePool []string
			for _, c := range allConstraints[pkg] {
				if vr, err := ParseVersionRange(c); err == nil {
					for _, sc := range vr.Constraints {
						if sc.Op != OpAny {
							candidatePool = append(candidatePool, fmt.Sprintf("%d.%d.%d", sc.Version.Major, sc.Version.Minor, sc.Version.Patch))
						}
					}
				}
			}
			if len(candidatePool) == 0 {
				candidatePool = append(candidatePool, "1.0.0")
			}
			if best, err := SelectHighestCompatibleVersion(candidatePool, allConstraints[pkg]); err == nil {
				candidateVer = best
			} else {
				return fmt.Errorf("no version satisfies constraints for package %s: %v: %w", pkg, allConstraints[pkg], err)
			}
		}

		visiting[pkg] = true
		defer func() { visiting[pkg] = false }()

		if metaProvider != nil {
			subDeps, err := metaProvider(pkg, candidateVer)
			if err == nil && subDeps != nil {
				if directDepsMap[pkg] == nil {
					directDepsMap[pkg] = make(map[string]string)
				}
				for sk, sv := range subDeps {
					directDepsMap[pkg][sk] = sv
				}

				subKeys := make([]string, 0, len(subDeps))
				for sk := range subDeps {
					subKeys = append(subKeys, sk)
				}
				sort.Strings(subKeys)
				for _, sk := range subKeys {
					if err := collectConstraints(sk, subDeps[sk], append(path, pkg)); err != nil {
						return err
					}
				}
			}
		}
		return nil
	}

	for _, pkg := range pkgOrder {
		if err := collectConstraints(pkg, deps[pkg], nil); err != nil {
			return nil, err
		}
	}

	// Step 2: Global version selection: for each package, pick the highest version satisfying all collected constraints
	var allPkgs []string
	for p := range allConstraints {
		allPkgs = append(allPkgs, p)
	}
	sort.Strings(allPkgs)

	for _, pkg := range allPkgs {
		constraints := allConstraints[pkg]
		candidates := resolveCandidates(pkg)

		if len(candidates) > 0 {
			// Select highest compatible version strictly from available registry/cached versions
			bestVer, err := SelectHighestCompatibleVersion(candidates, constraints)
			if err != nil {
				return nil, fmt.Errorf("dependency conflict: no version of %s in available version set satisfies all constraints %v: %w", pkg, constraints, err)
			}
			graph.Versions[pkg] = bestVer
		} else {
			// Fallback to structured constraint versions only if no registry/cache versions were available
			var candidatePool []string
			for _, c := range constraints {
				if vr, err := ParseVersionRange(c); err == nil {
					for _, sc := range vr.Constraints {
						if sc.Op != OpAny {
							candidatePool = append(candidatePool, fmt.Sprintf("%d.%d.%d", sc.Version.Major, sc.Version.Minor, sc.Version.Patch))
						}
					}
				}
			}
			if len(candidatePool) == 0 {
				candidatePool = append(candidatePool, "1.0.0")
			}

			bestVer, err := SelectHighestCompatibleVersion(candidatePool, constraints)
			if err != nil {
				return nil, fmt.Errorf("dependency conflict for %s: %w", pkg, err)
			}
			graph.Versions[pkg] = bestVer
		}
	}

	// Map direct transitive dependencies to their resolved versions
	for pkg, subDeps := range directDepsMap {
		graph.Dependencies[pkg] = make(map[string]string)
		for subName := range subDeps {
			if resolvedVer, ok := graph.Versions[subName]; ok {
				graph.Dependencies[pkg][subName] = resolvedVer
			}
		}
	}

	return graph, nil
}

// ResolveDependenciesWithRegistry solves version constraints deterministically by querying
// available versions, selecting the highest compatible version, and resolving global transitive constraints.
func (pm *PackageManager) ResolveDependenciesWithRegistry(deps map[string]string, metaProvider PackageMetadataProvider, verProvider VersionRegistryProvider) (map[string]string, error) {
	graph, err := pm.ResolveDependencyGraph(deps, metaProvider, verProvider)
	if err != nil {
		return nil, err
	}
	return graph.Versions, nil
}

// ResolveDependenciesWithProvider solves version constraints with transitive dependencies,
// cycle detection, and conflict detection.
func (pm *PackageManager) ResolveDependenciesWithProvider(deps map[string]string, provider PackageMetadataProvider) (map[string]string, error) {
	return pm.ResolveDependenciesWithRegistry(deps, provider, nil)
}

func copyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		destPath := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(destPath, info.Mode())
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(destPath, data, info.Mode())
	})
}

// GenerateLockfile resolves the dependency tree and writes aethium.lock with verified real package integrity hashes.
func (pm *PackageManager) GenerateLockfile(manifest *PackageManifest) (*Lockfile, error) {
	graph, err := pm.ResolveDependencyGraph(manifest.Dependencies, nil, nil)
	if err != nil {
		return nil, fmt.Errorf("dependency resolution failed: %w", err)
	}

	lf := &Lockfile{
		Version:  1,
		Packages: make(map[string]LockfileEntry),
	}

	for pkg, resolvedVer := range graph.Versions {
		// Fetch package to obtain real content integrity
		cachedDir, checksum, err := pm.FetchPackageWithChecksum(pkg, resolvedVer, "")
		integrity := ""
		if err == nil && checksum != "" {
			integrity = "sha256-" + strings.TrimPrefix(checksum, "sha256-")
		} else {
			// Check if local cache has integrity recorded
			integPath := filepath.Join(cachedDir, ".integrity")
			if data, err := os.ReadFile(integPath); err == nil {
				integrity = "sha256-" + strings.TrimPrefix(strings.TrimSpace(string(data)), "sha256-")
			} else {
				return nil, fmt.Errorf("package integrity missing for %s@%s: real checksum required", pkg, resolvedVer)
			}
		}

		depsMap := make(map[string]string)
		if subDeps, ok := graph.Dependencies[pkg]; ok {
			for k, v := range subDeps {
				depsMap[k] = v
			}
		}

		lf.Packages[pkg] = LockfileEntry{
			Name:         pkg,
			Version:      resolvedVer,
			Resolved:     fmt.Sprintf("%s/packages/%s/%s", pm.RegistryURL, pkg, resolvedVer),
			Integrity:    integrity,
			Dependencies: depsMap,
		}
	}

	lockPath := filepath.Join(pm.RootDir, "aethium.lock")
	var sb strings.Builder
	sb.WriteString("# Aethium Lockfile - DO NOT EDIT MANUALLY\n")
	sb.WriteString(fmt.Sprintf("version = %d\n\n", lf.Version))

	pkgNames := make([]string, 0, len(lf.Packages))
	for name := range lf.Packages {
		pkgNames = append(pkgNames, name)
	}
	sort.Strings(pkgNames)

	for _, name := range pkgNames {
		entry := lf.Packages[name]
		sb.WriteString(fmt.Sprintf("[[packages]]\nname = \"%s\"\nversion = \"%s\"\nresolved = \"%s\"\nintegrity = \"%s\"\n",
			entry.Name, entry.Version, entry.Resolved, entry.Integrity))
		if len(entry.Dependencies) > 0 {
			sb.WriteString("[packages.dependencies]\n")
			subKeys := make([]string, 0, len(entry.Dependencies))
			for k := range entry.Dependencies {
				subKeys = append(subKeys, k)
			}
			sort.Strings(subKeys)
			for _, k := range subKeys {
				sb.WriteString(fmt.Sprintf("%s = \"%s\"\n", k, entry.Dependencies[k]))
			}
		}
		sb.WriteString("\n")
	}

	err = os.WriteFile(lockPath, []byte(sb.String()), 0644)
	return lf, err
}

// FetchPackage retrieves a package with integrity verification and download retry handling.
func (pm *PackageManager) FetchPackage(pkg, version string) (string, error) {
	dir, _, err := pm.FetchPackageWithChecksum(pkg, version, "")
	return dir, err
}

// FetchPackageWithChecksum retrieves a package verifying against an expected checksum.
func (pm *PackageManager) FetchPackageWithChecksum(pkg, version, expectedChecksum string) (string, string, error) {
	_ = os.MkdirAll(pm.CacheDir, 0755)
	cachePkgDir := filepath.Join(pm.CacheDir, fmt.Sprintf("%s@%s", pkg, version))
	_ = os.MkdirAll(cachePkgDir, 0755)

	cachedInit := filepath.Join(cachePkgDir, "__init__.aeth")
	integFile := filepath.Join(cachePkgDir, ".integrity")

	// Check if already in cache with verified integrity
	if _, err := os.Stat(cachedInit); err == nil {
		if savedInteg, err := os.ReadFile(integFile); err == nil {
			cachedHash := strings.TrimSpace(string(savedInteg))
			if expectedChecksum == "" || cachedHash == expectedChecksum || strings.TrimPrefix(cachedHash, "sha256-") == strings.TrimPrefix(expectedChecksum, "sha256-") {
				return cachePkgDir, cachedHash, nil
			}
		}
	}

	// Real package download from registry with retry logic
	var lastErr error
	client := pm.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	rc := NewRegistryClient(pm.RegistryURL, client)

	data, realChecksum, err := rc.DownloadPackage(pkg, version)
	if err == nil && len(data) > 0 {
		// Pre-extraction checksum verification
		if expectedChecksum != "" {
			expectedClean := strings.TrimPrefix(expectedChecksum, "sha256-")
			if realChecksum != expectedClean {
				return "", "", fmt.Errorf("integrity checksum mismatch for %s@%s: expected %s, got %s", pkg, version, expectedChecksum, realChecksum)
			}
		}

		// Stage extraction into an isolated temporary directory first
		stagingDir, err := os.MkdirTemp(pm.CacheDir, fmt.Sprintf(".staging-%s-%s-*", pkg, version))
		if err != nil {
			return "", "", fmt.Errorf("failed to create staging directory: %w", err)
		}
		defer os.RemoveAll(stagingDir) // Prevent partial or corrupted cache on failure

		// Check if data is a zip archive (magic bytes PK 0x03 0x04)
		if len(data) >= 4 && data[0] == 0x50 && data[1] == 0x4b && data[2] == 0x03 && data[3] == 0x04 {
			if err := ExtractZip(data, stagingDir); err != nil {
				return "", "", fmt.Errorf("archive extraction failed for %s@%s: %w", pkg, version, err)
			}
		} else {
			// Raw single-file package
			stagingInit := filepath.Join(stagingDir, "__init__.aeth")
			if err := os.WriteFile(stagingInit, data, 0644); err != nil {
				return "", "", err
			}
		}

		// Validate package structure and metadata before committing to cache
		if err := ValidatePackageStructure(stagingDir); err != nil {
			return "", "", fmt.Errorf("package structure validation failed for %s@%s: %w", pkg, version, err)
		}
		if err := ValidatePackageMetadata(stagingDir, pkg); err != nil {
			return "", "", fmt.Errorf("package metadata validation failed for %s@%s: %w", pkg, version, err)
		}

		// Transactionally move verified package from staging into final cache directory
		if err := commitStagedPackage(stagingDir, cachePkgDir, integFile, realChecksum); err != nil {
			return "", "", err
		}

		return cachePkgDir, "sha256-" + realChecksum, nil
	}

	lastErr = err

	// If local package already exists in cache, use it
	if _, err := os.Stat(cachedInit); err == nil {
		return cachePkgDir, "", nil
	}

	if strings.Contains(pm.RegistryURL, "pkg.aethium.org") {
		return "", "", fmt.Errorf("failed to fetch package %s@%s: package registry %q is unreachable or not yet available (%v). Note: the default public registry (https://pkg.aethium.org) is not yet active. You can install local packages from cache or specify a custom registry URL", pkg, version, pm.RegistryURL, lastErr)
	}

	return "", "", fmt.Errorf("failed to fetch package %s@%s: %v", pkg, version, lastErr)
}

// commitStagedPackage transactionally commits a verified package from stagingDir to cachePkgDir.
// If cachePkgDir already exists, it is preserved in an isolated backup until the new package is fully committed.
// On any error (rename failure, fallback copy failure, or integrity write failure), the existing package is restored intact.
func commitStagedPackage(stagingDir, cachePkgDir, integFile, realChecksum string) error {
	parentDir := filepath.Dir(cachePkgDir)
	if err := os.MkdirAll(parentDir, 0755); err != nil {
		return fmt.Errorf("failed to create cache parent directory: %w", err)
	}

	var backupDir string
	hasExisting := false
	if _, err := os.Stat(cachePkgDir); err == nil {
		hasExisting = true
		// Create backup directory path in the same parent directory to allow fast atomic rename
		tmpBackup, err := os.MkdirTemp(parentDir, fmt.Sprintf(".backup-%s-*", filepath.Base(cachePkgDir)))
		if err != nil {
			return fmt.Errorf("failed to create temporary backup directory: %w", err)
		}
		_ = os.Remove(tmpBackup) // remove empty placeholder so we can rename
		if err := os.Rename(cachePkgDir, tmpBackup); err != nil {
			return fmt.Errorf("failed to preserve existing package: %w", err)
		}
		backupDir = tmpBackup
	}

	rollback := func() {
		_ = os.RemoveAll(cachePkgDir)
		if hasExisting && backupDir != "" {
			if rbErr := os.Rename(backupDir, cachePkgDir); rbErr != nil {
				_ = copyDir(backupDir, cachePkgDir)
				_ = os.RemoveAll(backupDir)
			}
		}
	}

	// Attempt atomic rename
	if err := os.Rename(stagingDir, cachePkgDir); err != nil {
		// Fallback copy if cross-device link occurs
		// Copy into an isolated temporary directory first to prevent leaving partial files on failure
		tempCommitDir, tempErr := os.MkdirTemp(parentDir, fmt.Sprintf(".commit-%s-*", filepath.Base(cachePkgDir)))
		if tempErr != nil {
			rollback()
			return fmt.Errorf("failed to create temporary commit directory: %w", tempErr)
		}

		if copyErr := copyDir(stagingDir, tempCommitDir); copyErr != nil {
			_ = os.RemoveAll(tempCommitDir)
			rollback()
			return fmt.Errorf("failed to copy package from staging into cache: %w", copyErr)
		}

		if renErr := os.Rename(tempCommitDir, cachePkgDir); renErr != nil {
			_ = os.RemoveAll(tempCommitDir)
			rollback()
			return fmt.Errorf("failed to commit package into cache: %w", renErr)
		}
	}

	// Write integrity checksum file
	if err := os.WriteFile(integFile, []byte("sha256-"+realChecksum), 0644); err != nil {
		rollback()
		return fmt.Errorf("failed to write package integrity file: %w", err)
	}

	// Successfully committed! Clean up backup if present and verify cleanup
	if hasExisting && backupDir != "" {
		if cleanupErr := os.RemoveAll(backupDir); cleanupErr != nil {
			return fmt.Errorf("warning: committed new package but failed to remove temporary backup %s: %w", backupDir, cleanupErr)
		}
	}

	return nil
}

// copyInstalledPackage copies all files from cachedDir to pkgTargetDir, creating directories and propagating any filesystem errors.
func copyInstalledPackage(cachedDir, pkgTargetDir string) error {
	if err := os.MkdirAll(pkgTargetDir, 0755); err != nil {
		return fmt.Errorf("failed creating target directory %s: %w", pkgTargetDir, err)
	}
	entries, err := os.ReadDir(cachedDir)
	if err != nil {
		return fmt.Errorf("failed reading cached package directory %s: %w", cachedDir, err)
	}
	for _, e := range entries {
		if e.Name() == ".integrity" {
			continue
		}
		src := filepath.Join(cachedDir, e.Name())
		dst := filepath.Join(pkgTargetDir, e.Name())
		if e.IsDir() {
			if err := copyInstalledPackage(src, dst); err != nil {
				return err
			}
			continue
		}
		data, err := os.ReadFile(src)
		if err != nil {
			return fmt.Errorf("failed reading package file %s: %w", src, err)
		}
		if err := os.WriteFile(dst, data, 0644); err != nil {
			return fmt.Errorf("failed writing package file %s: %w", dst, err)
		}
	}
	return nil
}

// InstallFromLockfile installs packages strictly according to aethium.lock.
func (pm *PackageManager) InstallFromLockfile(lockPath string) error {
	file, err := os.Open(lockPath)
	if err != nil {
		return fmt.Errorf("failed to read lockfile: %w", err)
	}
	defer file.Close()

	var currentPkg, currentVer, currentInteg string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "name =") {
			parts := strings.Split(line, "\"")
			if len(parts) >= 2 {
				currentPkg = parts[1]
			}
		} else if strings.HasPrefix(line, "version =") {
			parts := strings.Split(line, "\"")
			if len(parts) >= 2 {
				currentVer = parts[1]
			}
		} else if strings.HasPrefix(line, "integrity =") {
			parts := strings.Split(line, "\"")
			if len(parts) >= 2 {
				currentInteg = parts[1]
			}
		} else if line == "" && currentPkg != "" && currentVer != "" {
			if currentInteg == "" {
				return fmt.Errorf("missing required integrity checksum in lockfile for %s@%s", currentPkg, currentVer)
			}
			cachedDir, actualInteg, err := pm.FetchPackageWithChecksum(currentPkg, currentVer, currentInteg)
			if err != nil {
				return fmt.Errorf("failed installing locked package %s@%s: %w", currentPkg, currentVer, err)
			}
			if actualInteg != "" && strings.TrimPrefix(actualInteg, "sha256-") != strings.TrimPrefix(currentInteg, "sha256-") {
				return fmt.Errorf("package verification failed for %s@%s: integrity mismatch (expected %s, got %s)", currentPkg, currentVer, currentInteg, actualInteg)
			}
			pkgTargetDir := filepath.Join(pm.PackagesDir, currentPkg)
			if err := copyInstalledPackage(cachedDir, pkgTargetDir); err != nil {
				return fmt.Errorf("failed installing locked package %s@%s: %w", currentPkg, currentVer, err)
			}
			currentPkg, currentVer, currentInteg = "", "", ""
		}
	}
	if currentPkg != "" && currentVer != "" {
		if currentInteg == "" {
			return fmt.Errorf("missing required integrity checksum in lockfile for %s@%s", currentPkg, currentVer)
		}
		cachedDir, actualInteg, err := pm.FetchPackageWithChecksum(currentPkg, currentVer, currentInteg)
		if err != nil {
			return fmt.Errorf("failed installing locked package %s@%s: %w", currentPkg, currentVer, err)
		}
		if actualInteg != "" && strings.TrimPrefix(actualInteg, "sha256-") != strings.TrimPrefix(currentInteg, "sha256-") {
			return fmt.Errorf("package verification failed for %s@%s: integrity mismatch (expected %s, got %s)", currentPkg, currentVer, currentInteg, actualInteg)
		}
		pkgTargetDir := filepath.Join(pm.PackagesDir, currentPkg)
		if err := copyInstalledPackage(cachedDir, pkgTargetDir); err != nil {
			return fmt.Errorf("failed installing locked package %s@%s: %w", currentPkg, currentVer, err)
		}
	}
	return nil
}

// PublishToRegistry publishes a package distribution bundle to a remote or local registry endpoint.
func (pm *PackageManager) PublishToRegistry(manifest *PackageManifest, registryURL string) (string, error) {
	bundlePath, err := pm.Publish(manifest)
	if err != nil {
		return "", err
	}
	if registryURL == "" {
		registryURL = pm.RegistryURL
	}

	if strings.HasPrefix(registryURL, "http") && pm.Client != nil {
		data, err := os.ReadFile(bundlePath)
		if err != nil {
			return bundlePath, err
		}
		pubURL := fmt.Sprintf("%s/api/v1/publish", registryURL)
		resp, err := pm.Client.Post(pubURL, "application/octet-stream", bytes.NewReader(data))
		if err != nil {
			return bundlePath, fmt.Errorf("registry publish failed: %w", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
			return bundlePath, fmt.Errorf("registry returned status %d", resp.StatusCode)
		}
	}

	return bundlePath, nil
}

// Install resolves and populates the package cache and local .aethium_packages directory.
// If a lockfile already exists, it verifies integrity and performs a reproducible installation.
func (pm *PackageManager) Install(manifest *PackageManifest) error {
	if err := os.MkdirAll(pm.PackagesDir, 0755); err != nil {
		return err
	}

	lockPath := filepath.Join(pm.RootDir, "aethium.lock")
	if _, err := os.Stat(lockPath); err == nil && len(manifest.Dependencies) > 0 {
		// Strictly enforce reproducible lockfile install when lockfile exists
		return pm.InstallFromLockfile(lockPath)
	}

	lf, err := pm.GenerateLockfile(manifest)
	if err != nil {
		return err
	}

	for pkg, entry := range lf.Packages {
		cachedDir, _, err := pm.FetchPackageWithChecksum(pkg, entry.Version, entry.Integrity)
		if err != nil {
			return fmt.Errorf("failed fetching package %s: %w", pkg, err)
		}

		pkgTargetDir := filepath.Join(pm.PackagesDir, pkg)
		if err := copyInstalledPackage(cachedDir, pkgTargetDir); err != nil {
			return fmt.Errorf("failed installing package %s: %w", pkg, err)
		}
	}

	return nil
}

// Publish builds a package distribution zip archive bundle for submission.
func (pm *PackageManager) Publish(manifest *PackageManifest) (string, error) {
	if manifest.Name == "" || manifest.Version == "" {
		return "", fmt.Errorf("cannot publish package: missing name or version in manifest")
	}
	bundleName := fmt.Sprintf("%s-%s.aethpkg", manifest.Name, manifest.Version)
	bundlePath := filepath.Join(pm.RootDir, bundleName)

	buf := new(bytes.Buffer)
	w := zip.NewWriter(buf)

	// Add manifest
	manifestData, err := json.MarshalIndent(manifest, "", "  ")
	if err == nil {
		if f, err := w.Create("aethium.json"); err == nil {
			_, _ = f.Write(manifestData)
		}
	}

	// Add .aeth files from root directory
	entries, _ := os.ReadDir(pm.RootDir)
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".aeth") {
			data, err := os.ReadFile(filepath.Join(pm.RootDir, e.Name()))
			if err == nil {
				if f, err := w.Create(e.Name()); err == nil {
					_, _ = f.Write(data)
				}
			}
		}
	}

	if err := w.Close(); err != nil {
		return "", err
	}

	return bundlePath, os.WriteFile(bundlePath, buf.Bytes(), 0644)
}
