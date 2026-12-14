//go:build windows

package sandbox_test

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	"aethium/pkg/sandbox"
)

var getShortPathNameW = syscall.NewLazyDLL("kernel32.dll").NewProc("GetShortPathNameW")

func shortPathName(path string) (string, error) {
	src, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}

	size, _, callErr := getShortPathNameW.Call(uintptr(unsafe.Pointer(src)), 0, 0)
	if size == 0 {
		return "", callErr
	}
	buf := make([]uint16, size)
	n, _, callErr := getShortPathNameW.Call(uintptr(unsafe.Pointer(src)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return "", callErr
	}
	return syscall.UTF16ToString(buf[:n]), nil
}

func TestCheckFileWriteWithShortPathRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "AllowedDirectoryWithLongName")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	shortRoot, err := shortPathName(root)
	if err != nil {
		t.Fatal(err)
	}
	if strings.EqualFold(filepath.Clean(root), filepath.Clean(shortRoot)) {
		t.Skip("filesystem does not provide an 8.3 alias")
	}

	policy := sandbox.DefaultStrictPolicy()
	policy.AllowFilesystem = true
	policy.AllowedWriteRoots = []string{shortRoot}
	sb := sandbox.NewSandbox(policy)

	if err := sb.CheckFileWrite(filepath.Join(shortRoot, "written.txt")); err != nil {
		t.Fatalf("write under short-name root was rejected: %v", err)
	}
	if err := sb.CheckFileWrite(filepath.Join(shortRoot, "..", "outside.txt")); err == nil {
		t.Fatal("write outside short-name root was permitted")
	}
}
