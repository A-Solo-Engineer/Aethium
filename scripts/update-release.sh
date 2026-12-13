#!/usr/bin/env bash
set -e

ROOT_DIR="/workspace/app-f8vhu7jd5qtd"
cd "$ROOT_DIR"

export PATH="/usr/local/go/bin:$PATH"

echo "=== 1. Building payload binaries ==="
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o installer/payload/aethium-linux ./cmd/aethium
CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -ldflags="-s -w" -o installer/payload/aethium-mac ./cmd/aethium
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags="-s -w" -o installer/payload/aethium-windows.exe ./cmd/aethium

echo "=== 2. Staging source archive ==="
rm -rf /tmp/aethium_pkg && mkdir -p /tmp/aethium_pkg
cp -r cmd pkg tests examples editors installer registry scripts /tmp/aethium_pkg/
cp BENCHMARKS.md build-installers.ps1 CHANGELOG.md COMPARISON.md CONFIG.md CONTRIBUTING.md EMBEDDING.md GETTING_STARTED.md go.mod JIT.md LICENSE.md NOTICES.md PACKAGES.md SECURITY.md SPECIFICATION.md STDLIB.md /tmp/aethium_pkg/
cp tasks/README.md /tmp/aethium_pkg/README.md
cp tasks/.gitignore /tmp/aethium_pkg/.gitignore
mkdir -p /tmp/aethium_pkg/registry
cp tasks/index.json /tmp/aethium_pkg/registry/index.json

cd /tmp/aethium_pkg
rm -f /tmp/Aethium-Source-Code-1.4.0.zip
zip -r -9 /tmp/Aethium-Source-Code-1.4.0.zip ./* .gitignore > /dev/null

cp /tmp/Aethium-Source-Code-1.4.0.zip "$ROOT_DIR/public/downloads/Aethium-Source-Code-1.4.0.zip"
cp /tmp/Aethium-Source-Code-1.4.0.zip "$ROOT_DIR/public/downloads/Aethium-Source-Code.zip"
cp /tmp/Aethium-Source-Code-1.4.0.zip "$ROOT_DIR/tasks/Aethium-Source-Code.zip"

SHA256=$(sha256sum "$ROOT_DIR/public/downloads/Aethium-Source-Code-1.4.0.zip" | awk '{print $1}')
MD5=$(md5sum "$ROOT_DIR/public/downloads/Aethium-Source-Code-1.4.0.zip" | awk '{print $1}')
FILESIZE=$(ls -lh "$ROOT_DIR/public/downloads/Aethium-Source-Code-1.4.0.zip" | awk '{print $5}')

echo "=== 3. Updated Checksums ==="
echo "Size:   $FILESIZE"
echo "SHA256: $SHA256"
echo "MD5:    $MD5"

cd "$ROOT_DIR"
python3 -c "
import re

with open('src/data/releases.ts', 'r') as f:
    content = f.read()

content = re.sub(r\"fileSize: '[^']*'\", f\"fileSize: '$FILESIZE'\", content)
content = re.sub(r\"sha256: '[^']*'\", f\"sha256: '$SHA256'\", content)
content = re.sub(r\"md5: '[^']*'\", f\"md5: '$MD5'\", content)

with open('src/data/releases.ts', 'w') as f:
    f.write(content)
"

echo "=== 4. Rebuilding website ==="
npx vite build
mkdir -p "$ROOT_DIR/dist/downloads"
cp "$ROOT_DIR/public/downloads/Aethium-Source-Code-1.4.0.zip" "$ROOT_DIR/dist/downloads/"
cp "$ROOT_DIR/public/downloads/Aethium-Source-Code.zip" "$ROOT_DIR/dist/downloads/"
npm run lint

echo "=== Release and website updated successfully! ==="
