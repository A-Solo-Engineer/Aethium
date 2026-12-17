package vm

import (
    "bytes"
    "context"
    "encoding/binary"
    "fmt"
    "io"
    "math"
    "os"
    "reflect"
    "strings"
    "sync"
    "sync/atomic"

    "aethium/pkg/bytecode"
    "aethium/pkg/sandbox"
)

const (
    StackSize = 65536
    MaxFrames = 16384
)

type ExceptHandler struct {
    frameIndex int
    sp         int
    handlerIP  int
}

type WithBlock struct {
    exitFn Value
    sp     int
}

// globalICEntry caches one resolved global read for a bytecode site.
type globalICEntry struct {
    nameIdx int32
    gen     uint64
    val     Value
}

const globalICSize = 512

// DebugAction tells the VM what to do after a debug hook fires.
type DebugAction int

const (
    // DebugContinue resumes normal execution.
    DebugContinue DebugAction = iota
    // DebugStop aborts execution with a DebuggerStop error.
    DebugStop
)

// DebugHook is invoked before each instruction when installed. It is used by
// the debugger to implement breakpoints, stepping and inspection.
type DebugHook interface {
    BeforeInstruction(vm *VM, fn *bytecode.CompiledFunction, ip int) (DebugAction, error)
}

type VM struct {
    constants []Value
    names     []string
    globals   map[string]Value
    globalsMu *sync.RWMutex
    // globalsShared is non-zero once the program can touch globals from more than
    // one goroutine. While it is zero the interpreter skips the globals mutex
    // entirely, which removes two atomic RMWs from every global read/write.
    globalsShared int32
    // globalIC is a small direct-mapped inline cache for OpGetGlobal. Entries are
    // invalidated wholesale by bumping globalGen on any global write.
    globalIC  []globalICEntry
    globalGen uint64
    builtins  []*BuiltinFunction

    importLoader func(name string) (Value, error)

    stack      [StackSize]Value
    sp         int
    frames     [MaxFrames]Frame
    frameIndex int

    exceptStack []ExceptHandler
    withStack   []WithBlock
    lastPopped  Value

    isPaused bool
    yieldVal Value

    goroutineWg     *sync.WaitGroup
    goroutineMu     *sync.Mutex
    goroutineErrors *[]error

    stdout   io.Writer
    stderr   io.Writer
    ctx      context.Context
    filename string

    MaxRecursion     int
    MaxInstructions  uint64
    MaxGoroutines    int
    instructionTotal uint64
    activeGoroutines *int32

    jitEngine       JITHook
    jitRejected     map[*bytecode.CompiledFunction]bool
    jitLoopRejected map[string]bool
    // debugHook, when non-nil, is called before every instruction.
    debugHook DebugHook
    jitCompiled     map[*bytecode.CompiledFunction]*JITBlock
    fileAccessHook  func(path string, write bool) error
    sandbox         *sandbox.Sandbox
}

// JITBlock defines a compiled JIT execution block.
type JITBlock struct {
    NativeFunc func(vmState *VM, locals []Value) (Value, bool, error)
}

// JITHook defines the interface for JIT execution telemetry and optimization.
type JITHook interface {
    IsEnabled() bool
    RecordCall(fnName string) bool
    RecordLoop(loopKey string) bool
    CompileFunction(fnName string, fn *bytecode.CompiledFunction) *JITBlock
    CompileHotLoop(loopKey string, fn *bytecode.CompiledFunction, startIP int) *JITBlock
    TryExecute(key string, vmState *VM, locals []Value) (Value, bool, error)
    Reject(key string)
}

func (vm *VM) SetJIT(j JITHook) {
    vm.jitEngine = j
}

func (vm *VM) GetJIT() JITHook {
    return vm.jitEngine
}

func New(bc *Bytecode) *VM {
    return NewWithGlobals(bc, make(map[string]Value))
}

func NewForFunction(fn *ClosureObject) *VM {
    bc := &Bytecode{
        Instructions: bytecode.Instructions{},
        Constants:    nil,
        Names:        nil,
    }
    return New(bc)
}

func NewWithGlobals(bc *Bytecode, globals map[string]Value) *VM {
    convConsts := convertConstants(bc.Constants)
    mainFn := &bytecode.CompiledFunction{
        Instructions: bc.Instructions,
        NumLocals:    0,
        Name:         "<module>",
        Constants:    bc.Constants,
        Names:        bc.Names,
        LineTable:    bc.LineTable,
    }
    mainClosure := &ClosureObject{
        Fn:        mainFn,
        Constants: convConsts,
        Names:     bc.Names,
    }
    mainFrame := Frame{
        cl:          mainClosure,
        ip:          0,
        basePointer: 0,
        returnSlot:  0,
    }

    var gErrors []error
    var activeG int32
    machine := &VM{
        constants:        convConsts,
        names:            bc.Names,
        globals:          globals,
        globalsMu:        &sync.RWMutex{},
        globalIC:         make([]globalICEntry, globalICSize),
        globalGen:        1,
        goroutineWg:      &sync.WaitGroup{},
        goroutineMu:      &sync.Mutex{},
        goroutineErrors:  &gErrors,
        activeGoroutines: &activeG,
        stdout:           os.Stdout,
        stderr:           os.Stderr,
        ctx:              context.Background(),
        filename:         "<module>",
        jitRejected:      make(map[*bytecode.CompiledFunction]bool),
        jitLoopRejected:  make(map[string]bool),
        jitCompiled:      make(map[*bytecode.CompiledFunction]*JITBlock),
    }
    machine.frames[0] = mainFrame
    machine.frameIndex = 1
    machine.builtins = GetBuiltins(machine)
    return machine
}

type Bytecode struct {
    Instructions bytecode.Instructions
    Constants    []interface{}
    Names        []string
    // LineTable maps a top-level instruction offset to its source line.
    LineTable map[int]int
}

func convertConstants(constants []interface{}) []Value {
    out := make([]Value, len(constants))
    for i, c := range constants {
        switch val := c.(type) {
        case int64:
            out[i] = IntValue(val)
        case int:
            out[i] = IntValue(int64(val))
        case float64:
            out[i] = FloatValue(val)
        case bool:
            out[i] = BoolValue(val)
        case string:
            out[i] = StringValue(val)
        case complex128:
            out[i] = ComplexValue{Real: real(val), Imag: imag(val)}
        case ComplexValue:
            out[i] = val
        case []byte:
            out[i] = BytesValue(val)
        case BytesValue:
            out[i] = val
        case *bytecode.CompiledFunction:
            out[i] = &FunctionObject{CompiledFunction: val}
        default:
            if v, ok := c.(Value); ok {
                out[i] = v
            } else {
                out[i] = None
            }
        }
    }
    return out
}

func (vm *VM) SetStdout(w io.Writer) { vm.stdout = w }
func (vm *VM) SetStderr(w io.Writer) { vm.stderr = w }
func (vm *VM) SetContext(ctx context.Context) {
    vm.ctx = ctx
    if vm.sandbox == nil && ctx != nil {
        if sb := sandbox.FromContext(ctx); sb != nil {
            vm.sandbox = sb
        }
    }
}
func (vm *VM) SetSandbox(sb *sandbox.Sandbox)                           { vm.sandbox = sb }
func (vm *VM) Sandbox() *sandbox.Sandbox                                { return vm.sandbox }
func (vm *VM) SetFilename(f string) {
    vm.filename = f
    // Keep the module frame's function in sync so debuggers and tracebacks can
    // report the real file name.
    if vm.frameIndex > 0 && vm.frameIndex <= len(vm.frames) {
        if cl := vm.frames[vm.frameIndex-1].cl; cl != nil && cl.Fn != nil && cl.Fn.Filename == "" {
            cl.Fn.Filename = f
        }
    }
}
func (vm *VM) Filename() string                                         { return vm.filename }
func (vm *VM) SetGlobalsMu(mu *sync.RWMutex) {
    vm.globalsMu = mu
    if mu != nil {
        atomic.StoreInt32(&vm.globalsShared, 1)
    }
}

// globalsLocked reports whether global reads/writes must take the globals mutex.
// Single-goroutine programs never lock, which keeps the interpreter's hot path free
// of atomic read-modify-write operations.
func (vm *VM) globalsLocked() bool {
    return vm.globalsMu != nil && atomic.LoadInt32(&vm.globalsShared) != 0
}
func (vm *VM) SetFileAccessHook(fn func(path string, write bool) error) { vm.fileAccessHook = fn }
func (vm *VM) SetImportLoader(fn func(name string) (Value, error))      { vm.importLoader = fn }

func (vm *VM) Globals() map[string]Value {
    if vm.globalsLocked() {
        vm.globalsMu.RLock()
        defer vm.globalsMu.RUnlock()
    }
    res := make(map[string]Value, len(vm.globals))
    for k, v := range vm.globals {
        res[k] = v
    }
    return res
}

func (vm *VM) GetGlobal(name string) (Value, bool) {
    if vm.globalsLocked() {
        vm.globalsMu.RLock()
        defer vm.globalsMu.RUnlock()
    }
    val, ok := vm.globals[name]
    return val, ok
}

// Names exposes the VM's global name table so the JIT can resolve global slots
// by bytecode index for module-level code.
func (vm *VM) Names() []string {
    if vm == nil {
        return nil
    }
    return vm.names
}

func (vm *VM) SetGlobal(name string, val Value) {
    if vm.globalsLocked() {
        vm.globalsMu.Lock()
        defer vm.globalsMu.Unlock()
    }
    vm.globals[name] = val
    if !vm.globalsLocked() {
        vm.globalGen++
    }
}

func (vm *VM) ImportModule(name string) (Value, error) {
    if vm.importLoader != nil {
        return vm.importLoader(name)
    }
    if vm.globalsLocked() {
        vm.globalsMu.RLock()
    }
    val, ok := vm.globals[name]
    if vm.globalsLocked() {
        vm.globalsMu.RUnlock()
    }
    if ok {
        return val, nil
    }
    return nil, vm.runtimeError("ImportError", "No module named '%s'", name)
}

func (vm *VM) recordGoroutineError(err error) {
    if err == nil {
        return
    }
    if vm.goroutineMu != nil && vm.goroutineErrors != nil {
        vm.goroutineMu.Lock()
        *vm.goroutineErrors = append(*vm.goroutineErrors, err)
        vm.goroutineMu.Unlock()
    }
}

func (vm *VM) WaitGoroutines() {
    if vm.goroutineWg != nil {
        vm.goroutineWg.Wait()
    }
}

func (vm *VM) DrainGoroutineErrors() []error {
    if vm.goroutineMu == nil || vm.goroutineErrors == nil {
        return nil
    }
    vm.goroutineMu.Lock()
    defer vm.goroutineMu.Unlock()
    if len(*vm.goroutineErrors) == 0 {
        return nil
    }
    errs := make([]error, len(*vm.goroutineErrors))
    copy(errs, *vm.goroutineErrors)
    *vm.goroutineErrors = (*vm.goroutineErrors)[:0]
    return errs
}

func (vm *VM) WaitAndDrainGoroutineErrors() []error {
    vm.WaitGoroutines()
    return vm.DrainGoroutineErrors()
}

func (vm *VM) LastPoppedStackElem() Value {
    return vm.lastPopped
}

func (vm *VM) currentFrame() *Frame {
    return &vm.frames[vm.frameIndex-1]
}

func (vm *VM) pushFrame(f Frame) error {
    maxRec := MaxFrames
    if vm.MaxRecursion > 0 && vm.MaxRecursion < MaxFrames {
        maxRec = vm.MaxRecursion
    }
    if vm.frameIndex >= maxRec {
        return vm.runtimeError("RecursionError", "maximum recursion depth exceeded (%d)", maxRec)
    }
    vm.frames[vm.frameIndex] = f
    vm.frameIndex++
    return nil
}

func (vm *VM) popFrame() Frame {
    vm.frameIndex--
    return vm.frames[vm.frameIndex]
}

func (vm *VM) push(v Value) {
    if vm.sp >= StackSize {
        panic("RuntimeError: stack overflow")
    }
    vm.stack[vm.sp] = v
    vm.sp++
}

func (vm *VM) pop() Value {
    if vm.sp <= 0 {
        return None
    }
    vm.sp--
    vm.lastPopped = vm.stack[vm.sp]
    return vm.stack[vm.sp]
}

func (vm *VM) peek() Value {
    if vm.sp <= 0 {
        return None
    }
    return vm.stack[vm.sp-1]
}

func (vm *VM) runtimeError(typStr, format string, args ...interface{}) *ExceptionObject {
    msg := fmt.Sprintf(format, args...)
    exc := NewException(typStr, msg)
    for i := vm.frameIndex - 1; i >= 0; i-- {
        f := &vm.frames[i]
        fn := f.cl.Fn
        fname := fn.Filename
        if fname == "" {
            fname = vm.filename
        }
        exc.Traceback = append(exc.Traceback, StackFrame{
            Filename: fname,
            FuncName: fn.Name,
            Line:     fn.FirstLine,
        })
    }
    return exc
}

func (vm *VM) handleException(exc *ExceptionObject) error {
    if len(vm.exceptStack) > 0 {
        handler := vm.exceptStack[len(vm.exceptStack)-1]
        vm.exceptStack = vm.exceptStack[:len(vm.exceptStack)-1]
        vm.frameIndex = handler.frameIndex
        vm.sp = handler.sp
        vm.currentFrame().ip = handler.handlerIP
        vm.push(exc)
        return nil
    }
    return exc
}

// isFalsy reports whether v is falsy. It uses a concrete type switch so the
// interpreter's conditional jumps avoid interface equality comparisons.
func isFalsy(v Value) bool {
    switch x := v.(type) {
    case IntValue:
        return x == 0
    case BoolValue:
        return !bool(x)
    case NoneVal:
        return true
    case FloatValue:
        return x == 0
    case StringValue:
        return len(x) == 0
    case nil:
        return true
    }
    return !v.Truthy()
}

// fastLoopKey generates a loop identifier string without fmt.Sprintf reflection overhead.
func fastLoopKey(name string, pos int) string {
    var buf [32]byte
    i := len(buf)
    p := pos
    if p == 0 {
        i--
        buf[i] = '0'
    } else {
        for p > 0 {
            i--
            buf[i] = byte('0' + p%10)
            p /= 10
        }
    }
    return name + "_loop_" + string(buf[i:])
}

func (vm *VM) accountedMemory() uint64 {
    visited := make(map[string]bool)
    var total uint64
    var add func(Value)
    add = func(value Value) {
        if value == nil {
            return
        }
        switch v := value.(type) {
        case StringValue:
            total += uint64(len(v)) + 16
        case BytesValue:
            total += uint64(cap(v)) + 24
        case IntValue, FloatValue, BoolValue, ComplexValue, NoneVal:
            total += 16
        default:
            rv := reflect.ValueOf(value)
            if rv.Kind() == reflect.Ptr {
                key := fmt.Sprintf("%T:%x", value, rv.Pointer())
                if visited[key] {
                    return
                }
                visited[key] = true
            }
            switch v := value.(type) {
            case *ListObject:
                total += 64 + uint64(cap(v.Elements))*16
                for _, element := range v.Elements {
                    add(element)
                }
            case *TupleObject:
                total += 64 + uint64(cap(v.Elements))*16
                for _, element := range v.Elements {
                    add(element)
                }
            case *DictObject:
                total += 64 + uint64(len(v.Pairs))*48
                for _, pair := range v.Pairs {
                    add(pair.Key)
                    add(pair.Value)
                }
            case *SetObject:
                total += 64 + uint64(len(v.Elements))*48
                for _, element := range v.Elements {
                    add(element)
                }
            case *FrozensetObject:
                total += 64 + uint64(len(v.Elements))*48
                for _, element := range v.Elements {
                    add(element)
                }
            case *ByteArrayObject:
                total += 64 + uint64(cap(v.Bytes))
            case *MemoryViewObject:
                total += 64
                add(v.Obj)
            default:
                total += 64
            }
        }
    }

    for i := 0; i < vm.sp; i++ {
        add(vm.stack[i])
    }
    if vm.globals != nil {
        if vm.globalsMu != nil {
            vm.globalsMu.RLock()
        }
        for _, value := range vm.globals {
            add(value)
        }
        if vm.globalsMu != nil {
            vm.globalsMu.RUnlock()
        }
    }
    return total
}

func (vm *VM) Run() (retErr error) {
    defer func() {
        if r := recover(); r != nil {
            retErr = vm.runtimeError("RuntimeError", "%v", r)
        }
    }()

    var insCount uint32
    maxMemoryBytes := int64(0)
    if vm.sandbox != nil {
        maxMemoryBytes = vm.sandbox.MaxMemoryBytes()
    }
    var frame *Frame
    var ins bytecode.Instructions
    lastFrameIndex := -1
    // Hoisted out of the loop: the hook is installed before Run and never
    // changes mid-execution, so keeping it in a local removes a field load
    // from the hottest path.
    hook := vm.debugHook
    for {
        insCount++

        if vm.MaxInstructions > 0 {
            vm.instructionTotal++
            if vm.instructionTotal > vm.MaxInstructions {
                return vm.runtimeError("ResourceLimitError", "maximum instruction limit exceeded (%d)", vm.MaxInstructions)
            }
        }

        if insCount&8191 == 0 && vm.ctx != nil && vm.ctx.Err() != nil {
            return vm.runtimeError("RuntimeError", "execution cancelled: %v", vm.ctx.Err())
        }
        if insCount&8191 == 0 && maxMemoryBytes > 0 && vm.accountedMemory() > uint64(maxMemoryBytes) {
            return vm.runtimeError("ResourceLimitError", "maximum memory limit exceeded (%d bytes)", maxMemoryBytes)
        }

        if vm.frameIndex != lastFrameIndex {
            frame = &vm.frames[vm.frameIndex-1]
            ins = frame.cl.Fn.Instructions
            lastFrameIndex = vm.frameIndex
        }
        ip := frame.ip

        if ip >= len(ins) {
            if vm.frameIndex == 1 {
                return nil
            }
            f := vm.popFrame()
            if vm.frameIndex == 0 {
                return nil
            }
            vm.sp = f.returnSlot
            vm.stack[vm.sp] = None
            vm.sp++
            continue
        }

        if hook != nil {
            action, herr := hook.BeforeInstruction(vm, frame.cl.Fn, ip)
            if herr != nil {
                return herr
            }
            if action == DebugStop {
                return vm.runtimeError("DebuggerStop", "execution stopped by debugger")
            }
        }

        op := bytecode.Opcode(ins[ip])
        frame.ip++

        switch op {
        case bytecode.OpHalt:
            return nil

        case bytecode.OpConstant:
            constIndex := int(ins[ip+1])<<8 | int(ins[ip+2])
            frame.ip += 2
            consts := vm.constants
            if frame.cl != nil && len(frame.cl.Constants) > 0 {
                consts = frame.cl.Constants
            }
            if constIndex >= len(consts) {
                return vm.runtimeError("RuntimeError", "constant index %d out of range", constIndex)
            }
            vm.stack[vm.sp] = consts[constIndex]
            vm.sp++

        case bytecode.OpPop:
            vm.sp--
            vm.lastPopped = vm.stack[vm.sp]

        case bytecode.OpDup:
            vm.stack[vm.sp] = vm.stack[vm.sp-1]
            vm.sp++

        case bytecode.OpRot2:
            a, b := vm.pop(), vm.pop()
            vm.push(a)
            vm.push(b)

        case bytecode.OpRot3:
            a, b, c := vm.pop(), vm.pop(), vm.pop()
            vm.push(a)
            vm.push(c)
            vm.push(b)

        case bytecode.OpTrue:
            vm.push(BoolValue(true))

        case bytecode.OpFalse:
            vm.push(BoolValue(false))

        case bytecode.OpNone:
            vm.push(None)

        case bytecode.OpAdd:
            r := vm.stack[vm.sp-1]
            l := vm.stack[vm.sp-2]
            if li, okL := l.(IntValue); okL {
                if ri, okR := r.(IntValue); okR {
                    if frame.ip+3 <= len(ins) && bytecode.Opcode(ins[frame.ip]) == bytecode.OpSetLocal {
                        loc := frame.basePointer + (int(ins[frame.ip+1])<<8 | int(ins[frame.ip+2]))
                        frame.ip += 3
                        vm.sp -= 2
                        vm.stack[loc] = MakeInt(int64(li + ri))
                        continue
                    }
                    vm.sp--
                    vm.stack[vm.sp-1] = MakeInt(int64(li + ri))
                    continue
                }
            }
            if lf, okL := l.(FloatValue); okL {
                if rf, okR := r.(FloatValue); okR {
                    vm.sp--
                    vm.stack[vm.sp-1] = FloatValue(float64(lf) + float64(rf))
                    continue
                }
            }
            vm.sp -= 2
            vm.lastPopped = r
            res, err := vm.evalAdd(l, r)
            if err != nil {
                if e := vm.handleException(WrapError(err)); e != nil {
                    return e
                }
                continue
            }
            vm.stack[vm.sp] = res
            vm.sp++

        case bytecode.OpSub:
            r := vm.stack[vm.sp-1]
            l := vm.stack[vm.sp-2]
            if li, okL := l.(IntValue); okL {
                if ri, okR := r.(IntValue); okR {
                    if frame.ip+3 <= len(ins) && bytecode.Opcode(ins[frame.ip]) == bytecode.OpSetLocal {
                        loc := frame.basePointer + (int(ins[frame.ip+1])<<8 | int(ins[frame.ip+2]))
                        frame.ip += 3
                        vm.sp -= 2
                        vm.stack[loc] = MakeInt(int64(li - ri))
                        continue
                    }
                    vm.sp--
                    vm.stack[vm.sp-1] = MakeInt(int64(li - ri))
                    continue
                }
            }
            if lf, okL := l.(FloatValue); okL {
                if rf, okR := r.(FloatValue); okR {
                    vm.sp--
                    vm.stack[vm.sp-1] = FloatValue(float64(lf) - float64(rf))
                    continue
                }
            }
            vm.sp -= 2
            vm.lastPopped = r
            res, err := vm.evalSub(l, r)
            if err != nil {
                if e := vm.handleException(WrapError(err)); e != nil {
                    return e
                }
                continue
            }
            vm.stack[vm.sp] = res
            vm.sp++

        case bytecode.OpMul:
            r := vm.stack[vm.sp-1]
            l := vm.stack[vm.sp-2]
            if li, okL := l.(IntValue); okL {
                if ri, okR := r.(IntValue); okR {
                    prod := li * ri
                    if frame.ip+9 <= len(ins) &&
                        bytecode.Opcode(ins[frame.ip]) == bytecode.OpGetLocal &&
                        bytecode.Opcode(ins[frame.ip+3]) == bytecode.OpLessEqual &&
                        bytecode.Opcode(ins[frame.ip+4]) == bytecode.OpJumpIfFalse {
                        loc := frame.basePointer + (int(ins[frame.ip+1])<<8 | int(ins[frame.ip+2]))
                        if nVal, okN := vm.stack[loc].(IntValue); okN {
                            jumpOffset := int(ins[frame.ip+5])<<24 | int(ins[frame.ip+6])<<16 | int(ins[frame.ip+7])<<8 | int(ins[frame.ip+8])
                            vm.sp -= 2
                            if !(prod <= nVal) {
                                frame.ip = jumpOffset
                            } else {
                                frame.ip += 9
                            }
                            continue
                        }
                    }
                    vm.sp--
                    vm.stack[vm.sp-1] = MakeInt(int64(prod))
                    continue
                }
            }
            if lf, okL := l.(FloatValue); okL {
                if rf, okR := r.(FloatValue); okR {
                    vm.sp--
                    vm.stack[vm.sp-1] = FloatValue(float64(lf) * float64(rf))
                    continue
                }
            }
            vm.sp -= 2
            vm.lastPopped = r
            res, err := vm.evalMul(l, r)
            if err != nil {
                if e := vm.handleException(WrapError(err)); e != nil {
                    return e
                }
                continue
            }
            vm.stack[vm.sp] = res
            vm.sp++

        case bytecode.OpDiv:
            r := vm.stack[vm.sp-1]
            l := vm.stack[vm.sp-2]
            if lf, okL := l.(FloatValue); okL {
                if rf, okR := r.(FloatValue); okR {
                    if rf == 0 {
                        exc := vm.runtimeError("ZeroDivisionError", "float division by zero")
                        if e := vm.handleException(exc); e != nil {
                            return e
                        }
                        continue
                    }
                    vm.sp--
                    vm.stack[vm.sp-1] = FloatValue(float64(lf) / float64(rf))
                    continue
                }
            }
            if li, okL := l.(IntValue); okL {
                if ri, okR := r.(IntValue); okR {
                    if ri == 0 {
                        exc := vm.runtimeError("ZeroDivisionError", "division by zero")
                        if e := vm.handleException(exc); e != nil {
                            return e
                        }
                        continue
                    }
                    vm.sp--
                    vm.stack[vm.sp-1] = FloatValue(float64(li) / float64(ri))
                    continue
                }
            }
            vm.sp -= 2
            vm.lastPopped = r
            res, err := vm.evalDiv(l, r)
            if err != nil {
                if e := vm.handleException(WrapError(err)); e != nil {
                    return e
                }
                continue
            }
            vm.stack[vm.sp] = res
            vm.sp++

        case bytecode.OpFloorDiv:
            r := vm.stack[vm.sp-1]
            l := vm.stack[vm.sp-2]
            if li, okL := l.(IntValue); okL {
                if ri, okR := r.(IntValue); okR {
                    if ri == 0 {
                        exc := vm.runtimeError("ZeroDivisionError", "integer division by zero")
                        if e := vm.handleException(exc); e != nil {
                            return e
                        }
                        continue
                    }
                    div := li / ri
                    rem := li % ri
                    if (li^ri) < 0 && rem != 0 {
                        div--
                    }
                    vm.sp--
                    vm.stack[vm.sp-1] = MakeInt(int64(div))
                    continue
                }
            }
            if lf, okL := l.(FloatValue); okL {
                if rf, okR := r.(FloatValue); okR {
                    if rf == 0 {
                        exc := vm.runtimeError("ZeroDivisionError", "float floor division by zero")
                        if e := vm.handleException(exc); e != nil {
                            return e
                        }
                        continue
                    }
                    vm.sp--
                    vm.stack[vm.sp-1] = FloatValue(math.Floor(float64(lf) / float64(rf)))
                    continue
                }
            }
            vm.sp -= 2
            vm.lastPopped = r
            res, err := vm.evalFloorDiv(l, r)
            if err != nil {
                if e := vm.handleException(WrapError(err)); e != nil {
                    return e
                }
                continue
            }
            vm.stack[vm.sp] = res
            vm.sp++

        case bytecode.OpMod:
            r := vm.stack[vm.sp-1]
            l := vm.stack[vm.sp-2]
            if li, okL := l.(IntValue); okL {
                if ri, okR := r.(IntValue); okR {
                    if ri == 0 {
                        exc := vm.runtimeError("ZeroDivisionError", "integer division or modulo by zero")
                        if e := vm.handleException(exc); e != nil {
                            return e
                        }
                        continue
                    }
                    rem := li % ri
                    if (li^ri) < 0 && rem != 0 {
                        rem += ri
                    }
                    if frame.ip+9 <= len(ins) &&
                        bytecode.Opcode(ins[frame.ip]) == bytecode.OpConstant &&
                        bytecode.Opcode(ins[frame.ip+3]) == bytecode.OpEqual &&
                        bytecode.Opcode(ins[frame.ip+4]) == bytecode.OpJumpIfFalse {
                        cIdx := int(ins[frame.ip+1])<<8 | int(ins[frame.ip+2])
                        consts := vm.constants
                        if frame.cl != nil && len(frame.cl.Constants) > 0 {
                            consts = frame.cl.Constants
                        }
                        if cIdx < len(consts) {
                            if ci, okC := consts[cIdx].(IntValue); okC && ci == 0 {
                                jumpOffset := int(ins[frame.ip+5])<<24 | int(ins[frame.ip+6])<<16 | int(ins[frame.ip+7])<<8 | int(ins[frame.ip+8])
                                vm.sp -= 2
                                if rem != 0 {
                                    frame.ip = jumpOffset
                                } else {
                                    frame.ip += 9
                                }
                                continue
                            }
                        }
                    }
                    vm.sp--
                    vm.stack[vm.sp-1] = MakeInt(int64(rem))
                    continue
                }
            }
            vm.sp -= 2
            vm.lastPopped = r
            res, err := vm.evalMod(l, r)
            if err != nil {
                if e := vm.handleException(WrapError(err)); e != nil {
                    return e
                }
                continue
            }
            vm.stack[vm.sp] = res
            vm.sp++

        case bytecode.OpPow:
            r, l := vm.pop(), vm.pop()
            vm.push(vm.evalPow(l, r))

        case bytecode.OpBitAnd:
            r, l := vm.pop(), vm.pop()
            li, okL := ToInt(l)
            ri, okR := ToInt(r)
            if !okL || !okR {
                exc := vm.runtimeError("TypeError", "unsupported operand types for &")
                if e := vm.handleException(exc); e != nil {
                    return e
                }
                continue
            }
            vm.push(IntValue(li & ri))

        case bytecode.OpBitOr:
            r, l := vm.pop(), vm.pop()
            li, okL := ToInt(l)
            ri, okR := ToInt(r)
            if !okL || !okR {
                exc := vm.runtimeError("TypeError", "unsupported operand types for |: '%s' and '%s'", l.Type(), r.Type())
                if e := vm.handleException(exc); e != nil {
                    return e
                }
                continue
            }
            vm.push(IntValue(li | ri))

        case bytecode.OpBitXor:
            r, l := vm.pop(), vm.pop()
            li, okL := ToInt(l)
            ri, okR := ToInt(r)
            if !okL || !okR {
                exc := vm.runtimeError("TypeError", "unsupported operand types for ^: '%s' and '%s'", l.Type(), r.Type())
                if e := vm.handleException(exc); e != nil {
                    return e
                }
                continue
            }
            vm.push(IntValue(li ^ ri))

        case bytecode.OpBitNot:
            v := vm.pop()
            vi, ok := ToInt(v)
            if !ok {
                exc := vm.runtimeError("TypeError", "bad operand type for unary ~: '%s'", v.Type())
                if e := vm.handleException(exc); e != nil {
                    return e
                }
                continue
            }
            vm.push(IntValue(^vi))

        case bytecode.OpLShift:
            r, l := vm.pop(), vm.pop()
            li, okL := ToInt(l)
            ri, okR := ToInt(r)
            if !okL || !okR {
                exc := vm.runtimeError("TypeError", "unsupported operand types for <<: '%s' and '%s'", l.Type(), r.Type())
                if e := vm.handleException(exc); e != nil {
                    return e
                }
                continue
            }
            if ri < 0 {
                exc := vm.runtimeError("ValueError", "negative shift count")
                if e := vm.handleException(exc); e != nil {
                    return e
                }
                continue
            }
            vm.push(IntValue(li << uint(ri)))

        case bytecode.OpRShift:
            r, l := vm.pop(), vm.pop()
            li, okL := ToInt(l)
            ri, okR := ToInt(r)
            if !okL || !okR {
                exc := vm.runtimeError("TypeError", "unsupported operand types for >>: '%s' and '%s'", l.Type(), r.Type())
                if e := vm.handleException(exc); e != nil {
                    return e
                }
                continue
            }
            if ri < 0 {
                exc := vm.runtimeError("ValueError", "negative shift count")
                if e := vm.handleException(exc); e != nil {
                    return e
                }
                continue
            }
            vm.push(IntValue(li >> uint(ri)))

        case bytecode.OpMinus:
            v := vm.pop()
            switch val := v.(type) {
            case IntValue:
                vm.push(-val)
            case FloatValue:
                vm.push(-val)
            default:
                exc := vm.runtimeError("TypeError", "bad operand type for unary -: '%s'", v.Type())
                if e := vm.handleException(exc); e != nil {
                    return e
                }
            }

        case bytecode.OpPlus:

        case bytecode.OpNot:
            v := vm.pop()
            vm.push(BoolValue(!v.Truthy()))

        case bytecode.OpEqual:
            r := vm.stack[vm.sp-1]
            l := vm.stack[vm.sp-2]
            var res bool
            if li, okL := l.(IntValue); okL {
                if ri, okR := r.(IntValue); okR {
                    res = (li == ri)
                    goto checkJumpEqual
                }
            }
            if lf, okL := l.(FloatValue); okL {
                if rf, okR := r.(FloatValue); okR {
                    res = (lf == rf)
                    goto checkJumpEqual
                }
            }
            if lb, okL := l.(BoolValue); okL {
                if rb, okR := r.(BoolValue); okR {
                    res = (lb == rb)
                    goto checkJumpEqual
                }
            }
            res = l.Equals(r)

        checkJumpEqual:
            if frame.ip+5 <= len(ins) && bytecode.Opcode(ins[frame.ip]) == bytecode.OpJumpIfFalse {
                jumpOffset := int(ins[frame.ip+1])<<24 | int(ins[frame.ip+2])<<16 | int(ins[frame.ip+3])<<8 | int(ins[frame.ip+4])
                frame.ip += 5
                vm.sp -= 2
                if !res {
                    frame.ip = jumpOffset
                }
                continue
            }
            vm.sp--
            vm.stack[vm.sp-1] = BoolValue(res)

        case bytecode.OpNotEqual:
            r := vm.stack[vm.sp-1]
            l := vm.stack[vm.sp-2]
            if li, okL := l.(IntValue); okL {
                if ri, okR := r.(IntValue); okR {
                    vm.sp--
                    vm.stack[vm.sp-1] = BoolValue(li != ri)
                    continue
                }
            }
            if lf, okL := l.(FloatValue); okL {
                if rf, okR := r.(FloatValue); okR {
                    vm.sp--
                    vm.stack[vm.sp-1] = BoolValue(lf != rf)
                    continue
                }
            }
            vm.sp--
            vm.stack[vm.sp-1] = BoolValue(!l.Equals(r))

        case bytecode.OpLessThan:
            r := vm.stack[vm.sp-1]
            l := vm.stack[vm.sp-2]
            if li, okL := l.(IntValue); okL {
                if ri, okR := r.(IntValue); okR {
                    vm.sp--
                    vm.stack[vm.sp-1] = BoolValue(li < ri)
                    continue
                }
            }
            if lf, okL := l.(FloatValue); okL {
                if rf, okR := r.(FloatValue); okR {
                    vm.sp--
                    vm.stack[vm.sp-1] = BoolValue(lf < rf)
                    continue
                }
            }
            vm.sp--
            vm.stack[vm.sp-1] = BoolValue(LessThan(l, r))

        case bytecode.OpGreaterThan:
            r := vm.stack[vm.sp-1]
            l := vm.stack[vm.sp-2]
            if li, okL := l.(IntValue); okL {
                if ri, okR := r.(IntValue); okR {
                    vm.sp--
                    vm.stack[vm.sp-1] = BoolValue(li > ri)
                    continue
                }
            }
            if lf, okL := l.(FloatValue); okL {
                if rf, okR := r.(FloatValue); okR {
                    vm.sp--
                    vm.stack[vm.sp-1] = BoolValue(lf > rf)
                    continue
                }
            }
            vm.sp--
            vm.stack[vm.sp-1] = BoolValue(LessThan(r, l))

        case bytecode.OpLessEqual:
            r := vm.stack[vm.sp-1]
            l := vm.stack[vm.sp-2]
            var res bool
            if li, okL := l.(IntValue); okL {
                if ri, okR := r.(IntValue); okR {
                    res = (li <= ri)
                    goto checkJumpLessEqual
                }
            }
            if lf, okL := l.(FloatValue); okL {
                if rf, okR := r.(FloatValue); okR {
                    res = (lf <= rf)
                    goto checkJumpLessEqual
                }
            }
            res = !LessThan(r, l)

        checkJumpLessEqual:
            if frame.ip+5 <= len(ins) && bytecode.Opcode(ins[frame.ip]) == bytecode.OpJumpIfFalse {
                jumpOffset := int(ins[frame.ip+1])<<24 | int(ins[frame.ip+2])<<16 | int(ins[frame.ip+3])<<8 | int(ins[frame.ip+4])
                frame.ip += 5
                vm.sp -= 2
                if !res {
                    frame.ip = jumpOffset
                }
                continue
            }
            vm.sp--
            vm.stack[vm.sp-1] = BoolValue(res)

        case bytecode.OpGreaterEqual:
            r := vm.stack[vm.sp-1]
            l := vm.stack[vm.sp-2]
            if li, okL := l.(IntValue); okL {
                if ri, okR := r.(IntValue); okR {
                    vm.sp--
                    vm.stack[vm.sp-1] = BoolValue(li >= ri)
                    continue
                }
            }
            vm.sp--
            vm.stack[vm.sp-1] = BoolValue(!LessThan(l, r))

        case bytecode.OpIn:
            container, item := vm.pop(), vm.pop()
            vm.push(BoolValue(vm.evalIn(item, container)))

        case bytecode.OpNotIn:
            container, item := vm.pop(), vm.pop()
            vm.push(BoolValue(!vm.evalIn(item, container)))

        case bytecode.OpIs:
            r, l := vm.pop(), vm.pop()
            vm.push(BoolValue(isIdentical(l, r)))

        case bytecode.OpIsNot:
            r, l := vm.pop(), vm.pop()
            vm.push(BoolValue(!isIdentical(l, r)))

        case bytecode.OpJump:
            pos := int(binary.BigEndian.Uint32(ins[ip+1 : ip+5]))
            if pos < 0 || pos > len(ins) {
                return vm.runtimeError("BytecodeError", "jump target %d out of bounds (len %d)", pos, len(ins))
            }
            loopKey := fastLoopKey(frame.cl.Fn.Name, pos)
            if pos <= ip && vm.jitEngine != nil && vm.jitEngine.IsEnabled() && frame.cl != nil && frame.cl.Fn != nil && !vm.jitLoopRejected[loopKey] {
                if vm.jitEngine.RecordLoop(loopKey) {
                    if block := vm.jitEngine.CompileHotLoop(loopKey, frame.cl.Fn, pos); block != nil && block.NativeFunc != nil {
                        locals := vm.stack[frame.basePointer : frame.basePointer+frame.cl.Fn.NumLocals]
                        if result, ok, err := block.NativeFunc(vm, locals); ok {
                            if err != nil {
                                if e := vm.handleException(WrapError(err)); e != nil {
                                    return e
                                }
                                continue
                            }
                            if result == nil {
                                frame.ip = pos
                                continue
                            }
                            vm.sp = frame.basePointer
                            vm.push(result)
                            if vm.frameIndex > 1 {
                                vm.popFrame()
                                frame = &vm.frames[vm.frameIndex-1]
                                ins = frame.cl.Fn.Instructions
                                continue
                            }
                            return nil
                        } else {
                            vm.jitEngine.Reject(loopKey)
                            vm.jitLoopRejected[loopKey] = true
                        }
                    } else {
                        vm.jitEngine.Reject(loopKey)
                        vm.jitLoopRejected[loopKey] = true
                    }
                }
            }
            frame.ip = pos

        case bytecode.OpJumpIfFalse:
            pos := int(binary.BigEndian.Uint32(ins[ip+1 : ip+5]))
            frame.ip += 4
            if pos < 0 || pos > len(ins) {
                return vm.runtimeError("BytecodeError", "jump target %d out of bounds (len %d)", pos, len(ins))
            }
            vm.sp--
            if isFalsy(vm.stack[vm.sp]) {
                frame.ip = pos
            }

        case bytecode.OpJumpIfTrue:
            pos := int(binary.BigEndian.Uint32(ins[ip+1 : ip+5]))
            frame.ip += 4
            if pos < 0 || pos > len(ins) {
                return vm.runtimeError("BytecodeError", "jump target %d out of bounds (len %d)", pos, len(ins))
            }
            vm.sp--
            if !isFalsy(vm.stack[vm.sp]) {
                frame.ip = pos
            }

        case bytecode.OpJumpIfFalseOrPop:
            pos := int(binary.BigEndian.Uint32(ins[ip+1 : ip+5]))
            frame.ip += 4
            if isFalsy(vm.peek()) {
                frame.ip = pos
            } else {
                vm.pop()
            }

        case bytecode.OpJumpIfTrueOrPop:
            pos := int(binary.BigEndian.Uint32(ins[ip+1 : ip+5]))
            frame.ip += 4
            if !isFalsy(vm.peek()) {
                frame.ip = pos
            } else {
                vm.pop()
            }

        case bytecode.OpGetGlobal:
            nameIdx := int(binary.BigEndian.Uint16(ins[ip+1 : ip+3]))
            frame.ip += 2
            if nameIdx >= len(vm.names) {
                return vm.runtimeError("BytecodeError", "global name index %d out of bounds", nameIdx)
            }
            if !vm.globalsLocked() {
                ic := &vm.globalIC[ip&(globalICSize-1)]
                if ic.gen == vm.globalGen && ic.nameIdx == int32(nameIdx) {
                    vm.push(ic.val)
                    continue
                }
            }
            name := vm.names[nameIdx]
            if vm.globalsLocked() {
                vm.globalsMu.RLock()
            }
            val, ok := vm.globals[name]
            if vm.globalsLocked() {
                vm.globalsMu.RUnlock()
            }
            if !ok {
                if bVal, okB := vm.findBuiltin(name); okB {
                    vm.push(bVal)
                    continue
                }
                exc := vm.runtimeError("NameError", "name '%s' is not defined", name)
                if e := vm.handleException(exc); e != nil {
                    return e
                }
                continue
            }
            if !vm.globalsLocked() {
                ic := &vm.globalIC[ip&(globalICSize-1)]
                ic.nameIdx = int32(nameIdx)
                ic.gen = vm.globalGen
                ic.val = val
            }
            vm.push(val)

        case bytecode.OpSetGlobal:
            nameIdx := int(binary.BigEndian.Uint16(ins[ip+1 : ip+3]))
            frame.ip += 2
            name := vm.names[nameIdx]
            val := vm.pop()
            if vm.globalsLocked() {
                vm.globalsMu.Lock()
            }
            vm.globals[name] = val
            if !vm.globalsLocked() {
                vm.globalGen++
            }
            if vm.globalsLocked() {
                vm.globalsMu.Unlock()
            }

        case bytecode.OpGetLocal:
            localIndex := int(ins[ip+1])<<8 | int(ins[ip+2])
            frame.ip += 2
            loc := frame.basePointer + localIndex
            if loc >= vm.sp || loc >= len(vm.stack) {
                return vm.runtimeError("BytecodeError", "local index %d out of bounds", localIndex)
            }
            if frame.ip+7 <= len(ins) &&
                bytecode.Opcode(ins[frame.ip]) == bytecode.OpConstant &&
                (bytecode.Opcode(ins[frame.ip+3]) == bytecode.OpAdd || bytecode.Opcode(ins[frame.ip+3]) == bytecode.OpSub) &&
                bytecode.Opcode(ins[frame.ip+4]) == bytecode.OpSetLocal &&
                int(ins[frame.ip+5])<<8|int(ins[frame.ip+6]) == localIndex {
                cIdx := int(ins[frame.ip+1])<<8 | int(ins[frame.ip+2])
                consts := vm.constants
                if frame.cl != nil && len(frame.cl.Constants) > 0 {
                    consts = frame.cl.Constants
                }
                if cIdx < len(consts) {
                    if ci, okC := consts[cIdx].(IntValue); okC {
                        loc := frame.basePointer + localIndex
                        if li, okL := vm.stack[loc].(IntValue); okL {
                            if bytecode.Opcode(ins[frame.ip+3]) == bytecode.OpAdd {
                                vm.stack[loc] = MakeInt(int64(li + ci))
                            } else {
                                vm.stack[loc] = MakeInt(int64(li - ci))
                            }
                            frame.ip += 7
                            continue
                        }
                    }
                }
            }
            vm.stack[vm.sp] = vm.stack[frame.basePointer+localIndex]
            vm.sp++

        case bytecode.OpSetLocal:
            localIndex := int(ins[ip+1])<<8 | int(ins[ip+2])
            frame.ip += 2
            vm.sp--
            vm.stack[frame.basePointer+localIndex] = vm.stack[vm.sp]

        case bytecode.OpGetFree:
            freeIndex := int(binary.BigEndian.Uint16(ins[ip+1 : ip+3]))
            frame.ip += 2
            vm.push(frame.cl.Free[freeIndex])

        case bytecode.OpSetFree:
            freeIndex := int(binary.BigEndian.Uint16(ins[ip+1 : ip+3]))
            frame.ip += 2
            frame.cl.Free[freeIndex] = vm.pop()

        case bytecode.OpGetBuiltin:
            builtinIndex := int(binary.BigEndian.Uint16(ins[ip+1 : ip+3]))
            frame.ip += 2
            if builtinIndex >= len(vm.builtins) {
                return vm.runtimeError("RuntimeError", "builtin index %d out of range", builtinIndex)
            }
            vm.push(vm.builtins[builtinIndex])

        case bytecode.OpBuildList:
            numElements := int(binary.BigEndian.Uint16(ins[ip+1 : ip+3]))
            frame.ip += 2
            if numElements > vm.sp {
                numElements = vm.sp
            }
            elements := make([]Value, numElements)
            for i := numElements - 1; i >= 0; i-- {
                if vm.sp > 0 {
                    elements[i] = vm.pop()
                } else {
                    elements[i] = None
                }
            }
            vm.push(NewList(elements...))

        case bytecode.OpBuildTuple:
            numElements := int(binary.BigEndian.Uint16(ins[ip+1 : ip+3]))
            frame.ip += 2
            if numElements > vm.sp {
                numElements = vm.sp
            }
            elements := make([]Value, numElements)
            for i := numElements - 1; i >= 0; i-- {
                if vm.sp > 0 {
                    elements[i] = vm.pop()
                } else {
                    elements[i] = None
                }
            }
            vm.push(NewTuple(elements...))

        case bytecode.OpBuildDict:
            numPairs := int(binary.BigEndian.Uint16(ins[ip+1 : ip+3]))
            frame.ip += 2
            if numPairs*2 > vm.sp {
                numPairs = vm.sp / 2
            }
            dict := NewDict()
            pairs := make([]Value, numPairs*2)
            for i := numPairs*2 - 1; i >= 0; i-- {
                if vm.sp > 0 {
                    pairs[i] = vm.pop()
                } else {
                    pairs[i] = None
                }
            }
            for i := 0; i < numPairs; i++ {
                dict.Set(pairs[i*2], pairs[i*2+1])
            }
            vm.push(dict)

        case bytecode.OpBuildSet:
            numElements := int(binary.BigEndian.Uint16(ins[ip+1 : ip+3]))
            frame.ip += 2
            if numElements > vm.sp {
                numElements = vm.sp
            }
            set := NewSet()
            elems := make([]Value, numElements)
            for i := numElements - 1; i >= 0; i-- {
                if vm.sp > 0 {
                    elems[i] = vm.pop()
                } else {
                    elems[i] = None
                }
            }
            for _, elem := range elems {
                if elem != nil {
                    set.Elements[elem.HashKey()] = elem
                }
            }
            vm.push(set)

        case bytecode.OpBuildString:
            count := int(binary.BigEndian.Uint16(ins[ip+1 : ip+3]))
            frame.ip += 2
            parts := make([]string, count)
            for i := count - 1; i >= 0; i-- {
                parts[i] = vm.pop().Inspect()
            }
            vm.push(StringValue(strings.Join(parts, "")))

        case bytecode.OpGetIndex:
            index, left := vm.pop(), vm.pop()
            val, err := vm.evalIndex(left, index)
            if err != nil {
                if e := vm.handleException(WrapError(err)); e != nil {
                    return e
                }
                continue
            }
            vm.push(val)

        case bytecode.OpSetIndex:
            val, index, left := vm.pop(), vm.pop(), vm.pop()
            if err := vm.evalSetIndex(left, index, val); err != nil {
                if e := vm.handleException(WrapError(err)); e != nil {
                    return e
                }
                continue
            }

        case bytecode.OpGetSlice:
            step, end, start, left := vm.pop(), vm.pop(), vm.pop(), vm.pop()
            val, err := vm.evalSlice(left, start, end, step)
            if err != nil {
                if e := vm.handleException(WrapError(err)); e != nil {
                    return e
                }
                continue
            }
            vm.push(val)

        case bytecode.OpGetAttr:
            nameIdx := int(binary.BigEndian.Uint16(ins[ip+1 : ip+3]))
            frame.ip += 2
            name := vm.names[nameIdx]
            obj := vm.pop()

            if inst, ok := obj.(*InstanceObject); ok {
                if val, okVal := inst.GetAttr(name); okVal {
                    vm.push(val)
                    continue
                }
                if method, okM := inst.Class.LookupMethod(name); okM {
                    vm.push(&BoundMethodObject{Instance: inst, Method: method, Class: inst.Class})
                    continue
                }
            }

            val, err := vm.evalGetAttr(obj, name)
            if err != nil {
                if e := vm.handleException(WrapError(err)); e != nil {
                    return e
                }
                continue
            }
            vm.push(val)

        case bytecode.OpSetAttr:
            nameIdx := int(binary.BigEndian.Uint16(ins[ip+1 : ip+3]))
            frame.ip += 2
            name := vm.names[nameIdx]
            val, obj := vm.pop(), vm.pop()

            if inst, ok := obj.(*InstanceObject); ok {
                if err := inst.SetAttr(name, val); err != nil {
                    if e := vm.handleException(WrapError(err)); e != nil {
                        return e
                    }
                }
                continue
            }

            if err := vm.evalSetAttr(obj, name, val); err != nil {
                if e := vm.handleException(WrapError(err)); e != nil {
                    return e
                }
                continue
            }

        case bytecode.OpCall:
            numArgs := int(ins[ip+1])<<8 | int(ins[ip+2])
            numKwargs := int(ins[ip+3])<<8 | int(ins[ip+4])
            frame.ip += 4
            if numKwargs == 0 {
                calleeIdx := vm.sp - 1 - numArgs
                if fn, ok := vm.stack[calleeIdx].(*ClosureObject); ok {
                    cf := fn.Fn
                    if !cf.IsGenerator && !cf.IsAsync && cf.VarArg == "" && cf.KwArg == "" && numArgs == cf.NumParameters {
                        fnName := cf.Name
                        if vm.jitEngine != nil && vm.jitEngine.IsEnabled() && fnName != "" && !vm.jitRejected[cf] {
                            locals := vm.stack[calleeIdx+1 : calleeIdx+1+numArgs]
                            if block := vm.jitCompiled[cf]; block != nil && block.NativeFunc != nil {
                                if result, ok, err := block.NativeFunc(vm, locals); ok {
                                    vm.sp = calleeIdx
                                    vm.push(result)
                                    if err != nil {
                                        if e := vm.handleException(WrapError(err)); e != nil {
                                            return e
                                        }
                                    }
                                    continue
                                }
                            }
                            if vm.jitEngine.RecordCall(fnName) {
                                if block := vm.jitEngine.CompileFunction(fnName, cf); block != nil && block.NativeFunc != nil {
                                    vm.jitCompiled[cf] = block
                                    if result, ok, err := block.NativeFunc(vm, locals); ok {
                                        vm.sp = calleeIdx
                                        vm.push(result)
                                        if err != nil {
                                            if e := vm.handleException(WrapError(err)); e != nil {
                                                return e
                                            }
                                        }
                                        continue
                                    }
                                } else {
                                    vm.jitRejected[cf] = true
                                }
                            } else {
                                if val, ok, err := vm.jitEngine.TryExecute(fnName, vm, locals); ok {
                                    vm.sp = calleeIdx
                                    vm.push(val)
                                    if err != nil {
                                        if e := vm.handleException(WrapError(err)); e != nil {
                                            return e
                                        }
                                    }
                                    continue
                                }
                            }
                        }
                        for i := 0; i < numArgs; i++ {
                            vm.stack[calleeIdx+i] = vm.stack[calleeIdx+1+i]
                        }
                        for i := numArgs; i < cf.NumLocals; i++ {
                            vm.stack[calleeIdx+i] = None
                        }
                        vm.sp = calleeIdx + cf.NumLocals
                        if vm.frameIndex >= MaxFrames {
                            err := vm.runtimeError("RecursionError", "maximum recursion depth exceeded")
                            if e := vm.handleException(err); e != nil {
                                return e
                            }
                            continue
                        }
                        vm.frames[vm.frameIndex] = Frame{
                            cl:          fn,
                            ip:          0,
                            basePointer: calleeIdx,
                            returnSlot:  calleeIdx,
                        }
                        vm.frameIndex++
                        continue
                    }
                }
            }
            if err := vm.executeCall(numArgs, numKwargs); err != nil {
                if exit, ok := err.(*ExitError); ok {
                    return exit
                }
                if e := vm.handleException(WrapError(err)); e != nil {
                    return e
                }
                continue
            }

        case bytecode.OpCallMethod:
            nameIdx := int(binary.BigEndian.Uint16(ins[ip+1 : ip+3]))
            numArgs := int(binary.BigEndian.Uint16(ins[ip+3 : ip+5]))
            frame.ip += 4
            methodName := vm.names[nameIdx]
            if err := vm.executeMethodCall(methodName, numArgs); err != nil {
                if e := vm.handleException(WrapError(err)); e != nil {
                    return e
                }
                continue
            }

        case bytecode.OpReturnValue:
            returnValue := vm.stack[vm.sp-1]
            vm.sp--
            f := vm.popFrame()
            vm.lastPopped = returnValue
            if vm.frameIndex == 0 {
                return nil
            }
            vm.sp = f.returnSlot
            if f.isInit {
                vm.stack[vm.sp] = f.instance
            } else {
                vm.stack[vm.sp] = returnValue
            }
            vm.sp++

        case bytecode.OpReturnNone:
            f := vm.popFrame()
            vm.lastPopped = None
            if vm.frameIndex == 0 {
                return nil
            }
            vm.sp = f.returnSlot
            if f.isInit {
                vm.stack[vm.sp] = f.instance
            } else {
                vm.stack[vm.sp] = None
            }
            vm.sp++

        case bytecode.OpClosure:
            constIndex := int(binary.BigEndian.Uint16(ins[ip+1 : ip+3]))
            numFree := int(binary.BigEndian.Uint16(ins[ip+3 : ip+5]))
            frame.ip += 4
            free := make([]Value, numFree)
            for i := numFree - 1; i >= 0; i-- {
                free[i] = vm.pop()
            }
            consts := vm.constants
            if frame.cl != nil && len(frame.cl.Constants) > 0 {
                consts = frame.cl.Constants
            }
            if constIndex >= len(consts) {
                return vm.runtimeError("RuntimeError", "constant index %d out of range", constIndex)
            }
            var cf *bytecode.CompiledFunction
            switch fn := consts[constIndex].(type) {
            case *FunctionObject:
                cf = fn.CompiledFunction
            default:
                return vm.runtimeError("RuntimeError", "expected function constant at index %d", constIndex)
            }
            defaults := make([]Value, cf.DefaultCount)
            for i := cf.DefaultCount - 1; i >= 0; i-- {
                defaults[i] = vm.pop()
            }
            var clConsts []Value
            if len(cf.Constants) > 0 {
                clConsts = convertConstants(cf.Constants)
            } else {
                clConsts = consts
            }
            clNames := cf.Names
            if len(clNames) == 0 && frame.cl != nil {
                clNames = frame.cl.Names
            }
            if len(clNames) == 0 {
                clNames = vm.names
            }
            vm.push(&ClosureObject{
                Fn:        cf,
                Free:      free,
                Defaults:  defaults,
                Constants: clConsts,
                Names:     clNames,
            })

        case bytecode.OpMakeKwargs:
            count := int(binary.BigEndian.Uint16(ins[ip+1 : ip+3]))
            frame.ip += 2
            d := NewDict()
            pairs := make([]DictPair, count)
            for i := count - 1; i >= 0; i-- {
                val := vm.pop()
                key := vm.pop()
                pairs[i] = DictPair{Key: key, Value: val}
            }
            for _, p := range pairs {
                if p.Key == None {
                    if dictVal, ok := p.Value.(*DictObject); ok {
                        for _, pair := range dictVal.Pairs {
                            d.Set(pair.Key, pair.Value)
                        }
                    }
                } else {
                    d.Set(p.Key, p.Value)
                }
            }
            vm.push(d)

        case bytecode.OpCallStar:
            hasKwargs := int(binary.BigEndian.Uint16(ins[ip+1 : ip+3]))
            frame.ip += 2
            var kwargsObj *DictObject
            if hasKwargs != 0 {
                kwargsObj, _ = vm.pop().(*DictObject)
            }
            argsListVal := vm.pop()
            var callArgs []Value
            if listObj, ok := argsListVal.(*ListObject); ok {
                callArgs = listObj.Elements
            } else {
                callArgs = ExtractIterable(argsListVal)
            }
            callee := vm.pop()
            vm.push(callee)
            for _, arg := range callArgs {
                vm.push(arg)
            }
            if kwargsObj != nil {
                if err := vm.executeCallWithKw(len(callArgs), len(kwargsObj.Pairs), kwargsObj); err != nil {
                    if exit, ok := err.(*ExitError); ok {
                        return exit
                    }
                    if e := vm.handleException(WrapError(err)); e != nil {
                        return e
                    }
                    continue
                }
            } else {
                if err := vm.executeCall(len(callArgs), 0); err != nil {
                    if exit, ok := err.(*ExitError); ok {
                        return exit
                    }
                    if e := vm.handleException(WrapError(err)); e != nil {
                        return e
                    }
                    continue
                }
            }

        case bytecode.OpCallKw:
            numArgs := int(binary.BigEndian.Uint16(ins[ip+1 : ip+3]))
            numKwargs := int(binary.BigEndian.Uint16(ins[ip+3 : ip+5]))
            frame.ip += 4
            kwargsObj, _ := vm.pop().(*DictObject)
            if err := vm.executeCallWithKw(numArgs, numKwargs, kwargsObj); err != nil {
                if exit, ok := err.(*ExitError); ok {
                    return exit
                }
                if e := vm.handleException(WrapError(err)); e != nil {
                    return e
                }
                continue
            }

        case bytecode.OpMakeClass:
            nameIdx := int(binary.BigEndian.Uint16(ins[ip+1 : ip+3]))
            numBases := int(binary.BigEndian.Uint16(ins[ip+3 : ip+5]))
            numMethods := int(binary.BigEndian.Uint16(ins[ip+5 : ip+7]))
            frame.ip += 6
            className := vm.names[nameIdx]

            methods := make(map[string]Value)
            for i := 0; i < numMethods; i++ {
                methodVal := vm.pop()
                methodNameVal, _ := vm.pop().(StringValue)
                if methodVal != nil {
                    methods[string(methodNameVal)] = methodVal
                }
            }
            basesRaw := make([]Value, numBases)
            for i := numBases - 1; i >= 0; i-- {
                basesRaw[i] = vm.pop()
            }
            var bases []*ClassObject
            for _, b := range basesRaw {
                if cls, ok := b.(*ClassObject); ok {
                    bases = append(bases, cls)
                } else if bf, ok := b.(*BuiltinFunction); ok {
                    bases = append(bases, NewClass(bf.Name, nil))
                }
            }
            classObj := NewClass(className, bases)
            classObj.Methods = methods
            vm.push(classObj)

        case bytecode.OpGetIter:
            iterable := vm.pop()
            switch it := iterable.(type) {
            case *RangeObject:
                vm.push(NewRangeIterator(it))
            default:
                items := ExtractIterable(iterable)
                vm.push(&IteratorObject{Items: items, Index: 0})
            }

        case bytecode.OpForIter:
            jumpOffset := int(ins[ip+1])<<24 | int(ins[ip+2])<<16 | int(ins[ip+3])<<8 | int(ins[ip+4])
            frame.ip += 4
            iterVal := vm.stack[vm.sp-1]
            if rit, ok := iterVal.(*RangeIterator); ok {
                if (rit.step > 0 && rit.current >= rit.stop) || (rit.step < 0 && rit.current <= rit.stop) {
                    vm.sp--
                    frame.ip = jumpOffset
                } else {
                    vm.stack[vm.sp] = MakeInt(rit.current)
                    rit.current += rit.step
                    vm.sp++
                }
                continue
            }
            switch it := iterVal.(type) {
            case *IteratorObject:
                if it.Index < len(it.Items) {
                    vm.stack[vm.sp] = it.Items[it.Index]
                    it.Index++
                    vm.sp++
                } else {
                    vm.sp--
                    frame.ip = jumpOffset
                }
            case *GeneratorObject:
                val, hasNext := it.Next()
                if hasNext {
                    vm.push(val)
                } else {
                    vm.pop()
                    frame.ip = jumpOffset
                }
            default:
                exc := vm.runtimeError("TypeError", "'%s' object is not an iterator", iterVal.Type())
                if e := vm.handleException(exc); e != nil {
                    return e
                }
                continue
            }

        case bytecode.OpListAppend:
            elem := vm.pop()
            for idx := vm.sp - 1; idx >= 0; idx-- {
                if l, ok := vm.stack[idx].(*ListObject); ok {
                    l.Elements = append(l.Elements, elem)
                    break
                }
                if set, ok := vm.stack[idx].(*SetObject); ok {
                    set.Elements[elem.HashKey()] = elem
                    break
                }
            }

        case bytecode.OpDictAdd:
            val, key := vm.pop(), vm.pop()
            for idx := vm.sp - 1; idx >= 0; idx-- {
                if dict, ok := vm.stack[idx].(*DictObject); ok {
                    dict.Set(key, val)
                    break
                }
            }

        case bytecode.OpUnpackSequence:
            count := int(binary.BigEndian.Uint16(ins[ip+1 : ip+3]))
            frame.ip += 2
            seq := vm.pop()
            items := ExtractIterable(seq)
            if len(items) != count {
                exc := vm.runtimeError("ValueError", "not enough values to unpack (expected %d, got %d)", count, len(items))
                if e := vm.handleException(exc); e != nil {
                    return e
                }
                continue
            }
            for i := count - 1; i >= 0; i-- {
                vm.push(items[i])
            }

        case bytecode.OpSetupExcept:
            offset := int(binary.BigEndian.Uint32(ins[ip+1 : ip+5]))
            frame.ip += 4
            vm.exceptStack = append(vm.exceptStack, ExceptHandler{
                frameIndex: vm.frameIndex,
                sp:         vm.sp,
                handlerIP:  offset,
            })

        case bytecode.OpPopExcept:
            if len(vm.exceptStack) > 0 {
                vm.exceptStack = vm.exceptStack[:len(vm.exceptStack)-1]
            }

        case bytecode.OpRaise:
            val := vm.pop()
            var exc *ExceptionObject
            switch v := val.(type) {
            case *ExceptionObject:
                exc = v
            case StringValue:
                exc = vm.runtimeError("Exception", string(v))
            case *ClassObject:
                exc = vm.runtimeError(v.Name, "")
            default:
                exc = vm.runtimeError("Exception", val.Inspect())
            }

            if len(exc.Traceback) == 0 {
                for i := vm.frameIndex - 1; i >= 0; i-- {
                    f := &vm.frames[i]
                    fname := f.cl.Fn.Filename
                    if fname == "" {
                        fname = vm.filename
                    }
                    exc.Traceback = append(exc.Traceback, StackFrame{
                        Filename: fname, FuncName: f.cl.Fn.Name, Line: f.cl.Fn.FirstLine,
                    })
                }
            }
            if e := vm.handleException(exc); e != nil {
                return e
            }

        case bytecode.OpGoSpawn:
            numArgs := int(binary.BigEndian.Uint16(ins[ip+1 : ip+3]))
            frame.ip += 2
            args := make([]Value, numArgs)
            for i := numArgs - 1; i >= 0; i-- {
                args[i] = vm.pop()
            }
            fn := vm.pop()
            if vm.sandbox != nil {
                if err := vm.sandbox.RegisterGoroutine(); err != nil {
                    vm.recordGoroutineError(err)
                    continue
                }
            }
            if vm.MaxGoroutines > 0 && vm.activeGoroutines != nil && atomic.LoadInt32(vm.activeGoroutines) >= int32(vm.MaxGoroutines) {
                if vm.sandbox != nil {
                    vm.sandbox.UnregisterGoroutine()
                }
                err := fmt.Errorf("ResourceLimitError: maximum goroutine limit exceeded (%d)", vm.MaxGoroutines)
                vm.recordGoroutineError(err)
                continue
            }
            if vm.activeGoroutines != nil {
                atomic.AddInt32(vm.activeGoroutines, 1)
            }
            // Goroutines share the globals map, so enable locking from now on.
            atomic.StoreInt32(&vm.globalsShared, 1)
            if vm.goroutineWg != nil {
                vm.goroutineWg.Add(1)
            }
            go func(callee Value, callArgs []Value) {
                if vm.sandbox != nil {
                    defer vm.sandbox.UnregisterGoroutine()
                }
                if vm.activeGoroutines != nil {
                    defer atomic.AddInt32(vm.activeGoroutines, -1)
                }
                if vm.goroutineWg != nil {
                    defer vm.goroutineWg.Done()
                }
                defer func() {
                    if r := recover(); r != nil {
                        vm.recordGoroutineError(fmt.Errorf("goroutine panic: %v", r))
                    }
                }()
                var cl *ClosureObject
                var methodArgs []Value
                switch c := callee.(type) {
                case *CoroutineObject:
                    if _, err := c.Run(vm); err != nil {
                        vm.recordGoroutineError(err)
                    }
                    return
                case *ClosureObject:
                    if c.Fn.IsAsync {
                        coro := NewCoroutine(vm, c, callArgs, nil)
                        if _, err := coro.Run(vm); err != nil {
                            vm.recordGoroutineError(err)
                        }
                        return
                    }
                    cl = c
                    methodArgs = callArgs
                case *BoundMethodObject:
                    if closure, ok := c.Method.(*ClosureObject); ok {
                        cl = closure
                        if c.IsClassMethod {
                            methodArgs = append([]Value{c.Class}, callArgs...)
                        } else {
                            methodArgs = append([]Value{c.Instance}, callArgs...)
                        }
                    } else if b, ok := c.Method.(*BuiltinFunction); ok {
                        var bArgs []Value
                        if c.IsClassMethod {
                            bArgs = append([]Value{c.Class}, callArgs...)
                        } else {
                            bArgs = append([]Value{c.Instance}, callArgs...)
                        }
                        if _, err := b.Fn(bArgs...); err != nil {
                            vm.recordGoroutineError(err)
                        }
                        return
                    }
                case *BuiltinFunction:
                    if _, err := c.Fn(callArgs...); err != nil {
                        vm.recordGoroutineError(err)
                    }
                    return
                default:
                    err := fmt.Errorf("TypeError: '%s' object is not callable via go/spawn", callee.Type())
                    fmt.Fprintf(vm.stderr, "goroutine error: %v\n", err)
                    vm.recordGoroutineError(err)
                    return
                }

                if cl == nil {
                    err := fmt.Errorf("TypeError: '%s' object is not callable via go/spawn", callee.Type())
                    fmt.Fprintf(vm.stderr, "goroutine error: %v\n", err)
                    vm.recordGoroutineError(err)
                    return
                }

                subVM := vm.subVM()
                subVM.stack[0] = cl
                subVM.sp = 1
                if err := subVM.callClosure(cl, 0, methodArgs, nil); err != nil {
                    vm.recordGoroutineError(err)
                    return
                }
                if err := subVM.Run(); err != nil {
                    if _, ok := err.(*ExitError); !ok {
                        fmt.Fprintf(vm.stderr, "goroutine error: %v\n", err)
                        vm.recordGoroutineError(err)
                    }
                }
            }(fn, args)

        case bytecode.OpAssert:
            msgVal := vm.pop()
            cond := vm.pop()
            if !cond.Truthy() {
                msgStr := "assertion failed"
                if msgVal != nil && msgVal != None {
                    msgStr = msgVal.Inspect()
                    if s, ok := msgVal.(StringValue); ok {
                        msgStr = string(s)
                    }
                }
                exc := vm.runtimeError("AssertionError", "%s", msgStr)
                if e := vm.handleException(exc); e != nil {
                    return e
                }
                continue
            }

        case bytecode.OpDeleteName:
            nameIdx := int(binary.BigEndian.Uint16(ins[ip+1 : ip+3]))
            frame.ip += 2
            name := vm.names[nameIdx]
            if vm.globalsLocked() {
                vm.globalsMu.Lock()
            }
            delete(vm.globals, name)
            if vm.globalsLocked() {
                vm.globalsMu.Unlock()
            }

        case bytecode.OpImport:
            nameIdx := int(binary.BigEndian.Uint16(ins[ip+1 : ip+3]))
            frame.ip += 2
            name := vm.names[nameIdx]
            mod, err := vm.ImportModule(name)
            if err != nil {
                if e := vm.handleException(WrapError(err)); e != nil {
                    return e
                }
                continue
            }
            vm.push(mod)

        case bytecode.OpSetSlice:
            val := vm.pop()
            stepVal := vm.pop()
            endVal := vm.pop()
            startVal := vm.pop()
            obj := vm.pop()
            _ = stepVal

            replacement := ExtractIterable(val)
            switch target := obj.(type) {
            case *ListObject:
                s := int64(0)
                e := int64(len(target.Elements))
                if startVal != None {
                    if si, ok := ToInt(startVal); ok {
                        s = si
                        if s < 0 {
                            s += int64(len(target.Elements))
                        }
                    }
                }
                if endVal != None {
                    if ei, ok := ToInt(endVal); ok {
                        e = ei
                        if e < 0 {
                            e += int64(len(target.Elements))
                        }
                    }
                }
                if s < 0 {
                    s = 0
                }
                if s > int64(len(target.Elements)) {
                    s = int64(len(target.Elements))
                }
                if e < s {
                    e = s
                }
                if e > int64(len(target.Elements)) {
                    e = int64(len(target.Elements))
                }

                newElems := make([]Value, 0, int64(len(target.Elements))-(e-s)+int64(len(replacement)))
                newElems = append(newElems, target.Elements[:s]...)
                newElems = append(newElems, replacement...)
                newElems = append(newElems, target.Elements[e:]...)
                target.Elements = newElems

            case *ByteArrayObject:
                bRepl := make([]byte, len(replacement))
                for i, item := range replacement {
                    n, _ := ToInt(item)
                    bRepl[i] = byte(n)
                }
                s := int64(0)
                e := int64(len(target.Bytes))
                if startVal != None {
                    if si, ok := ToInt(startVal); ok {
                        s = si
                        if s < 0 {
                            s += int64(len(target.Bytes))
                        }
                    }
                }
                if endVal != None {
                    if ei, ok := ToInt(endVal); ok {
                        e = ei
                        if e < 0 {
                            e += int64(len(target.Bytes))
                        }
                    }
                }
                if s < 0 {
                    s = 0
                }
                if s > int64(len(target.Bytes)) {
                    s = int64(len(target.Bytes))
                }
                if e < s {
                    e = s
                }
                if e > int64(len(target.Bytes)) {
                    e = int64(len(target.Bytes))
                }

                newData := make([]byte, 0, int64(len(target.Bytes))-(e-s)+int64(len(bRepl)))
                newData = append(newData, target.Bytes[:s]...)
                newData = append(newData, bRepl...)
                newData = append(newData, target.Bytes[e:]...)
                target.Bytes = newData
            default:
                exc := vm.runtimeError("TypeError", "'%s' object does not support slice assignment", obj.Type())
                if e := vm.handleException(exc); e != nil {
                    return e
                }
                continue
            }

        case bytecode.OpDeleteAttr:
            nameIndex := int(binary.BigEndian.Uint16(ins[ip+1 : ip+3]))
            frame.ip += 2
            name := vm.names[nameIndex]
            obj := vm.pop()
            if inst, ok := obj.(*InstanceObject); ok {
                delete(inst.Fields, name)
            } else {
                exc := vm.runtimeError("AttributeError", "'%s' object has no attribute '%s'", obj.Type(), name)
                if e := vm.handleException(exc); e != nil {
                    return e
                }
                continue
            }

        case bytecode.OpDeleteIndex:
            key := vm.pop()
            obj := vm.pop()
            switch target := obj.(type) {
            case *DictObject:
                target.Delete(key)
            case *ListObject:
                idx, ok := ToInt(key)
                if !ok {
                    exc := vm.runtimeError("TypeError", "list indices must be integers, not %s", key.Type())
                    if e := vm.handleException(exc); e != nil {
                        return e
                    }
                    continue
                }
                i := int(idx)
                if i < 0 {
                    i += len(target.Elements)
                }
                if i < 0 || i >= len(target.Elements) {
                    exc := vm.runtimeError("IndexError", "list assignment index out of range")
                    if e := vm.handleException(exc); e != nil {
                        return e
                    }
                    continue
                }
                target.Elements = append(target.Elements[:i], target.Elements[i+1:]...)
            default:
                exc := vm.runtimeError("TypeError", "'%s' object doesn't support item deletion", obj.Type())
                if e := vm.handleException(exc); e != nil {
                    return e
                }
                continue
            }

        case bytecode.OpUnpackRest:
            beforeCount := int(ins[ip+1])
            afterCount := int(ins[ip+2])
            frame.ip += 2
            seq := vm.pop()
            items := ExtractIterable(seq)
            totalNeeded := beforeCount + afterCount
            if len(items) < totalNeeded {
                exc := vm.runtimeError("ValueError", "not enough values to unpack (expected at least %d, got %d)", totalNeeded, len(items))
                if e := vm.handleException(exc); e != nil {
                    return e
                }
                continue
            }
            for i := len(items) - 1; i >= len(items)-afterCount; i-- {
                vm.push(items[i])
            }
            restItems := items[beforeCount : len(items)-afterCount]
            vm.push(NewList(restItems...))
            for i := beforeCount - 1; i >= 0; i-- {
                vm.push(items[i])
            }

        case bytecode.OpRaiseFrom:
            cause := vm.pop()
            val := vm.pop()
            var exc *ExceptionObject
            switch v := val.(type) {
            case *ExceptionObject:
                exc = v
            case *InstanceObject:
                msg := ""
                if mVal, ok := v.Fields["message"]; ok {
                    if sv, ok := mVal.(StringValue); ok {
                        msg = string(sv)
                    } else {
                        msg = mVal.Inspect()
                    }
                }
                exc = vm.runtimeError(v.Class.Name, "%s", msg)
            case StringValue:
                exc = vm.runtimeError("Exception", string(v))
            case *ClassObject:
                exc = vm.runtimeError(v.Name, "")
            default:
                exc = vm.runtimeError("Exception", val.Inspect())
            }
            if cExc, ok := cause.(*ExceptionObject); ok {
                exc.Cause = cExc
            }
            if e := vm.handleException(exc); e != nil {
                return e
            }

        case bytecode.OpYield:
            val := vm.pop()
            vm.yieldVal = val
            vm.isPaused = true
            vm.push(None)
            return nil

        case bytecode.OpMakeClassMethod:
            fn := vm.pop()
            vm.push(&ClassMethodObject{Func: fn})

        case bytecode.OpMakeStaticMethod:
            fn := vm.pop()
            vm.push(&StaticMethodObject{Func: fn})

        case bytecode.OpMakeProperty:
            fn := vm.pop()
            vm.push(&PropertyObject{FGet: fn})

        case bytecode.OpEllipsis:
            vm.push(StringValue("..."))

        case bytecode.OpBreakpoint:
            vm.builtinBreakpoint()

        case bytecode.OpAwait:
            val := vm.pop()
            if ch, ok := val.(*ChannelObject); ok {
                res, ok2 := ch.Recv()
                if !ok2 {
                    vm.push(None)
                } else {
                    vm.push(res)
                }
            } else if coro, ok := val.(*CoroutineObject); ok {
                res, err := coro.Run(vm)
                if err != nil {
                    if e := vm.handleException(WrapError(err)); e != nil {
                        return e
                    }
                    continue
                }
                vm.push(res)
            } else {
                vm.push(val)
            }

        default:
            return vm.runtimeError("BytecodeError", "unknown opcode %d", op)
        }
    }
}

func isIdentical(l, r Value) bool {
    switch lv := l.(type) {
    case NoneVal:
        _, ok := r.(NoneVal)
        return ok
    case BoolValue:
        rv, ok := r.(BoolValue)
        return ok && lv == rv
    case IntValue:
        rv, ok := r.(IntValue)
        return ok && lv == rv
    case FloatValue:
        rv, ok := r.(FloatValue)
        return ok && lv == rv
    case StringValue:
        rv, ok := r.(StringValue)
        return ok && lv == rv
    default:
        return l == r
    }
}

func (vm *VM) executeCall(numArgs, numKwargs int) error {
    calleeIdx := vm.sp - 1 - numArgs
    callee := vm.stack[calleeIdx]

    switch fn := callee.(type) {
    case *ClosureObject:
        if vm.jitEngine != nil && vm.jitEngine.IsEnabled() && fn.Fn != nil {
            fnName := fn.Fn.Name
            locals := vm.stack[calleeIdx+1 : calleeIdx+1+numArgs]
            if vm.jitEngine.RecordCall(fnName) {
                if block := vm.jitEngine.CompileFunction(fnName, fn.Fn); block != nil && block.NativeFunc != nil {
                    if result, ok, err := block.NativeFunc(vm, locals); ok {
                        vm.sp = calleeIdx
                        vm.push(result)
                        return err
                    }
                }
            } else {
                if val, ok, err := vm.jitEngine.TryExecute(fnName, vm, locals); ok {
                    vm.sp = calleeIdx
                    vm.push(val)
                    return err
                }
            }
        }
        cf := fn.Fn
        if !cf.IsGenerator && !cf.IsAsync && numKwargs == 0 && cf.VarArg == "" && cf.KwArg == "" && numArgs == cf.NumParameters {
            for i := 0; i < numArgs; i++ {
                vm.stack[calleeIdx+i] = vm.stack[calleeIdx+1+i]
            }
            for i := numArgs; i < cf.NumLocals; i++ {
                vm.stack[calleeIdx+i] = None
            }
            vm.sp = calleeIdx + cf.NumLocals
            return vm.pushFrame(Frame{
                cl:          fn,
                ip:          0,
                basePointer: calleeIdx,
                returnSlot:  calleeIdx,
            })
        }
        args := make([]Value, numArgs)
        for i := numArgs - 1; i >= 0; i-- {
            args[i] = vm.pop()
        }
        vm.pop()
        if fn.Fn.IsGenerator {
            gen := NewGenerator(vm, fn, args, nil)
            vm.push(gen)
            return nil
        }
        if fn.Fn.IsAsync {
            coro := NewCoroutine(vm, fn, args, nil)
            vm.push(coro)
            return nil
        }
        return vm.callClosure(fn, calleeIdx, args, nil)

    case *BuiltinFunction:
        args := make([]Value, numArgs)
        for i := numArgs - 1; i >= 0; i-- {
            args[i] = vm.pop()
        }
        vm.pop()
        res, err := fn.Fn(args...)
        if err != nil {
            return err
        }
        vm.push(res)
        return nil

    case *ClassObject:
        inst := NewInstance(fn)
        inst.VM = vm
        if initMethod, ok := fn.LookupMethod("__init__"); ok {
            args := make([]Value, numArgs)
            for i := numArgs - 1; i >= 0; i-- {
                args[i] = vm.pop()
            }
            vm.pop()
            allArgs := make([]Value, 1+len(args))
            allArgs[0] = inst
            copy(allArgs[1:], args)
            if closure, ok := initMethod.(*ClosureObject); ok {

                vm.stack[calleeIdx] = inst
                for i, a := range args {
                    vm.stack[calleeIdx+1+i] = a
                }
                vm.sp = calleeIdx + 1 + len(args)
                err := vm.callClosure(closure, calleeIdx, allArgs, nil)
                if err != nil {
                    return err
                }

                vm.frames[vm.frameIndex-1].isInit = true
                vm.frames[vm.frameIndex-1].instance = inst
                return nil
            }
            if b, ok := initMethod.(*BuiltinFunction); ok {
                _, err := b.Fn(allArgs...)
                if err != nil {
                    return err
                }
                vm.sp = calleeIdx
                vm.push(inst)
                return nil
            }
        }
        for i := 0; i < numArgs; i++ {
            vm.pop()
        }
        vm.pop()
        vm.sp = calleeIdx
        vm.push(inst)
        return nil

    case *BoundMethodObject:
        args := make([]Value, numArgs)
        for i := numArgs - 1; i >= 0; i-- {
            args[i] = vm.pop()
        }
        vm.pop()
        allArgs := make([]Value, 1+len(args))
        if fn.IsClassMethod {
            allArgs[0] = fn.Class
        } else {
            allArgs[0] = fn.Instance
        }
        copy(allArgs[1:], args)
        if closure, ok := fn.Method.(*ClosureObject); ok {
            return vm.callClosure(closure, calleeIdx, allArgs, nil)
        }
        if b, ok := fn.Method.(*BuiltinFunction); ok {
            res, err := b.Fn(allArgs...)
            if err != nil {
                return err
            }
            vm.push(res)
            return nil
        }
        return vm.runtimeError("TypeError", "method is not callable")

    case *WeakRefObject:
        for i := 0; i < numArgs; i++ {
            vm.pop()
        }
        vm.pop()
        if fn.Referent != nil {
            vm.push(fn.Referent)
        } else {
            vm.push(None)
        }
        return nil

    default:
        return vm.runtimeError("TypeError", "'%s' object is not callable", callee.Type())
    }
}

func (vm *VM) callClosure(fn *ClosureObject, calleeIdx int, args []Value, kwargs *DictObject) error {
    cf := fn.Fn
    locals := make([]Value, cf.NumLocals)

    numParams := cf.NumParameters
    varArg := cf.VarArg
    kwArg := cf.KwArg
    defaultCount := cf.DefaultCount

    for i := 0; i < numParams; i++ {
        if i < len(args) {
            locals[i] = args[i]
        } else if kwargs != nil {
            name := ""
            if i < len(cf.ParamNames) {
                name = cf.ParamNames[i]
            }
            if val, ok := kwargs.Get(StringValue(name)); ok {
                locals[i] = val
                continue
            }
            defIdx := i - (numParams - defaultCount)
            if defIdx >= 0 && defIdx < len(fn.Defaults) {
                locals[i] = fn.Defaults[defIdx]
            } else {
                return vm.runtimeError("TypeError", "%s() missing required argument: '%s'", cf.Name, name)
            }
        } else {
            defIdx := i - (numParams - defaultCount)
            if defIdx >= 0 && defIdx < len(fn.Defaults) {
                locals[i] = fn.Defaults[defIdx]
            } else {
                name := ""
                if i < len(cf.ParamNames) {
                    name = cf.ParamNames[i]
                }
                return vm.runtimeError("TypeError", "%s() missing required argument: '%s'", cf.Name, name)
            }
        }
    }

    varArgSlot := numParams
    if varArg != "" {
        extra := []Value{}
        if len(args) > numParams {
            extra = args[numParams:]
        }
        locals[varArgSlot] = NewTuple(extra...)
        varArgSlot++
    }

    kwOnlyStart := varArgSlot
    kwOnlyEnd := len(cf.ParamNames)
    if kwArg != "" && kwOnlyEnd > 0 && cf.ParamNames[kwOnlyEnd-1] == kwArg {
        kwOnlyEnd--
    }

    for i := kwOnlyStart; i < kwOnlyEnd; i++ {
        pName := cf.ParamNames[i]
        matched := false
        if kwargs != nil {
            if val, ok := kwargs.Get(StringValue(pName)); ok {
                locals[i] = val
                matched = true
            }
        }
        if !matched {
            defIdx := i - (len(cf.ParamNames) - len(fn.Defaults))
            if kwArg != "" {
                defIdx = i - (len(cf.ParamNames) - 1 - len(fn.Defaults))
            }
            if defIdx >= 0 && defIdx < len(fn.Defaults) {
                locals[i] = fn.Defaults[defIdx]
            } else if len(fn.Defaults) > 0 {
                locals[i] = fn.Defaults[len(fn.Defaults)-1]
            }
        }
    }

    if kwargs != nil {
        leftover := NewDict()
        for _, pair := range kwargs.Pairs {
            matched := false
            keyStr := ""
            if sv, ok := pair.Key.(StringValue); ok {
                keyStr = string(sv)
            } else {
                keyStr = pair.Key.Inspect()
            }
            for i := 0; i < numParams; i++ {
                if i < len(cf.ParamNames) && cf.ParamNames[i] == keyStr {
                    locals[i] = pair.Value
                    matched = true
                    break
                }
            }
            if !matched {
                for i := kwOnlyStart; i < kwOnlyEnd; i++ {
                    if cf.ParamNames[i] == keyStr {
                        locals[i] = pair.Value
                        matched = true
                        break
                    }
                }
            }
            if !matched && kwArg != "" {
                leftover.Set(pair.Key, pair.Value)
            }
        }
        if kwArg != "" {
            locals[kwOnlyEnd] = leftover
        }
    } else if kwArg != "" {
        locals[kwOnlyEnd] = NewDict()
    }

    for i, loc := range locals {
        if loc == nil {
            loc = None
        }
        vm.stack[calleeIdx+i] = loc
    }
    vm.sp = calleeIdx + cf.NumLocals

    return vm.pushFrame(Frame{
        cl:          fn,
        ip:          0,
        basePointer: calleeIdx,
        returnSlot:  calleeIdx,
    })
}

func (vm *VM) executeCallWithKw(numArgs, numKwargs int, kwargs *DictObject) error {
    calleeIdx := vm.sp - 1 - numArgs
    callee := vm.stack[calleeIdx]

    switch fn := callee.(type) {
    case *ClosureObject:
        args := make([]Value, numArgs)
        for i := numArgs - 1; i >= 0; i-- {
            args[i] = vm.pop()
        }
        vm.pop()
        if fn.Fn.IsGenerator {
            gen := NewGenerator(vm, fn, args, kwargs)
            vm.push(gen)
            return nil
        }
        if fn.Fn.IsAsync {
            coro := NewCoroutine(vm, fn, args, kwargs)
            vm.push(coro)
            return nil
        }
        return vm.callClosure(fn, calleeIdx, args, kwargs)

    case *BuiltinFunction:
        args := make([]Value, numArgs)
        for i := numArgs - 1; i >= 0; i-- {
            args[i] = vm.pop()
        }
        vm.pop()
        res, err := fn.Fn(args...)
        if err != nil {
            return err
        }
        vm.push(res)
        return nil

    case *ClassObject:
        inst := NewInstance(fn)
        inst.VM = vm
        if initMethod, ok := fn.LookupMethod("__init__"); ok {
            args := make([]Value, numArgs)
            for i := numArgs - 1; i >= 0; i-- {
                args[i] = vm.pop()
            }
            vm.pop()
            allArgs := make([]Value, 1+len(args))
            allArgs[0] = inst
            copy(allArgs[1:], args)
            if closure, ok := initMethod.(*ClosureObject); ok {
                vm.stack[calleeIdx] = inst
                for i, a := range args {
                    vm.stack[calleeIdx+1+i] = a
                }
                vm.sp = calleeIdx + 1 + len(args)
                err := vm.callClosure(closure, calleeIdx, allArgs, kwargs)
                if err != nil {
                    return err
                }
                vm.frames[vm.frameIndex-1].isInit = true
                vm.frames[vm.frameIndex-1].instance = inst
                return nil
            }
            if b, ok := initMethod.(*BuiltinFunction); ok {
                _, err := b.Fn(allArgs...)
                if err != nil {
                    return err
                }
                vm.sp = calleeIdx
                vm.push(inst)
                return nil
            }
        }
        for i := 0; i < numArgs; i++ {
            vm.pop()
        }
        vm.pop()
        vm.sp = calleeIdx
        vm.push(inst)
        return nil

    case *BoundMethodObject:
        args := make([]Value, numArgs)
        for i := numArgs - 1; i >= 0; i-- {
            args[i] = vm.pop()
        }
        vm.pop()
        allArgs := make([]Value, 1+len(args))
        if fn.IsClassMethod {
            allArgs[0] = fn.Class
        } else {
            allArgs[0] = fn.Instance
        }
        copy(allArgs[1:], args)
        if closure, ok := fn.Method.(*ClosureObject); ok {
            return vm.callClosure(closure, calleeIdx, allArgs, kwargs)
        }
        if b, ok := fn.Method.(*BuiltinFunction); ok {
            res, err := b.Fn(allArgs...)
            if err != nil {
                return err
            }
            vm.push(res)
            return nil
        }
        return vm.runtimeError("TypeError", "method is not callable")

    default:
        return vm.runtimeError("TypeError", "'%s' object does not support keyword arguments", callee.Type())
    }
}

var stdlibProvider func() map[string]Value

func RegisterStdlibProvider(fn func() map[string]Value) {
    stdlibProvider = fn
}

// DebugGlobals returns a snapshot of the global namespace.
func (vm *VM) DebugGlobals() map[string]Value {
    out := make(map[string]Value, len(vm.globals))
    for k, v := range vm.globals {
        out[k] = v
    }
    return out
}

// DebugLocals returns the local slots of the active frame.
func (vm *VM) DebugLocals() []Value {
    if vm.frameIndex <= 0 || vm.frameIndex > len(vm.frames) {
        return nil
    }
    f := &vm.frames[vm.frameIndex-1]
    if f.cl == nil || f.cl.Fn == nil {
        return nil
    }
    start := f.basePointer
    end := start + f.cl.Fn.NumLocals
    if start < 0 || end > len(vm.stack) || start > end {
        return nil
    }
    out := make([]Value, end-start)
    copy(out, vm.stack[start:end])
    return out
}

// DebugDepth returns the current call depth.
func (vm *VM) DebugDepth() int { return vm.frameIndex }

// SetDebugHook installs a debug hook. Passing nil removes it.
func (vm *VM) SetDebugHook(h DebugHook) {
    vm.debugHook = h
}

func (vm *VM) subVM() *VM {
    sub := &VM{
        constants:        vm.constants,
        names:            vm.names,
        globals:          vm.globals,
        globalsMu:        vm.globalsMu,
        globalsShared:    atomic.LoadInt32(&vm.globalsShared),
        globalIC:         make([]globalICEntry, globalICSize),
        globalGen:        1,
        importLoader:     vm.importLoader,
        goroutineWg:      vm.goroutineWg,
        goroutineMu:      vm.goroutineMu,
        goroutineErrors:  vm.goroutineErrors,
        activeGoroutines: vm.activeGoroutines,
        stdout:           vm.stdout,
        stderr:           vm.stderr,
        ctx:              vm.ctx,
        filename:         vm.filename,
        MaxRecursion:     vm.MaxRecursion,
        MaxInstructions:  vm.MaxInstructions,
        MaxGoroutines:    vm.MaxGoroutines,
        sandbox:          vm.sandbox,
        fileAccessHook:   vm.fileAccessHook,
        jitEngine:        vm.jitEngine,
        jitRejected:      vm.jitRejected,
        jitLoopRejected:  vm.jitLoopRejected,
        jitCompiled:      vm.jitCompiled,
    }
    sub.frameIndex = 0
    sub.builtins = GetBuiltins(sub)
    if stdlibProvider != nil {
        if vm.globalsLocked() {
            vm.globalsMu.Lock()
        }
        for name, mod := range stdlibProvider() {
            if _, exists := sub.globals[name]; !exists {
                sub.globals[name] = mod
            }
        }
        if vm.globalsLocked() {
            vm.globalsMu.Unlock()
        }
    }
    return sub
}

func (vm *VM) CallClosureDirect(fn *ClosureObject, args []Value) (Value, error) {
    return vm.callClosureDirect(fn, args)
}

func (vm *VM) callClosureDirect(fn *ClosureObject, args []Value) (Value, error) {
    if vm.jitEngine != nil && vm.jitEngine.IsEnabled() && fn != nil && fn.Fn != nil {
        fnName := fn.Fn.Name
        if fnName != "" && !fn.Fn.IsGenerator && !fn.Fn.IsAsync {
            if vm.jitEngine.RecordCall(fnName) {
                if block := vm.jitEngine.CompileFunction(fnName, fn.Fn); block != nil && block.NativeFunc != nil {
                    if result, ok, err := block.NativeFunc(vm, args); ok {
                        return result, err
                    }
                }
            } else {
                if val, ok, err := vm.jitEngine.TryExecute(fnName, vm, args); ok {
                    return val, err
                }
            }
        }
    }
    calleeIdx := 0
    vm.stack[calleeIdx] = fn
    for i, a := range args {
        vm.stack[calleeIdx+1+i] = a
    }
    vm.sp = calleeIdx + 1 + len(args)
    err := vm.callClosure(fn, calleeIdx, args, nil)
    if err != nil {
        return nil, err
    }
    err = vm.Run()
    if err != nil {
        return nil, err
    }
    return vm.lastPopped, nil
}

func (vm *VM) executeMethodCall(methodName string, numArgs int) error {
    args := make([]Value, numArgs)
    for i := numArgs - 1; i >= 0; i-- {
        args[i] = vm.pop()
    }
    target := vm.pop()

    switch obj := target.(type) {
    case *ListObject:
        res, err := callListMethod(obj, methodName, args)
        if err != nil {
            return err
        }
        vm.push(res)
        return nil

    case *DictObject:
        if fn, ok := obj.Get(StringValue(methodName)); ok {
            if b, okB := fn.(*BuiltinFunction); okB {
                res, err := b.Fn(args...)
                if err != nil {
                    return err
                }
                vm.push(res)
                return nil
            }
        }
        res, err := callDictMethod(obj, methodName, args)
        if err != nil {
            return err
        }
        vm.push(res)
        return nil

    case StringValue:
        res, err := callStringMethod(obj, methodName, args)
        if err != nil {
            return err
        }
        vm.push(res)
        return nil

    case *SetObject:
        res, err := callSetMethod(obj, methodName, args)
        if err != nil {
            return err
        }
        vm.push(res)
        return nil

    case *ChannelObject:
        switch methodName {
        case "send":
            if len(args) != 1 {
                return vm.runtimeError("TypeError", "send() takes 1 argument")
            }
            if err := obj.Send(args[0]); err != nil {
                return err
            }
            vm.push(None)
            return nil
        case "recv":
            val, _ := obj.Recv()
            vm.push(val)
            return nil
        case "close":
            if err := obj.Close(); err != nil {
                return err
            }
            vm.push(None)
            return nil
        }

    case *InstanceObject:
        if method, ok := obj.Class.LookupMethod(methodName); ok {
            calleeIdx := vm.sp
            allArgs := make([]Value, 1+len(args))
            allArgs[0] = obj
            copy(allArgs[1:], args)
            if closure, okC := method.(*ClosureObject); okC {
                return vm.callClosure(closure, calleeIdx, allArgs, nil)
            }
            if cm, okCM := method.(*ClassMethodObject); okCM {
                if cl, okCl := cm.Func.(*ClosureObject); okCl {
                    allArgs[0] = obj.Class
                    return vm.callClosure(cl, calleeIdx, allArgs, nil)
                }
            }
            if sm, okSM := method.(*StaticMethodObject); okSM {
                if cl, okCl := sm.Func.(*ClosureObject); okCl {
                    return vm.callClosure(cl, calleeIdx, args, nil)
                }
            }
            if b, okB := method.(*BuiltinFunction); okB {
                res, err := b.Fn(allArgs...)
                if err != nil {
                    return err
                }
                vm.push(res)
                return nil
            }
        }

        if v, ok := obj.Fields[methodName]; ok {
            if b, ok := v.(*BuiltinFunction); ok {
                res, err := b.Fn(args...)
                if err != nil {
                    return err
                }
                vm.push(res)
                return nil
            }
        }

    case *SuperObject:
        if method, _, ok := obj.Instance.Class.LookupMethodStartingAfter(methodName, obj.StartFrom); ok {
            calleeIdx := vm.sp
            allArgs := make([]Value, 1+len(args))
            allArgs[0] = obj.Instance
            copy(allArgs[1:], args)
            if closure, okC := method.(*ClosureObject); okC {
                return vm.callClosure(closure, calleeIdx, allArgs, nil)
            }
        }

    case *PropertyObject:
        if val, ok := obj.GetAttr(methodName); ok {
            if b, okB := val.(*BuiltinFunction); okB {
                res, err := b.Fn(args...)
                if err != nil {
                    return err
                }
                vm.push(res)
                return nil
            }
        }
    }

    return vm.runtimeError("AttributeError", "'%s' object has no method '%s'", target.Type(), methodName)
}

func (vm *VM) evalGetAttr(obj Value, name string) (Value, error) {
    switch o := obj.(type) {
    case *ExceptionObject:
        if val, ok := o.GetAttr(name); ok {
            return val, nil
        }
        switch name {
        case "type", "Type":
            return StringValue(o.TypeStr), nil
        case "message", "Message":
            return StringValue(o.Message), nil
        case "filename", "Filename":
            return StringValue(o.Filename), nil
        case "line", "Line", "lineno", "Lineno":
            return IntValue(int64(o.Line)), nil
        case "column", "Column", "offset", "Offset":
            return IntValue(int64(o.Column)), nil
        case "text", "Text":
            return StringValue(o.Text), nil
        case "cause", "Cause":
            if o.Cause != nil {
                return o.Cause, nil
            }
            return None, nil
        case "context", "Context":
            if o.Context != nil {
                return o.Context, nil
            }
            return None, nil
        }
        return nil, vm.runtimeError("AttributeError", "'exception' object has no attribute '%s'", name)
    case *ExceptionGroupObject:
        switch name {
        case "type", "Type":
            return StringValue(o.TypeStr), nil
        case "message", "Message":
            return StringValue(o.Message), nil
        case "exceptions", "Exceptions":
            return NewList(o.Exceptions...), nil
        }
    case *InstanceObject:
        if val, ok := o.GetAttr(name); ok {
            return val, nil
        }
        switch name {
        case "__class__":
            return o.Class, nil
        case "__class__.__name__", "__name__":
            return StringValue(o.Class.Name), nil
        }
        if method, ok := o.Class.LookupMethod(name); ok {
            return &BoundMethodObject{Instance: o, Method: method, Class: o.Class}, nil
        }
    case *SuperObject:
        if method, _, ok := o.Instance.Class.LookupMethodStartingAfter(name, o.StartFrom); ok {
            if prop, okP := method.(*PropertyObject); okP {
                if prop.FGet == nil || IsNone(prop.FGet) {
                    return nil, vm.runtimeError("AttributeError", "unreadable attribute")
                }
                if b, okB := prop.FGet.(*BuiltinFunction); okB {
                    return b.Fn(o.Instance)
                }
                if cl, okCl := prop.FGet.(*ClosureObject); okCl {
                    vmSub := o.Instance.VM
                    if vmSub == nil {
                        vmSub = vm
                    }
                    sub := vmSub.subVM()
                    return sub.callClosureDirect(cl, []Value{o.Instance})
                }
            }
            return &BoundMethodObject{Instance: o.Instance, Method: method, Class: o.Instance.Class}, nil
        }
        return nil, vm.runtimeError("AttributeError", "super() has no attribute '%s'", name)
    case *PropertyObject:
        if val, ok := o.GetAttr(name); ok {
            return val, nil
        }
        return nil, vm.runtimeError("AttributeError", "'property' object has no attribute '%s'", name)
    case *ModuleObject:
        if val, ok := o.GetAttr(name); ok {
            return val, nil
        }
        submodName := o.Name + "." + name
        if vm.importLoader != nil {
            if submod, err := vm.importLoader(submodName); err == nil && submod != nil {
                o.Exports[name] = submod
                return submod, nil
            }
        }
        return nil, vm.runtimeError("AttributeError", "module '%s' has no attribute '%s'", o.Name, name)
    case *ClassObject:
        switch name {
        case "__annotations__":
            d := NewDict()
            if o.Annotations != nil {
                for k, v := range o.Annotations {
                    d.Set(StringValue(k), StringValue(v))
                }
            }
            return d, nil
        case "__name__", "name":
            return StringValue(o.Name), nil
        case "__doc__":
            return StringValue(o.Doc), nil
        }
        if method, ok := o.LookupMethod(name); ok {
            switch m := method.(type) {
            case *ClassMethodObject:
                return &BoundMethodObject{Instance: nil, Method: m.Func, Class: o, IsClassMethod: true}, nil
            case *StaticMethodObject:
                return m.Func, nil
            default:
                return m, nil
            }
        }
        if s, ok := o.Static[name]; ok {
            return s, nil
        }
    case *ClosureObject:
        switch name {
        case "__annotations__":
            d := NewDict()
            if o.Fn != nil && o.Fn.Annotations != nil {
                for k, v := range o.Fn.Annotations {
                    d.Set(StringValue(k), StringValue(v))
                }
            }
            return d, nil
        case "__name__":
            if o.Fn != nil {
                return StringValue(o.Fn.Name), nil
            }
            return StringValue(""), nil
        case "__doc__":
            if o.Fn != nil {
                return StringValue(o.Fn.Doc), nil
            }
            return None, nil
        }
    case ComplexValue:
        switch name {
        case "real":
            return FloatValue(o.Real), nil
        case "imag":
            return FloatValue(o.Imag), nil
        case "conjugate":
            return &BuiltinFunction{
                Name: "conjugate",
                Fn: func(args ...Value) (Value, error) {
                    return ComplexValue{Real: o.Real, Imag: -o.Imag}, nil
                },
            }, nil
        }
    case *ByteArrayObject:
        switch name {
        case "append":
            return &BuiltinFunction{
                Name: "append",
                Fn: func(args ...Value) (Value, error) {
                    if len(args) < 1 {
                        return nil, fmt.Errorf("TypeError: append() requires integer")
                    }
                    iv, _ := ToInt(args[0])
                    o.Bytes = append(o.Bytes, byte(iv))
                    return None, nil
                },
            }, nil
        }
    case *DictObject:
        if v, ok := o.Get(StringValue(name)); ok {
            return v, nil
        }
        if fn := dictAttrFunc(o, name); fn != nil {
            return fn, nil
        }
    case *ListObject:
        if fn := listAttrFunc(o, name); fn != nil {
            return fn, nil
        }
    case StringValue:
        if fn := strAttrFunc(o, name); fn != nil {
            return fn, nil
        }
    case *SetObject:
        if fn := setAttrFunc(o, name); fn != nil {
            return fn, nil
        }
    case *ChannelObject:
        switch name {
        case "send":
            return &BuiltinFunction{Name: "send", Fn: func(a ...Value) (Value, error) {
                if len(a) != 1 {
                    return nil, fmt.Errorf("send() takes 1 argument")
                }
                return None, o.Send(a[0])
            }}, nil
        case "recv":
            return &BuiltinFunction{Name: "recv", Fn: func(a ...Value) (Value, error) {
                v, _ := o.Recv()
                return v, nil
            }}, nil
        case "close":
            return &BuiltinFunction{Name: "close", Fn: func(a ...Value) (Value, error) {
                return None, o.Close()
            }}, nil
        }
    }
    return nil, vm.runtimeError("AttributeError", "'%s' object has no attribute '%s'", obj.Type(), name)
}

func (vm *VM) evalSetAttr(obj Value, name string, val Value) error {
    switch o := obj.(type) {
    case *InstanceObject:
        o.SetAttr(name, val)
        return nil
    case *ClassObject:
        o.Static[name] = val
        return nil
    case *ModuleObject:
        o.Exports[name] = val
        return nil
    }
    return vm.runtimeError("AttributeError", "cannot set attribute '%s' on '%s'", name, obj.Type())
}

func (vm *VM) evalAdd(l, r Value) (Value, error) {
    if IsComplex(l) || IsComplex(r) {
        cl, _ := ToComplex(l)
        cr, _ := ToComplex(r)
        return cl.Add(cr), nil
    }
    if l.Type() == TypeInt && r.Type() == TypeInt {
        return l.(IntValue) + r.(IntValue), nil
    }
    if IsNumber(l) && IsNumber(r) {
        fl, _ := ToFloat(l)
        fr, _ := ToFloat(r)
        return FloatValue(fl + fr), nil
    }
    if l.Type() == TypeString && r.Type() == TypeString {
        return l.(StringValue) + r.(StringValue), nil
    }
    if bL, ok := l.(BytesValue); ok {
        if bR, ok := r.(BytesValue); ok {
            comb := make([]byte, len(bL)+len(bR))
            copy(comb, bL)
            copy(comb[len(bL):], bR)
            return BytesValue(comb), nil
        }
    }
    if baL, ok := l.(*ByteArrayObject); ok {
        if baR, ok := r.(*ByteArrayObject); ok {
            comb := make([]byte, len(baL.Bytes)+len(baR.Bytes))
            copy(comb, baL.Bytes)
            copy(comb[len(baL.Bytes):], baR.Bytes)
            return &ByteArrayObject{Bytes: comb}, nil
        }
    }
    if lL, ok := l.(*ListObject); ok {
        if rL, ok := r.(*ListObject); ok {
            combined := make([]Value, len(lL.Elements)+len(rL.Elements))
            copy(combined, lL.Elements)
            copy(combined[len(lL.Elements):], rL.Elements)
            return NewList(combined...), nil
        }
    }
    return nil, vm.runtimeError("TypeError", "unsupported operand types for +: '%s' and '%s'", l.Type(), r.Type())
}

func (vm *VM) evalSub(l, r Value) (Value, error) {
    if IsComplex(l) || IsComplex(r) {
        cl, _ := ToComplex(l)
        cr, _ := ToComplex(r)
        return cl.Sub(cr), nil
    }
    if l.Type() == TypeInt && r.Type() == TypeInt {
        return l.(IntValue) - r.(IntValue), nil
    }
    if IsNumber(l) && IsNumber(r) {
        fl, _ := ToFloat(l)
        fr, _ := ToFloat(r)
        return FloatValue(fl - fr), nil
    }
    return nil, vm.runtimeError("TypeError", "unsupported operand types for -: '%s' and '%s'", l.Type(), r.Type())
}

func (vm *VM) evalMul(l, r Value) (Value, error) {
    if IsComplex(l) || IsComplex(r) {
        cl, _ := ToComplex(l)
        cr, _ := ToComplex(r)
        return cl.Mul(cr), nil
    }
    if l.Type() == TypeInt && r.Type() == TypeInt {
        return l.(IntValue) * r.(IntValue), nil
    }
    if IsNumber(l) && IsNumber(r) {
        fl, _ := ToFloat(l)
        fr, _ := ToFloat(r)
        return FloatValue(fl * fr), nil
    }
    if s, ok := l.(StringValue); ok {
        if count, ok2 := ToInt(r); ok2 {
            if count <= 0 {
                return StringValue(""), nil
            }
            return StringValue(strings.Repeat(string(s), int(count))), nil
        }
    }
    if s, ok := r.(StringValue); ok {
        if count, ok2 := ToInt(l); ok2 {
            if count <= 0 {
                return StringValue(""), nil
            }
            return StringValue(strings.Repeat(string(s), int(count))), nil
        }
    }
    if list, ok := l.(*ListObject); ok {
        if count, ok2 := ToInt(r); ok2 {
            if count <= 0 {
                return NewList(), nil
            }
            var res []Value
            for i := int64(0); i < count; i++ {
                res = append(res, list.Elements...)
            }
            return NewList(res...), nil
        }
    }
    return nil, vm.runtimeError("TypeError", "unsupported operand types for *: '%s' and '%s'", l.Type(), r.Type())
}

func (vm *VM) evalDiv(l, r Value) (Value, error) {
    if IsComplex(l) || IsComplex(r) {
        cl, _ := ToComplex(l)
        cr, _ := ToComplex(r)
        if cr.Real == 0 && cr.Imag == 0 {
            return nil, vm.runtimeError("ZeroDivisionError", "complex division by zero")
        }
        return cl.Div(cr), nil
    }
    fl, okL := ToFloat(l)
    fr, okR := ToFloat(r)
    if !okL || !okR {
        return nil, vm.runtimeError("TypeError", "unsupported operand types for /")
    }
    if fr == 0 {
        return nil, vm.runtimeError("ZeroDivisionError", "division by zero")
    }
    return FloatValue(fl / fr), nil
}

func (vm *VM) evalFloorDiv(l, r Value) (Value, error) {
    li, okL := ToInt(l)
    ri, okR := ToInt(r)
    if okL && okR {
        if ri == 0 {
            return nil, vm.runtimeError("ZeroDivisionError", "integer division or modulo by zero")
        }
        result := li / ri

        if (li^ri) < 0 && result*ri != li {
            result--
        }
        return IntValue(result), nil
    }
    fl, _ := ToFloat(l)
    fr, _ := ToFloat(r)
    if fr == 0 {
        return nil, vm.runtimeError("ZeroDivisionError", "float floor division by zero")
    }
    return FloatValue(math.Floor(fl / fr)), nil
}

func (vm *VM) evalMod(l, r Value) (Value, error) {
    if l.Type() == TypeInt && r.Type() == TypeInt {
        ri := r.(IntValue)
        if ri == 0 {
            return nil, vm.runtimeError("ZeroDivisionError", "integer modulo by zero")
        }
        result := l.(IntValue) % ri

        if result != 0 && (result < 0) != (ri < 0) {
            result += ri
        }
        return result, nil
    }
    fl, _ := ToFloat(l)
    fr, _ := ToFloat(r)
    if fr == 0 {
        return nil, vm.runtimeError("ZeroDivisionError", "float modulo by zero")
    }
    return FloatValue(math.Mod(fl, fr)), nil
}

func (vm *VM) evalPow(l, r Value) Value {
    fl, _ := ToFloat(l)
    fr, _ := ToFloat(r)
    res := math.Pow(fl, fr)
    if l.Type() == TypeInt && r.Type() == TypeInt && fr >= 0 {
        return IntValue(int64(res))
    }
    return FloatValue(res)
}

func (vm *VM) evalIn(item, container Value) bool {
    switch c := container.(type) {
    case *ListObject:
        for _, e := range c.Elements {
            if e.Equals(item) {
                return true
            }
        }
    case *TupleObject:
        for _, e := range c.Elements {
            if e.Equals(item) {
                return true
            }
        }
    case *DictObject:
        _, ok := c.Get(item)
        return ok
    case *SetObject:
        if _, ok := c.Elements[item.HashKey()]; ok {
            return true
        }
        for _, el := range c.Elements {
            if el == item || el.Equals(item) {
                return true
            }
        }
        return false
    case *FrozensetObject:
        _, ok := c.Elements[item.HashKey()]
        return ok
    case BytesValue:
        iv, ok := ToInt(item)
        if ok {
            b := byte(iv)
            return bytes.Contains([]byte(c), []byte{b})
        }
    case *ByteArrayObject:
        iv, ok := ToInt(item)
        if ok {
            b := byte(iv)
            return bytes.Contains(c.Bytes, []byte{b})
        }
    case StringValue:
        return strings.Contains(string(c), item.Inspect())
    case *RangeObject:
        iv, ok := ToInt(item)
        if !ok {
            return false
        }
        if c.Step > 0 {
            return iv >= c.Start && iv < c.Stop && (iv-c.Start)%c.Step == 0
        }
        return iv <= c.Start && iv > c.Stop && (c.Start-iv)%(-c.Step) == 0
    }
    return false
}

func (vm *VM) evalIndex(left, index Value) (Value, error) {
    switch l := left.(type) {
    case *ListObject:
        idx, ok := ToInt(index)
        if !ok {
            return nil, vm.runtimeError("TypeError", "list indices must be integers")
        }
        i := int(idx)
        if i < 0 {
            i += len(l.Elements)
        }
        if i < 0 || i >= len(l.Elements) {
            return nil, vm.runtimeError("IndexError", "list index out of range")
        }
        return l.Elements[i], nil
    case *TupleObject:
        idx, ok := ToInt(index)
        if !ok {
            return nil, vm.runtimeError("TypeError", "tuple indices must be integers")
        }
        i := int(idx)
        if i < 0 {
            i += len(l.Elements)
        }
        if i < 0 || i >= len(l.Elements) {
            return nil, vm.runtimeError("IndexError", "tuple index out of range")
        }
        return l.Elements[i], nil
    case *DictObject:
        if val, ok := l.Get(index); ok {
            return val, nil
        }
        return nil, vm.runtimeError("KeyError", "%s", index.Inspect())
    case StringValue:
        idx, ok := ToInt(index)
        if !ok {
            return nil, vm.runtimeError("TypeError", "string indices must be integers")
        }
        runes := []rune(string(l))
        i := int(idx)
        if i < 0 {
            i += len(runes)
        }
        if i < 0 || i >= len(runes) {
            return nil, vm.runtimeError("IndexError", "string index out of range")
        }
        return StringValue(string(runes[i])), nil
    case BytesValue:
        idx, ok := ToInt(index)
        if !ok {
            return nil, vm.runtimeError("TypeError", "byte indices must be integers")
        }
        i := int(idx)
        if i < 0 {
            i += len(l)
        }
        if i < 0 || i >= len(l) {
            return nil, vm.runtimeError("IndexError", "index out of range")
        }
        return IntValue(int64(l[i])), nil
    case *ByteArrayObject:
        idx, ok := ToInt(index)
        if !ok {
            return nil, vm.runtimeError("TypeError", "byte indices must be integers")
        }
        i := int(idx)
        if i < 0 {
            i += len(l.Bytes)
        }
        if i < 0 || i >= len(l.Bytes) {
            return nil, vm.runtimeError("IndexError", "index out of range")
        }
        return IntValue(int64(l.Bytes[i])), nil
    case *MemoryViewObject:
        b := l.ToBytes()
        idx, ok := ToInt(index)
        if !ok {
            return nil, vm.runtimeError("TypeError", "memoryview indices must be integers")
        }
        i := int(idx)
        if i < 0 {
            i += len(b)
        }
        if i < 0 || i >= len(b) {
            return nil, vm.runtimeError("IndexError", "index out of range")
        }
        return IntValue(int64(b[i])), nil
    }
    return nil, vm.runtimeError("TypeError", "'%s' object is not subscriptable", left.Type())
}

func (vm *VM) evalSetIndex(left, index, val Value) error {
    switch l := left.(type) {
    case *ListObject:
        idx, ok := ToInt(index)
        if !ok {
            return vm.runtimeError("TypeError", "list indices must be integers")
        }
        i := int(idx)
        if i < 0 {
            i += len(l.Elements)
        }
        if i < 0 || i >= len(l.Elements) {
            return vm.runtimeError("IndexError", "list assignment index out of range")
        }
        l.Elements[i] = val
        return nil
    case *DictObject:
        l.Set(index, val)
        return nil
    case *ByteArrayObject:
        idx, ok := ToInt(index)
        if !ok {
            return vm.runtimeError("TypeError", "byte indices must be integers")
        }
        i := int(idx)
        if i < 0 {
            i += len(l.Bytes)
        }
        if i < 0 || i >= len(l.Bytes) {
            return vm.runtimeError("IndexError", "index out of range")
        }
        v, _ := ToInt(val)
        l.Bytes[i] = byte(v)
        return nil
    }
    return vm.runtimeError("TypeError", "'%s' object does not support item assignment", left.Type())
}

func (vm *VM) evalSlice(left, start, end, step Value) (Value, error) {
    var elements []Value
    var isStr bool
    var runes []rune

    switch l := left.(type) {
    case *ListObject:
        elements = l.Elements
    case *TupleObject:
        elements = l.Elements
    case StringValue:
        isStr = true
        runes = []rune(string(l))
    case BytesValue:
        src := []byte(l)
        length := len(src)
        st := int64(1)
        if step != None && step != nil {
            if sv, ok := ToInt(step); ok && sv != 0 {
                st = sv
            }
        }
        var s, e int64
        if st > 0 {
            s = 0
            e = int64(length)
        } else {
            s = int64(length - 1)
            e = -1
        }
        if start != None && start != nil {
            sv, _ := ToInt(start)
            if sv < 0 {
                sv += int64(length)
            }
            s = sv
        }
        if end != None && end != nil {
            ev, _ := ToInt(end)
            if ev < 0 {
                ev += int64(length)
            }
            e = ev
        }
        var b []byte
        for idx := s; ; {
            if st > 0 && idx >= e {
                break
            }
            if st < 0 && idx <= e {
                break
            }
            if idx >= 0 && idx < int64(length) {
                b = append(b, src[idx])
            }
            idx += st
        }
        return BytesValue(b), nil
    case *ByteArrayObject:
        src := l.Bytes
        length := len(src)
        st := int64(1)
        if step != None && step != nil {
            if sv, ok := ToInt(step); ok && sv != 0 {
                st = sv
            }
        }
        var s, e int64
        if st > 0 {
            s = 0
            e = int64(length)
        } else {
            s = int64(length - 1)
            e = -1
        }
        if start != None && start != nil {
            sv, _ := ToInt(start)
            if sv < 0 {
                sv += int64(length)
            }
            s = sv
        }
        if end != None && end != nil {
            ev, _ := ToInt(end)
            if ev < 0 {
                ev += int64(length)
            }
            e = ev
        }
        var b []byte
        for idx := s; ; {
            if st > 0 && idx >= e {
                break
            }
            if st < 0 && idx <= e {
                break
            }
            if idx >= 0 && idx < int64(length) {
                b = append(b, src[idx])
            }
            idx += st
        }
        return &ByteArrayObject{Bytes: b}, nil
    case *MemoryViewObject:
        src := l.ToBytes()
        length := len(src)
        st := int64(1)
        if step != None && step != nil {
            if sv, ok := ToInt(step); ok && sv != 0 {
                st = sv
            }
        }
        var s, e int64
        if st > 0 {
            s = 0
            e = int64(length)
        } else {
            s = int64(length - 1)
            e = -1
        }
        if start != None && start != nil {
            sv, _ := ToInt(start)
            if sv < 0 {
                sv += int64(length)
            }
            s = sv
        }
        if end != None && end != nil {
            ev, _ := ToInt(end)
            if ev < 0 {
                ev += int64(length)
            }
            e = ev
        }
        var b []byte
        for idx := s; ; {
            if st > 0 && idx >= e {
                break
            }
            if st < 0 && idx <= e {
                break
            }
            if idx >= 0 && idx < int64(length) {
                b = append(b, src[idx])
            }
            idx += st
        }
        return &MemoryViewObject{Obj: BytesValue(b)}, nil
    default:
        return nil, vm.runtimeError("TypeError", "'%s' object is not sliceable", left.Type())
    }

    length := len(elements)
    if isStr {
        length = len(runes)
    }

    st := int64(1)
    if step != None && step != nil {
        if sv, ok := ToInt(step); ok {
            if sv == 0 {
                return nil, vm.runtimeError("ValueError", "slice step cannot be zero")
            }
            st = sv
        }
    }
    var s, e int64
    if st > 0 {
        s = 0
        e = int64(length)
    } else {
        s = int64(length - 1)
        e = -1
    }
    if start != None && start != nil {
        sv, _ := ToInt(start)
        if sv < 0 {
            sv += int64(length)
        }
        s = sv
    }
    if end != None && end != nil {
        ev, _ := ToInt(end)
        if ev < 0 {
            ev += int64(length)
        }
        e = ev
    }

    if isStr {
        var sb strings.Builder
        if st > 0 {
            for i := s; i < e && i < int64(length); i += st {
                if i >= 0 {
                    sb.WriteRune(runes[i])
                }
            }
        } else {
            for i := s; i > e && i >= 0; i += st {
                if i < int64(length) {
                    sb.WriteRune(runes[i])
                }
            }
        }
        return StringValue(sb.String()), nil
    }

    var res []Value
    if st > 0 {
        for i := s; i < e && i < int64(length); i += st {
            if i >= 0 {
                res = append(res, elements[i])
            }
        }
    } else {
        for i := s; i > e && i >= 0; i += st {
            if i < int64(length) {
                res = append(res, elements[i])
            }
        }
    }
    if left.Type() == TypeTuple {
        return NewTuple(res...), nil
    }
    return NewList(res...), nil
}

func (vm *VM) findBuiltin(name string) (Value, bool) {
    for _, b := range vm.builtins {
        if b.Name == name {
            return b, true
        }
    }
    return nil, false
}
