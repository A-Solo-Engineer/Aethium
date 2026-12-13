package config

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// RuntimeMode represents the selected execution runtime mode.
type RuntimeMode string

const (
	RuntimeModeInterpreter RuntimeMode = "interpreter"
	RuntimeModeJIT         RuntimeMode = "jit"
)

// ConfigSource identifies where the effective configuration was derived from.
type ConfigSource string

const (
	SourceDefault     ConfigSource = "default"
	SourceProjectFile ConfigSource = "project file"
	SourceCLIFlag     ConfigSource = "cli flag"
)

// ResolvedConfig holds the resolved runtime configuration and its origin.
type ResolvedConfig struct {
	Mode         RuntimeMode
	Source       ConfigSource
	SourceDetail string
	ConfigPath   string
	JITAvailable bool
}

// JITSupportedFor reports whether the given OS and architecture support native JIT execution.
func JITSupportedFor(goos, goarch string) bool {
	if goos == "windows" {
		return false // Windows uses MS x64 calling convention with shadow stack; safely deopts to interpreter
	}
	if (goos == "linux" || goos == "darwin") && (goarch == "amd64" || goarch == "arm64") {
		return true
	}
	return false
}

// JITSupported reports whether the current host OS and architecture support native JIT execution.
func JITSupported() bool {
	return JITSupportedFor(runtime.GOOS, runtime.GOARCH)
}

// JITPlatformNote returns a descriptive note about platform JIT support.
func JITPlatformNote(goos, goarch string) string {
	if JITSupportedFor(goos, goarch) {
		return fmt.Sprintf("native JIT execution is supported on %s/%s", goos, goarch)
	}
	if goos == "windows" {
		return "native JIT execution is unavailable on windows (interpreter fallback)"
	}
	return fmt.Sprintf("native JIT execution is unavailable on %s/%s (requires linux/darwin on amd64/arm64)", goos, goarch)
}

// FindConfigFile searches for aethium.toml starting from startDir and walking upwards.
func FindConfigFile(startDir string) (string, error) {
	if startDir == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		startDir = cwd
	}

	abs, err := filepath.Abs(startDir)
	if err != nil {
		return "", err
	}

	dir := abs
	for {
		candidate := filepath.Join(dir, "aethium.toml")
		info, err := os.Stat(candidate)
		if err == nil && !info.IsDir() {
			return candidate, nil
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}

	return "", nil
}

// ParseRuntimeConfig reads aethium.toml and extracts the [runtime].jit setting.
// Returns (nil, nil) if [runtime] or jit is not present.
// Rejects malformed syntax, invalid headers, duplicate keys, and invalid types.
func ParseRuntimeConfig(filePath string) (*bool, error) {
	if filePath == "" {
		return nil, nil
	}

	content, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("configuration file error for '%s': %w", filePath, err)
	}

	scanner := bufio.NewScanner(strings.NewReader(string(content)))
	currentSection := ""
	var jitVal *bool
	seenJITKey := false
	seenSections := make(map[string]bool)
	lineNum := 0

	for scanner.Scan() {
		lineNum++
		rawLine := scanner.Text()
		line := strings.TrimSpace(rawLine)

		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		// Section header
		if strings.HasPrefix(line, "[") {
			if !strings.HasSuffix(line, "]") {
				return nil, fmt.Errorf("malformed TOML in %s: unclosed section header on line %d: %s", filePath, lineNum, line)
			}
			if strings.HasPrefix(line, "[[") || strings.HasSuffix(line, "]]") {
				return nil, fmt.Errorf("malformed TOML in %s: array of tables '[[' is not supported on line %d: %s", filePath, lineNum, line)
			}
			sec := strings.Trim(line, "[]")
			sec = strings.TrimSpace(sec)
			if sec == "" {
				return nil, fmt.Errorf("malformed TOML in %s: empty section header on line %d", filePath, lineNum)
			}
			// Check for spaces inside section name or invalid characters
			if strings.ContainsAny(sec, " \t\r\n\"'") {
				return nil, fmt.Errorf("malformed TOML in %s: invalid section name on line %d: %s", filePath, lineNum, sec)
			}
			if seenSections[sec] {
				return nil, fmt.Errorf("malformed TOML in %s: duplicate section '[%s]' on line %d", filePath, sec, lineNum)
			}
			seenSections[sec] = true
			currentSection = sec
			continue
		}

		// Key-value pair
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("malformed TOML in %s: expected key = value on line %d: %s", filePath, lineNum, line)
		}

		key := strings.TrimSpace(parts[0])
		val := strings.TrimSpace(parts[1])

		if key == "" {
			return nil, fmt.Errorf("malformed TOML in %s: empty key name on line %d", filePath, lineNum)
		}
		if strings.ContainsAny(key, " \t\r\n\"'") {
			return nil, fmt.Errorf("malformed TOML in %s: invalid key name on line %d: %s", filePath, lineNum, key)
		}

		// Strip inline comments if any
		if idx := strings.Index(val, "#"); idx != -1 {
			val = strings.TrimSpace(val[:idx])
		}

		if val == "" {
			return nil, fmt.Errorf("malformed TOML in %s: empty value for key '%s' on line %d", filePath, key, lineNum)
		}

		if currentSection == "runtime" {
			if key != "jit" {
				return nil, fmt.Errorf("unknown key '%s' in section [runtime] in %s on line %d", key, filePath, lineNum)
			}
			if seenJITKey {
				return nil, fmt.Errorf("malformed TOML in %s: duplicate key 'runtime.jit' on line %d", filePath, lineNum)
			}
			seenJITKey = true

			switch strings.ToLower(val) {
			case "true":
				b := true
				jitVal = &b
			case "false":
				b := false
				jitVal = &b
			default:
				return nil, fmt.Errorf("invalid type for [runtime].jit in %s (line %d): expected boolean (true/false), got: %s", filePath, lineNum, val)
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading configuration in %s: %w", filePath, err)
	}

	return jitVal, nil
}

// ResolveRuntimeConfig evaluates configuration precedence:
// 1. Explicit CLI flag (--jit / --no-jit)
// 2. Project aethium.toml ([runtime] jit = true/false)
// 3. Default interpreter (jit = false)
func ResolveRuntimeConfig(cliJIT *bool, cliNoJIT bool, startDir string) (*ResolvedConfig, error) {
	if cliJIT != nil && *cliJIT && cliNoJIT {
		return nil, fmt.Errorf("conflicting runtime flags: cannot specify both --jit and --no-jit")
	}

	cfgPath, err := FindConfigFile(startDir)
	if err != nil {
		return nil, err
	}

	// 1. CLI Flag Precedence
	if cliJIT != nil && *cliJIT {
		return &ResolvedConfig{
			Mode:         RuntimeModeJIT,
			Source:       SourceCLIFlag,
			SourceDetail: "cli flag (--jit)",
			ConfigPath:   cfgPath,
			JITAvailable: JITSupported(),
		}, nil
	}

	if cliNoJIT || (cliJIT != nil && !*cliJIT) {
		return &ResolvedConfig{
			Mode:         RuntimeModeInterpreter,
			Source:       SourceCLIFlag,
			SourceDetail: "cli flag (--no-jit)",
			ConfigPath:   cfgPath,
			JITAvailable: JITSupported(),
		}, nil
	}

	// 2. Project aethium.toml Precedence
	if cfgPath != "" {
		fileJIT, err := ParseRuntimeConfig(cfgPath)
		if err != nil {
			return nil, err
		}
		if fileJIT != nil {
			if *fileJIT {
				return &ResolvedConfig{
					Mode:         RuntimeModeJIT,
					Source:       SourceProjectFile,
					SourceDetail: fmt.Sprintf("project file (%s)", cfgPath),
					ConfigPath:   cfgPath,
					JITAvailable: JITSupported(),
				}, nil
			}
			return &ResolvedConfig{
				Mode:         RuntimeModeInterpreter,
				Source:       SourceProjectFile,
				SourceDetail: fmt.Sprintf("project file (%s)", cfgPath),
				ConfigPath:   cfgPath,
				JITAvailable: JITSupported(),
			}, nil
		}
	}

	// 3. Default: JIT when the platform supports it, interpreter otherwise.
	// The JIT is the documented default runtime; falling back to the interpreter
	// silently made every CLI run ~8x slower on numeric loops.
	if JITSupported() {
		return &ResolvedConfig{
			Mode:         RuntimeModeJIT,
			Source:       SourceDefault,
			SourceDetail: "default (jit)",
			ConfigPath:   cfgPath,
			JITAvailable: true,
		}, nil
	}
	return &ResolvedConfig{
		Mode:         RuntimeModeInterpreter,
		Source:       SourceDefault,
		SourceDetail: "default (interpreter; JIT unavailable on this platform)",
		ConfigPath:   cfgPath,
		JITAvailable: false,
	}, nil
}

// FormatConfigShow formats the configuration inspection output for the CLI.
func FormatConfigShow(rc *ResolvedConfig) string {
	cfgDisplay := "(none)"
	if rc.ConfigPath != "" {
		cfgDisplay = rc.ConfigPath
	}
	modeDisplay := string(rc.Mode)
	if rc.Mode == RuntimeModeJIT && !rc.JITAvailable {
		modeDisplay = fmt.Sprintf("jit (unavailable on %s/%s; runs via interpreter)", runtime.GOOS, runtime.GOARCH)
	}
	platformNote := JITPlatformNote(runtime.GOOS, runtime.GOARCH)
	return fmt.Sprintf("Runtime Mode:   %s\nSource:         %s\nConfig File:    %s\nJIT Available:  %t\nPlatform Note:  %s\n",
		modeDisplay, rc.SourceDetail, cfgDisplay, rc.JITAvailable, platformNote)
}
