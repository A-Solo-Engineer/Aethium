// Package bench holds the canonical, reproducible Aethium benchmark workloads
// and the regression gate that CI runs on every push.
//
// The workloads here are the single source of truth for the numbers published in
// BENCHMARKS.md. Anything measured for the docs should be measured through this
// package so the published figures and the CI gate can never drift apart.
package bench

import (
	"bytes"
	"fmt"
	"sort"
	"time"

	"aethium/pkg/engine"
)

// Workload is one named benchmark program.
type Workload struct {
	Name string
	// Source is the Aethium program. It must print a deterministic result so a
	// correctness check can run alongside the timing.
	Source string
	// Expect is the exact stdout the program must produce.
	Expect string
}

// Workloads is the canonical benchmark set.
var Workloads = []Workload{
	{
		Name: "fib30",
		Source: `def fib(n):
    if n < 2:
        return n
    return fib(n - 1) + fib(n - 2)

print(fib(30))
`,
		Expect: "832040\n",
	},
	{
		Name: "loop10M",
		Source: `s = 0
i = 0
while i < 10000000:
    s = s + i * 2
    i = i + 1
print(s)
`,
		Expect: "99999990000000\n",
	},
	{
		Name: "listcomp1M",
		Source: `l = [i * 2 for i in range(1000000)]
print(len(l))
`,
		Expect: "1000000\n",
	},
	{
		Name: "prime200k",
		Source: `def is_prime(n):
    if n <= 1:
        return False
    i = 2
    while i * i <= n:
        if n % i == 0:
            return False
        i = i + 1
    return True

def count_primes(limit):
    count = 0
    for n in range(2, limit):
        if is_prime(n):
            count = count + 1
    return count

print(count_primes(200000))
`,
		Expect: "17984\n",
	},
	{
		Name: "oop100k",
		Source: `class Point:
    def __init__(self, x):
        self.x = x

    def get(self):
        return self.x

i = 0
s = 0
while i < 100000:
    p = Point(i)
    s = s + p.get()
    i = i + 1
print(s)
`,
		Expect: "4999950000\n",
	},
	{
		Name: "strings",
		Source: `parts = []
i = 0
while i < 20000:
    parts.append("item-" + str(i))
    i = i + 1
print(len(parts))
`,
		Expect: "20000\n",
	},
	{
		Name: "pingpong",
		Source: `def worker(ch_in, ch_out, n):
    i = 0
    while i < n:
        v = ch_in.recv()
        ch_out.send(v + 1)
        i = i + 1

a = chan(1)
b = chan(1)
go worker(a, b, 20000)
v = 0
i = 0
while i < 20000:
    a.send(v)
    v = b.recv()
    i = i + 1
print(v)
`,
		Expect: "20000\n",
	},
	{
		Name: "dictlist",
		Source: `d = {}
i = 0
while i < 200000:
    d[i] = i * 2
    i = i + 1
total = 0
for k in d:
    total = total + d[k]
print(total)
`,
		Expect: "39999800000\n",
	},
}

// Result is one measured workload.
type Result struct {
	Name     string        `json:"name"`
	JIT      bool          `json:"jit"`
	Duration time.Duration `json:"duration_ns"`
}

// Run executes a single workload once and returns its wall-clock duration.
// It also verifies the program output, so a benchmark can never silently
// measure a program that stopped doing the work.
func Run(w Workload, jitEnabled bool) (time.Duration, error) {
	var out bytes.Buffer
	eng := engine.NewEngineWithConfig(engine.Config{JITEnabled: jitEnabled, Stdout: &out})
	start := time.Now()
	if _, err := eng.Execute(w.Name+".aeth", w.Source); err != nil {
		return 0, fmt.Errorf("%s: %w", w.Name, err)
	}
	elapsed := time.Since(start)
	if got := out.String(); got != w.Expect {
		return 0, fmt.Errorf("%s: unexpected output %q (want %q)", w.Name, got, w.Expect)
	}
	return elapsed, nil
}

// Measure runs a workload Runs times and returns the median duration.
func Measure(w Workload, jitEnabled bool, runs int) (time.Duration, error) {
	samples, err := samples(w, jitEnabled, runs)
	if err != nil {
		return 0, err
	}
	return samples[len(samples)/2], nil
}

// MeasureMin runs a workload Runs times and returns the fastest sample. The
// minimum is the least noisy estimator for regression gating: it is the run
// least polluted by scheduler and GC interference.
func MeasureMin(w Workload, jitEnabled bool, runs int) (time.Duration, error) {
	samples, err := samples(w, jitEnabled, runs)
	if err != nil {
		return 0, err
	}
	return samples[0], nil
}

func samples(w Workload, jitEnabled bool, runs int) ([]time.Duration, error) {
	if runs < 1 {
		runs = 1
	}
	out := make([]time.Duration, 0, runs)
	for i := 0; i < runs; i++ {
		d, err := Run(w, jitEnabled)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out, nil
}
