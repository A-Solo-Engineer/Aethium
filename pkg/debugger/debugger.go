// Package debugger implements a source-level debugger for Aethium: line
// breakpoints, single stepping, and inspection of globals and locals.
package debugger

import (
	"bufio"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"aethium/pkg/bytecode"
	"aethium/pkg/vm"
)

// Mode is the debugger's stepping state.
type Mode int

const (
	// ModeRun continues until the next breakpoint.
	ModeRun Mode = iota
	// ModeStep stops at the next source line.
	ModeStep
)

// Debugger is a vm.DebugHook that drives an interactive session.
type Debugger struct {
	// Breakpoints maps a 1-based source line to true.
	Breakpoints map[int]bool
	// Out receives the debugger's prompts and output.
	Out io.Writer
	// In supplies commands. When nil the debugger runs non-interactively and
	// only honours breakpoints.
	In io.Reader

	mode     Mode
	lastLine int
	lastFile string
	// OnStop is called whenever execution pauses, for non-interactive use.
	OnStop func(line int, globals map[string]vm.Value, locals []vm.Value)
	// MaxStops bounds the number of pauses so a non-interactive session cannot
	// loop forever on a breakpoint inside a hot loop.
	MaxStops int
	stops    int
	scanner  *bufio.Scanner
}

// New creates a debugger writing to out.
func New(out io.Writer) *Debugger {
	return &Debugger{
		Breakpoints: map[int]bool{},
		Out:         out,
		MaxStops:    1000,
	}
}

// AddBreakpoint registers a 1-based line breakpoint.
func (d *Debugger) AddBreakpoint(line int) {
	if d.Breakpoints == nil {
		d.Breakpoints = map[int]bool{}
	}
	d.Breakpoints[line] = true
}

// BeforeInstruction implements vm.DebugHook.
func (d *Debugger) BeforeInstruction(machine *vm.VM, fn *bytecode.CompiledFunction, ip int) (vm.DebugAction, error) {
	line := lineFor(fn, ip)
	if line == 0 {
		return vm.DebugContinue, nil
	}

	// Only act when the source line actually changes, so a multi-instruction
	// statement is not reported once per instruction.
	if line == d.lastLine && fn.Filename == d.lastFile {
		return vm.DebugContinue, nil
	}

	hitBreakpoint := d.Breakpoints[line]
	stepping := d.mode == ModeStep
	if !hitBreakpoint && !stepping {
		d.lastLine, d.lastFile = line, fn.Filename
		return vm.DebugContinue, nil
	}

	d.lastLine, d.lastFile = line, fn.Filename
	d.stops++
	if d.MaxStops > 0 && d.stops > d.MaxStops {
		return vm.DebugStop, nil
	}

	globals := machine.DebugGlobals()
	locals := machine.DebugLocals()

	if d.OnStop != nil {
		d.OnStop(line, globals, locals)
	}

	if d.In == nil {
		// Non-interactive: report and continue.
		fmt.Fprintf(d.Out, "breakpoint hit at %s:%d\n", fn.Filename, line)
		d.mode = ModeRun
		return vm.DebugContinue, nil
	}

	return d.prompt(machine, fn, line, globals, locals)
}

// prompt runs the interactive command loop until the user resumes execution.
func (d *Debugger) prompt(machine *vm.VM, fn *bytecode.CompiledFunction, line int, globals map[string]vm.Value, locals []vm.Value) (vm.DebugAction, error) {
	if d.scanner == nil {
		d.scanner = bufio.NewScanner(d.In)
	}
	for {
		fmt.Fprintf(d.Out, "(aethium) %s:%d > ", fn.Filename, line)
		if !d.scanner.Scan() {
			return vm.DebugContinue, nil
		}
		cmd := strings.TrimSpace(d.scanner.Text())
		switch {
		case cmd == "" || cmd == "n" || cmd == "next" || cmd == "s" || cmd == "step":
			d.mode = ModeStep
			return vm.DebugContinue, nil

		case cmd == "c" || cmd == "continue":
			d.mode = ModeRun
			return vm.DebugContinue, nil

		case cmd == "q" || cmd == "quit":
			return vm.DebugStop, nil

		case cmd == "bt" || cmd == "where":
			fmt.Fprintf(d.Out, "  #0 %s at %s:%d (depth %d)\n", fn.Name, fn.Filename, line, machine.DebugDepth())

		case cmd == "l" || cmd == "locals":
			printLocals(d.Out, fn, locals)

		case cmd == "g" || cmd == "globals":
			printGlobals(d.Out, globals)

		case strings.HasPrefix(cmd, "p "):
			expr := strings.TrimSpace(cmd[2:])
			if v, ok := globals[expr]; ok {
				fmt.Fprintf(d.Out, "%s = %s\n", expr, v.Inspect())
			} else if idx, err := strconv.Atoi(expr); err == nil && idx >= 0 && idx < len(locals) {
				fmt.Fprintf(d.Out, "local[%d] = %s\n", idx, locals[idx].Inspect())
			} else {
				fmt.Fprintf(d.Out, "name %q not found\n", expr)
			}

		case strings.HasPrefix(cmd, "b ") || strings.HasPrefix(cmd, "break "):
			arg := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(cmd, "break"), "b"))
			n, err := strconv.Atoi(arg)
			if err != nil || n <= 0 {
				fmt.Fprintf(d.Out, "usage: b <line>\n")
				continue
			}
			d.AddBreakpoint(n)
			fmt.Fprintf(d.Out, "breakpoint set at line %d\n", n)

		case cmd == "h" || cmd == "help":
			fmt.Fprint(d.Out, helpText)

		default:
			fmt.Fprintf(d.Out, "unknown command %q (try 'help')\n", cmd)
		}
	}
}

func printLocals(w io.Writer, fn *bytecode.CompiledFunction, locals []vm.Value) {
	if len(locals) == 0 {
		fmt.Fprintln(w, "  (no locals)")
		return
	}
	for i, v := range locals {
		name := fmt.Sprintf("local[%d]", i)
		if i < len(fn.ParamNames) {
			name = fn.ParamNames[i]
		}
		fmt.Fprintf(w, "  %s = %s\n", name, v.Inspect())
	}
}

func printGlobals(w io.Writer, globals map[string]vm.Value) {
	if len(globals) == 0 {
		fmt.Fprintln(w, "  (no globals)")
		return
	}
	keys := make([]string, 0, len(globals))
	for k := range globals {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(w, "  %s = %s\n", k, globals[k].Inspect())
	}
}

const helpText = `commands:
  n, next, s, step   step to the next source line
  c, continue        resume until the next breakpoint
  b <line>           set a breakpoint
  l, locals          show local variables
  g, globals         show global variables
  p <name>           print a global (or p <index> for a local)
  bt                 show the current frame
  q, quit            stop execution
  h, help            show this help
`

// lineFor maps an instruction offset to a source line using the function's
// line table, falling back to the nearest preceding entry.
func lineFor(fn *bytecode.CompiledFunction, ip int) int {
	if fn == nil || len(fn.LineTable) == 0 {
		return 0
	}
	if line, ok := fn.LineTable[ip]; ok {
		return line
	}
	best := 0
	bestLine := 0
	for off, line := range fn.LineTable {
		if off <= ip && off > best {
			best, bestLine = off, line
		}
	}
	return bestLine
}
