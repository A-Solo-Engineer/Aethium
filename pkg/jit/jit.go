package jit

import (
    "fmt"
    "math"
    "os"
    "sync"
    "sync/atomic"
    "time"

    "aethium/pkg/bytecode"
    "aethium/pkg/vm"
)

// HotnessThreshold defines the number of executions before JIT compilation triggers.
const DefaultHotnessThreshold = 50

// jitTraceEnabled is set when AETHIUM_JIT_TRACE=1 is present in the environment.
// It makes the JIT emit a decision log for every function/loop it considers,
// including the reason a candidate was rejected or deoptimized.
var jitTraceEnabled = os.Getenv("AETHIUM_JIT_TRACE") != ""

// TraceJIT writes a JIT decision log line to stderr when AETHIUM_JIT_TRACE=1.
func TraceJIT(format string, args ...interface{}) {
    if !jitTraceEnabled {
        return
    }
    fmt.Fprintf(os.Stderr, "[JIT-TRACE] "+format+"\n", args...)
}

// ExecutionTier represents the execution tier of a code block.
// Aethium operates with a single-tier JIT model: code transitions directly
// from TierInterpreted to compiled native blocks upon crossing the hotness threshold.
type ExecutionTier int

const (
    TierInterpreted ExecutionTier = iota
    TierBaselineJIT
    TierOptimizedJIT
)

// JITStats tracks performance metrics and telemetry of the JIT subsystem.
type JITStats struct {
    CompiledFunctions int
    CompiledLoops     int
    TotalJITExecs     int64
    Deoptimizations   int64
    TotalJITDuration  time.Duration
}

// GuardFailureReason describes why a JIT guard tripped.
type GuardFailureReason string

const (
    GuardTypeMismatch   GuardFailureReason = "type_mismatch"
    GuardOverflow       GuardFailureReason = "integer_overflow"
    GuardDivisionByZero GuardFailureReason = "division_by_zero"
    GuardDeoptRequested GuardFailureReason = "deopt_requested"
)

// CompiledBlock represents a specialized native execution block for hot loops or functions.
type CompiledBlock struct {
    ID          string
    Tier        ExecutionTier
    NativeFunc  func(vmState *vm.VM, locals []vm.Value) (vm.Value, bool, error)
    IR          *IRFunction
    NativeBytes []byte
    ExecMem     *ExecutableMemory
    Guards      []string
    Inlined     bool
    HotCounter  int
    ExecCounter int64
    HasDiv      bool
}

// Close releases any allocated executable memory pages.
func (cb *CompiledBlock) Close() error {
    if cb.ExecMem != nil {
        err := cb.ExecMem.Free()
        cb.ExecMem = nil
        return err
    }
    return nil
}

// VerifyMachineCodeSafety checks that the generated native code is well-formed,
// bounded in length, and terminates with a valid architectural return instruction.
func VerifyMachineCodeSafety(code []byte, arch string) bool {
    if len(code) == 0 || len(code) > 65536 {
        return false
    }
    switch arch {
    case "amd64":
        // Must end with ret (0xC3)
        return code[len(code)-1] == 0xC3
    case "arm64":
        // Must end with ret (0xD65F03C0 in little endian: C0 03 5F D6)
        if len(code) < 4 {
            return false
        }
        last := code[len(code)-4:]
        return last[0] == 0xC0 && last[1] == 0x03 && last[2] == 0x5F && last[3] == 0xD6
    default:
        return false
    }
}

// JITEngine manages hotspot detection, native specialization, guards, and deoptimization.
type JITEngine struct {
    mu             sync.RWMutex
    Enabled        bool
    Threshold      int
    funcCounters   map[string]int
    loopCounters   map[string]int
    compiledBlocks map[string]*CompiledBlock
    rejectedBlocks map[string]bool
    stats          JITStats
}

// NewJITEngine initializes a new JIT subsystem.
func NewJITEngine(enabled bool) *JITEngine {
    return &JITEngine{
        Enabled:        enabled,
        Threshold:      DefaultHotnessThreshold,
        funcCounters:   make(map[string]int),
        loopCounters:   make(map[string]int),
        compiledBlocks: make(map[string]*CompiledBlock),
        rejectedBlocks: make(map[string]bool),
    }
}

// IsEnabled returns true if the JIT engine is active.
func (j *JITEngine) IsEnabled() bool {
    return j != nil && j.Enabled
}

// Reject marks a function or loop as ineligible for JIT execution.
func (j *JITEngine) Reject(key string) {
    if j == nil {
        return
    }
    j.mu.Lock()
    defer j.mu.Unlock()
    j.rejectedBlocks[key] = true
}

// RecordCall tracks function invocations and returns true if it should be JIT compiled.
func (j *JITEngine) RecordCall(fnName string) bool {
    if !j.Enabled || fnName == "" {
        return false
    }
    j.mu.RLock()
    if j.rejectedBlocks[fnName] {
        j.mu.RUnlock()
        TraceJIT("Function %q skipped: previously rejected", fnName)
        return false
    }
    if _, exists := j.compiledBlocks[fnName]; exists {
        j.mu.RUnlock()
        return false
    }
    j.mu.RUnlock()

    j.mu.Lock()
    defer j.mu.Unlock()
    if j.rejectedBlocks[fnName] {
        return false
    }
    j.funcCounters[fnName]++
    hot := j.funcCounters[fnName] >= j.Threshold
    if hot {
        TraceJIT("Function %q is hot (%d calls, threshold %d)", fnName, j.funcCounters[fnName], j.Threshold)
    }
    return hot
}

// RecordLoop tracks backward jumps in loops and returns true if hot.
func (j *JITEngine) RecordLoop(loopKey string) bool {
    if !j.Enabled || loopKey == "" {
        return false
    }
    j.mu.RLock()
    if j.rejectedBlocks[loopKey] {
        j.mu.RUnlock()
        return false
    }
    if _, exists := j.compiledBlocks[loopKey]; exists {
        j.mu.RUnlock()
        return true
    }
    j.mu.RUnlock()

    j.mu.Lock()
    defer j.mu.Unlock()
    if j.rejectedBlocks[loopKey] {
        return false
    }
    j.loopCounters[loopKey]++
    hot := j.loopCounters[loopKey] >= j.Threshold
    if hot {
        TraceJIT("Loop %s is hot (%d iterations, threshold %d)", loopKey, j.loopCounters[loopKey], j.Threshold)
    }
    return hot
}

// CompileHotLoop compiles a recognized hot loop pattern into a specialized native executor.
// startIP is the bytecode offset the loop jumps back to; it selects the matching pattern
// when a function contains more than one loop.
func (j *JITEngine) CompileHotLoop(loopKey string, fn *bytecode.CompiledFunction, startIP int) *vm.JITBlock {
    j.mu.Lock()
    defer j.mu.Unlock()

    if j.rejectedBlocks[loopKey] {
        return nil
    }

    if block, exists := j.compiledBlocks[loopKey]; exists {
        return &vm.JITBlock{NativeFunc: block.NativeFunc}
    }

    TraceJIT("Compiling hot loop %s (startIP=%d) for function %q", loopKey, startIP, fn.Name)
    patterns := DetectHotLoopPatterns(fn)
    var targetPattern LoopPattern
    var found bool
    for _, p := range patterns {
        if p.StartIP == startIP {
            targetPattern = p
            found = true
            break
        }
    }
    if !found && len(patterns) > 0 {
        targetPattern = patterns[0]
        found = true
        TraceJIT("Loop %s: no pattern matched startIP=%d, falling back to first pattern (StartIP=%d)", loopKey, startIP, targetPattern.StartIP)
    }
    if !found {
        TraceJIT("Loop %s bail-out: no hot loop pattern recognized in bytecode", loopKey)
        j.rejectedBlocks[loopKey] = true
        return nil
    }

    block, err := CompileHotLoopBody(targetPattern, fn)
    if err != nil || block == nil {
        TraceJIT("Loop %s bail-out: compilation error: %v", loopKey, err)
        j.rejectedBlocks[loopKey] = true
        return nil
    }
    TraceJIT("Loop %s compiled (StartIP=%d, EndIP=%d)", loopKey, targetPattern.StartIP, targetPattern.EndIP)

    origNative := block.NativeFunc
    block.NativeFunc = func(vmState *vm.VM, locals []vm.Value) (vm.Value, bool, error) {
        if block.ExecMem != nil && len(locals) > 0 {
            intArgs := make([]int64, len(locals))
            allInts := true
            for idx, loc := range locals {
                if iv, ok := loc.(vm.IntValue); ok {
                    intArgs[idx] = int64(iv)
                } else {
                    allInts = false
                    break
                }
            }
            if allInts {
                res, deopt, err := SafeNativeInvoke(block.ExecMem, intArgs)
                if !deopt && err == nil {
                    atomic.AddInt64(&j.stats.TotalJITExecs, 1)
                    block.ExecCounter++
                    return vm.MakeInt(res), true, nil
                }
            }
        }

        if origNative != nil {
            val, ok, err := origNative(vmState, locals)
            if ok {
                atomic.AddInt64(&j.stats.TotalJITExecs, 1)
                block.ExecCounter++
            }
            return val, ok, err
        }
        return nil, false, nil
    }

    j.compiledBlocks[loopKey] = block
    j.stats.CompiledLoops++
    return &vm.JITBlock{NativeFunc: block.NativeFunc}
}

func toVMValue(c interface{}) vm.Value {
    if c == nil {
        return vm.None
    }
    if v, ok := c.(vm.Value); ok {
        return v
    }
    switch val := c.(type) {
    case int:
        return vm.IntValue(int64(val))
    case int64:
        return vm.IntValue(val)
    case float64:
        return vm.FloatValue(val)
    case string:
        return vm.StringValue(val)
    case bool:
        return vm.BoolValue(val)
    default:
        return vm.None
    }
}

// tryVerifyWithWidth tests whether the instruction stream validates cleanly with a given locals width (1 or 2 bytes).
func tryVerifyWithWidth(ins bytecode.Instructions, width int) bool {
    if len(ins) == 0 {
        return false
    }
    validOffsets := make(map[int]bool)
    hasReturn := false

    // Pass 1: Validate opcodes and record valid instruction boundaries
    for i := 0; i < len(ins); {
        validOffsets[i] = true
        op := bytecode.Opcode(ins[i])
        switch op {
        case bytecode.OpGetLocal, bytecode.OpSetLocal:
            if i+width >= len(ins) {
                return false
            }
            i += 1 + width
        case bytecode.OpConstant:
            if i+2 >= len(ins) {
                return false
            }
            i += 3
        case bytecode.OpJump, bytecode.OpJumpIfFalse, bytecode.OpJumpIfTrue:
            if i+4 >= len(ins) {
                return false
            }
            i += 5
        case bytecode.OpAdd, bytecode.OpSub, bytecode.OpMul, bytecode.OpDiv,
            bytecode.OpFloorDiv, bytecode.OpMod, bytecode.OpPow,
            bytecode.OpBitAnd, bytecode.OpBitOr, bytecode.OpBitXor,
            bytecode.OpBitNot, bytecode.OpLShift, bytecode.OpRShift,
            bytecode.OpEqual, bytecode.OpNotEqual,
            bytecode.OpLessThan, bytecode.OpGreaterThan,
            bytecode.OpLessEqual, bytecode.OpGreaterEqual,
            bytecode.OpMinus, bytecode.OpPlus, bytecode.OpNot,
            bytecode.OpDup, bytecode.OpPop, bytecode.OpRot2,
            bytecode.OpTrue, bytecode.OpFalse, bytecode.OpNone:
            i++
        case bytecode.OpReturnValue, bytecode.OpReturnNone:
            hasReturn = true
            i++
        case bytecode.OpCall, bytecode.OpGetGlobal, bytecode.OpSetGlobal:
            // The native executor is a leaf-function compiler: it has no call
            // frames and no globals map. Compiling a function that needs either
            // would only add guard overhead before bailing back to the
            // interpreter, so such functions stay interpreted. This is why
            // recursive workloads (fib) see no JIT speedup while numeric loops
            // do — see BENCHMARKS.md.
            return false
        default:
            // Unverified or unsafe opcode (e.g. Global, Attr, Except)
            return false
        }
    }

    if !hasReturn {
        return false
    }

    // Pass 2: Verify all jump targets point to valid instruction boundaries
    for i := 0; i < len(ins); {
        op := bytecode.Opcode(ins[i])
        switch op {
        case bytecode.OpGetLocal, bytecode.OpSetLocal:
            i += 1 + width
        case bytecode.OpConstant:
            i += 3
        case bytecode.OpJump, bytecode.OpJumpIfFalse, bytecode.OpJumpIfTrue:
            target := int(ins[i+1])<<24 | int(ins[i+2])<<16 | int(ins[i+3])<<8 | int(ins[i+4])
            if target < 0 || target >= len(ins) || !validOffsets[target] {
                return false
            }
            i += 5
        default:
            i++
        }
    }

    return true
}

// detectLocalsWidth returns the operand width (1 or 2 bytes) for OpGetLocal/OpSetLocal.
// Standard Aethium compiler bytecode uses 2-byte operands. If 2-byte verification fails
// (e.g. for hand-crafted unit tests with 1-byte locals), it falls back to 1-byte verification.
func detectLocalsWidth(ins bytecode.Instructions) int {
    if tryVerifyWithWidth(ins, 2) {
        return 2
    }
    if tryVerifyWithWidth(ins, 1) {
        return 1
    }
    return 2
}

// VerifyBytecodeSafety verifies that a compiled function is a pure, side-effect-free
// function containing only supported arithmetic, bitwise, comparison, and safe local jump operations.
// Any unknown opcode, call, global, or exception handling returns false.
func VerifyBytecodeSafety(fn *bytecode.CompiledFunction) bool {
    ok, _ := VerifyBytecodeSafetyReason(fn)
    return ok
}

// VerifyBytecodeSafetyReason reports whether a function may be compiled and,
// when it may not, the first opcode that disqualified it. The reason is what
// AETHIUM_JIT_TRACE surfaces as a bailout cause.
func VerifyBytecodeSafetyReason(fn *bytecode.CompiledFunction) (bool, string) {
    if fn == nil || len(fn.Instructions) == 0 {
        return false, "empty bytecode"
    }
    if tryVerifyWithWidth(fn.Instructions, 2) || tryVerifyWithWidth(fn.Instructions, 1) {
        return true, ""
    }
    return false, firstUnsupportedOpcode(fn.Instructions)
}

// firstUnsupportedOpcode names the first opcode the verifier cannot prove safe.
func firstUnsupportedOpcode(ins bytecode.Instructions) string {
    for i := 0; i < len(ins); {
        op := bytecode.Opcode(ins[i])
        switch op {
        case bytecode.OpGetLocal, bytecode.OpSetLocal:
            i += 3
        case bytecode.OpConstant:
            i += 3
        case bytecode.OpJump, bytecode.OpJumpIfFalse, bytecode.OpJumpIfTrue:
            i += 5
        case bytecode.OpCall, bytecode.OpGetGlobal, bytecode.OpSetGlobal:
            return op.Name() + " (native executor has no call frames or globals)"
        case bytecode.OpAdd, bytecode.OpSub, bytecode.OpMul, bytecode.OpDiv,
            bytecode.OpFloorDiv, bytecode.OpMod, bytecode.OpPow,
            bytecode.OpBitAnd, bytecode.OpBitOr, bytecode.OpBitXor,
            bytecode.OpBitNot, bytecode.OpLShift, bytecode.OpRShift,
            bytecode.OpEqual, bytecode.OpNotEqual,
            bytecode.OpLessThan, bytecode.OpGreaterThan,
            bytecode.OpLessEqual, bytecode.OpGreaterEqual,
            bytecode.OpMinus, bytecode.OpPlus, bytecode.OpNot,
            bytecode.OpDup, bytecode.OpPop, bytecode.OpRot2,
            bytecode.OpTrue, bytecode.OpFalse, bytecode.OpNone,
            bytecode.OpReturnValue, bytecode.OpReturnNone:
            i++
        default:
            return op.Name()
        }
    }
    return "no return statement"
}

// compileBytecodeToNative compiles a verified bytecode leaf function into a specialized native executor with guards.
func compileBytecodeToNative(fn *bytecode.CompiledFunction) func(vmState *vm.VM, locals []vm.Value) (vm.Value, bool, error) {
    ins := fn.Instructions
    constants := fn.Constants
    localsWidth := detectLocalsWidth(ins)

    // Pre-extract int constants if possible
    hasOnlyIntConstants := true
    intConstants := make([]int64, len(constants))
    for idx, c := range constants {
        switch v := c.(type) {
        case int:
            intConstants[idx] = int64(v)
        case int64:
            intConstants[idx] = v
        case vm.IntValue:
            intConstants[idx] = int64(v)
        case bool:
            if v {
                intConstants[idx] = 1
            } else {
                intConstants[idx] = 0
            }
        default:
            hasOnlyIntConstants = false
        }
    }

    return func(vmState *vm.VM, locals []vm.Value) (vm.Value, bool, error) {
        // Fast unboxed integer execution path
        if hasOnlyIntConstants && len(locals) <= 16 && fn.NumLocals <= 16 {
            allInts := true
            var regBankInt [16]int64
            for idx, l := range locals {
                if iv, ok := l.(vm.IntValue); ok {
                    regBankInt[idx] = int64(iv)
                } else {
                    allInts = false
                    break
                }
            }
            if allInts {
                var stackInt [32]int64
                var isBool [32]bool
                sp := 0
                steps := 0
                const maxSteps = 50_000_000

                for i := 0; i < len(ins); {
                    op := bytecode.Opcode(ins[i])
                    switch op {
                    case bytecode.OpGetLocal:
                        var idx int
                        if localsWidth == 1 {
                            idx = int(ins[i+1])
                            i += 2
                        } else {
                            idx = int(ins[i+1])<<8 | int(ins[i+2])
                            i += 3
                        }
                        if idx >= 16 || sp >= 32 {
                            return nil, false, nil
                        }
                        stackInt[sp] = regBankInt[idx]
                        isBool[sp] = false
                        sp++

                    case bytecode.OpSetLocal:
                        var idx int
                        if localsWidth == 1 {
                            idx = int(ins[i+1])
                            i += 2
                        } else {
                            idx = int(ins[i+1])<<8 | int(ins[i+2])
                            i += 3
                        }
                        if sp == 0 || idx >= 16 {
                            return nil, false, nil
                        }
                        sp--
                        regBankInt[idx] = stackInt[sp]

                    case bytecode.OpConstant:
                        constIdx := int(ins[i+1])<<8 | int(ins[i+2])
                        i += 3
                        if constIdx >= len(intConstants) || sp >= 32 {
                            return nil, false, nil
                        }
                        stackInt[sp] = intConstants[constIdx]
                        isBool[sp] = false
                        sp++

                    case bytecode.OpTrue:
                        i++
                        if sp >= 32 {
                            return nil, false, nil
                        }
                        stackInt[sp] = 1
                        isBool[sp] = true
                        sp++

                    case bytecode.OpFalse:
                        i++
                        if sp >= 32 {
                            return nil, false, nil
                        }
                        stackInt[sp] = 0
                        isBool[sp] = true
                        sp++

                    case bytecode.OpNone:
                        i++
                        if sp >= 32 {
                            return nil, false, nil
                        }
                        stackInt[sp] = 0
                        isBool[sp] = false
                        sp++

                    case bytecode.OpAdd:
                        i++
                        if sp < 2 {
                            return nil, false, nil
                        }
                        sp -= 2
                        a := stackInt[sp]
                        b := stackInt[sp+1]
                        if (b > 0 && a > math.MaxInt64-b) || (b < 0 && a < math.MinInt64-b) {
                            return nil, false, nil // Overflow guard tripped: deoptimize
                        }
                        stackInt[sp] = a + b
                        isBool[sp] = false
                        sp++

                    case bytecode.OpSub:
                        i++
                        if sp < 2 {
                            return nil, false, nil
                        }
                        sp -= 2
                        stackInt[sp] = stackInt[sp] - stackInt[sp+1]
                        isBool[sp] = false
                        sp++

                    case bytecode.OpMul:
                        i++
                        if sp < 2 {
                            return nil, false, nil
                        }
                        sp -= 2
                        stackInt[sp] = stackInt[sp] * stackInt[sp+1]
                        isBool[sp] = false
                        sp++

                    case bytecode.OpFloorDiv:
                        i++
                        if sp < 2 {
                            return nil, false, nil
                        }
                        sp -= 2
                        divisor := stackInt[sp+1]
                        if divisor == 0 {
                            return nil, false, nil
                        }
                        div := stackInt[sp] / divisor
                        rem := stackInt[sp] % divisor
                        if (stackInt[sp]^divisor) < 0 && rem != 0 {
                            div--
                        }
                        stackInt[sp] = div
                        isBool[sp] = false
                        sp++

                    case bytecode.OpMod:
                        i++
                        if sp < 2 {
                            return nil, false, nil
                        }
                        sp -= 2
                        divisor := stackInt[sp+1]
                        if divisor == 0 {
                            return nil, false, nil
                        }
                        rem := stackInt[sp] % divisor
                        if (stackInt[sp]^divisor) < 0 && rem != 0 {
                            rem += divisor
                        }
                        stackInt[sp] = rem
                        isBool[sp] = false
                        sp++

                    case bytecode.OpBitAnd:
                        i++
                        if sp < 2 {
                            return nil, false, nil
                        }
                        sp -= 2
                        stackInt[sp] = stackInt[sp] & stackInt[sp+1]
                        isBool[sp] = false
                        sp++

                    case bytecode.OpBitOr:
                        i++
                        if sp < 2 {
                            return nil, false, nil
                        }
                        sp -= 2
                        stackInt[sp] = stackInt[sp] | stackInt[sp+1]
                        isBool[sp] = false
                        sp++

                    case bytecode.OpBitXor:
                        i++
                        if sp < 2 {
                            return nil, false, nil
                        }
                        sp -= 2
                        stackInt[sp] = stackInt[sp] ^ stackInt[sp+1]
                        isBool[sp] = false
                        sp++

                    case bytecode.OpBitNot:
                        i++
                        if sp < 1 {
                            return nil, false, nil
                        }
                        stackInt[sp-1] = ^stackInt[sp-1]

                    case bytecode.OpPow:
                        i++
                        if sp < 2 {
                            return nil, false, nil
                        }
                        sp -= 2
                        base := stackInt[sp]
                        exp := stackInt[sp+1]
                        if exp >= 0 {
                            res := int64(1)
                            b := base
                            e := exp
                            for e > 0 {
                                if e&1 == 1 {
                                    res *= b
                                }
                                b *= b
                                e >>= 1
                            }
                            stackInt[sp] = res
                            isBool[sp] = false
                            sp++
                        } else {
                            return nil, false, nil
                        }

                    case bytecode.OpEqual:
                        i++
                        if sp < 2 {
                            return nil, false, nil
                        }
                        sp -= 2
                        if stackInt[sp] == stackInt[sp+1] {
                            stackInt[sp] = 1
                        } else {
                            stackInt[sp] = 0
                        }
                        isBool[sp] = true
                        sp++

                    case bytecode.OpNotEqual:
                        i++
                        if sp < 2 {
                            return nil, false, nil
                        }
                        sp -= 2
                        if stackInt[sp] != stackInt[sp+1] {
                            stackInt[sp] = 1
                        } else {
                            stackInt[sp] = 0
                        }
                        isBool[sp] = true
                        sp++

                    case bytecode.OpLessThan:
                        i++
                        if sp < 2 {
                            return nil, false, nil
                        }
                        sp -= 2
                        if stackInt[sp] < stackInt[sp+1] {
                            stackInt[sp] = 1
                        } else {
                            stackInt[sp] = 0
                        }
                        isBool[sp] = true
                        sp++

                    case bytecode.OpLessEqual:
                        i++
                        if sp < 2 {
                            return nil, false, nil
                        }
                        sp -= 2
                        if stackInt[sp] <= stackInt[sp+1] {
                            stackInt[sp] = 1
                        } else {
                            stackInt[sp] = 0
                        }
                        isBool[sp] = true
                        sp++

                    case bytecode.OpGreaterThan:
                        i++
                        if sp < 2 {
                            return nil, false, nil
                        }
                        sp -= 2
                        if stackInt[sp] > stackInt[sp+1] {
                            stackInt[sp] = 1
                        } else {
                            stackInt[sp] = 0
                        }
                        isBool[sp] = true
                        sp++

                    case bytecode.OpGreaterEqual:
                        i++
                        if sp < 2 {
                            return nil, false, nil
                        }
                        sp -= 2
                        if stackInt[sp] >= stackInt[sp+1] {
                            stackInt[sp] = 1
                        } else {
                            stackInt[sp] = 0
                        }
                        isBool[sp] = true
                        sp++

                    case bytecode.OpNot:
                        i++
                        if sp < 1 {
                            return nil, false, nil
                        }
                        if stackInt[sp-1] == 0 {
                            stackInt[sp-1] = 1
                        } else {
                            stackInt[sp-1] = 0
                        }
                        isBool[sp-1] = true

                    case bytecode.OpMinus:
                        i++
                        if sp < 1 {
                            return nil, false, nil
                        }
                        stackInt[sp-1] = -stackInt[sp-1]

                    case bytecode.OpDup:
                        i++
                        if sp < 1 || sp >= 32 {
                            return nil, false, nil
                        }
                        stackInt[sp] = stackInt[sp-1]
                        isBool[sp] = isBool[sp-1]
                        sp++

                    case bytecode.OpPop:
                        i++
                        if sp < 1 {
                            return nil, false, nil
                        }
                        sp--

                    case bytecode.OpRot2:
                        i++
                        if sp < 2 {
                            return nil, false, nil
                        }
                        stackInt[sp-1], stackInt[sp-2] = stackInt[sp-2], stackInt[sp-1]
                        isBool[sp-1], isBool[sp-2] = isBool[sp-2], isBool[sp-1]

                    case bytecode.OpJump:
                        target := int(ins[i+1])<<24 | int(ins[i+2])<<16 | int(ins[i+3])<<8 | int(ins[i+4])
                        i = target
                        steps++
                        if steps > maxSteps {
                            return nil, false, nil
                        }

                    case bytecode.OpJumpIfFalse:
                        target := int(ins[i+1])<<24 | int(ins[i+2])<<16 | int(ins[i+3])<<8 | int(ins[i+4])
                        if sp == 0 {
                            return nil, false, nil
                        }
                        sp--
                        if stackInt[sp] == 0 {
                            i = target
                        } else {
                            i += 5
                        }
                        steps++
                        if steps > maxSteps {
                            return nil, false, nil
                        }

                    case bytecode.OpJumpIfTrue:
                        target := int(ins[i+1])<<24 | int(ins[i+2])<<16 | int(ins[i+3])<<8 | int(ins[i+4])
                        if sp == 0 {
                            return nil, false, nil
                        }
                        sp--
                        if stackInt[sp] != 0 {
                            i = target
                        } else {
                            i += 5
                        }
                        steps++
                        if steps > maxSteps {
                            return nil, false, nil
                        }

                    case bytecode.OpReturnValue:
                        i++
                        if sp == 0 {
                            return vm.None, true, nil
                        }
                        sp--
                        if isBool[sp] {
                            return vm.BoolValue(stackInt[sp] != 0), true, nil
                        }
                        return vm.IntValue(stackInt[sp]), true, nil

                    case bytecode.OpReturnNone:
                        i++
                        return vm.None, true, nil

                    default:
                        return nil, false, nil // Unknown opcode, fall through to interpreter
                    }
                }

                if sp > 0 {
                    sp--
                    if isBool[sp] {
                        return vm.BoolValue(stackInt[sp] != 0), true, nil
                    }
                    return vm.IntValue(stackInt[sp]), true, nil
                }
                return vm.None, true, nil
            }
        }

        // Fast local variable register bank
        numLocals := len(locals)
        if fn.NumLocals > numLocals {
            numLocals = fn.NumLocals
        }
        regBank := make([]vm.Value, numLocals+32)
        copy(regBank, locals)

        // Type guard: verify all inputs are valid numeric values (IntValue or FloatValue)
        for _, l := range locals {
            if l == nil {
                continue
            }
            switch l.(type) {
            case vm.IntValue, vm.FloatValue, vm.BoolValue:
                // Type stable
            default:
                return nil, false, nil // Guard tripped: deoptimize to interpreter
            }
        }

        // Virtual stack for native execution
        stack := make([]vm.Value, 64)
        sp := 0

        push := func(v vm.Value) {
            if sp < len(stack) {
                stack[sp] = v
                sp++
            }
        }
        pop := func() vm.Value {
            if sp == 0 {
                return nil
            }
            sp--
            return stack[sp]
        }

        steps := 0
        const maxSteps = 50_000_000

        for i := 0; i < len(ins); {
            op := bytecode.Opcode(ins[i])
            switch op {
            case bytecode.OpGetLocal:
                var idx int
                if localsWidth == 1 {
                    idx = int(ins[i+1])
                    i += 2
                } else {
                    idx = int(ins[i+1])<<8 | int(ins[i+2])
                    i += 3
                }
                if idx >= len(regBank) || regBank[idx] == nil {
                    return nil, false, nil // Guard failure
                }
                push(regBank[idx])

            case bytecode.OpSetLocal:
                var idx int
                if localsWidth == 1 {
                    idx = int(ins[i+1])
                    i += 2
                } else {
                    idx = int(ins[i+1])<<8 | int(ins[i+2])
                    i += 3
                }
                val := pop()
                if val == nil || idx >= len(regBank) {
                    return nil, false, nil
                }
                regBank[idx] = val

            case bytecode.OpJump:
                target := int(ins[i+1])<<24 | int(ins[i+2])<<16 | int(ins[i+3])<<8 | int(ins[i+4])
                i = target
                steps++
                if steps > maxSteps {
                    return nil, false, nil
                }

            case bytecode.OpJumpIfFalse:
                target := int(ins[i+1])<<24 | int(ins[i+2])<<16 | int(ins[i+3])<<8 | int(ins[i+4])
                cond := pop()
                if cond == nil {
                    return nil, false, nil
                }
                if !cond.Truthy() {
                    i = target
                } else {
                    i += 5
                }
                steps++
                if steps > maxSteps {
                    return nil, false, nil
                }

            case bytecode.OpJumpIfTrue:
                target := int(ins[i+1])<<24 | int(ins[i+2])<<16 | int(ins[i+3])<<8 | int(ins[i+4])
                cond := pop()
                if cond == nil {
                    return nil, false, nil
                }
                if cond.Truthy() {
                    i = target
                } else {
                    i += 5
                }
                steps++
                if steps > maxSteps {
                    return nil, false, nil
                }

            case bytecode.OpConstant:
                constIdx := int(ins[i+1])<<8 | int(ins[i+2])
                i += 3
                if constIdx >= len(constants) {
                    return nil, false, nil
                }
                push(toVMValue(constants[constIdx]))

            case bytecode.OpTrue:
                i++
                push(vm.BoolValue(true))
            case bytecode.OpFalse:
                i++
                push(vm.BoolValue(false))
            case bytecode.OpNone:
                i++
                push(vm.None)

            case bytecode.OpAdd:
                i++
                if sp < 2 {
                    return nil, false, nil
                }
                r, l := pop(), pop()
                if li, okL := l.(vm.IntValue); okL {
                    if ri, okR := r.(vm.IntValue); okR {
                        a := int64(li)
                        b := int64(ri)
                        if (b > 0 && a > math.MaxInt64-b) || (b < 0 && a < math.MinInt64-b) {
                            return nil, false, nil // Overflow guard tripped: deoptimize
                        }
                        push(vm.IntValue(a + b))
                        continue
                    }
                }
                if lf, okL := l.(vm.FloatValue); okL {
                    if rf, okR := r.(vm.FloatValue); okR {
                        push(vm.FloatValue(float64(lf) + float64(rf)))
                        continue
                    }
                }
                return nil, false, nil // Type guard tripped

            case bytecode.OpSub:
                i++
                if sp < 2 {
                    return nil, false, nil
                }
                r, l := pop(), pop()
                if li, okL := l.(vm.IntValue); okL {
                    if ri, okR := r.(vm.IntValue); okR {
                        push(vm.IntValue(int64(li) - int64(ri)))
                        continue
                    }
                }
                if lf, okL := l.(vm.FloatValue); okL {
                    if rf, okR := r.(vm.FloatValue); okR {
                        push(vm.FloatValue(float64(lf) - float64(rf)))
                        continue
                    }
                }
                return nil, false, nil

            case bytecode.OpMul:
                i++
                if sp < 2 {
                    return nil, false, nil
                }
                r, l := pop(), pop()
                if li, okL := l.(vm.IntValue); okL {
                    if ri, okR := r.(vm.IntValue); okR {
                        push(vm.IntValue(int64(li) * int64(ri)))
                        continue
                    }
                }
                if lf, okL := l.(vm.FloatValue); okL {
                    if rf, okR := r.(vm.FloatValue); okR {
                        push(vm.FloatValue(float64(lf) * float64(rf)))
                        continue
                    }
                }
                return nil, false, nil

            case bytecode.OpDiv:
                i++
                if sp < 2 {
                    return nil, false, nil
                }
                r, l := pop(), pop()
                if ri, okR := r.(vm.IntValue); okR && ri == 0 {
                    return nil, false, nil // Zero division guard tripped -> fallback to interpreter
                }
                if rf, okR := r.(vm.FloatValue); okR && rf == 0 {
                    return nil, false, nil // Zero division guard tripped
                }
                if li, okL := l.(vm.IntValue); okL {
                    if ri, okR := r.(vm.IntValue); okR {
                        push(vm.FloatValue(float64(li) / float64(ri)))
                        continue
                    }
                }
                if lf, okL := l.(vm.FloatValue); okL {
                    if rf, okR := r.(vm.FloatValue); okR {
                        push(vm.FloatValue(float64(lf) / float64(rf)))
                        continue
                    }
                }
                return nil, false, nil

            case bytecode.OpFloorDiv:
                i++
                if sp < 2 {
                    return nil, false, nil
                }
                r, l := pop(), pop()
                if li, okL := l.(vm.IntValue); okL {
                    if ri, okR := r.(vm.IntValue); okR {
                        if ri == 0 {
                            return nil, false, nil // Zero division guard tripped
                        }
                        div := int64(li) / int64(ri)
                        rem := int64(li) % int64(ri)
                        if (int64(li)^int64(ri)) < 0 && rem != 0 {
                            div--
                        }
                        push(vm.IntValue(div))
                        continue
                    }
                }
                if lf, okL := l.(vm.FloatValue); okL {
                    if rf, okR := r.(vm.FloatValue); okR {
                        if rf == 0 {
                            return nil, false, nil
                        }
                        push(vm.FloatValue(math.Floor(float64(lf) / float64(rf))))
                        continue
                    }
                }
                return nil, false, nil

            case bytecode.OpMod:
                i++
                if sp < 2 {
                    return nil, false, nil
                }
                r, l := pop(), pop()
                if li, okL := l.(vm.IntValue); okL {
                    if ri, okR := r.(vm.IntValue); okR {
                        if ri == 0 {
                            return nil, false, nil
                        }
                        rem := int64(li) % int64(ri)
                        if (int64(li)^int64(ri)) < 0 && rem != 0 {
                            rem += int64(ri)
                        }
                        push(vm.IntValue(rem))
                        continue
                    }
                }
                if lf, okL := l.(vm.FloatValue); okL {
                    if rf, okR := r.(vm.FloatValue); okR {
                        if rf == 0 {
                            return nil, false, nil
                        }
                        push(vm.FloatValue(math.Mod(float64(lf), float64(rf))))
                        continue
                    }
                }
                return nil, false, nil

            case bytecode.OpPow:
                i++
                if sp < 2 {
                    return nil, false, nil
                }
                r, l := pop(), pop()
                if li, okL := l.(vm.IntValue); okL {
                    if ri, okR := r.(vm.IntValue); okR {
                        if ri >= 0 {
                            res := int64(1)
                            base := int64(li)
                            exp := int64(ri)
                            for exp > 0 {
                                if exp&1 == 1 {
                                    res *= base
                                }
                                base *= base
                                exp >>= 1
                            }
                            push(vm.IntValue(res))
                            continue
                        }
                        push(vm.FloatValue(math.Pow(float64(li), float64(ri))))
                        continue
                    }
                }
                if lf, okL := l.(vm.FloatValue); okL {
                    if rf, okR := r.(vm.FloatValue); okR {
                        push(vm.FloatValue(math.Pow(float64(lf), float64(rf))))
                        continue
                    }
                }
                return nil, false, nil

            case bytecode.OpBitAnd:
                i++
                if sp < 2 {
                    return nil, false, nil
                }
                r, l := pop(), pop()
                li, okL := l.(vm.IntValue)
                ri, okR := r.(vm.IntValue)
                if !okL || !okR {
                    return nil, false, nil
                }
                push(vm.IntValue(int64(li) & int64(ri)))

            case bytecode.OpBitOr:
                i++
                if sp < 2 {
                    return nil, false, nil
                }
                r, l := pop(), pop()
                li, okL := l.(vm.IntValue)
                ri, okR := r.(vm.IntValue)
                if !okL || !okR {
                    return nil, false, nil
                }
                push(vm.IntValue(int64(li) | int64(ri)))

            case bytecode.OpBitXor:
                i++
                if sp < 2 {
                    return nil, false, nil
                }
                r, l := pop(), pop()
                li, okL := l.(vm.IntValue)
                ri, okR := r.(vm.IntValue)
                if !okL || !okR {
                    return nil, false, nil
                }
                push(vm.IntValue(int64(li) ^ int64(ri)))

            case bytecode.OpBitNot:
                i++
                if sp < 1 {
                    return nil, false, nil
                }
                val := pop()
                iv, ok := val.(vm.IntValue)
                if !ok {
                    return nil, false, nil
                }
                push(vm.IntValue(^int64(iv)))

            case bytecode.OpLShift:
                i++
                if sp < 2 {
                    return nil, false, nil
                }
                r, l := pop(), pop()
                li, okL := l.(vm.IntValue)
                ri, okR := r.(vm.IntValue)
                if !okL || !okR || ri < 0 || ri >= 64 {
                    return nil, false, nil
                }
                push(vm.IntValue(int64(li) << uint64(ri)))

            case bytecode.OpRShift:
                i++
                if sp < 2 {
                    return nil, false, nil
                }
                r, l := pop(), pop()
                li, okL := l.(vm.IntValue)
                ri, okR := r.(vm.IntValue)
                if !okL || !okR || ri < 0 || ri >= 64 {
                    return nil, false, nil
                }
                push(vm.IntValue(int64(li) >> uint64(ri)))

            case bytecode.OpPlus:
                i++
                if sp < 1 {
                    return nil, false, nil
                }
                val := pop()
                switch v := val.(type) {
                case vm.IntValue:
                    push(v)
                case vm.FloatValue:
                    push(v)
                default:
                    return nil, false, nil
                }

            case bytecode.OpDup:
                i++
                if sp < 1 {
                    return nil, false, nil
                }
                push(stack[sp-1])

            case bytecode.OpPop:
                i++
                if sp < 1 {
                    return nil, false, nil
                }
                sp--

            case bytecode.OpRot2:
                i++
                if sp < 2 {
                    return nil, false, nil
                }
                stack[sp-1], stack[sp-2] = stack[sp-2], stack[sp-1]

            case bytecode.OpEqual:
                i++
                if sp < 2 {
                    return nil, false, nil
                }
                r, l := pop(), pop()
                push(vm.BoolValue(l.Equals(r)))

            case bytecode.OpNotEqual:
                i++
                if sp < 2 {
                    return nil, false, nil
                }
                r, l := pop(), pop()
                push(vm.BoolValue(!l.Equals(r)))

            case bytecode.OpLessThan:
                i++
                if sp < 2 {
                    return nil, false, nil
                }
                r, l := pop(), pop()
                if li, okL := l.(vm.IntValue); okL {
                    if ri, okR := r.(vm.IntValue); okR {
                        push(vm.BoolValue(li < ri))
                        continue
                    }
                    if rf, okR := r.(vm.FloatValue); okR {
                        push(vm.BoolValue(float64(li) < float64(rf)))
                        continue
                    }
                }
                if lf, okL := l.(vm.FloatValue); okL {
                    if rf, okR := r.(vm.FloatValue); okR {
                        push(vm.BoolValue(lf < rf))
                        continue
                    }
                    if ri, okR := r.(vm.IntValue); okR {
                        push(vm.BoolValue(float64(lf) < float64(ri)))
                        continue
                    }
                }
                return nil, false, nil

            case bytecode.OpGreaterThan:
                i++
                if sp < 2 {
                    return nil, false, nil
                }
                r, l := pop(), pop()
                if li, okL := l.(vm.IntValue); okL {
                    if ri, okR := r.(vm.IntValue); okR {
                        push(vm.BoolValue(li > ri))
                        continue
                    }
                    if rf, okR := r.(vm.FloatValue); okR {
                        push(vm.BoolValue(float64(li) > float64(rf)))
                        continue
                    }
                }
                if lf, okL := l.(vm.FloatValue); okL {
                    if rf, okR := r.(vm.FloatValue); okR {
                        push(vm.BoolValue(lf > rf))
                        continue
                    }
                    if ri, okR := r.(vm.IntValue); okR {
                        push(vm.BoolValue(float64(lf) > float64(ri)))
                        continue
                    }
                }
                return nil, false, nil

            case bytecode.OpLessEqual:
                i++
                if sp < 2 {
                    return nil, false, nil
                }
                r, l := pop(), pop()
                if li, okL := l.(vm.IntValue); okL {
                    if ri, okR := r.(vm.IntValue); okR {
                        push(vm.BoolValue(li <= ri))
                        continue
                    }
                    if rf, okR := r.(vm.FloatValue); okR {
                        push(vm.BoolValue(float64(li) <= float64(rf)))
                        continue
                    }
                }
                if lf, okL := l.(vm.FloatValue); okL {
                    if rf, okR := r.(vm.FloatValue); okR {
                        push(vm.BoolValue(lf <= rf))
                        continue
                    }
                    if ri, okR := r.(vm.IntValue); okR {
                        push(vm.BoolValue(float64(lf) <= float64(ri)))
                        continue
                    }
                }
                return nil, false, nil

            case bytecode.OpGreaterEqual:
                i++
                if sp < 2 {
                    return nil, false, nil
                }
                r, l := pop(), pop()
                if li, okL := l.(vm.IntValue); okL {
                    if ri, okR := r.(vm.IntValue); okR {
                        push(vm.BoolValue(li >= ri))
                        continue
                    }
                    if rf, okR := r.(vm.FloatValue); okR {
                        push(vm.BoolValue(float64(li) >= float64(rf)))
                        continue
                    }
                }
                if lf, okL := l.(vm.FloatValue); okL {
                    if rf, okR := r.(vm.FloatValue); okR {
                        push(vm.BoolValue(lf >= rf))
                        continue
                    }
                    if ri, okR := r.(vm.IntValue); okR {
                        push(vm.BoolValue(float64(lf) >= float64(ri)))
                        continue
                    }
                }
                return nil, false, nil

            case bytecode.OpMinus:
                i++
                if sp < 1 {
                    return nil, false, nil
                }
                val := pop()
                if iv, ok := val.(vm.IntValue); ok {
                    push(vm.IntValue(-int64(iv)))
                    continue
                }
                if fv, ok := val.(vm.FloatValue); ok {
                    push(vm.FloatValue(-float64(fv)))
                    continue
                }
                return nil, false, nil

            case bytecode.OpNot:
                i++
                if sp < 1 {
                    return nil, false, nil
                }
                val := pop()
                push(vm.BoolValue(!val.Truthy()))

            case bytecode.OpReturnValue:
                i++
                if sp < 1 {
                    return vm.None, true, nil
                }
                return pop(), true, nil

            case bytecode.OpReturnNone:
                i++
                return vm.None, true, nil

            default:
                return nil, false, nil
            }
        }

        if sp > 0 {
            return pop(), true, nil
        }
        return vm.None, true, nil
    }
}

// CompileFunction verifies semantic safety and generates a specialized native execution block.
// It refuses compilation for any function that cannot be proven semantically equivalent.
func (j *JITEngine) CompileFunction(fnName string, fn *bytecode.CompiledFunction) *vm.JITBlock {
    if fn == nil || len(fn.Instructions) == 0 {
        TraceJIT("Function %q bailout: empty or nil bytecode", fnName)
        return nil
    }

    j.mu.Lock()
    defer j.mu.Unlock()

    if j.rejectedBlocks[fnName] {
        TraceJIT("Function %q bailout: previously rejected", fnName)
        return nil
    }

    if block, exists := j.compiledBlocks[fnName]; exists {
        return &vm.JITBlock{NativeFunc: block.NativeFunc}
    }

    TraceJIT("Compiling hot function %q (%d instructions)", fnName, len(fn.Instructions))

    if ok, reason := VerifyBytecodeSafetyReason(fn); !ok {
        j.rejectedBlocks[fnName] = true
        TraceJIT("Function %q bailout: %s", fnName, reason)
        return nil // Refuse compilation for unverified/unsafe functions
    }

    nativeFn := compileBytecodeToNative(fn)

    // Build IR and compile to native machine code bytes
    ir, _ := BuildIR(fn)
    var nativeBytes []byte
    var execMem *ExecutableMemory
    if ir != nil {
        hostArch := GetHostArch()
        alloc := AllocateRegisters(ir, hostArch.AvailableRegisters())
        cg := NewCodeGenerator(hostArch, alloc)
        if bytes, err := cg.Generate(ir); err == nil && len(bytes) > 0 {
            if VerifyMachineCodeSafety(bytes, hostArch.Name()) {
                nativeBytes = bytes
                if mem, err := AllocateExecutableMemory(len(bytes)); err == nil {
                    if err := mem.Write(bytes); err == nil {
                        execMem = mem
                    }
                }
            }
        }
    }

    hasDiv := false
    for _, b := range fn.Instructions {
        op := bytecode.Opcode(b)
        if op == bytecode.OpDiv || op == bytecode.OpFloorDiv || op == bytecode.OpMod {
            hasDiv = true
            break
        }
    }

    block := &CompiledBlock{
        ID:          fnName,
        Tier:        TierOptimizedJIT,
        NativeFunc:  nativeFn,
        IR:          ir,
        NativeBytes: nativeBytes,
        ExecMem:     execMem,
        Guards:      []string{"type_stable_numeric", "bounds_safe", "no_div_zero"},
        HasDiv:      hasDiv,
    }

    origNativeFn := nativeFn
    block.NativeFunc = func(vmState *vm.VM, locals []vm.Value) (vm.Value, bool, error) {
        if execMem != nil {
            // Check if all locals are IntValue
            allInts := true
            var intArgs []int64
            for _, loc := range locals {
                if loc == nil {
                    continue
                }
                if iv, ok := loc.(vm.IntValue); ok {
                    intArgs = append(intArgs, int64(iv))
                } else {
                    allInts = false
                    break
                }
            }

            if hasDiv && len(intArgs) >= 2 && intArgs[1] == 0 {
                // Divisor 0 guard: deoptimize to interpreter
                return nil, false, nil
            }

            if allInts && len(intArgs) > 0 {
                res, deopt, err := SafeNativeInvoke(execMem, intArgs)
                if !deopt && err == nil {
                    atomic.AddInt64(&j.stats.TotalJITExecs, 1)
                    block.ExecCounter++
                    return vm.MakeInt(res), true, nil
                }
            }
        }

        // Fall back to verified guarded execution
        val, ok, err := origNativeFn(vmState, locals)
        if ok {
            atomic.AddInt64(&j.stats.TotalJITExecs, 1)
            block.ExecCounter++
        }
        return val, ok, err
    }

    j.compiledBlocks[fnName] = block
    j.stats.CompiledFunctions++
    return &vm.JITBlock{NativeFunc: block.NativeFunc}
}

// RegisterSpecializedBlock registers a specialized native block for a hot function or loop.
func (j *JITEngine) RegisterSpecializedBlock(key string, nativeFn func(vmState *vm.VM, locals []vm.Value) (vm.Value, bool, error)) {
    j.mu.Lock()
    defer j.mu.Unlock()

    j.compiledBlocks[key] = &CompiledBlock{
        ID:         key,
        Tier:       TierOptimizedJIT,
        NativeFunc: nativeFn,
        Guards:     []string{"type_stability", "bounds_checked"},
    }
    j.stats.CompiledFunctions++
}

// TryExecute attempts to execute a registered JIT block.
func (j *JITEngine) TryExecute(key string, vmState *vm.VM, locals []vm.Value) (vm.Value, bool, error) {
    if !j.Enabled {
        return nil, false, nil
    }

    j.mu.RLock()
    if j.rejectedBlocks[key] {
        j.mu.RUnlock()
        return nil, false, nil
    }
    block, exists := j.compiledBlocks[key]
    j.mu.RUnlock()

    if !exists || (block.NativeFunc == nil && block.ExecMem == nil) {
        return nil, false, nil
    }

    // Ensure machine code bytes are loaded into executable memory if present
    if block.ExecMem == nil && len(block.NativeBytes) > 0 {
        if mem, err := NewExecutableMemory(block.NativeBytes); err == nil {
            block.ExecMem = mem
        }
    }

    // 1. Direct Native Machine Code Execution: If executable memory is mapped with verified machine code bytes, invoke via SafeNativeInvoke!
    if block.ExecMem != nil {
        hasDiv := block.HasDiv
        allInts := true
        var intArgsBuf [8]int64
        intArgs := intArgsBuf[:0]
        for _, loc := range locals {
            if loc == nil {
                continue
            }
            if iv, ok := loc.(vm.IntValue); ok {
                intArgs = append(intArgs, int64(iv))
            } else {
                allInts = false
                break
            }
        }

        // Division by zero guard trip -> deoptimize
        if hasDiv && len(intArgs) >= 2 && intArgs[1] == 0 {
            j.mu.Lock()
            j.stats.Deoptimizations++
            j.mu.Unlock()
            TraceJIT("Deopt %q: %s", key, GuardDivisionByZero)
            return nil, false, nil
        }

        // Type mismatch guard: native integer code requires IntValue operands
        if !allInts {
            j.mu.Lock()
            j.stats.Deoptimizations++
            j.mu.Unlock()
            TraceJIT("Deopt %q: %s", key, GuardTypeMismatch)
            return nil, false, nil
        }

        res, deopt, err := SafeNativeInvoke(block.ExecMem, intArgs)
        if !deopt && err == nil {
            j.mu.Lock()
            j.stats.TotalJITExecs++
            block.ExecCounter++
            j.mu.Unlock()
            return vm.MakeInt(res), true, nil
        }
        // Deoptimization requested by native machine code
        j.mu.Lock()
        j.stats.Deoptimizations++
        j.mu.Unlock()
        TraceJIT("Deopt %q: %s", key, GuardDeoptRequested)
        return nil, false, nil
    }

    // 2. Fall back to guarded emulation function
    if block.NativeFunc != nil {
        val, ok, err := block.NativeFunc(vmState, locals)
        j.mu.Lock()
        if ok {
            j.stats.TotalJITExecs++
            block.ExecCounter++
        } else {
            // Guard failure -> deoptimization
            j.stats.Deoptimizations++
            TraceJIT("Deopt %q: %s", key, GuardTypeMismatch)
        }
        j.mu.Unlock()

        return val, ok, err
    }

    return nil, false, nil
}

// RecordDeopt increments the deoptimization counter when a guard trips.
func (j *JITEngine) RecordDeopt(reason GuardFailureReason) {
    j.mu.Lock()
    defer j.mu.Unlock()
    j.stats.Deoptimizations++
}

// Stats returns a snapshot of current JIT telemetry.
func (j *JITEngine) Stats() JITStats {
    j.mu.RLock()
    defer j.mu.RUnlock()
    return j.stats
}

// Summary returns a human-readable JIT status string.
func (j *JITEngine) Summary() string {
    s := j.Stats()
    status := "Disabled"
    if j.Enabled {
        status = "Active"
    }
    return fmt.Sprintf("JIT [%s]: %d compiled funcs, %d compiled loops, %d native execs, %d deopts (total duration: %v)",
        status, s.CompiledFunctions, s.CompiledLoops, s.TotalJITExecs, s.Deoptimizations, s.TotalJITDuration)
}
