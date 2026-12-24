# gaston

gaston compiles C for Linux on AArch64 and links static executables itself. With `-musl` it compiles and links against [musl](https://musl.libc.org) 1.2.5, built by gaston.

You need a linux/arm64 host with Go, `curl`, `git`, `make` and `ar`. Every block of commands below is run from the root of the gaston repository.

## Build the compiler and the library

```sh
go build -o build/gaston .
sh third-party/musl/fetch.sh
go run ./cmd/muslbuild -install build/musl-sysroot
```

`fetch.sh` downloads musl into `./musl` (and the libc-test suite, which the checks use). `muslbuild` compiles it to `build/libmusl.a` and writes a sysroot, `build/musl-sysroot`: the headers, `crt1.o` and the library as `libc.a`.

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
hello, long double is 8 bytes
```

The executable is static: it needs no library where it runs.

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
hello, long double is 8 bytes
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
hello, long double is 8 bytes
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
hello, long double is 8 bytes
```

The `Makefile` of that example is this; `configure` stands for your project's own.

```make file=build/example/Makefile
hello: hello.o
	ar rcs libhello.a hello.o
	$(CC) libhello.a -o hello
```

Use the host's `ar`: it works on gaston's object files. gaston's own `-ar` does not take `ar`'s arguments.

## What does not work

- **Inline assembly** only in part. An `asm` statement may consist of the integer instructions in the table of `asmtable.go`: arithmetic, logic, shifts, multiplication, loads and stores, barriers and hints. Any other instruction, a label, a branch, a directive, `asm goto`, a floating-point or vector operand and `asm` at file scope are errors that name what is not supported. `-fno-inline-asm` makes every `asm` with a non-empty template an error. `.s` and `.S` files are passed to the host's `gcc`.
- **Shared libraries.** `-shared` is an error. `-fPIC` and `-fpie` give a warning and static, position-dependent code. There is no `dlopen` of libraries.
- **`long double`** is the same as `double` under `-musl` (`sizeof` 8, `-mlong-double-64`), and the library is built so. An object that gcc built with its 16-byte `long double` disagrees with it wherever one is passed.
- **`-S`** writes no assembly: gaston's assembly text is not checked by an assembler. `-S -o /dev/null` is accepted, compiles the file completely and writes nothing, because build systems probe options that way; with any other output `-S` is an error.
- **Optimization.** gaston does not optimize: `-O2` is accepted, and programs that compute much run several times slower than gcc's.

### Without `-musl`

gaston then links its own default runtime, made of parts of [picolibc](https://github.com/picolibc/picolibc). It lacks much of what a hosted C program expects: among other things wide characters in `printf` (`%ls` prints only the first character), threads, `<uchar.h>` and `mmap`. The functions of musl that it does not have are listed in [`third-party/picolibc/missing-from-musl.txt`](third-party/picolibc/missing-from-musl.txt). Use `-musl` for a Linux program.

## Options

`gaston` with no arguments lists its options. `.S` and `.s` files are not assembled by gaston: they are passed to the host's `gcc`.

## Checking a change

```sh
go run ./cmd/checkall
```

runs every check a change has to pass and prints one line for each: whether it is no worse than its tracked baseline. A change that alters the code gaston generates also rebuilds the default runtime's library:

```sh
go run ./cmd/checkall -install
```

It exits 1 if any stage is worse or did not finish, and then ends with the command that reruns only those stages. The full output of a stage is in `build/checkall/<stage>.log`. It takes about a quarter of an hour.

Stages that do not depend on each other run side by side, up to `-total` jobs at a time, and are reported in this order whichever ends first: `generate` (`go generate .` changes nothing), `vet` (build and vet), `archive` (the rebuilt picolibc archive is the tracked one), `test` (`go test ./...`), `muslbuild` (musl compiles and its symbols are the reference's), `conformance`, `conformance-musl` and `conformance-compile`, `libctest-pure` and `libctest-hybrid`, `progtest` and `constructs`.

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

The host must be linux/arm64 with Go, gcc and git, and the sources the harnesses use must have been fetched: `third-party/musl/fetch.sh` and `reference.sh`, `third-party/conformance/fetch.sh` and `third-party/programs/fetch.sh`.
