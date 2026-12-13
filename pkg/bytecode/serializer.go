package bytecode

import (
    "bytes"
    "encoding/binary"
    "fmt"
    "io"
    "math"
    "os"
    "time"
)

const (
    TagNone       byte = 0
    TagInt        byte = 1
    TagFloat      byte = 2
    TagBool       byte = 3
    TagString     byte = 4
    TagBytes      byte = 5
    TagTuple      byte = 6
    TagCompiledFn byte = 7
    TagComplex    byte = 8
    TagCode       byte = 9
)

// SerializedBytecode holds all components of compiled bytecode for serialization.
type SerializedBytecode struct {
    Version      uint16
    Timestamp    uint64
    Flags        uint32
    Instructions Instructions
    Constants    []interface{}
    Names        []string
}

// Serialize serializes a CompiledFunction into binary .aethc format.
func Serialize(cf *CompiledFunction) ([]byte, error) {
    buf := new(bytes.Buffer)

    // 1. Magic number: "AETH"
    buf.Write(Magic[:])

    // 2. Version: uint16
    if err := binary.Write(buf, binary.BigEndian, Version); err != nil {
        return nil, err
    }

    // 3. Timestamp: uint64
    timestamp := uint64(time.Now().Unix())
    if err := binary.Write(buf, binary.BigEndian, timestamp); err != nil {
        return nil, err
    }

    // 4. Flags: uint32
    flags := uint32(0)
    if cf.IsGenerator {
        flags |= 1
    }
    if err := binary.Write(buf, binary.BigEndian, flags); err != nil {
        return nil, err
    }

    // 5. Serialize function body
    if err := writeCompiledFunction(buf, cf); err != nil {
        return nil, err
    }

    return buf.Bytes(), nil
}

// SerializeBytecode encodes instructions, constants, and names into binary .aethc format.
func SerializeBytecode(ins Instructions, constants []interface{}, names []string) ([]byte, error) {
    buf := new(bytes.Buffer)

    // 1. Magic number: "AETH"
    buf.Write(Magic[:])

    // 2. Version: uint16
    if err := binary.Write(buf, binary.BigEndian, Version); err != nil {
        return nil, err
    }

    // 3. Timestamp: uint64
    timestamp := uint64(time.Now().Unix())
    if err := binary.Write(buf, binary.BigEndian, timestamp); err != nil {
        return nil, err
    }

    // 4. Flags: uint32
    flags := uint32(0)
    if err := binary.Write(buf, binary.BigEndian, flags); err != nil {
        return nil, err
    }

    // 5. Instructions
    if err := binary.Write(buf, binary.BigEndian, uint32(len(ins))); err != nil {
        return nil, err
    }
    if len(ins) > 0 {
        if _, err := buf.Write(ins); err != nil {
            return nil, err
        }
    }

    // 6. Names
    if err := binary.Write(buf, binary.BigEndian, uint32(len(names))); err != nil {
        return nil, err
    }
    for _, n := range names {
        if err := writeString(buf, n); err != nil {
            return nil, err
        }
    }

    // 7. Constants
    if err := binary.Write(buf, binary.BigEndian, uint32(len(constants))); err != nil {
        return nil, err
    }
    for _, c := range constants {
        if err := writeConstant(buf, c); err != nil {
            return nil, err
        }
    }

    return buf.Bytes(), nil
}

func writeCompiledFunction(w io.Writer, cf *CompiledFunction) error {
    if err := writeString(w, cf.Name); err != nil {
        return err
    }
    if err := writeString(w, cf.Doc); err != nil {
        return err
    }
    if err := writeString(w, cf.Filename); err != nil {
        return err
    }
    if err := binary.Write(w, binary.BigEndian, int32(cf.FirstLine)); err != nil {
        return err
    }
    if err := binary.Write(w, binary.BigEndian, int32(cf.NumLocals)); err != nil {
        return err
    }
    if err := binary.Write(w, binary.BigEndian, int32(cf.NumParameters)); err != nil {
        return err
    }
    if err := binary.Write(w, binary.BigEndian, int32(cf.DefaultCount)); err != nil {
        return err
    }
    isGenByte := byte(0)
    if cf.IsGenerator {
        isGenByte = 1
    }
    if err := binary.Write(w, binary.BigEndian, isGenByte); err != nil {
        return err
    }
    if err := writeString(w, cf.VarArg); err != nil {
        return err
    }
    if err := writeString(w, cf.KwArg); err != nil {
        return err
    }

    if err := binary.Write(w, binary.BigEndian, uint32(len(cf.ParamNames))); err != nil {
        return err
    }
    for _, p := range cf.ParamNames {
        if err := writeString(w, p); err != nil {
            return err
        }
    }

    if err := binary.Write(w, binary.BigEndian, uint32(len(cf.Instructions))); err != nil {
        return err
    }
    if len(cf.Instructions) > 0 {
        if _, err := w.Write(cf.Instructions); err != nil {
            return err
        }
    }

    return nil
}

func writeString(w io.Writer, s string) error {
    b := []byte(s)
    if err := binary.Write(w, binary.BigEndian, uint32(len(b))); err != nil {
        return err
    }
    if len(b) > 0 {
        _, err := w.Write(b)
        return err
    }
    return nil
}

func writeConstant(w io.Writer, c interface{}) error {
    switch v := c.(type) {
    case nil:
        return binary.Write(w, binary.BigEndian, TagNone)
    case int:
        if err := binary.Write(w, binary.BigEndian, TagInt); err != nil {
            return err
        }
        return binary.Write(w, binary.BigEndian, int64(v))
    case int64:
        if err := binary.Write(w, binary.BigEndian, TagInt); err != nil {
            return err
        }
        return binary.Write(w, binary.BigEndian, v)
    case int32:
        if err := binary.Write(w, binary.BigEndian, TagInt); err != nil {
            return err
        }
        return binary.Write(w, binary.BigEndian, int64(v))
    case float64:
        if err := binary.Write(w, binary.BigEndian, TagFloat); err != nil {
            return err
        }
        bits := math.Float64bits(v)
        return binary.Write(w, binary.BigEndian, bits)
    case bool:
        if err := binary.Write(w, binary.BigEndian, TagBool); err != nil {
            return err
        }
        b := byte(0)
        if v {
            b = 1
        }
        return binary.Write(w, binary.BigEndian, b)
    case string:
        if err := binary.Write(w, binary.BigEndian, TagString); err != nil {
            return err
        }
        return writeString(w, v)
    case []byte:
        if err := binary.Write(w, binary.BigEndian, TagBytes); err != nil {
            return err
        }
        if err := binary.Write(w, binary.BigEndian, uint32(len(v))); err != nil {
            return err
        }
        if len(v) > 0 {
            _, err := w.Write(v)
            return err
        }
        return nil
    case *CompiledFunction:
        if err := binary.Write(w, binary.BigEndian, TagCompiledFn); err != nil {
            return err
        }
        return writeCompiledFunction(w, v)
    case []interface{}:
        if err := binary.Write(w, binary.BigEndian, TagTuple); err != nil {
            return err
        }
        if err := binary.Write(w, binary.BigEndian, uint32(len(v))); err != nil {
            return err
        }
        for _, el := range v {
            if err := writeConstant(w, el); err != nil {
                return err
            }
        }
        return nil
    default:
        if err := binary.Write(w, binary.BigEndian, TagString); err != nil {
            return err
        }
        return writeString(w, fmt.Sprintf("%v", v))
    }
}

const (
    MaxInstructionsLen = 32 * 1024 * 1024 // 32MB max instructions
    MaxStringLen       = 16 * 1024 * 1024 // 16MB max single string
    MaxConstantsLen    = 1000000          // 1M constants max
    MaxNamesLen        = 1000000          // 1M names max
    MaxParamsCount     = 65536            // 64k parameters max
    MaxLocalsCount     = 1000000          // 1M locals max
    MaxStackDepth      = 65536            // 64k max evaluation stack depth
    MaxRecursionDepth  = 128              // 128 max nested CompiledFunctions
)

// Deserialize reads binary .aethc data and reconstructs a CompiledFunction.
func Deserialize(data []byte) (res *CompiledFunction, err error) {
    defer func() {
        if r := recover(); r != nil {
            res = nil
            err = fmt.Errorf("malformed bytecode: %v", r)
        }
    }()

    r := bytes.NewReader(data)

    var magic [4]byte
    if _, err := io.ReadFull(r, magic[:]); err != nil {
        return nil, fmt.Errorf("invalid .aethc file: %w", err)
    }
    if magic != Magic {
        return nil, fmt.Errorf("invalid magic header: %s (expected AETH)", string(magic[:]))
    }

    var version uint16
    if err := binary.Read(r, binary.BigEndian, &version); err != nil {
        return nil, err
    }
    if version != Version {
        return nil, fmt.Errorf("unsupported .aethc bytecode version %d (supported: %d)", version, Version)
    }

    var timestamp uint64
    if err := binary.Read(r, binary.BigEndian, &timestamp); err != nil {
        return nil, err
    }

    var flags uint32
    if err := binary.Read(r, binary.BigEndian, &flags); err != nil {
        return nil, err
    }

    cf, err := readCompiledFunction(r, 0)
    if err != nil {
        return nil, err
    }

    if err := ValidateInstructions(cf.Instructions, cf.NumLocals, len(cf.Constants), len(cf.Names)); err != nil {
        return nil, err
    }

    return cf, nil
}

func readCompiledFunction(r io.Reader, depth int) (*CompiledFunction, error) {
    if depth > MaxRecursionDepth {
        return nil, fmt.Errorf("compiled function nesting depth exceeds limit %d", MaxRecursionDepth)
    }

    cf := &CompiledFunction{}

    var err error
    if cf.Name, err = readString(r); err != nil {
        return nil, err
    }
    if cf.Doc, err = readString(r); err != nil {
        return nil, err
    }
    if cf.Filename, err = readString(r); err != nil {
        return nil, err
    }

    var firstLine, numLocals, numParams, defaultCount int32
    if err := binary.Read(r, binary.BigEndian, &firstLine); err != nil {
        return nil, err
    }
    cf.FirstLine = int(firstLine)

    if err := binary.Read(r, binary.BigEndian, &numLocals); err != nil {
        return nil, err
    }
    if numLocals < 0 || numLocals > MaxLocalsCount {
        return nil, fmt.Errorf("numLocals %d exceeds bounds [0, %d]", numLocals, MaxLocalsCount)
    }
    cf.NumLocals = int(numLocals)

    if err := binary.Read(r, binary.BigEndian, &numParams); err != nil {
        return nil, err
    }
    if numParams < 0 || numParams > MaxParamsCount {
        return nil, fmt.Errorf("numParams %d exceeds bounds [0, %d]", numParams, MaxParamsCount)
    }
    cf.NumParameters = int(numParams)

    if err := binary.Read(r, binary.BigEndian, &defaultCount); err != nil {
        return nil, err
    }
    if defaultCount < 0 || defaultCount > MaxParamsCount {
        return nil, fmt.Errorf("defaultCount %d exceeds bounds [0, %d]", defaultCount, MaxParamsCount)
    }
    cf.DefaultCount = int(defaultCount)

    var isGenByte byte
    if err := binary.Read(r, binary.BigEndian, &isGenByte); err != nil {
        return nil, err
    }
    cf.IsGenerator = (isGenByte != 0)

    if cf.VarArg, err = readString(r); err != nil {
        return nil, err
    }
    if cf.KwArg, err = readString(r); err != nil {
        return nil, err
    }

    var paramCount uint32
    if err := binary.Read(r, binary.BigEndian, &paramCount); err != nil {
        return nil, err
    }
    if paramCount > MaxParamsCount {
        return nil, fmt.Errorf("paramCount %d exceeds bounds [0, %d]", paramCount, MaxParamsCount)
    }
    cf.ParamNames = make([]string, paramCount)
    for i := uint32(0); i < paramCount; i++ {
        p, err := readString(r)
        if err != nil {
            return nil, err
        }
        cf.ParamNames[i] = p
    }

    var insLen uint32
    if err := binary.Read(r, binary.BigEndian, &insLen); err != nil {
        return nil, err
    }
    if insLen > MaxInstructionsLen {
        return nil, fmt.Errorf("instructions length %d exceeds maximum %d", insLen, MaxInstructionsLen)
    }
    cf.Instructions = make(Instructions, insLen)
    if insLen > 0 {
        if _, err := io.ReadFull(r, cf.Instructions); err != nil {
            return nil, err
        }
    }

    return cf, nil
}

func readString(r io.Reader) (string, error) {
    var length uint32
    if err := binary.Read(r, binary.BigEndian, &length); err != nil {
        return "", err
    }
    if length > MaxStringLen {
        return "", fmt.Errorf("string length %d exceeds maximum %d", length, MaxStringLen)
    }
    if length == 0 {
        return "", nil
    }
    b := make([]byte, length)
    if _, err := io.ReadFull(r, b); err != nil {
        return "", err
    }
    return string(b), nil
}

// DeserializeBytecode decodes binary .aethc format into instructions, constants, and names.
func DeserializeBytecode(data []byte) (res *SerializedBytecode, err error) {
    defer func() {
        if r := recover(); r != nil {
            res = nil
            err = fmt.Errorf("malformed bytecode: %v", r)
        }
    }()

    r := bytes.NewReader(data)

    var magic [4]byte
    if _, err := io.ReadFull(r, magic[:]); err != nil {
        return nil, fmt.Errorf("invalid .aethc file: %w", err)
    }
    if magic != Magic {
        return nil, fmt.Errorf("invalid magic header: %s (expected AETH)", string(magic[:]))
    }

    var version uint16
    if err := binary.Read(r, binary.BigEndian, &version); err != nil {
        return nil, err
    }
    if version != Version {
        return nil, fmt.Errorf("unsupported .aethc bytecode version %d (supported: %d)", version, Version)
    }

    var timestamp uint64
    if err := binary.Read(r, binary.BigEndian, &timestamp); err != nil {
        return nil, err
    }

    var flags uint32
    if err := binary.Read(r, binary.BigEndian, &flags); err != nil {
        return nil, err
    }

    var insLen uint32
    if err := binary.Read(r, binary.BigEndian, &insLen); err != nil {
        return nil, err
    }
    if insLen > MaxInstructionsLen {
        return nil, fmt.Errorf("instructions length %d exceeds maximum %d", insLen, MaxInstructionsLen)
    }
    ins := make(Instructions, insLen)
    if insLen > 0 {
        if _, err := io.ReadFull(r, ins); err != nil {
            return nil, err
        }
    }

    var namesLen uint32
    if err := binary.Read(r, binary.BigEndian, &namesLen); err != nil {
        return nil, err
    }
    if namesLen > MaxNamesLen {
        return nil, fmt.Errorf("names count %d exceeds maximum %d", namesLen, MaxNamesLen)
    }
    names := make([]string, namesLen)
    for i := uint32(0); i < namesLen; i++ {
        n, err := readString(r)
        if err != nil {
            return nil, err
        }
        names[i] = n
    }

    var constsLen uint32
    if err := binary.Read(r, binary.BigEndian, &constsLen); err != nil {
        return nil, err
    }
    if constsLen > MaxConstantsLen {
        return nil, fmt.Errorf("constants count %d exceeds maximum %d", constsLen, MaxConstantsLen)
    }
    constants := make([]interface{}, constsLen)
    for i := uint32(0); i < constsLen; i++ {
        c, err := readConstant(r, 0)
        if err != nil {
            return nil, err
        }
        constants[i] = c
    }

    if err := ValidateInstructions(ins, 0, len(constants), len(names)); err != nil {
        return nil, err
    }

    return &SerializedBytecode{
        Version:      version,
        Timestamp:    timestamp,
        Flags:        flags,
        Instructions: ins,
        Constants:    constants,
        Names:        names,
    }, nil
}

func readConstant(r io.Reader, depth int) (interface{}, error) {
    if depth > MaxRecursionDepth {
        return nil, fmt.Errorf("constant nesting depth exceeds limit %d", MaxRecursionDepth)
    }

    var tag byte
    if err := binary.Read(r, binary.BigEndian, &tag); err != nil {
        return nil, err
    }
    switch tag {
    case TagNone:
        return nil, nil
    case TagInt:
        var v int64
        if err := binary.Read(r, binary.BigEndian, &v); err != nil {
            return nil, err
        }
        return v, nil
    case TagFloat:
        var bits uint64
        if err := binary.Read(r, binary.BigEndian, &bits); err != nil {
            return nil, err
        }
        return math.Float64frombits(bits), nil
    case TagBool:
        var b byte
        if err := binary.Read(r, binary.BigEndian, &b); err != nil {
            return nil, err
        }
        return (b != 0), nil
    case TagString:
        return readString(r)
    case TagBytes:
        var length uint32
        if err := binary.Read(r, binary.BigEndian, &length); err != nil {
            return nil, err
        }
        if length > MaxStringLen {
            return nil, fmt.Errorf("bytes constant length %d exceeds maximum %d", length, MaxStringLen)
        }
        buf := make([]byte, length)
        if length > 0 {
            if _, err := io.ReadFull(r, buf); err != nil {
                return nil, err
            }
        }
        return buf, nil
    case TagCompiledFn:
        cf, err := readCompiledFunction(r, depth+1)
        if err != nil {
            return nil, err
        }
        if err := ValidateInstructions(cf.Instructions, cf.NumLocals, len(cf.Constants), len(cf.Names)); err != nil {
            return nil, err
        }
        return cf, nil
    case TagTuple:
        var length uint32
        if err := binary.Read(r, binary.BigEndian, &length); err != nil {
            return nil, err
        }
        if length > MaxConstantsLen {
            return nil, fmt.Errorf("tuple length %d exceeds maximum %d", length, MaxConstantsLen)
        }
        items := make([]interface{}, length)
        for i := uint32(0); i < length; i++ {
            el, err := readConstant(r, depth+1)
            if err != nil {
                return nil, err
            }
            items[i] = el
        }
        return items, nil
    default:
        return nil, fmt.Errorf("unknown constant tag %d", tag)
    }
}

// ValidateInstructions inspects instructions for bound correctness, opcode validity, and stack safety.
func ValidateInstructions(ins Instructions, numLocals int, numConstants int, numNames int) error {
    insLen := len(ins)
    if insLen == 0 {
        return nil
    }

    stackDepth := 0
    ip := 0

    for ip < insLen {
        opByte := ins[ip]
        def, err := Lookup(opByte)
        if err != nil {
            return fmt.Errorf("invalid opcode 0x%02x at offset %d: %w", opByte, ip, err)
        }

        needed := 1
        for _, w := range def.OperandWidths {
            needed += w
        }
        if ip+needed > insLen {
            return fmt.Errorf("truncated instruction %s at offset %d: expected %d bytes, got %d", def.Name, ip, needed, insLen-ip)
        }

        op := Opcode(opByte)
        operands := make([]int, len(def.OperandWidths))
        offset := ip + 1
        for i, w := range def.OperandWidths {
            switch w {
            case 1:
                operands[i] = int(ins[offset])
            case 2:
                operands[i] = int(binary.BigEndian.Uint16(ins[offset:]))
            case 4:
                operands[i] = int(binary.BigEndian.Uint32(ins[offset:]))
            }
            offset += w
        }

        switch op {
        case OpConstant:
            constIdx := operands[0]
            if constIdx < 0 || (numConstants > 0 && constIdx >= numConstants) {
                return fmt.Errorf("constant index %d out of bounds at offset %d (total: %d)", constIdx, ip, numConstants)
            }
        case OpGetGlobal, OpSetGlobal, OpImport:
            nameIdx := operands[0]
            if nameIdx < 0 || (numNames > 0 && nameIdx >= numNames) {
                return fmt.Errorf("name index %d out of bounds at offset %d (total: %d)", nameIdx, ip, numNames)
            }
        case OpGetLocal, OpSetLocal:
            localIdx := operands[0]
            if localIdx < 0 || (numLocals > 0 && localIdx >= numLocals) {
                return fmt.Errorf("local index %d out of bounds at offset %d (total: %d)", localIdx, ip, numLocals)
            }
        case OpJump, OpJumpIfFalse, OpJumpIfTrue, OpJumpIfFalseOrPop, OpJumpIfTrueOrPop, OpForIter, OpSetupExcept, OpSetupWith:
            target := operands[0]
            if target < 0 || target > insLen {
                return fmt.Errorf("jump target %d out of instruction bounds [0, %d] at offset %d", target, insLen, ip)
            }
        }

        stackDelta, minStackRequired := getStackEffect(op, operands)
        if stackDepth < minStackRequired {
            return fmt.Errorf("stack underflow executing %s at offset %d (depth %d, required %d)", def.Name, ip, stackDepth, minStackRequired)
        }

        stackDepth += stackDelta
        if stackDepth < 0 {
            return fmt.Errorf("stack underflow executing %s at offset %d (new depth %d)", def.Name, ip, stackDepth)
        }
        if stackDepth > MaxStackDepth {
            return fmt.Errorf("stack depth %d exceeds limit %d at offset %d", stackDepth, MaxStackDepth, ip)
        }

        ip += needed
    }

    return nil
}

func getStackEffect(op Opcode, operands []int) (delta int, minRequired int) {
    switch op {
    case OpConstant, OpTrue, OpFalse, OpNone, OpGetGlobal, OpGetLocal, OpGetFree, OpGetBuiltin, OpImport, OpEllipsis, OpLoadClosure:
        return 1, 0

    case OpPop, OpReturnValue, OpRaise, OpDeleteAttr, OpAssert:
        return -1, 1

    case OpDup:
        return 1, 1

    case OpRot2:
        return 0, 2

    case OpRot3:
        return 0, 3

    case OpAdd, OpSub, OpMul, OpDiv, OpFloorDiv, OpMod, OpPow,
        OpBitAnd, OpBitOr, OpBitXor, OpLShift, OpRShift,
        OpEqual, OpNotEqual, OpLessThan, OpGreaterThan, OpLessEqual, OpGreaterEqual,
        OpIn, OpNotIn, OpIs, OpIsNot, OpGetIndex:
        return -1, 2

    case OpBitNot, OpMinus, OpPlus, OpNot, OpGetIter, OpYield:
        return 0, 1

    case OpSetGlobal, OpSetLocal, OpSetFree, OpListAppend:
        return -1, 1

    case OpSetAttr, OpDeleteIndex, OpRaiseFrom:
        return -2, 2

    case OpSetIndex:
        return -3, 3

    case OpGetSlice:
        return -2, 3

    case OpSetSlice:
        return -4, 4

    case OpGetAttr:
        return 0, 1

    case OpCall:
        numArgs := 0
        numKwargs := 0
        if len(operands) > 0 {
            numArgs = operands[0]
        }
        if len(operands) > 1 {
            numKwargs = operands[1]
        }
        req := 1 + numArgs + 2*numKwargs
        return -(numArgs + 2*numKwargs), req

    case OpCallMethod:
        numArgs := 0
        numKwargs := 0
        if len(operands) > 0 {
            numArgs = operands[0]
        }
        if len(operands) > 1 {
            numKwargs = operands[1]
        }
        req := 2 + numArgs + 2*numKwargs
        return -(1 + numArgs + 2*numKwargs), req

    case OpCallKw:
        numArgs := 0
        numKwargs := 0
        if len(operands) > 0 {
            numArgs = operands[0]
        }
        if len(operands) > 1 {
            numKwargs = operands[1]
        }
        req := 2 + numArgs + 2*numKwargs
        return -(1 + numArgs + 2*numKwargs), req

    case OpCallStar:
        return -2, 3

    case OpReturnNone, OpHalt, OpBreakpoint, OpAwait, OpPopExcept, OpPopBlock, OpWithCleanup, OpDeleteName:
        return 0, 0

    case OpClosure:
        numFree := 0
        if len(operands) > 1 {
            numFree = operands[1]
        }
        return 1 - numFree, numFree

    case OpMakeGenerator:
        numFree := 0
        if len(operands) > 1 {
            numFree = operands[1]
        }
        return 1 - numFree, numFree

    case OpMakeClass:
        numBases := 0
        numMethods := 0
        if len(operands) > 1 {
            numBases = operands[1]
        }
        if len(operands) > 2 {
            numMethods = operands[2]
        }
        req := numBases + 2*numMethods
        return 1 - req, req

    case OpForIter:
        return 1, 0

    case OpDictAdd:
        return -2, 2

    case OpUnpackSequence:
        count := 1
        if len(operands) > 0 {
            count = operands[0]
        }
        return count - 1, 1

    case OpUnpackRest:
        before := 0
        after := 0
        if len(operands) > 0 {
            before = operands[0]
        }
        if len(operands) > 1 {
            after = operands[1]
        }
        return before + after, 1

    case OpBuildList, OpBuildTuple, OpBuildSet, OpBuildString:
        count := 0
        if len(operands) > 0 {
            count = operands[0]
        }
        return 1 - count, count

    case OpBuildDict, OpMakeKwargs:
        count := 0
        if len(operands) > 0 {
            count = operands[0]
        }
        return 1 - 2*count, 2 * count

    case OpGoSpawn:
        numArgs := 0
        if len(operands) > 0 {
            numArgs = operands[0]
        }
        return -(1 + numArgs), 1 + numArgs

    case OpJumpIfFalse, OpJumpIfTrue:
        return -1, 1

    case OpJumpIfFalseOrPop, OpJumpIfTrueOrPop:
        return 0, 1

    case OpJump, OpSetupExcept, OpSetupWith, OpMakeClassMethod, OpMakeStaticMethod:
        return 0, 0

    case OpMakeProperty:
        return 0, 1

    default:
        return 0, 0
    }
}

// SaveAethc writes compiled bytecode into a .aethc file on disk.
func SaveAethc(path string, cf *CompiledFunction) error {
    data, err := Serialize(cf)
    if err != nil {
        return err
    }
    return os.WriteFile(path, data, 0644)
}

// LoadAethc loads and parses a .aethc file from disk.
func LoadAethc(path string) (*CompiledFunction, error) {
    data, err := os.ReadFile(path)
    if err != nil {
        return nil, err
    }
    return Deserialize(data)
}

// SaveBytecode writes compiled instructions, constants, and names into .aethc format on disk.
func SaveBytecode(path string, ins Instructions, constants []interface{}, names []string) error {
    data, err := SerializeBytecode(ins, constants, names)
    if err != nil {
        return err
    }
    return os.WriteFile(path, data, 0644)
}

// LoadBytecode reads and deserializes a .aethc file from disk.
func LoadBytecode(path string) (*SerializedBytecode, error) {
    data, err := os.ReadFile(path)
    if err != nil {
        return nil, err
    }
    return DeserializeBytecode(data)
}
