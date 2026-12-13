package engine

import (
	"testing"
	"time"
)

func TestPrime200kMeasure(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping long-running 200k prime measurement under -short mode")
	}
	src := `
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

res = count_primes(200000)
`

	// JIT Enabled
	engJIT := NewEngineWithConfig(Config{JITEnabled: true})
	start1 := time.Now()
	res1, err := engJIT.Execute("bench.aeth", src)
	durJIT := time.Since(start1)
	if err != nil {
		t.Fatal(err)
	}

	// JIT Disabled
	engInterp := NewEngineWithConfig(Config{JITEnabled: false})
	start2 := time.Now()
	res2, err := engInterp.Execute("bench.aeth", src)
	durInterp := time.Since(start2)
	if err != nil {
		t.Fatal(err)
	}

	t.Logf("Prime 200k JIT: %v (result=%v, stats=%+v)", durJIT, res1, engJIT.jitEngine.Stats())
	t.Logf("Prime 200k Interp: %v (result=%v)", durInterp, res2)
}
