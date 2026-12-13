# Aethium Benchmarks

Every number in this file was produced by the workloads in `pkg/bench/workloads.go`,
which are the same workloads the CI regression gate enforces. Nothing here is
estimated: if a figure cannot be reproduced with the commands below, it does not
belong in this document.

## Methodology

- **Measurement**: `pkg/bench.MeasureMin` runs each workload `n` times and reports
  the **minimum** wall-clock duration. Minimum is used rather than mean because
  scheduler noise only ever adds time; the fastest run is the closest estimate of
  the true cost.
- **Correctness**: every workload declares its exact expected stdout. A timing is
  only recorded if the program produced that output, so a fast-but-wrong result
  can never enter this table.
- **Isolation**: timings are taken with the process otherwise idle. The regression
  gate additionally re-measures any over-budget sample before failing, because a
  full `go test ./...` runs packages in parallel.
- **Tiers**: `interp` is `aethium run --no-jit`; `jit` is `aethium run --jit`.
  Both are the real CLI binary, not an in-process harness.
- **Noise floor**: workloads whose baseline is under 50 ms are reported but not
  enforced by the gate.

## Environment

| Item | Value |
|---|---|
| CPU | Intel Xeon Platinum 8259CL @ 2.50 GHz, 11 vCPU |
| OS | Linux 6.12.42 x86_64 |
| Go | go1.22.12 linux/amd64 |
| CPython | 3.12.14 (for the comparison table only) |
| Date | 2026-11-23 |

## Reproducing

```bash
# Build the CLI
go build -o /tmp/aethium ./cmd/aethium

# Interpreter vs JIT on the canonical numeric loop
/tmp/aethium run --no-jit loop30m.aeth
/tmp/aethium run --jit    loop30m.aeth

# Explain every JIT decision (hotness, compilation, bailout, deopt)
AETHIUM_JIT_TRACE=1 /tmp/aethium run --jit loop30m.aeth

# Run the enforced regression gate
AETHIUM_RUN_PERF=1 go test ./pkg/bench/ -run TestBenchmarkRegressionGate -count=1 -v

# Regenerate pprof profiles for every workload
AETHIUM_PROFILE=1 go test ./pkg/bench/ -run TestWriteCPUProfiles -count=1 -v
go tool pprof -top pkg/bench/testdata/profiles/fib30.cpu.pprof
```

## CLI-level results

Measured with the real binary, single run each, on an otherwise idle machine.

| Workload | Interpreter | JIT | Speedup |
|---|---:|---:|---:|
| 30M-iteration `s = s + i*2` loop | 14 107 ms | 1 805 ms | **7.8×** |
| 2M-iteration numeric loop (CI gate) | 990 ms | 138 ms | **7.2×** |
| `fib(30)` | 368 ms | 382 ms | 1.0× (no gain) |
| `fib(30)` + 10M-iteration loop | 4 497 ms | 2 992 ms | 1.5× |

The `fib(30)` row is the honest headline: **recursion is not JIT-compiled**, so it
sees no speedup. The combined row is faster only because its loop half is
compiled. See "Why recursion is not compiled" below.

## Comparison with CPython 3.12

| Workload | Aethium JIT | CPython 3.12 | Ratio |
|---|---:|---:|---:|
| 30M-iteration numeric loop | 1 805 ms | 4 877 ms | **2.7× faster** |
| `fib(30)` | 382 ms | 272 ms | 1.4× slower |

Aethium's JIT beats CPython on tight numeric loops and loses on recursion, for the
same reason in both cases: the loop is compiled to native code, the recursive call
is not.

## Why recursion is not compiled

`AETHIUM_JIT_TRACE=1` answers this directly:

```
$ AETHIUM_JIT_TRACE=1 aethium run --jit fib30.aeth
[JIT-TRACE] Function "fib" is hot (50 calls, threshold 50)
[JIT-TRACE] Compiling hot function "fib" (53 instructions)
[JIT-TRACE] Function "fib" bailout: OpGetGlobal (native executor has no call frames or globals)
832040
```

The native executor is a **leaf-function compiler**. It has no call frames and no
globals map, so a function that recurses (which requires `OpGetGlobal` to resolve
its own name, then `OpCall`) cannot be executed natively. `VerifyBytecodeSafety`
therefore rejects it up front rather than compiling a function that would
immediately bail back to the interpreter and pay guard overhead for nothing.

This was verified empirically: temporarily allowing `OpCall` and `OpGetGlobal`
through the verifier made `fib(30)` *slower* (606 ms vs 449 ms), confirming that
compiling these functions is a net loss until the native executor can actually
execute calls.

## pprof hot spots

Profiles are committed under `pkg/bench/testdata/profiles/`. Top frames:

| Workload | Dominant frame | Share | Reading |
|---|---|---:|---|
| `fib30` | `vm.(*VM).Run` | 83.8% | Interpreter dispatch — expected, recursion is not compiled |
| `loop10M` | `jit.CompileHotLoopBody.func2` | 100% | Fully native loop body; no interpreter frames at all |
| `strings` | `vm.(*VM).Run` | 25.0% | Remainder is allocation and GC (`writeHeapBitsSmall`) |
| `dictlist` | `vm.(*VM).Run` | 18.2% | Plus `mallocgc` 11.4% and `aeshashbody` 6.8% (map hashing) |
| `pingpong` | `vm.(*VM).Run` | 33.3% | Plus `aeshashbody` 16.7% and `memclrNoHeapPointers` 16.7% |

The `loop10M` profile is the clearest evidence that the JIT works: 100% of samples
land in generated native code, with zero interpreter frames.

## Known gaps

These are measured limitations, not aspirations:

1. **Recursive calls are interpreted.** The native executor has no call frames.
   Closing this gap requires a native calling convention and a frame layout the
   JIT can emit, which is the single largest remaining performance project.
2. **Attribute and method lookup is not inline-cached.** `oop100k` spends its time
   in map lookups on the instance dictionary.
3. **String building allocates per concatenation.** `strings` is dominated by
   allocation and GC rather than by dispatch.
4. **Map operations pay Go map hashing costs.** `aeshashbody` appears in both
   `dictlist` and `pingpong` profiles.

## Regression gate

`pkg/bench/regression_test.go` enforces a **10% tolerance** against
`pkg/bench/baseline.json`, with a 50 ms noise floor and a confirmation re-measure
for any over-budget sample. It runs in CI via the dedicated `benchmarks` job with
`AETHIUM_RUN_PERF=1`; a plain `go test ./...` skips it, because parallel package
execution makes wall-clock measurements meaningless.

To accept an intentional performance change:

```bash
go test ./pkg/bench/ -run TestBenchmarkRegressionGate -count=1 -update-bench-baseline
```
