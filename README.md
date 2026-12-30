# Ghi – Go, Hierarchy, Interfaces

[![Sponsor on GitHub](https://img.shields.io/badge/Sponsor-30363D?logo=githubsponsors&logoColor=EA4AAA)](https://github.com/sponsors/arm092)

Ghi is a statically typed language for backend applications. It combines Go-like syntax and the Go runtime with classes, inheritance, constructors, typed exceptions, nullable types and namespaces.

Ghi compiles your project to Go, invokes the Go toolchain, and produces a native executable. Applications use Go's garbage collector, goroutines, channels and library ecosystem. There is no interpreter to install on the deployment machine.

**Current release:** [Ghi v1.5.1](https://github.com/arm092/ghi/releases/tag/v1.5.1), bundled with independently versioned [Mojave v1.0.0](https://github.com/arm092/mojave/releases/tag/v1.0.0). **IDE:** [Ghi for GoLand](https://github.com/arm092/ghi-goland/releases/latest).

Ghi 1.0 defines the source and tool compatibility contract below. The [examples](examples) provide runnable projects.

**Upgrading from an earlier build**

The original 1.0 and 1.1 builds are now numbered [0.4.0](https://github.com/arm092/ghi/releases/tag/v0.4.0) and [0.5.0](https://github.com/arm092/ghi/releases/tag/v0.5.0). Earlier downloads may report the same version. Reinstall from the current release and verify the new checksums. Update package versions and follow the [namespace and file rules](#files-namespaces-and-imports).

The language tools and GoLand plugin are released under the [MIT License](LICENSE).

## Contents

- [Installation](#installation)
- [Quick start](#quick-start)
- [Development watch mode](#development-watch-mode)
- [How compilation works](#how-compilation-works)
- [Performance](#performance)
- [Files, namespaces and imports](#files-namespaces-and-imports)
- [Types and collections](#types-and-collections)
- [Enums](#enums)
- [Classes and inheritance](#classes-and-inheritance)
- [Language additions in Ghi 1.4](#language-additions-in-ghi-14)
- [Interfaces and generics](#interfaces-and-generics)
- [Nullable values](#nullable-values)
- [Functions and closures](#functions-and-closures)
- [Exceptions and native Go errors](#exceptions-and-native-go-errors)
- [Control flow and match](#control-flow-and-match)
- [Concurrency](#concurrency)
- [Go interoperability](#go-interoperability)
- [Mojave packages](#mojave-packages)
- [Testing and formatting](#testing-and-formatting)
- [GoLand support](#goland-support)
- [Examples and current boundaries](#examples-and-current-boundaries)
- [Source and tool compatibility](#source-and-tool-compatibility)

## Installation

Download the archive for your operating system and CPU from the [compiler release](https://github.com/arm092/ghi/releases/tag/v1.5.1).

| Platform | CPU | Archive suffix |
| --- | --- | --- |
| Windows | Intel/AMD 64-bit | `windows_amd64.zip` |
| Windows | ARM64 | `windows_arm64.zip` |
| macOS | Intel | `darwin_amd64.tar.gz` |
| macOS | Apple silicon | `darwin_arm64.tar.gz` |
| Linux | Intel/AMD 64-bit | `linux_amd64.tar.gz` |
| Linux | ARM64 | `linux_arm64.tar.gz` |

Extract the complete archive, keeping both executables, their checksum files and the installer together. Outer archive hashes are in `checksums.txt` on the release page.

### Windows

Download and run [Ghi Setup](https://github.com/arm092/ghi/releases/download/v1.5.1/ghi_v1.5.1_windows_setup.exe). The wizard selects the native x64 or ARM64 binaries, installs Ghi and Mojave, prepares Go and adds the commands to your user PATH. No administrator access is required. Open a new terminal after installation.

The default directory is `%LOCALAPPDATA%\Ghi`. Uninstall through **Settings → Apps → Installed apps → Ghi and Mojave**. The uninstaller removes its own PATH entry and installed files; projects and downloaded Go caches are retained. The installer is currently unsigned. Its SHA-256 file is available alongside the executable in the release.

For portable archive installation, extract the ZIP and run in PowerShell:

```powershell
.\install.ps1
```

The portable script defaults to `%LOCALAPPDATA%\Ghi\bin`. Optional arguments: `-InstallDir <directory>` and `-NoPath`.

### macOS

With Homebrew:

```sh
brew tap arm092/ghi https://github.com/arm092/ghi
brew install arm092/ghi/ghi
```

The formula builds Ghi and Mojave from the verified release source and installs Go as a dependency. For a previous 1.x build, use `brew update && brew reinstall arm092/ghi/ghi`. For subsequent upgrades use `brew update && brew upgrade ghi`; uninstall with `brew uninstall ghi`.

On macOS, use Homebrew or a portable archive. To create a universal native `.pkg` on your Mac, download the [installer build kit](https://github.com/arm092/ghi/releases/download/v1.5.1/ghi_v1.5.1_macos_installer_kit.zip) and run `Build Installer.command`. It downloads the Intel and Apple silicon binaries and builds the package with Apple Command Line Tools. The package prepares Go automatically. Homebrew and `.pkg` are alternative installation methods; the package refuses to overwrite another installation.

For portable archive installation, extract the macOS archive and run:

```sh
sh install.sh
```

The default directory is `~/.local/bin`. The installer configures zsh or bash startup files; open a new terminal afterwards. Set `GHI_INSTALL_DIR` to choose another directory or `GHI_NO_PATH=1` to manage PATH yourself.

### Linux

Extract the matching Linux archive and run `sh install.sh`. The default directory is `~/.local/bin`; `GHI_INSTALL_DIR` and `GHI_NO_PATH=1` work as on macOS. The script verifies binary checksums using `sha256sum` or `shasum` and prepares Go automatically. Install Git to use Git-hosted Mojave packages.

### Automatic Go setup

The archive scripts and Windows wizard run `ghi setup`. A compatible Go installation is reused. If none is available, Ghi downloads an official Go distribution, verifies its SHA-256 checksum and installs it in a per-user cache. Initial setup may need internet access. Homebrew installs Go as a dependency. The macOS `.pkg` requires administrator authentication for system-wide Ghi installation; the Windows wizard and archive scripts do not.

```sh
ghi version
ghi setup
ghi setup --managed
mojave help
```

`--managed` selects or installs a managed toolchain independently of system Go. Compiled applications do not require Ghi or Go to be installed on the target machine.


## Quick start

Create a project:

```sh
ghi init my-app
cd my-app
ghi run
```

`ghi init` without a directory initializes the current directory, including an existing Git checkout. It creates `main.ghi`, `mojave.json`, a separate `tests/` directory and a `.gitignore` for generated files. Existing `main.ghi` or `mojave.json` files cause an error before anything is written; an existing `.gitignore` is preserved. It does not initialize Git or download dependencies.

Both tools accept `version`, `--version`, `-v` and `-V`. Ghi and Mojave have independent versions; a Ghi release bundles a specific Mojave version. The `-v` flag after `ghi test` still means verbose test output.

The executable entry point is a `main.ghi` file such as:

```ghi
namespace main

import fmt "go:fmt"

func main() {
	fmt.Println("Hello from Ghi")
}
```

Run these commands inside that directory:

```sh
ghi check .
ghi run .
ghi build -o hello .
```

Use `-o hello.exe` on Windows. Run the compiled executable directly: `./hello` on macOS or `.\hello.exe` on Windows. `ghi run` accepts a source project, not an already compiled binary. Pass application arguments with `ghi run . -- argument1 argument2`.

## Development watch mode

```sh
ghi run --watch .
ghi run --watch --debug . -- application-argument
ghi watch .
ghi watch --debug . -- application-argument
```

`ghi run --watch` is an alias for `ghi watch`. Both commands use the same rebuild and restart behavior. The `--watch` flag is available for `run` and `test`, and is rejected by `build`. Run watch mode does not accept `-o` because each build uses a temporary executable.

`watch` polls project contents and debounces saves, builds a fresh executable, then replaces the running development process only after compilation succeeds. A failed build prints diagnostics and leaves the previous service running. Saves during compilation schedule another build; an obsolete build is not started. A program that exits waits for the next source change instead of restarting in a loop. Arguments after `--` are forwarded, and the child runs in the project directory with inherited environment and terminal streams.

Watched extensions are `.ghi`, `.go`, `.json`, `.lock`, `.sql`, `.mod` and `.sum`. Installed package files under `.ghi/packages` are included. Other hidden directories, `bin`, `vendor`, `node_modules` and each project or package root's test directory are excluded (nested production directories named tests remain watched); generated caches, database files and executables do not trigger rebuilds. Changes outside the project tree, including external local Go replacements, require a project edit or a new watch session. Dependency changes still require `mojave install` or `mojave update` as appropriate.

Ctrl+C cancels compilation and stops the service. Unix uses a process group, with a one-second termination grace period before forced termination; Windows uses a job object and terminates the process tree on replacement or shutdown. This is a development workflow, not a production process supervisor. Watch mode does not run tests automatically.

### Test watching (v0.2.6)

Available since v0.2.6:

```sh
ghi test --watch .
ghi test --watch -run '^TestRepository' -v -timeout 30s .
```

Test watching runs immediately, includes production sources and the project's root `tests/` directory, and reruns after changes. Runs are serialized; edits during a run schedule one subsequent run after saves settle. Failed tests and compiler errors keep the watcher running. A result from a run with observed source changes is marked as outdated instead of reported as a current pass. Installed dependencies retain their own test exclusions. The watched file extensions and output exclusions are the same as ordinary watch mode. Ctrl+C cancels the active test process tree and exits; invalid filters, timeouts and project paths fail at startup.

### Race detection and native benchmarks (v0.2.8)

```sh
ghi test --race .
ghi test --race --coverprofile coverage.out .
ghi test --watch --race .
ghi test --run '^$' --bench . --benchtime 1s --benchmem --count 5 .
```

`--race` enables Go's runtime data race detector and fails the test run when a race is detected. It requires a supported Go race target, CGO enabled and a compatible C compiler; Ghi does not install a C compiler or silently disable race detection. See the [Go race detector requirements](https://go.dev/doc/articles/race_detector#Requirements). It detects executed races, not every possible concurrency defect. Linux amd64 with Go 1.26.3/GCC was verified, including race detection, safe concurrent execution with source coverage, cancellation and watch forwarding. Native Windows race execution has not been verified.

Declare benchmarks under `tests/`, alongside test suites:

```go
namespace tests.performance

import testing "go:testing"

var result int

func BenchmarkSum(b *testing.B) {
    for i := 0; i < b.N; i++ {
        result = i + 1
    }
}
```

Benchmark names start with `Benchmark` followed by a non-lowercase character. Functions accept exactly one `*testing.B` parameter and return nothing; aliases for the Go `testing` import are supported. Normal tests still run unless excluded with `--run '^$'`. `--bench` selects benchmarks by regular expression; `--benchtime` accepts a positive duration or iteration count such as `100x`; `--benchmem` reports `B/op` and `allocs/op`; `--count` repeats runs (default 1, no test-result caching). Benchmark-only suites are supported with `--bench`. Standard `testing.B` methods, including `ReportAllocs`, `ResetTimer`, sub-benchmarks and `Loop`, are available through Go interoperability. See [Go benchmark documentation](https://pkg.go.dev/testing#hdr-Benchmarks).

These options also work with `--watch` and Ghi source coverage. Coverage includes executed benchmark statements in production code and is published only on success; failed or cancelled runs preserve the previous profile. Measure performance without `--race`, coverage or debug instrumentation because they add overhead.

Request Journal includes a complete HTTP/service/SQLite benchmark:

```sh
ghi test --run '^$' --bench '^BenchmarkRequestRead$' --benchtime 1s --benchmem --count 5 services/request-journal
```

### Source diagnostics (v0.2.6)

The CLI adds the original source line and a caret to located errors from `check`, `build`, `run`, `test` and watch commands. Tabs are expanded for display, byte-based source columns are translated across Unicode text, and argument/type mismatch errors include an expected/received explanation when available. Diagnostics retain the original `file:line[:column]: message` header and multiline `have`/`want` details. Errors without an available project source location retain their original text. Editor checks through `check --stdin --filename` keep the existing plain output and never display stale on-disk source.

Ghi 0.2.11 restores original columns for type errors within and after lowered expressions, including nested ternaries. CLI hints explain non-boolean conditions, incomplete ternaries, missing nesting parentheses and uninferred branch result types. For example, `1 ? "yes" : "no"` points at `1` and suggests using an explicit boolean condition. Nullable class arguments use `?Class` notation without generated Go interface details; native Go pointers retain `*Type`. Ternary branch errors identify the branch rather than an implementation return statement.

### Source coverage (v0.2.7)

Build the current CLI source to use:

```sh
ghi test --cover .
ghi test --coverprofile coverage.out -run TestCreate .
ghi test --watch --cover .
```

`--cover` reports executed/total source statement entries per `.ghi` file and for the project. `--coverprofile` implies coverage and writes a profile after a successful run; its output path is relative to the command's working directory. Test namespaces, installed packages and generated runtime code are excluded. Uncalled production functions and namespaces remain in the denominator. Results from separate test suites are merged, and inherited method copies share the original statement identity.

Coverage probes run before a statement, so a statement that throws is counted as entered. Constructors, methods, closures, labelled statements and exception bodies retain their source locations. This is statement-entry coverage, not branch/condition coverage: a control statement is one entry, its header initializer/update expressions are not separate entries, and match arms are expressions rather than source statements. Empty bodies and top-level initializer expressions have no statement entry.

Profiles use Go's `mode: set` text format with project-relative Ghi filenames, byte-based columns and one-column spans at statement starts. Generic profile readers can consume them; tools that parse Go syntax to compute function coverage cannot parse Ghi class declarations. Counters are atomic and exist only in coverage test builds. Failed or cancelled runs leave a prior profile unchanged and do not print a successful coverage summary. Existing non-profile files and project input extensions are protected against accidental overwrite.


## How compilation works

1. Ghi loads `.ghi` sources, namespaces and installed Mojave dependencies.
2. It parses and validates Ghi constructs, then lowers them into Go declarations and expressions.
3. Type checking validates assignments, generic constraints, method signatures and Ghi-specific rules such as visibility and nonnullable initialization.
4. The compiler prepares a Go module and invokes the selected Go toolchain. Ghi 1.4 can reuse generated files in `.ghi/build`; debug, test and editor-overlay builds use temporary workspaces.
5. The result is an executable for the target platform. Debug builds retain mappings to the original Ghi files.

Generic types remain typed Go generics. Classes use generated interfaces and storage, preserving dynamic dispatch. Exceptions use generated runtime support. These transformations can introduce overhead; using the Go backend does not guarantee that every Ghi program performs identically to hand-written Go. Generated source and the generated object ABI are implementation details.

## Performance

Ghi uses the Go compiler and runtime, but generated abstractions can add overhead. Performance depends on the workload; compiling to Go does not guarantee identical execution time.

### Exception performance in Ghi 1.4

Ghi records the original call addresses when a trace can be observed. Reading `stackTrace` resolves those addresses to mutable frames once per exception. Repeated reads share the same frame objects on that exception. Independent exceptions never share mutable frames. A bounded cache holds immutable descriptions for 128 short paths and 16 longer paths below 512 addresses. Larger stacks grow as needed. Debug builds populate frames immediately.

For a simple assignment or return in a `try` block, the compiler can prove that a function cannot throw or specialize it to return a second result internally. The latter requires a closed chain of scalar-returning functions with direct tail calls, a fresh exception with a constructor proven not to throw and a catch-all handler that only reads metadata such as `code`, `message` or `typeName`. The normal function remains available for every other caller. Eligible class methods expose an internal result-returning method. A dynamic receiver is checked for that method at the call site, preserving overrides and falling back to ordinary unwinding for implementations without it. This currently covers scalar parameters and results within one namespace. Custom exception constructors may initialize fields and call a verified parent constructor. Arbitrary callbacks, reading the stack, rethrowing, typed catches and `finally` retain ordinary unwinding. The source signature and exception syntax stay the same.

Compare the `Failure` benchmarks (metadata only), `DynamicFailure` (indirect callback) and `Trace` benchmarks (full stack access) separately. The native Go trace fixtures capture and resolve frames. They do not construct mutable Ghi objects. The timings for repeated call sites include cache hits. Benchmark cold and diverse traces separately before drawing conclusions for production.

### Historical measurements

Since v0.2.3, the compiler specializes method and constructor receivers for classes with no descendants in the compiled project. Direct `this` member access can then use a concrete Go pointer, allowing Go to inline calls. Public class types, alias types and virtual dispatch retain their existing semantics. Methods that rebind `this` or take its address keep the original implementation. Debug builds disable this optimization. This optimization is available starting with v0.2.3.

Since v0.2.3, the compiler generates concrete copies of small method bodies for inheritance hierarchies within one namespace. Version v0.2.4 extends this to cross-namespace and generic inheritance. Original shared bodies remain available for `parent` calls and dynamic receivers. Constructors in inheritance hierarchies are unchanged.

Before each compiler release, run `python benchmarks/compare.py PREVIOUS CANDIDATE` with paths to the published and candidate executables. Add `--previous-features` when both support the feature workload. The command saves raw samples, binary hashes and SDK details under `.work/`. Ratios above 1 indicate slower execution. Review allocation changes and repeat noisy results. Measure build times separately with `benchmarks/run.py --ghi PATH` for each binary and run `benchmarks/http-api/run.py` from the candidate checkout. Investigate regressions before publishing.

The opt-in comparison suite lives in `tests/performance`. It builds Ghi and Go fixtures with the same Go toolchain, checks workload results, and measures arithmetic, fields, methods, virtual dispatch, object allocation, nullable values, error handling and an in-process HTTP handler. It reports time, bytes and allocations per operation, using five samples with alternating execution order. Build time is outside the runtime measurements.

```powershell
$env:GHI_PERF = "1"
go test ./tests/performance -run TestComparison -v -count=1
```

On macOS or Linux, use `GHI_PERF=1 go test ./tests/performance -run TestComparison -v -count=1`.

The HTTP fixture exercises `httptest` and an empty 204 response, without a network or database. The error fixtures compare idiomatic Go error returns with Ghi exceptions: Ghi also captures a stack trace, so these workloads provide different diagnostics. Their ratio is not a general language speed comparison. Nanosecond-scale results are sensitive to the CPU, compiler and background load. The older `benchmarks/run.py` harness separately measures aggregate workloads and controlled cold/warm Go build caches.

Snapshot: Windows amd64, Intel Core i9-13900HX, Go 1.26.3, September 26, 2026. Medians of five 150 ms samples; lower is better. The before run disables receiver specialization with the same workloads. These are local measurements, not cross-platform guarantees. [Raw samples](tests/performance/results/windows-amd64-go1.26.3.csv).

| Workload | Ghi before (ns/op) | Ghi after (ns/op) | Go after (ns/op) |
| --- | ---: | ---: | ---: |
| Arithmetic | 1.085 | 1.076 | 1.187 |
| Fields | 1.639 | 1.544 | 1.663 |
| Method | 3.065 | 0.494 | 0.514 |
| Virtual dispatch | 4.224 | 2.748 | 1.482 |
| Escaping object creation | 10.09 | 9.51 | 9.33 |
| Nullable primitive | 0.481 | 0.468 | 0.484 |
| Error handling, success path | 6.655 | 6.600 | 1.719 |
| Error handling, failure path | 3455 | 3119 | 16.36 |
| In-process HTTP handler | 51.71 | 44.59 | 44.86 |

The method fixture improves about 6.2 times and virtual dispatch about 1.5 times. Small differences in the other fixtures should not be attributed to this optimization. Escaping object creation allocates 8 bytes once per operation in both languages. The failure fixture allocates 1,040 bytes across eight allocations in Ghi, versus 16 bytes in one allocation for a Go error without a stack trace.

A second comparison on the same machine/toolchain measures inheritance specialization against the preceding leaf-only optimization. This run adds an inherited-method fixture; it is separate from the first snapshot above. [Inheritance samples](tests/performance/results/inheritance-windows-amd64-go1.26.3.csv).

| Workload | Ghi leaf-only (ns/op) | Ghi inheritance specialization (ns/op) | Go (ns/op) |
| --- | ---: | ---: | ---: |
| Inherited method | 3.261 | 0.497 | 0.494 |
| Virtual dispatch | 2.833 | 1.370 | 1.383 |

The inherited-method fixture improves about 6.6 times, and virtual dispatch about 2.1 times. Both have zero allocations per operation. The Ghi benchmark binary grows from 5,921,792 to 5,922,816 bytes (1 KiB, about 0.02%); the Go binary is 5,882,368 bytes in both runs. These sizes include default Go debug information. Binary growth in larger class hierarchies can differ. Exception allocation counts remain unchanged at eight in the failure fixture; this pass does not optimize exception handling.

Version v0.2.4 also specializes generic inheritance, including concrete descendants of generic bases, generic descendants and nested ancestor arguments. The following Windows amd64 / Go 1.26.3 comparison uses the same fixtures before and after this optimization, with five alternating 150 ms samples per language (September 27, 2026):

| Generic inherited method | Ghi before (ns/op) | Ghi after (ns/op) | Go after (ns/op) |
| --- | ---: | ---: | ---: |
| Concrete descendant of generic base | 3.838 | 1.140 | 0.415 |
| Generic descendant, instantiated with `int` | 4.243 | 1.057 | 0.416 |

These fixtures improve about 3.4 and 4.0 times respectively, with zero allocations in both languages. Go remains faster in these fixtures; generic specialization does not guarantee elimination of all dispatch/dictionary overhead. The Ghi benchmark binary grows by 512 bytes, from 5,956,608 to 5,957,120; the Go binary stays at 5,886,464 bytes. Results include Go debug information and are workload-specific. [Raw samples](tests/performance/results/generic-inheritance-windows-amd64-go1.26.3.csv).

Since v0.2.4, the compiler specializes small inherited methods across namespaces, including generic ancestors and descendants. Imports and named types retain their original bindings; virtual calls, `parent`, private class members, captured receivers and original exception source locations keep their semantics. Copies are limited to 128 AST nodes per method body. Rebinding/address-taking of `this`, inaccessible namespace declarations and conflicting built-in names retain the shared implementation. Debug builds disable receiver specialization. Generic substitutions use resolved type parameters and generated aliases to preserve local bindings.

A cross-namespace fixture uses a base class in a separate package and calls its inherited method on a concrete descendant. On the same Windows amd64 machine with Go 1.26.3 (September 27, 2026), medians of five 150 ms samples are:

| Workload | Ghi before (ns/op) | Ghi after (ns/op) | Go after (ns/op) |
| --- | ---: | ---: | ---: |
| Cross-namespace inherited method | 2.638 | 0.461 | 0.456 |

This specific call improves about 5.7 times, with zero bytes and zero allocations per operation in all variants. The Ghi benchmark binary changes from 5,947,392 to 5,946,368 bytes (1 KiB smaller); the Go binary remains 5,885,440 bytes. Sizes include Go debug information. Before and after runs use identical fixtures and the same Go toolchain; each alternates Ghi and Go process order. These microbenchmarks demonstrate removal of dispatch overhead for an eligible method, not an application-wide speedup. Other workloads and larger hierarchies can have different results and binary growth. [Raw samples](tests/performance/results/cross-namespace-windows-amd64-go1.26.3.csv).

The runtime caches immutable frame descriptions for up to 128 distinct complete PC sequences shorter than 64 entries, replacing old entries in insertion order. Addresses are captured at every throw; stack traces remain immediately available. Every exception receives fresh mutable `StackFrame` objects and its own slice. Repeated throws of an exception keep its existing nonempty trace, including user-supplied frames. Cache misses still require symbol resolution, and the cache retains a bounded amount of metadata for the process lifetime.

The first exception-focused comparison against the inheritance-optimized compiler on the same Windows machine and Go 1.26.3 gives the following medians. In that version, the deep fixture added 96 recursive calls and bypassed the cache. [Exception samples](tests/performance/results/exceptions-windows-amd64-go1.26.3.csv).

| Ghi workload | Before (ns/op) | After (ns/op) | Before / after bytes | Before / after allocations |
| --- | ---: | ---: | ---: | ---: |
| Successful operation inside `try` | 6.364 | 6.466 | 0 / 0 | 0 / 0 |
| Repeated exception, cached stack | 2816 | 1149 | 1040 / 272 | 8 / 6 |
| Deep exception, uncached stack | 22091 | 22205 | 11072 / 10608 | 111 / 112 |

The repeated-exception fixture is about 2.5 times faster and allocates about 74% fewer bytes. The deep path remains approximately the same speed, with one additional temporary allocation and fewer bytes overall. These results do not predict first-throw or cache-miss latency. The benchmark binary grows by 8 KiB. Ordinary Go errors still do less work: the Go failure fixture does not capture a stack. Fatal reporting also reuses an exception's existing trace instead of capturing a redundant second stack.

Since v0.2.3, the runtime additionally caches up to 16 complete deeper PC sequences shorter than 256 entries. Longer stacks bypass both caches and grow their capture buffer until the whole stack fits. Cached traces allocate their mutable frame objects together in one backing array, reducing allocation count without sharing objects between exceptions. Retaining one frame keeps that trace's backing array alive; the extra cache also retains bounded metadata. A cache hit still walks the current Go stack and unwinds the exception through `panic`/`recover`.

A subsequent comparison against the first stack-cache implementation, using the same machine, Go 1.26.3 and five samples per fixture, measured the following medians. The before and after runs were performed without the test suite running alongside them. [Frame allocation and deep-cache samples](tests/performance/results/exception-frames-windows-amd64-go1.26.3.csv).

| Ghi workload | Before (ns/op) | After (ns/op) | Before / after bytes | Before / after allocations |
| --- | ---: | ---: | ---: | ---: |
| Successful operation inside `try` | 6.337 | 6.135 | 0 / 0 | 0 / 0 |
| Repeated shallow exception | 1086 | 1008 | 272 / 256 | 6 / 4 |
| Exception with 96 recursive calls | 21509 | 6670 | 10608 / 5968 | 112 / 4 |
| Exception with 300 recursive calls, uncached | 63155 | 57641 | 40880 / 37808 | 320 / 318 |

The 96-call fixture is about 3.2 times faster once its deeper stack is cached. The shallow fixture improves modestly in this run (about 7%); small timing differences should not be treated as a universal speedup. The 300-call fixture remains uncached and uses fewer capture-buffer allocations. The Ghi benchmark binary grows by 10 KiB, from 5,933,056 to 5,943,296 bytes; the Go binary remains 5,883,392 bytes. These measurements do not cover cold cache misses, application throughput or contention under load. Full trace capture remains more expensive than returning a Go error without a trace.

A further v0.2.3 optimization captures up to 256 PCs in one traversal, then selects the existing shallow or deep cache. Previously, a cacheable deep trace required a 64-PC traversal followed by another traversal into the larger buffer. Traces of 256 PCs or more still grow their capture buffer and remain complete. The larger initial buffer is stack-local; the cache keys and public trace ownership are unchanged.

A comparison against the preceding implementation on the same Windows machine and Go 1.26.3, with five samples per fixture, produced these medians. [Single-pass capture samples](tests/performance/results/exception-single-pass-windows-amd64-go1.26.3.csv).

| Ghi exception workload | Before (ns/op) | After (ns/op) | Bytes / allocations, unchanged |
| --- | ---: | ---: | ---: |
| Repeated shallow exception | 986.4 | 1004 | 256 / 4 |
| 96 recursive calls, cached | 6611 | 5115 | 5968 / 4 |
| 300 recursive calls, uncached | 57380 | 55135 | 37808 / 318 |

The cached 96-call fixture takes about 23% less time. The shallow fixture remains around one microsecond, with a roughly 2% increase in this run; small differences are sensitive to measurement noise. Both benchmark binary sizes are unchanged. These results still describe warmed microbenchmarks, not cold-cache latency or application throughput.

### Build performance

Since v0.2.3, the compiler loads Go export metadata in one batched `go list` request for the project's external imports. Previously it launched a separate request whenever a needed package was not in the per-build export map. The map is recreated for every compilation, so source and dependency changes are still checked by Go. Failed batches fall back to individual imports to preserve source-located diagnostics. Dependency downloads, checksum verification and language validation remain enabled.

On the DDD API example, Windows amd64 and Go 1.26.3, the following wall times were observed. Each row is one before/after observation, not a statistical median. Go's build and module caches were already populated; "initial" means the first invocation on the copied benchmark project, not a cold toolchain. The edited case changes an application log string in `main.ghi`. [Build samples](tests/performance/results/build-imports-windows-amd64-go1.26.3.csv).

| DDD API build | Before | After |
| --- | ---: | ---: |
| Initial invocation, populated Go cache | 6.77 s | 3.93 s |
| Repeated, unchanged sources | 6.66 s | 4.05 s |
| After editing one source file | 6.57 s | 3.92 s |

The repeated build takes about 39% less time in this run. Its export-loading subprocesses decrease from 14 to 1 (3.01 s to 0.31 s). Total Ghi lowering, which includes export loading and type checks, decreases from 3.39 s to 0.62 s. Dependency preparation remains about 1.8 s and Go compilation/linking about 1.5 s. Stage timings were collected with temporary instrumentation; the released CLI output is unchanged. Results depend on filesystem caches, dependencies and the Go toolchain. There is no persistent Ghi AST or executable cache in this change.

A separate run gave each compiler a fresh, independent `GOCACHE`, while keeping the module and OS caches populated. The first build took 40.68 s before and 16.53 s after; the immediate warm repeats took 6.25 s and 3.96 s. Batching lets Go schedule the complete set of imported packages together. These are single observations in before/after order, not a promise of a fixed cold-build speedup or a fresh-machine installation benchmark. [Isolated Go-cache samples](tests/performance/results/build-imports-cold-windows-amd64-go1.26.3.csv).

#### Incremental builds (v0.2.4)

Normal `ghi build`, `ghi run` and `ghi check` reuse validated generated Go code in `.ghi/build/work`. The cache key includes source contents and paths, installed Ghi package sources, manifests and lockfiles, the compiler executable, selected Go toolchain, resolved Go settings and external Go export artifacts. Local Go `replace` dependencies are checked by Go too. Source discovery, Mojave validation, dependency downloads and checksum verification still run. Generated files are hashed before reuse; missing or damaged cache data causes regeneration.

Unchanged inputs skip Ghi lowering and semantic checking. In the current source checkout, edits invalidate the changed namespace and its transitive consumers. Unaffected namespaces reuse their validated generated bodies; their declarations are still checked to reconstruct type information. Receiver specialization requires the affected inheritance component to be checked together, and changes to the class inheritance graph invalidate all namespace certificates conservatively. Compiler, toolchain, environment, dependency and manifest changes also invalidate certificates. Namespace-level semantic reuse is included in v0.2.5.

Only changed generated files are written to the stable workspace, allowing Go to reuse unaffected compiled packages. This is not a persistent per-file Ghi AST cache: source discovery, parsing and structural validation still run. The compiler also seeds its temporary output from the previous executable, allowing Go to skip unnecessary linking after checking build IDs; failed builds preserve the previous output. Embedders can supply `compiler.Options.Stats` to observe checked and reused namespaces; runtime implementation namespaces are excluded from those counters.

Debug builds, test runs and unsaved editor overlays use fresh temporary workspaces. Concurrent builds use an OS lock; a busy, read-only or unavailable cache falls back to temporary compilation. The lock is released by the OS when the process exits, including after a crash. To clear generated build data, remove `.ghi/build` while no compilation is running; installed packages under `.ghi/packages` are separate. Dependency checksum verification runs concurrently with Ghi analysis; both must succeed before generated output or an executable can be accepted.

On the DDD API example, Windows amd64, Core i9-13900HX and Go 1.26.3 (September 27, 2026), five measured samples after one warm-up pair gave these median wall times. Each pair builds unchanged sources, then changes the offset expression in `application/users/service.ghi` and builds again. The next unchanged build uses that edited source. Both compiler versions use the same copied project, output path and populated Go/module caches; phases run sequentially with no test suite running alongside them.

| DDD API build | Before | After |
| --- | ---: | ---: |
| Unchanged sources | 3.987 s | 2.797 s |
| After editing one service | 3.822 s | 3.859 s |

The unchanged build takes about 30% less time. The edited case is effectively unchanged within the observed variation; this implementation does not claim faster per-file Ghi semantic analysis. Dependency checksum verification alone still takes about 1.5 seconds on this project. Cold caches, other dependency sets and other platforms can differ. Sample zero is the warm-up pair and is excluded from these medians. [Raw samples](tests/performance/results/incremental-build-windows-amd64-go1.26.3.csv).

The final v0.2.4 pipeline overlaps checksum verification with Ghi analysis, while still requiring successful verification before accepting cached or newly generated output. Repeating the same benchmark protocol yields:

| DDD API build | Before caching/overlap | Final v0.2.4 pipeline |
| --- | ---: | ---: |
| Unchanged sources | 3.987 s | 2.095 s |
| After editing one service | 3.822 s | 2.934 s |

These v0.2.4 medians are about 47% and 23% lower respectively. The earlier five-sample baseline is reused; Go/module caches remain warm, and there are no parallel tests during measurement. The changed-file speedup comes from overlapping independent work and Go package reuse; v0.2.4 semantic checking after edits was still project-wide. Failed checksum verification preserves the previous executable. [Final build samples](tests/performance/results/parallel-build-windows-amd64-go1.26.3.csv).

The subsequent namespace semantic cache was compared directly with the published v0.2.4 compiler using `ghi check` on the same DDD project, machine and Go version. Five measured pairs after one warm-up pair per compiler gave:

| Check scenario | v0.2.4 median | Namespace cache median |
| --- | ---: | ---: |
| Unchanged sources | 1.685 s | 1.710 s |
| Edited application service | 1.722 s | 1.771 s |

This dependency-heavy example shows **no end-to-end speedup** from namespace reuse in this run: dependency preparation and checksum verification dominate the overlapping pipeline. The changed-source ranges were 1.652–1.783 s before and 1.715–1.797 s after. A separate behavioral check confirms that editing only the entry namespace rechecks that namespace and reuses three unchanged namespaces, while an inheritance change rechecks the affected component. These results establish selective semantic work, not a promise of lower wall time on every project. [Check samples](tests/performance/results/namespace-check-windows-amd64-go1.26.3.csv).

Dependency preparation now edits the staged module with `golang.org/x/mod`, avoiding two Go subprocesses. Go still downloads/resolves the selected modules and checks download sums. Ghi verifies every ZIP entry and extracted source file against the locked `h1` checksum, with bounded parallel file reads and directory enumeration that avoids a separate stat for every file. Verification is performed on every compilation, including cache hits; it is not bypassed based on timestamps. Damaged archives or extracted contents prevent accepting output and preserve the previous executable.

A final comparison against the namespace-cache implementation, using the same five-sample DDD `ghi check` protocol, measured 1.714 → 1.773 s unchanged and 1.788 → 1.849 s after an edit. The final pipeline also includes cancellation of subprocess trees. Although dependency preparation removes redundant Go commands and uses parallel hashing, this complete Windows run was about 3% slower; it does not establish an end-to-end compilation speedup. These are warm-cache Windows amd64 results, not fresh-install or cross-platform guarantees. [Dependency preparation samples](tests/performance/results/dependency-verification-windows-amd64-go1.26.3.csv).

Version v0.2.6 reuses the 32 KiB copy buffers used for module archive/source hashing instead of allocating one for every file. A CPU profile identified allocation/GC work alongside decompression and filesystem operations. All bytes are still read and checked on every compilation, and subprocess-tree cancellation remains enabled. Against the published v0.2.5 compiler, seven measured samples after warm-up gave:

| DDD `ghi check` | v0.2.5 median | Buffer reuse median |
| --- | ---: | ---: |
| Unchanged | 2.075 s | 1.582 s |
| Edited service | 2.096 s | 1.665 s |

This run was about 24% and 21% faster respectively. Each compiler used a separate identical project checkout and its own Ghi build cache; invocation order alternated to reduce ordering bias. Module/Go caches were warm; other system activity was not controlled. Windows amd64 and Go 1.26.3 were used; results do not establish cross-platform gains. [Raw samples](tests/performance/results/check-buffer-reuse-windows-amd64-go1.26.3.csv).

### HTTP API and SQLite comparison

The [HTTP benchmark](benchmarks/http-api/run.py) runs the actual `examples/ddd-api` Ghi server against a [read-only Go counterpart](benchmarks/http-api/go/main.go) for three users endpoints. The counterpart implements only the measured routes and inputs, not the complete DDD application. Both use the same Chi, UUID and SQLite versions, SQL, user-model normalization, JSON response fields, request-ID/logging/recovery/timeout middleware and one SQLite connection. Info logging is disabled for both. Each server starts with an independent copy of the same 1,000-user SQLite database.

Measured on Windows amd64 with Go 1.26.3 and `GOMAXPROCS=8`: three samples of 20,000 requests per language, endpoint and concurrency level, with 300 warmup requests before each sample. Server order alternates between samples. The client uses localhost HTTP/1.1 keep-alive, validates the status and exact JSON bytes of every response, and uses Windows QueryPerformanceCounter for latency. All 720,000 measured responses passed validation. [Raw samples and source hashes](tests/performance/results/http-ddd-windows-amd64-go1.26.3.json).

| Endpoint | Concurrent clients | Ghi requests/s | Go requests/s | Ghi / Go p95 latency |
| --- | ---: | ---: | ---: | ---: |
| List 20 users | 1 | 5,004 | 4,901 | 0.312 / 0.328 ms |
| Get one user | 1 | 6,571 | 6,789 | 0.237 / 0.225 ms |
| Missing user, expected 404 | 1 | 5,960 | 6,824 | 0.274 / 0.224 ms |
| List 20 users | 16 | 8,886 | 8,870 | 5.026 / 4.970 ms |
| Get one user | 16 | 11,788 | 12,766 | 3.746 / 3.451 ms |
| Missing user, expected 404 | 16 | 13,985 | 14,019 | 3.091 / 3.142 ms |

These are medians across samples. In this setup, list throughput is similar and successful single-user reads are about 3% to 8% lower for Ghi. The single-client 404 case is about 13% lower; Ghi captures exception stacks while the Go counterpart returns ordinary errors. Median process peak working sets across scenarios are approximately 22.0–22.6 MiB for Ghi and 21.6–22.3 MiB for Go, including startup and warmup. This is not per-request allocation or retained-heap measurement.

The benchmark is a closed-loop read workload: client and server share a machine, SQLite serializes access through one connection, and filesystem/database caches are warm. It does not measure writes, remote databases, sustained production capacity, open-loop tail latency or the entire language's overhead. Run-to-run variation and the shared bottlenecks can hide small differences.

To reproduce, install the DDD example's locked dependencies with `mojave install` from `examples/ddd-api`, then run `python benchmarks/http-api/run.py` from the repository root with Go and Python available. The runner builds both servers and the client, uses disposable databases under `.work`, and checks the Go counterpart's module versions against `mojave.lock`. Results default to `.work/http-ddd-results.json`; use `--output` to choose another destination.

### DDD not-found handling

The development DDD example now uses `QueryContext`, `Next` and `Err` for single-row lookups in both repositories. An empty result directly throws the domain `NotFoundError`, avoiding the intermediate `GoError` and its stack that `QueryRowContext(...).Scan(...)` produced for `sql.ErrNoRows`. Query, iteration, scan and close failures still become `GoError`; cancellation and a closed database are not treated as missing records. Rows are closed before constructing a successful result, with deferred cleanup for exceptional paths. The final domain exception retains its code, message and a stack pointing to `Find`.

This is an example-level optimization compatible with Ghi v0.2.3; it does not change the compiler's native-error bridge or exception semantics. In a direct missing-row benchmark using empty SQLite databases, Go 1.26.3 and `GOMAXPROCS=8`, five alternating before/after samples gave these medians. [Repository samples](tests/performance/results/ddd-404-repository-windows-amd64-go1.26.3.csv).

| Missing-row lookup | Before | After | Before / after bytes | Before / after allocations |
| --- | ---: | ---: | ---: | ---: |
| User repository | 26.23 µs | 22.99 µs | 1920 / 1488 | 44 / 40 |
| Task repository | 26.25 µs | 24.90 µs | 2016 / 1584 | 46 / 42 |

The [repository fixture](benchmarks/http-api/testdata/repository.ghi) replaces `main.ghi` in disposable copies of the before/after DDD project. Both were compiled with the released Ghi v0.2.3 compiler. Run each executable with `-test.benchtime=300ms`, a separate empty database path and the migrations directory as its final two arguments. Construction and migrations occur outside the measured loops; each loop checks the expected domain error code.

An HTTP comparison of the same two implementations ran five alternating samples of 10,000 requests per scenario and concurrency level, with 300 warmup requests. All 400,000 measured responses matched the expected status and exact JSON bytes. [HTTP before/after samples](tests/performance/results/http-ddd-404-before-after.json).

| HTTP workload | Clients | Before requests/s | After requests/s | Before / after p95 |
| --- | ---: | ---: | ---: | ---: |
| Get one user | 1 | 6,127 | 6,590 | 0.270 / 0.253 ms |
| Missing user, expected 404 | 1 | 6,218 | 6,708 | 0.255 / 0.235 ms |
| Get one user | 16 | 14,433 | 15,489 | 3.021 / 2.812 ms |
| Missing user, expected 404 | 16 | 13,538 | 13,575 | 3.283 / 3.251 ms |

Single-client 404 throughput is about 8% higher by median in this run; at 16 clients it is effectively unchanged. Samples overlap substantially, so these figures do not establish a universal or statistically significant HTTP speedup. The repeatable structural saving is one fewer intermediate exception and four fewer allocations per missing-row lookup. Successful reads also avoid the surrounding catch wrapper. The existing SQLite, localhost and closed-loop limitations still apply.

The HTTP runner also accepts `--baseline-ghi /path/to/old-server` to compare two Ghi binaries, and `--scenarios get missing` to focus on successful and missing single-user lookups. Current-source hashes describe the new server; binary hashes identify both executables. The old server must implement the same measured routes and accept the DDD environment variables.

### Request Journal: HTTP, SQLite and allocations

The v0.2.8 source was compared with an independent Go implementation of the measured read routes on Windows amd64, Core i9-13900HX, Go 1.26.3, September 28, 2026. Both used Chi v5.3.2, modernc SQLite v1.59.0, identical SQL/1000-row database snapshots, WAL, foreign keys/busy timeout, one database connection and matching HTTP/context timeouts. Every response was checked against expected JSON and identical bytes. Ghi uses typed exceptions and the published validation package; Go returns ordinary errors and uses equivalent direct validation. These are application comparisons, not isolated compiler overhead.

Five samples per case, 10000 requests per sample, 300 warm-up requests, alternating Ghi/Go order, GOMAXPROCS=8 and fresh server processes. The table shows medians with **16 concurrent clients**; the raw data also includes one client. p95/p99 are medians of each sample's latency percentiles. No race, coverage or debug instrumentation was enabled.

| Route | Ghi req/s | Go req/s | Ghi p95 / p99, ms | Go p95 / p99, ms |
| --- | ---: | ---: | ---: | ---: |
| List 20 | 13,613 | 13,867 | 3.172 / 4.804 | 3.132 / 4.739 |
| Get one | 30,844 | 30,123 | 1.356 / 2.095 | 1.392 / 2.198 |
| History | 17,658 | 17,266 | 2.010 / 2.841 | 2.078 / 2.845 |
| Missing (404) | 30,751 | 33,394 | 1.389 / 2.091 | 1.288 / 1.948 |
| Invalid ID (422) | 126,414 | 138,228 | 0.402 / 0.701 | 0.369 / 0.661 |

| Route | Ghi bytes/request | Go bytes/request | Ghi allocations/request | Go allocations/request |
| --- | ---: | ---: | ---: | ---: |
| List 20 | 16,025 | 15,974 | 286.9 | 285.8 |
| Get one | 6,078 | 6,093 | 82.0 | 83.0 |
| History | 7,508 | 7,526 | 120.5 | 121.5 |
| Missing (404) | 6,554 | 6,238 | 82.5 | 80.6 |
| Invalid ID (422) | 5,475 | 4,630 | 53.4 | 46.5 |

Allocation values use server `runtime.MemStats` deltas and include HTTP work plus amortized statistics-request overhead. Median peak working set across all samples was 22.61 MiB for Ghi and 21.55 MiB for Go; it includes startup and warm-up. The statistics/pprof server is injected only into a temporary benchmark copy, never the shipped service.

Successful routes were within about 2.4% of Go throughput at 16 clients in this run; 404 and invalid-ID responses were about 8% slower. One-client results and earlier runs varied. This closed-loop localhost workload does not establish universal parity, production tail latency or maximum capacity. Writes and migration startup are tested separately and are not timed in this comparison. [Final samples and fingerprints](tests/performance/results/request-journal-final-windows-amd64-go1.26.3.json), [initial samples](tests/performance/results/request-journal-windows-amd64-go1.26.3.json).

The initial missing-record allocation profile attributed about 10% of allocated bytes to stack materialization: `QueryRow.Scan` produced a `GoError`, then the repository converted it to `NotFound`, capturing a second trace. The repository now uses `QueryContext`, `Next` and `Err` to distinguish absence from actual database failure before constructing the single `NotFound`. Actual query/iteration/scan errors still propagate. The Go reference uses the same query API.

A separate controlled Ghi before/after comparison used the saved original binary, 30000 requests per sample and five alternating repeats. On 404, median allocation bytes fell from 7002 to 6375 with one client and 7169 to 6541 with 16 (about 9%); approximately five allocations/request were removed. Median throughput increased 5.5% and 1.6% respectively. Successful reads/history saved about one allocation; their timing changes were mixed. These are measured service improvements, not a general exception-runtime speedup. [Before/after samples](tests/performance/results/request-journal-query-before-after.json), [initial allocation profile](tests/performance/results/request-journal-initial-ghi-allocs.txt), [final allocation profile](tests/performance/results/request-journal-final-ghi-allocs.txt), [final CPU profile](tests/performance/results/request-journal-final-ghi-cpu.txt).

Reproduce from a Git checkout containing tag `v0.4.0`, with Go, Git and Python 3 installed:

```sh
python benchmarks/request-journal/run.py --requests 10000 --runs 5 --profile --output .work/journal-results.json
```

The comparison runner uses the compiler and pre-authentication service source from tag `v0.4.0` so its workload matches the independent Go implementation. The current production service additionally checks sessions and scopes SQL by owner; these historical comparison numbers do not measure that extra work. The runner builds both implementations, installs locked Ghi packages, checks Go dependency versions, verifies responses and records binary/source fingerprints. It retains temporary binaries/databases/profiles under `.work/journal-bench-*` for inspection. `--baseline-ghi PATH` compares with a saved instrumented Ghi server; `--scenarios get history missing` restricts the workload. The native `BenchmarkRequestRead` command measures the current authenticated handler.

## Files, namespaces and imports

Files use UTF-8 and the `.ghi` extension. Each file starts with `namespace`. A namespace must exactly match its directory relative to the project root: `namespace app.users` belongs in `app/users/`, and `namespace main` belongs in the root. Installed packages use their registered namespace as the package-root prefix: `arm092.migrations` belongs at that package root and `arm092.migrations.schema` in its `schema/` directory. Files in one directory share a namespace; imports are local to each file. The executable entry point is `func main()` in namespace `main`.

Ghi imports use dotted paths:

```text
import application.users
import application.users as users
import application.users.Service as UserService
import arm092.migrations.Migrator
import someone.migrations.Migrator as OtherMigrator
```

A namespace import exposes its members through the namespace name or alias. A selected type import exposes a class, interface or named type directly, allowing `new UserService(...)`. Aliases resolve name collisions. Imports must be used; duplicate local bindings and dependency cycles are rejected.

Native Go imports retain a quoted `go:` path:

```text
import fmt "go:fmt"
import http "go:net/http"
import chi "go:github.com/go-chi/chi/v5"
```

Quoted Ghi namespace imports are not supported. Package identity and installation are described under [Mojave packages](#mojave-packages).

### Naming and file organization

The compiler enforces source filenames, directory layout and file organization.
Identifier casing follows the conventions below and can be checked with Ghi
Quality. Casing does not determine Ghi declaration visibility.

| Declaration | Convention | Examples |
| --- | --- | --- |
| Source files | `snake_case.ghi` | `user_service.ghi`, `http_server.ghi` |
| Classes, interfaces, enums and named types | `PascalCase` | `UserService`, `UserRepository`, `Status`, `HTTPServer` |
| Class methods and fields | `camelCase` | `findByEmail`, `createdAt`, `userID` |
| Parameters and local variables | `camelCase` | `requestTimeout`, `userID` |
| Namespace segments | Lowercase | `app.users`, `infrastructure.sqlite` |

Acronyms may retain their conventional spelling, such as `HTTPServer` and
`userID`. Interface names describe a contract without a mandatory `I` prefix.
Imported aliases, native Go API members and serialization tags retain their
required external spelling.

For production source, put one named class, interface, enum or other named type
in its own file. Derive the filename from the type: `UserService` belongs in
`user_service.ghi`. Put additional types in separate files. Keep namespace-level
functions out of type files; place them in function files named for their purpose,
such as `user_lookup.ghi`. Keep standalone constant declarations in separate
constant files. Imports and the namespace header accompany whichever declarations
need them. Tests belong under `tests/`; test-framework entry points and native Go
interop declarations follow the names required by their external contracts.

Production files cannot mix namespace types, functions, constants or variables.
A function file can contain multiple free functions; constant files and variable
files can each contain multiple declarations of their own category. Empty files
with only a namespace and imports are permitted, subject to unused-import checks.
Application tests under the project-root `tests/` directory are exempt from the
one-type and homogeneous-content rules, but retain snake_case filenames,
namespace-directory matching and normal visibility. A `_test.ghi` suffix outside
that directory does not grant an exemption.

### Namespace visibility

Top-level classes, interfaces, enums, named types, functions, constants and
variables accept `public` or `private`. Omitting a modifier means `private`.
Capitalizing an identifier does not export it.

```ghi
// app/users/user_service.ghi
namespace app.users

public class UserService {
	public func greet() string {

		return "Hello"
	}
}
```

```ghi
// app/users/helpers.ghi
namespace app.users

private func normalize(value string) string {

	return value
}

public func greeting() string {

	return normalize("Hello")
}
```

A private namespace declaration is accessible from every file in that exact
namespace. Parent and child namespaces are separate: neither `app` nor
`app.users.admin` can access private declarations in `app.users`. Both namespace
imports and selected type imports enforce this rule. Public variables may use
explicit types or inferred types; importing them refers to the same storage.

`protected` applies only to class members and permits access from the declaring
class and its descendants. Class-member `private` remains class-scoped; it is
separate from namespace-level `private`. Native `go:` imports retain Go's own
exported-name rules.

## Types and collections

Ghi uses static types and Go-style inference: `name := "Ada"`, `var count int = 0`, `const limit = 10`. Primitive types include `bool`, `string`, integer and floating-point types. Arrays, slices, maps, channels, native structs, pointers and function types use Go forms. Comments use `//` or `/* ... */`.

```ghi
namespace main

func main() {
	names := []string{}
	names = append(names, "Ada")

	scores := map[string]int{}
	scores["Ada"] = 10

	fixed := [3]int{1, 2, 3}
	buffer := make([]byte, 16)
	lookup := make(map[string]int)
	lookup["first"] = fixed[0]
	println(names[0], scores["Ada"], len(buffer), lookup["first"])
}
```

`[]T{}` is an empty slice; `[N]T{...}` is a fixed-size array; `map[K]V{}` is an initialized empty map. `make` allocates slices, maps or channels. A nil map cannot be written to until initialized. Zero-filled allocations containing nonnullable Ghi objects or unconstrained generic values are restricted: initialize those values explicitly, for example by appending constructed objects.

## Enums

Enums are available starting with Ghi v0.2.2.

A plain enum declares its own type. Pass its cases to parameters of that type; strings and cases of another enum are not assignable. Its zero value is the first declared case. Plain cases support equality, map keys and generic `comparable` constraints; construct values using declared cases, not casts or composite literals. Plain cases are runtime values, so they cannot initialize a `const`.

```ghi
enum Direction {
	North,
	South,
}

func move(direction Direction) string {
	return match direction {
		Direction.North => "north",
		default => "south",
	}
}
```

For explicitly assigned values, declare the backing type: `string`, `int` or `bool`. Every case must have a literal value of that type. These cases are ordinary typed constants and can be passed directly to native Go or Ghi functions accepting the backing type.

```ghi
enum Status string {
	Pending = "pending",
	Done = "done",
}

enum HttpCode int {
	OK = 200,
	NotFound = 404,
}

enum SwitchState bool {
	On = true,
	Off = false,
}

func report(status string, code int, enabled bool) {
	println(status, code, enabled)
}

func main() {
	report(Status.Pending, HttpCode.OK, SwitchState.On)
}
```

Case definitions are immutable: `Status.Pending = "other"` and `Direction.North = Direction.South` are errors. A local variable initialized from a case remains assignable: `status := Status.Pending; status = "custom"` is valid. A backed enum name is an alias for its backing type, so a `Status` parameter also accepts arbitrary strings; it does not validate membership.

Enums are declared at namespace scope and must contain at least one case. Case names and values must be unique. Assigned values without a backing type, missing values in a backed enum, and mismatched literal types are rejected. Enum cases work with `match`; Ghi 1.4 also supports exhaustive plain-enum matches without a final `default` arm (see [control flow and match](#control-flow-and-match)).

## Classes and inheritance

Classes have fields, constructors and methods. Visibility defaults to `private`; `protected` allows descendant access and `public` allows external access. Ghi supports single class inheritance and multiple implemented interfaces.

```ghi
namespace main

class Person {
	protected name string

	constructor(name string = "Guest") {
		this.name = name
	}

	public func describe() string {
		return this.name
	}
}

class Developer extends Person {
	constructor(name string) {
		parent(name)
	}

	public override func describe() string {
		return parent.describe() + " writes Ghi"
	}
}

func main() {
	developer := new Developer("Ada")
	var person Person = developer
	println(person.describe())
}
```

- `this` refers to the current object.
- `parent(...)` initializes the parent; `parent.method(...)` invokes its implementation on the same object.
- `override` is required when overriding a parent method. Its signature must be compatible and visibility cannot be reduced.
- Calls through a parent reference use the concrete object's override.
- Both `new Person("Ada")` and `Person("Ada")` construct an object.
- Trailing parameters may have defaults. Required parameters cannot follow optional parameters. Method overloading is not supported.
- An omitted parent constructor call is allowed when the parent can be initialized without arguments.

### Abstract classes and static members (v0.5.0)

Abstract classes and static members are available starting with Ghi 0.5.0.

```ghi
abstract class Greeter {
	public abstract func greet() string
}

class FriendlyGreeter extends Greeter {
	public static created int = 0
	private name string

	constructor(name string = "Guest") {
		this.name = name
		FriendlyGreeter.created++
	}

	public static func make(name string = "Guest") FriendlyGreeter {
		return new FriendlyGreeter(name)
	}

	public override func greet() string {
		return "Hello, " + this.name + "!"
	}
}

func main() {
	var greeter Greeter = FriendlyGreeter.make("Ada")
	println(greeter.greet())
	println(FriendlyGreeter.created)
}
```

An `abstract class` may contain fields, constructors, implemented methods and abstract methods. It cannot be instantiated, with or without `new`. Abstract methods have no body, must be `public` or `protected`, and require an abstract class. A concrete descendant must implement every inherited abstract method using `override`, with a compatible signature and no reduction in visibility. Calls through an abstract parent reference dispatch to the concrete implementation. `parent.method()` requires an implemented parent method. An abstract class that declares `implements` must explicitly declare the required methods, using abstract declarations where appropriate.

Static fields belong to their declaring class, and static methods are called without creating an object. Use `Class.field` and `Class.method()`; access through an instance, `this` or `parent` is rejected. Visibility and parameter defaults work as with instance members. Static methods cannot be abstract, overridden or hidden by descendant methods, and do not satisfy instance interface requirements. Constructors cannot be static.

Static fields require an explicit type and may have an initializer. A nonnullable class field requires an initializer; zero-safe types can omit it. Initialization follows Go package initialization order and cycle checks. Inherited static fields refer to the same storage as their declaring class. For generic classes this storage is shared across all type arguments, so static field types cannot depend on the class type parameters. Static methods may use those parameters: `Factory[int].make(...)`. Generic arguments and their constraints are checked even for inherited members. Synchronize mutable static fields when accessing them from multiple goroutines.

`abstract` and `static` are contextual modifiers: existing ordinary identifiers with these names remain valid. A runnable example is in [`examples/abstract-static`](examples/abstract-static).

## Language additions in Ghi 1.4

Run [the complete example](examples/language-features) with Ghi 1.4.0 or later. Each type goes in its own file. The snippets use the same rules as production projects.

### Class contracts and named calls

`users/user.ghi`

```ghi
namespace users

public final class User {
	constructor(public readonly id int, public name string, public nickname ?string = nil) {}

	public func label(prefix string = "") string {
		return prefix + (this.nickname ?? this.name)
	}
}
```

The example combines constructor promotion with the nullable operators introduced in this release. A visibility modifier in a constructor parameter list declares an instance field and initializes it from the parameter. Unmarked parameters are local. The compiler inserts assignments after parent initialization, before the rest of the body. A promoted name cannot duplicate another member. Use an ordinary parameter and explicit assignment when a value needs validation or transformation first.

A `readonly` instance field must be initialized by its declaring constructor on every successful path. Write directly to `this.field` once. A derived constructor, closure or setter cannot change it. Use initialization outside loops. The restriction is shallow. A referenced object may still change and a slice may still have mutable elements. Use `final class` to disallow inheritance or `public final func` to prohibit overriding an individual instance method. Final methods require a concrete implementation.

```ghi
user := new User(name: "Ada", id: 1)
label := user.label(prefix: "@")
```

Supply positional arguments first and named arguments after them. Names are case-sensitive. The caller can skip defaults and specify parameters out of order. Explicit argument expressions execute once in written order. Missing required, unknown and repeated parameters are errors. Use named arguments on directly declared Ghi functions, methods and constructors with individually named, fixed parameters. Use positional calls for Go APIs, function values and variadics. When reordering arguments of generic functions, supply explicit type arguments, for example `choose[int](b: 2, a: 1)`. Changing a public parameter name may break callers.

### Optional values and lazy evaluation

```ghi
var attempts ?int = 0
var enabled ?bool = false
var alias ?string = nil
alias ??= "Guest"
count := attempts ?? 3
active := enabled ?? true
```

`count` is 0 and `active` is false. Only `nil` selects the fallback. Nullable primitive declarations accept the underlying scalar or nil. A stable local narrows after a nil check. For example, `if attempts != nil { return attempts + 1 }` returns an integer. Keep `*int` for a native pointer. It retains Go pointer identity.

- `user?.profile?.name` checks each optional receiver once. If a receiver is nil its member access and method arguments are skipped. A present scalar result becomes optional. A result that is already nullable stays nullable.
- `user?.label(prefix: "@") ?? "Guest"` supplies a value when the optional receiver or result is absent. The right operand runs only on absence. Chained fallbacks associate to the right. Use parentheses when combining with arithmetic or ternaries.
- `user.nickname ??= loadNickname()` sets a writable target only if absent. It is a statement. It provides no synchronization across goroutines. Use explicit control flow for multi-step updates.
- For a required receiver use ordinary `.` access. For a method with no result, use an explicit nil check and a statement. Test nil, present zero, present nonzero, and side effects in skipped branches.

### Method type parameters

`collections/batch.ghi`

```ghi
namespace collections

public class Batch[T any] {
	constructor(protected readonly items []T) {}

	public func map[R any](transform func(T) R) []R {
		output := make([]R, 0, len(this.items))
		for _, item := range this.items {
			output = append(output, transform(item))
		}

		return output
	}
}
```

`T` belongs to the batch. Each call chooses `R` independently. Given `batch` of type `Batch[int]` and `import fmt "go:fmt"`, both forms are valid.

```ghi
labels := batch.map[string]((n int) string => {
	return fmt.Sprint(n)
})
doubled := batch.map((n int) int => {
	return n * 2
})
```

The callback determines the inferred result in the second call. A bound such as `[R comparable]` rejects slices. Choose distinct method and class type parameter names. Concrete instance and static methods can introduce type parameters. Generic methods are inherited and statically selected. The compiler emits typed generic functions with an explicit receiver for instance calls. No reflection is required. Generic methods cannot be abstract, interface requirements, overrides, or unbound method values. Use a non-generic interface with concrete parameter types for dynamic dispatch.

## Interfaces and generics

Interfaces describe method contracts. Classes are nominal types; interfaces are structural. An explicit `implements` clause checks and documents the intended contract. A matching public method set can satisfy an interface without the clause.

```ghi
namespace main

interface Identifiable {
	func getId() int
}

class User implements Identifiable {
	public func getId() int {
		return 7
	}
}

class Repository[T Identifiable] {
	public func identify(item T) int {
		return item.getId()
	}
}

class UserRepository extends Repository[User] {}

func main() {
	repository := new UserRepository()
	println(repository.identify(new User()))
}
```

`T` is a type parameter. `Repository[User]` substitutes `User` for `T`; `T Identifiable` requires the interface's public methods with compatible signatures. Private or protected methods do not satisfy an interface bound.

Type parameters are supported on functions, named types, classes and interfaces. Constraints include `any`, `comparable`, named interfaces and Go-style type sets. Parent arguments are explicit, including `Child[T any] extends Base[T]` and chained substitutions. Distinct generic class instantiations remain distinct types.

Multiple bounds can be combined with `type Entity interface { Identifiable; Labelled }`, then used as `[T Entity]`. Inline `[T interface { Identifiable; Labelled }]` also works. Embedded generic interfaces such as `Reader[int]` preserve their argument types in method calls and defaults. See the runnable [constraints](examples/constraints) and [inheritance](examples/inheritance) examples.

Concrete methods can introduce additional type parameters in Ghi 1.4. Generic fields and locals need initialization because `T` may represent a nonnullable object.

Class-to-interface conversions require public methods in declarations, assignments, arguments, returns and collections. This also applies to embedded and generic interfaces.

**Runtime interface conversions:** runtime interface assertions and type switches enforce the same public-method requirement, including values stored in native `any`. Private and protected methods cannot satisfy a structural interface. A descendant that overrides a protected method as public can satisfy it. Nominal assertions to a class still work; normal visibility checks apply when accessing its members.

```ghi
interface Reader {
	func read() int
}

class Secret {
	private func read() int {
		return 42
	}
}

func inspect() {
	var value any = new Secret()
	reader, ok := value.(Reader)
	println(ok, reader == nil) // false true
}
```

A failed comma-ok assertion produces `nil, false` for a Ghi interface. A single-result assertion fails with a Go runtime panic; it does not become a catchable `GoError`. A type switch skips an interface case that requires a hidden method and can still select a nominal class case or `default`.

## Nullable values

Ghi object references are nonnullable by default. Put `?` **before** the type to permit absence: `?User`, `[]?User`, `map[string]?User`. Check for `nil` before accessing a nullable object.

```ghi
namespace main

class User {
	public name string
	constructor(name string) {
		this.name = name
	}
}

func findUser(found bool) ?User {
	if found {
		return new User("Ada")
	}

	return nil
}

func main() {
	user := findUser(true)
	if user != nil {
		println(user.name)
	}
}
```

Constructors must initialize nonnullable fields on every successful path. The compiler tracks proven non-null values; reassignment and closure writes can invalidate that proof. Map lookups and channel receives involving Ghi objects or type parameters preserve absence through nullable results.

Concrete objects can be passed to nullable parameters and appended to nullable collections:

```ghi
func count(users ...?User) int {
	return len(users)
}

func collect() {
	users := []?User{}
	users = append(users, new User("Ada"), nil)
	println(count(new User("Grace"), nil), count(users...))
}
```

Nullable declarations and slices are invariant: `?Child` cannot be assigned directly to `?Base`, and `[]?Child` cannot be passed as `[]?Base`. After checking a nullable child for `nil`, its concrete object can be assigned to a nullable base. Variadic spread arguments must already have the declared slice type.

For a Ghi object type `T`, equality between `?T` values compares the contained object reference, including inside generic functions and methods. Two nullable values containing the same object compare equal. Explicit native pointers (`*T`) retain Go pointer identity.

## Functions and closures

Named functions use `func`. Anonymous functions can use Go-style `func(...) ... { ... }` or typed block arrows. Both capture variables from the surrounding lexical scope automatically; no capture list is required.

```ghi
namespace main

func main() {
	total := 0
	add := (value int) int => {
		total += value

		return total
	}

	read := func() int {
		return total
	}
	println(add(2), add(3), read())
}
```

Arrow bodies are blocks, for example `() => { ... }`. Parameters are explicitly typed; return types follow the parameter list. Captured mutable variables are shared with the enclosing scope, so concurrent access still needs synchronization. Function values and bound method values are supported.

## Exceptions and native Go errors

Use `throw`, typed `catch` and optional `finally`. Throwable classes inherit from `Exception`.

```ghi
namespace main

class ValidationError extends Exception {
	constructor(message string, code int = 0) {
		parent(message, code)
	}
}

func main() {
	try {
		throw new ValidationError("Name is required", 422)
	} catch err ValidationError {
		println(err.code, err.typeName, err.message)
		for _, frame := range err.stackTrace {
			println(frame.functionName, frame.file, frame.line)
		}
	} finally {
		println("Finished")
	}
}
```

| Exception field | Type | Meaning |
| --- | --- | --- |
| `code` | `int` | Application error code; default `0` |
| `typeName` | `string` | Fully qualified concrete exception type |
| `message` | `string` | Human-readable explanation |
| `stackTrace` | `[]StackFrame` | Original Ghi function, file and line information |

`Exception(message = "", code = 0)` is directly constructible. The trace identifies the first throw. Rethrowing the same object preserves it even if the first read occurs after the rethrow. Catches are considered in source order. `finally` runs on normal completion and exception unwinding.

Uncaught Ghi exceptions include their concrete type, code, message and original source trace. This metadata is also retained when a native Go library runs a callback on its own goroutine, such as `time.AfterFunc`; Go may additionally print its native panic stack. Synchronous callbacks still propagate exceptions to an enclosing Ghi `catch`.

Native Go calls with a trailing `error` automatically raise `GoError` for non-nil errors and yield the other results on success:

```ghi
namespace main

import strconv "go:strconv"

func main() {
	try {
		value := strconv.Atoi("42")
		println(value)
	} catch err GoError {
		println(err.message)
	}
}
```

`GoError` preserves the native error as `cause` and defaults to code `0`. Go runtime faults are not ordinary catchable Ghi exceptions. Handle exceptions inside the goroutine that can throw them; an outer goroutine's catch cannot intercept them.

The compiler applies the trailing-error rule to every Ghi call site, including calls to Ghi functions, callbacks passed through parameters, function fields, closures and reassigned aliases. A non-nil last result of type `error` raises `GoError`; a nil error is removed and the other results are returned. A function returning only `error` therefore produces no result on success. Function declarations and callback signatures still describe their raw Go-compatible results; native `.go` call sites are not transformed. Accessing an error-valued field such as `err.cause` returns the error as data and does not throw.

```ghi
func value() (int, error) {
	return 42, nil
}

func invoke(callback func() (int, error)) int {
	return callback()
}

func main() {
	println(invoke(value)) // 42; the nil error is removed at callback().
}
```

This unified rule is available in Ghi 0.2.13. It applies consistently to direct calls, function variables, parameters and class fields.

## Control flow and match

Use Go-style `if`, `for`, `range`, `switch`, `select`, `break`, `continue`, `return` and `defer`. Conditions do not require parentheses. Newline and semicolon rules follow Go, so opening braces normally stay on the declaration or condition line.

`defer` belongs to its enclosing user function, including when registered inside `try`, `catch` or `finally`. The function and arguments are captured at registration; deferred calls run in reverse registration order when that function exits. A deferred error at function exit can be caught by the caller.

```ghi
func finish() {
	try {
		defer println("deferred")
		println("body")
	} finally {
		println("finally")
	}
	println("after try")
}
// Output: body, finally, after try, deferred.
```

`match` is a value expression:

```ghi
namespace main

func main() {
	status := 201
	label := match status {
		200, 201 => "success",
		404 => "not found",
		default => "other",
	}
	println(label)
}
```

The subject is evaluated once. Only the selected result expression is evaluated. Arms must produce compatible result types. Ghi 1.4 permits omitting `default` for a plain enum when every declared case appears exactly once. Missing cases are reported by name; adding an enum case invalidates incomplete matches. Candidates in this form must be declared cases, not variables or arbitrary expressions. Backed enums and other subjects still require a final `default` because their underlying string/int/bool types admit values outside the declared cases. Nested matches work; destructuring, guards, type patterns and block arms are not implemented.

```ghi
enum Direction { North, South }

func describe(direction Direction) string {
	return match direction {
		Direction.North => "north",
		Direction.South => "south",
	}
}
```

This exhaustive enum form is available in Ghi 0.2.13.

## Concurrency

The keyword is `go`. Ghi uses Go runtime goroutines, channels and synchronization libraries:

```ghi
namespace main

func main() {
	values := make(chan int, 1)
	go func() {
		values <- 42
	}()
	println(<-values)
}
```

Use `select` to coordinate channel operations. Native goroutine and deferred calls capture their arguments when scheduled. Ghi does not make unsynchronized shared writes safe.

## Go interoperability

Import Go's standard library directly with `go:` paths. Install third-party modules through Mojave, then import their Go module paths. Native functions, structs, interfaces and callbacks are available within the compiler's supported interoperability rules. The trailing-error bridge described above applies to native calls.

For example, the [DDD API](examples/ddd-api) uses the chi router, SQLite, HTTP controllers, application services and repositories. Ghi's custom object representation is not a drop-in replacement for arbitrary native Go structs; conversions and callback signatures must match the receiving API.

## Mojave packages

Ghi 1.5.1 bundles [Mojave v1.0.0](https://github.com/arm092/mojave/releases/tag/v1.0.0).

Each library must declare its exact package identity in the root `mojave.json`, for example `{"name":"arm092/http","version":1,"dependencies":{}}`. Application manifests can omit `name`. A URL or an existing lock does not bypass this check. Upgrade old library refs to named releases and run `mojave update` once to regenerate the lock.

Mojave is developed in its own public [repository](https://github.com/arm092/mojave) and has an independent version. A compatible version is included with the compiler. It installs Ghi libraries from Git repositories and Go libraries through the Go toolchain. Run commands in your project directory. `mojave add` creates `mojave.json` automatically if it does not exist; you do not need to create it by hand. Failed dependency resolution does not leave a newly created manifest behind.

```sh
mojave add arm092/migrations https://github.com/arm092/ghi-migrations.git v0.5.1
mojave add go:github.com/go-chi/chi/v5@v5.3.2
mojave install
mojave update
```

The `arm092/migrations` package identity maps to namespace `arm092.migrations`. Its selected class import is `import arm092.migrations.Migrator`. Different owners can publish packages with the same short name.

| Path | Purpose | Commit it? |
| --- | --- | --- |
| `mojave.json` | Requested Ghi and Go dependencies | Yes |
| `mojave.lock` | Resolved versions/commits and integrity information | Yes |
| `.ghi/packages/<namespace>` | Installed Ghi package source | No |
| `.ghi/` | Local dependency and generated operation state | No |

Go dependencies use the Go module cache. Mojave's manifest and lock describe dependencies; generated Go modules are build details, so a Mojave project does not need hand-maintained `go.mod` or `go.sum` files.

`install` replays an existing lock. `update` explicitly resolves requested refs again. Git refs may be exact tags, branches or commits; version ranges such as `^1.2` are not supported. Existing verified Ghi package caches can be reused offline. Git dependencies require Git on PATH and repository access. Mojave 1.0 resolves short names such as `mojave add arm092/http` through the Ghi registry. If a package is unpublished or the registry is unreachable, supply the repository URL and tag explicitly.

Remove dependencies with `mojave remove arm092/migrations` or `mojave remove go:github.com/go-chi/chi/v5`. Edit libraries in their own repositories, not inside `.ghi/packages`.

## Conditional expressions

Ghi 0.2.10 supports `condition ? trueValue : falseValue`:

```ghi
status := active ? "active" : "inactive"
price := premium ? 100 : 150
return user != nil ? user.name : "Guest"
```

The condition must be `bool`. It is evaluated once, and only the selected branch is evaluated. Both branches are checked at compile time and must produce one value with compatible types; the compiler infers a common result type. Two untyped `nil` branches cannot establish a result type. There is no implicit string/number truthiness and no abbreviated `value ?: fallback` form.

The operator binds less tightly than arithmetic, comparisons and boolean operators. It can appear in assignments, return values, arguments, default arguments, collections and control conditions. Parenthesize nested ternary expressions:

```ghi
label := admin ? "Admin" : (active ? "User" : "Disabled")
var selected ?User = active ? new User("Arman") : nil
```

Nullable type syntax remains `?User`; the formatter prints spaces around ternary `?` and `:` while keeping nullable type prefixes adjacent. Lowering uses a typed immediately invoked function with `if`, preserving branch laziness and exception propagation. Source coverage counts original statements, not the generated control statements. This feature was introduced in Ghi 0.2.10.

Run the [ternary example](examples/ternary/main.ghi) with Ghi 0.2.10 or newer:

```sh
ghi run examples/ternary
```

It demonstrates status and price selection, parenthesized nesting, nullable objects, conditional return values and lazy fallback calls. The output ends with `Selected: Ready`; `Fallback evaluated` is never printed because the fallback branch is not selected.

## Testing and formatting

Application tests belong in a separate project-root `tests/` directory. Production builds exclude that directory, and production namespaces cannot import test namespaces. Use the built-in `ghi.test` namespace in files under `tests/`. The test runner also accepts existing `go:testing` suites. No package installation is required. Run the [working example](examples/testing/tests/users.ghi) with `ghi test -v examples/testing`.

```ghi
namespace tests

import ghi.test

func TestSequence(t *test.T) {
    ids := test.NewFactory((n int) int => {
        return n * 10
    })
    test.Equal(t, 10, ids.Make())
    test.Equal(t, []int{20, 30}, ids.Many(2))
}
```

- `test.Equal(t, want, got)` compares values deeply, including slices and maps. `NotEqual`, `True`, `False` and `Contains` report failures and continue. `test.Require(t, ok, message)` stops the current test. Use `*test.B` for benchmarks.
- `test.Request(t, handler, method, target, body, headers...)` runs an HTTP handler in memory. Optional headers use `http.Header`. Check `test.Status(t, response, 201)` and `test.JSONEqual(t, expected, response.Body.String())`. JSON comparison ignores whitespace and object key order, preserves array order and compares number literals exactly.
- `test.Fixture(t, "user.json")` reads text relative to `tests/fixtures/`. `test.FixtureJSON[map[string]string](t, "user.json")` decodes a fresh typed value. Missing files, invalid JSON and paths escaping the fixture root fail the test. The project loader, formatter and quality commands skip this data directory during project scans.
- Each `test.NewFactory` owns a sequence starting at 1. `Make()` calls the builder once and `Many(n)` returns a typed slice of n values. Builders can return Ghi objects and capture local test state. Factories do not write to a database.

```sh
ghi test .
ghi test -v -run User .
ghi fmt .
ghi fmt --check .
ghi check .
```

Ghi v0.2.2 also supports `ghi check --stdin --filename /absolute/project/main.ghi /absolute/project` for editor integrations. Send UTF-8 source on standard input. The buffer replaces that existing production file only in memory; other sources and dependencies come from the project, and diagnostics retain the original path and source positions. This does not create new files or check files excluded from production, including `tests/`. Flags precede the optional project directory.

The canonical formatter sorts imports by path, uses tabs, expands nonempty blocks, indents switch/select cases, and puts collection entries on separate lines. It inserts a blank line before `return` when another statement precedes it in the same block. Empty blocks remain `{}`. GoLand's Reformat Code uses this formatter on the editor buffer.

### Syntax analysis for tools (v0.2.9)

```sh
ghi analyze --json source.ghi
ghi analyze --json --stdin --filename source.ghi
```

Analysis validates one UTF-8 source file with the Ghi parser and returns JSON. It does not install Go, resolve dependencies, create a build workspace or modify files. It accepts library and test source files without a `main` entry point. Project traversal and exclusions belong to the calling tool. `ghi check` remains the command for project semantic validation.

The response contains `schemaVersion: 1`, `filename`, `namespace`, `sha256`, `capabilities`, `tokens` and `diagnostics`. The digest covers the exact input bytes. Successful capabilities are `syntax`, `tokens` and `delimiterPairs`; this API does not provide resolved symbols or type information. Consumers must check the schema and capabilities before using token spans, and verify the digest again before applying edits.

Each token has `kind`, `text`, `start`, `end`, `line`, `column`, `implicit` and `matching`. Offsets are zero-based UTF-8 bytes with an exclusive end; line and column are one-based, with columns also measured in bytes. Token text preserves original comments, raw strings and CRLF. Compiler token kinds include `IDENT`, `COMMENT`, `STRING`, numeric/literal kinds, lowercase Go keywords and literal punctuation/operators; Ghi-specific keywords such as `class` and `catch` are `IDENT`, and nullable `?` has kind `?`. Implicit semicolons have kind `;`, text `\n`, zero width and `implicit: true`. There is no EOF token. `matching` is the zero-based partner index for `()`, `[]` and `{}`, or `-1`; indices include comments and implicit semicolons.

Success exits with code 0. Syntax failures exit with code 1 and return a JSON diagnostic (`kind: "syntax"`, `message`) with empty token/capability arrays. Diagnostic messages may include parser locations; lowered parser positions must not be used as source edit ranges. File read/output failures exit 1 with a stderr message; usage errors exit 2. Flags precede the filename. The stdin filename is a label and defaults to `stdin.ghi`; it does not need to exist on disk.

### Expression types for tools

```sh
ghi analyze --json --types --project ./project ./project/main.ghi
ghi analyze --json --types --project ./project --stdin --filename /absolute/project/main.ghi
```

Supply `--types` and `--project` together. This mode checks the production project using its Go toolchain and resolved dependencies; toolchain setup and dependency loading may need network access. The target must be an existing production file. Stdin overlays that file in memory and requires an absolute filename. Sources, manifests, locks and the project `.ghi` cache are not edited.

Successful schema-version-1 responses add the `expressionTypes` capability and optional entries such as `{"start": 123, "end": 132, "type": "?User"}`. Ranges use the original UTF-8 bytes, with an inclusive start and exclusive end. Types retain selected import aliases, nullable Ghi notation, explicit Ghi tuples and native Go pointers. Consumers must verify the source SHA-256 and capability, convert byte offsets to editor offsets and select the smallest containing range.

The index includes checked full calls, the Ghi result of calls whose trailing error becomes an exception, complete ternary and match expressions, class field reads, and bound class method signatures. Types retain instantiated generic arguments, nullable notation and selected import aliases. Method signatures describe parameters and results without a receiver. Enum cases and generated-only expressions may still be omitted. Declaration identifiers, first-line expressions after the namespace header and files with user `//line` directives are omitted. Missing entries must not be guessed. Semantic failures return a `semantic` diagnostic, empty tokens/capabilities and no expression types. The default syntax-only mode remains independent of Go and project dependencies.

### Project semantic analysis

Available in Ghi 1.5.0. Probe for the flag before enabling the client. The syntax and single-file `--types` protocols are unchanged.

```sh
ghi analyze --json --semantic --project ./project --stdin
```

Send one JSON object on standard input. Read one JSON object on standard output. Exit 0 includes source diagnostics. Exit 2 indicates an invalid request, a stale snapshot or a failed analysis operation. Exit 1 indicates output failure. Toolchain setup and dependency preparation may require network access. Generated code lives in temporary storage. Overlay source files and rename edits are never saved. Each invocation reloads the project. There is no persistent session or incremental query cache.

#### Request

Only `schemaVersion` is required. Unknown properties are rejected. Paths may be absolute or relative to the project. Use the same canonical spelling throughout. Pass the complete UTF-8 contents of each modified or new project file. Omitted files come from disk. Tests require `tests: true`. Hidden directories, dependency folders, fixture paths, symlinks and paths escaping the root are excluded from overlays. No virtual deletions.

```json
{
  "schemaVersion": 1,
  "tests": false,
  "overlays": {
    "main.ghi": "namespace main\nfunc main(){ x := 1; println(x) }"
  },
  "cursor": {"file": "main.ghi", "offset": 28},
  "rename": "count"
}
```

An excerpt of the response for an otherwise empty project rooted at `/project` follows. IDs are opaque strings, valid within one response. Never reconstruct an ID from a path.

```json
{
  "schemaVersion": 1,
  "complete": true,
  "referencesComplete": true,
  "unresolvedCount": 0,
  "targetSymbolId": "/project/main.ghi#28",
  "usages": [
    {"file":"/project/main.ghi","start":44,"end":45,"role":"read","status":"resolved","symbolId":"/project/main.ghi#28","declaredTypeId":"main:int","typeId":"main:int"}
  ],
  "rename": {
    "allowed": true,
    "fileMoves": [],
    "edits": [
      {"file":"/project/main.ghi","start":44,"end":45,"text":"count"},
      {"file":"/project/main.ghi","start":28,"end":29,"text":"count"}
    ]
  }
}
```

For a second request include `snapshotId` from the previous response to reject stale content. Resend all overlays. A cursor at the byte immediately after a trailing dot requests member completion.

```json
{
  "schemaVersion": 1,
  "overlays": {
    "user.ghi": "namespace main\nclass User { public name string }",
    "main.ghi": "namespace main\nfunc main(){ u := new User(); u."
  },
  "cursor": {"file":"main.ghi","offset":47}
}
```

#### Response contract

* `schemaVersion` and `capabilities` identify the wire format and available features. Ignore additional response properties. `files[]` lists absolute `file`, `namespace`, `test` and lower-case SHA-256 `sha256` of original bytes. `snapshotId` fingerprints the test context and ordered source paths and hashes. It does not fingerprint the installed toolchain, environment or module metadata. Reject stale data before displaying results. If loading fails before discovery finishes, the file list and ID can be absent.
* Positions are zero-based UTF-8 bytes in the original buffer. All ranges are half-open `[start,end)`. Count CRLF as two bytes. Convert editor UTF-16 offsets explicitly. Diagnostics carry `code`, `severity`, `message`, `file`, `start` and `end`. A project diagnostic can have an empty path and zero range.
* `complete` reports successful compiler analysis. `referencesComplete` additionally requires that every **emitted** reference resolved. `unresolvedCount` counts emitted non-resolved references when available. Neither flag guarantees that every piece of syntax has a source mapping. A missing ID, empty string, null or missing record means unknown. Never infer a target from its spelling alone.
* `symbols[]` contains `symbolId`, `kind`, `name`, `namespace`, and (when available) `owner`, `scopeId`, `typeId`, `visibility` and modifier flags. Source symbols use the name span. `declarationStart` and `declarationEnd` describe the enclosing declaration where recovered, otherwise the name. `synthetic` external entries have no editable source range. `scopes[]` describes lexical brace regions by `scopeId`, `parent` and source range. Scope regions are approximate for control-flow initializers and generated constructs.
* `references[]` gives source ranges, `role` (read, write, type, import, call or namedArgument), `status` (resolved, ambiguous or unresolved), `symbolId` and optional `candidates`. Ambiguous candidates are potential matches by interface method name in incomplete code. Only resolved targets are navigable. `relations[]` links `from` to `to` with `kind` extends, implements or overrides. Structural matches use the checked Go interface method set. `usages` reports exact references to `targetSymbolId`, excluding the declaration. Traverse relations separately for method families.
* `types[]` entries have `typeId`, `display`, `kind` and `nullable`. Collection types reference `element` and possibly `key`. Tuples have `slots`. Functions carry `parameters`, `results` and `variadic`. Named types may have `arguments`. Type parameters may have `constraint`. References may carry `declaredTypeId`, `typeId` and `narrowed`. `expressions[]` supplies checked ranges and display `type` with optional `typeId`, `commaOK` and `errorBridge`. A bridged result omits the native trailing error.
* `calls[]` includes the callee-name through closing-parenthesis span, `symbolId`, optional `signature` and `resultTypeId`, inferred `substitutions` by parameter name, and `arguments[]` in source order with `parameter` and optional `named`. Omitted defaults follow as `synthetic: true`, `default: true` without ranges. Constructors may target the constructor while the source class reference navigates to the class.
* `completion.visible` and `completion.members` are symbol ID lists. A trailing dot after an identifier, call or indexed receiver is recovered in memory with an `incomplete_selector` diagnostic. A malformed file may contribute only its namespace. Independent checked files can still provide facts. Member lookup uses the checked result of calls and indexing, exported Go package symbols, Go method sets and embedded fields. Missing or invalid receiver types may yield no candidates. Completion is advisory.
* `rename` is optional. Select a local variable, class or method. Overrides and interface implementations are checked together. Class renames may require a source file move to preserve the snake_case filename rule. Aliases keep their spelling. Requests outside that scope, incomplete analysis, conflicts and unverifiable bindings return `allowed: false` and a reason. Accepted edits are reanalyzed in memory and checked for the same reference positions after offset adjustment. Revalidate all hashes and apply edits from the highest offset down. Apply the returned `fileMoves` (objects with `from` and `to`) after text edits, in the same editor transaction. Edits use the original paths. Recheck that destinations are free. Changes cover only the analyzed project and its selected test context. External dependencies cannot be renamed. Do not derive edits from the usage list.

This API is available in Ghi 0.2.13.

For `Box[string]` with a method `echo(value T) T`, the type index can report:

| Original expression | Checked Ghi type |
| --- | --- |
| `strconv.Atoi("42")` | `int` |
| `condition ? 4 : 5` | `int` |
| `match 1 { 1 => 4, default => 5, }` | `int` |
| `box.echo` | `func(value string) string` |
| `box.echo("hello")` | `string` |

Ghi 0.2.13 adds the extended expression coverage. Exact field-read expressions such as `box.value` use original UTF-8 ranges and final checked getter types. Field writes and address expressions do not acquire field-read entries. For a Go call returning `(int, error)`, a successful Ghi call has expression type `int`; an error-only call has no value type. Raw declaration/callback signatures keep their authored results. Repeated expressions at different positions remain separate entries. Failed checks return diagnostics without partial types.

### Linting and safe fixes

Linting and safe fixes ship in the compiler. They use the same parser and formatter as `ghi analyze` and `ghi fmt`. No separate executable or dependency is needed.

```sh
ghi lint --json .
ghi fix --dry-run .
ghi quality --diff .
```

`ghi lint` reports findings without writing. `ghi fix` applies safe edits and formatting. `ghi quality` applies the same edits, reports remaining findings and exits with status 1 if errors remain. Use `--dry-run` to preview without writing and `--diff` to include changes in the report. Both `lint` and `quality` support `--json`. Use `ghi check` for compiler type checking and `ghi test` to execute tests.

The fixer can replace an unused simple parameter name with `_` while preserving its argument slot. Ambiguous cases remain unchanged. The linter checks unused names, directly unreachable statements, empty catch blocks, duplicate conditions and branches, and naming conventions. These checks use syntax tokens. Edits are staged before writing and applied atomically per file.

Optional `quality.json` controls severity and exclusions. Warnings do not fail CI. The built-in commands support opt-in checks for the [naming and file organization conventions](#naming-and-file-organization).
The six rules default to `off`; the existing `naming` rule still defaults to a
warning. To enforce the conventions, use the following `quality.json` and run
`ghi lint .`. Disable the older rule to avoid duplicate naming reports:

```json
{
  "version": 1,
  "rules": {
    "naming": {"severity": "off"},
    "naming_type": {"severity": "error"},
    "naming_member": {"severity": "error"},
    "naming_variable": {"severity": "error"},
    "naming_namespace": {"severity": "error"},
    "naming_file": {"severity": "error"},
    "file_organization": {"severity": "error"}
  }
}
```

`naming_type` checks named types, `naming_member` checks class members,
`naming_variable` checks parameter and local variable names, and
`naming_namespace` checks namespace segments. `naming_file` checks snake-case
filenames and the primary type's filename. `file_organization` reports extra
types, namespace functions next to a type, and standalone constants mixed with
types or functions in production files. Test files are exempt from production
organization and type-derived filename matching. These checks report findings
without renaming symbols or moving files; they preserve exported namespace
function names and external Go API spelling.

## GoLand support

The plugin is developed in the separate [ghi-goland repository](https://github.com/arm092/ghi-goland). Find published versions in [JetBrains Marketplace](https://plugins.jetbrains.com/plugin/34508-ghi) under **Settings → Plugins → Marketplace**. New updates require JetBrains review before appearing there.

The [latest plugin ZIP](https://github.com/arm092/ghi-goland/releases/latest) is available on GitHub; download it and use **Settings → Plugins → Install Plugin from Disk**. Configure the compiler path and project directory under **Languages & Frameworks → Ghi**. Check the plugin descriptor's IDE build compatibility before installing into a different GoLand version.

Version v0.1.8 corrects error highlights and console links after Unicode text by converting compiler byte columns to editor positions. It also explains the parentheses requirement for nested ternaries in unsaved buffers. It does not automatically choose a nesting order, since that could change the expression's meaning.

Version v0.1.7 adds **Tools → Ghi → Test with Race Detection** and **Run Benchmarks** for Ghi v0.2.8+. Under **Languages & Frameworks → Ghi**, configure the benchmark name regex, duration or iteration count (for example `1s` or `100x`), positive repetition count and allocation reporting. Invalid settings are rejected before launch; both actions use stoppable IDE consoles. Race detection requires a supported Go/CGO/C compiler setup. The release passed 74 tests on platform 251, six focused benchmark/coverage tests on 262, and Plugin Verifier on both.

Version v0.1.6 adds **Tools → Ghi → Test with Coverage** for Ghi v0.2.7+. The **Ghi Coverage** tool window shows covered/total statement counts and percentages by file. Editor markers distinguish executed and missed statement starts, including mixed lines. Starting a new run or editing sources clears prior results; failed, cancelled or superseded runs never publish stale profiles. Coverage is statement entry, not branch coverage. All 72 tests passed on platform 251; coverage integration and Plugin Verifier passed on both 251 and 262. These checks use the IntelliJ test framework, not a native window/mouse session.

Version v0.1.5 also fixes shadowed catch variables in debugger views. Request Journal was exercised through real Delve/XDebugSession integrations on platforms 251 and 262: breakpoints, stepping, receivers, arguments, inherited exception fields and HTTP/SQLite behavior were checked. These were IDE integration tests, not mouse-driven verification of a native IDE window.

The plugin provides:

- `.ghi` file recognition, the yellow Armenian **Ղ** icon and syntax colors.
- Completion, navigation, parameter hints and rename assistance.
- Class autoimport, import shortening and collision-safe aliases.
- Generic inheritance and embedded interface constraint assistance.
- Enum declaration/case highlighting, completion and navigation.
- Improved expression inference for chained calls and generic fields/methods.
- Compiler-checked type hover for full calls, ternary/match expressions, fields and bound method signatures with Ghi v0.2.13; GoLand 2025.1 and 2025.3 integration was verified with the released compiler.
- Canonical Reformat Code and compiler diagnostics, including unsaved editor buffers with a compatible compiler.
- Build, Run and Debug actions.
- Original-source breakpoints, stepping, stacks and variables through GoLand's bundled Delve.

Enum compilation and unsaved-buffer checking require Ghi v0.2.2 or later.

Native Go assistance uses the configured SDK and locally installed dependencies. Type inference is still partial; compiler checking remains authoritative. Debug builds can also be created with `ghi build --debug .`.

## Examples and current boundaries

| Project | Demonstrates |
| --- | --- |
| [Enums](examples/enums) | Plain enum types, string/int/bool constants, imports and match. |
| [Ternary](examples/ternary) | Conditional values, nullable objects, nested expressions and lazy branches (Ghi 0.2.10+). |
| [Hello](examples/hello) | Minimal executable |
| [Objects](examples/objects) | Classes, interfaces and inheritance |
| [Inheritance](examples/inheritance) | Generic repositories and specialization |
| [Constraints](examples/constraints) | Imported and composite interface bounds |
| [Task API](examples/task-api) | Small HTTP service, SQLite persistence, published migration package and integration tests |
| [DDD API](examples/ddd-api) | Routes, controllers, services, repositories, models, migrations and tests |

From a cloned checkout, use `ghi run examples/hello`. For projects with dependencies, run `mojave install` inside that example first.

### Published-package service

The [Task API](examples/task-api) uses **Mojave v1.0.0** and **arm092/migrations v0.5.1** on Windows amd64. Its lockfile pins the migration package commit and Go dependency checksums. No local package checkout or unpublished compiler is required.

```sh
cd examples/task-api
mojave install
ghi test .
ghi run .
```

The server listens on `127.0.0.1:8080`. `POST /tasks` accepts `{"Title":"Ship Ghi"}` and returns the created task with status 201; `GET /tasks` returns the task list. Empty or overlong titles return 422, malformed JSON returns 400, and storage failures return a generic 500 response. The handler, service and repository live in `httpapi/`, `service/` and `store/`; tests are under `tests/integration/`.

Configuration uses `GHI_TASK_ADDR`, `GHI_TASK_DB` (default `tasks.db`) and `GHI_TASK_MIGRATIONS`. SQL migrations live in `store/migrations/`, including an explicit rollback file. Startup applies pending migrations through the published `Migrator`; replay preserves existing data and checksum mismatches or migration failures stop startup. Tests use temporary databases and cover HTTP behavior, persistence after reopen, migration replay, rollback/reapply, atomic failure and a sanitized storage error response.

For deployment, build with `ghi build -o bin/task-api .`, copy the binary and `store/migrations/`, and set `GHI_TASK_MIGRATIONS` to the deployed SQL directory. The source-tree migration path is only a development default. Use an `.exe` output name on Windows. Rollbacks are explicit maintenance operations through `Migrator.down`; the example never runs them automatically.

### Standalone Request Journal

[Request Journal](services/request-journal) is an authenticated backend service
written in Ghi. It uses Mojave 1.0.0 and locked
`arm092/migrations`, `arm092/validation` and `arm092/config` packages. PostgreSQL
uses pgx; SQLite remains the default for local development.

```sh
cd services/request-journal
mojave install
ghi run .
```

Registration returns a user and a session token. Supply that token using the
`Authorization: Bearer TOKEN` header. Request data and history are scoped to the
signed-in user, including lists, reads, updates and deletes. Another user's IDs
return 404. Health, registration and login are public; all other routes below
require a session.

| Method | Route | Behavior |
| --- | --- | --- |
| GET | `/health` | Database readiness |
| POST | `/auth/register` | Register with `email` and `password`; return a session (201) |
| POST | `/auth/login` | Verify credentials and create an independent session |
| POST | `/auth/logout` | Revoke the current token (204) |
| GET | `/me` | Return the current user |
| GET | `/requests` | Own requests; optional `status`, `limit` (1–100), `offset` |
| POST | `/requests` | Create an own request from `title`; initial status is `open` |
| GET | `/requests/{id}` | Read an own request |
| PUT | `/requests/{id}` | Update `title` and `status` atomically with history |
| DELETE | `/requests/{id}` | Delete an own request and cascade its history (204) |
| GET | `/requests/{id}/history` | Ordered status changes for an own request |

Example using curl and jq:

```sh
TOKEN=$(curl -fsS http://127.0.0.1:8080/auth/register \
  -H 'Content-Type: application/json' \
  -d '{"email":"alice@example.com","password":"a long unique passphrase"}' | jq -r .token)
curl -fsS http://127.0.0.1:8080/requests \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"title":"Restore notification delivery"}'
```

Passwords require at least 12 UTF-8 characters and at most 1024 bytes. They are
salted and hashed with Argon2id (19 MiB, two iterations, one lane). Tokens contain
32 cryptographically random bytes; only their SHA-256 hashes are stored in the
database. Logout revokes one session immediately; expiration is checked on each
request. Registration/login allow ten attempts per source IP per minute, with
at most four simultaneous password-hashing operations per process. Forwarded
IP headers are not trusted. Behind a proxy, the source-IP limit applies to that
proxy unless its network topology is changed. Expose the API through an HTTPS
reverse proxy when accessed beyond localhost. Authentication responses use
`Cache-Control: no-store`; passwords and hashes are never included in user JSON.

JSON bodies are bounded to 4096 bytes and reject unknown fields or trailing
objects. Invalid input returns 422, malformed JSON 400, missing/expired/revoked
sessions 401, duplicate email 409, and authentication throttling 429. Storage
errors return a generic 500 response. Status changes append history in the same
transaction; PostgreSQL serializes concurrent updates with a row lock.

| Environment variable | Default / meaning |
| --- | --- |
| `JOURNAL_ADDR` | `127.0.0.1:8080` |
| `JOURNAL_DB_DRIVER` | `sqlite`; alternative `postgres` |
| `JOURNAL_DB` | `journal.db` for SQLite; PostgreSQL connection string for `postgres` |
| `JOURNAL_MIGRATIONS` | `migrations`; PostgreSQL uses its `postgres/` subdirectory |
| `JOURNAL_SESSION_TTL` | `24h`, between `1m` and `168h` |
| `JOURNAL_SHUTDOWN_TIMEOUT` | `5s`, must be positive |

For PostgreSQL, set `JOURNAL_DB_DRIVER=postgres` and a connection string in
`JOURNAL_DB`. Standard pgx connection settings such as `PGPASSWORD` are supported.
Use certificate-verified PostgreSQL TLS for connections outside a trusted local
network. Schema changes are numbered SQL files. Startup applies pending
migrations before opening the listener; failures stop startup. SQLite migration
001 is unchanged. Migration 002 retains existing records with a null owner;
those records are not exposed to newly registered users. An operator must
explicitly assign each retained record to its verified owner. Rolling back
migration 002 removes account/session data and ownership assignments, so back up
the database before that maintenance operation.

Build with `ghi build -o bin/journal .` (`bin/journal.exe` on Windows). Deploy the
binary and the entire `migrations/` tree, set absolute migration/database paths,
and keep the database on persistent storage. Go, Ghi and Mojave are not needed
to run the binary. Shutdown drains active HTTP requests before closing storage.

### Request Journal deployment

The [Compose deployment](services/request-journal/compose.yml) runs PostgreSQL 18
and the application with persistent database storage. The app runs as UID 10001
with a read-only filesystem. Database credentials must be supplied explicitly;
the database port is not published and the API binds to localhost on the host.

```sh
cd services/request-journal
export JOURNAL_POSTGRES_PASSWORD="$(openssl rand -hex 24)"
docker compose up --build -d
docker compose logs -f journal
```

Set `JOURNAL_PORT` to change host port 8080. Store the database password in your
deployment secret manager or an untracked `.env` file and keep it when restarting
the stack. Changing the variable does not rotate credentials in an existing
PostgreSQL volume. `docker compose down` retains data; deleting the volume deletes
the database. The Docker build uses the published Ghi 1.1.0 archive and the
committed dependency lock, and the runtime image contains only the service and
migrations. For SQLite deployments, the same image accepts a writable `/data`
volume and defaults to `/data/journal.db`.

Developer commands from the service directory:

```sh
ghi test .
python tests/smoke.py --ghi /absolute/path/to/ghi --mojave /absolute/path/to/mojave
python tests/postgres_smoke.py --binary /absolute/path/to/journal
python tests/docker_smoke.py
```

The PostgreSQL runner owns a temporary Docker database; the Docker runner owns
temporary containers and volumes. Both clean up their own resources.

### Ghi 1.1

Ghi 1.1 adds [ghi.test](#testing-and-formatting) for assertions, HTTP requests, fixtures and factories, plus [ghi lint, ghi fix and ghi quality](#linting-and-safe-fixes). Existing Go testing suites continue to work.

### Ghi 1.0

Ghi 1.0 includes enums, nullable types, generic inheritance, abstract classes, static members, closures, typed exceptions, ternary expressions, match, Go interoperability and backend concurrency. Namespace APIs use explicit `public`/`private` visibility, with exact namespace-directory matching and strict source-file organization. Structural interface conversions require public methods even through native `any` and type switches. Defers inside exception blocks run at the enclosing function exit; callbacks scheduled by Go libraries preserve the concrete exception type, code and source trace.

### Compiler fixes in v0.2.5

Generic numeric fields support compound assignment and increment/decrement, including inherited access, without treating compiler-generated field addresses as nullable. Generated forwarding methods use private parameter names, so a parent method parameter named `U` or `Item` does not collide with a descendant type parameter or concrete type of the same name. These fixes preserve source-level names and apply in normal and debug builds.

Generic constructor constraint errors retain the source type argument location. Parent/interface lookup, inheritance cycles and override errors report the relevant Ghi declaration location; constructor and method call diagnostics display source names rather than generated wrapper names. These diagnostics and generic fixes are included in v0.2.5.

Current boundaries include single class inheritance, no method overloading, static dispatch for generic methods, and the match restrictions listed above. Browser execution is not a target. Published binary bundles cover Windows, macOS and Linux. Ghi source semantics are the public interface; generated Go code is not a supported package API.

## Source and tool compatibility

Starting with Ghi 1.0, the following compatibility contract applies. Pin compiler and package versions for reproducible builds.

| Public surface | Commitment for 1.x |
| --- | --- |
| Documented valid Ghi source | Subsequent 1.x releases continue to compile it with the same documented semantics. Incompatible changes require 2.0. Rejecting malformed or unsafe source accepted by mistake remains a correctness fix. |
| Classes, interfaces and generics | Preserve construction with `new Type(...)` and `Type(...)`, inheritance, method dispatch, visibility and type constraints. Public structural requirements apply to static and dynamic interface conversions. |
| Values and control flow | Preserve nullable notation `?Type`, documented enum behavior, closures, ternaries, match, goroutines and channels. Additional syntax must preserve existing valid programs. |
| Exceptions and Go interoperability | Preserve documented exception type, code (default `0`), message and trace access, catch behavior and trailing-Go-error conversion. Ordinary Go panics remain Go panics. Trace formatting and runtime frame counts are not stable APIs. |
| CLI | Preserve documented command names, options, successful command behavior and exit-code meanings. Human-readable messages may change; scripts should use exit codes and documented machine-readable modes. |
| `ghi analyze --json` | Preserve schema-version-1 field meanings and UTF-8 byte ranges. Additive optional fields and capabilities are allowed; consumers must ignore unknown fields, check the schema/capabilities and verify the source hash. Incompatible protocol changes require a new schema version. Coverage may expand; absent expression types remain unknown. |
| Dependencies | Mojave and native packages have independent versions and their own contracts. A compiler release states supported manifest/lock schemas and toolchain requirements. It must reject unsupported schemas, rather than silently reinterpret them. Commit and retain the consumer's manifest and lock. |

Generated Go names, runtime helper symbols, temporary directories, object layout
and generated package paths are implementation details. There is no cross-version
generated-code ABI: rebuild the entire Ghi project with the selected compiler.
Built applications run directly without Ghi or Go, subject to their OS, CPU and
native dependency requirements. Dependency API changes and new Go library APIs
are outside the source compatibility guarantee. A new Go language branch needs
an explicitly compatible compiler; it must not be selected silently.

### Building the tools from source

With a compatible Go toolchain installed (see [go.mod](go.mod)):

```sh
go build -o bin/ghi ./cmd/ghi
go build -ldflags="-X main.version=v1.0.0" -o bin/mojave github.com/arm092/mojave/cmd/mojave
go test ./...
go vet ./...
```

Use `.exe` output names on Windows. Compiler tests currently include Go package tests and external language/CLI/debugger suites under [tests](tests). This differs from the application convention requiring Ghi tests in the application's `tests/` directory.
