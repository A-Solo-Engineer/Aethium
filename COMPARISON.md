# Aethium vs Python & Other Languages

This document compares Aethium's execution model and feature set with CPython, Go, and Rust. Performance figures are included only where the benchmark methodology and source of the measurements are clear.

---

## 1. Feature Matrix

| Feature | Aethium | CPython | Go | Rust |
| :--- | :---: | :---: | :---: | :---: |
| **Language Paradigm** | Dynamic / Object-Oriented | Dynamic / Object-Oriented | Statically Typed | Statically Typed / Systems |
| **Syntax Style** | Python-like | Python | C-family / Go | Expression-oriented |
| **Execution Model** | Bytecode VM + native JIT | Bytecode VM | Native Machine Code | Native Machine Code |
| **Global Interpreter Lock** | No | Yes in traditional CPython builds | No | No |
| **Concurrency Model** | Goroutines + channels | Threads / `asyncio` / multiprocessing | Goroutines + channels | Threads / async runtimes |
| **Binary Portability** | Native Go binary | Python runtime required | Native binary | Native binary |
| **Memory Management** | Go garbage collector | Reference counting + cyclic GC | Go garbage collector | Ownership / borrowing |
| **Embedding in Go** | Native Go package | Requires Python/C integration | Native | FFI / C bridge |
| **Comprehensions** | Supported | Supported | Not native | Iterator-based |
| **OOP & Inheritance** | Classes + inheritance / MRO | Classes + multiple inheritance | Structs / interfaces | Structs / traits |

Feature descriptions are architectural comparisons; they are not performance measurements.

---

## 2. Performance Comparison

### Local v44 benchmark snapshot

The following measurements were supplied from a local comparison of the v44 Aethium source against Python. They demonstrate **workload-dependent performance**, not a universal ranking.

| Workload | Python | Aethium interpreter | Aethium JIT | Result |
| :--- | ---: | ---: | ---: | :--- |
| Recursive Fibonacci `fib(30)` | **0.2467 s** | 0.6404 s | 0.9172 s | Python wins |
| 10M integer loop | **2.3836 s** | 4.4258 s | 5.0898 s | Python wins |
| 1M list comprehension | **0.1517 s** | 0.4108 s | 0.4320 s | Python wins |
| 200k prime calculation | 0.4259 s | 0.8232 s | **0.3019 s** | Aethium JIT wins |
| 100k OOP objects + method calls | **0.0749 s** | 0.1332 s | 0.1328 s | Python wins |

Relative to Python, the JIT was:

- **3.72× slower** on recursive Fibonacci.
- **2.14× slower** on the 10M integer loop.
- **2.85× slower** on the 1M list comprehension.
- **1.41× faster** on the 200k-prime workload.
- **1.77× slower** on the OOP workload.

This is the central performance conclusion for the current version:

> **Aethium's JIT is workload-dependent. It can outperform Python substantially on suitable hot computational paths, but Python remains faster on several common workloads in the supplied benchmark snapshot.**

---

## 3. Repeated Prime Benchmark

A separate 15-run measurement of the exact `count_primes(200_000)` program produced these distributions:

| Runtime | Median | Min | Max |
| :--- | ---: | ---: | ---: |
| **Aethium JIT** | **0.2292 s** | 0.2217 s | 0.2374 s |
| **Python** | **0.3903 s** | 0.3821 s | 0.4182 s |
| **Aethium interpreter** | **0.6640 s** | 0.6505 s | 0.6844 s |

Median comparison:

- Aethium JIT vs Python: approximately **1.70× faster**.
- Aethium JIT vs Aethium interpreter: approximately **2.90× faster**.
- Python vs Aethium interpreter: approximately **1.70× faster**.

This result is strong evidence that the JIT is effective for this particular hot-loop workload. It is **not evidence of universal superiority over Python**.

---

## 4. Why Results Vary

Benchmark results can change between runs and machines because of:

- CPU frequency scaling and thermal state.
- Operating-system scheduling and background processes.
- Memory pressure and garbage-collection activity.
- Go and Python runtime versions.
- Aethium JIT warm-up and compilation state.
- Process startup overhead.
- Different compiler/runtime builds and optimization settings.

For this reason, single-run comparisons should not be presented as definitive performance rankings.

---

## 5. Benchmark Methodology

For repeated comparisons:

1. Use identical source algorithms.
2. Use the same machine and runtime environment.
3. Warm up JIT-enabled executions where appropriate.
4. Run each workload multiple times.
5. Report the median as the primary result.
6. Report minimum and maximum to show run-to-run variation.
7. Avoid mixing results from different machines into one table without labeling them.
8. Do not convert one workload's speedup into a general language-wide speed claim.

The repository's own regression tests use median-based gates for selected workloads. Those gates are intended to detect Aethium performance regressions, not to establish superiority over another language.

---

## 6. Concurrency

Aethium's concurrency model is built around Go goroutines and channels. This is an architectural advantage for applications that want lightweight concurrent execution with Go-style channels.

However, the current documentation does **not** claim a universal numerical speedup over Python's `queue.Queue`, `threading`, or `asyncio`. Such a comparison depends heavily on workload design, scheduling, synchronization strategy, and whether the workload is CPU-bound or I/O-bound.

The correct claim is architectural:

> **Aethium exposes lightweight goroutine/channel concurrency through its Go-based runtime without relying on CPython's traditional GIL execution model.**

---

## 7. Why Choose Aethium?

Aethium is intended for cases where these characteristics are valuable together:

1. **Python-like ergonomics** with a bytecode-based execution model.
2. **Go-style concurrency** using goroutines and channels.
3. **Native JIT execution** for suitable hot paths.
4. **Go embedding** for applications that want an embeddable scripting runtime.
5. **A single native runtime** rather than requiring a separate Python installation.
6. **A sandbox/security layer** for controlled execution environments.

Performance should be evaluated against the specific workload rather than assumed from the language choice alone.

---

## 8. Bottom Line

Aethium should currently be described as:

> **A Python-like language with Go-based concurrency and a native JIT whose performance varies by workload.**

The strongest demonstrated result in the supplied benchmark data is the **200k-prime workload**, where Aethium JIT beats both the Aethium interpreter and Python. The same benchmark set also demonstrates that Python remains faster on several other workloads.
