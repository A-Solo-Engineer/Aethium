# Aethium Security and Sandboxing

Aethium provides a granular sandbox system for controlling what scripts
can access when embedded in Go applications. This document covers the
sandbox guarantees, limitations, and legacy API behavior for embedders.
For reporting vulnerabilities, see `SECURITY.md` in the repo root.

## Overview

The sandbox is controlled via `sandbox.SecurityPolicy`, which can be
attached to the engine config. Two presets are provided:

```go
// Zero-trust — suitable for untrusted user scripts
policy := sandbox.DefaultStrictPolicy()

// Developer mode — suitable for trusted internal scripts
policy := sandbox.DefaultPermissivePolicy()
```

## SecurityPolicy fields

```go
type SecurityPolicy struct {
    AllowFilesystem   bool
    AllowedReadRoots  []string      // Directories scripts may read from
    AllowedWriteRoots []string      // Directories scripts may write to
    AllowEnv          bool
    AllowedEnvVars    []string      // Specific env vars allowed ("*" = all)
    AllowNetwork      bool
    AllowedHosts      []string      // Allowed hosts ("*" = public destinations; restricted IPs require an exact IP entry)
    AllowSubprocess   bool
    MaxMemoryBytes    int64         // 0 = no limit
    MaxExecutionTime  time.Duration // 0 = no limit
    MaxGoroutines     int           // 0 = no limit
}
```

## DefaultStrictPolicy

```go
{
    AllowFilesystem:   false,
    AllowedReadRoots:  []string{cwd},   // current directory only
    AllowedWriteRoots: []string{},      // no writes
    AllowEnv:          false,
    AllowedEnvVars:    []string{"PATH", "LANG", "TZ"},
    AllowNetwork:      false,
    AllowedHosts:      []string{},
    AllowSubprocess:   false,
    MaxMemoryBytes:    128 * 1024 * 1024, // 128 MB
    MaxExecutionTime:  10 * time.Second,
    MaxGoroutines:     50,
}
```

## DefaultPermissivePolicy

```go
{
    AllowFilesystem:   true,
    AllowedReadRoots:  []string{"/"},
    AllowedWriteRoots: []string{"/"},
    AllowEnv:          true,
    AllowedEnvVars:    []string{"*"},
    AllowNetwork:      true,
    AllowedHosts:      []string{"*"},
    AllowSubprocess:   true,
    MaxMemoryBytes:    1024 * 1024 * 1024, // 1 GB
    MaxExecutionTime:  300 * time.Second,
    MaxGoroutines:     1000,
}
```

## Attaching a policy

```go
import "aethium/pkg/sandbox"

eng := engine.NewEngineWithConfig(engine.Config{
    SecurityPolicy: sandbox.DefaultStrictPolicy(),
})
```

## Custom policy

```go
policy := &sandbox.SecurityPolicy{
    AllowFilesystem:   true,
    AllowedReadRoots:  []string{"/data/inputs"},
    AllowedWriteRoots: []string{"/data/outputs"},
    AllowEnv:          false,
    AllowedEnvVars:    []string{"LANG"},
    AllowNetwork:      false,
    AllowedHosts:      []string{},
    AllowSubprocess:   false,
    MaxMemoryBytes:    64 * 1024 * 1024,
    MaxExecutionTime:  5 * time.Second,
    MaxGoroutines:     10,
}

eng := engine.NewEngineWithConfig(engine.Config{
    SecurityPolicy: policy,
})
```

## Affected stdlib modules

| Module | Controlled by |
|---|---|
| `pathlib`, file I/O | `AllowFilesystem`, `AllowedReadRoots`, `AllowedWriteRoots` |
| `socket` | `AllowNetwork`, `AllowedHosts` |
| `subprocess` | `AllowSubprocess` |
| `os.environ` | `AllowEnv`, `AllowedEnvVars` |
| goroutines (`go`) | `MaxGoroutines` |

## Security errors

When a script violates the policy, it receives a `PermissionError`:

```
PermissionError: SecurityError: [filesystem] read access denied: /etc/passwd
PermissionError: SecurityError: [network] host not allowed: evil.com
PermissionError: SecurityError: [subprocess] subprocess execution not allowed
```

## CLI Defaults and Sandbox Flags

Starting in Aethium 1.4.0, the CLI (`aethium run`) is **sandboxed by default**:
- Subprocess execution (`os.system`, `subprocess.run`, `os.popen`) is **blocked by default**.
- Network access (`http.get`, `http.post`, `socket`) is **blocked by default**.
- Filesystem write access is **blocked by default**; read access is restricted to the current working directory.
- Environment variables are restricted to safe standard variables (`PATH`, `LANG`, `TZ`).

To grant privileges to a script, explicit opt-in CLI flags must be provided:
- `--allow-os` (or `--allow-subprocess`): permits external command execution and full environment access.
- `--allow-net` (or `--allow-network`): permits outbound access to public network destinations; restricted IP addresses remain blocked.
- `--allow-fs[=path]`: permits filesystem read/write access (optionally scoped to a path).
- `--allow-all`: grants OS, filesystem, and public network access for trusted local debugging; restricted IP addresses remain blocked.

HTTP requests accept only HTTP(S) URLs without user information, follow at most five redirects, and check each redirect against the active network policy. The client has a 30-second total timeout, a 10-second response-header timeout, and a 10 MiB response-body limit; read and size errors are returned. Each destination is resolved, all returned addresses are checked, and the connection is pinned to a validated IP. Loopback, link-local, private, carrier-grade NAT, unique-local, unspecified, multicast, and metadata addresses require an exact IP entry in `AllowedHosts`; `*` only permits public destinations. HTTP connections bypass environment-configured proxies. The CLI's `--allow-net` flag does not provide an IP allowlist override; embedders can explicitly allow an IP through `SecurityPolicy.AllowedHosts`.

## Security Audit: Uses of os/exec, syscall, and unsafe

An exhaustive codebase audit was conducted across `pkg/stdlib`, `pkg/pkgmgr`, and `pkg/jit`. All identified uses are documented, justified, and secured with strict mitigations below:

### 1. `os/exec` Usage

| Location | Invocation | Justification | Mitigation & Sandboxing |
|---|---|---|---|
| `pkg/stdlib/extra.go:1190` | `exec.Command` in `subprocess.run` | Standard library support for executing external helper utilities. | Strictly protected by `CheckSubprocessAllowedWithSandbox(sb)`. Blocked by default in both CLI and Engine unless `--allow-os` or `AllowSubprocess: true` is explicitly granted. |
| `pkg/stdlib/extra.go:1233` | `exec.Command` in `subprocess.check_output` | Standard library support for capturing process output. | Strictly protected by `CheckSubprocessAllowedWithSandbox(sb)`. Blocked by default. |
| `pkg/stdlib/stdlib.go:400` | `exec.Command("sh", "-c", ...)` in `os.system` | Python-compatible shell command invocation. | Strictly protected by `CheckSubprocessAllowedWithSandbox(sb)`. Blocked by default. |
| `pkg/stdlib/stdlib.go:419` | `exec.Command("sh", "-c", ...)` in `os.popen` | Python-compatible piped shell command execution. | Strictly protected by `CheckSubprocessAllowedWithSandbox(sb)`. Blocked by default. |

### 2. `pkg/pkgmgr` Audit

| Location | Usage | Status | Justification / Defense |
|---|---|---|---|
| `pkg/pkgmgr/*` | `os/exec`, `syscall`, `unsafe` | **Zero occurrences** | Package manager is implemented entirely in safe, managed Go without external process spawning, raw syscalls, or memory unsafety. |
| `pkg/pkgmgr/pkgmgr.go:405` | Zip extraction (`ExtractZip`) | Zip-slip Defense | Rejects null bytes, absolute paths, `..` directory traversal, and symlinks. Validates target boundaries before extraction. |
| `pkg/pkgmgr/pkgmgr.go:1140` | Package fetch (`FetchPackageWithChecksum`) | Integrity Checksum | Enforces SHA-256 pre-extraction checksum verification against lockfile integrity hashes. |
| `pkg/pkgmgr/pkgmgr.go:1306` | Lockfile installation (`InstallFromLockfile`) | Version Pinning | Reproducible lockfile installation strictly enforces pinned versions and SHA-256 integrity hashes from `aethium.lock`. |

### 3. `syscall` and `unsafe` in `pkg/jit`

| Location | Usage | Justification | Mitigation & Security Guarantees |
|---|---|---|---|
| `pkg/jit/execmem.go:7,8` | `syscall.Mmap`, `syscall.Mprotect`, `syscall.Munmap`, `unsafe.Pointer` | Page-aligned memory allocation for native machine code execution on POSIX systems. | **W^X Enforcement (Write XOR Execute)**: Memory is never simultaneously writable and executable. Allocated as `PROT_READ\|PROT_WRITE` during machine code generation, then transitioned via `mprotect` to `PROT_READ\|PROT_EXEC` before execution. Write attempts while executable are forbidden without explicit revocation. |
| `pkg/jit/invoke_posix.go:7` | `unsafe.Pointer` | Bridging raw native machine code addresses to Go callable function pointers. | Restricted to verified machine code generated by the JIT compiler. Only enabled on supported architectures (`amd64`, `arm64`) with strict alignment and bounds checks. |
| `pkg/jit/execmem_windows.go:7` | `unsafe.Pointer` with `VirtualAlloc`, `VirtualProtect` | Executable memory management on Windows platforms. | Follows identical W^X lifecycle: allocated with `PAGE_READWRITE`, transitioned to `PAGE_EXECUTE_READ` upon finalization. |

### 4. Bytecode Deserialization Validation (`pkg/bytecode/serializer.go`)

Binary `.aethc` bytecode loading is protected against malformed or malicious inputs:
- **Panic Protection**: `Deserialize` and `DeserializeBytecode` recover all panics from corrupt byte streams, converting them into structured errors.
- **Resource Limits**: Strict bounds on string length (16 MB), instructions length (32 MB), constants count (1,000,000), names count (1,000,000), parameter counts (65,536), and recursion nesting depth (128).
- **Opcode Validity**: Every instruction is verified against known opcodes and operand byte widths to prevent out-of-bounds byte reads.
- **Operand Bounds**: Constant indices, variable indices, and jump target offsets are verified to stay within allocated table and instruction boundaries.
- **Stack-Depth Verification**: An abstract evaluation stack model simulates the push/pop effect of every instruction, preventing stack underflows and stack overflow crashes.

### 5. Verification

Every claim above is enforced by an automated test, so the audit cannot silently rot:

| Claim | Test |
|---|---|
| Default policy denies fs / net / process / env | `pkg/sandbox/capability_gate_test.go` — `TestDefaultPolicyDeniesEverything` |
| Each opt-in grants exactly one capability | `TestOptInFlagsGrantExactlyOneCapability` |
| Host allowlists are enforced | `TestHostAllowlistIsEnforced` |
| Path traversal cannot escape a granted root | `TestPathTraversalIsRejected` |
| CLI is sandboxed by default end-to-end | `cmd/aethium/sandbox_flags_test.go` — `TestCLISandboxDefaultsBlockDangerousOperations` |
| `--allow-os` / `--allow-fs=` / `--allow-all` work | `TestCLIAllowOSGrantsSubprocess`, `TestCLIAllowFSGrantsScopedWrite`, `TestCLIAllowAllGrantsEverything` |
| JIT memory is never RWX | `pkg/jit/wx_test.go` — `TestExecutableMemoryIsNeverRWX` (reads `/proc/self/maps`) |
| `Write()` always seals to RX | `TestWriteSealsMemory` |
| Oversized code cannot overflow the page | `TestWriteRejectsOversizedCode` |
| Malformed bytecode is rejected, never panics | `pkg/bytecode/validation_hardening_test.go` |
| Stack-depth limits are enforced | `TestValidationRejectsStackOverflow` |
| Zip-slip and path traversal are rejected | `pkg/pkgmgr/security_test.go` — `TestZipSlipAndPathTraversalDefenses` |
| Checksums and lockfile pinning are enforced | `TestChecksumVerificationAndLockfilePinning` |

Run them all with:

```bash
go test ./pkg/sandbox/ ./pkg/jit/ ./pkg/bytecode/ ./pkg/pkgmgr/ ./cmd/aethium/
```

---

## Per-Instance Sandbox Isolation Guarantee

In Aethium, there is zero global sandbox state. Each Engine instance encapsulates
its own independent `Sandbox` and `SecurityPolicy`. Creating or executing one Engine
with permissive permissions (or updating its state) cannot weaken, alter, or leak
privileges to another Engine instance.

```go
// Safe multi-tenant embedding pattern:
// Engine A: Restricted untrusted user code
engA := engine.NewEngineWithConfig(engine.Config{
    SecurityPolicy: sandbox.DefaultStrictPolicy(),
})
defer engA.Close()

// Engine B: Permissive host administration code
engB := engine.NewEngineWithConfig(engine.Config{
    SecurityPolicy: sandbox.DefaultPermissivePolicy(),
})
defer engB.Close()

// Even when running concurrently, engA remains completely restricted.
```

## Interpreter and JIT Security Parity

Aethium guarantees absolute security parity between the bytecode interpreter and
the JIT compiler. JIT-compiled hot functions and loops enforce the exact same
authorization checks on every resource access (filesystem, networking, subprocesses).
Compiled JIT caches are strictly separated per Engine instance and cannot be shared
across different security contexts.

## Concurrency and Goroutine Inheritance

Goroutines spawned via the `go` keyword inherit the originating VM's sandbox context.
Sub-VMs and worker routines execute within the same security policy, and active
goroutines are counted toward the Engine's `MaxGoroutines` budget.

## Safe Failures and Error Handling

All security-sensitive operations fail closed. When an operation is denied or an
authorization check cannot be established (or an execution context is missing a sandbox),
execution immediately aborts with a `PermissionError` rather than falling through to
unrestricted host execution.

## Sandbox Guarantees

Aethium provides concrete security guarantees for host applications embedding untrusted scripts:

1. **Per-Instance Zero-Trust Isolation**: There is zero global sandbox state in the active runtime. Each `Engine` instance maintains its own dedicated `Sandbox` and `SecurityPolicy`. Operations, state changes, or permissive configurations in one Engine cannot weaken, mutate, or leak privileges to another Engine.
2. **Fail-Closed Default**: If an authorization context is missing, or an operation is not explicitly allowed by the security policy, execution aborts immediately with a descriptive `PermissionError` (never silent fall-through).
3. **Interpreter and JIT Parity**: The bytecode interpreter and the JIT compiler enforce identical capability checks. JIT-compiled hot loops and native specialized blocks verify filesystem, subprocess, network, and environment permissions on every invocation. JIT code caches are strictly isolated per Engine instance.
4. **Concurrency and Goroutine Inheritance**: Background goroutines spawned via the `go` keyword inherit the parent VM's sandbox context. All child goroutines execute under the exact same security policy and count against the Engine's `MaxGoroutines` budget.
5. **Path Canonicalization & Traversal Defense**: Filesystem checks resolve absolute canonical paths and prevent directory traversal escapes (`../`), prefix collisions (`/allowed_dir_evil`), null-byte injections (`\x00`), and symlink escapes outside configured roots.
6. **Network & Host Isolation**: Network access requires explicit enablement (`AllowNetwork: true`) and whitelist validation (`AllowedHosts`). HTTP requests parse and authorize each URL, validate all resolved IPs, and connect only to a validated address. Restricted addresses (including loopback and cloud metadata) are blocked unless that exact IP is explicitly allowlisted.

## Sandbox Limitations

While Aethium provides robust capability sandboxing, embedders should be aware of the following design limitations:

1. **In-Process Cooperative Sandboxing**: The sandbox operates within the Go process address space. It provides capability-based access control rather than kernel-level hardware virtualization (such as Linux cgroups, namespaces, or seccomp-bpf filters).
2. **Memory Quotas**: `MaxMemoryBytes` checks live VM stack/global script values, including strings, bytes, byte arrays, lists, tuples, dictionaries, sets, frozen sets, and memory views. It is per-VM accounting; it does not measure host RSS or restrict temporary allocations between VM checkpoints, FFI/native code, or external Cgo libraries.
3. **Instruction Quotas and Timeouts**: `MaxExecutionTime` and instruction counting are evaluated at loop back-edges, function calls, and VM instruction dispatch cycles. Long-running or blocking foreign C/Go FFI functions must implement their own context cancellation.
4. **Subprocess Privileges**: When `AllowSubprocess: true` is granted, spawned subprocesses run with the host OS user permissions. Host environments running completely untrusted multi-tenant workloads should pair Aethium with OS-level containers (Docker, gVisor, or Firecracker).

## Legacy Global APIs (Deprecated)

Legacy global functions in `pkg/stdlib/extra.go` (`SetSandbox`, `SetSandboxPolicy`,
`SetSecurityOptions`, and non-parameterized `Check*Allowed` functions) are deprecated.
They are maintained solely for backwards compatibility with legacy single-tenant scripts.

When invoked, `SetSandbox` and `SetSandboxPolicy` automatically clone any passed
`SecurityPolicy` via `Clone()`, guaranteeing that legacy modifications operate on an
isolated copy and can NEVER mutate or weaken the active `SecurityPolicy` of any running
or future `Engine` instance.

All modern and multi-tenant applications MUST attach `sandbox.SecurityPolicy` directly
to `engine.Config`. Engine-scoped FFI functions (`RegisterGoFunction` and `RegisterModule`)
are strictly isolated to their originating Engine instances and do not pollute global
registries.

## Cross-Engine Authorization Isolation

Aethium supports embedding multiple independently configured engines in one
process. Authorization state must never leak between them.

### Per-engine state (authoritative)

Each `engine.Engine` owns its own `*sandbox.Sandbox`, built from
`engine.Config.SecurityPolicy`. All execution paths inside the VM use the
`*WithSandbox(sb)` variants (`CheckSubprocessAllowedWithSandbox`,
`CheckNetworkAllowedWithSandbox`, `CheckFilesystemAllowedWithSandbox`), which read
only the engine's own sandbox. Two engines with different policies therefore
cannot observe each other's grants.

### Legacy global state (compatibility only)

`pkg/stdlib/extra.go` retains a package-level fallback for embedders written
against pre-1.3 APIs:

| Symbol | Status |
|---|---|
| `currentSandbox` | Deprecated. Set only via `SetSandbox`. |
| `allowSubprocess`, `allowNetwork`, `allowFilesystem`, `allowEnvironment` | Deprecated. Set only via `SetSecurityOptions` / `SetSandboxPolicy`. |
| `SetSandbox`, `SetSecurityOptions`, `SetSandboxPolicy` | Deprecated setters. |
| `CheckSubprocessAllowed`, `CheckNetworkAllowed`, `CheckFilesystemAllowed` | Deprecated getters, used only when no per-engine sandbox is present. |

**Isolation guarantees, enforced by tests in `pkg/stdlib/isolation_test.go`:**

1. `SetSandbox` stores a **clone** of the supplied sandbox. Mutating the caller's
   sandbox afterwards cannot widen the global policy
   (`TestLegacySetSandboxClonesPolicy`).
2. The deprecated setters mutate only the global fallback. They cannot reach into
   a sandbox owned by an independently configured engine
   (`TestLegacySettersDoNotAffectPerEngineSandbox`).
3. Two sandboxes created with different policies never observe each other's grants
   (`TestTwoEnginesKeepIndependentPolicies`).
4. With no sandbox and no legacy opt-in, every capability is denied
   (`TestDefaultDenyWhenNoSandboxConfigured`).

### Unavoidable compatibility limitations

- The legacy globals are **process-wide**. If an embedder calls
  `SetSandboxPolicy(true, ...)` and then runs code through an engine that was
  constructed *without* a `SecurityPolicy`, that engine inherits the widened
  global policy. This is inherent to a process-wide fallback and cannot be fixed
  without breaking the deprecated API.
- **Mitigation**: `engine.NewEngine()` always constructs an explicit
  default-deny `SecurityPolicy`, so engines created through the public
  constructor never consult the globals. Only hand-built VMs that bypass
  `engine.Config` can reach the fallback.
- The deprecated getters are not safe to call concurrently with
  `SetSandboxPolicy` for *policy semantics* (they are mutex-protected, so there is
  no data race, but a check may observe either the old or the new policy). Use
  per-engine sandboxes for deterministic behavior.

### Default-deny and opt-in permissions

Execution is denied by default. Every capability requires an explicit grant:

| Capability | CLI opt-in | Embedder opt-in |
|---|---|---|
| Subprocess / environment | `--allow-os` | `SecurityPolicy{AllowSubprocess: true}` |
| Network / sockets | `--allow-net` (public destinations) | `SecurityPolicy{AllowNetwork: true, AllowedHosts: []string{"*"}}` |
| Filesystem | `--allow-fs[=path]` | `SecurityPolicy{AllowFilesystem: true}` |
| All of the above | `--allow-all` | all fields `true` |

`--allow-fs=path` scopes writes to that subtree; paths are resolved and checked
for traversal before use. `--allow-all` is intended for trusted local debugging
only and is documented as such in `aethium help`.
