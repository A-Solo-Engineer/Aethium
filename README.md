<div align="center">

# Aethium

**A fast, bytecode-compiled, Python-like language built on Go's runtime.**

Goroutines and channels are first-class language features.
Python ergonomics. Go concurrency. Native performance via JIT.

[![License: AGPLv3](https://img.shields.io/badge/License-AGPLv3-blue.svg)](LICENSE.md)
[![Version](https://img.shields.io/badge/version-1.4.0-green.svg)](https://github.com/A-Solo-Engineer/Aethium/releases)

</div>

---

## What is Aethium?

Aethium is a programming language that brings Python's familiar syntax
to Go's concurrency model. It compiles to bytecode and executes on a
stack VM with an optional native JIT on supported platforms. The Windows
runtime currently uses the bytecode interpreter.

```python
# Concurrent pipeline in Aethium
def worker(in_ch, out_ch):
    while True:
        n = in_ch.recv()
        if n is None:
            break
        out_ch.send(n * n)

jobs    = chan(10)
results = chan(10)

for _ in range(4):
    go worker(jobs, results)

for n in range(1, 9):
    jobs.send(n)
for _ in range(4):
    jobs.send(None)

squares = [results.recv() for _ in range(8)]
print(sorted(squares))
# [1, 4, 9, 16, 25, 36, 49, 64]
```

---

## Installation

Download the installer for your platform from
[Releases](https://github.com/A-Solo-Engineer/Aethium/releases/tag/v1.4.0):

| Platform | File |
|---|---|
| Windows | `AethiumSetup-1.4.0-windows.exe` |
| macOS | `AethiumSetup-1.4.0-mac` |
| Linux | `AethiumSetup-1.4.0-linux` |

**Windows:** Double-click the installer.

**macOS / Linux:**
```bash
chmod +x AethiumSetup-1.4.0-mac
./AethiumSetup-1.4.0-mac
```

Restart your terminal, then verify:

```bash
aethium version
```

No Go installation required.

---

## Quick start

```bash
# Run a script
aethium hello.aeth

# Interactive REPL
aethium

# One-liner
aethium -c "print('Hello, Aethium!')"

# Inspect bytecode
aethium disasm script.aeth

# Normalize trailing whitespace
aethium fmt script.aeth

# Run the available lint checks
aethium lint script.aeth

# Run tests
aethium test
```

---

## Language features

- Python-like syntax — indentation, `def`, `class`, `for`, `while`, `with`
- `go func()` and `chan(n)` — native CSP concurrency
- `async`/`await` coroutines
- `match`/`case` pattern matching
- `*args`, `**kwargs`, walrus operator (`:=`)
- Multiple inheritance with C3 MRO
- `@classmethod`, `@staticmethod`, `@property`, and limited `@dataclass`
  support (annotated fields are not recognized)
- Generators and generator expressions
- Type annotations (runtime-ignored, tooling-ready)
- Exception chaining (`raise X from Y`)
- Multi-clause comprehensions

---

## Performance

Aethium performance is workload-dependent. The native JIT provides strong acceleration on hot computational loops, while CPython remains faster on other workloads.

Benchmark snapshot from [BENCHMARKS.md](BENCHMARKS.md) and [COMPARISON.md](COMPARISON.md):

| Workload | Python | Aethium interpreter | Aethium JIT | Result |
|---|---:|---:|---:|---|
| Recursive Fibonacci `fib(30)` | **0.2467 s** | 0.6404 s | 0.9172 s | Python (3.72× faster) |
| 10M integer loop | **2.3836 s** | 4.4258 s | 5.0898 s | Python (2.14× faster) |
| 1M list comprehension | **0.1517 s** | 0.4108 s | 0.4320 s | Python (2.85× faster) |
| 200k prime calculation | 0.4259 s | 0.8232 s | **0.3019 s** | Aethium JIT (1.41× faster) |
| 100k OOP objects + method calls | **0.0749 s** | 0.1332 s | 0.1328 s | Python (1.77× faster) |

In repeated runs of the `200k prime calculation` workload (15 runs median):
- **Aethium JIT:** **0.2292 s**
- **Python:** 0.3903 s (~1.70× slower than JIT)
- **Aethium interpreter:** 0.6640 s (~2.90× slower than JIT)

The CLI enables JIT by default on supported platforms (Linux/macOS on AMD64/ARM64)
and uses the interpreter where native JIT is unavailable. Go embeddings default to
the interpreter unless `JITEnabled` is set. See [JIT.md](JIT.md) for runtime
selection details, and [BENCHMARKS.md](BENCHMARKS.md) and [COMPARISON.md](COMPARISON.md)
for full methodology, distributions, and reproduction instructions.

---

## Standard library

`math`, `random`, `time`, `json`, `os`, `sys`, `io`, `re`,
`pathlib`, `datetime`, `collections`, `itertools`, `functools`,
`subprocess`, `socket`, `csv`, `xml`, `argparse`, `logging`,
`unittest`, `cProfile`, `weakref`, `struct`, `copy`, `sync`

---

## Embedding in Go

Aethium is designed as an embeddable scripting engine:

```go
import (
    "aethium/pkg/engine"
    "aethium/pkg/sandbox"
    "aethium/pkg/vm"
)

eng := engine.NewEngineWithConfig(engine.Config{
    JITEnabled:     true,
    SecurityPolicy: sandbox.DefaultStrictPolicy(),
    NoExit:         true,
})
defer eng.Close()

eng.RegisterGoFunction("greet", func(args ...vm.Value) (vm.Value, error) {
    name := string(args[0].(vm.StringValue))
    return vm.StringValue("Hello, " + name + "!"), nil
})

eng.Execute("script.aeth", `print(greet("World"))`)
eng.WaitGoroutines()
```

See [EMBEDDING.md](EMBEDDING.md) for the full guide.

---

## VS Code extension

Install `aethium-lang-1.4.0.vsix` from the Releases page:

1. Open VS Code
2. `Ctrl+Shift+P` → `Extensions: Install from VSIX`
3. Select the downloaded `.vsix` file

Provides syntax highlighting and keyword support for `.aeth` files.

---

## Documentation

| Document | Description |
|---|---|
| [GETTING_STARTED.md](GETTING_STARTED.md) | First steps and overview |
| [SPECIFICATION.md](SPECIFICATION.md) | Language specification |
| [STDLIB.md](STDLIB.md) | Standard library reference |
| [EMBEDDING.md](EMBEDDING.md) | Go embedding guide |
| [JIT.md](JIT.md) | JIT compiler architecture |
| [SECURITY.md](SECURITY.md) | Sandbox configuration |
| [PACKAGES.md](PACKAGES.md) | Package system and registry |
| [PACKAGE_LISTING_GUIDE.md](PACKAGE_LISTING_GUIDE.md) | Step-by-step guide for listing a package in the registry |
| [BENCHMARKS.md](BENCHMARKS.md) | Benchmark methodology and results |
| [COMPARISON.md](COMPARISON.md) | Comparison with Python, Go, and Rust |
| [DEVELOPMENT.md](DEVELOPMENT.md) | Local setup, tests, and release builds |
| [EXAMPLES/README.md](EXAMPLES/README.md) | Runnable example catalogue |
| [CHANGELOG.md](CHANGELOG.md) | Version history |
| [LICENSE.md](LICENSE.md) | AGPLv3 License |
| [NOTICES.md](NOTICES.md) | Third-party notices |

---

## Building from source

Requires Go 1.22+.

```bash
git clone https://github.com/A-Solo-Engineer/Aethium.git
cd Aethium
go build -o aethium.exe ./cmd/aethium   # Windows
go build -o aethium ./cmd/aethium       # macOS / Linux
```

Run tests:

```bash
go test ./...
go test -race ./...
go test -bench=. ./pkg/engine/ ./pkg/vm/
```

Build installers for all platforms:

```powershell
.\build-installers.ps1
```

---

## License

Aethium is licensed under the
[GNU Affero General Public License v3.0 (AGPLv3)](LICENSE.md).

This software includes the Go runtime, copyright © The Go Authors,
licensed under BSD-3-Clause. See [NOTICES](NOTICES.md).

---

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md).
Report vulnerabilities privately — see [SECURITY.md](SECURITY.md).
