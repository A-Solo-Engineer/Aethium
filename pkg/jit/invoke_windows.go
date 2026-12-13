//go:build windows

package jit

// SafeNativeInvoke on Windows does not attempt unsafe.Pointer casting to call native code,
// as Windows uses a different calling convention (Microsoft x64 ABI with 32-byte shadow stack space)
// and lacks the POSIX signal/memory protection guarantees.
// It cleanly signals deoptimization (deopt = true) to safely fall back to the bytecode interpreter.
func SafeNativeInvoke(mem *ExecutableMemory, args []int64) (res int64, deopt bool, err error) {
	// Safely deoptimize on Windows to run via verified interpreted mode
	return 0, true, nil
}
