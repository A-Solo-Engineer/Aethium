//go:build windows

package jit

import (
	"fmt"
	"unsafe"
)

// ExecutableMemory manages allocation, permissions, and lifecycle of executable code pages.
// On Windows platforms, native executable memory allocation falls back to interpreted mode.
type ExecutableMemory struct {
	addr   []byte
	size   int
	isExec bool
}

// AllocateExecutableMemory falls back to interpreted mode on Windows.
func AllocateExecutableMemory(size int) (*ExecutableMemory, error) {
	return nil, fmt.Errorf("native executable memory allocation is not supported on Windows; falling back to interpreted mode")
}

// MakeExecutable is a no-op fallback on Windows.
func (em *ExecutableMemory) MakeExecutable() error {
	return fmt.Errorf("executable memory not supported on Windows")
}

// MakeWritable is a no-op fallback on Windows.
func (em *ExecutableMemory) MakeWritable() error {
	return fmt.Errorf("writable memory transition not supported on Windows")
}

// Write returns an error on Windows.
func (em *ExecutableMemory) Write(code []byte) error {
	return fmt.Errorf("writing executable memory not supported on Windows")
}

// Addr returns 0 on Windows.
func (em *ExecutableMemory) Addr() uintptr {
	return 0
}

// Pointer returns nil on Windows.
func (em *ExecutableMemory) Pointer() unsafe.Pointer {
	return nil
}

// Size returns 0 on Windows.
func (em *ExecutableMemory) Size() int {
	if em == nil {
		return 0
	}
	return em.size
}

// IsExecutable returns false on Windows.
func (em *ExecutableMemory) IsExecutable() bool {
	return false
}

// Free is a no-op on Windows.
func (em *ExecutableMemory) Free() error {
	return nil
}

// NewExecutableMemory falls back to interpreted mode on Windows.
func NewExecutableMemory(code []byte) (*ExecutableMemory, error) {
	return nil, fmt.Errorf("native executable memory is not supported on Windows; falling back to interpreted mode")
}
