# The Aethium Language Specification (SPECIFICATION.md)

Version: 1.4.0  
Status: Formal Language Definition

---

## 1. Introduction

Aethium is an expressive, high-performance programming language combining Python-like clean syntax and semantics with Go's lightweight concurrency model (goroutines and channels) and ahead-of-time/just-in-time bytecode execution.

---

## 2. Lexical Structure

### 2.1 Character Set & Encoding
Aethium source files are UTF-8 encoded text files, typically using the `.aeth` extension.

### 2.2 Comments
- Single-line comments begin with `#` and extend to the end of the physical line.
- Docstrings are string literals appearing as the first statement in a module, class, or function body.

### 2.3 Identifiers & Keywords
Identifiers start with a letter (`a-z`, `A-Z`) or underscore `_`, followed by letters, digits, or underscores.

Reserved keywords:
`def`, `class`, `return`, `if`, `elif`, `else`, `while`, `for`, `in`, `break`, `continue`, `pass`, `import`, `from`, `as`, `try`, `except`, `finally`, `raise`, `with`, `global`, `nonlocal`, `assert`, `del`, `yield`, `lambda`, `and`, `or`, `not`, `is`, `go`, `chan`, `async`, `await`, `match`, `case`.

### 2.4 Literals
- **Integers**: Decimal (`123`), Hex (`0x1F`), Binary (`0b1010`), Octal (`0o755`), with optional underscore separators (`1_000_000`).
- **Floats**: Standard (`3.14159`), Scientific (`1e-4`).
- **Complex**: Numbers with imaginary component suffix `j` or `J` (`2 + 3j`).
- **Strings**: Single or double quotes (`'...'`, `"..."`), triple-quoted multi-line (`'''...'''`, `"""..."""`), formatted f-strings (`f"value={x}"`), and raw strings (`r"\n"`).
- **Bytes**: Prefixed with `b` (`b"hello"`).
- **Booleans**: `True` and `False`.
- **None**: `None`.
- **Ellipsis**: `...`.

---

## 3. Types and Values

### 3.1 Type Hierarchy
- **Primitive Values**: `int` (64-bit signed), `float` (64-bit IEEE 754), `complex`, `bool`, `str`, `bytes`, `NoneType`.
- **Containers**: `list` (mutable sequence), `tuple` (immutable sequence), `dict` (hash map preserving insertion order), `set` (unique hash set), `frozenset`.
- **Callables**: `function`, `closure`, `builtin_function_or_method`, `method`, `classmethod`, `staticmethod`.
- **OOP Types**: `type` (classes), `instance` (class instances), `property`, `super`.
- **Concurrency Types**: `channel` (FIFO typed communication pipeline), `coroutine` (async execution unit).
- **Streams & Generators**: `generator`, `range`, `iterator`.

### 3.2 Truthiness
An object evaluates to `False` in boolean contexts if:
- It is `None` or `False`.
- It is a numeric zero (`0`, `0.0`, `0j`).
- It is an empty sequence or collection (`""`, `b""`, `[]`, `()`, `{}`, `set()`).
- It is an instance defining `__bool__()` returning `False`, or `__len__()` returning `0`.

All other values evaluate to `True`.

### 3.3 Equality and Hashing
- Two objects are compared for equality using `==` and `!=`.
- For primitive types and containers, structural equality is performed recursively.
- For instances of custom classes:
  - If `__eq__(self, other)` is defined, it is invoked to determine equality.
  - If `__hash__(self)` is defined, it must return an integer hash.
  - Objects used as dictionary keys or set members must be hashable. If two objects compare equal via `__eq__`, their `__hash__` must produce the identical hash key.

---

## 4. Expressions and Operators

### 4.1 Operator Precedence (Lowest to Highest)
1. `:=` (Walrus assignment)
2. `lambda`
3. `if - else` (Ternary conditional)
4. `or`
5. `and`
6. `not`
7. Comparisons: `==`, `!=`, `<`, `<=`, `>`, `>=`, `in`, `not in`, `is`, `is not`
8. Bitwise OR `|`
9. Bitwise XOR `^`
10. Bitwise AND `&`
11. Shift operators: `<<`, `>>`
12. Arithmetic addition and subtraction: `+`, `-`
13. Multiplication, division, modulo: `*`, `/`, `//`, `%`, `@`
14. Unary operations: `+x`, `-x`, `~x`
15. Exponentiation: `**`
16. Await expression: `await x`
17. Primary expressions: indexing `a[i]`, slicing `a[i:j:k]`, call `f(...)`, attribute access `a.b`.

### 4.2 Comprehensions
Aethium supports list, set, dict, and generator comprehensions with single or multiple nested `for` and `if` filter clauses:
```python
# Multiple nested for clauses
pairs = [(x, y) for x in range(3) for y in range(2) if x != y]

# Nested dictionary comprehension
matrix = {r: {c: r * c for c in range(3)} for r in range(3)}
```

---

## 5. Statements and Control Flow

### 5.1 Assignment & Chained Assignment
- Simple: `x = 10`
- Augmented: `x += 5`, `x *= 2`
- Chained Assignment: `a = b = c = expr`
  - Guarantees single evaluation of the right-hand side expression `expr`.
  - The evaluated object is bound successively to targets `a`, `b`, and `c`.
  - When evaluating expressions yielding mutable references (such as `a = b = [1, 2]`), both `a` and `b` reference the exact same underlying object (`a is b == True`).
  - Supports chained assignments to identifiers, attribute references (`obj.prop = target = val`), and indexed containers (`arr[0] = target = val`).
- Target destructuring: `x, y = 1, 2`
- Type annotation assignment: `count: int = 0`

### 5.2 Control Structures
- `if condition: ... elif condition: ... else: ...`
- `while condition: ... else: ...`
- `for item in iterable: ... else: ...`
- `break` and `continue` control loop iteration.
- `match value:` with `case pattern:` structural pattern matching.

### 5.3 Exception Handling
```python
try:
    risky_operation()
except ValueError as e:
    handle_value_error(e)
except (TypeError, KeyError) as e:
    handle_other(e)
else:
    no_exception_occurred()
finally:
    always_cleanup()
```

---

## 6. Functions, Closures, and Async

### 6.1 Function Definition
```python
def greet(name: str, greeting: str = "Hello", *args, **kwargs) -> str:
    """Greets a user."""
    return f"{greeting}, {name}!"
```
- Parameters support defaults, `*varargs`, and `**kwargs`.
- Type annotations are stored in `__annotations__` at runtime and are non-enforcing.
- Functions capture lexical environment creating closures.

### 6.2 Async / Await and Coroutines
Aethium provides native coroutines using `async def` and `await`:
```python
async def fetch_user(uid: int):
    return {"id": uid, "name": "Alice"}

async def main():
    user = await fetch_user(42)
    return user
```
- Invoking an `async def` function returns a `coroutine` object without executing immediately.
- `await coro` evaluates the coroutine to completion and produces the result value.
- `await ch` receives from an Aethium channel.

---

## 7. Concurrency Model

### 7.1 Goroutine Spawning (`go` / `spawn`)
Aethium programs can launch concurrent executions using the `go` statement:
```python
def worker(id, ch):
    ch.send(f"Done {id}")

results = chan(5)
for i in range(5):
    go worker(i, results)
```
- Goroutines execute concurrently backed by Go's M:N scheduler.
- Uncaught exceptions or panics within a spawned goroutine are isolated and recorded without crashing the parent VM instance.

### 7.2 Channels (`chan`)
Channels provide thread-safe FIFO communication between goroutines:
- Unbuffered: `c = chan()` (blocks sender until receiver is ready).
- Buffered: `c = chan(capacity)` (blocks sender when buffer is full).
- Methods: `.send(val)`, `.recv()`, `.close()`.

---

## 8. Object-Oriented Programming

### 8.1 Classes and Inheritance
Classes support single and multiple inheritance, resolved via the **C3 Method Resolution Order (MRO)** algorithm:
```python
class Base:
    def identify(self):
        return "Base"

class Child(Base):
    def identify(self):
        return f"Child -> {super().identify()}"
```

### 8.2 Special / Dunder Methods
- Initialization: `__init__(self, ...)`
- Representation: `__repr__(self)`, `__str__(self)`
- Hashing & Equality: `__hash__(self)`, `__eq__(self, other)`
- Operators: `__add__`, `__sub__`, `__mul__`, `__truediv__`, `__floordiv__`, etc.
- Indexing & Containers: `__getitem__`, `__setitem__`, `__delitem__`, `__len__`, `__contains__`
- Iteration: `__iter__`, `__next__`
- Context Manager: `__enter__`, `__exit__`
- Attributes: `__getattr__`, `__setattr__`

---

## 9. Modules and Packages

### 9.1 Module Loading
Modules are imported using `import module_name` or `from module_name import symbol`.
Module lookup searches:
1. Standard library built-in modules.
2. Directories in `sys.path`.
3. Current working directory.

Loaded modules are cached in `sys.modules`.

---

## 10. Bytecode and Virtual Machine Architecture

### 10.1 Stack-Based VM
The Aethium VM is a stack-based abstract machine executing 8-bit opcodes.
Frames encapsulate operand stacks, local variable arrays, instruction pointers, and parent closure references.

### 10.2 Compiler Optimization Passes
1. **Constant Folding**: Binary and unary arithmetic/bitwise operations on literal constants are computed at compile time.
2. **Dead Code Elimination**: Branches guarded by known constant booleans (e.g., `if False:`) and unreached instructions after unconditional jumps/returns are pruned.
3. **Peephole Optimization**: Consecutive redundant instructions (such as `OpPop` following a value discard) are streamlined.

---

## 11. Security and Sandboxing

The Aethium runtime provides configurable host security boundaries and resource limits:
- `AllowSubprocess` (`--allow-subprocess`): Enables access to the `subprocess` module.
- `AllowNetwork` (`--allow-network`): Enables network access via `http` and `socket` modules.
- `AllowFilesystem`: Enables filesystem reads/writes. In restricted sandbox mode, unauthorized I/O raises `PermissionError`.
- `AllowEnv`: Enables reading host environment variables via `os.environ` and `os.getenv`.
- `MaxRecursion`: Maximum call frame depth (default 1000). Exceeding raises `RecursionError`.
- `MaxInstructions`: Maximum total instructions before execution termination, raising `ResourceLimitError`.
- `MaxGoroutines`: Maximum active concurrently running background goroutines. Exceeding raises `ResourceLimitError`.

Without permission flags, unauthorized host capabilities result in a `PermissionError`.

---

## 12. Concurrency and Goroutine Mechanics

### 12.1 Spawning Workers
The `go` or `spawn` keyword dispatches any callable function to run in a dedicated Go goroutine:
```python
ch = chan(10)
def worker(task_id):
    result = compute(task_id)
    ch.send(result)

for i in range(10):
    go worker(i)
```

### 12.2 Channel Semantics
- `chan(size)`: Instantiates a channel. Size 0 denotes an unbuffered channel (synchronous rendezvous); size > 0 creates a buffered FIFO queue.
- `ch.send(value)`: Pushes a value into the channel. Blocks if the buffer is full. Raises `RuntimeError` if sent on a closed channel.
- `ch.recv()`: Pops the next value from the channel. Blocks until data is available. Returns `None` if closed and drained.
- `ch.close()`: Closes the channel, waking any waiting receivers and preventing further sends.

### 12.3 Goroutine Lifecycle & Error Isolation
1. **WaitGroup Tracking**: Every spawned goroutine is registered with the engine's internal `sync.WaitGroup`.
2. **Panic Recovery**: If a background goroutine panics, the runtime catches the panic via `recover()`, formats the stack trace, and logs it to the engine's error collector without crashing the host process.
3. **Graceful Drain**: `engine.Close()` or `engine.WaitGoroutines()` ensures all background workers finish execution before the runtime exits.

---

## 13. Foreign Function Interface (FFI) and Go Interoperability

### 13.1 Type Conversion Matrix

| Go Type | Aethium Type | Conversion Guarantees |
|---------|--------------|-----------------------|
| `int`, `int32`, `int64` | `int` | Exact 64-bit integer representation |
| `float32`, `float64` | `float` | IEEE 754 double precision |
| `bool` | `bool` | `True` / `False` |
| `string` | `str` | UTF-8 encoded string |
| `[]byte` | `bytes` | Immutable binary byte sequence |
| `[]interface{}`, slices | `list` | Elements converted recursively |
| `map[string]interface{}` | `dict` | Key/value converted recursively |
| Go `struct` | `dict` | Exported struct fields mapped to dict keys |
| `error` | `Exception` | Go error wrapped as Aethium Exception |
| `func(...Value) Value` | Builtin Function | Directly invokable with runtime argument validation |

### 13.2 Host Function and Module Registration
Go host code can expose functions and modules directly to the Aethium VM using the FFI registry:
```go
ffi.DefaultRegistry.RegisterFunction("calculate_hash", func(args ...vm.Value) (vm.Value, error) {
    // Process arguments and return Aethium Value
    return vm.StringValue("hash_result"), nil
})
```

---

## 14. Package and Module Architecture

### 14.1 Package Directories and `__init__.aeth`
A directory containing an `__init__.aeth` file is recognized as a package. Importing the directory executes `__init__.aeth` and exposes its top-level bindings as attributes of the package module.

### 14.2 Relative Imports
Modules within a package hierarchy can resolve sibling and parent modules using relative dot syntax:
```python
from .utils import helper_func
from ..config import settings
```

---

## 15. CLI Tooling Reference

Aethium includes a unified developer toolchain invoked via the `aethium` CLI:
- `aethium check <file>`: Performs static syntax parsing and semantic verification without running the code.
- `aethium fmt <file>`: Formats source code according to canonical Aethium indentation and styling rules.
- `aethium lint <file>`: Analyzes source code for style errors, unused variables, and potential bugs.
- `aethium dis <file>`: Disassembles source code into annotated bytecode mnemonics and operand offsets.
- `aethium test [dir]`: Discovers and executes automated unit tests and test assertions.
- `aethium diff <file1.aethc> <file2.aethc>`: Compares compiled bytecode files, reporting instruction length mismatches and byte differences.
- `aethium pack <dir> -o <pkg.aethp>`: Archives source files and compiled bytecode into a redistributable package.
- `aethium unpack <pkg.aethp> -d <dir>`: Extracts and validates an Aethium package archive.

---

## 16. Complete Bytecode Opcode Reference

| Opcode | Mnemonic | Operands | Stack Effect | Description |
|--------|----------|----------|--------------|-------------|
| 0x00 | `OpHalt` | None | `[] -> []` | Terminates VM execution |
| 0x01 | `OpConstant` | uint16 (const index) | `[] -> [value]` | Pushes constant from pool |
| 0x02 | `OpPop` | None | `[value] -> []` | Discards top of stack |
| 0x03 | `OpDup` | None | `[value] -> [value, value]` | Duplicates top of stack |
| 0x04 | `OpRot2` | None | `[a, b] -> [b, a]` | Swaps top two elements |
| 0x05 | `OpRot3` | None | `[a, b, c] -> [c, a, b]` | Rotates top three elements |
| 0x06 | `OpTrue` | None | `[] -> [True]` | Pushes boolean True |
| 0x07 | `OpFalse` | None | `[] -> [False]` | Pushes boolean False |
| 0x08 | `OpNone` | None | `[] -> [None]` | Pushes None object |
| 0x09 | `OpAdd` | None | `[a, b] -> [a + b]` | Adds top two values |
| 0x0A | `OpSub` | None | `[a, b] -> [a - b]` | Subtracts b from a |
| 0x0B | `OpMul` | None | `[a, b] -> [a * b]` | Multiplies top two values |
| 0x0C | `OpDiv` | None | `[a, b] -> [a / b]` | Floating-point division |
| 0x0D | `OpFloorDiv`| None | `[a, b] -> [a // b]` | Integer floor division |
| 0x0E | `OpMod` | None | `[a, b] -> [a % b]` | Modulo remainder |
| 0x0F | `OpPow` | None | `[a, b] -> [a ** b]` | Exponentiation |
| 0x10 | `OpBitAnd` | None | `[a, b] -> [a & b]` | Bitwise AND |
| 0x11 | `OpBitOr` | None | `[a, b] -> [a \| b]` | Bitwise OR |
| 0x12 | `OpBitXor` | None | `[a, b] -> [a ^ b]` | Bitwise XOR |
| 0x13 | `OpBitNot` | None | `[a] -> [~a]` | Bitwise NOT |
| 0x14 | `OpLShift` | None | `[a, b] -> [a << b]` | Bitwise left shift |
| 0x15 | `OpRShift` | None | `[a, b] -> [a >> b]` | Bitwise right shift |
| 0x16 | `OpMinus` | None | `[a] -> [-a]` | Unary negation |
| 0x17 | `OpPlus` | None | `[a] -> [+a]` | Unary positive |
| 0x18 | `OpEqual` | None | `[a, b] -> [a == b]` | Equality test |
| 0x19 | `OpNotEqual`| None | `[a, b] -> [a != b]` | Inequality test |
| 0x1A | `OpLessThan`| None | `[a, b] -> [a < b]` | Less-than test |
| 0x1B | `OpGreaterThan`| None | `[a, b] -> [a > b]`| Greater-than test |
| 0x1C | `OpLessEqual`| None | `[a, b] -> [a <= b]`| Less-or-equal test |
| 0x1D | `OpGreaterEqual`| None | `[a, b] -> [a >= b]`| Greater-or-equal test |
| 0x1E | `OpIn` | None | `[item, container] -> [bool]` | Membership test |
| 0x1F | `OpNotIn` | None | `[item, container] -> [bool]` | Negative membership |
| 0x20 | `OpIs` | None | `[a, b] -> [a is b]` | Identity comparison |
| 0x21 | `OpIsNot` | None | `[a, b] -> [a is not b]` | Negative identity |
| 0x22 | `OpNot` | None | `[a] -> [not a]` | Logical boolean NOT |
| 0x23 | `OpJump` | uint16 (offset) | `[] -> []` | Unconditional jump |
| 0x24 | `OpJumpIfFalse` | uint16 (offset) | `[cond] -> []` | Jumps if false, pops condition |
| 0x25 | `OpJumpIfTrue` | uint16 (offset) | `[cond] -> []` | Jumps if true, pops condition |
| 0x26 | `OpJumpIfFalseOrPop` | uint16 (offset) | `[cond] -> [cond]` (if false) | Short-circuit boolean AND |
| 0x27 | `OpJumpIfTrueOrPop` | uint16 (offset) | `[cond] -> [cond]` (if true) | Short-circuit boolean OR |
| 0x28 | `OpGetGlobal` | uint16 (name index) | `[] -> [value]` | Loads global variable |
| 0x29 | `OpSetGlobal` | uint16 (name index) | `[value] -> []` | Assigns global variable |
| 0x2A | `OpGetLocal` | uint16 (local index) | `[] -> [value]` | Loads local variable |
| 0x2B | `OpSetLocal` | uint16 (local index) | `[value] -> []` | Assigns local variable |
| 0x2C | `OpCall` | uint16 (arg count) | `[fn, args...] -> [result]` | Invokes callable object |
| 0x2D | `OpReturnValue` | None | `[result] -> [result]` | Returns value from frame |
| 0x2E | `OpReturnNone` | None | `[] -> [None]` | Returns None from frame |
| 0x2F | `OpBuildList` | uint16 (count) | `[items...] -> [list]` | Constructs list object |
| 0x30 | `OpBuildTuple` | uint16 (count) | `[items...] -> [tuple]` | Constructs tuple object |
| 0x31 | `OpBuildDict` | uint16 (pair count) | `[k1, v1...] -> [dict]` | Constructs dict object |
| 0x32 | `OpBuildSet` | uint16 (count) | `[items...] -> [set]` | Constructs set object |
| 0x33 | `OpGetIndex` | None | `[obj, index] -> [val]` | Subscript index access |
| 0x34 | `OpSetIndex` | None | `[obj, index, val] -> []` | Subscript index assignment |
| 0x35 | `OpSlice` | None | `[obj, start, stop, step] -> [slice]` | Slicing operation |
| 0x36 | `OpGetAttr` | uint16 (name index) | `[obj] -> [attr]` | Attribute lookup |
| 0x37 | `OpSetAttr` | uint16 (name index) | `[obj, val] -> []` | Attribute assignment |
| 0x38 | `OpImport` | uint16 (name index) | `[] -> [module]` | Imports module |
| 0x39 | `OpImportFrom` | uint16 (name index) | `[module] -> [symbol]` | Imports attribute from module |
| 0x3A | `OpGoSpawn` | uint16 (arg count) | `[fn, args...] -> []` | Dispatches worker to goroutine |
| 0x3B | `OpMakeChannel` | None | `[size] -> [channel]` | Creates channel |
| 0x3C | `OpSendChannel` | None | `[channel, value] -> []` | Sends value to channel |
| 0x3D | `OpRecvChannel` | None | `[channel] -> [value]` | Receives value from channel |
| 0x3E | `OpYield` | None | `[value] -> [value]` | Generator value yield |
| 0x3F | `OpRaise` | None | `[exc] -> []` | Raises exception |

---

## 9. Compiler & Bytecode Optimizations (v1.4.0)

Aethium v1.4.0 incorporates single-tier JIT compilation and virtual machine optimizations:

### 9.1 Bytecode Jump-Chain Threading & Flattening
During code generation, the `OptimizeBytecode` pass traverses emitted instructions and threads jump destinations. Consecutive jumps (`OpJump -> OpJump -> Target`) are flattened to jump directly to the terminal target, reducing VM dispatch steps in loops and branch structures.

### 9.2 Fast-Path Integer Arithmetic & Peephole Fusing
Hot inner-loop patterns are executed via high-throughput fast paths:
- Direct 64-bit integer evaluation in `OpAdd`, `OpSub`, `OpMul`, `OpDiv`, `OpMod`, and comparison opcodes.
- Peephole condition fusing:
  - Fused loop condition: `i * i <= n` (`OpMul` + `OpGetLocal` + `OpLessEqual` + `OpJumpIfFalse`) directly steps the loop without pushing/popping intermediate boolean objects.
  - Fused divisor check: `n % i == 0` (`OpMod` + `OpConstant(0)` + `OpEqual` + `OpJumpIfFalse`) evaluates remainder and branch directly.
- These optimizations yield over **2.17x speedup** on compute-heavy benchmarks (e.g. `count_primes(200_000)` executing in ~0.370s vs v1.3.0 baseline of 0.805s).

### 9.3 Inlined Local Access & Zero-Allocation Closure Calls
- Local variables in function frames are accessed directly via stack pointer offsets.
- Monomorphic non-generator, non-async function calls with matching positional argument counts reuse the caller's stack frame slice, eliminating frame object heap allocations in tight loops.

### 9.4 Robust Language Semantics & Safety
- **Chained Assignment**: Supports arbitrary assignment targets including identifiers (`a = b = 1`), attributes (`o1.x = o2.y = 2`), index targets (`l1[0] = l2[1] = 3`), slice targets (`l1[0:2] = l2[2:4] = [1, 2]`), and sequence unpacking (`(a, b) = (c, d) = (10, 20)`), evaluated strictly left-to-right with right-hand value preservation.
- **Malformed Bytecode Validation**: Comprehensive guards reject invalid opcode bytes, out-of-range local/global/constant indexes, truncated operands, and invalid jump targets with clear `BytecodeError` exceptions.
- **Concurrency & Goroutine Lifecycle**: Thread-safe global resolution with RWMutex, goroutine error recording (`DrainGoroutineErrors`), synchronization (`WaitGoroutines`), and context cancellation guards.


