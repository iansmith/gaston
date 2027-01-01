# gaston @VERSION@

gaston compiles C for arm64 and links the programs itself. It makes programs for Linux on AArch64 (static ones, or with `-musl` also shared libraries and dynamic ones) and for macOS on Apple silicon (programs, libraries and plug-ins).

The three packages differ in the machine that gaston **runs on**, and in what it makes when a command names no target:

| package | runs on | makes programs for |
|---|---|---|
| `linux-arm64` | arm64 Linux | arm64 Linux |
| `linux-x86_64` | x86-64 Linux | arm64 Linux (a cross compiler) |
| `macos-arm64` | macOS on Apple silicon | the Mac; arm64 Linux with `-musl` (a cross compiler) |

Each of them makes the other kind too when it is asked: `--target=arm64-apple-macos` is macOS and `--target=aarch64-linux-musl` is Linux. A program for macOS needs the SDK of macOS for the headers and the libraries of the system, which in practice means a Mac.

## Use

Unpack it anywhere. `bin/gaston` finds its headers and libraries in `lib/gaston` beside `bin`, so keep the two together; a symbolic link to `bin/gaston` from your `PATH` works.

### A Linux program

    bin/gaston -musl hello.c -o hello

`-musl` compiles and links against musl 1.2.5, which is included, and is what a Linux program should use. The executable is static. On x86-64, copy it to an arm64 machine or run it with `qemu-aarch64`. On a Mac, `-musl` also produces a Linux executable. Run it on arm64 Linux, in a Linux container or in a virtual machine.

As the compiler of a build system:

    CC="/path/to/gaston/bin/gaston -musl" ./configure --host=aarch64-linux-musl

### A program for the Mac

On a Mac, a command that names no target makes a program for the Mac, as `cc` does there:

    bin/gaston hello.c -o hello
    ./hello

The headers and the libraries of the system are Apple's and are not in this package: install Xcode or its command line tools (`xcode-select --install`). gaston finds the SDK as `cc` does (`-isysroot`, `$SDKROOT`, `xcrun`), and its error says so when there is none. gaston compiles, assembles, links and signs the program itself. The program runs on macOS 13 and later; `-mmacos-version-min=` names another oldest version.

`-dynamiclib` (or `-shared`) makes a library and `-bundle` a plug-in, and the options of Apple's linker are taken as `cc` takes them. As the compiler of a build system on a Mac, `CC=/path/to/gaston/bin/gaston` is enough.

`GASTON_TARGET` in the environment names another target for commands that name none: with `GASTON_TARGET=aarch64-linux-gnu` the package makes Linux programs by default, as it did before version 1.3.

If macOS blocks a browser download, verify the archive against the release’s `SHA256SUMS` and follow [Apple’s instructions for opening a trusted app](https://support.apple.com/guide/mac-help/open-a-mac-app-from-an-unknown-developer-mh40616/mac).

`bin/gaston --help` lists the options.

## Limits

- There is no x86 code generator: no programs for Intel Macs or x86 Linux.
- It does not optimize: `-O2` is accepted, and programs that compute much run several times slower than gcc's or clang's.
- `asm` statements, `asm` at file scope and `.s`/`.S` files are assembled by gaston, in the dialect of the target. Global register variables, and SVE and SME instructions are errors.
- For Linux: shared libraries, and programs that use them, need `-musl`. `long double` is gcc's under `-musl`: 16 bytes, IEEE binary128. Without `-musl` it has 16 bytes and the precision of `double`.
- For macOS: C only, so no Objective-C, C++ or blocks; no debug information of gaston's own code, while that of linked objects is kept; taking a nested function's address is an error if it needs a stack trampoline; `-r` is not there.

More is in the README of the repository, <https://github.com/iansmith/gaston>.

gaston is under the MIT license, in `LICENSE`. `licenses/` has the licenses of the parts that are not gaston's own: musl, picolibc and newlib, and Go's runtime.
