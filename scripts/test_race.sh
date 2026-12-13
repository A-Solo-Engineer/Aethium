#!/bin/bash
# Fast race validation configuration that isolates and skips long-running performance benchmarks
set -e
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

echo "=========================================================================="
echo "          AETHIUM DEDICATED RACE DETECTION VALIDATION SUITE               "
echo "  Configuration: -race -short -p 1 -count=1 (ThreadSanitizer enabled)     "
echo "=========================================================================="
go test -race -short -p 1 -count=1 ./pkg/...
echo ">> Race validation completed successfully: 0 data races detected."
