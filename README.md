# gaston

**gaston is a C compiler that works like gcc.** It takes gcc's command-line options, understands the GNU extensions to C, and aims to give the same warnings and errors as GCC 13, so that most programs build with it by setting `CC`. **It makes programs for Linux on 64-bit ARM (AArch64, arm64)**, whichever machine it runs on: arm64 Linux, x86-64 Linux or a Mac with Apple silicon. Programs for macOS on Apple silicon are a second target, which is at an early stage and has to be asked for. It is not GCC, and is not connected with the GNU project or the Free Software Foundation.

gaston is written by a person working with an AI. See the [AI disclosure](AI_DISCLOSURE.md).

## Build it from source

You need a linux/arm64 host with Go, `curl`, `git`, `make` and `ar`. Every block of commands from here on is run from the root of the gaston repository.

```sh
go build -o build/gaston .
sh third-party/musl/fetch.sh
go run ./cmd/muslbuild -install build/musl-sysroot
```

`fetch.sh` downloads musl into `./musl` (and the libc-test suite, which the checks use). `muslbuild` compiles it to `build/libmusl.a` and writes a sysroot, `build/musl-sysroot`: the headers, `crt1.o` and the library as `libc.a`.

## Current status

This is the state of version 1.2, of 29 December 2026: what gaston does, what it has been shown to compile correctly, and what it does not do. Every check of [`cmd/checkall`](#checking-a-change) passes on it.

### What the compiler does

- **It is one standalone program, written in Go.** `gcc` is a driver that launches other programs: a compiler, an assembler and a linker. gaston preprocesses, compiles and links in a single process, and writes machine code directly, so it needs no separate preprocessor, compiler, assembler or linker on the machine. It also assembles a program's own assembly files, `.s` and `.S`.
- **It makes programs for 64-bit ARM Linux (AArch64, arm64) only.** There is no x86 code generator.
- **Its programs are static executables**, unless you ask for shared libraries. They need no library where they run.
- **It comes with a C library.** With `-musl` it compiles and links against [musl](https://musl.libc.org) 1.2.5, which is itself built by gaston.
- **It does not optimize.** `-O2` is accepted and changes nothing. On zlib, its code took about twice the time of `gcc -O0`'s.
- **It takes C from C90 to C23.** `-std=c89` to `-std=c23` and their `gnu` forms are accepted; the default is `gnu17`, as with GCC 13.
- **It knows the GNU extensions that programs use**: statement expressions, nested functions, `typeof`, case ranges, vector types, `__int128`, the attributes and the `__builtin_` functions. What the sources of musl and of its tests use beyond plain C89, and every attribute that GCC 13 knows for AArch64, has a row in [a table](cmd/constructs/constructs.md) that is checked against those sources: of its 174 rows, 76 are implemented, 89 are accepted and change nothing, and 9 are errors.
- **It assembles.** `asm` statements, `asm` at file scope and `.s` and `.S` files are assembled by gaston itself, with the instructions of NEON and of the cryptography extensions. OpenSSL, GMP and Mbed TLS are built with their assembly, and the intrinsics of `<arm_neon.h>` and `<arm_acle.h>` are there.
- **It links.** Static executables, and with `-musl` also shared libraries, position-independent executables and programs that `dlopen`. `-r` links objects into one object. What it links has a symbol table, so `nm`, `objdump` and valgrind name the functions.
- **It runs on AMD64 Linux and on macOS on Apple silicon too**, as a cross compiler, and writes the same bytes there. What it writes is a program for arm64 Linux unless the command says otherwise, and neither of those machines runs that by itself.
- **Programs for macOS can be made, and it is early** ([#144](https://github.com/iansmith/gaston/issues/144)). `gaston --target=arm64-apple-macos hello.c -o hello` compiles for macOS on Apple silicon and links with gaston's own linker, which signs the program as macOS requires; no tool of Apple's takes part. Apple's SDK has to be there for its headers and for the list of what the system's libraries have, so in practice this is done on a Mac with Xcode or the command line tools. The tests run such programs on a Mac of GitHub's: a hello, programs that call between gaston's code and clang's, and a program with one of each thing that a linker has to get right. A program's assembly is assembled for macOS too, `.s` and `.S` files and `asm` in C, to the object files that clang's assembler writes ([#158](https://github.com/iansmith/gaston/issues/158)). The linker makes libraries and plug-ins as well as programs ([#156](https://github.com/iansmith/gaston/issues/156)). The tables for the unwinder are written ([#160](https://github.com/iansmith/gaston/issues/160)) and there is no debug information, and the test programs listed below have not been built for this target ([#159](https://github.com/iansmith/gaston/issues/159)). Linux stays the target when the command names none, on a Mac too.

### What it compiles and tests correctly

All the results in this section are from **real hardware on arm64**.

On **real AMD64 hardware**, gaston makes the same output, byte for byte: every change is checked by [a workflow](.github/workflows/amd64.yml) that compiles 4,132 test sources, all of musl and 34 of the programs below on both kinds of machine and compares every object, program and message. gaston's own tests run on AMD64 too. The programs that gaston makes are arm64 programs, so an AMD64 machine can run them only in an emulator.

#### Real programs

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

#### Compiler and library tests

| tests | result |
|---|---|
| musl's own test suite, libc-test | all 407 tests that pass with gcc pass, and with shared libraries all 333 |
| Execution tests of GCC, c-testsuite and TinyCC | 2,025 pass with `-musl`, 5 fail, 34 are skipped |
| Random programs made by csmith | 6,502 give the same output as with gcc, none differs |

These tests are good evidence, not proof, that gaston compiles a given program correctly. If you find one that it does not, please [open an issue](https://github.com/iansmith/gaston/issues). How the tests work is in [`third-party/programs`](third-party/programs/README.md) and [`third-party/conformance`](third-party/conformance/README.md).

### What does not work

- **The version it reports.** `-dumpversion` and `__GNUC__` say GCC 13.3.0, the version that gaston is compared with. A program that goes by the number may use something of GCC 13 that gaston does not have, such as the optional types `_Float128` and `_Decimal64`. `__GASTON__` is defined too.
- **Vectors**: GNU C's vector types and the intrinsics of `<arm_neon.h>` and `<arm_acle.h>` are supported, those of SVE are not.
- **Inline assembly**: `asm` statements and `asm` at file scope are assembled by gaston, with labels, directives, macros and relocations, and with operands in general and in SIMD&FP registers. `asm goto` works too. Not supported: global register variables, structures of 16 bytes and 128-bit values in general registers, and SVE and SME instructions. `-fno-inline-asm` makes every `asm` with a non-empty template an error.
- **Variable length arrays in structures and unions**, a GNU extension, are supported, by value too. Refused, each with an error that names the form: `_Atomic` structures of this kind, a cast to such a union, passing one to a `__builtin_` function, a statement expression with such a value under `&`, and one or a call as an arm of `?:`.
- **Nested functions**, a GNU extension, are supported, with trampolines and `goto` to a `__label__` of an enclosing function. Taking the address of one that uses the enclosing function's variables gives the program an executable stack, with a warning, as with GNU ld. musl's thread stacks are never executable, so such an address cannot be called in another thread there.
- **Shared libraries.** With `-musl`, `-fPIC`, `-fPIE`, `-shared`, `-pie` and `-static-pie` work as with gcc. A program is static unless `-pie`, a shared library or `-Wl,-dynamic-linker` asks otherwise, and only a dynamic one can `dlopen`. Without `-musl`, `-shared` is an error.
- **`long double` without `-musl`** has 16 bytes but the precision of `double`. With `-musl` it is what gcc has: IEEE binary128, 113 bits. `-mlong-double-64` makes it the same as `double`; the library is not built for that, so do not pass one to it then.
- **`-S`** writes no assembly: gaston generates machine code directly and has no assembly text of a C file to write. `-S -o /dev/null` is accepted, compiles the file completely and writes nothing, because build systems probe options that way; with any other output `-S` is an error.
- **Debugging information.** `-g` is accepted and writes none: no line numbers, no types and nothing to unwind the stack by. `-gdwarf-2`, `-gdwarf-3` and `-gdwarf-4` are errors, also as `-Wa,--gdwarf-4`: version 5 of DWARF is the only one gaston will write, and `-gdwarf-5` is accepted as `-g` is. An executable or a shared library does have a symbol table, so `nm`, `objdump` and valgrind name its functions; valgrind names the function an error is in and not the ones that called it. `-s` and `-Wl,--strip-all` leave the table out, and `strip` takes it away.
- **Optimization.** gaston does not optimize: `-O2` is accepted, and programs that compute much run several times slower than gcc's.

#### Without `-musl`

gaston then links its own default runtime, made of parts of [picolibc](https://github.com/picolibc/picolibc). It lacks much of what a hosted C program expects: among other things wide characters in `printf` (`%ls` prints only the first character), threads, `<uchar.h>` and `mmap`. The functions of musl that it does not have are listed in [`third-party/picolibc/missing-from-musl.txt`](third-party/picolibc/missing-from-musl.txt). Use `-musl` for a Linux program.

## Install

Download a package from the [releases page](https://github.com/iansmith/gaston/releases). All three packages make arm64 Linux programs; they differ in the machine the compiler runs on:

| package | runs on | tested on |
|---|---|---|
| `linux-arm64` | arm64 Linux | real arm64 hardware |
| `linux-x86_64` | AMD64 (x86-64) Linux, as a cross compiler | real AMD64 hardware: its output is compared with that on arm64 |
| `macos-arm64` | macOS on Apple silicon, as a cross compiler | a Mac of GitHub's, before each release: the package compiles and links a few programs there and what it makes is compared with that on arm64 Linux. gaston's own tests and the test programs do not run on macOS |

Then unpack it and compile something:

    tar xzf gaston-v1.2.0-linux-arm64.tar.gz
    gaston-v1.2.0-linux-arm64/bin/gaston -musl hello.c -o hello
    ./hello

On a Mac, `hello` is a Linux program: copy it to an arm64 Linux machine, or run it in a Linux container or virtual machine. (A program for the Mac itself needs `--target=arm64-apple-macos`, and is [at an early stage](#what-the-compiler-does).) If macOS refuses to start `bin/gaston` from a package that a browser downloaded, run `xattr -dr com.apple.quarantine` on the unpacked directory.

Use `-musl` for Linux programs. [What it does without](#without--musl) is described above.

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

The first of these that is given:

1. `--sysroot <dir>`
2. the environment variable `GASTON_SYSROOT`
3. `musl-sysroot` in the directory of the `gaston` executable
4. `../lib/gaston/musl-sysroot` from that directory

A directory named by 1 or 2 that holds no sysroot is an error; gaston does not go on to another.

`build/gaston` and `build/musl-sysroot` are beside each other, so the command above needs neither option. To name a sysroot:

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

Give `configure` and `make` the compiler with `-musl` in it, by its full path:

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
