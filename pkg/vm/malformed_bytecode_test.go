package vm_test

import (
	"testing"

	"aethium/pkg/bytecode"
	"aethium/pkg/vm"
)

func TestMalformedBytecodeHandling(t *testing.T) {
	tests := []struct {
		name string
		bc   *vm.Bytecode
	}{
		{
			name: "out of range constant index",
			bc: &vm.Bytecode{
				Instructions: bytecode.Make(bytecode.OpConstant, 999),
				Constants:    []interface{}{int64(1)},
			},
		},
		{
			name: "out of range jump target beyond instructions",
			bc: &vm.Bytecode{
				Instructions: bytecode.Make(bytecode.OpJump, 50000),
				Constants:    []interface{}{},
			},
		},
		{
			name: "negative jump target",
			bc: &vm.Bytecode{
				Instructions: []byte{byte(bytecode.OpJump), 0xFF, 0xFF, 0xFF, 0x00},
				Constants:    []interface{}{},
			},
		},
		{
			name: "unknown opcode",
			bc: &vm.Bytecode{
				Instructions: []byte{255, 254, 253},
				Constants:    []interface{}{},
			},
		},
		{
			name: "truncated opcode operands",
			bc: &vm.Bytecode{
				Instructions: []byte{byte(bytecode.OpConstant), 0x00}, // missing 2nd byte
				Constants:    []interface{}{int64(42)},
			},
		},
		{
			name: "out of range local index",
			bc: &vm.Bytecode{
				Instructions: bytecode.Make(bytecode.OpGetLocal, 999),
				Constants:    []interface{}{},
			},
		},
		{
			name: "out of range global index",
			bc: &vm.Bytecode{
				Instructions: bytecode.Make(bytecode.OpGetGlobal, 999),
				Constants:    []interface{}{},
				Names:        []string{"foo"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			machine := vm.New(tt.bc)
			err := machine.Run()
			if err == nil {
				t.Fatalf("expected error for malformed bytecode, but got nil")
			}
		})
	}
}
