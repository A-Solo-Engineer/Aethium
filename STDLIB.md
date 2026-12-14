# Aethium Standard Library Documentation (STDLIB.md)

Version: 1.4.0  
Status: Official Specification & Reference Manual

---

## Table of Contents
1. [Core Modules](#1-core-modules)
   - [math](#math)
   - [time](#time)
   - [os](#os)
   - [sys](#sys)
   - [json](#json)
   - [random](#random)
   - [re](#re)
   - [string](#string)
2. [Data Structures & Utilities](#2-data-structures--utilities)
   - [collections](#collections)
   - [itertools](#itertools)
   - [functools](#functools)
   - [dataclasses](#dataclasses)
   - [copy](#copy)
   - [struct](#struct)
   - [weakref](#weakref)
3. [Concurrency & Synchronization](#3-concurrency--synchronization)
   - [sync](#sync)
4. [File System & I/O](#4-file-system--io)
   - [io](#io)
   - [pathlib](#pathlib)
   - [csv](#csv)
   - [xml](#xml)
5. [Diagnostics & Developer Tooling](#5-diagnostics--developer-tooling)
   - [logging](#logging)
   - [unittest](#unittest)
   - [cProfile / profile](#cprofile--profile)
   - [argparse](#argparse)
   - [ast](#ast)
6. [Networking & Subprocesses (Sandboxed)](#6-networking--subprocesses-sandboxed)
   - [http](#http)
   - [socket](#socket)
   - [subprocess](#subprocess)

---

## 1. Core Modules

### `math`
Mathematical functions and floating-point constants.

#### Constants
- `pi`: Archimedes' constant $\pi \approx 3.141592653589793$
- `e`: Euler's number $e \approx 2.718281828459045$
- `tau`: Circle constant $\tau = 2\pi \approx 6.283185307179586$
- `inf`: Positive infinity
- `nan`: IEEE 754 floating-point Not-a-Number

#### Functions
- `sqrt(x)`: Returns the square root of $x$. Raises `ValueError` if $x < 0$.
- `sin(x)`, `cos(x)`, `tan(x)`: Trigonometric functions for radian angle $x$.
- `asin(x)`, `acos(x)`, `atan(x)`, `atan2(y, x)`: Inverse trigonometric functions.
- `floor(x)`, `ceil(x)`, `trunc(x)`: Rounding down, rounding up, and integer truncation.
- `abs(x)`, `fabs(x)`: Absolute value of $x$.
- `exp(x)`: Natural exponential $e^x$.
- `log(x[, base])`: Natural logarithm or logarithm to optional `base`.
- `log2(x)`, `log10(x)`: Base-2 and Base-10 logarithms.
- `pow(x, y)`: Calculates $x^y$.
- `hypot(*args)`: Euclidean distance / norm.
- `degrees(rad)`, `radians(deg)`: Angle conversions between degrees and radians.
- `factorial(n)`: Factorial of non-negative integer $n$.
- `gcd(a, b)`: Greatest common divisor of integers $a$ and $b$.

---

### `time`
Time measurement, delays, and timestamp conversions.

#### Functions
- `time()`: Returns current Unix epoch time in seconds as `float`.
- `sleep(secs)`: Suspends execution of current thread/goroutine for `secs` seconds (accepts float or int).
- `perf_counter()`: High-precision monotonic performance counter for benchmarking.
- `monotonic()`: Monotonic clock timestamp unaffected by system clock updates.
- `ctime([secs])`: Formats epoch seconds into human-readable date string.
- `strftime(format[, tuple_time])`: Formats time according to format string.
- `localtime([secs])`: Converts timestamp into local time dictionary/structure.
- `gmtime([secs])`: Converts timestamp into UTC time dictionary/structure.

---

### `os`
Operating system interface and filesystem utilities.

#### Attributes & Functions
- `environ`: Dictionary containing environment variables.
- `getenv(name, default=None)`: Retrieves environment variable `name` or returns `default`.
- `putenv(key, value)`: Sets environment variable.
- `getcwd()`: Returns current working directory path string.
- `chdir(path)`: Changes current working directory.
- `listdir(path=".")`: Returns list of filenames in given directory.
- `mkdir(path)`: Creates single directory.
- `remove(path)` / `unlink(path)`: Deletes file path.
- `rmdir(path)`: Deletes empty directory.
- `os.path`:
  - `exists(p)`: Returns `True` if path exists.
  - `isfile(p)`: Returns `True` if path points to a regular file.
  - `isdir(p)`: Returns `True` if path points to a directory.
  - `join(*parts)`: Joins path components using system separator.
  - `split(p)`: Splits path into `(head, tail)`.
  - `dirname(p)`: Returns directory portion of path.
  - `basename(p)`: Returns filename portion of path.
  - `abspath(p)`: Returns normalized absolute path.
  - `getsize(p)`: Returns file size in bytes.
  - `sep`: System path separator string (`/` or `\`).

---

### `sys`
Runtime interpreter access, arguments, and standard streams.

#### Attributes
- `argv`: List of command-line arguments passed to script.
- `version`: Aethium runtime version string (e.g., `"1.4.0"`).
- `platform`: Target operating system identifier (`"linux"`, `"darwin"`, `"windows"`).
- `path`: List of strings specifying module search paths.
- `modules`: Dictionary of loaded modules.
- `stdin`, `stdout`, `stderr`: Standard I/O file handle objects.

#### Functions
- `exit(code=0)`: Terminates program with exit code.

---

### `json`
JavaScript Object Notation encoding and decoding.

#### Functions
- `dumps(obj, indent=None)`: Serializes Aethium objects (dict, list, int, float, str, bool, None) to JSON string.
- `loads(s)`: Parses JSON string into corresponding Aethium data structures.

---

### `random`
Pseudo-random number generator routines.

#### Functions
- `random()`: Returns random float in range $[0.0, 1.0)$.
- `randint(a, b)`: Returns random integer in closed range $[a, b]$.
- `choice(seq)`: Selects random element from non-empty sequence.
- `shuffle(seq)`: Shuffles list in-place.
- `uniform(a, b)`: Returns random float between $a$ and $b$.
- `seed(n)`: Initializes PRNG seed.
- `randrange(start, stop[, step])`: Returns randomly selected element from `range(start, stop, step)`.
- `sample(population, k)`: Returns `k` unique elements chosen from `population`.

---

### `re`
Perl/POSIX-compatible regular expressions engine.

#### Functions
- `match(pattern, string)`: Matches pattern at beginning of string.
- `search(pattern, string)`: Scans string searching for first match location.
- `findall(pattern, string)`: Returns all non-overlapping matches as list of strings.
- `sub(pattern, repl, string)`: Replaces occurrences of pattern with `repl`.
- `split(pattern, string)`: Splits string by occurrences of pattern.
- `compile(pattern)`: Compiles regex into reusable RegexPattern object.

---

### `string`
Common string constants and manipulation helpers.

#### Constants
- `ascii_letters`: `'abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ'`
- `ascii_lowercase`: `'abcdefghijklmnopqrstuvwxyz'`
- `ascii_uppercase`: `'ABCDEFGHIJKLMNOPQRSTUVWXYZ'`
- `digits`: `'0123456789'`
- `hexdigits`: `'0123456789abcdefABCDEF'`
- `punctuation`: Standard ASCII punctuation symbols.
- `whitespace`: Characters considered whitespace (`' \t\n\r\v\f'`).

---

## 2. Data Structures & Utilities

### `collections`
High-performance container datatypes.

- `Counter([iterable])`: Dict subclass for counting hashable items.
- `defaultdict(default_factory)`: Dict subclass that calls factory function to supply missing values.
- `deque([iterable])`: Double-ended queue supporting $O(1)$ appends and pops on both ends.
- `namedtuple(typename, field_names)`: Factory function for creating tuple subclasses with named fields.
- `OrderedDict()`: Dict subclass preserving key insertion ordering.

---

### `itertools`
Composable iterator building blocks.

- `count(start=0, step=1)`: Infinite stream of numbers.
- `cycle(iterable)`: Cycles infinitely through elements of an iterable.
- `repeat(elem, times=None)`: Repeats element `times` times or infinitely.
- `chain(*iterables)`: Chains multiple iterables sequentially.
- `islice(iterable, [start,] stop [, step])`: Slices iterator without consuming entire stream.
- `accumulate(iterable[, func])`: Generates accumulated sums or binary reductions.
- `takewhile(predicate, iterable)`: Yields elements while predicate returns true.
- `dropwhile(predicate, iterable)`: Drops elements until predicate returns false.
- `product(*iterables)`: Cartesian product of input iterables.
- `permutations(iterable[, r])`: Returns successive $r$-length permutations.
- `combinations(iterable, r)`: Returns $r$-length tuples without replacement.

---

### `functools`
Higher-order functions and functional operations.

- `reduce(function, sequence[, initial])`: Applies function cumulatively to items.
- `partial(func, *args, **kwargs)`: Creates callable with frozen arguments.
- `lru_cache(maxsize=128)`: Decorator wrapping function with LRU memoization cache.
- `wraps(wrapped)`: Decorator factory copying docstrings and metadata.

---

### `dataclasses`
Declarative class definition generator.

- `@dataclass`: Generates `__init__`, `__repr__`, and `__eq__` using class attributes and slots. Annotated fields are not recognized.

---

### `copy`
Shallow and deep copying operations.

- `copy(x)`: Creates shallow copy of object $x$.
- `deepcopy(x)`: Recursively duplicates object $x$ and all referenced children.

---

### `struct`
Binary data packing and unpacking to/from native bytes.

- `pack(fmt, *values)`: Packs values into bytes according to format string (e.g. `'!I'`, `'<h'`).
- `unpack(fmt, buffer)`: Unpacks bytes buffer into tuple of values.
- `calcsize(fmt)`: Computes byte size of struct format string.

---

### `weakref`
Weak references to objects without preventing garbage collection.

- `ref(object)`: Creates weak reference to `object`. Calling ref returns underlying object or `None`.

---

## 3. Concurrency & Synchronization

### `sync`
Primitives for multi-goroutine synchronization and coordination.

- `Lock()`: Mutual exclusion lock. Supports `.acquire()`, `.release()`, and `with lock:` context manager protocol.
- `RLock()`: Re-entrant mutual exclusion lock allowing re-acquisition by holding goroutine.
- `WaitGroup()`: Counter for awaiting multiple spawned goroutines:
  - `add(delta)`: Increments or decrements counter.
  - `done()`: Decrements counter by 1.
  - `wait()`: Blocks until counter reaches zero.
- `Once()`: Ensures an action is executed exactly once across all goroutines:
  - `do(callable)`: Executes `callable` only on first invocation.

---

## 4. File System & I/O

### `io`
In-memory and streaming I/O operations.

- `StringIO([initial_value])`: In-memory text stream (`read`, `write`, `getvalue`, `close`).
- `BytesIO([initial_bytes])`: In-memory binary stream (`read`, `write`, `getvalue`, `close`).
- `open(file, mode='r')`: Opens file handle for reading or writing.

---

### `pathlib`
Object-oriented filesystem paths.

- `Path(path_str)`:
  - `.exists()`: Check existence.
  - `.is_file()`, `.is_dir()`: File type inspection.
  - `.read_text()`: Reads entire file as string.
  - `.write_text(data)`: Writes text to file.
  - `.name`: Final path component.
  - `.stem`: Final path component minus suffix.
  - `.parent`: Parent directory path.
  - `.resolve()`: Absolute canonical path.

---

### `csv`
Comma-Separated Values reading and writing.

- `reader(file_or_lines)`: Iterator yielding row arrays parsed from CSV data.
- `writer(file_or_buffer)`: Writer providing `.writerow(row)` and `.writerows(rows)`.

---

### `xml`
XML parsing and element tree manipulation.

- `fromstring(text)`: Parses XML string into Element tree node.
- `parse(source)`: Parses XML file or stream into Element tree.
- `Element(tag, attrib={})`: Represents single XML node with child tags and text content.

---

## 5. Diagnostics & Developer Tooling

### `logging`
Hierarchical logging framework.

- Levels: `DEBUG`, `INFO`, `WARNING`, `ERROR`, `CRITICAL`.
- Functions: `debug(msg)`, `info(msg)`, `warning(msg)`, `error(msg)`, `critical(msg)`.
- `basicConfig(level=INFO, format=...)`: Configures root logger format and thresholds.
- `getLogger(name)`: Retrieves named logger instance.

---

### `unittest`
Unit testing framework.

- `TestCase`: Base class providing assertion methods:
  - `assertEqual(a, b)`
  - `assertNotEqual(a, b)`
  - `assertTrue(x)`
  - `assertFalse(x)`
  - `assertIsNone(x)`
  - `assertIsNotNone(x)`
  - `assertRaises(exc, callable, *args)`
- `main()`: Test discovery and execution runner.

---

### `cProfile` / `profile`
Execution profiling and performance analysis.

- `Profile()`: Profiler instance.
  - `.enable()`: Begins recording function call statistics.
  - `.disable()`: Stops recording statistics.
  - `.run(code_str)`: Profiles statement execution.
  - `.print_stats()`: Formats and outputs timing/invocation report.

---

### `argparse`
Command-line argument parser.

- `ArgumentParser(prog, description)`:
  - `add_argument(*names, type=..., default=..., help=...)`
  - `parse_args(args=None)`: Parses argument list into namespace object.

---

### `ast`
Aethium Abstract Syntax Tree inspection.

- `parse(source_code)`: Parses Aethium source code into AST node tree hierarchy.

---

## 6. Networking & Subprocesses (Sandboxed)

> **Security Note**: Operations in `http`, `socket`, and `subprocess` are sandbox-guarded. By default, attempting to invoke them without explicit CLI flags (`--allow-network`, `--allow-subprocess`) raises `PermissionError`. `--allow-network` grants public network access; restricted IP addresses remain blocked.

### `http`
HTTP client capabilities (requires `--allow-network`).

- `get(url, headers={})`: Issues HTTP GET request, returning response object (`status_code`, `text`, `json()`, `headers`).
- `post(url, body=None, headers={})`: Issues HTTP POST request.
- `request(method, url, body=None, headers={})`: Generic HTTP request.
- Requests follow at most five HTTP(S) redirects; each redirect destination is checked against the active network policy before it is contacted.
- URLs must use HTTP or HTTPS and cannot include user information. Requests time out after 30 seconds, response headers after 10 seconds, and response bodies are limited to 10 MiB; read failures and oversized bodies are errors.
- Network checks use the parsed URL and validate resolved addresses at connection time. Loopback, link-local, private, carrier-grade NAT, unique-local, unspecified, multicast, and metadata addresses are blocked, including when a hostname resolves to them. Access to a restricted IP requires that exact IP in `AllowedHosts`; `*` only allows public destinations.
- HTTP connects directly and does not use environment-configured proxies, so the sandbox can validate and pin the destination IP.

---

### `socket`
Low-level Berkeley sockets interface (requires `--allow-network`).

- `socket(family=AF_INET, type=SOCK_STREAM)`: Creates socket handle.
- `create_connection(address_tuple)`: Establishes TCP connection to `(host, port)`.

---

### `subprocess`
External process invocation (requires `--allow-subprocess`).

- `run(args, capture_output=True, text=True)`: Executes command array, returning `CompletedProcess(args, returncode, stdout, stderr)`.
- `check_output(args)`: Executes command and returns stdout, raising `RuntimeError` on non-zero exit code.
