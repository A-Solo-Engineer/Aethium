package tooling

import (
	"testing"
)

func TestDiffReporting(t *testing.T) {
	code := `
def add(a, b):
    return a + b

res = add(10, 20)
`
	diffRes, err := CompareCompilers("test_diff.aeth", code)
	if err != nil {
		t.Fatalf("CompareCompilers failed: %v", err)
	}
	if !diffRes.SerializedMatch {
		t.Fatalf("Expected exact match, got diffs: %v", diffRes.Differences)
	}

	formatted := FormatDiff(diffRes)
	if len(formatted) == 0 {
		t.Fatalf("Expected formatted output")
	}
}
