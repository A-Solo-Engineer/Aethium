# Aethium Configuration (`aethium.toml`)

Aethium projects can configure runtime behavior using a project-level `aethium.toml` file.

## File Discovery

When executing `aethium run <file.aeth>` or inspecting with `aethium config show`, Aethium searches for `aethium.toml` starting from the directory containing the script (or current working directory) and walks upwards through parent directories until a configuration file is found.

If no `aethium.toml` is found in the directory hierarchy, Aethium defaults to the standard bytecode interpreter (`jit = false`).

## Configuration Precedence

Runtime mode resolution follows a strict three-tier precedence hierarchy:

1. **Explicit CLI Flags**: `--jit` (force native JIT) or `--no-jit` (force bytecode interpreter). CLI flags always take the highest precedence.
2. **Project File (`aethium.toml`)**: `[runtime] jit = true` or `false`.
3. **Default**: Standard bytecode interpreter (`jit = false`).

Specifying conflicting CLI flags simultaneously (`--jit` and `--no-jit`) is rejected with a fatal error.

## Supported Syntax

```toml
# Project runtime settings
[runtime]
jit = true   # Enable single-tier JIT compilation on supported platforms
```

### Supported Sections and Keys

| Section | Key | Type | Allowed Values | Description |
|---|---|---|---|---|
| `[runtime]` | `jit` | boolean | `true`, `false` | Enables single-tier JIT compilation for hot loops and functions |

## Parser Rules and Limitations

The `aethium.toml` parser is intentionally lightweight, deterministic, and strict to avoid ambiguity in runtime behavior:

1. **Section Headers**: Standard single brackets `[section]`.
   - **Limitation**: Array of tables (`[[...]]`) is explicitly unsupported and causes a parse error.
   - **Limitation**: Inline tables (`{ key = "val" }`) are unsupported.
   - Section names must not contain spaces, tabs, or quotes.
   - Duplicate sections (e.g. two `[runtime]` headers) are rejected.
2. **Key-Value Pairs**: Format must be `key = value`.
   - Keys must not contain spaces or quotes.
   - Empty keys or missing values are rejected.
   - Duplicate keys in the same section are rejected.
   - Unknown keys in `[runtime]` are strictly rejected to prevent typos.
3. **Value Typing**:
   - `runtime.jit` requires a strict boolean literal: `true` or `false`.
   - String literals (`"true"`, `'false'`) and integer values (`1`, `0`) are rejected with a type error.
4. **Comments**: Comments start with `#` and can appear on their own line or inline after values.

## Inspecting Configuration

Inspect how Aethium resolves your project's configuration without running any code:

```bash
$ aethium config show
Runtime Mode:   jit
Source:         project file (/workspace/project/aethium.toml)
Config File:    /workspace/project/aethium.toml
JIT Available:  true
```
