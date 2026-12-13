# Examples

This is the single source of runnable Aethium examples. It contains the
project demonstrations plus one canonical version of each validation exercise.
The two supplied validation archives described the same 15 exercises with
different filenames; the canonical, descriptive filenames are kept here.

Run any example from the repository root:

```powershell
.\bin\aethium.exe run --no-jit EXAMPLES\hello.aeth
```

After an installer build, the Windows runtime is also available at
`installer\payload\aethium-windows.exe`. Examples use no elevated sandbox
permissions unless their source explicitly demonstrates such behavior.
