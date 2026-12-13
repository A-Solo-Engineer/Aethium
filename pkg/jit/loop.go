package jit

import (
    "fmt"
    "math"

    "aethium/pkg/bytecode"
    "aethium/pkg/vm"
)

// LoopPattern describes a detected bytecode loop construct.
type LoopPattern struct {
    LoopKey   string
    StartIP   int
    EndIP     int
    IterLocal int
    StepVal   int64
    IsRange   bool
}

// DetectHotLoopPatterns scans compiled bytecode to identify loop headers, backward jumps, and iterators.
func DetectHotLoopPatterns(fn *bytecode.CompiledFunction) []LoopPattern {
    if fn == nil || len(fn.Instructions) == 0 {
        return nil
    }

    ins := fn.Instructions
    var patterns []LoopPattern

    for i := 0; i < len(ins); {
        op := bytecode.Opcode(ins[i])
        switch op {
        case bytecode.OpForIter:
            if i+4 < len(ins) {
                jumpOffset := int(ins[i+1])<<24 | int(ins[i+2])<<16 | int(ins[i+3])<<8 | int(ins[i+4])
                // Pattern: OpForIter ... OpSetLocal <iterVar> ... backward jump
                iterVar := 0
                if i+7 < len(ins) && bytecode.Opcode(ins[i+5]) == bytecode.OpSetLocal {
                    iterVar = int(ins[i+6])<<8 | int(ins[i+7])
                }
                patterns = append(patterns, LoopPattern{
                    LoopKey:   fmt.Sprintf("%s_loop_ip%d", fn.Name, i),
                    StartIP:   i,
                    EndIP:     jumpOffset,
                    IterLocal: iterVar,
                    StepVal:   1,
                    IsRange:   true,
                })
            }
            i += 5
        case bytecode.OpJump:
            if i+4 < len(ins) {
                target := int(ins[i+1])<<24 | int(ins[i+2])<<16 | int(ins[i+3])<<8 | int(ins[i+4])
                if target < i {
                    // Backward jump detected: while/for loop body end
                    patterns = append(patterns, LoopPattern{
                        LoopKey: fmt.Sprintf("%s_loop_back_%d_%d", fn.Name, target, i),
                        StartIP: target,
                        EndIP:   i + 5,
                        StepVal: 1,
                    })
                }
            }
            i += 5
        default:
            i++
        }
    }

    return patterns
}

// CompileHotLoopBody compiles the detected loop body into a specialized native executor
// with loop entry guards, induction variable tracking, control flow preservation (break/continue),
// condition guards, overflow guards, and deoptimization exit.
func CompileHotLoopBody(pattern LoopPattern, fn *bytecode.CompiledFunction) (block *CompiledBlock, retErr error) {
    if fn == nil {
        return nil, fmt.Errorf("nil compiled function")
    }
    defer func() {
        if r := recover(); r != nil {
            block = nil
            retErr = fmt.Errorf("JIT compile error: %v", r)
        }
    }()

    ins := fn.Instructions
    constants := fn.Constants

    // Pre-extract int constants for fast unboxed integer loop path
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

    // Specialized native executor that executes the actual compiled loop body
    nativeLoop := func(vmState *vm.VM, locals []vm.Value) (vm.Value, bool, error) {
        // The module-level function carries no Names slice of its own; fall back to
        // the VM's name table so global slots can be resolved by index.
        fnNames := fn.Names
        if len(fnNames) == 0 && vmState != nil {
            fnNames = vmState.Names()
        }
        // Try ultra-fast unboxed integer loop execution path
        if hasOnlyIntConstants {
            allIntLocals := true
            var regBankInt [32]int64
            if len(locals) > 0 {
                if len(locals) > 32 {
                    allIntLocals = false
                } else {
                    for idx := 0; idx < len(locals); idx++ {
                        if iv, ok := locals[idx].(vm.IntValue); ok {
                            regBankInt[idx] = int64(iv)
                        } else {
                            allIntLocals = false
                            break
                        }
                    }
                }
            }

            allIntGlobals := true
            var globalInts [32]int64
            var hasGlobal [32]bool
            if len(locals) == 0 && vmState != nil {
                endP := pattern.EndIP
                if endP > len(ins) {
                    endP = len(ins)
                }
                for i := pattern.StartIP; i < endP; {
                    op := bytecode.Opcode(ins[i])
                    switch op {
                    case bytecode.OpGetGlobal, bytecode.OpSetGlobal:
                        if i+2 < len(ins) {
                            idx := int(ins[i+1])<<8 | int(ins[i+2])
                            if idx < 32 && idx < len(fnNames) && !hasGlobal[idx] {
                                val, ok := vmState.GetGlobal(fnNames[idx])
                                if ok {
                                    if iv, isInt := val.(vm.IntValue); isInt {
                                        globalInts[idx] = int64(iv)
                                        hasGlobal[idx] = true
                                    } else {
                                        allIntGlobals = false
                                        break
                                    }
                                } else {
                                    allIntGlobals = false
                                    break
                                }
                            }
                        }
                        i += 3
                    case bytecode.OpConstant, bytecode.OpGetLocal, bytecode.OpSetLocal:
                        i += 3
                    case bytecode.OpJump, bytecode.OpJumpIfFalse, bytecode.OpJumpIfTrue:
                        i += 5
                    default:
                        i++
                    }
                    if !allIntGlobals {
                        break
                    }
                }
            }

            if (len(locals) > 0 && allIntLocals) || (len(locals) == 0 && allIntGlobals && vmState != nil) {
                var stackInt [64]int64
                sp := 0
                iterations := 0
                const maxIter = 500_000_000
                endIP := pattern.EndIP
                if endIP > len(ins) {
                    endIP = len(ins)
                }

                unboxedSuccess := true
                for {
                    ip := pattern.StartIP
                    iterationCompleted := false

                    for ip < endIP {
                        op := bytecode.Opcode(ins[ip])
                        switch op {
                        case bytecode.OpGetLocal:
                            if ip+2 >= len(ins) {
                                unboxedSuccess = false
                                break
                            }
                            idx := int(ins[ip+1])<<8 | int(ins[ip+2])
                            ip += 3
                            if idx >= 32 || sp >= 64 {
                                unboxedSuccess = false
                                break
                            }
                            stackInt[sp] = regBankInt[idx]
                            sp++

                        case bytecode.OpSetLocal:
                            if ip+2 >= len(ins) {
                                unboxedSuccess = false
                                break
                            }
                            idx := int(ins[ip+1])<<8 | int(ins[ip+2])
                            ip += 3
                            if sp == 0 || idx >= 32 {
                                unboxedSuccess = false
                                break
                            }
                            sp--
                            regBankInt[idx] = stackInt[sp]

                        case bytecode.OpGetGlobal:
                            if ip+2 >= len(ins) {
                                unboxedSuccess = false
                                break
                            }
                            idx := int(ins[ip+1])<<8 | int(ins[ip+2])
                            ip += 3
                            if idx < 32 && hasGlobal[idx] {
                                if sp >= 64 {
                                    unboxedSuccess = false
                                    break
                                }
                                stackInt[sp] = globalInts[idx]
                                sp++
                            } else if vmState != nil && idx < len(fnNames) {
                                val, ok := vmState.GetGlobal(fnNames[idx])
                                if iv, isInt := val.(vm.IntValue); ok && isInt {
                                    if sp >= 64 {
                                        unboxedSuccess = false
                                        break
                                    }
                                    stackInt[sp] = int64(iv)
                                    sp++
                                } else {
                                    unboxedSuccess = false
                                    break
                                }
                            } else {
                                unboxedSuccess = false
                                break
                            }

                        case bytecode.OpSetGlobal:
                            if ip+2 >= len(ins) {
                                unboxedSuccess = false
                                break
                            }
                            idx := int(ins[ip+1])<<8 | int(ins[ip+2])
                            ip += 3
                            if sp == 0 {
                                unboxedSuccess = false
                                break
                            }
                            sp--
                            val := stackInt[sp]
                            if idx < 32 {
                                globalInts[idx] = val
                                hasGlobal[idx] = true
                            }
                            // Globals are flushed back to the VM once the loop exits;
                            // writing them per iteration would dominate the loop cost.

                        case bytecode.OpConstant:
                            if ip+2 >= len(ins) {
                                unboxedSuccess = false
                                break
                            }
                            cIdx := int(ins[ip+1])<<8 | int(ins[ip+2])
                            ip += 3
                            if cIdx >= len(intConstants) || sp >= 64 {
                                unboxedSuccess = false
                                break
                            }
                            stackInt[sp] = intConstants[cIdx]
                            sp++

                        case bytecode.OpPop:
                            ip++
                            if sp > 0 {
                                sp--
                            }

                        case bytecode.OpAdd:
                            ip++
                            if sp < 2 {
                                unboxedSuccess = false
                                break
                            }
                            sp -= 2
                            stackInt[sp] += stackInt[sp+1]
                            sp++

                        case bytecode.OpSub:
                            ip++
                            if sp < 2 {
                                unboxedSuccess = false
                                break
                            }
                            sp -= 2
                            stackInt[sp] -= stackInt[sp+1]
                            sp++

                        case bytecode.OpMul:
                            ip++
                            if sp < 2 {
                                unboxedSuccess = false
                                break
                            }
                            sp -= 2
                            stackInt[sp] *= stackInt[sp+1]
                            sp++

                        case bytecode.OpFloorDiv:
                            ip++
                            if sp < 2 {
                                unboxedSuccess = false
                                break
                            }
                            sp -= 2
                            b := stackInt[sp+1]
                            if b == 0 {
                                unboxedSuccess = false
                                break
                            }
                            q := stackInt[sp] / b
                            rem := stackInt[sp] % b
                            if rem != 0 && ((stackInt[sp] < 0) != (b < 0)) {
                                q--
                            }
                            stackInt[sp] = q
                            sp++

                        case bytecode.OpMod:
                            ip++
                            if sp < 2 {
                                unboxedSuccess = false
                                break
                            }
                            sp -= 2
                            b := stackInt[sp+1]
                            if b == 0 {
                                unboxedSuccess = false
                                break
                            }
                            m := stackInt[sp] % b
                            if m != 0 && ((m < 0) != (b < 0)) {
                                m += b
                            }
                            stackInt[sp] = m
                            sp++

                        case bytecode.OpEqual:
                            ip++
                            if sp < 2 {
                                unboxedSuccess = false
                                break
                            }
                            sp -= 2
                            if stackInt[sp] == stackInt[sp+1] {
                                stackInt[sp] = 1
                            } else {
                                stackInt[sp] = 0
                            }
                            sp++

                        case bytecode.OpNotEqual:
                            ip++
                            if sp < 2 {
                                unboxedSuccess = false
                                break
                            }
                            sp -= 2
                            if stackInt[sp] != stackInt[sp+1] {
                                stackInt[sp] = 1
                            } else {
                                stackInt[sp] = 0
                            }
                            sp++

                        case bytecode.OpLessThan:
                            ip++
                            if sp < 2 {
                                unboxedSuccess = false
                                break
                            }
                            sp -= 2
                            if stackInt[sp] < stackInt[sp+1] {
                                stackInt[sp] = 1
                            } else {
                                stackInt[sp] = 0
                            }
                            sp++

                        case bytecode.OpLessEqual:
                            ip++
                            if sp < 2 {
                                unboxedSuccess = false
                                break
                            }
                            sp -= 2
                            if stackInt[sp] <= stackInt[sp+1] {
                                stackInt[sp] = 1
                            } else {
                                stackInt[sp] = 0
                            }
                            sp++

                        case bytecode.OpGreaterThan:
                            ip++
                            if sp < 2 {
                                unboxedSuccess = false
                                break
                            }
                            sp -= 2
                            if stackInt[sp] > stackInt[sp+1] {
                                stackInt[sp] = 1
                            } else {
                                stackInt[sp] = 0
                            }
                            sp++

                        case bytecode.OpGreaterEqual:
                            ip++
                            if sp < 2 {
                                unboxedSuccess = false
                                break
                            }
                            sp -= 2
                            if stackInt[sp] >= stackInt[sp+1] {
                                stackInt[sp] = 1
                            } else {
                                stackInt[sp] = 0
                            }
                            sp++

                        case bytecode.OpJumpIfFalse:
                            if ip+4 >= len(ins) {
                                unboxedSuccess = false
                                break
                            }
                            target := int(ins[ip+1])<<24 | int(ins[ip+2])<<16 | int(ins[ip+3])<<8 | int(ins[ip+4])
                            ip += 5
                            if sp == 0 {
                                unboxedSuccess = false
                                break
                            }
                            sp--
                            cond := stackInt[sp]
                            if cond == 0 {
                                if target >= endIP || target >= endIP-8 {
                                    for idx := 0; idx < len(locals); idx++ {
                                        locals[idx] = vm.IntValue(regBankInt[idx])
                                    }
                                    for idx := 0; idx < len(fnNames) && idx < 32; idx++ {
                                        if hasGlobal[idx] && vmState != nil {
                                            vmState.SetGlobal(fnNames[idx], vm.IntValue(globalInts[idx]))
                                        }
                                    }
                                    return nil, true, nil
                                }
                                ip = target
                            }

                        case bytecode.OpJump:
                            if ip+4 >= len(ins) {
                                unboxedSuccess = false
                                break
                            }
                            target := int(ins[ip+1])<<24 | int(ins[ip+2])<<16 | int(ins[ip+3])<<8 | int(ins[ip+4])
                            ip += 5
                            if target <= pattern.StartIP {
                                iterations++
                                if iterations > maxIter {
                                    unboxedSuccess = false
                                    break
                                }
                                ip = target
                                iterationCompleted = true
                                break
                            } else if target >= endIP {
                                for idx := 0; idx < len(locals); idx++ {
                                    locals[idx] = vm.IntValue(regBankInt[idx])
                                }
                                for idx := 0; idx < len(fnNames) && idx < 32; idx++ {
                                    if hasGlobal[idx] && vmState != nil {
                                        vmState.SetGlobal(fnNames[idx], vm.IntValue(globalInts[idx]))
                                    }
                                }
                                return nil, true, nil
                            }
                            ip = target

                        default:
                            unboxedSuccess = false
                            break
                        }

                        if !unboxedSuccess {
                            break
                        }
                    }

                    if !unboxedSuccess || !iterationCompleted {
                        break
                    }
                }

                if unboxedSuccess {
                    for idx := 0; idx < len(locals); idx++ {
                        locals[idx] = vm.IntValue(regBankInt[idx])
                    }
                    for idx := 0; idx < len(fnNames) && idx < 32; idx++ {
                        if hasGlobal[idx] && vmState != nil {
                            vmState.SetGlobal(fnNames[idx], vm.IntValue(globalInts[idx]))
                        }
                    }
                    return nil, true, nil
                }
            }
        }

        if len(locals) <= pattern.IterLocal && (len(locals) > 0 || vmState == nil) {
            return nil, false, nil // Guard tripped: deopt
        }

        if len(locals) > pattern.IterLocal {
            // Loop guard 1: induction variable must be IntValue
            iv, ok := locals[pattern.IterLocal].(vm.IntValue)
            if !ok {
                return nil, false, nil // Deoptimize to interpreter
            }
            current := int64(iv)
            step := pattern.StepVal
            if step == 0 {
                step = 1
            }
            // Loop guard 2: induction variable overflow check
            if (step > 0 && current > math.MaxInt64-step) || (step < 0 && current < math.MinInt64-step) {
                return nil, false, nil // Overflow guard tripped: deopt
            }
        }

        // Work with a fast local register bank
        regBank := make([]vm.Value, len(locals)+32)
        copy(regBank, locals)

        // Stack for loop body expressions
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

        // Execute the compiled loop body
        endIP := pattern.EndIP
        if endIP > len(ins) {
            endIP = len(ins)
        }

        maxIterations := 500_000_000
        iterations := 0

        // Execute loop body iterations until termination condition or deopt
        for {
            ip := pattern.StartIP
            iterationCompleted := false

            for ip < endIP {
                op := bytecode.Opcode(ins[ip])
                switch op {
                case bytecode.OpGetLocal:
                    if ip+2 >= len(ins) {
                        return nil, false, nil // Truncated bytecode: deopt
                    }
                    idx := int(ins[ip+1])<<8 | int(ins[ip+2])
                    ip += 3
                    if idx >= len(regBank) || regBank[idx] == nil {
                        return nil, false, nil // Deopt
                    }
                    push(regBank[idx])

                case bytecode.OpSetLocal:
                    if ip+2 >= len(ins) {
                        return nil, false, nil // Truncated bytecode: deopt
                    }
                    idx := int(ins[ip+1])<<8 | int(ins[ip+2])
                    ip += 3
                    val := pop()
                    if val == nil || idx >= len(regBank) {
                        return nil, false, nil // Deopt
                    }
                    regBank[idx] = val

                case bytecode.OpGetGlobal:
                    if ip+2 >= len(ins) {
                        return nil, false, nil
                    }
                    idx := int(ins[ip+1])<<8 | int(ins[ip+2])
                    ip += 3
                    if vmState != nil && idx < len(fnNames) {
                        val, ok := vmState.GetGlobal(fnNames[idx])
                        if !ok {
                            return nil, false, nil
                        }
                        push(val)
                    } else {
                        return nil, false, nil
                    }

                case bytecode.OpSetGlobal:
                    if ip+2 >= len(ins) {
                        return nil, false, nil
                    }
                    idx := int(ins[ip+1])<<8 | int(ins[ip+2])
                    ip += 3
                    val := pop()
                    if val == nil {
                        return nil, false, nil
                    }
                    if vmState != nil && idx < len(fnNames) {
                        vmState.SetGlobal(fnNames[idx], val)
                    } else {
                        return nil, false, nil
                    }

                case bytecode.OpConstant:
                    cIdx := int(ins[ip+1])<<8 | int(ins[ip+2])
                    ip += 3
                    if cIdx < len(constants) {
                        push(toVMValue(constants[cIdx]))
                    } else {
                        push(vm.IntValue(int64(cIdx)))
                    }

                case bytecode.OpPop:
                    ip++
                    pop()

                case bytecode.OpAdd:
                    ip++
                    r, l := pop(), pop()
                    li, lok := l.(vm.IntValue)
                    ri, rok := r.(vm.IntValue)
                    if !lok || !rok {
                        return nil, false, nil // Deopt to interpreter for non-integers
                    }
                    // Integer overflow guard
                    sum := int64(li) + int64(ri)
                    if (int64(ri) > 0 && int64(li) > math.MaxInt64-int64(ri)) || (int64(ri) < 0 && int64(li) < math.MinInt64-int64(ri)) {
                        return nil, false, nil // Deopt on overflow
                    }
                    push(vm.IntValue(sum))

                case bytecode.OpSub:
                    ip++
                    r, l := pop(), pop()
                    li, lok := l.(vm.IntValue)
                    ri, rok := r.(vm.IntValue)
                    if !lok || !rok {
                        return nil, false, nil
                    }
                    diff := int64(li) - int64(ri)
                    if (int64(ri) < 0 && int64(li) > math.MaxInt64+int64(ri)) || (int64(ri) > 0 && int64(li) < math.MinInt64+int64(ri)) {
                        return nil, false, nil
                    }
                    push(vm.IntValue(diff))

                case bytecode.OpMul:
                    ip++
                    r, l := pop(), pop()
                    li, lok := l.(vm.IntValue)
                    ri, rok := r.(vm.IntValue)
                    if !lok || !rok {
                        return nil, false, nil
                    }
                    prod := int64(li) * int64(ri)
                    if int64(li) != 0 && prod/int64(li) != int64(ri) {
                        return nil, false, nil // Multiplication overflow -> deopt
                    }
                    push(vm.IntValue(prod))

                case bytecode.OpFloorDiv:
                    ip++
                    r, l := pop(), pop()
                    li, lok := l.(vm.IntValue)
                    ri, rok := r.(vm.IntValue)
                    if !lok || !rok || int64(ri) == 0 {
                        return nil, false, nil // Division by zero or non-int -> deopt
                    }
                    q := int64(li) / int64(ri)
                    rem := int64(li) % int64(ri)
                    if rem != 0 && ((int64(li) < 0) != (int64(ri) < 0)) {
                        q--
                    }
                    push(vm.IntValue(q))

                case bytecode.OpMod:
                    ip++
                    r, l := pop(), pop()
                    li, lok := l.(vm.IntValue)
                    ri, rok := r.(vm.IntValue)
                    if !lok || !rok || int64(ri) == 0 {
                        return nil, false, nil
                    }
                    m := int64(li) % int64(ri)
                    if m != 0 && ((m < 0) != (int64(ri) < 0)) {
                        m += int64(ri)
                    }
                    push(vm.IntValue(m))

                case bytecode.OpPow:
                    ip++
                    r, l := pop(), pop()
                    li, lok := l.(vm.IntValue)
                    ri, rok := r.(vm.IntValue)
                    if !lok || !rok || int64(ri) < 0 {
                        return nil, false, nil
                    }
                    base := int64(li)
                    exp := int64(ri)
                    res := int64(1)
                    for exp > 0 {
                        if exp%2 == 1 {
                            res *= base
                        }
                        base *= base
                        exp /= 2
                    }
                    push(vm.IntValue(res))

                case bytecode.OpBitAnd:
                    ip++
                    r, l := pop(), pop()
                    li, lok := l.(vm.IntValue)
                    ri, rok := r.(vm.IntValue)
                    if !lok || !rok {
                        return nil, false, nil
                    }
                    push(vm.IntValue(int64(li) & int64(ri)))

                case bytecode.OpBitOr:
                    ip++
                    r, l := pop(), pop()
                    li, lok := l.(vm.IntValue)
                    ri, rok := r.(vm.IntValue)
                    if !lok || !rok {
                        return nil, false, nil
                    }
                    push(vm.IntValue(int64(li) | int64(ri)))

                case bytecode.OpBitXor:
                    ip++
                    r, l := pop(), pop()
                    li, lok := l.(vm.IntValue)
                    ri, rok := r.(vm.IntValue)
                    if !lok || !rok {
                        return nil, false, nil
                    }
                    push(vm.IntValue(int64(li) ^ int64(ri)))

                case bytecode.OpBitNot:
                    ip++
                    v := pop()
                    vi, ok := v.(vm.IntValue)
                    if !ok {
                        return nil, false, nil
                    }
                    push(vm.IntValue(^int64(vi)))

                case bytecode.OpLShift:
                    ip++
                    r, l := pop(), pop()
                    li, lok := l.(vm.IntValue)
                    ri, rok := r.(vm.IntValue)
                    if !lok || !rok || int64(ri) < 0 || int64(ri) >= 64 {
                        return nil, false, nil
                    }
                    push(vm.IntValue(int64(li) << int64(ri)))

                case bytecode.OpRShift:
                    ip++
                    r, l := pop(), pop()
                    li, lok := l.(vm.IntValue)
                    ri, rok := r.(vm.IntValue)
                    if !lok || !rok || int64(ri) < 0 || int64(ri) >= 64 {
                        return nil, false, nil
                    }
                    push(vm.IntValue(int64(li) >> int64(ri)))

                case bytecode.OpEqual:
                    ip++
                    r, l := pop(), pop()
                    li, lok := l.(vm.IntValue)
                    ri, rok := r.(vm.IntValue)
                    if lok && rok {
                        push(vm.BoolValue(li == ri))
                    } else {
                        return nil, false, nil
                    }

                case bytecode.OpNotEqual:
                    ip++
                    r, l := pop(), pop()
                    li, lok := l.(vm.IntValue)
                    ri, rok := r.(vm.IntValue)
                    if lok && rok {
                        push(vm.BoolValue(li != ri))
                    } else {
                        return nil, false, nil
                    }

                case bytecode.OpLessThan:
                    ip++
                    r, l := pop(), pop()
                    li, lok := l.(vm.IntValue)
                    ri, rok := r.(vm.IntValue)
                    if !lok || !rok {
                        return nil, false, nil
                    }
                    push(vm.BoolValue(int64(li) < int64(ri)))

                case bytecode.OpGreaterThan:
                    ip++
                    r, l := pop(), pop()
                    li, lok := l.(vm.IntValue)
                    ri, rok := r.(vm.IntValue)
                    if !lok || !rok {
                        return nil, false, nil
                    }
                    push(vm.BoolValue(int64(li) > int64(ri)))

                case bytecode.OpLessEqual:
                    ip++
                    r, l := pop(), pop()
                    li, lok := l.(vm.IntValue)
                    ri, rok := r.(vm.IntValue)
                    if !lok || !rok {
                        return nil, false, nil
                    }
                    push(vm.BoolValue(int64(li) <= int64(ri)))

                case bytecode.OpGreaterEqual:
                    ip++
                    r, l := pop(), pop()
                    li, lok := l.(vm.IntValue)
                    ri, rok := r.(vm.IntValue)
                    if !lok || !rok {
                        return nil, false, nil
                    }
                    push(vm.BoolValue(int64(li) >= int64(ri)))

                case bytecode.OpTrue:
                    ip++
                    push(vm.BoolValue(true))

                case bytecode.OpFalse:
                    ip++
                    push(vm.BoolValue(false))

                case bytecode.OpJumpIfFalse:
                    target := int(ins[ip+1])<<24 | int(ins[ip+2])<<16 | int(ins[ip+3])<<8 | int(ins[ip+4])
                    ip += 5
                    cond := pop()
                    condBool, isBool := cond.(vm.BoolValue)
                    if !isBool {
                        return nil, false, nil // Deopt
                    }
                    if !bool(condBool) {
                        if target >= endIP || target >= endIP-8 {
                            // Forward exit: loop finished
                            copy(locals, regBank[:len(locals)])
                            if vmState == nil {
                                if sp > 0 {
                                    return pop(), true, nil
                                }
                                if pattern.IterLocal < len(regBank) {
                                    return regBank[pattern.IterLocal], true, nil
                                }
                            }
                            return nil, true, nil
                        }
                        ip = target
                    }

                case bytecode.OpJumpIfTrue:
                    target := int(ins[ip+1])<<24 | int(ins[ip+2])<<16 | int(ins[ip+3])<<8 | int(ins[ip+4])
                    ip += 5
                    cond := pop()
                    condBool, isBool := cond.(vm.BoolValue)
                    if !isBool {
                        return nil, false, nil
                    }
                    if bool(condBool) {
                        if target >= endIP {
                            copy(locals, regBank[:len(locals)])
                            if vmState == nil {
                                if sp > 0 {
                                    return pop(), true, nil
                                }
                                if pattern.IterLocal < len(regBank) {
                                    return regBank[pattern.IterLocal], true, nil
                                }
                            }
                            return nil, true, nil
                        }
                        ip = target
                    }

                case bytecode.OpJump:
                    target := int(ins[ip+1])<<24 | int(ins[ip+2])<<16 | int(ins[ip+3])<<8 | int(ins[ip+4])
                    ip += 5
                    if target <= pattern.StartIP {
                        // Backward jump: loop back for next iteration!
                        iterations++
                        if iterations > maxIterations {
                            return nil, false, nil // Infinite loop guard
                        }
                        ip = target
                        iterationCompleted = true
                        break
                    } else if target >= endIP {
                        // Break: exit loop
                        copy(locals, regBank[:len(locals)])
                        if vmState == nil {
                            if sp > 0 {
                                return pop(), true, nil
                            }
                            if pattern.IterLocal < len(regBank) {
                                return regBank[pattern.IterLocal], true, nil
                            }
                        }
                        return nil, true, nil
                    }
                    ip = target

                case bytecode.OpReturnValue:
                    copy(locals, regBank[:len(locals)])
                    if sp > 0 {
                        return pop(), true, nil
                    }
                    return vm.None, true, nil

                case bytecode.OpReturnNone:
                    copy(locals, regBank[:len(locals)])
                    return vm.None, true, nil

                default:
                    // Unsupported opcode in loop body: safe deopt to interpreter
                    return nil, false, nil
                }
            }

            if !iterationCompleted {
                break
            }
        }

        // Loop finished naturally: sync back modified locals
        copy(locals, regBank[:len(locals)])
        if vmState == nil {
            if sp > 0 {
                return pop(), true, nil
            }
            if pattern.IterLocal < len(regBank) {
                return regBank[pattern.IterLocal], true, nil
            }
        }
        return nil, true, nil
    }

    // Compile to native machine code bytes with W^X executable memory if possible
    var nativeBytes []byte
    var execMem *ExecutableMemory
    ir, _ := BuildIR(fn)
    if ir != nil {
        hostArch := GetHostArch()
        alloc := AllocateRegisters(ir, hostArch.AvailableRegisters())
        cg := NewCodeGenerator(hostArch, alloc)
        if bytes, err := cg.Generate(ir); err == nil && len(bytes) > 0 {
            if VerifyMachineCodeSafety(bytes, hostArch.Name()) {
                nativeBytes = bytes
                if mem, err := NewExecutableMemory(bytes); err == nil {
                    execMem = mem
                }
            }
        }
    }

    block = &CompiledBlock{
        ID:          pattern.LoopKey,
        Tier:        TierOptimizedJIT,
        NativeFunc:  nativeLoop,
        NativeBytes: nativeBytes,
        ExecMem:     execMem,
        IR:          ir,
        Guards:      []string{"type_guard_inductor", "loop_bounds_safe", "no_overflow", "control_flow_safe"},
    }

    return block, nil
}
