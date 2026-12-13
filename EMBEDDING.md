# Embedding Aethium in Go

Aethium provides a clean Go API for embedding the interpreter, JIT compiler, and sandboxed execution engine in host Go applications.

---

## 1. Quick Start

```go
package main

import (
    "fmt"
    "log"

    "aethium/pkg/engine"
)

func main() {
    // Create an engine instance
    eng := engine.NewEngine()
    defer eng.Close()

    // Execute Aethium source code
    val, err := eng.Execute("script.aeth", `
def greet(name):
    return "Hello, " + name + " from Aethium!"

result = greet("Gopher")
`)
    if err != nil {
        log.Fatalf("execution error: %v", err)
    }

    // Inspect results
    globals := eng.Globals()
    fmt.Println(globals["result"].Inspect())
}
```

---

## 2. Engine Configuration

Use `engine.NewEngineWithConfig(cfg)` to configure execution parameters and security limits:

```go
cfg := engine.Config{
    AllowFilesystem: true,
    AllowEnv:        false,
    AllowNetwork:    false,
    AllowSubprocess: false,
    JITEnabled:      true,
    MaxRecursion:    1000,
    MaxInstructions: 10000000,
}
eng := engine.NewEngineWithConfig(cfg)
defer eng.Close()
```

---

## 3. Sandboxing Untrusted Code

Aethium includes an adversarial-hardened sandbox:

```go
policy := sandbox.DefaultStrictPolicy()
policy.AllowedReadRoots = []string{"/app/sandbox"}
policy.AllowNetwork = false

cfg := engine.Config{
    SecurityPolicy:  policy,
    AllowFilesystem: true,
}
eng := engine.NewEngineWithConfig(cfg)
```
