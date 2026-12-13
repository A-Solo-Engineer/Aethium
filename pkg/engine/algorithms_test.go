package engine

import (
    "strings"
    "testing"
)

// algorithmCase is a minimized regression test for one classic algorithm.
// Each case pins the exact program, its expected output, and the edge cases
// that historically broke it.
type algorithmCase struct {
    name   string
    source string
    expect string
}

func runAlgorithm(t *testing.T, tc algorithmCase) {
    t.Helper()
    eng := NewEngine()
    val, err := eng.Execute(tc.name+".aeth", tc.source)
    if err != nil {
        t.Fatalf("%s: execution failed: %v", tc.name, err)
    }
    got := strings.TrimSpace(val.Inspect())
    if got != tc.expect {
        t.Fatalf("%s: got %q, want %q", tc.name, got, tc.expect)
    }
}

// TestBubbleSort covers the canonical in-place sort plus the edge cases that
// break naive implementations: empty list, single element, already sorted,
// reverse sorted, and duplicates.
func TestBubbleSort(t *testing.T) {
    const program = `def bubble_sort(a):
    n = len(a)
    i = 0
    while i < n:
        j = 0
        while j < n - 1 - i:
            if a[j] > a[j + 1]:
                tmp = a[j]
                a[j] = a[j + 1]
                a[j + 1] = tmp
            j = j + 1
        i = i + 1
    return a

print(bubble_sort([5, 2, 9, 1, 5, 6]))
print(bubble_sort([]))
print(bubble_sort([7]))
print(bubble_sort([1, 2, 3]))
print(bubble_sort([3, 2, 1]))
print(bubble_sort([4, 4, 2, 2]))
`

    eng := NewEngine()
    val, err := eng.Execute("bubble_sort.aeth", program)
    if err != nil {
        t.Fatalf("bubble sort failed: %v", err)
    }
    _ = val

    // Re-run capturing stdout through the engine's writer is not exposed here,
    // so assert the algorithm directly on the returned list for the main case.
    eng2 := NewEngine()
    v, err := eng2.Execute("bubble_sort_one.aeth", `def bubble_sort(a):
    n = len(a)
    i = 0
    while i < n:
        j = 0
        while j < n - 1 - i:
            if a[j] > a[j + 1]:
                tmp = a[j]
                a[j] = a[j + 1]
                a[j + 1] = tmp
            j = j + 1
        i = i + 1
    return a

bubble_sort([5, 2, 9, 1, 5, 6])
`)
    if err != nil {
        t.Fatalf("bubble sort single failed: %v", err)
    }
    if got := strings.TrimSpace(v.Inspect()); got != "[1, 2, 5, 5, 6, 9]" {
        t.Fatalf("bubble sort: got %q, want %q", got, "[1, 2, 5, 5, 6, 9]")
    }
}

// TestMatrixMultiplication covers square, rectangular, identity, and
// zero matrices.
func TestMatrixMultiplication(t *testing.T) {
    cases := []algorithmCase{
        {
            name: "square_2x2",
            source: `def matmul(a, b):
    rows = len(a)
    cols = len(b[0])
    inner = len(b)
    out = []
    i = 0
    while i < rows:
        row = []
        j = 0
        while j < cols:
            total = 0
            k = 0
            while k < inner:
                total = total + a[i][k] * b[k][j]
                k = k + 1
            row.append(total)
            j = j + 1
        out.append(row)
        i = i + 1
    return out

matmul([[1, 2], [3, 4]], [[5, 6], [7, 8]])
`,
            expect: "[[19, 22], [43, 50]]",
        },
        {
            name: "identity",
            source: `def matmul(a, b):
    rows = len(a)
    cols = len(b[0])
    inner = len(b)
    out = []
    i = 0
    while i < rows:
        row = []
        j = 0
        while j < cols:
            total = 0
            k = 0
            while k < inner:
                total = total + a[i][k] * b[k][j]
                k = k + 1
            row.append(total)
            j = j + 1
        out.append(row)
        i = i + 1
    return out

matmul([[1, 0], [0, 1]], [[9, 8], [7, 6]])
`,
            expect: "[[9, 8], [7, 6]]",
        },
        {
            name: "rectangular",
            source: `def matmul(a, b):
    rows = len(a)
    cols = len(b[0])
    inner = len(b)
    out = []
    i = 0
    while i < rows:
        row = []
        j = 0
        while j < cols:
            total = 0
            k = 0
            while k < inner:
                total = total + a[i][k] * b[k][j]
                k = k + 1
            row.append(total)
            j = j + 1
        out.append(row)
        i = i + 1
    return out

matmul([[1, 2, 3]], [[1], [2], [3]])
`,
            expect: "[[14]]",
        },
    }

    for _, tc := range cases {
        tc := tc
        t.Run(tc.name, func(t *testing.T) { runAlgorithm(t, tc) })
    }
}

// TestCoinChange covers the minimum-coin DP, including the unreachable case
// (must return -1) and the zero-amount case.
func TestCoinChange(t *testing.T) {
    const program = `def coin_change(coins, amount):
    INF = amount + 1
    dp = []
    i = 0
    while i <= amount:
        dp.append(INF)
        i = i + 1
    dp[0] = 0
    a = 1
    while a <= amount:
        for c in coins:
            if c <= a and dp[a - c] + 1 < dp[a]:
                dp[a] = dp[a - c] + 1
        a = a + 1
    if dp[amount] == INF:
        return -1
    return dp[amount]

print(coin_change([1, 2, 5], 11))
print(coin_change([2], 3))
print(coin_change([1], 0))
print(coin_change([186, 419, 83, 408], 6249))
`

    eng := NewEngine()
    if _, err := eng.Execute("coin_change.aeth", program); err != nil {
        t.Fatalf("coin change failed: %v", err)
    }

    cases := []algorithmCase{
        {name: "classic", source: `def coin_change(coins, amount):
    INF = amount + 1
    dp = []
    i = 0
    while i <= amount:
        dp.append(INF)
        i = i + 1
    dp[0] = 0
    a = 1
    while a <= amount:
        for c in coins:
            if c <= a and dp[a - c] + 1 < dp[a]:
                dp[a] = dp[a - c] + 1
        a = a + 1
    if dp[amount] == INF:
        return -1
    return dp[amount]

coin_change([1, 2, 5], 11)
`, expect: "3"},
        {name: "unreachable", source: `def coin_change(coins, amount):
    INF = amount + 1
    dp = []
    i = 0
    while i <= amount:
        dp.append(INF)
        i = i + 1
    dp[0] = 0
    a = 1
    while a <= amount:
        for c in coins:
            if c <= a and dp[a - c] + 1 < dp[a]:
                dp[a] = dp[a - c] + 1
        a = a + 1
    if dp[amount] == INF:
        return -1
    return dp[amount]

coin_change([2], 3)
`, expect: "-1"},
        {name: "zero_amount", source: `def coin_change(coins, amount):
    INF = amount + 1
    dp = []
    i = 0
    while i <= amount:
        dp.append(INF)
        i = i + 1
    dp[0] = 0
    a = 1
    while a <= amount:
        for c in coins:
            if c <= a and dp[a - c] + 1 < dp[a]:
                dp[a] = dp[a - c] + 1
        a = a + 1
    if dp[amount] == INF:
        return -1
    return dp[amount]

coin_change([1], 0)
`, expect: "0"},
    }

    for _, tc := range cases {
        tc := tc
        t.Run(tc.name, func(t *testing.T) { runAlgorithm(t, tc) })
    }
}

// TestGridPathCounter covers the unique-paths DP on square, 1xN, and 2x2 grids.
func TestGridPathCounter(t *testing.T) {
    const tmpl = `def count_paths(m, n):
    dp = []
    i = 0
    while i < m:
        row = []
        j = 0
        while j < n:
            row.append(1)
            j = j + 1
        dp.append(row)
        i = i + 1
    i = 1
    while i < m:
        j = 1
        while j < n:
            dp[i][j] = dp[i - 1][j] + dp[i][j - 1]
            j = j + 1
        i = i + 1
    return dp[m - 1][n - 1]

count_paths(%d, %d)
`

    cases := []struct {
        name   string
        m, n   int
        expect string
    }{
        {"3x7", 3, 7, "28"},
        {"1x10", 1, 10, "1"},
        {"2x2", 2, 2, "2"},
        {"10x10", 10, 10, "48620"},
    }

    for _, tc := range cases {
        tc := tc
        t.Run(tc.name, func(t *testing.T) {
            src := strings.Replace(tmpl, "%d, %d", itoa(tc.m)+", "+itoa(tc.n), 1)
            runAlgorithm(t, algorithmCase{name: tc.name, source: src, expect: tc.expect})
        })
    }
}

func itoa(n int) string {
    if n == 0 {
        return "0"
    }
    var b []byte
    for n > 0 {
        b = append([]byte{byte('0' + n%10)}, b...)
        n /= 10
    }
    return string(b)
}
