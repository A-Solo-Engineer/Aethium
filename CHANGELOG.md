# Changelog

## v1.4.0 — 2026-09-21

### Developer Tooling

- Compile-time caret diagnostics render the offending source line with a caret under the reported column; runtime errors currently print only the exception type and message
- "Did you mean" suggestions for `NameError` using Levenshtein distance over the identifiers in the file
- `aethium lsp`: JSON-RPC language server over stdio with diagnostics, completion, go-to-definition and hover
- VS Code extension now launches the language server (`editors/vscode/extension.js`)
- `aethium debug <file> [--break=LINE,...]`: module-level line breakpoints, stepping, and inspection of globals and locals; function-level breakpoints are not supported
- `aethium profile <file>`: per-function instruction counts plus the hottest source line
- Compiler emits source-line mappings for module-level instructions so tooling can map offsets to source

### Security

- Zero-trust sandbox defaults verified by `pkg/sandbox/capability_gate_test.go`; `--allow-os`, `--allow-net`, `--allow-fs[=dir]` and `--allow-all` opt-ins covered end to end
- JIT memory is W^X: `pkg/jit/wx_test.go` asserts pages are never simultaneously writable and executable
- Bytecode validation rejects malformed opcodes, truncated operands, out-of-range indices and stack underflow without panicking
- Package manager checksum verification, zip-slip rejection, path-traversal rejection and lockfile pinning covered by tests
- `os/exec`, `syscall` and `unsafe` usage audited and documented in `SECURITY.md`

### Testing & CI

- Differential testing (`pkg/difftest`) compares interpreter and JIT output over seeded random programs
- Conformance suite (`pkg/conformance`) maps `SPECIFICATION.md` §2–§15 to executable tests
- Fuzz targets for lexer, parser, bytecode and VM run clean
- CI matrix (Linux, macOS, Windows) with race detector, fuzz smoke, benchmarks and coverage
- Installer payload binaries are built in CI and no longer committed to the repository

### Language

- `async`/`await` coroutines with full lifecycle (create, await, cancel, exception propagation)
- Multi-clause comprehensions: `[x for row in m for x in row if x > 0]`
- Generator expressions inside function calls: `sum(x for x in items)`
- Type annotations: `x: int = 5`, `def f(n: int) -> str:`
- Chained assignment: `a = b = 0` (identifier, attribute, and index targets)
- `for` tuple unpacking: `for a, b in pairs:`
- Limited `@dataclass` decorator with `__init__`, `__repr__`, `__eq__`, and `is_dataclass()`; fields come from class attributes/slots, not annotations
- `SyntaxError`, `ParseError`, `CompileError` as proper exception subclasses with `filename`, `line`, `column`, `text`
- Relative imports: `from .utils import helper`
- Package-level `__init__.aeth`
- `sys.version_info` returns `(1, 4, 0)`

### VM & Runtime

- OOP property evaluation: fixed getter, setter, and deleter evaluation in `InstanceObject`, ensuring computed properties (`diameter`, `is_square`, `adult`) compute and return values correctly
- Custom `__repr__` and `__str__` closure execution in `InstanceObject.Str()` and built-in print formatting
- Sequence pattern matching wildcard (`_`) and tuple/list structural patterns
- Varargs parameter binding combined with keyword-only arguments (`*hobbies, email=None`)
- Elimination of global sandbox state in active execution: all standard library modules, VMs, and background goroutines enforce strictly isolated per-Engine sandbox instances
- Deeply isolated legacy sandbox compatibility: legacy global setters (`SetSandbox`, `SetSandboxPolicy`) in `pkg/stdlib/extra.go` are deprecated and safely isolated using policy deep-cloning (`Clone()`), ensuring legacy global mutations can never alter active or future Engine security policies
- Strict multi-tenant sandbox isolation: permissions in one Engine cannot affect or leak to another Engine
- Security-sensitive operation auditing: per-instance authorization on subprocess, filesystem, network, env, FFI, imports, and goroutines
- Interpreter vs JIT sandbox parity: compiled native code enforces identical authorization checks as bytecode interpreter
- JIT compilation cache isolation: separate JIT engines and caches per Engine instance
- JIT compiler — single-tier (hotness-triggered template and native machine code generation) with AMD64 and ARM64 backends
- Hot function and hot loop detection (threshold: 50 executions)
- Deoptimization with transparent fallback to interpreter
- Guard system: type mismatch, overflow, division-by-zero, explicit deopt
- Peephole fusion: `ADD + SETLOCAL` and `SUB + SETLOCAL` fused into single operation
- `OpListAppend` — list comprehensions with `if` filters no longer panic
- `MaxInstructions` limit checked every 1024 instructions (was every instruction)
- `MaxGoroutines` limit with atomic counter
- `Engine.Close()` — waits for all goroutines and releases resources
- `Engine.WaitGoroutines()` and `Engine.DrainGoroutineErrors()`
- `__class__` and `__class__.__name__` on all instances
- `calleeIdx` unused variable removed (was preventing compilation)
- Globals data race fully closed with `globalsMu` on all access paths
- stdlib propagated to spawned sub-VMs via provider callback
- `go test -race ./...` infrastructure with build-tag guarded files

### Known Issues & Platform Limitations

- Windows Native JIT: Native machine code execution is currently disabled on Windows (AMD64 / ARM64) due to Microsoft x64 ABI calling convention differences and shadow stack requirements; executions on Windows automatically fall back to the high-performance bytecode interpreter.
- In-Process Sandboxing: Aethium's sandbox operates cooperatively within the host Go process address space; multi-tenant cloud platforms executing completely untrusted code should pair Aethium with OS-level virtualization or containerization (Docker, gVisor, Firecracker).
- Foreign FFI Preemption: Blocking CGo FFI calls or long-running foreign functions must provide their own cancellation mechanisms as the cooperative VM instruction counter cannot preempt uncooperative native C routines.

### Configuration & CLI

- `aethium.toml` support: `[runtime] jit = true/false` configuration with directory tree discovery
- Hardened TOML parsing: duplicate key rejection (`runtime.jit`), duplicate section detection, syntax validation, strict boolean value type checking
- Accurate JIT platform availability: native JIT verified on Linux and macOS (AMD64/ARM64); clear error on unsupported platforms for `--jit`, and documented interpreter fallback for project configs
- Platform-aware `aethium config show`: reports effective runtime mode, configuration source, exact JIT availability, and OS/arch platform notes
- CLI runtime flags: `--jit` (enable JIT) and `--no-jit` (force bytecode interpreter)
- Three-tier configuration precedence: CLI flags > `aethium.toml` > default interpreter
- Strict conflicting flag rejection for `--jit` and `--no-jit`
- `aethium run [--jit|--no-jit] <source.aeth>`: explicit script runner subcommand
- Side-by-side benchmark reporting: `aethium --benchmark` separates bytecode compilation from execution time
- Cross-platform installer generation scripts: `build-installers.ps1` and `scripts/build-installers.sh` for Windows, macOS, and Linux bundles

### Compiler & Parser

- Sequence unpacking assignment to index, attribute, and slice targets: enables tuple and list element swapping such as `a[j], a[j + 1] = a[j + 1], a[j]` without TypeError or stack corruption
- Augmented assignment on index expressions: properly evaluates left-hand container and index with temporary symbol preservation, fixing chained indexing augmented assignment such as `c[i][j] += a[i][k] * b[k][j]` and `dp[x] += dp[x - coin]`
- Single-line loop suites with semicolon-separated statements: parser now processes all statements in a single-line block header (e.g., `for i in range(n + 1): dp[i][0] = 1; dp[0][i] = 1`)
- 15-project validation suite: 100% test parity verified against Python baselines across both bytecode interpreter and native JIT execution modes
- Constant folding optimizer: arithmetic, bitwise, unary, boolean, string, power
- `FoldConstants` called at compile time — constant expressions have zero runtime cost
- Chained assignment compilation for all target types

### Standard Library

- `pathlib`, `datetime`, `collections` (Counter, deque, defaultdict, OrderedDict)
- `itertools` (islice, chain, repeat, count), `functools` (partial, reduce)
- `subprocess`, `socket`, `csv`, `xml`, `argparse`, `logging`
- `unittest`, `cProfile`, `weakref`
- `struct` module (pack, unpack, calcsize)
- `copy` module (copy, deepcopy with circular reference safety)
- `re` module (regex)
- `ast` module (Aethium-side AST node classes mirroring compiler structs)
- `random.gauss(mu, sigma)`
- `collections.OrderedDict.set(key, value)`

### Sandbox & Security

- `sandbox.SecurityPolicy` with granular controls:
  `AllowedReadRoots`, `AllowedWriteRoots`, `AllowedHosts`,
  `AllowedEnvVars`, `MaxMemoryBytes`, `MaxExecutionTime`, `MaxGoroutines`
- `DefaultStrictPolicy()` and `DefaultPermissivePolicy()` presets
- Filesystem access hook enforced at runtime in all stdlib file operations
- Security violations raise `PermissionError` with structured messages

### Package Manager

- `pkg/pkgmgr` — dependency resolution, semver parsing, lockfile (`aethium.lock`)
- SHA-256 integrity verification on package downloads
- Registry backed by GitHub raw: `registry/index.json`
- `aethium pkg init`, `aethium pkg install`, `aethium pkg lock`
- Dependency installation into canonical `.aethium_packages/` directory, with compatibility support for local `./aethium_modules/`

### FFI

- `ffi.ToAethiumValue` — Go structs, slices, arrays, maps, interfaces, pointers, nil
- `ffi.ToGoValue` — reverse conversion
- `Engine.RegisterGoFunction()` and `Engine.RegisterModule()`
- `Engine.JIT()` and `Engine.Sandbox()` accessors

### Tooling & CLI

- `aethium doc <file.aeth>` — generate Markdown documentation
- `aethium test` — discover and run `*_test.aeth` / `test_*.aeth` files
- `aethium compile <file.aeth>` — produce `.aethc` bytecode files
- `aethium disasm <file.aethc>` — disassemble bytecode files
- `aethium diff <file.aeth>` — compare interpreted vs compiled bytecode
- Cross-platform installer: `AethiumSetup-1.4.0-windows.exe`, `-mac`, `-linux`
- VS Code extension updated with `go`, `chan`, `async`, `await` keywords

### Testing

- 60+ engine tests (consolidated into single `engine_test.go`)
- `pkg/compiler/optimizer_correctness_test.go`
- `pkg/compiler/chained_assign_test.go`
- `pkg/jit/` — equivalence, deoptimization, arch correctness, native execution, performance gates tests
- `pkg/vm/malformed_bytecode_test.go`
- `pkg/vm/benchmarks_test.go`
- `pkg/pkgmgr/` — semver, security, integration tests
- `pkg/sandbox/sandbox_test.go`
- `tests/` — `.aeth` test files for `aethium test`
- `BenchmarkPrime` frozen benchmark with JIT telemetry

### Documentation

- `SPECIFICATION.md` — formal language specification
- `STDLIB.md` — standard library reference
- `BENCHMARKS.md` — benchmark methodology and results
- `COMPARISON.md` — performance & feature comparison
- `JIT.md` — JIT architecture and configuration
- `SECURITY.md` — sandbox configuration for embedders
- `EMBEDDING.md` — Go embedding guide
- `PACKAGES.md` — package system and registry
- `GETTING_STARTED.md` — first steps and quickstart guide

---

## v1.3.0 — 2026-09-20

- `*args` and `**kwargs` in function definitions and calls
- Walrus operator (`:=`)
- `match`/`case` pattern matching
- `@classmethod`, `@staticmethod`, `@property` decorators
- Extended slice operations and multi-target unpacking (`a, *rest = [...]`)
- Exception chaining (`raise X from Y`) and `ExceptionGroup`
- C3 MRO linearization for multiple inheritance
- `super()` without arguments
- `ComplexValue`, `BytesValue`, `ByteArrayObject`, `FrozensetObject`, `MemoryViewObject`, `WeakRefObject`
- 14 extended stdlib modules
- Native Go FFI registry (`pkg/ffi`)
- Cross-platform setup wizard
- VS Code extension (`aethium-lang-1.3.0.vsix`)
- `aethium fmt`, `aethium lint`, `aethium pkg init`
- `aethium --disasm`, `aethium --benchmark`
- 62 tests passing

---

## v1.2.0

- User module imports (`.aeth` files)
- Circular import detection
- stdlib caching — `LoadModules()` called once at engine init

---

## v1.1.0

- Goroutine error tracking via `sync.WaitGroup` (replaced channel-based approach)
- Globals data race partially fixed
- `scanner.Err()` checked after REPL and config scan loops

---

## v1.0.0

- Initial release
- Lexer, Pratt parser, AST, bytecode compiler, stack VM
- Goroutines and channels as first-class language features
- Classes, inheritance, decorators, closures, comprehensions
- Exception handling with `try`/`except`/`finally`/`raise`
- Interactive REPL (`aethium`)
- 40+ engine tests
