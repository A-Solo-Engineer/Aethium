//go:build !windows

package jit

import (
	"fmt"
	"syscall"
	"unsafe"
)

// ExecutableMemory manages allocation, permissions, and lifecycle of executable code pages
// following W^X (Write XOR Execute) security guarantees: memory is never simultaneously writable and executable.
type ExecutableMemory struct {
	addr   []byte
	size   int
	isExec bool
}

// AllocateExecutableMemory allocates memory initialized with Read-Write (RW) permissions only.
// Machine code must be written to it, after which MakeExecutable() or Write() seals it to Read-Execute (RX).
func AllocateExecutableMemory(size int) (*ExecutableMemory, error) {
	if size <= 0 {
		size = 4096
	}
	// Round up to nearest page size
	pageSize := syscall.Getpagesize()
	allocSize := ((size + pageSize - 1) / pageSize) * pageSize

	// mmap anonymous Writable (PROT_READ|PROT_WRITE) memory — not executable yet (W^X)
	b, err := syscall.Mmap(
		-1,
		0,
		allocSize,
		syscall.PROT_READ|syscall.PROT_WRITE,
		syscall.MAP_ANON|syscall.MAP_PRIVATE,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to allocate writable memory: %w", err)
	}

	return &ExecutableMemory{
		addr:   b,
		size:   allocSize,
		isExec: false,
	}, nil
}

// MakeExecutable transitions the memory pages from Writable to Executable (PROT_READ|PROT_EXEC).
// Once executed, writes are forbidden until MakeWritable is explicitly called.
func (em *ExecutableMemory) MakeExecutable() error {
	if len(em.addr) == 0 {
		return fmt.Errorf("cannot protect empty memory")
	}
	if em.isExec {
		return nil
	}
	if err := syscall.Mprotect(em.addr, syscall.PROT_READ|syscall.PROT_EXEC); err != nil {
		return fmt.Errorf("failed to mark memory executable (mprotect RX): %w", err)
	}
	em.isExec = true
	return nil
}

// MakeWritable transitions the memory pages from Executable to Writable (PROT_READ|PROT_WRITE).
// Execution is revoked while memory is writable (W^X).
func (em *ExecutableMemory) MakeWritable() error {
	if len(em.addr) == 0 {
		return fmt.Errorf("cannot protect empty memory")
	}
	if !em.isExec {
		return nil
	}
	if err := syscall.Mprotect(em.addr, syscall.PROT_READ|syscall.PROT_WRITE); err != nil {
		return fmt.Errorf("failed to mark memory writable (mprotect RW): %w", err)
	}
	em.isExec = false
	return nil
}

// Write copies machine code bytes into the memory buffer and transitions it to Read-Execute (RX).
func (em *ExecutableMemory) Write(code []byte) error {
	if len(code) > em.size {
		return fmt.Errorf("code size %d exceeds allocated executable memory %d", len(code), em.size)
	}
	if em.isExec {
		if err := em.MakeWritable(); err != nil {
			return err
		}
	}
	copy(em.addr, code)
	// Immediately seal as executable (RX) under W^X policy
	return em.MakeExecutable()
}

// NewExecutableMemory allocates memory, writes machine code, and transitions to RX under W^X policy.
func NewExecutableMemory(code []byte) (*ExecutableMemory, error) {
	mem, err := AllocateExecutableMemory(len(code))
	if err != nil {
		return nil, err
	}
	if err := mem.Write(code); err != nil {
		_ = mem.Free()
		return nil, err
	}
	return mem, nil
}

// Pointer returns an unsafe.Pointer to the entry point of the machine code.
func (em *ExecutableMemory) Pointer() unsafe.Pointer {
	if len(em.addr) == 0 {
		return nil
	}
	return unsafe.Pointer(&em.addr[0])
}

// Free releases the mapped memory back to the operating system.
func (em *ExecutableMemory) Free() error {
	if len(em.addr) > 0 {
		err := syscall.Munmap(em.addr)
		em.addr = nil
		return err
	}
	return nil
}
