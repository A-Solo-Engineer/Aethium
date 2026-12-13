package pkgmgr

import (
    "archive/zip"
    "bytes"
    "os"
    "path/filepath"
    "strings"
    "testing"
)

// FuzzExtractZip feeds arbitrary bytes to the archive extractor. The contract is
// absolute: no input may panic, and no input may write outside the target
// directory (zip-slip / path traversal).
func FuzzExtractZip(f *testing.F) {
    // Seed with a well-formed archive.
    var buf bytes.Buffer
    zw := zip.NewWriter(&buf)
    w, _ := zw.Create("pkg/main.aeth")
    _, _ = w.Write([]byte("print(1)\n"))
    _ = zw.Close()
    f.Add(buf.Bytes())

    // Seed with a zip-slip attempt.
    var slip bytes.Buffer
    zw2 := zip.NewWriter(&slip)
    w2, _ := zw2.Create("../../escape.aeth")
    _, _ = w2.Write([]byte("print(2)\n"))
    _ = zw2.Close()
    f.Add(slip.Bytes())

    // Seed with an absolute path attempt.
    var abs bytes.Buffer
    zw3 := zip.NewWriter(&abs)
    w3, _ := zw3.Create("/tmp/absolute-escape.aeth")
    _, _ = w3.Write([]byte("print(3)\n"))
    _ = zw3.Close()
    f.Add(abs.Bytes())

    f.Add([]byte{})
    f.Add([]byte("PK\x03\x04"))

    f.Fuzz(func(t *testing.T, data []byte) {
        root := t.TempDir()
        target := filepath.Join(root, "pkg")
        if err := os.MkdirAll(target, 0o755); err != nil {
            t.Fatalf("mkdir: %v", err)
        }

        // Must never panic.
        _ = ExtractZip(data, target)

        // Nothing may be written outside the target directory.
        err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
            if err != nil {
                return nil
            }
            if info.IsDir() {
                return nil
            }
            rel, relErr := filepath.Rel(target, path)
            if relErr != nil || strings.HasPrefix(rel, "..") {
                t.Fatalf("archive escaped target directory: %s", path)
            }
            return nil
        })
        if err != nil {
            t.Fatalf("walk: %v", err)
        }
    })
}
