package bytecode

import (
    "testing"
)

func TestBytecodeInstructionsAndSerialization(t *testing.T) {
    ins0 := Make(OpConstant, 0)
    ins1 := Make(OpConstant, 1)
    ins2 := Make(OpAdd)
    ins3 := Make(OpHalt)

    concat := Instructions{}
    concat = append(concat, ins0...)
    concat = append(concat, ins1...)
    concat = append(concat, ins2...)
    concat = append(concat, ins3...)

    if len(concat) == 0 {
        t.Fatalf("expected non-empty instructions")
    }

    str := concat.String()
    if str == "" {
        t.Fatalf("expected non-empty instruction string")
    }

    constants := []interface{}{int64(42), "hello"}
    names := []string{"foo", "bar"}

    serialized, err := SerializeBytecode(concat, constants, names)
    if err != nil {
        t.Fatalf("serialization error: %v", err)
    }

    deserialized, err := DeserializeBytecode(serialized)
    if err != nil {
        t.Fatalf("deserialization error: %v", err)
    }

    if len(deserialized.Instructions) != len(concat) {
        t.Errorf("instructions length mismatch: %d vs %d", len(deserialized.Instructions), len(concat))
    }
    if len(deserialized.Constants) != len(constants) {
        t.Errorf("constants length mismatch: %d vs %d", len(deserialized.Constants), len(constants))
    }
    if len(deserialized.Names) != len(names) {
        t.Errorf("names length mismatch: %d vs %d", len(deserialized.Names), len(names))
    }
}

func TestBytecodeValidationRejections(t *testing.T) {
    t.Run("RejectInvalidOpcode", func(t *testing.T) {
        ins := Instructions{0xFF, 0x00}
        err := ValidateInstructions(ins, 0, 1, 1)
        if err == nil {
            t.Fatalf("expected invalid opcode to be rejected, got nil")
        }
    })

    t.Run("RejectTruncatedInstruction", func(t *testing.T) {
        ins := Instructions{byte(OpConstant), 0x01} // Missing 1 byte of 2-byte operand
        err := ValidateInstructions(ins, 0, 1, 1)
        if err == nil {
            t.Fatalf("expected truncated instruction to be rejected")
        }
    })

    t.Run("RejectStackUnderflow", func(t *testing.T) {
        ins := Make(OpAdd) // Requires 2 operands on stack, but stack depth is 0
        err := ValidateInstructions(ins, 0, 1, 1)
        if err == nil {
            t.Fatalf("expected stack underflow to be rejected")
        }
    })

    t.Run("RejectOutOfBoundsConstantIndex", func(t *testing.T) {
        ins := Make(OpConstant, 999)
        err := ValidateInstructions(ins, 0, 2, 1) // only 2 constants available
        if err == nil {
            t.Fatalf("expected out of bounds constant index to be rejected")
        }
    })

    t.Run("RejectOutOfBoundsJumpTarget", func(t *testing.T) {
        ins := append(Make(OpTrue), Make(OpJumpIfFalse, 9999)...)
        err := ValidateInstructions(ins, 0, 1, 1)
        if err == nil {
            t.Fatalf("expected out of bounds jump target to be rejected")
        }
    })

    t.Run("RejectCorruptMagicHeaderWithoutPanic", func(t *testing.T) {
        corrupt := []byte("CORRUPT_BYTES_DATA")
        _, err := Deserialize(corrupt)
        if err == nil {
            t.Fatalf("expected corrupt data to fail deserialization")
        }
        _, err = DeserializeBytecode(corrupt)
        if err == nil {
            t.Fatalf("expected corrupt data to fail deserialization")
        }
    })
}
