# Aethium Package Listing Guide

This guide describes how to prepare an Aethium package and request that it be listed in the official GitHub-hosted registry.

## 1. Create the package

Use a separate repository or folder for the package. A minimal layout is:

```text
my-package/
  aethium.toml
  main.aeth
  README.md
  LICENSE
```

At minimum, the package must contain an `aethium.toml` at the root, at least one `.aeth` file, and an entrypoint matching `entrypoint`.

## 2. Write the package manifest

Create `aethium.toml` at the package root:

```toml
[package]
name = "my-package"
version = "1.0.0"
description = "Short description of the package"
entrypoint = "main.aeth"
license = "MIT"

[dependencies]
```

Use the package name consistently in imports, release assets, and registry entries. Use semantic versions such as `1.0.0`.

## 3. Make the package importable

Ensure the entrypoint and public modules work from a clean checkout. Test package imports using the package layout that consumers receive, not only local source paths.

Example entrypoint:

```python
__version__ = "1.0.0"

def hello(name):
    return "Hello, " + name
```

## 4. Test locally

Run the package's Aethium scripts and tests from a clean environment. For example:

```powershell
aethium run main.aeth
```

Confirm that all imports, entrypoints, dependencies, and documented examples work. Keep the package free of secrets and unnecessary generated files.

## 5. Publish a GitHub release

Create a GitHub tag matching the package version, such as `v1.0.0`, and publish a GitHub release for that tag. Upload one `.zip` archive containing the package contents.

The archive should have the package's `aethium.toml` and `.aeth` files at its root (or in the single top-level directory expected by the download URL). Test that the archive can be downloaded and extracted on Windows and Unix-like systems.

## 6. Calculate the archive checksum

Calculate SHA-256 for the exact archive uploaded to the release.

Linux/macOS:

```bash
sha256sum my-package-1.0.0.zip
```

Windows PowerShell:

```powershell
Get-FileHash .\my-package-1.0.0.zip -Algorithm SHA256
```

Record only the 64-character hexadecimal digest. Do not list the checksum of a source checkout or a differently assembled archive.

## 7. Fork and update the registry

Fork `A-Solo-Engineer/Aethium`, create a branch, and edit `registry/index.json`. Add or update the package entry:

```json
{
  "packages": {
    "my-package": {
      "version": "1.0.0",
      "url": "https://github.com/OWNER/my-package/releases/download/v1.0.0/my-package-1.0.0.zip",
      "sha256": "64_CHARACTER_SHA256_HEX"
    }
  }
}
```

Use the direct URL for the exact uploaded release asset and keep existing entries unchanged unless updating or removing a package in the same approved change.

## 8. Validate registry JSON

Confirm `registry/index.json` is valid JSON and that the package name, version, URL, and checksum are correct.

Python:

```bash
python -m json.tool registry/index.json
```

PowerShell:

```powershell
Get-Content .\registry\index.json -Raw | ConvertFrom-Json | Out-Null
```

## 9. Open a pull request

Open a pull request to `A-Solo-Engineer/Aethium` containing:

- the `registry/index.json` change;
- a link to the package repository and release;
- package version and description;
- checksum or evidence that the submitted checksum matches the release archive;
- a brief test summary.

Do not submit placeholder URLs or placeholder checksums. Maintainers may request a release asset rename, checksum correction, or additional package validation.

## 10. After listing

Once the registry entry is merged, verify installation using the registry URL and a clean project:

```text
[dependencies]
my-package = "1.0.0"
```

Run:

```bash
aethium pkg install
```

Confirm the resolved package, lockfile checksum, import, and documented example work. For a new release, publish the release asset, calculate its checksum, and submit a separate registry update unless the registry workflow defines a different process.

## Checklist

- [ ] `aethium.toml` is valid and entrypoint exists.
- [ ] Package works from a clean checkout.
- [ ] GitHub release/tag is published.
- [ ] Uploaded archive is stable and downloadable.
- [ ] SHA-256 matches the exact uploaded archive.
- [ ] `registry/index.json` is valid JSON.
- [ ] Pull request includes release and test links.
- [ ] Installed package imports successfully after listing.
