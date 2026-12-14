//go:build !windows

package jit

import (
	"fmt"
	"unsafe"
)

// SafeNativeInvoke invokes native machine code via the defined Go/native ABI on POSIX platforms.
// The historical name does not imply fault isolation: recover handles Go panics,
// but faults raised by generated code can terminate the process.
// Arguments are passed in registers:
//
//	AMD64: a0 in RAX, a1 in RBX, a2 in RCX, a3 in RDI
//	ARM64: a0 in X0, a1 in X1, a2 in X2, a3 in X3
//
// Returns: (result, deoptRequested, error)
func SafeNativeInvoke(mem *ExecutableMemory, args []int64) (res int64, deopt bool, err error) {
	if mem == nil || mem.Pointer() == nil {
		return 0, true, nil
	}

	defer func() {
		if r := recover(); r != nil {
			deopt = true
			res = 0
			err = nil
		}
	}()

	ptr := mem.Pointer()
	fnDescriptor := ptr
	descriptorPtr := &fnDescriptor

	var a0, a1, a2, a3 int64
	if len(args) > 0 {
		a0 = args[0]
	}
	if len(args) > 1 {
		a1 = args[1]
	}
	if len(args) > 2 {
		a2 = args[2]
	}
	if len(args) > 3 {
		a3 = args[3]
	}

	callable := *(*func(int64, int64, int64, int64) (int64, int64))(unsafe.Pointer(&descriptorPtr))
	r, status := callable(a0, a1, a2, a3)
	if status == 1 {
		// Deoptimization signaled by generated code
		return 0, true, nil
	}
	if status == 2 {
		return 0, false, fmt.Errorf("native machine code execution error")
	}
	return r, false, nil
}
