// Package profiler implements a sampling-free instruction profiler for Aethium.
//
// It installs itself as a vm.DebugHook and counts executed instructions per
// function, which is enough to find hot functions without perturbing the
// program's semantics.
package profiler

import (
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"aethium/pkg/bytecode"
	"aethium/pkg/vm"
)

// Entry is the accumulated cost of one function.
type Entry struct {
	Name         string
	Instructions uint64
	Lines        map[int]uint64
}

// Profiler counts instructions per function.
type Profiler struct {
	entries map[string]*Entry
	start   time.Time
	elapsed time.Duration
	total   uint64
}

// New creates an empty profiler.
func New() *Profiler {
	return &Profiler{entries: map[string]*Entry{}}
}

// Start marks the beginning of the measured region.
func (p *Profiler) Start() {
	p.start = time.Now()
}

// Stop records the elapsed wall time.
func (p *Profiler) Stop() {
	if !p.start.IsZero() {
		p.elapsed = time.Since(p.start)
	}
}

// BeforeInstruction implements vm.DebugHook.
func (p *Profiler) BeforeInstruction(_ *vm.VM, fn *bytecode.CompiledFunction, ip int) (vm.DebugAction, error) {
	if fn == nil {
		return vm.DebugContinue, nil
	}
	name := fn.Name
	if name == "" {
		name = "<module>"
	}
	e := p.entries[name]
	if e == nil {
		e = &Entry{Name: name, Lines: map[int]uint64{}}
		p.entries[name] = e
	}
	e.Instructions++
	p.total++
	if line, ok := fn.LineTable[ip]; ok {
		e.Lines[line]++
	}
	return vm.DebugContinue, nil
}

// Total returns the total number of instructions executed.
func (p *Profiler) Total() uint64 { return p.total }

// Elapsed returns the measured wall time.
func (p *Profiler) Elapsed() time.Duration { return p.elapsed }

// Entries returns the per-function results sorted by instruction count.
func (p *Profiler) Entries() []Entry {
	out := make([]Entry, 0, len(p.entries))
	for _, e := range p.entries {
		out = append(out, *e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Instructions != out[j].Instructions {
			return out[i].Instructions > out[j].Instructions
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// Report renders a human-readable profile.
func (p *Profiler) Report(w io.Writer) {
	entries := p.Entries()
	fmt.Fprintf(w, "Profile: %d instructions in %s\n", p.total, p.elapsed.Round(time.Microsecond))
	if p.total == 0 {
		fmt.Fprintln(w, "  (no instructions executed)")
		return
	}
	fmt.Fprintf(w, "  %-28s %12s %8s\n", "FUNCTION", "INSTRUCTIONS", "SHARE")
	fmt.Fprintf(w, "  %s\n", strings.Repeat("-", 50))
	for _, e := range entries {
		share := float64(e.Instructions) / float64(p.total) * 100
		fmt.Fprintf(w, "  %-28s %12d %7.1f%%\n", truncate(e.Name, 28), e.Instructions, share)
	}

	// Hottest source line of the hottest function.
	if len(entries) > 0 && len(entries[0].Lines) > 0 {
		hotLine, hotCount := 0, uint64(0)
		for line, n := range entries[0].Lines {
			if n > hotCount || (n == hotCount && line < hotLine) {
				hotLine, hotCount = line, n
			}
		}
		if hotLine > 0 {
			fmt.Fprintf(w, "\nHottest line: %s:%d (%d instructions)\n", entries[0].Name, hotLine, hotCount)
		}
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	if n <= 3 {
		return s[:n]
	}
	return s[:n-3] + "..."
}
