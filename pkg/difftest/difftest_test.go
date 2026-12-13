package difftest

import (
	"bytes"
	"fmt"
	"testing"

	"aethium/pkg/engine"
)

// run executes src with the given JIT setting and returns stdout.
func run(t *testing.T, src string, jitEnabled bool) (string, error) {
	t.Helper()
	var out bytes.Buffer
	eng := engine.NewEngineWithConfig(engine.Config{
		JITEnabled: jitEnabled,
		Stdout:     &out,
	})
	_, err := eng.Execute("difftest.aeth", src)
	return out.String(), err
}

// TestInterpreterAndJITAgree is the core differential test: for every generated
// program, the interpreter and the JIT must produce identical stdout and
// identical success/failure.
func TestInterpreterAndJITAgree(t *testing.T) {
	const programs = 200
	for seed := int64(0); seed < programs; seed++ {
		seed := seed
		t.Run(fmt.Sprintf("seed_%d", seed), func(t *testing.T) {
			src := NewGenerator(seed).Program()

			interpOut, interpErr := run(t, src, false)
			jitOut, jitErr := run(t, src, true)

			if (interpErr == nil) != (jitErr == nil) {
				t.Fatalf("tier disagreement on success:\ninterpreter err=%v\njit err=%v\nprogram:\n%s",
					interpErr, jitErr, src)
			}
			if interpOut != jitOut {
				t.Fatalf("output divergence:\ninterpreter:\n%s\njit:\n%s\nprogram:\n%s",
					interpOut, jitOut, src)
			}
		})
	}
}

// TestGeneratedProgramsAreDeterministic guards the generator itself: the same
// seed must always yield the same program, otherwise failures are not
// reproducible.
func TestGeneratedProgramsAreDeterministic(t *testing.T) {
	for seed := int64(0); seed < 20; seed++ {
		a := NewGenerator(seed).Program()
		b := NewGenerator(seed).Program()
		if a != b {
			t.Fatalf("seed %d produced different programs", seed)
		}
	}
}

// TestGeneratedProgramsTerminate ensures the generator never emits an infinite
// loop, which would hang CI rather than fail it.
func TestGeneratedProgramsTerminate(t *testing.T) {
	for seed := int64(0); seed < 50; seed++ {
		src := NewGenerator(seed).Program()
		if _, err := run(t, src, false); err != nil {
			t.Fatalf("seed %d failed to run: %v\nprogram:\n%s", seed, err, src)
		}
	}
}
