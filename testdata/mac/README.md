# Tests of the target for macOS

gaston is written and tested on arm64 Linux. A program for macOS does not run
there, and Apple's compiler and SDK are on Macs only. So the tests of the
target for macOS (umbrella #144) are of two kinds, and `mac_test.go` in the
root has both.

- **Tests that need no Mac** look at what gaston writes: the predefined macros,
  the types, and, when it writes them, the object files and programs, which Go's
  `debug/macho` reads. They run with all the other tests, on Linux first.
- **Tests that need a Mac** call `needMac`. They ask the clang of the Mac, which
  is the reference there as gcc is on Linux, and later they will link with
  Apple's SDK and run what was made. They are skipped where there is no Mac.

- **Tests of the calling convention** (`maccall_test.go`, `maccallgen_test.go`)
  need clang and no Mac. See "The calling convention, on Linux" below.

All of them are named `TestMacOS...`:

    go test -run '^TestMacOS' .

## On a Mac

The workflow "macOS target" (`.github/workflows/macos.yml`) runs that command on
one of GitHub's Macs with Apple silicon, for every pull request and every push
to master. It sets `GASTON_REQUIRE_MAC`, with which a test that needs a Mac
fails where it would be skipped.

A change is tried on a Mac before it is merged in one of two ways.

- Open a pull request, or push to one. The workflow runs, and its log has what
  each test said (`go test -v`).
- On a Mac of your own, with Go and Apple's command line tools
  (`xcode-select --install`): check the branch out and run the command above.

## The calling convention, on Linux

macOS passes arguments otherwise than Linux does (#148; `abi.go` lists how),
and a mistake there is silent: the program links and computes something else.
The reference is clang, and clang writes the code of macOS into the object
files of Linux when its target is named `arm64-apple-macos13-elf`. gaston has
the same target, `--target=arm64-apple-macos-elf`, which is for these tests
only: it writes an object file and links none. So a function of gaston and one
of clang, both with the convention of macOS, are linked by gaston's linker and
run on Linux, on arm64 or under QEMU. The programs call nothing of a C library
but the two output functions of `testdata/abi/io.c`.

- `TestMacOSCallInterop`: the programs of `testdata/abi`, which are also run
  against gcc for Linux, and those of this directory, for every pair of gaston,
  `clang -O0` and `clang -O2` as the caller and the one called.
- `TestMacOSCallRandom`: functions with signatures made at random (integers of
  every width, floats, `__int128`, structures of every kind, up to 14 declared
  parameters, with and without `...`), called in both directions.
  `GASTON_CALL_SEEDS=400` makes that many programs instead of 12.
- `TestMacOSCallTestsSeeEachRule`: each rule is taken from gaston in turn, and
  the test that is there for it must fail.
- `TestMacOSNested`, `TestMacOSNoTrampoline`: nested functions, which have no
  clang to compare with. X18 is not changed, and a nested function that would
  need code on the stack is an error.
- `TestMacOSTypesInCode`: `char`, `wchar_t` and `long double` in code and in
  constants, against clang.

They are skipped where there is no clang (`apt-get install clang`). The
workflow "AMD64" installs it and sets `GASTON_REQUIRE_CLANG`, with which they
fail instead.

## Object files, and programs on a Mac

gaston writes the object files of macOS (#149, `macho.go`) and links nothing
yet, so a program is linked by the `cc` of the Mac: `macho_test.go`.

- On Linux, `TestMacOSObjectFile` reads `object.c`'s object file with Go's
  `debug/macho` and compares its sections, symbols and relocations with a
  list. `TestMacOSObjectsLink` links gaston's objects with clang's, in both
  directions, with LLVM's linker for macOS, `ld64.lld` (`apt-get install lld`),
  which must have nothing to say. The program runs on no Linux.
- On a Mac, the tests named `TestMacOSRun...` compile with gaston, link with
  `cc`, run, and compare with what clang's program prints: `hello.c` (the first
  program, M1 of #144), every program of `TestMacOSCallInterop` and the random
  functions of `TestMacOSCallRandom` as real programs of macOS, and
  `libc_*.c`, which calls `printf`, `vprintf` and `sscanf` of the C library.

`include/` has a `<stdarg.h>` and a `<stddef.h>` for these programs until
gaston has headers of its own for macOS (#147).

## The files

| File | What it is |
|---|---|
| `types.c` | Assertions about the types that macOS has differently from Linux: `char`, `wchar_t`, `long double`, `int64_t`. One file is right for both targets. gaston checks it for both; gcc checks the Linux half (`GASTON_CHECK_GCC=1`), and clang the macOS half on a Mac. |
| `clang-macros.txt` | What Apple's clang predefines for `arm64-apple-macos13`, printed on a Mac. `TestMacOSMacrosAsClang` requires that each macro gaston predefines for macOS has the value in this list, but for the exceptions that `mac_test.go` names with their reasons. |

| `extend_*.c`, `valist_*.c`, `odd_*.c` | Programs in two files, one compiled by gaston and one by clang, for `TestMacOSCallInterop`: who extends a narrow argument; a `va_list` that one starts and the other reads; an argument of 16-byte alignment after an odd number of registers. |
| `object.c` | One of each thing that an object file of macOS says otherwise than one of Linux, for `TestMacOSObjectFile`. |
| `hello.c`, `libc_*.c` | Programs that call the C library of macOS; on a Mac only. |
| `nested.c`, `nested.want` | Nested functions, and whether X18 kept its value through them. |
| `chars.c` | The types of `types.c` at run time: what the code and the constants make of them. |

`clang-macros.txt` is not written by hand. The workflow keeps the list of each
run as the artifact `clang-macros`; to take a newer one:

    gh run download <run> -n clang-macros -D testdata/mac

`TestMacOSLiveMacros` compares with the clang of the Mac that it runs on, so a
list that has grown old is noticed there.

## Not here yet

These come with the tickets that make something for them to test.

- Tests of the structure of programs with `debug/macho` (#154), and what
  Apple's tools say of them: `dyld_info`, `codesign --verify`.
- A list of our own of a few functions of the C library (a `.tbd` file), so
  that the linker has something to link with on Linux, where the SDK is not
  (#153).
- A mode of `cmd/conformance` for this target, with clang as the reference and
  a baseline of its own (#159).
