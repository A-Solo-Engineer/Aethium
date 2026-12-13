# Aethium contributor guide

## Setup

Use Go 1.22 or newer. In PowerShell, initialize the repository-local Go
environment before build or test commands:

```powershell
. .\scripts\dev-env.ps1
```

Do not commit `.cache/`, `bin/`, `dist/`, `.aethium/`, or
`.aethium_packages/`.

## Validation

Run the complete suite after Go changes:

```powershell
go test -timeout 2m ./...
go vet ./...
```

Use `aethium run --no-jit EXAMPLES\hello.aeth` to smoke-test an example on
Windows. Native JIT is unavailable on Windows; do not make Windows checks
depend on `--jit` succeeding.

## Change boundaries

- Preserve the default CLI sandbox. New filesystem, network, environment, or
  subprocess access must be opt-in and covered by tests.
- Keep package-manager cache data project-local under `.aethium\cache`.
- Treat the files in `EXAMPLES/` as runnable compatibility checks. Add one
  canonical example per concept; do not duplicate examples under another name.
- Update documentation when public CLI behavior, configuration, or supported
  platforms change.
