# Development

## Prerequisites

Aethium requires Go 1.22 or newer. On this repository, dot-source the local
environment script before building or testing:

```powershell
. .\scripts\dev-env.ps1
```

It keeps Go's build and module caches under `.cache/`, avoiding machine-wide
state and making local development repeatable.

## Common commands

```powershell
go test -timeout 2m ./...
go vet ./...
go build -o .\bin\aethium.exe .\cmd\aethium
.\build-installers.ps1
```

The installer build produces Windows, macOS, and Linux AMD64 artifacts in
`dist/`.

## Platform notes

The bytecode interpreter works on Windows. Native JIT execution currently is
not available on Windows, so JIT-specific regression tests are skipped there;
they remain enabled on supported non-Windows AMD64 platforms.
