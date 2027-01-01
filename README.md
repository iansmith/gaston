# gaston

**gaston is a C compiler for arm64 Linux and macOS on Apple silicon.** It runs on arm64 Linux, x86-64 Linux and Apple silicon Macs. On a Mac, `gaston hello.c -o hello` now makes a native Mac program by default. On Linux the default is arm64 Linux.

gaston takes gcc's command-line options, understands GNU extensions to C and aims to give the same warnings and errors as GCC 13. Most programs can build with it by setting `CC`. It is independent of GCC, the GNU project and the Free Software Foundation.

gaston is written by a person working with an AI. See the [AI disclosure](AI_DISCLOSURE.md).

## Build it from source

On a Mac with Apple silicon, install Go and Xcode or its command line tools (`xcode-select --install`). From the repository root, run `go build -o build/gaston .` and `export PATH="$PWD/build:$PATH"`. Then try [a program for a Mac](#a-program-for-a-mac).

The Linux examples here run from the repository root on arm64 Linux with Go, `curl`, `git`, `make` and `ar`. To build gaston and its Linux C library, run

```sh
go build -o build/gaston .
sh third-party/musl/fetch.sh
go run ./cmd/muslbuild -install build/musl-sysroot
```

`fetch.sh` downloads musl into `./musl` (and the libc-test suite, which the checks use). `muslbuild` compiles it to `build/libmusl.a` and writes a sysroot, `build/musl-sysroot`: the headers, `crt1.o` and the library as `libc.a`.

## Current status

**Version 1.3** adds native macOS programs, dynamic libraries and plug-ins on Apple silicon. The Linux and macOS results below come from [the Linux checks](#checking-a-change) and the [macOS workflow](.github/workflows/macos.yml).

### What the compiler does

- **It is one standalone program, written in Go.** `gcc` is a driver that launches other programs: a compiler, an assembler and a linker. gaston preprocesses, compiles and links in a single process, and writes machine code directly, so it needs no separate preprocessor, compiler, assembler or linker on the machine. It also assembles a program's own assembly files, `.s` and `.S`.
- **It makes programs for 64-bit ARM (AArch64, arm64) only**: for Linux, and for macOS on Apple silicon. There is no x86 code generator, so none for an Intel Mac.
- **Its Linux programs are static executables**, unless you ask for shared libraries. They need no library where they run.
- **It comes with a C library for Linux.** With `-musl` it compiles and links against [musl](https://musl.libc.org) 1.2.5, which is itself built by gaston. A program for macOS uses the C library of the system, as every program there does.
- **It does not optimize.** `-O2` is accepted and changes nothing. On zlib, its code took about twice the time of `gcc -O0`'s.
- **It takes C from C90 to C23.** `-std=c89` to `-std=c23` and their `gnu` forms are accepted; the default is `gnu17`, as with GCC 13.
- **It knows the GNU extensions that programs use**: statement expressions, nested functions, `typeof`, case ranges, vector types, `__int128`, the attributes and the `__builtin_` functions. What the sources of musl and of its tests use beyond plain C89, and every attribute that GCC 13 knows for AArch64, has a row in [a table](cmd/constructs/constructs.md) that is checked against those sources: of its 174 rows, 76 are implemented, 89 are accepted and change nothing, and 9 are errors.
- **It assembles.** `asm` statements, `asm` at file scope and `.s` and `.S` files are assembled by gaston itself, with the instructions of NEON and of the cryptography extensions. OpenSSL, GMP and Mbed TLS are built with their assembly, and the intrinsics of `<arm_neon.h>` and `<arm_acle.h>` are there.
- **It links Linux programs.** Static executables, and with `-musl` also shared libraries, position-independent executables and programs that `dlopen`. `-r` links objects into one object. What it links has a symbol table, so `nm`, `objdump` and valgrind name the functions.
- **It runs on AMD64 Linux and on macOS on Apple silicon too**, and writes the same bytes for Linux there as a cross compiler. Neither of those machines runs an arm64 Linux program by itself.
- **On a Mac it makes programs for macOS 13 or later.** gaston compiles, assembles, links and signs its own Mach-O executables, libraries (`-dynamiclib`) and plug-ins (`-bundle`). It uses the installed SDK for system headers and library definitions. Its unwind tables allow C++ exceptions to pass through C functions. See [the design decisions](design/macos-target.md) and [the tests](testdata/mac/README.md).

### What it compiles and tests correctly

All the results in this section are from **real hardware on arm64**.

On **real AMD64 hardware**, gaston makes the same output, byte for byte: every change is checked by [a workflow](.github/workflows/amd64.yml) that compiles 4,132 test sources, all of musl and 34 of the programs below on both kinds of machine and compares every object, program and message. gaston's own tests run on AMD64 too. The programs that gaston makes are arm64 programs, so an AMD64 machine can run them only in an emulator.

#### Real programs on Linux

gaston builds these 59 programs and libraries, and we run tests on every one:

| kind | programs |
|---|---|
| Large | OpenSSL, git, BusyBox, SQLite, curl, GNU coreutils |
| Languages | Perl, CPython, Guile, Lua, QuickJS, MuJS, jq, TinyCC, bc, byacc, GNU M4 |
| Shells and make | dash, oksh, GNU make, bmake, pdpmake |
| Unix tools | sed, grep, tar, gzip, diffutils, findutils, gawk, patch, sbase |
| Compression | zlib, zstd, bzip2, xz, lz4, brotli, pigz, miniz |
| Cryptography and maths | Mbed TLS, BearSSL, LibTomCrypt, LibTomMath, GMP, Monocypher, xxHash |
| Text, data, images, terminal | expat, PCRE2, Oniguruma, cJSON, libyaml, libpng, JPEG (IJG), stb, ncurses, libunistring |
| Libraries for programs, and their tools | libffi, the Boehm-Demers-Weiser garbage collector, pkgconf |

- **Compared with gcc:** 34 of them are built with both gaston and gcc and given the same work. The output is the same, byte for byte; TinyCC even compiles itself to the same bytes.
- **Their own build systems and tests:** 32 of them, some of them also among the 34, are built with their own makefiles, and their own tests are run. Of 10,853 recorded results, 9,919 pass, 838 are skipped, 5 are failures that the package expects and 91 fail; those 91 fail when gcc builds the program too, one of them (sed under valgrind) only when gcc does not optimize. 60 of the 91 are Guile's, most of them for what musl does not have, such as locale data. The cause of each is in [`buildsys.txt`](third-party/programs/buildsys.txt). For some we run part of the test suite: 298 of git's 1,007 scripts, 107 of OpenSSL's 256 recipes, and 275 of CPython's test modules, without those for networks and terminals. Perl and gawk load their extensions and CPython its C modules, and OpenSSL's libraries are shared. Seven of the packages (zlib, xz, curl, SQLite, libpng, PCRE2 and expat) are built a second time with shared libraries, with the same results as with gcc.

#### Compiler and library tests on Linux

| tests | result |
|---|---|
| musl's own test suite, libc-test | all 407 tests that pass with gcc pass, and with shared libraries all 333 |
| Execution tests of GCC, c-testsuite and TinyCC | 2,025 pass with `-musl`, 5 fail, 34 are skipped |
| Random programs made by csmith | 6,502 give the same output as with gcc, none differs |

#### Tests on Apple silicon

The [macOS workflow](.github/workflows/macos.yml) builds the same C sources with gaston and Apple's clang. The tracked results cover these suites.

| suite | result |
|---|---|
| Real programs | All 42 workloads pass, including the checks of output, exit status and files written. |
| Conformance | Of 2,064 tests, 1,948 pass, 107 are skipped by the reference and 6 require unsupported features. The [three other results](third-party/conformance/TRIAGE.md) are a crash in `eeprof-1`, a difference in printed stack addresses and an exit status from `void main`. Both linkers give identical results. |
| Random C programs | Of 840 seeds, 703 agree, 133 time out in the reference and 4 give different output after an undefined floating-point to integer conversion. |
| Package builds and tests | The [package baseline](third-party/programs/buildsys-macos.txt) records 4,235 passes, 267 skips and 4 failures. Three deep-recursion tests also fail with Apple's compiler, and a Perl test treats a compiler command with options as a single filename. |

The Mac tests also mix objects from both compilers, run shared libraries and plug-ins, check crash reports and catch C++ exceptions thrown through C code with both gaston's linker and Apple's.

These tests are good evidence, not proof, that gaston compiles a given program correctly. If you find one that it does not, please [open an issue](https://github.com/iansmith/gaston/issues). How the tests work is in [`third-party/programs`](third-party/programs/README.md) and [`third-party/conformance`](third-party/conformance/README.md).

### What does not work

- **The version it reports.** `-dumpversion` and `__GNUC__` say GCC 13.3.0, the version that gaston is compared with. A program that goes by the number may use something of GCC 13 that gaston does not have, such as the optional types `_Float128` and `_Decimal64`. `__GASTON__` is defined too.
- **Vectors**: GNU C's vector types and the intrinsics of `<arm_neon.h>` and `<arm_acle.h>` are supported, those of SVE are not.
- **Inline assembly**: `asm` statements and `asm` at file scope are assembled by gaston, with labels, directives, macros and relocations, and with operands in general and in SIMD&FP registers. `asm goto` works too. Not supported: global register variables, structures of 16 bytes and 128-bit values in general registers, and SVE and SME instructions. `-fno-inline-asm` makes every `asm` with a non-empty template an error.
- **Variable length arrays in structures and unions**, a GNU extension, are supported, by value too. Refused, each with an error that names the form: `_Atomic` structures of this kind, a cast to such a union, passing one to a `__builtin_` function, a statement expression with such a value under `&`, and one or a call as an arm of `?:`.
- **Nested functions** support `goto` to a `__label__` of an enclosing function. On Linux, taking the address of one that uses the enclosing function's variables gives the program an executable stack, with a warning, as with GNU ld. musl's thread stacks are never executable, so such an address cannot be called in another thread there.
- **Linux shared libraries.** With `-musl`, `-fPIC`, `-fPIE`, `-shared`, `-pie` and `-static-pie` work as with gcc. A program is static unless `-pie`, a shared library or `-Wl,-dynamic-linker` asks otherwise, and only a dynamic one can `dlopen`. Without `-musl`, `-shared` is an error.
- **On Linux, `long double` without `-musl`** has 16 bytes but the precision of `double`. With `-musl` it is what gcc has: IEEE binary128, 113 bits. `-mlong-double-64` makes it the same as `double`; the library is not built for that, so do not pass one to it then.
- **`-S`** writes no assembly: gaston generates machine code directly and has no assembly text of a C file to write. `-S -o /dev/null` is accepted, compiles the file completely and writes nothing, because build systems probe options that way; with any other output `-S` is an error.
- **Debugging information.** `-g` writes the source lines, the functions, the variables and their types, in version 5 of DWARF: gdb and lldb stop at a line, step line by line, name the function, file and line of each call with its arguments, and answer `print x`, `info locals` and `ptype`. A variable is in scope in its own block, and its value is right at every line. What they cannot show: thread-local variables on Linux (gcc and clang write no place for them on AArch64 either) and with the lldb of some Macs (the one of our tests fails for a program of clang too), and members of a struct whose size only the running program knows. In a nested function gdb shows the variables of the one around it too; lldb does not, and for such a name shows the variable of the file that has it, if there is one. lldb also knows no constant of an enum that a function defines, as with clang. gdb lists a helper variable `__vla_expr0` beside a variable length array, as with clang. With the picolibc runtime gdb says 8 for `sizeof(long double)`, which has 16 bytes, and lldb shows only the first element of an array of them right. On Linux `-g` also writes the call frames (`.debug_frame`), by which gdb, lldb and valgrind find the callers at any instruction of the C that was compiled with it; the runtime library and musl have none. The code is the same with `-g` and without. The last level given counts: `-g0` writes none, `-g1` the lines, the functions and the names of the external variables, without types and without what is in a function, and `-g3` writes what `-g` does. `-fdebug-prefix-map=OLD=NEW` changes the directories in it, and `-ffile-prefix-map` also those in `__FILE__`. In a file of assembly each instruction is of its line, one that a macro makes of the line that calls it, and with `-g` the `.file` and `.loc` of a file that a compiler wrote with `-g -S` are followed; without `-g` they are not. lldb takes the first line of a function of assembly for its prologue, and stops at the second. The macOS unwind tables are emitted independently of `-g`, and say the same there. `-gdwarf-2`, `-gdwarf-3` and `-gdwarf-4` are errors, also as `-Wa,--gdwarf-4`: version 5 of DWARF is the only one gaston will write, and `-gdwarf-5` is `-g`. An executable or a shared library does have a symbol table, so `nm`, `objdump` and valgrind name its functions also without `-g`; but then valgrind names the function an error is in and not the ones that called it. `-s` and `-Wl,--strip-all` leave the table out, and `strip` takes it away. The debug information of objects that gcc or clang compiled with `-g` is kept when gaston links them, on both systems, and `-s` and `-Wl,-S` leave it out.
- **Optimization.** gaston does not optimize: `-O2` is accepted, and programs that compute much run several times slower than gcc's.

#### macOS limits

- The target is C on Apple silicon. There is no Objective-C, C++, Swift, Blocks, Intel Mac code, arm64e pointer authentication, universal binary or iOS target.
- Programs use the system libraries. Static executables, the Linux picolibc runtime, relocatable linking with `-r` and `.dSYM` bundles are unavailable. A program that gaston links has the debug information of its objects in itself, in the segment `__DWARF`, where lldb reads it, and needs no object file for it. Signing is ad hoc. Identity signing and notarization are outside gaston. Native builds are tested on Macs. Cross-builds on Linux with a real Apple SDK are untested.
- A nested function can be called directly. Taking its address is an error when it captures enclosing automatic variables and needs a stack trampoline. A Mac cannot execute that trampoline.
- libffi 3.8.3 chooses how a small structure is laid out on the stack by the name of the compiler that builds it, and takes gaston for GCC's port to Darwin. In the unpacked libffi source, apply [`third-party/programs/workloads/buildsys-libffi-darwin.patch`](third-party/programs/workloads/buildsys-libffi-darwin.patch) with `patch -p1` before `configure`. Its `configure` then asks the compiler how it passes such a structure.

#### Linux without `-musl`

gaston then links its own default runtime, made of parts of [picolibc](https://github.com/picolibc/picolibc). It lacks much of what a hosted C program expects: among other things wide characters in `printf` (`%ls` prints only the first character), threads, `<uchar.h>` and `mmap`. The functions of musl that it does not have are listed in [`third-party/picolibc/missing-from-musl.txt`](third-party/picolibc/missing-from-musl.txt). Use `-musl` for a Linux program.

## Install

Download the archive for the machine that will **run gaston** from the [releases page](https://github.com/iansmith/gaston/releases). Keep `bin` and `lib` together when unpacking. The packages include the Linux runtime. Apple’s SDK stays on the Mac.

| package | runs on | default output |
|---|---|---|
| `linux-arm64` | arm64 Linux | arm64 Linux |
| `linux-x86_64` | x86-64 Linux | arm64 Linux |
| `macos-arm64` | macOS on Apple silicon | macOS on Apple silicon |

On a Mac with Xcode or its command line tools, unpack the archive and put gaston on your path.

    tar xzf gaston-v1.3.0-macos-arm64.tar.gz
    export PATH="$PWD/gaston-v1.3.0-macos-arm64/bin:$PATH"

Save the [Mac example](#a-program-for-a-mac) as `hello.c`. Run `gaston hello.c -o hello && ./hello` on the Mac. If macOS blocks a browser download, verify the archive against the release’s `SHA256SUMS` and follow [Apple’s instructions for opening a trusted app](https://support.apple.com/guide/mac-help/open-a-mac-app-from-an-unknown-developer-mh40616/mac).

For arm64 Linux, use the [Linux example](#compile-and-link-a-program) as `hello.c` and run

    tar xzf gaston-v1.3.0-linux-arm64.tar.gz
    gaston-v1.3.0-linux-arm64/bin/gaston -musl hello.c -o hello
    ./hello

On x86-64 Linux use the `linux-x86_64` archive and run the result on arm64 Linux or in an emulator. On a Mac, `-musl` also selects arm64 Linux. See [Linux without musl](#linux-without--musl) for the smaller default Linux runtime.

## Compile and link a program

```c file=build/example/hello.c
#include <stdio.h>

int main(void) {
    printf("hello, long double is %zu bytes\n", sizeof(long double));
    return 0;
}
```

```sh
build/gaston -musl build/example/hello.c -o build/example/hello
build/example/hello
```

```text
hello, long double is 16 bytes
```

The executable is static: it needs no library where it runs.

## A program for a Mac

On a Mac with Apple silicon, a command that names no target makes a program for the Mac, as `cc` does there. The headers and libraries of macOS are Apple's: install Xcode or its command line tools (`xcode-select --install`) for them. Here `gaston` is the `bin/gaston` of the package, or what `go build` made.

```c file=hello.c on=mac
#include <stdio.h>

int main(void) {
    printf("hello, long double is %zu bytes\n", sizeof(long double));
    return 0;
}
```

```sh on=mac
gaston hello.c -o hello
./hello
```

```text on=mac
hello, long double is 8 bytes
```

gaston compiled, linked and signed that program itself, and it runs on macOS 13 and later. A library, and a program that uses it:

```c file=twice.c on=mac
int twice(int n) { return 2 * n; }
```

```c file=uses.c on=mac
#include <stdio.h>

int twice(int);

int main(void) {
    printf("twice 21 is %d\n", twice(21));
    return 0;
}
```

```sh on=mac
gaston -dynamiclib twice.c -install_name @rpath/libtwice.dylib -o libtwice.dylib
gaston uses.c -L. -ltwice -Wl,-rpath,@loader_path -o uses
./uses
```

```text on=mac
twice 21 is 42
```

`-bundle` makes a plug-in, and the options of Apple's linker are taken as `cc` takes them. A Linux program is made on a Mac with `-musl`, or by naming the target, `--target=aarch64-linux-musl`; on Linux, `--target=arm64-apple-macos` names the Mac, and needs an SDK of macOS (`-isysroot`). `GASTON_TARGET` in the environment names the target of commands that name none.

## Where gaston looks for the sysroot

For Linux with `-musl`, gaston uses the first of these locations that is given.

1. `--sysroot <dir>`
2. the environment variable `GASTON_SYSROOT`
3. `musl-sysroot` in the directory of the `gaston` executable
4. `../lib/gaston/musl-sysroot` from that directory

A directory named by 1 or 2 that holds no sysroot is an error; gaston does not go on to another.

`build/gaston` and `build/musl-sysroot` are beside each other, so the Linux example needs neither option. To name a sysroot:

```sh
build/gaston --sysroot "$PWD/build/musl-sysroot" -musl build/example/hello.c -o build/example/hello
GASTON_SYSROOT="$PWD/build/musl-sysroot" build/gaston -musl build/example/hello.c -o build/example/hello
build/example/hello
```

```text
hello, long double is 16 bytes
```

To install gaston and the library under a directory of their own:

```sh
prefix="$PWD/build/prefix"
mkdir -p "$prefix/bin" "$prefix/lib/gaston"
cp build/gaston "$prefix/bin/"
cp -r build/musl-sysroot "$prefix/lib/gaston/"
"$prefix/bin/gaston" -musl build/example/hello.c -o build/example/hello
build/example/hello
```

```text
hello, long double is 16 bytes
```

## Use gaston as CC

On a Mac use `CC=gaston` for a native build. On Linux give `configure` and `make` the compiler with `-musl` in it, by its full path:

```sh
gaston="$PWD/build/gaston"
cd build/example
CC="$gaston -musl" ./configure
make CC="$gaston -musl"
./hello
```

```text
hello, long double is 16 bytes
```

The `Makefile` of that example is this; `configure` stands for your project's own.

```make file=build/example/Makefile
hello: hello.o
	ar rcs libhello.a hello.o
	$(CC) libhello.a -o hello
```

Use the host's `ar`: it works on gaston's object files. gaston's own `-ar` does not take `ar`'s arguments.

## Options

`gaston` with no arguments lists its options. `.s` and `.S` files are assembled by gaston, `.S` after preprocessing; `-x assembler`, `-x assembler-with-cpp` and `-Wa` are supported.

## Checking a change

```sh
go run ./cmd/checkall
```

runs every check a change has to pass and prints one line for each: whether it is no worse than its tracked baseline. A change that alters the code gaston generates also rebuilds the default runtime's library:

```sh
go run ./cmd/checkall -install
```

It exits 1 if any stage is worse or did not finish, and then ends with the command that reruns only those stages. The full output of a stage is in `build/checkall/<stage>.log`. It takes about a quarter of an hour.

Stages that do not depend on each other run side by side, up to `-total` jobs at a time, and are reported in this order whichever ends first: `generate` (`go generate .` changes nothing), `vet` (build and vet), `archive` (the rebuilt picolibc archive is the tracked one), `test` (`go test ./...`), `crash` (the compiler crashes on no source of the tests with an old or new `-std`, nor on 12 malformed versions of each), `muslbuild` (musl compiles and its symbols are the reference's), `conformance`, `conformance-musl` and `conformance-compile`, `libctest-pure` and `libctest-hybrid`, `libctest-dynamic` (the same with shared libraries), `progtest` and `constructs`.

| flag | effect |
|---|---|
| `-install` | install the rebuilt archive and headers instead of comparing them: for a change that alters the code gaston generates |
| `-only a,b`, `-skip a,b` | run only, or all but, these stages |
| `-j N` | parallel jobs of every stage (default 4) |
| `-total N` | jobs of all the stages that run at the same time (default 12, for a machine with 16 processors); `-total 1` runs one stage after the other |
| `-framecheck` | run the `test` stage with `GASTON_FRAMECHECK=1`, the run-time check of shared stack storage |
| `-hybrid-ld` | also run the hybrid libc-test modes with gaston as the linker |
| `-buildsys` | also build the programs with their own build systems |
| `-randprog A-B` | also compare the random programs of these seeds with gcc (needs csmith) |
| `-list` | print the commands and run nothing |
| `-refresh` | run nothing: copy the results of the last run over the tracked baselines and print what changed; results of an earlier commit are left alone if a file they depend on differs since, and are named |

The host must be linux/arm64 with Go, gcc and git, and the sources the harnesses use must have been fetched: `third-party/musl/fetch.sh`, `reference.sh` and `reference-shared.sh`, `third-party/conformance/fetch.sh` and `third-party/programs/fetch.sh`.

## License

gaston is under the [MIT license](LICENSE). The parts of other projects in `third-party/`, and musl, which `fetch.sh` downloads, keep their own licenses.
