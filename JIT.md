# Aethium JIT Compiler

Aethium v1.4.0 features a single-tier, hotness-triggered JIT compiler that compiles computationally intensive functions and loops directly to native machine code at runtime.

## How it works

Aethium uses a single-tier JIT compilation model with transparent interpreter fallback:

```
[ Bytecode Interpreter ]
        │
   (50 executions / loop iterations)
        ▼
[ Single-Tier JIT Compiler ] ──(Guard Trip / Unsupported)──► [ Interpreter Fallback ]
        │
[ Native Machine Code (AMD64 / ARM64) ]
```

All Aethium code begins execution within the high-performance bytecode interpreter. As execution proceeds:

1. **Hotspot Tracking**: Every function call and backward jump (loop iteration) increments an invocation counter.
2. **Single-Tier Native Compilation**: When the counter reaches the hotness threshold (default: 50), the JIT compiler specializes the target function or loop body directly to native machine code via:
   - **Pattern Recognition**: `DetectHotLoopPatterns` identifies integer arithmetic, range loops, accumulator updates, and array traversals.
   - **Intermediate Representation (IR)**: Lowers bytecode into Aethium's internal linear IR (`IRFunction`) with typed opcodes.
   - **Register Allocation**: Linear scan register allocation assigns physical CPU registers without multi-tier re-profiling overhead.
   - **Machine Code Generation**: Emits target machine code for AMD64 (System V ABI) or ARM64 (Linux aarch64 & macOS Apple Silicon).
   - **Memory & Code Safety Verification**: Allocates memory pages (`mmap` RWX) verified by `VerifyMachineCodeSafety` (checking size bounds <= 64KB and architectural return opcodes `0xC3` for AMD64, `0xD65F03C0` for ARM64).
   - **Fast Native Dispatch**: Invoked via `SafeNativeInvoke` from the VM execution loop. On POSIX, faults raised by generated machine code are not recovered and may terminate the process.
3. **Guards & Interpreter Fallback**: Specialized paths use type, division-by-zero, loop-bound, and (in some paths) integer-overflow guards. Guard coverage varies: the unboxed loop executor does not check arithmetic overflow, while the interpreter uses signed 64-bit wraparound. Implemented guards can fall back to the interpreter; they do not contain hardware faults from generated machine code.

## Platform support

| Platform | Architecture | JIT Status | Fallback Behavior |
|---|---|---|---|
| Linux | AMD64 (x86_64) | Full native compilation | Transparent deopt to interpreter |
| Linux | ARM64 (aarch64) | Full native compilation | Transparent deopt to interpreter |
| macOS | AMD64 (x86_64) | Full native compilation | Transparent deopt to interpreter |
| macOS | ARM64 (Apple Silicon) | Full native compilation | Transparent deopt to interpreter |
| Windows | AMD64 / ARM64 | Interpreted fallback | Explicit error on `--jit`, graceful fallback on project config |
| Other OS | Any | Interpreted fallback | Explicit error on `--jit`, graceful fallback on project config |

Windows support operates in interpreted mode because the Microsoft x64 ABI differs from
the System V ABI used on Linux/macOS, and safe native memory allocation requires different
calling conventions and stack space. If a user explicitly specifies `--jit` on Windows or
another unsupported platform, the CLI returns an error. On Windows/AMD64, the message is:
`Error: JIT compilation is unavailable on windows/amd64. Run without --jit or with --no-jit to use interpreter.`
When enabled via project configuration (`aethium.toml`), Aethium logs a diagnostic note
and safely executes via the high-performance bytecode interpreter.

## Configuration & Precedence

Aethium supports configuring the runtime mode through CLI flags, project configuration, or Go embedding:

### 1. Precedence Hierarchy
Runtime mode resolution follows a strict three-tier hierarchy:
1. **Explicit CLI Flag**: `--jit` (forces JIT) or `--no-jit` (forces standard interpreter).
2. **Project Configuration**: `[runtime] jit = true/false` inside `aethium.toml`.
3. **Default**: The CLI enables JIT on supported platforms (Linux/macOS on AMD64/ARM64); otherwise it uses the bytecode interpreter.

| CLI Option | `aethium.toml` Setting | Effective Runtime |
|---|---|---|
| None | `jit = true` | JIT |
| None | `jit = false` | Interpreter |
| `--jit` | `jit = false` | JIT (CLI flag override) |
| `--no-jit` | `jit = true` | Interpreter (CLI flag override) |
| None | (missing file/field) | JIT on supported platforms; otherwise interpreter |

Conflicting CLI flags (specifying both `--jit` and `--no-jit`) are rejected immediately with an error.

### 2. Project `aethium.toml`
Configure your project's default runtime mode:

```toml
[runtime]
jit = true # or false to force interpreter
```

Aethium discovers `aethium.toml` starting from the script directory and searching parent directories up to the project root.

### 3. Inspecting Runtime Configuration
Use `aethium config show` to inspect the effective runtime mode without executing user code:

```bash
$ aethium config show
Runtime Mode:   jit
Source:         project file (/workspace/project/aethium.toml)
Config File:    /workspace/project/aethium.toml
JIT Available:  true

$ aethium config show --no-jit
Runtime Mode:   interpreter
Source:         cli flag (--no-jit)
Config File:    /workspace/project/aethium.toml
JIT Available:  true
```

### 4. Go Embedding API
When embedding Aethium in Go, a zero-valued config (including `engine.NewEngine()`)
uses the interpreter. Enable JIT explicitly with `JITEnabled: true`:

```go
eng := engine.NewEngineWithConfig(engine.Config{
    JITEnabled: true,
})
defer eng.Close()
```

The CLI's platform-aware JIT default is resolved separately from the Go embedding API.

## Security Parity & Cache Isolation
JIT execution cannot weaken sandbox policies or inherit another engine's permissions.
Every privileged operation within JIT-compiled loops re-evaluates the calling Engine's
sandbox permissions. JIT compilation caches are scoped per Engine instance, preventing
cross-tenant code reuse.

## What gets compiled

The JIT targets:

- **Hot functions** — any function called 50+ times
- **Hot loops** — any loop that iterates 50+ times

Pure arithmetic loops, recursive functions, and OOP method calls all
benefit most. Tight loops with no function calls benefit least (see
benchmarks).

## Guard system

The JIT generates type guards before each arithmetic operation. If a
guard fails at runtime (e.g. a variable expected to be `int` is now
`float`), it triggers deoptimization:

```
GuardTypeMismatch    — operand type changed since compilation
GuardOverflow        — integer overflow detected
GuardDivisionByZero — division by zero in native code
GuardDeoptRequested  — explicit deoptimization request
```

## JIT stats

Access JIT telemetry from Go:

```go
eng := engine.NewEngine()
// ... run some code ...
stats := eng.JIT().Stats()
fmt.Printf("Compiled: %d, Deoptimizations: %d\n",
    stats.Compilations, stats.Deoptimizations)
```

## Inspecting JIT behavior

Use `aethium diff` to compare interpreted vs JIT-compiled bytecode:

```bash
aethium diff myscript.aeth
```

Use `aethium disasm` to inspect what the compiler produces before JIT:

```bash
aethium disasm myscript.aeth
```
