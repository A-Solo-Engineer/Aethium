package bytecode

import (
    "strings"
    "testing"
)

// TestValidateRejectsMalformedWithoutPanic is the adversarial regression suite
// for bytecode validation. Every case must return an error; none may panic.
// These inputs model a corrupted or hostile .aethc file.
func TestValidateRejectsMalformedWithoutPanic(t *testing.T) {
    cases := []struct {
        name string
        ins  Instructions
        want string
    }{
        {
            name: "truncated constant operand",
            ins:  Instructions{byte(OpConstant), 0x00},
            want: "truncated",
        },
        {
            name: "truncated local operand",
            ins:  Instructions{byte(OpGetLocal), 0x00},
            want: "truncated",
        },
        {
            name: "truncated jump operand",
            ins:  Instructions{byte(OpJump), 0x00, 0x00},
            want: "truncated",
        },
        {
            name: "undefined opcode",
            ins:  Instructions{0xFE},
            want: "undefined",
        },
        {
            name: "constant index out of range",
            ins:  Instructions{byte(OpConstant), 0x00, 0x63},
            want: "constant",
        },
        {
            name: "local index out of range",
            ins:  Instructions{byte(OpGetLocal), 0x00, 0x63},
            want: "local",
        },
        {
            name: "jump target outside program",
            ins:  Instructions{byte(OpJump), 0x00, 0x00, 0x63},
            want: "jump",
        },
        {
            name: "stack underflow on binary op",
            ins:  Instructions{byte(OpAdd)},
            want: "stack",
        },
    }

    for _, tc := range cases {
        tc := tc
        t.Run(tc.name, func(t *testing.T) {
            defer func() {
                if r := recover(); r != nil {
                    t.Fatalf("validation panicked on malformed input: %v", r)
                }
            }()

            err := ValidateInstructions(tc.ins, 1, 1, 1)
            if err == nil {
                t.Fatalf("expected rejection for %q, got nil error", tc.name)
            }
            if tc.want != "" && !strings.Contains(strings.ToLower(err.Error()), tc.want) {
                t.Errorf("error %q does not mention %q", err.Error(), tc.want)
            }
        })
    }
}

// TestValidateAcceptsWellFormedProgram guards against over-rejection: a valid
// program must still pass after the adversarial cases above.
func TestValidateAcceptsWellFormedProgram(t *testing.T) {
    ins := Make(OpConstant, 0)
    ins = append(ins, Make(OpConstant, 1)...)
    ins = append(ins, Make(OpAdd)...)
    ins = append(ins, Make(OpReturnValue)...)

    if err := ValidateInstructions(ins, 0, 2, 0); err != nil {
        t.Fatalf("well-formed program rejected: %v", err)
    }
}

// TestValidateEveryOpcodeByteDoesNotPanic exhaustively feeds every possible
// opcode byte, alone and with trailing operand bytes, through validation.
// This is the cheap deterministic complement to the fuzz target.
func TestValidateEveryOpcodeByteDoesNotPanic(t *testing.T) {
    for b := 0; b < 256; b++ {
        for _, tail := range [][]byte{
            nil,
            {0x00},
            {0x00, 0x00},
            {0x00, 0x00, 0x00},
            {0xFF, 0xFF, 0xFF, 0xFF},
        } {
            ins := append(Instructions{byte(b)}, tail...)
            func() {
                defer func() {
                    if r := recover(); r != nil {
                        t.Fatalf("panic validating opcode 0x%02X with %d operand bytes: %v", b, len(tail), r)
                    }
                }()
                _ = ValidateInstructions(ins, 2, 2, 2)
            }()
        }
    }
}
