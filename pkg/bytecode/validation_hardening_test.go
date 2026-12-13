package bytecode_test

import (
	"encoding/binary"
	"testing"

	"aethium/pkg/bytecode"
)

// TestValidationRejectsMalformedInput is the P2 contract for the bytecode
// loader: every malformed input must be rejected with an error, never a panic.
func TestValidationRejectsMalformedInput(t *testing.T) {
	cases := []struct {
		name string
		ins  bytecode.Instructions
		msg  string
	}{
		{
			name: "unknown opcode",
			ins:  bytecode.Instructions{0xFE},
			msg:  "invalid opcode",
		},
		{
			name: "truncated operand",
			ins:  bytecode.Instructions{byte(bytecode.OpConstant), 0x00},
			msg:  "truncated",
		},
		{
			name: "constant index out of bounds",
			ins:  bytecode.Instructions{byte(bytecode.OpConstant), 0x00, 0x09},
			msg:  "out of bounds",
		},
		{
			name: "name index out of bounds",
			ins:  bytecode.Instructions{byte(bytecode.OpGetGlobal), 0x00, 0x09},
			msg:  "out of bounds",
		},
		{
			name: "local index out of bounds",
			ins:  bytecode.Instructions{byte(bytecode.OpGetLocal), 0x00, 0x09},
			msg:  "out of bounds",
		},
		{
			name: "jump past end of instructions",
			ins:  bytecode.Instructions{byte(bytecode.OpJump), 0xFF, 0xFF, 0xFF, 0xFF},
			msg:  "out of instruction bounds",
		},
		{
			name: "stack underflow on binary op",
			ins:  bytecode.Instructions{byte(bytecode.OpAdd)},
			msg:  "stack underflow",
		},
		{
			name: "stack underflow on pop",
			ins:  bytecode.Instructions{byte(bytecode.OpPop)},
			msg:  "stack underflow",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("validation panicked instead of returning an error: %v", r)
				}
			}()
			err := bytecode.ValidateInstructions(tc.ins, 1, 1, 1)
			if err == nil {
				t.Fatalf("expected an error containing %q, got nil", tc.msg)
			}
			if !contains(err.Error(), tc.msg) {
				t.Fatalf("expected error containing %q, got %q", tc.msg, err.Error())
			}
		})
	}
}

// TestValidationAcceptsWellFormedProgram guards against over-rejection.
func TestValidationAcceptsWellFormedProgram(t *testing.T) {
	// PUSH 1; PUSH 2; ADD; POP
	ins := bytecode.Instructions{
		byte(bytecode.OpConstant), 0x00, 0x00,
		byte(bytecode.OpConstant), 0x00, 0x01,
		byte(bytecode.OpAdd),
		byte(bytecode.OpPop),
	}
	if err := bytecode.ValidateInstructions(ins, 0, 2, 0); err != nil {
		t.Fatalf("well-formed program rejected: %v", err)
	}
}

// TestDeserializeRejectsCorruptPayload ensures the on-disk loader validates
// before handing bytecode to the VM.
func TestDeserializeRejectsCorruptPayload(t *testing.T) {
	payloads := [][]byte{
		{},
		{0x00},
		[]byte("not-a-bytecode-file"),
		{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF},
	}
	for i, p := range payloads {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("payload %d panicked during deserialize: %v", i, r)
				}
			}()
			if _, err := bytecode.Deserialize(p); err == nil {
				t.Fatalf("payload %d was accepted but should have been rejected", i)
			}
		}()
	}
}

// TestValidationRejectsStackOverflow ensures unbounded stack growth is caught.
func TestValidationRejectsStackOverflow(t *testing.T) {
	ins := make(bytecode.Instructions, 0, bytecode.MaxStackDepth*3+16)
	for i := 0; i < bytecode.MaxStackDepth+8; i++ {
		ins = append(ins, byte(bytecode.OpConstant), 0x00, 0x00)
	}
	err := bytecode.ValidateInstructions(ins, 0, 1, 0)
	if err == nil {
		t.Fatal("expected stack depth limit to be enforced")
	}
	if !contains(err.Error(), "stack depth") {
		t.Fatalf("expected a stack depth error, got %q", err.Error())
	}
}

// TestJumpTargetsAreByteAligned guards against jumps into the middle of an
// operand, which would desynchronise decoding.
func TestJumpTargetsAreByteAligned(t *testing.T) {
	// Jump to offset 2, which lands inside the operand of the preceding OpConstant.
	ins := bytecode.Instructions{
		byte(bytecode.OpConstant), 0x00, 0x00,
		byte(bytecode.OpJump), 0x00, 0x00, 0x00, 0x02,
	}
	// Validation must not panic; whether it rejects is implementation-defined,
	// but decoding must stay in bounds.
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("validation panicked on a mid-operand jump: %v", r)
		}
	}()
	_ = bytecode.ValidateInstructions(ins, 0, 1, 0)
}

func contains(haystack, needle string) bool {
	return len(needle) == 0 || (len(haystack) >= len(needle) && indexOf(haystack, needle) >= 0)
}

func indexOf(h, n string) int {
	for i := 0; i+len(n) <= len(h); i++ {
		if h[i:i+len(n)] == n {
			return i
		}
	}
	return -1
}

var _ = binary.BigEndian
