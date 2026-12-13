package jit

import (
	"runtime"
	"testing"
	"unsafe"
)

func TestNativeExecutionExperiment(t *testing.T) {
	if runtime.GOARCH != "amd64" || runtime.GOOS == "windows" {
		t.Skip("native executable-memory test requires a supported amd64 platform")
	}

	mem, err := AllocateExecutableMemory(4096)
	if err != nil {
		t.Fatalf("allocate failed: %v", err)
	}
	defer mem.Free()

	// AMD64 Go ABI:
	// Args: a in RAX, b in RBX, c in RCX, d in RDI
	// Computation: (a + b) * (c - d)
	// 1. add rax, rbx      -> rax = a + b (48 01 d8)
	// 2. sub rcx, rdi      -> rcx = c - d (48 29 f9)
	// 3. imul rax, rcx     -> rax = rax * rcx (48 0f af c1)
	// 4. xor rbx, rbx      -> rbx = 0 (status = success) (48 31 db)
	// 5. ret               -> c3
	code := []byte{
		0x48, 0x01, 0xD8, // add rax, rbx
		0x48, 0x29, 0xF9, // sub rcx, rdi
		0x48, 0x0F, 0xAF, 0xC1, // imul rax, rcx
		0x48, 0x31, 0xDB, // xor rbx, rbx
		0xC3, // ret
	}
	if err := mem.Write(code); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	ptr := mem.Pointer()
	fnDescriptor := ptr
	descriptorPtr := &fnDescriptor
	callable := *(*func(a, b, c, d int64) (int64, int64))(unsafe.Pointer(&descriptorPtr))

	// (10 + 20) * (30 - 25) = 30 * 5 = 150
	res, status := callable(10, 20, 30, 25)
	t.Logf("Native execution result: %d, status: %d", res, status)
	if res != 150 {
		t.Fatalf("expected 150, got %d", res)
	}
	if status != 0 {
		t.Fatalf("expected status 0, got %d", status)
	}
}
