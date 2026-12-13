package bench

import (
    "os"
    "path/filepath"
    "runtime"
    "runtime/pprof"
    "testing"
)

// TestWriteCPUProfiles emits a pprof CPU profile per workload so the hot paths
// behind the published numbers can be inspected with `go tool pprof`.
//
// Profiles are written to $AETHIUM_PROFILE_DIR (default: testdata/profiles) and
// are only produced when AETHIUM_PROFILE=1, because profiling inflates runtime
// and must never influence the regression gate.
func TestWriteCPUProfiles(t *testing.T) {
    if os.Getenv("AETHIUM_PROFILE") == "" {
        t.Skip("set AETHIUM_PROFILE=1 to write pprof profiles")
    }

    dir := os.Getenv("AETHIUM_PROFILE_DIR")
    if dir == "" {
        dir = filepath.Join("testdata", "profiles")
    }
    if err := os.MkdirAll(dir, 0o755); err != nil {
        t.Fatalf("create profile dir: %v", err)
    }

    for _, w := range Workloads {
        w := w
        t.Run(w.Name, func(t *testing.T) {
            path := filepath.Join(dir, w.Name+".cpu.pprof")
            f, err := os.Create(path)
            if err != nil {
                t.Fatalf("create profile: %v", err)
            }
            defer f.Close()

            if err := pprof.StartCPUProfile(f); err != nil {
                t.Fatalf("start cpu profile: %v", err)
            }
            _, runErr := MeasureMin(w, true, 1)
            pprof.StopCPUProfile()
            if runErr != nil {
                t.Fatalf("measure %s: %v", w.Name, runErr)
            }
            t.Logf("wrote %s", path)
        })
    }
}

// TestRuntimeAllocationProfile records heap allocation totals for the dispatch
// loop so allocation regressions are visible alongside timing regressions.
func TestRuntimeAllocationProfile(t *testing.T) {
    if os.Getenv("AETHIUM_PROFILE") == "" {
        t.Skip("set AETHIUM_PROFILE=1 to write allocation profiles")
    }

    var before, after runtime.MemStats
    runtime.GC()
    runtime.ReadMemStats(&before)

    for _, w := range Workloads {
        if _, err := MeasureMin(w, true, 1); err != nil {
            t.Fatalf("measure %s: %v", w.Name, err)
        }
    }

    runtime.GC()
    runtime.ReadMemStats(&after)
    t.Logf("total allocations across workloads: %d objects, %d bytes",
        after.Mallocs-before.Mallocs, after.TotalAlloc-before.TotalAlloc)
}
