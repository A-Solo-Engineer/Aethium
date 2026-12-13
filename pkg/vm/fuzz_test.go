package vm

import (
    "testing"

    "aethium/pkg/bytecode"
)

func FuzzVM(f *testing.F) {
    // Seed 1: Simple addition
    ins1 := append(bytecode.Make(bytecode.OpConstant, 0), append(bytecode.Make(bytecode.OpConstant, 1), append(bytecode.Make(bytecode.OpAdd), bytecode.Make(bytecode.OpHalt)...)...)...)
    f.Add([]byte(ins1))

    // Seed 2: Empty
    f.Add([]byte{})

    // Seed 3: Return None
    f.Add([]byte{byte(bytecode.OpNone), byte(bytecode.OpReturnValue)})

    f.Fuzz(func(t *testing.T, data []byte) {
        defer func() {
            if r := recover(); r != nil {
                t.Fatalf("panic in VM for instruction stream: %v", r)
            }
        }()

        // Validate first through bytecode validator
        ins := bytecode.Instructions(data)
        constants := []interface{}{int64(10), int64(20)}
        names := []string{"foo"}
        if err := bytecode.ValidateInstructions(ins, 10, len(constants), len(names)); err != nil {
            return
        }

        bc := &Bytecode{
            Instructions: ins,
            Constants:    constants,
            Names:        names,
        }
        v := New(bc)
        v.MaxInstructions = 10000
        _ = v.Run()
    })
}
