package vm

import (
	"sync"
	"testing"

	"aethium/pkg/bytecode"
)

func TestVMStackSafetyAndMalformedBytecode(t *testing.T) {
	// Empty instructions
	bc := &Bytecode{
		Instructions: bytecode.Instructions{},
		Constants:    nil,
		Names:        nil,
	}
	v := New(bc)
	err := v.Run()
	if err != nil {
		t.Fatalf("empty bytecode should complete cleanly, got: %v", err)
	}

	// Stack underflow test (OpAdd on empty stack)
	underflowBC := &Bytecode{
		Instructions: bytecode.Instructions{byte(bytecode.OpAdd)},
		Constants:    nil,
		Names:        nil,
	}
	vUnderflow := New(underflowBC)
	err = vUnderflow.Run()
	if err == nil {
		t.Fatalf("expected error on stack underflow")
	}

	// Stack overflow test
	var overflowIns bytecode.Instructions
	for i := 0; i < StackSize+10; i++ {
		overflowIns = append(overflowIns, bytecode.Make(bytecode.OpConstant, 0)...)
	}
	vOverflow := New(&Bytecode{
		Instructions: overflowIns,
		Constants:    []interface{}{int64(1)},
		Names:        nil,
	})
	err = vOverflow.Run()
	if err == nil {
		t.Fatalf("expected error on stack overflow")
	}
}

func TestVMResourceLimits(t *testing.T) {
	// Instruction limit
	loopIns := bytecode.Instructions{}
	loopIns = append(loopIns, bytecode.Make(bytecode.OpConstant, 0)...)
	loopIns = append(loopIns, bytecode.Make(bytecode.OpJump, 0)...) // infinite loop

	v := New(&Bytecode{
		Instructions: loopIns,
		Constants:    []interface{}{int64(1)},
		Names:        nil,
	})
	v.MaxInstructions = 100
	err := v.Run()
	if err == nil {
		t.Fatalf("expected instruction limit error")
	}
}

func TestVMConcurrencyChannels(t *testing.T) {
	ch := NewChannel(10)
	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			ch.Send(IntValue(i))
		}
		ch.Close()
	}()

	received := 0
	go func() {
		defer wg.Done()
		for {
			v, ok := ch.Recv()
			if !ok {
				break
			}
			if v != nil {
				received++
			}
		}
	}()

	wg.Wait()
	if received != 50 {
		t.Fatalf("expected 50 items received, got %d", received)
	}
}

func BenchmarkVMStackPushPop(b *testing.B) {
	v := New(&Bytecode{})
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v.push(IntValue(i))
		_ = v.pop()
	}
}

func BenchmarkVMChannelThroughput(b *testing.B) {
	ch := NewChannel(100)
	done := make(chan bool)

	go func() {
		for {
			_, ok := ch.Recv()
			if !ok {
				break
			}
		}
		done <- true
	}()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ch.Send(IntValue(i))
	}
	ch.Close()
	<-done
}
