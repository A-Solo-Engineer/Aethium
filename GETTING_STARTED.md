# Getting Started with Aethium

Welcome to **Aethium**, a programming language that brings Python's familiar ergonomics and syntax to Go's runtime, featuring first-class CSP concurrency (`go` and `chan`), an optimizing bytecode VM, and an optional native JIT compiler.

On Windows, Aethium runs with the bytecode interpreter because native JIT
execution is not currently available there.

---

## 1. Installation

### Prebuilt Binaries

Download prebuilt setup installers for Windows, macOS, or Linux from the [Releases](https://github.com/A-Solo-Engineer/Aethium/releases):

- **Windows:** Run `AethiumSetup-1.4.0-windows.exe`
- **macOS / Linux:**
  ```bash
  chmod +x AethiumSetup-1.4.0-linux
  ./AethiumSetup-1.4.0-linux
  ```

### Building From Source

Aethium requires **Go 1.22+**.

```bash
git clone https://github.com/A-Solo-Engineer/Aethium.git
cd Aethium
go build -o aethium ./cmd/aethium       # Linux / macOS
# or
go build -o aethium.exe ./cmd/aethium   # Windows
```

Verify your installation:
```bash
aethium version
```

---

## 2. Running Aethium Code

### Interactive REPL

Start an interactive session:
```bash
aethium
```

```python
>>> message = "Hello, Aethium!"
>>> print(message)
Hello, Aethium!
>>> exit()
```

### Running a Script

Create a file named `hello.aeth`:
```python
# hello.aeth
def greet(name):
    return f"Hello, {name}!"

print(greet("World"))
```

Execute it with the `aethium` CLI:
```bash
aethium hello.aeth
```

### One-Liners

Run inline code with `-c`:
```bash
aethium -c "print(sum([x * x for x in range(10)]))"
```

---

## 3. Core Language Features

### Functions and Control Flow

```python
def classify(n):
    if n > 0:
        return "positive"
    elif n < 0:
        return "negative"
    else:
        return "zero"

for i in [-1, 0, 1]:
    print(i, classify(i))
```

### Classes and Inheritance

Aethium provides Python-like object orientation with multiple inheritance and C3 MRO linearization:

```python
class Animal:
    def __init__(self, name):
        self.name = name

    def speak(self):
        return "..."

class Dog(Animal):
    def speak(self):
        return f"{self.name} says woof!"

d = Dog("Buddy")
print(d.speak())
```

### Concurrency: Goroutines and Channels

Goroutines and channels are native first-class primitives in Aethium:

```python
def worker(jobs, results):
    while True:
        task = jobs.recv()
        if task is None:
            break
        results.send(task * task)

jobs = chan(10)
results = chan(10)

# Launch concurrent workers
for _ in range(3):
    go worker(jobs, results)

# Dispatch work
for n in range(1, 6):
    jobs.send(n)

# Send termination signals
for _ in range(3):
    jobs.send(None)

# Collect results
for _ in range(5):
    print("Result:", results.recv())
```

---

## 4. Package Management

Aethium includes a built-in package manager:

1. **Initialize a project manifest:**
   ```bash
   aethium pkg init my_app
   ```
   This creates `aethium.toml` in the current directory.

2. **Specify dependencies:**
   Add packages to `aethium.toml`:
   ```toml
   [package]
   name = "my_app"
   version = "1.0.0"
   entrypoint = "main.aeth"

   [dependencies]
   requests = "^1.0.0"
   ```

3. **Install dependencies:**
   ```bash
   aethium pkg install
   ```
   Packages are installed into the canonical `./.aethium_packages/` directory and pinned in `aethium.lock`.

4. **Import installed packages:**
   ```python
   import requests
   ```

Add `.aethium_packages/` (and `./aethium_modules/` if vendoring local modules) to your `.gitignore`.

For more details, see [PACKAGES.md](PACKAGES.md).

---

## 5. Embedding Aethium in Go

Aethium can be embedded directly into Go applications:

```go
package main

import (
    "fmt"
    "aethium/pkg/engine"
    "aethium/pkg/sandbox"
)

func main() {
    eng := engine.NewEngineWithConfig(engine.Config{
        JITEnabled:     true,
        SecurityPolicy: sandbox.DefaultStrictPolicy(),
    })
    defer eng.Close()

    val, err := eng.Execute("demo.aeth", `
result = 6 * 7
print("Calculated:", result)
`)
    if err != nil {
        panic(err)
    }
    fmt.Println("Completed with result:", val)
}
```

For full embedding instructions, see [EMBEDDING.md](EMBEDDING.md).

---

## 6. Further Documentation

- [SPECIFICATION.md](SPECIFICATION.md) — Formal syntax and semantics specification
- [STDLIB.md](STDLIB.md) — Standard library modules reference
- [PACKAGES.md](PACKAGES.md) — Package manager and registry guide
- [BENCHMARKS.md](BENCHMARKS.md) — Performance benchmarks and methodology
- [COMPARISON.md](COMPARISON.md) — Feature and performance comparison with Python, Go, and Rust
- [EMBEDDING.md](EMBEDDING.md) — Embedding engine in Go applications
- [JIT.md](JIT.md) — Native JIT compiler architecture
- [SECURITY.md](SECURITY.md) — Sandbox security policies and restrictions
- [CHANGELOG.md](CHANGELOG.md) — Release history and notes
- [LICENSE.md](LICENSE.md) — GNU Affero General Public License v3
- [NOTICES.md](NOTICES.md) — Third-party notices and licenses
