package engine

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"aethium/pkg/compiler"
	"aethium/pkg/ffi"
	"aethium/pkg/jit"
	"aethium/pkg/lexer"
	"aethium/pkg/parser"
	"aethium/pkg/sandbox"
	"aethium/pkg/stdlib"
	"aethium/pkg/vm"
)

const Version = "1.4.0"

type Config struct {
	Stdout          io.Writer
	Stderr          io.Writer
	Context         context.Context
	Globals         map[string]vm.Value
	MaxRecursion    int
	MaxInstructions uint64
	MaxGoroutines   int
	NoExit          bool
	AllowSubprocess bool
	AllowNetwork    bool
	AllowFilesystem bool
	AllowEnv        bool
	JITEnabled      bool
	SecurityPolicy  *sandbox.SecurityPolicy
	// ThreadSafe makes every global read/write take the engine's globals mutex so
	// that several goroutines may call Execute on the same Engine concurrently.
	// It costs roughly 30% of interpreter throughput, so it is off by default;
	// programs that spawn Aethium goroutines are still protected automatically.
	ThreadSafe bool
	// DebugHook, when set, is installed on the VM before execution. It is used
	// by the debugger to implement breakpoints and stepping.
	DebugHook vm.DebugHook
}

type ExitError = vm.ExitError

type Engine struct {
	cfg        Config
	globals    map[string]vm.Value
	mu         sync.RWMutex
	modules    map[string]vm.Value
	modulesMu  sync.RWMutex
	loading    map[string]bool
	loadingMu  sync.Mutex
	stdlibMods map[string]vm.Value
	lastVM     *vm.VM
	jitEngine  *jit.JITEngine
	sandbox    *sandbox.Sandbox
}

func NewEngine() *Engine {
	return NewEngineWithConfig(Config{})
}

func NewEngineWithConfig(cfg Config) *Engine {
	if cfg.Stdout == nil {
		cfg.Stdout = os.Stdout
	}
	if cfg.Stderr == nil {
		cfg.Stderr = os.Stderr
	}
	if cfg.Context == nil {
		cfg.Context = context.Background()
	}

	secPolicy := cfg.SecurityPolicy
	if secPolicy == nil {
		secPolicy = &sandbox.SecurityPolicy{
			AllowFilesystem:   cfg.AllowFilesystem,
			AllowedReadRoots:  []string{"/"},
			AllowedWriteRoots: []string{"/"},
			AllowEnv:          cfg.AllowEnv,
			AllowedEnvVars:    []string{"*"},
			AllowNetwork:      cfg.AllowNetwork,
			AllowedHosts:      []string{"*"},
			AllowSubprocess:   cfg.AllowSubprocess,
			MaxGoroutines:     cfg.MaxGoroutines,
		}
	}
	sb := sandbox.NewSandbox(secPolicy)

	globals := cfg.Globals
	if globals == nil {
		globals = make(map[string]vm.Value)
	}

	for name, fn := range ffi.DefaultRegistry.AllFunctions() {
		if _, exists := globals[name]; !exists {
			globals[name] = &vm.BuiltinFunction{
				Name: name,
				Fn:   vm.BuiltinFn(fn),
			}
		}
	}

	stdMods := stdlib.LoadModulesWithSandbox(sb)
	stdlibMap := make(map[string]vm.Value, len(stdMods))
	for k, v := range stdMods {
		stdlibMap[k] = v
	}

	eng := &Engine{
		cfg:        cfg,
		globals:    globals,
		modules:    make(map[string]vm.Value),
		loading:    make(map[string]bool),
		stdlibMods: stdlibMap,
		jitEngine:  jit.NewJITEngine(cfg.JITEnabled),
		sandbox:    sb,
	}

	for modName, funcs := range ffi.DefaultRegistry.AllModules() {
		mod := vm.NewModule(modName)
		for fnName, fn := range funcs {
			mod.Exports[fnName] = &vm.BuiltinFunction{
				Name: fnName,
				Fn:   vm.BuiltinFn(fn),
			}
		}
		eng.modules[modName] = mod
		if _, exists := eng.globals[modName]; !exists {
			eng.globals[modName] = mod
		}
	}

	for name, mod := range stdMods {
		eng.modules[name] = mod
		if _, exists := eng.globals[name]; !exists {
			eng.globals[name] = mod
		}
	}

	return eng
}

func (e *Engine) Globals() map[string]vm.Value {
	e.mu.RLock()
	defer e.mu.RUnlock()
	res := make(map[string]vm.Value, len(e.globals))
	for k, v := range e.globals {
		res[k] = v
	}
	return res
}

// SetGlobal installs a global binding.
//
// The map is replaced rather than mutated (copy-on-write) so that a VM already
// executing against the previous map cannot observe a concurrent map write.
// A running execution therefore keeps the globals it started with; call
// SetGlobal before Execute to affect that execution.
func (e *Engine) SetGlobal(name string, val vm.Value) {
	e.mu.Lock()
	defer e.mu.Unlock()
	next := make(map[string]vm.Value, len(e.globals)+1)
	for k, v := range e.globals {
		next[k] = v
	}
	next[name] = val
	e.globals = next
}

func (e *Engine) RegisterGoFunction(name string, fn ffi.GoFunction) {
	bf := &vm.BuiltinFunction{
		Name: name,
		Fn:   vm.BuiltinFn(fn),
	}
	e.mu.Lock()
	next := make(map[string]vm.Value, len(e.globals)+1)
	for k, v := range e.globals {
		next[k] = v
	}
	next[name] = bf
	e.globals = next
	e.mu.Unlock()
}

func (e *Engine) RegisterModule(modName string, funcs map[string]ffi.GoFunction) {
	mod := vm.NewModule(modName)
	for fnName, fn := range funcs {
		mod.Exports[fnName] = &vm.BuiltinFunction{
			Name: fnName,
			Fn:   vm.BuiltinFn(fn),
		}
	}

	e.modulesMu.Lock()
	e.modules[modName] = mod
	e.modulesMu.Unlock()

	e.mu.Lock()
	e.globals[modName] = mod
	e.mu.Unlock()
}

func (e *Engine) LoadModule(name string, callingVM *vm.VM) (vm.Value, error) {
	e.modulesMu.RLock()
	if mod, ok := e.modules[name]; ok {
		e.modulesMu.RUnlock()
		return mod, nil
	}
	e.modulesMu.RUnlock()

	if mod, ok := e.stdlibMods[name]; ok {
		e.modulesMu.Lock()
		e.modules[name] = mod
		e.modulesMu.Unlock()
		return mod, nil
	}

	e.loadingMu.Lock()
	if e.loading[name] {
		e.loadingMu.Unlock()
		return nil, fmt.Errorf("ImportError: circular import detected for module '%s'", name)
	}
	e.loading[name] = true
	e.loadingMu.Unlock()

	defer func() {
		e.loadingMu.Lock()
		delete(e.loading, name)
		e.loadingMu.Unlock()
	}()

	var currentDir string
	if callingVM != nil && callingVM.Filename() != "" && callingVM.Filename() != "<module>" && callingVM.Filename() != "<stdin>" && callingVM.Filename() != "<string>" {
		currentDir = filepath.Dir(callingVM.Filename())
	}

	var foundPath string
	if strings.HasPrefix(name, ".") {
		dots := 0
		for dots < len(name) && name[dots] == '.' {
			dots++
		}
		relName := name[dots:]
		baseDir := currentDir
		if baseDir == "" {
			baseDir = "."
		}
		for d := 1; d < dots; d++ {
			baseDir = filepath.Dir(baseDir)
		}
		var candidates []string
		if relName == "" {
			candidates = []string{
				filepath.Join(baseDir, "__init__.aeth"),
			}
		} else {
			candidates = []string{
				filepath.Join(baseDir, relName+".aeth"),
				filepath.Join(baseDir, relName, "__init__.aeth"),
				filepath.Join(baseDir, relName+".py"),
			}
		}
		for _, cand := range candidates {
			if info, err := os.Stat(cand); err == nil && !info.IsDir() {
				foundPath = cand
				break
			}
		}
	} else {
		searchDirs := []string{}
		seenDirs := make(map[string]bool)
		addDir := func(d string) {
			clean := filepath.Clean(d)
			if !seenDirs[clean] {
				seenDirs[clean] = true
				searchDirs = append(searchDirs, clean)
			}
		}

		modRelPath := filepath.Join(strings.Split(name, ".")...)

		// 1. Calling script directory & check ancestor hierarchy for .aethium_packages
		if currentDir != "" {
			addDir(currentDir)
			cur := currentDir
			for {
				addDir(filepath.Join(cur, ".aethium_packages"))
				addDir(filepath.Join(cur, "aethium_modules"))
				parent := filepath.Dir(cur)
				if parent == cur || parent == "" || parent == "." {
					break
				}
				cur = parent
			}
		}

		// 2. Working directory & project package directories
		addDir(filepath.Join(".", ".aethium_packages"))
		addDir(filepath.Join(".", "aethium_modules"))
		addDir(".")
		addDir("examples")
		addDir("pkg")

		// 3. User home .aethium packages cache
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			addDir(filepath.Join(home, ".aethium", "packages"))
			addDir(filepath.Join(home, ".aethium_packages"))
		}

		// 4. AETHIUM_PATH environment variable
		if e.sandbox != nil && e.sandbox.CheckEnvAccess("AETHIUM_PATH") == nil {
			if envPath := os.Getenv("AETHIUM_PATH"); envPath != "" {
				for _, p := range filepath.SplitList(envPath) {
					if p != "" {
						addDir(p)
					}
				}
			}
		}

		for _, dir := range searchDirs {
			candidates := []string{
				filepath.Join(dir, modRelPath+".aeth"),
				filepath.Join(dir, modRelPath, "__init__.aeth"),
				filepath.Join(dir, modRelPath+".py"),
			}
			for _, cand := range candidates {
				if info, err := os.Stat(cand); err == nil && !info.IsDir() {
					foundPath = cand
					break
				}
			}
			if foundPath != "" {
				break
			}
		}
	}

	if foundPath == "" {
		return nil, fmt.Errorf("ImportError: No module named '%s'", name)
	}

	if e.sandbox != nil {
		if err := e.sandbox.CheckPathAccess(foundPath, false); err != nil {
			return nil, fmt.Errorf("PermissionError: import access to '%s' blocked by security policy: %w", foundPath, err)
		}
	} else {
		return nil, fmt.Errorf("PermissionError: import access to '%s' blocked: missing sandbox security context", foundPath)
	}

	srcBytes, err := os.ReadFile(foundPath)
	if err != nil {
		return nil, fmt.Errorf("ImportError: failed to read module file '%s': %w", foundPath, err)
	}

	l := lexer.New(foundPath, string(srcBytes))
	p := parser.New(l)
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		return nil, fmt.Errorf("SyntaxError in module %s (%s): %s", name, foundPath, p.Errors()[0])
	}

	c := compiler.NewCompilerWithFilename(foundPath)
	if err := c.Compile(prog); err != nil {
		return nil, fmt.Errorf("CompileError in module %s (%s): %v", name, foundPath, err)
	}

	bc := c.Bytecode()
	vmBC := &vm.Bytecode{
		Instructions: bc.Instructions,
		Constants:    bc.Constants,
		Names:        bc.Names,
		LineTable:    bc.LineTable,
	}

	modGlobals := make(map[string]vm.Value)
	modGlobalsMu := &sync.RWMutex{}
	modGlobals["__name__"] = vm.StringValue(name)
	modGlobals["__file__"] = vm.StringValue(foundPath)

	for stdName, stdMod := range e.stdlibMods {
		modGlobals[stdName] = stdMod
	}
	for gName, gVal := range e.globals {
		if _, exists := modGlobals[gName]; !exists {
			modGlobals[gName] = gVal
		}
	}

	subMachine := vm.NewWithGlobals(vmBC, modGlobals)
	subMachine.SetJIT(e.jitEngine)
	subMachine.MaxRecursion = e.cfg.MaxRecursion
	subMachine.MaxInstructions = e.cfg.MaxInstructions
	subMachine.MaxGoroutines = e.cfg.MaxGoroutines
	subMachine.SetGlobalsMu(modGlobalsMu)
	subMachine.SetStdout(e.cfg.Stdout)
	subMachine.SetStderr(e.cfg.Stderr)
	subMachine.SetContext(sandbox.WithContext(e.cfg.Context, e.sandbox))
	subMachine.SetSandbox(e.sandbox)
	subMachine.SetFilename(foundPath)
	subMachine.SetFileAccessHook(func(path string, write bool) error {
		if !e.cfg.AllowFilesystem {
			return fmt.Errorf("PermissionError: filesystem operations are disabled by host configuration (opt-in via AllowFilesystem: true)")
		}
		if e.sandbox != nil {
			return e.sandbox.CheckPathAccess(path, write)
		}
		return nil
	})
	subMachine.SetImportLoader(func(mName string) (vm.Value, error) {
		return e.LoadModule(mName, subMachine)
	})

	if err := subMachine.Run(); err != nil {
		return nil, err
	}

	modObj := vm.NewModule(name)
	modGlobalsMu.RLock()
	for k, v := range modGlobals {
		modObj.Exports[k] = v
	}
	modGlobalsMu.RUnlock()

	e.modulesMu.Lock()
	e.modules[name] = modObj
	if idx := strings.LastIndex(name, "."); idx != -1 {
		parentName := name[:idx]
		subName := name[idx+1:]
		if parentMod, ok := e.modules[parentName]; ok {
			if pm, ok := parentMod.(*vm.ModuleObject); ok {
				pm.Exports[subName] = modObj
			}
		}
	}
	e.modulesMu.Unlock()

	return modObj, nil
}

func (e *Engine) JIT() *jit.JITEngine {
	return e.jitEngine
}

func (e *Engine) Sandbox() *sandbox.Sandbox {
	return e.sandbox
}

func (e *Engine) WaitGoroutines() {
	e.mu.RLock()
	machine := e.lastVM
	e.mu.RUnlock()
	if machine != nil {
		machine.WaitGoroutines()
	}
}

func (e *Engine) DrainGoroutineErrors() []error {
	e.mu.RLock()
	machine := e.lastVM
	e.mu.RUnlock()
	if machine != nil {
		return machine.DrainGoroutineErrors()
	}
	return nil
}

func (e *Engine) Close() {
	e.mu.RLock()
	m := e.lastVM
	e.mu.RUnlock()
	if m != nil {
		m.WaitGoroutines()
	}
}

func (e *Engine) WaitAndDrainGoroutineErrors() []error {
	e.WaitGoroutines()
	return e.DrainGoroutineErrors()
}

func (e *Engine) Execute(filename, source string) (vm.Value, error) {
	bc, err := e.CompileToBytecode(filename, source)
	if err != nil {
		return nil, err
	}
	return e.ExecuteBytecode(bc, filename)
}

// ExecuteBytecode executes previously compiled bytecode in this engine instance.
func (e *Engine) ExecuteBytecode(bc *compiler.Bytecode, filename string) (vm.Value, error) {
	vmBC := &vm.Bytecode{
		Instructions: bc.Instructions,
		Constants:    bc.Constants,
		Names:        bc.Names,
		LineTable:    bc.LineTable,
	}

	machine := vm.NewWithGlobals(vmBC, e.globals)
	machine.SetJIT(e.jitEngine)
	if e.cfg.DebugHook != nil {
		machine.SetDebugHook(e.cfg.DebugHook)
	}
	machine.MaxRecursion = e.cfg.MaxRecursion
	machine.MaxInstructions = e.cfg.MaxInstructions
	machine.MaxGoroutines = e.cfg.MaxGoroutines
	if e.cfg.ThreadSafe {
		machine.SetGlobalsMu(&e.mu)
	}
	machine.SetStdout(e.cfg.Stdout)
	machine.SetStderr(e.cfg.Stderr)
	machine.SetContext(sandbox.WithContext(e.cfg.Context, e.sandbox))
	machine.SetSandbox(e.sandbox)
	machine.SetFilename(filename)
	machine.SetFileAccessHook(func(path string, write bool) error {
		if !e.cfg.AllowFilesystem {
			return fmt.Errorf("PermissionError: filesystem operations are disabled by host configuration (opt-in via AllowFilesystem: true)")
		}
		if e.sandbox != nil {
			return e.sandbox.CheckPathAccess(path, write)
		}
		return nil
	})
	machine.SetImportLoader(func(modName string) (vm.Value, error) {
		return e.LoadModule(modName, machine)
	})

	e.mu.Lock()
	e.lastVM = machine
	e.mu.Unlock()

	runErr := machine.Run()

	if runErr != nil {
		if exitErr, ok := runErr.(*ExitError); ok {
			if e.cfg.NoExit {
				return nil, exitErr
			}
			os.Exit(exitErr.Code)
		}
		return nil, runErr
	}

	return machine.LastPoppedStackElem(), nil
}

func (e *Engine) CompileToBytecode(filename, source string) (*compiler.Bytecode, error) {
	l := lexer.New(filename, source)
	p := parser.New(l)
	prog := p.ParseProgram()

	if len(p.Errors()) > 0 {
		return nil, fmt.Errorf("SyntaxError in %s: %s", filename, p.Errors()[0])
	}

	c := compiler.NewCompilerWithFilename(filename)
	if e.cfg.DebugHook != nil {
		c.KeepLineInfo = true
	}
	if err := c.Compile(prog); err != nil {
		return nil, fmt.Errorf("CompileError in %s: %v", filename, err)
	}

	return c.Bytecode(), nil
}

func (e *Engine) ExecuteWithContext(ctx context.Context, filename, source string) (vm.Value, error) {
	old := e.cfg.Context
	e.cfg.Context = ctx
	defer func() { e.cfg.Context = old }()
	return e.Execute(filename, source)
}
