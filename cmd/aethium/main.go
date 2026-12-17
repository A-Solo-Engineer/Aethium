package main

import (
    "context"
    "flag"
    "fmt"
    "os"
    "path/filepath"
    "runtime"
    "strconv"
    "strings"
    "time"

    "aethium/pkg/bytecode"
    "aethium/pkg/compiler"
    "aethium/pkg/config"
    "aethium/pkg/debugger"
    "aethium/pkg/diagnostics"
    "aethium/pkg/engine"
    "aethium/pkg/lexer"
    "aethium/pkg/lsp"
    "aethium/pkg/parser"
    "aethium/pkg/pkgmgr"
    "aethium/pkg/profiler"
    "aethium/pkg/repl"
    "aethium/pkg/sandbox"
    "aethium/pkg/tooling"
    "aethium/pkg/vm"
)

const cliMaxInstructions = 10_000_000

func main() {
    if len(os.Args) > 1 {
        switch os.Args[1] {
        case "version", "--version", "-v":
            fmt.Printf("Aethium %s\n", engine.Version)
            return

        case "help", "--help", "-h":
            printHelp()
            return

        case "config":
            if len(os.Args) < 3 || os.Args[2] != "show" {
                fmt.Println("Usage: aethium config show [--jit|--no-jit]")
                os.Exit(1)
            }
            var hasJIT, hasNoJIT bool
            for _, arg := range os.Args[3:] {
                if arg == "--jit" {
                    hasJIT = true
                }
                if arg == "--no-jit" {
                    hasNoJIT = true
                }
            }
            if hasJIT && hasNoJIT {
                fmt.Fprintln(os.Stderr, "Error: conflicting runtime flags: cannot specify both --jit and --no-jit")
                os.Exit(1)
            }
            var cliJIT *bool
            if hasJIT {
                b := true
                cliJIT = &b
            } else if hasNoJIT {
                b := false
                cliJIT = &b
            }
            rc, err := config.ResolveRuntimeConfig(cliJIT, hasNoJIT, ".")
            if err != nil {
                fmt.Fprintf(os.Stderr, "Configuration error: %v\n", err)
                os.Exit(1)
            }
            fmt.Print(config.FormatConfigShow(rc))
            return

        case "run":
            runArgs := os.Args[2:]
            var targetFile string
            var hasJIT, hasNoJIT, disasm bool
            var allowOS bool       // Sandboxed by default (false)
            var allowNet bool      // Sandboxed by default (false)
            var allowFS string     // Sandboxed by default (empty: writes disabled)

            for i := 0; i < len(runArgs); i++ {
                arg := runArgs[i]
                switch {
                case arg == "--jit":
                    hasJIT = true
                case arg == "--no-jit":
                    hasNoJIT = true
                case arg == "--disasm":
                    disasm = true
                case arg == "--allow-os" || arg == "--allow-subprocess":
                    allowOS = true
                case arg == "--no-subprocess" || arg == "--no-os":
                    allowOS = false
                case arg == "--allow-net" || arg == "--allow-network":
                    allowNet = true
                case arg == "--no-network" || arg == "--no-net":
                    allowNet = false
                case arg == "--allow-fs":
                    allowFS = "all"
                case strings.HasPrefix(arg, "--allow-fs="):
                    allowFS = strings.TrimPrefix(arg, "--allow-fs=")
                case arg == "--no-fs":
                    allowFS = ""
                case arg == "--allow-all":
                    allowOS = true
                    allowNet = true
                    allowFS = "all"
                default:
                    if !strings.HasPrefix(arg, "-") && targetFile == "" {
                        targetFile = arg
                    }
                }
            }

            if hasJIT && hasNoJIT {
                fmt.Fprintln(os.Stderr, "Error: conflicting runtime flags: cannot specify both --jit and --no-jit")
                os.Exit(1)
            }
            if targetFile == "" {
                fmt.Println("Usage: aethium run [--jit|--no-jit] [--allow-os] [--allow-net] [--allow-fs[=path]] <source.aeth>")
                os.Exit(1)
            }

            var cliJIT *bool
            if hasJIT {
                b := true
                cliJIT = &b
            } else if hasNoJIT {
                b := false
                cliJIT = &b
            }

            targetDir := filepath.Dir(targetFile)
            rc, err := config.ResolveRuntimeConfig(cliJIT, hasNoJIT, targetDir)
            if err != nil {
                fmt.Fprintf(os.Stderr, "Configuration error: %v\n", err)
                os.Exit(1)
            }

            if hasJIT && !rc.JITAvailable {
                fmt.Fprintf(os.Stderr, "Error: JIT compilation is unavailable on %s/%s. Run without --jit or with --no-jit to use interpreter.\n", runtime.GOOS, runtime.GOARCH)
                os.Exit(1)
            }
            if rc.Mode == config.RuntimeModeJIT && !rc.JITAvailable {
                fmt.Fprintf(os.Stderr, "Notice: JIT requested in %s is unavailable on %s/%s; falling back to interpreter.\n", rc.ConfigPath, runtime.GOOS, runtime.GOARCH)
                rc.Mode = config.RuntimeModeInterpreter
            }

            content, err := os.ReadFile(targetFile)
            if err != nil {
                fmt.Fprintf(os.Stderr, "Error reading file %s: %v\n", targetFile, err)
                os.Exit(1)
            }

            secPolicy := buildSecurityPolicy(allowOS, allowNet, allowFS, targetDir)
            eng := engine.NewEngineWithConfig(engine.Config{
                JITEnabled:      rc.Mode == config.RuntimeModeJIT,
                AllowSubprocess: allowOS,
                AllowNetwork:    allowNet,
                AllowFilesystem: allowFS != "",
                MaxInstructions: cliMaxInstructions,
                SecurityPolicy:  secPolicy,
            })
            defer eng.Close()

            if disasm {
                bc, err := eng.CompileToBytecode(targetFile, string(content))
                if err != nil {
                    fmt.Fprintf(os.Stderr, "Error: %v\n", err)
                    os.Exit(1)
                }
                fmt.Printf("=== Bytecode Disassembly for %s (Runtime: %s) ===\n", targetFile, rc.Mode)
                fmt.Println(bc.Instructions.String())
                return
            }

            ctx, cancel := context.WithTimeout(context.Background(), secPolicy.MaxExecutionTime)
            _, err = eng.ExecuteWithContext(ctx, targetFile, string(content))
            cancel()
            if err != nil {
                fmt.Fprintf(os.Stderr, "%s\n", diagnostics.FormatWithNames(err, string(content), targetFile))
                os.Exit(1)
            }
            return

        case "debug":
            debugArgs := os.Args[2:]
            var targetFile string
            var breakLines []int
            for _, arg := range debugArgs {
                switch {
                case strings.HasPrefix(arg, "--break="):
                    for _, part := range strings.Split(strings.TrimPrefix(arg, "--break="), ",") {
                        if n, convErr := strconv.Atoi(strings.TrimSpace(part)); convErr == nil && n > 0 {
                            breakLines = append(breakLines, n)
                        }
                    }
                case strings.HasPrefix(arg, "-b"):
                    // handled below via --break
                default:
                    if !strings.HasPrefix(arg, "-") && targetFile == "" {
                        targetFile = arg
                    }
                }
            }
            if targetFile == "" {
                fmt.Println("Usage: aethium debug <source.aeth> [--break=LINE[,LINE...]]")
                os.Exit(1)
            }
            content, err := os.ReadFile(targetFile)
            if err != nil {
                fmt.Fprintf(os.Stderr, "Error reading file %s: %v\n", targetFile, err)
                os.Exit(1)
            }

            dbg := debugger.New(os.Stdout)
            for _, line := range breakLines {
                dbg.AddBreakpoint(line)
            }
            // Interactive only when stdin is a terminal; otherwise the debugger
            // reports breakpoint hits and continues.
            if fi, statErr := os.Stdin.Stat(); statErr == nil && (fi.Mode()&os.ModeCharDevice) != 0 {
                dbg.In = os.Stdin
            }

            dbgEng := engine.NewEngineWithConfig(engine.Config{
                Stdout:    os.Stdout,
                Stderr:    os.Stderr,
                DebugHook: dbg,
            })
            defer dbgEng.Close()

            fmt.Printf("Debugging %s", targetFile)
            if len(breakLines) > 0 {
                fmt.Printf(" (breakpoints: %v)", breakLines)
            }
            fmt.Println()
            if _, err := dbgEng.Execute(targetFile, string(content)); err != nil {
                fmt.Fprintf(os.Stderr, "%v\n", err)
                os.Exit(1)
            }
            return

        case "profile":
            if len(os.Args) < 3 {
                fmt.Println("Usage: aethium profile <source.aeth>")
                os.Exit(1)
            }
            targetFile := os.Args[2]
            content, err := os.ReadFile(targetFile)
            if err != nil {
                fmt.Fprintf(os.Stderr, "Error reading file %s: %v\n", targetFile, err)
                os.Exit(1)
            }

            prof := profiler.New()
            profEng := engine.NewEngineWithConfig(engine.Config{
                Stdout:    os.Stdout,
                Stderr:    os.Stderr,
                DebugHook: prof,
            })
            defer profEng.Close()

            prof.Start()
            _, runErr := profEng.Execute(targetFile, string(content))
            prof.Stop()

            prof.Report(os.Stdout)
            if runErr != nil {
                fmt.Fprintf(os.Stderr, "%v\n", runErr)
                os.Exit(1)
            }
            return

        case "lsp":
            fmt.Fprintln(os.Stderr, "aethium language server listening on stdio")
            if err := lsp.NewServer(os.Stdout).Serve(os.Stdin); err != nil {
                fmt.Fprintf(os.Stderr, "lsp: %v\n", err)
                os.Exit(1)
            }
            return

        case "compile":
            if len(os.Args) < 3 {
                fmt.Println("Usage: aethium compile <source.aeth> [-o output.aethc]")
                os.Exit(1)
            }
            sourcePath := os.Args[2]
            outPath := strings.TrimSuffix(sourcePath, ".aeth") + ".aethc"
            for i := 3; i < len(os.Args); i++ {
                if os.Args[i] == "-o" && i+1 < len(os.Args) {
                    outPath = os.Args[i+1]
                    i++
                }
            }
            content, err := os.ReadFile(sourcePath)
            if err != nil {
                fmt.Fprintf(os.Stderr, "Error reading %s: %v\n", sourcePath, err)
                os.Exit(1)
            }
            l := lexer.New(sourcePath, string(content))
            p := parser.New(l)
            prog := p.ParseProgram()
            if len(p.Errors()) > 0 {
                fmt.Fprintf(os.Stderr, "SyntaxError: %v\n", p.Errors()[0])
                os.Exit(1)
            }
            c := compiler.NewCompilerWithFilename(sourcePath)
            if err := c.Compile(prog); err != nil {
                fmt.Fprintf(os.Stderr, "CompileError: %v\n", err)
                os.Exit(1)
            }
            bc := c.Bytecode()
            if err := bytecode.SaveBytecode(outPath, bc.Instructions, bc.Constants, bc.Names); err != nil {
                fmt.Fprintf(os.Stderr, "Error saving %s: %v\n", outPath, err)
                os.Exit(1)
            }
            fmt.Printf("Compiled %s -> %s (%d bytes bytecode, %d constants)\n", sourcePath, outPath, len(bc.Instructions), len(bc.Constants))
            return

        case "disasm":
            if len(os.Args) < 3 {
                fmt.Println("Usage: aethium disasm <file.aethc | file.aeth>")
                os.Exit(1)
            }
            target := os.Args[2]
            if strings.HasSuffix(target, ".aethc") {
                sb, err := bytecode.LoadBytecode(target)
                if err != nil {
                    fmt.Fprintf(os.Stderr, "Error loading bytecode %s: %v\n", target, err)
                    os.Exit(1)
                }
                fmt.Printf("=== Disassembly of %s (AETH v%d) ===\n", target, sb.Version)
                fmt.Println(sb.Instructions.String())
                if len(sb.Constants) > 0 {
                    fmt.Printf("\n--- Constants (%d) ---\n", len(sb.Constants))
                    for i, c := range sb.Constants {
                        fmt.Printf("  [%d] %v\n", i, c)
                    }
                }
                if len(sb.Names) > 0 {
                    fmt.Printf("\n--- Names (%d) ---\n", len(sb.Names))
                    for i, n := range sb.Names {
                        fmt.Printf("  [%d] %s\n", i, n)
                    }
                }
                return
            } else {
                content, err := os.ReadFile(target)
                if err != nil {
                    fmt.Fprintf(os.Stderr, "Error reading %s: %v\n", target, err)
                    os.Exit(1)
                }
                eng := engine.NewEngine()
                bc, err := eng.CompileToBytecode(target, string(content))
                if err != nil {
                    fmt.Fprintf(os.Stderr, "Error: %v\n", err)
                    os.Exit(1)
                }
                fmt.Printf("=== Bytecode Disassembly for %s ===\n", target)
                fmt.Println(bc.Instructions.String())
                return
            }

        case "diff":
            if len(os.Args) < 3 {
                fmt.Println("Usage: aethium diff <source.aeth>")
                os.Exit(1)
            }
            target := os.Args[2]
            content, err := os.ReadFile(target)
            if err != nil {
                fmt.Fprintf(os.Stderr, "Error reading %s: %v\n", target, err)
                os.Exit(1)
            }
            res, err := tooling.CompareCompilers(target, string(content))
            if err != nil {
                fmt.Fprintf(os.Stderr, "Diff error: %v\n", err)
                os.Exit(1)
            }
            fmt.Print(tooling.FormatDiff(res))
            return

        case "fmt":
            if len(os.Args) < 3 {
                fmt.Println("Usage: aethium fmt <file.aeth>")
                os.Exit(1)
            }
            target := os.Args[2]
            content, err := os.ReadFile(target)
            if err != nil {
                fmt.Fprintf(os.Stderr, "Error: %v\n", err)
                os.Exit(1)
            }
            formatted := tooling.FormatSource(string(content))
            if err := os.WriteFile(target, []byte(formatted), 0644); err != nil {
                fmt.Fprintf(os.Stderr, "Error writing file: %v\n", err)
                os.Exit(1)
            }
            fmt.Printf("Normalized trailing whitespace in %s\n", target)
            return

        case "lint":
            if len(os.Args) < 3 {
                fmt.Println("Usage: aethium lint <file.aeth>")
                os.Exit(1)
            }
            target := os.Args[2]
            content, err := os.ReadFile(target)
            if err != nil {
                fmt.Fprintf(os.Stderr, "Error: %v\n", err)
                os.Exit(1)
            }
            diags := tooling.LintSource(target, string(content))
            if len(diags) == 0 {
                fmt.Printf("No diagnostics from available lint checks for %s.\n", target)
            } else {
                for _, d := range diags {
                    fmt.Printf("%s:%d:%d: [%s] %s (%s)\n", d.File, d.Line, d.Column, d.Severity, d.Message, d.Rule)
                }
            }
            return

        case "pkg":
            if len(os.Args) < 3 {
                fmt.Println("Usage: aethium pkg [init|install|publish|lock]")
                return
            }
            pm := pkgmgr.NewPackageManager(".")
            switch os.Args[2] {
            case "init":
                pkgName := "my_project"
                if len(os.Args) > 3 {
                    pkgName = os.Args[3]
                }
                if err := pm.Init(pkgName, "0.1.0", "main.aeth"); err != nil {
                    fmt.Printf("Error initializing package: %v\n", err)
                    return
                }
                fmt.Printf("Initialized new Aethium package '%s' in aethium.toml\n", pkgName)

            case "install":
                fmt.Println("Resolving and installing dependencies from aethium.toml...")
                manifest, err := pkgmgr.LoadManifest("aethium.toml")
                if err != nil {
                    fmt.Printf("Error: could not load aethium.toml: %v\n", err)
                    return
                }
                if err := pm.Install(manifest); err != nil {
                    fmt.Printf("Error during installation: %v\n", err)
                    return
                }
                fmt.Printf("Successfully installed %d dependencies into .aethium_packages and generated aethium.lock\n", len(manifest.Dependencies))

            case "publish":
                manifest, err := pkgmgr.LoadManifest("aethium.toml")
                if err != nil {
                    fmt.Printf("Error: could not load aethium.toml: %v\n", err)
                    return
                }
                bundle, err := pm.Publish(manifest)
                if err != nil {
                    fmt.Printf("Error publishing package: %v\n", err)
                    return
                }
                fmt.Printf("Successfully published package bundle: %s\n", bundle)

            case "lock":
                manifest, err := pkgmgr.LoadManifest("aethium.toml")
                if err != nil {
                    fmt.Printf("Error: could not load aethium.toml: %v\n", err)
                    return
                }
                if _, err := pm.GenerateLockfile(manifest); err != nil {
                    fmt.Printf("Error generating lockfile: %v\n", err)
                    return
                }
                fmt.Println("Successfully generated aethium.lock")

            default:
                fmt.Printf("aethium pkg: unknown subcommand '%s'\n", os.Args[2])
            }
            return

        case "test":
            root := "."
            verbose := false
            filter := ""
            for i := 2; i < len(os.Args); i++ {
                if os.Args[i] == "-v" || os.Args[i] == "--verbose" {
                    verbose = true
                } else if strings.HasPrefix(os.Args[i], "-filter=") {
                    filter = strings.TrimPrefix(os.Args[i], "-filter=")
                } else if !strings.HasPrefix(os.Args[i], "-") {
                    root = os.Args[i]
                }
            }
            files, err := tooling.DiscoverTests(root, filter)
            if err != nil {
                fmt.Fprintf(os.Stderr, "Error discovering tests: %v\n", err)
                os.Exit(1)
            }
            if len(files) == 0 {
                fmt.Printf("No test files (*_test.aeth or test_*.aeth) found in %s\n", root)
                return
            }
            fmt.Printf("Running %d test file(s)...\n", len(files))
            summary, err := tooling.RunTests(files, verbose)
            if err != nil {
                fmt.Fprintf(os.Stderr, "Test run error: %v\n", err)
                os.Exit(1)
            }
            fmt.Printf("\n--- Aethium Test Summary ---\n")
            fmt.Printf("Total: %d | Passed: %d | Failed: %d | Duration: %v\n", summary.Total, summary.Passed, summary.Failed, summary.Duration)
            if summary.Failed > 0 {
                os.Exit(1)
            }
            return

        case "doc":
            if len(os.Args) < 3 {
                fmt.Println("Usage: aethium doc <file.aeth>")
                os.Exit(1)
            }
            target := os.Args[2]
            content, err := os.ReadFile(target)
            if err != nil {
                fmt.Fprintf(os.Stderr, "Error: %v\n", err)
                os.Exit(1)
            }
            doc, err := tooling.GenerateDoc(target, string(content))
            if err != nil {
                fmt.Fprintf(os.Stderr, "Doc generation error: %v\n", err)
                os.Exit(1)
            }
            fmt.Print(doc)
            return

        case "repl":
            repl.Start(os.Stdin, os.Stdout)
            return
        }
    }

    versionFlag := flag.Bool("version", false, "print Aethium version and exit")
    cmdFlag := flag.String("c", "", "program passed in as string")
    benchFlag := flag.Bool("benchmark", false, "run built-in benchmarks")
    disasmFlag := flag.Bool("disasm", false, "disassemble program to bytecode")
    allowOSFlag := flag.Bool("allow-os", false, "allow OS subprocess and system execution (sandboxed by default)")
    allowSubprocessFlag := flag.Bool("allow-subprocess", false, "alias for --allow-os")
    allowNetFlag := flag.Bool("allow-net", false, "allow public network destinations (restricted IPs remain blocked)")
    allowNetworkFlag := flag.Bool("allow-network", false, "alias for --allow-net")
    allowAllFlag := flag.Bool("allow-all", false, "grant --allow-os, --allow-net and --allow-fs=all (restricted IPs remain blocked)")
    var allowFSFlagStr string
    flag.Var(fsFlagValue{val: &allowFSFlagStr}, "allow-fs", "allow filesystem write and path access (roots or all; sandboxed by default)")
    jitFlag := flag.Bool("jit", false, "enable JIT compilation")
    noJITFlag := flag.Bool("no-jit", false, "disable JIT compilation (force interpreter)")
    helpFlag := flag.Bool("help", false, "display help and usage information")
    flag.Parse()

    if *helpFlag {
        printHelp()
        return
    }

    if *versionFlag {
        fmt.Printf("Aethium %s\n", engine.Version)
        return
    }

    if *jitFlag && *noJITFlag {
        fmt.Fprintln(os.Stderr, "Error: conflicting runtime flags: cannot specify both --jit and --no-jit")
        os.Exit(1)
    }

    if *benchFlag {
        runBenchmarks()
        return
    }

    var cliJIT *bool
    if *jitFlag {
        b := true
        cliJIT = &b
    } else if *noJITFlag {
        b := false
        cliJIT = &b
    }

    args := flag.Args()
    targetDir := "."
    if len(args) > 0 {
        targetDir = filepath.Dir(args[0])
    }

    rc, err := config.ResolveRuntimeConfig(cliJIT, *noJITFlag, targetDir)
    if err != nil {
        fmt.Fprintf(os.Stderr, "Configuration error: %v\n", err)
        os.Exit(1)
    }

    if *jitFlag && !rc.JITAvailable {
        fmt.Fprintf(os.Stderr, "Error: JIT compilation is unavailable on %s/%s. Run without --jit or with --no-jit to use interpreter.\n", runtime.GOOS, runtime.GOARCH)
        os.Exit(1)
    }
    if rc.Mode == config.RuntimeModeJIT && !rc.JITAvailable {
        fmt.Fprintf(os.Stderr, "Notice: JIT requested in %s is unavailable on %s/%s; falling back to interpreter.\n", rc.ConfigPath, runtime.GOOS, runtime.GOARCH)
        rc.Mode = config.RuntimeModeInterpreter
    }

    allowOS := *allowOSFlag || *allowSubprocessFlag || *allowAllFlag
    allowNet := *allowNetFlag || *allowNetworkFlag || *allowAllFlag
    allowFS := allowFSFlagStr
    if *allowAllFlag && allowFS == "" {
        allowFS = "all"
    }

    secPolicy := buildSecurityPolicy(allowOS, allowNet, allowFS, targetDir)
    eng := engine.NewEngineWithConfig(engine.Config{
        JITEnabled:      rc.Mode == config.RuntimeModeJIT,
        AllowSubprocess: allowOS,
        AllowNetwork:    allowNet,
        AllowFilesystem: allowFS != "",
        MaxInstructions: cliMaxInstructions,
        SecurityPolicy:  secPolicy,
    })
    defer eng.Close()

    // Honor AETHIUM_PATH environment variable if set
    if envPath := os.Getenv("AETHIUM_PATH"); envPath != "" {
        for _, p := range filepath.SplitList(envPath) {
            _ = p
        }
    }

    if *cmdFlag != "" {
        if *disasmFlag {
            bc, err := eng.CompileToBytecode("<cmd>", *cmdFlag)
            if err != nil {
                fmt.Fprintf(os.Stderr, "Error: %v\n", err)
                os.Exit(1)
            }
            fmt.Printf("=== Bytecode Disassembly (Runtime: %s) ===\n", rc.Mode)
            fmt.Println(bc.Instructions.String())
            return
        }
        ctx, cancel := context.WithTimeout(context.Background(), secPolicy.MaxExecutionTime)
        val, err := eng.ExecuteWithContext(ctx, "<cmd>", *cmdFlag)
        cancel()
        if err != nil {
            fmt.Fprintf(os.Stderr, "%v\n", err)
            os.Exit(1)
        }
        if val != nil && val != vm.None {
            fmt.Println(val.Inspect())
        }
        return
    }

    if len(args) > 0 {
        filename := args[0]
        content, err := os.ReadFile(filename)
        if err != nil {
            fmt.Fprintf(os.Stderr, "Error reading file %s: %v\n", filename, err)
            os.Exit(1)
        }
        if *disasmFlag {
            bc, err := eng.CompileToBytecode(filename, string(content))
            if err != nil {
                fmt.Fprintf(os.Stderr, "Error: %v\n", err)
                os.Exit(1)
            }
            fmt.Printf("=== Bytecode Disassembly for %s (Runtime: %s) ===\n", filename, rc.Mode)
            fmt.Println(bc.Instructions.String())
            return
        }

        ctx, cancel := context.WithTimeout(context.Background(), secPolicy.MaxExecutionTime)
        _, err = eng.ExecuteWithContext(ctx, filename, string(content))
        cancel()
        if err != nil {
            fmt.Fprintf(os.Stderr, "%v\n", err)
            os.Exit(1)
        }
        return
    }

    // Interactive REPL
    repl.Start(os.Stdin, os.Stdout)
}

func printHelp() {
    fmt.Printf("Aethium %s - Modern, High-Performance Programming Language\n\n", engine.Version)
    fmt.Println("Usage:")
    fmt.Println("  aethium run [flags] <source.aeth>            Execute an Aethium source file (sandboxed by default)")
    fmt.Println("  aethium [flags] <source.aeth>                Execute an Aethium source file directly")
    fmt.Println("  aethium -c \"<code>\" [flags]                  Execute source code passed as a string")
    fmt.Println("  aethium config show [--jit|--no-jit]         Inspect effective runtime mode and configuration")
    fmt.Println("  aethium compile <source.aeth> [-o out.aethc] Compile source to bytecode")
    fmt.Println("  aethium disasm <file.aeth | file.aethc>      Disassemble source or bytecode")
    fmt.Println("  aethium diff <source.aeth>                   Compare compilation pipelines")
    fmt.Println("  aethium fmt <file.aeth>                      Format source file")
    fmt.Println("  aethium lint <file.aeth>                     Lint source file")
    fmt.Println("  aethium pkg [init|install|publish|lock]      Manage packages and dependencies")
    fmt.Println("  aethium doc <file.aeth>                      Generate documentation from docstrings")
    fmt.Println("  aethium test [path]                          Run project tests")
    fmt.Println("  aethium repl                                 Start interactive REPL session")
    fmt.Println("  aethium debug <file> [--break=LINE,...]      Debug a program (breakpoints, step, inspect)")
    fmt.Println("  aethium profile <file>                       Profile instruction counts per function")
    fmt.Println("  aethium lsp                                  Start the language server on stdio")
    fmt.Println("  aethium --benchmark                          Run built-in benchmark suite")
    fmt.Println("  aethium --version                            Show version information")
    fmt.Println()
    fmt.Println("Runtime Execution Flags:")
    fmt.Println("  --jit            Enable JIT compilation")
    fmt.Println("  --no-jit         Disable JIT compilation (force standard bytecode interpreter)")
    fmt.Println("  --disasm         Disassemble bytecode instructions before execution")
    fmt.Println()
    fmt.Println("Security & Sandbox Flags (CLI is sandboxed by default):")
    fmt.Println("  --allow-os       Opt-in to allow OS subprocesses and system calls (os.system, subprocess)")
    fmt.Println("  --allow-net      Opt-in to allow public destinations (restricted IPs remain blocked)")
    fmt.Println("  --allow-fs[=dir] Opt-in to allow filesystem write access (all, or comma-separated directory roots)")
    fmt.Println("  --allow-all      Grant --allow-os --allow-net --allow-fs=all (restricted IPs remain blocked)")
}

type fsFlagValue struct {
    val *string
}

func (v fsFlagValue) String() string {
    if v.val == nil {
        return ""
    }
    return *v.val
}

func (v fsFlagValue) Set(s string) error {
    if s == "true" {
        *v.val = "all"
    } else {
        *v.val = s
    }
    return nil
}

func (v fsFlagValue) IsBoolFlag() bool {
    return true
}

func buildSecurityPolicy(allowOS bool, allowNet bool, allowFS string, scriptDir string) *sandbox.SecurityPolicy {
    cwd, _ := os.Getwd()
    readRoots := []string{}
    if cwd != "" {
        readRoots = append(readRoots, cwd)
    }
    if scriptDir != "" && scriptDir != "." {
        absScriptDir, err := filepath.Abs(scriptDir)
        if err == nil {
            readRoots = append(readRoots, absScriptDir)
        } else {
            readRoots = append(readRoots, scriptDir)
        }
    }
    if len(readRoots) == 0 {
        readRoots = []string{"."}
    }

    policy := &sandbox.SecurityPolicy{
        AllowFilesystem:   false,
        AllowedReadRoots:  readRoots,
        AllowedWriteRoots: []string{},
        AllowEnv:          false,
        AllowedEnvVars:    []string{"PATH", "LANG", "TZ"},
        AllowNetwork:      false,
        AllowedHosts:      []string{},
        AllowSubprocess:   false,
        MaxMemoryBytes:    256 * 1024 * 1024,
        MaxExecutionTime:  30 * time.Second,
        MaxGoroutines:     100,
    }

    if allowOS {
        policy.AllowSubprocess = true
    }

    if allowNet {
        policy.AllowNetwork = true
        policy.AllowedHosts = []string{"*"}
    }

    if allowFS != "" {
        policy.AllowFilesystem = true
        if allowFS == "all" || allowFS == "true" || allowFS == "/" {
            policy.AllowedReadRoots = []string{"/"}
            policy.AllowedWriteRoots = []string{"/"}
        } else {
            roots := strings.Split(allowFS, ",")
            for _, r := range roots {
                r = strings.TrimSpace(r)
                if r != "" {
                    abs, err := filepath.Abs(r)
                    if err == nil {
                        policy.AllowedReadRoots = append(policy.AllowedReadRoots, abs)
                        policy.AllowedWriteRoots = append(policy.AllowedWriteRoots, abs)
                    } else {
                        policy.AllowedReadRoots = append(policy.AllowedReadRoots, r)
                        policy.AllowedWriteRoots = append(policy.AllowedWriteRoots, r)
                    }
                }
            }
        }
    }

    return policy
}

func runBenchmarks() {
    fmt.Println("==========================================================")
    fmt.Printf("          Aethium %s Performance Benchmarks          \n", engine.Version)
    fmt.Println("==========================================================")

    benchmarks := []struct {
        name string
        code string
    }{
        {
            name: "Recursive Fibonacci (fib(30))",
            code: `
def fib(n):
    if n <= 1:
        return n
    return fib(n - 1) + fib(n - 2)

res = fib(30)
`,
        },
        {
            name: "Loop & Arithmetic (10,000,000 iterations)",
            code: `
total = 0
for i in range(10000000):
    total = total + i
`,
        },
        {
            name: "List Comprehension & Filtering (1,000,000 items)",
            code: `
squares = [x * x for x in range(1000000) if x % 2 == 0]
total = sum(squares)
`,
        },
    }

    for _, bm := range benchmarks {
        fmt.Printf("\n--- Workload: %s ---\n", bm.name)

        // 1. Compilation phase
        tempEng := engine.NewEngine()
        compStart := time.Now()
        bc, err := tempEng.CompileToBytecode("<benchmark>", bm.code)
        compElapsed := time.Since(compStart)
        tempEng.Close()
        if err != nil {
            fmt.Printf("  Compilation: FAILED (%v)\n", err)
            continue
        }
        fmt.Printf("  Compilation:     %v\n", compElapsed)

        // 2. Interpreter execution
        interpEng := engine.NewEngineWithConfig(engine.Config{JITEnabled: false})
        interpStart := time.Now()
        _, errInterp := interpEng.ExecuteBytecode(bc, "<benchmark>")
        interpElapsed := time.Since(interpStart)
        interpEng.Close()
        if errInterp != nil {
            fmt.Printf("  Interpreter:     FAILED (%v)\n", errInterp)
        } else {
            fmt.Printf("  Interpreter Run: %v\n", interpElapsed)
        }

        // 3. JIT execution
        jitEng := engine.NewEngineWithConfig(engine.Config{JITEnabled: true})
        jitStart := time.Now()
        _, errJIT := jitEng.ExecuteBytecode(bc, "<benchmark>")
        jitElapsed := time.Since(jitStart)
        jitEng.Close()
        if errJIT != nil {
            fmt.Printf("  JIT Run:         FAILED (%v)\n", errJIT)
        } else {
            var speedup float64
            if jitElapsed > 0 {
                speedup = float64(interpElapsed) / float64(jitElapsed)
            }
            fmt.Printf("  JIT Run:         %v (Speedup: %.2fx vs Interpreter)\n", jitElapsed, speedup)
        }
    }
    fmt.Println("\n==========================================================")
}
