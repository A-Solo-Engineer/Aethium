package bench

import (
	"runtime"
	"testing"
)

func goVersion() string { return runtime.Version() }

func BenchmarkWorkloads(b *testing.B) {
	for _, w := range Workloads {
		for _, jitEnabled := range []bool{false, true} {
			name := w.Name + "/interp"
			if jitEnabled {
				name = w.Name + "/jit"
			}
			b.Run(name, func(b *testing.B) {
				for i := 0; i < b.N; i++ {
					if _, err := Run(w, jitEnabled); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
