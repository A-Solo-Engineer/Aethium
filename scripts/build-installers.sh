#!/usr/bin/env bash
# scripts/build-installers.sh
# Cross-platform build script for Aethium installer bundles
set -euo pipefail

VERSION="${1:-1.4.0}"
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
INSTALLER_DIR="${ROOT_DIR}/installer"
PAYLOAD_DIR="${INSTALLER_DIR}/payload"
DIST_DIR="${ROOT_DIR}/dist"

echo "=========================================================================="
echo "           Aethium Cross-Platform Installer Builder v${VERSION}           "
echo "=========================================================================="

echo "[1/4] Building Aethium runtime binaries..."
mkdir -p "${PAYLOAD_DIR}"
export CGO_ENABLED=0

# Runtime targets
GOOS=windows GOARCH=amd64 go build -o "${PAYLOAD_DIR}/aethium-windows.exe" ./cmd/aethium
if [ ! -s "${PAYLOAD_DIR}/aethium-windows.exe" ]; then
    echo "Error: aethium-windows.exe was not created or is empty" >&2
    exit 1
fi
echo "  ✓ aethium-windows.exe built"

GOOS=darwin GOARCH=amd64 go build -o "${PAYLOAD_DIR}/aethium-mac" ./cmd/aethium
if [ ! -s "${PAYLOAD_DIR}/aethium-mac" ]; then
    echo "Error: aethium-mac was not created or is empty" >&2
    exit 1
fi
echo "  ✓ aethium-mac built"

GOOS=linux GOARCH=amd64 go build -o "${PAYLOAD_DIR}/aethium-linux" ./cmd/aethium
if [ ! -s "${PAYLOAD_DIR}/aethium-linux" ]; then
    echo "Error: aethium-linux was not created or is empty" >&2
    exit 1
fi
echo "  ✓ aethium-linux built"

echo "[2/4] Packaging extensions and examples..."
mkdir -p "${PAYLOAD_DIR}/editors/vscode"
VSIX_PATH="${ROOT_DIR}/editors/vscode/aethium-lang-${VERSION}.vsix"
if [ -f "${VSIX_PATH}" ]; then
    cp -f "${VSIX_PATH}" "${PAYLOAD_DIR}/editors/vscode/"
fi

echo -n "${VERSION}" > "${PAYLOAD_DIR}/version.txt"

if [ -d "${ROOT_DIR}/examples" ]; then
    mkdir -p "${PAYLOAD_DIR}/examples"
    cp -rf "${ROOT_DIR}/examples/"* "${PAYLOAD_DIR}/examples/"
else
    mkdir -p "${PAYLOAD_DIR}/examples"
    cat << 'EOF' > "${PAYLOAD_DIR}/examples/hello.aeth"
# Hello, Aethium!
print("Hello, World!")
EOF
fi

echo "[3/4] Building installer bundles..."
mkdir -p "${DIST_DIR}"
cd "${INSTALLER_DIR}"

GOOS=windows GOARCH=amd64 go build -ldflags "-X main.Version=${VERSION}" -o "${DIST_DIR}/AethiumSetup-${VERSION}-windows.exe" .
echo "  ✓ Windows installer generated"

GOOS=darwin GOARCH=amd64 go build -ldflags "-X main.Version=${VERSION}" -o "${DIST_DIR}/AethiumSetup-${VERSION}-mac" .
echo "  ✓ macOS installer generated"

GOOS=linux GOARCH=amd64 go build -ldflags "-X main.Version=${VERSION}" -o "${DIST_DIR}/AethiumSetup-${VERSION}-linux" .
echo "  ✓ Linux installer generated"

echo "[4/4] Done! Installer bundles generated in ${DIST_DIR}"
ls -lh "${DIST_DIR}"
