//go:build linux

package jit

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"testing"
)

// protectionOf returns the permission string (e.g. "r-xp") that the kernel has
// mapped for the page containing addr, or "" when the region is not found.
func protectionOf(t *testing.T, addr uintptr) string {
	t.Helper()
	f, err := os.Open("/proc/self/maps")
	if err != nil {
		t.Skipf("/proc/self/maps unavailable: %v", err)
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		var lo, hi uintptr
		var perms string
		if _, err := fmt.Sscanf(line, "%x-%x %s", &lo, &hi, &perms); err != nil {
			continue
		}
		if addr >= lo && addr < hi {
			return perms
		}
	}
	return ""
}

// TestExecutableMemoryIsNeverRWX is the P2 W^X contract: JIT code pages must
// never be simultaneously writable and executable.
func TestExecutableMemoryIsNeverRWX(t *testing.T) {
	mem, err := AllocateExecutableMemory(4096)
	if err != nil {
		t.Fatalf("allocate: %v", err)
	}
	defer mem.Free()

	addr := uintptr(mem.Pointer())

	// Freshly allocated memory must be writable but NOT executable.
	perms := protectionOf(t, addr)
	if perms == "" {
		t.Skip("could not resolve mapping for allocated memory")
	}
	if strings.Contains(perms, "x") {
		t.Fatalf("freshly allocated JIT memory is executable (%s); expected RW only", perms)
	}
	if !strings.Contains(perms, "w") {
		t.Fatalf("freshly allocated JIT memory is not writable (%s)", perms)
	}

	// After sealing, it must be executable but NOT writable.
	if err := mem.MakeExecutable(); err != nil {
		t.Fatalf("make executable: %v", err)
	}
	perms = protectionOf(t, addr)
	if !strings.Contains(perms, "x") {
		t.Fatalf("sealed JIT memory is not executable (%s)", perms)
	}
	if strings.Contains(perms, "w") {
		t.Fatalf("sealed JIT memory is still writable (%s); W^X violated", perms)
	}

	// Re-opening for a rewrite must drop execute before granting write.
	if err := mem.MakeWritable(); err != nil {
		t.Fatalf("make writable: %v", err)
	}
	perms = protectionOf(t, addr)
	if strings.Contains(perms, "x") {
		t.Fatalf("writable JIT memory is still executable (%s); W^X violated", perms)
	}
}

// TestWriteSealsMemory checks that Write() always leaves the page executable
// and non-writable, so a caller cannot forget to seal.
func TestWriteSealsMemory(t *testing.T) {
	mem, err := AllocateExecutableMemory(4096)
	if err != nil {
		t.Fatalf("allocate: %v", err)
	}
	defer mem.Free()

	// ret instruction; never executed, only used to exercise the seal path.
	if err := mem.Write([]byte{0xC3}); err != nil {
		t.Fatalf("write: %v", err)
	}
	perms := protectionOf(t, uintptr(mem.Pointer()))
	if perms == "" {
		t.Skip("could not resolve mapping")
	}
	if strings.Contains(perms, "w") {
		t.Fatalf("Write() left memory writable (%s)", perms)
	}
	if !strings.Contains(perms, "x") {
		t.Fatalf("Write() did not seal memory executable (%s)", perms)
	}
}

// TestWriteRejectsOversizedCode ensures a buffer overflow into adjacent pages
// is impossible.
func TestWriteRejectsOversizedCode(t *testing.T) {
	mem, err := AllocateExecutableMemory(64)
	if err != nil {
		t.Fatalf("allocate: %v", err)
	}
	defer mem.Free()

	if err := mem.Write(make([]byte, 1<<20)); err == nil {
		t.Fatal("Write accepted code larger than the allocation")
	}
}
