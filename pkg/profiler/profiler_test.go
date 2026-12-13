package profiler

import (
	"bytes"
	"strings"
	"testing"

	"aethium/pkg/bytecode"
	"aethium/pkg/vm"
)

func TestProfilerCountsPerFunction(t *testing.T) {
	p := New()
	fn := &bytecode.CompiledFunction{Name: "hot", LineTable: map[int]int{0: 1, 1: 2}}
	for i := 0; i < 5; i++ {
		p.BeforeInstruction(nil, fn, 0)
	}
	p.BeforeInstruction(nil, fn, 1)
	p.BeforeInstruction(nil, &bytecode.CompiledFunction{Name: "cold"}, 0)

	if p.Total() != 7 {
		t.Fatalf("total = %d, want 7", p.Total())
	}
	entries := p.Entries()
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(entries))
	}
	if entries[0].Name != "hot" || entries[0].Instructions != 6 {
		t.Fatalf("expected hot=6 first, got %+v", entries[0])
	}
	if entries[0].Lines[1] != 5 || entries[0].Lines[2] != 1 {
		t.Fatalf("line counts wrong: %+v", entries[0].Lines)
	}
}

func TestProfilerHandlesNilFunction(t *testing.T) {
	p := New()
	if _, err := p.BeforeInstruction(nil, nil, 0); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if p.Total() != 0 {
		t.Fatalf("nil function should not be counted, total = %d", p.Total())
	}
}

func TestProfilerReport(t *testing.T) {
	p := New()
	p.Start()
	fn := &bytecode.CompiledFunction{Name: "work", LineTable: map[int]int{0: 3}}
	for i := 0; i < 10; i++ {
		p.BeforeInstruction(nil, fn, 0)
	}
	p.Stop()

	var buf bytes.Buffer
	p.Report(&buf)
	out := buf.String()
	for _, want := range []string{"Profile:", "FUNCTION", "work", "100.0%", "Hottest line: work:3"} {
		if !strings.Contains(out, want) {
			t.Errorf("report missing %q:\n%s", want, out)
		}
	}
}

func TestProfilerEmptyReport(t *testing.T) {
	p := New()
	var buf bytes.Buffer
	p.Report(&buf)
	if !strings.Contains(buf.String(), "no instructions executed") {
		t.Fatalf("expected empty-profile notice:\n%s", buf.String())
	}
}

func TestTruncate(t *testing.T) {
	if got := truncate("short", 10); got != "short" {
		t.Errorf("got %q", got)
	}
	if got := truncate("abcdefghij", 5); got != "ab..." {
		t.Errorf("got %q", got)
	}
}

// Ensure the profiler satisfies the VM hook contract.
var _ vm.DebugHook = (*Profiler)(nil)
