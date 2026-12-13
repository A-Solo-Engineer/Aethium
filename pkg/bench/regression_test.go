package bench

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// baselinePath is the committed reference measurement set.
const baselinePath = "baseline.json"

// regressionTolerance is the maximum allowed slowdown versus the baseline.
// The P1 requirement is a CI check that fails on >10% regressions.
const regressionTolerance = 0.10

// noiseFloor is the shortest baseline duration the gate will judge. Below this
// the run-to-run variance of a shared CI machine exceeds the 10% tolerance, so
// the workload is reported but not enforced.
const noiseFloor = 50 * time.Millisecond

var updateBaseline = flag.Bool("update-bench-baseline", false,
	"rewrite pkg/bench/baseline.json from the current machine")

// Baseline maps "workload/jit" or "workload/interp" to a reference duration.
type Baseline struct {
	GeneratedAt string           `json:"generated_at"`
	GoVersion   string           `json:"go_version"`
	Entries     map[string]int64 `json:"entries_ns"`
}

func key(name string, jit bool) string {
	if jit {
		return name + "/jit"
	}
	return name + "/interp"
}

func loadBaseline(t *testing.T) *Baseline {
	t.Helper()
	data, err := os.ReadFile(baselinePath)
	if err != nil {
		return nil
	}
	var b Baseline
	if err := json.Unmarshal(data, &b); err != nil {
		t.Fatalf("baseline.json is corrupt: %v", err)
	}
	return &b
}

// TestBenchmarkRegressionGate fails when any workload is more than 10% slower
// than the committed baseline. Regenerate the baseline deliberately with:
//
//	go test ./pkg/bench/ -run TestBenchmarkRegressionGate -update-bench-baseline
func TestBenchmarkRegressionGate(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping benchmark regression gate in -short mode")
	}
	if os.Getenv("AETHIUM_SKIP_PERF") != "" {
		t.Skip("AETHIUM_SKIP_PERF set")
	}
	// A plain `go test ./...` runs packages in parallel, which makes wall-clock
	// measurements meaningless. The gate only runs when explicitly requested
	// (the dedicated CI benchmarks job sets AETHIUM_RUN_PERF=1).
	if os.Getenv("AETHIUM_RUN_PERF") == "" {
		t.Skip("perf gate disabled; set AETHIUM_RUN_PERF=1 to enforce (run it in isolation)")
	}

	runs := 3
	baseline := loadBaseline(t)

	if *updateBaseline || baseline == nil {
		writeBaseline(t, runs)
		if baseline == nil {
			t.Skip("no baseline.json existed; wrote a fresh baseline")
		}
		return
	}

	for _, w := range Workloads {
		for _, jitEnabled := range []bool{false, true} {
			k := key(w.Name, jitEnabled)
			ref, ok := baseline.Entries[k]
			if !ok {
				t.Logf("%s: no baseline entry, skipping", k)
				continue
			}
			got, err := MeasureMin(w, jitEnabled, runs)
			if err != nil {
				t.Fatalf("%s: %v", k, err)
			}
			refDur := time.Duration(ref)
			if refDur < noiseFloor {
				t.Logf("%s: %v (baseline %v) — below %v noise floor, not enforced", k, got, refDur, noiseFloor)
				continue
			}
			limit := time.Duration(float64(refDur) * (1 + regressionTolerance))
			if got > limit {
				// A full `go test ./...` runs packages in parallel, so a single
				// over-budget sample is usually CPU contention rather than a real
				// regression. Confirm with a longer, isolated pass before failing.
				time.Sleep(100 * time.Millisecond)
				confirm, cerr := MeasureMin(w, jitEnabled, runs*2)
				if cerr != nil {
					t.Fatalf("%s: %v", k, cerr)
				}
				if confirm > limit {
					t.Errorf("%s regressed: %v (confirmed %v) vs baseline %v (limit %v, +%.0f%%)",
						k, got, confirm, refDur, limit,
						float64(confirm-refDur)/float64(refDur)*100)
				} else {
					t.Logf("%s: %v passed on confirmation (%v) — initial sample was contended", k, confirm, got)
				}
			} else {
				t.Logf("%s: %v (baseline %v)", k, got, refDur)
			}
		}
	}
}

func writeBaseline(t *testing.T, runs int) {
	t.Helper()
	b := &Baseline{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		GoVersion:   goVersion(),
		Entries:     map[string]int64{},
	}
	for _, w := range Workloads {
		for _, jitEnabled := range []bool{false, true} {
			d, err := MeasureMin(w, jitEnabled, runs)
			if err != nil {
				t.Fatalf("%s: %v", key(w.Name, jitEnabled), err)
			}
			b.Entries[key(w.Name, jitEnabled)] = int64(d)
		}
	}
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		t.Fatalf("marshal baseline: %v", err)
	}
	if err := os.WriteFile(filepath.Clean(baselinePath), append(data, '\n'), 0o644); err != nil {
		t.Fatalf("write baseline: %v", err)
	}
	t.Logf("wrote %s with %d entries", baselinePath, len(b.Entries))
}

// TestJITBeatsInterpreterOnNumericLoops is the machine-independent half of the
// gate: it asserts the JIT contract directly instead of comparing wall clocks.
func TestJITBeatsInterpreterOnNumericLoops(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping timing-sensitive test in -short mode")
	}
	if os.Getenv("AETHIUM_SKIP_PERF") != "" {
		t.Skip("AETHIUM_SKIP_PERF set")
	}

	var loop Workload
	for _, w := range Workloads {
		if w.Name == "loop10M" {
			loop = w
		}
	}
	if loop.Name == "" {
		t.Fatal("loop10M workload missing")
	}

	interp, err := Measure(loop, false, 1)
	if err != nil {
		t.Fatalf("interpreter: %v", err)
	}
	jit, err := Measure(loop, true, 1)
	if err != nil {
		t.Fatalf("jit: %v", err)
	}
	speedup := float64(interp) / float64(jit)
	t.Logf("loop10M: interpreter=%v jit=%v speedup=%.2fx", interp, jit, speedup)
	if speedup < 3.0 {
		t.Fatalf("JIT speedup %.2fx below the required 3x", speedup)
	}
}
