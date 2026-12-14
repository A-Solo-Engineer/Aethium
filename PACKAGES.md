# Aethium Package System

Aethium has a built-in package manager for distributing and consuming
`.aeth` libraries.

## Project manifest — `aethium.toml`

Every Aethium project or package has an `aethium.toml` at its root:

```toml
[package]
name        = "my_project"
version     = "1.0.0"
description = "What this project does"
entrypoint  = "main.aeth"
license     = "MIT"

[dependencies]
requests = "^1.0.0"
mathutils = ">=0.3.0,<1.0.0"
```

### Version constraint syntax

| Constraint | Meaning |
|---|---|
| `^1.2.0` | Compatible with 1.x.x (>=1.2.0, <2.0.0) |
| `~1.2.0` | Patch-level (>=1.2.0, <1.3.0) |
| `>=1.0.0` | At least 1.0.0 |
| `>=1.0.0,<2.0.0` | Range |
| `1.2.3` | Exact version |

## CLI commands

### Initialize a new project

```bash
aethium pkg init my_project
```

Creates `aethium.toml` in the current directory.

### Install dependencies

```bash
aethium pkg install
```

Reads `aethium.toml`, resolves the dependency graph, downloads packages
from the registry, verifies SHA-256 integrity, and installs them into
the canonical `./.aethium_packages/` directory. Creates `aethium.lock` for reproducible builds.

### Lock file — `aethium.lock`

The lock file pins exact versions and integrity hashes:

```json
{
  "lockfile_version": 1,
  "packages": {
    "requests": {
      "name": "requests",
      "version": "1.0.0",
      "resolved": "https://github.com/user/aethium-requests/archive/v1.0.0.zip",
      "integrity": "sha256-abc123...",
      "dependencies": {}
    }
  }
}
```

Always commit `aethium.lock` to version control. Never commit installed
dependencies — add `.aethium_packages/` (and `./aethium_modules/` if used) to `.gitignore`.

## Using installed packages

```python
import requests

resp = requests.get("https://example.com")
print(resp.status)
```

Aethium searches for modules in this order:
1. Built-in stdlib
2. The calling script's directory
3. `.aethium_packages/` and `aethium_modules/` directories in the script's ancestor tree
4. The working directory's `.aethium_packages/`, `aethium_modules/`, then the working directory, `examples/`, and `pkg/`
5. User package caches (`~/.aethium/packages` and `~/.aethium_packages`)
6. Each directory in the `AETHIUM_PATH` environment variable, in path-list order, when the sandbox permits reading that variable

## Package registry

Aethium's package registry is hosted on GitHub:

```
https://raw.githubusercontent.com/A-Solo-Engineer/Aethium/main/registry/index.json
```

The `index.json` maps package names to version, download URL, and
SHA-256 hash.

### Publishing a package

To publish a package to the official registry:

1. Create a GitHub release of your package with a `.zip` asset
2. Compute the SHA-256 of the zip: `sha256sum yourpkg-v1.0.0.zip`
3. Open a PR to [A-Solo-Engineer/Aethium](https://github.com/A-Solo-Engineer/Aethium)
   adding your entry to `registry/index.json`:

```json
{
  "packages": {
    "yourpkg": {
      "version": "1.0.0",
      "url": "https://github.com/youruser/yourpkg/archive/refs/tags/v1.0.0.zip",
      "sha256": "your-real-sha256-hash-here"
    }
  }
}
```

### Package structure requirements

A valid Aethium package must contain:
- `aethium.toml` at the root
- At least one `.aeth` file
- An entrypoint matching the `entrypoint` field in `aethium.toml`

### Offline / local packages

### Offline / local packages & compatibility path

Dependencies managed by `aethium pkg install` are installed into `.aethium_packages/`.

For local packages or manual vendor workflows without registry access, Aethium also supports `./aethium_modules/` as a backward-compatible directory:

```
my_project/
  aethium.toml
  main.aeth
  .aethium_packages/     # Canonical directory created by 'aethium pkg install'
    requests/
  aethium_modules/       # Supported compatibility path for local/vendored packages
    mylib/
      aethium.toml
      mylib.aeth
```

Then import normally:

```python
import mylib
```

Both `.aethium_packages/` and `aethium_modules/` are searched automatically by the runtime module resolver.

## `.gitignore` recommendation

```gitignore
.aethium_packages/
aethium_modules/
*.aethc
```
