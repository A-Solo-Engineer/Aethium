package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"aethium/pkg/config"
)

func boolPtr(b bool) *bool {
	return &b
}

func TestResolveRuntimePrecedence(t *testing.T) {
	tmpDir := t.TempDir()

	// 1. Missing TOML, No CLI Flag -> Default JIT (interpreter only when unsupported)
	rc, err := config.ResolveRuntimeConfig(nil, false, tmpDir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	wantDefault := config.RuntimeModeJIT
	if !config.JITSupported() {
		wantDefault = config.RuntimeModeInterpreter
	}
	if rc.Mode != wantDefault || rc.Source != config.SourceDefault {
		t.Fatalf("expected default %s, got: %+v", wantDefault, rc)
	}

	// 2. TOML jit = true, No CLI Flag -> JIT via Project File
	tomlPath := filepath.Join(tmpDir, "aethium.toml")
	if err := os.WriteFile(tomlPath, []byte("[runtime]\njit = true\n"), 0644); err != nil {
		t.Fatalf("failed to write toml: %v", err)
	}

	rc, err = config.ResolveRuntimeConfig(nil, false, tmpDir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rc.Mode != config.RuntimeModeJIT || rc.Source != config.SourceProjectFile {
		t.Fatalf("expected JIT from project file, got: %+v", rc)
	}

	// 3. TOML jit = true, CLI --no-jit -> Interpreter via CLI Flag
	rc, err = config.ResolveRuntimeConfig(nil, true, tmpDir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rc.Mode != config.RuntimeModeInterpreter || rc.Source != config.SourceCLIFlag {
		t.Fatalf("expected Interpreter from CLI override, got: %+v", rc)
	}

	// 4. TOML jit = false, CLI --jit -> JIT via CLI Flag
	if err := os.WriteFile(tomlPath, []byte("[runtime]\njit = false\n"), 0644); err != nil {
		t.Fatalf("failed to write toml: %v", err)
	}

	rc, err = config.ResolveRuntimeConfig(boolPtr(true), false, tmpDir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rc.Mode != config.RuntimeModeJIT || rc.Source != config.SourceCLIFlag {
		t.Fatalf("expected JIT from CLI override, got: %+v", rc)
	}

	// 5. TOML jit = false, No CLI Flag -> Interpreter via Project File
	rc, err = config.ResolveRuntimeConfig(nil, false, tmpDir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rc.Mode != config.RuntimeModeInterpreter || rc.Source != config.SourceProjectFile {
		t.Fatalf("expected Interpreter from project file, got: %+v", rc)
	}
}

func TestConflictingCLIFlags(t *testing.T) {
	tmpDir := t.TempDir()
	_, err := config.ResolveRuntimeConfig(boolPtr(true), true, tmpDir)
	if err == nil || !strings.Contains(err.Error(), "conflicting") {
		t.Fatalf("expected error for conflicting --jit and --no-jit flags, got: %v", err)
	}
}

func TestInvalidTOMLTypes(t *testing.T) {
	tmpDir := t.TempDir()
	tomlPath := filepath.Join(tmpDir, "aethium.toml")

	// Invalid non-boolean value
	if err := os.WriteFile(tomlPath, []byte("[runtime]\njit = \"enabled\"\n"), 0644); err != nil {
		t.Fatalf("failed to write toml: %v", err)
	}

	_, err := config.ResolveRuntimeConfig(nil, false, tmpDir)
	if err == nil || !strings.Contains(err.Error(), "expected boolean") {
		t.Fatalf("expected invalid type error, got: %v", err)
	}

	// Malformed TOML syntax
	if err := os.WriteFile(tomlPath, []byte("[runtime\njit = true\n"), 0644); err != nil {
		t.Fatalf("failed to write toml: %v", err)
	}

	_, err = config.ResolveRuntimeConfig(nil, false, tmpDir)
	if err == nil || !strings.Contains(err.Error(), "malformed TOML") {
		t.Fatalf("expected malformed syntax error, got: %v", err)
	}
}

func TestDirectoryDiscovery(t *testing.T) {
	tmpDir := t.TempDir()
	subDir := filepath.Join(tmpDir, "sub", "project", "src")
	if err := os.MkdirAll(subDir, 0755); err != nil {
		t.Fatalf("failed to create subDir: %v", err)
	}

	tomlPath := filepath.Join(tmpDir, "aethium.toml")
	if err := os.WriteFile(tomlPath, []byte("[runtime]\njit = true\n"), 0644); err != nil {
		t.Fatalf("failed to write toml: %v", err)
	}

	// Resolving from deeply nested subDir must discover root aethium.toml
	rc, err := config.ResolveRuntimeConfig(nil, false, subDir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rc.Mode != config.RuntimeModeJIT || rc.ConfigPath != tomlPath {
		t.Fatalf("failed to discover parent aethium.toml from subdirectory: %+v", rc)
	}
}

func TestFormatConfigShow(t *testing.T) {
	rc := &config.ResolvedConfig{
		Mode:         config.RuntimeModeJIT,
		Source:       config.SourceCLIFlag,
		SourceDetail: "cli flag (--jit)",
		ConfigPath:   "/path/to/aethium.toml",
		JITAvailable: true,
	}
	out := config.FormatConfigShow(rc)
	if !strings.Contains(out, "Runtime Mode:   jit") || !strings.Contains(out, "JIT Available:  true") {
		t.Fatalf("unexpected format output: %s", out)
	}

	rcUnavailable := &config.ResolvedConfig{
		Mode:         config.RuntimeModeJIT,
		Source:       config.SourceProjectFile,
		SourceDetail: "project file (/path/to/aethium.toml)",
		ConfigPath:   "/path/to/aethium.toml",
		JITAvailable: false,
	}
	outUnavail := config.FormatConfigShow(rcUnavailable)
	if !strings.Contains(outUnavail, "JIT Available:  false") || !strings.Contains(outUnavail, "Platform Note:") {
		t.Fatalf("unexpected format output for unavailable JIT: %s", outUnavail)
	}
}

func TestHardenTOMLParsing(t *testing.T) {
	tmpDir := t.TempDir()

	// 1. Duplicate jit key in [runtime]
	dupKeyPath := filepath.Join(tmpDir, "dup_key.toml")
	if err := os.WriteFile(dupKeyPath, []byte("[runtime]\njit = true\njit = false\n"), 0644); err != nil {
		t.Fatal(err)
	}
	_, err := config.ParseRuntimeConfig(dupKeyPath)
	if err == nil || !strings.Contains(err.Error(), "duplicate key") {
		t.Fatalf("expected duplicate key error, got: %v", err)
	}

	// 2. Duplicate section header
	dupSecPath := filepath.Join(tmpDir, "dup_sec.toml")
	if err := os.WriteFile(dupSecPath, []byte("[runtime]\njit = true\n[runtime]\njit = false\n"), 0644); err != nil {
		t.Fatal(err)
	}
	_, err = config.ParseRuntimeConfig(dupSecPath)
	if err == nil || !strings.Contains(err.Error(), "duplicate section") {
		t.Fatalf("expected duplicate section error, got: %v", err)
	}

	// 3. Array of tables [[table]] unsupported
	arrayTablePath := filepath.Join(tmpDir, "array_table.toml")
	if err := os.WriteFile(arrayTablePath, []byte("[[runtime]]\njit = true\n"), 0644); err != nil {
		t.Fatal(err)
	}
	_, err = config.ParseRuntimeConfig(arrayTablePath)
	if err == nil || !strings.Contains(err.Error(), "array of tables") {
		t.Fatalf("expected array of tables error, got: %v", err)
	}

	// 4. Empty value
	emptyValPath := filepath.Join(tmpDir, "empty_val.toml")
	if err := os.WriteFile(emptyValPath, []byte("[runtime]\njit =\n"), 0644); err != nil {
		t.Fatal(err)
	}
	_, err = config.ParseRuntimeConfig(emptyValPath)
	if err == nil || !strings.Contains(err.Error(), "empty value") {
		t.Fatalf("expected empty value error, got: %v", err)
	}

	// 5. Unknown key in [runtime]
	unknownKeyPath := filepath.Join(tmpDir, "unknown_key.toml")
	if err := os.WriteFile(unknownKeyPath, []byte("[runtime]\nunknown_opt = true\n"), 0644); err != nil {
		t.Fatal(err)
	}
	_, err = config.ParseRuntimeConfig(unknownKeyPath)
	if err == nil || !strings.Contains(err.Error(), "unknown key") {
		t.Fatalf("expected unknown key error, got: %v", err)
	}

	// 6. Wrong value type (integer or string instead of bool)
	wrongTypePath := filepath.Join(tmpDir, "wrong_type.toml")
	if err := os.WriteFile(wrongTypePath, []byte("[runtime]\njit = 123\n"), 0644); err != nil {
		t.Fatal(err)
	}
	_, err = config.ParseRuntimeConfig(wrongTypePath)
	if err == nil || !strings.Contains(err.Error(), "invalid type") {
		t.Fatalf("expected invalid type error, got: %v", err)
	}

	// 7. Empty file (should succeed with nil jitVal)
	emptyFilePath := filepath.Join(tmpDir, "empty.toml")
	if err := os.WriteFile(emptyFilePath, []byte(""), 0644); err != nil {
		t.Fatal(err)
	}
	val, err := config.ParseRuntimeConfig(emptyFilePath)
	if err != nil {
		t.Fatalf("expected empty file to parse without error, got: %v", err)
	}
	if val != nil {
		t.Fatalf("expected nil for empty file, got: %v", val)
	}

	// 8. Missing file (should return error)
	missingFilePath := filepath.Join(tmpDir, "non_existent.toml")
	_, err = config.ParseRuntimeConfig(missingFilePath)
	if err == nil {
		t.Fatalf("expected error for non-existent file, got nil")
	}

	// 9. Unclosed section header
	unclosedPath := filepath.Join(tmpDir, "unclosed.toml")
	if err := os.WriteFile(unclosedPath, []byte("[runtime\njit = true\n"), 0644); err != nil {
		t.Fatal(err)
	}
	_, err = config.ParseRuntimeConfig(unclosedPath)
	if err == nil || !strings.Contains(err.Error(), "unclosed section header") {
		t.Fatalf("expected unclosed section header error, got: %v", err)
	}
}

func TestJITPlatformAvailability(t *testing.T) {
	if config.JITSupportedFor("windows", "amd64") {
		t.Errorf("expected windows/amd64 to be unsupported for native JIT (should deopt)")
	}
	if config.JITSupportedFor("windows", "arm64") {
		t.Errorf("expected windows/arm64 to be unsupported for native JIT")
	}
	if !config.JITSupportedFor("linux", "amd64") {
		t.Errorf("expected linux/amd64 to be supported for native JIT")
	}
	if !config.JITSupportedFor("darwin", "arm64") {
		t.Errorf("expected darwin/arm64 to be supported for native JIT")
	}
	if config.JITSupportedFor("linux", "386") {
		t.Errorf("expected linux/386 to be unsupported for native JIT")
	}
}
