package stdlib

import (
	"testing"
)

func TestStdlibModuleLoading(t *testing.T) {
	mods := LoadModules()
	expected := []string{"math", "json", "os", "sys", "time", "re", "random", "io", "pathlib", "collections"}
	for _, name := range expected {
		if _, exists := mods[name]; !exists {
			t.Errorf("expected stdlib module %s to be registered", name)
		}
	}
}

func TestSandboxPolicies(t *testing.T) {
	SetSandboxPolicy(false, false, false, false)

	if err := CheckSubprocessAllowed(); err == nil {
		t.Errorf("expected subprocess to be forbidden")
	}
	if err := CheckNetworkAllowed(); err == nil {
		t.Errorf("expected network to be forbidden")
	}
	if err := CheckFilesystemAllowed(); err == nil {
		t.Errorf("expected filesystem to be forbidden")
	}
	if err := CheckEnvAllowed(); err == nil {
		t.Errorf("expected env to be forbidden")
	}

	// Reset to defaults
	SetSandboxPolicy(true, true, true, true)
	if err := CheckFilesystemAllowed(); err != nil {
		t.Errorf("expected filesystem to be allowed")
	}
}
