package engine

import (
	"math"
	"os"
	"runtime"
	"sort"
	"testing"
	"time"

	"aethium/pkg/vm"
)

// StatisticalSummary captures multi-run benchmark distributions to eliminate CPU contention spikes.
type StatisticalSummary struct {
	Runs       int
	Durations  []time.Duration
	Min        time.Duration
	Max        time.Duration
	Median     time.Duration
	P90        time.Duration
	P95        time.Duration
	Mean       time.Duration
	StdDevNano float64
}

func computeStatistics(durs []time.Duration) StatisticalSummary {
	if len(durs) == 0 {
		return StatisticalSummary{}
	}
	sorted := make([]time.Duration, len(durs))
	copy(sorted, durs)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })

	var sum int64
	for _, d := range sorted {
		sum += d.Nanoseconds()
	}
	meanNano := float64(sum) / float64(len(sorted))

	var varianceSum float64
	for _, d := range sorted {
		diff := float64(d.Nanoseconds()) - meanNano
		varianceSum += diff * diff
	}
	stdDev := math.Sqrt(varianceSum / float64(len(sorted)))

	n := len(sorted)
	median := sorted[n/2]
	if n%2 == 0 {
		median = (sorted[n/2-1] + sorted[n/2]) / 2
	}

	p90Idx := int(float64(n-1) * 0.90)
	p95Idx := int(float64(n-1) * 0.95)

	return StatisticalSummary{
		Runs:       len(durs),
		Durations:  sorted,
		Min:        sorted[0],
		Max:        sorted[n-1],
		Median:     median,
		P90:        sorted[p90Idx],
		P95:        sorted[p95Idx],
		Mean:       time.Duration(int64(meanNano)),
		StdDevNano: stdDev,
	}
}

// TestRepresentativeReleaseSuite establishes the official release performance regression gates
// covering VM, JIT, OOP, and Concurrency domains with multi-run statistical stabilization.
func TestRepresentativeReleaseSuite(t *testing.T) {
	// These are wall-clock gates calibrated on specific hardware. Running them
	// under a plain `go test ./...` (parallel packages, arbitrary machines)
	// produces false failures, so they only run when explicitly requested.
	// CI's benchmarks job sets AETHIUM_RUN_PERF=1.
	if os.Getenv("AETHIUM_RUN_PERF") == "" {
		t.Skip("perf gates disabled; set AETHIUM_RUN_PERF=1 to enforce")
	}

	domains := []struct {
		name       string
		category   string
		src        string
		threshold  time.Duration
		iterations int
		verify     func(t *testing.T, res vm.Value)
	}{
		{
			name:     "VM_DataStructuresAndComprehension",
			category: "VM",
			src: `
items = [x * 2 for x in range(0, 10000) if x % 3 == 0]
tot = 0
for v in items:
    tot = tot + v
res = tot
`,
			threshold:  100 * time.Millisecond,
			iterations: 5,
			verify: func(t *testing.T, res vm.Value) {
				if iv, ok := res.(vm.IntValue); !ok || int64(iv) != 33336666 {
					t.Fatalf("VM expected 33336666, got %v", res)
				}
			},
		},
		{
			name:     "JIT_HotLoopPrime200k",
			category: "JIT",
			src: func() string {
				if testing.Short() {
					return `
def is_prime(n):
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

res = count_primes(5000)
`
				}
				return primeBenchSource
			}(),
			threshold: func() time.Duration {
				if testing.Short() {
					return 50 * time.Millisecond
				}
				if RaceDetectorEnabled {
					return 5 * time.Second
				}
				// Reference budget for a ~2.8x JIT speedup on this workload. Wall-clock
				// budgets are machine-dependent; the relative JIT-vs-interpreter gate in
				// TestPrime200kRegressionGate is the authoritative regression check.
				return 600 * time.Millisecond
			}(),
			iterations: func() int {
				if testing.Short() || RaceDetectorEnabled {
					return 1
				}
				return 3
			}(),
			verify: func(t *testing.T, res vm.Value) {
				if testing.Short() {
					if iv, ok := res.(vm.IntValue); !ok || int64(iv) != 669 {
						t.Fatalf("JIT expected 669 primes for limit 5000, got %v", res)
					}
					return
				}
				if iv, ok := res.(vm.IntValue); !ok || int64(iv) != 17984 {
					t.Fatalf("JIT expected 17984 primes, got %v", res)
				}
			},
		},
		{
			name:     "OOP_InheritanceAndMRODispatch",
			category: "OOP",
			src: `
class Base:
    def __init__(self, val):
        self.val = val
    def compute(self, x):
        return self.val + x

class Derived(Base):
    def compute(self, x):
        return super().compute(x) * 2

obj = Derived(15)
accum = 0
for i in range(0, 1000):
    accum = accum + obj.compute(i % 10)
res = accum
`,
			threshold:  150 * time.Millisecond,
			iterations: 5,
			verify: func(t *testing.T, res vm.Value) {
				if iv, ok := res.(vm.IntValue); !ok || int64(iv) != 39000 {
					t.Fatalf("OOP expected 39000, got %v", res)
				}
			},
		},
		{
			name:     "Concurrency_WorkerPipelineFanOut",
			category: "Concurrency",
			src: `
jobs = chan(100)
results = chan(100)

for i in range(0, 50):
    jobs.send(i)
jobs.close()

for i in range(0, 50):
    val = jobs.recv()
    results.send(val * 2)
results.close()

total = 0
for i in range(0, 50):
    val = results.recv()
    total = total + val
res = total
`,
			threshold:  150 * time.Millisecond,
			iterations: 5,
			verify: func(t *testing.T, res vm.Value) {
				if iv, ok := res.(vm.IntValue); !ok || int64(iv) != 2450 {
					t.Fatalf("Concurrency expected 2450, got %v", res)
				}
			},
		},
	}

	eng := NewEngineWithConfig(Config{JITEnabled: true, NoExit: true})

	t.Logf("==========================================================================")
	t.Logf("              AETHIUM OFFICIAL RELEASE REGRESSION GATES                   ")
	t.Logf("==========================================================================")

	for _, d := range domains {
		t.Run(d.name, func(t *testing.T) {
			// Pre-benchmark CPU warmup cycles to eliminate frequency scaling & compilation jitter
			for w := 0; w < 2; w++ {
				_, _ = eng.Execute("warmup.aeth", d.src)
			}
			runtime.GC()

			durs := make([]time.Duration, 0, d.iterations)
			var lastRes vm.Value

			for iter := 0; iter < d.iterations; iter++ {
				start := time.Now()
				res, err := eng.Execute("release_gate.aeth", d.src)
				elapsed := time.Since(start)

				if err != nil {
					t.Fatalf("[%s] Run %d error: %v", d.name, iter, err)
				}
				durs = append(durs, elapsed)
				lastRes = res
			}

			d.verify(t, lastRes)
			stats := computeStatistics(durs)

			if stats.Median > d.threshold {
				// If median exceeded during a concurrent suite run, do an isolated confirmation pass
				// to filter out environment scheduling jitter while preserving true regression detection
				t.Logf("[%s] Initial median %v exceeded %v; running confirmation pass...", d.name, stats.Median, d.threshold)
				runtime.GC()
				confirmDurs := make([]time.Duration, 0, d.iterations)
				for iter := 0; iter < d.iterations; iter++ {
					start := time.Now()
					_, err := eng.Execute("release_gate_confirm.aeth", d.src)
					if err != nil {
						t.Fatalf("[%s] Confirmation run %d error: %v", d.name, iter, err)
					}
					confirmDurs = append(confirmDurs, time.Since(start))
				}
				confirmStats := computeStatistics(confirmDurs)
				if confirmStats.Median > d.threshold {
					t.Errorf("[%s] Median duration %v exceeded gate threshold %v (Min=%v, Max=%v, P90=%v, Runs=%d)",
						d.name, confirmStats.Median, d.threshold, confirmStats.Min, confirmStats.Max, confirmStats.P90, confirmStats.Runs)
				} else {
					t.Logf("[%s] %s PASS on confirmation: median=%v (initial was %v, gate=%v)",
						d.category, d.name, confirmStats.Median, stats.Median, d.threshold)
				}
			} else {
				t.Logf("[%s] %s PASS: median=%v (min=%v, max=%v, p90=%v, stddev=%.2fms, gate=%v, N=%d)",
					d.category, d.name, stats.Median, stats.Min, stats.Max, stats.P90, stats.StdDevNano/1e6, d.threshold, stats.Runs)
			}
		})
	}
}
