package engine_test

import (
	"bytes"
	"strings"
	"testing"

	"aethium/pkg/engine"
)

func TestFunctionalCorrectnessBubbleSortUnpackingSwap(t *testing.T) {
	script := `
a = [5, 1, 4, 2, 8]
for i in range(len(a)):
    for j in range(0, len(a) - i - 1):
        if a[j] > a[j + 1]:
            a[j], a[j + 1] = a[j + 1], a[j]
print(a)
`
	for _, jit := range []bool{false, true} {
		var buf bytes.Buffer
		eng := engine.NewEngineWithConfig(engine.Config{JITEnabled: jit, Stdout: &buf})
		defer eng.Close()
		_, err := eng.Execute("bubble_sort.aeth", script)
		if err != nil {
			t.Fatalf("JIT=%v execute failed: %v", jit, err)
		}
		expected := "[1, 2, 4, 5, 8]"
		if strings.TrimSpace(buf.String()) != expected {
			t.Fatalf("JIT=%v output mismatch: got %q, want %q", jit, strings.TrimSpace(buf.String()), expected)
		}
	}
}

func TestFunctionalCorrectnessMatrixMultiplication(t *testing.T) {
	script := `
a = [[1, 2], [3, 4]]
b = [[5, 6], [7, 8]]
c = [[0, 0], [0, 0]]
for i in range(2):
    for j in range(2):
        for k in range(2): c[i][j] += a[i][k] * b[k][j]
print(c)
`
	for _, jit := range []bool{false, true} {
		var buf bytes.Buffer
		eng := engine.NewEngineWithConfig(engine.Config{JITEnabled: jit, Stdout: &buf})
		defer eng.Close()
		_, err := eng.Execute("matrix.aeth", script)
		if err != nil {
			t.Fatalf("JIT=%v execute failed: %v", jit, err)
		}
		expected := "[[19, 22], [43, 50]]"
		if strings.TrimSpace(buf.String()) != expected {
			t.Fatalf("JIT=%v output mismatch: got %q, want %q", jit, strings.TrimSpace(buf.String()), expected)
		}
	}
}

func TestFunctionalCorrectnessCoinChange(t *testing.T) {
	script := `
def ways(n):
    dp = [0] * (n + 1)
    dp[0] = 1
    for coin in [1, 2, 5]:
        for x in range(coin, n + 1): dp[x] += dp[x - coin]
    return dp[n]
print(ways(10))
`
	for _, jit := range []bool{false, true} {
		var buf bytes.Buffer
		eng := engine.NewEngineWithConfig(engine.Config{JITEnabled: jit, Stdout: &buf})
		defer eng.Close()
		_, err := eng.Execute("coin_change.aeth", script)
		if err != nil {
			t.Fatalf("JIT=%v execute failed: %v", jit, err)
		}
		expected := "10"
		if strings.TrimSpace(buf.String()) != expected {
			t.Fatalf("JIT=%v output mismatch: got %q, want %q", jit, strings.TrimSpace(buf.String()), expected)
		}
	}
}

func TestFunctionalCorrectnessGridPathCounter(t *testing.T) {
	script := `
def paths(n):
    dp = [[0] * (n + 1) for _ in range(n + 1)]
    for i in range(n + 1): dp[i][0] = 1; dp[0][i] = 1
    for i in range(1, n + 1):
        for j in range(1, n + 1): dp[i][j] = dp[i - 1][j] + dp[i][j - 1]
    return dp[n][n]
print(paths(5))
`
	for _, jit := range []bool{false, true} {
		var buf bytes.Buffer
		eng := engine.NewEngineWithConfig(engine.Config{JITEnabled: jit, Stdout: &buf})
		defer eng.Close()
		_, err := eng.Execute("grid_paths.aeth", script)
		if err != nil {
			t.Fatalf("JIT=%v execute failed: %v", jit, err)
		}
		expected := "252"
		if strings.TrimSpace(buf.String()) != expected {
			t.Fatalf("JIT=%v output mismatch: got %q, want %q", jit, strings.TrimSpace(buf.String()), expected)
		}
	}
}

func TestFunctionalCorrectnessBubbleSortEdgeCases(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "unsorted_integers",
			input:    "a = [5, 1, 4, 2, 8]",
			expected: "[1, 2, 4, 5, 8]",
		},
		{
			name:     "already_sorted",
			input:    "a = [1, 2, 3, 4, 5]",
			expected: "[1, 2, 3, 4, 5]",
		},
		{
			name:     "reverse_sorted",
			input:    "a = [5, 4, 3, 2, 1]",
			expected: "[1, 2, 3, 4, 5]",
		},
		{
			name:     "duplicate_values",
			input:    "a = [4, 2, 4, 1, 2]",
			expected: "[1, 2, 2, 4, 4]",
		},
		{
			name:     "empty_list",
			input:    "a = []",
			expected: "[]",
		},
		{
			name:     "single_element",
			input:    "a = [42]",
			expected: "[42]",
		},
	}

	template := `
%s
for i in range(len(a)):
    for j in range(0, len(a) - i - 1):
        if a[j] > a[j + 1]:
            a[j], a[j + 1] = a[j + 1], a[j]
print(a)
`
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			src := strings.Replace(template, "%s", tc.input, 1)
			for _, jit := range []bool{false, true} {
				var buf bytes.Buffer
				eng := engine.NewEngineWithConfig(engine.Config{JITEnabled: jit, Stdout: &buf})
				_, err := eng.Execute("test.aeth", src)
				eng.Close()
				if err != nil {
					t.Fatalf("Mode(JIT=%v) execution failed: %v", jit, err)
				}
				got := strings.TrimSpace(buf.String())
				if got != tc.expected {
					t.Fatalf("Mode(JIT=%v) mismatch for %s: got %q, want %q", jit, tc.name, got, tc.expected)
				}
			}
		})
	}
}

func TestFunctionalCorrectnessMatrixMultiplicationEdgeCases(t *testing.T) {
	tests := []struct {
		name     string
		script   string
		expected string
	}{
		{
			name: "compatible_non_square_2x3_by_3x2",
			script: `
a = [[1, 2, 3], [4, 5, 6]]
b = [[7, 8], [9, 1], [2, 3]]
c = [[0, 0], [0, 0]]
for i in range(2):
    for j in range(2):
        for k in range(3):
            c[i][j] += a[i][k] * b[k][j]
print(c)
`,
			expected: "[[31, 19], [85, 55]]",
		},
		{
			name: "identity_matrix",
			script: `
a = [[1, 0], [0, 1]]
b = [[5, 6], [7, 8]]
c = [[0, 0], [0, 0]]
for i in range(2):
    for j in range(2):
        for k in range(2):
            c[i][j] += a[i][k] * b[k][j]
print(c)
`,
			expected: "[[5, 6], [7, 8]]",
		},
		{
			name: "zero_matrix",
			script: `
a = [[0, 0], [0, 0]]
b = [[5, 6], [7, 8]]
c = [[0, 0], [0, 0]]
for i in range(2):
    for j in range(2):
        for k in range(2):
            c[i][j] += a[i][k] * b[k][j]
print(c)
`,
			expected: "[[0, 0], [0, 0]]",
		},
		{
			name: "single_element_1x1",
			script: `
a = [[3]]
b = [[4]]
c = [[0]]
for i in range(1):
    for j in range(1):
        for k in range(1):
            c[i][j] += a[i][k] * b[k][j]
print(c)
`,
			expected: "[[12]]",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for _, jit := range []bool{false, true} {
				var buf bytes.Buffer
				eng := engine.NewEngineWithConfig(engine.Config{JITEnabled: jit, Stdout: &buf})
				_, err := eng.Execute("matrix_edge.aeth", tc.script)
				eng.Close()
				if err != nil {
					t.Fatalf("Mode(JIT=%v) failed for %s: %v", jit, tc.name, err)
				}
				got := strings.TrimSpace(buf.String())
				if got != tc.expected {
					t.Fatalf("Mode(JIT=%v) mismatch for %s: got %q, want %q", jit, tc.name, got, tc.expected)
				}
			}
		})
	}

	t.Run("incompatible_dimensions_error_handling", func(t *testing.T) {
		script := `
a = [[1, 2], [3, 4]]
b = [[5, 6]]
c = [[0, 0], [0, 0]]
for i in range(2):
    for j in range(2):
        for k in range(2):
            c[i][j] += a[i][k] * b[k][j]
`
		for _, jit := range []bool{false, true} {
			eng := engine.NewEngineWithConfig(engine.Config{JITEnabled: jit})
			_, err := eng.Execute("incompat.aeth", script)
			eng.Close()
			if err == nil {
				t.Fatalf("Mode(JIT=%v) expected error for incompatible matrix dimensions, got nil", jit)
			}
		}
	})
}

func TestFunctionalCorrectnessCoinChangeEdgeCases(t *testing.T) {
	tests := []struct {
		name     string
		script   string
		expected string
	}{
		{
			name: "target_amount_zero",
			script: `
def ways(n):
    dp = [0] * (n + 1)
    dp[0] = 1
    for coin in [1, 2, 5]:
        for x in range(coin, n + 1): dp[x] += dp[x - coin]
    return dp[n]
print(ways(0))
`,
			expected: "1",
		},
		{
			name: "target_cannot_be_formed",
			script: `
def ways(n):
    dp = [0] * (n + 1)
    dp[0] = 1
    for coin in [2, 4]:
        for x in range(coin, n + 1): dp[x] += dp[x - coin]
    return dp[n]
print(ways(7))
`,
			expected: "0",
		},
		{
			name: "target_exactly_one_way",
			script: `
def ways(n):
    dp = [0] * (n + 1)
    dp[0] = 1
    for coin in [2]:
        for x in range(coin, n + 1): dp[x] += dp[x - coin]
    return dp[n]
print(ways(4))
`,
			expected: "1",
		},
		{
			name: "multiple_denominations_target_12",
			script: `
def ways(n):
    dp = [0] * (n + 1)
    dp[0] = 1
    for coin in [1, 5, 10]:
        for x in range(coin, n + 1): dp[x] += dp[x - coin]
    return dp[n]
print(ways(12))
`,
			expected: "4",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for _, jit := range []bool{false, true} {
				var buf bytes.Buffer
				eng := engine.NewEngineWithConfig(engine.Config{JITEnabled: jit, Stdout: &buf})
				_, err := eng.Execute("coin_edge.aeth", tc.script)
				eng.Close()
				if err != nil {
					t.Fatalf("Mode(JIT=%v) failed for %s: %v", jit, tc.name, err)
				}
				got := strings.TrimSpace(buf.String())
				if got != tc.expected {
					t.Fatalf("Mode(JIT=%v) mismatch for %s: got %q, want %q", jit, tc.name, got, tc.expected)
				}
			}
		})
	}
}

func TestFunctionalCorrectnessGridPathCounterEdgeCases(t *testing.T) {
	tests := []struct {
		name     string
		script   string
		expected string
	}{
		{
			name: "smallest_grid_0x0",
			script: `
def paths(n):
    dp = [[0] * (n + 1) for _ in range(n + 1)]
    for i in range(n + 1): dp[i][0] = 1; dp[0][i] = 1
    for i in range(1, n + 1):
        for j in range(1, n + 1): dp[i][j] = dp[i - 1][j] + dp[i][j - 1]
    return dp[n][n]
print(paths(0))
`,
			expected: "1",
		},
		{
			name: "grid_1x1",
			script: `
def paths(n):
    dp = [[0] * (n + 1) for _ in range(n + 1)]
    for i in range(n + 1): dp[i][0] = 1; dp[0][i] = 1
    for i in range(1, n + 1):
        for j in range(1, n + 1): dp[i][j] = dp[i - 1][j] + dp[i][j - 1]
    return dp[n][n]
print(paths(1))
`,
			expected: "2",
		},
		{
			name: "grid_3x3_20_paths",
			script: `
def paths(n):
    dp = [[0] * (n + 1) for _ in range(n + 1)]
    for i in range(n + 1): dp[i][0] = 1; dp[0][i] = 1
    for i in range(1, n + 1):
        for j in range(1, n + 1): dp[i][j] = dp[i - 1][j] + dp[i][j - 1]
    return dp[n][n]
print(paths(3))
`,
			expected: "20",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for _, jit := range []bool{false, true} {
				var buf bytes.Buffer
				eng := engine.NewEngineWithConfig(engine.Config{JITEnabled: jit, Stdout: &buf})
				_, err := eng.Execute("grid_edge.aeth", tc.script)
				eng.Close()
				if err != nil {
					t.Fatalf("Mode(JIT=%v) failed for %s: %v", jit, tc.name, err)
				}
				got := strings.TrimSpace(buf.String())
				if got != tc.expected {
					t.Fatalf("Mode(JIT=%v) mismatch for %s: got %q, want %q", jit, tc.name, got, tc.expected)
				}
			}
		})
	}
}
